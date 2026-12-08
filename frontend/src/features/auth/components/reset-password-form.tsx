import { LinkIcon } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError, resetPassword } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";
import { PasswordField } from "@/features/auth/components/password-field";

/**
 * Step 2 of "forgot password", opened from the emailed link:
 *   /reset-password?token=<single-use token>
 *
 * The token is a credential, so it is read once into state and then removed from
 * the address bar, which keeps it out of history entries, screenshots and any
 * Referer header.
 */
export function ResetPasswordForm() {
  const [searchParams] = useSearchParams();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const { signOut } = useAuth();

  // The initializer runs for the first render only, so the token survives the
  // URL clean-up below (and StrictMode's double render).
  const [token] = useState(() => searchParams.get("token")?.trim() || null);

  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [linkInvalid, setLinkInvalid] = useState(token === null);
  const [submitting, setSubmitting] = useState(false);

  // Strip the token from the URL. Replacing is idempotent, so running twice in
  // development is harmless.
  useEffect(() => {
    if (searchParams.has("token")) {
      navigate(pathname, { replace: true });
    }
  }, [navigate, pathname, searchParams]);

  // Belt and braces: the token is gone from the URL before any request leaves the
  // page, but stop the browser from sending a Referer from this page regardless.
  useEffect(() => {
    const meta = document.createElement("meta");
    meta.name = "referrer";
    meta.content = "no-referrer";
    document.head.appendChild(meta);
    return () => {
      meta.remove();
    };
  }, []);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    if (!token) {
      setLinkInvalid(true);
      return;
    }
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
      await resetPassword(token, newPassword);
      // The server ended every session; drop the local one too.
      void signOut();
      // Whitelisted flag: the login page shows a fixed notice, nothing from here.
      navigate(`${PATHS.login}?reset=success`, { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === "invalid_reset_token") {
        // The link is spent for good, so the form is no use any more.
        setNewPassword("");
        setConfirmPassword("");
        setLinkInvalid(true);
      } else if (err instanceof ApiError && err.code === "invalid_input") {
        // Keep what was typed so the user can fix it; the link is still valid.
        setError(err.message || "That password is not valid.");
      } else if (err instanceof ApiError && err.code === "too_many_requests") {
        setError("Too many attempts. Please wait a while and try again.");
      } else {
        setError("Could not reset the password. Please try again.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  if (linkInvalid) {
    return (
      <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
        <div className="flex flex-col items-center gap-3 text-center">
          <LinkIcon aria-hidden="true" className="size-10 text-muted-foreground" />
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">
            This link can&apos;t be used
          </h1>
          <p role="alert" className="text-sm text-muted-foreground">
            The reset link is invalid, has expired, or was already used. Request a new one to
            continue.
          </p>
        </div>

        <div className="mt-6 flex flex-col gap-2">
          <Button asChild className="w-full">
            <Link to={PATHS.forgotPassword}>Request a new link</Link>
          </Button>
          <Button asChild variant="outline" className="w-full">
            <Link to={PATHS.login}>Back to log in</Link>
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
      <div className="mb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">
          Choose a new password
        </h1>
        <p className="mt-1 text-sm text-muted-foreground">
          You will be signed out of every device and asked to log in with the new password.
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

      <form className="space-y-4" onSubmit={handleSubmit}>
        <PasswordField
          id="reset-password-new"
          label="New password"
          autoComplete="new-password"
          value={newPassword}
          onChange={setNewPassword}
          disabled={submitting}
        />
        <PasswordField
          id="reset-password-confirm"
          label="Confirm new password"
          autoComplete="new-password"
          value={confirmPassword}
          onChange={setConfirmPassword}
          disabled={submitting}
        />

        <p className="text-xs text-muted-foreground">Between 8 and 72 bytes.</p>

        <Button type="submit" className="w-full" disabled={submitting}>
          {submitting ? "Saving…" : "Reset password"}
        </Button>
      </form>
    </div>
  );
}
