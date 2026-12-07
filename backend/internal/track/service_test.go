package track

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

const (
	releaseUUID      = "e4fa83b3-0a6d-47a0-8c56-243017044f5c"
	releaseGroupUUID = "69a9e1b5-2bd6-45b7-9a66-f530ff11c4f4"
)

func strPtr(value string) *string {
	return &value
}

func TestBuildTrackMetadataEmptySlices(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:            1,
			MBID:          releaseUUID,
			Title:         "Track",
			ArtistDisplay: "Artist",
			DurationMS:    152000,
			Relations:     json.RawMessage(`[]`),
		},
	}

	got, err := buildTrackMetadata(row)
	if err != nil {
		t.Fatalf("buildTrackMetadata: unexpected error: %v", err)
	}

	if got.Artists == nil || got.Genres == nil || got.Releases == nil || got.ExternalLinks == nil {
		t.Fatalf("response has a nil slice: %+v", got)
	}
	if len(got.Artists) != 0 || len(got.Genres) != 0 || len(got.Releases) != 0 || len(got.ExternalLinks) != 0 {
		t.Fatalf("response slices are not empty: %+v", got)
	}
}

func TestBuildTrackMetadataMapsReleasesAndLinks(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:            1,
			MBID:          releaseUUID,
			Title:         "Track",
			ArtistDisplay: "Artist",
			DurationMS:    152000,
			Relations:     json.RawMessage(`[{"type":"free streaming","url":"https://example.com/track"}]`),
		},
		Artists: []ArtistRow{{
			ID:         1,
			MBID:       strPtr(releaseGroupUUID),
			Name:       "Artist",
			JoinPhrase: "&",
			Position:   1,
		}},
		Genres: []GenreRow{{Rank: 1, Genre: "Rock", Score: 0.9}},
		Releases: []ReleaseRow{
			{Title: "Album", Artist: strPtr("Release Artist"), MBID: releaseUUID},
			{Title: "Compilation", Artist: nil, MBID: releaseGroupUUID},
		},
	}

	got, err := buildTrackMetadata(row)
	if err != nil {
		t.Fatalf("buildTrackMetadata: unexpected error: %v", err)
	}

	if len(got.Releases) != 2 {
		t.Fatalf("len(Releases) = %d, want 2", len(got.Releases))
	}
	first := got.Releases[0]
	if first.Title != "Album" || first.MBID != releaseUUID {
		t.Errorf("first release = %+v, want the stored release", first)
	}
	if first.Artist == nil || *first.Artist != "Release Artist" {
		t.Errorf("first release artist = %v, want Release Artist", first.Artist)
	}
	second := got.Releases[1]
	if second.Artist != nil {
		t.Errorf("second release artist = %q, want nil for a missing artist", *second.Artist)
	}

	if len(got.ExternalLinks) != 1 || got.ExternalLinks[0].Type != "free streaming" {
		t.Errorf("ExternalLinks = %+v, want the stored relation", got.ExternalLinks)
	}
}

func TestBuildTrackMetadataHidesZeroMBIDs(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:            1,
			MBID:          releaseUUID,
			Title:         "Track",
			ArtistDisplay: "Artist",
			DurationMS:    152000,
			Relations:     json.RawMessage(`[]`),
		},
		Artists: []ArtistRow{{ID: 1, MBID: strPtr(zeroUUID), Name: "Artist"}},
	}

	got, err := buildTrackMetadata(row)
	if err != nil {
		t.Fatalf("buildTrackMetadata: unexpected error: %v", err)
	}

	if len(got.Artists) != 1 {
		t.Fatalf("len(Artists) = %d, want 1", len(got.Artists))
	}
	if got.Artists[0].MBID != nil {
		t.Errorf("artist MBID = %q, want nil for the zero UUID", *got.Artists[0].MBID)
	}
}

func TestBuildTrackMetadataRejectsMalformedRelations(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:        1,
			Relations: json.RawMessage(`{"not":"an array"}`),
		},
	}

	if _, err := buildTrackMetadata(row); err == nil {
		t.Fatal("buildTrackMetadata accepted a non-array relations value")
	}
}

type fakeRepository struct {
	row   *TrackMetadataRow
	err   error
	calls int
}

func (f *fakeRepository) GetTrackMetadata(_ context.Context, _ int64) (*TrackMetadataRow, error) {
	f.calls++
	return f.row, f.err
}

func TestServiceGetTrackMetadataRejectsNonPositiveID(t *testing.T) {
	repo := &fakeRepository{}
	svc := NewService(repo)

	for _, id := range []int64{0, -1} {
		got, err := svc.GetTrackMetadata(context.Background(), id)
		if !errors.Is(err, ErrTrackNotFound) {
			t.Errorf("GetTrackMetadata(%d) error = %v, want ErrTrackNotFound", id, err)
		}
		if got != nil {
			t.Errorf("GetTrackMetadata(%d) returned a response alongside an error", id)
		}
	}

	if repo.calls != 0 {
		t.Errorf("repository was called %d times for invalid IDs, want 0", repo.calls)
	}
}

func TestServiceGetTrackMetadataPassesRepositoryError(t *testing.T) {
	wantErr := errors.New("database unavailable")
	repo := &fakeRepository{err: wantErr}
	svc := NewService(repo)

	if _, err := svc.GetTrackMetadata(context.Background(), 1); !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}
