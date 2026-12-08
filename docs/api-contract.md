# HTTP API Contract Specification

This document lists every route mounted in [`backend/internal/app/router.go`](../backend/internal/app/router.go): **31 method + path routes**, which are `GET /health` plus 30 routes under `/api/v1`. It was checked against the Go handlers. The machine-readable contract is [`backend/contracts/openapi.yaml`](../backend/contracts/openapi.yaml) (OpenAPI 3.0.3, "Music Backend API" 0.1.0). Observable behaviour, step by step, is in [`backend/tests/FLOWS.md`](../backend/tests/FLOWS.md).

> **Spec drift:** `POST /api/v1/auth/password` (change password, `auth.Handler.ChangePassword`) is mounted and used by the SPA but is **missing from `openapi.yaml`**. Every other route is in the spec.

## Route Summary

| # | Method | Path | Credential | Rate limit |
| --- | --- | --- | --- | --- |
| 1 | GET | `/health` | — | — |
| 2 | POST | `/api/v1/auth/register` | — | — |
| 3 | POST | `/api/v1/auth/login` | — | lockout (5 → 15 min) |
| 4 | POST | `/api/v1/auth/refresh` | refresh token (body) | — |
| 5 | POST | `/api/v1/auth/logout` | refresh token (body) | — |
| 6 | POST | `/api/v1/auth/password/forgot` | — | 5/h per email, 20/h per IP |
| 7 | POST | `/api/v1/auth/password/reset` | reset token (body) | 30/h per IP |
| 8 | POST | `/api/v1/auth/email/verify` | verify token + password (body) | 10/h per token, 30/h per IP |
| 9 | POST | `/api/v1/auth/email/resend` | — | 5/h per identifier, 20/h per IP |
| 10 | POST | `/api/v1/auth/password` | JWT (passwordless allowed) | lockout |
| 11 | POST | `/api/v1/auth/password/set` | JWT (passwordless allowed) | — |
| 12 | GET | `/api/v1/auth/google/login` | — | 30/min per IP |
| 13 | GET | `/api/v1/auth/google/callback` | signed state cookie | — |
| 14 | POST | `/api/v1/auth/google/exchange` | one-time code (body) | 30/min per IP |
| 15 | GET | `/api/v1/tracks/{id}` | — | — |
| 16 | POST | `/api/v1/tracks/similar` | — | 120/min per IP |
| 17 | GET | `/api/v1/search` | — | 300/min per IP (shared) |
| 18 | GET | `/api/v1/search/suggest` | — | shared |
| 19 | GET | `/api/v1/genres` | — | shared |
| 20 | GET | `/api/v1/tracks/random` | — | shared |
| 21–23 | GET / PUT / DELETE | `/api/v1/account/avatar` | JWT | PUT 20/h per user |
| 24 | GET | `/api/v1/favorites` | JWT | — |
| 25 | GET | `/api/v1/favorites/ids` | JWT | — |
| 26 | GET | `/api/v1/favorites/recommendations` | JWT | 20/min per user |
| 27–28 | PUT / DELETE | `/api/v1/favorites/{trackId}` | JWT | 120/min per user |
| 29 | POST | `/api/v1/api-keys` | JWT | — |
| 30 | GET | `/api/v1/api-keys` | JWT | — |
| 31 | DELETE | `/api/v1/api-keys/{id}` | JWT | — |

"Shared" means `/search`, `/search/suggest`, `/genres` and `/tracks/random` draw from one 300-per-minute bucket per client address.

`apikey.RequireAPIKey` (`X-API-Key`) exists but is **not mounted on any route**.

---

## 1. Wire Conventions

### Request decoding (`httpx.DecodeJSON`)

- Maximum body size is **1 MiB**. A larger body gets `413 payload_too_large`.
- Unknown fields are rejected with `400 invalid_body`.
- The body must hold exactly **one** JSON value. An empty, truncated, malformed or wrongly typed body, or one with trailing tokens, gets `400 invalid_body`.

### Authentication headers

- **JWT:** `Authorization: Bearer <token>`.
  - The scheme name is case-insensitive.
  - The header may be at most 4096 bytes.
  - The token must be HS256 with `iss = "music-backend"`, a valid `exp` and a positive integer `sub`.
  - Any failure gives `401 unauthorized`.
