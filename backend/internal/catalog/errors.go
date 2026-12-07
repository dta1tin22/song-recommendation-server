package catalog

import "errors"

var (
	// ErrTrackNotFound is returned when a track ID matches no catalog row. It
	// covers both "does not exist" and "not a usable id", so the handler answers
	// a single 404 without revealing which case occurred.
	ErrTrackNotFound = errors.New("track not found")

	// ErrInvalidInput is returned when a request fails validation. The message
	// is part of the JSON envelope: the handler trims this prefix to build the
	// "invalid_input" response body, so it must not change.
	ErrInvalidInput = errors.New("invalid input")
)
