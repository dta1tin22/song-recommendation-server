# Database Schema & Query Specification

The persistence layer is **PostgreSQL 16** (`pgvector/pgvector:pg16` in `docker-compose.yml`) with two extensions:

- **`pg_trgm`** (installed by `000005`): GIN trigram indexes on the normalized track title and artist.
- **`vector`** (installed by `000006_pgvector`): `halfvec(1280)` embeddings and an HNSW cosine index (`halfvec_cosine_ops`).

The database holds **15 tables**. Seven are account tables: `users`, `api_keys`, `refresh_tokens`, `oauth_accounts`, `password_reset_tokens`, `email_verification_tokens` and `user_avatars`. Seven are catalog tables: `tracks`, `track_recording_variants`, `artists`, `track_artists`, `track_embeddings`, `track_release_cover_art` and `track_genres`. One table, `favorite_tracks`, links users to tracks.

The API only **reads** the catalog tables. No upload or indexing pipeline exists in this repository: an external process fills them.

---

## Migration Inventory

There is no migration runner and no table that records which versions are applied. Migrations are paired `*.up.sql` / `*.down.sql` files in `backend/migrations/`. Apply the `up` files by hand with `psql`, in numeric order:

| Order | File | Purpose |
| --- | --- | --- |
| 1 | `000001_init_schema.up.sql` | Creates `users`, `api_keys` and `refresh_tokens`. |
| 2 | `000002_refresh_token_indexes.up.sql` | Adds `idx_refresh_tokens_user_id` and `idx_refresh_tokens_expires_at`. |
| 3 | `000003_api_key_indexes.up.sql` | Adds `idx_api_keys_user_id`. |
| 4 | `000004_add_oauth_accounts.up.sql` | Drops `NOT NULL` from `users.password_hash`; creates `oauth_accounts`. |
| 5 | `000005_music_schema.up.sql` | Installs `pg_trgm`; creates `tracks`, `track_recording_variants`, `artists`, `track_artists` and `track_embeddings`, with their search and FK indexes. |
| 6a | `000006_pgvector.up.sql` | Installs `vector`; replaces `track_embeddings.vector_blob` with `embedding halfvec(1280)`; adds the HNSW index. |
| 6b | `000006_track_release_cover_art.up.sql` | Creates `track_release_cover_art`. |
| 7 | `000007_add_password_reset_tokens.up.sql` | Creates `password_reset_tokens`. |
| 8 | `000008_track_genres.up.sql` | Creates `track_genres` and `idx_track_genres_genre`. |
| 9 | `000009_track_genres_score_index.up.sql` | Recreates `idx_track_genres_genre` on `(genre, score DESC)`. |
| 10 | `000010_add_user_avatars.up.sql` | Creates `user_avatars`. |
| 11 | `000011_add_email_verification_tokens.up.sql` | Creates `email_verification_tokens`. |
| 12 | `000012_add_favorite_tracks.up.sql` | Creates `favorite_tracks` and its newest-first index. |

Two files share the number `000006`. Apply both: `000006_pgvector` first, then `000006_track_release_cover_art`. Neither depends on the other.

> **Conventions**
> - Account tables use `BIGSERIAL` keys. Catalog entities (`000005` onward) use `BIGINT GENERATED ALWAYS AS IDENTITY`, so an insert must not supply `id`.
> - All timestamps are `TIMESTAMPTZ`. The pool sets the session `timezone` to `Asia/Jakarta`, so values come back as `+07:00`.
> - No `updated_at` column has a trigger. Any repository that writes such a row sets `updated_at = now()` itself.
> - `000005_music_schema.down.sql` deliberately leaves `pg_trgm` installed.
> - Every expiry and lock window (lockout, reset/verify TTL, refresh expiry) is computed by Postgres (`now() + interval`), never by the Go clock.

---

## Entity-Relationship Diagram

