import { PackageFile } from '../../api/packages-api';
import {
  conanBinaryManifest,
  conanDependencies,
  conanFacts,
  conanLinks,
  conanPartPath,
  conanPendingPath,
  conanRecipeManifest,
  conanRevisionFiles,
  conanRevisions,
  conanSigned,
  conanUnchecked,
  configurationName,
} from './conan-facts';

/** A version's metadata as the format's view sends it with its facts (formats/conan.md R-CONAN-027, internal/formats/conan/view.go). */
const metadata = {
  kind: 'conan-recipe',
  recipe: {
    name: 'acme-zip',
    version: '1.3.1',
    user: 'acme',
    channel: 'stable',
    homepage: 'https://acme.example/zip',
    url: 'javascript:alert(1)',
    packageType: 'library',
    requiredConanVersion: '>=2.0',
    settings: ['os', 'arch', 'compiler', 'build_type'],
    options: [
      { name: 'shared', values: ['True', 'False'] },
      { name: 'fPIC', values: ['True', 'False'] },
      { name: 'with_zstd', values: ['True', 'False'] },
    ],
    defaultOptions: [
      { name: 'shared', value: 'False' },
      { name: 'fPIC', value: 'True' },
    ],
  },
  revision: { revision: 'ab'.repeat(16), time: '2026-12-19T11:37:00Z', count: 2 },
  dependencies: [
    { kind: 'requires', name: 'acme-core', range: '[>=1.2 <2]', ref: 'acme-core/[>=1.2 <2]' },
    { kind: 'tool_requires', name: 'cmake', range: '[>=3.20]', ref: 'cmake/[>=3.20]' },
    { kind: 'requires', name: '', range: '', ref: 'Bad/1.0' },
  ],
  revisions: [
    {
      revision: 'ab'.repeat(16),
      time: '2026-12-19T11:37:00Z',
      binaries: [
        {
          configuration: ['Linux', 'x86_64', 'gcc 13', 'Release'],
          settings: [{ name: 'os', value: 'Linux' }],
          options: [{ name: 'shared', value: 'False' }],
          packageId: 'cd'.repeat(20),
          revision: 'ef'.repeat(16),
          time: '2026-12-19T11:38:00Z',
          revisions: 1,
          size: 2048,
          unchecked: true,
        },
        { configuration: [], settings: [], options: [], packageId: 'da39a3ee5e6b4b0d3255bfef95601890afd80709', revision: '12'.repeat(16), time: '', revisions: 1, size: 0 },
      ],
      binariesTotal: 3,
    },
    { revision: '34'.repeat(16), time: '2026-12-01T08:00:00Z', binaries: [], binariesTotal: 0 },
  ],
  pending: [{ revision: 'ab'.repeat(16), packageId: '56'.repeat(20), time: '2026-12-20T09:00:00Z', files: 2 }],
  unchecked: true,
};

