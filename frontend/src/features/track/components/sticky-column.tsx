import { useLayoutEffect, useRef, useState } from "react";
import type { ReactNode } from "react";

// Resting position under the fixed 3.5rem top bar, and the margin kept below a
// column that is taller than the window.
const TOP_OFFSET_PX = 80;
const BOTTOM_GAP_PX = 24;

/**
 * Keeps its content on screen while the page scrolls, without a scrollbar of its
 * own. Content taller than the window scrolls with the page until its bottom
 * edge is visible and only then stays put, so none of it is unreachable.
 */
export function StickyColumn({ children }: { children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  const [top, setTop] = useState(TOP_OFFSET_PX);

  useLayoutEffect(() => {
    const column = ref.current;
    if (!column) {
      return;
    }

    const update = () => {
      setTop(Math.min(TOP_OFFSET_PX, window.innerHeight - column.offsetHeight - BOTTOM_GAP_PX));
    };

    // The height changes when the track and its cover art arrive.
    const observer = new ResizeObserver(update);
    observer.observe(column);
    window.addEventListener("resize", update);

    return () => {
      observer.disconnect();
      window.removeEventListener("resize", update);
    };
  }, []);

  return (
    <div ref={ref} className="w-full min-w-0 md:sticky md:w-[42%] md:shrink-0" style={{ top }}>
      {children}
    </div>
  );
}