```mermaid
erDiagram
    users ||--o{ api_keys : "user_id CASCADE"
    users ||--o{ refresh_tokens : "user_id CASCADE"
    users ||--o| oauth_accounts : "user_id CASCADE, UNIQUE"
    users ||--o{ password_reset_tokens : "user_id CASCADE"
    users ||--o{ email_verification_tokens : "user_id CASCADE"
    users ||--o| user_avatars : "user_id CASCADE (PK)"
    users ||--o{ favorite_tracks : "user_id CASCADE"
    tracks ||--o{ favorite_tracks : "track_id CASCADE"

    tracks ||--o{ track_recording_variants : "track_id CASCADE"
    tracks ||--o{ track_artists : "track_id CASCADE"
    artists ||--o{ track_artists : "artist_id CASCADE"
    tracks ||--o{ track_embeddings : "track_id CASCADE"
    tracks ||--o{ track_release_cover_art : "track_id CASCADE"
    tracks ||--o{ track_genres : "track_id CASCADE"

    users {
        BIGSERIAL id PK
        VARCHAR username UK
        VARCHAR email UK
        VARCHAR password_hash "NULL = Google-only"
        VARCHAR role "user | admin"
        BOOLEAN is_active
        BOOLEAN email_verified
        SMALLINT failed_logins
        TIMESTAMPTZ locked_until
        TIMESTAMPTZ last_login_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    api_keys {
        BIGSERIAL id PK
        BIGINT user_id FK
        VARCHAR name
        VARCHAR key_prefix
        CHAR key_hash UK
        JSONB scopes
        TIMESTAMPTZ expires_at
        TIMESTAMPTZ revoked_at
        TIMESTAMPTZ last_used_at
        TIMESTAMPTZ created_at
    }
    refresh_tokens {
        BIGSERIAL id PK
        BIGINT user_id FK
        CHAR token_hash UK
        TIMESTAMPTZ expires_at
        TIMESTAMPTZ revoked_at
        VARCHAR user_agent
        VARCHAR ip_address
        TIMESTAMPTZ created_at
    }
    oauth_accounts {
        BIGSERIAL id PK
        BIGINT user_id FK,UK
        VARCHAR provider "google"
        VARCHAR provider_user_id "OIDC sub"
        VARCHAR email
        TIMESTAMPTZ created_at
    }
    password_reset_tokens {
        BIGSERIAL id PK
        BIGINT user_id FK
        CHAR token_hash UK
        TIMESTAMPTZ expires_at
        TIMESTAMPTZ used_at
        TIMESTAMPTZ created_at
    }
    email_verification_tokens {
        BIGSERIAL id PK
        BIGINT user_id FK
        CHAR token_hash UK
        TIMESTAMPTZ expires_at
        TIMESTAMPTZ used_at
        TIMESTAMPTZ created_at
    }
    user_avatars {
        BIGINT user_id PK,FK
        BYTEA image
        TIMESTAMPTZ updated_at
    }
    favorite_tracks {
        BIGINT user_id PK,FK
        BIGINT track_id PK,FK
        TIMESTAMPTZ created_at
    }
    tracks {
        BIGINT id PK
        UUID primary_mbid UK
        UUID acoustid_id
        REAL acoustid_score
        TEXT title
        TEXT artist_display
        TEXT primary_album
        INTEGER duration_ms
        SMALLINT release_year
        TEXT norm_title
        TEXT norm_artist
        UUID_ARRAY alias_mbids
        JSONB releases_summary
        JSONB relations
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    track_recording_variants {
        BIGINT id PK
        BIGINT track_id FK
        UUID recording_mbid
        UUID acoustid_id
        REAL acoustid_score
        TEXT title
        TEXT artist_display
        INTEGER duration_ms
        VARCHAR variant_type
        JSONB releases
    }
    artists {
        BIGINT id PK
        UUID mbid UK
        TEXT name
        TEXT sort_name
        JSONB relations
    }
    track_artists {
        BIGINT track_id PK,FK
        BIGINT artist_id PK,FK
        SMALLINT position PK
        VARCHAR join_phrase
    }
    track_embeddings {
        BIGINT track_id PK,FK
        SMALLINT model_version PK
        SMALLINT dim
        HALFVEC embedding "halfvec(1280)"
    }
    track_release_cover_art {
        BIGINT track_id PK,FK
        UUID release_mbid PK
        TEXT release_title
        TEXT title_norm
        TEXT release_artist
        TEXT caa_release_url
        TEXT image_url
        JSONB images
        TIMESTAMPTZ verified_at
    }
    track_genres {
        BIGINT track_id PK,FK
        SMALLINT model_version PK
        SMALLINT rank PK
        TEXT genre
        REAL score
    }
```

