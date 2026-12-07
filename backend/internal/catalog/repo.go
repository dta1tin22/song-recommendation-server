package catalog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

// trackDetailQuery selects the columns the detail mappers consume plus the
// columns of every recording variant. A track with N variants returns N rows;
// a track without variants returns one row whose variant columns are NULL.
//
// track_artists is deliberately not joined: tracks.artist_display is the
// canonical display string and TrackDetailDTO has no ordered-credit field, so
// the join would only multiply rows. It belongs in a later contract change.
const trackDetailQuery = `
	SELECT t.id, t.primary_mbid, t.acoustid_id, t.title, t.artist_display,
	       t.primary_album, t.duration_ms, t.alias_mbids,
	       v.recording_mbid, v.title, v.artist_display, v.duration_ms,
	       v.acoustid_score, v.variant_type
	FROM tracks t
	LEFT JOIN track_recording_variants v ON v.track_id = t.id
	WHERE t.id = $1
	ORDER BY v.id
`

// seedEmbeddingQuery resolves the seed track's L2-normalized embedding. The
// primary key of track_embeddings is (track_id, model_version), so a track can
// carry one vector per model version: the newest version wins, and its value is
// threaded into similarTracksQuery so seed and candidates are never compared
// across model versions.
const seedEmbeddingQuery = `
	SELECT model_version, embedding
	FROM track_embeddings
	WHERE track_id = $1
	ORDER BY model_version DESC
	LIMIT 1
`

// similarTracksQuery ranks the catalog by cosine distance to the seed vector.
//
// The seed embedding is a bind parameter rather than a CTE or scalar subquery:
// pgvector only uses the HNSW index when the ORDER BY distance is computed
// against a constant or a bound parameter, so a subquery here would silently
// degrade into a sequential scan plus sort.
//
// `<=>` is cosine distance, so ascending order is most-similar-first and the
// similarity score the API exposes is 1 - distance. The COALESCE is
// load-bearing: pgx encodes a nil []int64 as SQL NULL, and `id = ANY(NULL)`
// matches nothing, which would silently empty every response. buildExcludedIDs
// guarantees a non-nil slice; this is a second guard.
const similarTracksQuery = `
	SELECT t.id, t.primary_mbid, t.title, t.artist_display, t.primary_album,
	       t.duration_ms, 1 - (e.embedding <=> $2::halfvec) AS match_confidence
	FROM track_embeddings e
	JOIN tracks t ON t.id = e.track_id
	WHERE e.model_version = $3
	  AND NOT (e.track_id = ANY(COALESCE($1::bigint[], '{}'::bigint[])))
	ORDER BY e.embedding <=> $2::halfvec
	LIMIT $4
`

// setSearchBreadthQuery widens the HNSW candidate list for one transaction.
//
// An HNSW scan returns at most hnsw.ef_search rows (pgvector's default is 40),
// and WHERE filters apply after the scan, so the value must exceed the largest
// page (maxSimilarTracksLimit) with room for the excluded seed. SET LOCAL ends
// with the transaction, so pooled connections keep the default.
const setSearchBreadthQuery = `SET LOCAL hnsw.ef_search = 200`

