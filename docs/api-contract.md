# HTTP API Contract Specification

This specification documents all **24 mounted HTTP endpoints** in [`backend/internal/app/router.go`](../backend/internal/app/router.go) (`GET /health` + 23 `/api/v1/*` method+path routes across 20 path patterns), cross-verified against [`backend/contracts/openapi.yaml`](../backend/contracts/openapi.yaml) and the Go handlers.

> **Spec Drift Note:** `POST /api/v1/auth/password` (`auth.Handler.ChangePassword`) is mounted in `router.go` and consumed by the frontend (`frontend/src/features/auth/api.ts`), but does not currently appear in `backend/contracts/openapi.yaml`.

---

## 1. Wire Conventions

### Request Decoding (`httpx.DecodeJSON`)

All JSON endpoints enforce strict decoding:
- Maximum body size: **1 MiB** (`1 << 20` bytes) -> exceeding returns `413 payload_too_large`.
- `DisallowUnknownFields()`: unexpected JSON keys fail with `400 invalid_body`.
- Exactly **one** JSON object per body: empty bodies, malformed JSON, wrong types, or trailing JSON tokens fail with `400 invalid_body`.

### Naming & ID Serialization Conventions

| Endpoint Group | Field Case | Track / Entity IDs |
| --- | --- | --- |
| Auth, API Keys, Avatar | `snake_case` | JSON numbers (`int64`) |
| `GET /api/v1/tracks/{id}` | `snake_case` | JSON numbers (`int64`) |
| Catalog (`POST /tracks/similar`, `GET /search`, `GET /search/suggest`, `GET /genres`, `GET /tracks/random`) | `camelCase` responses; `seed` is `camelCase`; `exclude_track_ids` is `snake_case` | **Request IDs**: JSON numbers (`int64`). **Response IDs**: JSON strings (`json:"id,string"`) for lossless JS parsing. |

### Shared Error Envelope & Status Codes

All error responses (including router-level 404/405) return `Content-Type: application/json` with:

```json
{"error":{"code":"...","message":"..."}}
```

| Status | `error.code` | Sources |
| --- | --- | --- |
| `400` | `invalid_body` | Empty/truncated/malformed/multi-value JSON, unknown field, wrong field type, or unreadable avatar upload body |
| `400` | `invalid_input` | Domain field/query validation failure |
| `401` | `unauthorized` | Missing/invalid/expired JWT (`auth.RequireAuth`) or API key (`apikey.RequireAPIKey`), or missing context identity |
| `401` | `invalid_credentials` | Wrong password, unknown identifier, or inactive account on login/password-change |
| `401` | `invalid_refresh_token` | Unknown, expired, rotated, replayed, or deactivated-account refresh token |
| `401` | `invalid_reset_token` | Unknown, used, expired, or deactivated-account password reset token |
| `401` | `invalid_code` | Unknown, expired, or reused Google one-time login code |
| `403` | `account_disabled` | Account deactivated before Google one-time code exchange |
| `403` | `reauthentication_required` | `POST /auth/password/set` called more than 10 minutes after sign-in |
| `404` | `not_found` | Unmatched route, non-positive/missing track ID, missing avatar, or unknown/foreign/revoked API key ID |
| `405` | `method_not_allowed` | Known path with unsupported HTTP method |
| `409` | `username_taken` | Duplicate normalized username on registration |
| `409` | `email_taken` | Duplicate normalized email on registration |
| `409` | `password_already_set` | `POST /auth/password/set` on account that already has a password |
| `413` | `payload_too_large` | JSON body > 1 MiB, or avatar upload > 512 KiB |
| `423` | `account_locked` | Password login or password change attempted during active 15-minute lockout window |
| `429` | `too_many_requests` | Rate limiter triggered (Google exchange, forgot/reset, avatar PUT, similar/search/suggest/genres/random) |
| `500` | `internal_error` | Unhandled storage/server error (details logged server-side only) |

---

## 2. Health Endpoint

### `GET /health`
- **Auth**: Public.
- **Response `200 OK`**: `{"status":"ok"}`.

---

## 3. Authentication & Password Endpoints (`/api/v1/auth`)

