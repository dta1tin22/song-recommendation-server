package config

import (
	"errors"
	"fmt"
	"log"
	netmail "net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

const (
	defaultJWTTTLHours = 24

	// 7 days: long enough that clients rarely need to re-authenticate, short
	// enough that a stolen token expires on its own.
	defaultRefreshTokenTTLHours = 168

	// The OAuth state cookie only has to survive the Google round-trip.
	defaultOAuthStateTTL = 10 * time.Minute

	// An hour is already far longer than a login should ever take; capping the
	// value keeps a typo (e.g. "10h") from creating a long-lived bearer cookie.
	maxOAuthStateTTL = time.Hour

	// 256 bits of key material for the HMAC that protects the state cookie.
	minOAuthCookieSecretBytes = 32

	// A reset link is a bearer credential delivered over email, so it is short
	// lived: 30 minutes by default, and never more than a day.
	defaultPasswordResetTTLMinutes = 30
	maxPasswordResetTTLMinutes     = 24 * 60
)

type Config struct {
	Port      string
	DBUrl     string
	JWTSecret string
	JWTTTL    time.Duration
	// RefreshTokenTTL is how long a refresh token stays valid. Rotation gives
	// each individual token this lifetime from the moment it is issued.
	RefreshTokenTTL time.Duration
	BCryptCost      int

	// Google holds the OAuth client used by the Google sign-in flow.
	Google GoogleConfig
	// OAuth holds the settings shared by the sign-in flow itself (state cookie
	// and the browser redirect target).
	OAuth OAuthConfig
	// Mail selects how transactional email (password-reset links) is delivered.
	Mail MailConfig
	// PasswordResetTTL is how long an emailed reset link stays valid.
	PasswordResetTTL time.Duration
}

// Supported values for MAIL_DRIVER.
const (
	// MailDriverLog writes the message to the application log. Development only.
	MailDriverLog = "log"
	// MailDriverGmail sends the message through the Gmail API.
	MailDriverGmail = "gmail"
)

// MailConfig describes the mail transport. GmailClientSecret and
// GmailRefreshToken are private: they must never be logged, serialized or
// exposed to the frontend.
type MailConfig struct {
	// Driver is MailDriverLog or MailDriverGmail.
	Driver string
	// From is the sender address. Required for MailDriverGmail.
	From string
	// The OAuth client and refresh token of the sending account, required for
	// MailDriverGmail. Unrelated to GoogleConfig, which is for sign-in.
	GmailClientID     string
	GmailClientSecret string
	GmailRefreshToken string
}

// GoogleConfig is the Google Cloud OAuth client. ClientSecret is private: it
// must never be logged, serialized or exposed to the frontend.
type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// OAuthConfig covers the browser-facing half of the flow.
type OAuthConfig struct {
	StateTTL time.Duration
	// CookieSecret signs the short-lived state cookie. It is deliberately
	// separate from JWTSecret so rotating one does not affect the other.
	CookieSecret string
	// CookieSecure is derived from the redirect URL scheme: https in
	// production, http for local development.
	CookieSecure bool
	FrontendURL  string
}

// LoadConfig is the only place that exits the process. Everything it needs is
// validated by loadFrom, which returns an error so the rules can be tested
// without os.Exit.
func LoadConfig() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system env variables")
	}

	cfg, err := loadFrom(os.LookupEnv)
	if err != nil {
		log.Fatal(err)
	}

	return cfg
}

// envGetter matches os.LookupEnv so tests can supply a map instead.
type envGetter func(key string) (string, bool)

// loadFrom validates the whole configuration. An unparseable or non-positive
// TTL, a missing secret or a malformed URL is an error, never a silent default.
func loadFrom(getenv envGetter) (*Config, error) {
	jwtSecret := envOr(getenv, "JWT_SECRET", "")
	if jwtSecret == "" {
		return nil, errors.New("JWT_SECRET is not set: refusing to start without a token signing secret")
	}

	jwtTTL, err := jwtTTLFromEnv(getenv)
	if err != nil {
		return nil, err
	}

	refreshTTL, err := refreshTokenTTLFromEnv(getenv)
	if err != nil {
		return nil, err
	}

	bcryptCost, err := bcryptCostFromEnv(getenv)
	if err != nil {
		return nil, err
	}

	google, err := googleConfigFromEnv(getenv)
	if err != nil {
		return nil, err
	}

	oauth, err := oauthConfigFromEnv(getenv, strings.HasPrefix(strings.ToLower(google.RedirectURL), "https://"))
	if err != nil {
		return nil, err
	}

	// Needs oauth.CookieSecure: the https redirect URL is the only signal this
	// codebase has that the API is deployed rather than running locally.
	mail, err := mailConfigFromEnv(getenv, oauth.CookieSecure)
	if err != nil {
		return nil, err
	}

	resetTTL, err := passwordResetTTLFromEnv(getenv)
	if err != nil {
		return nil, err
	}

	return &Config{
		Port:            envOr(getenv, "PORT", "8080"),
		DBUrl:           envOr(getenv, "DB_URL", ""),
		JWTSecret:       jwtSecret,
		JWTTTL:          jwtTTL,
		RefreshTokenTTL: refreshTTL,
		BCryptCost:      bcryptCost,
		Google:          google,
		OAuth:           oauth,
		Mail:            mail,

		PasswordResetTTL: resetTTL,
	}, nil
}

