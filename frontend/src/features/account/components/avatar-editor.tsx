import { useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { ApiError } from "@/features/auth/api";

import { useAvatar } from "../avatar-context";

function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.code === "too_many_requests"
      ? "Too many uploads. Try again later."
      : "Couldn't save your avatar. Try again.";
  }
  // createImageBitmap rejects with a DOMException for files it cannot decode.
  if (error instanceof DOMException) return "That file isn't a readable image.";
  return "Couldn't save your avatar. Try again.";
}

export function AvatarEditor({ initials }: { initials: string }) {
  const { url, upload, remove } = useAvatar();
  const inputRef = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col items-center gap-3 md:col-span-3 md:items-start">
      <div className="relative flex size-20 items-center justify-center rounded-full border border-border bg-muted text-lg font-semibold tracking-wider text-foreground">
        {url ? (
          <img src={url} alt="Your avatar" className="size-full rounded-full object-cover" />
        ) : (
          initials
        )}
        <span className="absolute right-0 bottom-0 size-4 rounded-full border-2 border-background bg-primary" />
      </div>

      <input
        ref={inputRef}
        type="file"
        accept="image/jpeg,image/png,image/webp"
        className="hidden"
        onChange={(event) => {
          const file = event.target.files?.[0];
          // Cleared so picking the same file again still fires a change.
          event.target.value = "";
          if (file) void run(() => upload(file));
        }}
      />

      <div className="flex items-center gap-3">
        <Button
          type="button"
          variant="link"
          size="sm"
          className="h-auto p-0"
          disabled={busy}
          onClick={() => inputRef.current?.click()}
        >
          {busy ? "Saving…" : "Change Avatar"}
        </Button>
        {url && (
          <Button
            type="button"
            variant="link"
            size="sm"
            className="h-auto p-0 text-destructive"
            disabled={busy}
            onClick={() => void run(remove)}
          >
            Remove
          </Button>
        )}
      </div>

      <p role="alert" className="text-xs text-destructive empty:hidden">
        {error}
      </p>
    </div>
  );
}
