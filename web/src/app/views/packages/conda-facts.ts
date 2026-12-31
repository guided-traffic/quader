import { PackageFile, PackageVersion } from '../../api/packages-api';
import { safeHttpUrl } from '../../features/packages/package-links';
import { HashFact } from '../../shared/ui/hash-details';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A conda version's facts as its page shows them (formats/conda.md R-CONDA-022): the server's metadata of `kind: conda-package` (view.go
 * of the format) read into the links of about.json (home, documentation, source), the facts of **Package details** (the subdirs that hold
 * it, its noarch kind), the table **Files** (one row per file: its subdir, its build, its kind, size and time, and the mark of a remote's
 * file no upstream record named, R-CONDA-014), and the blocks **depends** and **constrains** of its files. A file's MD5 and SHA-256 are
 * details (R-UI-283): they stand behind the file's checksums button with a copy action, never as a title or a column.
 */

/** What the path of a link script says (R-CONDA-11570): `<folder>/.<package>-<action>.sh`, `.bat` on Windows. */
export interface LinkScript {
  /** The package it is named for: it runs when a client links or removes that one. */
  readonly package: string;
  readonly action: string;
  readonly windows: boolean;
}

/** The link script at a path, null for a path of another form. */
export function linkScript(path: string): LinkScript | null {
  const m = /\/\.(.+)-(pre-link|post-link|pre-unlink|post-unlink)\.(sh|bat)$/iu.exec(path);
  return m && { package: m[1]!, action: m[2]!.toLowerCase(), windows: m[3]!.toLowerCase() === 'bat' };
}

/** One file of a conda version as the metadata's member `files` describes it. */
export interface CondaFile {
  /** `<subdir>/<file name>`, the path of the file item. */
  readonly path: string;
  readonly subdir: string;
  readonly file: string;
  readonly build: string;
  /** `conda` for a `.conda` file, `tar.bz2` for the older form. */
  readonly type: string;
  /** `python` or `generic` for a noarch package, "" for one built for its subdir. */
  readonly noarch: string;
  readonly depends: readonly CondaDepend[];
  readonly constrains: readonly CondaDepend[];
  readonly md5: string;
  /** A remote's file whose upstream's indexes named no record, stored without the record's check (Q-CONDA-41). */
  readonly unverified: boolean;
}

/** An entry of `depends` or `constrains`: the package's name ("" where the entry starts with none) and the spec after it. */
export interface CondaDepend {
  readonly name: string;
  readonly spec: string;
}

