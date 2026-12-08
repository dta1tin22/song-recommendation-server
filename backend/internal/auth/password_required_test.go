package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/golang-jwt/jwt/v5"
)

func TestPasswordlessTokenOpensOnlyPasswordRoutes(t *testing.T) {
	secret := []byte(jwtTestSecret)
	claims := validClaims()
	claims.PasswordRequired = true
	token := sign(t, jwt.SigningMethodHS256, secret, claims)

	for name, tc := range map[string]struct {
		middleware func([]byte) func(http.Handler) http.Handler
		want       int
	}{
		"protected route": {auth.RequireAuth, http.StatusForbidden},
		"password route":  {auth.RequireAuthAllowPasswordless, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		tc.middleware(secret)(http.HandlerFunc(echoUserID)).ServeHTTP(rec, req)

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d (%s)", name, rec.Code, tc.want, rec.Body)
		}
	}
}