### `POST /api/v1/auth/register`
- **Auth**: Public.
- **Request**: `{"username": string, "email": string, "password": string}`
  - `username`: trimmed & lower-cased; 3–100 runes; Unicode letters, digits, `_`, `-`, `.`.
  - `email`: trimmed & lower-cased; valid RFC 5322 single address (`mail.ParseAddress`), max 255 bytes.
  - `password`: 8–72 bytes (not trimmed).
- **Response `201 Created`**: `UserResponse`:
  ```json
  {
    "id": 1,
    "username": "alice",
    "email": "alice@example.com",
    "role": "user",
    "is_active": true,
    "email_verified": false,
    "created_at": "2026-12-08T15:00:00+07:00",
    "has_password": true
  }
  ```
- **Errors**: `400 invalid_body | invalid_input`, `409 username_taken | email_taken`.

### `POST /api/v1/auth/login`
- **Auth**: Public.
- **Request**: `{"username": string, "password": string}` (`username` accepts either username or email).
- **Response `200 OK`**: `LoginResponse`:
  ```json
  {
    "token": "<jwt>",
    "expires_at": "2026-12-09T15:00:00+07:00",
    "refresh_token": "<43-char-opaque-token>",
    "refresh_token_expires_at": "2026-12-15T15:00:00+07:00",
    "user": { "...UserResponse..." }
  }
  ```
- **Errors**: `400 invalid_body | invalid_input`, `401 invalid_credentials`, `423 account_locked`.

### `POST /api/v1/auth/refresh`
- **Auth**: Public (authenticated solely by `refresh_token`).
- **Request**: `{"refresh_token": string}` (must be non-blank after trim).
- **Response `200 OK`**: `{"token": string, "expires_at": string, "refresh_token": string, "refresh_token_expires_at": string}` (deliberately omits `user`).
- **Errors**: `400 invalid_body | invalid_input`, `401 invalid_refresh_token`.

### `POST /api/v1/auth/logout`
- **Auth**: Public (authenticated by `refresh_token`).
- **Request**: `{"refresh_token": string}` (must be non-blank after trim).
- **Response `204 No Content`**: Empty body (idempotent; unknown/already-revoked tokens also return `204`).
- **Errors**: `400 invalid_body | invalid_input`.

### `POST /api/v1/auth/password` *(JWT Protected)*
- **Auth**: `Authorization: Bearer <JWT>`.
- **Request**: `{"current_password": string, "new_password": string}` (`new_password` 8–72 bytes).
- **Behavior**: Verifies `current_password` (failed attempts count toward account lockout), checks `is_active` and `locked_until`, hashes `new_password`, updates `users.password_hash`. Does **not** revoke existing refresh tokens.
- **Response `204 No Content`**.
- **Errors**: `400 invalid_body | invalid_input`, `401 unauthorized | invalid_credentials`, `423 account_locked`.

### `POST /api/v1/auth/password/set` *(JWT Protected)*
- **Auth**: `Authorization: Bearer <JWT>`.
- **Request**: `{"new_password": string}` (8–72 bytes).
- **Behavior**: Sets the initial password for a passwordless (Google-created) account if `last_login_at` is within 10 minutes.
- **Response `204 No Content`**.
- **Errors**: `400 invalid_body | invalid_input`, `401 unauthorized | invalid_credentials`, `403 reauthentication_required`, `409 password_already_set`.

### `POST /api/v1/auth/password/forgot`
- **Auth**: Public. Rate limits: `20/hour` per client IP and `5/hour` per normalized email.
- **Request**: `{"email": string}`.
- **Response `202 Accepted`**: `{"message": "if the email belongs to an account, a reset link has been sent"}` (identical whether or not the account exists, is active, or has a password).
- **Errors**: `400 invalid_body | invalid_input`, `429 too_many_requests`.

### `POST /api/v1/auth/password/reset`
- **Auth**: Public. Rate limit: `30/hour` per client IP.
- **Headers**: `Cache-Control: no-store`.
- **Request**: `{"token": string, "new_password": string}` (`new_password` 8–72 bytes; token max 256 chars).
- **Response `204 No Content`** (updates password, clears lockout, retires unused reset tokens, deletes all user refresh tokens).
- **Errors**: `400 invalid_body | invalid_input`, `401 invalid_reset_token`, `429 too_many_requests`.

---

## 4. Google OAuth Endpoints (`/api/v1/auth/google`)

