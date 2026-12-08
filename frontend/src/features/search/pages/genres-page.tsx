import { useEffect, useState } from "react";
import { Link } from "react-router";

import { fetchGenres } from "../api/genres";
import { genreSearchPath } from "../lib/genre";
import type { Genre } from "../types/search.types";

/** Genres with fewer tracks are left out to keep the page readable. */
const MIN_TRACKS = 20;

/** Groups the shown genres, biggest group and biggest genre first. */
function groupGenres(genres: Genre[]) {
  const groups = new Map<string, Genre[]>();
  for (const genre of genres) {
    if (genre.trackCount < MIN_TRACKS) continue;
    groups.set(genre.group, [...(groups.get(genre.group) ?? []), genre]);
  }

  const total = (items: Genre[]) => items.reduce((sum, item) => sum + item.trackCount, 0);
  return [...groups]
    .sort(([, a], [, b]) => total(b) - total(a))
    .map(([name, items]) => ({
      name,
      items: items.sort((a, b) => b.trackCount - a.trackCount),
    }));
}

export function GenresPage() {
  // undefined while loading, null when the request failed.
  const [genres, setGenres] = useState<Genre[] | null>();

  useEffect(() => {
    const controller = new AbortController();

    fetchGenres(controller.signal)
      .then(setGenres)
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setGenres(null);
      });

    return () => controller.abort();
  }, []);

  const groups = genres ? groupGenres(genres) : [];

  return (
    <div className="mx-auto w-full max-w-[800px] p-6">
      <h1 className="mb-1 text-2xl font-semibold tracking-tight text-foreground">Genres</h1>
      <p className="mb-6 text-sm text-muted-foreground">
        Tags are predicted from the audio, so a track can appear in several genres.
      </p>

      <div role="status" className="text-sm text-muted-foreground">
        {genres === undefined && <p>Loading genres…</p>}
        {genres === null && (
          <p className="text-destructive">Genres are unavailable. Try again later.</p>
        )}
        {genres && groups.length === 0 && <p>No genres yet.</p>}
      </div>

      {groups.map((group) => (
        <section key={group.name} className="mb-6">
          <h2 className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
            {group.name}
          </h2>
          <ul className="flex flex-wrap gap-2">
            {group.items.map((genre) => (
              <li key={genre.name}>
                <Link
                  to={genreSearchPath(genre.name)}
                  className="inline-flex items-center gap-2 rounded-md border border-border px-3 py-1.5 text-sm text-foreground transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {genre.label}
                  <span className="font-mono text-xs text-muted-foreground">
                    {genre.trackCount}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
