import { PackageFile } from '../../api/packages-api';
import { safeHttpUrl } from '../../features/packages/package-links';
import { HashFact } from '../../shared/ui/hash-details';
import { DependencyEntry, DependencyGroup, DescriptionBlock, MetadataLink } from './version-metadata';

/*
 * An R package version's facts as its page shows them (formats/cran.md R-CRAN-024, R-CRAN-025): the server's metadata of
 * `kind: cran-package` (view.go of the format) read into the DESCRIPTION's text, **Package details** (author, maintainer, the publication
 * date), **Requires** (the R version of Depends, SystemRequirements, whether it needs compilation), the DESCRIPTION's URL and BugReports
 * as links, the five fields of dependencies by kind, and the table **Files**: the source package and each binary, one row named by its
 * platform and R version. A file's MD5 and SHA-256 are details (R-UI-283): they stand behind the row's checksums button with a copy
 * action, never as a title or a column.
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** One package file of a version as the metadata's members `source` and `binaries` describe it. */
export interface CranFile {
  /** `<dir>/<file>`, the path of the file item. */
  readonly path: string;
  readonly file: string;
  /** `windows`, `macos` or R 4.6's system (`linux`); "" for the source package. */
  readonly platform: string;
  /** The binary tree's build (`sonoma-arm64`, `noble-x86_64`); "" for Windows and the source package. */
  readonly build: string;
  /** The R version of the binary's tree (`4.6`); "" for the source package. */
  readonly rVersion: string;
  readonly md5: string;
}

/** One row of the table **Files**: the file the metadata describes and the stored file the API lists at its path (null for none). */
export interface CranFileRow {
  readonly view: CranFile;
  readonly file: PackageFile | null;
}

/** Whether a version's metadata is an R package's. */
export function isCranPackage(m: Record<string, unknown>): boolean {
  return m['kind'] === 'cran-package';
}

function fileOf(v: unknown): CranFile {
  const f = rec(v);
  return {
    path: str(f['path']),
    file: str(f['file']),
    platform: str(f['platform']),
    build: str(f['build']),
    rVersion: str(f['rVersion']),
    md5: str(f['md5']),
  };
}

/** The version's files: its source package first, then its binaries in the server's order; none for metadata that is no R package's. */
export function cranFiles(m: Record<string, unknown>): CranFile[] {
  if (!isCranPackage(m)) return [];
  const source = m['source'] === undefined ? [] : [fileOf(m['source'])];
  return [...source, ...list(m['binaries']).map(fileOf)].filter((f) => f.path !== '');
}

/** The rows of the table **Files**: each file of the metadata with the stored file at its path, whose download and marks it carries. */
export function cranFileRows(m: Record<string, unknown>, files: readonly PackageFile[]): CranFileRow[] {
  const byPath = new Map(files.map((f) => [f.path, f] as const));
  return cranFiles(m).map((view) => ({ view, file: byPath.get(view.path) ?? null }));
}

/** A file's platform as a person names it: the source package, Windows, macOS or R 4.6's Linux, with the binary tree's build after it. */
export function cranPlatformName(f: CranFile): string {
  switch (f.platform) {
    case '':
      return $localize`:@@pkg.cran.source:Source package`;
    case 'windows':
      return 'Windows';
    case 'macos':
      return f.build === '' ? 'macOS' : `macOS ${f.build}`;
    case 'linux':
      return f.build === '' ? 'Linux' : `Linux ${f.build}`;
    default:
      return f.build === '' ? f.platform : `${f.platform} ${f.build}`;
  }
}

/** A file's MD5 beside its SHA-256 and SHA-1 (R-CRAN-024, R-UI-283): the checksum an index's `MD5sum` names; none for a file it lacks. */
export function cranFileHashes(m: Record<string, unknown>, path: string): HashFact[] {
  const md5 = cranFiles(m).find((f) => f.path === path)?.md5 ?? '';
  return md5 === '' ? [] : [{ label: $localize`:@@hash.md5:MD5`, value: md5, copyLabel: $localize`:@@hash.copy-md5:Copy MD5` }];
}

/** The DESCRIPTION's Description in its paragraphs, as text: R's continuation lines are joined, a line of " ." parts two paragraphs. */
export function cranDescription(m: Record<string, unknown>): DescriptionBlock[] {
  if (!isCranPackage(m)) return [];
  return str(rec(m['package'])['description'])
    .split(/\n\s*\.?\s*\n/)
    .map((p) => p.split(/\s+/).filter((w) => w !== '').join(' '))
    .filter((p) => p !== '')
    .map((text) => ({ text, verbatim: false }));
}

/** A field's value on one line, as R's index writes it: continuation lines joined by a space. */
function flat(v: unknown): string {
  return str(v).split(/\s+/).filter((w) => w !== '').join(' ');
}

/**
 * The facts of **Package details**: the author and the maintainer as the DESCRIPTION writes them, and its Date/Publication, which only a
 * package CRAN published carries; an absent one is left out. The licence stands in the head, the time of the upload or the fetch too.
 */
