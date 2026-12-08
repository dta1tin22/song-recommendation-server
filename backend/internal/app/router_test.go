package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/config"
)

// TestSimilarTracksIsPublic goes through the real router, so putting the lookup
// back behind an auth middleware fails here. The other handlers are never
// called and stay nil.
func TestSimilarTracksIsPublic(t *testing.T) {
	catalogHandler := catalog.NewHandler(catalog.NewService(catalog.NewMockRepository()))
	router := NewRouter(&config.Config{}, nil, nil, nil, nil, nil, catalogHandler, nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tracks/similar",
		strings.NewReader(`{"seed":{"trackId":1}}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/tracks/similar without a token = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
}

// TestFavoritesRequireAToken fails if the subtree is mounted without the JWT
// middleware.
func TestFavoritesRequireAToken(t *testing.T) {
	router := NewRouter(&config.Config{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	for _, target := range []string{
		"GET /api/v1/favorites",
		"GET /api/v1/favorites/ids",
		"GET /api/v1/favorites/recommendations",
		"PUT /api/v1/favorites/1",
		"DELETE /api/v1/favorites/1",
	} {
		method, path, _ := strings.Cut(target, " ")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a token = %d, want 401", target, rec.Code)
		}
	}
}
