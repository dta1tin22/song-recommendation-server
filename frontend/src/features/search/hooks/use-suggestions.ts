import { useEffect, useState } from "react";

import { fetchSuggestions } from "../api/suggestions";
import type { TrackSuggestion } from "../types/search.types";

const MIN_QUERY_LENGTH = 2;
const NO_ITEMS: TrackSuggestion[] = [];

interface Answer {
  /** The query these items answer. */
  forQuery: string;
  items: TrackSuggestion[];
  failed: boolean;
}

export function useSuggestions(query: string) {
  const [answer, setAnswer] = useState<Answer>({
    forQuery: "",
    items: NO_ITEMS,
    failed: false,
  });
  const trimmed = query.trim();
  const enabled = trimmed.length >= MIN_QUERY_LENGTH;

  useEffect(() => {
    if (!enabled) return;

    const controller = new AbortController();

    fetchSuggestions(trimmed, controller.signal)
      .then((items) => setAnswer({ forQuery: trimmed, items, failed: false }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setAnswer({ forQuery: trimmed, items: NO_ITEMS, failed: true });
      });

    // A newer query aborts this one, so a late response can never overwrite it.
    return () => controller.abort();
  }, [enabled, trimmed]);

  if (!enabled) return { items: NO_ITEMS, loading: false, settled: false, failed: false };

  // Derived, not stored: we are loading until an answer for exactly this query lands.
  const settled = answer.forQuery === trimmed;
  return { items: answer.items, loading: !settled, settled, failed: settled && answer.failed };
}