export function cranFacts(m: Record<string, unknown>): [string, string][] {
  if (!isCranPackage(m)) return [];
  const p = rec(m['package']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.cran.author:Author`, flat(p['author'])],
    [$localize`:@@pkg.cran.maintainer:Maintainer`, flat(p['maintainer'])],
    [$localize`:@@pkg.cran.published:Published on CRAN`, flat(p['published'])],
  ];
  return entries.filter((e) => e[1] !== '');
}

/**
 * **Requires**: the R version Depends names (`>= 4.1.0`), SystemRequirements as written, and whether the package needs compilation, which
 * the DESCRIPTION says, or its src/ directory for a source package without the field (Q-CRAN-60); an absent one is left out.
 */
export function cranRequires(m: Record<string, unknown>): { readonly label: string; readonly value: string; readonly code: boolean }[] {
  if (!isCranPackage(m)) return [];
  const r = rec(m['requires']);
  const compile = r['needsCompilation'];
  const entries = [
    { label: 'R', value: flat(r['r']), code: true },
    { label: $localize`:@@pkg.cran.system-requirements:System requirements`, value: flat(r['systemRequirements']), code: false },
    {
      label: $localize`:@@pkg.cran.needs-compilation:Needs compilation`,
      value: compile === true ? $localize`:@@pkg.cran.compile-yes:Yes, from its source package` : compile === false ? $localize`:@@pkg.cran.compile-no:No` : '',
      code: false,
    },
  ];
  return entries.filter((e) => e.value !== '');
}

/** An address's host as a link's label (`github.com`), or the address itself where it names none. */
function hostOf(u: string): string {
  try {
    return new URL(u).host || u;
  } catch {
    return u;
  }
}

/**
 * The DESCRIPTION's links: each address of URL (a list R separates by commas or white space), the first as the homepage and each
 * further one by its host, and BugReports; text that is no http or https address is shown, not linked.
 */
export function cranLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isCranPackage(m)) return [];
  const p = rec(m['package']);
  const urls = str(p['url'])
    .split(/[,\s]+/)
    .filter((u) => u !== '')
    .map((u, i): MetadataLink => ({ label: i === 0 ? $localize`:@@pkg.meta.homepage:Homepage` : hostOf(u), text: u, href: safeHttpUrl(u) }));
  const bugs = flat(p['bugReports']);
  return [...urls, ...(bugs === '' ? [] : [{ label: $localize`:@@pkg.cran.bug-reports:Bug reports`, text: bugs, href: safeHttpUrl(bugs) }])];
}

/** R's five fields of dependencies, in R's order: the group's label, as the DESCRIPTION writes it. */
const KINDS: readonly string[] = ['Depends', 'Imports', 'LinkingTo', 'Suggests', 'Enhances'];

/**
 * The version's dependencies as the one block of dependencies (R-UI-221): a group per field of the DESCRIPTION, each package by its name
 * with its constraint, linked where a repository that holds the version holds it; one of R's base packages is named, never linked, and
 * marked as part of R. A field Quader could not read stands as its text.
 */
export function cranDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isCranPackage(m)) return [];
  const all = list(m['dependencies']).map(rec);
  const base = $localize`:@@pkg.cran.base:part of R`;
  return KINDS.flatMap((label): DependencyGroup[] => {
    const of = all.filter((d) => str(d['kind']) === label);
    const text = of.find((d) => str(d['name']) === '' && str(d['text']) !== '');
    if (text) return [{ label, entries: [], text: str(text['text']) }];
    const entries = of.flatMap((d): DependencyEntry[] => {
      const written = str(d['name']);
      if (written === '') return [];
      const isBase = d['base'] === true;
      return [{ alternatives: [{ name: isBase ? '' : written, written, qualifiers: str(d['constraint']) }], mark: isBase ? base : null }];
    });
    return entries.length > 0 ? [{ label, entries, text: null }] : [];
  });
}

/**
 * The mark of a version in a package's list (R-CRAN-024, Q-CRAN-120), by the state the server answers with the version's copies:
 * **Current** is the one install.packages installs, a local repository's highest or the current entry of the index a remote stores;
 * **Archived** is a local repository's every other, still installable by its version through `Meta/archive.rds`. A version only a remote
 * holds and its index does not list has no mark. `where` names the repositories a Current is current in, in its tip, and where `named`
 * also as `place` beside the badge, "in cran-local": a page whose local and remote mark different versions Current says whose each is
 * (H-4660, Q-UI-2576). The place stands outside the badge, so that it may wrap under it where the column is narrow.
 */
export function cranVersionMark(
  state: string | null,
  where: string | null = null,
  named = false,
): { readonly text: string; readonly tip: string; readonly current: boolean; readonly place: string | null } | null {
  switch (state) {
    case 'current':
      return {
        text: $localize`:@@pkg.cran.current:Current`,
        tip: where
          ? $localize`:@@pkg.cran.current-in-tip:This version is current in the index of ${where}:repository:: install.packages installs it from there.`
          : $localize`:@@pkg.cran.current-tip:The index lists this version: install.packages installs it.`,
        current: true,
        place: where && named ? $localize`:@@pkg.cran.current-in:in ${where}:repository:` : null,
      };
    case 'archived':
      return {
        text: $localize`:@@pkg.cran.archived:Archived`,
        tip: $localize`:@@pkg.cran.archived-tip:Still installable by its version, through the repository's archive.`,
        current: false,
        place: null,
      };
    default:
      return null;
  }
}
