import { useState } from "react";

import { Button } from "@/components/ui/button";
import { ApiError, resendVerification } from "@/features/auth/api";

/**
 * Asks for a new verification link. The API answers the same way whether or not
 * the account is waiting for one, so the success text stays conditional.
 */
export function ResendVerificationButton({ identifier }: { identifier: string }) {
  const [sending, setSending] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  async function handleClick() {
    setSending(true);
    setMessage(null);
    try {
      await resendVerification(identifier);
      setMessage("If this account is waiting for verification, a new link is on its way.");
    } catch (err) {
      setMessage(
        err instanceof ApiError && err.code === "too_many_requests"
          ? "Too many requests. Please wait a while and try again."
          : "Could not send the email. Please try again.",
      );
    } finally {
      setSending(false);
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <Button
        type="button"
        variant="outline"
        className="w-full"
        disabled={sending}
        onClick={handleClick}
      >
        {sending ? "Sending…" : "Resend verification email"}
      </Button>
      {message ? (
        <p role="status" className="text-center text-xs text-muted-foreground">
          {message}
        </p>
      ) : null}
    </div>
  );
}
