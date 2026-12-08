import { ConnectedAppsCard } from "../components/connected-apps-card";
import { ProfileSecurityCard } from "../components/profile-security-card";

export function AccountPage() {
  return (
    <div className="mx-auto w-full max-w-[840px] px-3 py-6 sm:px-6 sm:py-10">
      <header className="mb-8 border-b border-border pb-6">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">
          User Account
        </h1>
      </header>

      <div className="flex flex-col gap-6">
        <ProfileSecurityCard />
        <ConnectedAppsCard />
      </div>
    </div>
  );
}
