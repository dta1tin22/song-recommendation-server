package track

// Wire types for GET /api/v1/tracks/{id}. They mirror the TrackMetadataResponse
// schema in contracts/openapi.yaml exactly: snake_case keys, JSON numbers for
// IDs, nullable scalars as pointers, and slices that are always non-nil so they
// encode as [] rather than null.
//
// These are deliberately separate from the persistence rows in model.go. Only
// fields named by the contract are here; upstream columns such as primary_mbid,
// alias_mbids, norm_title, norm_artist, model_version and timestamps have no
// representation on the wire.

// TrackMetadataResponse is the complete public metadata view of one track.
type TrackMetadataResponse struct {
	ID            int64          `json:"id"`
	MBID          string         `json:"mbid"`
	AcoustID      *string        `json:"acoustid_id"`
	AcoustIDScore *float32       `json:"acoustid_score"`
	Title         string         `json:"title"`
	ArtistDisplay string         `json:"artist_display"`
	PrimaryAlbum  *string        `json:"primary_album"`
	DurationMS    int64          `json:"duration_ms"`
	ReleaseYear   *int16         `json:"release_year"`
	CoverURL      *string        `json:"cover_url"`
	Artists       []ArtistCredit `json:"artists"`
	Genres        []GenreTag     `json:"genres"`
	Releases      []ReleaseItem  `json:"releases"`
	ExternalLinks []ExternalLink `json:"external_links"`
}

// ArtistCredit is one ordered credit on the track.
type ArtistCredit struct {
	ID         int64   `json:"id"`
	MBID       *string `json:"mbid"`
	Name       string  `json:"name"`
	SortName   *string `json:"sort_name"`
	JoinPhrase string  `json:"join_phrase"`
	Position   int16   `json:"position"`
}

// GenreTag is one genre from the latest model version for the track.
type GenreTag struct {
	Rank  int16   `json:"rank"`
	Genre string  `json:"genre"`
	Score float32 `json:"score"`
}

// ReleaseItem is one release as stored in a release-summary JSONB array.
// Upstream entries may carry only title and date, or the richer release fields.
type ReleaseItem struct {
	Title            string  `json:"title"`
	Date             *string `json:"date"`
	MBID             *string `json:"mbid"`
	Status           *string `json:"status"`
	Country          *string `json:"country"`
	ReleaseGroupMBID *string `json:"release_group_mbid"`
}

// ExternalLink is one streamable or purchasable URL from the track's relations.
type ExternalLink struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}
