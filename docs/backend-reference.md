v# Backend File & Symbol Reference

Go module: `github.com/dta1tin22/song-recommendation-server/backend` (`go 1.27.4`).

Every feature package separates transport (**`handler`**), domain policy (**`service`**), persistence contracts (**`interfaces`**), PostgreSQL implementations (**`repo`**), domain models/DTOs (**`model`**, **`dto`**), and sentinel errors (**`errors`**).

---

## 1. Entrypoint & Composition Root

| File | Key Symbols | Responsibility |
| --- | --- | --- |
| `cmd/api/main.go` | `main()` | Calls `config.LoadConfig()` and `app.Run(cfg)`. |
| `internal/app/app.go` | `Run(cfg *config.Config)` | Configures timezone (`Asia/Jakarta`), opens `pgxpool`, instantiates repositories/services/handlers, starts `loginCodes.SweepLoop`, runs `http.Server`, handles `SIGINT`/`SIGTERM` shutdown and `resetService.Wait()`. |
| `internal/app/router.go` | `NewRouter(...) *chi.Mux` | Mounts `requestLogger`, `chimiddleware.Recoverer`, JSON `404`/`405` handlers, `GET /health`, and `/api/v1` subtrees with per-group `auth.RequireAuth` middleware. |
| `internal/app/logging.go` | `requestLogger`, `pathOnlyLogFormatter`, `pathOnlyLogEntry` | Logs `method`, `URL.Path`, `status`, `bytes`, `elapsed` without query strings so OAuth `?code=`/`?state=` never leak to logs. |

---

## 2. Platform Packages (`internal/platform/`)

| Package / File | Key Symbols | Responsibility |
| --- | --- | --- |
| `config/config.go` | `Config`, `MailConfig`, `GoogleConfig`, `OAuthConfig`, `MailDriverLog`, `MailDriverHTTP`, `LoadConfig()` | Loads `.env` (`godotenv`) and validates all environment variables fail-fast. |
| `httpx/request.go` | `DecodeJSON(w, r, dst)`, `WriteDecodeError(w, err)` | 1 MiB body limit, `DisallowUnknownFields`, single JSON object check, client-safe error mapping (`400`/`413`). |
| `httpx/response.go` | `WriteJSON(w, status, payload)`, `WriteError(w, status, code, message)` | Writes JSON responses and shared `{"error":{"code","message"}}` envelopes. |
| `httpx/clientip.go` | `ClientIP(r *http.Request) string` | Extracts peer IP from `r.RemoteAddr` via `net.SplitHostPort`, ignoring proxy headers. |
| `identity/context.go` | `WithUserID(ctx, userID)`, `UserIDFromContext(ctx)` | Unexported-key context carrier shared between auth middlewares and handlers. |
| `mail/mailer.go` | `Mailer` interface (`SendPasswordReset`) | Abstraction for transactional reset email delivery. |
| `mail/factory.go` | `New(driver, apiKey, from) (Mailer, error)` | Selects `LogMailer` (`"log"`) or `HTTPMailer` (`"http"`). |
| `mail/log.go` | `LogMailer`, `NewLogMailer(logger)` | Dev-only mailer logging reset links with masked recipient addresses (`maskEmail`). |
| `mail/http.go` | `HTTPMailer`, `NewHTTPMailer(apiKey, from)` | Posts HTML + text emails to fixed `https://api.resend.com/emails` (`10s` timeout, redirects disabled, status-only errors). |
| `postgres/pool.go` | `NewPool(ctx, dbUrl) *pgxpool.Pool` | Opens `pgxpool` (`MaxConns: 10`, `MaxConnLifetime: 1h`, `timezone: Asia/Jakarta`, `pgxvec.RegisterTypes`), pings DB fatally on failure. |
| `ratelimit/ratelimit.go` | `Limiter`, `New(limit, window)`, `(*Limiter).Allow(key)` | Mutex-guarded fixed-window rate limiter with lazy expired-entry sweeps. |
| `secret/hash.go` | `Hash(value string) string` | Lowercase hex SHA-256 digest (`CHAR(64)`) for high-entropy bearer tokens and API keys. |
| `timezone/timezone.go` | `Zone = "Asia/Jakarta"`, `Configure() error` | Pins `time.Local` to `Asia/Jakarta` (`UTC+7`) with embedded `time/tzdata`. |

