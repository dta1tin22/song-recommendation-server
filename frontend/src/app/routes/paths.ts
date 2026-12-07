export const PATHS = {
  home: "/",
  login: "/login",
  signup: "/signup",
  // Old address of the search results; redirects to home.
  search: "/search",
  genres: "/genres",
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
