import { PackageVersionSummary } from '../../api/packages-api';
import { PageFetcher } from '../../api/pagination';
import { commitName, commitParts, latestName, newestCommitsFirst, refsOf, rowVersionName, summaryOf } from './commit-name';
import { clearTranslations, loadTranslations } from '@angular/localize';
import { formatTime } from '../../shared/time-format';
import { germanTranslations } from '../../testing/german';

describe('A Hugging Face commit is named as a person knows it, never by its hash (R-UI-283)', () => {
  const at = '2026-12-03T10:00:00Z';
  const stored = '2026-12-05T14:20:00Z';

  it('R-UI-283 a commit refs name now is named by them, branches before tags as the server lists them; a former ref is no name then', () => {
    expect(
      commitName(
        [
          { name: 'main', kind: 'branch' },
          { name: 'v1.0', kind: 'tag' },
        ],
        at,
        stored,
      ),
    ).toBe('main, v1.0');
    expect(commitName([{ name: 'quantized', kind: 'revision' }], null, null)).toBe('quantized');
  });

  it("R-HF-049 a commit a dataset's convert ref names is named by its convert, also once the ref moved on", () => {
    expect(commitName([{ name: 'refs/convert/parquet', kind: 'branch' }], at, stored)).toBe('parquet conversion');
    expect(commitName([{ name: 'refs/convert/parquet', kind: 'former' }], at, stored)).toBe('formerly parquet conversion');
    expect(commitName([{ name: 'refs/convert/', kind: 'branch' }], at, stored)).toBe('refs/convert/');
  });

  it("R-HF-014 a ref's name is shown in the order of its characters: the invisible ones that change it are left out", () => {
    const written = 'release\u202e-v1\u2069';
    for (const kind of ['branch', 'tag'] as const) expect(commitName([{ name: written, kind }], at, stored)).toBe('release-v1');
    expect(commitName([{ name: written, kind: 'former' }], at, stored)).toBe('formerly release-v1');
    expect(commitName([{ name: 'refs/convert/par\u200fquet', kind: 'branch' }], at, stored)).toBe('parquet conversion');
  });

  it('R-UI-283 a commit no ref names any more is named by the ref it was stored through', () => {
    expect(commitName([{ name: 'main', kind: 'former' }], at, stored)).toBe('formerly main');
  });

  it("R-UI-283 a commit a client named by its hash is named by the upstream's date, else by when the remote stored it", () => {
    expect(commitName([], at, stored)).toBe(`Commit from ${formatTime(at, { part: 'stamp' })}`);
    expect(commitName(undefined, null, stored)).toBe(`Commit stored ${formatTime(stored, { part: 'stamp' })}`);
    expect(commitName([], null, null)).toBe('Commit');
    for (const name of [commitName([], at, stored), commitName([], null, stored)]) expect(name).not.toMatch(/[0-9a-f]{12}/);
  });

  it('R-HF-037 R-UI-283 a local commit no branch or tag names is named by its summary and its date', () => {
    expect(commitName([], at, stored, 'Upload files')).toBe(`Upload files, ${formatTime(at, { part: 'stamp' })}`);
    expect(commitName([], null, stored, 'Upload files')).toBe('Upload files');
    expect(commitName([{ name: 'main', kind: 'branch' }], at, stored, 'Upload files')).toBe('main');
    expect(summaryOf({ summary: 'Upload files' })).toBe('Upload files');
    expect(summaryOf({ summary: 3 })).toBeNull();
  });

  it("R-UI-283 a commit of the reader's today reads as a sentence, today's word in lower case after the name's words, in English and German", () => {
    // Noon of 3 December 2026 in the browser's zone, the commit's time; read the same day and two days later (formats/huggingface.md Q-HF-183).
    const day = new Date(2026, 11, 3, 12, 0).getTime();
    const later = day + 2 * 86_400_000;
    const committed = new Date(2026, 11, 3, 10, 15).toISOString();
    const stamp = (now: number, inSentence = true): string => formatTime(committed, { part: 'stamp', now, inSentence });
    const name = (now: number, summary?: string, storedOnly = false): string => {
      const n = storedOnly ? commitParts([], null, committed, summary, now) : commitParts([], committed, stored, summary, now);
      return n.before + n.time + n.after;
    };
    expect([name(day), name(day, 'Upload files'), name(day, undefined, true)]).toEqual([
      `Commit from ${stamp(day)}`,
      `Upload files, ${stamp(day)}`,
      `Commit stored ${stamp(day)}`,
    ]);
    expect(stamp(day)).toMatch(/^today 10:15$/);
    expect(name(later)).toBe(`Commit from ${stamp(later)}`);
    expect(stamp(later)).toMatch(/^03\.12\.2026 10:15$/);
    // German: "Commit vom 03.12.2026" but "Commit von heute", so a time of today has its own unit; the build's German words.
    const lang = $localize as { locale?: string };
    const before = lang.locale;
    loadTranslations(germanTranslations());
    lang.locale = 'de';
    try {
      expect([name(day), name(later), name(day, 'Upload files'), name(day, undefined, true)]).toEqual([
        'Commit von heute 10:15\u00a0Uhr',
        'Commit vom 03.12.2026 10:15',
        'Upload files, heute 10:15\u00a0Uhr',
        'Commit gespeichert heute 10:15\u00a0Uhr',
      ]);
    } finally {
      lang.locale = before;
      clearTranslations();
    }
  });

  it('R-HF-037 R-UI-283 a name in its parts holds its time apart, so a list keeps it whole after a long summary', () => {
    const summary = 'Retrain the intent classifier on the support chats of the third quarter with the new labels for billing disputes';
    expect(commitParts([], at, stored, summary)).toEqual({ before: `${summary}, `, time: formatTime(at, { part: 'stamp' }), at, after: '' });
    expect(commitParts([], null, stored)).toEqual({ before: 'Commit stored ', time: formatTime(stored, { part: 'stamp' }), at: stored, after: '' });
    expect(commitParts([{ name: 'main', kind: 'branch' }], at, stored, summary)).toEqual({ before: 'main', time: '', at: '', after: '' });
    expect(commitName([], at, stored, summary)).toBe(`${summary}, ${formatTime(at, { part: 'stamp' })}`);
  });

  it("R-UI-283 the refs are read from a version's metadata", () => {
    const refs = refsOf({
      refs: [{ name: 'main', kind: 'branch' }, { name: 'v1', kind: 'tag' }, { name: 'x', kind: 'other' }, 'no ref'],
    });
    expect(refs).toEqual([
      { name: 'main', kind: 'branch' },
      { name: 'v1', kind: 'tag' },
    ]);
    expect(refsOf({})).toEqual([]);
  });

  it("R-UI-283 a model's latest commit in the lists is named by the package's latest refs; another format's latest as it is written", () => {
    const hash = 'a1ccdd569b8539aa8860f3d1203122b239d1ef2a';
    const updatedAt = stored;
    expect(latestName({ format: 'huggingface', latestVersion: hash, latestRefs: [{ name: 'main', kind: 'branch' }], updatedAt })).toBe('main');
    expect(latestName({ format: 'huggingface', latestVersion: hash, latestRefs: [], latestCommittedAt: at, updatedAt })).toBe(`Commit from ${formatTime(at, { part: 'stamp' })}`);
    expect(latestName({ format: 'npm', latestVersion: '1.4.0', updatedAt })).toBe('1.4.0');
  });

  it("R-UI-283 an image's latest tag that is a hash, or sha- and a hash, is named Commit tag; a name that holds a hash as it is written", () => {
    const updatedAt = stored;
    expect(latestName({ format: 'oci', latestVersion: '076e1794aa2de8bde4445d532c7910cebb94ab6a', updatedAt })).toBe('Commit tag');
    expect(latestName({ format: 'oci', latestVersion: 'sha-4f2a9c1', updatedAt })).toBe('Commit tag');
    expect(latestName({ format: 'oci', latestVersion: 'main-1a2b3c4', updatedAt })).toBe('main-1a2b3c4');
    expect(latestName({ format: 'generic', latestVersion: '076e1794aa2de8bd', updatedAt })).toBe('076e1794aa2de8bd');
  });

  it("R-UI-283 a row's version, the name of its commands' button, is a commit's name, an image's first tag that is a name or Commit tag", () => {
    const hash = 'a1ccdd569b8539aa8860f3d1203122b239d1ef2a';
    const row = { version: hash, publishedAt: stored };
    expect(rowVersionName('huggingface', { ...row, refs: [{ name: 'main', kind: 'branch' }] })).toBe('main');
    expect(rowVersionName('huggingface', { ...row, refs: [], committedAt: at })).toBe(`Commit from ${formatTime(at, { part: 'stamp' })}`);
    expect(rowVersionName('oci', { ...row, aliases: ['latest'] })).toBe('latest');
    expect(rowVersionName('oci', row)).toBe('Commit tag');
    expect(rowVersionName('oci', { ...row, version: '5.4.7' })).toBe('5.4.7');
    expect(rowVersionName('npm', { ...row, version: '1.4.0' })).toBe('1.4.0');
  });
});

