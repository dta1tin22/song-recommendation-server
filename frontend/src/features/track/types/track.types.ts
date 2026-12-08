export interface ArtistCredit {
  id: number;
  mbid: string | null;
  name: string;
  sort_name: string | null;
  join_phrase: string;
  position: number;
}

export interface GenreTag {
  rank: number;
  genre: string;
  score: number;
}

export interface ReleaseItem {
  title: string;
  artist: string | null;
  mbid: string;
}

export interface ExternalLink {
  type: string;
  url: string;
}

/** `GET /api/v1/tracks/{id}` — the contract's snake_case metadata response. */
export interface TrackMetadata {
  id: number;
  mbid: string;
  acoustid_id: string | null;
  title: string;
  artist_display: string;
  primary_album: string | null;
  duration_ms: number;
  release_year: number | null;
  artists: ArtistCredit[];
  genres: GenreTag[];
  releases: ReleaseItem[];
  external_links: ExternalLink[];
}

/** One entry of `POST /api/v1/tracks/similar`. Unlike `TrackMetadata`, camelCase with a string ID. */
export interface SimilarTrack {
  id: string;
  title: string;
  artistDisplay: string;
  score: number;
}

export interface SimilarTracksResponse {
  tracks: SimilarTrack[];
}

export interface ApiErrorResponse {
  error: {
    code: string;
    message: string;
  };
}
