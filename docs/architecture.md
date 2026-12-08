# System Architecture & Security Specification

## High-Level Design

```mermaid
flowchart TB
    subgraph Client["Client (Browser SPA — React 19 + TypeScript)"]
        UI["Routes & Features (auth, account, search, track)"]
        TokenState["In-Memory accessToken + localStorage refresh_token"]
        CoverClient["cover-art.service (Direct Browser Fetch)"]
        UI --- TokenState
    end

    subgraph Proxy["Dev / Edge Transport"]
        ViteProxy["Vite /api Reverse Proxy (:5173 -> :8080)"]
    end

    subgraph Server["Go API Server (:8080 — chi Router)"]
        MW["Middleware: requestLogger (path-only) -> Recoverer -> Per-Subtree RequireAuth / Rate Limiters"]
        Handlers["Handlers: auth, oauth, passwordreset, avatar, apikey, track, catalog"]
        Services["Domain Services & Policies (lockout, PKCE, rotation, HNSW query prep, normalization)"]
        Repos["PostgreSQL Repositories (pgxpool + pgxvec)"]
        LoginCodes["In-Memory OAuth LoginCodeStore (60s TTL)"]
        MW --> Handlers --> Services --> Repos
        Services --- LoginCodes
    end

    subgraph Storage["Data & External Services"]
        DB[("PostgreSQL 16 (pg_trgm GIN + pgvector HNSW)")]
        Google["Google OAuth 2.0 / OIDC"]
        Resend["Resend HTTP API (MAIL_DRIVER=http)"]
        CAA["Cover Art Archive (coverartarchive.org)"]
    end

    UI -->|"Same-origin /api/v1/*"| ViteProxy --> MW
    UI -.->|"Full navigation (302 OAuth)"| Google
    CoverClient -.->|"GET /release/{mbid}"| CAA
    Repos -->|"SQL / pgx.Batch / <=> halfvec"| DB
    Services -->|"Token exchange & ID token verify"| Google
    Services -.->|"Background reset email"| Resend
```

---

## 1. Process Lifecycle & Composition Root

The API binary starts at [`backend/cmd/api/main.go`](../backend/cmd/api/main.go), which loads and validates environment configuration before handing control to [`app.Run`](../backend/internal/app/app.go):

1. **Configuration (`config.LoadConfig`)**: Loads `.env` from the working directory (via `godotenv.Load`, falling back to process environment variables) and validates every required secret, URL, and duration via `loadFrom`. Any validation error terminates startup immediately (`log.Fatal`).
2. **Timezone Pinning (`timezone.Configure`)**: Sets `time.Local` to `Asia/Jakarta` (`UTC+7`, no DST), using Go's embedded `time/tzdata` so it works inside `alpine:3.24` without OS zoneinfo files. This runs **before** opening the PostgreSQL pool so `pgx` decodes `TIMESTAMPTZ` values into `Asia/Jakarta` and `encoding/json` serializes timestamps with `+07:00`.
3. **Database Pool (`postgres.NewPool`)**: Opens a `pgxpool.Pool` (`MaxConns = 10`, `MaxConnLifetime = 1h`), sets PostgreSQL runtime parameter `timezone = Asia/Jakarta`, registers `pgvector` types on every connection via `AfterConnect` (`pgxvec.RegisterTypes`), and verifies connectivity with `pool.Ping`.
4. **Dependency Wiring**: Instantiates PostgreSQL repositories, domain services, mail transport (`mail.New`), and HTTP handlers:
   - `auth`: `PostgresUserRepository`, `PostgresRefreshTokenRepository`, `auth.Service`, `auth.Handler`
   - `apikey`: `apikey.PostgresRepository`, `apikey.Service`, `apikey.Handler`
   - `catalog`: `catalog.PostgresRepository`, `catalog.Service`, `catalog.Handler`
   - `track`: `track.PostgresRepository`, `track.Service`, `track.Handler`
   - `avatar`: `avatar.PostgresRepository`, `avatar.Service`, `avatar.Handler`
   - `oauth`: `oauth.PostgresRepository`, `oauth.GoogleProvider`, `oauth.MemoryLoginCodeStore` (60s TTL), `oauth.Service`, `oauth.Handler`
   - `passwordreset`: `passwordreset.PostgresRepository`, `passwordreset.Service`, `passwordreset.Handler`