- **`pwd_required` claim:**
  - A token minted for a Google-only account (`has_password: false`) carries `pwd_required: true`.
  - `auth.RequireAuth` answers such a token with `403 password_required`.
  - Only the `/auth/password` and `/auth/password/set` routes use `RequireAuthAllowPasswordless`, which accepts it.
- **API key:** `X-API-Key: mk_…` (at most 512 bytes). Not mounted yet.

### Naming and IDs

| Group | Field case | IDs |
| --- | --- | --- |
| Auth, API keys | `snake_case` | JSON numbers |
| `GET /tracks/{id}` | `snake_case` | JSON numbers |
| Catalog (`/tracks/similar`, `/search*`, `/genres`, `/tracks/random`) and favorites | `camelCase` (except the request field `exclude_track_ids`) | **Responses use JSON strings** (`json:"id,string"`) so JavaScript keeps int64 precision. Request IDs are numbers. |

Timestamps are RFC 3339 with the server zone `+07:00` (`Asia/Jakarta`).

### Error envelope

Every error, including router-level 404 and 405, is `Content-Type: application/json`:

```json
{"error":{"code":"...","message":"..."}}
```

| Status | `error.code` | Sources |
| --- | --- | --- |
| 400 | `invalid_body` | Body cannot be decoded (see above); unreadable avatar upload |
| 400 | `invalid_input` | Field or query validation |
| 401 | `unauthorized` | Missing or invalid JWT (or API key) |
| 401 | `invalid_credentials` | Wrong password, unknown identifier, or inactive account on login; wrong current password on change; wrong password on email verify |
| 401 | `invalid_refresh_token` | Unknown, expired, already rotated, or the account is inactive |
| 401 | `invalid_reset_token` | Any unusable reset link |
| 401 | `invalid_verification_token` | Any unusable verification link |
| 401 | `invalid_code` | Unknown, expired or reused Google one-time code |
| 403 | `email_unverified` | Password login before the email is verified (only after the password matched) |
| 403 | `password_required` | JWT with `pwd_required` on a route other than `/auth/password*` |
| 403 | `reauthentication_required` | `/auth/password/set` more than 10 min after the last sign-in |
| 403 | `account_disabled` | Google code exchange for a deactivated account |
| 404 | `not_found` | Unmatched route; unknown track, avatar, favorite target or API key |
| 405 | `method_not_allowed` | Known path, wrong method |
| 409 | `username_taken`, `email_taken` | Registration |
| 409 | `password_already_set` | `/auth/password/set` on an account that already has a password |
| 409 | `favorite_limit_reached` | 501st favorite |
| 413 | `payload_too_large` | JSON > 1 MiB, avatar > 512 KiB |
| 423 | `account_locked` | Login or password change during a lockout |
| 429 | `too_many_requests` | Any rate limiter |
| 500 | `internal_error` | Unexpected failure (details only in the server log) |

---

## 2. Health

### `GET /health`
Public. `200 {"status":"ok"}`. Does not touch the database.

---

## 3. Password Authentication (`/api/v1/auth`)

### Shared schemas

`UserResponse`:
```json
{
  "id": 1,
  "username": "alice",
  "email": "alice@example.com",
  "role": "user",
  "is_active": true,
  "email_verified": true,
  "created_at": "2026-12-08T15:00:00+07:00",
  "has_password": true
}
```

`LoginResponse`:
```json
{
  "token": "<jwt>",
  "expires_at": "2026-12-09T15:00:00+07:00",
  "refresh_token": "<43-char base64url>",
  "refresh_token_expires_at": "2026-12-15T15:00:00+07:00",
  "user": { "...UserResponse..." }
}
```

JWT claims are `sub` (user ID as a string), `username`, `role`, `pwd_required` (only when true), `iss`, `jti` (UUIDv4), `iat` and `exp`. Lifetimes are `JWT_EXPIRY_HOURS` (default 24) for the access token and `REFRESH_TOKEN_TTL_HOURS` (default 168) for the refresh token.

