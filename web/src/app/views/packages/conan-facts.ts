import { PackageFile } from '../../api/packages-api';
import { safeHttpUrl } from '../../features/packages/package-links';
import { UpstreamGoneLike } from '../../shared/ui/deprecation-mark';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A Conan version's facts as its page shows them (formats/conan.md R-CONAN-026, R-CONAN-027): the server's metadata of
 * `kind: conan-recipe` (view.go of the format), read from the version's newest recipe revision. The recipe's facts stand in **Package
 * details**, its links among the page's links, its requirements as the one block of dependencies by kind. Its tab **Revisions** lists the
 * recipe revisions the repository holds by their time, the newest marked Latest, and of the chosen one the recipe's files and the binaries,
 * each named by its configuration (Q-CONAN-31). The recipe revision, a package ID and a package revision are details with their copy
 * action, never a name (R-UI-283). A remote's revision its upstream no longer lists carries `upstreamGone` (R-REPO-079, Q-CONAN-79).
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

/** One binary of a recipe revision: its configuration's parts, its time, size and details, and whether it is unchecked. */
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
  /** The upstream no longer lists the binary's newest package revision (R-REPO-079); null while it does. */
  readonly upstreamGone: UpstreamGoneLike | null;
}

/** One recipe revision the repository holds: its hash (a detail), its time, which names it, and its binaries with how many there are. */
export interface ConanRevision {
  readonly revision: string;
  readonly time: string;
  readonly binaries: readonly ConanBinary[];
  readonly binariesTotal: number;
  /** The upstream no longer lists the recipe revision (R-REPO-079); null while it does. */
  readonly upstreamGone: UpstreamGoneLike | null;
}

/** An upload of the version that has not finished (R-CONAN-014): its recipe revision, a binary's package ID, its last file's time, its files. */
export interface ConanPending {
  readonly revision: string;
  /** '' for an unfinished recipe revision. */
  readonly packageId: string;
  readonly time: string;
  readonly files: number;
}

/** The recipe revisions of a version, the newest first, its unfinished uploads, and whether its times are an upstream's (a remote's). */
export interface ConanRevisions {
  readonly revisions: readonly ConanRevision[];
  readonly pending: readonly ConanPending[];
  readonly upstream: boolean;
}

function binaryOf(v: unknown): ConanBinary {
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
    upstreamGone: goneOf(b['upstreamGone']),
  };
}

/** The mark of a revision its upstream no longer lists, `{at}` as the version's (R-REPO-079); null for none or one without its time. */
function goneOf(v: unknown): UpstreamGoneLike | null {
  const at = str(rec(v)['at']);
  return at ? { at } : null;
}

/** The recipe revisions the server read for the version's page; null for a version without them (another format, a list's row). */
export function conanRevisions(m: Record<string, unknown>): ConanRevisions | null {
  if (!isConanRecipe(m) || !Array.isArray(m['revisions'])) return null;
  const revisions = list(m['revisions'])
    .map(rec)
    .map((r): ConanRevision => {
      const binaries = list(r['binaries']).map(binaryOf);
      return {
        revision: str(r['revision']),
        time: str(r['time']),
        binaries,
        binariesTotal: Math.max(num(r['binariesTotal']), binaries.length),
        upstreamGone: goneOf(r['upstreamGone']),
      };
    })
    .filter((r) => r.revision !== '');
  const pending = list(m['pending'])
    .map(rec)
    .map((p): ConanPending => ({ revision: str(p['revision']), packageId: str(p['packageId']), time: str(p['time']), files: num(p['files']) }));
  return { revisions, pending, upstream: m['upstream'] === true };
}

/**
 * The folder of an unfinished upload among the repository's files (R-CONAN-014): `<name>/<version>/<user>/<channel>/<rrev>/export` for a
 * recipe revision's, `…/<rrev>/package/<package ID>` for a binary's, `_` for a reference without user and channel. Where its files are
 * deleted.
 */
export function conanPendingPath(m: Record<string, unknown>, p: ConanPending): string[] {
  const base = [...conanVersionPath(m), p.revision];
  return p.packageId ? [...base, 'package', p.packageId] : [...base, 'export'];
}

/** The version's folder among the repository's files: `<name>/<version>/<user>/<channel>`, `_` for a missing user and channel. */
export function conanVersionPath(m: Record<string, unknown>): string[] {
  const r = rec(m['recipe']);
  return [str(r['name']), str(r['version']), str(r['user']) || '_', str(r['channel']) || '_'];
}

