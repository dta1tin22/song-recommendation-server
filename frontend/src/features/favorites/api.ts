import { toApiError } from "@/features/auth/api";

const FAVORITES_URL = "/api/v1/favorites";

export type FavoriteTrack = {
  id: string;
  title: string;
  artistDisplay: string;
};

export type FavoritePage = {
  tracks: FavoriteTrack[];
  hasMore: boolean;
};

export type Recommendation = FavoriteTrack & {
  matchConfidence: number;
  /** The favorite this track was suggested from. */
  because: FavoriteTrack;
};

async function request(accessToken: string, path: string, init: RequestInit = {}): Promise<Response> {
  const response = await fetch(`${FAVORITES_URL}${path}`, {
    ...init,
    headers: { Accept: "application/json", Authorization: `Bearer ${accessToken}` },
    cache: "no-store",
  });
  if (!response.ok) {
    throw await toApiError(response);
  }

  return response;
}

export async function fetchFavoriteIds(accessToken: string, signal: AbortSignal): Promise<string[]> {
  const response = await request(accessToken, "/ids", { signal });
  return ((await response.json()) as { ids: string[] }).ids;
}

export async function fetchFavorites(
  accessToken: string,
  offset: number,
  signal?: AbortSignal,
): Promise<FavoritePage> {
  const response = await request(accessToken, `?offset=${offset}`, { signal });
  return (await response.json()) as FavoritePage;
}

export async function fetchRecommendations(
  accessToken: string,
  signal: AbortSignal,
): Promise<Recommendation[]> {
  const response = await request(accessToken, "/recommendations", { signal });
  return ((await response.json()) as { tracks: Recommendation[] }).tracks;
}

export async function setFavorite(accessToken: string, trackId: string, favorite: boolean): Promise<void> {
  await request(accessToken, `/${encodeURIComponent(trackId)}`, {
    method: favorite ? "PUT" : "DELETE",
  });
}
