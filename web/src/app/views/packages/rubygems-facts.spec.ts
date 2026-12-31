import { rubygemsDependencies, rubygemsDescription, rubygemsFacts, rubygemsLinks, rubygemsPlatforms, rubygemsYankedFiles, rubygemsYankedPlatforms } from './rubygems-facts';
import { dependencyNames } from './version-metadata';

/** A version's metadata as the format's view sends it (formats/rubygems.md R-GEMS-024, internal/formats/rubygems/view.go). */
const metadata = {
  kind: 'rubygems-gem',
  gem: {
    name: 'nokogiri',
    homepage: 'https://nokogiri.org',
    requiredRuby: '>= 3.1, < 3.5.dev',
    requiredRubyGems: '>= 3.3.22',
    rubygemsVersion: '3.6.9',
    email: ['dev@nokogiri.org'],
  },
  authors: ['Mike Dalessio', 'Aaron Patterson'],
  links: [
    { key: 'changelog_uri', value: 'https://nokogiri.org/CHANGELOG.html' },
    { key: 'homepage_uri', value: 'https://nokogiri.org' },
    { key: 'source_code_uri', value: 'https://github.com/sparklemotion/nokogiri' },
    { key: 'build_uri', value: 'javascript:alert(1)' },
  ],
  metadata: [{ key: 'rubygems_mfa_required', value: 'true' }],
  dependencies: [
    { name: 'mini_portile2', requirement: '~> 2.8.2', type: 'runtime', platforms: ['ruby'] },
    { name: 'racc', requirement: '~> 1.4', type: 'runtime' },
    { name: 'rake-compiler', requirement: '~> 1.2', type: 'development', platforms: ['ruby'] },
  ],
  platforms: [
    { platform: 'arm64-darwin', size: 6_501_376, sha256: 'a'.repeat(64), requiredRuby: '>= 3.1, < 3.5.dev' },
    { platform: 'ruby', size: 4_469_248, sha256: 'b'.repeat(64), requiredRuby: '>= 3.1, < 3.5.dev', attestations: true },
    { platform: 'x86_64-linux-gnu', size: 4_120_576, sha256: 'c'.repeat(64), requiredRuby: '>= 3.1, < 3.5.dev' },
  ],
};

