# Frontend File & Symbol Reference

The frontend (`frontend/`) is the **DoujinGraph** single-page app.

**Stack:**
- React `19.3.1`, React Router `8.5.2`, TypeScript `~6.0.3` and Vite `8.3.6`.
- Tailwind CSS `4.3.5` through `@tailwindcss/vite`, with shadcn tokens (style `radix-vega`, base colour `neutral`, `lucide` icons), `radix-ui`, `class-variance-authority`, `cn` and `tw-animate-css`.
- Fonts: Inter and JetBrains Mono (`@fontsource-variable`).

**Tooling:** use `pnpm` only.

> `frontend/README.md` is partly stale: it still says the backend is a stub with no API. Trust the code and this document.

---

## 1. Build & Configuration

| File | Key settings |
| --- | --- |
| `package.json` | Scripts: `dev` (`vite`), `build` (`tsc -b && vite build`, the **only** typecheck), `lint` (`eslint .`, not type-aware), `preview` |
| `vite.config.ts` | `@vitejs/plugin-react` + `@tailwindcss/vite`; alias `@ → src`; server `0.0.0.0:5173`; polling when `CHOKIDAR_USEPOLLING=true`; proxies `/api` to `VITE_PROXY_TARGET ?? http://localhost:8080` (`changeOrigin`) |
| `tsconfig.app.json` | ES2023, `@/*` paths, `verbatimModuleSyntax` (use `import type`), `erasableSyntaxOnly` (no enums, namespaces or parameter properties), `noUnusedLocals`, `noUnusedParameters` |
| `eslint.config.js` | `@eslint/js` recommended, `typescript-eslint`, `react-hooks`, `react-refresh` |
| `components.json` | shadcn config. There is no `tailwind.config.*`: tokens live in `src/index.css`. |
| `index.html` | Title "DoujinGraph", `/favicon.svg` (no `public/` folder is tracked) |
| `Dockerfile` | Development image `node:26-alpine` running `pnpm dev` |

The test runner is not set up. Verify changes with `pnpm build` and `pnpm lint`.

---

## 2. Application Shell & Routing

| File | Symbols | Behaviour |
| --- | --- | --- |
| `src/main.tsx` | — | Renders `<App />` under `StrictMode` |
| `src/App.tsx` | `App` | `AuthProvider` → `AvatarProvider` → `FavoritesProvider` → `BrowserRouter useTransitions={false}` → `TopBar`, `<main class="pt-14">` with `AppRouter`, `BottomBar` |
| `src/app/routes/paths.ts` | `PATHS` | Every route path (table below) |
| `src/app/router.tsx` | `AppRouter`, `LegacySearchRedirect` | All routes sit under `RequirePasswordSet`. `/account` and `/favorites` also sit under `RequireAuth`. `/search` redirects to `/` and keeps the query string; `*` goes to `/`. |
| `src/components/layout/top-bar.tsx` | `TopBar` | Fixed header (3.5 rem): brand, **Genres** and **Random** links, and the account menu (below). Shows a placeholder while loading and **Log In** when anonymous. |
| `src/components/layout/bottom-bar.tsx` | `BottomBar` | Footer "doujingraph" with GitHub, X and Facebook links |
| `src/components/ui/button.tsx` | `Button`, `buttonVariants` | shadcn/cva button (`asChild` via radix `Slot`; sizes include `icon`, `icon-sm`, `sm`) |
| `src/lib/utils.ts` | `cn` | Re-export from the `cn` package |
| `src/index.css` | — | Tailwind v4 `@import`, `tw-animate-css`, shadcn CSS variables (light and dark), fonts |

**Account menu** (`TopBar`):
- **Profile** → `/account`.
- **Favorites** → `/favorites`.
- **Change Password**: opens `ChangePasswordDialog`. It shows a "Locked" badge while `has_password` is false.
- **History** and **API**: disabled, "Coming soon".
- **Sign out**.

