package catalog

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// defaultSimilarTracksLimit applies when the client omits limit.
	defaultSimilarTracksLimit = 10
	// maxSimilarTracksLimit bounds a single page so one request cannot ask the
	// catalog for an unbounded slice.
	maxSimilarTracksLimit = 100
	// maxExcludedTracks bounds the exclusion list. The mock does not need it, but
	// the real query will, and rejecting here keeps the contract stable.
	maxExcludedTracks = 200

	defaultSuggestionsLimit = 8
	maxSuggestionsLimit     = 20
	defaultSearchLimit      = 20
	maxSearchLimit          = 50
	// maxSearchOffset stops paging from turning into a walk over the catalog.
	maxSearchOffset = 1000
	maxGenreRunes   = 100
	// maxSearchRunes and maxSearchWords bound the size of the search statement.
	maxSearchRunes = 100
	maxSearchWords = 8
)

// Service owns catalog policy: id and page-size validation, seed validation and
// the mapping of domain sentinels onto repository outcomes. It does not touch
// HTTP: the handler supplies the request context and translates errors.
type Service struct {
	tracks Repository
}

func NewService(tracks Repository) *Service {
	return &Service{tracks: tracks}
}

// GetTrackDetail returns one track. A non-positive id cannot match a row, so it
// is answered as a miss without a repository call.
func (s *Service) GetTrackDetail(ctx context.Context, id int64) (*TrackDetailDTO, error) {
	if id <= 0 {
		return nil, ErrTrackNotFound
	}

	return s.tracks.GetTrackDetail(ctx, id)
}

// SimilarTracks returns similar tracks for seed, excluding excludeIDs.
//
// limit is normalized here and never trusted as sent: 0 means "client omitted
// it" and becomes the default; anything outside 1..max is rejected rather than
// clamped, so a client asking for 500 learns it asked for too much instead of
// silently receiving 100.
func (s *Service) SimilarTracks(ctx context.Context, seed TrackSeedInput, excludeIDs []int64, limit int) ([]TrackSummaryDTO, error) {
	limit, err := normalizeSimilarTracksLimit(limit)
	if err != nil {
		return nil, err
	}

	if len(excludeIDs) > maxExcludedTracks {
		return nil, fmt.Errorf("%w: exclude_track_ids must contain at most %d entries", ErrInvalidInput, maxExcludedTracks)
	}

	if !seedIdentifiesTrack(seed) {
		return nil, fmt.Errorf("%w: seed must identify a track", ErrInvalidInput)
	}

	// Non-positive IDs cannot exist, so dropping them keeps the repository map
	// small without failing an otherwise valid request.
	excluded := make([]int64, 0, len(excludeIDs))
	for _, id := range excludeIDs {
		if id > 0 {
			excluded = append(excluded, id)
		}
	}

	tracks, err := s.tracks.GetSimilarTracks(ctx, seed, excluded, limit)
	if err != nil {
		return nil, err
	}

	// Keep the JSON contract stable: an empty page is [], never null.
	if tracks == nil {
		tracks = []TrackSummaryDTO{}
	}

	return tracks, nil
}

// RandomTrackID returns a track to start exploring from.
func (s *Service) RandomTrackID(ctx context.Context) (int64, error) {
	return s.tracks.RandomTrackID(ctx)
}

// ListGenres returns the genres in use, split into group and label.
func (s *Service) ListGenres(ctx context.Context) ([]GenreDTO, error) {
	genres, err := s.tracks.ListGenres(ctx)
	if err != nil {
		return nil, err
	}
	if genres == nil {
		genres = []GenreDTO{}
	}

	for i := range genres {
		group, label, found := strings.Cut(genres[i].Name, "---")
		if !found {
			group, label = "Other", genres[i].Name
		}
		genres[i].Group, genres[i].Label = group, label
	}

	return genres, nil
}

// SuggestTracks returns typeahead matches for query.
func (s *Service) SuggestTracks(ctx context.Context, query string, limit int) ([]TrackSuggestionDTO, error) {
	switch {
	case limit == 0:
		limit = defaultSuggestionsLimit
	case limit < 0 || limit > maxSuggestionsLimit:
		return nil, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxSuggestionsLimit)
	}

	return s.searchTracks(ctx, query, "", limit, 0)
}

// SearchTracks returns one page of the full result list, and whether a further
// page can be requested. genre is optional; an unknown one matches nothing.
func (s *Service) SearchTracks(ctx context.Context, query, genre string, limit, offset int) ([]TrackSuggestionDTO, bool, error) {
	switch {
	case limit == 0:
		limit = defaultSearchLimit
	case limit < 0 || limit > maxSearchLimit:
		return nil, false, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxSearchLimit)
	}
	if offset < 0 || offset > maxSearchOffset {
		return nil, false, fmt.Errorf("%w: offset must be between 0 and %d", ErrInvalidInput, maxSearchOffset)
	}

	// One row beyond the page answers "is there more?" without a count query.
	tracks, err := s.searchTracks(ctx, query, genre, limit+1, offset)
	if err != nil {
		return nil, false, err
	}

	hasMore := false
	if len(tracks) > limit {
		tracks = tracks[:limit]
		hasMore = offset+limit <= maxSearchOffset
	}

	return tracks, hasMore, nil
}

// searchTracks validates and normalizes query. A query with nothing searchable
// in it (blank, or punctuation only) is an empty page, not an error: it is an
// ordinary state of a search box. With a genre, a blank query lists the genre.
func (s *Service) searchTracks(ctx context.Context, query, genre string, limit, offset int) ([]TrackSuggestionDTO, error) {
	if utf8.RuneCountInString(query) > maxSearchRunes {
		return nil, fmt.Errorf("%w: q must be at most %d characters", ErrInvalidInput, maxSearchRunes)
	}

	if utf8.RuneCountInString(genre) > maxGenreRunes {
		return nil, fmt.Errorf("%w: genre must be at most %d characters", ErrInvalidInput, maxGenreRunes)
	}

	words := strings.Fields(normalizeText(query))
	if len(words) == 0 && (genre == "" || strings.TrimSpace(query) != "") {
		return []TrackSuggestionDTO{}, nil
	}
	if len(words) > maxSearchWords {
		words = words[:maxSearchWords]
	}

	tracks, err := s.tracks.SearchTracks(ctx, strings.Join(words, " "), genre, limit, offset)
	if err != nil {
		return nil, err
	}
	if tracks == nil {
		tracks = []TrackSuggestionDTO{}
	}

	return tracks, nil
}

// normalizeSimilarTracksLimit applies the default and the bounds.
func normalizeSimilarTracksLimit(limit int) (int, error) {
	switch {
	case limit == 0:
		return defaultSimilarTracksLimit, nil
	case limit < 0 || limit > maxSimilarTracksLimit:
		return 0, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxSimilarTracksLimit)
	default:
		return limit, nil
	}
}

// seedIdentifiesTrack reports whether the seed carries anything the matcher
// could use. A seed object that is present but empty is a client mistake, not a
// "recommend anything" request: answering it would make the endpoint look like
// a random-track feed.
func seedIdentifiesTrack(seed TrackSeedInput) bool {
	if seed.TrackID != nil && *seed.TrackID > 0 {
		return true
	}
	if strings.TrimSpace(seed.Title) != "" {
		return true
	}
	if seed.PrimaryMBID != nil && strings.TrimSpace(*seed.PrimaryMBID) != "" {
		return true
	}
	if seed.AcoustID != nil && strings.TrimSpace(*seed.AcoustID) != "" {
		return true
	}

	return false
}
