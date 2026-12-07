package track

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
)

const (
	// Metadata changes only when the catalog is re-imported, so a short shared
	// cache is safe. Errors are never cached.
	metadataCacheControl = "public, max-age=300"
	errorCacheControl    = "no-store"
)

// Handler exposes the public track metadata endpoint. Routes is mounted on the
// public router: no credential is read or required.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Routes registers the track paths relative to their mount point.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/tracks/{id}", h.GetTrack)
}

// GetTrack handles GET /api/v1/tracks/{id}. A non-numeric or non-positive id is
// the same 404 as a missing row, as the contract specifies.
func (h *Handler) GetTrack(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeTrackError(w, http.StatusNotFound, "not_found", "track not found")
		return
	}

	metadata, err := h.svc.GetTrackMetadata(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrTrackNotFound) {
			writeTrackError(w, http.StatusNotFound, "not_found", "track not found")
			return
		}

		log.Printf("handler: unexpected track error: %v", err)
		writeTrackError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	// Set before WriteJSON, which commits the headers with WriteHeader.
	w.Header().Set("Cache-Control", metadataCacheControl)
	httpx.WriteJSON(w, http.StatusOK, metadata)
}

// writeTrackError maps a domain error onto the shared error envelope and marks
// the response uncacheable.
func writeTrackError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Cache-Control", errorCacheControl)
	httpx.WriteError(w, status, code, message)
}
