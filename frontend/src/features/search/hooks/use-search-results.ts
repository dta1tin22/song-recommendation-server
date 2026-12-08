import { useEffect, useState } from "react";

import { fetchResults } from "../api/results";
import type { SearchResultsPage } from "../types/search.types";

interface Answer {
  /** The request this answers. */
  key: string;
  /** null when the request failed. */
  data: SearchResultsPage | null;
}

export function useSearchResults(query: string, genre: string, page: number) {
  const [answer, setAnswer] = useState<Answer>({ key: "", data: null });
  const key = JSON.stringify([query, genre, page]);
  const enabled = Boolean(query || genre);

  useEffect(() => {
    if (!enabled) return;

    const controller = new AbortController();

    fetchResults(query, genre, page, controller.signal)
      .then((data) => setAnswer({ key, data }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setAnswer({ key, data: null });
      });

    return () => controller.abort();
  }, [enabled, genre, key, page, query]);

  const settled = answer.key === key;
  return {
    data: settled ? answer.data : null,
    loading: enabled && !settled,
    failed: settled && answer.data === null,
  };
}
