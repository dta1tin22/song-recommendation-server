import type { TrackSuggestion } from "../types/search.types";

const MAX_SUGGESTIONS = 8;

export async function fetchSuggestions(
  query: string,
  signal: AbortSignal,
): Promise<TrackSuggestion[]> {
  const params = new URLSearchParams({ q: query, limit: String(MAX_SUGGESTIONS) });
  const response = await fetch(`/api/v1/search/suggest?${params}`, { signal });
  if (!response.ok) throw new Error(`suggestions failed with status ${response.status}`);

  const body = (await response.json()) as { tracks: TrackSuggestion[] };
  return body.tracks;
}
