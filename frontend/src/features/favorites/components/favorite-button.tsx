import { Heart } from "lucide-react";
import { useState } from "react";
import { useLocation, useNavigate } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";
import { cn } from "@/lib/utils";

import { useFavorites } from "../favorites-context";

/** The heart beside the selected track. Mount it per track. */
export function FavoriteButton({ trackId }: { trackId: string }) {
  const { status } = useAuth();
  const { ids, failed, reload, toggle } = useFavorites();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const [isSaving, setIsSaving] = useState(false);
  const [message, setMessage] = useState("");

  const isFavorite = ids?.has(trackId) ?? false;
  const label = isFavorite ? "Remove from favorites" : "Add to favorites";

  async function handleClick() {
    if (status === "anonymous") {
      navigate(PATHS.login, { state: { from: pathname } });
      return;
    }
    if (failed) {
      setMessage("");
      reload();
      return;
    }

    setIsSaving(true);
    setMessage("");
    try {
      await toggle(trackId, !isFavorite);
    } catch (error) {
      setMessage(
        error instanceof ApiError && error.code === "favorite_limit_reached"
          ? "Your favorites list is full."
          : "Could not save. Try again.",
      );
    } finally {
      setIsSaving(false);
    }
  }

  return (
    <div className="flex shrink-0 flex-col items-end gap-1">
      <Button
        aria-label={label}
        aria-pressed={isFavorite}
        // Unknown until the session and the list have loaded.
        disabled={isSaving || status === "loading" || (status === "authenticated" && !ids && !failed)}
        onClick={() => void handleClick()}
        size="icon"
        title={failed ? "Could not load favorites. Click to retry." : label}
        type="button"
        variant="outline"
      >
        <Heart aria-hidden="true" className={cn("size-4", isFavorite && "fill-primary text-primary")} />
      </Button>
      {message ? (
        <p className="max-w-36 text-right text-xs text-destructive" role="alert">
          {message}
        </p>
      ) : null}
    </div>
  );
}
