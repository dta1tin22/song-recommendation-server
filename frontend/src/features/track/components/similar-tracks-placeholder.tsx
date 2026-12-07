import { ListFilter, Waypoints } from "lucide-react";

export function SimilarTracksPlaceholder() {
  return (
    <section className="flex w-full flex-col overflow-hidden rounded-lg border border-border bg-background shadow-sm lg:min-h-0 lg:w-[58%]">
      <header className="flex h-12 shrink-0 items-center justify-between border-b border-border bg-muted/40 px-4">
        <div className="flex items-center gap-2">
          <span className="text-sm font-semibold text-foreground">Similar Tracks</span>
          <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
            —
          </span>
        </div>
        <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <ListFilter aria-hidden="true" className="size-3.5" />
          <span>Sort: Similarity</span>
        </div>
      </header>

      <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3 overflow-y-auto overscroll-contain px-6 py-16 text-center">
        <Waypoints aria-hidden="true" className="size-10 text-muted-foreground/50" />
        <p className="text-sm font-medium text-foreground">Similar tracks unavailable</p>
        <p className="max-w-sm text-sm text-muted-foreground">
          The current API contract has no similar-tracks operation yet. This panel will
          be wired up once the endpoint exists.
        </p>
      </div>

      <footer className="flex h-8 shrink-0 items-center justify-between border-t border-border bg-muted/40 px-4 font-mono text-[11px] text-muted-foreground">
        <span>PLACEHOLDER</span>
        <span>NO CONTRACT ENDPOINT</span>
      </footer>
    </section>
  );
}
