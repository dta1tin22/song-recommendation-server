import { X } from "lucide-react";
import { Link, useSearchParams } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { MAX_RESULTS_PAGE, RESULTS_PER_PAGE } from "../api/results";
import { SearchBox } from "../components/search-box";
import { SearchResultList } from "../components/search-result-list";
import { useSearchResults } from "../hooks/use-search-results";
import { genreLabel } from "../lib/genre";

export function SearchPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const query = searchParams.get("q")?.trim() ?? "";
  const genre = searchParams.get("genre") ?? "";
  const requested = Number(searchParams.get("page") ?? 1);
  const page = Number.isInteger(requested)
    ? Math.min(Math.max(requested, 1), MAX_RESULTS_PAGE)
    : 1;
  const { data, loading, failed } = useSearchResults(query, genre, page);

  // Only the filters in use, so URLs stay short.
  const filters = (q: string) => ({ ...(q && { q }), ...(genre && { genre }) });
  const pageLink = (target: number) =>
    `?${new URLSearchParams({ ...filters(query), page: String(target) })}`;
  // Nothing searched yet: the box sits in the middle of the page.
  const idle = !query && !genre;

  return (
    <div
      className={cn(
        "mx-auto w-full max-w-[800px] p-6",
        idle && "flex min-h-[calc(100vh-14rem)] flex-col justify-center py-8",
      )}
    >
      {idle && (
        <>
          <h1 className="mb-2 text-center text-2xl font-semibold tracking-tight text-foreground">
            Archival Similarity Engine
          </h1>
          <p className="mx-auto mb-8 max-w-[460px] text-center text-sm text-muted-foreground">
            Search a track or artist to find acoustically similar tracks.
          </p>
        </>
      )}

      <div className={cn(!idle && "mb-6")}>
        <SearchBox
          // Remount on navigation so back and forward restore the typed text.
          key={JSON.stringify([query, genre])}
          initialQuery={query}
          genre={genre}
          onSearch={(value) => {
            if (value !== query) setSearchParams(filters(value));
          }}
        />
      </div>

      {genre && (
        <div className="mb-4 flex items-center gap-3 text-sm">
          <span className="inline-flex items-center gap-1.5 rounded-md border border-primary/20 bg-primary/10 py-1 pr-1 pl-2.5 text-primary">
            Genre: {genreLabel(genre)}
            <Link
              to={query ? `?${new URLSearchParams({ q: query })}` : PATHS.home}
              aria-label="Remove genre filter"
              className="rounded p-0.5 hover:bg-primary/20"
            >
              <X aria-hidden="true" className="size-3.5" />
            </Link>
          </span>
          <Link to={PATHS.genres} className="text-muted-foreground hover:text-foreground">
            All genres
          </Link>
        </div>
      )}

      <div role="status" className="text-sm text-muted-foreground">
        {loading && <p>Searching…</p>}
        {failed && <p className="text-destructive">Search is unavailable. Try again later.</p>}
        {data && data.tracks.length === 0 && (
          <p>
            {page > 1
              ? "No more results."
              : query
                ? `No tracks match “${query}”.`
                : "No tracks in this genre."}
          </p>
        )}
      </div>

      {data && data.tracks.length > 0 && (
        <SearchResultList tracks={data.tracks} firstRank={(page - 1) * RESULTS_PER_PAGE + 1} />
      )}

      {data && (page > 1 || data.hasMore) && (
        <nav aria-label="Result pages" className="mt-4 flex items-center justify-between">
          {page > 1 ? (
            <Button asChild variant="ghost" size="sm">
              <Link to={pageLink(page - 1)}>← Previous</Link>
            </Button>
          ) : (
            <span />
          )}
          <span className="font-mono text-xs text-muted-foreground">Page {page}</span>
          {data.hasMore ? (
            <Button asChild variant="ghost" size="sm">
              <Link to={pageLink(page + 1)}>Next →</Link>
            </Button>
          ) : (
            <span />
          )}
        </nav>
      )}
    </div>
  );
}
