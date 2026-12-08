package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"
)

// fakeRepository records what the service asked for, so the tests assert on the
// normalized values rather than on the mock catalog's contents.
type fakeRepository struct {
	searchQuery string
	searchLimit int
	searchCalls int

	searchOffset int
	searchGenre  string
	searchResult []catalog.TrackSuggestionDTO

	detail     *catalog.TrackDetailDTO
	detailErr  error
	summaries  []catalog.TrackSummaryDTO
	similarErr error

	detailCalls   int
	similarCalls  int
	gotSeed       catalog.TrackSeedInput
	gotExcludeIDs []int64
	gotLimit      int
}

func (f *fakeRepository) SearchTracks(_ context.Context, query, genre string, limit, offset int) ([]catalog.TrackSuggestionDTO, error) {
	f.searchQuery, f.searchLimit = query, limit
	f.searchOffset = offset
	f.searchGenre = genre
	f.searchCalls++
	return f.searchResult, nil
}

func (f *fakeRepository) RandomTrackID(_ context.Context) (int64, error) {
	return 0, catalog.ErrTrackNotFound
}

func (f *fakeRepository) ListGenres(_ context.Context) ([]catalog.GenreDTO, error) {
	return []catalog.GenreDTO{{Name: "Folk, World, & Country---Celtic", TrackCount: 3}, {Name: "Untagged"}}, nil
}

func (f *fakeRepository) GetTrackDetail(_ context.Context, _ int64) (*catalog.TrackDetailDTO, error) {
	f.detailCalls++
	return f.detail, f.detailErr
}

func (f *fakeRepository) GetSimilarTracks(_ context.Context, seed catalog.TrackSeedInput, excludeIDs []int64, limit int) ([]catalog.TrackSummaryDTO, error) {
	f.similarCalls++
	f.gotSeed = seed
	f.gotExcludeIDs = excludeIDs
	f.gotLimit = limit
	return f.summaries, f.similarErr
}

func TestServiceGetTrackDetailRejectsNonPositiveID(t *testing.T) {
	repo := &fakeRepository{}
	svc := catalog.NewService(repo)

	for _, id := range []int64{0, -1} {
		detail, err := svc.GetTrackDetail(context.Background(), id)
		if !errors.Is(err, catalog.ErrTrackNotFound) {
			t.Errorf("GetTrackDetail(%d) error = %v, want ErrTrackNotFound", id, err)
		}
		if detail != nil {
			t.Errorf("GetTrackDetail(%d) returned a DTO alongside an error", id)
		}
	}

	if repo.detailCalls != 0 {
		t.Errorf("repository was called %d times for invalid IDs, want 0", repo.detailCalls)
	}
}

