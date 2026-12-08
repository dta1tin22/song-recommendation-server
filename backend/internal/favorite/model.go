// Package favorite owns the tracks a user marked and the recommendations built
// from them.
package favorite

import "time"

// Track is what a list row renders. IDs serialize as strings, as in the catalog
// API, because JavaScript cannot hold every 64-bit integer.
type Track struct {
	ID            int64  `json:"id,string"`
	Title         string `json:"title"`
	ArtistDisplay string `json:"artistDisplay"`
}

// Favorite is one marked track.
type Favorite struct {
	Track
	FavoritedAt time.Time `json:"favoritedAt"`
}

// Similar is one neighbour of a favorite, as reported by a SimilarFinder.
type Similar struct {
	Track
	MatchConfidence float64
}

// Recommendation is a suggested track and the favorite that suggested it best.
type Recommendation struct {
	Track
	MatchConfidence float64 `json:"matchConfidence"`
	Because         Track   `json:"because"`
}