---

## 3. Feature Packages (`internal/`)

### `internal/auth`

- **Models & Errors**:
  - `model.go`: `User`, `RefreshToken`.
  - `errors.go`: `ErrInvalidInput`, `ErrInvalidCredentials`, `ErrAccountLocked`, `ErrInvalidAccessToken`, `ErrInvalidRefreshToken`, `ErrRefreshTokenNotFound`, `ErrUsernameTaken`, `ErrEmailTaken`, `ErrUserNotFound`, `ErrPasswordAlreadySet`, `ErrReauthenticationRequired`.
- **Interfaces (`interfaces.go`)**:
  - `UserRepository`: `CreateUser`, `GetUserByID`, `GetUserByUsernameOrEmail`, `RecordFailedLogin`, `ResetLoginFailures`, `UpdatePassword`, `SetInitialPassword`.
  - `RefreshTokenRepository`: `Create`, `GetByHash`, `DeleteByHash`, `Rotate`.
- **Security & Policy**:
  - `lockout.go`: `lockoutMaxFailedLogins = 5`, `lockoutDuration = 15 * time.Minute`.
  - `token.go`: `ParseAccessToken(raw, secret) (*Claims, error)`, `(*Claims).UserID()`.
  - `refresh.go`: `generateRefreshToken()`, `hashRefreshToken()`.
  - `middleware.go`: `RequireAuth(secret []byte)` (HS256 bearer gate, max 4096 bytes).
- **Service & Repos**:
  - `service.go`: `Service`, `NewService(...)`, `RegisterInput`, `LoginInput`, `Result`, `RefreshInput`, `ChangePasswordInput`, `RefreshResult`, `Claims`, `ValidateEmail`, `ValidatePassword`, `Register`, `Login`, `Refresh`, `Logout`, `ChangePassword`, `SetPassword`, `IssueSession` (via OAuth `SessionIssuer` contract).
  - `repo.go`: `PostgresUserRepository`, `NewUserRepository(pool)`, `UserColumns`, `ScanUser(row)`.
  - `refresh_repo.go`: `PostgresRefreshTokenRepository`, `NewRefreshTokenRepository(pool)` (transactional `Rotate`).
- **HTTP (`handler.go`)**:
  - `Handler`, `NewHandler(svc)`, `Routes(r)`, `ProtectedRoutes(r)`, `UserResponse`, `LoginResponse`, `NewUserResponse`, `NewLoginResponse`, `Register`, `Login`, `Refresh`, `Logout`, `ChangePassword`, `SetPassword`.

### `internal/apikey`

- **Models & Errors**:
  - `model.go`: `Key` (`ID`, `UserID`, `Name`, `KeyPrefix`, `KeyHash`, `Scopes`, `ExpiresAt`, `RevokedAt`, `LastUsedAt`, `CreatedAt`).
  - `errors.go`: `ErrInvalidInput`, `ErrAPIKeyNotFound`, `ErrInvalidAPIKey`.
- **Interfaces & Policy**:
  - `interfaces.go`: `Repository` (`Create`, `ListByUser`, `Revoke`, `GetByHash`, `TouchLastUsed`).
  - `policy.go`: `mk_` scheme, 32-byte key generation (`46` raw chars, `12` prefix chars), name/scope (`read`/`write`)/future-expiry validation, `apiKeyLastUsedThrottle = 1m`.
- **Middleware (`middleware.go`)**:
  - `Authenticator` interface, `KeyIdentity`, `RequireAPIKey(auth Authenticator)`, `WithKey(ctx, key)`, `KeyFromContext(ctx)`. Verifies `X-API-Key` header (max 512 bytes) without caching, stamps `last_used_at` asynchronously via bounded semaphore (`maxConcurrentLastUsedStamps = 64`, `3s` timeout). *(Implemented and tested; not yet mounted on a route in `router.go`.)*
