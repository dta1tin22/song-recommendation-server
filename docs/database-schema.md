# Database Schema & Query Specification

The persistence layer uses **PostgreSQL 16** (`pgvector/pgvector:pg16` in `docker-compose.yml`) with two extensions:
- **`pg_trgm`** (installed by `000005`): backs GIN trigram indexes on normalized track titles and artists.
- **`vector`** (installed by `000006_pgvector`): provides `halfvec(1280)` and HNSW cosine similarity indexing (`halfvec_cosine_ops`).

---

## Migration Inventory

There is no automated migration runner or version-tracking table. Migrations live under `backend/migrations/` as paired `*.up.sql` and `*.down.sql` scripts and must be applied manually in numeric order:

| Order | File | Purpose |
| --- | --- | --- |
| 1 | `000001_init_schema.up.sql` | Creates `users`, `api_keys`, `refresh_tokens`. |
| 2 | `000002_refresh_token_indexes.up.sql` | Adds `idx_refresh_tokens_user_id` and `idx_refresh_tokens_expires_at` (`IF NOT EXISTS`). |
| 3 | `000003_api_key_indexes.up.sql` | Adds `idx_api_keys_user_id` (`IF NOT EXISTS`). |
| 4 | `000004_add_oauth_accounts.up.sql` | Drops `NOT NULL` on `users.password_hash`; creates `oauth_accounts`. |
| 5 | `000005_music_schema.up.sql` | Installs `pg_trgm`; creates `tracks`, `track_recording_variants`, `artists`, `track_artists`, `track_embeddings`, and search/FK indexes. |
| 6a | `000006_pgvector.up.sql` | Installs `vector`; replaces `track_embeddings.vector_blob` with `embedding halfvec(1280)` and adds HNSW index `idx_track_embeddings_hnsw`. |
| 6b | `000006_track_release_cover_art.up.sql` | Creates `track_release_cover_art` and `idx_track_release_cover_art_release_mbid`. |
| 7 | `000007_add_password_reset_tokens.up.sql` | Creates `password_reset_tokens` and `password_reset_tokens_user_id_idx`. |
| 8 | `000008_track_genres.up.sql` | Creates `track_genres` and `idx_track_genres_genre`. |
| 9 | `000009_track_genres_score_index.up.sql` | Recreates `idx_track_genres_genre` on `(genre, score DESC)`. |
| 10 | `000010_add_user_avatars.up.sql` | Creates `user_avatars`. |

> **Schema Conventions:**
> - Migrations `000001`, `000004`, `000007` use `BIGSERIAL` primary keys; `000005` onward uses `BIGINT GENERATED ALWAYS AS IDENTITY` for catalog entities (inserts must not supply `id`).
> - `updated_at` columns have **no** database triggers; write repositories explicitly set `updated_at = now()`.
> - `000005_music_schema.down.sql` intentionally does not drop `pg_trgm`.

---

## Entity-Relationship Diagram

```mermaid
erDiagram
    users ||--o{ api_keys : "user_id (CASCADE)"
    users ||--o{ refresh_tokens : "user_id (CASCADE)"
    users ||--o| oauth_accounts : "user_id (CASCADE)"
    users ||--o{ password_reset_tokens : "user_id (CASCADE)"
    users ||--o| user_avatars : "user_id (CASCADE)"

    tracks ||--o{ track_recording_variants : "track_id (CASCADE)"
    tracks ||--o{ track_artists : "track_id (CASCADE)"
    artists ||--o{ track_artists : "artist_id (CASCADE)"
    tracks ||--o{ track_embeddings : "track_id (CASCADE)"
    tracks ||--o{ track_release_cover_art : "track_id (CASCADE)"
    tracks ||--o{ track_genres : "track_id (CASCADE)"
```

---

## Auth & Account Tables