// passwordResetTTLFromEnv reads PASSWORD_RESET_TTL_MINUTES with the same
// fail-fast rule as the other TTLs. The cap keeps a typo from creating a
// reset link that stays dangerous for days.
func passwordResetTTLFromEnv(getenv envGetter) (time.Duration, error) {
	raw := envOr(getenv, "PASSWORD_RESET_TTL_MINUTES", strconv.Itoa(defaultPasswordResetTTLMinutes))
	minutes, err := strconv.Atoi(raw)
	if err != nil || minutes <= 0 {
		return 0, fmt.Errorf("invalid PASSWORD_RESET_TTL_MINUTES %q: must be a positive integer", raw)
	}
	if minutes > maxPasswordResetTTLMinutes {
		return 0, fmt.Errorf("invalid PASSWORD_RESET_TTL_MINUTES %q: must not exceed %d", raw, maxPasswordResetTTLMinutes)
	}
	return time.Duration(minutes) * time.Minute, nil
}

// mailConfigFromEnv reads the mail transport settings.
//
// The driver defaults to "log" so a fresh checkout runs without a mail account,
// but an unknown value is an error rather than a silent fallback. Because the
// log driver prints reset links (credentials) to the log, it is refused when
// production is signalled by an https deployment; secure carries that signal.
// Secret values are never echoed in an error, only their variable names.
func mailConfigFromEnv(getenv envGetter, secure bool) (MailConfig, error) {
	driver := strings.ToLower(strings.TrimSpace(envOr(getenv, "MAIL_DRIVER", MailDriverLog)))

	switch driver {
	case MailDriverLog:
		if secure {
			return MailConfig{}, errors.New("MAIL_DRIVER=log is not allowed when GOOGLE_REDIRECT_URL uses https: it would write password-reset links to the log; set MAIL_DRIVER=gmail")
		}
		return MailConfig{Driver: driver}, nil

	case MailDriverGmail:
		cfg := MailConfig{Driver: driver}
		for _, v := range []struct {
			name string
			dst  *string
		}{
			{"GMAIL_CLIENT_ID", &cfg.GmailClientID},
			{"GMAIL_CLIENT_SECRET", &cfg.GmailClientSecret},
			{"GMAIL_REFRESH_TOKEN", &cfg.GmailRefreshToken},
		} {
			*v.dst = strings.TrimSpace(envOr(getenv, v.name, ""))
			if *v.dst == "" {
				return MailConfig{}, fmt.Errorf("%s is not set: MAIL_DRIVER=gmail requires it", v.name)
			}
		}

		from, err := mailFromEnv(getenv)
		if err != nil {
			return MailConfig{}, err
		}
		cfg.From = from
		return cfg, nil

	default:
		return MailConfig{}, fmt.Errorf("invalid MAIL_DRIVER %q: must be %q or %q", driver, MailDriverLog, MailDriverGmail)
	}
}

// mailFromEnv reads MAIL_FROM, the sender of real email.
func mailFromEnv(getenv envGetter) (string, error) {
	from := strings.TrimSpace(envOr(getenv, "MAIL_FROM", ""))
	if from == "" {
		return "", errors.New("MAIL_FROM is not set: MAIL_DRIVER=gmail requires a sender address")
	}
	if _, err := netmail.ParseAddress(from); err != nil {
		return "", fmt.Errorf("invalid MAIL_FROM %q: not a valid email address", from)
	}
	return from, nil
}

// googleConfigFromEnv reads the OAuth client. The client secret's value is never
// echoed in an error, only its variable name.
func googleConfigFromEnv(getenv envGetter) (GoogleConfig, error) {
	clientID := strings.TrimSpace(envOr(getenv, "GOOGLE_CLIENT_ID", ""))
	if clientID == "" {
		return GoogleConfig{}, errors.New("GOOGLE_CLIENT_ID is not set: Google sign-in requires an OAuth client")
	}

	clientSecret := strings.TrimSpace(envOr(getenv, "GOOGLE_CLIENT_SECRET", ""))
	if clientSecret == "" {
		return GoogleConfig{}, errors.New("GOOGLE_CLIENT_SECRET is not set: Google sign-in requires an OAuth client secret")
	}

	redirectURL, err := parseAbsoluteHTTPURL("GOOGLE_REDIRECT_URL", envOr(getenv, "GOOGLE_REDIRECT_URL", ""), false)
	if err != nil {
		return GoogleConfig{}, err
	}

	return GoogleConfig{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
	}, nil
}

