package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"
)

// TestMockRepositoryGetTrackDetail locks the shape of the single-track view:
// the placeholder confidence is attached and every slice is non-nil so the
// response encodes [] where the contract says it does.
func TestMockRepositoryGetTrackDetail(t *testing.T) {
	repo := catalog.NewMockRepository()

	detail, err := repo.GetTrackDetail(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetTrackDetail(1): unexpected error: %v", err)
	}

	if detail.ID != 1 {
		t.Errorf("ID = %d, want 1", detail.ID)
	}
	if detail.Title != "Xtal" {
		t.Errorf("Title = %q, want %q", detail.Title, "Xtal")
	}
	if detail.PrimaryMBID == nil || *detail.PrimaryMBID == "" {
		t.Error("PrimaryMBID is nil or empty, want the mock MBID")
	}
	if detail.MatchConfidence != 0.95 {
		t.Errorf("MatchConfidence = %v, want 0.95", detail.MatchConfidence)
	}
	if detail.DurationMS != 293000 {
		t.Errorf("DurationMS = %d, want 293000", detail.DurationMS)
	}
	if len(detail.AliasMBIDs) != 1 {
		t.Errorf("len(AliasMBIDs) = %d, want 1", len(detail.AliasMBIDs))
	}

	// Non-nil is the contract: nil would encode as JSON null.
	if detail.AppearedInAlbums == nil {
		t.Error("AppearedInAlbums is nil, want an empty slice")
	}
	if detail.RelatedVariants == nil {
		t.Error("RelatedVariants is nil, want an empty slice")
	}
	if len(detail.AppearedInAlbums) != 0 || len(detail.RelatedVariants) != 0 {
		t.Errorf("AppearedInAlbums/RelatedVariants = %d/%d, want 0/0",
			len(detail.AppearedInAlbums), len(detail.RelatedVariants))
	}
}

func TestMockRepositoryGetTrackDetailNotFound(t *testing.T) {
	repo := catalog.NewMockRepository()

	for _, id := range []int64{0, -1, 4, 999} {
		if _, err := repo.GetTrackDetail(context.Background(), id); !errors.Is(err, catalog.ErrTrackNotFound) {
			t.Errorf("GetTrackDetail(%d) error = %v, want ErrTrackNotFound", id, err)
		}
	}
}

// TestToDetailCopiesAliases guards the shared mock rows: a response handler or
// test mutating the returned slice must not corrupt the catalog for everyone
// else.
func TestToDetailCopiesAliases(t *testing.T) {
	repo := catalog.NewMockRepository()

	first, err := repo.GetTrackDetail(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetTrackDetail(1): unexpected error: %v", err)
	}
	first.AliasMBIDs[0] = "mutated"

	second, err := repo.GetTrackDetail(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetTrackDetail(1) second call: unexpected error: %v", err)
	}
	if second.AliasMBIDs[0] == "mutated" {
		t.Error("mutating a returned AliasMBIDs slice changed the shared catalog")
	}
}

func TestMockRepositoryGetSimilarTracks(t *testing.T) {
	repo := catalog.NewMockRepository()
	ctx := context.Background()

	t.Run("returns everything in ID order by default", func(t *testing.T) {
		tracks, err := repo.GetSimilarTracks(ctx, catalog.TrackSeedInput{Title: "Xtal"}, nil, 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		wantIDs := []int64{1, 2, 3}
		if len(tracks) != len(wantIDs) {
			t.Fatalf("len(tracks) = %d, want %d", len(tracks), len(wantIDs))
		}
		for i, want := range wantIDs {
			if tracks[i].ID != want {
				t.Errorf("tracks[%d].ID = %d, want %d", i, tracks[i].ID, want)
			}
			if tracks[i].MatchConfidence != 0.95 {
				t.Errorf("tracks[%d].MatchConfidence = %v, want 0.95", i, tracks[i].MatchConfidence)
			}
		}
	})

	t.Run("honors the exclusion list", func(t *testing.T) {
		tracks, err := repo.GetSimilarTracks(ctx, catalog.TrackSeedInput{Title: "Xtal"}, []int64{1, 3}, 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tracks) != 1 || tracks[0].ID != 2 {
			t.Fatalf("tracks = %+v, want only track 2", tracks)
		}
	})

	t.Run("never recommends the seed track", func(t *testing.T) {
		seedID := int64(2)
		tracks, err := repo.GetSimilarTracks(ctx, catalog.TrackSeedInput{TrackID: &seedID}, nil, 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, track := range tracks {
			if track.ID == seedID {
				t.Fatalf("track %d was recommended back from its own seed", seedID)
			}
		}
		if len(tracks) != 2 {
			t.Errorf("len(tracks) = %d, want 2", len(tracks))
		}
	})

	t.Run("truncates to limit", func(t *testing.T) {
		tracks, err := repo.GetSimilarTracks(ctx, catalog.TrackSeedInput{Title: "Xtal"}, nil, 1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tracks) != 1 || tracks[0].ID != 1 {
			t.Fatalf("tracks = %+v, want exactly track 1", tracks)
		}
	})

	t.Run("returns a non-nil empty slice when nothing survives", func(t *testing.T) {
		tracks, err := repo.GetSimilarTracks(ctx, catalog.TrackSeedInput{Title: "Xtal"}, []int64{1, 2, 3}, 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tracks == nil {
			t.Fatal("tracks is nil, want a non-nil empty slice")
		}
		if len(tracks) != 0 {
			t.Errorf("len(tracks) = %d, want 0", len(tracks))
		}
	})

	t.Run("returns a non-nil empty slice for a non-positive limit", func(t *testing.T) {
		tracks, err := repo.GetSimilarTracks(ctx, catalog.TrackSeedInput{Title: "Xtal"}, nil, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tracks == nil || len(tracks) != 0 {
			t.Fatalf("tracks = %#v, want a non-nil empty slice", tracks)
		}
	})
}

// TestToSummaryMapsPersistenceTypes checks the widening and the pointer lifting
// that get lost when a Track is serialized directly.
func TestToSummaryMapsPersistenceTypes(t *testing.T) {
	album := "Album"

	summary := catalog.ToSummary(&catalog.Track{
		ID:            42,
		PrimaryMBID:   "44444444-4444-4444-8444-444444444444",
		Title:         "Title",
		ArtistDisplay: "Artist",
		PrimaryAlbum:  &album,
		DurationMS:    1234,
	})

	if summary.ID != 42 || summary.Title != "Title" || summary.ArtistDisplay != "Artist" {
		t.Errorf("summary = %+v, want the source fields copied", summary)
	}
	if summary.PrimaryAlbum == nil || *summary.PrimaryAlbum != album {
		t.Errorf("PrimaryAlbum = %v, want %q", summary.PrimaryAlbum, album)
	}
	if summary.PrimaryMBID == nil || *summary.PrimaryMBID != "44444444-4444-4444-8444-444444444444" {
		t.Errorf("PrimaryMBID = %v, want the source MBID as a pointer", summary.PrimaryMBID)
	}
	if summary.DurationMS != 1234 {
		t.Errorf("DurationMS = %d, want 1234", summary.DurationMS)
	}
	if summary.MatchConfidence != 0.95 {
		t.Errorf("MatchConfidence = %v, want 0.95", summary.MatchConfidence)
	}
}