### `users` (`000001`, altered by `000004`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `username` | `VARCHAR(100)` | No | `UNIQUE` |
| `email` | `VARCHAR(255)` | No | `UNIQUE` |
| `password_hash` | `VARCHAR(255)` | Yes | `NOT NULL` dropped in `000004` for OAuth-only accounts |
| `role` | `VARCHAR(50)` | No | `DEFAULT 'user'`, `CHECK (role IN ('user', 'admin'))` |
| `is_active` | `BOOLEAN` | No | `DEFAULT TRUE` |
| `email_verified` | `BOOLEAN` | No | `DEFAULT FALSE` |
| `failed_logins` | `SMALLINT` | No | `DEFAULT 0` |
| `locked_until` | `TIMESTAMPTZ` | Yes | — |
| `last_login_at` | `TIMESTAMPTZ` | Yes | — |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |
| `updated_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |

### `api_keys` (`000001`, `000003`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `name` | `VARCHAR(100)` | No | — |
| `key_prefix` | `VARCHAR(12)` | No | Stores first 12 chars (`mk_` + 9 random chars) |
| `key_hash` | `CHAR(64)` | No | `UNIQUE` (SHA-256 hex digest) |
| `scopes` | `JSONB` | No | `DEFAULT '["read"]'` |
| `expires_at` | `TIMESTAMPTZ` | Yes | — |
| `revoked_at` | `TIMESTAMPTZ` | Yes | Soft-revocation timestamp |
| `last_used_at` | `TIMESTAMPTZ` | Yes | Best-effort throttled update (1 min) |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |

- **Indexes**: `idx_api_keys_user_id ON api_keys (user_id)`.

### `refresh_tokens` (`000001`, `000002`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `token_hash` | `CHAR(64)` | No | `UNIQUE` (SHA-256 hex digest) |
| `expires_at` | `TIMESTAMPTZ` | No | — |
| `revoked_at` | `TIMESTAMPTZ` | Yes | Present in schema; runtime rotation & logout use `DELETE` |
| `user_agent` | `VARCHAR(255)` | Yes | Audit metadata |
| `ip_address` | `VARCHAR(45)` | Yes | Audit metadata |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT CURRENT_TIMESTAMP` |

- **Indexes**: `idx_refresh_tokens_user_id ON refresh_tokens (user_id)`, `idx_refresh_tokens_expires_at ON refresh_tokens (expires_at)`.

### `oauth_accounts` (`000004`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE`, `UNIQUE` (`oauth_accounts_user_id_key`) |
| `provider` | `VARCHAR(32)` | No | `CHECK (provider IN ('google'))` |
| `provider_user_id` | `VARCHAR(255)` | No | Google OIDC `sub` claim |
| `email` | `VARCHAR(255)` | No | Snapshot of Google email |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

- **Composite Unique Constraint**: `oauth_accounts_provider_provider_user_id_key UNIQUE (provider, provider_user_id)`.

### `password_reset_tokens` (`000007`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | No | `PRIMARY KEY` |
| `user_id` | `BIGINT` | No | `REFERENCES users(id) ON DELETE CASCADE` |
| `token_hash` | `CHAR(64)` | No | `UNIQUE` (`password_reset_tokens_token_hash_key`) |
| `expires_at` | `TIMESTAMPTZ` | No | — |
| `used_at` | `TIMESTAMPTZ` | Yes | Stamped on redemption or retirement |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

- **Indexes**: `password_reset_tokens_user_id_idx ON password_reset_tokens (user_id)`.

### `user_avatars` (`000010`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `user_id` | `BIGINT` | No | `PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE` |
| `image` | `BYTEA` | No | `CHECK (octet_length(image) <= 1048576)` (re-encoded JPEG bytes) |
| `updated_at` | `TIMESTAMPTZ` | No | `DEFAULT now()` |

---

## Music Catalog & Vector Tables

### `tracks` (`000005`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGINT` | No | `GENERATED ALWAYS AS IDENTITY PRIMARY KEY` |
| `primary_mbid` | `UUID` | No | `UNIQUE` |
| `acoustid_id` | `UUID` | Yes | — |
| `acoustid_score` | `REAL` | Yes | — |
| `title` | `TEXT` | No | — |
| `artist_display` | `TEXT` | No | — |
| `primary_album` | `TEXT` | Yes | — |
| `duration_ms` | `INTEGER` | No | — |
| `release_year` | `SMALLINT` | Yes | — |
| `norm_title` | `TEXT` | No | Normalized title for search matching |
| `norm_artist` | `TEXT` | No | Normalized artist for search matching |
| `alias_mbids` | `UUID[]` | No | `DEFAULT '{}'` |
| `releases_summary` | `JSONB` | No | `DEFAULT '[]'::jsonb` |
| `relations` | `JSONB` | No | `DEFAULT '[]'::jsonb` (`[{"type": "...", "url": "..."}]`) |
| `created_at` | `TIMESTAMPTZ` | No | `DEFAULT NOW()` |
| `updated_at` | `TIMESTAMPTZ` | No | `DEFAULT NOW()` |