### `POST /auth/register`
- **Request:** `{"username", "email", "password"}`.
  - `username`: trimmed and lower-cased; 3–100 runes of letters, digits, `_`, `-` and `.`.
  - `email`: trimmed and lower-cased; must parse exactly as one address with `net/mail`; at most 255 bytes.
  - `password`: 8–72 bytes, not trimmed.
- **Behaviour:**
  - The role is always `user`; the request cannot set it.
  - A *pending registration* is deleted first. That is an unverified account that has never logged in, either with the same email or with the same username and older than 24 h.
  - A verification email is then sent in the background. A failure to send is logged, not returned.
- **`201`** `UserResponse` with `email_verified: false`. The client is **not** signed in.
- **Errors:** `400 invalid_body | invalid_input`, `409 username_taken | email_taken`.

### `POST /auth/login`
- **Request:** `{"username", "password"}`. The `username` field accepts a username or an email.
- **Order of checks:**
  1. Unknown identifier: a dummy bcrypt comparison, then `401 invalid_credentials`.
  2. Account locked: a real comparison, then `423 account_locked`.
  3. Wrong password: the failure is counted, then `401`. The 5th consecutive failure locks the account for 15 min and still answers `401`.
  4. Inactive: `401 invalid_credentials`.
  5. Email not verified: `403 email_unverified`.
  6. Success: the failure counter and lock are cleared and `last_login_at` is stamped.
- A Google-only account (no password) costs the same dummy comparison as an unknown identifier and answers `401`.
- **`200`** `LoginResponse`.
- **Errors:** `400`, `401 invalid_credentials`, `403 email_unverified`, `423 account_locked`.

### `POST /auth/refresh`
- **Request:** `{"refresh_token"}`, which must not be blank.
- **Behaviour:**
  - The presented token is deleted and a new one inserted, atomically. Every token is single-use.
  - The user is re-read, so an inactive or deleted account gets `401`.
  - `pwd_required` is recomputed, which is how `markPasswordSet` drops the claim.
- **`200`** `{token, expires_at, refresh_token, refresh_token_expires_at}`. There is no `user` field.
- **Errors:** `400`, `401 invalid_refresh_token`.

### `POST /auth/logout`
- **Request:** `{"refresh_token"}`. **`204`** whether or not the token was known (idempotent).
- **Errors:** `400`.

### `POST /auth/password` (change, JWT)
- **Request:** `{"current_password", "new_password"}`; the new password must be 8–72 bytes.
- **Behaviour:**
  - The account must be active and not locked.
  - A wrong current password counts toward the lockout.
  - On success the lockout is cleared. Existing refresh tokens are **not** revoked.
- **`204`**.
- **Errors:** `400`, `401 unauthorized | invalid_credentials`, `423 account_locked`.
- Not in `openapi.yaml`.

### `POST /auth/password/set` (first password, JWT)
- **Request:** `{"new_password"}` (8–72 bytes).
- **Behaviour:** the password is written only if all of these hold, checked in SQL:
  - the account is active;
  - `password_hash IS NULL`;
  - `last_login_at` is within the last **10 minutes**. A token refresh does not move `last_login_at`.
- **`204`**. The SPA then refreshes the session to drop `pwd_required`.
- **Errors:** `400`, `401`, `403 reauthentication_required`, `409 password_already_set`.

### `POST /auth/password/forgot`
- **Request:** `{"email"}`. Rate limits: 5 per hour per normalised email, 20 per hour per IP.
- **`202`** `{"message":"if the email belongs to an account, a reset link has been sent"}` for any valid email, registered or not.
- **Behaviour:**
  - A link is mailed for **every active account**, including a Google account without a password; for that account the link sets the first password.
  - The link is `FRONTEND_URL/reset-password?token=<raw>`.
  - It is valid for `PASSWORD_RESET_TTL_MINUTES` (default 30). A new request retires the previous unused link.
  - Delivery happens in a background goroutine, so response time does not reveal whether the account exists.
- **Errors:** `400`, `429`.

