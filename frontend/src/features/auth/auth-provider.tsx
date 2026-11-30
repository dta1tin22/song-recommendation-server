import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";

import { logoutSession, refreshSession } from "./api";
import { ANONYMOUS, AuthContext, type AuthContextValue, type AuthState } from "./auth-context";
import {
  clearRefreshToken,
  clearStoredUser,
  readRefreshToken,
  readStoredUser,
  writeRefreshToken,
  writeStoredUser,
} from "./token-storage";
import type { LoginResult, RefreshResult } from "./types/auth.types";

/**
 * One in-flight refresh for the whole app.
 *
 * Refresh tokens are single-use: two concurrent calls would race, and the loser
 * would be logged out. React StrictMode's double effect makes this a certainty
 * in development, so the lock lives at module level rather than in a ref (a ref
 * is reset when the provider remounts).
 */
let refreshPromise: Promise<RefreshResult | null> | null = null;

function refreshOnce(): Promise<RefreshResult | null> {
  if (refreshPromise) {
    return refreshPromise;
  }

  const token = readRefreshToken();
  if (!token) {
    return Promise.resolve(null);
  }

  refreshPromise = refreshSession(token)
    .then((result) => {
      // The presented token is dead; store its replacement immediately.
      writeRefreshToken(result.refresh_token);
      return result;
    })
    .catch(() => {
      clearRefreshToken();
      return null;
    })
    .finally(() => {
      refreshPromise = null;
    });

  return refreshPromise;
}

/**
 * Restoring a session needs a network round-trip, so the first render is
 * "loading" whenever a refresh token exists. With no token there is nothing to
 * restore and the app can render as anonymous immediately.
 */
function initialState(): AuthState {
  if (!readRefreshToken()) {
    return ANONYMOUS;
  }

  return { accessToken: null, user: readStoredUser(), status: "loading" };
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>(initialState);

  useEffect(() => {
    if (!readRefreshToken()) {
      return;
    }

    let cancelled = false;

    void refreshOnce().then((result) => {
      if (cancelled) return;

      if (!result) {
        clearStoredUser();
        setState(ANONYMOUS);
        return;
      }

      // /refresh does not return a user, so reuse the snapshot saved at login.
      setState({ accessToken: result.token, user: readStoredUser(), status: "authenticated" });
    });

    return () => {
      cancelled = true;
    };
  }, []);

  const signIn = useCallback((result: LoginResult) => {
    writeRefreshToken(result.refresh_token);
    writeStoredUser(result.user);
    setState({ accessToken: result.token, user: result.user, status: "authenticated" });
  }, []);

  const signOut = useCallback(async () => {
    const token = readRefreshToken();

    clearRefreshToken();
    clearStoredUser();
    setState(ANONYMOUS);

    if (token) {
      // Best effort: the local session is already gone either way.
      try {
        await logoutSession(token);
      } catch {
        // Ignore network failures; the refresh token expires on its own.
      }
    }
  }, []);

  const refresh = useCallback(async () => {
    const result = await refreshOnce();

    if (!result) {
      clearStoredUser();
      setState(ANONYMOUS);
      return false;
    }

    setState({ accessToken: result.token, user: readStoredUser(), status: "authenticated" });
    return true;
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({ ...state, signIn, signOut, refresh }),
    [state, signIn, signOut, refresh],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
