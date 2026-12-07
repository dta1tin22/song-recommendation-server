export interface TrackSuggestion {
  id: string;
  title: string;
  artistDisplay: string;
}

export interface Genre {
  /** Stored form, "Group---Label". */
  name: string;
  group: string;
  label: string;
  trackCount: number;
}

export interface SearchResultsPage {
  tracks: TrackSuggestion[];
  hasMore: boolean;
}
