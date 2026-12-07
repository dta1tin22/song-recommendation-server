import { cn } from "@/lib/utils";

import type { TrackSuggestion } from "../types/search.types";

interface SuggestionListProps {
  id: string;
  items: TrackSuggestion[];
  query: string;
  activeIndex: number;
  loading: boolean;
  settled: boolean;
  failed: boolean;
  onPick: (track: TrackSuggestion) => void;
  /** The last row: show every result instead of one track. */
  onSearchAll: () => void;
  /** Builds the DOM id of option `index`; shared with the input's aria-activedescendant. */
  optionId: (index: number) => string;
}

function Highlight({ text, query }: { text: string; query: string }) {
  const needle = query.trim().toLowerCase();
  const at = needle ? text.toLowerCase().indexOf(needle) : -1;
  if (at < 0) return <>{text}</>;

  const end = at + needle.length;
  return (
    <>
      {text.slice(0, at)}
      <strong className="font-semibold text-foreground">{text.slice(at, end)}</strong>
      {text.slice(end)}
    </>
  );
}

export function SuggestionList({
  id,
  items,
  query,
  activeIndex,
  loading,
  settled,
  failed,
  onPick,
  onSearchAll,
  optionId,
}: SuggestionListProps) {
  const showEmpty = settled && !failed && items.length === 0;

  return (
    <div className="absolute inset-x-0 top-full z-20 mt-2 overflow-hidden rounded-xl border border-border bg-background shadow-md">
      <ul id={id} role="listbox" aria-label="Search suggestions">
        {items.map((item, index) => (
          <li
            key={item.id}
            id={optionId(index)}
            role="option"
            aria-selected={index === activeIndex}
            className={cn(
              "cursor-pointer truncate px-4 py-2 text-sm text-muted-foreground",
              index === activeIndex && "bg-muted text-foreground",
            )}
            // mousedown (not click) fires before the input blurs and closes the list.
            onMouseDown={(event) => {
              event.preventDefault();
              onPick(item);
            }}
          >
            <Highlight text={`${item.title} - ${item.artistDisplay}`} query={query} />
          </li>
        ))}
        {items.length > 0 && (
          <li
            id={optionId(items.length)}
            role="option"
            aria-selected={activeIndex === items.length}
            className={cn(
              "cursor-pointer truncate border-t border-border px-4 py-2 text-sm text-primary",
              activeIndex === items.length && "bg-muted",
            )}
            onMouseDown={(event) => {
              event.preventDefault();
              onSearchAll();
            }}
          >
            See all results for “{query.trim()}” (Enter)
          </li>
        )}
      </ul>

      {loading && items.length === 0 && (
        <p className="px-4 py-2 text-xs text-muted-foreground">Searching…</p>
      )}
      {showEmpty && <p className="px-4 py-2 text-xs text-muted-foreground">No matches</p>}
      {failed && (
        <p className="px-4 py-2 text-xs text-destructive">Search is unavailable. Try again later.</p>
      )}
    </div>
  );
}