5. **Background Tasks & HTTP Server**:
   - Launches `loginCodes.SweepLoop(sweepCtx, time.Minute)` to purge expired OAuth one-time codes.
   - Configures `http.Server` with `ReadHeaderTimeout: 5s`, `ReadTimeout: 10s`, `WriteTimeout: 15s`, `IdleTimeout: 60s`.
   - Listens for `os.Interrupt` / `syscall.SIGTERM`, performs graceful `srv.Shutdown` with a `10s` timeout, and waits for in-flight background password-reset emails via `defer resetService.Wait()`.

---

## 2. Credential Boundaries & Auth Middleware

The system defines two primary API credential types and two single-use exchange credentials:

| Credential | Transport | Verification Mechanism | Revocable |
| --- | --- | --- | --- |
| **Access Token (HS256 JWT)** | `Authorization: Bearer <token>` | Stateless cryptographic check (`auth.RequireAuth`): HS256 only, `iss == "music-backend"`, `exp` required, positive integer `sub`, max `4096` bytes. | No (valid until `exp`) |
| **API Key (`mk_...`)** | `X-API-Key: mk_...` | Stateful SHA-256 lookup (`apikey.RequireAPIKey`): exact length 46 (`mk_` + 43 base64url chars), max `512` bytes, unrevoked, unexpired. | Yes (immediate via `revoked_at`) |
| **Refresh Token** | JSON body (`refresh_token`) | SHA-256 hex digest lookup in `refresh_tokens`; single-use rotation in one SQL transaction. | Yes (on rotation, logout, or password reset) |
| **OAuth One-Time Code** | Query string `?code=` -> JSON body | In-memory `MemoryLoginCodeStore` (`60s` TTL, max `10,000` entries), deleted on `Take`. | Yes (single-use / 60s expiry) |

### Invariants

- **Strict Gate Separation**: `auth.RequireAuth` and `apikey.RequireAPIKey` are mounted per router subtree in [`internal/app/router.go`](../backend/internal/app/router.go). No route accepts both headers.
- **No `RequireAPIKey` Route Yet**: While `apikey.RequireAPIKey` is implemented and tested, currently no HTTP route mounts it; `/api/v1/api-keys*` itself requires a JWT (`auth.RequireAuth`) so API keys cannot manage API keys.
- **Shared Identity Context**: Both middlewares inject the caller's user ID via `identity.WithUserID(ctx, userID)` so handlers remain credential-agnostic.
- **No `is_active` Re-check in Request Middleware**: Neither `RequireAuth` nor `RequireAPIKey` queries `users.is_active` per request; deactivated users retain access until JWT expiry or API key revocation/expiry. (`Refresh` and `ExchangeLoginCode` *do* re-read `users.is_active`.)

---

## 3. Core Flows

### 3.1 Password Registration, Login & Account Lockout

