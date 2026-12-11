import { commitName, latestName, refsOf } from './commit-name';
import { formatTime } from '../../shared/time-format';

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

  it('R-UI-283 a commit no ref names any more is named by the ref it was stored through', () => {
    expect(commitName([{ name: 'main', kind: 'former' }], at, stored)).toBe('formerly main');
  });

  it("R-UI-283 a commit a client named by its hash is named by the upstream's date, else by when the remote stored it", () => {
    expect(commitName([], at, stored)).toBe(`Commit of ${formatTime(at, { part: 'stamp' })}`);
    expect(commitName(undefined, null, stored)).toBe(`Commit stored ${formatTime(stored, { part: 'stamp' })}`);
    expect(commitName([], null, null)).toBe('Commit');
    for (const name of [commitName([], at, stored), commitName([], null, stored)]) expect(name).not.toMatch(/[0-9a-f]{12}/);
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
    expect(latestName({ latestVersion: hash, latestRefs: [{ name: 'main', kind: 'branch' }], updatedAt })).toBe('main');
    expect(latestName({ latestVersion: hash, latestRefs: [], latestCommittedAt: at, updatedAt })).toBe(`Commit of ${formatTime(at, { part: 'stamp' })}`);
    expect(latestName({ latestVersion: '1.4.0', updatedAt })).toBe('1.4.0');
  });
});
