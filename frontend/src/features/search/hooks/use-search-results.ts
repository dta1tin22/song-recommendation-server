import { useEffect, useState } from "react";

import { fetchResults } from "../api/results";
import type { SearchResultsPage } from "../types/search.types";

interface Answer {
  /** The request this answers. */
  key: string;
  /** null when the request failed. */
  data: SearchResultsPage | null;
}

export function useSearchResults(query: string, page: number) {
  const [answer, setAnswer] = useState<Answer>({ key: "", data: null });
  const key = `${page}:${query}`;

  useEffect(() => {
    if (!query) return;

    const controller = new AbortController();

    fetchResults(query, page, controller.signal)
      .then((data) => setAnswer({ key, data }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setAnswer({ key, data: null });
      });

    return () => controller.abort();
  }, [key, page, query]);

  const settled = answer.key === key;
  return {
    data: settled ? answer.data : null,
    loading: Boolean(query) && !settled,
    failed: settled && answer.data === null,
  };
}
