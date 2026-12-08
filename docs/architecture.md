# System Architecture & Security Specification

DoujinGraph (repository `song-recommendation-server`) recommends tracks that **sound** alike. Every catalog track has an audio embedding (`halfvec(1280)`), and the API finds its nearest neighbours by cosine distance through an HNSW index. On top of the catalog sit:

- text and genre search;
- a full account system: password and Google sign-in, email verification, password reset, avatars, API keys;
- per-user favorites, with recommendations computed from those favorites.

## High-Level Design

```mermaid
flowchart TB
    subgraph Client["Browser SPA (React 19 + TypeScript, Vite)"]
        UI["Features: auth, account, favorites, search, track"]
        Ctx["AuthProvider → AvatarProvider → FavoritesProvider"]
        Store["access token in memory · refresh token + user snapshot in localStorage"]
        CAAClient["cover-art.service (direct fetch)"]
        UI --- Ctx --- Store
    end

    subgraph Edge["Dev transport"]
        Proxy["Vite proxy /api → :8080"]
    end

    subgraph Server["Go API (:8080, chi)"]
        MW["requestLogger (path only) → Recoverer → per-subtree RequireAuth / limiters"]
        H["Handlers: auth, emailverify, passwordreset, oauth, avatar, favorite, apikey, track, catalog"]
        S["Services: lockout, rotation, PKCE, verification, reset, RRF ranking, normalization"]
        R["Repositories (pgxpool + pgvector types)"]
        Mem["In-memory: OAuth login codes (60 s), rate limiters"]
        Bg["Background mail goroutines (WaitGroup)"]
        MW --> H --> S --> R
        S --- Mem
        S --- Bg
    end

    subgraph Ext["Data & external services"]
        DB[("PostgreSQL 16 + pg_trgm + pgvector")]
        Google["Google OAuth 2.0 / OIDC"]
        Gmail["Gmail API (MAIL_DRIVER=gmail)"]
        CAA["Cover Art Archive"]
    end

    UI -->|"same-origin /api/v1/*"| Proxy --> MW
    UI -.->|"full navigation (302)"| Google
    CAAClient -.->|"GET /release/{mbid}"| CAA
    R --> DB
    S -->|"code exchange + ID-token verify"| Google
    Bg -.->|"users.messages.send"| Gmail
```

**Layering rule (backend):**
- Each feature package owns its `handler.go`, `service.go`, `repo.go`, `model.go` and `errors.go`; the flow is `Handler → Service → Repository`.
- Repositories return their own sentinel errors. Services translate them into domain errors, and handlers map those to HTTP status codes.
- `internal/platform/*` packages are leaves and never import a feature package.
- The only feature-to-feature imports go in one direction:
  - `oauth`, `passwordreset` and `emailverify` import `auth`;
  - `favorite` never imports `catalog`. It declares `SimilarFinder`, which `internal/app/similar_finder.go` adapts from `catalog.Service`.

---

## 1. Process Lifecycle & Composition Root

`backend/cmd/api/main.go` calls `config.LoadConfig()` and then `app.Run(cfg)` ([`internal/app/app.go`](../backend/internal/app/app.go)). Startup runs in this order:

1. **Configuration:**
   - `godotenv.Load()` reads `.env` from the working directory, if one exists.
   - `loadFrom(os.LookupEnv)` validates every value and returns errors, so it is testable.
   - Only `LoadConfig` calls `log.Fatal`.
2. **Timezone:** `timezone.Configure()` sets `time.Local = Asia/Jakarta` (UTC+7, no DST), using the embedded `time/tzdata`, so it works on Alpine. This runs before the pool opens, so pgx decodes `TIMESTAMPTZ` values into +07:00.
3. **Pool:** `postgres.NewPool`:
   - `MaxConns 10` and `MaxConnLifetime 1h`;
   - session `timezone = Asia/Jakarta`;
   - `pgxvec.RegisterTypes` runs on every connection;
   - a `Ping` at startup. If the database is unreachable, the process exits.
