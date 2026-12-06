import { BadgeCheck, LogOut, Pencil, Save } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-context";

export function ProfileSecurityCard() {
  const [displayName, setDisplayName] = useState("Alex Thorne");
  const [email, setEmail] = useState("alex.thorne@archive.audio");
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [isSigningOut, setIsSigningOut] = useState(false);

  const { signOut } = useAuth();
  const navigate = useNavigate();

  function handleSignOut() {
    if (isSigningOut) return;

    setIsSigningOut(true);
    // signOut clears local state synchronously; the revoke continues in the
    // background. Navigate immediately so RequireAuth never renders /account
    // as anonymous and bounces us to /login first.
    void signOut();
    navigate(PATHS.home, { replace: true });
  }

  return (
    <section className="flex flex-col rounded-lg border border-border bg-background p-6 shadow-sm">
      <h2 className="border-b border-border pb-4 text-lg font-semibold tracking-tight text-foreground">
        Profile &amp; Security
      </h2>

      <form
        className="mt-6 flex flex-col gap-6"
        onSubmit={(event) => event.preventDefault()}
      >
        <div className="grid grid-cols-1 gap-6 md:grid-cols-12">
          <div className="flex flex-col items-center gap-3 md:col-span-3 md:items-start">
            <div className="relative flex size-20 items-center justify-center rounded-full border border-border bg-muted text-lg font-semibold tracking-wider text-foreground">
              AT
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
                  htmlFor="account-display-name"
                >
                  Display Name
                </label>
                <div className="relative flex items-center">
                  <input
                    id="account-display-name"
                    name="name"
                    type="text"
                    value={displayName}
                    onChange={(event) => setDisplayName(event.target.value)}
                    className="h-9 w-full rounded-md border border-input bg-background px-3 pr-9 text-sm text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  />
                  <Pencil
                    aria-hidden="true"
                    className="absolute right-3 size-4 text-muted-foreground"
                  />
                </div>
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
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                    className="h-9 w-full rounded-md border border-input bg-background px-3 pr-9 text-sm text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  />
                  <BadgeCheck
                    aria-hidden="true"
                    className="absolute right-3 size-4 text-primary"
                  />
                </div>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 border-t border-border pt-4 sm:grid-cols-2">
              <div className="flex flex-col gap-1.5">
                <label
                  className="text-xs font-medium tracking-wide text-muted-foreground uppercase"
                  htmlFor="account-current-password"
                >
                  Current Password
                </label>
                <input
                  id="account-current-password"
                  name="current-password"
                  type="password"
                  autoComplete="current-password"
                  value={currentPassword}
                  onChange={(event) => setCurrentPassword(event.target.value)}
                  placeholder="••••••••"
                  className="h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                />
              </div>

              <div className="flex flex-col gap-1.5">
                <label
                  className="text-xs font-medium tracking-wide text-muted-foreground uppercase"
                  htmlFor="account-new-password"
                >
                  New Password
                </label>
                <input
                  id="account-new-password"
                  name="new-password"
                  type="password"
                  autoComplete="new-password"
                  value={newPassword}
                  onChange={(event) => setNewPassword(event.target.value)}
                  placeholder="••••••••"
                  className="h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                />
              </div>
            </div>
          </div>
        </div>

        <div className="mt-2 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
          <Button
            type="button"
            variant="link"
            size="sm"
            onClick={handleSignOut}
            disabled={isSigningOut}
            aria-live="polite"
            className="h-auto gap-1.5 p-0 text-muted-foreground hover:text-destructive"
          >
            <LogOut aria-hidden="true" className="size-4" />
            {isSigningOut ? "Signing out…" : "Sign Out of Cosine"}
          </Button>
          <Button type="submit" className="gap-2">
            <Save aria-hidden="true" className="size-4" />
            Save Changes
          </Button>
        </div>
      </form>
    </section>
  );
}
