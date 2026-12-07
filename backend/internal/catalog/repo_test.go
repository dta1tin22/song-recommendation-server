package catalog

import (
	"context"
	"slices"
	"testing"
)

// TestBuildExcludedIDs locks the exclusion-set rules the fallback query depends
// on: the result is always non-nil, non-positive IDs are dropped, the seed's own
// TrackID is included, and duplicates do not inflate the SQL parameter.
func TestBuildExcludedIDs(t *testing.T) {
	seven := int64(7)
	zero := int64(0)

	tests := []struct {
		name      string
		seed      TrackSeedInput
		exclude   []int64
		want      []int64
		wantEmpty bool
	}{
		{
			name:      "nil exclusions still yields a non-nil slice",
			exclude:   nil,
			want:      []int64{},
			wantEmpty: true,
		},
		{
			name:    "drops non-positive IDs",
			exclude: []int64{0, -1, 3},
			want:    []int64{3},
		},
		{
			name:    "appends the seed track",
			seed:    TrackSeedInput{TrackID: &seven},
			exclude: []int64{3},
			want:    []int64{3, 7},
		},
		{
			name:    "deduplicates the seed and the exclusion list",
			seed:    TrackSeedInput{TrackID: &seven},
			exclude: []int64{3, 3, 7},
			want:    []int64{3, 7},
		},
		{
			name:      "ignores a non-positive seed ID",
			seed:      TrackSeedInput{TrackID: &zero},
			exclude:   nil,
			want:      []int64{},
			wantEmpty: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildExcludedIDs(tt.seed, tt.exclude)

			if got == nil {
				t.Fatal("buildExcludedIDs returned nil, want a non-nil slice")
			}
			if tt.wantEmpty && len(got) != 0 {
				t.Fatalf("buildExcludedIDs = %v, want an empty slice", got)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("buildExcludedIDs = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPostgresRepositoryGetSimilarTracksNonPositiveLimit checks the guard runs
// before the pool is touched: a nil pool is safe here because the repository
// must return an empty page without querying.
func TestPostgresRepositoryGetSimilarTracksNonPositiveLimit(t *testing.T) {
	repo := NewRepository(nil)

	for _, limit := range []int{0, -1} {
		tracks, err := repo.GetSimilarTracks(context.Background(), TrackSeedInput{Title: "Xtal"}, []int64{1, 2}, limit)
		if err != nil {
			t.Fatalf("GetSimilarTracks(limit=%d): unexpected error: %v", limit, err)
		}
		if tracks == nil {
			t.Fatalf("GetSimilarTracks(limit=%d) returned nil, want a non-nil slice", limit)
		}
		if len(tracks) != 0 {
			t.Errorf("len(tracks) = %d for limit %d, want 0", len(tracks), limit)
		}
	}
}

// TestRoundVariantScoreRoundsToTwoDecimals guards the DTO boundary against
// float32 widening noise: a REAL 0.88 must serialize as 0.88, not
// 0.8799999952316284.
func TestRoundVariantScoreRoundsToTwoDecimals(t *testing.T) {
	exact := float32(0.88)
	rounded := float32(0.876)

	if got := roundVariantScore(&exact); got != 0.88 {
		t.Errorf("roundVariantScore(0.88) = %v, want 0.88", got)
	}
	if got := roundVariantScore(&rounded); got != 0.88 {
		t.Errorf("roundVariantScore(0.876) = %v, want 0.88", got)
	}
	if got := roundVariantScore(nil); got != 0 {
		t.Errorf("roundVariantScore(nil) = %v, want 0", got)
	}
}

// TestToSimilarSummaryConfidence pins the fallback confidence to 0.85 while
// keeping the shared mapper responsible for the pointer lifting and widening.
func TestToSimilarSummaryConfidence(t *testing.T) {
	album := "Selected Ambient Works 85-92"

	summary := toSimilarSummary(&Track{
		ID:            1,
		PrimaryMBID:   "11111111-1111-4111-8111-111111111111",
		Title:         "Xtal",
		ArtistDisplay: "Aphex Twin",
		PrimaryAlbum:  &album,
		DurationMS:    293000,
	})

	if summary.MatchConfidence != 0.85 {
		t.Errorf("MatchConfidence = %v, want 0.85", summary.MatchConfidence)
	}
	if summary.ID != 1 || summary.Title != "Xtal" || summary.ArtistDisplay != "Aphex Twin" {
		t.Errorf("summary = %+v, want the source fields copied", summary)
	}
	if summary.PrimaryAlbum == nil || *summary.PrimaryAlbum != album {
		t.Errorf("PrimaryAlbum = %v, want %q", summary.PrimaryAlbum, album)
	}
	if summary.PrimaryMBID == nil || *summary.PrimaryMBID == "" {
		t.Error("PrimaryMBID is nil or empty, want the source MBID as a pointer")
	}
	if summary.DurationMS != 293000 {
		t.Errorf("DurationMS = %d, want 293000", summary.DurationMS)
	}
}
