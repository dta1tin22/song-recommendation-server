package oauth

import "time"

// ProviderGoogle is the only external identity provider this service supports.
// The database CHECK constraint enforces the same closed set.
const ProviderGoogle = "google"

// Account is one external identity linked to a local user.
//
// ProviderUserID is the ID token's "sub" claim and is the only value used to
// identify the user. Email is an informational snapshot: it is never used to
// match an account, because /register does not verify email ownership.
//
// Google access and refresh tokens are never stored on this model.
type Account struct {
	ID             int64     `json:"-"`
	UserID         int64     `json:"-"`
	Provider       string    `json:"provider"`
	ProviderUserID string    `json:"-"`
	Email          string    `json:"email"`
	CreatedAt      time.Time `json:"created_at"`
}
