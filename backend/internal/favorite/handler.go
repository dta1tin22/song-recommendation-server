package favorite

import (
	"context"
	"errors"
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
	writesPerUser = 120
	// Each recommendation request runs several vector searches.
	recommendationsPerUser = 20
	limitWindow            = time.Minute
)

type Handler struct {
	svc             *Service
	writes          *ratelimit.Limiter
	recommendations *ratelimit.Limiter
}

func NewHandler(svc *Service) *Handler {
	return &Handler{
		svc:             svc,
		writes:          ratelimit.New(writesPerUser, limitWindow),
		recommendations: ratelimit.New(recommendationsPerUser, limitWindow),
	}
}

// Routes registers the favorite endpoints on the supplied (already protected and
// scoped) router. They always act on the caller's own list.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/", h.List)
	r.Get("/ids", h.IDs)
	r.Get("/recommendations", h.Recommendations)
	r.Put("/{trackId}", h.Add)
	r.Delete("/{trackId}", h.Remove)
}

type listResponse struct {
	Tracks  []Favorite `json:"tracks"`
	HasMore bool       `json:"hasMore"`
}

type idsResponse struct {
	IDs []string `json:"ids"`
}

type recommendationsResponse struct {
	Tracks []Recommendation `json:"tracks"`
}

// List handles GET /api/v1/favorites?limit=&offset=.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}
	limit, ok := intParam(w, r, "limit", 1)
	if !ok {
		return
	}
	offset, ok := intParam(w, r, "offset", 0)
	if !ok {
		return
	}

	favorites, hasMore, err := h.svc.List(r.Context(), userID, limit, offset)
	if err != nil {
		writeFavoriteError(w, err)
		return
	}

	writePrivateJSON(w, listResponse{Tracks: favorites, HasMore: hasMore})
}

// IDs handles GET /api/v1/favorites/ids.
func (h *Handler) IDs(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	ids, err := h.svc.IDs(r.Context(), userID)
	if err != nil {
		writeFavoriteError(w, err)
		return
	}

	response := idsResponse{IDs: make([]string, len(ids))}
	for i, id := range ids {
		response.IDs[i] = strconv.FormatInt(id, 10)
	}
	writePrivateJSON(w, response)
}

// Recommendations handles GET /api/v1/favorites/recommendations?limit=.
func (h *Handler) Recommendations(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok || !allow(w, h.recommendations, userID) {
		return
	}
	limit, ok := intParam(w, r, "limit", 1)
	if !ok {
		return
	}

	tracks, err := h.svc.Recommendations(r.Context(), userID, limit)
	if err != nil {
		writeFavoriteError(w, err)
		return
	}

	writePrivateJSON(w, recommendationsResponse{Tracks: tracks})
}

// Add handles PUT /api/v1/favorites/{trackId}.
func (h *Handler) Add(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, h.svc.Add)
}

// Remove handles DELETE /api/v1/favorites/{trackId}.
func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, h.svc.Remove)
}

func (h *Handler) change(w http.ResponseWriter, r *http.Request, apply func(ctx context.Context, userID, trackID int64) error) {
	userID, ok := authenticatedUserID(w, r)
	if !ok || !allow(w, h.writes, userID) {
		return
	}

	trackID, err := strconv.ParseInt(chi.URLParam(r, "trackId"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "track id must be an integer")
		return
	}

	if err := apply(r.Context(), userID, trackID); err != nil {
		writeFavoriteError(w, err)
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

func allow(w http.ResponseWriter, limiter *ratelimit.Limiter, userID int64) bool {
	if limiter.Allow(strconv.FormatInt(userID, 10)) {
		return true
	}
	httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")

	return false
}

// intParam reads an optional integer query parameter; absent is 0.
func intParam(w http.ResponseWriter, r *http.Request, name string, min int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, true
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < min {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", name+" must be an integer of at least "+strconv.Itoa(min))
		return 0, false
	}

	return value, true
}

// writePrivateJSON keeps one user's list out of shared and browser caches.
func writePrivateJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Cache-Control", "private, no-store")
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func writeFavoriteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		message := strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)

	case errors.Is(err, ErrTrackNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "track not found")

	case errors.Is(err, ErrLimitReached):
		httpx.WriteError(w, http.StatusConflict, "favorite_limit_reached", "you have reached the favorite limit")

	default:
		log.Printf("handler: unexpected favorite error: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
