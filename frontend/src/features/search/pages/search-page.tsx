import { Search } from "lucide-react";
import { Link, useSearchParams } from "react-router";

import { Button } from "@/components/ui/button";

import { MAX_RESULTS_PAGE, RESULTS_PER_PAGE } from "../api/results";
import { SearchResultList } from "../components/search-result-list";
import { useSearchResults } from "../hooks/use-search-results";

export function SearchPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const query = searchParams.get("q")?.trim() ?? "";
  const requested = Number(searchParams.get("page") ?? 1);
  const page = Number.isInteger(requested)
    ? Math.min(Math.max(requested, 1), MAX_RESULTS_PAGE)
    : 1;
  const { data, loading, failed } = useSearchResults(query, page);

  const pageLink = (target: number) =>
    `?${new URLSearchParams({ q: query, page: String(target) })}`;

  return (
    <div className="mx-auto w-full max-w-[800px] p-6">
      <form
        // Remount on navigation so back and forward restore the typed text.
        key={query}
        role="search"
        className="mb-6 flex h-[52px] items-center gap-2 rounded-xl border border-border bg-background px-4 shadow-sm focus-within:ring-2 focus-within:ring-ring"
        onSubmit={(event) => {
          event.preventDefault();
          const value = String(new FormData(event.currentTarget).get("q") ?? "").trim();
          setSearchParams(value ? { q: value } : {});
        }}
      >
        <Search aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />
        <input
          name="q"
          type="text"
          aria-label="Search track or artist"
          autoComplete="off"
          spellCheck={false}
          maxLength={100}
          defaultValue={query}
          placeholder="Search track or artist..."
          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
        />
        <Button type="submit" className="h-[38px] shrink-0">
          Search
        </Button>
      </form>

      <div role="status" className="text-sm text-muted-foreground">
        {!query && <p>Type a track or artist name to search.</p>}
        {loading && <p>Searching…</p>}
        {failed && <p className="text-destructive">Search is unavailable. Try again later.</p>}
        {data && data.tracks.length === 0 && (
          <p>{page > 1 ? "No more results." : `No tracks match “${query}”.`}</p>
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