func TestServiceGetTrackDetailPassesRepositoryResult(t *testing.T) {
	want := &catalog.TrackDetailDTO{TrackSummaryDTO: catalog.TrackSummaryDTO{ID: 7}}
	repo := &fakeRepository{detail: want}
	svc := catalog.NewService(repo)

	detail, err := svc.GetTrackDetail(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail != want {
		t.Errorf("detail = %p, want the repository's DTO %p", detail, want)
	}
	if repo.detailCalls != 1 {
		t.Errorf("detailCalls = %d, want 1", repo.detailCalls)
	}
}

func TestServiceSimilarTracksLimit(t *testing.T) {
	validSeed := catalog.TrackSeedInput{Title: "Xtal"}

	t.Run("defaults when omitted", func(t *testing.T) {
		repo := &fakeRepository{}
		svc := catalog.NewService(repo)

		if _, err := svc.SimilarTracks(context.Background(), validSeed, nil, 0); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.gotLimit != 10 {
			t.Errorf("limit passed to repository = %d, want the default 10", repo.gotLimit)
		}
	})

	t.Run("passes valid bounds through", func(t *testing.T) {
		for _, limit := range []int{1, 100} {
			repo := &fakeRepository{}
			svc := catalog.NewService(repo)

			if _, err := svc.SimilarTracks(context.Background(), validSeed, nil, limit); err != nil {
				t.Fatalf("limit %d: unexpected error: %v", limit, err)
			}
			if repo.gotLimit != limit {
				t.Errorf("limit %d: repository received %d", limit, repo.gotLimit)
			}
		}
	})

	t.Run("rejects out-of-range values", func(t *testing.T) {
		for _, limit := range []int{-1, 101, 500} {
			repo := &fakeRepository{}
			svc := catalog.NewService(repo)

			_, err := svc.SimilarTracks(context.Background(), validSeed, nil, limit)
			if !errors.Is(err, catalog.ErrInvalidInput) {
				t.Errorf("limit %d: error = %v, want ErrInvalidInput", limit, err)
			}
			if !strings.Contains(err.Error(), "limit must be between 1 and 100") {
				t.Errorf("limit %d: message = %q, want the limit explanation", limit, err.Error())
			}
			if repo.similarCalls != 0 {
				t.Errorf("limit %d: repository was called despite validation failure", limit)
			}
		}
	})
}

func TestServiceSimilarTracksExclusions(t *testing.T) {
	validSeed := catalog.TrackSeedInput{Title: "Xtal"}

	t.Run("drops non-positive IDs", func(t *testing.T) {
		repo := &fakeRepository{}
		svc := catalog.NewService(repo)

		if _, err := svc.SimilarTracks(context.Background(), validSeed, []int64{-1, 0, 2, 3}, 10); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := []int64{2, 3}
		if len(repo.gotExcludeIDs) != len(want) {
			t.Fatalf("excludeIDs = %v, want %v", repo.gotExcludeIDs, want)
		}
		for i := range want {
			if repo.gotExcludeIDs[i] != want[i] {
				t.Fatalf("excludeIDs = %v, want %v", repo.gotExcludeIDs, want)
			}
		}
	})

	t.Run("rejects an oversized exclusion list", func(t *testing.T) {
		repo := &fakeRepository{}
		svc := catalog.NewService(repo)

		ids := make([]int64, 201)
		for i := range ids {
			ids[i] = int64(i + 1)
		}

		_, err := svc.SimilarTracks(context.Background(), validSeed, ids, 10)
		if !errors.Is(err, catalog.ErrInvalidInput) {
			t.Fatalf("error = %v, want ErrInvalidInput", err)
		}
		if repo.similarCalls != 0 {
			t.Error("repository was called despite an invalid exclusion list")
		}
	})
}

func TestServiceSimilarTracksSeed(t *testing.T) {
	repo := &fakeRepository{}
	svc := catalog.NewService(repo)

	_, err := svc.SimilarTracks(context.Background(), catalog.TrackSeedInput{}, nil, 10)
	if !errors.Is(err, catalog.ErrInvalidInput) {
		t.Fatalf("empty seed: error = %v, want ErrInvalidInput", err)
	}
	if !strings.Contains(err.Error(), "seed must identify a track") {
		t.Errorf("empty seed: message = %q, want the seed explanation", err.Error())
	}
	if repo.similarCalls != 0 {
		t.Fatal("repository was called with an empty seed")
	}

	trackID := int64(1)
	mbid := "11111111-1111-4111-8111-111111111111"
	acoustID := "a1111111-1111-4111-8111-111111111111"
	duration := int64(293000)

	cases := map[string]catalog.TrackSeedInput{
		"track id":     {TrackID: &trackID},
		"title":        {Title: "Xtal"},
		"primary mbid": {PrimaryMBID: &mbid},
		"acoustid":     {AcoustID: &acoustID},
		// Duration alone is not an identifier, but it must not invalidate an
		// otherwise usable seed.
		"title and duration": {Title: "Xtal", DurationMS: &duration},
	}

	for name, seed := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &fakeRepository{}
			svc := catalog.NewService(repo)

			if _, err := svc.SimilarTracks(context.Background(), seed, nil, 10); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.similarCalls != 1 {
				t.Errorf("similarCalls = %d, want 1", repo.similarCalls)
			}
		})
	}

	t.Run("blank-only seed is rejected", func(t *testing.T) {
		blank := "   "
		repo := &fakeRepository{}
		svc := catalog.NewService(repo)

		seed := catalog.TrackSeedInput{Title: "  ", PrimaryMBID: &blank, AcoustID: &blank}
		if _, err := svc.SimilarTracks(context.Background(), seed, nil, 10); !errors.Is(err, catalog.ErrInvalidInput) {
			t.Errorf("error = %v, want ErrInvalidInput", err)
		}
	})
}

