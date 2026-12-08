package favorite

import "errors"

var (
	// ErrInvalidInput is returned when a request fails validation. The handler
	// trims this prefix to build the "invalid_input" message.
	ErrInvalidInput = errors.New("invalid input")

	ErrTrackNotFound = errors.New("track not found")

	ErrLimitReached = errors.New("favorite limit reached")

	// ErrNoVector is returned by a SimilarFinder for a track that cannot be
	// compared, so it contributes nothing to the recommendations.
	ErrNoVector = errors.New("track has no embedding")
)