- **Indexes**:
  - `idx_tracks_norm_exact ON tracks (norm_artist, norm_title)`
  - `idx_tracks_artist_trgm ON tracks USING GIN (norm_artist gin_trgm_ops)`
  - `idx_tracks_title_trgm ON tracks USING GIN (norm_title gin_trgm_ops)`

### `track_recording_variants` (`000005`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGINT` | No | `GENERATED ALWAYS AS IDENTITY PRIMARY KEY` |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `recording_mbid` | `UUID` | No | — |
| `acoustid_id` | `UUID` | No | — |
| `acoustid_score` | `REAL` | No | — |
| `title` | `TEXT` | No | — |
| `artist_display` | `TEXT` | No | — |
| `duration_ms` | `INTEGER` | Yes | — |
| `variant_type` | `VARCHAR(32)` | No | `DEFAULT 'other'` (documented values: `primary`, `duplicate`, `instrumental`, `live`, `remix`, `other`) |
| `releases` | `JSONB` | No | `DEFAULT '[]'::jsonb` |

- **Constraints & Indexes**: `UNIQUE (track_id, recording_mbid)`, `idx_track_recording_variants_track_id ON track_recording_variants (track_id)`.

### `artists` & `track_artists` (`000005`)

**`artists`**:

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `id` | `BIGINT` | No | `GENERATED ALWAYS AS IDENTITY PRIMARY KEY` |
| `mbid` | `UUID` | Yes | `UNIQUE` |
| `name` | `TEXT` | No | — |
| `sort_name` | `TEXT` | Yes | — |
| `relations` | `JSONB` | No | `DEFAULT '[]'::jsonb` |

**`track_artists`**:

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `artist_id` | `BIGINT` | No | `REFERENCES artists(id) ON DELETE CASCADE` |
| `join_phrase` | `VARCHAR(32)` | No | `DEFAULT ''` |
| `position` | `SMALLINT` | No | — |

- **Constraints & Indexes**: `PRIMARY KEY (track_id, artist_id, position)`, `idx_track_artists_artist_id ON track_artists (artist_id)`.

### `track_embeddings` (`000005`, altered by `000006_pgvector`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `model_version` | `SMALLINT` | No | `DEFAULT 1` |
| `dim` | `SMALLINT` | No | — |
| `embedding` | `halfvec(1280)` | Yes | Added in `000006_pgvector` (replaced `vector_blob BYTEA`) |

- **Primary Key**: `PRIMARY KEY (track_id, model_version)`.
- **Vector Index**: `idx_track_embeddings_hnsw ON track_embeddings USING hnsw (embedding halfvec_cosine_ops) WITH (m = 16, ef_construction = 64)`.

### `track_release_cover_art` (`000006_track_release_cover_art`)

Caches Cover Art Archive metadata per `(track_id, release_mbid)`. Note that `GET /api/v1/tracks/{id}` reads only `release_title`, `release_artist`, and `release_mbid` (never cached `image_url` or `images`).

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `release_mbid` | `UUID` | No | — |
| `release_title` | `TEXT` | No | — |
| `title_norm` | `TEXT` | No | — |
| `release_artist` | `TEXT` | Yes | — |
| `caa_release_url` | `TEXT` | No | — |
| `image_url` | `TEXT` | Yes | — |
| `images` | `JSONB` | No | `DEFAULT '[]'::jsonb` |
| `verified_at` | `TIMESTAMPTZ` | No | `DEFAULT NOW()` |

- **Constraints & Indexes**: `PRIMARY KEY (track_id, release_mbid)`, `UNIQUE (track_id, title_norm)`, `idx_track_release_cover_art_release_mbid ON track_release_cover_art (release_mbid)`.

### `track_genres` (`000008`, `000009`)

