package track

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// uuidPattern is intentionally strict. Stored values are upstream data, and a
// malformed or zero MBID must never be emitted as a valid identifier.
var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const zeroUUID = "00000000-0000-0000-0000-000000000000"

// Service assembles the public metadata response from the repository rows. It
// owns the JSONB relation parsing, so the repository stays a plain read layer.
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

	releases := make([]ReleaseItem, 0, len(row.Releases))
	for _, release := range row.Releases {
		releases = append(releases, ReleaseItem{
			Title:  release.Title,
			Artist: nilIfBlank(release.Artist),
			MBID:   release.MBID,
		})
	}

	return &TrackMetadataResponse{
		ID:            row.Track.ID,
		MBID:          row.Track.MBID,
		AcoustID:      row.Track.AcoustID,
		Title:         row.Track.Title,
		ArtistDisplay: row.Track.ArtistDisplay,
		PrimaryAlbum:  row.Track.PrimaryAlbum,
		DurationMS:    int64(row.Track.DurationMS),
		ReleaseYear:   row.Track.ReleaseYear,
		Artists:       artists,
		Genres:        genres,
		Releases:      releases,
		ExternalLinks: links,
	}, nil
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
// never leak into the response.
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