// likeEscaper neutralizes LIKE wildcards. Normalized text keeps "_", which LIKE
// would otherwise read as "any character".
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// buildSearchQuery builds the suggestion statement for a normalized query. Each
// word gets its own predicate so the trigram indexes stay usable; only
// placeholder numbers are concatenated into the SQL, never user text.
//
// Ranking: exact title, then title prefix, then artist prefix, then any other
// match; shorter titles first within a tier. DISTINCT ON collapses rows that
// would render as the same "title - artist" line, keeping the oldest.
func buildSearchQuery(query string, limit, offset int) (string, []any) {
	prefix := likeEscaper.Replace(query) + "%"
	args := []any{query, prefix, limit, offset}

	var where []string
	for _, word := range strings.Fields(query) {
		args = append(args, "%"+likeEscaper.Replace(word)+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(norm_title LIKE $%d OR norm_artist LIKE $%d)", n, n))
	}

	return `
	SELECT id, title, artist_display
	FROM (
		SELECT DISTINCT ON (lower(title), lower(artist_display))
		       id, title, artist_display, norm_title, norm_artist
		FROM tracks
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY lower(title), lower(artist_display), id
	) matches
	ORDER BY CASE
	             WHEN norm_title = $1 THEN 0
	             WHEN norm_title LIKE $2 THEN 1
	             WHEN norm_artist LIKE $2 THEN 2
	             ELSE 3
	         END,
	         length(norm_title), norm_title, id
	LIMIT $3 OFFSET $4`, args
}

// A track belongs to a genre when it is the track's top tag or scores at least
// genreMinScore, so every tagged track has a genre while the long tail of weak
// predictions stays out. Only the track's latest model version counts, as on the
// track page.
const genreMinScore = 0.1

const latestGenreVersion = `g.model_version = (
		SELECT MAX(v.model_version) FROM track_genres v WHERE v.track_id = g.track_id
	)`

// listGenresQuery counts what the genre search would list: tracks that render as
// the same "title - artist" line count once. It reads the whole tag table, so the
// latest version is found with a window and duplicates are grouped away, which
// is about twice as fast as a correlated subquery with COUNT(DISTINCT).
const listGenresQuery = `
	SELECT genre, COUNT(*)
	FROM (
		SELECT g.genre
		FROM (
			SELECT track_id, genre, rank, score, model_version,
			       MAX(model_version) OVER (PARTITION BY track_id) AS latest
			FROM track_genres
		) g
		JOIN tracks t ON t.id = g.track_id
		WHERE g.model_version = g.latest
		  AND (g.rank = 1 OR g.score >= $1::real)
		GROUP BY g.genre, lower(t.title), lower(t.artist_display)
	) members
	GROUP BY genre
	ORDER BY genre
`

// buildGenreSearchQuery lists a genre's members, best score first. A non-empty
// normalized query narrows them with the same word predicates as the text
// search.
func buildGenreSearchQuery(genre, query string, limit, offset int) (string, []any) {
	args := []any{genre, genreMinScore, limit, offset}

	var words strings.Builder
	for _, word := range strings.Fields(query) {
		args = append(args, "%"+likeEscaper.Replace(word)+"%")
		n := len(args)
		fmt.Fprintf(&words, " AND (t.norm_title LIKE $%d OR t.norm_artist LIKE $%d)", n, n)
	}

	return `
	SELECT id, title, artist_display
	FROM (
		SELECT DISTINCT ON (lower(t.title), lower(t.artist_display))
		       t.id, t.title, t.artist_display, g.score
		FROM track_genres g
		JOIN tracks t ON t.id = g.track_id
		WHERE g.genre = $1
		  AND (g.rank = 1 OR g.score >= $2::real)
		  AND ` + latestGenreVersion + words.String() + `
		ORDER BY lower(t.title), lower(t.artist_display), g.score DESC, t.id
	) matches
	ORDER BY score DESC, id
	LIMIT $3 OFFSET $4`, args
}

// randomTrackQuery sorts the whole table, which costs a few milliseconds at the
// current catalog size (about 12,500 tracks). Revisit if it grows by orders of
// magnitude.
const randomTrackQuery = `
	SELECT t.id
	FROM tracks t
	WHERE EXISTS (SELECT 1 FROM track_embeddings e WHERE e.track_id = t.id)
	ORDER BY random()
	LIMIT 1
`

// PostgresRepository is the pgx-backed Repository. It is read-only: catalog
// writes belong to the (not yet built) upload/indexing pipeline.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

var _ Repository = (*PostgresRepository)(nil)

// GetTrackDetail returns one track with its recording variants.
//
// A non-positive id cannot match a row, so it is answered as a miss without a
// query. A missing track is ErrTrackNotFound; every other failure is wrapped so
// infrastructure problems are never disguised as a 404.
func (r *PostgresRepository) GetTrackDetail(ctx context.Context, id int64) (*TrackDetailDTO, error) {
	if id <= 0 {
		return nil, ErrTrackNotFound
	}

	rows, err := r.pool.Query(ctx, trackDetailQuery, id)
	if err != nil {
		return nil, fmt.Errorf("get track detail: %w", err)
	}
	defer rows.Close()

	var track Track
	var detail *TrackDetailDTO

	for rows.Next() {
		// The variant columns are nullable here for one reason only: the LEFT
		// JOIN produces an all-NULL variant when the track has none.
		var (
			variantRecordingMBID *string
			variantTitle         *string
			variantArtist        *string
			variantDurationMS    *int32
			variantScore         *float32
			variantType          *string
		)

		if err := rows.Scan(
			&track.ID,
			&track.PrimaryMBID,
			&track.AcoustID,
			&track.Title,
			&track.ArtistDisplay,
			&track.PrimaryAlbum,
			&track.DurationMS,
			&track.AliasMBIDs,
			&variantRecordingMBID,
			&variantTitle,
			&variantArtist,
			&variantDurationMS,
			&variantScore,
			&variantType,
		); err != nil {
			return nil, fmt.Errorf("get track detail: scan row: %w", err)
		}

		if detail == nil {
			detail = ToDetail(&track)
		}

		// recording_mbid is NOT NULL in track_recording_variants, so a NULL
		// here unambiguously means "this track has no variants".
		if variantRecordingMBID == nil {
			continue
		}

		variant := RelatedVariant{
			RecordingMBID: *variantRecordingMBID,
			Title:         stringOrEmpty(variantTitle),
			ArtistDisplay: stringOrEmpty(variantArtist),
			Score:         roundVariantScore(variantScore),
			VariantType:   VariantType(stringOrEmpty(variantType)),
		}
		if variantDurationMS != nil {
			duration := int64(*variantDurationMS)
			variant.DurationMS = &duration
		}

		detail.RelatedVariants = append(detail.RelatedVariants, variant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get track detail: %w", err)
	}

	if detail == nil {
		return nil, ErrTrackNotFound
	}

	return detail, nil
}

// GetSimilarTracks returns up to limit tracks ordered by cosine similarity to
// the seed's embedding, excluding the seed itself and excludeIDs.
//
// Only a seed carrying a TrackID can be answered: embeddings are indexed per
// track, so a metadata-only seed (the external-plugin form) has nothing to
// compare against and gets an empty page. That is deliberately not a random
// page, which would look like a recommendation without being one.
//
// A seed TrackID that matches no row, or a track that has no embedding yet, is
// ErrTrackNotFound: from the caller's side both mean "unknown seed". Every other
// failure is wrapped so infrastructure problems are never disguised as a miss.
//
// limit is normalized by the service; a non-positive value still returns an
// empty page here rather than an unbounded query, and an empty page is always
// a non-nil slice so it encodes as [].
func (r *PostgresRepository) GetSimilarTracks(ctx context.Context, seed TrackSeedInput, excludeIDs []int64, limit int) ([]TrackSummaryDTO, error) {
	if limit <= 0 {
		return []TrackSummaryDTO{}, nil
	}

	if seed.TrackID == nil || *seed.TrackID <= 0 {
		return []TrackSummaryDTO{}, nil
	}

	var (
		modelVersion int16
		embedding    pgvector.HalfVector
	)
	if err := r.pool.QueryRow(ctx, seedEmbeddingQuery, *seed.TrackID).Scan(&modelVersion, &embedding); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTrackNotFound
		}

		return nil, fmt.Errorf("get similar tracks: resolve seed embedding: %w", err)
	}

	excluded := buildExcludedIDs(seed, excludeIDs)

	// The transaction only scopes the SET LOCAL; nothing is written, so it is
	// always rolled back.
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("get similar tracks: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, setSearchBreadthQuery); err != nil {
		return nil, fmt.Errorf("get similar tracks: set search breadth: %w", err)
	}

	rows, err := tx.Query(ctx, similarTracksQuery, excluded, embedding, modelVersion, limit)
	if err != nil {
		return nil, fmt.Errorf("get similar tracks: %w", err)
	}
	defer rows.Close()

	tracks := make([]TrackSummaryDTO, 0, limit)
	for rows.Next() {
		var (
			track      Track
			similarity float64
		)
		if err := rows.Scan(
			&track.ID,
			&track.PrimaryMBID,
			&track.Title,
			&track.ArtistDisplay,
			&track.PrimaryAlbum,
			&track.DurationMS,
			&similarity,
		); err != nil {
			return nil, fmt.Errorf("get similar tracks: scan row: %w", err)
		}

		summary := ToSummary(&track)
		summary.MatchConfidence = normalizeMatchConfidence(similarity)
		tracks = append(tracks, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get similar tracks: %w", err)
	}

	return tracks, nil
}

// ListGenres returns the genres in use with their track counts.
func (r *PostgresRepository) ListGenres(ctx context.Context) ([]GenreDTO, error) {
	rows, err := r.pool.Query(ctx, listGenresQuery, genreMinScore)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}
	defer rows.Close()

	genres := []GenreDTO{}
	for rows.Next() {
		var genre GenreDTO
		if err := rows.Scan(&genre.Name, &genre.TrackCount); err != nil {
			return nil, fmt.Errorf("list genres: scan row: %w", err)
		}
		genres = append(genres, genre)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}

	return genres, nil
}

