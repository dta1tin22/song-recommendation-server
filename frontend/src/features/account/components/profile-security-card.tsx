import { BadgeCheck } from "lucide-react";

import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-context";

/**
 * Account timestamps are displayed in UTC+7 (WIB). `Asia/Jakarta` is used
 * instead of a fixed "+07:00" offset so the name is self-documenting; the zone
 * has no DST, so it is always UTC+7.
 */
const DISPLAY_TIME_ZONE = "Asia/Jakarta";

/** Formats the API's RFC3339 `created_at` as, e.g., "December 1, 2026". */
function formatJoinedSince(value: string | undefined): string {
  if (!value) return "—";

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";

  return date.toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: DISPLAY_TIME_ZONE,
  });
}

export function ProfileSecurityCard() {
  const { user } = useAuth();

  // The session snapshot is the only source of account data on the client.
  // Falls back to the email when username is somehow missing.
  const initials = (user?.username ?? user?.email ?? "?").slice(0, 2).toUpperCase();

  return (
    <section className="flex flex-col rounded-lg border border-border bg-background p-6 shadow-sm">
      <h2 className="border-b border-border pb-4 text-lg font-semibold tracking-tight text-foreground">
        Profile &amp; Security
      </h2>

      <div className="mt-6 flex flex-col gap-6">
        <div className="grid grid-cols-1 gap-6 md:grid-cols-12">
          <div className="flex flex-col items-center gap-3 md:col-span-3 md:items-start">
            <div className="relative flex size-20 items-center justify-center rounded-full border border-border bg-muted text-lg font-semibold tracking-wider text-foreground">
              {initials}
              <span className="absolute right-0 bottom-0 size-4 rounded-full border-2 border-background bg-primary" />
            </div>
            <Button type="button" variant="link" size="sm" className="h-auto p-0">
              Change Avatar
            </Button>
          </div>

          <div className="flex flex-col gap-4 md:col-span-9">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="flex flex-col gap-1.5">
                <label
                  className="text-xs font-medium tracking-wide text-muted-foreground uppercase"
                  htmlFor="account-username"
                >
                  Username
                </label>
                <input
                  id="account-username"
                  name="username"
                  type="text"
                  value={user?.username ?? ""}
                  readOnly
                  aria-readonly="true"
                  title="Username cannot be changed"
                  className="h-9 w-full cursor-not-allowed rounded-md border border-input bg-muted px-3 text-sm text-muted-foreground focus-visible:outline-none"
                />
              </div>

              <div className="flex flex-col gap-1.5">
                <label
                  className="text-xs font-medium tracking-wide text-muted-foreground uppercase"
                  htmlFor="account-email"
                >
                  Email Address
                </label>
                <div className="relative flex items-center">
                  <input
                    id="account-email"
                    name="email"
                    type="email"
                    value={user?.email ?? ""}
                    readOnly
                    aria-readonly="true"
                    title="Email cannot be changed"
                    className="h-9 w-full cursor-not-allowed rounded-md border border-input bg-muted px-3 pr-9 text-sm text-muted-foreground focus-visible:outline-none"
                  />
                  <BadgeCheck
                    aria-hidden="true"
                    className="absolute right-3 size-4 text-primary"
                  />
                </div>
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <label
                className="text-xs font-medium tracking-wide text-muted-foreground uppercase"
                htmlFor="account-joined-since"
              >
                Joined since
              </label>
              <input
                id="account-joined-since"
                name="joined-since"
                type="text"
                value={formatJoinedSince(user?.created_at)}
                readOnly
                aria-readonly="true"
                title="Join date cannot be changed"
                className="h-9 w-full cursor-not-allowed rounded-md border border-input bg-muted px-3 text-sm text-muted-foreground focus-visible:outline-none"
              />
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
