# song-recommendation-server

Server-side music recommendation with embedded vector search.

This file documents the full dev setup (frontend, backend, Docker) and the currently implemented pages. Paths below are relative to the repository root unless stated otherwise.

The backend is no longer a scaffold: password auth (refresh-token rotation, lockout), Google sign-in, and API-key management are implemented, backed by PostgreSQL, and covered by unit tests. There is still no music catalog, upload pipeline, or recommendation engine, and the frontend's password login, signup, search results, and account data remain mockups.

## Repository layout

| Path | What it is |
| --- | --- |
| `frontend/` | Vite + React 19 + TypeScript app, Tailwind v4, shadcn/ui, React Router v8. pnpm-managed. |
| `backend/` | Go module (`go 1.27.4`) with the `cmd/api` entrypoint, feature packages under `internal/`, and SQL migrations under `backend/migrations/`. |
| `docker-compose.yml` | Dev-only compose: frontend Vite server, Go backend, and Postgres. |

There is **no root `package.json` or workspace** — always run frontend commands from `frontend/` and Go commands from `backend/`.

## Requirements

| Tool | Version | Needed for |
| --- | --- | --- |
| Node.js | 26 | Frontend (local dev) |
| pnpm | 12 | Frontend (local dev; `frontend/pnpm-lock.yaml`) |
| Go | 1.27.4+ | Backend (local dev) |
| Docker Engine + Compose plugin / Docker Desktop | current | Optional; container-based dev |

Check what you have:

```bash
node --version
pnpm --version
go version
docker compose version   # optional
```

### Installing the toolchain

**Windows (PowerShell)**

- Node.js 26: install from <https://nodejs.org/> (or `winget install OpenJS.NodeJS`).
- Enable pnpm via Corepack, which ships with Node:

  ```powershell
  corepack enable
  corepack prepare pnpm@12 --activate
  ```

  Alternatively: `npm install -g pnpm@12`.
- Go: install from <https://go.dev/dl/> (or `winget install GoLang.Go`). Restart PowerShell afterward so `go` is on `PATH`.
- Docker: install Docker Desktop and make sure the Compose plugin is enabled.
- Optional: use WSL 2 and follow the Linux commands below instead; the repo commands themselves are identical.

**Linux**

