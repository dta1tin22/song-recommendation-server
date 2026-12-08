import { useEffect, useState } from "react";
import { generatePath, useNavigate } from "react-router";

import { PATHS } from "@/app/routes/paths";

import { getRandomTrackId } from "../services/track.service";

/** Picks a random track and replaces itself with that track's page. */
export function RandomTrackPage() {
  const navigate = useNavigate();
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const controller = new AbortController();

    getRandomTrackId(controller.signal)
      // Replace, so "back" returns to where the user was instead of re-rolling.
      .then((id) => navigate(generatePath(PATHS.track, { id }), { replace: true }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setFailed(true);
      });

    return () => controller.abort();
  }, [navigate]);

  return (
    <p role="status" className="p-6 text-center text-sm text-muted-foreground">
      {failed ? "Could not pick a random track. Try again later." : "Picking a random track…"}
    </p>
  );
}
