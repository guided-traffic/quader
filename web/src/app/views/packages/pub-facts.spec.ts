import { isPubPackage, pubDependencies, pubFacts, pubLinks, pubRequires, pubText } from './pub-facts';
import { dependencyNames } from './version-metadata';

/** A version's metadata as the format's view sends it (internal/formats/pub/view.go, view_test.go). */
const metadata = {
  kind: 'pub-package',
  package: {
    name: 'acme_net', version: '1.4.0', homepage: 'https://acme.example/net', repository: 'https://git.example/acme/net',
    issueTracker: 'javascript:alert(1)', documentation: 'https://acme.example/net', sdk: '^3.5.0', flutter: '>=3.24.0',
  },
  dependencies: [
    { name: 'http', kind: 'dependencies', source: 'hosted', constraint: '^1.2.0' },
    { name: 'meta', kind: 'dependencies', source: 'hosted' },
    { name: 'acme_private', kind: 'dependencies', source: 'hosted', constraint: '^2.0.0', hosted: 'https://pub.acme.example' },
    { name: 'acme_git', kind: 'dependencies', source: 'git', url: 'https://git.example/acme/git.git', ref: 'v1', path: 'pkg' },
    { name: 'acme_path', kind: 'dependencies', source: 'path', path: '../acme_path' },
    { name: 'flutter', kind: 'dependencies', source: 'sdk', sdk: 'flutter' },
    { name: 'test', kind: 'dev_dependencies', source: 'hosted', constraint: '^1.25.0' },
  ],
  sha256: 'a'.repeat(64),
  changelog: { file: 'CHANGELOG.md', text: '## 1.4.0\n\n- First.\n', size: 19, cut: true },
  license: { file: 'LICENSE', text: ' \n', size: 2 },
};

describe("A pub version's facts (R-PUB-026)", () => {
  it('R-PUB-026 reads the SDKs, the links once each, and the SHA-256 as a detail', () => {
    expect(isPubPackage(metadata)).toBe(true);
    expect(pubRequires(metadata)).toEqual([['Dart SDK', '^3.5.0'], ['Flutter', '>=3.24.0']]);
    expect(pubLinks(metadata).map((l) => [l.label, l.href])).toEqual([
      ['Homepage', 'https://acme.example/net'],
      ['Source repository', 'https://git.example/acme/net'],
      ['Issue tracker', null],
    ]);
    expect(pubFacts(metadata)).toEqual([['Checksum (SHA-256)', 'a'.repeat(64)]]);
  });

  it('R-PUB-026 groups the dependencies by the lists of the pubspec and links only those of the default host', () => {
    const groups = pubDependencies(metadata);
    expect(groups.map((g) => [g.label, g.entries.map((e) => `${e.alternatives[0]!.written} ${e.alternatives[0]!.qualifiers}`)])).toEqual([
      ['dependencies', [
        'http ^1.2.0', 'meta any', 'acme_private ^2.0.0 · https://pub.acme.example', 'acme_git Git · https://git.example/acme/git.git · v1 · pkg',
        'acme_path folder ../acme_path', 'flutter of the SDK flutter',
      ]],
      ['dev_dependencies', ['test ^1.25.0']],
    ]);
    expect(dependencyNames(groups)).toEqual(['http', 'meta', 'test']);
  });

  it('R-PUB-026 gives a kept text with its mark of a cut one, nothing for an empty file or another format', () => {
    expect(pubText(metadata, 'changelog')).toEqual({ file: 'CHANGELOG.md', text: '## 1.4.0\n\n- First.\n', cut: true, masked: 0 });
    expect(pubText(metadata, 'license')).toBeNull();
    const other = { ...metadata, kind: 'rubygems-gem' };
    expect([pubRequires(other), pubDependencies(other), pubFacts(other), pubLinks(other), pubText(other, 'changelog')]).toEqual([[], [], [], [], null]);
  });
});
