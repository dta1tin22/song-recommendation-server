import { Navigate, Outlet, useLocation } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { useAuth } from "@/features/auth/auth-context";

/** Pages that work for a signed-in account that has no password yet. */
const OPEN_PATHS: string[] = [PATHS.setPassword, PATHS.authCallback, PATHS.resetPassword];

/**
 * Holds a Google account on /set-password until it has chosen its first
 * password. The API enforces the same rule (403 password_required).
 */
export function RequirePasswordSet() {
  const { user } = useAuth();
  const { pathname } = useLocation();

  if (user?.has_password === false && !OPEN_PATHS.includes(pathname)) {
    return <Navigate to={PATHS.setPassword} replace />;
  }

  return <Outlet />;
}
