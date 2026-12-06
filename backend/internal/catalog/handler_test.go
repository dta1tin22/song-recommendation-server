package catalog_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"

	"github.com/go-chi/chi/v5"
)

// newCatalogRouter mounts the catalog routes without the auth middleware, so
// these tests exercise path registration and request decoding only.
func newCatalogRouter() http.Handler {
	r := chi.NewRouter()
	catalog.NewHandler(catalog.NewService(catalog.NewMockRepository())).Routes(r)

	return r
}

func postJSON(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, req)

	return rec
}

// TestSimilarTracksRouteMounted pins the new path. It is the only route-level
// test in the package, so a silent un-mount would otherwise go unnoticed.
func TestSimilarTracksRouteMounted(t *testing.T) {
	rec := postJSON(t, "/tracks/similar", `{"seed":{"trackId":1},"limit":2}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /tracks/similar = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"tracks"`) {
		t.Errorf("body = %s, want a tracks envelope", rec.Body.String())
	}
}

// TestNextRecommendationsRouteRemoved pins the hard cut: the old path must not
// answer, so re-registering it by accident fails the suite.
func TestNextRecommendationsRouteRemoved(t *testing.T) {
	rec := postJSON(t, "/recommendations/next", `{"seed":{"trackId":1}}`)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /recommendations/next = %d, want 404", rec.Code)
	}
}

// TestGetSimilarTracksFallsBackToDetail documents the chi routing quirk: the
// static segment only carries POST, so a GET backtracks to /tracks/{id} with
// id "similar" and is answered as a track-detail miss.
func TestGetSimilarTracksFallsBackToDetail(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/tracks/similar", nil)
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /tracks/similar = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "track not found") {
		t.Errorf("body = %s, want the track-detail miss", rec.Body.String())
	}
}
