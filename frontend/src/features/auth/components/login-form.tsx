import { ArrowRight, Eye, EyeOff } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError, login } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";
import { GoogleButton } from "@/features/auth/components/google-button";
import { ResendVerificationButton } from "@/features/auth/components/resend-verification-button";
import type { GoogleErrorCode } from "@/features/auth/types/auth.types";

const ERROR_MESSAGES: Record<GoogleErrorCode, string> = {
  google_cancelled: "Google sign-in was cancelled.",
  invalid_state: "That sign-in attempt expired. Please try again.",
  email_not_verified: "Google has not verified this email address.",
  account_conflict: "An account with this email already exists. Log in with your password.",
  account_unverified:
    "An account with this email is not verified yet. Log in with your password to verify it.",
  account_disabled: "This account has been disabled.",
  invalid_code: "That sign-in link has expired. Please try again.",
  google_failed: "Google sign-in failed. Please try again.",
};

function googleErrorMessage(raw: string | null): string | null {
  if (!raw) return null;
  // Whitelist lookup only: an unknown value never reaches the page, so the query
  // string cannot be used to inject text.
  return Object.prototype.hasOwnProperty.call(ERROR_MESSAGES, raw)
    ? ERROR_MESSAGES[raw as GoogleErrorCode]
    : ERROR_MESSAGES.google_failed;
}

export function LoginForm() {
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [remember, setRemember] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  // The identifier that was refused for being unverified, kept so editing the
  // field afterwards does not change who a resend is for.
  const [unverified, setUnverified] = useState<string | null>(null);
  const [searchParams] = useSearchParams();
  const { signIn } = useAuth();
  const navigate = useNavigate();

  const googleError = googleErrorMessage(searchParams.get("error"));
  const displayError = error ?? googleError;
  // Fixed flag set by the reset page. Only the exact value "success" has an
  // effect; the notice text is constant, nothing from the query is echoed.
  const passwordWasReset = searchParams.get("reset") === "success";
  const emailWasVerified = searchParams.get("verified") === "success";
  const notice = passwordWasReset
    ? "Your password has been changed. Log in with the new password."
    : emailWasVerified
      ? "Your email is verified. You can log in now."
      : null;

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setUnverified(null);
    setSubmitting(true);

    try {
      const result = await login({ identifier, password });
      signIn(result);
      navigate(PATHS.home);
    } catch (err) {
      if (err instanceof ApiError && err.code === "account_locked") {
        setError("Too many failed attempts. This account is temporarily locked — try again later.");
      } else if (err instanceof ApiError && err.code === "email_unverified") {
        setError("Verify your email before logging in. Check your inbox for the link.");
        setUnverified(identifier);
      } else if (err instanceof ApiError && err.code === "invalid_credentials") {
        setError("Invalid username/email or password.");
      } else {
        setError("Sign-in failed. Please try again.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
      <div className="mb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">Log In</h1>
      </div>

      {notice && !displayError ? (
        <p
          role="status"
          className="mb-4 rounded-md border border-primary/30 bg-primary/5 px-3 py-2 text-sm text-foreground"
        >
          {notice}
        </p>
      ) : null}

      {displayError ? (
        <p
          role="alert"
          className="mb-4 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
        >
          {displayError}
        </p>
      ) : null}

      {unverified ? (
        <div className="mb-4">
          <ResendVerificationButton identifier={unverified} />
        </div>
      ) : null}

      <GoogleButton />

      <div className="my-5 flex items-center gap-3 text-xs uppercase tracking-wide text-muted-foreground">
        <span className="h-px flex-1 bg-border" />
        or
        <span className="h-px flex-1 bg-border" />
      </div>

      <form className="space-y-4" onSubmit={handleSubmit}>
        <div className="space-y-1.5">
          <label className="block text-sm font-medium text-foreground" htmlFor="identifier">
            Username or email
          </label>
          <input
            id="identifier"
            name="username"
            type="text"
            autoComplete="username"
            required
            value={identifier}
            onChange={(event) => setIdentifier(event.target.value)}
            placeholder="alice or alice@example.com"
            className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
        </div>

        <div className="space-y-1.5">
          <div className="flex items-center justify-between">
            <label className="block text-sm font-medium text-foreground" htmlFor="password">
              Password
            </label>
            <Link
              className="max-sm:-my-2 max-sm:inline-block max-sm:py-2 text-sm font-medium text-primary hover:underline"
              to={PATHS.forgotPassword}
            >
              Forgot password?
            </Link>
          </div>
          <div className="relative flex items-center">
            <input
              id="password"
              name="password"
              type={showPassword ? "text" : "password"}
              autoComplete="current-password"
              required
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              placeholder="••••••••••••"
              className="h-10 w-full rounded-md border border-input bg-background pl-3 pr-10 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={showPassword ? "Hide password" : "Show password"}
              className="absolute right-1.5 text-muted-foreground"
              onClick={() => setShowPassword((visible) => !visible)}
            >
              {showPassword ? (
                <EyeOff aria-hidden="true" className="size-4" />
              ) : (
                <Eye aria-hidden="true" className="size-4" />
              )}
            </Button>
          </div>
        </div>

        <div className="flex items-center pt-1">
          <label
            className="flex cursor-pointer select-none items-center gap-2 max-sm:py-2"
            htmlFor="remember"
          >
            <input
              id="remember"
              name="remember"
              type="checkbox"
              checked={remember}
              onChange={(event) => setRemember(event.target.checked)}
              className="size-3.5 cursor-pointer accent-primary"
            />
            <span className="text-sm text-muted-foreground">Remember me</span>
          </label>
        </div>

        <div className="pt-2">
          <Button type="submit" className="w-full gap-2" disabled={submitting}>
            {submitting ? "Signing in…" : "Log In"}
            <ArrowRight aria-hidden="true" className="size-4" />
          </Button>
        </div>
      </form>

      <div className="mt-6 border-t border-border pt-5 text-center">
        <p className="text-sm text-muted-foreground">
          Don&apos;t have an account?
          <Link className="max-sm:-my-2 max-sm:inline-block max-sm:py-2 ml-1 font-medium text-primary hover:underline" to={PATHS.signup}>
            Sign up
          </Link>
        </p>
      </div>
    </div>
  );
}
