package oauth

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
)

const (
	// requestsPerMinute is per client address, applied to all three endpoints.
	requestsPerMinute = 30

	// errorCancelled is used when Google sends ?error=... back, which is what a
	// user-initiated cancel looks like.
	errorCancelled = "google_cancelled"
	errorFailed    = "google_failed"
)

// LoginService is the handler's view of the OAuth domain. Keeping it an
// interface lets handler tests fake the service without a provider or a
// database.
type LoginService interface {
	AuthURL(state, codeChallenge string) string
	LoginWithGoogle(ctx context.Context, in LoginInput) (*auth.User, error)
	IssueLoginCode(ctx context.Context, userID int64) (string, error)
	ExchangeLoginCode(ctx context.Context, in ExchangeInput) (*auth.Result, error)
}

// HandlerConfig is the browser-facing configuration the handlers need. It is a
// narrow copy of config.OAuthConfig so the oauth package does not depend on the
// config package.
type HandlerConfig struct {
	FrontendURL  string
	StateTTL     time.Duration
	CookieSecret []byte
	CookieSecure bool
}

type Handler struct {
	svc     LoginService
	cfg     HandlerConfig
	signer  *cookieSigner
	limiter *rateLimiter
}

func NewHandler(svc LoginService, cfg HandlerConfig) *Handler {
	return &Handler{
		svc:     svc,
		cfg:     cfg,
		signer:  newCookieSigner(cfg.CookieSecret),
		limiter: newRateLimiter(requestsPerMinute),
	}
}

// Routes registers the Google endpoints on the supplied (already scoped)
// router. All three are public: the state cookie is the only credential.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/login", h.Login)
	r.Get("/callback", h.Callback)
	r.Post("/exchange", h.Exchange)
}

// Login handles GET /google/login: it starts the flow by setting a signed state
// cookie and redirecting to Google.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.allow(httpx.ClientIP(r)) {
		h.redirectError(w, r, errorFailed)
		return
	}

	state, err := randomURLToken(stateBytes)
	if err != nil {
		log.Printf("oauth: generate state: %v", err)
		h.redirectError(w, r, errorFailed)
		return
	}

	verifier, err := randomURLToken(verifierBytes)
	if err != nil {
		log.Printf("oauth: generate code verifier: %v", err)
		h.redirectError(w, r, errorFailed)
		return
	}

	value, err := h.signer.encode(stateCookie{
		State:     state,
		Verifier:  verifier,
		ExpiresAt: h.signer.now().Add(h.cfg.StateTTL).Unix(),
	})
	if err != nil {
		log.Printf("oauth: sign state cookie: %v", err)
		h.redirectError(w, r, errorFailed)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     cookiePath,
		MaxAge:   int(h.cfg.StateTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		// Lax, not Strict: the browser arrives from accounts.google.com, and a
		// Strict cookie would not be sent on that cross-site top-level
		// navigation, breaking the callback.
		SameSite: http.SameSiteLaxMode,
	})

	w.Header().Set("Cache-Control", "no-store")
	// The authorization URL carries state and the PKCE challenge in its query;
	// keep them out of Referer headers.
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, h.svc.AuthURL(state, codeChallengeS256(verifier)), http.StatusFound)
}

// Callback handles GET /google/callback. The state cookie is cleared before any
// other work so it can never be replayed, whatever the outcome.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	h.clearStateCookie(w)

	query := r.URL.Query()

	// A provider error (user cancelled, access denied) means no code was issued.
	// Only the error code is logged: Google's description can contain user data.
	if providerErr := query.Get("error"); providerErr != "" {
		log.Printf("oauth: google returned error %q", truncate(providerErr, 64))
		h.redirectError(w, r, errorCancelled)
		return
	}

	cookie, err := r.Cookie(CookieName)
	if err != nil {
		h.redirectError(w, r, "invalid_state")
		return
	}

	state, err := h.signer.decode(cookie.Value)
	if err != nil {
		h.redirectError(w, r, "invalid_state")
		return
	}

	// The URL state must match the signed cookie state, in constant time.
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state.State)) != 1 {
		h.redirectError(w, r, "invalid_state")
		return
	}

	code := query.Get("code")
	if code == "" {
		h.redirectError(w, r, errorFailed)
		return
	}

	user, err := h.svc.LoginWithGoogle(r.Context(), LoginInput{
		Code:         code,
		CodeVerifier: state.Verifier,
		UserAgent:    r.UserAgent(),
		IPAddress:    httpx.ClientIP(r),
	})
	if err != nil {
		h.redirectServiceError(w, r, err)
		return
	}

	loginCode, err := h.svc.IssueLoginCode(r.Context(), user.ID)
	if err != nil {
		log.Printf("oauth: issue login code: %v", err)
		h.redirectError(w, r, errorFailed)
		return
	}

	target := h.cfg.FrontendURL + "/auth/callback?code=" + url.QueryEscape(loginCode)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, target, http.StatusFound)
}

// exchangeRequest is the SPA's single-use code claim.
type exchangeRequest struct {
	Code string `json:"code"`
}

// Exchange handles POST /google/exchange: the SPA trades the one-time code for
// the same token pair /login returns.
func (h *Handler) Exchange(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.allow(httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")
		return
	}

	var req exchangeRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	result, err := h.svc.ExchangeLoginCode(r.Context(), ExchangeInput{
		Code:      req.Code,
		UserAgent: r.UserAgent(),
		IPAddress: httpx.ClientIP(r),
	})
	if err != nil {
		writeExchangeError(w, err)
		return
	}

	// Tokens must never be cached by a proxy or the browser's back/forward cache.
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, auth.NewLoginResponse(result))
}

// clearStateCookie expires the state cookie. MaxAge < 0 is the portable delete
// instruction; Path must match the one used to set it.
func (h *Handler) clearStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     cookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// redirectError sends the browser back to the login page with a stable error
// code. The query value is from a fixed set, never from user input.
func (h *Handler) redirectError(w http.ResponseWriter, r *http.Request, code string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, h.cfg.FrontendURL+"/login?error="+code, http.StatusFound)
}

// redirectServiceError maps the service's sentinels onto the frontend's error
// vocabulary.
func (h *Handler) redirectServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrEmailNotVerified):
		h.redirectError(w, r, "email_not_verified")
	case errors.Is(err, ErrAccountConflict):
		h.redirectError(w, r, "account_conflict")
	case errors.Is(err, ErrAccountUnverified):
		h.redirectError(w, r, "account_unverified")
	case errors.Is(err, ErrAccountDisabled):
		h.redirectError(w, r, "account_disabled")
	case errors.Is(err, ErrInvalidState):
		h.redirectError(w, r, "invalid_state")
	default:
		// Covers a failed code exchange and an unverifiable ID token. The detail
		// stays in the log: the browser only needs "try again".
		log.Printf("oauth: google login failed: %v", err)
		h.redirectError(w, r, errorFailed)
	}
}

// writeExchangeError maps exchange failures onto the shared error envelope.
func writeExchangeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidLoginCode):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_code", "invalid or expired login code")
	case errors.Is(err, ErrAccountDisabled):
		httpx.WriteError(w, http.StatusForbidden, "account_disabled", "account is disabled")
	default:
		log.Printf("oauth: login code exchange failed: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

// frontendErrorCodes documents the closed set the SPA is allowed to display. It
// is not used at runtime; the login page keeps the matching whitelist.
var frontendErrorCodes = []string{
	errorCancelled,
	"invalid_state",
	"email_not_verified",
	"account_conflict",
	"account_unverified",
	"account_disabled",
	errorFailed,
}
