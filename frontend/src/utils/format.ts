/** Localized date (`02.06.2026`, `06/02/2026`) for ISO dates and timestamps. */
export function formatDate(value: string | null | undefined, locale: string): string {
  if (!value) return "—";
  // Without a time, `new Date` assumes UTC and may shift the day.
  const date = new Date(/^\d{4}-\d{2}-\d{2}$/.test(value) ? `${value}T00:00:00` : value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString(locale, { year: "numeric", month: "2-digit", day: "2-digit" });
}
