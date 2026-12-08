import { ArrowRight, Search } from "lucide-react";
import { useEffect, useId, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from "react";
import { generatePath, useNavigate } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";

import { useDebouncedValue } from "../hooks/use-debounced-value";
import { useSuggestions } from "../hooks/use-suggestions";
import { genreLabel } from "../lib/genre";
import type { TrackSuggestion } from "../types/search.types";
import { SuggestionList } from "./suggestion-list";

const DEBOUNCE_MS = 200;
const MIN_QUERY_LENGTH = 2;

interface SearchBoxProps {
  /** Text the box starts with; remount (change `key`) to reset it. */
  initialQuery: string;
  /** Active genre filter, "" for none. Suggestions stay inside it. */
  genre: string;
  /** Show every result for the trimmed text. */
  onSearch: (query: string) => void;
}

export function SearchBox({ initialQuery, genre, onSearch }: SearchBoxProps) {
  const [query, setQuery] = useState(initialQuery);
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const inputRef = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();
  const baseId = useId();
  const listId = `${baseId}-list`;
  const optionId = (index: number) => `${baseId}-option-${index}`;

  // `query` drives the input; `debounced` only drives the lookup, and only
  // while the list may be shown.
  const debounced = useDebouncedValue(query, DEBOUNCE_MS);
  const { items, loading, settled, failed } = useSuggestions(open ? debounced : "", genre);

  const showList =
    open && query.trim().length >= MIN_QUERY_LENGTH && (items.length > 0 || loading || settled);
  // The list ends with a "see all results" row when it has any suggestion.
  const optionCount = items.length > 0 ? items.length + 1 : 0;
  // Suggestions can shrink under a highlighted row; never point past the end.
  const active = activeIndex < optionCount ? activeIndex : -1;

  const close = () => {
    setOpen(false);
    setActiveIndex(-1);
  };

  const pick = (track: TrackSuggestion) => {
    navigate(generatePath(PATHS.track, { id: track.id }));
  };

  const search = () => {
    close();
    inputRef.current?.blur();
    onSearch(query.trim());
  };

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        inputRef.current?.focus();
        inputRef.current?.select();
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, []);

  const handleInputKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
    switch (event.key) {
      case "ArrowDown":
      case "ArrowUp": {
        if (optionCount === 0) return;
        event.preventDefault();
        setOpen(true);
        const down = event.key === "ArrowDown";
        const n = optionCount;
        // From "nothing selected": Down goes to the first row, Up to the last.
        setActiveIndex(active === -1 ? (down ? 0 : n - 1) : (active + (down ? 1 : -1) + n) % n);
        return;
      }
      case "Enter":
        // Without a highlighted track, the form submits and shows all results.
        if (showList && active >= 0 && active < items.length) {
          event.preventDefault();
          pick(items[active]);
        }
        return;
      case "Escape":
        close();
        return;
    }
  };

  return (
    <div className="relative w-full">
      <form
        role="search"
        className="flex h-[52px] w-full items-center gap-2 rounded-xl border border-border bg-background px-4 shadow-sm transition-all focus-within:ring-2 focus-within:ring-ring"
        onSubmit={(event) => {
          event.preventDefault();
          search();
        }}
      >
        <Search aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />

        <input
          ref={inputRef}
          role="combobox"
          aria-label="Search track or artist"
          aria-autocomplete="list"
          aria-expanded={showList}
          aria-controls={showList ? listId : undefined}
          aria-activedescendant={showList && active >= 0 ? optionId(active) : undefined}
          autoComplete="off"
          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
          placeholder={
            genre ? `Search within ${genreLabel(genre)}...` : "Search track or artist..."
          }
          spellCheck={false}
          maxLength={100}
          type="text"
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setOpen(true);
            setActiveIndex(-1);
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setOpen(false)}
          onKeyDown={handleInputKeyDown}
        />

        <span className="hidden items-center rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground sm:inline-flex">
          ⌘K
        </span>

        <Button type="submit" className="h-[38px] shrink-0 gap-2">
          Search
          <ArrowRight aria-hidden="true" className="hidden size-4 sm:block" />
        </Button>
      </form>

      {showList && (
        <SuggestionList
          id={listId}
          items={items}
          query={query}
          activeIndex={active}
          loading={loading}
          settled={settled}
          failed={failed}
          onPick={pick}
          onSearchAll={search}
          optionId={optionId}
        />
      )}

      <p className="sr-only" role="status" aria-live="polite">
        {showList && settled && !failed ? `${items.length} suggestions available` : ""}
      </p>
    </div>
  );
}
