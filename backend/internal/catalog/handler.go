package catalog

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
)

// Handler exposes the catalog endpoints. Routes is mounted on an
// already-protected router: authentication is the router's responsibility, so
// nothing here reads credentials.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Routes registers the catalog paths relative to their mount point. The
// recommendation path lives under a different resource root but shares the
// auth-protected group, so both are registered in one place.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/tracks/{id}", h.GetTrack)
	r.Post("/recommendations/next", h.NextRecommendations)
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

type nextRequest struct {
	Seed            *seedRequest `json:"seed"`
	ExcludeTrackIDs []int64      `json:"exclude_track_ids"`
	Limit           int          `json:"limit"`
}

// nextResponse wraps the page so the envelope can grow (cursor, echo of the
// applied limit) without changing the tracks representation.
type nextResponse struct {
	Tracks []TrackSummaryDTO `json:"tracks"`
}

// GetTrack handles GET /api/v1/tracks/{id}.
func (h *Handler) GetTrack(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		// A non-numeric segment cannot name a track either, so both cases are
		// the same 404. Keeping them identical stops the path from being used
		// as a probe for which ids are syntactically valid.
		httpx.WriteError(w, http.StatusNotFound, "not_found", "track not found")
		return
	}

	detail, err := h.svc.GetTrackDetail(r.Context(), id)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, detail)
}

// NextRecommendations handles POST /api/v1/recommendations/next.
func (h *Handler) NextRecommendations(w http.ResponseWriter, r *http.Request) {
	var req nextRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteDecodeError(w, err)
		return
	}

	tracks, err := h.svc.NextRecommendations(r.Context(), req.Seed.toInput(), req.ExcludeTrackIDs, req.Limit)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, nextResponse{Tracks: tracks})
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
