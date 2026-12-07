package catalog

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"strings"
)

// matchConfidencePlaceholder is the relevance score attached to every summary
// until the matcher exists. The real value is produced by the
// recommendation/matcher layer (exact, trigram, AcoustID, embedding); it has no
// database column, which is why it is assembled here rather than read by the
// repository.
const matchConfidencePlaceholder = 0.95

// mockTracks is the hardcoded catalog served until the upload/indexing pipeline
// lands. IDs are 1..3 so a client can exercise every path with a literal value,
// and the MBIDs are obviously synthetic UUIDs rather than real MusicBrainz
// identifiers.
var mockTracks = []*Track{
	{
		ID:              1,
		PrimaryMBID:     "11111111-1111-4111-8111-111111111111",
		AcoustID:        ptr("a1111111-1111-4111-8111-111111111111"),
		AcoustIDScore:   f32ptr(0.97),
		Title:           "Xtal",
		ArtistDisplay:   "Aphex Twin",
		PrimaryAlbum:    ptr("Selected Ambient Works 85-92"),
		DurationMS:      293000,
		ReleaseYear:     i16ptr(1992),
		NormTitle:       "xtal",
		NormArtist:      "aphex twin",
		AliasMBIDs:      []string{"aaaa1111-1111-4111-8111-111111111111"},
		ReleasesSummary: json.RawMessage(`[]`),
		Relations:       []Relation{},
	},
	{
		ID:              2,
		PrimaryMBID:     "22222222-2222-4222-8222-222222222222",
		AcoustID:        ptr("a2222222-2222-4222-8222-222222222222"),
		AcoustIDScore:   f32ptr(0.93),
		Title:           "Windowlicker",
		ArtistDisplay:   "Aphex Twin",
		PrimaryAlbum:    ptr("Windowlicker"),
		DurationMS:      363000,
		ReleaseYear:     i16ptr(1999),
		NormTitle:       "windowlicker",
		NormArtist:      "aphex twin",
		AliasMBIDs:      []string{},
		ReleasesSummary: json.RawMessage(`[]`),
		Relations:       []Relation{},
	},
	{
		ID:              3,
		PrimaryMBID:     "33333333-3333-4333-8333-333333333333",
		AcoustID:        ptr("a3333333-3333-4333-8333-333333333333"),
		AcoustIDScore:   f32ptr(0.91),
		Title:           "Roygbiv",
		ArtistDisplay:   "Boards of Canada",
		PrimaryAlbum:    ptr("Music Has the Right to Children"),
		DurationMS:      151000,
		ReleaseYear:     i16ptr(1998),
		NormTitle:       "roygbiv",
		NormArtist:      "boards of canada",
		AliasMBIDs:      []string{},
		ReleasesSummary: json.RawMessage(`[]`),
		Relations:       []Relation{},
	},
}

// MockRepository is the in-memory Repository used until a real catalog exists.
// It holds no mutable state and is therefore safe for concurrent use.
type MockRepository struct{}

func NewMockRepository() *MockRepository {
	return &MockRepository{}
}

var _ Repository = (*MockRepository)(nil)

// GetTrackDetail returns the mock track for id, or ErrTrackNotFound.
func (r *MockRepository) GetTrackDetail(_ context.Context, id int64) (*TrackDetailDTO, error) {
	for _, track := range mockTracks {
		if track.ID == id {
			return ToDetail(track), nil
		}
	}

	return nil, ErrTrackNotFound
}

// GetSimilarTracks returns the mock catalog minus the excluded IDs, truncated
// to limit. The seed's metadata is ignored (there is no similarity model yet),
// but a seed carrying its own TrackID is never recommended back: the seed ID is
// added to the exclusion set before filtering.
//
// The result is ordered by ascending ID, which keeps pagination stable for the
// client while the mock is in use.
func (r *MockRepository) GetSimilarTracks(_ context.Context, seed TrackSeedInput, excludeIDs []int64, limit int) ([]TrackSummaryDTO, error) {
	if limit <= 0 {
		return []TrackSummaryDTO{}, nil
	}

	excluded := make(map[int64]struct{}, len(excludeIDs)+1)
	for _, id := range excludeIDs {
		excluded[id] = struct{}{}
	}
	if seed.TrackID != nil {
		excluded[*seed.TrackID] = struct{}{}
	}

	tracks := make([]TrackSummaryDTO, 0, len(mockTracks))
	for _, track := range mockTracks {
		if _, skip := excluded[track.ID]; skip {
			continue
		}

		tracks = append(tracks, ToSummary(track))
		if len(tracks) == limit {
			break
		}
	}

	return tracks, nil
}

