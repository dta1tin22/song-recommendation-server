import { ArrowRight, Eye, EyeOff, MailCheck } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Link } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError, register } from "@/features/auth/api";
import { ResendVerificationButton } from "@/features/auth/components/resend-verification-button";

/** Maps a failed registration to text the user can act on. */
function registerErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "username_taken") return "This username is already taken.";
    if (err.code === "email_taken") return "This email is already registered.";
    if (err.code === "invalid_input") return err.message;
  }
  return "Could not create the account. Please try again.";
}

export function SignupForm() {
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  // Set once the account exists; the form is replaced by the "check your email" panel.
  const [sentTo, setSentTo] = useState<string | null>(null);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);

    try {
      await register({ username, email, password });
      setPassword("");
      setSentTo(email.trim());
    } catch (err) {
      setError(registerErrorMessage(err));
    } finally {
      setSubmitting(false);
    }
  }

  if (sentTo) {
    return (
      <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-6 shadow-sm sm:p-8">
        <div className="flex flex-col items-center gap-3 text-center">
          <MailCheck aria-hidden="true" className="size-10 text-primary" />
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">
            Check your email
          </h1>
          <p role="status" className="text-sm text-muted-foreground">
            We sent a verification link to <span className="break-all">{sentTo}</span>. Open it to
            finish creating your account. It expires in 24 hours.
          </p>
        </div>

        <div className="mt-6 flex flex-col gap-2">
          <ResendVerificationButton identifier={sentTo} />
          <Button asChild className="w-full">
            <Link to={PATHS.login}>Go to log in</Link>
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="w-full max-w-[420px] rounded-lg border border-border bg-background p-6 shadow-sm sm:p-8">
      <div className="mb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">
          Create Account
        </h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Start indexing, similarity digging, and catalog research.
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

      <form className="flex flex-col gap-4" onSubmit={handleSubmit}>
        <div className="flex flex-col gap-1.5">
          <label className="text-sm font-medium text-foreground" htmlFor="signup-username">
            Username
          </label>
          <input
            id="signup-username"
            name="username"
            type="text"
            autoComplete="username"
            required
            minLength={3}
            maxLength={100}
            value={username}
            onChange={(event) => setUsername(event.target.value)}
            placeholder="alex_thorne"
            className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
          <p className="text-xs text-muted-foreground">
            3–100 characters: letters, digits, underscore (_), hyphen (-) and dot (.).
          </p>
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="text-sm font-medium text-foreground" htmlFor="signup-email">
            Email
          </label>
          <input
            id="signup-email"
            name="email"
            type="email"
            autoComplete="email"
            required
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            placeholder="name@archive.audio"
            className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="text-sm font-medium text-foreground" htmlFor="signup-password">
            Password
          </label>
          <div className="relative flex items-center">
            <input
              id="signup-password"
              name="password"
              type={showPassword ? "text" : "password"}
              autoComplete="new-password"
              minLength={8}
              maxLength={72}
              required
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              placeholder="Minimum 8 characters"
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

        <Button type="submit" disabled={submitting} className="mt-2 w-full gap-2">
          {submitting ? "Creating account…" : "Create Account"}
          <ArrowRight aria-hidden="true" className="size-4" />
        </Button>
      </form>

      <div className="mt-6 border-t border-border pt-5 text-center">
        <p className="text-sm text-muted-foreground">
          Already have an account?
          <Link className="max-sm:-my-2 max-sm:inline-block max-sm:py-2 ml-1 font-medium text-primary hover:underline" to={PATHS.login}>
            Log in
          </Link>
        </p>
      </div>
    </div>
  );
}
