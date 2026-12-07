import type { ApiErrorResponse, TrackMetadata } from "../types/track.types";

const TRACKS_PATH = "/api/v1/tracks";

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
