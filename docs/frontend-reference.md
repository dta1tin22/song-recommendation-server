# Frontend File & Symbol Reference

The frontend (`frontend/`) is a React 19 + TypeScript + Vite 8 + Tailwind CSS v4 + shadcn/ui SPA.

---

## 1. Build, TypeScript & Proxy Configuration

| File | Key Settings |
| --- | --- |
| `frontend/package.json` | React `19.3.1`, React Router `8.5.2`, Vite `8.3.6`, Tailwind CSS `4.3.5`, TypeScript `~6.0.3`, `lucide-react`, `radix-ui`, `shadcn`. Scripts: `dev`, `build` (`tsc -b && vite build`), `lint` (`eslint .`), `preview`. |
| `frontend/tsconfig.app.json` | Path alias `@/* -> ./src/*`, `verbatimModuleSyntax: true` (type-only imports must use `import type`), `erasableSyntaxOnly: true` (no TS enums/namespaces/parameter properties), `noUnusedLocals: true`, `noUnusedParameters: true`. |
| `frontend/vite.config.ts` | Binds `0.0.0.0:5173`, sets `@` alias, enables `usePolling` when `CHOKIDAR_USEPOLLING === "true"`, and proxies `/api` to `VITE_PROXY_TARGET ?? "http://localhost:8080"`. |

---

## 2. Application Shell & Routing

| File | Exported Symbols | Behavior |
| --- | --- | --- |
| `src/main.tsx` | — | Mounts `<App />` into `#root` under `StrictMode`. |
| `src/App.tsx` | `default App` | Wraps `BrowserRouter` (`useTransitions={false}`), `TopBar`, `<main>`, and `BottomBar` inside `AuthProvider` -> `AvatarProvider`. |
| `src/app/routes/paths.ts` | `PATHS` | Centralized route map: `home: "/"`, `login: "/login"`, `signup: "/signup"`, `search: "/search"`, `genres: "/genres"`, `track: "/track/:id"`, `random: "/random"`, `account: "/account"`, `forgotPassword: "/forgot-password"`, `resetPassword: "/reset-password"`, `authCallback: "/auth/callback"`. |
| `src/app/router.tsx` | `AppRouter` | Registers all routes; `/search` redirects to `/` preserving query params (`LegacySearchRedirect`); `/account` is wrapped in `<RequireAuth />`; `*` redirects to `/`. |
| `src/components/layout/top-bar.tsx` | `TopBar` | Fixed header with brand link (`/`), `Genres` and `Random` nav links, and auth-aware account dropdown (`Profile` -> `/account`, `Change Password` dialog, `Sign out`) or `Log In` button. |
| `src/components/layout/bottom-bar.tsx` | `BottomBar` | Persistent footer. |
| `src/components/ui/button.tsx` | `Button`, `buttonVariants` | `shadcn` / `cva` button primitive using `radix-ui` `Slot`. |
| `src/lib/utils.ts` | `cn` | Re-exports `cn` helper. |

### Route Table

| Path | Page Component | Auth Guard | Primary API Calls |
| --- | --- | --- | --- |
| `/` | `SearchPage` | Public | `GET /api/v1/search`, `GET /api/v1/search/suggest` |
| `/search` | Redirect -> `/` | Public | Preserves `?q`, `?genre`, `?page` |
| `/genres` | `GenresPage` | Public | `GET /api/v1/genres` |
| `/track/:id` | `TrackPage` | Public | `GET /api/v1/tracks/{id}`, `POST /api/v1/tracks/similar`, Cover Art Archive |
| `/random` | `RandomTrackPage` | Public | `GET /api/v1/tracks/random` |
| `/login` | `LoginPage` | Public | `POST /api/v1/auth/login`, `<a href="/api/v1/auth/google/login">` |
| `/signup` | `SignupPage` | Public | `POST /api/v1/auth/register` -> `POST /api/v1/auth/login` |
| `/forgot-password` | `ForgotPasswordPage` | Public | `POST /api/v1/auth/password/forgot` |
| `/reset-password` | `ResetPasswordPage` | Public | `POST /api/v1/auth/password/reset` |
| `/auth/callback` | `AuthCallbackPage` | Public | `POST /api/v1/auth/google/exchange` |
| `/account` | `AccountPage` | `RequireAuth` | `GET/PUT/DELETE /api/v1/account/avatar` (via `AvatarProvider`) |

---

## 3. Feature Modules (`src/features/`)

### `features/auth` (`src/features/auth/index.ts`)

Barrel exports: `AuthProvider`, `useAuth`, `RequireAuth`, `AuthCallbackPage`, `ForgotPasswordPage`, `LoginPage`, `ResetPasswordPage`, `SignupPage`, `AuthState`, `AuthStatus`, `AuthUser`, `LoginResult`.

