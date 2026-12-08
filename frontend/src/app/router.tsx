import { Navigate, Route, Routes, useLocation } from "react-router";

import { AccountPage } from "@/features/account";
import {
  AuthCallbackPage,
  ForgotPasswordPage,
  LoginPage,
  RequireAuth,
  RequirePasswordSet,
  ResetPasswordPage,
  SetPasswordPage,
  SignupPage,
  VerifyEmailPage,
} from "@/features/auth";
import { FavoritesPage } from "@/features/favorites";
import { GenresPage, SearchPage } from "@/features/search";
import { RandomTrackPage, TrackPage } from "@/features/track";

import { PATHS } from "./routes/paths";

/** Search moved to the home page; keep old links and their filters working. */
function LegacySearchRedirect() {
  const { search } = useLocation();
  return <Navigate to={{ pathname: PATHS.home, search }} replace />;
}

export function AppRouter() {
  return (
    <Routes>
      <Route element={<RequirePasswordSet />}>
        <Route path={PATHS.home} element={<SearchPage />} />
        <Route path={PATHS.login} element={<LoginPage />} />
        <Route path={PATHS.forgotPassword} element={<ForgotPasswordPage />} />
        <Route path={PATHS.resetPassword} element={<ResetPasswordPage />} />
        <Route path={PATHS.verifyEmail} element={<VerifyEmailPage />} />
        <Route path={PATHS.authCallback} element={<AuthCallbackPage />} />
        <Route path={PATHS.setPassword} element={<SetPasswordPage />} />
        <Route path={PATHS.signup} element={<SignupPage />} />
        <Route path={PATHS.search} element={<LegacySearchRedirect />} />
        <Route path={PATHS.genres} element={<GenresPage />} />
        <Route element={<RequireAuth />}>
          <Route path={PATHS.account} element={<AccountPage />} />
          <Route path={PATHS.favorites} element={<FavoritesPage />} />
        </Route>
        <Route path={PATHS.track} element={<TrackPage />} />
        <Route path={PATHS.random} element={<RandomTrackPage />} />
        <Route path="*" element={<Navigate to={PATHS.home} replace />} />
      </Route>
    </Routes>
  );
}
