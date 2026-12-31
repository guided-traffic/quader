import { PackageVersion } from '../../api/packages-api';
import { formatSize } from '../../features/packages/format-size';
import { HashFact } from '../../shared/ui/hash-details';
import { formatTime } from '../../shared/time-format';
import { DependencyEntry, DependencyGroup } from './version-metadata';

/*
 * An apk version's facts as its page shows them (formats/alpine.md R-APK-022): the server's metadata (view.go of the format), in which a
 * fact every file declares alike stands at the top and a differing one in each file (Q-APK-37451), read into
 * **Package details** (the origin, the architecture directories that hold it, the maintainer, the installed size, the build time and the
 * commit), its relations as the one block of dependencies, and per file the identity an index names it by and a v2 package's datahash,
 * which are details (R-UI-283): they stand behind a file's checksums button with a copy action, never as a title or a column.
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const strs = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && x !== '') : []);
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});

/** The files of a version's metadata, each a record of its directory, its path and its hashes. */
function files(m: Record<string, unknown>): Record<string, unknown>[] {
  return Array.isArray(m['files']) ? m['files'].map(rec) : [];
}

/**
 * The files' names in a fact or a relation of theirs, by index: the architecture (the last segment of the directory) where all lie below
 * one directory, else the whole directory, so that a file of another branch is told apart.
 */
function fileNames(fs: readonly Record<string, unknown>[]): string[] {
  const dirs = fs.map((f) => str(f['directory']));
  const parents = new Set(dirs.map((d) => d.slice(0, d.lastIndexOf('/') + 1)));
  return parents.size > 1 ? dirs : dirs.map((d) => d.slice(d.lastIndexOf('/') + 1));
}

/**
 * One fact as text: the version's where every file declares it alike, else each distinct value after the files that declare it
 * (`aarch64: 4.4 MiB · x86_64: 4.6 MiB`, Q-APK-37451); "" for none.
 */
function fact(m: Record<string, unknown>, key: string, show: (v: unknown) => string): string {
  const all = show(m[key]);
  if (all !== '') return all;
  const fs = files(m);
  const names = fileNames(fs);
  const values = new Map<string, string[]>();
  fs.forEach((f, i) => {
    const text = show(f[key]);
    if (text !== '') values.set(text, [...(values.get(text) ?? []), names[i]!]);
  });
  return [...values].map(([text, of]) => `${of.join(', ')}: ${text}`).join(' · ');
}