---

## Account Tables

### `users` (`000001`, altered by `000004`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `username` | `VARCHAR(100)` | No | `UNIQUE` (`users_username_key`); stored lower-case |
| `email` | `VARCHAR(255)` | No | `UNIQUE` (`users_email_key`); stored lower-case |
| `password_hash` | `VARCHAR(255)` | Yes | bcrypt hash. `NULL` for a Google-only account (since `000004`) |
| `role` | `VARCHAR(50)` | No | `DEFAULT 'user'`, `CHECK (role IN ('user','admin'))` |
| `is_active` | `BOOLEAN` | No | `DEFAULT TRUE` |
| `email_verified` | `BOOLEAN` | No | `DEFAULT FALSE` |
| `failed_logins` | `SMALLINT` | No | `DEFAULT 0` |
| `locked_until` | `TIMESTAMPTZ` | Yes | Lockout end |
| `last_login_at` | `TIMESTAMPTZ` | Yes | Set by every successful session issue (password or Google). Gates `/auth/password/set` (10 min) and marks a registration as used. |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |
| `updated_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |

A **pending registration** is a user row that has:
- `role='user'`, `is_active`, `NOT email_verified` and `last_login_at IS NULL`;
- a non-null `password_hash`.

Registration deletes a pending registration that has the same email, or the same username once the row is more than 24 h old. A Google sign-in for the same email also replaces it.

### `api_keys` (`000001`, `000003`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `name` | `VARCHAR(100)` | No | — |
| `key_prefix` | `VARCHAR(12)` | No | First 12 chars of the raw key (`mk_` + 9) |
| `key_hash` | `CHAR(64)` | No | `UNIQUE`, SHA-256 hex of the raw key |
| `scopes` | `JSONB` | No | `DEFAULT '["read"]'` |
| `expires_at` | `TIMESTAMPTZ` | Yes | — |
| `revoked_at` | `TIMESTAMPTZ` | Yes | Soft revocation |
| `last_used_at` | `TIMESTAMPTZ` | Yes | Updated at most once a minute |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |

- **Index:** `idx_api_keys_user_id (user_id)`.

### `refresh_tokens` (`000001`, `000002`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `token_hash` | `CHAR(64)` | No | `UNIQUE`, SHA-256 hex |
| `expires_at` | `TIMESTAMPTZ` | No | — |
| `revoked_at` | `TIMESTAMPTZ` | Yes | Unused at runtime: rotation and logout `DELETE` the row |
| `user_agent` | `VARCHAR(255)` | Yes | Audit (truncated to 255) |
| `ip_address` | `VARCHAR(45)` | Yes | Audit |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |

- **Indexes:** `idx_refresh_tokens_user_id (user_id)`, `idx_refresh_tokens_expires_at (expires_at)`.

### `oauth_accounts` (`000004`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE`, `UNIQUE` (one Google identity per user) |
| `provider` | `VARCHAR(32)` | No | `CHECK (provider IN ('google'))` |
| `provider_user_id` | `VARCHAR(255)` | No | Google OIDC `sub` |
| `email` | `VARCHAR(255)` | No | Google email at link time (informational) |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

- **Unique:** `(provider, provider_user_id)`.