**`useTransitions={false}` is deliberate.** React Router v8 otherwise wraps location updates in `startTransition`. A sign-out's urgent state clear would then commit while the user is still on `/account`, and `RequireAuth` would redirect to `/login` before the sign-out handler's `navigate("/")` lands.

### Route table

| Path | Page | Guard | API calls |
| --- | --- | --- | --- |
| `/` | `SearchPage` (`?q=&genre=&page=`) | — | `GET /search`, `GET /search/suggest` |
| `/search` | redirect → `/` | — | keeps the query string |
| `/genres` | `GenresPage` | — | `GET /genres` |
| `/track/:id` | `TrackPage` | — | `GET /tracks/{id}`, `POST /tracks/similar`, Cover Art Archive, favorites |
| `/random` | `RandomTrackPage` | — | `GET /tracks/random` |
| `/login` | `LoginPage` (`?error=`, `?reset=success`, `?verified=success`) | — | `POST /auth/login`, `POST /auth/email/resend`, Google link |
| `/signup` | `SignupPage` | — | `POST /auth/register`, `POST /auth/email/resend` |
| `/verify-email` | `VerifyEmailPage` (`?token=`) | — | `POST /auth/email/verify` |
| `/forgot-password` | `ForgotPasswordPage` | — | `POST /auth/password/forgot` |
| `/reset-password` | `ResetPasswordPage` (`?token=`) | open during the password hold | `POST /auth/password/reset` |
| `/set-password` | `SetPasswordPage` | open during the password hold | `POST /auth/password/set` |
| `/auth/callback` | `AuthCallbackPage` (`?code=`) | open during the password hold | `POST /auth/google/exchange` |
| `/account` | `AccountPage` | `RequireAuth` | `GET/PUT/DELETE /account/avatar` |
| `/favorites` | `FavoritesPage` (`?tab=for-you`) | `RequireAuth` | `GET /favorites`, `GET /favorites/recommendations` |

**Guards:**
- `RequireAuth` shows "Restoring session…" while loading. An anonymous visitor goes to `/login` with `state.from`.
- `RequirePasswordSet` holds a signed-in user whose `has_password === false` on `/set-password`. Only the paths marked "open during the password hold" stay reachable.

---

## 3. Feature Modules (`src/features/`)

### `features/auth`

Barrel (`index.ts`):
- Components: `AuthProvider`, `useAuth`, `RequireAuth`, `RequirePasswordSet`.
- Pages: `AuthCallbackPage`, `ForgotPasswordPage`, `LoginPage`, `ResetPasswordPage`, `SetPasswordPage`, `SignupPage`, `VerifyEmailPage`.
- Types: `AuthState`, `AuthStatus`, `AuthUser`, `LoginResult`.

