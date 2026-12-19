import { clearTranslations, loadTranslations } from '@angular/localize';
import { TIME_FORMATS, TimeFormat, formatTime } from './time-format';
import { commitTagFact, commitTagName, imageHashes, imageTitle, isCommitTag, splitCommitTags } from './commit-tag';

const BERLIN = 'Europe/Berlin';

describe("An image's tag that is a hash (R-UI-283, R-OCI-038)", () => {
  it('R-UI-283 a tag wholly of 7 to 64 lowercase hex digits with a digit and a letter is a commit tag; a name is not', () => {
    for (const tag of ['076e1794aa2de8bde4445d532c7910cebb94ab6a', '076e179', 'ab12'.repeat(16)]) expect(isCommitTag(tag), tag).toBe(true);
    for (const tag of ['076e17', `${'ab12'.repeat(16)}a`, '076E1794AA2DE8BD', '20261219', 'deadbeef', 'v1.6.0', 'sha-4f2a9c1', 'main-1a2b3c4', 'latest'])
      expect(isCommitTag(tag), tag).toBe(false);
  });

  it('R-UI-283 the tags split into the names and the commit tags, each in the order given', () => {
    const c1 = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
    const c2 = '5a33731';
    expect(splitCommitTags([c1, 'main', c2, 'latest'])).toEqual({ named: ['main', 'latest'], commits: [c1, c2] });
  });

  it('R-UI-283 a commit tag is named by its time, its hash a fact with its copy action', () => {
    const at = '2026-12-19T09:30:00Z';
    const day = Date.parse('2026-12-21T09:30:00Z');
    expect(commitTagName(at, { now: day })).toBe(`Commit tag from ${formatTime(at, { part: 'stamp', now: day })}`);
    expect(commitTagName(null)).toBe('Commit tag');
    expect(commitTagFact('5a33731')).toEqual({ label: 'Commit tag', value: '5a33731', copyLabel: 'Copy commit tag' });
  });

  it("R-UI-283 a commit tag's name reads as a sentence in every form of a time, today's in lower case after the words", () => {
    // 08:49 in Berlin on 2 December 2026, named the same day and three days later.
    const at = '2026-12-02T07:49:00Z';
    const today = Date.parse('2026-12-02T11:00:00Z');
    const later = Date.parse('2026-12-05T11:00:00Z');
    const name = (format: TimeFormat, locale: string, now: number): string => commitTagName(at, { format, locale, zone: BERLIN, now });
    const named = (locale: string, now: number): Record<TimeFormat, string> =>
      Object.fromEntries(TIME_FORMATS.map((f) => [f, name(f, locale, now)])) as Record<TimeFormat, string>;
    expect(named('en-US', today)).toEqual({
      'dmy-weekday': 'Commit tag from today 08:49',
      dmy: 'Commit tag from today 08:49',
      iso: 'Commit tag from today 08:49',
      'dmy-slash': 'Commit tag from today 08:49',
      mdy: 'Commit tag from today 8:49 AM',
      locale: 'Commit tag from today 8:49 AM',
    });
    expect(named('en-US', later)).toEqual({
      'dmy-weekday': 'Commit tag from 02.12.2026 08:49',
      dmy: 'Commit tag from 02.12.2026 08:49',
      iso: 'Commit tag from 2026-12-02 08:49',
      'dmy-slash': 'Commit tag from 02/12/2026 08:49',
      mdy: 'Commit tag from 12/02/2026 8:49 AM',
      locale: 'Commit tag from Dec 2, 2026, 8:49 AM',
    });
    // German: a time of today and a day's take different words ("von heute", "vom 02.12.2026"), so each has its own unit; here the units
    // are marked to show which one stands, their German words are messages.de.xlf's.
    loadTranslations({ 'pkg.commit-tag.today': 'TODAY {$today}', 'pkg.commit-tag.of': 'DAY {$date}' });
    try {
      expect(named('de', today)).toEqual({
        'dmy-weekday': 'TODAY heute 8:49\u00a0Uhr',
        dmy: 'TODAY heute 8:49\u00a0Uhr',
        iso: 'TODAY heute 8:49\u00a0Uhr',
        'dmy-slash': 'TODAY heute 8:49\u00a0Uhr',
        mdy: 'TODAY heute 8:49 AM',
        locale: 'TODAY heute 8:49\u00a0Uhr',
      });
      expect(named('de', later)).toEqual({
        'dmy-weekday': 'DAY 02.12.2026 08:49',
        dmy: 'DAY 02.12.2026 08:49',
        iso: 'DAY 2026-12-02 08:49',
        'dmy-slash': 'DAY 02/12/2026 08:49',
        mdy: 'DAY 12/02/2026 8:49 AM',
        locale: 'DAY 02.12.2026, 08:49',
      });
    } finally {
      clearTranslations();
    }
    // The stamp that opens its line keeps the capital.
    expect(formatTime(at, { part: 'stamp', locale: 'de', zone: BERLIN, now: today })).toBe('Heute 8:49\u00a0Uhr');
  });

  it("R-UI-283 an image's row is named by its first name, its digest and commit tags its checksums, one array per row", () => {
    const row = { version: '076e179', aliases: ['main', '5a33731'] };
    expect(imageTitle(row)).toBe('main');
    expect(imageTitle({ version: '076e179' })).toBe('Commit tag');
    const hashes = imageHashes(row, 'sha256:ab');
    expect(hashes.map((h) => [h.label, h.value])).toEqual([['Digest', 'sha256:ab'], ['Commit tag', '076e179'], ['Commit tag', '5a33731']]);
    expect(imageHashes(row, 'sha256:ab')).toBe(hashes);
  });
});
