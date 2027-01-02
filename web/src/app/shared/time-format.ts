import { signal } from '@angular/core';

/**
 * The one formatter of an absolute time in both applications (R-UI-250): every date and time a screen shows goes through
 * [formatTime], or through the pipe `time` of `time-pipe.ts`, which calls it. Nothing else in `web/src` formats a time: no
 * `DatePipe`, no `| date`, no `formatDate`, no `Intl.DateTimeFormat`, no `toLocale(Date|Time)String`; `scripts/time-format-rule.mjs`
 * refuses them (Q-UI-1562). A time relative to now ("4 minutes ago") is `relativeTime` of `features/packages/format-time.ts`, and its
 * absolute time comes from here.
 *
 * The form is the reader's choice (Q-UI-1560): their preference, else the installation's default, else the factory default, the
 * owner's `26.11.2026 21:39:22 (Thu.)`. [timeFormat] holds the form in force; the main application's `PreferencesStore` sets it, the
 * Bastion's application the installation's default its state names (`BastionStateStore`, Q-UI-1467, which revised Q-UI-1565). Times
 * stand in the browser's zone unless a caller names one.
 */

/** The forms a reader can choose, in the order the choice offers them (Q-UI-1561). */
export const TIME_FORMATS = ['dmy-weekday', 'dmy', 'iso', 'dmy-slash', 'mdy', 'locale'] as const;
export type TimeFormat = (typeof TIME_FORMATS)[number];

/** The factory default, the owner's form (2026-11-26): day, month, year with dots, the 24-hour time with seconds, the weekday. */
export const FACTORY_TIME_FORMAT: TimeFormat = 'dmy-weekday';

/**
 * What of a time a place shows:
 *  - `datetime`: the date and the time of day (the default);
 *  - `date`: the date alone, `26.11.2026 (Thu.)`;
 *  - `time`: the time of day alone, `21:39:22`, where the day is clear from the place (a row of today, the day's heading above);
 *  - `zoned`: the date and the time with the zone's name, `26.11.2026 21:39:22 (Thu.) UTC`, where the place says which zone it shows
 *    (the audit log);
 *  - `minutes`: the time of day without seconds, `21:39`: the axis of a chart, whose ticks lie minutes apart (Q-UI-1563);
 *  - `stamp`: the date and the time of day to the minute, no weekday, `26.11.2026 21:39`: a time that stands as a short label in a
 *    line of its own, the "As of" of the Bastion's footer (owner, 2026-12-02: "ohne Wochentag, ohne Sekunde"). A time of the reader's
 *    today is "Today" and the time instead (owner, the same day: "Wenn das Datum der heutige Tag ist, dann soll dort besser: Heute
 *    8:49Uhr stehen"): `Heute 8:49 Uhr`, `Today 08:49`, `Today 8:49 AM` ([stampOf]).
 */
export type TimePart = 'datetime' | 'date' | 'time' | 'zoned' | 'minutes' | 'stamp';

/** The form in force. A signal, so that a template and a computed value that format a time follow a change of the choice at once. */
export const timeFormat = signal<TimeFormat>(FACTORY_TIME_FORMAT);

/** Whether a value is one of the forms; a stored value the build does not know is not applied. */
export function isTimeFormat(value: unknown): value is TimeFormat {
  return typeof value === 'string' && (TIME_FORMATS as readonly string[]).includes(value);
}

/** The language of the build: the one `$localize` was compiled for, English where the build has none. */
function buildLocale(): string {
  return (typeof $localize !== 'undefined' && $localize.locale) || 'en-US';
}

const cache = new Map<string, Intl.DateTimeFormat>();
/** One `Intl.DateTimeFormat` per locale, zone and options: a list of a hundred rows builds it once. */
function intl(locale: string, zone: string | undefined, options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = `${locale}|${zone ?? ''}|${JSON.stringify(options)}`;
  let f = cache.get(key);
  if (!f) {
    f = new Intl.DateTimeFormat(locale, { ...options, timeZone: zone });
    cache.set(key, f);
  }
  return f;
}

