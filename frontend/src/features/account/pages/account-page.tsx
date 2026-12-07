import { useAuth } from "@/features/auth/auth-context";

import { ConnectedAppsCard } from "../components/connected-apps-card";
import { ProfileSecurityCard } from "../components/profile-security-card";

export function AccountPage() {
  const { user } = useAuth();

  return (
    <div className="mx-auto w-full max-w-[840px] px-6 py-10">
      <header className="mb-8 flex flex-col gap-2 border-b border-border pb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">
          User Account
        </h1>
        {user ? (
          <p className="text-sm text-muted-foreground">
            <span className="font-medium text-foreground">{user.username}</span>
            {" · "}
            {user.email}
          </p>
        ) : null}
      </header>

      <div className="flex flex-col gap-6">
        <ProfileSecurityCard />
        <ConnectedAppsCard />
      </div>
    </div>
  );
}