- **Service, Repo & HTTP**:
  - `service.go`: `Service`, `NewService(keys)`, `CreateInput`, `CreateResult`, `CreateAPIKey`, `ListAPIKeys`, `RevokeAPIKey`, `AuthenticateAPIKey`, `TouchAPIKeyUsage`.
  - `repo.go`: `PostgresRepository`, `NewRepository(pool)`.
  - `handler.go`: `Handler`, `NewHandler(svc)`, `Routes(r)`, `Create`, `List`, `Revoke`.

### `internal/oauth`

- **Models, Errors & Interfaces**:
  - `model.go`: `ProviderGoogle = "google"`, `Account`.
  - `errors.go`: `ErrInvalidState`, `ErrEmailNotVerified`, `ErrAccountConflict`, `ErrAccountDisabled`, `ErrInvalidLoginCode`, `ErrUserNotFound`.
  - `interfaces.go`: `Repository` (`FindUserByOAuth`, `CreateGoogleUser`, `GetUserByID`), `GoogleProvider` (`AuthURL`, `ExchangeAndVerify`), `GoogleClaims`, `SessionIssuer`, `LoginCodeStore`.
- **Flow Components**:
  - `cookie.go`: `CookieName`, `stateCookie`, `cookieSigner`, `newCookieSigner(secret)` (HMAC-SHA256).
  - `pkce.go`: `randomURLToken(nBytes)`, `codeChallengeS256(verifier)`.
  - `provider.go`: `googleProvider`, `NewGoogleProvider(clientID, clientSecret, redirectURL)` (OIDC discovery + ID token signature/issuer/audience/expiry verification).
  - `login_code.go`: `LoginCodeTTL = 60s`, `MemoryLoginCodeStore`, `NewMemoryLoginCodeStore(ttl)` (`Put`, `Take`, `SweepLoop`).
  - `limiter.go`: `rateLimiter`, `newRateLimiter(limit)` (`limiterWindow = 1m`).
  - `username.go`: `generateUsername`, `usernameBase`, `truncate` (sanitizes Google email local part to `[a-z0-9_.-]`, retries up to `maxUsernameAttempts = 3` on collision).
- **Service, Repo & HTTP**:
  - `service.go`: `Service`, `NewService(...)`, `LoginInput`, `ExchangeInput`, `AuthURL`, `LoginWithGoogle`, `IssueLoginCode`, `ExchangeLoginCode`.
  - `repo.go`: `PostgresRepository`, `NewRepository(pool)`.
  - `handler.go`: `LoginService` interface, `HandlerConfig`, `Handler`, `NewHandler(svc, cfg)`, `Routes(r)`, `Login`, `Callback`, `Exchange`.

### `internal/passwordreset`

- **Errors & Interfaces**:
  - `errors.go`: `ErrUserNotFound`, `ErrTokenNotFound`, `ErrInvalidResetToken`.
  - `interfaces.go`: `Repository` (`FindUserByEmail`, `ReplaceToken`, `ResetPassword`), `NormalizeEmail`.
- **Service, Repo & HTTP**:
  - `service.go`: `Service`, `NewService(repo, mailer, frontendURL, tokenTTL, bcryptCost)`, `RequestReset`, `ResetPassword`, `Wait()`.
  - `repo.go`: `PostgresRepository`, `NewRepository(pool)`.
  - `handler.go`: `ResetService` interface, `Handler`, `NewHandler(svc)`, `Routes(r)`, `Forgot`, `Reset`.

### `internal/avatar`

