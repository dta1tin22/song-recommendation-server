package app

import (
	"context"
	"errors"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/favorite"
)

// similarFinder lets favorites use the catalog's similar-track lookup without
// either feature importing the other.
type similarFinder struct {
	catalog *catalog.Service
}

func (f similarFinder) Similar(ctx context.Context, trackID int64, excludeIDs []int64, limit int) ([]favorite.Similar, error) {
	tracks, err := f.catalog.SimilarTracks(ctx, catalog.TrackSeedInput{TrackID: &trackID}, excludeIDs, limit)
	if errors.Is(err, catalog.ErrTrackNotFound) {
		return nil, favorite.ErrNoVector
	}
	if err != nil {
		return nil, err
	}

	similar := make([]favorite.Similar, len(tracks))
	for i, t := range tracks {
		similar[i] = favorite.Similar{
			Track:           favorite.Track{ID: t.ID, Title: t.Title, ArtistDisplay: t.ArtistDisplay},
			MatchConfidence: t.MatchConfidence,
		}
	}

	return similar, nil
}