### `password_reset_tokens` (`000007`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `token_hash` | `CHAR(64)` | No | `UNIQUE` (`password_reset_tokens_token_hash_key`) |
| `expires_at` | `TIMESTAMPTZ` | No | `now() + PASSWORD_RESET_TTL_MINUTES` |
| `used_at` | `TIMESTAMPTZ` | Yes | Set on redemption, or when a newer request retires the token |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

- **Index:** `password_reset_tokens_user_id_idx (user_id)`.

### `email_verification_tokens` (`000011`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `token_hash` | `CHAR(64)` | No | `UNIQUE` (`email_verification_tokens_token_hash_key`) |
| `expires_at` | `TIMESTAMPTZ` | No | `now() + 24h` |
| `used_at` | `TIMESTAMPTZ` | Yes | Set on verification or retirement |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

- **Index:** `email_verification_tokens_user_id_idx (user_id)`.

### `user_avatars` (`000010`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `user_id` | `BIGINT` | No | `PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE` |
| `image` | `BYTEA` | No | `CHECK (octet_length(image) <= 1048576)`. Re-encoded JPEG. |
| `updated_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

### `favorite_tracks` (`000012`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

- **Primary key:** `(user_id, track_id)`, so marking a track twice is a no-op (`ON CONFLICT DO NOTHING`).
- **Index:** `idx_favorite_tracks_user_created (user_id, created_at DESC, track_id DESC)` serves the newest-first list.
- The 500-per-user cap is enforced by the repository, not by a constraint (see Query Mechanics).

---

## Catalog Tables

### `tracks` (`000005`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGINT` | No | `GENERATED ALWAYS AS IDENTITY PRIMARY KEY` |
| `primary_mbid` | `UUID` | No | `UNIQUE` (MusicBrainz recording) |
| `acoustid_id` | `UUID` | Yes | — |
| `acoustid_score` | `REAL` | Yes | — |
| `title` | `TEXT` | No | — |
| `artist_display` | `TEXT` | No | — |
| `primary_album` | `TEXT` | Yes | — |
| `duration_ms` | `INTEGER` | No | — |
| `release_year` | `SMALLINT` | Yes | — |
| `norm_title` | `TEXT` | No | Written with the same rules as `catalog.normalizeText` |
| `norm_artist` | `TEXT` | No | Same |
| `alias_mbids` | `UUID[]` | No | `DEFAULT '{}'` |
| `releases_summary` | `JSONB` | No | `DEFAULT '[]'` |
| `relations` | `JSONB` | No | `DEFAULT '[]'`, `[{"type": "...", "url": "..."}]`, served as `external_links` |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | No | `DEFAULT NOW()` |

- **Indexes:** `idx_tracks_norm_exact (norm_artist, norm_title)`; GIN `idx_tracks_artist_trgm (norm_artist gin_trgm_ops)`; GIN `idx_tracks_title_trgm (norm_title gin_trgm_ops)`.

### `track_recording_variants` (`000005`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGINT` | No | Identity `PRIMARY KEY` |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `recording_mbid` | `UUID` | No | — |
| `acoustid_id` | `UUID` | No | — |
| `acoustid_score` | `REAL` | No | — |
| `title`, `artist_display` | `TEXT` | No | — |
| `duration_ms` | `INTEGER` | Yes | — |
| `variant_type` | `VARCHAR(32)` | No | `DEFAULT 'other'` (`primary`, `duplicate`, `instrumental`, `live`, `remix`, `other`) |
| `releases` | `JSONB` | No | `DEFAULT '[]'` |

- **Constraints:** `UNIQUE (track_id, recording_mbid)`; index `idx_track_recording_variants_track_id`.
- No mounted endpoint reads this table yet. Only the unrouted `catalog.TrackDetailDTO` and `MockRepository` model it.

### `artists` and `track_artists` (`000005`)

