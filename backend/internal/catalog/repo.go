package catalog

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5/pgxpool"
)

// fallbackMatchConfidence is the placeholder relevance score attached to every
// fallback recommendation until the vector engine exists. The detail lookup
// keeps the 0.95 placeholder from the mappers: it is a direct read, not a
// matching operation.
const fallbackMatchConfidence = 0.85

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

// similarTracksFallbackQuery chooses a random page from the catalog, excluding
// the seed and every requested ID. ORDER BY random() is a full scan and sort,
// which is acceptable only because this is a temporary fallback for the missing
// vector engine.
//
// The COALESCE is load-bearing: pgx encodes a nil []int64 as SQL NULL, and
// `id = ANY(NULL)` matches nothing, which would silently empty every response.
// buildExcludedIDs already guarantees a non-nil slice; this is a second guard.
const similarTracksFallbackQuery = `
	SELECT id, primary_mbid, title, artist_display, primary_album, duration_ms
	FROM tracks
	WHERE NOT (id = ANY(COALESCE($1::bigint[], '{}'::bigint[])))
	ORDER BY random()
	LIMIT $2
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

// GetSimilarTracks returns a random page of the catalog, excluding the seed and
// excludeIDs. The seed's metadata is intentionally ignored: until the matcher
// and vector engine exist there is nothing to compare it against, so only a
// seed carrying its own TrackID can be excluded from the result.
//
// limit is normalized by the service; a non-positive value still returns an
// empty page here rather than an unbounded query, and an empty page is always
// a non-nil slice so it encodes as [].
func (r *PostgresRepository) GetSimilarTracks(ctx context.Context, seed TrackSeedInput, excludeIDs []int64, limit int) ([]TrackSummaryDTO, error) {
	if limit <= 0 {
		return []TrackSummaryDTO{}, nil
	}

	excluded := buildExcludedIDs(seed, excludeIDs)

	rows, err := r.pool.Query(ctx, similarTracksFallbackQuery, excluded, limit)
	if err != nil {
		return nil, fmt.Errorf("get similar tracks: %w", err)
	}
	defer rows.Close()

	tracks := make([]TrackSummaryDTO, 0, limit)
	for rows.Next() {
		var track Track
		if err := rows.Scan(
			&track.ID,
			&track.PrimaryMBID,
			&track.Title,
			&track.ArtistDisplay,
			&track.PrimaryAlbum,
			&track.DurationMS,
		); err != nil {
			return nil, fmt.Errorf("get similar tracks: scan row: %w", err)
		}

		tracks = append(tracks, toSimilarSummary(&track))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get similar tracks: %w", err)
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

// toSimilarSummary maps a fallback row onto the list view and replaces the
// mapper's placeholder with the fallback confidence.
func toSimilarSummary(track *Track) TrackSummaryDTO {
	summary := ToSummary(track)
	summary.MatchConfidence = fallbackMatchConfidence

	return summary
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
