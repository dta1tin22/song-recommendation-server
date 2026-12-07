package catalog

import (
	"errors"
	"fmt"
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

	// Suggestions, result pages, genre lists and random picks share one budget. The search box calls as the
	// user types, so it is larger.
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
// lookup, track search, the genre list and the random pick.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/tracks/similar", h.SimilarTracks)
	r.Get("/search", h.SearchTracks)
	r.Get("/tracks/random", h.RandomTrack)
	r.Get("/genres", h.ListGenres)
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

type searchTracksResponse struct {
	Tracks  []TrackSuggestionDTO `json:"tracks"`
	HasMore bool                 `json:"hasMore"`
}

// SuggestTracks handles GET /api/v1/search/suggest?q=&limit=.
func (h *Handler) SuggestTracks(w http.ResponseWriter, r *http.Request) {
	if !h.allowSearch(w, r) {
		return
	}

	limit, ok := intParam(w, r, "limit", 1)
	if !ok {
		return
	}

	tracks, err := h.svc.SuggestTracks(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, suggestTracksResponse{Tracks: tracks})
}

// SearchTracks handles GET /api/v1/search?q=&genre=&limit=&offset=.
func (h *Handler) SearchTracks(w http.ResponseWriter, r *http.Request) {
	if !h.allowSearch(w, r) {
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

	tracks, hasMore, err := h.svc.SearchTracks(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("genre"), limit, offset)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, searchTracksResponse{Tracks: tracks, HasMore: hasMore})
}

func (h *Handler) allowSearch(w http.ResponseWriter, r *http.Request) bool {
	if h.suggestByIP.Allow(httpx.ClientIP(r)) {
		return true
	}
	httpx.WriteError(w, http.StatusTooManyRequests, "too_many_requests", "too many requests, try again later")

	return false
}

// intParam reads an optional integer query parameter; absent is 0. It writes the
// 400 itself when the value is not an integer of at least min.
func intParam(w http.ResponseWriter, r *http.Request, name string, min int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, true
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < min {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", fmt.Sprintf("%s must be an integer of at least %d", name, min))
		return 0, false
	}

	return value, true
}

type randomTrackResponse struct {
	ID int64 `json:"id,string"`
}

// RandomTrack handles GET /api/v1/tracks/random.
func (h *Handler) RandomTrack(w http.ResponseWriter, r *http.Request) {
	if !h.allowSearch(w, r) {
		return
	}

	id, err := h.svc.RandomTrackID(r.Context())
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	// A cached answer would make every visit land on the same track.
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, randomTrackResponse{ID: id})
}

type listGenresResponse struct {
	Genres []GenreDTO `json:"genres"`
}

// ListGenres handles GET /api/v1/genres.
func (h *Handler) ListGenres(w http.ResponseWriter, r *http.Request) {
	if !h.allowSearch(w, r) {
		return
	}

	genres, err := h.svc.ListGenres(r.Context())
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	// The tags only change when the catalog is re-indexed.
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.WriteJSON(w, http.StatusOK, listGenresResponse{Genres: genres})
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
