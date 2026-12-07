package track

import "encoding/json"

// Persistence rows read by the repository. They are internal: the wire types in
// dto.go are built from these in the service, so a column added to a table can
// never appear in a response by accident.

// TrackRow is the tracks row for one id.
type TrackRow struct {
	ID              int64
	MBID            string
	AcoustID        *string
	AcoustIDScore   *float32
	Title           string
	ArtistDisplay   string
	PrimaryAlbum    *string
	DurationMS      int32
	ReleaseYear     *int16
	ReleasesSummary json.RawMessage
	Relations       json.RawMessage
}

// ArtistRow is one ordered artist credit.
type ArtistRow struct {
	ID         int64
	MBID       *string
	Name       string
	SortName   *string
	JoinPhrase string
	Position   int16
}

// GenreRow is one genre from the track's latest model version.
type GenreRow struct {
	Rank  int16
	Genre string
	Score float32
}

// TrackMetadataRow bundles the focused query results for one track.
type TrackMetadataRow struct {
	Track   TrackRow
	Artists []ArtistRow
	Genres  []GenreRow
}
