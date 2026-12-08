import { BrowserRouter } from "react-router";

import { AppRouter } from "@/app/router";
import { BottomBar } from "@/components/layout/bottom-bar";
import { TopBar } from "@/components/layout/top-bar";
import { AvatarProvider } from "@/features/account/avatar-provider";
import { AuthProvider } from "@/features/auth/auth-provider";
import { FavoritesProvider } from "@/features/favorites/favorites-provider";

const App = () => {
  return (
    <AuthProvider>
      <AvatarProvider>
        <FavoritesProvider>
          <BrowserRouter useTransitions={false}>
            <TopBar />
            <main className="min-h-[calc(100vh-3.5rem)] bg-background pt-14">
              <AppRouter />
            </main>
            <BottomBar />
          </BrowserRouter>
        </FavoritesProvider>
      </AvatarProvider>
    </AuthProvider>
  );
};

export default App;
