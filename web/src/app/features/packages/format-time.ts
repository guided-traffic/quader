const UNITS: readonly (readonly [Intl.RelativeTimeFormatUnit, number])[] = [
  ['year', 365 * 86_400_000],
  ['month', 30 * 86_400_000],
  ['week', 7 * 86_400_000],
  ['day', 86_400_000],
  ['hour', 3_600_000],
  ['minute', 60_000],
];

/**
 * A point in time relative to now in the viewer's language: "4 minutes ago", "yesterday", "3 months ago", "in 29 days". It is the
 * one way the UI writes a time relative to now (Q-UI-431): a list's cell (with the absolute time as the `<time>` element's title,
 * `<quader-time-ago absolute="title">`) and a card's fact (with the absolute time in brackets) both read it. A time less than a
 * minute away reads "now". The locale is the one of the build (`LOCALE_ID`, or `$localize.locale`).
 */
export function relativeTime(iso: string, locale: string, now: number = Date.now()): string {
  const diff = Date.parse(iso) - now;
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  for (const [unit, ms] of UNITS) {
    if (Math.abs(diff) >= ms) return keptWithUnit(format, Math.trunc(diff / ms), unit);
  }
  return format.format(0, 'second');
}

/** A relative time whose count stands with its unit on one line (R-UI-045): "4 minutes ago" with a no-break space after the 4. */
function keptWithUnit(format: Intl.RelativeTimeFormat, value: number, unit: Intl.RelativeTimeFormatUnit): string {
  let afterCount = false;
  return format
    .formatToParts(value, unit)
    .map((part) => {
      const text = afterCount && part.type === 'literal' ? part.value.replace(/^ /, '\u00a0') : part.value;
      afterCount = part.type !== 'literal';
      return text;
    })
    .join('');
}

/** The largest count of each unit that `relativeTime` writes: 59 minutes, 23 hours, 6 days, 4 weeks, 12 months; a year's is open. */
const MOST: Readonly<Record<string, number>> = { year: 10, month: 12, week: 4, day: 6, hour: 23, minute: 59 };
const words = new Map<string, readonly string[]>();

/**
 * The wordings of `relativeTime` in a language that are the widest candidates: "now", and for each unit its largest count and the
 * words of one and two ("yesterday", "vorgestern"), before and after now. A list's column of times is at least as wide as the widest
 * of them, so its width does not follow the ages its rows show (Q-UI-1069): "now" and "59 minutes ago" make one layout.
 */
export function relativeTimeWords(locale: string): readonly string[] {
  const known = words.get(locale);
  if (known) return known;
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  const found = new Set<string>([format.format(0, 'second')]);
  for (const [unit] of UNITS) {
    for (const n of [1, 2, MOST[unit] ?? 1]) {
      found.add(keptWithUnit(format, -n, unit));
      found.add(keptWithUnit(format, n, unit));
    }
  }
  const list = [...found];
  words.set(locale, list);
  return list;
}