// oauthConfigFromEnv reads the state-cookie and frontend settings. secure is
// derived from the Google redirect URL so a production https deployment gets a
// Secure cookie without another flag to keep in sync.
func oauthConfigFromEnv(getenv envGetter, secure bool) (OAuthConfig, error) {
	rawTTL := envOr(getenv, "OAUTH_STATE_TTL", defaultOAuthStateTTL.String())
	stateTTL, err := time.ParseDuration(rawTTL)
	if err != nil || stateTTL <= 0 {
		return OAuthConfig{}, fmt.Errorf("invalid OAUTH_STATE_TTL %q: must be a positive duration", rawTTL)
	}
	if stateTTL > maxOAuthStateTTL {
		return OAuthConfig{}, fmt.Errorf("invalid OAUTH_STATE_TTL %q: must not exceed %s", rawTTL, maxOAuthStateTTL)
	}

	cookieSecret := envOr(getenv, "OAUTH_COOKIE_SECRET", "")
	if len(cookieSecret) < minOAuthCookieSecretBytes {
		return OAuthConfig{}, fmt.Errorf("OAUTH_COOKIE_SECRET must be at least %d bytes", minOAuthCookieSecretBytes)
	}

	frontendURL, err := parseAbsoluteHTTPURL("FRONTEND_URL", envOr(getenv, "FRONTEND_URL", ""), true)
	if err != nil {
		return OAuthConfig{}, err
	}

	return OAuthConfig{
		StateTTL:     stateTTL,
		CookieSecret: cookieSecret,
		CookieSecure: secure,
		FrontendURL:  frontendURL,
	}, nil
}

// parseAbsoluteHTTPURL validates a browser-facing URL. rejectQuery also trims a
// trailing slash, because FRONTEND_URL is used as a base for fixed paths. The
// Google redirect URL is deliberately left byte-for-byte intact: it must match
// the URI registered in Google Cloud exactly.
func parseAbsoluteHTTPURL(name, raw string, rejectQuery bool) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%s is not set", name)
	}

	u, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("invalid %s %q: not a valid URL", name, value)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("invalid %s %q: must be an absolute http(s) URL", name, value)
	}
	if u.Host == "" {
		return "", fmt.Errorf("invalid %s %q: missing host", name, value)
	}
	if u.User != nil {
		return "", fmt.Errorf("invalid %s %q: must not contain credentials", name, value)
	}
	if u.Fragment != "" {
		return "", fmt.Errorf("invalid %s %q: must not contain a fragment", name, value)
	}

	if rejectQuery {
		if u.RawQuery != "" {
			return "", fmt.Errorf("invalid %s %q: must not contain a query string", name, value)
		}
		u.Path = strings.TrimRight(u.Path, "/")
	}

	return u.String(), nil
}

// jwtTTLFromEnv reads JWT_EXPIRY_HOURS. An unparseable or non-positive value is
// treated as a configuration error instead of silently falling back to a default.
func jwtTTLFromEnv(getenv envGetter) (time.Duration, error) {
	raw := envOr(getenv, "JWT_EXPIRY_HOURS", strconv.Itoa(defaultJWTTTLHours))
	hours, err := strconv.Atoi(raw)
	if err != nil || hours <= 0 {
		return 0, fmt.Errorf("invalid JWT_EXPIRY_HOURS %q: must be a positive integer", raw)
	}
	return time.Duration(hours) * time.Hour, nil
}

// refreshTokenTTLFromEnv reads REFRESH_TOKEN_TTL_HOURS with the same fail-fast
// rule as the access-token TTL: a broken value must not silently become a
// default that nobody notices.
func refreshTokenTTLFromEnv(getenv envGetter) (time.Duration, error) {
	raw := envOr(getenv, "REFRESH_TOKEN_TTL_HOURS", strconv.Itoa(defaultRefreshTokenTTLHours))
	hours, err := strconv.Atoi(raw)
	if err != nil || hours <= 0 {
		return 0, fmt.Errorf("invalid REFRESH_TOKEN_TTL_HOURS %q: must be a positive integer", raw)
	}
	return time.Duration(hours) * time.Hour, nil
}

// bcryptCostFromEnv reads BCRYPT_COST and bounds it to the range bcrypt accepts.
func bcryptCostFromEnv(getenv envGetter) (int, error) {
	raw := envOr(getenv, "BCRYPT_COST", strconv.Itoa(bcrypt.DefaultCost))
	cost, err := strconv.Atoi(raw)
	if err != nil || cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		return 0, fmt.Errorf("invalid BCRYPT_COST %q: must be an integer between %d and %d", raw, bcrypt.MinCost, bcrypt.MaxCost)
	}
	return cost, nil
}

// envOr applies the same "set wins, otherwise default" rule os.LookupEnv had
// before loadFrom became testable.
func envOr(getenv envGetter, key, fallback string) string {
	if value, exists := getenv(key); exists {
		return value
	}
	return fallback
}
