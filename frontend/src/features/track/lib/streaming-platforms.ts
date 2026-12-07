import type { ExternalLink } from "../types/track.types";

export type StreamingPlatform =
  | "spotify"
  | "apple_music"
  | "youtube_music"
  | "soundcloud"
  | "deezer"
  | "amazon_music"
  | "tidal"
  | "bandcamp"
  | "qobuz";

export const STREAMING_PLATFORM_LABELS: Record<StreamingPlatform, string> = {
  spotify: "Spotify",
  apple_music: "Apple Music",
  youtube_music: "YouTube Music",
  soundcloud: "SoundCloud",
  deezer: "Deezer",
  amazon_music: "Amazon Music",
  tidal: "Tidal",
  bandcamp: "Bandcamp",
  qobuz: "Qobuz",
};

export interface StreamingLink {
  platform: StreamingPlatform;
  url: string;
  label: string;
}

function parseHostname(url: string): string | null {
  try {
    const parsed = new URL(url);

    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return null;
    }

    return parsed.hostname.toLowerCase().replace(/\.$/, "");
  } catch {
    return null;
  }
}

function isHostOrSubdomain(host: string, domain: string): boolean {
  return host === domain || host.endsWith(`.${domain}`);
}

/**
 * Maps an external URL to one of the nine supported streaming platforms.
 * Anything else (MusicBrainz, Discogs, Wikidata, social links, generic
 * YouTube, ...) deliberately returns null so it can be skipped.
 */
export function matchStreamingPlatform(url: string): StreamingPlatform | null {
  const host = parseHostname(url);

  if (!host) {
    return null;
  }

  // YouTube Music only; generic youtube.com / youtu.be links are skipped.
  if (host === "music.youtube.com") {
    return "youtube_music";
  }

  if (host === "music.apple.com") {
    return "apple_music";
  }

  if (host.startsWith("music.amazon.")) {
    return "amazon_music";
  }

  if (isHostOrSubdomain(host, "spotify.com")) {
    return "spotify";
  }

  if (isHostOrSubdomain(host, "soundcloud.com")) {
    return "soundcloud";
  }

  if (isHostOrSubdomain(host, "deezer.com")) {
    return "deezer";
  }

  if (isHostOrSubdomain(host, "tidal.com")) {
    return "tidal";
  }

  if (isHostOrSubdomain(host, "bandcamp.com")) {
    return "bandcamp";
  }

  if (isHostOrSubdomain(host, "qobuz.com")) {
    return "qobuz";
  }

  return null;
}

/** Keeps the first matching link per platform, preserving input order. */
export function getStreamingLinks(links: ExternalLink[]): StreamingLink[] {
  const seen = new Set<StreamingPlatform>();
  const result: StreamingLink[] = [];

  for (const link of links) {
    const platform = matchStreamingPlatform(link.url);

    if (!platform || seen.has(platform)) {
      continue;
    }

    seen.add(platform);
    result.push({
      platform,
      url: link.url,
      label: STREAMING_PLATFORM_LABELS[platform],
    });
  }

  return result;
}
