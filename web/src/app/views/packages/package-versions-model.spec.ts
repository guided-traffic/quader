import { PackageVersionSummary } from '../../api/packages-api';
import { commitName } from './commit-name';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { VulnerabilityGrade } from '../../api/vulnerabilities-api';
import {
  DEFAULT_COMMIT_SORT,
  DEFAULT_VERSION_SORT,
  distTagsOf,
  filterVersions,
  parseVersionSort,
  repositoriesDiffer,
  repositoryLabel,
  sortVersions,
  splitCommitBuilds,
  versionRows,
  versionSortParam,
} from './package-versions-model';
import { gradeSummaryText } from '../../shared/vulnerability/grade-words';
import { shownTags } from './image-tags';

const summary = (version: string, over: Partial<PackageVersionSummary> = {}): PackageVersionSummary => ({
  version,
  prerelease: version.includes('-'),
  publishedAt: '2026-11-01T00:00:00Z',
  arrivedBy: 'upload',
  sizeBytes: 100,
  sizePartial: false,
  repositories: ['web/npm-local'],
  downloadCount: 0,
  lastDownloadedAt: null,
  ...over,
});

/** In the server's version order, the highest first. */
const listed = [
  summary('3.0.0-rc.1', { publishedAt: '2026-11-10T00:00:00Z', sizeBytes: 300 }),
  summary('2.1.0', { publishedAt: '2026-11-05T00:00:00Z', sizeBytes: 50, lastDownloadedAt: '2026-11-17T00:00:00Z' }),
  summary('2.0.0', { publishedAt: '2026-11-07T00:00:00Z', sizeBytes: 200, lastDownloadedAt: '2026-11-12T00:00:00Z' }),
  summary('1.0.0', { publishedAt: '2026-10-01T00:00:00Z', sizeBytes: 200 }),
];
const grades = new Map<string, VulnerabilityGrade>([
  ['2.1.0', sampleGrade('A', { low: 2 })],
  ['2.0.0', sampleGrade('E', { critical: 7 })],
  ['1.0.0', sampleGrade('D', { critical: 2 })],
]);
const rows = versionRows(listed, grades, [
  ['latest', '2.1.0'],
  ['next', '3.0.0-rc.1'],
  ['lts', '2.1.0'],
]);
const order = (rs: readonly { version: string }[]) => rs.map((r) => r.version);

