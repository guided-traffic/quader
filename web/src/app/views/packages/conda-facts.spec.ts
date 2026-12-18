import { PackageFile } from '../../api/packages-api';
import { condaDependencies, condaFacts, condaFileHashes, condaFileRows, condaFilesCut, condaLinks } from './conda-facts';

/*
 * What a conda version's metadata (internal/formats/conda/view.go) feeds the blocks of its page (formats/conda.md R-CONDA-022): the links
 * of about.json, the facts of Package details, the rows of Files with the stored file at each path, depends and constrains per distinct
 * list, and the MD5 behind a file's checksums button.
 */

const file = (subdir: string, build: string, depends: { name: string; spec: string }[], extra: Record<string, unknown> = {}) => ({
  path: `${subdir}/acme-lib-2.0-${build}.conda`,
  subdir,
  file: `acme-lib-2.0-${build}.conda`,
  build,
  buildNumber: 0,
  type: 'conda',
  size: 900,
  published: '2026-12-01T00:00:00Z',
  depends,
  constrains: [],
  md5: 'd41d8cd98f00b204e9800998ecf8427e',
  sha256: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
  ...extra,
});

const py311 = [
  { name: 'python', spec: '>=3.11,<3.12.0a0' },
  { name: '__glibc', spec: '>=2.17' },
];
const metadata = {
  kind: 'conda-package',
  home: 'https://acme.example/lib',
  source: 'https://git.acme.example/lib',
  files: [
    file('linux-64', 'py310_0', [{ name: 'python', spec: '>=3.10,<3.11.0a0' }]),
    file('linux-64', 'py311_0', py311),
    file('osx-arm64', 'py311_0', py311, { unverified: true, constrains: [{ name: 'numpy', spec: '>=2' }] }),
  ],
};

const lines = (groups: ReturnType<typeof condaDependencies>) =>
  groups.map((g) => [g.label, ...g.entries.map((e) => e.alternatives.map((a) => `${a.name || '-'}:${a.written} ${a.qualifiers}`).join(''))]);

describe('The facts of a conda version (R-CONDA-022)', () => {
  it('R-CONDA-022 names its subdirs, links about.json, and groups depends and constrains by the files that name the same list', () => {
    expect(condaFacts(metadata)).toEqual([['Subdirs', 'linux-64, osx-arm64']]);
    expect(condaLinks(metadata).map((l) => [l.label, l.href])).toEqual([
      ['Homepage', 'https://acme.example/lib'],
      ['Source repository', 'https://git.acme.example/lib'],
    ]);
    expect(lines(condaDependencies(metadata))).toEqual([
      ['depends · linux-64 py310_0', 'python:python >=3.10,<3.11.0a0'],
      // A virtual package names no package of a channel: it is shown, never linked.
      ['depends · linux-64 py311_0, osx-arm64 py311_0', 'python:python >=3.11,<3.12.0a0', '-:__glibc >=2.17'],
      ['constrains · osx-arm64 py311_0', 'numpy:numpy >=2'],
    ]);
    const one = { ...metadata, files: [metadata.files[1]] };
    expect(lines(condaDependencies(one)).map((g) => g[0])).toEqual(['depends']);
  });

  it('R-CONDA-022 R-CONDA-014 a row is a file with its stored file, its MD5 a detail, an unlisted remote file marked', () => {
    const stored = { path: 'linux-64/acme-lib-2.0-py311_0.conda', sha256: 'a'.repeat(64), sha1: 'b'.repeat(40) } as PackageFile;
    const rows = condaFileRows(metadata, [stored]);
    expect(rows.map((r) => [r.view.subdir, r.view.build, r.view.unverified, r.file === stored])).toEqual([
      ['linux-64', 'py310_0', false, false],
      ['linux-64', 'py311_0', false, true],
      ['osx-arm64', 'py311_0', true, false],
    ]);
    expect(condaFileHashes(metadata, stored.path)).toEqual([{ label: 'MD5', value: 'd41d8cd98f00b204e9800998ecf8427e', copyLabel: 'Copy MD5' }]);
    expect(condaFileHashes(metadata, 'noarch/other.conda')).toEqual([]);
    expect(condaFilesCut(metadata)).toBe(false);
    expect(condaFilesCut({ ...metadata, filesCut: true })).toBe(true);
    // Metadata of another kind describes no conda file.
    expect(condaFileRows({ files: metadata.files }, [stored])).toEqual([]);
  });
});
