import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link, useParams } from "react-router";

import { PATHS } from "@/app/routes/paths";

import { SimilarTracksPlaceholder } from "../components/similar-tracks-placeholder";
import { TrackMetadataCard } from "../components/track-metadata-card";
import { getTrack, TrackRequestError } from "../services/track.service";
import type { TrackMetadata } from "../types/track.types";

type LoadState =
  | { status: "loading" }
  | { status: "ready"; track: TrackMetadata }
  | { status: "not-found" }
  | { status: "error"; message: string };

const TRACK_ID_PATTERN = /^[1-9]\d*$/;

export function TrackPage() {
  const { id } = useParams<{ id: string }>();
  const isValidId = Boolean(id && TRACK_ID_PATTERN.test(id));

  return (
    <div className="mx-auto flex w-full max-w-[1120px] flex-col p-6 lg:h-[calc(100dvh-7rem)] lg:overflow-hidden">
      {isValidId && id ? (
        <TrackLoader key={id} id={id} />
      ) : (
        <StatePanel
          title="Track not found"
          message="No track matches this catalog ID."
          action={
            <Link className="text-sm font-medium text-primary hover:underline" to={PATHS.search}>
              Back to search
            </Link>
          }
        />
      )}
    </div>
  );
}

function TrackLoader({ id }: { id: string }) {
  const [state, setState] = useState<LoadState>({ status: "loading" });

  useEffect(() => {
    const controller = new AbortController();

    getTrack(id, controller.signal)
      .then((track) => {
        if (!controller.signal.aborted) {
          setState({ status: "ready", track });
        }
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) {
          return;
        }

        if (error instanceof TrackRequestError && error.status === 404) {
          setState({ status: "not-found" });
          return;
        }

        setState({
          status: "error",
          message: error instanceof Error ? error.message : "Unable to load track",
        });
      });

    return () => controller.abort();
  }, [id]);

  if (state.status === "loading") {
    return <LoadingState />;
  }

  if (state.status === "ready") {
    return (
      <div className="flex min-h-0 flex-1 flex-col gap-6 lg:flex-row">
        <TrackMetadataCard track={state.track} trackId={id} />
        <SimilarTracksPlaceholder />
      </div>
    );
  }

  return (
    <StatePanel
      title={state.status === "not-found" ? "Track not found" : "Unable to load track"}
      message={
        state.status === "not-found"
          ? "No track matches this catalog ID."
          : state.message
      }
      action={
        <Link className="text-sm font-medium text-primary hover:underline" to={PATHS.search}>
          Back to search
        </Link>
      }
    />
  );
}

function LoadingState() {
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-6 lg:flex-row">
      <section className="flex w-full animate-pulse flex-col rounded-lg border border-border bg-background p-6 shadow-sm lg:min-h-0 lg:w-[42%] lg:shrink-0 lg:overflow-y-auto">
        <div className="mb-5 h-6 w-20 rounded bg-muted" />
        <div className="mb-6 flex justify-center">
          <div className="aspect-square w-[250px] max-w-full rounded-md bg-muted" />
        </div>
        <div className="mb-3 h-6 w-3/4 rounded bg-muted" />
        <div className="mb-6 h-4 w-1/2 rounded bg-muted" />
        <div className="flex flex-col gap-3">
          {Array.from({ length: 5 }).map((_, index) => (
            <div key={index} className="h-4 rounded bg-muted" />
          ))}
        </div>
      </section>
      <SimilarTracksPlaceholder />
    </div>
  );
}

interface StatePanelProps {
  title: string;
  message: string;
  action?: ReactNode;
}

function StatePanel({ title, message, action }: StatePanelProps) {
  return (
    <section className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3 overflow-y-auto rounded-lg border border-border bg-background px-6 py-16 text-center shadow-sm">
      <p className="text-lg font-semibold text-foreground">{title}</p>
      <p className="max-w-md text-sm text-muted-foreground">{message}</p>
      {action}
    </section>
  );
}
