package catalog_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"

	"github.com/go-chi/chi/v5"
)

// newCatalogRouter mounts the catalog routes without the auth middleware, so
// these tests exercise path registration and request decoding only.
func newCatalogRouter() http.Handler {
	r := chi.NewRouter()
	catalog.NewHandler(catalog.NewService(catalog.NewMockRepository())).Routes(r)

	return r
}

func postJSON(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, req)

	return rec
}

// TestSimilarTracksRouteMounted pins the new path. It is the only route-level
// test in the package, so a silent un-mount would otherwise go unnoticed.
func TestSimilarTracksRouteMounted(t *testing.T) {
	rec := postJSON(t, "/tracks/similar", `{"seed":{"trackId":1},"limit":2}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /tracks/similar = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"tracks"`) {
		t.Errorf("body = %s, want a tracks envelope", rec.Body.String())
	}
}

func TestSimilarTracksRateLimit(t *testing.T) {
	router := newCatalogRouter()
	call := func(remoteAddr string) int {
		req := httptest.NewRequest(http.MethodPost, "/tracks/similar", strings.NewReader(`{"seed":{"trackId":1}}`))
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		return rec.Code
	}

	for i := 1; i <= 120; i++ {
		if code := call("192.0.2.1:1000"); code != http.StatusOK {
			t.Fatalf("request %d = %d, want 200", i, code)
		}
	}
	if code := call("192.0.2.1:2000"); code != http.StatusTooManyRequests {
		t.Errorf("request 121 = %d, want 429", code)
	}
	if code := call("192.0.2.2:1000"); code != http.StatusOK {
		t.Errorf("another address = %d, want 200", code)
	}
}

// TestNextRecommendationsRouteRemoved pins the hard cut: the old path must not
// answer, so re-registering it by accident fails the suite.
func TestNextRecommendationsRouteRemoved(t *testing.T) {
	rec := postJSON(t, "/recommendations/next", `{"seed":{"trackId":1}}`)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /recommendations/next = %d, want 404", rec.Code)
	}
}

// TestGetSimilarTracksRejectsWrongMethod pins that the catalog handler no
// longer owns GET /tracks/{id}: only POST /tracks/similar is registered here.
func TestGetSimilarTracksRejectsWrongMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/tracks/similar", nil)
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /tracks/similar = %d, want 405", rec.Code)
	}
}

func getSuggest(router http.Handler, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/search/suggest?"+query, nil))

	return rec
}

func TestSuggestTracks(t *testing.T) {
	rec := getSuggest(newCatalogRouter(), "q=roygbiv")

	want := `{"tracks":[{"id":"3","title":"Roygbiv","artistDisplay":"Boards of Canada"}]}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("GET /search/suggest = %d %s, want 200 %s", rec.Code, rec.Body.String(), want)
	}
}

func TestSuggestTracksInvalidLimit(t *testing.T) {
	for _, limit := range []string{"abc", "0", "-1", "21"} {
		if rec := getSuggest(newCatalogRouter(), "q=xtal&limit="+limit); rec.Code != http.StatusBadRequest {
			t.Errorf("limit=%s = %d, want 400", limit, rec.Code)
		}
	}
}

func TestSuggestTracksRateLimit(t *testing.T) {
	router := newCatalogRouter()
	for i := 1; i <= 300; i++ {
		if code := getSuggest(router, "q=xtal").Code; code != http.StatusOK {
			t.Fatalf("request %d = %d, want 200", i, code)
		}
	}
	if code := getSuggest(router, "q=xtal").Code; code != http.StatusTooManyRequests {
		t.Errorf("request 301 = %d, want 429", code)
	}
}

func TestSearchTracks(t *testing.T) {
	get := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		newCatalogRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/search?"+query, nil))
		return rec
	}

	rec := get("q=aphex&limit=1&offset=1")
	want := `{"tracks":[{"id":"2","title":"Windowlicker","artistDisplay":"Aphex Twin"}],"hasMore":false}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("GET /search = %d %s, want 200 %s", rec.Code, rec.Body.String(), want)
	}
	if body := get("q=aphex&limit=1").Body.String(); !strings.Contains(body, `"hasMore":true`) {
		t.Errorf("first page = %s, want hasMore", body)
	}
	for _, bad := range []string{"offset=-1", "offset=x", "limit=51", "offset=1001"} {
		if code := get("q=aphex&" + bad).Code; code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", bad, code)
		}
	}
}

func TestRandomTrack(t *testing.T) {
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tracks/random", nil))

	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), `{"id":"`) {
		t.Fatalf("GET /tracks/random = %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestListGenres(t *testing.T) {
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/genres", nil))

	want := `{"name":"Electronic---IDM","group":"Electronic","label":"IDM","trackCount":1}`
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("GET /genres = %d %s", rec.Code, rec.Body.String())
	}
}

func TestSearchTracksUnknownGenre(t *testing.T) {
	rec := httptest.NewRecorder()
	newCatalogRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/search?genre=Nope", nil))

	want := `{"tracks":[],"hasMore":false}`
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("GET /search?genre=Nope = %d %s", rec.Code, rec.Body.String())
	}
}