### `POST /auth/password/reset`
- **Request:** `{"token", "new_password"}`. The token may be at most 256 chars. Rate limit: 30 per hour per IP. Responses carry `Cache-Control: no-store`.
- **Behaviour:**
  - The new password is validated **before** the token is touched, so a weak password does not burn the link.
  - Then, in one transaction:
    1. lock the token;
    2. if the email was unverified, revoke every API key;
    3. set the password, `email_verified = true` and clear the lockout;
    4. spend all reset tokens;
    5. delete all refresh tokens.
- **`204`**.
- **Errors:** `400`, `401 invalid_reset_token` (unknown, used, expired or inactive account), `429`.

### `POST /auth/email/verify`
- **Request:** `{"token", "password"}`. Rate limits: 10 per hour per token hash, 30 per hour per IP. Responses carry `Cache-Control: no-store`.
- **Behaviour:**
  - The token must be unused, unexpired (24 h) and belong to an active user.
  - The password must match. A wrong password answers `401 invalid_credentials` and the link **stays usable**.
  - On success `email_verified` is set and every verification token of the user is spent.
- **`204`**. The SPA then shows `/login?verified=success`.
- **Errors:** `400 invalid_input` (blank password), `401 invalid_verification_token | invalid_credentials`, `429`.

### `POST /auth/email/resend`
- **Request:** `{"username"}`, which accepts a username or an email. Rate limits: 5 per hour per identifier, 20 per hour per IP.
- **`202`** `{"message":"if the account is waiting for verification, a link has been sent"}` in every case.
- A link is mailed only to an active, unverified account that has a password.
- **Errors:** `400`, `429`.

---

## 4. Google Sign-in (`/api/v1/auth/google`)

### `GET /google/login`
- **Rate limit:** 30 per minute per IP. Over the limit, the response is a redirect to `FRONTEND_URL/login?error=google_failed`.
- **`302`** to Google's authorization URL:
  - **Scopes:** `openid email profile`; offline access is never requested.
  - **PKCE:** `S256`.
  - **Parameters:** `state` (32 random bytes) and `code_challenge`.
  - **Cookie:** sets `oauth_google_state`.
    - The value is an HMAC-SHA256 over `{state, verifier, exp}`, signed with `OAUTH_COOKIE_SECRET`.
    - Attributes: `HttpOnly`, `SameSite=Lax`, `Path=/api/v1/auth/google`, `Max-Age = OAUTH_STATE_TTL`, and `Secure` when `GOOGLE_REDIRECT_URL` is https.
  - **Headers:** `Cache-Control: no-store`, `Referrer-Policy: no-referrer`.

### `GET /google/callback`
- **Response:** always a `302`. The state cookie is cleared first.
- **Checks:**
  1. A Google `error` parameter ends the flow with `google_cancelled`.
  2. The cookie signature and expiry are checked, and the `state` is compared in constant time. Otherwise: `invalid_state`.
  3. The code is exchanged together with the verifier (15 s timeout).
  4. The ID token is verified against the issuer, audience and expiry.
- **Success:** `302 FRONTEND_URL/auth/callback?code=<one-time code>`.
  - The code is 256 bits, lives 60 s and is single-use.
  - It is held in memory and maps only to a user ID.
- **Failure:** `302 FRONTEND_URL/login?error=<code>`, with `<code>` one of:

| Code | Meaning |
| --- | --- |
| `google_cancelled` | The user cancelled at Google |
| `invalid_state` | Missing, forged, expired or mismatched state cookie |
| `email_not_verified` | Google says the address is not verified |
| `account_conflict` | A verified local account uses this email, and Google does not run that mailbox |
| `account_unverified` | A local account uses this email but is not verified (and is not a replaceable pending registration) |
| `account_disabled` | The matched account is deactivated |
| `google_failed` | Code exchange or ID-token failure, a rate limit, or anything else |