- **Errors**: `errors.go` (`ErrInvalidInput`, `ErrNotFound`).
- **Service (`service.go`)**: `Service`, `NewService(repo)`, `Get`, `Save` (decodes PNG/JPEG pixel data max `512x512`, composites onto white RGBA ground, re-encodes as JPEG quality 85), `Delete`.
- **Repo (`repo.go`)**: `Repository` interface, `PostgresRepository`, `NewRepository(pool)`.
- **HTTP (`handler.go`)**: `Handler`, `NewHandler(svc)`, `Routes(r)`, `Get`, `Save`, `Delete` (512 KiB body cap, `20/hour` per-user `PUT` limiter).

### `internal/track`

- **Models, DTOs & Errors**:
  - `model.go`: `TrackRow`, `ArtistRow`, `GenreRow`, `ReleaseRow`, `TrackMetadataRow`.
  - `dto.go`: `TrackMetadataResponse`, `ArtistCredit`, `GenreTag`, `ReleaseItem`, `ExternalLink` (`snake_case`, numeric IDs).
  - `errors.go`: `ErrTrackNotFound`.
- **Interfaces, Service, Repo & HTTP**:
  - `interfaces.go`: `Repository` (`GetTrackMetadata`).
  - `service.go`: `Service`, `NewService(tracks)`, `GetTrackMetadata` (validates UUIDs, strips zero UUIDs, parses `relations` JSONB).
  - `repo.go`: `PostgresRepository`, `NewRepository(pool)` (`pgx.Batch` across 4 queries).
  - `handler.go`: `Handler`, `NewHandler(svc)`, `Routes(r)`, `GetTrack`.

### `internal/catalog`

- **Models, DTOs, Errors & Normalization**:
  - `model.go`: `Relation`, `Track`, `TrackSeedInput`, `VariantType`, `TrackRecordingVariant`, `Artist`, `TrackArtist`, `TrackEmbedding`.
  - `dto.go`: `AlbumAppearance`, `RelatedVariant`, `TrackSummaryDTO`, `TrackSuggestionDTO`, `GenreDTO`, `TrackDetailDTO` (`camelCase`, `json:"id,string"`).
  - `errors.go`: `ErrInvalidInput`, `ErrTrackNotFound`.
  - `normalize.go`: `normalizeText(s string) string`.
- **Interfaces, Service, Repo & HTTP**:
  - `interfaces.go`: `Repository` (`GetTrackDetail`, `GetSimilarTracks`, `SearchTracks`, `ListGenres`, `RandomTrackID`).
  - `service.go`: `Service`, `NewService(tracks)`, `GetTrackDetail`, `SimilarTracks`, `RandomTrackID`, `ListGenres`, `SuggestTracks`, `SearchTracks`.
  - `repo.go`: `PostgresRepository`, `NewRepository(pool)` (HNSW `halfvec` similarity search, trigram text/genre search, genre counts, random track with embedding). *(Note: `mock_repo.go` provides `MockRepository`, `ToSummary`, and `ToDetail` for tests/reference only; `app.go` wires `PostgresRepository`.)*
  - `handler.go`: `Handler`, `NewHandler(svc)`, `Routes(r)`, `SimilarTracks`, `SearchTracks`, `SuggestTracks`, `RandomTrack`, `ListGenres`.

---

## 4. Unit Test Architecture

All `*_test.go` suites run completely offline with in-memory fakes/mocks (no PostgreSQL or network dependencies required):
- `internal/app`: `logging_test.go`, `router_test.go`
- `internal/platform`: `config/config_test.go`, `mail/{factory,http,log}_test.go`, `ratelimit/ratelimit_test.go`, `timezone/timezone_test.go`
- `internal/auth`: `handler_test.go`, `middleware_test.go`, `service_test.go`
- `internal/apikey`: `middleware_test.go`, `service_test.go`
- `internal/oauth`: `cookie_test.go`, `handler_test.go`, `limiter_test.go`, `login_code_test.go`, `pkce_test.go`, `service_test.go`, `username_test.go`
- `internal/passwordreset`: `handler_test.go`, `service_test.go`
- `internal/avatar`: `handler_test.go`
- `internal/track`: `handler_test.go`, `service_test.go`
- `internal/catalog`: `handler_test.go`, `mock_repo_test.go`, `repo_test.go`, `service_test.go`