// What a Conan version's page reads of the server's metadata (formats/conan.md R-CONAN-026, R-CONAN-027). Plain functions, milliseconds.
describe('The facts of a Conan recipe', () => {
  it('R-CONAN-027 the recipe facts, the newest revision as a detail, the links of the recipe', () => {
    expect(conanFacts(metadata)).toEqual([
      ['User and channel', 'acme/stable'],
      ['Package type', 'library'],
      ['Conan version', '>=2.0'],
      ['Settings', 'os, arch, compiler, build_type'],
      ['Options', 'shared=False, fPIC=True, with_zstd'],
      ['Recipe revisions', '2'],
      ['Newest recipe revision', 'ab'.repeat(16)],
    ]);
    // An address that is no http or https address stays text.
    expect(conanLinks(metadata)).toEqual([
      { label: 'Homepage', text: 'https://acme.example/zip', href: 'https://acme.example/zip' },
      { label: 'Recipe source', text: 'javascript:alert(1)', href: null },
    ]);
    expect(conanFacts({ kind: 'pub-package' })).toEqual([]);
  });

  it('R-CONAN-027 R-API-086 the requirements by kind, each with its range; one the server could not read stays its text', () => {
    expect(conanDependencies(metadata)).toEqual([
      {
        label: 'requires',
        entries: [
          { alternatives: [{ name: 'acme-core', written: 'acme-core', qualifiers: '[>=1.2 <2]' }], mark: null },
          { alternatives: [{ name: '', written: 'Bad/1.0', qualifiers: '' }], mark: null },
        ],
        text: null,
      },
      { label: 'tool_requires', entries: [{ alternatives: [{ name: 'cmake', written: 'cmake', qualifiers: '[>=3.20]' }], mark: null }], text: null },
    ]);
  });

  it('R-CONAN-026 R-UI-283 revisions newest first, a binary named by its configuration, never by its package ID; an unfinished upload', () => {
    const r = conanRevisions(metadata);
    expect(r?.revisions.map((x) => x.time)).toEqual(['2026-12-19T11:37:00Z', '2026-12-01T08:00:00Z']);
    const b = r!.revisions[0]!;
    expect(b.binariesTotal).toBe(3);
    expect(b.binaries.map(configurationName)).toEqual(['Linux · x86_64 · gcc 13 · Release', 'Any configuration']);
    expect(b.binaries[0]?.settings).toEqual(['os=Linux', 'shared=False']);
    expect(b.binaries.map((x) => x.unchecked)).toEqual([true, false]);
    expect(r?.pending).toEqual([{ revision: 'ab'.repeat(16), packageId: '56'.repeat(20), time: '2026-12-20T09:00:00Z', files: 2 }]);
    expect(conanPendingPath(metadata, r!.pending[0]!)).toEqual(['acme-zip', '1.3.1', 'acme', 'stable', 'ab'.repeat(16), 'package', '56'.repeat(20)]);
    expect(conanPendingPath({ recipe: { name: 'acme-zip', version: '1.3.1' } }, { revision: 'ab', packageId: '', time: '', files: 1 })).toEqual(['acme-zip', '1.3.1', '_', '_', 'ab', 'export']);
    expect(r?.upstream).toBe(false);
    expect(conanRevisions({ ...metadata, upstream: true })?.upstream).toBe(true);
    expect(conanUnchecked(metadata)).toBe(true);
    // A list's row has no revisions: the page reads them only for the version's own page.
    expect(conanRevisions({ kind: 'conan-recipe' })).toBeNull();
  });

  it('R-REPO-079 a revision and a binary its upstream no longer lists carry the time Quader learned it; the others none', () => {
    const at = '2026-12-21T10:00:00Z';
    const revisions = (metadata.revisions as Record<string, unknown>[]).map((r, i) =>
      i === 1 ? { ...r, upstreamGone: { at } } : { ...r, binaries: (r['binaries'] as object[]).map((b, j) => (j === 0 ? { ...b, upstreamGone: { at } } : b)) },
    );
    const r = conanRevisions({ ...metadata, upstream: true, revisions })!;
    expect(r.revisions.map((x) => x.upstreamGone)).toEqual([null, { at }]);
    expect(r.revisions[0]!.binaries.map((b) => b.upstreamGone)).toEqual([{ at }, null]);
    // A mark without its time is none.
    expect(conanRevisions({ ...metadata, revisions: [{ revision: 'ab'.repeat(16), upstreamGone: {} }] })!.revisions[0]!.upstreamGone).toBeNull();
  });

  it('R-CONAN-026 R-UI-283 a revision\'s files by their names within it, conanfile.py and each binary\'s archive first, a path once', () => {
    const rev = conanRevisions(metadata)!.revisions[0]!;
    const base = `acme-zip/1.3.1/acme/stable/${'ab'.repeat(16)}`;
    const pkg = `${base}/package/${'cd'.repeat(20)}/${'ef'.repeat(16)}`;
    const file = (path: string, repo = 'cpp'): PackageFile =>
      ({ path, sizeBytes: 1, storedAt: '', sha256: '', sha1: '', downloadUrl: '', contentUrl: `/api/v1/projects/p/repositories/${repo}/content/${path}` }) as PackageFile;
    const files = [
      file(`${base}/export/conanmanifest.txt`),
      file(`${base}/export/conan_export.tgz`),
      file(`${base}/export/conanfile.py`),
      file(`${base}/export/conanfile.py`, 'other'),
      file(`${pkg}/conaninfo.txt`),
      file(`${pkg}/conan_package.tgz`),
      // An older package revision of the binary, and a file of another recipe revision: not the shown revision's.
      file(`${base}/package/${'cd'.repeat(20)}/${'00'.repeat(16)}/conan_package.tgz`),
      file(`acme-zip/1.3.1/acme/stable/${'34'.repeat(16)}/export/conanfile.py`),
    ];
    const f = conanRevisionFiles(rev, files);
    expect(f.recipe.map((x) => x.name)).toEqual(['conanfile.py', 'conanmanifest.txt', 'conan_export.tgz']);
    expect(f.recipe[0]?.file.contentUrl).toContain('/repositories/cpp/');
    // The binaries by their configuration's name, whatever order the server sent them in.
    expect(f.binaries.map((x) => configurationName(x.binary))).toEqual(['Any configuration', 'Linux · x86_64 · gcc 13 · Release']);
    expect(f.binaries.map((x) => x.files.map((y) => y.name))).toEqual([[], ['conan_package.tgz', 'conaninfo.txt']]);
  });

  it('R-CONAN-015 R-CONAN-029 a part\'s folder for its Delete, and the manifest whose signature is the revision\'s', () => {
    const rev = conanRevisions(metadata)!.revisions[0]!;
    const base = `acme-zip/1.3.1/acme/stable/${'ab'.repeat(16)}`;
    // The folder of the recipe revision takes its binaries; a binary's takes every package revision of it (Q-CONAN-76).
    expect(conanPartPath(metadata, rev)).toBe(base);
    expect(conanPartPath(metadata, rev, rev.binaries[0])).toBe(`${base}/package/${'cd'.repeat(20)}`);
    const pkg = `${base}/package/${'cd'.repeat(20)}/${'ef'.repeat(16)}`;
    const file = (path: string, state?: 'none' | 'unsupported'): PackageFile =>
      ({ path, sizeBytes: 1, storedAt: '', sha256: '', sha1: '', downloadUrl: '', contentUrl: `/api/v1/projects/p/repositories/cpp/content/${path}`, ...(state && { signatures: { state, stale: false } }) }) as PackageFile;
    const files = [file(`${base}/export/conanfile.py`, 'none'), file(`${base}/export/conanmanifest.txt`, 'unsupported'), file(`${pkg}/conanmanifest.txt`, 'none')];
    const manifest = conanRecipeManifest(rev, files);
    expect(manifest?.path).toBe(`${base}/export/conanmanifest.txt`);
    expect(conanSigned(manifest)).toBe(true);
    // The other revision has no manifest in the files; the binary's has one without a signature, and a file without the member none.
    expect(conanRecipeManifest(conanRevisions(metadata)!.revisions[1]!, files)).toBeNull();
    const binary = conanRevisionFiles(rev, files).binaries.find((b) => b.binary.packageId === 'cd'.repeat(20))!;
    expect(conanBinaryManifest(binary)?.path).toBe(`${pkg}/conanmanifest.txt`);
    expect(conanSigned(conanBinaryManifest(binary))).toBe(false);
    expect(conanSigned(file('x'))).toBe(false);
    expect(conanSigned(null)).toBe(false);
  });
});
