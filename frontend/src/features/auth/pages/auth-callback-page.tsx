import { useEffect, useRef } from "react";
import { useNavigate, useSearchParams } from "react-router";

import { PATHS } from "@/app/routes/paths";

import { ApiError, exchangeGoogleCode } from "../api";
import { useAuth } from "../auth-context";
/**
 * Lands here from the API's Google callback:
 *   /auth/callback?code=<60s single-use code>
 *
 * The code is exchanged for the same token pair /login returns, then the entry
 * is replaced so the code does not stay in history or in a shared URL.
 */
export function AuthCallbackPage() {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const { signIn } = useAuth();

  // StrictMode runs effects twice in development. The code is single-use, so a
  // second exchange would fail and bounce the user back to the login page.
  // The ref guard is intentionally not reset: the component only exists to
  // perform this one exchange.
  const started = useRef(false);

  useEffect(() => {
    if (started.current) {
      return;
    }
    started.current = true;

    const code = searchParams.get("code");
    if (!code) {
      navigate(`${PATHS.login}?error=google_failed`, { replace: true });
      return;
    }

    void exchangeGoogleCode(code)
      .then((result) => {
        signIn(result);
        navigate(PATHS.home, { replace: true });
      })
      .catch((error: unknown) => {
        // The API uses `invalid_code` for unknown/expired/replayed codes; the
        // login page only knows the redirect-flow vocabulary.
        const code = error instanceof ApiError ? error.code : "google_failed";
        navigate(`${PATHS.login}?error=${mapExchangeError(code)}`, { replace: true });
      });
  }, [navigate, searchParams, signIn]);

  return (
    <div className="flex min-h-[calc(100vh-8rem)] items-center justify-center px-4 py-12">
      <p className="text-sm text-muted-foreground" role="status" aria-live="polite">
        Signing you in…
      </p>
    </div>
  );
}

/** Narrows an exchange failure to a code the login page can render. */
function mapExchangeError(code: string): "invalid_code" | "account_disabled" | "google_failed" {
  switch (code) {
    case "invalid_code":
    case "account_disabled":
      return code;
    default:
      return "google_failed";
  }
}
