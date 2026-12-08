import { Lock, X } from "lucide-react";
import { useRef, useState, type FormEvent } from "react";
import { Dialog } from "radix-ui";

import { Button } from "@/components/ui/button";
import { ApiError, changePassword, setPassword } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";
import { PasswordField } from "@/features/auth/components/password-field";

export type ChangePasswordDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/** Maps the API's stable error codes onto user-facing copy. */
function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case "invalid_credentials":
        return "Current password is incorrect.";
      case "reauthentication_required":
        return "For security, sign out, sign in with Google again, then set your password within 10 minutes.";
      case "account_locked":
        return "Too many failed attempts. This account is temporarily locked — try again later.";
      case "unauthorized":
        return "Your session expired. Please sign in again.";
      case "invalid_input":
        return error.message || "The new password is not valid.";
      default:
        break;
    }
  }

  return "Could not save the password. Please try again.";
}

/**
 * Changes the password. A Google account has none yet, so changing is locked and
 * the dialog asks for an initial password instead.
 */
export function ChangePasswordDialog({ open, onOpenChange }: ChangePasswordDialogProps) {
  const { accessToken, user, markPasswordSet } = useAuth();
  const isLocked = user?.has_password === false;
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  // Remembers which action succeeded: saving an initial password unlocks the
  // dialog while the message is still on screen.
  const [success, setSuccess] = useState<"set" | "changed" | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const firstFieldRef = useRef<HTMLInputElement>(null);

  // Passwords are only ever held in state while the dialog is open. Closing it
  // for any reason drops every value: they are never persisted or restored.
  function resetForm() {
    setCurrentPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setError(null);
    setSuccess(null);
  }

  function handleOpenChange(nextOpen: boolean) {
    // Ignore Escape/overlay dismissal while the request is in flight.
    if (submitting) return;

    if (!nextOpen) resetForm();
    onOpenChange(nextOpen);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    if ((!isLocked && !currentPassword) || !newPassword || !confirmPassword) {
      setError("Fill in all the fields.");
      return;
    }
    if (newPassword.length < 8) {
      setError("New password must be at least 8 characters.");
      return;
    }
    // bcrypt only considers the first 72 bytes, so the API rejects longer input.
    if (new TextEncoder().encode(newPassword).length > 72) {
      setError("New password must be at most 72 bytes.");
      return;
    }
    if (newPassword !== confirmPassword) {
      setError("The new passwords do not match.");
      return;
    }
    if (!accessToken) {
      setError("Your session expired. Please sign in again.");
      return;
    }

    setSubmitting(true);
    try {
      if (isLocked) {
        await setPassword(accessToken, newPassword);
        markPasswordSet();
      } else {
        await changePassword(accessToken, { currentPassword, newPassword });
      }
      // Drop the secrets as soon as they are no longer needed.
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setSuccess(isLocked ? "set" : "changed");
    } catch (err) {
      // Keep what was typed while the dialog stays open so the user can fix it.
      // Set elsewhere since this session was stored: unlock the change form.
      if (err instanceof ApiError && err.code === "password_already_set") {
        markPasswordSet();
        setError("This account already has a password. Enter it to change it.");
      } else {
        setError(errorMessage(err));
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={handleOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/40" />
        <Dialog.Content
          className="fixed top-1/2 left-1/2 z-50 w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-background p-6 shadow-lg focus:outline-none"
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            firstFieldRef.current?.focus();
          }}
        >
          <div className="flex items-start justify-between gap-4">
            <div>
              <Dialog.Title className="text-lg font-semibold tracking-tight text-foreground">
                {isLocked || success === "set" ? "Set initial password" : "Change password"}
              </Dialog.Title>
              <Dialog.Description className="mt-1 text-sm text-muted-foreground">
                {success === "set"
                  ? "Change Password is now unlocked."
                  : success
                    ? "Your password has been updated."
                    : isLocked
                      ? "Your account has no password yet."
                      : "Confirm your current password, then choose a new one."}
              </Dialog.Description>
            </div>
            <Dialog.Close asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Close"
                disabled={submitting}
                className="-mt-1 -mr-1 text-muted-foreground"
              >
                <X aria-hidden="true" className="size-4" />
              </Button>
            </Dialog.Close>
          </div>

          {success ? (
            <div className="mt-6 flex flex-col gap-4">
              <p
                role="status"
                className="rounded-md border border-primary/30 bg-primary/5 px-3 py-2 text-sm text-foreground"
              >
                Your current session and other devices stay signed in.
              </p>
              <Button type="button" className="w-full" onClick={() => handleOpenChange(false)}>
                Done
              </Button>
            </div>
          ) : (
            <form className="mt-6 space-y-4" onSubmit={handleSubmit}>
              {isLocked ? (
                <p className="flex items-start gap-2 rounded-md border border-border bg-muted px-3 py-2 text-sm text-foreground">
                  <Lock aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
                  Change Password is locked. Set an initial password to unlock it.
                </p>
              ) : null}

              {error ? (
                <p
                  role="alert"
                  className="rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
                >
                  {error}
                </p>
              ) : null}

              {isLocked ? null : (
                <PasswordField
                  id="change-password-current"
                  label="Current password"
                  autoComplete="current-password"
                  value={currentPassword}
                  onChange={setCurrentPassword}
                  disabled={submitting}
                  inputRef={firstFieldRef}
                />
              )}
              <PasswordField
                id="change-password-new"
                label="New password"
                inputRef={isLocked ? firstFieldRef : undefined}
                autoComplete="new-password"
                value={newPassword}
                onChange={setNewPassword}
                disabled={submitting}
              />
              <PasswordField
                id="change-password-confirm"
                label="Confirm new password"
                autoComplete="new-password"
                value={confirmPassword}
                onChange={setConfirmPassword}
                disabled={submitting}
              />

              <p className="text-xs text-muted-foreground">
                Between 8 and 72 bytes.
                {isLocked ? null : " Reusing your current password is allowed."}
              </p>

              <div className="flex justify-end gap-2 pt-1">
                <Dialog.Close asChild>
                  <Button type="button" variant="outline" disabled={submitting}>
                    Cancel
                  </Button>
                </Dialog.Close>
                <Button type="submit" disabled={submitting}>
                  {submitting ? "Saving…" : isLocked ? "Set password" : "Update password"}
                </Button>
              </div>
            </form>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
