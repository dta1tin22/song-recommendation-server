import { useEffect, useState } from "react";

import { fetchSuggestions } from "../api/suggestions";

const MIN_QUERY_LENGTH = 2;
const NO_ITEMS: string[] = [];

interface Answer {
  /** The query these items answer. */
  forQuery: string;
  items: string[];
}

export function useSuggestions(query: string) {
  const [answer, setAnswer] = useState<Answer>({ forQuery: "", items: NO_ITEMS });
  const trimmed = query.trim();
  const enabled = trimmed.length >= MIN_QUERY_LENGTH;

  useEffect(() => {
    if (!enabled) return;

    const controller = new AbortController();

    fetchSuggestions(trimmed, controller.signal)
      .then((items) => setAnswer({ forQuery: trimmed, items }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setAnswer({ forQuery: trimmed, items: NO_ITEMS });
      });

    // A newer query aborts this one, so a late response can never overwrite it.
    return () => controller.abort();
  }, [enabled, trimmed]);

  if (!enabled) return { items: NO_ITEMS, loading: false, settled: false };

  // Derived, not stored: we are loading until an answer for exactly this query lands.
  const settled = answer.forQuery === trimmed;
  return { items: answer.items, loading: !settled, settled };
}
