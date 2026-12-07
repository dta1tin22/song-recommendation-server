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

func TestResolveCoverURL(t *testing.T) {
	tests := []struct {
		name     string
		releases []releaseJSON
		size     int
		want     string
	}{
		{
			name:     "prefers the release MBID",
			releases: []releaseJSON{{ReleaseMBID: strPtr(releaseUUID)}},
			size:     trackCoverSize,
			want:     "https://coverartarchive.org/release/" + releaseUUID + "/front-500",
		},
		{
			name:     "accepts the stored mbid spelling",
			releases: []releaseJSON{{MBID: strPtr(releaseUUID)}},
			size:     trackCoverSize,
			want:     "https://coverartarchive.org/release/" + releaseUUID + "/front-500",
		},
		{
			name:     "falls back to the release group",
			releases: []releaseJSON{{ReleaseGroupMBID: strPtr(releaseGroupUUID)}},
			size:     trackCoverSize,
			want:     "https://coverartarchive.org/release-group/" + releaseGroupUUID + "/front-500",
		},
		{
			name: "falls back when the release MBID is malformed",
			releases: []releaseJSON{{
				ReleaseMBID:      strPtr("not-a-uuid"),
				ReleaseGroupMBID: strPtr(releaseGroupUUID),
			}},
			size: trackCoverSize,
			want: "https://coverartarchive.org/release-group/" + releaseGroupUUID + "/front-500",
		},
		{
			name: "uses the stored mbid when release_mbid is malformed",
			releases: []releaseJSON{{
				ReleaseMBID: strPtr("not-a-uuid"),
				MBID:        strPtr(releaseUUID),
			}},
			size: trackCoverSize,
			want: "https://coverartarchive.org/release/" + releaseUUID + "/front-500",
		},
		{
			name: "ignores the zero UUID",
			releases: []releaseJSON{{
				ReleaseMBID:      strPtr(zeroUUID),
				ReleaseGroupMBID: strPtr(zeroUUID),
			}},
			size: trackCoverSize,
			want: "",
		},
		{
			name: "uses the first usable release",
			releases: []releaseJSON{
				{Title: "no ids"},
				{ReleaseGroupMBID: strPtr(releaseGroupUUID)},
				{ReleaseMBID: strPtr(releaseUUID)},
			},
			size: trackCoverSize,
			want: "https://coverartarchive.org/release-group/" + releaseGroupUUID + "/front-500",
		},
		{
			name:     "returns nil without releases",
			releases: nil,
			size:     trackCoverSize,
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveCoverURL(tt.releases, tt.size)

			if tt.want == "" {
				if got != nil {
					t.Fatalf("resolveCoverURL = %q, want nil", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("resolveCoverURL = nil, want %q", tt.want)
			}
			if *got != tt.want {
				t.Errorf("resolveCoverURL = %q, want %q", *got, tt.want)
			}
		})
	}
}

func TestBuildTrackMetadataEmptySlices(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:              1,
			MBID:            releaseUUID,
			Title:           "Track",
			ArtistDisplay:   "Artist",
			DurationMS:      152000,
			ReleasesSummary: json.RawMessage(`[]`),
			Relations:       json.RawMessage(`[]`),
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
	if got.CoverURL != nil {
		t.Errorf("CoverURL = %q, want nil for a release without IDs", *got.CoverURL)
	}
}

func TestBuildTrackMetadataMapsReleasesAndLinks(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:              1,
			MBID:            releaseUUID,
			Title:           "Track",
			ArtistDisplay:   "Artist",
			DurationMS:      152000,
			ReleasesSummary: json.RawMessage(`[{"title":"Album","date":"2025-09-13"}]`),
			Relations:       json.RawMessage(`[{"type":"free streaming","url":"https://example.com/track"}]`),
		},
		Artists: []ArtistRow{{
			ID:         1,
			MBID:       strPtr(releaseGroupUUID),
			Name:       "Artist",
			JoinPhrase: "&",
			Position:   1,
		}},
		Genres: []GenreRow{{Rank: 1, Genre: "Rock", Score: 0.9}},
	}

	got, err := buildTrackMetadata(row)
	if err != nil {
		t.Fatalf("buildTrackMetadata: unexpected error: %v", err)
	}

	if len(got.Releases) != 1 || got.Releases[0].Title != "Album" {
		t.Fatalf("Releases = %+v, want the stored release", got.Releases)
	}
	if got.Releases[0].MBID != nil {
		t.Errorf("track release MBID = %q, want nil when only title/date are stored", *got.Releases[0].MBID)
	}
	if got.Releases[0].Date == nil || *got.Releases[0].Date != "2025-09-13" {
		t.Errorf("Date = %v, want 2025-09-13", got.Releases[0].Date)
	}

	if len(got.ExternalLinks) != 1 || got.ExternalLinks[0].Type != "free streaming" {
		t.Errorf("ExternalLinks = %+v, want the stored relation", got.ExternalLinks)
	}
}

func TestBuildTrackMetadataTrackCoverGroupFallback(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:              1,
			MBID:            releaseUUID,
			Title:           "Track",
			ArtistDisplay:   "Artist",
			DurationMS:      152000,
			ReleasesSummary: json.RawMessage(`[{"title":"Album","release_group_mbid":"` + releaseGroupUUID + `"}]`),
			Relations:       json.RawMessage(`[]`),
		},
	}

	got, err := buildTrackMetadata(row)
	if err != nil {
		t.Fatalf("buildTrackMetadata: unexpected error: %v", err)
	}

	if got.CoverURL == nil || *got.CoverURL != "https://coverartarchive.org/release-group/"+releaseGroupUUID+"/front-500" {
		t.Errorf("CoverURL = %v, want the release-group fallback at size 500", got.CoverURL)
	}
}

func TestBuildTrackMetadataHidesZeroMBIDs(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:              1,
			MBID:            releaseUUID,
			Title:           "Track",
			ArtistDisplay:   "Artist",
			DurationMS:      152000,
			ReleasesSummary: json.RawMessage(`[]`),
			Relations:       json.RawMessage(`[]`),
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

func TestBuildTrackMetadataRejectsMalformedJSON(t *testing.T) {
	row := &TrackMetadataRow{
		Track: TrackRow{
			ID:              1,
			ReleasesSummary: json.RawMessage(`{"not":"an array"}`),
			Relations:       json.RawMessage(`[]`),
		},
	}

	if _, err := buildTrackMetadata(row); err == nil {
		t.Fatal("buildTrackMetadata accepted a non-array releases_summary")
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