- Node.js 26: use [nvm](https://github.com/nvm-sh/nvm) (`nvm install 26 && nvm use 26`), [fnm](https://github.com/Schniz/fnm), or a distro package if it provides a recent enough version.
- Enable pnpm:

  ```bash
  corepack enable
  corepack prepare pnpm@12 --activate
  ```

  Alternatively: `npm install -g pnpm@12`.
- Go: install from <https://go.dev/dl/> or your package manager, then verify `go version` reports 1.27.4+.
- Docker: install Docker Engine and the Compose plugin (`docker compose version` should work; the old `docker-compose` binary is not required).
- If you use WSL, keep the repo inside the Linux filesystem (not `/mnt/c/...`) for reliable HMR and file watching.

## Run locally (recommended)

Open two terminals. Commands below use POSIX-style paths; they work unchanged in PowerShell, Git Bash, and Linux shells.

### Terminal 1 — frontend

```bash
cd frontend
pnpm install
pnpm dev
```

Open <http://localhost:5173>. The dev server binds `0.0.0.0:5173`. Vite proxies `/api` requests to `http://localhost:8080` by default (see `frontend/vite.config.ts`).

Other frontend commands (run from `frontend/`):

```bash
pnpm build     # tsc -b && vite build — this is the only typecheck
pnpm lint      # eslint . (not type-aware)
pnpm preview   # serve the production build
```

### Terminal 2 — backend

`go run ./cmd/api` loads `backend/.env` from the current working directory. Copy `backend/.env.example` to `backend/.env` and fill in the REQUIRED values — `JWT_SECRET` and `OAUTH_COOKIE_SECRET` (both 32+ bytes) plus the Google client settings. The API refuses to start if the config is invalid, and it connects and pings Postgres at startup, so a running database is required.

```bash
cd backend
cp .env.example .env   # then edit the REQUIRED values
go run ./cmd/api
```

Before the first start, apply the migrations manually in numeric order (there is no migration runner or applied-version tracking):

```bash
psql "$DB_URL" -f migrations/000001_init_schema.up.sql
# then 000002, 000003, 000004
```

Other backend commands (run from `backend/`):

```bash
go build ./cmd/api               # produces the `api` binary
go test ./...                    # unit tests use in-memory fakes; no DB required
go test ./internal/auth -run TestLogin
go vet ./...
```

Routes: `GET /health`; `POST /api/v1/auth/{register,login,refresh,logout}`; `GET /api/v1/auth/google/{login,callback}` and `POST /api/v1/auth/google/exchange`; `/api/v1/api-keys` is JWT-protected. The wire contract lives in `backend/contracts/openapi.yaml`, observable behavior is documented in `backend/tests/FLOWS.md`, and `backend/tests/api-tests.http` is a manual VS Code REST Client collection.

Google sign-in gotcha: cookies are host-scoped, not port-scoped. Browse the SPA at `http://localhost:5173`, **never** `http://127.0.0.1:5173`, or the OAuth state cookie set through the Vite proxy will not be sent to the callback on `localhost:8080`.

## Run with Docker (dev-only)

From the repository root:

```bash
docker compose up --build
```

- Frontend: <http://localhost:5173>
- Backend: port 8080 is mapped. It waits for the `db` healthcheck and reads `backend/.env` through an optional `env_file`, so Google credentials are never duplicated as compose literals.
- Compose injects `VITE_PROXY_TARGET=http://backend:8080` so Vite proxies `/api` to the backend service rather than to the frontend container itself.
- After changing `frontend/package.json` / `pnpm-lock.yaml`, rebuild with `docker compose up --build`. If the mounted `node_modules` volume is stale, reset it with `docker compose down -v` first. Note that `down -v` deletes **both** named volumes: `frontend_node_modules` and `pgdata`.
- If HMR misses changes (common on Docker Desktop and VMs), enable polling:

  ```powershell
  # Windows PowerShell
  $env:CHOKIDAR_USEPOLLING = "true"; docker compose up --build
  ```

  ```bash
  # Linux / WSL / Git Bash
  CHOKIDAR_USEPOLLING=true docker compose up --build
  ```

Stop with `docker compose down`. Both Dockerfiles are dev-oriented; `frontend/Dockerfile` runs `pnpm dev` and has no production/nginx stage.

## Implemented pages / URLs

All pages are reachable from the frontend dev server at `http://localhost:5173`.

| Page | URL | Status and notes |
| --- | --- | --- |
| Home | `/` | Done. Hero copy, search form, seed-style suggestion pills, and Cmd/Ctrl+K focus shortcut. The search submit is currently a no-op; it does not navigate or call an API. |
| Log In | `/login` | UI done. Google sign-in is wired end-to-end (`Continue with Google` → API → Google → `/auth/callback`). The email/password form is a placeholder: submit is prevented and no request is made; "Forgot password?" is a `#` placeholder. Whitelisted `?error=` codes from the Google flow are rendered as an alert. |
| Sign Up | `/signup` | Done as UI only. Display name, email, password with show/hide toggle and minimum length. No API call and submit is a no-op. Links to `/login` and back. |
| Search results | `/search?q=...` | Done as a static placeholder. Reads `q` from the URL query string; shows a seed-track card, query ribbon, and 12 dummy similar-track rows with similarity scores. No backend call, row selection, or "load more" behavior; artwork is a placeholder block. Example: `/search?q=Aphex%20Twin`. |
| User Account | `/account` | UI only, and protected by `RequireAuth`: anonymous visitors are redirected to `/login`. Profile and connected-app cards are mockups (hardcoded profile data, inert `Connect` and `Sign Out` buttons). |
| Auth callback | `/auth/callback?code=...` | Not visible navigation: exchanges the one-time Google code, stores the session, then replaces the history entry with `/`. |

Shared shell (on every page):

- **Top bar** — logo links to `/`, "Search" links to `/search`. "Random Seed", "History", and "API" are `#` placeholders. The right-hand control is auth-aware: signed in → account icon → `/account`; signed out → `Log In` → `/login`.
- **Bottom bar** — static footer.

Routes are registered in `frontend/src/app/router.tsx`, paths are centralized in `frontend/src/app/routes/paths.ts`, and each page lives under `frontend/src/features/`. Unknown paths redirect to `/`.

## Frontend structure and auth state

- `src/app/` owns the router and centralized paths; `src/features/<feature>/` owns pages, components, and feature types; `src/components/` holds shared layout and shadcn UI. `@/` aliases `src/`.
- Auth state lives in `src/features/auth`: the access token is kept **in memory only**, while the refresh token and a user snapshot are stored in `localStorage` (an explicit XSS trade-off).
- Session restore and every refresh share a module-level single-flight promise. Refresh tokens rotate on each use, so a second concurrent call would log the user out — this is why the provider file warns against parallel refreshes.
- The Google button must remain a plain `<a>`: the API answers with a cross-site 302, which an XHR/fetch would not follow. The callback page guards its effect with a `useRef` because the one-time code must not be spent twice.
- `RequireAuth` renders a placeholder while a session restore is in flight, so a hard refresh does not bounce a signed-in user to `/login`.

## Current limitations

- No music catalog, upload pipeline, or recommendation engine; `/search` results and `/account` data are hard-coded placeholders.
- Password login and signup are not wired to the API. Only Google sign-in works end to end.
- No frontend UI for API-key management yet, even though the backend endpoints exist.
- The refresh token is kept in `localStorage`; revisit before production (an HttpOnly cookie would require `/refresh` and `/logout` server changes first).
- No frontend test runner; `pnpm build` (`tsc -b && vite build`) is the only typecheck, and `pnpm lint` is not type-aware.
- The home search form does not pass its input to `/search` yet.
