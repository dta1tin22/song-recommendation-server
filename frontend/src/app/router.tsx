import { Navigate, Route, Routes } from "react-router";

import { AccountPage } from "@/features/account";
import { LoginPage, SignupPage } from "@/features/auth";
import { HomePage } from "@/features/home";
import { SearchPage } from "@/features/search";
import { TrackPage } from "@/features/track";

import { PATHS } from "./routes/paths";

export function AppRouter() {
  return (
    <Routes>
      <Route path={PATHS.home} element={<HomePage />} />
      <Route path={PATHS.login} element={<LoginPage />} />
      <Route path={PATHS.signup} element={<SignupPage />} />
      <Route path={PATHS.search} element={<SearchPage />} />
      <Route path={PATHS.track} element={<TrackPage />} />
      <Route path={PATHS.account} element={<AccountPage />} />
      <Route path="*" element={<Navigate to={PATHS.home} replace />} />
    </Routes>
  );
}
