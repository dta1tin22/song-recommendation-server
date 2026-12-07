package config

import (
	"strings"
	"testing"
	"time"
)

// fakeEnv turns a map into the os.LookupEnv-shaped function loadFrom expects.
func fakeEnv(values map[string]string) envGetter {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

// validEnv is the smallest configuration that must be accepted.
func validEnv() map[string]string {
	return map[string]string{
		"JWT_SECRET":           "test-jwt-secret",
		"GOOGLE_CLIENT_ID":     "client-id.apps.googleusercontent.com",
		"GOOGLE_CLIENT_SECRET": "client-secret",
		"GOOGLE_REDIRECT_URL":  "http://localhost:8080/api/v1/auth/google/callback",
		"OAUTH_COOKIE_SECRET":  strings.Repeat("s", 32),
		"FRONTEND_URL":         "http://localhost:5173",
	}
}

func TestLoadFromValid(t *testing.T) {
	cfg, err := loadFrom(fakeEnv(validEnv()))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want default 8080", cfg.Port)
	}
	if cfg.JWTTTL != 24*time.Hour {
		t.Errorf("JWTTTL = %s, want 24h", cfg.JWTTTL)
	}
	if cfg.RefreshTokenTTL != 168*time.Hour {
		t.Errorf("RefreshTokenTTL = %s, want 168h", cfg.RefreshTokenTTL)
	}
	if cfg.Google.ClientID != "client-id.apps.googleusercontent.com" {
		t.Errorf("Google.ClientID = %q", cfg.Google.ClientID)
	}
	if cfg.Google.RedirectURL != "http://localhost:8080/api/v1/auth/google/callback" {
		t.Errorf("Google.RedirectURL = %q", cfg.Google.RedirectURL)
	}
	if cfg.OAuth.StateTTL != 10*time.Minute {
		t.Errorf("OAuth.StateTTL = %s, want default 10m", cfg.OAuth.StateTTL)
	}
	if cfg.OAuth.CookieSecure {
		t.Error("OAuth.CookieSecure = true for an http redirect URL")
	}
	if cfg.OAuth.FrontendURL != "http://localhost:5173" {
		t.Errorf("OAuth.FrontendURL = %q", cfg.OAuth.FrontendURL)
	}
}

func TestLoadFromDerivesSecureCookieFromRedirect(t *testing.T) {
	env := validEnv()
	env["GOOGLE_REDIRECT_URL"] = "https://api.example.com/api/v1/auth/google/callback"
	// An https deployment must not use the log mail driver (see the mail tests).
	env["MAIL_DRIVER"] = "http"
	env["MAIL_API_KEY"] = "test-mail-key"
	env["MAIL_FROM"] = "no-reply@example.com"

	cfg, err := loadFrom(fakeEnv(env))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}
	if !cfg.OAuth.CookieSecure {
		t.Error("OAuth.CookieSecure = false for an https redirect URL")
	}
}

func TestLoadFromMailDefaultsToLogDriver(t *testing.T) {
	cfg, err := loadFrom(fakeEnv(validEnv()))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}
	if cfg.Mail.Driver != MailDriverLog {
		t.Errorf("Mail.Driver = %q, want default %q", cfg.Mail.Driver, MailDriverLog)
	}
}

func TestLoadFromMailHTTPDriver(t *testing.T) {
	env := validEnv()
	env["MAIL_DRIVER"] = " HTTP "
	env["MAIL_API_KEY"] = " test-mail-key "
	env["MAIL_FROM"] = "Songs <no-reply@example.com>"

	cfg, err := loadFrom(fakeEnv(env))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}
	if cfg.Mail.Driver != MailDriverHTTP {
		t.Errorf("Mail.Driver = %q, want %q (case and spaces ignored)", cfg.Mail.Driver, MailDriverHTTP)
	}
	if cfg.Mail.APIKey != "test-mail-key" {
		t.Errorf("Mail.APIKey = %q, want it trimmed", cfg.Mail.APIKey)
	}
	if cfg.Mail.From != "Songs <no-reply@example.com>" {
		t.Errorf("Mail.From = %q", cfg.Mail.From)
	}
}

