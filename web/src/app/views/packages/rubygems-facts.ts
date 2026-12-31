import { PackageVersion } from '../../api/packages-api';
import { safeHttpUrl } from '../../features/packages/package-links';
import { DependencyEntry, DependencyGroup, DescriptionBlock, MetadataLink, runNames } from './version-metadata';

/*
 * A gem version's facts as its page shows them (formats/rubygems.md R-GEMS-024, R-GEMS-025): the server's metadata of `kind: rubygems-gem`
 * (view.go of the format) read into the block of dependencies grouped by RubyGems' own types, the facts of **Package details** (the Ruby
 * and the RubyGems it requires, the RubyGems that built it, what builds its extensions, its platforms and those yanked alone) and the links (the homepage and the specification's `*_uri`
 * keys). A file's SHA-256 is a detail (R-UI-283): it stands with the version's files, never here.
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const strs = (v: unknown): string[] => list(v).filter((s): s is string => typeof s === 'string' && s !== '');

/** Whether a version's metadata is a gem's. */
export function isGem(m: Record<string, unknown>): boolean {
  return m['kind'] === 'rubygems-gem';
}

/** RubyGems' types of a dependency (Gem::Dependency::TYPES), in the order `gem dependency` lists them: the group's label as written. */
const TYPES: readonly string[] = ['runtime', 'development'];

/**
 * The version's dependencies as the one block of dependencies (R-UI-221): a group per type, runtime first, each named by RubyGems' word;
 * each dependency by the gem's name as written (R-GEMS-003), its requirement and, where not every file of the version declares it, the
 * platforms whose files do. The name links where the repositories hold the gem.
 */
export function rubygemsDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isGem(m)) return [];
  const all = list(m['dependencies']).map(rec);
  return TYPES.flatMap((type): DependencyGroup[] => {
    const entries = all
      .filter((d) => str(d['type']) === type)
      .flatMap((d): DependencyEntry[] => {
        const name = str(d['name']);
        if (name === '') return [];
        const qualifiers = [str(d['requirement']), strs(d['platforms']).join(', ')].filter((q) => q !== '');
        return [{ alternatives: [{ name, written: name, qualifiers: qualifiers.join(' · ') }], mark: null }];
      });
    return entries.length > 0 ? [{ label: type, entries, text: null }] : [];
  });
}

/**
 * The gem's description where it says more than its summary (the summary stands under the name): its paragraphs, split at blank lines and
 * each wrapped at the page's width; a gem's description is plain text, never markup.
 */
export function rubygemsDescription(m: Record<string, unknown>): DescriptionBlock[] {
  if (!isGem(m)) return [];
  return str(rec(m['gem'])['description'])
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter((p) => p !== '')
    .map((text) => ({ text, verbatim: false }));
}

/** The platforms of the version's files, yanked alone or not, in the server's order (by platform). */
function platformsWhere(m: Record<string, unknown>, yanked: boolean): string[] {
  if (!isGem(m)) return [];
  const names = list(m['platforms'])
    .map(rec)
    .filter((p) => (p['yanked'] === true) === yanked)
    .map((p) => str(p['platform']))
    .filter((p) => p !== '');
  return [...new Set(names)];
}

/** The platforms the version is listed for; `ruby` is the pure-Ruby gem's. */
export function rubygemsPlatforms(m: Record<string, unknown>): string[] {
  return platformsWhere(m, false);
}

/** The platforms whose files are yanked while the version is not (R-GEMS-012, Q-GEMS-12791); none of a version yanked whole. */
export function rubygemsYankedPlatforms(m: Record<string, unknown>): string[] {
  const listed = rubygemsPlatforms(m);
  return platformsWhere(m, true).filter((p) => !listed.includes(p));
}

/**
 * The SHA-256 of each file of a platform yanked alone, by which the tab **Files** marks it (R-GEMS-024, Q-GEMS-38900); none of a version
 * yanked whole, whose mark stands at its title: the server states the yank of no single file there.
 */
export function rubygemsYankedFiles(m: Record<string, unknown>): ReadonlySet<string> {
  if (!isGem(m)) return new Set();
  const yanked = list(m['platforms'])
    .map(rec)
    .filter((p) => p['yanked'] === true);
  return new Set(yanked.map((p) => str(p['sha256'])).filter((sha) => sha !== ''));
}

/**
 * The facts of **Package details**: the Ruby and the RubyGems the gem requires (absent where it runs on any), the RubyGems that built it,
 * the files that build its native extensions (`runs`, Q-GEMS-8430), the platforms it is listed for and those yanked alone; an absent one is
 * left out.
 */
export function rubygemsFacts(m: Record<string, unknown>, runs?: PackageVersion['runs']): [string, string][] {
  if (!isGem(m)) return [];
  const g = rec(m['gem']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.rubygems.required-ruby:Requires Ruby`, str(g['requiredRuby'])],
    [$localize`:@@pkg.rubygems.required-rubygems:Requires RubyGems`, str(g['requiredRubyGems'])],
    [$localize`:@@pkg.rubygems.built-with:Built with RubyGems`, str(g['rubygemsVersion'])],
    [$localize`:@@pkg.rubygems.extensions:Native extension`, runNames(runs, 'extensions', 'extensions-fallback').join(', ')],
    [$localize`:@@pkg.rubygems.platforms:Platforms`, rubygemsPlatforms(m).join(', ')],
    [$localize`:@@pkg.rubygems.yanked-platforms:Yanked platforms`, rubygemsYankedPlatforms(m).join(', ')],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The labels of the `*_uri` keys rubygems.org shows as links, in its order; another such key is labelled by itself. */
function uriLabels(): readonly (readonly [string, string])[] {
  return [
    ['homepage_uri', $localize`:@@pkg.meta.homepage:Homepage`],
    ['source_code_uri', $localize`:@@pkg.meta.source:Source repository`],
    ['changelog_uri', $localize`:@@pkg.rubygems.changelog:Changelog`],
    ['documentation_uri', $localize`:@@pkg.meta.documentation:Documentation`],
    ['bug_tracker_uri', $localize`:@@pkg.meta.bugs:Issue tracker`],
    ['wiki_uri', $localize`:@@pkg.rubygems.wiki:Wiki`],
    ['mailing_list_uri', $localize`:@@pkg.meta.mailing-list:Mailing list`],
    ['funding_uri', $localize`:@@pkg.rubygems.funding:Funding`],
  ];
}

/**
 * The version's links (R-UI-221): the homepage the specification names, then its `*_uri` keys, those rubygems.org knows by its label in
 * its order and any other by its key; an address the homepage already names, and one that is no http or https address, link nowhere twice.
 */
export function rubygemsLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isGem(m)) return [];
  const labels = uriLabels();
  const pairs = list(m['links'])
    .map(rec)
    .map((p) => [str(p['key']), str(p['value']).trim()] as const)
    .filter(([k, v]) => k !== '' && v !== '');
  const rank = (k: string): number => {
    const i = labels.findIndex(([key]) => key === k);
    return i < 0 ? labels.length : i;
  };
  const ordered = [...pairs].sort((a, b) => rank(a[0]) - rank(b[0]));
  const out: MetadataLink[] = [];
  const seen = new Set<string>();
  const add = (label: string, url: string): void => {
    if (url === '' || seen.has(url)) return;
    seen.add(url);
    out.push({ label, text: url, href: safeHttpUrl(url) });
  };
  add(labels[0]![1], str(rec(m['gem'])['homepage']).trim());
  for (const [key, url] of ordered) add(labels.find(([k]) => k === key)?.[1] ?? key, url);
  return out;
}
