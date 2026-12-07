package track

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func newTrackRouter(repo Repository) http.Handler {
	r := chi.NewRouter()
	NewHandler(NewService(repo)).Routes(r)

	return r
}

func getTrack(t *testing.T, repo Repository, path string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	newTrackRouter(repo).ServeHTTP(rec, req)

	return rec
}

func emptyMetadataRow() *TrackMetadataRow {
	return &TrackMetadataRow{
		Track: TrackRow{
			ID:            1,
			MBID:          releaseUUID,
			Title:         "Track",
			ArtistDisplay: "Artist",
			DurationMS:    152000,
			Relations:     json.RawMessage(`[]`),
		},
	}
}

func TestGetTrackReturnsMetadataWithoutCredentials(t *testing.T) {
	repo := &fakeRepository{row: emptyMetadataRow()}

	rec := getTrack(t, repo, "/tracks/1")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /tracks/1 = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != metadataCacheControl {
		t.Errorf("Cache-Control = %q, want %q", got, metadataCacheControl)
	}

	body := rec.Body.String()
	for _, want := range []string{
		`"artists":[]`,
		`"genres":[]`,
		`"releases":[]`,
		`"external_links":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %s, want %s", body, want)
		}
	}
	for _, forbidden := range []string{`"variants"`, `"cover_url"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("body = %s, want %s removed", body, forbidden)
		}
	}
}

func TestGetTrackInvalidIDsReturnNotFound(t *testing.T) {
	for _, path := range []string{"/tracks/abc", "/tracks/0", "/tracks/-1"} {
		t.Run(path, func(t *testing.T) {
			repo := &fakeRepository{row: emptyMetadataRow()}

			rec := getTrack(t, repo, path)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s = %d, want 404; body = %s", path, rec.Code, rec.Body.String())
			}
			if repo.calls != 0 {
				t.Errorf("repository was called %d times for an invalid id, want 0", repo.calls)
			}
			if got := rec.Header().Get("Cache-Control"); got != errorCacheControl {
				t.Errorf("Cache-Control = %q, want %q", got, errorCacheControl)
			}
			if !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
				t.Errorf("body = %s, want not_found", rec.Body.String())
			}
		})
	}
}

func TestGetTrackMissingReturnsNotFound(t *testing.T) {
	repo := &fakeRepository{err: ErrTrackNotFound}

	rec := getTrack(t, repo, "/tracks/42")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /tracks/42 = %d, want 404; body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "track not found") {
		t.Errorf("body = %s, want the track-not-found message", rec.Body.String())
	}
}

func TestGetTrackRepositoryFailureReturnsInternalError(t *testing.T) {
	repo := &fakeRepository{err: errors.New("database unavailable")}

	rec := getTrack(t, repo, "/tracks/1")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("GET /tracks/1 = %d, want 500; body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"code":"internal_error"`) {
		t.Errorf("body = %s, want internal_error", rec.Body.String())
	}
}

func TestGetTrackDoesNotLeakInternalFieldsOrZeroMBIDs(t *testing.T) {
	row := emptyMetadataRow()
	row.Artists = []ArtistRow{{ID: 1, MBID: strPtr(zeroUUID), Name: "Artist"}}
	row.Releases = []ReleaseRow{{
		Title:  "Album",
		Artist: strPtr("Release Artist"),
		MBID:   releaseGroupUUID,
	}}

	rec := getTrack(t, &fakeRepository{row: row}, "/tracks/1")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /tracks/1 = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, forbidden := range []string{
		"primary_mbid",
		"alias_mbids",
		"norm_title",
		"norm_artist",
		"model_version",
		"created_at",
		"updated_at",
		"release_mbid",
		"release_title",
		"release_artist",
		"title_norm",
		"caa_release_url",
		"image_url",
		`"images"`,
		"verified_at",
		"cover_url",
		zeroUUID,
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("body leaked %q: %s", forbidden, body)
		}
	}

	if !strings.Contains(body, `"mbid":"`+releaseUUID+`"`) {
		t.Errorf("body = %s, want the contract mbid field", body)
	}
	if !strings.Contains(body, `"releases":[{"title":"Album","artist":"Release Artist","mbid":"`+releaseGroupUUID+`"}]`) {
		t.Errorf("body = %s, want the release metadata", body)
	}
}
