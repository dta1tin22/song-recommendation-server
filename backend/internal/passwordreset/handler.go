package passwordreset

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/ratelimit"

	"github.com/go-chi/chi/v5"
)

const (
	// Both endpoints are public and one of them sends email, so each is limited.
	// The per-email limit stops a script from mailbombing one inbox; the
	// per-address limits stop it from spraying many inboxes. A rejected request
	// still counts, and the email key is counted whether or not an account exists,
	// so a 429 reveals nothing about the address.
	forgotPerEmail = 5
	forgotPerIP    = 20
	resetPerIP     = 30
	limitWindow    = time.Hour
)

// ResetService is the handler's view of the domain. It is an interface so
// handler tests can use a fake service.
type ResetService interface {
	RequestReset(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, token, newPassword string) error
}

type Handler struct {
	svc ResetService

	forgotByEmail *ratelimit.Limiter
	forgotByIP    *ratelimit.Limiter
	resetByIP     *ratelimit.Limiter
}

func NewHandler(svc ResetService) *Handler {
	return &Handler{
		svc:           svc,
		forgotByEmail: ratelimit.New(forgotPerEmail, limitWindow),
		forgotByIP:    ratelimit.New(forgotPerIP, limitWindow),
		resetByIP:     ratelimit.New(resetPerIP, limitWindow),
	}
}

// Routes registers the two public endpoints on the (already scoped) /auth
// router. Neither needs a bearer token: the emailed link is the credential.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/password/forgot", h.Forgot)
	r.Post("/password/reset", h.Reset)
}

type forgotRequest struct {
	Email string `json:"email"`
}

type resetRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// acceptedResponse is deliberately the same for every well-formed request.
type acceptedResponse struct {
	Message string `json:"message"`
}

// Forgot handles POST /password/forgot. A well-formed request always answers
// 202 with the same body, whether or not the address belongs to an account.
func (h *Handler) Forgot(w http.ResponseWriter, r *http.Request) {
	if !h.forgotByIP.Allow(httpx.ClientIP(r)) {
		writeTooManyRequests(w)
		return
	}

	var req forgotRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if !h.forgotByEmail.Allow(NormalizeEmail(req.Email)) {
		writeTooManyRequests(w)
		return
	}

	if err := h.svc.RequestReset(r.Context(), req.Email); err != nil {
		writeError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, acceptedResponse{
		Message: "if the email belongs to an account, a reset link has been sent",
	})
}

// Reset handles POST /password/reset. It answers 204 on success; the user is not
// signed in, they go back to the login page.
func (h *Handler) Reset(w http.ResponseWriter, r *http.Request) {
	// A reset link is a credential; keep any intermediary from caching the answer.
	w.Header().Set("Cache-Control", "no-store")

	if !h.resetByIP.Allow(httpx.ClientIP(r)) {
		writeTooManyRequests(w)
		return
	}

	var req resetRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if err := h.svc.ResetPassword(r.Context(), req.Token, req.NewPassword); err != nil {
		writeError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

func writeTooManyRequests(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")
}

// writeError maps domain errors onto HTTP status codes. Only unexpected failures
// are logged, and the log line carries the error, never request data.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidInput):
		// Strip the sentinel prefix so the client sees just the reason.
		message := strings.TrimPrefix(err.Error(), auth.ErrInvalidInput.Error()+": ")
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)

	case errors.Is(err, ErrInvalidResetToken):
		// One response for unknown, used, expired and deactivated-account tokens.
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_reset_token", "invalid or expired reset link")

	default:
		log.Printf("handler: unexpected password reset error: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
