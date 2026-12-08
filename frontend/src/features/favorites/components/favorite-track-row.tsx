import { generatePath, Link } from "react-router";

import { PATHS } from "@/app/routes/paths";

import type { FavoriteTrack } from "../api";

type FavoriteTrackRowProps = {
  track: FavoriteTrack;
  position: number;
  score?: number;
  note?: string;
};

export function FavoriteTrackRow({ track, position, score, note }: FavoriteTrackRowProps) {
  return (
    <li>
      <Link
        className="flex items-start gap-3 px-5 py-3.5 font-mono transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:outline-none"
        to={generatePath(PATHS.track, { id: track.id })}
      >
        <span className="shrink-0 pt-0.5 text-[11px] text-muted-foreground">#{position}</span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold text-foreground" title={track.title}>
            {track.title}
          </span>
          <span className="block truncate text-[13px] text-muted-foreground" title={track.artistDisplay}>
            {track.artistDisplay}
          </span>
          {note ? (
            <span className="mt-1 block truncate text-xs text-muted-foreground" title={note}>
              {note}
            </span>
          ) : null}
        </span>
        {score === undefined ? null : (
          <span className="shrink-0 pt-0.5 text-[10px] font-semibold text-primary">{score.toFixed(4)}</span>
        )}
      </Link>
    </li>
  );
}
