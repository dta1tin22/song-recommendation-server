package favorite_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/favorite"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/identity"

	"github.com/go-chi/chi/v5"
)

// fakeRepository keeps each user's favorites newest first. Track IDs above 999
// do not exist.
type fakeRepository map[int64][]favorite.Favorite

func (f fakeRepository) List(_ context.Context, userID int64, limit, offset int) ([]favorite.Favorite, error) {
	all := f[userID][min(offset, len(f[userID])):]
	return append([]favorite.Favorite{}, all[:min(limit, len(all))]...), nil
}

func (f fakeRepository) All(_ context.Context, userID int64) ([]favorite.Favorite, error) {
	return append([]favorite.Favorite{}, f[userID]...), nil
}

func (f fakeRepository) Add(_ context.Context, userID, trackID int64, limit int) error {
	if slices.ContainsFunc(f[userID], func(v favorite.Favorite) bool { return v.ID == trackID }) {
		return nil
	}
	if len(f[userID]) >= limit {
		return favorite.ErrLimitReached
	}
	if trackID > 999 {
		return favorite.ErrTrackNotFound
	}
	f[userID] = append([]favorite.Favorite{{Track: favorite.Track{ID: trackID}}}, f[userID]...)
	return nil
}

func (f fakeRepository) Remove(_ context.Context, userID, trackID int64) error {
	f[userID] = slices.DeleteFunc(f[userID], func(v favorite.Favorite) bool { return v.ID == trackID })
	return nil
}

type fakeFinder struct {
	withoutVector map[int64]bool
	err           error
	asked         []int64
	excluded      int
}

func (f *fakeFinder) Similar(_ context.Context, trackID int64, excludeIDs []int64, _ int) ([]favorite.Similar, error) {
	f.asked = append(f.asked, trackID)
	f.excluded = len(excludeIDs)
	if f.err != nil {
		return nil, f.err
	}
	if f.withoutVector[trackID] {
		return nil, favorite.ErrNoVector
	}
	return []favorite.Similar{{Track: favorite.Track{ID: 500, Title: "next"}, MatchConfidence: 0.8}}, nil
}

func newRouter(repo favorite.Repository, finder favorite.SimilarFinder) http.Handler {
	r := chi.NewRouter()
	favorite.NewHandler(favorite.NewService(repo, finder)).Routes(r)
	return r
}

func call(h http.Handler, method, target string, userID int64) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if userID != 0 {
		req = req.WithContext(identity.WithUserID(req.Context(), userID))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), body) {
		t.Fatalf("got %d %s, want %d containing %s", rec.Code, rec.Body.String(), status, body)
	}
}

func marked(n int) []favorite.Favorite {
	out := make([]favorite.Favorite, n)
	for i := range out {
		out[i] = favorite.Favorite{Track: favorite.Track{ID: int64(i + 1)}}
	}
	return out
}

func TestFavoriteLifecycle(t *testing.T) {
	h := newRouter(fakeRepository{}, &fakeFinder{})

	expect(t, call(h, "GET", "/", 1), 200, `{"tracks":[],"hasMore":false}`)
	for range 2 {
		expect(t, call(h, "PUT", "/7", 1), 204, "")
	}
	expect(t, call(h, "GET", "/ids", 1), 200, `{"ids":["7"]}`)
	expect(t, call(h, "GET", "/ids", 2), 200, `{"ids":[]}`)
	expect(t, call(h, "DELETE", "/7", 2), 204, "")
	expect(t, call(h, "GET", "/ids", 1), 200, `{"ids":["7"]}`)
	for range 2 {
		expect(t, call(h, "DELETE", "/7", 1), 204, "")
	}
	expect(t, call(h, "GET", "/ids", 1), 200, `{"ids":[]}`)
}

func TestFavoriteListPages(t *testing.T) {
	h := newRouter(fakeRepository{1: marked(3)}, &fakeFinder{})

	expect(t, call(h, "GET", "/?limit=2", 1), 200, `"hasMore":true`)
	expect(t, call(h, "GET", "/?limit=2&offset=2", 1), 200, `"hasMore":false`)
	if rec := call(h, "GET", "/", 1); rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestFavoriteErrors(t *testing.T) {
	h := newRouter(fakeRepository{2: marked(500)}, &fakeFinder{})

	for _, target := range []string{"/?limit=51", "/?limit=0", "/?offset=-1", "/?offset=501", "/recommendations?limit=51"} {
		expect(t, call(h, "GET", target, 1), 400, "invalid_input")
	}
	expect(t, call(h, "PUT", "/abc", 1), 400, "invalid_input")
	expect(t, call(h, "PUT", "/0", 1), 404, "not_found")
	expect(t, call(h, "PUT", "/1000", 1), 404, "not_found")
	expect(t, call(h, "PUT", "/900", 2), 409, "favorite_limit_reached")
	// Marking an existing favorite still succeeds on a full list.
	expect(t, call(h, "PUT", "/1", 2), 204, "")
	expect(t, call(h, "GET", "/", 0), 401, "unauthorized")
}

func TestRecommendationsSkipSeedsWithoutVector(t *testing.T) {
	finder := &fakeFinder{withoutVector: map[int64]bool{1: true, 2: true}}
	h := newRouter(fakeRepository{1: marked(300)}, finder)

	expect(t, call(h, "GET", "/recommendations", 1), 200,
		`{"tracks":[{"id":"500","title":"next","artistDisplay":"","matchConfidence":0.8,"because":{"id":"3"`)
	// Two unusable favorites plus ten seeds, with the exclusion list capped.
	if len(finder.asked) != 12 || finder.excluded != 200 {
		t.Errorf("lookups = %d, excluded = %d, want 12 and 200", len(finder.asked), finder.excluded)
	}
}

func TestRecommendationsStopAtTheSeedWindow(t *testing.T) {
	without := map[int64]bool{}
	for id := range int64(30) {
		without[id+1] = true
	}
	finder := &fakeFinder{withoutVector: without}

	expect(t, call(newRouter(fakeRepository{1: marked(30)}, finder), "GET", "/recommendations", 1), 200, `{"tracks":[]}`)
	if len(finder.asked) != 20 {
		t.Errorf("lookups = %d, want 20", len(finder.asked))
	}
}

func TestRecommendationsFailureIsNotAnEmptyList(t *testing.T) {
	h := newRouter(fakeRepository{1: marked(1)}, &fakeFinder{err: errors.New("database down")})

	expect(t, call(h, "GET", "/recommendations", 1), 500, "internal_error")
}

func TestRecommendationsRateLimit(t *testing.T) {
	h := newRouter(fakeRepository{}, &fakeFinder{})
	for range 20 {
		expect(t, call(h, "GET", "/recommendations", 1), 200, "")
	}

	expect(t, call(h, "GET", "/recommendations", 1), 429, "too_many_requests")
	expect(t, call(h, "GET", "/recommendations", 2), 200, "")
}
