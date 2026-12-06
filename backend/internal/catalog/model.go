package catalog

import (
	"encoding/json"
	"time"
)

// Relation is one entry in a JSONB relations array, e.g.
// {"type": "free streaming", "url": "https://..."}. Both tracks and artists
// store a relations column in this shape.
type Relation struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// Track is one canonical song, keyed by its MusicBrainz recording MBID. It is
// the row the web UI renders and the Go matcher compares against its in-RAM
// index.
//
// Nullable columns are pointers so a NULL can round-trip through pgx without
// inventing sentinel values. primary_mbid is NOT NULL and therefore a plain
// string.
//
// AliasMBIDs, ReleasesSummary and Relations are NOT NULL with an empty-array
// default. Their zero values are not interchangeable with that default: a nil
// []string or nil json.RawMessage encodes as SQL NULL and will fail the
// constraint, so write paths must populate []string{}, '[]'::jsonb (or omit the
// column and let the default apply).
type Track struct {
	ID          int64  `json:"id"`
	PrimaryMBID string `json:"primary_mbid"`
	// AcoustID is acoustid_id, the AcoustID UUID for the canonical recording.
	AcoustID      *string  `json:"acoustid_id"`
	AcoustIDScore *float32 `json:"acoustid_score"`

	Title         string  `json:"title"`
	ArtistDisplay string  `json:"artist_display"`
	PrimaryAlbum  *string `json:"primary_album"`
	// DurationMS is milliseconds; duration_ms is INTEGER, so int32 is exact.
	DurationMS  int32  `json:"duration_ms"`
	ReleaseYear *int16 `json:"release_year"`

	// NormTitle and NormArtist are the normalized lookup keys used by the
	// exact-match index and the trigram indexes. They are persisted search
	// internals and never part of a response; DTOs are the wire format.
	NormTitle  string `json:"-"`
	NormArtist string `json:"-"`

	// AliasMBIDs holds alternative MusicBrainz recording MBIDs for the same
	// song. Stored as UUID[]; pgx maps it to []string directly.
	AliasMBIDs []string `json:"alias_mbids"`
	// ReleasesSummary is deliberately untyped: the release-summary JSON shape
	// is not finalized yet, so the API passes the JSONB through untouched.
	ReleasesSummary json.RawMessage `json:"releases_summary"`
	// Relations is the documented [{"type","url"}] link list.
	Relations []Relation `json:"relations"`

	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt has no database trigger; every UPDATE must set it explicitly.
	UpdatedAt time.Time `json:"updated_at"`
}

// TrackSeedInput identifies the track a recommendation request is seeded with.
// It is the domain form of the request body, not a wire type: the handler owns
// the camelCase JSON shape and maps into this struct.
//
// No field is individually mandatory. The catalog is not populated yet, so a
// seed may come from the web UI (TrackID of a known row), from an external
// plugin (title/artist metadata) or from a file fingerprint (AcoustID). The
// service requires at least one usable identifier rather than a specific one.
//
// TrackID is also used for self-exclusion: the recommended set must never echo
// the seed track back to the caller.
type TrackSeedInput struct {
	TrackID       *int64
	Title         string
	ArtistDisplay string
	PrimaryMBID   *string
	AcoustID      *string
	DurationMS    *int64
}

// VariantType is one of the variant_type values allowed by the schema comment.
// It has no CHECK constraint in the database, so the type is what keeps the
// set closed in Go. It maps to VARCHAR transparently.
type VariantType string

const (
	VariantPrimary      VariantType = "primary"
	VariantDuplicate    VariantType = "duplicate"
	VariantInstrumental VariantType = "instrumental"
	VariantLive         VariantType = "live"
	VariantRemix        VariantType = "remix"
	VariantOther        VariantType = "other"
)

// TrackRecordingVariant is an alternative recording of a canonical track at a
// different MBID: an instrumental, a live take, a remix, a duplicate upload.
//
// Unlike Track, both acoustid_id and acoustid_score are NOT NULL here, and
// duration_ms is nullable: a variant may not have a known length.
//
// Releases is JSONB with an empty-array default, so a nil json.RawMessage would
// encode as SQL NULL and violate the constraint on insert.
type TrackRecordingVariant struct {
	ID            int64  `json:"id"`
	TrackID       int64  `json:"track_id"`
	RecordingMBID string `json:"recording_mbid"`
	// AcoustID is the variant's acoustid_id UUID (NOT NULL in this table).
	AcoustID      string  `json:"acoustid_id"`
	AcoustIDScore float32 `json:"acoustid_score"`

	Title         string          `json:"title"`
	ArtistDisplay string          `json:"artist_display"`
	DurationMS    *int32          `json:"duration_ms"`
	VariantType   VariantType     `json:"variant_type"`
	Releases      json.RawMessage `json:"releases"`
}

// Artist is one canonical MusicBrainz artist. mbid is nullable: not every
// artist has a MusicBrainz identity, so unlike Track.PrimaryMBID it is a
// pointer.
//
// Relations is JSONB with an empty-array default (nil would insert SQL NULL).
type Artist struct {
	ID        int64      `json:"id"`
	MBID      *string    `json:"mbid"`
	Name      string     `json:"name"`
	SortName  *string    `json:"sort_name"`
	Relations []Relation `json:"relations"`
}

// TrackArtist is one ordered credit on a track. The primary key is
// (track_id, artist_id, position), so there is no surrogate id.
//
// Position preserves credit order and JoinPhrase is the literal text between
// artists ("feat.", "&", ...) as MusicBrainz reports it.
type TrackArtist struct {
	TrackID    int64  `json:"track_id"`
	ArtistID   int64  `json:"artist_id"`
	JoinPhrase string `json:"join_phrase"`
	Position   int16  `json:"position"`
}

// TrackEmbedding is one L2-normalized Discogs-EffNet vector for a track.
//
// VectorBlob is the raw little-endian IEEE 754 float16 payload (2,560 bytes for
// dim 1280). It stays as bytes: Go has no float16 primitive, and the producer
// already normalized the vector, so the API never needs to interpret it.
type TrackEmbedding struct {
	TrackID      int64  `json:"track_id"`
	ModelVersion int16  `json:"model_version"`
	Dim          int16  `json:"dim"`
	VectorBlob   []byte `json:"vector_blob"`
}
