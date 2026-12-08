# Codebase Technical Documentation Index

This directory contains the technical specification for **song-recommendation-server** (DoujinGraph), documenting the implemented, production-wired codebase across the Go backend, PostgreSQL + `pgvector` database, HTTP API contract, and React/TypeScript frontend.

## Documentation Map

| Document | Scope |
| --- | --- |
| [architecture.md](./architecture.md) | High-level design, process lifecycle, credential boundaries, auth/OAuth/reset flows, track metadata, cover art, vector recommendation, search/genre flows, rate limits, and config. |
| [database-schema.md](./database-schema.md) | PostgreSQL 16 + `pgvector` + `pg_trgm` migrations, ER diagram, table/constraint/index definitions, and query mechanics. |
| [api-contract.md](./api-contract.md) | Complete HTTP wire specification for all 24 mounted endpoints (`GET /health` + 23 `/api/v1/*` method/path routes), headers, validation, and error envelope. |
| [backend-reference.md](./backend-reference.md) | File-by-file module and symbol inventory for `backend/cmd/api`, `internal/app`, `internal/platform/*`, and all feature packages. |
| [frontend-reference.md](./frontend-reference.md) | File-by-file module and symbol inventory for `frontend/src/*`, routing, token lifecycle, Cover Art Archive integration, and build rules. |

---

## Repository Layout

```text
.
├── backend/
│   ├── cmd/api/            # Executable entrypoint (main.go)
│   ├── contracts/          # OpenAPI 3.0.3 wire contract (openapi.yaml)
│   ├── internal/           # Application composition root, platform helpers, and domain packages
│   ├── migrations/         # Plain SQL up/down migrations (000001–000010)
│   ├── tests/              # Manual REST collection (api-tests.http), FLOWS.md, db.md
│   ├── Dockerfile          # Multi-stage static Go build (CGO_ENABLED=0) on alpine:3.24
│   ├── Makefile            # Local build/test/vet/docker helpers
│   └── go.mod              # Module github.com/dta1tin22/song-recommendation-server/backend (go 1.27.4)
├── frontend/
│   ├── src/                # React 19 + TypeScript + Tailwind v4 + shadcn SPA
│   ├── Dockerfile          # Dev-oriented node:26-alpine Vite server
│   ├── package.json        # pnpm-managed scripts and dependencies
│   ├── tsconfig.app.json   # Strict TypeScript compiler configuration
│   └── vite.config.ts      # Vite 8 config and /api reverse proxy
├── docs/                   # This technical specification
└── docker-compose.yml      # Dev-only compose: frontend (:5173), backend (:8080), db (:5433->5432)
```

> **Note:** There is no root `package.json` or workspace manager. Backend commands run from `backend/`; frontend commands run from `frontend/`.

---

## System Topology

```mermaid
flowchart LR
    Browser["Browser SPA (localhost:5173)"] -->|"Same-origin /api (Vite proxy)"| API["Go API Server (:8080)"]
    Browser -.->|"OAuth 2.0 + PKCE (302)"| Google["Google OAuth / OIDC"]
    Browser -.->|"Direct fetch (Release MBID)"| CAA["Cover Art Archive"]
    API -->|"pgxpool (5432 / host 5433)"| DB[("PostgreSQL 16 + pgvector + pg_trgm")]
    API -->|"Code exchange + ID token verify"| Google
    API -.->|"MAIL_DRIVER=http (Resend API)"| Mailer["https://api.resend.com/emails"]
```

---

## Runtime & Toolchain

| Component | Stack / Version | Configuration Source |
| --- | --- | --- |
| Backend | Go `1.27.4`, `chi/v5`, `pgx/v5`, `pgvector-go`, `golang-jwt/jwt/v5`, `go-oidc/v3` | `backend/go.mod`, `backend/.env` |
| Database | PostgreSQL 16 (`pgvector/pgvector:pg16`), extensions `pg_trgm` and `vector` | `docker-compose.yml`, `backend/migrations/*.up.sql` |
| Frontend | React `19.3.1`, React Router `8.5.2`, Vite `8.3.6`, Tailwind CSS `4.3.5`, TypeScript `~6.0.3`, `pnpm` 12, Node.js 26 | `frontend/package.json`, `frontend/vite.config.ts` |

### Docker Compose Topology (`docker-compose.yml`)

`docker-compose.yml` defines three dev services:
- **`db`**: `pgvector/pgvector:pg16`, exposes host `5433` -> container `5432`, credentials `devuser` / `devpassword`, database `music_db`, persisted in named volume `pgdata`, healthchecked via `pg_isready -U devuser -d music_db`.
- **`backend`**: built from `backend/Dockerfile`, exposes `8080:8080`, reads optional `backend/.env`, sets container `DB_URL` (`db:5432`), and provides dev fallbacks for `JWT_SECRET`, `JWT_EXPIRY_HOURS`, `REFRESH_TOKEN_TTL_HOURS`, and `BCRYPT_COST` (Google credentials still come from `backend/.env`).
- **`frontend`**: built from `frontend/Dockerfile`, exposes `5173:5173`, bind-mounts `./frontend:/app` with isolated named volume `frontend_node_modules:/app/node_modules`, sets `VITE_PROXY_TARGET=http://backend:8080` and `CHOKIDAR_USEPOLLING=true` by default.

---

## Build, Verification & Migration Commands

### Backend (`cd backend`)

```bash
go run ./cmd/api          # Start API server (requires valid env / backend/.env and reachable Postgres)
go build -o bin/api ./cmd/api
go test ./...             # Unit tests (in-memory fakes; no DB required)
go vet ./...
go fmt ./...
```

### Frontend (`cd frontend`)

```bash
pnpm install
pnpm dev                  # Bind 0.0.0.0:5173; proxies /api -> VITE_PROXY_TARGET (default http://localhost:8080)
pnpm build                # tsc -b && vite build (enforces TypeScript checks)
pnpm lint                 # eslint .
pnpm preview              # Serve production bundle from dist/
```

### Database Migrations

There is no automated migration runner. Apply `backend/migrations/*.up.sql` manually in numeric order against a fresh database. See [database-schema.md](./database-schema.md#migration-inventory) for the exact file list (including both `000006_*` files).
