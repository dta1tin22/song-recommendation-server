package app

import (
	"net/http"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/apikey"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/avatar"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/emailverify"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/favorite"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/oauth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/passwordreset"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/config"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/httpx"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/track"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

func NewRouter(
	cfg *config.Config,
	authHandler *auth.Handler,
	apiKeyHandler *apikey.Handler,
	oauthHandler *oauth.Handler,
	resetHandler *passwordreset.Handler,
	verifyHandler *emailverify.Handler,
	catalogHandler *catalog.Handler,
	trackHandler *track.Handler,
	avatarHandler *avatar.Handler,
	favoriteHandler *favorite.Handler,
) *chi.Mux {
	r := chi.NewRouter()
	r.Use(requestLogger)
	r.Use(chimiddleware.Recoverer)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "resource not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			authHandler.Routes(r)

			// Public by design: the visitor has forgotten their password, so
			// there is no bearer token. The emailed single-use link is the
			// credential, and both endpoints are rate limited.
			resetHandler.Routes(r)

			// Public for the same reason: an unverified account has no session.
			verifyHandler.Routes(r)

			// Session-bound endpoints share the subtree but not the public
			// credentials: exactly one bearer token opens this group.
			r.Group(func(r chi.Router) {
				r.Use(auth.RequireAuthAllowPasswordless([]byte(cfg.JWTSecret)))
				authHandler.ProtectedRoutes(r)
			})

			// Public by design: Google cannot send a JWT. The signed state
			// cookie plus PKCE protects the callback.
			r.Route("/google", func(r chi.Router) {
				oauthHandler.Routes(r)
			})
		})

		// Track metadata and similar-track lookups are public: guests may use
		// them without a JWT or API key. The lookup is rate limited.
		trackHandler.Routes(r)
		catalogHandler.Routes(r)

		r.Route("/account/avatar", func(r chi.Router) {
			r.Use(auth.RequireAuth([]byte(cfg.JWTSecret)))
			avatarHandler.Routes(r)
		})

		r.Route("/favorites", func(r chi.Router) {
			r.Use(auth.RequireAuth([]byte(cfg.JWTSecret)))
			favoriteHandler.Routes(r)
		})

		r.Route("/api-keys", func(r chi.Router) {
			r.Use(auth.RequireAuth([]byte(cfg.JWTSecret)))
			apiKeyHandler.Routes(r)
		})
	})

	return r
}
