# Technical Documentation Index

**DoujinGraph** (repository `song-recommendation-server`) finds tracks that **sound** alike. Every track in the catalog has an audio embedding, and the API returns its nearest neighbours from a pgvector HNSW index.

The product around that core:
- text and genre search, plus a random track;
- accounts: password and Google sign-in, email verification, password reset, avatars and API keys;
- per-user favorites, with recommendations built from them.

These documents describe the code as it is on the `docs` branch.

## Documentation Map

| Document | Scope |
| --- | --- |
| [architecture.md](./architecture.md) | System design, startup and shutdown, credential boundaries, every flow (registration and verification, login and lockout, refresh rotation, Google sign-in, first password, reset, mail, track page, search, favorites, avatars, API keys), rate limits, logging, configuration, known gaps |
| [api-contract.md](./api-contract.md) | Wire specification for all **31** routes (`GET /health` + 30 under `/api/v1`): requests, responses, headers, limits, error codes |
| [database-schema.md](./database-schema.md) | The 15 tables, migrations `000001`–`000012`, full ERD, constraints and indexes, and the important queries and transactions |
| [backend-reference.md](./backend-reference.md) | File-by-file and symbol inventory of `backend/`: composition root, platform packages, 10 feature packages, tests |
| [frontend-reference.md](./frontend-reference.md) | File-by-file and symbol inventory of `frontend/src`: shell, routing and guards, auth, account, favorites, search, track, cross-cutting rules |

Related sources of truth outside `docs/`:
- [`backend/contracts/openapi.yaml`](../backend/contracts/openapi.yaml): machine-readable contract. It is missing `POST /auth/password`.
- [`backend/tests/FLOWS.md`](../backend/tests/FLOWS.md): observable behaviour, case by case.
- [`backend/tests/api-tests.http`](../backend/tests/api-tests.http): manual REST Client collection.
- [`backend/tests/db.md`](../backend/tests/db.md): `psql` cheat sheet.
- `AGENTS.md` (git-ignored): contributor and agent rules.

---

## Repository Layout

```text
.
├── backend/
│   ├── cmd/api/              # main.go: LoadConfig → app.Run
│   ├── internal/
│   │   ├── app/              # composition root, router, path-only logger, similar_finder adapter
│   │   ├── platform/         # leaf helpers: config, httpx, identity, mail, postgres, ratelimit, secret, timezone
│   │   ├── auth/             # password accounts, JWT, refresh rotation, lockout
│   │   ├── emailverify/      # email verification links
│   │   ├── passwordreset/    # forgot / reset password
│   │   ├── oauth/            # Google sign-in (PKCE + OIDC)
│   │   ├── apikey/           # API keys (middleware not mounted yet)
│   │   ├── avatar/           # profile pictures
│   │   ├── favorite/         # favorites + recommendations
│   │   ├── track/            # track metadata page
│   │   └── catalog/          # similarity, search, genres, random
│   ├── migrations/           # 000001–000012 up/down SQL (two 000006 files)
│   ├── contracts/            # openapi.yaml
│   ├── tests/                # FLOWS.md, api-tests.http, db.md
│   ├── Dockerfile            # static build on alpine:3.24, non-root
│   ├── Makefile              # dev/run/build/test/vet/fmt/docker helpers
│   └── .env.example
├── frontend/
│   ├── src/
│   │   ├── app/              # router.tsx, routes/paths.ts
│   │   ├── components/       # layout (TopBar, BottomBar), ui (Button)
│   │   ├── features/         # auth, account, favorites, search, track
│   │   └── lib/, index.css, App.tsx, main.tsx
│   ├── Dockerfile            # dev image: node:26-alpine + pnpm 12, `pnpm dev`
│   ├── package.json, vite.config.ts, tsconfig*.json, eslint.config.js, components.json
│   └── README.md             # partly stale (claims the backend is a stub)
├── docs/                     # this documentation
├── docker-compose.yml        # dev stack: frontend :5173, backend :8080, db host :5433
└── README.md
```