| Column | Type | Nullable | Default / Constraints |
| --- | --- | --- | --- |
| `track_id` | `BIGINT` | No | `REFERENCES tracks(id) ON DELETE CASCADE` |
| `model_version` | `SMALLINT` | No | `CHECK (model_version > 0)` |
| `rank` | `SMALLINT` | No | `CHECK (rank BETWEEN 1 AND 10)` |
| `genre` | `TEXT` | No | — |
| `score` | `REAL` | No | `CHECK (score >= 0 AND score <= 1)` |

- **Constraints & Indexes**: `PRIMARY KEY (track_id, model_version, rank)`, `UNIQUE (track_id, model_version, genre)`, `idx_track_genres_genre ON track_genres (genre, score DESC)` (updated in `000009`).

---

## Key Query Mechanics

### 1. HNSW Vector Similarity (`internal/catalog/repo.go`)

- **Seed Lookup (`seedEmbeddingQuery`)**: Fetches the highest `model_version` row for `seed.TrackID` (`ORDER BY model_version DESC LIMIT 1`). Both `model_version` and `embedding` are passed as bound parameters into the similarity query so embeddings are never compared across model versions.
- **Transaction-Scoped Search Breadth**: Opens a transaction solely to run `SET LOCAL hnsw.ef_search = 200` (pgvector's default is 40) and rolls back via `defer` so pooled connections do not retain the setting.
- **Index-Safe Distance Ordering (`similarTracksQuery`)**: Orders by `e.embedding <=> $2::halfvec` where `$2` is a bound `pgvector.HalfVector` parameter (avoiding CTEs or scalar subqueries, which would cause pgvector to fall back to sequential scan + sort). Excludes `seed.TrackID` and `exclude_track_ids` using `NOT (e.track_id = ANY(COALESCE($1::bigint[], '{}'::bigint[])))`.
- **Score Normalization**: Computes `1 - distance`, clamps to `[0, 1]`, and rounds to 4 decimal places (`normalizeMatchConfidence`) to absorb half-precision floating-point overshoot (`1.0001` / `-0.0002`).

### 2. Text & Genre Search (`internal/catalog/repo.go`)

- **Text Search (`buildSearchQuery`)**: Splits normalized query words and emits `(norm_title LIKE $n OR norm_artist LIKE $n)` per word (with `\`, `%`, `_` escaped via `likeEscaper`) so `pg_trgm` GIN indexes remain usable. Deduplicates identical `(lower(title), lower(artist_display))` pairs via `DISTINCT ON`, keeping the lowest `id`, then sorts in 4 tiers:
  1. `0`: Exact `norm_title` match
  2. `1`: `norm_title` prefix match
  3. `2`: `norm_artist` prefix match
  4. `3`: Remaining multi-word matches
  Within each tier, orders by `length(norm_title), norm_title, id`.
- **Genre Membership & Search (`listGenresQuery`, `buildGenreSearchQuery`)**:
  - A track belongs to a genre only in its latest `model_version` and only if `rank = 1 OR score >= 0.1` (`genreMinScore`).
  - `listGenresQuery` uses `MAX(model_version) OVER (PARTITION BY track_id)` and groups by `(genre, lower(title), lower(artist_display))` so track-count matches deduplicated genre search results.
  - `buildGenreSearchQuery` orders by `score DESC, id` (supported by `idx_track_genres_genre (genre, score DESC)`).

### 3. Batched Track Metadata (`internal/track/repo.go`)

`PostgresRepository.GetTrackMetadata` queues four independent statements in a single `pgx.Batch` round trip (`trackMetadataQuery`, `trackArtistsQuery`, `trackGenresQuery` filtering `MAX(model_version)`, and `trackReleasesQuery`), avoiding row multiplication across joins.

### 4. Atomic Session & Password-Reset Transactions

- **Refresh Rotation (`internal/auth/refresh_repo.go`)**: `Rotate` executes `DELETE FROM refresh_tokens WHERE token_hash = $1 AND expires_at > now() RETURNING user_id` and `INSERT INTO refresh_tokens ...` inside one transaction. Only one concurrent caller can match the unexpired row.
- **Password Reset (`internal/passwordreset/repo.go`)**: `ResetPassword` executes `SELECT user_id FROM password_reset_tokens WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now() FOR UPDATE`, verifies `users.is_active` on `UPDATE users`, stamps `used_at = now()` on all unused reset tokens for that user, and deletes all `refresh_tokens` for that user in one transaction.
