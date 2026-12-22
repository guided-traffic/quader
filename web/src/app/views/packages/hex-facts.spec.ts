import { hexDependencies, hexDocsPath, hexFacts, hexFileHashes, hexLinks, hexRequires } from './hex-facts';

/*
 * What a Hex release's metadata (internal/formats/hex/view.go, kind hex-package) feeds the blocks of its page (formats/hex.md R-HEX-023):
 * Requires, Package details, the links of mix.exs, the requirements in the tarball's order with an optional one marked, the
 * documentation's path, and the inner checksum behind the tarball's checksums button.
 */

const metadata = {
  kind: 'hex-package',
  package: {
    name: 'acme_billing',
    version: '1.2.0',
    app: 'acme_billing_app',
    elixir: '~> 1.18',
    buildTools: ['mix', 'rebar3'],
    links: [
      { name: 'Source', url: 'https://git.acme.example/billing' },
      { name: 'Wiki', url: 'javascript:alert(1)' },
    ],
  },
  dependencies: [
    { name: 'jason', requirement: '~> 1.4' },
    { name: 'telemetry', requirement: '~> 1.0', optional: true },
    { name: 'acme_core', requirement: '>= 0.9.0', app: 'core' },
  ],
  documentation: true,
  outerChecksum: 'aa'.repeat(32),
  innerChecksum: 'bb'.repeat(32),
};

describe("A Hex release's facts (R-HEX-023)", () => {
  it('R-HEX-023 reads Requires, Package details and the links; a link that is no web address is shown, not linked', () => {
    expect(hexRequires(metadata)).toEqual([['Elixir', '~> 1.18']]);
    expect(hexFacts(metadata)).toEqual([
      ['Build tools', 'mix, rebar3'],
      ['Application', 'acme_billing_app'],
    ]);
    expect(hexLinks(metadata)).toEqual([
      { label: 'Source', text: 'https://git.acme.example/billing', href: 'https://git.acme.example/billing' },
      { label: 'Wiki', text: 'javascript:alert(1)', href: null },
    ]);
    // An Erlang package declares no Elixir, and an application of the package's own name is no fact.
    const erlang = { ...metadata, package: { name: 'acme_core', version: '1.0.0', app: 'acme_core', buildTools: ['rebar3'] } };
    expect(hexRequires(erlang)).toEqual([]);
    expect(hexFacts(erlang)).toEqual([['Build tools', 'rebar3']]);
    expect(hexFacts({ kind: 'cran-package' })).toEqual([]);
  });

  it('R-HEX-023 lists the requirements in their order, an optional one marked and an application named', () => {
    const [group] = hexDependencies(metadata);
    expect(group!.label).toBeNull();
    expect(group!.entries.map((e) => [e.alternatives[0]!.name, e.alternatives[0]!.qualifiers, e.mark])).toEqual([
      ['jason', '~> 1.4', null],
      ['telemetry', '~> 1.0', 'optional'],
      ['acme_core', '>= 0.9.0 · as core', null],
    ]);
    expect(hexDependencies({ ...metadata, dependencies: [] })).toEqual([]);
  });

  it('R-HEX-013 R-UI-283 names the documentation tarball and puts the inner checksum behind the tarball only', () => {
    expect(hexDocsPath(metadata)).toBe('docs/acme_billing-1.2.0.tar.gz');
    expect(hexDocsPath({ ...metadata, documentation: false })).toBeNull();
    expect(hexFileHashes(metadata, 'tarballs/acme_billing-1.2.0.tar')).toEqual([{ label: 'Inner checksum', value: 'bb'.repeat(32), copyLabel: 'Copy the inner checksum' }]);
    expect(hexFileHashes(metadata, 'docs/acme_billing-1.2.0.tar.gz')).toEqual([]);
  });
});