// RandomTrackID picks one track uniformly among those with an embedding.
func (r *PostgresRepository) RandomTrackID(ctx context.Context) (int64, error) {
	var id int64
	if err := r.pool.QueryRow(ctx, randomTrackQuery).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrTrackNotFound
		}

		return 0, fmt.Errorf("random track: %w", err)
	}

	return id, nil
}

// SearchTracks returns one page of matches for a normalized query.
func (r *PostgresRepository) SearchTracks(ctx context.Context, query, genre string, limit, offset int) ([]TrackSuggestionDTO, error) {
	if (query == "" && genre == "") || limit <= 0 {
		return []TrackSuggestionDTO{}, nil
	}

	var (
		sql  string
		args []any
	)
	if genre == "" {
		sql, args = buildSearchQuery(query, limit, offset)
	} else {
		sql, args = buildGenreSearchQuery(genre, query, limit, offset)
	}
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("search tracks: %w", err)
	}
	defer rows.Close()

	tracks := make([]TrackSuggestionDTO, 0, limit)
	for rows.Next() {
		var track TrackSuggestionDTO
		if err := rows.Scan(&track.ID, &track.Title, &track.ArtistDisplay); err != nil {
			return nil, fmt.Errorf("search tracks: scan row: %w", err)
		}
		tracks = append(tracks, track)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search tracks: %w", err)
	}

	return tracks, nil
}

