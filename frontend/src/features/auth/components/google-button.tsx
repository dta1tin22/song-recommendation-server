/**
 * The Google button is a plain anchor, not a fetch or a router Link.
 *
 * The API answers with a 302 to accounts.google.com; the browser has to follow
 * that cross-site redirect for the consent screen to appear. An XHR would stop
 * at the redirect and the flow would never start.
 */
export function GoogleButton() {
  return (
    <a
      href="/api/v1/auth/google/login"
      className="flex h-10 w-full items-center justify-center gap-2.5 rounded-md border border-input bg-background text-sm font-medium text-foreground transition-colors hover:bg-accent hover:text-accent-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <GoogleMark />
      Continue with Google
    </a>
  );
}

function GoogleMark() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4">
      <path
        fill="#4285F4"
        d="M23.52 12.27c0-.85-.08-1.67-.22-2.45H12v4.63h6.46a5.52 5.52 0 0 1-2.4 3.62v3h3.88c2.27-2.09 3.58-5.17 3.58-8.8Z"
      />
      <path
        fill="#34A853"
        d="M12 24c3.24 0 5.96-1.07 7.94-2.93l-3.88-3a7.19 7.19 0 0 1-10.73-3.78H1.31v3.09A12 12 0 0 0 12 24Z"
      />
      <path
        fill="#FBBC05"
        d="M5.33 14.29a7.2 7.2 0 0 1 0-4.58V6.62H1.31a12 12 0 0 0 0 10.76l4.02-3.09Z"
      />
      <path
        fill="#EA4335"
        d="M12 4.75c1.77 0 3.35.61 4.6 1.8l3.44-3.44A11.97 11.97 0 0 0 12 0 12 12 0 0 0 1.31 6.62l4.02 3.09A7.19 7.19 0 0 1 12 4.75Z"
      />
    </svg>
  );
}
