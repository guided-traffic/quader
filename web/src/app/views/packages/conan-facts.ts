import { safeHttpUrl } from '../../features/packages/package-links';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A Conan version's facts as its page shows them (formats/conan.md R-CONAN-026, R-CONAN-027): the server's metadata of
 * `kind: conan-recipe` (view.go of the format), read from the version's newest recipe revision. The recipe's facts stand in **Package
 * details**, its links among the page's links, its requirements as the one block of dependencies by kind, and its binaries in **Binaries**,
 * each named by its configuration (Q-CONAN-31). The recipe revision, a package ID and a package revision are details with their copy
 * action, never a name (R-UI-283).
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const strs = (v: unknown): string[] => list(v).filter((s): s is string => typeof s === 'string' && s !== '');

/** Whether a version's metadata is a Conan recipe's. */
export function isConanRecipe(m: Record<string, unknown>): boolean {
  return m['kind'] === 'conan-recipe';
}

/** One binary of the newest recipe revision: its configuration's parts, its time, size and details, and whether it is unchecked. */
export interface ConanBinary {
  /** The parts of the configuration (`Linux`, `x86_64`, `gcc 13`, `Release`, `shared`); empty for a binary of no settings and options. */
  readonly configuration: readonly string[];
  readonly packageId: string;
  readonly revision: string;
  /** The package revision's time, RFC 3339; '' where the server sent none. */
  readonly time: string;
  /** How many package revisions the binary has. */
  readonly revisions: number;
  readonly size: number;
  /** Every setting and option of its conaninfo.txt, `name=value`, for its details. */
  readonly settings: readonly string[];
  readonly unchecked: boolean;
}

/** The binaries of the newest recipe revision and how many there are, the rows the server sent being at most 500. */
export interface ConanBinaries {
  readonly rows: readonly ConanBinary[];
  readonly total: number;
}

/** The binaries the server read for the version's page; null for a version without them (another format, a list's row). */
export function conanBinaries(m: Record<string, unknown>): ConanBinaries | null {
  if (!isConanRecipe(m) || !Array.isArray(m['binaries'])) return null;
  const rows = list(m['binaries']).map((v): ConanBinary => {
    const b = rec(v);
    const pairs = (k: string) => list(b[k]).map(rec).map((kv) => `${str(kv['name'])}=${str(kv['value'])}`);
    return {
      configuration: strs(b['configuration']),
      packageId: str(b['packageId']),
      revision: str(b['revision']),
      time: str(b['time']),
      revisions: num(b['revisions']),
      size: num(b['size']),
      settings: [...pairs('settings'), ...pairs('options')],
      unchecked: b['unchecked'] === true,
    };
  });
  return { rows, total: Math.max(num(m['binariesTotal']), rows.length) };
}

/** A binary's name: its configuration's parts joined, or the words for a binary that depends on no setting (a header-only recipe's). */
export function configurationName(b: Pick<ConanBinary, 'configuration'>): string {
  return b.configuration.length > 0 ? b.configuration.join(' · ') : $localize`:@@pkg.conan.any-configuration:Any configuration`;
}

/** Whether a live file of the version is an archive a remote stored past the bounds of its check (formats/conan.md Q-CONAN-49, H-4391). */
export function conanUnchecked(m: Record<string, unknown>): boolean {
  return isConanRecipe(m) && m['unchecked'] === true;
}

/** The kinds of a requirement, in the order a recipe declares them, each by the attribute or method that declares it. */
const KINDS: readonly string[] = ['requires', 'build_requires', 'tool_requires', 'test_requires'];

/**
 * The recipe's requirements as the one block of dependencies (R-UI-221): a group per kind, named by the recipe's own word; each by the
 * package's name and its version or range as written, with the user and channel. A requirement whose name the server could not read stays
 * its text. Every requirement names a package of the format, which links where a repository that holds the version holds it.
 */
export function conanDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isConanRecipe(m)) return [];
  const all = list(m['dependencies']).map(rec);
  return KINDS.flatMap((label): DependencyGroup[] => {
    const entries = all
      .filter((d) => str(d['kind']) === label)
      .map((d): DependencyEntry => {
        const name = str(d['name']);
        return { alternatives: [{ name, written: name || str(d['ref']), qualifiers: name ? str(d['range']) : '' }], mark: null };
      });
    return entries.length > 0 ? [{ label, entries, text: null }] : [];
  });
}

/**
 * The facts of **Package details**: what the recipe says of the package (its type, the Conan version it needs, its author, its settings and
 * options with their defaults) and the newest recipe revision, a hash the page gives its copy action, with how many the repository holds.
 */
export function conanFacts(m: Record<string, unknown>): [string, string][] {
  if (!isConanRecipe(m)) return [];
  const r = rec(m['recipe']);
  const rev = rec(m['revision']);
  const defaults = new Map(list(r['defaultOptions']).map(rec).map((d) => [str(d['name']), str(d['value'])]));
  const options = list(r['options'])
    .map(rec)
    .map((o) => {
      const name = str(o['name']);
      const def = defaults.get(name);
      return def === undefined ? name : `${name}=${def}`;
    })
    .filter((o) => o !== '');
  const reference = [str(r['user']), str(r['channel'])].filter((p) => p !== '').join('/');
  const facts: [string, string][] = [
    [$localize`:@@pkg.conan.user-channel:User and channel`, reference],
    [$localize`:@@pkg.conan.package-type:Package type`, str(r['packageType'])],
    [$localize`:@@pkg.conan.required-conan:Conan version`, str(r['requiredConanVersion'])],
    [$localize`:@@pkg.conan.author:Author`, str(r['author'])],
    [$localize`:@@pkg.conan.settings:Settings`, strs(r['settings']).join(', ')],
    [$localize`:@@pkg.conan.options:Options`, options.join(', ')],
    [$localize`:@@pkg.conan.recipe-revisions:Recipe revisions`, num(rev['count']) > 0 ? String(num(rev['count'])) : ''],
    [$localize`:@@pkg.conan.recipe-revision:Newest recipe revision`, str(rev['revision'])],
  ];
  return facts.filter((f) => f[1] !== '');
}

/** The version's links (R-UI-221) as the recipe names them, an address once; one that is no http or https address stays text. */
export function conanLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isConanRecipe(m)) return [];
  const r = rec(m['recipe']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, str(r['homepage']).trim()],
    [$localize`:@@pkg.conan.recipe-url:Recipe source`, str(r['url']).trim()],
  ];
  return entries
    .filter(([, url], i) => url !== '' && entries.findIndex((e) => e[1] === url) === i)
    .map(([label, url]) => ({ label, text: url, href: safeHttpUrl(url) }));
}
