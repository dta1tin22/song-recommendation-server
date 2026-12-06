import { BrowserRouter } from "react-router";

import { AppRouter } from "@/app/router";
import { BottomBar } from "@/components/layout/bottom-bar";
import { TopBar } from "@/components/layout/top-bar";
import { AuthProvider } from "@/features/auth/auth-provider";

const App = () => {
  return (
    <AuthProvider>
      <BrowserRouter useTransitions={false}>
        <TopBar />
        <main className="min-h-[calc(100vh-3.5rem)] bg-background pt-14">
          <AppRouter />
        </main>
        <BottomBar />
      </BrowserRouter>
    </AuthProvider>
  );
};

export default App;
