import { createContext, useContext } from "react";

export type FavoritesContextValue = {
  /** Marked track ids; null while unknown (signed out, loading or failed). */
  ids: ReadonlySet<string> | null;
  /** The ids could not be loaded. */
  failed: boolean;
  reload: () => void;
  /** Mark or unmark a track. Rejects, and restores the old state, on failure. */
  toggle: (trackId: string, favorite: boolean) => Promise<void>;
  /** Run an authenticated call, renewing an expired access token once. */
  run: <T>(call: (accessToken: string) => Promise<T>) => Promise<T>;
};

export const FavoritesContext = createContext<FavoritesContextValue | null>(null);

export function useFavorites(): FavoritesContextValue {
  const context = useContext(FavoritesContext);
  if (!context) {
    throw new Error("useFavorites must be used inside <FavoritesProvider>");
  }
  return context;
}
