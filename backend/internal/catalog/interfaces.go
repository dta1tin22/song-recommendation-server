package catalog

import "context"

// Repository is the read contract for the music catalog.
//
// It deliberately returns wire DTOs rather than Track rows. The similar-track
// surface needs exactly the fields the DTOs carry, including the match
// confidence that has no database column, so mapping at the repository boundary
// keeps the service free of presentation concerns. A future pgx implementation
// can satisfy the same interface and reuse the ToSummary/ToDetail mappers.
//
// Lookups return ErrTrackNotFound for an id that matches no track. Any other
// error is an infrastructure failure and must not be disguised as a miss.
type Repository interface {
	// GetTrackDetail returns the single-track view. Every slice on the returned
	// DTO is non-nil, so it encodes as [] rather than null.
	GetTrackDetail(ctx context.Context, id int64) (*TrackDetailDTO, error)

	// GetSimilarTracks returns up to limit summaries, excluding every ID in
	// excludeIDs. The implementation must honor both: the service normalizes
	// limit before calling, and the caller uses exclusion to avoid repeating
	// tracks across pages. An empty result is an empty slice, never nil.
	GetSimilarTracks(ctx context.Context, seed TrackSeedInput, excludeIDs []int64, limit int) ([]TrackSummaryDTO, error)

	// ListGenres returns every genre that has at least one member track, ordered
	// by name, with Name and TrackCount set.
	ListGenres(ctx context.Context) ([]GenreDTO, error)

	// RandomTrackID returns the id of one track that has an embedding, so that
	// similar tracks can be listed for it. ErrTrackNotFound means there is none.
	RandomTrackID(ctx context.Context) (int64, error)

	// SearchTracks returns up to limit tracks, after skipping offset, in which every word of query
	// appears in the title or the artist, best match first. query is already
	// normalized and non-empty. Tracks that would display identically are
	// returned once.
	//
	// A non-empty genre keeps only that genre's members, ordered by its score
	// instead; query may then be empty.
	SearchTracks(ctx context.Context, query, genre string, limit, offset int) ([]TrackSuggestionDTO, error)
}