**Account matching (`oauth.Service.LoginWithGoogle`):**
1. Match by `(google, sub)` first. An active match signs in; an inactive one gives `account_disabled`.
2. Otherwise match by email:
   - no account: create one with a `user` role, no password, `email_verified = true`, and a username derived from the email's local part;
   - a verified, active account: **link** it, but only if Google runs the mailbox (`@gmail.com`, or the ID token's `hd` equals the email domain); otherwise `account_conflict`;
   - a pending registration: delete it and create the Google account;
   - anything else: `account_unverified`.

### `POST /google/exchange`
- **Request:** `{"code"}`. Rate limit: 30 per minute per IP. Responses carry `Cache-Control: no-store`.
- The code is taken from the store, the user is re-read and must be active, then a session is issued. This is the **only** place the Google flow mints tokens.
- **`200`** `LoginResponse`. A Google-only user has `has_password: false` and a token with `pwd_required`.
- **Errors:** `400`, `401 invalid_code`, `403 account_disabled`, `429`.

---

## 5. Account Avatar (`/api/v1/account/avatar`, JWT)

Each user can only read and change their own picture.

| Method | Request | Success | Notes |
| --- | --- | --- | --- |
| `GET` | — | `200 image/jpeg` | `Content-Length`, `Cache-Control: private, no-store`, `X-Content-Type-Options: nosniff`. `404 not_found` when the user has no avatar. |
| `PUT` | Raw JPEG or PNG bytes, ≤ 512 KiB, ≤ 512×512 px | `204` | The format is detected from the bytes. The image is drawn on white and re-encoded as JPEG quality 85. Errors: `400 invalid_input` (format or size), `400 invalid_body` (unreadable), `413`, `429` (20 per hour per user). |
| `DELETE` | — | `204` | Idempotent. |

---

## 6. Favorites (`/api/v1/favorites`, JWT)

Track IDs are strings in responses. All responses carry `Cache-Control: private, no-store`.

### `GET /favorites?limit=&offset=`
- `limit` defaults to 20 (1–50); `offset` defaults to 0 (at most 500).
- **`200`** `{"tracks":[{"id","title","artistDisplay","favoritedAt"}], "hasMore": bool}`, newest first.

### `GET /favorites/ids`
- **`200`** `{"ids":["123", …]}`: every favorite of the user (at most 500).

### `GET /favorites/recommendations?limit=`
- `limit` is 1–50; omitted means 50. Rate limit: 20 per minute per user.
- **`200`** `{"tracks":[{"id","title","artistDisplay","matchConfidence","because":{"id","title","artistDisplay"}}]}`.
- **Algorithm:**
  1. The newest 20 favorites supply up to 10 seeds that have an embedding.
  2. Each seed contributes 50 vector neighbours.
  3. The lists are merged by reciprocal-rank fusion (k = 60).
  4. Existing favorites are excluded, and duplicates with the same folded title and artist are removed.
  5. Each seed's top 2 picks are reserved so every seed is represented.
  6. `because` names the seed that contributed the track.
- See `tests/FLOWS.md` for the exact ranking rules.

### `PUT /favorites/{trackId}` / `DELETE /favorites/{trackId}`
- **`204`**. Rate limit for both: 120 per minute per user.
- `PUT` on a track that is already a favorite is a no-op. `DELETE` of something that is not a favorite is also `204`.
- **Errors:**
  - `400 invalid_input` (the ID is not an integer);
  - `404 not_found` (`PUT` with ID ≤ 0 or an unknown track);
  - `409 favorite_limit_reached` (500 favorites already);
  - `429`.

---

## 7. API Keys (`/api/v1/api-keys`, JWT)

API keys cannot manage API keys: these routes take a JWT only.

### `POST /api-keys`
- **Request:** `{"name", "scopes"?, "expires_at"?}`.
  - `name`: trimmed, 1–100 runes.
  - `scopes`: `read` and/or `write`; trimmed, lower-cased and deduplicated. Defaults to `["read"]`.
  - `expires_at`: RFC 3339, must be in the future; stored in UTC.
- **`201`** with headers `Cache-Control: no-store` and `Location: /api/v1/api-keys/{id}`:
  ```json
  {"id":1,"name":"CI","key":"mk_<43 base64url>","key_prefix":"mk_<9>","scopes":["read"],
   "expires_at":null,"last_used_at":null,"created_at":"2026-12-08T15:00:00+07:00"}
  ```
  `key` (46 chars) is returned **only here**. The server keeps just its SHA-256 and the 12-character prefix.
- **Errors:** `400`, `401`.

### `GET /api-keys`
- **`200`** `{"api_keys":[…]}`: active (unrevoked) keys, newest first, without `key`.

### `DELETE /api-keys/{id}`
- **`204`**: a soft revoke (`revoked_at = now()`).
- **Errors:** `404 not_found` for an ID that is not a positive integer, is unknown, belongs to someone else, or was already revoked.

---

## 8. Track & Catalog (public)

### `GET /tracks/{id}`
- No rate limit. An ID that is not numeric or is ≤ 0 gives `404`.
- **Headers:** `Cache-Control: public, max-age=300` on `200`, `no-store` on errors.
- **`200`** (`snake_case`, numeric IDs, empty arrays are `[]`):
  ```json
  {
    "id": 42, "mbid": "…", "acoustid_id": "…|null", "title": "…", "artist_display": "…",
    "primary_album": "…|null", "duration_ms": 240000, "release_year": 2019,
    "artists": [{"id":1,"mbid":"…|null","name":"…","sort_name":"…|null","join_phrase":"","position":0}],
    "genres": [{"rank":1,"genre":"Electronic---House","score":0.83}],
    "releases": [{"title":"…","artist":"…|null","mbid":"…"}],
    "external_links": [{"type":"…","url":"https://…"}]
  }
  ```
  - `genres` comes only from the latest model version and is ordered by rank.
  - An artist `mbid` that is malformed or all zeroes becomes `null`.
  - `releases` comes from `track_release_cover_art`.
  - `external_links` is the stored `tracks.relations`.
- **Errors:** `404 not_found`, `500`.

### `POST /tracks/similar`
- **Rate limit:** 120 per minute per IP.
- **Request:**
  ```json
  {"seed":{"trackId":1,"title":"…","artistDisplay":"…","primaryMbid":"…","acoustidId":"…","durationMs":240000},
   "exclude_track_ids":[2,3],"limit":10}
  ```
  - The seed must identify a track by at least one of: a positive `trackId`, a non-blank `title`, `primaryMbid` or `acoustidId`.
  - `exclude_track_ids` may hold at most 200 IDs.
  - `limit` defaults to 10 (when omitted or 0) and may be 1–100.
- **`200`** `{"tracks":[{"id":"…","primaryMbid","title","artistDisplay","primaryAlbum","durationMs","matchConfidence"}]}`.
  - `matchConfidence` is `1 − cosine distance`, clamped to 0..1 and rounded to 4 decimals.
  - The seed itself never appears.
  - A seed given only by metadata, without a positive `trackId`, returns `200 {"tracks":[]}`.
- **Errors:** `400`, `404 not_found` (unknown seed, or a seed without an embedding), `429`.

### `GET /search?q=&genre=&limit=&offset=`
- **`q`:** optional, at most 100 runes, normalized, at most 8 words. A blank or punctuation-only `q` with no `genre` returns an empty list.
- **`genre`:** optional; the exact stored tag (e.g. `Electronic---House`), at most 100 runes.
  - With a genre, `q` becomes optional.
  - Results are the tracks in that genre, ordered by genre score, descending.
- **`limit`:** 1–50, default 20. **`offset`:** 0–1000, default 0. `hasMore` is true only while `offset + limit ≤ 1000`.
- **`200`** `{"tracks":[{"id":"…","title","artistDisplay"}],"hasMore":bool}`.
- **Errors:** `400 invalid_input`, `429`.

### `GET /search/suggest?q=&limit=`
- `q` follows the same rules as `/search`. `limit` is 1–20, default 8.
- **`200`** `{"tracks":[{"id","title","artistDisplay"}]}`.
- **Errors:** `400`, `429`.

### `GET /genres`
- **Headers:** `Cache-Control: public, max-age=300`.
- **`200`** `{"genres":[{"name":"Electronic---House","group":"Electronic","label":"House","trackCount":412}]}`.
  - `name` is split on `---` into `group` and `label`.
  - A name without `---` gets the group `Other`.
- **Errors:** `429`.

### `GET /tracks/random`
- **Headers:** `Cache-Control: no-store`.
- **`200`** `{"id":"<int64 as string>"}`: a random track that has an embedding.
- **Errors:** `404` (no track has an embedding), `429`.