### `GET /api/v1/auth/google/login`
- **Auth**: Public. Rate limit: `30/minute` per client IP (on limit exceeded, redirects to `<FRONTEND_URL>/login?error=google_failed`).
- **Response `302 Found`**:
  - Sets `HttpOnly`, `SameSite=Lax`, `Path=/api/v1/auth/google`, `Secure` (if `https` redirect URL) cookie `oauth_google_state`.
  - Sets `Cache-Control: no-store`, `Referrer-Policy: no-referrer`.
  - Redirects to Google OIDC authorization URL with `state` and PKCE S256 `code_challenge`.

### `GET /api/v1/auth/google/callback`
- **Auth**: Signed `oauth_google_state` cookie.
- **Response `302 Found`**:
  - Clears `oauth_google_state` cookie first (`MaxAge: -1`), sets `Cache-Control: no-store`, `Referrer-Policy: no-referrer`.
  - On success: redirects to `<FRONTEND_URL>/auth/callback?code=<one-time-code>` (`60s` TTL, single-use).
  - On failure: redirects to `<FRONTEND_URL>/login?error=<code>` where `code` is one of `google_cancelled`, `invalid_state`, `email_not_verified`, `account_conflict`, `account_disabled`, `google_failed`.

### `POST /api/v1/auth/google/exchange`
- **Auth**: Public (one-time code). Rate limit: `30/minute` per client IP.
- **Request**: `{"code": string}`.
- **Headers**: `Cache-Control: no-store`.
- **Response `200 OK`**: Same `LoginResponse` schema as `POST /api/v1/auth/login`.
- **Errors**: `400 invalid_body`, `401 invalid_code`, `403 account_disabled`, `429 too_many_requests`.

---

## 5. Account Avatar Endpoints (`/api/v1/account/avatar`)

All three endpoints require `Authorization: Bearer <JWT>` and act on the caller's own avatar.

| Method | Request | Success Response | Key Headers / Limits |
| --- | --- | --- | --- |
| `GET` | — | `200 OK` (`image/jpeg` binary body) | `Content-Length`, `Cache-Control: private, no-store`, `X-Content-Type-Options: nosniff`. `404 not_found` if absent. |
| `PUT` | Raw JPEG or PNG bytes (max `512 KiB`, max `512x512` px) | `204 No Content` (stored as re-encoded JPEG, quality 85, white background) | Rate limit `20/hour` per user ID (`429`). `413 payload_too_large` > 512 KiB. `400 invalid_input` on bad format/dimensions. |
| `DELETE` | — | `204 No Content` (idempotent) | — |

---

## 6. API Key Endpoints (`/api/v1/api-keys`)

All endpoints require `Authorization: Bearer <JWT>` (API keys cannot manage API keys).

### `POST /api/v1/api-keys`
- **Request**: `{"name": string, "scopes"?: string[], "expires_at"?: string | null}`
  - `name`: trimmed, 1–100 runes.
  - `scopes`: optional; defaults to `["read"]`; allowed values `"read"`, `"write"` (trimmed, lower-cased, deduplicated, order-preserved).
  - `expires_at`: optional RFC 3339 timestamp strictly in the future (normalized to UTC).
- **Headers**: `Cache-Control: no-store`, `Location: /api/v1/api-keys/{id}`.
- **Response `201 Created`**:
  ```json
  {
    "id": 1,
    "name": "CI pipeline",
    "key": "mk_<43-base64url-chars>",
    "key_prefix": "mk_<9-chars>",
    "scopes": ["read", "write"],
    "expires_at": null,
    "last_used_at": null,
    "created_at": "2026-12-08T15:00:00+07:00"
  }
  ```
- **Errors**: `400 invalid_body | invalid_input`, `401 unauthorized`.

### `GET /api/v1/api-keys`
- **Response `200 OK`**: `{"api_keys": [...]}` (active/unrevoked keys newest first; `key_prefix` only, never `key` or hash; always `[]` if empty).
- **Errors**: `401 unauthorized`.

### `DELETE /api/v1/api-keys/{id}`
- **Response `204 No Content`** (soft-revokes by setting `revoked_at = now()`).
- **Errors**: `401 unauthorized`, `404 not_found` (non-numeric/non-positive ID, unknown ID, foreign key, or already revoked).

---

## 7. Track & Catalog Endpoints (Public)

