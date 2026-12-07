export const PATHS = {
  home: "/",
  login: "/login",
  signup: "/signup",
  search: "/search",
  track: "/track/:id",
  // Redirects to a random track.
  random: "/random",
  account: "/account",
  forgotPassword: "/forgot-password",
  // Target of the emailed link: /reset-password?token=...
  resetPassword: "/reset-password",
  // Landing point for the API's Google callback: /auth/callback?code=...
  authCallback: "/auth/callback",
} as const;
