import { cargoCrate, cargoDependencies, cargoFeatures, cargoLinks, crateKey } from './cargo-facts';
import { dependencyNames } from './version-metadata';

/** A version's metadata as the format's view sends it (formats/cargo.md R-CARGO-023, internal/formats/cargo/view.go). */
const metadata = {
  kind: 'cargo-crate',
  crate: {
    name: 'Acme-Http',
    version: '2.1.0',
    rustVersion: '1.74',
    links: 'acmehttp',
    authors: ['Platform team'],
    categories: ['network-programming'],
    homepage: 'https://acme.example/http',
    documentation: 'javascript:alert(1)',
    repository: 'https://git.example/acme/http',
  },
  dependencies: [
    { name: 'acme-core', req: '^1.2', kind: 'normal', optional: false, defaultFeatures: true, features: [] },
    { name: 'tls', package: 'rustls', req: '^0.23', kind: 'normal', optional: true, defaultFeatures: true, features: [], registry: 'https://github.com/rust-lang/crates.io-index' },
    { name: 'winapi', req: '^0.3', kind: 'normal', optional: false, defaultFeatures: true, features: [], target: 'cfg(windows)' },
    { name: 'cc', req: '^1', kind: 'build', optional: false, defaultFeatures: true, features: [] },
    { name: 'other', req: '1', kind: 'dev', optional: false, defaultFeatures: true, features: [], registry: 'sparse+https://crates.example/index/' },
  ],
  features: [
    { name: 'default', enables: ['tls'] },
    { name: 'tls', enables: ['dep:tls'] },
    { name: 'trace', enables: [] },
  ],
  checksum: 'a'.repeat(64),
};

describe('A crate version shows its crate, its dependencies by kind and its features (R-CARGO-023)', () => {
  it('R-CARGO-023 reads the block Crate, the checksum a detail of it', () => {
    const crate = {
      name: 'Acme-Http',
      rustVersion: '1.74',
      links: 'acmehttp',
      licenseFile: '',
      authors: ['Platform team'],
      categories: ['network-programming'],
      buildScripts: [],
      procMacro: false,
      checksum: 'a'.repeat(64),
    };
    expect(cargoCrate(metadata)).toEqual(crate);
    const runs = [{ kind: 'build-script' as const, names: ['build.rs'] }, { kind: 'proc-macro' as const, names: [] }];
    expect(cargoCrate(metadata, runs)).toEqual({ ...crate, buildScripts: ['build.rs'], procMacro: true });
    expect(cargoCrate({ kind: 'go-module' })).toBeNull();
  });

  it("R-CARGO-023 groups the dependencies by Cargo's tables, a renamed one with its package, a target and another registry named", () => {
    const groups = cargoDependencies(metadata);
    expect(groups.map((g) => g.label)).toEqual(['dependencies', 'build-dependencies', 'dev-dependencies']);
    expect(groups[0]!.entries).toEqual([
      { alternatives: [{ name: 'acme_core', written: 'acme-core', qualifiers: '^1.2' }], mark: null },
      { alternatives: [{ name: 'rustls', written: 'tls', qualifiers: '^0.23 · package rustls · crates.io' }], mark: 'optional' },
      { alternatives: [{ name: 'winapi', written: 'winapi', qualifiers: '^0.3 · cfg(windows)' }], mark: null },
    ]);
    // A crate of another registry is no package of these repositories: it stays text.
    expect(groups[2]!.entries[0]!.alternatives[0]!.name).toBe('');
    expect(dependencyNames(groups)).toEqual(['acme_core', 'rustls', 'winapi', 'cc']);
    expect(cargoDependencies({ kind: 'cargo-crate' })).toEqual([]);
  });

  it('R-CARGO-023 lists each feature with what it enables, and the links that are http or https', () => {
    expect(cargoFeatures(metadata)).toEqual([
      { name: 'default', enables: 'tls' },
      { name: 'tls', enables: 'dep:tls' },
      { name: 'trace', enables: '' },
    ]);
    expect(cargoLinks(metadata).map((l) => [l.label, l.href])).toEqual([
      ['Homepage', 'https://acme.example/http'],
      ['Documentation', null],
      ['Source repository', 'https://git.example/acme/http'],
    ]);
    expect(crateKey('Acme-Http')).toBe('acme_http');
  });
});