### `GET /api/v1/tracks/{id}`
- **Auth / Limits**: Public, no rate limiter.
- **Path Param**: Positive `int64` track ID (`<= 0` or non-numeric returns `404 not_found`).
- **Headers**: `Cache-Control: public, max-age=300` on `200 OK`; `Cache-Control: no-store` on errors.
- **Response `200 OK`**: `TrackMetadataResponse` (`snake_case`, numeric `id`s, non-nil empty arrays `[]`):
  - Fields: `id`, `mbid`, `acoustid_id`, `title`, `artist_display`, `primary_album`, `duration_ms`, `release_year`, `artists` (`[{id, mbid, name, sort_name, join_phrase, position}]`), `genres` (`[{rank, genre, score}]`), `releases` (`[{title, artist, mbid}]`), `external_links` (`[{type, url}]`).
  - Zero UUIDs (`00000000-0000-0000-0000-000000000000`) and malformed UUIDs on `artists[].mbid` are filtered to `null`.
- **Errors**: `404 not_found`, `500 internal_error`.

### `POST /api/v1/tracks/similar`
- **Auth / Limits**: Public. Rate limit: `120/minute` per client IP.
- **Request**:
  ```json
  {
    "seed": {
      "trackId": 1,
      "title": "...",
      "artistDisplay": "...",
      "primaryMbid": "...",
      "acoustidId": "...",
      "durationMs": 240000
    },
    "exclude_track_ids": [2, 3],
    "limit": 10
  }
  ```
  - Validation: `seed` must identify a track (positive `trackId`, non-blank `title`, `primaryMbid`, or `acoustidId`); `exclude_track_ids` max `200` items; `limit` defaults to `10` if omitted/`0`, allowed `1..100`.
- **Response `200 OK`**: `{"tracks": TrackSummaryDTO[]}` (`id` as string, `primaryMbid`, `title`, `artistDisplay`, `primaryAlbum`, `durationMs`, `matchConfidence` in `0..1`).
  - If `seed.trackId` is omitted/non-positive (metadata-only seed), returns `200 {"tracks":[]}`.
  - Never returns `seed.trackId`.
- **Errors**: `400 invalid_body | invalid_input`, `404 not_found` (unknown `trackId` or track without embedding), `429 too_many_requests`.

### `GET /api/v1/search`
- **Auth / Limits**: Public. Rate limit: `300/minute` per client IP (shared with `/search/suggest`, `/genres`, `/tracks/random`).
- **Query Params**:
  - `q` (optional, max 100 runes; normalized words capped at 8; blank/punctuation-only with no `genre` returns empty list)
  - `genre` (optional, max 100 runes, exact stored tag e.g. `"Electronic---House"`; blank `q` with `genre` lists all tracks in that genre sorted by genre score desc)
  - `limit` (optional, default `20`, range `1..50`)
  - `offset` (optional, default `0`, range `0..1000`)
- **Response `200 OK`**: `{"tracks": TrackSuggestionDTO[], "hasMore": boolean}` where `TrackSuggestionDTO` is `{"id": string, "title": string, "artistDisplay": string}`.
- **Errors**: `400 invalid_input`, `429 too_many_requests`.

### `GET /api/v1/search/suggest`
- **Auth / Limits**: Public. Shared `300/minute` per client IP limit.
- **Query Params**: `q` (max 100 runes), `limit` (optional, default `8`, range `1..20`).
- **Response `200 OK`**: `{"tracks": TrackSuggestionDTO[]}`.
- **Errors**: `400 invalid_input`, `429 too_many_requests`.

### `GET /api/v1/genres`
- **Auth / Limits**: Public. Shared `300/minute` per client IP limit.
- **Headers**: `Cache-Control: public, max-age=300`.
- **Response `200 OK`**: `{"genres": GenreDTO[]}` where each item is `{"name": string, "group": string, "label": string, "trackCount": number}` (`name` split on `"---"`, falling back to `group: "Other"` if absent).
- **Errors**: `429 too_many_requests`.

### `GET /api/v1/tracks/random`
- **Auth / Limits**: Public. Shared `300/minute` per client IP limit.
- **Headers**: `Cache-Control: no-store`.
- **Response `200 OK`**: `{"id": "<string-int64>"}` (random track with an embedding).
- **Errors**: `404 not_found` (if no track has an embedding), `429 too_many_requests`.
