import { LinkIcon } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError, verifyEmail } from "@/features/auth/api";
import { PasswordField } from "@/features/auth/components/password-field";

/**
 * Opened from the emailed link: /verify-email?token=<single-use token>
 *
 * The password is asked for again so that opening a link someone else caused to
 * be sent cannot activate their account. Like the reset page, the token is read
 * once and then removed from the address bar.
 */
export function VerifyEmailForm() {
  const [searchParams] = useSearchParams();
  const { pathname } = useLocation();
  const navigate = useNavigate();

  const [token] = useState(() => searchParams.get("token")?.trim() || null);

  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [linkInvalid, setLinkInvalid] = useState(token === null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (searchParams.has("token")) {
      navigate(pathname, { replace: true });
    }
  }, [navigate, pathname, searchParams]);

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

    setSubmitting(true);
    try {
      await verifyEmail(token, password);
      navigate(`${PATHS.login}?verified=success`, { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === "invalid_verification_token") {
        setPassword("");
        setLinkInvalid(true);
      } else if (err instanceof ApiError && err.code === "invalid_credentials") {
        setError("Wrong password. Use the one you chose when signing up.");
      } else if (err instanceof ApiError && err.code === "too_many_requests") {
        setError("Too many attempts. Please wait a while and try again.");
      } else {
        setError("Could not verify the email. Please try again.");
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
            The verification link is invalid, has expired, or was already used. Log in to request a
            new one.
          </p>
        </div>

        <Button asChild className="mt-6 w-full">
          <Link to={PATHS.login}>Go to log in</Link>
        </Button>
      </div>
    );
  }

  return (
    <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
      <div className="mb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">Verify your email</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Enter your password to finish creating the account.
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
          id="verify-email-password"
          label="Password"
          autoComplete="current-password"
          value={password}
          onChange={setPassword}
          disabled={submitting}
        />

        <Button type="submit" className="w-full" disabled={submitting}>
          {submitting ? "Verifying…" : "Verify email"}
        </Button>
      </form>

      <p className="mt-4 text-center text-sm text-muted-foreground">
        Don&apos;t remember it?
        <Link className="ml-1 font-medium text-primary hover:underline" to={PATHS.forgotPassword}>
          Reset your password
        </Link>
      </p>
    </div>
  );
}
