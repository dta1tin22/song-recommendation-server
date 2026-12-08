package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/apikey"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/avatar"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/catalog"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/emailverify"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/favorite"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/oauth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/passwordreset"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/config"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/mail"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/postgres"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/timezone"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/track"
)

func Run(cfg *config.Config) {
	// Before the pool is opened, so pgx decodes timestamptz into this location.
	if err := timezone.Configure(); err != nil {
		log.Fatalf("Load time zone %s: %v", timezone.Zone, err)
	}

	ctx := context.Background()
	dbPool := postgres.NewPool(ctx, cfg.DBUrl)
	defer dbPool.Close()

	var userRepo auth.UserRepository = auth.NewUserRepository(dbPool)
	var refreshRepo auth.RefreshTokenRepository = auth.NewRefreshTokenRepository(dbPool)
	var apiKeyRepo apikey.Repository = apikey.NewRepository(dbPool)
	// The interface-typed variable is the seam: the catalog reads Postgres, and
	// a future implementation can replace it without touching the rest of the
	// composition root.
	var catalogRepo catalog.Repository = catalog.NewRepository(dbPool)
	var metadataRepo track.Repository = track.NewRepository(dbPool)

	authService := auth.NewService(userRepo, refreshRepo, cfg.JWTSecret, cfg.JWTTTL, cfg.RefreshTokenTTL, cfg.BCryptCost)
	authHandler := auth.NewHandler(authService)
	apiKeyService := apikey.NewService(apiKeyRepo)
	apiKeyHandler := apikey.NewHandler(apiKeyService)
	catalogService := catalog.NewService(catalogRepo)
	catalogHandler := catalog.NewHandler(catalogService)
	metadataService := track.NewService(metadataRepo)
	metadataHandler := track.NewHandler(metadataService)

	avatarHandler := avatar.NewHandler(avatar.NewService(avatar.NewRepository(dbPool)))

	favoriteService := favorite.NewService(favorite.NewRepository(dbPool), similarFinder{catalog: catalogService})
	favoriteHandler := favorite.NewHandler(favoriteService)

	oauthRepo := oauth.NewRepository(dbPool)
	googleProvider := oauth.NewGoogleProvider(cfg.Google.ClientID, cfg.Google.ClientSecret, cfg.Google.RedirectURL)
	loginCodes := oauth.NewMemoryLoginCodeStore(oauth.LoginCodeTTL)
	oauthService := oauth.NewService(oauthRepo, googleProvider, authService, loginCodes)
	oauthHandler := oauth.NewHandler(oauthService, oauth.HandlerConfig{
		FrontendURL:  cfg.OAuth.FrontendURL,
		StateTTL:     cfg.OAuth.StateTTL,
		CookieSecret: []byte(cfg.OAuth.CookieSecret),
		CookieSecure: cfg.OAuth.CookieSecure,
	})

	// The code store sweeps on write, but an idle server must still release
	// entries abandoned by users who never loaded the callback page.
	sweepCtx, stopSweep := context.WithCancel(ctx)
	defer stopSweep()
	go loginCodes.SweepLoop(sweepCtx, time.Minute)

	mailer, err := mail.New(cfg.Mail.Driver, cfg.Mail.From, mail.GmailCredentials{
		ClientID:     cfg.Mail.GmailClientID,
		ClientSecret: cfg.Mail.GmailClientSecret,
		RefreshToken: cfg.Mail.GmailRefreshToken,
	})
	if err != nil {
		log.Fatalf("Create mailer: %v", err)
	}

	verifyService := emailverify.NewService(emailverify.NewRepository(dbPool), mailer, cfg.OAuth.FrontendURL)
	authService.SetVerificationSender(verifyService)
	verifyHandler := emailverify.NewHandler(verifyService)
	defer verifyService.Wait()

	resetRepo := passwordreset.NewRepository(dbPool)
	resetService := passwordreset.NewService(resetRepo, mailer, cfg.OAuth.FrontendURL, cfg.PasswordResetTTL, cfg.BCryptCost)
	resetHandler := passwordreset.NewHandler(resetService)
	// Reset emails are sent in the background; let any that are still in flight
	// finish when the server stops.
	defer resetService.Wait()

	r := NewRouter(cfg, authHandler, apiKeyHandler, oauthHandler, resetHandler, verifyHandler, catalogHandler, metadataHandler, avatarHandler, favoriteHandler)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.Port),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("Starting server on %s", srv.Addr)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server failed to start: %v", err)
		}
	case sig := <-sigCh:
		log.Printf("Received signal %s, shutting down", sig)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("Server shutdown failed: %v", err)
			_ = srv.Close()
		}
	}
}
