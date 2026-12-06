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

func TestServiceNextRecommendationsLimit(t *testing.T) {
	validSeed := catalog.TrackSeedInput{Title: "Xtal"}

	t.Run("defaults when omitted", func(t *testing.T) {
		repo := &fakeRepository{}
		svc := catalog.NewService(repo)

		if _, err := svc.NextRecommendations(context.Background(), validSeed, nil, 0); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.gotLimit != 10 {
			t.Errorf("limit passed to repository = %d, want the default 10", repo.gotLimit)
		}
	})

	t.Run("passes valid bounds through", func(t *testing.T) {
		for _, limit := range []int{1, 50} {
			repo := &fakeRepository{}
			svc := catalog.NewService(repo)

			if _, err := svc.NextRecommendations(context.Background(), validSeed, nil, limit); err != nil {
				t.Fatalf("limit %d: unexpected error: %v", limit, err)
			}
			if repo.gotLimit != limit {
				t.Errorf("limit %d: repository received %d", limit, repo.gotLimit)
			}
		}
	})

	t.Run("rejects out-of-range values", func(t *testing.T) {
		for _, limit := range []int{-1, 51, 500} {
			repo := &fakeRepository{}
			svc := catalog.NewService(repo)

			_, err := svc.NextRecommendations(context.Background(), validSeed, nil, limit)
			if !errors.Is(err, catalog.ErrInvalidInput) {
				t.Errorf("limit %d: error = %v, want ErrInvalidInput", limit, err)
			}
			if !strings.Contains(err.Error(), "limit must be between 1 and 50") {
				t.Errorf("limit %d: message = %q, want the limit explanation", limit, err.Error())
			}
			if repo.similarCalls != 0 {
				t.Errorf("limit %d: repository was called despite validation failure", limit)
			}
		}
	})
}

func TestServiceNextRecommendationsExclusions(t *testing.T) {
	validSeed := catalog.TrackSeedInput{Title: "Xtal"}

	t.Run("drops non-positive IDs", func(t *testing.T) {
		repo := &fakeRepository{}
		svc := catalog.NewService(repo)

		if _, err := svc.NextRecommendations(context.Background(), validSeed, []int64{-1, 0, 2, 3}, 10); err != nil {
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

		_, err := svc.NextRecommendations(context.Background(), validSeed, ids, 10)
		if !errors.Is(err, catalog.ErrInvalidInput) {
			t.Fatalf("error = %v, want ErrInvalidInput", err)
		}
		if repo.similarCalls != 0 {
			t.Error("repository was called despite an invalid exclusion list")
		}
	})
}

func TestServiceNextRecommendationsSeed(t *testing.T) {
	repo := &fakeRepository{}
	svc := catalog.NewService(repo)

	_, err := svc.NextRecommendations(context.Background(), catalog.TrackSeedInput{}, nil, 10)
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

			if _, err := svc.NextRecommendations(context.Background(), seed, nil, 10); err != nil {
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
		if _, err := svc.NextRecommendations(context.Background(), seed, nil, 10); !errors.Is(err, catalog.ErrInvalidInput) {
			t.Errorf("error = %v, want ErrInvalidInput", err)
		}
	})
}

func TestServiceNextRecommendationsNormalizesNilResult(t *testing.T) {
	repo := &fakeRepository{summaries: nil}
	svc := catalog.NewService(repo)

	tracks, err := svc.NextRecommendations(context.Background(), catalog.TrackSeedInput{Title: "Xtal"}, nil, 10)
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
