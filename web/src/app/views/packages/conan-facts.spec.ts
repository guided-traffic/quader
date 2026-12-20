import { conanBinaries, conanDependencies, conanFacts, conanLinks, conanUnchecked, configurationName } from './conan-facts';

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

  it('R-CONAN-026 R-UI-283 a binary is named by its configuration, never by its package ID; the unchecked mark is read', () => {
    const b = conanBinaries(metadata);
    expect(b?.total).toBe(3);
    expect(b?.rows.map(configurationName)).toEqual(['Linux · x86_64 · gcc 13 · Release', 'Any configuration']);
    expect(b?.rows[0]?.settings).toEqual(['os=Linux', 'shared=False']);
    expect(b?.rows.map((r) => r.unchecked)).toEqual([true, false]);
    expect(conanUnchecked(metadata)).toBe(true);
    // A list's row has no binaries: the page reads them only for the version's own page.
    expect(conanBinaries({ kind: 'conan-recipe' })).toBeNull();
  });
});