| File | Symbols | Role |
| --- | --- | --- |
| `types/auth.types.ts` | `AuthUser` (`has_password?`, `email_verified`, …), `LoginResult`, `RegisterInput`, `RefreshResult`, `GoogleErrorCode` (`google_cancelled`, `invalid_state`, `email_not_verified`, `account_conflict`, `account_unverified`, `account_disabled`, `google_failed`, `invalid_code`) | Wire types |
| `token-storage.ts` | `read/write/clearRefreshToken`, `read/write/clearStoredUser` | `localStorage` keys `cosine.refresh_token` and `cosine.auth_user`. The access token is never stored. |
| `api.ts` | `ApiError(status, code, message)`, `toApiError`, `login` (sends `{username: identifier, password}`), `register`, `exchangeGoogleCode`, `refreshSession`, `logoutSession`, `requestPasswordReset`, `resetPassword`, `verifyEmail`, `resendVerification` (`{username}`), `changePassword`, `setPassword`; types `LoginInput`, `ChangePasswordInput` | `fetch` to `/api/v1/auth/*` with `cache: "no-store"` |
| `auth-context.ts` | `AuthStatus` (`loading` / `authenticated` / `anonymous`), `AuthState`, `AuthContextValue` (`signIn`, `signOut`, `refresh`, `markPasswordSet`), `ANONYMOUS`, `AuthContext`, `useAuth` | A separate file so Fast Refresh works |
| `auth-provider.tsx` | `AuthProvider` | Holds the access token in memory (see below) |
| `components/require-auth.tsx` | `RequireAuth` | Route guard |
| `components/require-password-set.tsx` | `RequirePasswordSet` | Holds Google-only users on `/set-password` |
| `components/google-button.tsx` | `GoogleButton` | Plain `<a href="/api/v1/auth/google/login">`. It must be a full navigation because the API answers with a cross-site 302. |
| `components/password-field.tsx` | `PasswordField` | Password input with a show/hide toggle; shared with the change-password dialog |
| `components/login-form.tsx` | `LoginForm` | Username or email plus password; "remember" is UI-only (below) |
| `components/resend-verification-button.tsx` | `ResendVerificationButton` | Calls `/auth/email/resend` |
| `components/signup-form.tsx` | `SignupForm` | `{username, email, password}` → "check your email" panel (link valid 24 h) with a resend button. The user is **not** signed in. The field is a username: the backend has no display-name column. |
| `components/verify-email-form.tsx` | `VerifyEmailForm` | Verifies the emailed link (below) |
| `components/forgot-password-form.tsx` | `ForgotPasswordForm` | Shows the same confirmation whether or not the email exists |
| `components/reset-password-form.tsx` | `ResetPasswordForm` | Sets a new password from the emailed link (below) |
| `components/set-password-form.tsx` | `SetPasswordForm` | First password for a Google account (below) |
| `pages/auth-callback-page.tsx` | `AuthCallbackPage` | Exchanges the Google code (below) |
| `pages/*-page.tsx` | `LoginPage`, `SignupPage`, `VerifyEmailPage`, `ForgotPasswordPage`, `ResetPasswordPage`, `SetPasswordPage` | Page wrappers |

**`LoginForm`:**
- Shows only whitelisted `?error=` messages and never echoes the raw value. Shows fixed notices for `?reset=success` and `?verified=success`.
- Handles `account_locked`, `email_unverified` (offers `ResendVerificationButton`) and `invalid_credentials`.
- Links to forgot-password and signup.

**`VerifyEmailForm`:**
- Reads `?token=` once, strips it from the URL and adds a `no-referrer` meta tag.
- Asks for the account password.
- Success goes to `/login?verified=success`. `invalid_verification_token` shows an "invalid link" panel.

**`ResetPasswordForm`:**
- Handles the token the same way as `VerifyEmailForm`.
- Checks on the client that the password is 8–72 bytes and that the confirmation matches.
- `invalid_reset_token` shows a "request a new link" panel. A weak password keeps the form, because the link is not spent.
- Success: `signOut()`, then `/login?reset=success`.

**`SetPasswordForm`:**
- On a `401` it refreshes once and retries.
- `reauthentication_required` offers "Sign in with Google again".
- Success calls `markPasswordSet()`.

**`AuthCallbackPage`:**
- A `useRef` guard ensures the single-use code is exchanged exactly once, even under StrictMode. Do not add a `cancelled` cleanup that throws away the only exchange.
- On success it calls `signIn`, then replaces history with `/`.
- Errors map to `/login?error=`: `invalid_code` and `account_disabled` keep their code; anything else becomes `google_failed`.

#### `AuthProvider` mechanics

- **Initial state:** `loading` if a refresh token is stored, otherwise anonymous. The stored user snapshot is shown immediately while the session restores.
- **Single flight:** restoring and every `refresh()` share one module-level `refreshPromise`. Refresh tokens rotate on every use, so a second concurrent call would log the user out.
- **`sessionGeneration`:** a counter that stops a refresh started before a sign-out or sign-in from restoring an old session.
- **`signOut`:**
  - waits for any in-flight rotation;
  - clears the access token and both `localStorage` keys, so the header shows "Log In" at once;
  - then revokes the current (or freshly rotated) refresh token with `/auth/logout`.
