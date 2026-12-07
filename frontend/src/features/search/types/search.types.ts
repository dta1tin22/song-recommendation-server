export interface TrackSuggestion {
  id: string;
  title: string;
  artistDisplay: string;
}

export interface SearchResultsPage {
  tracks: TrackSuggestion[];
  hasMore: boolean;
}