describe('The versions table of a package (R-UI-110)', () => {
  it('R-UI-110 a row carries the tags that point at it, its grade, and its place in the version order', () => {
    expect(rows.map((r) => [r.version, r.tags, r.grade?.grade ?? null, r.order])).toEqual([
      ['3.0.0-rc.1', ['next'], null, 0],
      ['2.1.0', ['latest', 'lts'], 'A', 1],
      ['2.0.0', [], 'E', 2],
      ['1.0.0', [], 'D', 3],
    ]);
  });

  it('R-UI-110 the search finds a version by a part of it or by a tag, case-insensitive; an empty search keeps every row', () => {
    expect(order(filterVersions(rows, '2.'))).toEqual(['2.1.0', '2.0.0']);
    expect(order(filterVersions(rows, 'RC'))).toEqual(['3.0.0-rc.1']);
    expect(order(filterVersions(rows, 'latest'))).toEqual(['2.1.0']);
    expect(order(filterVersions(rows, '  '))).toEqual(order(rows));
    expect(filterVersions(rows, '9.9')).toEqual([]);
  });

  it('R-UI-110 R-UI-283 the images a name names stand apart from those only commit tags name, each part in its order; a list of versions names every row', () => {
    const [c1, c2, c3] = ['076e1794aa2de8bde4445d532c7910cebb94ab6a', '4f2a9c1', '5a33731'] as const;
    const image = (version: string, ...aliases: string[]) => summary(version, { aliases, aliasesMore: false });
    const split = (list: PackageVersionSummary[]) => {
      const { named, commits } = splitCommitBuilds(versionRows(list, new Map(), []));
      return [order(named), order(commits)];
    };
    // A commit tag that leads an image which another tag names is that image's detail, and the image stands with the names.
    expect(split([image(c1), image('v2', c3), image(c2, c3), image(c3, 'main'), image('v1')])).toEqual([['v2', c3, 'v1'], [c1, c2]]);
    expect(split([image(c1), image(c2)])).toEqual([[], [c1, c2]]);
    expect(split([])).toEqual([[], []]);
    // A version of another format that has a hash's shape is a version.
    expect(split([summary(c2), summary('1.0.0')])).toEqual([[c2, '1.0.0'], []]);
  });

  it('R-UI-110 an image of a list by content is found by its leading tag or any other tag; a list of versions has no aliases', () => {
    const images = versionRows(
      [
        summary('5.4.7', { aliases: ['5.4', 'latest', 'sha-f00cf6c'], aliasesMore: false }),
        summary('5.4.6', { aliases: ['sha-6b24a87'], aliasesMore: true }),
      ],
      new Map(),
      [],
    );
    expect(images.map((r) => [r.aliases, r.aliasesMore])).toEqual([
      [['5.4', 'latest', 'sha-f00cf6c'], false],
      [['sha-6b24a87'], true],
    ]);
    expect(order(filterVersions(images, 'SHA-6B'))).toEqual(['5.4.6']);
    expect(order(filterVersions(images, 'latest'))).toEqual(['5.4.7']);
    expect(order(filterVersions(images, '5.4'))).toEqual(['5.4.7', '5.4.6']);
    expect(rows.every((r) => r.aliases === null && !r.aliasesMore)).toBe(true);
  });

  it('R-UI-052 R-UI-110 a row names its image\'s other tags, all or the first four, and counts what it leaves out', () => {
    const tags = ['5.4', '5', 'latest', 'stable', 'sha-f00cf6c'];
    expect(shownTags(tags, false, 4)).toEqual({ shown: ['5.4', '5', 'latest', 'stable'], hidden: 1, more: false });
    expect(shownTags(tags, false, null)).toEqual({ shown: tags, hidden: 0, more: false });
    expect(shownTags(['sha-1'], true, 4)).toEqual({ shown: ['sha-1'], hidden: 0, more: true });
    expect(shownTags([], false, 4)).toEqual({ shown: [], hidden: 0, more: false });
  });

  it('R-UI-110 every column sorts both ways; equal keys keep the highest version first', () => {
    expect(order(sortVersions(rows, DEFAULT_VERSION_SORT))).toEqual(['3.0.0-rc.1', '2.1.0', '2.0.0', '1.0.0']);
    expect(order(sortVersions(rows, { column: 'version', direction: 'asc' }))).toEqual(['1.0.0', '2.0.0', '2.1.0', '3.0.0-rc.1']);
    expect(order(sortVersions(rows, { column: 'published', direction: 'desc' }))).toEqual(['3.0.0-rc.1', '2.0.0', '2.1.0', '1.0.0']);
    // Worst first; a version without a grade ranks lowest.
    expect(order(sortVersions(rows, { column: 'vulnerabilities', direction: 'desc' }))).toEqual(['2.0.0', '1.0.0', '2.1.0', '3.0.0-rc.1']);
    // Never fetched is the oldest time.
    expect(order(sortVersions(rows, { column: 'fetched', direction: 'desc' }))).toEqual(['2.1.0', '2.0.0', '3.0.0-rc.1', '1.0.0']);
  });

  it('R-UI-222 a row keeps its version\'s downloads and, of an image, its digest', () => {
    const counted = versionRows([summary('2.0.0', { downloadCount: 3 }), summary('1.0.0', { downloadCount: 40, digest: 'sha256:ab' })], new Map(), []);
    expect(counted.map((r) => [r.downloadCount, r.digest])).toEqual([
      [3, null],
      [40, 'sha256:ab'],
    ]);
  });

  it('R-API-080 a size that is not known stays null; a partial size keeps its mark', () => {
    const sized = versionRows(
      [summary('1.0.0', { sizeBytes: null }), summary('2.0.0', { sizeBytes: 0 }), summary('3.0.0', { sizeBytes: 9, sizePartial: true })],
      new Map(),
      [],
    );
    expect(sized.map((r) => [r.version, r.sizeBytes, r.sizePartial])).toEqual([
      ['1.0.0', null, false],
      ['2.0.0', 0, false],
      ['3.0.0', 9, true],
    ]);
  });

  it('R-UI-110 R-UI-003 the sort of the address reads back; the default and anything unknown are the version, highest first', () => {
    for (const raw of ['version', 'published', '-fetched', 'vulnerabilities']) {
      expect(versionSortParam(parseVersionSort(raw))).toBe(raw);
    }
    // The size has no column and sorts nothing (Q-UI-450): its address is the default.
    expect(parseVersionSort('-size')).toEqual(DEFAULT_VERSION_SORT);
    expect(parseVersionSort(undefined)).toEqual(DEFAULT_VERSION_SORT);
    expect(parseVersionSort('-name')).toEqual(DEFAULT_VERSION_SORT);
    expect(versionSortParam(DEFAULT_VERSION_SORT)).toBeNull();
  });

  it('R-UI-110 the column Repositories is there only when the rows differ, and names a repository of the project by its key', () => {
    expect(repositoriesDiffer(rows)).toBe(false);
    const mixed = versionRows([summary('1.0.0'), summary('2.0.0', { repositories: ['web/npm-local', 'web/npm-remote'] })], new Map(), []);
    expect(repositoriesDiffer(mixed)).toBe(true);
    expect(repositoryLabel('web/npm-local', 'web')).toBe('npm-local');
    expect(repositoryLabel('platform/npm-shared', 'web')).toBe('platform/npm-shared');
  });

  it('R-UI-110 the distribution tags are read from the metadata; another shape is no tag', () => {
    expect(distTagsOf({ distTags: { latest: '1.0.0', beta: 2 } })).toEqual([['latest', '1.0.0']]);
    expect(distTagsOf({ distTags: ['latest'] })).toEqual([]);
    expect(distTagsOf(undefined)).toEqual([]);
  });

  it('R-UI-112 the grade reads as its total and its fixable vulnerabilities, in the language of the build', () => {
    expect(gradeSummaryText(sampleGrade('E', { critical: 13, high: 160, medium: 113, low: 14, none: 2, unknown: 843 }, { fixable: 112 }), 'en')).toBe(
      '1,145\u00a0vulnerabilities · 112\u00a0fixable',
    );
    expect(gradeSummaryText(sampleGrade('A', { low: 1 }), 'en')).toBe('1\u00a0vulnerability · 0\u00a0fixable');
    expect(gradeSummaryText(sampleGrade('S'), 'en')).toBe('no vulnerabilities');
    expect(gradeSummaryText(sampleGrade('N/A', {}, { state: 'no_scanner' }), 'en')).toBe('No vulnerability scanner');
    expect(gradeSummaryText(sampleGrade('C', { high: 1234 }, { fixable: 1000 }), 'de')).toBe('1.234\u00a0vulnerabilities · 1.000\u00a0fixable');
  });
});

