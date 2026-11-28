import { AudioLines, Disc3, MonitorPlay, Radio } from "lucide-react";

import { Button } from "@/components/ui/button";

const APPS = [
  { name: "Discogs", icon: Disc3 },
  { name: "Bandcamp", icon: Radio },
  { name: "YouTube", icon: MonitorPlay },
  { name: "SoundCloud", icon: AudioLines },
] as const;

export function ConnectedAppsCard() {
  return (
    <section className="flex flex-col rounded-lg border border-border bg-background p-6 shadow-sm">
      <h2 className="border-b border-border pb-4 text-lg font-semibold tracking-tight text-foreground">
        Connected Apps
      </h2>

      <ul className="flex flex-col divide-y divide-border">
        {APPS.map(({ name, icon: Icon }) => (
          <li key={name} className="flex items-center justify-between gap-4 py-3">
            <div className="flex min-w-0 items-center gap-3">
              <div className="flex size-9 shrink-0 items-center justify-center rounded border border-border bg-muted">
                <Icon aria-hidden="true" className="size-[18px] text-muted-foreground" />
              </div>
              <span className="truncate text-sm font-medium text-foreground">{name}</span>
              <span className="shrink-0 rounded border border-border bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                Not connected
              </span>
            </div>
            <Button type="button" variant="outline" size="sm">
              Connect
            </Button>
          </li>
        ))}
      </ul>
    </section>
  );
}