interface Fields {
  readonly year: string;
  readonly month: string;
  readonly day: string;
  readonly hour: string;
  readonly minute: string;
  readonly second: string;
}

/** The numbers of the date and the 24-hour time in the zone, each with its leading zero. */
function fields(at: Date, zone: string | undefined): Fields {
  const parts = intl('en-US', zone, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(at);
  const get = (type: Intl.DateTimeFormatPartTypes): string => parts.find((p) => p.type === type)?.value ?? '';
  return { year: get('year'), month: get('month'), day: get('day'), hour: get('hour'), minute: get('minute'), second: get('second') };
}

/** The weekday's abbreviation in the reader's language with one dot: "Thu.", "Do.". */
function weekday(at: Date, zone: string | undefined, locale: string): string {
  return `${intl(locale, zone, { weekday: 'short' }).format(at).replace(/\.$/, '')}.`;
}

/** The American time of day: 12-hour, no leading zero, `AM` or `PM`; midnight is `12:00:00 AM`, noon `12:00:00 PM`. */
function americanTime(f: Fields, seconds: boolean): string {
  const h = Number(f.hour);
  const hour = h % 12 === 0 ? 12 : h % 12;
  return `${hour}:${f.minute}${seconds ? `:${f.second}` : ''} ${h < 12 ? 'AM' : 'PM'}`;
}

/** The zone's short name in the reader's language: "UTC", "GMT+1", "MEZ". */
function zoneName(at: Date, zone: string | undefined, locale: string): string {
  return intl(locale, zone, { timeZoneName: 'short' }).formatToParts(at).find((p) => p.type === 'timeZoneName')?.value ?? '';
}

/** The form's date. */
function dateOf(format: TimeFormat, f: Fields, at: Date, zone: string | undefined, locale: string): string {
  switch (format) {
    case 'iso':
      return `${f.year}-${f.month}-${f.day}`;
    case 'dmy-slash':
      return `${f.day}/${f.month}/${f.year}`;
    case 'mdy':
      return `${f.month}/${f.day}/${f.year}`;
    case 'locale':
      return intl(locale, zone, { dateStyle: 'medium' }).format(at);
    default:
      return `${f.day}.${f.month}.${f.year}`;
  }
}

/** The form's time of day. */
function timeOf(format: TimeFormat, f: Fields, at: Date, zone: string | undefined, locale: string, seconds: boolean): string {
  if (format === 'mdy') return americanTime(f, seconds);
  if (format === 'locale') return intl(locale, zone, { timeStyle: seconds ? 'medium' : 'short' }).format(at);
  return `${f.hour}:${f.minute}${seconds ? `:${f.second}` : ''}`;
}

export interface TimeOptions {
  /** What of the time the place shows; `datetime` by default. */
  readonly part?: TimePart;
  /** The zone (an IANA name such as `UTC`); the browser's by default. */
  readonly zone?: string;
  /** The form; the one in force ([timeFormat]) by default. */
  readonly format?: TimeFormat;
  /** The reader's language; the build's by default. */
  readonly locale?: string;
  /**
   * The time it is now, in milliseconds, for `stamp`'s "Today"; the clock's by default. A view that shows a `stamp` while the day may
   * change passes the `now` its live reads set (R-UI-213), so that "Today" turns into the date after midnight without a reload.
   */
  readonly now?: number;
  /**
   * Whether the `stamp` stands inside a sentence, after other words ("Commit tag from today 08:49"): today's word in lower case. A stamp
   * that opens its line or cell keeps the capital (Q-UI-2418). A caller that knows the words before the stamp passes them to
   * [followsWords], or writes its sentence with [stampSentence], so that each language decides for its own sentence (Q-UI-2419).
   */
  readonly inSentence?: boolean;
}

/**
 * Whether a stamp after `words` stands inside a sentence (Q-UI-2419): after a word or a comma ("Commit from", "As of", "Upload files,").
 * A stamp that opens its line or cell (no words), or stands after a colon or a separator ("Stand:", "Einmal:", "·"), keeps today's
 * capital. The words are the reader's language's, a translation's text before the stamp, so English "As of today 8:49 AM" and German
 * "Stand: Heute 8:49 Uhr" each read right.
 */
export function followsWords(words: string): boolean {
  return /[\p{L}\p{N},]$/u.test(words.trimEnd());
}

/** The mark of a stamp while its sentence is split: a character no translation holds. */
const STAMP = '\u0000';

/** A sentence that holds a stamp in its parts: the words before it, the stamp ('' where the time is empty or unreadable), the words after. */
export interface StampParts {
  readonly before: string;
  readonly stamp: string;
  readonly after: string;
}

/**
 * A sentence that holds the `stamp` of a time in its parts (Q-UI-2419): `sentence` writes it with the mark of the stamp in its place, and
 * today's word is lower case where the sentence's words come before it ([followsWords]). A view that writes the stamp as a `<time>` of
 * its own takes the parts; a sentence without the mark is `before` alone. `sentence` chooses its words by [isToday] where the language
 * needs it (German "Commit vom 19.12.2026", "Commit von heute"), with the same `now`.
 */
export function stampParts(
  value: string | number | Date | null | undefined,
  sentence: (stamp: string) => string,
  options: Pick<TimeOptions, 'format' | 'locale' | 'zone' | 'now'> = {},
): StampParts {
  const text = sentence(STAMP);
  const i = text.indexOf(STAMP);
  if (i < 0) return { before: text, stamp: '', after: '' };
  const before = text.slice(0, i);
  const stamp = formatTime(value, { ...options, part: 'stamp', inSentence: followsWords(before) });
  return { before, stamp, after: text.slice(i + STAMP.length) };
}

/** A sentence that holds the `stamp` of a time as one text ([stampParts]): a title, a badge, a cell. */
export function stampSentence(
  value: string | number | Date | null | undefined,
  sentence: (stamp: string) => string,
  options: Pick<TimeOptions, 'format' | 'locale' | 'zone' | 'now'> = {},
): string {
  const p = stampParts(value, sentence, options);
  return p.before + p.stamp + p.after;
}

/** The calendar day of a time in the zone, `2026-11-26`: what "today" compares and a relative time counts. */
export function dayOf(at: Date, zone: string | undefined): string {
  const f = fields(at, zone);
  return `${f.year}-${f.month}-${f.day}`;
}

/**
 * Whether a time lies on the reader's today (the calendar day in the zone, the browser's by default): the day whose `stamp` is today's
 * word and the time. A sentence that holds a stamp chooses its words by it, as German writes "vom 19.12.2026" but "von heute"
 * (Q-UI-2418). An empty or unreadable value is not today.
 */
export function isToday(
  value: string | number | Date | null | undefined,
  options: Pick<TimeOptions, 'zone' | 'now'> = {},
): boolean {
  if (value === null || value === undefined || value === '') return false;
  const at = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(at.getTime())) return false;
  return dayOf(at, options.zone) === dayOf(new Date(options.now ?? Date.now()), options.zone);
}

