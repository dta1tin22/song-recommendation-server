import { Code, Heart, History, KeyRound, Lock, LogOut, UserRound } from "lucide-react";
import { useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { DropdownMenu } from "radix-ui";

import { PATHS } from "@/app/routes/paths";
import { Button } from "@/components/ui/button";
import { useAvatar } from "@/features/account/avatar-context";
import { ChangePasswordDialog } from "@/features/account/components/change-password-dialog";
import { useAuth } from "@/features/auth/auth-context";
import { cn } from "@/lib/utils";

const MENU_ITEM_CLASS =
  "flex cursor-pointer select-none items-center gap-2 rounded-md px-2 py-1.5 text-sm text-popover-foreground outline-none transition-colors data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground";

const SIGN_OUT_ITEM_CLASS =
  "flex cursor-pointer select-none items-center gap-2 rounded-md px-2 py-1.5 text-sm text-destructive outline-none transition-colors data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[highlighted]:bg-destructive/10 data-[highlighted]:text-destructive";

const NAV_ITEMS = [
  { id: "genres", label: "Genres", to: PATHS.genres },
  { id: "random", label: "Random", to: PATHS.random },
] as const;

// Planned destinations, listed in the account menu but disabled until they exist.
const COMING_SOON_ITEMS = [
  { id: "history", label: "History", Icon: History },
  { id: "api", label: "API", Icon: Code },
] as const;

export function TopBar() {
  const { status, user, signOut } = useAuth();
  const { url: avatarUrl } = useAvatar();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const [isPasswordDialogOpen, setIsPasswordDialogOpen] = useState(false);

  function handleSignOut() {
    // signOut clears local state synchronously; the revoke continues in the
    // background. Navigate immediately so RequireAuth never renders /account
    // as anonymous and bounces us to /login first.
    void signOut();
    navigate(PATHS.home, { replace: true });
  }

  return (
    <header className="fixed top-0 left-0 right-0 z-50 w-full border-b border-border bg-background">
      <div className="mx-auto flex h-14 max-w-[920px] items-center justify-between px-3 sm:px-6">
        <div className="flex items-center gap-4">
          <Link
            to={PATHS.home}
            className="flex items-center gap-2 font-mono text-sm font-medium tracking-tight text-foreground transition-colors hover:text-primary"
          >
            <span>DoujinGraph</span>
            <span className="hidden font-mono text-xs text-muted-foreground sm:inline">v0.1-beta</span>
          </Link>
        </div>

        <div className="flex items-center gap-1 sm:gap-4">
          <nav aria-label="Main" className="flex items-center gap-1 sm:gap-4">
            {NAV_ITEMS.map((item) => {
              const isActive = item.to === pathname;

              return (
                <Button
                  key={item.id}
                  asChild
                  variant="ghost"
                  size="sm"
                  className={cn(
                    "max-sm:px-2",
                    isActive ? "text-primary font-semibold" : "text-muted-foreground",
                  )}
                >
                  <Link to={item.to} aria-current={isActive ? "page" : undefined}>
                    {item.label}
                  </Link>
                </Button>
              );
            })}
          </nav>

          <div className="hidden h-4 w-px bg-border sm:block" />

          {status === "authenticated" ? (
            <div className="flex items-center gap-2">
              <DropdownMenu.Root>
                <DropdownMenu.Trigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="rounded-full"
                    aria-label="Account menu"
                    title={user?.email}
                  >
                    {avatarUrl ? (
                      <img src={avatarUrl} alt="" className="size-7 rounded-full object-cover" />
                    ) : (
                      <UserRound aria-hidden="true" className="size-4" />
                    )}
                  </Button>
                </DropdownMenu.Trigger>

                <DropdownMenu.Portal>
                  <DropdownMenu.Content
                    align="end"
                    sideOffset={8}
                    className="z-50 min-w-[12rem] rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-lg"
                    // The change-password item opens a dialog; returning focus
                    // to the trigger here would steal it back from the dialog.
                    onCloseAutoFocus={(event) => event.preventDefault()}
                  >
                    <DropdownMenu.Item
                      className={MENU_ITEM_CLASS}
                      onSelect={() => navigate(PATHS.account)}
                    >
                      <UserRound
                        aria-hidden="true"
                        className="size-4 text-muted-foreground"
                      />
                      Profile
                    </DropdownMenu.Item>

                    <DropdownMenu.Item
                      className={MENU_ITEM_CLASS}
                      onSelect={() => navigate(PATHS.favorites)}
                    >
                      <Heart aria-hidden="true" className="size-4 text-muted-foreground" />
                      Favorites
                    </DropdownMenu.Item>

                    <DropdownMenu.Item
                      className={MENU_ITEM_CLASS}
                      onSelect={() => {
                        // Let the menu finish closing before the dialog opens,
                        // so the two focus/scroll locks never overlap.
                        window.setTimeout(() => setIsPasswordDialogOpen(true), 0);
                      }}
                    >
                      <KeyRound
                        aria-hidden="true"
                        className="size-4 text-muted-foreground"
                      />
                      Change Password
                      {user?.has_password === false ? (
                        <span className="ml-auto flex items-center gap-1 text-xs text-muted-foreground">
                          <Lock aria-hidden="true" className="size-3" />
                          Locked
                        </span>
                      ) : null}
                    </DropdownMenu.Item>

                    <DropdownMenu.Separator className="my-1 h-px bg-border" />

                    {COMING_SOON_ITEMS.map(({ id, label, Icon }) => (
                      <DropdownMenu.Item key={id} className={MENU_ITEM_CLASS} disabled>
                        <Icon aria-hidden="true" className="size-4 text-muted-foreground" />
                        {label}
                        <span className="ml-auto pl-3 text-xs text-muted-foreground">
                          Coming soon
                        </span>
                      </DropdownMenu.Item>
                    ))}

                    <DropdownMenu.Separator className="my-1 h-px bg-border" />

                    <DropdownMenu.Item
                      className={SIGN_OUT_ITEM_CLASS}
                      onSelect={handleSignOut}
                    >
                      <LogOut aria-hidden="true" className="size-4" />
                      Sign out
                    </DropdownMenu.Item>
                  </DropdownMenu.Content>
                </DropdownMenu.Portal>
              </DropdownMenu.Root>

              <ChangePasswordDialog
                open={isPasswordDialogOpen}
                onOpenChange={setIsPasswordDialogOpen}
              />
            </div>
          ) : status === "anonymous" ? (
            <Button asChild size="sm" className="max-sm:px-2">
              <Link to={PATHS.login}>Log In</Link>
            </Button>
          ) : (
            // Session restore in flight: reserve the same footprint so the
            // header does not jump when the state resolves.
            <div aria-hidden="true" className="size-8" />
          )}
        </div>
      </div>
    </header>
  );
}