// buildExcludedIDs merges the caller's exclusion list with a seed TrackID into
// a non-nil, de-duplicated, positive-only slice. Dropping non-positive IDs
// keeps the SQL parameter small and cannot change the result: no row has such
// an id. The non-nil guarantee matters because a nil slice would be sent as
// NULL and match nothing in the ANY() predicate.
func buildExcludedIDs(seed TrackSeedInput, excludeIDs []int64) []int64 {
	excluded := make([]int64, 0, len(excludeIDs)+1)
	seen := make(map[int64]struct{}, len(excludeIDs)+1)

	add := func(id int64) {
		if id <= 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		excluded = append(excluded, id)
	}

	for _, id := range excludeIDs {
		add(id)
	}
	if seed.TrackID != nil {
		add(*seed.TrackID)
	}

	return excluded
}

// normalizeMatchConfidence clamps a cosine similarity to the contract's 0..1
// range and rounds it to four decimals.
//
// The clamp is defensive, not cosmetic: the vectors are half precision, so a
// near-identical pair can score 1.0001 and a near-orthogonal one -0.0002, while
// the contract declares matchConfidence as minimum 0 / maximum 1. Four decimals
// keeps distinct neighbours distinct; two would collapse them.
func normalizeMatchConfidence(similarity float64) float64 {
	clamped := math.Max(0, math.Min(1, similarity))

	return math.Round(clamped*10000) / 10000
}

// stringOrEmpty and roundVariantScore keep the variant assembly free of nil
// checks that only protect against a schema regression: the columns they read
// are NOT NULL whenever recording_mbid is present.
func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

// roundVariantScore rounds the database's REAL confidence to two decimal places
// at the DTO boundary. Widening float32 to float64 otherwise exposes the binary
// approximation (0.88 becomes 0.8799999952316284), while the contract's
// examples are two-decimal values.
func roundVariantScore(value *float32) float64 {
	if value == nil {
		return 0
	}

	return math.Round(float64(*value)*100) / 100
}