func TestServiceSimilarTracksNormalizesNilResult(t *testing.T) {
	repo := &fakeRepository{summaries: nil}
	svc := catalog.NewService(repo)

	tracks, err := svc.SimilarTracks(context.Background(), catalog.TrackSeedInput{Title: "Xtal"}, nil, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tracks == nil {
		t.Fatal("tracks is nil, want a non-nil empty slice")
	}
	if len(tracks) != 0 {
		t.Errorf("len(tracks) = %d, want 0", len(tracks))
	}
}

func TestServiceSuggestTracksNormalizesQuery(t *testing.T) {
	cases := map[string]string{
		"  World’s END  ":          "world s end",
		"Azalea - xi":              "azalea xi",
		"ｉｓｏｐｈｏｔｅ":                 "isophote",
		"Weiß Mì":                  "weiss mì",
		"a b c d e f g h i j":      "a b c d e f g h",
		"ALLNIGHT_DANCER (Remix)!": "allnight_dancer remix",
	}
	for input, want := range cases {
		repo := &fakeRepository{}
		got, err := catalog.NewService(repo).SuggestTracks(context.Background(), input, 0)
		if err != nil {
			t.Fatalf("SuggestTracks(%q): %v", input, err)
		}
		if repo.searchQuery != want || repo.searchLimit != 8 {
			t.Errorf("SuggestTracks(%q) searched (%q, %d), want (%q, 8)", input, repo.searchQuery, repo.searchLimit, want)
		}
		if got == nil {
			t.Errorf("SuggestTracks(%q) = nil, want an empty slice", input)
		}
	}
}

func TestServiceSuggestTracksSkipsRepository(t *testing.T) {
	for _, input := range []string{"", "   ", "♥×♥"} {
		repo := &fakeRepository{}
		got, err := catalog.NewService(repo).SuggestTracks(context.Background(), input, 0)
		if err != nil || got == nil || len(got) != 0 || repo.searchCalls != 0 {
			t.Errorf("SuggestTracks(%q) = (%v, %v), calls = %d", input, got, err, repo.searchCalls)
		}
	}
}

func TestServiceSuggestTracksRejectsBadInput(t *testing.T) {
	svc := catalog.NewService(&fakeRepository{})
	for name, call := range map[string]struct {
		query string
		limit int
	}{
		"negative limit": {"a", -1},
		"limit too big":  {"a", 21},
		"query too long": {strings.Repeat("a", 101), 0},
	} {
		if _, err := svc.SuggestTracks(context.Background(), call.query, call.limit); !errors.Is(err, catalog.ErrInvalidInput) {
			t.Errorf("%s: error = %v, want ErrInvalidInput", name, err)
		}
	}
}

func TestServiceSearchTracksPaging(t *testing.T) {
	for name, tc := range map[string]struct {
		found, offset, wantLen int
		wantMore               bool
	}{
		"further page":    {found: 3, offset: 4, wantLen: 2, wantMore: true},
		"last page":       {found: 2, offset: 4, wantLen: 2, wantMore: false},
		"at offset limit": {found: 3, offset: 1000, wantLen: 2, wantMore: false},
	} {
		repo := &fakeRepository{searchResult: make([]catalog.TrackSuggestionDTO, tc.found)}
		got, more, err := catalog.NewService(repo).SearchTracks(context.Background(), "a", "", 2, tc.offset)
		if err != nil || len(got) != tc.wantLen || more != tc.wantMore {
			t.Errorf("%s: got %d tracks, more=%v, err=%v", name, len(got), more, err)
		}
		if repo.searchLimit != 3 || repo.searchOffset != tc.offset {
			t.Errorf("%s: repository got limit %d offset %d", name, repo.searchLimit, repo.searchOffset)
		}
	}
}

func TestServiceSearchTracksRejectsBadPage(t *testing.T) {
	svc := catalog.NewService(&fakeRepository{})
	for _, page := range [][2]int{{-1, 0}, {51, 0}, {1, -1}, {1, 1001}} {
		if _, _, err := svc.SearchTracks(context.Background(), "a", "", page[0], page[1]); !errors.Is(err, catalog.ErrInvalidInput) {
			t.Errorf("limit %d offset %d: error = %v, want ErrInvalidInput", page[0], page[1], err)
		}
	}
}

func TestServiceListGenresSplitsNames(t *testing.T) {
	got, err := catalog.NewService(&fakeRepository{}).ListGenres(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("ListGenres = %v, %v", got, err)
	}
	if got[0].Group != "Folk, World, & Country" || got[0].Label != "Celtic" || got[0].TrackCount != 3 {
		t.Errorf("first genre = %+v", got[0])
	}
	if got[1].Group != "Other" || got[1].Label != "Untagged" {
		t.Errorf("genre without separator = %+v", got[1])
	}
}

func TestServiceSearchTracksByGenre(t *testing.T) {
	const genre = "Electronic---House"
	for name, tc := range map[string]struct {
		query, wantQuery string
		wantCalls        int
	}{
		"genre alone":       {query: "", wantQuery: "", wantCalls: 1},
		"genre and words":   {query: "Night!", wantQuery: "night", wantCalls: 1},
		"unsearchable text": {query: "♥×♥", wantCalls: 0},
	} {
		repo := &fakeRepository{}
		if _, _, err := catalog.NewService(repo).SearchTracks(context.Background(), tc.query, genre, 0, 0); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if repo.searchCalls != tc.wantCalls || repo.searchQuery != tc.wantQuery {
			t.Errorf("%s: calls=%d query=%q", name, repo.searchCalls, repo.searchQuery)
		}
		if tc.wantCalls == 1 && repo.searchGenre != genre {
			t.Errorf("%s: genre = %q", name, repo.searchGenre)
		}
	}

	_, _, err := catalog.NewService(&fakeRepository{}).SearchTracks(context.Background(), "", strings.Repeat("a", 101), 0, 0)
	if !errors.Is(err, catalog.ErrInvalidInput) {
		t.Errorf("long genre: error = %v, want ErrInvalidInput", err)
	}
}
