import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";

import { ApiError } from "@/features/auth/api";
import { useAuth } from "@/features/auth/auth-context";

import { fetchFavoriteIds, setFavorite } from "./api";
import { FavoritesContext, type FavoritesContextValue } from "./favorites-context";

type Loaded = { userId: number; ids: ReadonlySet<string> | null };

export function FavoritesProvider({ children }: { children: ReactNode }) {
  const { accessToken, user, status, refresh } = useAuth();
  const userId = user?.id;
  // `ids: null` records a failed load, which only `reload` retries.
  const [loaded, setLoaded] = useState<Loaded | null>(null);

  // Forget the list on sign-out, so signing in again reads it afresh.
  if (status === "anonymous" && loaded) setLoaded(null);

  // Tied to its owner, so another account never sees the previous list.
  const own = accessToken && loaded && loaded.userId === userId ? loaded : null;
  const isLoaded = own !== null;

  const run = useCallback(
    async <T,>(call: (token: string) => Promise<T>): Promise<T> => {
      if (!accessToken) throw new Error("not signed in");

      try {
        return await call(accessToken);
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 401)) throw error;
        const renewed = await refresh();
        if (!renewed) throw error;
        return call(renewed);
      }
    },
    [accessToken, refresh],
  );

  // Loaded once per account: a reload after a token renewal could overwrite a
  // change that is still on its way to the server.
  useEffect(() => {
    if (!accessToken || userId === undefined || isLoaded) return;

    const controller = new AbortController();
    run((token) => fetchFavoriteIds(token, controller.signal))
      .then((ids) => {
        if (!controller.signal.aborted) setLoaded({ userId, ids: new Set(ids) });
      })
      .catch(() => {
        if (!controller.signal.aborted) setLoaded({ userId, ids: null });
      });

    return () => controller.abort();
  }, [accessToken, userId, isLoaded, run]);

  const mark = useCallback((trackId: string, favorite: boolean) => {
    setLoaded((current) => {
      if (!current?.ids) return current;
      const ids = new Set(current.ids);
      if (favorite) ids.add(trackId);
      else ids.delete(trackId);
      return { ...current, ids };
    });
  }, []);

  const value = useMemo<FavoritesContextValue>(
    () => ({
      ids: own?.ids ?? null,
      failed: own !== null && own.ids === null,
      reload: () => setLoaded(null),
      toggle: async (trackId, favorite) => {
        mark(trackId, favorite);
        try {
          await run((token) => setFavorite(token, trackId, favorite));
        } catch (error) {
          mark(trackId, !favorite);
          throw error;
        }
      },
      run,
    }),
    [own, mark, run],
  );

  return <FavoritesContext.Provider value={value}>{children}</FavoritesContext.Provider>;
}
