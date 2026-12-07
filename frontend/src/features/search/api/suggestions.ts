// Placeholder catalog until the backend has one. Replace the body of
// fetchSuggestions with a call to GET /api/v1/search/suggest?q=... later;
// the hooks and components do not need to change.
const ARTISTS = [
  "Alan Walker",
  "Alan Parsons Project",
  "Alan Silvestri",
  "Aphex Twin",
  "Autechre",
  "Basic Channel",
  "Biosphere",
  "Boards of Canada",
  "Burial",
  "Four Tet",
  "Global Communication",
  "Massive Attack",
  "Orbital",
  "Portishead",
  "The Future Sound of London",
  "Ulrich Schnauss",
] as const;

const MAX_SUGGESTIONS = 8;
const FAKE_LATENCY_MS = 120;

export async function fetchSuggestions(query: string, signal: AbortSignal): Promise<string[]> {
  await new Promise<void>((resolve, reject) => {
    const timer = setTimeout(resolve, FAKE_LATENCY_MS);
    signal.addEventListener(
      "abort",
      () => {
        clearTimeout(timer);
        reject(new DOMException("Aborted", "AbortError"));
      },
      { once: true },
    );
  });

  const needle = query.trim().toLowerCase();
  if (!needle) return [];

  const prefix: string[] = [];
  const contains: string[] = [];
  for (const name of ARTISTS) {
    const lower = name.toLowerCase();
    if (lower.startsWith(needle)) prefix.push(name);
    else if (lower.includes(needle)) contains.push(name);
  }
  return [...prefix, ...contains].slice(0, MAX_SUGGESTIONS);
}
