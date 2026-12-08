import type { SearchResultsPage } from "../types/search.types";

export const RESULTS_PER_PAGE = 20;
/** The API refuses offsets above 1000. */
export const MAX_RESULTS_PAGE = 1 + Math.floor(1000 / RESULTS_PER_PAGE);

export async function fetchResults(
  query: string,
  genre: string,
  page: number,
  signal: AbortSignal,
): Promise<SearchResultsPage> {
  const params = new URLSearchParams({
    q: query,
    limit: String(RESULTS_PER_PAGE),
    offset: String((page - 1) * RESULTS_PER_PAGE),
  });
  if (genre) params.set("genre", genre);
  const response = await fetch(`/api/v1/search?${params}`, { signal });
  if (!response.ok) throw new Error(`search failed with status ${response.status}`);

  return (await response.json()) as SearchResultsPage;
}
