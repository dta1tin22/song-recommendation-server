# Backend File & Symbol Reference

Go module: `github.com/dta1tin22/song-recommendation-server/backend`, Go `1.27.4`.

**Dependencies:**
- HTTP and database: `go-chi/chi/v5`, `jackc/pgx/v5` (+ `pgxpool`), `pgvector/pgvector-go`.
- Auth: `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, `golang.org/x/oauth2`, `coreos/go-oidc/v3`. The UUIDv4 `jti` is generated in-house, without a UUID library.
- Other: `golang.org/x/text` (NFKC and case folding), `joho/godotenv`.

Each feature package follows `Handler → Service → Repository` and keeps its own sentinel errors. Do not create `internal/handler`, `internal/service` or `internal/repository` folders.

## Tooling

| File | Contents |
| --- | --- |
| `Makefile` | `help`, `dev`, `run`, `build` (→ `bin/api`), `test`, `vet`, `fmt`, `docker-build`, `docker-run`, `docker-stop`, `clean` |
| `Dockerfile` | Build stage `golang:1.27-alpine` with `CGO_ENABLED=0 -trimpath -ldflags "-s -w"`. Runtime stage `alpine:3.24`, non-root user `app` (uid 10001), `ENTRYPOINT /api`. |
| `.env.example` | Every configuration variable (see [architecture.md §5](./architecture.md#5-configuration-internalplatformconfig)) |
| `contracts/openapi.yaml` | OpenAPI 3.0.3 wire contract. It is missing `POST /auth/password`. |
| `tests/FLOWS.md` | Observable behaviour for every flow, plus an error reference and the invariants |
| `tests/api-tests.http` | VS Code REST Client collection. Run the blocks top to bottom: later requests reuse variables from earlier responses. |
| `tests/db.md` | `psql` cheat sheet |
| `migrations/` | `000001`–`000012` up/down SQL, with two files numbered `000006` (see [database-schema.md](./database-schema.md)) |

---

## 1. Entrypoint & Composition Root

| File | Symbols | Responsibility |
| --- | --- | --- |
| `cmd/api/main.go` | `main` | `config.LoadConfig()` then `app.Run(cfg)` |
| `internal/app/app.go` | `Run` | Sets the timezone, opens the pool, wires every repository, service and handler, starts the login-code sweeper, runs `http.Server` and handles graceful shutdown. Also `defer verifyService.Wait()` and `defer resetService.Wait()`. |
| `internal/app/router.go` | `NewRouter` | Global `requestLogger` → `Recoverer`, JSON 404/405 handlers, `/health`, and the `/api/v1` subtrees with per-group `RequireAuth` / `RequireAuthAllowPasswordless` |
| `internal/app/similar_finder.go` | `similarFinder` (`Similar`) | Adapts `catalog.Service.SimilarTracks` to `favorite.SimilarFinder`; maps `catalog.ErrTrackNotFound` → `favorite.ErrNoVector` |
| `internal/app/logging.go` | `requestLogger`, `pathOnlyLogFormatter` (`NewLogEntry`), `pathOnlyLogEntry` (`Write`, `Panic`) | Logs the path only |

---

## 2. Platform Packages (`internal/platform/`)

These are leaf packages and must never import a feature package.

| Package / file | Symbols | Responsibility |
| --- | --- | --- |
| `config/config.go` | `Config`, `GoogleConfig`, `OAuthConfig` (`CookieSecure`), `MailConfig` (`Driver`, `From`, Gmail credentials), `MailDriverLog`, `MailDriverGmail`, `LoadConfig`, `loadFrom` | Loads `.env` and validates. `loadFrom` returns errors, which keeps it testable. |
| `httpx/request.go` | `DecodeJSON`, `WriteDecodeError` | Strict JSON decoding: 1 MiB limit, unknown fields rejected, one value only. Maps errors to `400 invalid_body` or `413 payload_too_large`. |
| `httpx/response.go` | `WriteJSON`, `WriteError` | JSON bodies and the error envelope. A `nil` payload writes the status only. |
| `httpx/clientip.go` | `ClientIP` | Takes the host from `RemoteAddr`; never reads proxy headers |
| `identity/context.go` | `WithUserID`, `UserIDFromContext` | Carries the user ID from either middleware to handlers |
| `mail/mailer.go` | `Mailer` (`SendPasswordReset`, `SendEmailVerification`) | Transport interface |
| `mail/factory.go` | `New(driver, from, GmailCredentials)` | Picks the `log` or `gmail` mailer |
| `mail/log.go` | `LogMailer`, `NewLogMailer` | Development only: logs the link with a masked recipient |
| `mail/gmail.go` | `GmailMailer`, `GmailCredentials`, `NewGmailMailer` | Refresh-token grant against `oauth2.googleapis.com/token`, then `gmail/v1/users/me/messages/send`. 10 s timeout, no redirects, reads at most 64 KiB of a response. Errors carry the status and the OAuth error code only. |
| `mail/message.go` | message builders | `multipart/alternative`, quoted-printable. Subjects are "Reset your password" and "Verify your email". |
| `postgres/pool.go` | `NewPool` | `MaxConns 10`, `MaxConnLifetime 1h`, `timezone=Asia/Jakarta`, `pgxvec.RegisterTypes`; a ping that is fatal on failure |
| `ratelimit/ratelimit.go` | `Limiter`, `New(limit, window)`, `Allow(key)` | Fixed window. Rejected calls count. Lazy sweep. |
| `secret/hash.go` | `Hash` | Lower-case hex SHA-256 (`CHAR(64)`) |
| `timezone/timezone.go` | `Zone`, `Configure` | `time.Local = Asia/Jakarta` with embedded tzdata |

---

## 3. Feature Packages (`internal/`)

### `auth`: password accounts, sessions and the JWT middleware

| File | Symbols |
| --- | --- |
| `model.go` | `User` (fields include `PasswordHash`, `EmailVerified`, `FailedLogins`, `LockedUntil`, `LastLoginAt`), `RefreshToken` |
| `errors.go` | `ErrUserNotFound`, `ErrUsernameTaken`, `ErrEmailTaken`, `ErrRefreshTokenNotFound`, `ErrInvalidCredentials`, `ErrEmailUnverified`, `ErrInvalidInput`, `ErrAccountLocked`, `ErrInvalidRefreshToken`, `ErrPasswordAlreadySet`, `ErrReauthenticationRequired`, `ErrInvalidAccessToken` |
| `interfaces.go` | `UserRepository` (`CreateUser`, `GetUserByIdentifier`, `GetUserByID`, `RecordFailedLogin(maxAttempts, lockDuration)`, `RecordSuccessfulLogin`, `UpdatePassword`, `SetInitialPassword(maxLoginAge) (bool, error)`), `RefreshTokenRepository` (`Create`, `GetByHash`, `DeleteByHash`, `Rotate`), `VerificationSender` (`SendVerification`) |
| `lockout.go` | `lockoutMaxFailedLogins = 5`, `lockoutDuration = 15 * time.Minute` |
| `token.go` | `ParseAccessToken`, `(*Claims).UserID` (`Claims` itself is declared in `service.go`: `Username`, `Role`, `PasswordRequired` → `pwd_required`) |
| `refresh.go` | Refresh token generation (32 bytes, base64url) and hashing |
| `middleware.go` | `RequireAuth(secret)`, `RequireAuthAllowPasswordless(secret)`. Shared Bearer parsing (≤ 4096 bytes). A `pwd_required` token on a normal route gets `403 password_required`. |
| `service.go` | `Service`, `NewService`, `SetVerificationSender`; inputs `RegisterInput`, `LoginInput`, `RefreshInput`, `ChangePasswordInput`; outputs `Result`, `RefreshResult`; methods `Register`, `Login`, `Refresh`, `Logout`, `ChangePassword`, `SetPassword`, `IssueSession`; validators `ValidateEmail`, `ValidatePassword`. Constants: issuer `music-backend`, `setPasswordMaxLoginAge = 10m`, `pendingUsernameTTL = 24h`, user-agent ≤ 255, IP ≤ 45. |
| `repo.go` | `PostgresUserRepository`, `NewUserRepository`, `UserColumns` (const), `ScanUser`. `CreateUser` deletes pending registrations first. |
| `refresh_repo.go` | `PostgresRefreshTokenRepository`, `NewRefreshTokenRepository`. `Rotate` is DELETE…RETURNING plus INSERT in one transaction. |
| `handler.go` | `Handler`, `NewHandler`, `Routes` (register, login, refresh, logout), `ProtectedRoutes` (password, password/set), `UserResponse`, `LoginResponse`, `NewUserResponse`, `NewLoginResponse` |

### `emailverify`: email verification links

| File | Symbols |
| --- | --- |
| `errors.go` | `ErrUserNotFound`, `ErrTokenNotFound`, `ErrInvalidToken` |
| `interfaces.go` | `Repository` (`FindUserByIdentifier`, `ReplaceToken(userID, hash, ttl)`, `FindUserByToken`, `MarkVerified`), `NormalizeIdentifier` |
| `service.go` | `Service`, `NewService`, `SendVerification` (implements `auth.VerificationSender`), `Resend`, `Verify(token, password)`, `Wait`. `TokenTTL = 24h`, 32-byte tokens, ≤ 256-char input, 15 s send timeout. Link: `FRONTEND_URL/verify-email?token=`. |
| `repo.go` | `PostgresRepository`, `NewRepository` |
| `handler.go` | `VerificationService`, `Handler`, `NewHandler`, `Routes` (`/email/verify`, `/email/resend`). Limits: resend 5/h per identifier and 20/h per IP; verify 10/h per token and 30/h per IP. |

`emailverify` imports `auth`; `auth` reaches it only through `auth.VerificationSender`.

### `passwordreset`: forgot and reset password

| File | Symbols |
| --- | --- |
| `errors.go` | `ErrUserNotFound`, `ErrTokenNotFound`, `ErrInvalidResetToken` |
| `interfaces.go` | `Repository` (`FindUserByEmail`, `ReplaceToken`, `ResetPassword`), `NormalizeEmail` |
| `service.go` | `Service`, `NewService(repo, mailer, frontendURL, ttl, bcryptCost)`, `RequestReset`, `ResetPassword`, `Wait` |
| `repo.go` | `PostgresRepository`, `NewRepository`. `ResetPassword` runs one transaction: lock the token; revoke API keys if the email was unverified; set the password and `email_verified` and clear the lockout; spend tokens; delete refresh tokens. |
| `handler.go` | `ResetService`, `Handler`, `NewHandler`, `Routes`, `Forgot`, `Reset` |

Imports from `auth`: `User`, `ScanUser`, `UserColumns`, `ValidateEmail`, `ValidatePassword`.

### `oauth`: Google sign-in

| File | Symbols |
| --- | --- |
| `model.go` | `ProviderGoogle = "google"`, `Account` |
| `errors.go` | Repository errors: `ErrAccountNotFound`, `ErrUserNotFound`, `ErrUsernameConflict`, `ErrEmailConflict`, `ErrProviderAccountConflict`, `ErrUserAccountConflict`. Domain errors: `ErrInvalidState`, `ErrOAuthExchangeFailed`, `ErrInvalidIDToken`, `ErrEmailNotVerified`, `ErrAccountConflict`, `ErrAccountUnverified`, `ErrAccountDisabled`, `ErrInvalidLoginCode`. |
| `interfaces.go` | `Repository` (`GetUserByProvider`, `LinkAccount`, `DeletePendingUser`, `GetUserByEmail`, `GetUserByID`, `CreateUserWithAccount`), `GoogleProvider` (`AuthURL`, `Exchange`), `GoogleClaims` (`Subject`, `Email`, `EmailVerified`, `HostedDomain`), `SessionIssuer` (`IssueSession`), `LoginCodeStore` (`Put`, `Take`) |
| `cookie.go` | `oauth_google_state` cookie; HMAC-SHA256 signer over `{state, verifier, exp}` |
| `pkce.go` | 32-byte URL-safe random tokens, S256 challenge |
| `provider.go` | `NewGoogleProvider`: lazy OIDC discovery, 15 s exchange, ID-token verification. The only untested seam, kept deliberately thin. |
| `login_code.go` | `LoginCodeTTL = 60s`, `MemoryLoginCodeStore`, `NewMemoryLoginCodeStore`, `Put`, `Take`, `SweepLoop`. Holds at most 10,000 codes; each maps to a user ID only. |
| `limiter.go` | Its own copy of the fixed-window limiter, 30/min (pending migration to `platform/ratelimit`) |
| `username.go` | `generateUsername` from the email local part (`[a-z0-9_.-]`, `user` prefix when shorter than 3, base ≤ 90 characters, random suffix on retry), `maxUsernameAttempts = 3` |
| `service.go` | `Service`, `NewService`, `LoginInput`, `ExchangeInput`, `AuthURL`, `LoginWithGoogle` (the decision tree), `IssueLoginCode`, `ExchangeLoginCode` (the only place the Google flow mints tokens) |
| `repo.go` | `PostgresRepository`, `NewRepository`. `LinkAccount` requires an active, verified user. `CreateUserWithAccount` runs in one transaction. |
| `handler.go` | `LoginService`, `HandlerConfig`, `Handler`, `NewHandler`, `Routes`, `Login`, `Callback`, `Exchange`. Redirects to `FRONTEND_URL/login?error=…` with whitelisted codes. |

### `apikey`: API keys for future external plugins

| File | Symbols |
| --- | --- |
| `model.go` | `Key` |
| `errors.go` | `ErrInvalidInput`, `ErrAPIKeyNotFound`, `ErrInvalidAPIKey` |
| `interfaces.go` | `Repository` (`Create`, `ListByUser`, `Revoke`, `GetByHash`, `TouchLastUsed`) |
| `policy.go` | `mk_` + 32 random bytes (46 characters), 12-character prefix, name 1–100 runes, scopes `read`/`write` (default `read`), expiry must be in the future (stored in UTC), `last_used_at` throttled to 1 minute |
| `middleware.go` | `Authenticator`, `KeyIdentity`, `RequireAPIKey` (`X-API-Key` ≤ 512 bytes; usage stamps asynchronous, at most 64 concurrent, 3 s timeout), `WithKey`, `KeyFromContext`. **Not mounted.** |
| `service.go` | `Service`, `NewService`, `CreateInput`, `CreateResult`, `CreateAPIKey`, `ListAPIKeys`, `RevokeAPIKey`, `AuthenticateAPIKey`, `TouchAPIKeyUsage` |
| `repo.go` | `PostgresRepository`, `NewRepository` (every statement is scoped by `user_id`) |
| `handler.go` | `Handler`, `NewHandler`, `Routes`, `Create`, `List`, `Revoke` |

### `avatar`: profile pictures

| File | Symbols |
| --- | --- |
| `errors.go` | `ErrInvalidInput`, `ErrNotFound` |
| `service.go` | `Service`, `NewService`, `Get`, `Save` (detects JPEG/PNG from the bytes, ≤ 512×512, white RGBA ground, JPEG quality 85), `Delete` |
| `repo.go` | `Repository`, `PostgresRepository`, `NewRepository` (upsert with `ON CONFLICT`) |
| `handler.go` | `Handler`, `NewHandler`, `Routes`, `Get`, `Save`, `Delete`. The body is capped at 512 KiB; `PUT` is limited to 20/h per user. |

### `favorite`: favorites and recommendations

| File | Symbols |
| --- | --- |
| `model.go` | `Track` (`id,string`, `title`, `artistDisplay`), `Favorite` (+ `favoritedAt`), `Similar`, `Recommendation` (+ `matchConfidence`, `because`) |
| `errors.go` | `ErrInvalidInput`, `ErrTrackNotFound`, `ErrLimitReached`, `ErrNoVector` |
| `repo.go` | `Repository` (`List`, `All`, `Add(limit)`, `Remove`), `PostgresRepository`, `NewRepository`. `Add` locks the user row `FOR NO KEY UPDATE`. |
| `service.go` | `SimilarFinder` (`Similar(trackID, exclude, limit)`), `Service`, `NewService`, `List`, `IDs`, `Add`, `Remove`, `Recommendations`. Constants: `maxFavorites = 500`, list default 20 / max 50 / offset ≤ 500, recommendations ≤ 50, `maxSeeds = 10`, `seedWindow = 20`, `neighboursEach = 50`, `maxExcluded = 200`. |
| `recommend.go` | `rank`: reciprocal-rank fusion (k = 60), `displayKey` deduplication, a reserved top 2 per seed, a 3:1 interleave, tie-breaks |
| `handler.go` | `Handler`, `NewHandler`, `Routes` (`/`, `/ids`, `/recommendations`, `PUT`/`DELETE /{trackId}`). Limits: writes 120/min and recommendations 20/min per user. Responses are `private, no-store`. |

`favorite` never imports `catalog`.

### `track`: track metadata page

| File | Symbols |
| --- | --- |
| `model.go` | `TrackRow`, `ArtistRow`, `GenreRow`, `ReleaseRow`, `TrackMetadataRow` |
| `dto.go` | `TrackMetadataResponse`, `ArtistCredit`, `GenreTag`, `ReleaseItem`, `ExternalLink` (`snake_case`, numeric IDs) |
| `errors.go` | `ErrTrackNotFound` |
| `interfaces.go` | `Repository` (`GetTrackMetadata`) |
| `service.go` | `Service`, `NewService`, `GetTrackMetadata` (UUID cleaning, `relations` → `external_links`, non-nil slices) |
| `repo.go` | `PostgresRepository`, `NewRepository` (one `pgx.Batch` of 4 queries) |
| `handler.go` | `Handler`, `NewHandler`, `Routes`, `GetTrack` (`public, max-age=300` / `no-store`) |

### `catalog`: similarity, search, genres, random

| File | Symbols |
| --- | --- |
| `model.go` | `Relation`, `Track`, `TrackSeedInput`, `VariantType`, `TrackRecordingVariant`, `Artist`, `TrackArtist`, `TrackEmbedding` |
| `dto.go` | `TrackSummaryDTO`, `TrackSuggestionDTO`, `GenreDTO`, `TrackDetailDTO`, `AlbumAppearance`, `RelatedVariant` (`camelCase`, `id,string`) |
| `errors.go` | `ErrInvalidInput`, `ErrTrackNotFound` |
| `normalize.go` | `normalizeText`: must match how `tracks.norm_*` were written |
| `interfaces.go` | `Repository` (`GetTrackDetail`, `GetSimilarTracks`, `SearchTracks`, `ListGenres`, `RandomTrackID`) |
| `service.go` | `Service`, `NewService`, `SimilarTracks`, `SuggestTracks`, `SearchTracks`, `ListGenres`, `RandomTrackID`, `GetTrackDetail` (not routed). Limits: similar 1–100 (default 10) with ≤ 200 excluded; suggest 1–20 (default 8); search 1–50 (default 20) with offset ≤ 1000; `q` ≤ 100 runes and ≤ 8 words; `genreMinScore = 0.1`. |
| `repo.go` | `PostgresRepository`, `NewRepository`: HNSW query with `SET LOCAL hnsw.ef_search = 200`, trigram search, genre list and search, random |
| `mock_repo.go` | `MockRepository`, `NewMockRepository`, `ToSummary`, `ToDetail` (tests and reference only; `matchConfidence` placeholder 0.95) |
| `handler.go` | `Handler`, `NewHandler`, `Routes`, `SimilarTracks`, `SearchTracks`, `SuggestTracks`, `ListGenres`, `RandomTrack`. Limits: similar 120/min per IP; the other four share 300/min per IP. |

---

## 4. Tests

`go test ./...` runs offline with in-memory fakes. No Postgres, Docker or network is needed.

| Package | Test files |
| --- | --- |
| `app` | `logging_test.go` (no query string in logs), `router_test.go` |
| `platform` | `config/config_test.go`, `mail/{factory,gmail,log}_test.go`, `ratelimit/ratelimit_test.go`, `timezone/timezone_test.go` |
| `auth` | `handler_test.go`, `middleware_test.go`, `password_required_test.go`, `service_test.go` |
| `emailverify` | `handler_test.go`, `service_test.go` |
| `passwordreset` | `handler_test.go`, `service_test.go` |
| `oauth` | `cookie_test.go`, `handler_test.go`, `limiter_test.go`, `login_code_test.go`, `pkce_test.go`, `service_test.go` (decision tree), `username_test.go` |
| `apikey` | `middleware_test.go`, `service_test.go` |
| `avatar` | `handler_test.go` |
| `favorite` | `handler_test.go`, `recommend_test.go` |
| `track` | `handler_test.go`, `service_test.go` |
| `catalog` | `handler_test.go`, `mock_repo_test.go`, `repo_test.go`, `service_test.go` |

Two parts are untested: the network calls of the Google provider (`provider.go`) and the SQL itself, since repositories are faked.