- **`markPasswordSet`:** sets `has_password: true` and refreshes, so the new access token no longer carries `pwd_required`.

### `features/account`

Barrel: `AccountPage`.

| File | Symbols | Role |
| --- | --- | --- |
| `api/avatar.ts` | `fetchAvatar` (404 → `null`), `uploadAvatar` (PUT with the blob's `Content-Type`), `deleteAvatar` | Bearer calls to `/api/v1/account/avatar` |
| `lib/resize-avatar.ts` | `resizeAvatar` | `createImageBitmap` → centre crop → 256×256 canvas on white → JPEG 0.9 |
| `avatar-context.ts` | `AvatarContextValue` (`url`, `upload`, `remove`), `AvatarContext`, `useAvatar` | — |
| `avatar-provider.tsx` | `AvatarProvider` | One copy of the picture shared by the top bar and the profile page. Loaded per user ID, so another account never sees the previous picture. Object URLs are revoked on replacement. A change aborts an in-flight load and retries once after `refresh()` on `401`. |
| `components/avatar-editor.tsx` | `AvatarEditor` | File picker (`image/jpeg,png,webp`; WebP is converted by `resizeAvatar`), "Change Avatar" and "Remove". Messages for `too_many_requests` and unreadable files. |
| `components/profile-security-card.tsx` | `ProfileSecurityCard` | Avatar; read-only username and email (with a verified tick when `email_verified`); "Joined since" (`created_at` in `Asia/Jakarta`) |
| `components/connected-apps-card.tsx` | `ConnectedAppsCard` | Placeholder: Discogs, Bandcamp, YouTube, SoundCloud, all "Not connected" with a non-functional Connect button |
| `components/change-password-dialog.tsx` | `ChangePasswordDialog` | Radix dialog opened from the top bar (below) |
| `pages/account-page.tsx` | `AccountPage` | "User Account": `ProfileSecurityCard` and `ConnectedAppsCard` |

**`ChangePasswordDialog`:**
- When `has_password === false` it sets an initial password (`setPassword` + `markPasswordSet`); otherwise it calls `changePassword`.
- Client checks: 8–72 bytes and a matching confirmation.
- Errors are mapped to messages:
  - `invalid_credentials`, `account_locked`, `reauthentication_required` and `unauthorized`;
  - `password_already_set` unlocks the change form.
- Passwords are cleared on close and after success. Other sessions stay signed in.

### `features/favorites`

Barrel: `FavoritesPage`.

| File | Symbols | Role |
| --- | --- | --- |
| `api.ts` | `FavoriteTrack`, `FavoritePage`, `Recommendation`, `fetchFavoriteIds`, `fetchFavorites(offset)`, `fetchRecommendations`, `setFavorite(trackId, favorite)` (PUT/DELETE) | Bearer calls with `cache: "no-store"` |
| `favorites-context.ts` | `FavoritesContextValue` (`ids: ReadonlySet<string> \| null`, `failed`, `reload`, `toggle`, `run`), `FavoritesContext`, `useFavorites` | — |
| `favorites-provider.tsx` | `FavoritesProvider` | State shared by every favorite button (below) |
| `components/favorite-button.tsx` | `FavoriteButton` | The heart beside the selected track (below) |
| `components/favorite-track-row.tsx` | `FavoriteTrackRow` | Numbered row linking to `/track/:id`, with an optional score and "Because you liked …" note |
| `pages/favorites-page.tsx` | `FavoritesPage` | Tabs **Saved** (default) and **For you** (below) |

**`FavoritesProvider`:**
- Loads `/favorites/ids` once per account and forgets it on sign-out.
- `run` executes an authenticated call and renews an expired token once.
- `toggle` is optimistic and rolls back on failure.
- The list is not reloaded after a token renewal, so it cannot overwrite a change still in flight.

**`FavoriteButton`:**
- Anonymous users are sent to `/login` with `state.from`.
- If the list failed to load, a click retries the load.
- `favorite_limit_reached` shows "Your favorites list is full".
- **Placement:** it is used only on the track page, never on similar-track rows.

**`FavoritesPage`:**
- **Saved:** pages of 20 with "Load more".
- **For you** (`?tab=for-you`): recommendations with `matchConfidence` and the `because` note. Empty states point the user to search.

### `features/search`

Barrel: `SearchPage`, `GenresPage`, `SearchBox`, `genreSearchPath`.

| File | Symbols | Role |
| --- | --- | --- |
| `types/search.types.ts` | `TrackSuggestion` (`id`, `title`, `artistDisplay`), `Genre` (`name`, `group`, `label`, `trackCount`), `SearchResultsPage` | — |
| `lib/genre.ts` | `genreLabel` (`"Electronic---House"` → `"House"`), `genreSearchPath` (`/?genre=…`) | — |
| `api/results.ts` | `RESULTS_PER_PAGE = 20`, `MAX_RESULTS_PAGE = 51`, `fetchResults(q, genre, page)` | `GET /search` |
| `api/suggestions.ts` | `fetchSuggestions(q, genre)` | `GET /search/suggest?limit=8`. With a genre it uses `GET /search`, whose first page serves as the list. |
| `api/genres.ts` | `fetchGenres` | `GET /genres` |
| `hooks/use-debounced-value.ts` | `useDebouncedValue` | — |
| `hooks/use-suggestions.ts` | `useSuggestions` | Active from 2 trimmed characters. Each answer is keyed by `[query, genre]`; `loading` and `settled` are derived from whether the answer matches the current key. Superseded requests are aborted. |
| `hooks/use-search-results.ts` | `useSearchResults` | Keyed by `[query, genre, page]`; enabled when `q` or `genre` is set |
| `components/search-box.tsx` | `SearchBox({initialQuery, genre, onSearch})` | The search combobox (below) |
| `components/suggestion-list.tsx` | `SuggestionList` | Highlights the matched substring and ends with a "See all results for …" row. Uses `mousedown` so a pick fires before the input blurs. Shows loading, "No matches" and error states. |
| `components/search-result-list.tsx` | `SearchResultList` | Ranked `title - artist` rows → `/track/:id` |
| `pages/search-page.tsx` | `SearchPage` | Home and search page (below) |
| `pages/genres-page.tsx` | `GenresPage` | Genres with ≥ 20 tracks, grouped. Groups and genres are sorted by track count. Each genre links to `/?genre=`. |

**`SearchBox`:**
- An ARIA combobox: 200 ms debounce, max 100 characters.
- `⌘K` / `Ctrl+K` focuses it. Arrow keys move through the list, Enter opens the highlighted track or submits, Escape closes.
- A polite live region announces the number of suggestions.

**`SearchPage`:**
- Idle (no `q` and no genre): a centred hero, "Archival Similarity Engine".
- Otherwise the results list.
  - The genre filter appears as a chip that can be removed, next to an "All genres" link.
  - Previous and Next links page through the results.
  - `?page` is clamped to 1–51.
- The `SearchBox` is remounted on navigation, so Back and Forward restore the typed text.

### `features/track`

Barrel: `TrackPage`, `RandomTrackPage`.

| File | Symbols | Role |
| --- | --- | --- |
| `types/track.types.ts` | `ArtistCredit`, `GenreTag`, `ReleaseItem`, `ExternalLink`, `TrackMetadata` (snake_case), `SimilarTrack` (`score`), `SimilarTracksResponse`, `ApiErrorResponse` | — |
| `services/track.service.ts` | `TrackRequestError(message, code, status)`, `getTrack`, `getRandomTrackId`, `getSimilarTracks` | The similar request is `{seed:{trackId}, limit: 100}`. Accepts `matchConfidence` or `match_confidence`. |
| `services/cover-art.service.ts` | `CoverArtRequestError`, `getReleaseCoverArt` | Cover Art Archive lookup (below) |
| `lib/primary-release.ts` | `findPrimaryRelease` (exact trim + lower-case match of `primary_album`), `isValidReleaseMbid` | — |
| `lib/streaming-platforms.ts` | `StreamingPlatform`, `STREAMING_PLATFORM_LABELS`, `StreamingLink`, `matchStreamingPlatform`, `getStreamingLinks` | Matches 9 platforms by hostname (below) |
| `components/streaming-platform-icon.tsx` | `StreamingPlatformIcon` | Inline SVG brand icons |
| `components/track-cover-art.tsx` | `TrackCoverArt({mbid, alt})` | Loading spinner → preloaded and decoded image (`no-referrer`) → "No cover" placeholder |
| `components/track-metadata-card.tsx` | `TrackMetadataCard` | The track card (below) |
| `components/similar-tracks-panel.tsx` | `SimilarTracksPanel` | The similar-tracks list (below) |
| `components/sticky-column.tsx` | `StickyColumn` | Keeps the metadata card on screen while the page scrolls. A card taller than the window scrolls until its bottom is visible (`ResizeObserver`). |
| `pages/track-page.tsx` | `TrackPage`, `TrackLoader` | The track page (below) |
| `pages/random-track-page.tsx` | `RandomTrackPage` | Picks a random ID and **replaces** history with its track page |

**`getReleaseCoverArt`:**
- Fetches `https://coverartarchive.org/release/{mbid}` directly from the browser.
- Keeps a module-level `Map` cache that also stores 404 misses.
- Prefers an approved front image, then `thumbnails["500"]`, then `large`, then `image`. `http` is upgraded to `https`.

**`matchStreamingPlatform`:**
- Platforms: Spotify, Apple Music, YouTube Music (`music.youtube.com` only), SoundCloud, Deezer, Amazon Music (`music.amazon.*`), Tidal, Bandcamp, Qobuz.
- Only the first link per platform is kept; other links are ignored.

**`TrackMetadataCard`:**
- Shows the cover, title, artist and the `FavoriteButton`.
- Fields: Album, Album Artist, Year, Duration.
- Up to 5 genre pills with scores, each linking to `/?genre=`.
- A list of releases: selecting one changes the album, the album artist and the cover.
- Streaming icons open in a new tab with `noopener noreferrer`.

**`SimilarTracksPanel`:**
- Shows up to 100 rows linking to `/track/:id`.
- A `404` (the seed has no embedding) is shown as an empty list, not an error.
- The parent remounts it for every track.

**`TrackPage`:**
- A `SearchBox` at the top, remounted on every navigation. Submitting goes to `/?q=`.
- `:id` is validated against `/^[1-9]\d*$/`.
- Metadata and similar tracks load in parallel.
- The page scrolls to the top when the ID changes.
- A breadcrumb sits above the card, and a "Track not found" panel shows for unknown IDs.

---

## 4. Cross-cutting Rules

- **Paths:** every path comes from `PATHS`. Build track links with `generatePath(PATHS.track, {id})`.
- **IDs:** track IDs are strings everywhere in the SPA, matching the API's `id,string` serialisation. Only `TrackMetadata.id` is a number.
- **Errors:** every authenticated call goes through `ApiError` / `toApiError`, and UI copy is chosen from the stable `error.code`.
- **Token renewal:** authenticated features (avatar, favorites, set password) retry once after `refresh()` on a `401` and never refresh on their own.
- **Request cancellation:** every effect that fetches uses an `AbortController` and ignores results that arrive after it was aborted.
- **Development hostname:** use `http://localhost:5173`, never `127.0.0.1`. Cookies are scoped to the host, and the Google state cookie must reach `localhost:8080`.