4. **Wiring:**
   - `auth`: user and refresh repositories, then the service and handler.
   - `apikey`, `catalog`, `track` and `avatar`: each gets its repository, service and handler.
   - `favorite`: `favorite.NewService(repo, similarFinder{catalogService})`.
   - `oauth`:
     - `NewGoogleProvider`, which runs OIDC discovery lazily;
     - `NewMemoryLoginCodeStore(60s)`, swept by `SweepLoop` every minute;
     - the service and handler.
   - `mail.New(driver, from, gmailCredentials)`.
   - `emailverify`: the service, wired in through `authService.SetVerificationSender(verifyService)`; `defer verifyService.Wait()`.
   - `passwordreset`: the service; `defer resetService.Wait()`.
5. **HTTP server:**
   - Timeouts: `ReadHeaderTimeout 5s`, `ReadTimeout 10s`, `WriteTimeout 15s`, `IdleTimeout 60s`.
   - `SIGINT` or `SIGTERM` triggers `Shutdown` with a 10 s deadline.
   - The deferred `Wait()` calls let in-flight emails finish before the process exits.

---

## 2. Credentials & Middleware

| Credential | Transport | Verified by | Revocable |
| --- | --- | --- | --- |
| Access token (HS256 JWT) | `Authorization: Bearer` | `auth.RequireAuth`, stateless. Checks HS256, `iss=music-backend`, `exp`, a positive `sub`; header ≤ 4096 bytes. | No, it is valid until `exp` |
| API key `mk_…` | `X-API-Key` | `apikey.RequireAPIKey`: SHA-256 lookup; not revoked, not expired; header ≤ 512 bytes. **Not mounted yet.** | Yes (`revoked_at`) |
| Refresh token | JSON body | SHA-256 lookup, single-use rotation | Yes: rotation, logout, password reset |
| OAuth one-time code | `?code=` → JSON body | `MemoryLoginCodeStore` (60 s, ≤ 10,000 entries, deleted on `Take`) | Single-use |
| Reset / verification link token | JSON body | SHA-256 lookup, single-use, expiring | Retired by a newer link |

**Invariants**

- A route accepts exactly one credential type. Both middlewares are mounted per subtree in `router.go`, never globally, and both store the user ID through `identity.WithUserID`.
- Neither middleware re-reads `users.is_active`. A deactivated user keeps access until the JWT expires. `Refresh`, `ExchangeLoginCode`, password reset and email verification all do check `is_active`.
- **`pwd_required`:**
  - An access token minted for an account without a password (Google-only) carries `pwd_required: true`.
  - `RequireAuth` refuses it with `403 password_required`.
  - `RequireAuthAllowPasswordless` accepts it, and is mounted only on `POST /auth/password` and `POST /auth/password/set`.
  - Setting the first password and then refreshing produces a token without the claim.
- Access tokens carry a UUIDv4 `jti`, so two tokens minted in the same second still differ.
- Only SHA-256 digests of refresh tokens, API keys and link tokens are stored. Raw values appear only in a response or an email, and are never logged.

---

## 3. Core Flows

### 3.1 Registration & email verification

```mermaid
sequenceDiagram
    participant UI as SignupForm / VerifyEmailForm
    participant API as Go API
    participant DB as PostgreSQL
    participant Mail as Mailer (log or Gmail)

    UI->>API: POST /auth/register {username, email, password}
    API->>DB: TX - delete matching pending registration, then INSERT user (email_verified=false)
    API->>DB: retire old verification tokens, then INSERT token hash (expires now()+24h)
    API-->>Mail: background send of FRONTEND_URL/verify-email?token=...
    API-->>UI: 201 UserResponse (not signed in)
    UI->>API: POST /auth/email/verify {token, password}
    API->>DB: find active user by unused, unexpired token, then bcrypt compare
    API->>DB: TX - lock token, set email_verified=true (if hash unchanged), spend all tokens
    API-->>UI: 204, then SPA opens /login?verified=success
```

