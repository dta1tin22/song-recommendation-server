import type {
  ApiErrorResponse,
  SimilarTrack,
  TrackMetadata,
} from "../types/track.types";

const TRACKS_PATH = "/api/v1/tracks";
const SIMILAR_TRACKS_LIMIT = 100;

export class TrackRequestError extends Error {
  readonly code: string;
  readonly status: number;

  constructor(message: string, code: string, status: number) {
    super(message);
    this.name = "TrackRequestError";
    this.code = code;
    this.status = status;
  }
}

type SimilarTrackApiItem = {
  id: string;
  title: string;
  artistDisplay: string;
  matchConfidence?: number;
  match_confidence?: number;
};

type SimilarTracksApiResponse = {
  tracks: SimilarTrackApiItem[];
};

function toSimilarTrack(item: SimilarTrackApiItem): SimilarTrack {
  const score =
    typeof item.matchConfidence === "number"
      ? item.matchConfidence
      : typeof item.match_confidence === "number"
        ? item.match_confidence
        : 0;

  return {
    id: item.id,
    title: item.title,
    artistDisplay: item.artistDisplay,
    score,
  };
}

async function toTrackRequestError(response: Response): Promise<TrackRequestError> {
  try {
    const body = (await response.json()) as ApiErrorResponse;

    if (body.error?.message) {
      return new TrackRequestError(body.error.message, body.error.code, response.status);
    }
  } catch {
    // Fall through to a status-based message when the error body is not JSON.
  }

  const message =
    response.status === 404 ? "track not found" : `request failed (${response.status})`;

  return new TrackRequestError(
    message,
    response.status === 404 ? "not_found" : "request_failed",
    response.status,
  );
}

export async function getTrack(
  id: string,
  signal?: AbortSignal,
): Promise<TrackMetadata> {
  const response = await fetch(`${TRACKS_PATH}/${encodeURIComponent(id)}`, {
    headers: { Accept: "application/json" },
    signal,
  });

  if (!response.ok) {
    throw await toTrackRequestError(response);
  }

  return (await response.json()) as TrackMetadata;
}

export async function getRandomTrackId(signal?: AbortSignal): Promise<string> {
  const response = await fetch(`${TRACKS_PATH}/random`, {
    headers: { Accept: "application/json" },
    signal,
  });

  if (!response.ok) {
    throw await toTrackRequestError(response);
  }

  return ((await response.json()) as { id: string }).id;
}

export async function getSimilarTracks(
  id: string,
  signal?: AbortSignal,
): Promise<SimilarTrack[]> {
  const response = await fetch(`${TRACKS_PATH}/similar`, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "application/json" },
    body: JSON.stringify({ seed: { trackId: Number(id) }, limit: SIMILAR_TRACKS_LIMIT }),
    signal,
  });

  if (!response.ok) {
    throw await toTrackRequestError(response);
  }

  const body = (await response.json()) as SimilarTracksApiResponse;
  return body.tracks.map(toSimilarTrack);
}
