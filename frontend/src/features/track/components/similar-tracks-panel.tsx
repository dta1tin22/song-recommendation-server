import { useEffect, useState } from "react";
import { generatePath, Link } from "react-router";

import { PATHS } from "@/app/routes/paths";

import { getSimilarTracks, TrackRequestError } from "../services/track.service";
import type { SimilarTrack } from "../types/track.types";

type LoadState =
  | { status: "loading" }
  | { status: "ready"; tracks: SimilarTrack[] }
  | { status: "error"; message: string };

/** The parent must remount it per track, so a new seed starts from the loading state. */
export function SimilarTracksPanel({ trackId }: { trackId: string }) {
  const [state, setState] = useState<LoadState>({ status: "loading" });

  useEffect(() => {
    const controller = new AbortController();

    getSimilarTracks(trackId, controller.signal)
      .then((tracks) => {
        if (!controller.signal.aborted) {
          setState({ status: "ready", tracks });
        }
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return;
        }

        // 404 means the seed has no embedding yet: nothing to rank, not a failure.
        if (error instanceof TrackRequestError && error.status === 404) {
          setState({ status: "ready", tracks: [] });
          return;
        }

        setState({
          status: "error",
          message: error instanceof Error ? error.message : "Unable to load similar tracks",
        });
      });

    return () => controller.abort();
  }, [trackId]);

  return (
    <section className="flex w-full min-w-0 flex-col overflow-hidden rounded-lg border border-border bg-background shadow-sm md:w-[58%]">
      <header className="flex h-14 shrink-0 items-center gap-2.5 border-b border-border bg-muted/40 px-5">
        <h2 className="font-mono text-sm font-semibold text-foreground">Similar Tracks</h2>
        <span className="rounded border border-primary/20 bg-primary/10 px-2 py-0.5 font-mono text-[11px] font-semibold text-primary">
          {state.status === "ready" ? state.tracks.length : "—"}
        </span>
      </header>

      {state.status === "ready" && state.tracks.length > 0 ? (
        <ol className="divide-y divide-border">
          {state.tracks.map((track, index) => (
            <li key={track.id}>
              <Link
                className="block px-5 py-3.5 font-mono transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:outline-none"
                to={generatePath(PATHS.track, { id: track.id })}
              >
                <div className="flex items-start gap-3">
                  <div className="shrink-0 pt-0.5 text-[11px] text-muted-foreground">#{index + 1}</div>
                  <div className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-foreground" title={track.title}>
                      {track.title}
                    </span>
                    <span
                      className="block truncate text-[13px] text-muted-foreground"
                      title={track.artistDisplay}
                    >
                      {track.artistDisplay}
                    </span>
                  </div>
                  <div className="shrink-0 pt-0.5 text-right">
                    <span className="block text-[10px] font-semibold text-primary">{track.score.toFixed(4)}</span>
                  </div>
                </div>
              </Link>
            </li>
          ))}
        </ol>
      ) : (
        <p
          className="flex items-center justify-center px-6 py-16 text-center text-sm text-muted-foreground"
          role="status"
        >
          {state.status === "loading" && "Loading similar tracks…"}
          {state.status === "error" && state.message}
          {state.status === "ready" && "No similar tracks for this track yet."}
        </p>
      )}
    </section>
  );
}
