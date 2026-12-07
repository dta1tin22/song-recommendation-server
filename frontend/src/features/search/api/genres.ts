import type { Genre } from "../types/search.types";

export async function fetchGenres(signal: AbortSignal): Promise<Genre[]> {
  const response = await fetch("/api/v1/genres", { signal });
  if (!response.ok) throw new Error(`genres failed with status ${response.status}`);

  return ((await response.json()) as { genres: Genre[] }).genres;
}