/** One row of the table **Files**: the file the metadata describes and the stored file the API lists at its path (null for none). */
export interface CondaFileRow {
  readonly view: CondaFile;
  readonly file: PackageFile | null;
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** Whether a version's metadata is a conda package's. */
export function isCondaPackage(m: Record<string, unknown>): boolean {
  return m['kind'] === 'conda-package';
}

function depends(v: unknown): CondaDepend[] {
  return list(v)
    .map(rec)
    .map((d) => ({ name: str(d['name']), spec: str(d['spec']) }))
    .filter((d) => d.name !== '' || d.spec !== '');
}

/** The files of a version's metadata, in the server's order (by subdir and file name); none for metadata that is no conda package's. */
export function condaFiles(m: Record<string, unknown>): CondaFile[] {
  if (!isCondaPackage(m)) return [];
  return list(m['files'])
    .map(rec)
    .map((f) => ({
      path: str(f['path']),
      subdir: str(f['subdir']),
      file: str(f['file']),
      build: str(f['build']),
      type: str(f['type']),
      noarch: str(f['noarch']),
      depends: depends(f['depends']),
      constrains: depends(f['constrains']),
      md5: str(f['md5']),
      unverified: f['unverified'] === true,
    }))
    .filter((f) => f.path !== '');
}

/** Whether the server cut the version's files at its bound (500, view.go's maxViewFiles). */
export function condaFilesCut(m: Record<string, unknown>): boolean {
  return isCondaPackage(m) && m['filesCut'] === true;
}

/** The rows of the table **Files**: each file of the metadata with the stored file at its path, whose download and marks it carries. */
export function condaFileRows(m: Record<string, unknown>, files: readonly PackageFile[]): CondaFileRow[] {
  const byPath = new Map(files.map((f) => [f.path, f] as const));
  return condaFiles(m).map((view) => ({ view, file: byPath.get(view.path) ?? null }));
}

/** The facts of **Package details**: the subdirs that hold the version, its noarch kind, and that no file has a link script; an absent one is left out. */
export function condaFacts(m: Record<string, unknown>, runs?: PackageVersion['runs']): [string, string][] {
  const files = condaFiles(m);
  const subdirs = [...new Set(files.map((f) => f.subdir).filter((s) => s !== ''))];
  const noarch = [...new Set(files.map((f) => f.noarch).filter((n) => n !== ''))];
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.conda-subdirs:Subdirs`, subdirs.join(', ')],
    [$localize`:@@pkg.meta.conda-noarch:Noarch`, noarch.join(', ')],
    // Said only once the list of every file is read (R-CONDA-11570); the scripts a version has stand below the facts.
    [$localize`:@@pkg.meta.conda-scripts:Link scripts`, runs?.length === 0 ? $localize`:@@pkg.meta.conda-scripts-none:none in the package's list of files` : ''],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The links of about.json (R-CONDA-022): the home page, the documentation and the source, those the package names. */
export function condaLinks(m: Record<string, unknown>): MetadataLink[] {
  const entries: [string, unknown][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, m['home']],
    [$localize`:@@pkg.meta.documentation:Documentation`, m['documentation']],
    [$localize`:@@pkg.meta.source:Source repository`, m['source']],
  ];
  return entries.flatMap(([label, value]): MetadataLink[] =>
    typeof value === 'string' && value.trim() !== '' ? [{ label, text: value, href: safeHttpUrl(value) }] : [],
  );
}

/** One entry as the block shows it: the name, linked where it names a package; a virtual package (`__glibc`) names none and stays text. */
function entry(d: CondaDepend): DependencyEntry {
  const linked = d.name.startsWith('__') ? '' : d.name;
  return { alternatives: [{ name: linked, written: d.name, qualifiers: d.spec }], mark: null };
}

/**
 * The files' `depends` and `constrains` as the one block of dependencies (R-UI-221), each named by conda's own word (Q-CONDA-66): one
 * plain list where every file names the same, else the entries every file shares once (`depends · every file`), then, per group of files
 * whose remaining entries are the same, only those, named by the files (`depends · linux-64 py311_0`), so a build for one Python shows
 * only its own pins.
 */
export function condaDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const files = condaFiles(m);
  return (['depends', 'constrains'] as const).flatMap((field) => fieldGroups(field, files));
}

/** The groups of one field: the shared entries, then each distinct rest with the files that name it; an empty one is left out. */
function fieldGroups(field: 'depends' | 'constrains', files: readonly CondaFile[]): DependencyGroup[] {
  const key = (d: CondaDepend): string => `${d.name}\u0000${d.spec}`;
  const keys = files.map((f) => new Set(f[field].map(key)));
  const shared = (files[0]?.[field] ?? []).filter((d) => keys.every((k) => k.has(key(d))));
  const sharedKeys = new Set(shared.map(key));
  const rests = new Map<string, { entries: readonly CondaDepend[]; files: CondaFile[] }>();
  for (const f of files) {
    const rest = f[field].filter((d) => !sharedKeys.has(key(d)));
    const at = rests.get(JSON.stringify(rest));
    if (at) at.files.push(f);
    else rests.set(JSON.stringify(rest), { entries: rest, files: [f] });
  }
  const differing = [...rests.values()].filter((r) => r.entries.length > 0);
  const group = (label: string, entries: readonly CondaDepend[]): DependencyGroup => ({ label, entries: entries.map(entry), text: null });
  if (differing.length === 0) return shared.length > 0 ? [group(field, shared)] : [];
  return [
    ...(shared.length > 0 ? [group(`${field} · ${$localize`:@@pkg.meta.conda-every-file:every file`}`, shared)] : []),
    ...differing.map((r) => group(`${field} · ${r.files.map((f) => `${f.subdir} ${f.build}`).join(', ')}`, r.entries)),
  ];
}

/** A conda file's MD5 beside its SHA-256 and SHA-1 (R-CONDA-022, R-UI-283): the checksum conda's index names; none for a file it lacks. */
export function condaFileHashes(m: Record<string, unknown>, path: string): HashFact[] {
  const md5 = condaFiles(m).find((f) => f.path === path)?.md5 ?? '';
  return md5 === '' ? [] : [{ label: $localize`:@@hash.md5:MD5`, value: md5, copyLabel: $localize`:@@hash.copy-md5:Copy MD5` }];
}
