import { generatePath, Link } from "react-router";

import { PATHS } from "@/app/routes/paths";

import type { TrackSuggestion } from "../types/search.types";

interface SearchResultListProps {
  tracks: TrackSuggestion[];
  /** Position of the first row in the whole result list, starting at 1. */
  firstRank: number;
}

export function SearchResultList({ tracks, firstRank }: SearchResultListProps) {
  return (
    <ol className="divide-y divide-border overflow-hidden rounded-lg border border-border bg-background shadow-sm">
      {tracks.map((track, index) => (
        <li key={track.id}>
          <Link
            to={generatePath(PATHS.track, { id: track.id })}
            className="flex h-[52px] items-center gap-3 px-4 transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none"
          >
            <span className="w-8 shrink-0 font-mono text-xs text-muted-foreground">
              {firstRank + index}
            </span>
            <span className="min-w-0 flex-1 truncate text-sm font-medium text-foreground">
              {track.title} - {track.artistDisplay}
            </span>
          </Link>
        </li>
      ))}
    </ol>
  );
}