describe('The commits of a Hugging Face model (formats/huggingface.md R-HF-014)', () => {
  const commit = (c: string) => c.repeat(40);
  const commits = versionRows(
    [
      summary(commit('a'), {
        sizeBytes: 1_000,
        declaredSizeBytes: 4_000,
        refs: [
          { name: 'main', kind: 'branch' },
          { name: 'v1.0', kind: 'tag' },
        ],
      }),
      summary(commit('b'), { sizeBytes: 2_000, declaredSizeBytes: 2_000, refs: [{ name: 'gguf', kind: 'branch' }] }),
      summary(commit('c'), { sizeBytes: 5, commitSummary: 'initial commit' }),
    ],
    new Map(),
    [],
  );

  it('R-HF-014 a row carries the refs that resolve to the commit now and the size its listing declares; a commit without them has none', () => {
    expect(commits.map((r) => [r.refs.map((x) => x.name), r.sizeBytes, r.declaredSizeBytes])).toEqual([
      [['main', 'v1.0'], 1_000, 4_000],
      [['gguf'], 2_000, 2_000],
      [[], 5, null],
    ]);
  });

  it('R-HF-037 R-UI-283 a local commit no branch or tag names keeps its summary, which names it on the model\'s page', () => {
    expect(commits.map((r) => r.commitSummary)).toEqual([null, null, 'initial commit']);
    expect(commitName(commits[2]!.refs, '2026-12-14T15:03:00Z', commits[2]!.publishedAt, commits[2]!.commitSummary)).toMatch(/^initial commit, /);
  });

  it('R-HF-014 R-UI-283 the commits open newest first by their date, an undated one as the oldest; the commit itself sorts nothing', () => {
    // The server's order is the hashes': cccc…, bbbb…, aaaa…; the dates say aaaa… is the newest, cccc… has none.
    const dated = versionRows(
      [
        summary(commit('c'), { publishedAt: '2026-11-09T00:00:00Z' }),
        summary(commit('b'), { publishedAt: '2026-11-02T00:00:00Z', committedAt: '2026-11-01T16:00:00Z' }),
        summary(commit('a'), { publishedAt: '2026-11-08T00:00:00Z', committedAt: '2026-11-07T09:30:00Z' }),
        summary(commit('d'), { publishedAt: '2026-11-01T00:00:00Z' }),
      ],
      new Map(),
      [],
    );
    expect(parseVersionSort(undefined, true)).toEqual(DEFAULT_COMMIT_SORT);
    expect(order(sortVersions(dated, DEFAULT_COMMIT_SORT))).toEqual([commit('a'), commit('b'), commit('c'), commit('d')]);
    // Turned, the undated first, of them the one stored first.
    expect(order(sortVersions(dated, parseVersionSort('committed', true)))).toEqual([commit('d'), commit('c'), commit('b'), commit('a')]);
    // A sort by the commit, which is its hash's, is no sort of a model's list; the date's is none of another format's.
    expect(parseVersionSort('version', true)).toEqual(DEFAULT_COMMIT_SORT);
    expect(parseVersionSort('-version', true)).toEqual(DEFAULT_COMMIT_SORT);
    expect(parseVersionSort('committed')).toEqual(DEFAULT_VERSION_SORT);
    expect(versionSortParam(DEFAULT_COMMIT_SORT, true)).toBeNull();
    expect(versionSortParam(parseVersionSort('-published', true), true)).toBe('-published');
  });

  it('R-HF-014 the search finds a commit by a ref, case-insensitive, and by a part of its hash', () => {
    expect(order(filterVersions(commits, 'MAIN'))).toEqual([commit('a')]);
    expect(order(filterVersions(commits, 'v1.'))).toEqual([commit('a')]);
    expect(order(filterVersions(commits, 'bbbb'))).toEqual([commit('b')]);
  });
});
