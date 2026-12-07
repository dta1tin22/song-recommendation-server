import { isValidReleaseMbid } from "../lib/primary-release";

const COVER_ART_API_BASE = "https://coverartarchive.org/release";
const coverCache = new Map<string, string | null>();

interface CoverArtImage {
  approved?: boolean;
  front?: boolean;
  image?: string;
  thumbnails?: Record<string, string>;
}

interface CoverArtResponse {
  images?: CoverArtImage[];
}

export class CoverArtRequestError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "CoverArtRequestError";
    this.status = status;
  }
}

function toHttps(url: string): string {
  return url.startsWith("http://") ? `https://${url.slice("http://".length)}` : url;
}

function selectFrontImage(images: CoverArtImage[]): CoverArtImage | null {
  return (
    images.find((image) => image.front && image.approved !== false) ??
    images.find((image) => image.front) ??
    null
  );
}

function selectImageUrl(image: CoverArtImage): string | null {
  const url =
    image.thumbnails?.["500"] ?? image.thumbnails?.large ?? image.image ?? null;

  return url ? toHttps(url) : null;
}

/**
 * Looks up the front cover for a release on the Cover Art Archive.
 * Returns null when the release has no cover or the MBID is unusable.
 */
export async function getReleaseCoverArt(
  mbid: string,
  signal?: AbortSignal,
): Promise<string | null> {
  const normalizedMbid = mbid.trim().toLowerCase();

  if (!isValidReleaseMbid(normalizedMbid)) {
    return null;
  }

  if (coverCache.has(normalizedMbid)) {
    return coverCache.get(normalizedMbid) ?? null;
  }

  const response = await fetch(
    `${COVER_ART_API_BASE}/${encodeURIComponent(normalizedMbid)}`,
    {
      headers: { Accept: "application/json" },
      signal,
    },
  );

  if (response.status === 404) {
    coverCache.set(normalizedMbid, null);
    return null;
  }

  if (!response.ok) {
    throw new CoverArtRequestError(
      `cover art request failed (${response.status})`,
      response.status,
    );
  }

  const payload = (await response.json()) as CoverArtResponse;
  const frontImage = selectFrontImage(payload.images ?? []);
  const imageUrl = frontImage ? selectImageUrl(frontImage) : null;

  coverCache.set(normalizedMbid, imageUrl);

  return imageUrl;
}
