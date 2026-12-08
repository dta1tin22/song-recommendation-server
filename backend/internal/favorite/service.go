package favorite

import (
	"context"
	"errors"
	"fmt"
)

const (
	// maxFavorites bounds one user's list, and with it every query over it.
	maxFavorites = 500

	defaultListLimit = 20
	maxListLimit     = 50

	maxRecommendations = 50

	// Up to maxSeeds of the newest seedWindow favorites are compared; the extra
	// ones stand in for tracks without an embedding.
	maxSeeds       = 10
	seedWindow     = 20
	neighboursEach = 50
	// maxExcluded is what the similar-track lookup accepts. Older favorites are
	// still filtered out while ranking.
	maxExcluded = 200
)

// SimilarFinder returns the tracks that sound like trackID, most similar first.
// It returns ErrNoVector when the track cannot be compared. The composition root
// supplies it, so this package does not depend on the catalog.
type SimilarFinder interface {
	Similar(ctx context.Context, trackID int64, excludeIDs []int64, limit int) ([]Similar, error)
}

type Service struct {
	favorites Repository
	similar   SimilarFinder
}

func NewService(favorites Repository, similar SimilarFinder) *Service {
	return &Service{favorites: favorites, similar: similar}
}

// List returns one page, newest first, and whether another page exists. A limit
// of 0 means the default.
func (s *Service) List(ctx context.Context, userID int64, limit, offset int) ([]Favorite, bool, error) {
	switch {
	case limit == 0:
		limit = defaultListLimit
	case limit < 0 || limit > maxListLimit:
		return nil, false, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxListLimit)
	}
	if offset < 0 || offset > maxFavorites {
		return nil, false, fmt.Errorf("%w: offset must be between 0 and %d", ErrInvalidInput, maxFavorites)
	}

	// One row beyond the page answers "is there more?" without a count query.
	favorites, err := s.favorites.List(ctx, userID, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	if len(favorites) > limit {
		return favorites[:limit], true, nil
	}

	return favorites, false, nil
}

// IDs returns every marked track, so a client can show which ones are.
func (s *Service) IDs(ctx context.Context, userID int64) ([]int64, error) {
	favorites, err := s.favorites.All(ctx, userID)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(favorites))
	for i, f := range favorites {
		ids[i] = f.ID
	}

	return ids, nil
}

func (s *Service) Add(ctx context.Context, userID, trackID int64) error {
	if trackID <= 0 {
		return ErrTrackNotFound
	}

	return s.favorites.Add(ctx, userID, trackID, maxFavorites)
}

func (s *Service) Remove(ctx context.Context, userID, trackID int64) error {
	if trackID <= 0 {
		return nil
	}

	return s.favorites.Remove(ctx, userID, trackID)
}

// Recommendations suggests tracks that sound like the user's newest favorites.
// A limit of 0 means the maximum. No usable favorite is an empty result.
func (s *Service) Recommendations(ctx context.Context, userID int64, limit int) ([]Recommendation, error) {
	switch {
	case limit == 0:
		limit = maxRecommendations
	case limit < 0 || limit > maxRecommendations:
		return nil, fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, maxRecommendations)
	}

	favorites, err := s.favorites.All(ctx, userID)
	if err != nil {
		return nil, err
	}

	excluded := make([]int64, min(len(favorites), maxExcluded))
	for i := range excluded {
		excluded[i] = favorites[i].ID
	}

	var seeds []seedList
	for _, f := range favorites[:min(len(favorites), seedWindow)] {
		neighbours, err := s.similar.Similar(ctx, f.ID, excluded, neighboursEach)
		if errors.Is(err, ErrNoVector) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("recommend from track %d: %w", f.ID, err)
		}

		seeds = append(seeds, seedList{seed: f.Track, neighbours: neighbours})
		if len(seeds) == maxSeeds {
			break
		}
	}

	return rank(seeds, favorites, limit), nil
}