// ListGenres returns a fixed pair: the mock tracks carry no tags.
func (r *MockRepository) ListGenres(_ context.Context) ([]GenreDTO, error) {
	return []GenreDTO{
		{Name: "Electronic---Ambient", TrackCount: 2},
		{Name: "Electronic---IDM", TrackCount: 1},
	}, nil
}

// RandomTrackID picks one of the mock tracks.
func (r *MockRepository) RandomTrackID(_ context.Context) (int64, error) {
	return mockTracks[rand.IntN(len(mockTracks))].ID, nil
}

// SearchTracks matches every word of query against the mock titles and artists,
// in catalog order.
func (r *MockRepository) SearchTracks(_ context.Context, query, genre string, limit, offset int) ([]TrackSuggestionDTO, error) {
	tracks := []TrackSuggestionDTO{}
	// The mock tracks carry no tags, so no genre has members.
	if genre != "" {
		return tracks, nil
	}
	for _, track := range mockTracks {
		if len(tracks) >= limit {
			break
		}

		matched := true
		for _, word := range strings.Fields(query) {
			if !strings.Contains(track.NormTitle, word) && !strings.Contains(track.NormArtist, word) {
				matched = false
				break
			}
		}
		if matched && offset > 0 {
			offset--
		} else if matched {
			tracks = append(tracks, TrackSuggestionDTO{ID: track.ID, Title: track.Title, ArtistDisplay: track.ArtistDisplay})
		}
	}

	return tracks, nil
}

// ToSummary maps a Track row onto the list representation. MatchConfidence is
// the placeholder score: it is a matcher output, not a column.
func ToSummary(track *Track) TrackSummaryDTO {
	summary := TrackSummaryDTO{
		ID:              track.ID,
		Title:           track.Title,
		ArtistDisplay:   track.ArtistDisplay,
		PrimaryAlbum:    track.PrimaryAlbum,
		DurationMS:      int64(track.DurationMS),
		MatchConfidence: matchConfidencePlaceholder,
	}

	// Track.PrimaryMBID is a plain string (NOT NULL); the DTO allows null for a
	// future non-MusicBrainz source, so it has to be lifted to a pointer.
	primaryMBID := track.PrimaryMBID
	summary.PrimaryMBID = &primaryMBID

	return summary
}

// ToDetail maps a Track row onto the single-track representation.
//
// Every slice is built non-nil so the JSON contract always shows [] instead of
// null. AppearedInAlbums stays empty until releases_summary is typed and
// parsed; RelatedVariants stays empty until variants are joined into the view.
func ToDetail(track *Track) *TrackDetailDTO {
	// Copy the aliases: MockRepository hands out the same mockTracks rows to
	// every caller, so a shared backing array would let one response mutate the
	// catalog.
	aliasMBIDs := make([]string, len(track.AliasMBIDs))
	copy(aliasMBIDs, track.AliasMBIDs)

	var acoustID *string
	if track.AcoustID != nil {
		value := *track.AcoustID
		acoustID = &value
	}

	return &TrackDetailDTO{
		TrackSummaryDTO:  ToSummary(track),
		AcoustID:         acoustID,
		AliasMBIDs:       aliasMBIDs,
		AppearedInAlbums: []AlbumAppearance{},
		RelatedVariants:  []RelatedVariant{},
	}
}

// The helpers below build the optional fields of the hardcoded rows. Their
// addresses escape into the package-level slice, which Go permits and which
// keeps the literals readable.

func ptr(value string) *string {
	return &value
}

func f32ptr(value float32) *float32 {
	return &value
}

func i16ptr(value int16) *int16 {
	return &value
}
