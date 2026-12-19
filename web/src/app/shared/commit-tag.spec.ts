import { formatTime } from './time-format';
import { commitTagFact, commitTagName, imageHashes, imageTitle, isCommitTag, splitCommitTags } from './commit-tag';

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
    expect(commitTagName(at)).toBe(`Commit tag of ${formatTime(at, { part: 'stamp' })}`);
    expect(commitTagName(null)).toBe('Commit tag');
    expect(commitTagFact('5a33731')).toEqual({ label: 'Commit tag', value: '5a33731', copyLabel: 'Copy commit tag' });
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