describe("A model's newest commits by their date (formats/huggingface.md R-HF-014)", () => {
  const commit = (c: string, publishedAt: string, committedAt?: string): PackageVersionSummary => ({
    version: c.repeat(40),
    prerelease: false,
    publishedAt,
    arrivedBy: 'fetch',
    sizeBytes: 1,
    sizePartial: false,
    repositories: ['web/hf-remote'],
    downloadCount: 0,
    lastDownloadedAt: null,
    ...(committedAt ? { committedAt } : {}),
  });

  it('R-HF-014 R-UI-283 a list of the newest few reads every commit and pages them newest first by date, an undated one last, never by hash', async () => {
    // The server's order, the hashes': eeee… first, whose date is the oldest; dddd… has none.
    const server = [
      commit('e', '2026-11-09T00:00:00Z', '2026-10-20T12:00:00Z'),
      commit('d', '2026-11-10T00:00:00Z'),
      commit('c', '2026-11-02T00:00:00Z', '2026-11-01T16:00:00Z'),
      commit('b', '2026-11-08T00:00:00Z', '2026-11-07T09:30:00Z'),
      commit('a', '2026-11-03T00:00:00Z', '2026-11-03T00:00:00Z'),
    ];
    const asked: (string | null)[] = [];
    const fetch: PageFetcher<PackageVersionSummary> = async (cursor) => {
      asked.push(cursor);
      const from = cursor === null ? 0 : 3;
      return { items: server.slice(from, from + 3), nextCursor: from === 0 ? 'next' : null };
    };
    const newest = newestCommitsFirst(fetch);
    const first = await newest(null, 2);
    expect(first.items.map((v) => v.version[0])).toEqual(['b', 'a']);
    expect(first.nextCursor).not.toBeNull();
    // Every page of the server's list was read for it.
    expect(asked).toEqual([null, 'next']);
    const rest = await newest(first.nextCursor, 2);
    expect(rest.items.map((v) => v.version[0])).toEqual(['c', 'e']);
    const last = await newest(rest.nextCursor, 2);
    expect(last.items.map((v) => v.version[0])).toEqual(['d']);
    expect(last.nextCursor).toBeNull();
  });
});
