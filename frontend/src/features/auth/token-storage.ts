import type { AuthUser } from "./types/auth.types";

/**
 * Refresh token persistence.
 *
 * The refresh token lives in localStorage so a page reload keeps the session.
 * That is an explicit XSS trade-off: any script that runs on this origin can
 * read it. The access token is deliberately kept in memory only, so it is gone
 * when the tab closes. Revisit before production — an HttpOnly refresh cookie
 * would remove the localStorage exposure but needs server-side changes to
 * /refresh and /logout.
 */
const REFRESH_TOKEN_KEY = "cosine.refresh_token";
const USER_KEY = "cosine.auth_user";

export function readRefreshToken(): string | null {
  try {
    return window.localStorage.getItem(REFRESH_TOKEN_KEY);
  } catch {
    // Storage can throw when disabled (private mode, enterprise policy).
    return null;
  }
}

export function writeRefreshToken(token: string): void {
  try {
    window.localStorage.setItem(REFRESH_TOKEN_KEY, token);
  } catch {
    // Session still works for this tab; it just will not survive a reload.
  }
}

export function clearRefreshToken(): void {
  try {
    window.localStorage.removeItem(REFRESH_TOKEN_KEY);
  } catch {
    // Nothing to do: the in-memory state is cleared by the caller anyway.
  }
}

/**
 * A cached copy of the user, so a reloaded page can render the account before
 * /refresh returns (which does not include a user object). It is a display
 * snapshot, not a credential: never use it for authorization decisions.
 */
export function readStoredUser(): AuthUser | null {
  try {
    const raw = window.localStorage.getItem(USER_KEY);
    if (!raw) return null;
    return JSON.parse(raw) as AuthUser;
  } catch {
    return null;
  }
}

export function writeStoredUser(user: AuthUser): void {
  try {
    window.localStorage.setItem(USER_KEY, JSON.stringify(user));
  } catch {
    // Same trade-off as the refresh token.
  }
}

export function clearStoredUser(): void {
  try {
    window.localStorage.removeItem(USER_KEY);
  } catch {
    // Ignore.
  }
}
