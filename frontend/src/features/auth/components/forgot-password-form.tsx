import { ArrowLeft, MailCheck } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Link } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError, requestPasswordReset } from "@/features/auth/api";

/** Maps the API's stable error codes onto user-facing copy. */
function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case "invalid_input":
        return "Enter a valid email address.";
      case "too_many_requests":
        return "Too many requests. Please wait a while and try again.";
      default:
        break;
    }
  }

  return "Could not send the reset link. Please try again.";
}

/**
 * Step 1 of "forgot password": the user types the email to send the link to.
 *
 * The API answers the same way whether or not the address has an account, and
 * so does this form: the confirmation never says whether an email was sent.
 */
export function ForgotPasswordForm() {
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [sentTo, setSentTo] = useState<string | null>(null);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    const trimmed = email.trim();
    if (!trimmed) {
      setError("Enter the email address of your account.");
      return;
    }

    setSubmitting(true);
    try {
      await requestPasswordReset(trimmed);
      setSentTo(trimmed);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSubmitting(false);
    }
  }

  if (sentTo) {
    return (
      <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
        <div className="flex flex-col items-center gap-3 text-center">
          <MailCheck aria-hidden="true" className="size-10 text-primary" />
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">Check your email</h1>
          <p role="status" className="text-sm text-muted-foreground">
            If <span className="font-medium text-foreground">{sentTo}</span> belongs to an account,
            we have sent a link to reset the password. It works once and expires soon.
          </p>
          <p className="text-xs text-muted-foreground">
            Nothing arrived? Check your spam folder, or try again with another address.
          </p>
        </div>

        <div className="mt-6 flex flex-col gap-2">
          <Button type="button" variant="outline" className="w-full" onClick={() => setSentTo(null)}>
            Use a different email
          </Button>
          <Button asChild className="w-full">
            <Link to={PATHS.login}>Back to log in</Link>
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-7 shadow-sm">
      <div className="mb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">Forgot password</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Enter the email of your account and we will send you a link to choose a new password.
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

      <form className="space-y-4" onSubmit={handleSubmit} noValidate>
        <div className="space-y-1.5">
          <label className="block text-sm font-medium text-foreground" htmlFor="forgot-email">
            Email
          </label>
          <input
            id="forgot-email"
            name="email"
            type="email"
            autoComplete="email"
            autoFocus
            required
            disabled={submitting}
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            placeholder="alice@example.com"
            className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60"
          />
        </div>

        <Button type="submit" className="w-full" disabled={submitting}>
          {submitting ? "Sending…" : "Send reset link"}
        </Button>
      </form>

      <div className="mt-6 border-t border-border pt-5 text-center">
        <Link
          className="inline-flex items-center gap-1 text-sm max-sm:-my-2 max-sm:py-2 font-medium text-primary hover:underline"
          to={PATHS.login}
        >
          <ArrowLeft aria-hidden="true" className="size-4" />
          Back to log in
        </Link>
      </div>
    </div>
  );
}