func TestLoadFromRejectsInvalidMailSettings(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string
	}{
		{
			name:    "unknown driver",
			mutate:  func(env map[string]string) { env["MAIL_DRIVER"] = "smtp" },
			wantErr: "invalid MAIL_DRIVER",
		},
		{
			name: "http driver without api key",
			mutate: func(env map[string]string) {
				env["MAIL_DRIVER"] = "http"
				env["MAIL_FROM"] = "no-reply@example.com"
			},
			wantErr: "MAIL_API_KEY is not set",
		},
		{
			name: "http driver with blank api key",
			mutate: func(env map[string]string) {
				env["MAIL_DRIVER"] = "http"
				env["MAIL_API_KEY"] = "   "
				env["MAIL_FROM"] = "no-reply@example.com"
			},
			wantErr: "MAIL_API_KEY is not set",
		},
		{
			name: "http driver without sender",
			mutate: func(env map[string]string) {
				env["MAIL_DRIVER"] = "http"
				env["MAIL_API_KEY"] = "test-mail-key"
			},
			wantErr: "MAIL_FROM is not set",
		},
		{
			name: "http driver with malformed sender",
			mutate: func(env map[string]string) {
				env["MAIL_DRIVER"] = "http"
				env["MAIL_API_KEY"] = "test-mail-key"
				env["MAIL_FROM"] = "not-an-email"
			},
			wantErr: "invalid MAIL_FROM",
		},
		{
			name: "log driver over https",
			mutate: func(env map[string]string) {
				env["GOOGLE_REDIRECT_URL"] = "https://api.example.com/api/v1/auth/google/callback"
				env["MAIL_DRIVER"] = "log"
			},
			wantErr: "MAIL_DRIVER=log is not allowed",
		},
		{
			// The default is "log", so forgetting MAIL_DRIVER in a deployment is
			// exactly the mistake this rule exists to catch.
			name: "default driver over https",
			mutate: func(env map[string]string) {
				env["GOOGLE_REDIRECT_URL"] = "https://api.example.com/api/v1/auth/google/callback"
			},
			wantErr: "MAIL_DRIVER=log is not allowed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			tt.mutate(env)

			cfg, err := loadFrom(fakeEnv(env))
			if err == nil {
				t.Fatalf("loadFrom accepted an invalid mail configuration: %+v", cfg)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadFromPasswordResetTTL(t *testing.T) {
	cfg, err := loadFrom(fakeEnv(validEnv()))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}
	if cfg.PasswordResetTTL != 30*time.Minute {
		t.Errorf("PasswordResetTTL = %s, want default 30m", cfg.PasswordResetTTL)
	}

	env := validEnv()
	env["PASSWORD_RESET_TTL_MINUTES"] = "60"
	cfg, err = loadFrom(fakeEnv(env))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}
	if cfg.PasswordResetTTL != time.Hour {
		t.Errorf("PasswordResetTTL = %s, want 1h", cfg.PasswordResetTTL)
	}
}

func TestLoadFromRejectsInvalidPasswordResetTTL(t *testing.T) {
	for _, raw := range []string{"abc", "0", "-5", "1441", "1.5"} {
		env := validEnv()
		env["PASSWORD_RESET_TTL_MINUTES"] = raw

		if cfg, err := loadFrom(fakeEnv(env)); err == nil {
			t.Errorf("PASSWORD_RESET_TTL_MINUTES=%q accepted: %+v", raw, cfg)
		} else if !strings.Contains(err.Error(), "PASSWORD_RESET_TTL_MINUTES") {
			t.Errorf("PASSWORD_RESET_TTL_MINUTES=%q: error %q does not name the variable", raw, err)
		}
	}
}

// The mail API key is private: a validation failure must never echo it.
func TestLoadFromDoesNotEchoMailAPIKey(t *testing.T) {
	const key = "re_super-secret-mail-key"
	env := validEnv()
	env["MAIL_DRIVER"] = "http"
	env["MAIL_API_KEY"] = key
	env["MAIL_FROM"] = "not-an-email"

	_, err := loadFrom(fakeEnv(env))
	if err == nil {
		t.Fatal("loadFrom accepted an invalid sender address")
	}
	if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "super-secret") {
		t.Errorf("error leaked the mail API key: %q", err)
	}
}

func TestLoadFromTrimsFrontendTrailingSlash(t *testing.T) {
	env := validEnv()
	env["FRONTEND_URL"] = "http://localhost:5173/"

	cfg, err := loadFrom(fakeEnv(env))
	if err != nil {
		t.Fatalf("loadFrom returned error: %v", err)
	}
	if cfg.OAuth.FrontendURL != "http://localhost:5173" {
		t.Errorf("OAuth.FrontendURL = %q, want the trailing slash removed", cfg.OAuth.FrontendURL)
	}
}

func TestLoadFromRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string
	}{
		{
			name:    "missing jwt secret",
			mutate:  func(env map[string]string) { delete(env, "JWT_SECRET") },
			wantErr: "JWT_SECRET is not set",
		},
		{
			name:    "missing google client id",
			mutate:  func(env map[string]string) { delete(env, "GOOGLE_CLIENT_ID") },
			wantErr: "GOOGLE_CLIENT_ID is not set",
		},
		{
			name:    "blank google client secret",
			mutate:  func(env map[string]string) { env["GOOGLE_CLIENT_SECRET"] = "  " },
			wantErr: "GOOGLE_CLIENT_SECRET is not set",
		},
		{
			name:    "relative redirect url",
			mutate:  func(env map[string]string) { env["GOOGLE_REDIRECT_URL"] = "/api/v1/auth/google/callback" },
			wantErr: "GOOGLE_REDIRECT_URL",
		},
		{
			name:    "non-http redirect url",
			mutate:  func(env map[string]string) { env["GOOGLE_REDIRECT_URL"] = "ftp://example.com/callback" },
			wantErr: "must be an absolute http(s) URL",
		},
		{
			name:    "redirect url with fragment",
			mutate:  func(env map[string]string) { env["GOOGLE_REDIRECT_URL"] = "http://localhost:8080/cb#frag" },
			wantErr: "must not contain a fragment",
		},
		{
			name:    "frontend url with query",
			mutate:  func(env map[string]string) { env["FRONTEND_URL"] = "http://localhost:5173/?x=1" },
			wantErr: "must not contain a query string",
		},
		{
			name:    "missing frontend url",
			mutate:  func(env map[string]string) { delete(env, "FRONTEND_URL") },
			wantErr: "FRONTEND_URL is not set",
		},
		{
			name:    "unparseable state ttl",
			mutate:  func(env map[string]string) { env["OAUTH_STATE_TTL"] = "ten minutes" },
			wantErr: "OAUTH_STATE_TTL",
		},
		{
			name:    "zero state ttl",
			mutate:  func(env map[string]string) { env["OAUTH_STATE_TTL"] = "0s" },
			wantErr: "must be a positive duration",
		},
		{
			name:    "negative state ttl",
			mutate:  func(env map[string]string) { env["OAUTH_STATE_TTL"] = "-1m" },
			wantErr: "must be a positive duration",
		},
		{
			name:    "state ttl over the cap",
			mutate:  func(env map[string]string) { env["OAUTH_STATE_TTL"] = "2h" },
			wantErr: "must not exceed",
		},
		{
			name:    "short cookie secret",
			mutate:  func(env map[string]string) { env["OAUTH_COOKIE_SECRET"] = "too-short" },
			wantErr: "OAUTH_COOKIE_SECRET must be at least",
		},
		{
			name:    "invalid jwt ttl",
			mutate:  func(env map[string]string) { env["JWT_EXPIRY_HOURS"] = "abc" },
			wantErr: "JWT_EXPIRY_HOURS",
		},
		{
			name:    "non-positive refresh ttl",
			mutate:  func(env map[string]string) { env["REFRESH_TOKEN_TTL_HOURS"] = "0" },
			wantErr: "REFRESH_TOKEN_TTL_HOURS",
		},
		{
			name:    "bcrypt cost out of range",
			mutate:  func(env map[string]string) { env["BCRYPT_COST"] = "99" },
			wantErr: "BCRYPT_COST",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			tt.mutate(env)

			cfg, err := loadFrom(fakeEnv(env))
			if err == nil {
				t.Fatalf("loadFrom accepted an invalid configuration: %+v", cfg)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

// The client secret is private: a validation failure must never echo it.
func TestLoadFromDoesNotEchoClientSecret(t *testing.T) {
	const secret = "super-secret-value"
	env := validEnv()
	env["GOOGLE_CLIENT_SECRET"] = secret
	env["FRONTEND_URL"] = "not-a-url"

	_, err := loadFrom(fakeEnv(env))
	if err == nil {
		t.Fatal("loadFrom accepted an invalid frontend URL")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error leaked the client secret: %q", err)
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Errorf("error leaked part of the client secret: %q", err)
	}
}
