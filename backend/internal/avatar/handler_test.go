package avatar_test

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/avatar"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/identity"

	"github.com/go-chi/chi/v5"
)

type fakeRepository map[int64][]byte

func (f fakeRepository) Get(_ context.Context, userID int64) ([]byte, error) {
	if stored, ok := f[userID]; ok {
		return stored, nil
	}
	return nil, avatar.ErrNotFound
}

func (f fakeRepository) Save(_ context.Context, userID int64, stored []byte) error {
	f[userID] = stored
	return nil
}

func (f fakeRepository) Delete(_ context.Context, userID int64) error {
	delete(f, userID)
	return nil
}

func newRouter(repo avatar.Repository) http.Handler {
	r := chi.NewRouter()
	avatar.NewHandler(avatar.NewService(repo)).Routes(r)
	return r
}

func call(h http.Handler, method string, userID int64, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/", bytes.NewReader(body))
	if userID != 0 {
		req = req.WithContext(identity.WithUserID(req.Context(), userID))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAvatarLifecycle(t *testing.T) {
	repo := fakeRepository{}
	h := newRouter(repo)

	if rec := call(h, http.MethodGet, 1, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET without avatar = %d", rec.Code)
	}

	upload := append(pngOf(t, 8, 8), []byte("trailing-payload")...)
	if rec := call(h, http.MethodPut, 1, upload); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body.String())
	}
	if bytes.Contains(repo[1], []byte("trailing-payload")) {
		t.Error("stored image kept bytes appended to the upload")
	}

	rec := call(h, http.MethodGet, 1, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	stored, err := jpeg.Decode(rec.Body)
	if err != nil {
		t.Fatalf("stored avatar is not a JPEG: %v", err)
	}
	// The upload was fully transparent, which must come out white, not black.
	if red, _, _, _ := stored.At(0, 0).RGBA(); red < 0xf000 {
		t.Errorf("transparent pixel became %#x, want white", red)
	}

	if rec := call(h, http.MethodGet, 2, nil); rec.Code != http.StatusNotFound {
		t.Errorf("another user's GET = %d, want 404", rec.Code)
	}

	for range 2 {
		if rec := call(h, http.MethodDelete, 1, nil); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE = %d", rec.Code)
		}
	}
	if len(repo) != 0 {
		t.Error("avatar was not deleted")
	}
}

func TestAvatarRejectsBadUploads(t *testing.T) {
	for name, tc := range map[string]struct {
		body []byte
		want int
	}{
		"empty":     {body: nil, want: http.StatusBadRequest},
		"not image": {body: []byte("<svg onload=alert(1)>"), want: http.StatusBadRequest},
		"too wide":  {body: pngOf(t, 513, 1), want: http.StatusBadRequest},
		"truncated": {body: pngOf(t, 8, 8)[:40], want: http.StatusBadRequest},
		"too large": {body: make([]byte, 512<<10+1), want: http.StatusRequestEntityTooLarge},
	} {
		repo := fakeRepository{}
		rec := call(newRouter(repo), http.MethodPut, 1, tc.body)
		if rec.Code != tc.want || len(repo) != 0 {
			t.Errorf("%s: status = %d, stored = %d, want %d and nothing", name, rec.Code, len(repo), tc.want)
		}
	}
}

func TestAvatarRequiresIdentity(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		if rec := call(newRouter(fakeRepository{}), method, 0, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without user = %d, want 401", method, rec.Code)
		}
	}
}

func TestAvatarUploadRateLimit(t *testing.T) {
	h := newRouter(fakeRepository{})
	upload := pngOf(t, 1, 1)
	for i := range 20 {
		if rec := call(h, http.MethodPut, 1, upload); rec.Code != http.StatusNoContent {
			t.Fatalf("upload %d = %d", i+1, rec.Code)
		}
	}
	if rec := call(h, http.MethodPut, 1, upload); rec.Code != http.StatusTooManyRequests {
		t.Errorf("upload 21 = %d, want 429", rec.Code)
	}
	if rec := call(h, http.MethodPut, 2, upload); rec.Code != http.StatusNoContent {
		t.Errorf("other user's upload = %d, want 204", rec.Code)
	}
}
