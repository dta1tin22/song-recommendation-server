package track

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

const (
	// Cover Art Archive thumbnail size for the track-level release.
	trackCoverSize = 500
)

const coverArtBaseURL = "https://coverartarchive.org"

// uuidPattern is intentionally strict. Stored JSON is upstream data, and a
// malformed or zero MBID must never be interpolated into a URL.
var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const zeroUUID = "00000000-0000-0000-0000-000000000000"

// Service assembles the public metadata response from the repository rows. It
// owns the JSONB release parsing and Cover Art Archive URL resolution, so the
// repository stays a plain read layer.
type Service struct {
	tracks Repository
}

func NewService(tracks Repository) *Service {
	return &Service{tracks: tracks}
}

// GetTrackMetadata returns one track. A non-positive id cannot match a row and
// is answered as a miss without a repository call.
func (s *Service) GetTrackMetadata(ctx context.Context, id int64) (*TrackMetadataResponse, error) {
	if id <= 0 {
		return nil, ErrTrackNotFound
	}

	row, err := s.tracks.GetTrackMetadata(ctx, id)
	if err != nil {
		return nil, err
	}

	return buildTrackMetadata(row)
}

// buildTrackMetadata maps persistence rows onto the wire type. Every slice is
// created with make, so an empty relation encodes as [] rather than null.
func buildTrackMetadata(row *TrackMetadataRow) (*TrackMetadataResponse, error) {
	releases, err := parseReleases(row.Track.ReleasesSummary)
	if err != nil {
		return nil, fmt.Errorf("parse track releases: %w", err)
	}

	links, err := parseExternalLinks(row.Track.Relations)
	if err != nil {
		return nil, fmt.Errorf("parse track relations: %w", err)
	}

	artists := make([]ArtistCredit, 0, len(row.Artists))
	for _, artist := range row.Artists {
		artists = append(artists, ArtistCredit{
			ID:         artist.ID,
			MBID:       validUUIDPtr(artist.MBID),
			Name:       artist.Name,
			SortName:   nilIfBlank(artist.SortName),
			JoinPhrase: artist.JoinPhrase,
			Position:   artist.Position,
		})
	}

	genres := make([]GenreTag, 0, len(row.Genres))
	for _, genre := range row.Genres {
		genres = append(genres, GenreTag{
			Rank:  genre.Rank,
			Genre: genre.Genre,
			Score: genre.Score,
		})
	}

	return &TrackMetadataResponse{
		ID:            row.Track.ID,
		MBID:          row.Track.MBID,
		AcoustID:      row.Track.AcoustID,
		AcoustIDScore: row.Track.AcoustIDScore,
		Title:         row.Track.Title,
		ArtistDisplay: row.Track.ArtistDisplay,
		PrimaryAlbum:  row.Track.PrimaryAlbum,
		DurationMS:    int64(row.Track.DurationMS),
		ReleaseYear:   row.Track.ReleaseYear,
		CoverURL:      resolveCoverURL(releases, trackCoverSize),
		Artists:       artists,
		Genres:        genres,
		Releases:      toReleaseItems(releases),
		ExternalLinks: links,
	}, nil
}

// releaseJSON is the stored shape of one release-summary entry. Some upstream
// rows carry only title/date; richer rows also carry mbid, status, country and
// release_group_mbid. Both release_mbid and mbid are accepted so the resolver
// works with either upstream spelling.
type releaseJSON struct {
	Title            string  `json:"title"`
	Date             *string `json:"date"`
	MBID             *string `json:"mbid"`
	ReleaseMBID      *string `json:"release_mbid"`
	ReleaseGroupMBID *string `json:"release_group_mbid"`
	Status           *string `json:"status"`
	Country          *string `json:"country"`
}

func parseReleases(raw json.RawMessage) ([]releaseJSON, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return []releaseJSON{}, nil
	}

	var releases []releaseJSON
	if err := json.Unmarshal(raw, &releases); err != nil {
		return nil, err
	}

	return releases, nil
}

func toReleaseItems(releases []releaseJSON) []ReleaseItem {
	items := make([]ReleaseItem, 0, len(releases))
	for _, release := range releases {
		items = append(items, ReleaseItem{
			Title:            release.Title,
			Date:             nilIfBlank(release.Date),
			MBID:             releaseMBID(release),
			Status:           nilIfBlank(release.Status),
			Country:          nilIfBlank(release.Country),
			ReleaseGroupMBID: validUUIDPtr(release.ReleaseGroupMBID),
		})
	}

	return items
}

func parseExternalLinks(raw json.RawMessage) ([]ExternalLink, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return []ExternalLink{}, nil
	}

	var links []ExternalLink
	if err := json.Unmarshal(raw, &links); err != nil {
		return nil, err
	}
	if links == nil {
		links = []ExternalLink{}
	}

	return links, nil
}

// resolveCoverURL returns the first usable Cover Art Archive URL. A release MBID
// is preferred; a release-group MBID is the fallback when the release MBID is
// missing or malformed. No network request is made: the URL is constructed.
func resolveCoverURL(releases []releaseJSON, size int) *string {
	for _, release := range releases {
		if mbid := releaseMBID(release); mbid != nil {
			url := fmt.Sprintf("%s/release/%s/front-%d", coverArtBaseURL, *mbid, size)
			return &url
		}

		if mbid, ok := validUUIDValue(release.ReleaseGroupMBID); ok {
			url := fmt.Sprintf("%s/release-group/%s/front-%d", coverArtBaseURL, mbid, size)
			return &url
		}
	}

	return nil
}

// releaseMBID accepts either upstream spelling and returns the first valid
// release UUID. An invalid release_mbid does not hide a valid mbid.
func releaseMBID(release releaseJSON) *string {
	if mbid := validUUIDPtr(release.ReleaseMBID); mbid != nil {
		return mbid
	}

	return validUUIDPtr(release.MBID)
}

// nilIfBlank keeps an absent or empty stored string as JSON null instead of
// emitting an empty string for an optional contract field.
func nilIfBlank(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}

	return value
}

// validUUIDPtr returns a pointer to a trimmed UUID, or nil for a missing,
// malformed or all-zero value. The zero UUID is treated as absent so it can
// never leak into the response or a Cover Art URL.
func validUUIDPtr(value *string) *string {
	trimmed, ok := validUUIDValue(value)
	if !ok {
		return nil
	}

	return &trimmed
}

func validUUIDValue(value *string) (string, bool) {
	if value == nil {
		return "", false
	}

	trimmed := strings.TrimSpace(*value)
	if !uuidPattern.MatchString(trimmed) || strings.EqualFold(trimmed, zeroUUID) {
		return "", false
	}

	return trimmed, true
}
