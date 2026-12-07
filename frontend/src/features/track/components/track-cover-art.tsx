import { Disc3, RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";

import { isValidReleaseMbid } from "../lib/primary-release";
import { getReleaseCoverArt } from "../services/cover-art.service";

interface TrackCoverArtProps {
  mbid: string | null;
  alt: string;
}

type CoverState =
  | { status: "loading" }
  | { status: "ready"; url: string }
  | { status: "fallback" };

export function TrackCoverArt({ mbid, alt }: TrackCoverArtProps) {
  if (!isValidReleaseMbid(mbid)) {
    return <CoverFallback />;
  }

  return <CoverLoader key={mbid} mbid={mbid} alt={alt} />;
}

function CoverLoader({ mbid, alt }: { mbid: string; alt: string }) {
  const [state, setState] = useState<CoverState>({ status: "loading" });

  useEffect(() => {
    const controller = new AbortController();

    async function loadCover() {
      try {
        const url = await getReleaseCoverArt(mbid, controller.signal);

        if (!url) {
          if (!controller.signal.aborted) {
            setState({ status: "fallback" });
          }
          return;
        }

        await preloadCoverImage(url, controller.signal);

        if (!controller.signal.aborted) {
          setState({ status: "ready", url });
        }
      } catch {
        if (!controller.signal.aborted) {
          setState({ status: "fallback" });
        }
      }
    }

    void loadCover();

    return () => controller.abort();
  }, [mbid]);

  if (state.status === "loading") {
    return <CoverLoading />;
  }

  if (state.status === "ready") {
    return (
      <img
        alt={alt}
        className="block h-auto w-full object-cover"
        decoding="async"
        loading="eager"
        onError={() => setState({ status: "fallback" })}
        referrerPolicy="no-referrer"
        src={state.url}
      />
    );
  }

  return <CoverPlaceholder />;
}

function preloadCoverImage(url: string, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(new DOMException("Cover preload aborted", "AbortError"));
      return;
    }

    const image = new Image();
    image.decoding = "async";

    const cleanup = () => {
      image.onload = null;
      image.onerror = null;
      signal.removeEventListener("abort", handleAbort);
    };

    const handleAbort = () => {
      cleanup();
      image.src = "";
      reject(new DOMException("Cover preload aborted", "AbortError"));
    };

    image.onload = () => {
      image
        .decode()
        .then(() => {
          cleanup();
          resolve();
        })
        .catch(() => {
          cleanup();
          reject(new Error("Cover image could not be decoded"));
        });
    };

    image.onerror = () => {
      cleanup();
      reject(new Error("Cover image could not be loaded"));
    };

    signal.addEventListener("abort", handleAbort, { once: true });
    image.src = url;
  });
}

function CoverLoading() {
  return (
    <div
      aria-label="Loading cover art"
      className="flex aspect-square w-full items-center justify-center bg-muted"
      role="status"
    >
      <RefreshCw
        aria-hidden="true"
        className="size-8 text-muted-foreground/50 motion-safe:animate-spin"
      />
    </div>
  );
}

function CoverPlaceholder() {
  return (
    <div
      aria-label="No cover art available"
      className="flex aspect-square w-full flex-col items-center justify-center gap-2 bg-muted"
      role="img"
    >
      <Disc3 aria-hidden="true" className="size-14 text-muted-foreground/40" />
      <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground/70">
        No cover
      </span>
    </div>
  );
}

function CoverFallback() {
  return (
    <div className="flex aspect-square w-full items-center justify-center bg-muted">
      <Disc3 aria-hidden="true" className="size-16 text-muted-foreground/50" />
    </div>
  );
}
