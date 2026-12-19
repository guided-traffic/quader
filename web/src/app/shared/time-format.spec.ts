import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  FACTORY_TIME_FORMAT,
  TIME_FORMATS,
  TimeFormat,
  TimePart,
  followsWords,
  formatTime,
  isStamp,
  isTimeFormat,
  isToday,
  stampParts,
  stampSentence,
  stampWords,
  timeFormat,
} from './time-format';
import { timeFormatOptions } from './time-format-options';
import { TimePipe } from './time-pipe';

// The owner's example (2026-11-26, about 21:40 in Berlin): a Thursday.
const AT = '2026-11-26T20:39:22Z';
const BERLIN = 'Europe/Berlin';
const en = (format: TimeFormat, part?: TimePart): string =>
  formatTime(AT, { format, part, zone: BERLIN, locale: 'en-US' });
const de = (format: TimeFormat, part?: TimePart): string =>
  formatTime(AT, { format, part, zone: BERLIN, locale: 'de' });

describe('R-UI-250 one formatter writes every time in the form the reader chose', () => {
  afterEach(() => timeFormat.set(FACTORY_TIME_FORMAT));

  it("writes the owner's form by default: day, month, year with dots, the 24-hour time with seconds, the weekday with a dot", () => {
    expect(FACTORY_TIME_FORMAT).toBe('dmy-weekday');
    expect(formatTime(AT, { zone: BERLIN, locale: 'en-US' })).toBe('26.11.2026 21:39:22 (Thu.)');
    expect(formatTime(AT, { zone: BERLIN, locale: 'de' })).toBe('26.11.2026 21:39:22 (Do.)');
  });

  it('writes every form the choice offers, in both languages', () => {
    expect(TIME_FORMATS).toEqual(['dmy-weekday', 'dmy', 'iso', 'dmy-slash', 'mdy', 'locale']);
    expect(en('dmy')).toBe('26.11.2026 21:39:22');
    expect(en('iso')).toBe('2026-11-26 21:39:22');
    expect(en('dmy-slash')).toBe('26/11/2026 21:39:22');
    expect(en('mdy')).toBe('11/26/2026 9:39:22 PM');
    expect(en('locale').replace(/\s/g, ' ')).toBe('Nov 26, 2026, 9:39:22 PM');
    expect(de('dmy')).toBe('26.11.2026 21:39:22');
    expect(de('iso')).toBe('2026-11-26 21:39:22');
    expect(de('mdy')).toBe('11/26/2026 9:39:22 PM');
    expect(de('locale')).toBe('26.11.2026, 21:39:22');
  });

  it('writes a date without its time, and a time of day without its date', () => {
    expect(en('dmy-weekday', 'date')).toBe('26.11.2026 (Thu.)');
    expect(de('dmy-weekday', 'date')).toBe('26.11.2026 (Do.)');
    expect(en('iso', 'date')).toBe('2026-11-26');
    expect(en('mdy', 'date')).toBe('11/26/2026');
    expect(en('dmy-weekday', 'time')).toBe('21:39:22');
    expect(en('mdy', 'time')).toBe('9:39:22 PM');
    expect(en('dmy-weekday', 'minutes')).toBe('21:39');
  });

  it('writes the date and the time to the minute without the weekday, in every form', () => {
    expect(en('dmy-weekday', 'stamp')).toBe('26.11.2026 21:39');
    expect(de('dmy-weekday', 'stamp')).toBe('26.11.2026 21:39');
    expect(en('dmy', 'stamp')).toBe('26.11.2026 21:39');
    expect(en('iso', 'stamp')).toBe('2026-11-26 21:39');
    expect(en('dmy-slash', 'stamp')).toBe('26/11/2026 21:39');
    expect(en('mdy', 'stamp')).toBe('11/26/2026 9:39 PM');
    expect(en('locale', 'stamp').replace(/\s/g, ' ')).toBe('Nov 26, 2026, 9:39 PM');
    expect(de('locale', 'stamp')).toBe('26.11.2026, 21:39');
  });

  it("writes a time of the reader's today as Today and its time, by the language and the form's 12 or 24 hours", () => {
    // 08:49 in Berlin on 2 December 2026, read at noon of the same day (a fixed clock, the zone of the reader).
    const at = '2026-12-02T07:49:00Z';
    const noon = Date.parse('2026-12-02T11:00:00Z');
    const stamp = (format: TimeFormat, locale: string): string => formatTime(at, { part: 'stamp', format, locale, zone: BERLIN, now: noon });
    // German writes the hour without its leading zero and "Uhr" after a no-break space.
    expect(stamp('dmy-weekday', 'de')).toBe('Heute 8:49 Uhr');
    expect(stamp('iso', 'de')).toBe('Heute 8:49 Uhr');
    expect(stamp('locale', 'de')).toBe('Heute 8:49 Uhr');
    expect(stamp('dmy-weekday', 'en-US')).toBe('Today 08:49');
    expect(stamp('dmy-slash', 'en-US')).toBe('Today 08:49');
    expect(stamp('mdy', 'en-US')).toBe('Today 8:49 AM');
    expect(stamp('locale', 'en-US')).toBe('Today 8:49 AM');
    expect(stamp('mdy', 'de')).toBe('Heute 8:49 AM');
    // The full time stays the title's: the datetime part knows no "Today".
    expect(formatTime(at, { zone: BERLIN, locale: 'de', now: noon })).toBe('02.12.2026 08:49:00 (Mi.)');
  });

  it("turns Today into the date when the reader's day ends, and a time after midnight is today only from midnight on", () => {
    const stamp = (at: string, now: string, locale = 'de'): string =>
      formatTime(at, { part: 'stamp', format: 'dmy-weekday', locale, zone: BERLIN, now: Date.parse(now) });
    // 23:59 in Berlin on 2 December; Berlin's midnight is 23:00 UTC.
    expect(stamp('2026-12-02T22:59:00Z', '2026-12-02T22:59:30Z')).toBe('Heute 23:59 Uhr');
    expect(stamp('2026-12-02T22:59:00Z', '2026-12-02T23:00:30Z')).toBe('02.12.2026 23:59');
    expect(stamp('2026-12-02T22:59:00Z', '2026-12-02T23:00:30Z', 'en-US')).toBe('02.12.2026 23:59');
    // 00:01 on 3 December: the next day before midnight, today after it.
    expect(stamp('2026-12-02T23:01:00Z', '2026-12-02T22:59:30Z')).toBe('03.12.2026 00:01');
    expect(stamp('2026-12-02T23:01:00Z', '2026-12-02T23:02:00Z')).toBe('Heute 0:01 Uhr');
    expect(stamp('2026-12-02T23:01:00Z', '2026-12-02T23:02:00Z', 'en-US')).toBe('Today 00:01');
    // isToday answers the same day, and a stamp inside a sentence writes today's word in lower case (Q-UI-2418).
    expect(isToday('2026-12-02T22:59:00Z', { zone: BERLIN, now: Date.parse('2026-12-02T22:59:30Z') })).toBe(true);
    expect(isToday('2026-12-02T22:59:00Z', { zone: BERLIN, now: Date.parse('2026-12-02T23:00:30Z') })).toBe(false);
    expect(isToday('', { zone: BERLIN })).toBe(false);
    const inSentence = (locale: string): string =>
      formatTime('2026-12-02T23:01:00Z', { part: 'stamp', format: 'dmy-weekday', locale, zone: BERLIN, now: Date.parse('2026-12-02T23:02:00Z'), inSentence: true });
    expect([inSentence('de'), inSentence('en-US')]).toEqual(['heute 0:01\u00a0Uhr', 'today 00:01']);
  });

  it("R-UI-250 a stamp after the sentence's words writes today in lower case, after a colon or a separator or opening its line with the capital", () => {
    // 08:49 in Berlin on 2 December 2026, read at noon of the same day and three days later (Q-UI-2419).
    const at = '2026-12-02T07:49:00Z';
    const noon = Date.parse('2026-12-02T11:00:00Z');
    const later = Date.parse('2026-12-05T11:00:00Z');
    expect(['As of ', 'Next run', 'Upload files, ', 'Nächster Lauf ', 'Commit von '].map(followsWords)).toEqual([true, true, true, true, true]);
    expect(['', ' ', 'Stand:', 'Einmal: ', 'Done · ', '('].map(followsWords)).toEqual([false, false, false, false, false, false]);
    const say = (locale: string, now: number, sentence: (stamp: string) => string): string =>
      stampSentence(at, sentence, { format: 'dmy-weekday', locale, zone: BERLIN, now });
    expect(say('en-US', noon, (s) => `As of ${s}`)).toBe('As of today 08:49');
    expect(say('de', noon, (s) => `Stand: ${s}`)).toBe('Stand: Heute 8:49\u00a0Uhr');
    expect(say('de', noon, (s) => `Nächster Lauf ${s}`)).toBe('Nächster Lauf heute 8:49\u00a0Uhr');
    expect(say('en-US', noon, (s) => `${s}, kept`)).toBe('Today 08:49, kept');
    expect(say('en-US', later, (s) => `As of ${s}`)).toBe('As of 02.12.2026 08:49');
    // In parts for a view that writes the stamp as a `<time>` of its own; a sentence without the stamp is its words alone.
    expect(stampParts(at, (s) => `Upload files, ${s}`, { locale: 'en-US', zone: BERLIN, now: noon, format: 'iso' })).toEqual({
      before: 'Upload files, ',
      stamp: 'today 08:49',
      after: '',
    });
    expect(stampParts(at, () => 'Commit', { locale: 'en-US' })).toEqual({ before: 'Commit', stamp: '', after: '' });
  });

  it("R-UI-174 the widest stamps of a form are today's and a day's, which a column of stamps holds, and a stamp of either form is known", () => {
    // A column of stamps keeps one width across midnight (Q-UI-2145): its least is the widest of these, measured by the data table.
    const now = Date.parse('2026-12-15T00:05:00Z');
    const en = stampWords({ format: 'dmy-weekday', locale: 'en-US', now });
    expect(en).toEqual(expect.arrayContaining(['Today 12:58', 'today 23:58', '28.12.2026 23:58', '28.01.2026 12:58']));
    expect(en).toHaveLength(28);
    expect(stampWords({ format: 'dmy-weekday', locale: 'de', now })).toEqual(expect.arrayContaining(['Heute 23:58\u00a0Uhr', '28.09.2026 23:58']));
    expect(stampWords({ format: 'mdy', locale: 'en-US', now })).toEqual(expect.arrayContaining(['Today 12:58 PM', '12/28/2026 11:58 PM']));
    // A cell's text is a stamp in the form in force, today's or a day's, and no other part of a time is.
    const at = '2026-12-14T23:49:00Z';
    const options = { format: 'dmy-weekday', locale: 'en-US' } as const;
    expect(isStamp(formatTime(at, { ...options, part: 'stamp', now: Date.parse(at) }), at, options)).toBe(true);
    expect(isStamp(formatTime(at, { ...options, part: 'stamp', now: Date.parse(at), inSentence: true }), at, options)).toBe(true);
    expect(isStamp(formatTime(at, { ...options, part: 'stamp', now: Date.parse(at) + 2 * 86_400_000 }), at, options)).toBe(true);
    expect(isStamp(formatTime(at, { ...options, part: 'datetime' }), at, options)).toBe(false);
    expect(isStamp(formatTime(at, { ...options, part: 'minutes' }), at, options)).toBe(false);
    expect(isStamp('Today 23:49', 'not a time', options)).toBe(false);
  });

  it('writes midnight and noon in the American form as 12 AM and 12 PM', () => {
    const us = (iso: string): string => formatTime(iso, { format: 'mdy', zone: 'UTC', locale: 'en-US' });
    expect(us('2026-11-26T00:00:00Z')).toBe('11/26/2026 12:00:00 AM');
    expect(us('2026-11-26T12:00:00Z')).toBe('11/26/2026 12:00:00 PM');
    expect(us('2026-11-26T00:05:09Z')).toBe('11/26/2026 12:05:09 AM');
    expect(formatTime('2026-11-26T00:00:00Z', { format: 'dmy', zone: 'UTC' })).toBe('26.11.2026 00:00:00');
  });

  it("writes each weekday's abbreviation with one dot in the reader's language", () => {
    const days = Array.from({ length: 7 }, (_, i) => `2026-11-${String(23 + i).padStart(2, '0')}T12:00:00Z`);
    expect(days.map((d) => formatTime(d, { part: 'date', zone: 'UTC', locale: 'en-US' }).slice(-6))).toEqual([
      '(Mon.)',
      '(Tue.)',
      '(Wed.)',
      '(Thu.)',
      '(Fri.)',
      '(Sat.)',
      '(Sun.)',
    ]);
    expect(days.map((d) => formatTime(d, { part: 'date', zone: 'UTC', locale: 'de' }).slice(-5))).toEqual([
      '(Mo.)',
      '(Di.)',
      '(Mi.)',
      '(Do.)',
      '(Fr.)',
      '(Sa.)',
      '(So.)',
    ]);
  });

  it("names the zone where the place shows it, and writes nothing for no time", () => {
    expect(formatTime(AT, { part: 'zoned', zone: 'UTC', locale: 'en-US' })).toBe('26.11.2026 20:39:22 (Thu.) UTC');
    expect(formatTime(null)).toBe('');
    expect(formatTime(undefined)).toBe('');
    expect(formatTime('')).toBe('');
    expect(formatTime('not a time')).toBe('');
    expect(formatTime(Date.parse(AT), { zone: 'UTC' })).toBe('26.11.2026 20:39:22 (Thu.)');
  });

  it('follows the form in force, and knows only the forms it offers', () => {
    timeFormat.set('iso');
    expect(formatTime(AT, { zone: 'UTC' })).toBe('2026-11-26 20:39:22');
    expect(isTimeFormat('mdy')).toBe(true);
    expect(isTimeFormat('yyyy')).toBe(false);
    expect(isTimeFormat(null)).toBe(false);
  });

  it("offers every form in the choice with today's time as its example", () => {
    const options = timeFormatOptions(Date.parse(AT));
    expect(options.map((o) => o.value)).toEqual([...TIME_FORMATS]);
    expect(options[0]!.label).toMatch(/^26\.11\.2026 \d\d:39:22 \(Thu\.\) — With the weekday$/);
    expect(options[2]!.label).toMatch(/^2026-11-26 \d\d:39:22 — ISO 8601$/);
  });
});

@Component({
  imports: [TimePipe],
  template: `<time>{{ at() | time }}</time><span>{{ at() | time: 'date' : 'UTC' }}</span>`,
})
class Host {
  readonly at = signal<string | null>('2026-11-26T20:39:22Z');
}

describe('R-UI-250 the pipe time', () => {
  afterEach(() => timeFormat.set(FACTORY_TIME_FORMAT));

  it('writes the form in force and follows a change of it while the page stands', async () => {
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    expect(root.querySelector('span')!.textContent).toBe('26.11.2026 (Thu.)');
    timeFormat.set('iso');
    await fixture.whenStable();
    expect(root.querySelector('span')!.textContent).toBe('2026-11-26');
    fixture.componentInstance.at.set(null);
    await fixture.whenStable();
    expect(root.querySelector('time')!.textContent).toBe('');
  });
});
