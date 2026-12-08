import { useEffect, useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { fetchFavorites, fetchRecommendations, type FavoritePage, type Recommendation } from "../api";
import { FavoriteTrackRow } from "../components/favorite-track-row";
import { useFavorites } from "../favorites-context";

const TABS = [
  { id: "saved", label: "Saved" },
  { id: "for-you", label: "For you" },
] as const;

export function FavoritesPage() {
  const [params] = useSearchParams();
  const tab = params.get("tab") === "for-you" ? "for-you" : "saved";

  return (
    <div className="mx-auto flex w-full max-w-[920px] flex-col gap-4 p-6">
      <h1 className="text-xl font-bold tracking-tight text-foreground">Favorites</h1>

      <nav aria-label="Favorites views" className="flex gap-1">
        {TABS.map(({ id, label }) => (
          <Button
            asChild
            key={id}
            size="sm"
            variant="ghost"
            className={cn(tab === id ? "font-semibold text-primary" : "text-muted-foreground")}
          >
            <Link aria-current={tab === id ? "page" : undefined} replace to={id === "saved" ? "?" : `?tab=${id}`}>
              {label}
            </Link>
          </Button>
        ))}
      </nav>

      <section className="overflow-hidden rounded-lg border border-border bg-background shadow-sm">
        {tab === "saved" ? <SavedTracks /> : <RecommendedTracks />}
      </section>
    </div>
  );
}

function SavedTracks() {
  const { run } = useFavorites();
  const [page, setPage] = useState<FavoritePage | null>(null);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [error, setError] = useState("");
  const hasPage = page !== null;

  // The first page only: renewing the access token must not drop later ones.
  useEffect(() => {
    if (hasPage) return;

    const controller = new AbortController();
    run((token) => fetchFavorites(token, 0, controller.signal))
      .then((first) => {
        if (!controller.signal.aborted) setPage(first);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("Unable to load your favorites.");
      });

    return () => controller.abort();
  }, [hasPage, run]);

  async function loadMore(current: FavoritePage) {
    setIsLoadingMore(true);
    setError("");
    try {
      const next = await run((token) => fetchFavorites(token, current.tracks.length));
      setPage({ tracks: [...current.tracks, ...next.tracks], hasMore: next.hasMore });
    } catch {
      setError("Unable to load more favorites.");
    } finally {
      setIsLoadingMore(false);
    }
  }

  if (!page) return <Message>{error || "Loading your favorites…"}</Message>;

  if (page.tracks.length === 0) {
    return (
      <Message>
        No favorites yet. Open a track and press the heart.{" "}
        <Link className="font-medium text-primary hover:underline" to={PATHS.home}>
          Find a track
        </Link>
      </Message>
    );
  }

  return (
    <>
      <ol className="divide-y divide-border">
        {page.tracks.map((track, index) => (
          <FavoriteTrackRow key={track.id} position={index + 1} track={track} />
        ))}
      </ol>
      {page.hasMore || error ? (
        <div className="flex flex-col items-center gap-2 border-t border-border p-3">
          {error ? (
            <p className="text-sm text-destructive" role="alert">
              {error}
            </p>
          ) : null}
          {page.hasMore ? (
            <Button disabled={isLoadingMore} onClick={() => void loadMore(page)} size="sm" variant="outline">
              {isLoadingMore ? "Loading…" : "Load more"}
            </Button>
          ) : null}
        </div>
      ) : null}
    </>
  );
}

function RecommendedTracks() {
  const { run } = useFavorites();
  const [tracks, setTracks] = useState<Recommendation[] | null>(null);
  const [error, setError] = useState("");
  const hasTracks = tracks !== null;

  useEffect(() => {
    if (hasTracks) return;

    const controller = new AbortController();
    run((token) => fetchRecommendations(token, controller.signal))
      .then((recommendations) => {
        if (!controller.signal.aborted) setTracks(recommendations);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("Unable to load recommendations. Try again in a minute.");
      });

    return () => controller.abort();
  }, [hasTracks, run]);

  if (!tracks) return <Message>{error || "Finding tracks for you…"}</Message>;

  if (tracks.length === 0) {
    return <Message>No recommendations yet. Add some favorites, then come back.</Message>;
  }

  return (
    <ol className="divide-y divide-border">
      {tracks.map((track, index) => (
        <FavoriteTrackRow
          key={track.id}
          note={`Because you liked “${track.because.title}” — ${track.because.artistDisplay}`}
          position={index + 1}
          score={track.matchConfidence}
          track={track}
        />
      ))}
    </ol>
  );
}

function Message({ children }: { children: ReactNode }) {
  return (
    <p className="px-6 py-16 text-center text-sm text-muted-foreground" role="status">
      {children}
    </p>
  );
}
