import { ArrowRight, Search } from "lucide-react";
import { useEffect, useId, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from "react";
import { useNavigate } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { SuggestionList, useDebouncedValue, useSuggestions } from "@/features/search";

const DEBOUNCE_MS = 200;
const MIN_QUERY_LENGTH = 2;

const SEEDS = [
  {
    id: "01",
    label: "Aphex Twin - Alberto Balsalm",
    value: "Aphex Twin - Alberto Balsalm [WARP LP66]",
  },
  {
    id: "02",
    label: "Boards of Canada - Roygbiv",
    value: "Boards of Canada - Roygbiv [WARP LP55]",
  },
  {
    id: "03",
    label: "Burial - Archangel",
    value: "Burial - Archangel [HDB002]",
  },
  {
    id: "04",
    label: "Basic Channel - Phylyps Trak",
    value: "Basic Channel - Phylyps Trak [BC-02]",
  },
] as const;

export function MainSearch() {
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const inputRef = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();
  const baseId = useId();
  const listId = `${baseId}-list`;
  const optionId = (index: number) => `${baseId}-option-${index}`;

  // `query` drives the input; `debounced` only drives the lookup.
  const debounced = useDebouncedValue(query, DEBOUNCE_MS);
  const { items, loading, settled } = useSuggestions(debounced);

  const showList =
    open && query.trim().length >= MIN_QUERY_LENGTH && (items.length > 0 || loading || settled);
  // Suggestions can shrink under a highlighted row; never point past the end.
  const active = activeIndex < items.length ? activeIndex : -1;

  const submit = (value: string) => {
    const trimmed = value.trim();
    if (!trimmed) return;
    navigate(`${PATHS.search}?q=${encodeURIComponent(trimmed)}`);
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

  const applySeed = (value: string) => {
    setQuery(value);
    setOpen(false);
    setActiveIndex(-1);
    inputRef.current?.focus();
  };

  const pick = (value: string) => {
    setQuery(value);
    setOpen(false);
    setActiveIndex(-1);
    submit(value);
  };

  const handleInputKeyDown = (event: ReactKeyboardEvent<HTMLInputElement>) => {
    switch (event.key) {
      case "ArrowDown":
      case "ArrowUp": {
        if (items.length === 0) return;
        event.preventDefault();
        setOpen(true);
        const down = event.key === "ArrowDown";
        const n = items.length;
        // From "nothing selected": Down goes to the first row, Up to the last.
        setActiveIndex(active === -1 ? (down ? 0 : n - 1) : (active + (down ? 1 : -1) + n) % n);
        return;
      }
      case "Enter":
        if (showList && active >= 0) {
          event.preventDefault();
          pick(items[active]);
        }
        return;
      case "Escape":
        setOpen(false);
        setActiveIndex(-1);
        return;
    }
  };

  return (
    <div className="w-full">
      <div className="relative">
      <form
        className="flex h-[52px] w-full items-center gap-2 rounded-xl border border-border bg-background px-4 shadow-sm transition-all focus-within:ring-2 focus-within:ring-ring"
        onSubmit={(event) => {
          event.preventDefault();
          submit(query);
        }}
      >
        <Search aria-hidden="true" className="size-5 shrink-0 text-muted-foreground" />

        <input
          ref={inputRef}
          role="combobox"
          aria-label="Search artist, track, or URL"
          aria-autocomplete="list"
          aria-expanded={showList}
          aria-controls={showList ? listId : undefined}
          aria-activedescendant={showList && active >= 0 ? optionId(active) : undefined}
          autoComplete="off"
          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
          placeholder="Search artist, track, or album..."
          spellCheck={false}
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
          <ArrowRight aria-hidden="true" className="size-4" />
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
          onPick={pick}
          optionId={optionId}
        />
      )}

      <p className="sr-only" role="status" aria-live="polite">
        {showList && settled ? `${items.length} suggestions available` : ""}
      </p>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        {SEEDS.map((seed) => (
          <Button
            key={seed.id}
            type="button"
            variant="ghost"
            size="sm"
            className="h-auto gap-1.5 px-2 py-1 text-xs"
            onClick={() => applySeed(seed.value)}
          >
            <span className="font-mono text-muted-foreground">#{seed.id}</span>
            {seed.label}
          </Button>
        ))}
      </div>
    </div>
  );
}