/** Whether a form writes the time of day in 12 hours: the American one, and the language's own where its language does. */
function twelveHours(format: TimeFormat, locale: string, zone: string | undefined): boolean {
  if (format === 'mdy') return true;
  return format === 'locale' && intl(locale, zone, { hour: 'numeric' }).resolvedOptions().hourCycle?.startsWith('h1') === true;
}

/**
 * The `stamp` of a time: on the reader's today (the calendar day in the zone, the browser's by default) the language's word for today
 * with a capital, in lower case inside a sentence, and the time of day, in German with "Uhr" after a no-break space and the hour without
 * its leading zero ("Heute 8:49 Uhr", as German writes a time of day in running text), in 12 hours where the form writes them ("Today
 * 8:49 AM"), else as the form writes it ("Today 08:49"); any other day the date and the time to the minute.
 */
function stampOf(
  at: Date,
  f: Fields,
  format: TimeFormat,
  locale: string,
  zone: string | undefined,
  now: number,
  inSentence: boolean,
): string {
  if (!isToday(at, { zone, now })) {
    if (format === 'locale') return intl(locale, zone, { dateStyle: 'medium', timeStyle: 'short' }).format(at);
    return `${dateOf(format, f, at, zone, locale)} ${timeOf(format, f, at, zone, locale, false)}`;
  }
  const word = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(0, 'day');
  const first = word.charAt(0);
  const today = (inSentence ? first.toLocaleLowerCase(locale) : first.toLocaleUpperCase(locale)) + word.slice(1);
  if (twelveHours(format, locale, zone)) return `${today} ${americanTime(f, false)}`;
  if (locale.toLowerCase().startsWith('de')) return `${today} ${Number(f.hour)}:${f.minute}\u00a0Uhr`;
  return `${today} ${f.hour}:${f.minute}`;
}