**`artists`:** `id` (identity PK), `mbid UUID UNIQUE NULL`, `name TEXT NOT NULL`, `sort_name TEXT NULL`, `relations JSONB DEFAULT '[]'`.

**`track_artists`:** `track_id` (FK CASCADE), `artist_id` (FK CASCADE), `join_phrase VARCHAR(32) DEFAULT ''`, `position SMALLINT`.
- **Primary key:** `(track_id, artist_id, position)`.
- **Index:** `idx_track_artists_artist_id (artist_id)`.

### `track_embeddings` (`000005`, altered by `000006_pgvector`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `model_version` | `SMALLINT` | No | `DEFAULT 1` |
| `dim` | `SMALLINT` | No | — |
| `embedding` | `halfvec(1280)` | Yes | Replaced `vector_blob BYTEA` |

- **Primary key:** `(track_id, model_version)`.
- **HNSW index:** `idx_track_embeddings_hnsw USING hnsw (embedding halfvec_cosine_ops) WITH (m = 16, ef_construction = 64)`.
- Only tracks with a row here can be a similarity seed, appear in similarity results, or be picked by `/tracks/random`.

### `track_release_cover_art` (`000006_track_release_cover_art`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `release_mbid` | `UUID` | No | — |
| `release_title` | `TEXT` | No | — |
| `title_norm` | `TEXT` | No | — |
| `release_artist` | `TEXT` | Yes | — |
| `caa_release_url` | `TEXT` | No | — |
| `image_url` | `TEXT` | Yes | Not served |
| `images` | `JSONB` | No | `DEFAULT '[]'`; not served |
| `verified_at` | `TIMESTAMPTZ` | No | `DEFAULT NOW()` |

- **Constraints:** `PRIMARY KEY (track_id, release_mbid)`, `UNIQUE (track_id, title_norm)`, index `idx_track_release_cover_art_release_mbid`.
- `GET /tracks/{id}` reads only `release_title`, `release_artist` and `release_mbid`. The browser fetches the actual image from the Cover Art Archive.

### `track_genres` (`000008`, `000009`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `model_version` | `SMALLINT` | No | `CHECK (model_version > 0)` |
| `rank` | `SMALLINT` | No | `CHECK (rank BETWEEN 1 AND 10)` |
| `genre` | `TEXT` | No | `"Group---Label"`, e.g. `Electronic---House` |
| `score` | `REAL` | No | `CHECK (score BETWEEN 0 AND 1)` |

- **Constraints:** `PRIMARY KEY (track_id, model_version, rank)`, `UNIQUE (track_id, model_version, genre)`.
- **Index:** `idx_track_genres_genre (genre, score DESC)` (recreated in `000009`).

---

## Key Query Mechanics

### 1. HNSW similarity (`internal/catalog/repo.go`)

- **Seed lookup:** reads the seed's newest `model_version` and its `embedding`. No row, or a `NULL` embedding, returns `ErrTrackNotFound` (404).
- **Search breadth:** the search runs in a transaction whose only job is `SET LOCAL hnsw.ef_search = 200`, and it is rolled back afterwards. An HNSW scan returns at most `ef_search` rows (the default is 40), so this value must stay above the maximum page size of 100.
- **Index-safe ordering:** the query orders by `e.embedding <=> $2::halfvec`, where `$2` is a bound parameter. A CTE or scalar subquery in that position would push pgvector into a sequential scan plus sort.
- **Filters:** rows are restricted to the seed's `model_version`, so embeddings from different models are never compared. The seed itself and `exclude_track_ids` are removed with `NOT (e.track_id = ANY(COALESCE($1::bigint[], '{}')))`.
- **Score:** `1 - distance`, clamped to `[0, 1]` and rounded to 4 decimals, which absorbs half-precision overshoot.

### 2. Text search (`buildSearchQuery`)

