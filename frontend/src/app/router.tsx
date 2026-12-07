import { Navigate, Route, Routes } from "react-router";

import { AccountPage } from "@/features/account";
import {
  AuthCallbackPage,
  ForgotPasswordPage,
  LoginPage,
  RequireAuth,
  ResetPasswordPage,
  SignupPage,
} from "@/features/auth";
import { HomePage } from "@/features/home";
import { SearchPage } from "@/features/search";
import { RandomTrackPage, TrackPage } from "@/features/track";

import { PATHS } from "./routes/paths";

export function AppRouter() {
  return (
    <Routes>
      <Route path={PATHS.home} element={<HomePage />} />
      <Route path={PATHS.login} element={<LoginPage />} />
      <Route path={PATHS.forgotPassword} element={<ForgotPasswordPage />} />
      <Route path={PATHS.resetPassword} element={<ResetPasswordPage />} />
      <Route path={PATHS.authCallback} element={<AuthCallbackPage />} />
      <Route path={PATHS.signup} element={<SignupPage />} />
      <Route path={PATHS.search} element={<SearchPage />} />
      <Route element={<RequireAuth />}>
        <Route path={PATHS.account} element={<AccountPage />} />
      </Route>
      <Route path={PATHS.track} element={<TrackPage />} />
      <Route path={PATHS.random} element={<RandomTrackPage />} />
      <Route path="*" element={<Navigate to={PATHS.home} replace />} />
    </Routes>
  );
}
