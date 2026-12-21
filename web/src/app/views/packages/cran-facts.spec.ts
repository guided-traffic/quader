import { PackageFile } from '../../api/packages-api';
import {
  cranDependencies,
  cranDescription,
  cranFacts,
  cranFileHashes,
  cranFileRows,
  cranLinks,
  cranPlatformName,
  cranRequires,
  cranVersionMark,
} from './cran-facts';

/*
 * What an R package version's metadata (internal/formats/cran/view.go, kind cran-package) feeds the blocks of its page (formats/cran.md
 * R-CRAN-024): Package details, Requires, the DESCRIPTION's links and text, the five fields of dependencies with R's base packages named
 * but not linked, the rows of Files by platform, the MD5 behind a file's checksums button, and the mark Current or Archived of the list.
 */

const entry = (path: string, platform = '', build = '', rVersion = '') => ({
  path,
  file: path.slice(path.lastIndexOf('/') + 1),
  platform,
  build,
  rVersion,
  size: 900,
  storedAt: '2026-12-01T00:00:00Z',
  sha256: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
  md5: 'd41d8cd98f00b204e9800998ecf8427e',
});

const metadata = {
  kind: 'cran-package',
  package: {
    name: 'acmestats',
    version: '1.2.0',
    description: 'Fits models\n    to counts.\n    .\n    A second\n    paragraph.',
    author: 'Ada Example [aut, cre]',
    maintainer: 'Ada Example <ada@acme.example>',
    url: 'https://acme.example/stats, https://git.acme.example/stats',
    bugReports: 'https://git.acme.example/stats/issues',
  },
  requires: { r: '>= 4.1.0', systemRequirements: 'GNU make', needsCompilation: true },
  dependencies: [
    { kind: 'Depends', name: 'methods', base: true },
    { kind: 'Imports', name: 'Rcpp', constraint: '>= 1.0.0' },
    { kind: 'LinkingTo', name: 'Rcpp' },
    { kind: 'Suggests', text: 'testthat (>= 3' },
  ],
  source: entry('src/contrib/acmestats_1.2.0.tar.gz'),
  binaries: [
    entry('bin/windows/contrib/4.6/acmestats_1.2.0.zip', 'windows', '', '4.6'),
    entry('bin/macosx/sonoma-arm64/contrib/4.6/acmestats_1.2.0.tgz', 'macos', 'sonoma-arm64', '4.6'),
  ],
};

const lines = (groups: ReturnType<typeof cranDependencies>) =>
  groups.map((g) => [
    g.label,
    g.text ?? '',
    ...g.entries.map((e) => e.alternatives.map((a) => [a.name || '-', a.qualifiers, e.mark ?? ''].filter((w) => w !== '').join(' ')).join('')),
  ]);

describe('The facts of an R package version (R-CRAN-024)', () => {
  it('R-CRAN-024 shows the DESCRIPTION: details, requires, links, the text in paragraphs and the dependencies by field', () => {
    expect(cranFacts(metadata)).toEqual([
      ['Author', 'Ada Example [aut, cre]'],
      ['Maintainer', 'Ada Example <ada@acme.example>'],
    ]);
    expect(cranRequires(metadata).map((r) => [r.label, r.value])).toEqual([
      ['R', '>= 4.1.0'],
      ['System requirements', 'GNU make'],
      ['Needs compilation', 'Yes, from its source package'],
    ]);
    expect(cranLinks(metadata).map((l) => [l.label, l.href])).toEqual([
      ['Homepage', 'https://acme.example/stats'],
      ['git.acme.example', 'https://git.acme.example/stats'],
      ['Bug reports', 'https://git.acme.example/stats/issues'],
    ]);
    expect(cranDescription(metadata).map((b) => b.text)).toEqual(['Fits models to counts.', 'A second paragraph.']);
    // A base package is named, never linked; a field Quader could not read stands as its text.
    expect(lines(cranDependencies(metadata))).toEqual([
      ['Depends', '', '- part of R'],
      ['Imports', '', 'Rcpp >= 1.0.0'],
      ['LinkingTo', '', 'Rcpp'],
      ['Suggests', 'testthat (>= 3'],
    ]);
  });

  it('R-CRAN-024 names each file by its platform, keeps its MD5 as a detail and reads nothing of another kind', () => {
    const stored = [{ path: 'src/contrib/acmestats_1.2.0.tar.gz' } as PackageFile];
    const rows = cranFileRows(metadata, stored);
    expect(rows.map((r) => [cranPlatformName(r.view), r.view.rVersion, r.file !== null])).toEqual([
      ['Source package', '', true],
      ['Windows', '4.6', false],
      ['macOS sonoma-arm64', '4.6', false],
    ]);
    expect(cranFileHashes(metadata, 'src/contrib/acmestats_1.2.0.tar.gz').map((h) => h.label)).toEqual(['MD5']);
    expect(cranFileHashes(metadata, 'src/contrib/other_1.0.tar.gz')).toEqual([]);
    const npm = { kind: 'npm-package' };
    expect([cranFacts(npm), cranRequires(npm), cranLinks(npm), cranDependencies(npm), cranFileRows(npm, stored)]).toEqual([[], [], [], [], []]);
  });

  it('R-CRAN-024 marks a version by the state the server answers, and one without a state not at all', () => {
    expect([cranVersionMark('current')?.text, cranVersionMark('current')?.current]).toEqual(['Current', true]);
    expect([cranVersionMark('archived')?.text, cranVersionMark('archived')?.current]).toEqual(['Archived', false]);
    expect([cranVersionMark(null), cranVersionMark('in_use')]).toEqual([null, null]);
  });
});
