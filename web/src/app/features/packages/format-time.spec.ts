import { relativeTime, relativeTimeWords } from './format-time';

const NOW = '2026-11-12T14:00:00Z';
const now = Date.parse(NOW);
const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
/** The wording of a distance from now, its no-break space as a space. */
const words = (ms: number, locale: string, at = now, zone = 'UTC') => relativeTime(new Date(at + ms).toISOString(), locale, at, zone).replace(/\u00a0/g, ' ');

describe('A time relative to now', () => {
  // distance, then what lies ahead and behind in English and in German.
  it.each([
    [59_000, 'now', 'now', 'jetzt', 'jetzt'],
    [MINUTE, 'in 1 minute', '1 minute ago', 'in 1 Minute', 'vor 1 Minute'],
    [HOUR, 'in 1 hour', '1 hour ago', 'in 1 Stunde', 'vor 1 Stunde'],
    [DAY - MINUTE, 'in 23 hours', '23 hours ago', 'in 23 Stunden', 'vor 23 Stunden'],
    [DAY, 'tomorrow', 'yesterday', 'morgen', 'gestern'],
    [2 * DAY, 'in 2 days', '2 days ago', 'übermorgen', 'vorgestern'],
    [13 * DAY, 'in 13 days', '13 days ago', 'in 13 Tagen', 'vor 13 Tagen'],
    [14 * DAY, 'in 2 weeks', '2 weeks ago', 'in 2 Wochen', 'vor 2 Wochen'],
    [29 * DAY, 'in 4 weeks', '4 weeks ago', 'in 4 Wochen', 'vor 4 Wochen'],
    [30 * DAY, 'in 1 month', '1 month ago', 'in 1 Monat', 'vor 1 Monat'],
    [364 * DAY, 'in 12 months', '12 months ago', 'in 12 Monaten', 'vor 12 Monaten'],
    [365 * DAY, 'in 1 year', '1 year ago', 'in 1 Jahr', 'vor 1 Jahr'],
    [700 * DAY, 'in 1 year', '1 year ago', 'in 1 Jahr', 'vor 1 Jahr'],
    [730 * DAY, 'in 2 years', '2 years ago', 'in 2 Jahren', 'vor 2 Jahren'],
  ])('R-UI-103 a time %d ms away reads the same rule both ways, in English and in German', (ms, ahead, behind, voraus, zurueck) => {
    expect([words(ms, 'en'), words(-ms, 'en'), words(ms, 'de'), words(-ms, 'de')]).toEqual([ahead, behind, voraus, zurueck]);
  });

  it('R-UI-103 from 24 hours on the calendar days count, not the hours', () => {
    // 47 hours ago is the day before yesterday at 15:00, 13 days and 23 hours ahead the 14th day after today.
    expect([words(-47 * HOUR, 'en'), words(-47 * HOUR, 'de')]).toEqual(['2 days ago', 'vorgestern']);
    expect([words(14 * DAY - HOUR, 'en'), words(14 * DAY - HOUR, 'de')]).toEqual(['in 2 weeks', 'in 2 Wochen']);
    // 38 hours ago is still yesterday, at midnight.
    expect(words(-38 * HOUR, 'en')).toBe('yesterday');
    // The day is the zone's: 25 hours before 00:30 in Berlin lie on the day before yesterday there and on yesterday in UTC.
    const night = Date.parse('2026-11-12T23:30:00Z');
    expect([words(-25 * HOUR, 'en', night, 'Europe/Berlin'), words(-25 * HOUR, 'en', night, 'UTC')]).toEqual(['2 days ago', 'yesterday']);
  });

  it('R-UI-103 a change of the clock moves no day', () => {
    // Berlin sets the clock back on 25 October 2026 and forward on 28 March 2027; noon to noon is a whole number of days both times.
    const noon = (day: string, offset: string) => `${day}T12:00:00${offset}`;
    const between = (at: string, from: string) => relativeTime(at, 'en', Date.parse(from), 'Europe/Berlin').replace(/\u00a0/g, ' ');
    expect(between(noon('2026-10-24', '+02:00'), noon('2026-10-26', '+01:00'))).toBe('2 days ago');
    expect(between(noon('2026-10-31', '+01:00'), noon('2026-10-18', '+02:00'))).toBe('in 13 days');
    expect(between(noon('2027-03-29', '+02:00'), noon('2027-03-27', '+01:00'))).toBe('in 2 days');
    expect(between(noon('2027-04-03', '+02:00'), noon('2027-03-20', '+01:00'))).toBe('in 2 weeks');
    // 24 hours inside the day of 25 hours are one day, never none.
    expect(between('2026-10-25T23:30:00+01:00', '2026-10-25T00:30:00+02:00')).toBe('tomorrow');
  });

  it('R-UI-103 the words a column is made wide for hold every wording of a distance', () => {
    for (const locale of ['en', 'de']) {
      const widest = Math.max(...relativeTimeWords(locale).map((w) => w.length));
      for (let days = 1; days < 800; days++) {
        for (const ms of [days * DAY, -days * DAY]) expect(words(ms, locale).length).toBeLessThanOrEqual(widest);
      }
    }
  });
});
