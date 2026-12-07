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

// TestNormalizeMatchConfidenceClampsAndRounds guards the contract's 0..1 range
// against half-precision cosine noise: a near-identical pair can score slightly
// above 1 and a near-orthogonal one slightly below 0.
func TestNormalizeMatchConfidenceClampsAndRounds(t *testing.T) {
	tests := []struct {
		name       string
		similarity float64
		want       float64
	}{
		{name: "keeps an ordinary score, rounded to four decimals", similarity: 0.87654321, want: 0.8765},
		{name: "clamps a half-precision overshoot", similarity: 1.0001, want: 1},
		{name: "clamps a negative near-orthogonal score", similarity: -0.0002, want: 0},
		{name: "leaves an exact cosine match at 1", similarity: 1, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeMatchConfidence(tt.similarity); got != tt.want {
				t.Errorf("normalizeMatchConfidence(%v) = %v, want %v", tt.similarity, got, tt.want)
			}
		})
	}
}

// TestPostgresRepositoryGetSimilarTracksMetadataOnlySeed checks that a seed
// without a usable TrackID is answered before the pool is touched: a nil pool
// is safe here because the repository must return an empty page without
// querying.
func TestPostgresRepositoryGetSimilarTracksMetadataOnlySeed(t *testing.T) {
	repo := NewRepository(nil)
	zero := int64(0)

	tests := []struct {
		name string
		seed TrackSeedInput
	}{
		{name: "title only", seed: TrackSeedInput{Title: "Xtal", ArtistDisplay: "Aphex Twin"}},
		{name: "non-positive track id", seed: TrackSeedInput{TrackID: &zero}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracks, err := repo.GetSimilarTracks(context.Background(), tt.seed, []int64{1, 2}, 10)
			if err != nil {
				t.Fatalf("GetSimilarTracks: unexpected error: %v", err)
			}
			if tracks == nil {
				t.Fatal("GetSimilarTracks returned nil, want a non-nil slice")
			}
			if len(tracks) != 0 {
				t.Errorf("len(tracks) = %d, want 0", len(tracks))
			}
		})
	}
}