| File | Exported Symbols | Role & Mechanics |
| --- | --- | --- |
| `types/auth.types.ts` | `AuthUser`, `LoginResult`, `RegisterInput`, `RefreshResult`, `GoogleErrorCode` | TypeScript contracts matching `/api/v1/auth/*` payloads. |
| `token-storage.ts` | `readRefreshToken`, `writeRefreshToken`, `clearRefreshToken`, `readStoredUser`, `writeStoredUser`, `clearStoredUser` | Persists refresh token (`"cosine.refresh_token"`) and display snapshot (`"cosine.auth_user"`) in `localStorage`. Access token is **never** stored on disk. |
| `api.ts` | `ApiError`, `toApiError`, `LoginInput`, `ChangePasswordInput`, `login`, `register`, `exchangeGoogleCode`, `refreshSession`, `logoutSession`, `requestPasswordReset`, `resetPassword`, `changePassword`, `setPassword` | Thin `fetch("/api/v1/...")` client with `cache: "no-store"` and structured `ApiError` (`status`, `code`, `message`). |
| `auth-context.ts` | `AuthStatus`, `AuthState`, `AuthContextValue`, `ANONYMOUS`, `AuthContext`, `useAuth` | React context holding `accessToken`, `user`, `status`, `signIn`, `signOut`, `refresh`, `markPasswordSet`. |
| `auth-provider.tsx` | `AuthProvider` | Module-level single-flight `refreshPromise` lock (prevents StrictMode double-spend on rotating refresh tokens) and monotonic `sessionGeneration` counter so stale restores never overwrite newer `signIn`/`signOut` transitions. |
| `components/require-auth.tsx` | `RequireAuth` | Renders accessible status text while `status === "loading"`; redirects `anonymous` visitors to `/login`. |
| `components/google-button.tsx` | `GoogleButton` | Plain `<a href="/api/v1/auth/google/login">` full-page navigation so browser follows the cross-site `302` redirect. |
| `components/password-field.tsx` | `PasswordFieldProps`, `PasswordField` | Password input with visibility toggle. |
| `components/login-form.tsx` | `LoginForm` | Email/username + password login form + whitelisted Google `?error=` alert display. |
| `components/signup-form.tsx` | `SignupForm` | Registers user then signs in immediately. |
| `components/forgot-password-form.tsx` | `ForgotPasswordForm` | Requests password reset email (`202` uniform confirmation). |
| `components/reset-password-form.tsx` | `ResetPasswordForm` | Reads `?token=`, strips token from URL bar, submits new password. |
| `pages/auth-callback-page.tsx` | `AuthCallbackPage` | Exchanges `?code=` once using a `useRef` StrictMode guard, saves session, replaces history with `/`. |
| `pages/{login,signup,forgot-password,reset-password}-page.tsx` | `LoginPage`, `SignupPage`, `ForgotPasswordPage`, `ResetPasswordPage` | Route page wrappers. |

### `features/account` (`src/features/account/index.ts`)

Barrel exports: `AccountPage`.

| File | Exported Symbols | Role & Mechanics |
| --- | --- | --- |
| `api/avatar.ts` | `fetchAvatar`, `uploadAvatar`, `deleteAvatar` | Calls `GET`/`PUT`/`DELETE /api/v1/account/avatar` with `Authorization: Bearer <accessToken>` (`404` on `GET` returns `null`). |
| `lib/resize-avatar.ts` | `resizeAvatar(file)` | Uses `createImageBitmap` + `<canvas>` to center-crop to `256x256` JPEG (`0.9` quality) on a white `#fff` background before upload. |
| `avatar-context.ts` | `AvatarContextValue`, `AvatarContext`, `useAvatar` | Context exposing `{ url, upload, remove }`. |
| `avatar-provider.tsx` | `AvatarProvider` | Fetches avatar on sign-in, tracks object URLs by `userId` and revokes old URLs, retries once after `refresh()` on `401`. |
| `components/avatar-editor.tsx` | `AvatarEditor` | File picker + upload/remove controls using `useAvatar()`. |
| `components/profile-security-card.tsx` | `ProfileSecurityCard` | Displays `AvatarEditor`, read-only `username`, `email`, and `created_at` formatted in `Asia/Jakarta` (`UTC+7`). |
| `components/change-password-dialog.tsx` | `ChangePasswordDialog` | Radix dialog mounted from `TopBar`; calls `setPassword` (and `markPasswordSet()`) when `user.has_password === false`, or `changePassword` otherwise. |
| `pages/account-page.tsx` | `AccountPage` | Protected profile page rendering `ProfileSecurityCard`. |

### `features/search` (`src/features/search/index.ts`)

Barrel exports: `SearchPage`, `GenresPage`, `SearchBox`, `genreSearchPath`.

