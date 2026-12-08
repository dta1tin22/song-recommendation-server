import { CodeXml, MessageCircle, Send } from "lucide-react";

import { Button } from "@/components/ui/button";

const SOCIAL_LINKS = [
  { label: "GitHub", href: "https://github.com/dta122/song-recommendation-server", icon: CodeXml },
  { label: "X / Twitter", href: "https://x.com/vanh_1910", icon: Send },
  { label: "Facebook", href: "https://www.facebook.com/vietanh.nguyennang", icon: MessageCircle },
] as const;

export function BottomBar() {
  return (
    <footer className="w-full border-t border-border bg-background">
      <div className="mx-auto flex h-14 max-w-[920px] items-center justify-between px-4 sm:px-6">
        <span className="font-mono text-sm font-medium tracking-tight text-foreground">
          doujingraph
        </span>

        <div className="flex items-center gap-4">
          {SOCIAL_LINKS.map(({ label, href, icon: Icon }) => (
            <Button key={label} asChild variant="ghost" size="icon-sm">
              <a href={href} aria-label={label}>
                <Icon aria-hidden="true" className="size-4" />
              </a>
            </Button>
          ))}
        </div>
      </div>
    </footer>
  );
}