- Registration validates the input:
  - `username`: 3–100 runes of letters, digits, `_ - .`;
  - `email`: ≤ 255 bytes and must parse exactly with `net/mail`;
  - `password`: 8–72 bytes.
- Username and email are trimmed and lower-cased; the role is forced to `user`.
- **Pending registration replacement:** a registration that was never used (unverified, never logged in) does not block anyone for ever.
  - Registering with the same email replaces it immediately.
  - Registering with the same username replaces it after 24 h.
  - A Google sign-in with the same email replaces it too.
- Verification requires the account's **password** as well as the token. A leaked link alone cannot verify the account, and a wrong password leaves the link usable.
- `POST /auth/email/resend` always answers `202`. It mails only an active, unverified account that has a password.
- **Password login needs a verified email.** The `403 email_unverified` answer comes only after the password matched, so it does not reveal whether the account exists. A password reset also verifies the email, because it proves ownership of the mailbox.

### 3.2 Login & lockout

- The `username` field accepts a username or an email.
- **Timing is equalised:**
  - An unknown identifier and a Google-only account both cost one bcrypt comparison against a dummy hash created at startup.
  - A locked account still costs a real comparison before `423` is returned.
- **Lockout policy** (`internal/auth/lockout.go`):
  - `lockoutMaxFailedLogins = 5` and `lockoutDuration = 15 min`, passed to SQL as parameters.
  - The 5th consecutive failure sets `locked_until = now() + 15 min`, resets the counter, and still answers `401`.
  - During the lock every attempt answers `423 account_locked`, and the lock is not extended.
  - A successful login, a password change or a reset clears the lock.
- **`423` is the one deliberate exception** to "all authentication failures look alike".
- **Session issue (`IssueSession`):**
  - mints the JWT;
  - creates a 32-byte refresh token (43 base64url characters; its SHA-256 is stored with the user agent and IP);
  - stamps `last_login_at`.
- Password login and the Google exchange both mint through `IssueSession`.

### 3.3 Refresh rotation & the SPA single-flight lock

```mermaid
sequenceDiagram
    participant UI as AuthProvider (refreshWithLock)
    participant API as POST /auth/refresh
    participant DB as PostgreSQL

    UI->>API: {refresh_token}
    API->>DB: SELECT by hash (expired → delete, 401)
    API->>DB: SELECT user (missing/inactive → 401)
    API->>DB: TX - DELETE ... WHERE hash AND expires_at > now() RETURNING user_id, then INSERT new hash
    API-->>UI: 200 {token, expires_at, refresh_token, refresh_token_expires_at}
```

- Every refresh token is single-use. If two concurrent refreshes present the same token, one of them loses with `401`.
- The SPA therefore sends session restore and every refresh through one **module-level promise** (`refreshPromise`). Without it, StrictMode's double effect would make the losing refresh certain in development.
- A `sessionGeneration` counter discards a refresh that finishes after a sign-out or a new sign-in.
- **Storage:**
  - The access token stays in React state only.
  - The refresh token and a user snapshot sit in `localStorage` (`cosine.refresh_token`, `cosine.auth_user`). This is an accepted XSS trade-off; moving to an HttpOnly cookie would first require server changes to `/refresh` and `/logout`.

### 3.4 Google sign-in (OAuth 2.0 + PKCE + OIDC)

```mermaid
sequenceDiagram
    participant B as Browser
    participant API as /api/v1/auth/google/*
    participant G as Google

    B->>API: GET /login (plain link navigation)
    API-->>B: 302 Google + HttpOnly signed cookie {state, verifier, exp}
    B->>G: consent
    G-->>B: 302 /callback?code&state
    B->>API: GET /callback
    Note over API: clear cookie · verify HMAC + constant-time state<br/>exchange code + verifier · verify ID token<br/>match by sub → else email decision tree
    API-->>B: 302 FRONTEND_URL/auth/callback?code=<60 s one-time code>
    B->>API: POST /exchange {code}
    API-->>B: 200 LoginResponse
```