/**
 * The folder of a recipe revision with its binaries, `…/<rrev>`, or of one binary with its package revisions, `…/<rrev>/package/<package
 * ID>`: what Delete on the tab Revisions removes (R-CONAN-015, Q-CONAN-76).
 */
export function conanPartPath(m: Record<string, unknown>, rev: ConanRevision, binary?: ConanBinary): string {
  return [...conanVersionPath(m), rev.revision, ...(binary ? ['package', binary.packageId] : [])].join('/');
}

/**
 * A stored file of a Conan version: `<name>/<version>/<user>/<channel>/<rrev>/export/<file>` for the recipe's, and
 * `…/<rrev>/package/<package ID>/<package revision>/<file>` for a binary's (formats/conan.md R-CONAN-005).
 */
const CONAN_FILE = /^(?:[^/]+\/){4}([0-9a-f]{32,40})\/(?:export\/(.+)|package\/([0-9a-f]{40})\/([0-9a-f]{32,40})\/(.+))$/;

/** A file of a revision by its name within the revision (`conanfile.py`, `conan_package.tgz`), never by the hashes of its path. */
export interface ConanFileRow {
  readonly name: string;
  readonly file: PackageFile;
}

/** A binary of the revision with the files of its newest package revision, its archive first. */
export interface ConanBinaryRow {
  readonly binary: ConanBinary;
  readonly files: readonly ConanFileRow[];
}

/** What the revision's part of the page lists: the recipe's files, conanfile.py first, and its binaries by configuration. */
export interface ConanRevisionFiles {
  readonly recipe: readonly ConanFileRow[];
  readonly binaries: readonly ConanBinaryRow[];
}

/** The order of a part's files: the one a person looks for first, then the rest by name. */
function byRole(first: readonly string[]): (a: ConanFileRow, b: ConanFileRow) => number {
  const rank = (n: string) => (first.includes(n) ? first.indexOf(n) : first.length);
  return (a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name);
}

/**
 * The files of one recipe revision, each named by its name within the revision (R-UI-283): its recipe's and, per binary the server named,
 * those of its newest package revision, the binaries by their configuration's name. A path is listed once, by the first repository that
 * holds it.
 */
export function conanRevisionFiles(rev: ConanRevision, files: readonly PackageFile[]): ConanRevisionFiles {
  const recipe: ConanFileRow[] = [];
  const binary = new Map<string, ConanFileRow[]>();
  const seen = new Set<string>();
  for (const file of files) {
    const p = CONAN_FILE.exec(file.path);
    if (!p || p[1] !== rev.revision || seen.has(file.path)) continue;
    seen.add(file.path);
    const [, , exported, packageId, packageRevision, name] = p;
    if (exported !== undefined) {
      recipe.push({ name: exported, file });
    } else {
      const key = `${packageId}/${packageRevision}`;
      binary.set(key, [...(binary.get(key) ?? []), { name: name!, file }]);
    }
  }
  const binaryOrder = byRole(['conan_package.tgz', 'conaninfo.txt', 'conanmanifest.txt']);
  return {
    recipe: recipe.sort(byRole(['conanfile.py', 'conanmanifest.txt', 'conan_export.tgz', 'conan_sources.tgz'])),
    binaries: rev.binaries
      .map((b) => ({ binary: b, files: (binary.get(`${b.packageId}/${b.revision}`) ?? []).sort(binaryOrder) }))
      .sort((a, b) => configurationName(a.binary).localeCompare(configurationName(b.binary))),
  };
}

/**
 * The manifest a package signing plugin signs (R-CONAN-029, Q-CONAN-34): a recipe revision's `conanmanifest.txt`, whose member
 * `signatures` is the revision's state; null where the repository holds none of it.
 */
export function conanRecipeManifest(rev: ConanRevision, files: readonly PackageFile[]): PackageFile | null {
  return files.find((f) => {
    const p = CONAN_FILE.exec(f.path);
    return p !== null && p[1] === rev.revision && p[2] === 'conanmanifest.txt';
  }) ?? null;
}

/** A binary's manifest, the one its package revision's signature covers (R-CONAN-029); null where its row holds none. */
export function conanBinaryManifest(row: ConanBinaryRow): PackageFile | null {
  return row.files.find((f) => f.name === 'conanmanifest.txt')?.file ?? null;
}

/** Whether a manifest carries a signature at all: a state other than `none`, which the tab Revisions marks (R-CONAN-029). */
export function conanSigned(f: PackageFile | null): boolean {
  const state = f?.signatures?.state;
  return state !== undefined && state !== 'none';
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
