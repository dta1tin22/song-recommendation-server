import type { TrackSuggestion } from "../types/search.types";

const MAX_SUGGESTIONS = 8;

export async function fetchSuggestions(
  query: string,
  genre: string,
  signal: AbortSignal,
): Promise<TrackSuggestion[]> {
  const params = new URLSearchParams({ q: query, limit: String(MAX_SUGGESTIONS) });
  // Only the result search filters by genre; its first page serves as the list.
  if (genre) params.set("genre", genre);
  const path = genre ? "/api/v1/search" : "/api/v1/search/suggest";
  const response = await fetch(`${path}?${params}`, { signal });
  if (!response.ok) throw new Error(`suggestions failed with status ${response.status}`);

  const body = (await response.json()) as { tracks: TrackSuggestion[] };
  return body.tracks;
}
