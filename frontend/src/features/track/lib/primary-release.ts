import type { ReleaseItem, TrackMetadata } from "../types/track.types";

const MBID_PATTERN =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Returns the release whose title matches the track's primary album.
 * Matching is intentionally exact after trim + lowercase, mirroring the
 * album-artist lookup the metadata card already used.
 */
export function findPrimaryRelease(
  track: Pick<TrackMetadata, "primary_album" | "releases">,
): ReleaseItem | null {
  const normalizedAlbum = track.primary_album?.trim().toLowerCase();

  if (!normalizedAlbum) {
    return null;
  }

  return (
    track.releases.find(
      (release) => release.title.trim().toLowerCase() === normalizedAlbum,
    ) ?? null
  );
}

export function isValidReleaseMbid(
  value: string | null | undefined,
): value is string {
  return Boolean(value && MBID_PATTERN.test(value.trim()));
}