/**
 * The widest candidates of a `stamp` in the form and language (Q-UI-2145): today's form, with the capital and inside a sentence, and a
 * day's, of the 28th of every month of the year of `now`, at 12:58 and at 23:58 in the browser's zone. A list's column of stamps is at
 * least as wide as the widest of them, so its form does not change at midnight, when "Today 23:49" of the day before turns into
 * "14.12.2026 23:49".
 */
export function stampWords(options: Pick<TimeOptions, 'format' | 'locale' | 'now'> = {}): readonly string[] {
  const year = new Date(options.now ?? Date.now()).getFullYear();
  const found = new Set<string>();
  for (let month = 0; month < 12; month++) {
    for (const hour of [12, 23]) {
      const at = new Date(year, month, 28, hour, 58);
      found.add(formatTime(at, { ...options, part: 'stamp', now: at.getTime() }));
      found.add(formatTime(at, { ...options, part: 'stamp', now: at.getTime(), inSentence: true }));
      found.add(formatTime(at, { ...options, part: 'stamp', now: 0 }));
    }
  }
  return [...found];
}

/**
 * Whether a text is the `stamp` of a time in the form and language, today's form (with the capital or inside a sentence, Q-UI-2419) or a
 * day's: a list's cell that holds one makes its column a column of stamps (Q-UI-2145).
 */
export function isStamp(text: string, at: string | number | Date, options: Pick<TimeOptions, 'format' | 'locale'> = {}): boolean {
  const moment = new Date(at).getTime();
  if (Number.isNaN(moment)) return false;
  const forms = [false, true].flatMap((inSentence) =>
    [moment, 0].map((now) => formatTime(moment, { ...options, part: 'stamp', now, inSentence })),
  );
  return forms.includes(text);
}

/**
 * A time as the reader chose to read it: `26.11.2026 21:39:22 (Thu.)` in the factory default. A value is an RFC 3339 text, a
 * number of milliseconds or a `Date`; an empty or unreadable value is the empty text, as a place without the time shows nothing.
 */
export function formatTime(value: string | number | Date | null | undefined, options: TimeOptions = {}): string {
  if (value === null || value === undefined || value === '') return '';
  const at = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(at.getTime())) return '';
  const part = options.part ?? 'datetime';
  const format = options.format ?? timeFormat();
  const locale = options.locale ?? buildLocale();
  const zone = options.zone;
  const f = fields(at, zone);
  if (part === 'time' || part === 'minutes') return timeOf(format, f, at, zone, locale, part === 'time');
  if (part === 'stamp') return stampOf(at, f, format, locale, zone, options.now ?? Date.now(), options.inSentence === true);
  if (format === 'locale' && part !== 'date') {
    const text = intl(locale, zone, { dateStyle: 'medium', timeStyle: 'medium' }).format(at);
    return part === 'zoned' ? `${text} ${zoneName(at, zone, locale)}` : text;
  }
  const date = dateOf(format, f, at, zone, locale);
  const day = format === 'dmy-weekday' ? ` (${weekday(at, zone, locale)})` : '';
  if (part === 'date') return `${date}${day}`;
  const text = `${date} ${timeOf(format, f, at, zone, locale, true)}${day}`;
  return part === 'zoned' ? `${text} ${zoneName(at, zone, locale)}` : text;
}
