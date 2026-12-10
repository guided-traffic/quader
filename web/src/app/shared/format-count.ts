/** The locale of the build: the one `$localize` was compiled for, English where the build has none. */
export function buildLocale(): string {
  return (typeof $localize !== 'undefined' && $localize.locale) || 'en-US';
}

/**
 * A count grouped as the reader's language groups it: "1,240" in English, "1.240" in German (R-API-015, Q-UI-1885). Every count the UI
 * prints of a job, of the downloads queue or of a bulk goes through it, never a raw number. The locale is the build's unless given.
 */
export function formatCount(n: number, locale: string = buildLocale()): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 0 }).format(n);
}