- `q` goes through `normalizeText`: NFKC, case folding, and every character that is not a letter, number or `_` becomes a space. It is then split into at most 8 words.
- Each word adds `(norm_title LIKE $n OR norm_artist LIKE $n)`, with `\`, `%` and `_` escaped. A `LIKE` predicate can use the trigram GIN indexes.
- Duplicate `(lower(title), lower(artist_display))` pairs collapse with `DISTINCT ON`, keeping the lowest `id`.
- **Rank tiers:**
  - `0` exact title
  - `1` title prefix
  - `2` artist prefix
  - `3` anything else
- Ties are broken by `length(norm_title)`, then `norm_title`, then `id`.
- The query fetches `limit + 1` rows to compute `hasMore` without a `COUNT(*)`.

### 3. Genres (`listGenresQuery`, `buildGenreSearchQuery`)

- A track belongs to a genre only in its **latest** `model_version`, and only if `rank = 1 OR score >= 0.1` (`genreMinScore`).
- `listGenresQuery` finds the latest version with `MAX(model_version) OVER (PARTITION BY track_id)`. It also groups duplicate `(genre, lower(title), lower(artist_display))` rows, so the counts match what the deduplicated genre search returns.
- Genre search orders by `score DESC, id`, which `idx_track_genres_genre` serves. An optional `q` adds the same word filters as text search.

### 4. Random track

`SELECT … FROM tracks JOIN track_embeddings … ORDER BY random() LIMIT 1`. This is a sequential scan and is acceptable at the current catalog size (~12.5k embedded tracks).

### 5. Batched track metadata (`internal/track/repo.go`)

`GetTrackMetadata` sends four statements in a single `pgx.Batch` round trip:
1. the `tracks` row;
2. `track_artists ⨝ artists` ordered by `position`;
3. `track_genres` for that track's `MAX(model_version)`, ordered by `rank`;
4. `track_release_cover_art` ordered by `title_norm`.

Separate statements avoid the row multiplication a single join would cause.

### 6. Transactions on the account side

- **Login lockout (`RecordFailedLogin`):** a single CTE increments `failed_logins`. On the 5th failure it sets `locked_until = now() + 15 min` and resets the counter. An active lock is left untouched. Both limits are passed as parameters and never hardcoded in SQL.
- **Refresh rotation (`refresh_repo.Rotate`):**
  - `DELETE … WHERE token_hash = $1 AND expires_at > now() RETURNING user_id`, followed by the `INSERT` of the new token, all in one transaction.
  - A guard checks that the returned owner matches.
  - Of two concurrent callers presenting the same token, only one can delete the row.
- **Registration (`CreateUser`):** one transaction deletes any matching pending registration, then inserts the user. Unique violations map to `username_taken` / `email_taken`.
- **First password (`SetInitialPassword`):** a single `UPDATE … WHERE is_active AND password_hash IS NULL AND last_login_at > now() - 10 min`. When no row is updated, the service re-reads the user to tell `password_already_set` apart from `reauthentication_required`.
- **Password reset (`passwordreset.ResetPassword`):** runs in one transaction.
  1. Lock the token row `FOR UPDATE`. It must be unused and unexpired.
  2. If the user's email was **not** verified, revoke all of the user's API keys.
  3. Update `password_hash`, set `email_verified = TRUE` and clear `failed_logins` / `locked_until`, only when `is_active`.
  4. Mark all of the user's unused reset tokens as used.
  5. Delete **all** of the user's `refresh_tokens`.
- **Email verification (`emailverify.MarkVerified`):**
  - Locks the token row `FOR UPDATE`.
  - Sets `email_verified = TRUE`, with `password_hash = $hash` in the `WHERE` clause, so a password changed in the meantime makes the step fail.
  - Spends every unused verification token of that user.
- **Favorites (`favorite.Add`):**
  - Locks the user's row `FOR NO KEY UPDATE`, so concurrent adds cannot overshoot the cap, then counts.
  - `INSERT … ON CONFLICT DO NOTHING`.
  - A foreign-key violation (unknown track) becomes `not_found`.
