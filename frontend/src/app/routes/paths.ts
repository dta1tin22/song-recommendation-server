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
  // ?tab=for-you shows the recommendations.
  favorites: "/favorites",
  forgotPassword: "/forgot-password",
  // Target of the emailed link: /reset-password?token=...
  resetPassword: "/reset-password",
  // Target of the emailed link: /verify-email?token=...
  verifyEmail: "/verify-email",
  // Where a Google account without a password is held until it sets one.
  setPassword: "/set-password",
  // Landing point for the API's Google callback: /auth/callback?code=...
  authCallback: "/auth/callback",
} as const;