- **Scopes:** `openid email profile`. Offline access is never requested. Google access and refresh tokens are never stored or logged, and the login-code store holds only a user ID and an expiry.
- **Account decision tree:**
  1. If Google says the email is not verified, the result is `email_not_verified`.
  2. A match by `sub` signs that user in, or gives `account_disabled` if inactive.
  3. Otherwise, by email:
     - no account: create one (`role=user`, `password_hash NULL`, `email_verified=true`, username from the email's local part, retried up to 3 times on a clash);
     - a verified, active account: link it, but only if Google runs the mailbox (`@gmail.com` or the `hd` claim equals the domain); otherwise `account_conflict`;
     - a pending registration: replace it;
     - anything else: `account_unverified`.
- **Cookie:** `oauth_google_state` is HMAC-SHA256 signed with `OAUTH_COOKIE_SECRET` (≥ 32 bytes, separate from `JWT_SECRET`), `HttpOnly`, `SameSite=Lax`, with `Path=/api/v1/auth/google`. It is `Secure` when `GOOGLE_REDIRECT_URL` is https.
- **Development caveat:** cookies are scoped to the host, not the port. Browse the SPA at `http://localhost:5173`, never `127.0.0.1`, or the callback on `localhost:8080` will not receive the cookie.
- **SPA side:**
  - The Google button is a plain `<a href>`, because the API answers with a cross-site 302.
  - `AuthCallbackPage` guards its effect with a `useRef`, because the code is single-use and StrictMode would otherwise spend it twice.
  - The login page renders only whitelisted `?error=` codes and never echoes the raw value.

### 3.5 First password for Google accounts

1. After the Google exchange, `user.has_password === false` and the access token carries `pwd_required`.
2. `RequirePasswordSet` (SPA) keeps the user on `/set-password`. Only `/set-password`, `/auth/callback` and `/reset-password` stay reachable.
3. `POST /auth/password/set` writes the hash only while `password_hash IS NULL` and `last_login_at > now() - 10 min`. A token refresh does not count as a sign-in.
   - Too late: `403 reauthentication_required`. The SPA offers "Sign in with Google again".
   - A password already exists (set elsewhere): `409 password_already_set`. An existing password is never overwritten by this route.
4. `markPasswordSet()` updates the user and refreshes the session to drop `pwd_required`.
5. A Google account can also get its first password through the forgot-password link.

### 3.6 Password reset

- **`/password/forgot`:** always answers `202` with the same body.
  - For an active account, the user's earlier unused link is retired and a new token is created: 256 random bits, of which only the SHA-256 is stored; expiry is computed by Postgres.
  - `FRONTEND_URL/reset-password?token=…` is mailed in a background goroutine. The link is built from config, never from the request.
- **`/password/reset`:**
  - The password is validated and hashed **first**, so a weak password does not burn the link.
  - Then, in one transaction:
    1. lock the token;
    2. revoke all API keys if the email was unverified;
    3. set the password, verify the email and clear the lockout;
    4. spend all reset tokens;
    5. delete **all** refresh tokens.
  - Every unusable-token cause collapses into `401 invalid_reset_token`.
- **SPA side:**
  - The reset page reads `?token=` into state once, strips it from the URL (`navigate(pathname, {replace:true})`), and adds a `no-referrer` meta tag while mounted.
  - After a successful reset it signs out locally and opens `/login?reset=success`.

### 3.7 Mail

- `mail.Mailer` has two methods: `SendPasswordReset` and `SendEmailVerification`.
- **`MAIL_DRIVER=log`** (development):
  - logs the link with a masked recipient (`a***@domain`);
  - `loadFrom` refuses this driver when `GOOGLE_REDIRECT_URL` is https.
- **`MAIL_DRIVER=gmail`:**
  - Sends through the Gmail API (`users.messages.send`), authenticated by a refresh token of the sending account (scope `gmail.send`).
  - Uses `MAIL_FROM`, `GMAIL_CLIENT_ID`, `GMAIL_CLIENT_SECRET` and `GMAIL_REFRESH_TOKEN`.
  - Messages are `multipart/alternative`, quoted-printable.
  - HTTP calls have a 10 s timeout and follow no redirects.
  - Errors carry only the HTTP status and, for token failures, the OAuth error code (`invalid_grant`, `invalid_client`, `unauthorized_client`). Bodies are never logged because they contain the link.
  - While the Google consent screen is in "Testing", refresh tokens expire after 7 days and the error shows up as `invalid_grant`.
- Delivery always happens in a background goroutine with a 15 s timeout. Errors are logged, never returned to the client.

### 3.8 Track page: metadata, cover art, similar tracks

- **Request coordination:**
  - `TrackPage` validates `:id` against `/^[1-9]\d*$/`.
  - It mounts `TrackLoader` (`GET /tracks/{id}`) and `SimilarTracksPanel` (`POST /tracks/similar` with `limit: 100`) together, so both requests run in parallel.
- **Metadata:**
  - `internal/track` reads the track, its artists, genres (latest model) and releases in one `pgx.Batch`.
  - Malformed or all-zero artist MBIDs are cleaned to `null`, and `relations` is exposed as `external_links`.
  - Responses are cached publicly for 5 minutes.
- **Cover art:**
  - The browser asks `coverartarchive.org/release/{mbid}` directly for the selected release. The API never proxies images.
  - The answer, including a 404 miss, is cached in a module-level `Map`.
  - Image choice: prefer the approved front image, then `thumbnails["500"]`, then `large`, then `image`; `http` is upgraded to `https`.
  - The image is preloaded and decoded before display, and requested with `referrerPolicy="no-referrer"`.
- **Streaming links:** `external_links` are matched by hostname to 9 platforms:
  - Spotify, Apple Music, YouTube Music, SoundCloud, Deezer;
  - Amazon Music, Tidal, Bandcamp, Qobuz.

  Only the first link per platform is kept. Generic YouTube links are skipped.
- **Similar tracks:** see [database-schema.md §1](./database-schema.md#1-hnsw-similarity-internalcatalogrepogo).
  - The seed's embedding comes from its latest model version.
  - The search runs `SET LOCAL hnsw.ef_search = 200` and compares only within that model version.
  - A seed without an embedding gives `404`, which the panel shows as an empty list.
- **Favorite button:** sits **only** next to the selected track on its page, never on the similar-track rows.

### 3.9 Search, suggestions, genres, random

- **Suggestions:**
  - `SearchBox` debounces typing by 200 ms and asks for suggestions from 2 characters on.
  - Without a genre it calls `/search/suggest?limit=8`. With a genre it calls `/search` so results stay inside that genre.
  - Each request is aborted when a newer query supersedes it.
- **Results:**
  - `/?q=&genre=&page=` shows 20 per page.
  - The last page is 51, because the API refuses offsets above 1000.
- **Server side:**
  - `normalizeText` (NFKC, case folding; only letters, numbers and `_` are kept) must stay identical to how `tracks.norm_title` / `norm_artist` were written.
  - The query is limited to 8 words and searched with trigram `LIKE`.
  - Results come in 4 rank tiers and fetch `limit+1` rows for `hasMore`.
- **Genres:**
  - A track belongs to a genre when it is the top tag or scores ≥ 0.1, in the latest model version only.
  - `/genres` returns `{name, group, label, trackCount}`, cached for 5 minutes.
  - The page hides genres with fewer than 20 tracks and links each one to `/?genre=`.
- **Random:** `/random` calls `/tracks/random` (any track with an embedding) and **replaces** itself with that track's page, so Back does not roll again.

### 3.10 Favorites & recommendations

- **Storage and limits:** `favorite_tracks (user_id, track_id)`, at most 500 per user.
  - Adding locks the user row (`FOR NO KEY UPDATE`), counts, and inserts with `ON CONFLICT DO NOTHING`.
- **SPA state:** `FavoritesProvider` loads `/favorites/ids` once per account.
  - It shares the set of marked IDs.
  - Toggles are optimistic: the UI changes at once and rolls back on failure.
  - On a `401` it refreshes the token once and retries.
- **`/favorites` page:**
  - **Saved** tab: paged, 20 per page, "Load more".
  - **For you** tab (`?tab=for-you`): calls `/favorites/recommendations`.
- **Ranking** (`internal/favorite/recommend.go`):
  1. Up to 10 seeds (with embeddings) come from the newest 20 favorites.
  2. Each seed fetches 50 neighbours. Up to 200 existing favorites are excluded from the similarity query.
  3. The lists are fused with reciprocal-rank fusion, `k = 60`.
  4. Tracks that are favorites or whose folded "title + artist" was already seen are removed.
  5. Each seed's top 2 are reserved. Picks alternate: 3 by score, then 1 reserved pick.
  6. Ties are broken by score, then `matchConfidence`, then ID.
  7. Every result names the favorite that suggested it (`because`).

### 3.11 Avatars

- **Client side:** the SPA centre-crops to 256×256, draws on a white background and encodes JPEG 0.9 before uploading. A multi-megabyte photo never leaves the browser.
- **Server side:**
  - Accepts only JPEG or PNG, detected from the bytes: ≤ 512 KiB, ≤ 512×512.
  - Re-encodes to JPEG quality 85 on white, then upserts it into `user_avatars`.
  - `GET` is `private, no-store` with `nosniff`.
- `AvatarProvider` keeps one object URL per user, shared by the top bar and the profile page, and revokes the old URL when it is replaced.

### 3.12 API keys

- **Format:** `mk_` + base64url of 32 random bytes = 46 characters.
- **Storage:** the SHA-256 digest plus the 12-character prefix. The raw key is shown once, in the `201` response.
- **Scopes:** `read` and `write`; the default is `read`.
- **Management:**
  - Revoking is a soft delete (`revoked_at`), and every statement is scoped by `user_id`.
  - `last_used_at` is updated at most once a minute, asynchronously: at most 64 concurrent updates, each with a 3 s timeout.
- **Status:** the middleware exists for future plugin routes but is not mounted. In the SPA the account menu's "API" item is disabled ("Coming soon").

---

## 4. Rate Limiting, Client Address & Logging

### Limiters (`internal/platform/ratelimit`, in-process)

The limiter is a fixed window keyed by a string. A rejected call still counts, and old windows are swept at most once per window. `internal/oauth/limiter.go` is an older copy of the same limiter; migrating it is pending cleanup.

| Scope | Endpoint(s) | Key | Limit |
| --- | --- | --- | --- |
| Google | `GET /auth/google/login`, `POST /auth/google/exchange` | IP | 30 / min |
| Forgot password | `POST /auth/password/forgot` | normalised email | 5 / h |
| Forgot password | same | IP | 20 / h |
| Reset password | `POST /auth/password/reset` | IP | 30 / h |
| Resend verification | `POST /auth/email/resend` | identifier | 5 / h |
| Resend verification | same | IP | 20 / h |
| Verify email | `POST /auth/email/verify` | token hash | 10 / h |
| Verify email | same | IP | 30 / h |
| Avatar upload | `PUT /account/avatar` | user ID | 20 / h |
| Favorite writes | `PUT`/`DELETE /favorites/{id}` | user ID | 120 / min |
| Recommendations | `GET /favorites/recommendations` | user ID | 20 / min |
| Similar tracks | `POST /tracks/similar` | IP | 120 / min |
| Catalog browse | `/search`, `/search/suggest`, `/genres`, `/tracks/random` | IP (shared) | 300 / min |

All limiters live in process memory and reset on restart. Multiple API replicas would each hold their own counters.

### Client address (`httpx.ClientIP`)

`ClientIP` uses `r.RemoteAddr` only. `X-Forwarded-For` and `X-Real-IP` are ignored because no trusted proxy is configured and clients could forge them. Behind a reverse proxy, every client would share the proxy's address, so this needs revisiting before deployment.

### Logging (`internal/app/logging.go`)

The logger prints `METHOD path status bytesB elapsed` using `URL.Path` only. chi's default logger prints the full request URI, which would write OAuth `code` and `state` (and reset or verify tokens, if they were ever sent in a query) to the logs. `logging_test.go` fails if a query string ever reaches a log line.

---

## 5. Configuration (`internal/platform/config`)

Invalid values abort startup. Variables listed as "Yes" must be set.

| Variable | Required | Default | Rule |
| --- | --- | --- | --- |
| `PORT` | No | `8080` | — |
| `DB_URL` | Yes (in practice) | `""` | pgx connection string; the process exits if it cannot connect |
| `JWT_SECRET` | **Yes** | — | Non-empty |
| `JWT_EXPIRY_HOURS` | No | `24` | Positive integer |
| `REFRESH_TOKEN_TTL_HOURS` | No | `168` | Positive integer |
| `BCRYPT_COST` | No | `10` | 4–31 |
| `GOOGLE_CLIENT_ID` | **Yes** | — | OAuth client of type "Web application" |
| `GOOGLE_CLIENT_SECRET` | **Yes** | — | Private; never a `VITE_*` variable |
| `GOOGLE_REDIRECT_URL` | **Yes** | — | Absolute http(s) without userinfo or fragment; must match Google Cloud byte for byte. `https` ⇒ `Secure` cookies. |
| `OAUTH_STATE_TTL` | No | `10m` | Positive, ≤ `1h` |
| `OAUTH_COOKIE_SECRET` | **Yes** | — | ≥ 32 bytes |
| `FRONTEND_URL` | **Yes** | — | Absolute http(s), no query, userinfo or fragment; trailing `/` trimmed. Base of every redirect and emailed link. |
| `MAIL_DRIVER` | No | `log` | `log` or `gmail`. `log` is refused with an https redirect URL. |
| `MAIL_FROM` | With `gmail` | — | Valid address; the sending account or a verified alias |
| `GMAIL_CLIENT_ID`, `GMAIL_CLIENT_SECRET`, `GMAIL_REFRESH_TOKEN` | With `gmail` | — | Sending account's OAuth client and refresh token (scope `gmail.send`). Unrelated to Google sign-in. |
| `PASSWORD_RESET_TTL_MINUTES` | No | `30` | 1–1440 |

`backend/.env.example` lists all of these. In Docker, `docker-compose.yml` reads `backend/.env` through an optional `env_file`. It overrides `DB_URL` to `db:5432` and supplies development fallbacks for `JWT_SECRET`, `JWT_EXPIRY_HOURS`, `REFRESH_TOKEN_TTL_HOURS` and `BCRYPT_COST`. The Google credentials are never written into the compose file.

---

## 6. Known Gaps

- `POST /auth/password` is missing from `openapi.yaml`.
- `apikey.RequireAPIKey` is not mounted; no plugin-facing route exists yet.
- No migration runner, no CI, no lint config for Go, and no frontend test runner.
- The catalog is read-only: no upload or indexing pipeline is in this repository.
- `catalog.TrackDetailDTO` / `GetTrackDetail` (album appearances, recording variants) exist but are not routed.
- Rate limiters and OAuth login codes are in memory, so they work for a single instance only.
- The refresh token is stored in `localStorage` (an XSS trade-off).
- "History", "API" and the "Connected Apps" card in the SPA are placeholders.
