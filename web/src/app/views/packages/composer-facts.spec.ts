import { composerDependencies, composerLinks, composerMetadataLinks, composerPackage, composerSuggests } from './composer-facts';
import { dependencyNames } from './version-metadata';

/** A version's metadata as the format's view sends it (formats/composer.md R-COMPOSER-025, internal/formats/composer/view.go). */
const metadata = {
  kind: 'composer-package',
  package: {
    name: 'symfony/console',
    version: 'v7.2.1',
    type: 'library',
    released: '2024-12-11T05:52:16Z',
    php: '>=8.2',
    homepage: 'https://symfony.com',
    support: [
      { channel: 'issues', url: 'https://github.com/symfony/symfony/issues' },
      { channel: 'source', url: 'https://github.com/symfony/console/tree/v7.2.1' },
      { channel: 'irc', url: 'javascript:alert(1)' },
    ],
    authors: [{ name: 'Fabien Potencier', email: 'fabien@symfony.com' }, { name: 'Symfony Community', role: 'Contributors' }, { email: 'x@acme.test' }],
  },
  dependencies: [
    { name: 'php', constraint: '>=8.2', kind: 'require', platform: true },
    { name: 'ext-mbstring', constraint: '*', kind: 'require', platform: true },
    { name: 'symfony/polyfill-mbstring', constraint: '~1.0', kind: 'require', platform: false },
    { name: 'Symfony/String', constraint: '^6.4|^7.0', kind: 'require', platform: false },
    { name: 'psr/log', constraint: '^1|^2|^3', kind: 'require-dev', platform: false },
    { name: 'ext-intl', constraint: '*', kind: 'require-dev', platform: true },
  ],
  provides: [{ name: 'psr/log-implementation', constraint: '1.0|2.0|3.0' }],
  replaces: [],
  conflicts: [{ name: 'symfony/dotenv', constraint: '<6.4' }],
  suggests: [{ name: 'psr/log', reason: 'For using the console logger' }],
  reference: 'e3f5a2c1b0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5',
  shasum: '0a1b2c3d4e5f60718293a4b5c6d7e8f901234567',
};

describe('A Composer version shows its package, its dependencies by list with the platform apart, and its links (R-COMPOSER-025)', () => {
  it('R-COMPOSER-025 reads the block Package, the reference and the SHA-1 details of it', () => {
    expect(composerPackage(metadata)).toEqual({
      name: 'symfony/console',
      type: 'library',
      php: '>=8.2',
      branch: '',
      released: '2024-12-11T05:52:16Z',
      authors: ['Fabien Potencier', 'Symfony Community (Contributors)', 'x@acme.test'],
      reference: 'e3f5a2c1b0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5',
      shasum: '0a1b2c3d4e5f60718293a4b5c6d7e8f901234567',
    });
    expect(composerPackage({ kind: 'cargo-crate' })).toBeNull();
  });

  it("R-COMPOSER-025 groups the dependencies by composer.json's lists and the platform packages apart, which link nowhere", () => {
    const groups = composerDependencies(metadata);
    expect(groups.map((g) => g.label)).toEqual(['require', 'require-dev', 'Platform']);
    expect(groups[0]!.entries.map((e) => e.alternatives[0])).toEqual([
      { name: 'symfony/polyfill-mbstring', written: 'symfony/polyfill-mbstring', qualifiers: '~1.0' },
      { name: 'symfony/string', written: 'Symfony/String', qualifiers: '^6.4|^7.0' },
    ]);
    expect(groups[2]!.entries).toEqual([
      { alternatives: [{ name: '', written: 'php', qualifiers: '>=8.2' }], mark: null },
      { alternatives: [{ name: '', written: 'ext-mbstring', qualifiers: '*' }], mark: null },
      { alternatives: [{ name: '', written: 'ext-intl', qualifiers: '*' }], mark: 'require-dev' },
    ]);
    // The names the page asks the repositories for: the packages, never a platform package.
    expect(dependencyNames(groups)).toEqual(['symfony/polyfill-mbstring', 'symfony/string', 'psr/log']);
    expect(composerDependencies({ kind: 'composer-package' })).toEqual([]);
  });

  it('R-COMPOSER-025 reads what the version provides, replaces, conflicts with and suggests', () => {
    expect(composerLinks(metadata, 'provides')).toEqual([{ name: 'psr/log-implementation', constraint: '1.0|2.0|3.0' }]);
    expect(composerLinks(metadata, 'replaces')).toEqual([]);
    expect(composerLinks(metadata, 'conflicts')).toEqual([{ name: 'symfony/dotenv', constraint: '<6.4' }]);
    expect(composerSuggests(metadata)).toEqual([{ name: 'psr/log', reason: 'For using the console logger' }]);
  });

  it('R-COMPOSER-025 links the homepage and the support channels, an address that is no web address as text', () => {
    expect(composerMetadataLinks(metadata)).toEqual([
      { label: 'Homepage', text: 'https://symfony.com', href: 'https://symfony.com/' },
      { label: 'Issues', text: 'https://github.com/symfony/symfony/issues', href: 'https://github.com/symfony/symfony/issues' },
      { label: 'Source repository', text: 'https://github.com/symfony/console/tree/v7.2.1', href: 'https://github.com/symfony/console/tree/v7.2.1' },
      { label: 'irc', text: 'javascript:alert(1)', href: null },
    ]);
  });
});
