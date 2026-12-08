package oauth

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	// Google's fixed issuer. go-oidc checks the ID token's iss claim against the
	// value advertised by discovery, which is this URL.
	googleIssuer = "https://accounts.google.com"

	// The token endpoint and JWKS fetch are bounded so a hung Google request
	// cannot pin a handler goroutine indefinitely.
	googleExchangeTimeout = 15 * time.Second
)

// googleProvider is the real GoogleProvider: golang.org/x/oauth2 performs the
// code exchange and go-oidc verifies the ID token (signature, iss, aud, exp).
//
// Google access and refresh tokens are never read or stored. Only the verified
// claims leave Exchange.
type googleProvider struct {
	config oauth2.Config

	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
}

// NewGoogleProvider builds the adapter. Discovery is lazy: the OIDC metadata is
// fetched on the first exchange, so the API can boot without network access.
func NewGoogleProvider(clientID, clientSecret, redirectURL string) *googleProvider {
	return &googleProvider{
		config: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     google.Endpoint,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
	}
}

// AuthURL builds the authorization request with PKCE. No offline access is
// requested: there is nothing to do with a Google refresh token.
func (p *googleProvider) AuthURL(state, codeChallenge string) string {
	return p.config.AuthCodeURL(state,
		oauth2.SetAuthURLParam("code_challenge", codeChallenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	)
}

// Exchange redeems the authorization code and returns only verified claims.
// Errors are wrapped in the service's sentinels; the raw token response is
// never logged.
func (p *googleProvider) Exchange(ctx context.Context, code, codeVerifier string) (*GoogleClaims, error) {
	ctx, cancel := context.WithTimeout(ctx, googleExchangeTimeout)
	defer cancel()

	token, err := p.config.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", codeVerifier))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOAuthExchangeFailed, err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, fmt.Errorf("%w: token response has no id_token", ErrInvalidIDToken)
	}

	verifier, err := p.idTokenVerifier(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidIDToken, err)
	}

	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidIDToken, err)
	}

	var claims struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		HostedDomain  string `json:"hd"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidIDToken, err)
	}
	if claims.Subject == "" || claims.Email == "" {
		return nil, fmt.Errorf("%w: missing sub or email claim", ErrInvalidIDToken)
	}

	return &GoogleClaims{
		Subject:       claims.Subject,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		HostedDomain:  claims.HostedDomain,
	}, nil
}

// idTokenVerifier discovers Google's keys once and reuses the verifier. A
// failed discovery is not cached: the next login can succeed after the network
// comes back.
func (p *googleProvider) idTokenVerifier(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.verifier != nil {
		return p.verifier, nil
	}

	provider, err := oidc.NewProvider(ctx, googleIssuer)
	if err != nil {
		return nil, fmt.Errorf("discover google oidc provider: %w", err)
	}

	p.verifier = provider.Verifier(&oidc.Config{ClientID: p.config.ClientID})
	return p.verifier, nil
}
