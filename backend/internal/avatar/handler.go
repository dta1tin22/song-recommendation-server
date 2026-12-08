package avatar

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/identity"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/ratelimit"

	"github.com/go-chi/chi/v5"
)

const (
	maxUploadBytes = 512 << 10 // 512 KiB

	uploadsPerUser = 20
	uploadWindow   = time.Hour
)

type Handler struct {
	svc     *Service
	uploads *ratelimit.Limiter
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, uploads: ratelimit.New(uploadsPerUser, uploadWindow)}
}

// Routes registers the avatar endpoints on the supplied (already protected and
// scoped) router. They always act on the caller's own avatar.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/", h.Get)
	r.Put("/", h.Save)
	r.Delete("/", h.Delete)
}

// Get handles GET /api/v1/account/avatar.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	image, err := h.svc.Get(r.Context(), userID)
	if err != nil {
		writeAvatarError(w, err)
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(image)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := w.Write(image); err != nil {
		log.Printf("handler: write avatar: %v", err)
	}
}

// Save handles PUT /api/v1/account/avatar. The body is the image file itself.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	if !h.uploads.Allow(strconv.FormatInt(userID, 10)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many uploads, try again later")
		return
	}

	upload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "image is too large")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid_body", "could not read request body")
		return
	}

	if err := h.svc.Save(r.Context(), userID, upload); err != nil {
		writeAvatarError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Delete handles DELETE /api/v1/account/avatar.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	if err := h.svc.Delete(r.Context(), userID); err != nil {
		writeAvatarError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func authenticatedUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, ok := identity.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return 0, false
	}

	return userID, true
}

func writeAvatarError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		message := strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)

	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "avatar not found")

	default:
		log.Printf("handler: unexpected avatar error: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
