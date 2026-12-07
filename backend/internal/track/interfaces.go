package track

import "context"

// Repository is the read contract for public track metadata. Implementations
// must return ErrTrackNotFound when no row matches the id; any other error is
// an infrastructure failure and must not be disguised as a miss.
type Repository interface {
	// GetTrackMetadata returns the track plus its ordered artists, latest
	// genres and matched releases. Every slice is non-nil.
	GetTrackMetadata(ctx context.Context, id int64) (*TrackMetadataRow, error)
}
