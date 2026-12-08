/** Wire shapes returned by the auth API. Keep in sync with contracts/openapi.yaml. */

export type AuthUser = {
  id: number;
  username: string;
  email: string;
  role: "user" | "admin";
  is_active: boolean;
  email_verified: boolean;
  created_at: string;
  /** False for a Google account without a password. Absent in older stored snapshots. */
  has_password?: boolean;
};

/** The payload of POST /api/v1/auth/login and /api/v1/auth/google/exchange. */
export type LoginResult = {
  token: string;
  expires_at: string;
  refresh_token: string;
  refresh_token_expires_at: string;
  user: AuthUser;
};

/** The body of POST /api/v1/auth/register. Role is never sent: the server forces "user". */
export type RegisterInput = {
  username: string;
  email: string;
  password: string;
};

/** The payload of POST /api/v1/auth/refresh: no user object is returned. */
export type RefreshResult = {
  token: string;
  expires_at: string;
  refresh_token: string;
  refresh_token_expires_at: string;
};

/** Error codes the login page is allowed to render. */
export type GoogleErrorCode =
  | "google_cancelled"
  | "invalid_state"
  | "email_not_verified"
  | "account_conflict"
  | "account_unverified"
  | "account_disabled"
  | "invalid_code"
  | "google_failed";
