import { Navigate, Outlet, useLocation } from "react-router";

import { PATHS } from "@/app/routes/paths";
import { useAuth } from "@/features/auth/auth-context";

/**
 * Route guard for pages that need a session.
 *
 * `loading` means a refresh token exists and the session restore is still in
 * flight: redirecting here would bounce a signed-in user to /login on every
 * hard refresh, so we render a placeholder instead.
 */
export function RequireAuth() {
  const { status } = useAuth();
  const location = useLocation();

  if (status === "loading") {
    return (
      <p role="status" aria-live="polite" className="sr-only">
        Restoring session…
      </p>
    );
  }

  if (status === "anonymous") {
    return <Navigate to={PATHS.login} replace state={{ from: location.pathname }} />;
  }

  return <Outlet />;
}
