import type { LoginResult, RefreshResult, RegisterInput } from "./types/auth.types";

/**
 * Same-origin base path. Vite proxies `/api` to the backend in development and
 * Docker overrides the target; in production the API is served behind the same
 * origin, so no absolute URL is ever needed here.
 */
const API_BASE = "/api/v1";

/** An error carrying the API's stable `error.code`. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

type ErrorEnvelope = {
  error?: { code?: string; message?: string };
};

export async function toApiError(response: Response): Promise<ApiError> {
  let code = "internal_error";
  let message = "request failed";

  try {
    const body = (await response.json()) as ErrorEnvelope;
    code = body.error?.code ?? code;
    message = body.error?.message ?? message;
  } catch {
    // A non-JSON body (proxy error page) keeps the fallbacks above.
  }

  return new ApiError(response.status, code, message);
}

async function postJSON<T>(path: string, body: unknown): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    // Tokens travel in the body, never in a cookie. `no-store` mirrors the
    // backend's cache headers so the browser cannot cache a login response.
    cache: "no-store",
  });

  if (!response.ok) {
    throw await toApiError(response);
  }

  return (await response.json()) as T;
}

/**
 * Bearer-authenticated POST. Kept separate from `postJSON` because some
 * authenticated endpoints answer 204 and have no JSON body to parse.
 */
async function postWithAuth(
  path: string,
  body: unknown,
  accessToken: string,
): Promise<Response> {
  const response = await fetch(`${API_BASE}${path}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
    },
    body: JSON.stringify(body),
    cache: "no-store",
  });

  if (!response.ok) {
    throw await toApiError(response);
  }

  return response;
}

/**
 * Unauthenticated POST for endpoints whose body the caller does not need (the
 * reset endpoints answer 202 with a fixed message or 204 with nothing).
 */
async function postIgnoringBody(path: string, body: unknown): Promise<void> {
  const response = await fetch(`${API_BASE}${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    cache: "no-store",
  });

  if (!response.ok) {
    throw await toApiError(response);
  }
}

/** The API accepts either form in the `username` wire field. */
export type LoginInput = {
  /** A username or an email address. */
  identifier: string;
  password: string;
};

/** Password sign-in. Returns the same payload as the Google exchange. */
export function login(input: LoginInput): Promise<LoginResult> {
  return postJSON<LoginResult>("/auth/login", {
    username: input.identifier,
    password: input.password,
  });
}

/**
 * Creates an account. It cannot log in until the emailed link is used, so there
 * is no session to start here.
 */
export function register(input: RegisterInput): Promise<void> {
  return postIgnoringBody("/auth/register", {
    username: input.username,
    email: input.email,
    password: input.password,
  });
}

/** Trades the one-time code from /auth/callback for a session. */
export function exchangeGoogleCode(code: string): Promise<LoginResult> {
  return postJSON<LoginResult>("/auth/google/exchange", { code });
}

/** Rotates the refresh token. The presented token dies on success. */
export function refreshSession(refreshToken: string): Promise<RefreshResult> {
  return postJSON<RefreshResult>("/auth/refresh", { refresh_token: refreshToken });
}

/** Revokes the session. The backend answers 204 and ignores unknown tokens. */
export async function logoutSession(refreshToken: string): Promise<void> {
  await fetch(`${API_BASE}/auth/logout`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: refreshToken }),
    cache: "no-store",
  });
}

/**
 * Asks the API to email a reset link. A well-formed request always succeeds,
 * whether or not the address has an account, so callers must show the same
 * message either way.
 */
export function requestPasswordReset(email: string): Promise<void> {
  return postIgnoringBody("/auth/password/forgot", { email });
}

/**
 * Spends the emailed token and sets a new password. Does not sign the user in,
 * and the server ends every existing session of the account.
 */
export function resetPassword(token: string, newPassword: string): Promise<void> {
  return postIgnoringBody("/auth/password/reset", { token, new_password: newPassword });
}

/** Confirms the address behind an emailed token; the password proves ownership. */
export function verifyEmail(token: string, password: string): Promise<void> {
  return postIgnoringBody("/auth/email/verify", { token, password });
}

/** Asks for a new verification link. Takes a username or an email. */
export function resendVerification(identifier: string): Promise<void> {
  return postIgnoringBody("/auth/email/resend", { username: identifier });
}

export type ChangePasswordInput = {
  currentPassword: string;
  newPassword: string;
};

/**
 * Replaces the signed-in user's password.
 *
 * Answers 204 and deliberately does not rotate or revoke tokens: the current
 * session and every other device stay signed in until their own tokens expire.
 */
export async function changePassword(
  accessToken: string,
  input: ChangePasswordInput,
): Promise<void> {
  await postWithAuth(
    "/auth/password",
    {
      current_password: input.currentPassword,
      new_password: input.newPassword,
    },
    accessToken,
  );
}

/**
 * Sets the first password of a Google account. The server accepts this only
 * shortly after sign-in (`reauthentication_required` otherwise).
 */
export async function setPassword(accessToken: string, newPassword: string): Promise<void> {
  await postWithAuth("/auth/password/set", { new_password: newPassword }, accessToken);
}