- **Registration (`POST /api/v1/auth/register`)**:
  - Normalizes `username` and `email` (`TrimSpace` + `ToLower`).
  - Validates `username` (3–100 runes; Unicode letters, digits, `_`, `-`, `.`), `email` (`net/mail.ParseAddress`, max 255 bytes), `password` (8–72 bytes, matching bcrypt's 72-byte input limit).
  - Always assigns `role = "user"` server-side; hashes password with `bcrypt` (`BCRYPT_COST`).
- **Login (`POST /api/v1/auth/login`)**:
  - Accepts either username or email in the wire `username` field (`normalizeIdentifier`).
  - **Timing equalization**: Unknown identifiers and passwordless (Google-only) accounts run `bcrypt.CompareHashAndPassword` against a startup-generated `dummyHash` so response latency does not leak account existence or passwordless state.
  - **Lockout policy (`internal/auth/lockout.go`)**:
    - Threshold: **5** consecutive failed attempts (`lockoutMaxFailedLogins`).
    - Duration: **15 minutes** (`lockoutDuration`).
    - On the 5th failure, the DB locks the account (`locked_until = now() + 15m`, resets `failed_logins = 0`) and **still returns `401 invalid_credentials`** to avoid confirming the threshold.
    - Subsequent attempts inside the lock window (even with the correct password) return `423 account_locked` without extending `locked_until`.
    - Successful login clears `failed_logins = 0`, `locked_until = NULL`, and stamps `last_login_at`.
  - Mints an HS256 JWT (`sub`, `username`, `role`, `iss: "music-backend"`, `jti` UUIDv4, `iat`, `exp`) and a 32-byte random refresh token (43 base64url chars, stored as SHA-256 hex).

### 3.2 Refresh Token Rotation & Frontend Single-Flight Lock

```mermaid
sequenceDiagram
    participant UI as Browser / AuthProvider
    participant API as POST /api/v1/auth/refresh
    participant DB as PostgreSQL (refresh_tokens + users)

    UI->>API: { refresh_token }
    API->>DB: BEGIN TX
    API->>DB: DELETE FROM refresh_tokens WHERE token_hash = sha256(token) AND expires_at > now() RETURNING user_id
    alt Row missing or expired
        DB-->>API: 0 rows
        API-->>UI: 401 invalid_refresh_token
    else Row deleted
        API->>DB: SELECT user WHERE id = user_id
        alt User missing or is_active = false
            API->>DB: ROLLBACK
            API-->>UI: 401 invalid_refresh_token
        else User active
            API->>DB: INSERT INTO refresh_tokens (new hash, +RefreshTokenTTL)
            API->>DB: COMMIT
            API-->>UI: 200 { token, expires_at, refresh_token, refresh_token_expires_at }
        end
    end
```

Because rotation deletes the presented token atomically, **concurrent refreshes with the same refresh token race and one caller loses (`401`)**. On the frontend (`frontend/src/features/auth/auth-provider.tsx`), `AuthProvider` serializes all restores and refreshes through a single module-level `refreshPromise` lock (`refreshWithLock`) and keeps `accessToken` in React state (memory only) while persisting the refresh token and user snapshot in `localStorage`.

### 3.3 Google OAuth 2.0 + PKCE Flow

```mermaid
sequenceDiagram
    participant Browser
    participant API as Go API (/api/v1/auth/google/*)
    participant Google

    Browser->>API: GET /api/v1/auth/google/login (plain <a> navigation)
    API-->>Browser: 302 Google Auth URL + HttpOnly oauth_google_state cookie + PKCE S256 challenge
    Browser->>Google: Authenticate & consent
    Google-->>Browser: 302 /api/v1/auth/google/callback?code=...&state=...
    Browser->>API: GET /api/v1/auth/google/callback
    Note over API: Clear cookie first, verify HMAC-SHA256 & constant-time state,<br/>exchange code + PKCE verifier, verify OIDC ID token,<br/>match by sub only (reject local email conflict)
    API-->>Browser: 302 FRONTEND_URL/auth/callback?code=<one-time-60s-code>
    Browser->>API: POST /api/v1/auth/google/exchange { code }
    API-->>Browser: 200 LoginResponse (JWT + refresh token + user)
```

- **State Cookie (`oauth_google_state`)**: Signed with HMAC-SHA256 (`OAUTH_COOKIE_SECRET`), `HttpOnly`, `SameSite=Lax`, `Path=/api/v1/auth/google`, `Secure` when `GOOGLE_REDIRECT_URL` uses `https://`. Payload is `{state, verifier, exp}`.
- **Identity Matching**: Matches solely by `(provider = 'google', provider_user_id = sub)`. Email is **never** used to auto-link accounts; if a verified Google email matches an existing local password account, `/callback` redirects to `/login?error=account_conflict`.
- **No Google Tokens Stored**: `offline_access` is never requested; Google access/refresh/ID tokens are never stored.
- **Callback Guard**: `AuthCallbackPage` uses a `useRef` guard so React 19 StrictMode's double effect does not submit the single-use exchange code twice.

### 3.4 Password Reset & First Password Setup

- **Forgot / Reset (`internal/passwordreset`)**:
  - `POST /api/v1/auth/password/forgot`: Validates email format, always responds `202 Accepted` for valid emails (even if unknown, inactive, or Google-only). For active password accounts, stores SHA-256 of a 256-bit random token (deleting prior unused tokens for that user) and delivers `<FRONTEND_URL>/reset-password?token=<raw>` asynchronously via a tracked `sync.WaitGroup` goroutine.
  - `POST /api/v1/auth/password/reset`: Validates new password (8–72 bytes) and hashes it **before** consuming the token so weak passwords do not burn valid links. In a single transaction, locks/consumes the token (`used_at = now()`), updates `users.password_hash`, clears login lockout (`failed_logins = 0, locked_until = NULL`), marks any other unused reset tokens used, and deletes **all** `refresh_tokens` for the user.
- **First Password for Google Accounts (`POST /api/v1/auth/password/set`)**:
  - Requires JWT auth and `users.password_hash IS NULL` (`409 password_already_set` if already set).
  - Enforces `last_login_at` within the past **10 minutes** (`setPasswordMaxLoginAge`); token refreshes do not refresh `last_login_at` (`403 reauthentication_required`).

### 3.5 Track Metadata Lookup

- **Frontend Coordination (`TrackPage`)**: Validates the route `:id` against `/^[1-9]\d*$/` and mounts `TrackLoader` (`GET /api/v1/tracks/{id}`) and `SimilarTracksPanel` (`POST /api/v1/tracks/similar`) concurrently so metadata and vector recommendations load in parallel.
- **Batched DB Read (`internal/track`)**: `PostgresRepository.GetTrackMetadata` issues 4 independent queries in a single `pgx.Batch` round trip (`tracks`, `track_artists` joined with `artists`, `track_genres` filtered to `MAX(model_version)` for that track, and `track_release_cover_art` scalar release metadata) to avoid row multiplication across joins.
- **Sanitization & Caching (`internal/track/service.go`, `handler.go`)**:
  - Parses `tracks.relations` JSONB into `external_links`.
  - Strips malformed or all-zero UUIDs (`00000000-0000-0000-0000-000000000000`) on `artists[].mbid` to `null` and ensures empty slices encode as `[]`.
  - Sets `Cache-Control: public, max-age=300` on `200 OK` and `Cache-Control: no-store` on `404`/`500`.
- **UI Mapping (`TrackMetadataCard`)**: Matches `external_links` against the 9 supported streaming platforms (`streaming-platforms.ts`), renders clickable genre tags linking to `/?genre=...`, and lets the user switch between cached `releases` (defaulting to `findPrimaryRelease`, which matches `primary_album` case-insensitively).

### 3.6 Cover Art Resolution

- **Server/Client Split**: The Go backend does **not** proxy or serve release cover art images; `GET /api/v1/tracks/{id}` exposes only `releases[]` (`title`, `artist`, `mbid`) from `track_release_cover_art`.
- **Direct Client Lookup (`TrackCoverArt`, `cover-art.service.ts`)**:
  - Validates the selected release's MBID (`isValidReleaseMbid`) and checks a module-level in-memory `coverCache` `Map`.
  - Fetches `https://coverartarchive.org/release/{mbid}` directly from the browser (`Accept: application/json`), caching both resolved URLs and `404` misses (`null`).
  - Prefers an entry with `front && approved !== false` (falling back to `front`), chooses `thumbnails["500"] ?? thumbnails.large ?? image`, and upgrades `http://` URLs to `https://`.
  - Preloads and decodes the image (`Image.decode()`, `referrerPolicy="no-referrer"`) before displaying it, falling back to a "No cover" placeholder when absent or unreadable.

### 3.7 Similar-Track Vector Recommendation

```mermaid
sequenceDiagram
    participant UI as SimilarTracksPanel
    participant API as POST /api/v1/tracks/similar
    participant DB as PostgreSQL (track_embeddings + tracks)

    UI->>API: { seed: { trackId }, limit: 100 }
    API->>DB: SELECT model_version, embedding FROM track_embeddings WHERE track_id = $1 ORDER BY model_version DESC LIMIT 1
    alt Seed missing or has no embedding
        DB-->>API: 0 rows
        API-->>UI: 404 not_found (panel shows empty list)
    else Embedding found
        API->>DB: BEGIN TX; SET LOCAL hnsw.ef_search = 200
        API->>DB: HNSW cosine query (e.embedding <=> $2::halfvec)<br/>WHERE model_version = $3 AND track_id != ANY(excluded) LIMIT $4
        API->>DB: ROLLBACK TX
        API-->>UI: 200 { tracks: [{ id (string), ..., matchConfidence }] }
    end
```

- **Policy & Bounds (`catalog.Service`)**: Rate-limited at `120/minute` per IP. Validates `limit` (`1..100`, default `10`), `exclude_track_ids` (max `200` items), and non-empty `seed`. A metadata-only seed without `trackId` returns `200 {"tracks":[]}`.
- **Index-Safe Query (`catalog.PostgresRepository`)**: Pins candidate rows to the seed's `model_version`, opens a read-only transaction solely to apply `SET LOCAL hnsw.ef_search = 200` (reset on rollback), passes the seed `halfvec(1280)` as a bound parameter `$2::halfvec` so `idx_track_embeddings_hnsw` is used, and excludes `seed.TrackID` plus `exclude_track_ids`.
- **Score Normalization**: Computes `1 - cosine_distance`, clamps to `[0, 1]` to absorb half-precision overshoot, rounds to 4 decimal places (`matchConfidence`), and serializes `id` as JSON strings (`id,string`).

### 3.8 Text Search & Typeahead Suggestions

- **Frontend Flow (`SearchBox`, `SearchPage`, `useSuggestions`, `useSearchResults`)**:
  - `useSuggestions` triggers when `query.trim().length >= 2` (debounced via `useDebouncedValue`, aborting superseded requests with `AbortController`). When no genre filter is active it calls `GET /api/v1/search/suggest` (default `limit=8`, max `20`); when a `genre` filter is active it calls `GET /api/v1/search` to keep suggestions scoped to that genre.
  - `SearchPage` stores `q`, `genre`, and `page` in URL search params and fetches `GET /api/v1/search` (`20` results per page, max `offset=1000` / `MAX_RESULTS_PAGE=51`).
- **Backend Query & Ranking (`catalog.Service`, `catalog.PostgresRepository`)**:
  - Shares the `300/minute` per-IP limiter with `/genres` and `/tracks/random`.
  - Normalizes `q` (`normalizeText`), caps `q` and `genre` at `100` runes, caps search terms at `8` words (`maxSearchWords`), and queries `limit + 1` rows to compute `hasMore` without a separate `COUNT(*)`.
  - Escapes `LIKE` wildcards (`\`, `%`, `_`), matches all words across `(norm_title LIKE ... OR norm_artist LIKE ...)` using `pg_trgm` GIN indexes, deduplicates identical `(lower(title), lower(artist_display))` rows via `DISTINCT ON`, and ranks tiers: exact title (`0`) -> title prefix (`1`) -> artist prefix (`2`) -> remaining matches (`3`), ordered by `length(norm_title), norm_title, id`.

### 3.9 Genre Discovery & Random Seed

- **Genre Aggregation (`GET /api/v1/genres`)**:
  - `listGenresQuery` selects each track's latest `model_version` via `MAX(model_version) OVER (PARTITION BY track_id)`, includes tags where `rank = 1 OR score >= 0.1` (`genreMinScore`), and deduplicates `(genre, lower(title), lower(artist_display))` so counts match deduplicated genre search pages.
  - `catalog.Service.ListGenres` splits `"Group---Label"` tags (defaulting `group` to `"Other"` if `"---"` is absent) and returns `Cache-Control: public, max-age=300`.
- **Genre Browse UI (`GenresPage` at `/genres`)**: Filters out tags with `trackCount < 20` (`MIN_TRACKS`), sorts groups and tags by descending track count, and links each tag to `/?genre=...`, which queries `GET /api/v1/search?genre=...` ordered by `score DESC, id` using `idx_track_genres_genre (genre, score DESC)`.
- **Random Seed (`GET /api/v1/tracks/random` & `RandomTrackPage` at `/random`)**: Picks a random track that has a row in `track_embeddings` (`Cache-Control: no-store`) and navigates to `/track/:id` with `{ replace: true }`.

---

## 4. Rate Limiting, IP Extraction & Logging Invariants

### In-Process Rate Limiters (`internal/platform/ratelimit/ratelimit.go`)

Fixed-window per-key mutex-protected counters (`Allow` increments even on rejected calls, sweeping expired entries at most once per window):

| Scope | Endpoint(s) | Key | Limit / Window |
| --- | --- | --- | --- |
| Google OAuth | `GET /auth/google/login`, `POST /auth/google/exchange` | Client IP | `30 / 1 minute` |
| Password Forgot | `POST /auth/password/forgot` | Client IP | `20 / 1 hour` |
| Password Forgot | `POST /auth/password/forgot` | Normalized email | `5 / 1 hour` |
| Password Reset | `POST /auth/password/reset` | Client IP | `30 / 1 hour` |
| Avatar Upload | `PUT /account/avatar` | Authenticated `userID` | `20 / 1 hour` |
| Similar Tracks | `POST /tracks/similar` | Client IP | `120 / 1 minute` |
| Catalog Browse | `GET /search`, `GET /search/suggest`, `GET /genres`, `GET /tracks/random` | Client IP (shared bucket) | `300 / 1 minute` |

### IP Extraction (`internal/platform/httpx/clientip.go`)

`httpx.ClientIP` parses `r.RemoteAddr` via `net.SplitHostPort` and **never** reads `X-Forwarded-For` or `X-Real-IP`, because no trusted-proxy middleware is mounted and proxy headers could otherwise be spoofed by clients.

### Safe Request Logging (`internal/app/logging.go`)

`requestLogger` logs `method`, `r.URL.Path`, `status`, `bytes`, and `elapsed`—deliberately omitting `r.RequestURI` and query strings so `?code=` and `?state=` during OAuth redirects never reach stdout logs.

---

## 5. Configuration Reference (`internal/platform/config/config.go`)

All settings are read at startup by `config.LoadConfig()`. Invalid or out-of-range values abort startup.

| Env Variable | Required | Default | Validation / Constraints |
| --- | --- | --- | --- |
| `PORT` | No | `8080` | Server listen port |
| `DB_URL` | Yes (at `NewPool`) | `""` | PostgreSQL connection string (`pgxpool.ParseConfig`) |
| `JWT_SECRET` | **Yes** | — | Non-empty string used for HS256 signing/verification |
| `JWT_EXPIRY_HOURS` | No | `24` | Positive integer |
| `REFRESH_TOKEN_TTL_HOURS` | No | `168` | Positive integer |
| `BCRYPT_COST` | No | `10` (`bcrypt.DefaultCost`) | Integer between `bcrypt.MinCost` (4) and `bcrypt.MaxCost` (31) |
| `GOOGLE_CLIENT_ID` | **Yes** | — | Non-empty |
| `GOOGLE_CLIENT_SECRET` | **Yes** | — | Non-empty (never echoed in errors) |
| `GOOGLE_REDIRECT_URL` | **Yes** | — | Absolute `http(s)` URL without userinfo/fragment; preserved byte-for-byte |
| `OAUTH_STATE_TTL` | No | `10m` | Positive Go duration, max `1h` |
| `OAUTH_COOKIE_SECRET` | **Yes** | — | Minimum **32 bytes** |
| `FRONTEND_URL` | **Yes** | — | Absolute `http(s)` URL without query/userinfo/fragment; trailing `/` trimmed |
| `MAIL_DRIVER` | No | `log` | `"log"` or `"http"`. `"log"` is **rejected** when `GOOGLE_REDIRECT_URL` starts with `https://`. |
| `MAIL_API_KEY` | When `MAIL_DRIVER=http` | `""` | Non-empty Resend API key (never echoed in errors) |
| `MAIL_FROM` | When `MAIL_DRIVER=http` | `""` | Valid RFC 5322 email address (`net/mail.ParseAddress`) |
| `PASSWORD_RESET_TTL_MINUTES` | No | `30` | Positive integer, max `1440` (24 hours) |

`OAuthConfig.CookieSecure` is derived automatically from `GOOGLE_REDIRECT_URL` having an `https://` prefix.