The repository has no root `package.json` and no workspace. Run Go commands from `backend/` and pnpm commands from `frontend/`.

---

## System Topology

```mermaid
flowchart LR
    Browser["Browser SPA (localhost:5173)"] -->|"same-origin /api (Vite proxy)"| API["Go API (:8080)"]
    Browser -.->|"OAuth 2.0 + PKCE (302)"| Google["Google OAuth / OIDC"]
    Browser -.->|"GET /release/{mbid}"| CAA["Cover Art Archive"]
    API -->|"pgxpool"| DB[("PostgreSQL 16 + pgvector + pg_trgm")]
    API -->|"code exchange + ID-token verify"| Google
    API -.->|"MAIL_DRIVER=gmail"| Gmail["Gmail API"]
```

---

## Runtime & Toolchain

| Component | Stack | Configuration |
| --- | --- | --- |
| Backend | Go `1.27.4`, chi v5, pgx v5, pgvector-go, golang-jwt v5, bcrypt, x/oauth2 + go-oidc v3, x/text, godotenv | `backend/go.mod`, `backend/.env` |
| Database | PostgreSQL 16 (`pgvector/pgvector:pg16`), extensions `pg_trgm` and `vector` | `docker-compose.yml`, `backend/migrations` |
| Frontend | React `19.3.1`, React Router `8.5.2`, Vite `8.3.6`, Tailwind `4.3.5`, TypeScript `~6.0.3`, shadcn + radix-ui, pnpm 12, Node 26 | `frontend/package.json`, `frontend/vite.config.ts` |

### Docker Compose (`docker-compose.yml`, development only)

- **`db`:**
  - image `pgvector/pgvector:pg16`, host port `5433` → `5432`;
  - credentials `devuser` / `devpassword`, database `music_db`;
  - volume `pgdata`, healthcheck `pg_isready`.
- **`backend`:**
  - port `8080`, optional `env_file: backend/.env`;
  - `DB_URL` points at `db:5432`;
  - development fallbacks for `JWT_SECRET`, `JWT_EXPIRY_HOURS`, `REFRESH_TOKEN_TTL_HOURS` and `BCRYPT_COST`.
  - Google and Gmail credentials must come from `backend/.env`.
- **`frontend`:**
  - port `5173`;
  - bind mount `./frontend` plus a named volume `frontend_node_modules`;
  - `VITE_PROXY_TARGET=http://backend:8080` and `CHOKIDAR_USEPOLLING=true`, so HMR sees edits made on the host.

`docker compose down -v` deletes **both** `pgdata` (the database) and `frontend_node_modules`.

---

## Commands

### Backend (`cd backend`)

```bash
go run ./cmd/api                       # needs Postgres, JWT_SECRET, Google + OAuth cookie config, FRONTEND_URL
go test ./...                          # offline unit tests (fakes, no DB)
go test ./internal/auth -run TestLogin # one package / pattern
go vet ./...
make help                              # Makefile targets
```

### Frontend (`cd frontend`)

```bash
pnpm install
pnpm dev       # 0.0.0.0:5173, proxies /api → VITE_PROXY_TARGET (default http://localhost:8080)
pnpm build     # tsc -b && vite build — the only typecheck
pnpm lint      # eslint ., not type-aware
pnpm preview
```

The frontend has no test runner; `pnpm build` and `pnpm lint` are the verification.

### Docker (repository root)

```bash
docker compose up --build
```

### Migrations

Nothing applies migrations automatically and nothing records which ones ran. Apply `backend/migrations/*.up.sql` by hand with `psql`, in numeric order, including both `000006_*` files. See [database-schema.md](./database-schema.md#migration-inventory).

The catalog tables (`tracks`, embeddings, genres, releases) are filled by an external pipeline that is not in this repository.
