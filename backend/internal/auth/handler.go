package auth

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/identity"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Routes registers the public auth endpoints on the supplied (already scoped)
// router.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/register", h.Register)
	r.Post("/login", h.Login)
	r.Post("/refresh", h.Refresh)
	r.Post("/logout", h.Logout)
}

// ProtectedRoutes registers the endpoints that require a bearer token. The
// router mounts this group behind auth.RequireAuth; the handler still treats a
// missing identity as a wiring bug and answers 401 rather than trusting it.
func (h *Handler) ProtectedRoutes(r chi.Router) {
	r.Post("/password", h.ChangePassword)
	r.Post("/password/set", h.SetPassword)
}

type registerRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// loginRequest keeps the wire field named "username" for compatibility, but its
// value may be either a username or an email address.
type loginRequest struct {
	Identifier string `json:"username"`
	Password   string `json:"password"`
}

// refreshRequest is shared by /refresh and /logout: both authenticate the caller
// solely by possession of a refresh token.
type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type setPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

// UserResponse is an explicit view of a user. Building a dedicated struct (rather
// than serializing User) guarantees a new database column can never leak.
//
// It is exported so alternative sign-in methods (the Google flow) return the
// exact same user shape as /login.
type UserResponse struct {
	ID            int64     `json:"id"`
	Username      string    `json:"username"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	IsActive      bool      `json:"is_active"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
	// HasPassword is false for a Google-only account, so the client can lock
	// password changes until a first password is set.
	HasPassword bool `json:"has_password"`
}

// LoginResponse is the payload /login returns and every other sign-in method
// must reproduce byte for byte.
type LoginResponse struct {
	Token            string       `json:"token"`
	ExpiresAt        time.Time    `json:"expires_at"`
	RefreshToken     string       `json:"refresh_token"`
	RefreshExpiresAt time.Time    `json:"refresh_token_expires_at"`
	User             UserResponse `json:"user"`
}

// refreshResponse deliberately omits the user: a refresh only rotates
// credentials, and re-serialising the account on every rotation would be extra
// work for no client benefit.
type refreshResponse struct {
	Token            string    `json:"token"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_token_expires_at"`
}

// NewUserResponse converts a User into its wire shape.
func NewUserResponse(user *User) UserResponse {
	return UserResponse{
		ID:            user.ID,
		Username:      user.Username,
		Email:         user.Email,
		Role:          user.Role,
		IsActive:      user.IsActive,
		EmailVerified: user.EmailVerified,
		CreatedAt:     user.CreatedAt,
		HasPassword:   user.PasswordHash != "",
	}
}

// NewLoginResponse builds the full login payload from a minted session. Both
// /login and the Google /exchange endpoint use it so a client cannot tell which
// method produced the tokens.
func NewLoginResponse(result *Result) LoginResponse {
	return LoginResponse{
		Token:            result.Token,
		ExpiresAt:        result.ExpiresAt,
		RefreshToken:     result.RefreshToken,
		RefreshExpiresAt: result.RefreshExpiresAt,
		User:             NewUserResponse(result.User),
	}
}

// Register handles POST /register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	user, err := h.svc.Register(r.Context(), RegisterInput{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, NewUserResponse(user))
}

// Login handles POST /login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	result, err := h.svc.Login(r.Context(), LoginInput{
		Identifier: req.Identifier,
		Password:   req.Password,
		UserAgent:  r.UserAgent(),
		IPAddress:  clientIP(r),
	})
	if err != nil {
		writeAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, NewLoginResponse(result))
}

// Refresh handles POST /refresh. The presented refresh token is consumed and
// replaced, so the response's refresh_token must overwrite the client's copy.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	result, err := h.svc.Refresh(r.Context(), RefreshInput{RefreshToken: req.RefreshToken})
	if err != nil {
		writeAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, refreshResponse{
		Token:            result.Token,
		ExpiresAt:        result.ExpiresAt,
		RefreshToken:     result.RefreshToken,
		RefreshExpiresAt: result.RefreshExpiresAt,
	})
}

// Logout handles POST /logout. It returns 204 with no body on success, including
// when the token was already gone: logout is idempotent and never reveals
// whether a token existed.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		writeAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// ChangePassword handles POST /password. The caller is authenticated by the
// bearer token only; the current password in the body proves account ownership.
// No tokens are minted or revoked, so every existing session stays signed in.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := identity.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req changePasswordRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if err := h.svc.ChangePassword(r.Context(), userID, ChangePasswordInput{
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	}); err != nil {
		writeAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// SetPassword handles POST /password/set: the first password of a Google-only
// account. No current password exists, so the service requires a recent sign-in.
func (h *Handler) SetPassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := identity.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req setPasswordRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if err := h.svc.SetPassword(r.Context(), userID, req.NewPassword); err != nil {
		writeAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// clientIP extracts the peer address for the refresh-token audit column. It
// delegates to httpx so every feature records the same value the same way, and
// so the "never trust proxy headers" rule has one definition.
func clientIP(r *http.Request) string {
	return httpx.ClientIP(r)
}

// writeAuthError maps domain errors onto HTTP status codes. Only truly
// unexpected failures are logged; validation and auth failures are expected.
func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		// Strip the sentinel prefix so the client sees just the reason.
		message := strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)

	case errors.Is(err, ErrInvalidCredentials):
		// Deliberately identical for unknown user, wrong password and inactive account.
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")

	case errors.Is(err, ErrEmailUnverified):
		httpx.WriteError(w, http.StatusForbidden, "email_unverified", "verify your email before logging in")

	case errors.Is(err, ErrAccountLocked):
		// No attempt count and no unlock time: neither is needed by legitimate
		// clients and both would help an attacker time the window.
		httpx.WriteError(w, http.StatusLocked, "account_locked", "account is temporarily locked, try again later")

	case errors.Is(err, ErrInvalidRefreshToken):
		// One response for unknown, expired, revoked and already-rotated tokens.
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_refresh_token", "invalid or expired refresh token")

	case errors.Is(err, ErrUsernameTaken):
		httpx.WriteError(w, http.StatusConflict, "username_taken", "username is already taken")

	case errors.Is(err, ErrEmailTaken):
		httpx.WriteError(w, http.StatusConflict, "email_taken", "email is already registered")

	case errors.Is(err, ErrPasswordAlreadySet):
		httpx.WriteError(w, http.StatusConflict, "password_already_set", "this account already has a password")

	case errors.Is(err, ErrReauthenticationRequired):
		httpx.WriteError(w, http.StatusForbidden, "reauthentication_required", "sign in again to set a password")

	default:
		log.Printf("handler: unexpected auth error: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
