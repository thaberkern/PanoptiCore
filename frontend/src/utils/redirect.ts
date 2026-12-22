/** Accepts only paths within the application, never the sign-in pages themselves. */
export function safeRedirect(raw: unknown, fallback: string): string {
  if (typeof raw !== "string" || !raw.startsWith("/") || /^\/[\\/]/.test(raw)) return fallback;
  return /^\/(login|password)\b/.test(raw) ? fallback : raw;
}
