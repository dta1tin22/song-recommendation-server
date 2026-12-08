package emailverify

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
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/secret"

	"github.com/go-chi/chi/v5"
)

const (
	// Resend sends email, and verify checks a password, so both are limited.
	resendPerIdentifier = 5
	resendPerIP         = 20
	verifyPerToken      = 10
	verifyPerIP         = 30
	limitWindow         = time.Hour
)

// VerificationService is the handler's view of the domain.
type VerificationService interface {
	Resend(ctx context.Context, identifier string) error
	Verify(ctx context.Context, token, password string) error
}

type Handler struct {
	svc VerificationService

	resendByIdentifier *ratelimit.Limiter
	resendByIP         *ratelimit.Limiter
	verifyByToken      *ratelimit.Limiter
	verifyByIP         *ratelimit.Limiter
}

func NewHandler(svc VerificationService) *Handler {
	return &Handler{
		svc:                svc,
		resendByIdentifier: ratelimit.New(resendPerIdentifier, limitWindow),
		resendByIP:         ratelimit.New(resendPerIP, limitWindow),
		verifyByToken:      ratelimit.New(verifyPerToken, limitWindow),
		verifyByIP:         ratelimit.New(verifyPerIP, limitWindow),
	}
}

// Routes registers the two public endpoints on the (already scoped) /auth
// router. An unverified account has no session, so neither takes a bearer token.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/email/verify", h.Verify)
	r.Post("/email/resend", h.Resend)
}

type verifyRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// resendRequest takes a username or an email, like /login.
type resendRequest struct {
	Identifier string `json:"username"`
}

type acceptedResponse struct {
	Message string `json:"message"`
}

// Verify handles POST /email/verify. It answers 204; the user then logs in.
func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if !h.verifyByIP.Allow(httpx.ClientIP(r)) {
		writeTooManyRequests(w)
		return
	}

	var req verifyRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if !h.verifyByToken.Allow(secret.Hash(strings.TrimSpace(req.Token))) {
		writeTooManyRequests(w)
		return
	}

	if err := h.svc.Verify(r.Context(), req.Token, req.Password); err != nil {
		writeError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// Resend handles POST /email/resend. A well-formed request always answers 202
// with the same body.
func (h *Handler) Resend(w http.ResponseWriter, r *http.Request) {
	if !h.resendByIP.Allow(httpx.ClientIP(r)) {
		writeTooManyRequests(w)
		return
	}

	var req resendRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	if !h.resendByIdentifier.Allow(NormalizeIdentifier(req.Identifier)) {
		writeTooManyRequests(w)
		return
	}

	if err := h.svc.Resend(r.Context(), req.Identifier); err != nil {
		writeError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, acceptedResponse{
		Message: "if the account is waiting for verification, a link has been sent",
	})
}

func writeTooManyRequests(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidInput):
		message := strings.TrimPrefix(err.Error(), auth.ErrInvalidInput.Error()+": ")
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)

	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "wrong password")

	case errors.Is(err, ErrInvalidToken):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_verification_token", "invalid or expired verification link")

	default:
		log.Printf("handler: unexpected email verification error: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
