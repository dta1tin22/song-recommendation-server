import { useState } from "react";
import { Link } from "react-router";

import { FavoriteButton } from "@/features/favorites/components/favorite-button";
import { genreSearchPath } from "@/features/search";

import { findPrimaryRelease } from "../lib/primary-release";
import { getStreamingLinks } from "../lib/streaming-platforms";
import type { TrackMetadata } from "../types/track.types";
import { StreamingPlatformIcon } from "./streaming-platform-icon";
import { TrackCoverArt } from "./track-cover-art";

interface TrackMetadataCardProps {
  track: TrackMetadata;
  trackId: string;
}

function formatDuration(durationMs: number): string {
  const totalSeconds = Math.max(0, Math.round(durationMs / 1000));
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;

  return `${minutes}:${seconds.toString().padStart(2, "0")}`;
}

function formatValue(value: string | number | null | undefined): string {
  return value === null || value === undefined || value === "" ? "—" : String(value);
}

function formatScore(score: number): string {
  return `${(score * 100).toFixed(1)}%`;
}

export function TrackMetadataCard({ track, trackId }: TrackMetadataCardProps) {
  const primaryRelease = findPrimaryRelease(track);
  const [selectedReleaseMbid, setSelectedReleaseMbid] = useState<string | null>(
    null,
  );
  const selectedRelease =
    track.releases.find((release) => release.mbid === selectedReleaseMbid) ??
    primaryRelease;
  const album = selectedRelease?.title ?? track.primary_album;
  const albumArtist = selectedRelease?.artist?.trim() || null;

  const streamingLinks = getStreamingLinks(track.external_links);

  const metadata = [
    { label: "Album", value: formatValue(album) },
    ...(albumArtist ? [{ label: "Album Artist", value: albumArtist }] : []),
    { label: "Year", value: formatValue(track.release_year) },
    { label: "Duration", value: formatDuration(track.duration_ms) },
  ];

  return (
    <section className="flex w-full min-w-0 flex-col rounded-lg border border-border bg-background p-6 shadow-sm">
      <div className="mb-5 flex items-center justify-between">
        <span className="rounded border border-primary/20 bg-primary/10 px-2.5 py-1 text-[11px] font-semibold uppercase tracking-wide text-primary">
          Track
        </span>
        <span className="font-mono text-xs text-muted-foreground">#{trackId}</span>
      </div>

      <div className="mb-6 flex justify-center">
        <div className="relative w-[250px] max-w-full overflow-hidden rounded-md border border-border bg-muted shadow-sm">
          <TrackCoverArt
            alt={`${album ?? track.title} cover`}
            mbid={selectedRelease?.mbid ?? null}
          />
        </div>
      </div>

      <div className="mb-5 flex min-w-0 items-start gap-3">
        <div className="min-w-0 flex-1">
          <h1
            className="mb-1 line-clamp-3 text-balance break-words text-[22px] font-bold leading-tight tracking-tight text-foreground [overflow-wrap:anywhere]"
            title={track.title}
          >
            {track.title}
          </h1>
          <p
            className="line-clamp-2 break-words text-[15px] font-medium text-muted-foreground [overflow-wrap:anywhere]"
            title={track.artist_display}
          >
            {track.artist_display}
          </p>
        </div>
        <FavoriteButton trackId={trackId} />
      </div>

      <dl className="mb-6 flex min-w-0 flex-col text-sm">
        {metadata.map(({ label, value }) => (
          <div
            key={label}
            className="flex min-w-0 items-start justify-between gap-4 border-b border-border py-2.5"
          >
            <dt className="shrink-0 font-normal text-muted-foreground">{label}</dt>
            <dd
              className="line-clamp-2 min-w-0 flex-1 break-words text-right font-medium text-foreground [overflow-wrap:anywhere]"
              title={value === "—" ? undefined : value}
            >
              {value}
            </dd>
          </div>
        ))}
      </dl>

      {track.genres.length > 0 && (
        <div className="mb-5">
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
            Genre
          </p>
          <div className="divide-y divide-border border-y border-border text-xs">
            {track.genres.slice(0, 5).map((genre) => (
              <div
                key={`${genre.rank}-${genre.genre}`}
                className="flex min-w-0 items-center justify-between gap-4 py-2 max-sm:py-0"
              >
                <Link
                  className="min-w-0 flex-1 break-words text-foreground max-sm:py-2.5 [overflow-wrap:anywhere] hover:text-primary hover:underline"
                  title={`Show ${genre.genre} tracks`}
                  to={genreSearchPath(genre.genre)}
                >
                  {genre.genre}
                </Link>
                <span className="shrink-0 font-mono font-medium tabular-nums text-primary">
                  {formatScore(genre.score)}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}

      {track.releases.length > 0 && (
        <div className="mb-5">
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
            Releases
          </p>
          <ul className="flex min-w-0 flex-col gap-2">
            {track.releases.map((release) => {
              const isSelected = selectedRelease?.mbid === release.mbid;

              return (
                <li key={`${release.mbid}-${release.title}`} className="min-w-0">
                  <button
                    aria-pressed={isSelected}
                    className={`flex w-full min-w-0 flex-col rounded-md border px-3 py-2 text-left transition-colors ${
                      isSelected
                        ? "border-primary/50 bg-primary/5"
                        : "border-border hover:bg-muted"
                    }`}
                    onClick={() => setSelectedReleaseMbid(release.mbid)}
                    type="button"
                  >
                    <span
                      className="block max-w-full truncate break-words text-sm font-medium text-foreground [overflow-wrap:anywhere]"
                      title={release.title}
                    >
                      {release.title}
                    </span>
                    <span
                      className="block max-w-full truncate break-words text-xs text-muted-foreground [overflow-wrap:anywhere]"
                      title={release.artist || undefined}
                    >
                      {formatValue(release.artist)}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        </div>
      )}

      {streamingLinks.length > 0 && (
        <div className="mt-auto flex flex-wrap gap-1 pt-2">
          {streamingLinks.map(({ platform, url, label }) => (
            <a
              key={platform}
              aria-label={`Listen on ${label}`}
              className="inline-flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              href={url}
              rel="noopener noreferrer"
              target="_blank"
              title={`Listen on ${label}`}
            >
              <StreamingPlatformIcon platform={platform} />
            </a>
          ))}
        </div>
      )}
    </section>
  );
}
