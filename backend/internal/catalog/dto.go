package catalog

// Wire-format types for the catalog API. These are deliberately separate from
// the persistence models in model.go:
//
//   - The JSON keys are camelCase because the contract is defined in TypeScript
//     by the frontend/plugin consumers. Persistence models keep snake_case.
//   - IDs are int64 in Go but serialize as JSON strings ("id,string") because
//     JavaScript cannot represent a 64-bit integer losslessly.
//   - duration_ms is int32 in the database; the DTO widens it to int64 so the
//     wire type is stable if the schema is ever widened.
//
// Mappers (ToSummary/ToDetail) live in mock_repo.go and assemble the wire view,
// including the two fields with no complete source yet: matchConfidence is the
// matcher's relevance score and is hardcoded to 0.95 until that layer exists,
// and appearedInAlbums stays an empty slice until releases_summary is typed.

// AlbumAppearance is one entry of appearedInAlbums: a release the track was
// published on, as surfaced by the (currently untyped) releases_summary JSONB.
type AlbumAppearance struct {
	Title string `json:"title"`
	// ReleaseDate stays a string: MusicBrainz dates can be partial ("1997",
	// "1997-05"), so parsing into time.Time would lose information.
	ReleaseDate *string `json:"releaseDate,omitempty"`
	MBID        *string `json:"mbid,omitempty"`
}

// RelatedVariant is one entry of relatedVariants: a different recording of the
// same song. Score is the AcoustID confidence, a float32 in the database.
type RelatedVariant struct {
	RecordingMBID string  `json:"recordingMbid"`
	Title         string  `json:"title"`
	ArtistDisplay string  `json:"artistDisplay"`
	DurationMS    *int64  `json:"durationMs"`
	Score         float64 `json:"score"`
	// VariantType reuses the persistence-level closed set, so its JSON values
	// match the TypeScript union exactly.
	VariantType VariantType `json:"variantType"`
}

// TrackSummaryDTO is the list/search representation of a track.
//
// MatchConfidence has no database column: it is the relevance score produced by
// the matcher (exact, trigram, acoustid, embedding) and is populated by the
// service that assembles the DTO.
type TrackSummaryDTO struct {
	ID int64 `json:"id,string"`
	// PrimaryMBID is never NULL in the database, but the contract allows null
	// so a future non-MusicBrainz source does not break consumers.
	PrimaryMBID     *string `json:"primaryMbid"`
	Title           string  `json:"title"`
	ArtistDisplay   string  `json:"artistDisplay"`
	PrimaryAlbum    *string `json:"primaryAlbum"`
	DurationMS      int64   `json:"durationMs"`
	MatchConfidence float64 `json:"matchConfidence"`
}

// TrackSuggestionDTO is one typeahead result. It carries only what the search
// box renders ("title - artist") and the id needed to open the track.
type TrackSuggestionDTO struct {
	ID            int64  `json:"id,string"`
	Title         string `json:"title"`
	ArtistDisplay string `json:"artistDisplay"`
}

// GenreDTO is one genre tag of the catalog. Name is the stored "Group---Label"
// form, which is also the value the search accepts.
type GenreDTO struct {
	Name       string `json:"name"`
	Group      string `json:"group"`
	Label      string `json:"label"`
	TrackCount int    `json:"trackCount"`
}

// TrackDetailDTO is the single-track view. Embedding TrackSummaryDTO mirrors
// the TypeScript "extends" relationship: encoding/json promotes the embedded
// fields, so the JSON is flat.
//
// AliasMBIDs, AppearedInAlbums and RelatedVariants must be non-nil when built,
// so they encode as [] rather than null.
type TrackDetailDTO struct {
	TrackSummaryDTO

	AcoustID         *string           `json:"acoustidId"`
	AliasMBIDs       []string          `json:"aliasMbids"`
	AppearedInAlbums []AlbumAppearance `json:"appearedInAlbums"`
	RelatedVariants  []RelatedVariant  `json:"relatedVariants"`
}
