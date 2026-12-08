package avatar

import "errors"

var (
	ErrNotFound     = errors.New("avatar not found")
	ErrInvalidInput = errors.New("invalid input")
)