describe('A gem version shows its dependencies by type, its facts and its links (R-GEMS-024, R-GEMS-025)', () => {
  it("R-GEMS-025 groups the dependencies by RubyGems' types, runtime first, each with its requirement and the platforms that declare it", () => {
    const groups = rubygemsDependencies(metadata);
    expect(groups.map((g) => g.label)).toEqual(['runtime', 'development']);
    expect(groups[0]!.entries).toEqual([
      { alternatives: [{ name: 'mini_portile2', written: 'mini_portile2', qualifiers: '~> 2.8.2 · ruby' }], mark: null },
      { alternatives: [{ name: 'racc', written: 'racc', qualifiers: '~> 1.4' }], mark: null },
    ]);
    expect(dependencyNames(groups)).toEqual(['mini_portile2', 'racc', 'rake-compiler']);
    expect(rubygemsDependencies({ kind: 'rubygems-gem' })).toEqual([]);
    expect(rubygemsDependencies({ kind: 'cargo-crate', dependencies: metadata.dependencies })).toEqual([]);
  });

  it('R-GEMS-024 states the Ruby and RubyGems required, the RubyGems that built it and the platforms; never a hash', () => {
    expect(rubygemsPlatforms(metadata)).toEqual(['arm64-darwin', 'ruby', 'x86_64-linux-gnu']);
    const facts = rubygemsFacts(metadata);
    expect(facts).toEqual([
      ['Requires Ruby', '>= 3.1, < 3.5.dev'],
      ['Requires RubyGems', '>= 3.3.22'],
      ['Built with RubyGems', '3.6.9'],
      ['Platforms', 'arm64-darwin, ruby, x86_64-linux-gnu'],
    ]);
    expect(facts.some(([, v]) => v.includes('a'.repeat(64)))).toBe(false);
    // What builds its extensions stands before the platforms.
    const runs = [{ kind: 'extensions-fallback' as const, names: ['ext/nokogiri/extconf.rb'] }];
    expect(rubygemsFacts(metadata, runs).slice(-2)[0]).toEqual(['Native extension', 'ext/nokogiri/extconf.rb']);
    // A file per Ruby for one platform, under its content address, names the platform again; it is stated once.
    const perRuby = [...metadata.platforms, { platform: 'arm64-darwin', size: 4096, sha256: 'd'.repeat(64), requiredRuby: '~> 4.0.0' }];
    expect(rubygemsPlatforms({ ...metadata, platforms: perRuby })).toEqual(['arm64-darwin', 'ruby', 'x86_64-linux-gnu']);
    // A gem for any Ruby, built by a RubyGems that wrote no version: only the platforms.
    expect(rubygemsFacts({ kind: 'rubygems-gem', gem: { name: 'rack' }, platforms: [{ platform: 'ruby' }] })).toEqual([['Platforms', 'ruby']]);
  });

  it('R-GEMS-012 names a platform yanked alone apart from those the version is listed for', () => {
    const [mac, ...rest] = metadata.platforms;
    const partly = { ...metadata, platforms: [{ ...mac, yanked: true }, ...rest] };
    expect(rubygemsPlatforms(partly)).toEqual(['ruby', 'x86_64-linux-gnu']);
    expect(rubygemsFacts(partly).slice(-2)).toEqual([
      ['Platforms', 'ruby, x86_64-linux-gnu'],
      ['Yanked platforms', 'arm64-darwin'],
    ]);
    // A build for another Ruby pushed after the yank: the platform is listed again.
    expect(rubygemsYankedPlatforms({ ...partly, platforms: [...partly.platforms, mac] })).toEqual([]);
    expect(rubygemsYankedPlatforms(metadata)).toEqual([]);
  });

  it('R-GEMS-024 names the files of the platforms yanked alone by their SHA-256, each build of one; none of a version yanked whole', () => {
    const [mac, ...rest] = metadata.platforms;
    const other = { ...mac, sha256: 'd'.repeat(64), yanked: true };
    const files = (platforms: unknown[]) => [...rubygemsYankedFiles({ ...metadata, platforms })];
    expect(files([{ ...mac, yanked: true }, ...rest])).toEqual([mac!.sha256]);
    expect(files([{ ...mac, yanked: true }, other, ...rest])).toEqual([mac!.sha256, other.sha256]);
    // The server says it of no file of a version yanked whole, whose mark stands at its title.
    expect(files(metadata.platforms)).toEqual([]);
    expect([...rubygemsYankedFiles({ kind: 'go-module', platforms: [other] })]).toEqual([]);
  });

  it("R-GEMS-024 links the homepage, then the *_uri keys in rubygems.org's order, each address once, an unsafe one to nowhere", () => {
    expect(rubygemsLinks(metadata)).toEqual([
      { label: 'Homepage', text: 'https://nokogiri.org', href: 'https://nokogiri.org/' },
      { label: 'Source repository', text: 'https://github.com/sparklemotion/nokogiri', href: 'https://github.com/sparklemotion/nokogiri' },
      { label: 'Changelog', text: 'https://nokogiri.org/CHANGELOG.html', href: 'https://nokogiri.org/CHANGELOG.html' },
      { label: 'build_uri', text: 'javascript:alert(1)', href: null },
    ]);
    expect(rubygemsLinks({ kind: 'go-module', links: metadata.links })).toEqual([]);
  });

  it('R-GEMS-024 shows the description where it says more than the summary, a paragraph per block of lines, as text', () => {
    const gem = (description?: string) => ({ kind: 'rubygems-gem', gem: { name: 'nokogiri', ...(description === undefined ? {} : { description }) } });
    expect(rubygemsDescription(gem('Nokogiri makes it easy to work with XML.\nIt is fast.\n\n  <b>Standards</b>-compliant.  \n'))).toEqual([
      { text: 'Nokogiri makes it easy to work with XML.\nIt is fast.', verbatim: false },
      { text: '<b>Standards</b>-compliant.', verbatim: false },
    ]);
    expect(rubygemsDescription(gem())).toEqual([]);
    expect(rubygemsDescription({ kind: 'go-module', gem: { description: 'x' } })).toEqual([]);
  });
});
