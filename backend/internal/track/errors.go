package track

import "errors"

// ErrTrackNotFound covers a missing row and an id that cannot name one. Both
// cases are answered as the same 404, as the contract requires.
var ErrTrackNotFound = errors.New("track not found")