/** The facts of **Package details**, in the order apk's `apk info -a` prints them where it has them; an absent one is left out. */
export function apkFacts(m: Record<string, unknown>, runs?: PackageVersion['runs']): [string, string][] {
  const dirs = [...new Set(files(m).map((f) => str(f['directory'])).filter((d) => d !== ''))];
  const built = (v: unknown): string => (str(v) !== '' ? formatTime(str(v)) : '');
  // The page shows the description, the home page and the licences of a version whose files agree in its header; here stand those of
  // files that differ.
  const differing = (key: string): string => (m[key] === undefined ? fact(m, key, str) : '');
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.apk-description:Description`, differing('description')],
    [$localize`:@@pkg.meta.homepage:Homepage`, differing('homepage')],
    [$localize`:@@pkg.meta.apk-license:License`, differing('license')],
    [$localize`:@@pkg.meta.apk-origin:Origin`, fact(m, 'origin', str)],
    [$localize`:@@pkg.meta.apk-directories:Architecture directories`, dirs.join(', ')],
    [$localize`:@@pkg.meta.apk-maintainer:Maintainer`, fact(m, 'maintainer', str)],
    [$localize`:@@pkg.meta.apk-installed-size:Installed size`, fact(m, 'installedSize', (v) => (typeof v === 'number' && v > 0 ? formatSize(v) : ''))],
    [$localize`:@@pkg.meta.apk-built:Built`, fact(m, 'buildTime', built)],
    [$localize`:@@pkg.meta.apk-provider-priority:Provider priority`, fact(m, 'providerPriority', (v) => (typeof v === 'number' ? String(v) : ''))],
    // A commit is a hash: it stands in the details with its copy action (R-UI-283), one that differs behind its file's checksums button.
    [$localize`:@@pkg.meta.apk-commit:Commit`, str(m['commit'])],
    // Said only once every file is read (R-APK-11560); the scripts a version has stand below the facts.
    [$localize`:@@pkg.meta.apk-scripts:Install scripts`, runs?.length === 0 ? $localize`:@@pkg.meta.apk-scripts-none:none` : ''],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** One relation as apk writes it, `[!]<name>[<op><version>]`: the name as written, its constraint, a conflict marked. */
function relation(written: string, conflict: string): DependencyEntry {
  const negated = written.startsWith('!');
  const rest = negated ? written.slice(1) : written;
  const at = rest.search(/[<>=~]/);
  const name = at < 0 ? rest : rest.slice(0, at);
  const constraint = at < 0 ? '' : rest.slice(at).replace(/^([<>=~]+)/, '$1 ');
  // A name of another kind (so:, cmd:, pc:) names no package, so it links nowhere.
  const linked = /^[a-z]+:/.test(name) ? '' : name;
  return { alternatives: [{ name: linked, written: name, qualifiers: constraint }], mark: negated ? conflict : null };
}

/**
 * The relations of an apk version as the one block of dependencies (R-UI-221): Depends, Provides, Install if and Replaces, as apk names
 * them. What every file declares stands once, `depends · every file` where files have more of their own, which follow named by the files
 * that declare the same (`depends · x86_64`, Q-APK-37451).
 */
export function apkDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const conflict = $localize`:@@pkg.apk.conflict:conflicts`;
  const fs = files(m);
  const names = fileNames(fs);
  const relations: [string, string][] = [
    ['depends', 'depends'],
    ['provides', 'provides'],
    ['installIf', 'install_if'],
    ['replaces', 'replaces'],
  ];
  return relations.flatMap(([key, label]): DependencyGroup[] => {
    const own = new Map<string, { written: string[]; of: string[] }>();
    fs.forEach((f, i) => {
      const written = strs(f[key]);
      const at = own.get(JSON.stringify(written)) ?? { written, of: [] };
      at.of.push(names[i]!);
      if (written.length > 0) own.set(JSON.stringify(written), at);
    });
    const group = (l: string, written: readonly string[]): DependencyGroup => ({ label: l, entries: written.map((r) => relation(r, conflict)), text: null });
    const shared = strs(m[key]);
    const every = own.size > 0 ? `${label} · ${$localize`:@@pkg.meta.conda-every-file:every file`}` : label;
    return [...(shared.length > 0 ? [group(every, shared)] : []), ...[...own.values()].map((r) => group(`${label} · ${r.of.join(', ')}`, r.written))];
  });
}

/**
 * The hashes of an apk file beyond its SHA-256 and SHA-1 (R-APK-022, R-UI-283): the identity an index names it by (`Q1…` of a v2 package,
 * `Q2…` of a v3 one), a v2 package's datahash, and the commit it was built from where the version's files name different ones; none for
 * a file the metadata does not list.
 */
export function apkFileHashes(m: Record<string, unknown>, path: string): HashFact[] {
  const f = files(m).find((x) => str(x['path']) === path);
  if (!f) return [];
  const out: HashFact[] = [];
  const identity = str(f['identity']);
  if (identity !== '') {
    out.push({
      label: $localize`:@@hash.apk-identity:Index checksum`,
      value: identity,
      copyLabel: $localize`:@@hash.copy-apk-identity:Copy index checksum`,
    });
  }
  const datahash = str(f['datahash']);
  if (datahash !== '') {
    out.push({
      label: $localize`:@@hash.apk-datahash:Data hash`,
      value: datahash,
      copyLabel: $localize`:@@hash.copy-apk-datahash:Copy data hash`,
    });
  }
  const commit = str(f['commit']);
  if (commit !== '') {
    out.push({
      label: $localize`:@@pkg.meta.apk-commit:Commit`,
      value: commit,
      copyLabel: $localize`:@@pkg.ver.copy-commit:Copy commit hash`,
    });
  }
  return out;
}
