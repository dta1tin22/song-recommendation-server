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

/**
 * Bumped by signIn and signOut. A refresh or restore that started before the
 * bump must not put the session back into "authenticated" when it resolves.
 *
 * Monotonic on purpose: resetting would let a stale refresh match a later epoch
 * and sign the user back in. It only restarts when this module is re-evaluated
 * (reload/HMR), which also discards every pending promise.
 */
let sessionGeneration = 0;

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

    const generation = sessionGeneration;
    let cancelled = false;

    void refreshOnce().then((result) => {
      if (cancelled || generation !== sessionGeneration) return;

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
    // Invalidate any refresh that was started before this newer sign-in.
    sessionGeneration++;
    writeRefreshToken(result.refresh_token);
    writeStoredUser(result.user);
    setState({ accessToken: result.token, user: result.user, status: "authenticated" });
  }, []);

  const signOut = useCallback(async () => {
    // A refresh that is already in flight must not restore the session after we
    // clear it below.
    sessionGeneration++;

    const inFlight = refreshPromise;
    const currentToken = readRefreshToken();

    // Clear locally first: the header switches to "Log In" immediately, and
    // sign-out still works when the network is unavailable.
    clearRefreshToken();
    clearStoredUser();
    setState(ANONYMOUS);

    try {
      if (inFlight) {
        // The token we just held is being spent by the rotation. Wait for the
        // replacement and revoke that one instead.
        const rotated = await inFlight; // null when the refresh failed
        if (!rotated) return;

        // refreshOnce wrote the new token back after our clear; drop it unless
        // a newer sign-in has already replaced it.
        if (readRefreshToken() === rotated.refresh_token) {
          clearRefreshToken();
        }
        await logoutSession(rotated.refresh_token);
      } else if (currentToken) {
        // Best effort: the local session is already gone either way.
        await logoutSession(currentToken);
      }
    } catch {
      // Ignore network failures; the refresh token expires on its own.
    }
  }, []);

  const refresh = useCallback(async () => {
    const generation = sessionGeneration;
    const result = await refreshOnce();

    // The user signed out (or in) while the rotation was in flight.
    if (generation !== sessionGeneration) return null;

    if (!result) {
      clearStoredUser();
      setState(ANONYMOUS);
      return null;
    }

    setState({ accessToken: result.token, user: readStoredUser(), status: "authenticated" });
    return result.token;
  }, []);

  const markPasswordSet = useCallback(() => {
    setState((current) => {
      if (!current.user) return current;

      const user = { ...current.user, has_password: true };
      writeStoredUser(user);
      return { ...current, user };
    });
    // The current access token still says "password required"; replace it.
    void refresh();
  }, [refresh]);

  const value = useMemo<AuthContextValue>(
    () => ({ ...state, signIn, signOut, refresh, markPasswordSet }),
    [state, signIn, signOut, refresh, markPasswordSet],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
