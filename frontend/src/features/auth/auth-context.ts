import { createContext, useContext } from "react";

import type { AuthUser, LoginResult } from "./types/auth.types";

export type AuthStatus = "loading" | "authenticated" | "anonymous";

export type AuthState = {
  accessToken: string | null;
  user: AuthUser | null;
  status: AuthStatus;
};

export type AuthContextValue = AuthState & {
  /** Adopt a session minted by /login or /google/exchange. */
  signIn: (result: LoginResult) => void;
  /** Revoke the server session, then clear local state. Never throws. */
  signOut: () => Promise<void>;
  /** Rotate the refresh token. Returns the new access token, or null when the session is gone. */
  refresh: () => Promise<string | null>;
  /** Record that the signed-in account now has a password. */
  markPasswordSet: () => void;
};

export const ANONYMOUS: AuthState = { accessToken: null, user: null, status: "anonymous" };

/**
 * Context lives apart from the provider so the provider file exports only a
 * component: React Fast Refresh stops working when one module exports both.
 */
export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error("useAuth must be used inside <AuthProvider>");
  }
  return context;
}
