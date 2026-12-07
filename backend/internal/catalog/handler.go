package catalog

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/ratelimit"

	"github.com/go-chi/chi/v5"
)

const (
	// The lookup is public and each call runs a vector search, so it is limited
	// per client address. The window is short because ordinary browsing makes
	// one call per track page.
	similarPerIP       = 120
	similarLimitWindow = time.Minute

	// The search box calls this as the user types, so the budget is larger.
	suggestPerIP       = 300
	suggestLimitWindow = time.Minute
)

// Handler exposes the catalog endpoints. They are public, so nothing here reads
// credentials.
type Handler struct {
	svc *Service

	similarByIP *ratelimit.Limiter
	suggestByIP *ratelimit.Limiter
}

func NewHandler(svc *Service) *Handler {
	return &Handler{
		svc:         svc,
		similarByIP: ratelimit.New(similarPerIP, similarLimitWindow),
		suggestByIP: ratelimit.New(suggestPerIP, suggestLimitWindow),
	}
}

// Routes registers the catalog paths relative to their mount point. Track
// metadata lives in the track package; this handler owns the similar-track
// lookup and the search suggestions.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/tracks/similar", h.SimilarTracks)
	r.Get("/search/suggest", h.SuggestTracks)
}

// seedRequest is the wire form of a seed track. Field names are camelCase for
// the same reason dto.go is: the contract is consumed from TypeScript. IDs are
// JSON numbers in requests; only responses stringify them.
type seedRequest struct {
	TrackID       *int64  `json:"trackId"`
	Title         string  `json:"title"`
	ArtistDisplay string  `json:"artistDisplay"`
	PrimaryMBID   *string `json:"primaryMbid"`
	AcoustID      *string `json:"acoustidId"`
	DurationMS    *int64  `json:"durationMs"`
}

// toInput maps the wire type onto the domain input. A nil receiver covers an
// absent seed object; the service then rejects it as empty.
func (s *seedRequest) toInput() TrackSeedInput {
	if s == nil {
		return TrackSeedInput{}
	}

	return TrackSeedInput{
		TrackID:       s.TrackID,
		Title:         s.Title,
		ArtistDisplay: s.ArtistDisplay,
		PrimaryMBID:   s.PrimaryMBID,
		AcoustID:      s.AcoustID,
		DurationMS:    s.DurationMS,
	}
}

type similarTracksRequest struct {
	Seed            *seedRequest `json:"seed"`
	ExcludeTrackIDs []int64      `json:"exclude_track_ids"`
	Limit           int          `json:"limit"`
}

// similarTracksResponse wraps the page so the envelope can grow (cursor, echo
// of the applied limit) without changing the tracks representation.
type similarTracksResponse struct {
	Tracks []TrackSummaryDTO `json:"tracks"`
}

// SimilarTracks handles POST /api/v1/tracks/similar.
func (h *Handler) SimilarTracks(w http.ResponseWriter, r *http.Request) {
	if !h.similarByIP.Allow(httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")
		return
	}

	var req similarTracksRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	tracks, err := h.svc.SimilarTracks(r.Context(), req.Seed.toInput(), req.ExcludeTrackIDs, req.Limit)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, similarTracksResponse{Tracks: tracks})
}

type suggestTracksResponse struct {
	Tracks []TrackSuggestionDTO `json:"tracks"`
}

// SuggestTracks handles GET /api/v1/search/suggest?q=&limit=.
func (h *Handler) SuggestTracks(w http.ResponseWriter, r *http.Request) {
	if !h.suggestByIP.Allow(httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")
		return
	}

	params := r.URL.Query()

	limit := 0
	if raw := params.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return
		}
		limit = value
	}

	tracks, err := h.svc.SuggestTracks(r.Context(), params.Get("q"), limit)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, suggestTracksResponse{Tracks: tracks})
}

// writeCatalogError maps catalog domain errors onto HTTP status codes. Only
// unexpected failures are logged; validation and misses are expected traffic.
func writeCatalogError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		// Strip the sentinel prefix so the envelope carries only the specific
		// reason, as apikey does.
		message := strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)

	case errors.Is(err, ErrTrackNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "track not found")

	default:
		log.Printf("handler: unexpected catalog error: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}