| File | Exported Symbols | Role & Mechanics |
| --- | --- | --- |
| `types/search.types.ts` | `TrackSuggestion`, `Genre`, `SearchResultsPage` | Wire DTO types for search, suggestions, and genres. |
| `lib/genre.ts` | `genreLabel(genre)`, `genreSearchPath(genre)` | Formats `"Group---Label"` tags and builds `/?genre=...` URLs. |
| `api/results.ts` | `RESULTS_PER_PAGE = 20`, `MAX_RESULTS_PAGE = 51`, `fetchResults` | Queries `GET /api/v1/search?q=&genre=&limit=20&offset=...`. |
| `api/suggestions.ts` | `fetchSuggestions` | Queries `GET /api/v1/search` (when `genre` is active) or `GET /api/v1/search/suggest`. |
| `api/genres.ts` | `fetchGenres` | Queries `GET /api/v1/genres`. |
| `hooks/use-debounced-value.ts` | `useDebouncedValue` | Debounces search box typing. |
| `hooks/use-suggestions.ts` | `useSuggestions` | Fetches suggestions once `query.trim().length >= 2`, aborting superseded requests with `AbortController`. |
| `hooks/use-search-results.ts` | `useSearchResults` | Fetches paginated search/genre results keyed by `[query, genre, page]` with `AbortController`. |
| `components/search-box.tsx` | `SearchBox` | Search input with keyboard navigation (`Cmd`/`Ctrl+K`), debounced typeahead `SuggestionList`, and URL-synced submit. |
| `components/suggestion-list.tsx` | `SuggestionList` | Dropdown list navigating directly to `/track/:id`. |
| `components/search-result-list.tsx` | `SearchResultList` | Renders ranked search result rows linking to `/track/:id`. |
| `pages/search-page.tsx` | `SearchPage` | Home/search view driven by URL `?q`, `?genre`, `?page` query parameters with pagination controls. |
| `pages/genres-page.tsx` | `GenresPage` | Lists all catalog genres grouped by `genre.group` with track counts linking to `/?genre=...`. |

### `features/track` (`src/features/track/index.ts`)

Barrel exports: `TrackPage`, `RandomTrackPage`.

| File | Exported Symbols | Role & Mechanics |
| --- | --- | --- |
| `types/track.types.ts` | `ArtistCredit`, `GenreTag`, `ReleaseItem`, `ExternalLink`, `TrackMetadata`, `SimilarTrack`, `SimilarTracksResponse`, `ApiErrorResponse` | Mirrors `GET /api/v1/tracks/{id}` (`snake_case`) and `POST /api/v1/tracks/similar` (`camelCase`). |
| `services/track.service.ts` | `TrackRequestError`, `getTrack`, `getRandomTrackId`, `getSimilarTracks` | Fetches track detail, random track ID, and top-100 similar tracks (`SIMILAR_TRACKS_LIMIT = 100`). |
| `services/cover-art.service.ts` | `CoverArtRequestError`, `getReleaseCoverArt` | Fetches release cover art directly from `https://coverartarchive.org/release/{mbid}`, caches results in memory (`coverCache`), selects approved front image (`thumbnails["500"]` -> `thumbnails.large` -> `image`), normalizes `http://` -> `https://`. |
| `lib/primary-release.ts` | `findPrimaryRelease`, `isValidReleaseMbid` | Validates release MBIDs and selects the release whose trimmed lower-cased title matches `primary_album` (or `null`). |
| `lib/streaming-platforms.ts` | `StreamingPlatform`, `STREAMING_PLATFORM_LABELS`, `StreamingLink`, `matchStreamingPlatform`, `getStreamingLinks` | Maps external relation URLs to 9 supported platforms (`spotify`, `apple_music`, `youtube_music`, `soundcloud`, `deezer`, `amazon_music`, `tidal`, `bandcamp`, `qobuz`), keeping the first match per platform. |
| `components/track-cover-art.tsx` | `TrackCoverArt` | Renders cover art from `getReleaseCoverArt` with fallback placeholder. |
| `components/track-metadata-card.tsx` | `TrackMetadataCard` | Displays cover art, title, ordered artist credits (`join_phrase`), duration, release year, clickable genre pills (`/?genre=...`), streaming links, and releases. |
| `components/similar-tracks-panel.tsx` | `SimilarTracksPanel` | Fetches and renders ranked similar tracks (`matchConfidence` score) linking to `/track/:id`. |
| `components/sticky-column.tsx` | `StickyColumn` | Layout helper keeping metadata visible beside long similar-track lists. |
| `components/streaming-platform-icon.tsx` | `StreamingPlatformIcon` | Platform icon renderer. |
| `pages/track-page.tsx` | `TrackPage` | Validates numeric `id` (`/^[1-9]\d*$/`), loads track metadata and similar tracks concurrently, embeds `SearchBox` for quick navigation. |
| `pages/random-track-page.tsx` | `RandomTrackPage` | Calls `getRandomTrackId` and replaces history entry with `/track/:id`. |
