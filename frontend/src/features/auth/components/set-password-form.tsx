import { useState, type FormEvent } from "react";
import { Navigate, useNavigate } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError, setPassword } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";
import { PasswordField } from "@/features/auth/components/password-field";

/** Maps the API's stable error codes onto user-facing copy. */
function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case "invalid_input":
        return error.message || "That password is not valid.";
      case "unauthorized":
        return "Your session expired. Please sign out and sign in again.";
      default:
        break;
    }
  }

  return "Something went wrong. Please try again.";
}

/**
 * Mandatory first password of a Google account. No email is involved: the API
 * accepts it only shortly after sign-in, and later the user signs in with Google
 * again.
 */
export function SetPasswordForm() {
  const { status, accessToken, user, refresh, markPasswordSet, signOut } = useAuth();
  const navigate = useNavigate();

  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [signInTooOld, setSignInTooOld] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  if (status === "loading") {
    return (
      <p role="status" aria-live="polite" className="sr-only">
        Restoring session…
      </p>
    );
  }
  if (status === "anonymous" || !user) {
    return <Navigate to={PATHS.login} replace />;
  }
  // Also where a successful submit ends up.
  if (user.has_password !== false) {
    return <Navigate to={PATHS.home} replace />;
  }

  const email = user.email;

  /** Saves the password, renewing an expired access token once. */
  async function save(password: string) {
    if (!accessToken) throw new ApiError(401, "unauthorized", "authentication required");

    try {
      await setPassword(accessToken, password);
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 401)) throw err;
      const renewed = await refresh();
      if (!renewed) throw err;
      await setPassword(renewed, password);
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    if (newPassword.length < 8) {
      setError("Password must be at least 8 characters.");
      return;
    }
    // bcrypt only considers the first 72 bytes, so the API rejects longer input.
    if (new TextEncoder().encode(newPassword).length > 72) {
      setError("Password must be at most 72 bytes.");
      return;
    }
    if (newPassword !== confirmPassword) {
      setError("The passwords do not match.");
      return;
    }

    setSubmitting(true);
    try {
      await save(newPassword);
      markPasswordSet();
    } catch (err) {
      if (err instanceof ApiError && err.code === "password_already_set") {
        markPasswordSet();
      } else if (err instanceof ApiError && err.code === "reauthentication_required") {
        setSignInTooOld(true);
      } else {
        setError(errorMessage(err));
      }
    } finally {
      setSubmitting(false);
    }
  }

  function handleSignOut() {
    void signOut();
    navigate(PATHS.home, { replace: true });
  }

  return (
    <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
      <div className="mb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">Set your password</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Choose a password for <span className="font-medium text-foreground">{email}</span> to
          finish setting up your account.
        </p>
      </div>

      {error ? (
        <p
          role="alert"
          className="mb-4 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
        >
          {error}
        </p>
      ) : null}

      {signInTooOld ? (
        <div className="space-y-4">
          <p role="alert" className="text-sm text-muted-foreground">
            For security, a password can be set only within 10 minutes of signing in. Sign in with
            Google again to continue.
          </p>
          {/* A full navigation: the API answers with a redirect to Google. */}
          <Button asChild className="w-full">
            <a href="/api/v1/auth/google/login">Sign in with Google again</a>
          </Button>
        </div>
      ) : (
        <form className="space-y-4" onSubmit={handleSubmit}>
          <PasswordField
            id="set-password-new"
            label="New password"
            autoComplete="new-password"
            value={newPassword}
            onChange={setNewPassword}
            disabled={submitting}
          />
          <PasswordField
            id="set-password-confirm"
            label="Confirm new password"
            autoComplete="new-password"
            value={confirmPassword}
            onChange={setConfirmPassword}
            disabled={submitting}
          />

          <p className="text-xs text-muted-foreground">Between 8 and 72 bytes.</p>

          <Button type="submit" className="w-full" disabled={submitting}>
            {submitting ? "Please wait…" : "Set password"}
          </Button>
        </form>
      )}

      <div className="mt-6 flex flex-col gap-2 border-t border-border pt-5">
        <Button type="button" variant="ghost" className="w-full" onClick={handleSignOut}>
          Sign out
        </Button>
      </div>
    </div>
  );
}
