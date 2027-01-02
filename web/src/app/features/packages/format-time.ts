import { dayOf } from '../../shared/time-format';

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** The units a distance from a fortnight on is written in, each with its days, cut to whole ones. */
const LONG: readonly (readonly [Intl.RelativeTimeFormatUnit, number])[] = [
  ['year', 365],
  ['month', 30],
  ['week', 7],
];

/** The days up to which a distance is written in days: a fortnight is two weeks. */
const MOST_DAYS = 13;

/**
 * A point in time relative to now in the viewer's language: "4 minutes ago", "yesterday", "in 13 days", "3 months ago". It is the
 * one way the UI writes a time relative to now (Q-UI-431): a list's cell (with the absolute time as the `<time>` element's title,
 * `<quader-time-ago absolute="title">`) and a card's fact (with the absolute time beside it) both read it. A time less than a
 * minute away reads "now". The locale is the one of the build (`LOCALE_ID`, or `$localize.locale`).
 *
 * Below 24 hours the distance is whole hours or minutes. From 24 hours on it is counted in calendar days of the zone, the browser's
 * unless a caller names one, and a day keeps the language's word ("yesterday", "vorgestern"). From 14 days on it is whole weeks, from 30
 * days months of 30 days and from 365 days years, always with the number ("1 month ago"): "last month" names a month of the calendar,
 * which a distance of 45 days need not be.
 */
export function relativeTime(iso: string, locale: string, now: number = Date.now(), zone?: string): string {
  const at = Date.parse(iso);
  const diff = at - now;
  const far = Math.abs(diff);
  const near = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  if (far < MINUTE) return near.format(0, 'second');
  if (far < HOUR) return keptWithUnit(near, Math.trunc(diff / MINUTE), 'minute');
  if (far < DAY) return keptWithUnit(near, Math.trunc(diff / HOUR), 'hour');
  // 24 hours are one day at least, also over the 25 hours of the day the clock is set back.
  const days = Math.max(1, Math.abs(calendarDay(at, zone) - calendarDay(now, zone)));
  const sign = Math.sign(diff);
  if (days > MOST_DAYS) {
    const counted = new Intl.RelativeTimeFormat(locale, { numeric: 'always' });
    for (const [unit, length] of LONG) {
      if (days >= length) return keptWithUnit(counted, sign * Math.trunc(days / length), unit);
    }
  }
  return keptWithUnit(near, sign * days, 'day');
}

/** The number of the calendar day a moment lies on in the zone: two days differ by one whatever the clock does between them. */
function calendarDay(at: number, zone: string | undefined): number {
  return Date.parse(dayOf(new Date(at), zone)) / DAY;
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

/** The largest count of each unit that `relativeTime` writes: 59 minutes, 23 hours, 13 days, 4 weeks, 12 months; a year's is open. */
const MOST: readonly (readonly [Intl.RelativeTimeFormatUnit, number, 'auto' | 'always'])[] = [
  ['year', 10, 'always'],
  ['month', 12, 'always'],
  ['week', 4, 'always'],
  ['day', MOST_DAYS, 'auto'],
  ['hour', 23, 'auto'],
  ['minute', 59, 'auto'],
];
const words = new Map<string, readonly string[]>();

/**
 * The wordings of `relativeTime` in a language that are the widest candidates: "now", and for each unit its largest count and the
 * words of one and two ("yesterday", "vorgestern"), before and after now. A list's column of times is at least as wide as the widest
 * of them, so its width does not follow the ages its rows show (Q-UI-1069): "now" and "59 minutes ago" make one layout.
 */
export function relativeTimeWords(locale: string): readonly string[] {
  const known = words.get(locale);
  if (known) return known;
  const found = new Set<string>([new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(0, 'second')]);
  for (const [unit, most, numeric] of MOST) {
    const format = new Intl.RelativeTimeFormat(locale, { numeric });
    for (const n of [1, 2, most]) {
      found.add(keptWithUnit(format, -n, unit));
      found.add(keptWithUnit(format, n, unit));
    }
  }
  const list = [...found];
  words.set(locale, list);
  return list;
}
