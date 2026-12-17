import { formatSize } from '../../features/packages/format-size';
import { HashFact } from '../../shared/ui/hash-details';
import { formatTime } from '../../shared/time-format';
import { DependencyEntry, DependencyGroup } from './version-metadata';

/*
 * An apk version's facts as its page shows them (formats/alpine.md R-APK-022): the server's metadata (view.go of the format) read into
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

/** The facts of **Package details**, in the order apk's `apk info -a` prints them where it has them; an absent one is left out. */
export function apkFacts(m: Record<string, unknown>): [string, string][] {
  const dirs = [...new Set(files(m).map((f) => str(f['directory'])).filter((d) => d !== ''))];
  const installed = m['installedSize'];
  const built = str(m['buildTime']);
  const priority = m['providerPriority'];
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.apk-origin:Origin`, str(m['origin'])],
    [$localize`:@@pkg.meta.apk-directories:Architecture directories`, dirs.join(', ')],
    [$localize`:@@pkg.meta.apk-maintainer:Maintainer`, str(m['maintainer'])],
    [$localize`:@@pkg.meta.apk-installed-size:Installed size`, typeof installed === 'number' && installed > 0 ? formatSize(installed) : ''],
    [$localize`:@@pkg.meta.apk-built:Built`, built !== '' ? formatTime(built) : ''],
    [$localize`:@@pkg.meta.apk-provider-priority:Provider priority`, typeof priority === 'number' ? String(priority) : ''],
    // A commit is a hash: it stands in the details with its copy action (R-UI-283).
    [$localize`:@@pkg.meta.apk-commit:Commit`, str(m['commit'])],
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

/** The relations of an apk version as the one block of dependencies (R-UI-221): Depends, Provides, Install if and Replaces, as apk names them. */
export function apkDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const conflict = $localize`:@@pkg.apk.conflict:conflicts`;
  const groups: [string, string][] = [
    ['depends', 'depends'],
    ['provides', 'provides'],
    ['installIf', 'install_if'],
    ['replaces', 'replaces'],
  ];
  return groups.flatMap(([key, label]): DependencyGroup[] => {
    const entries = strs(m[key]).map((r) => relation(r, conflict));
    return entries.length > 0 ? [{ label, entries, text: null }] : [];
  });
}

/**
 * The hashes of an apk file beyond its SHA-256 and SHA-1 (R-APK-022, R-UI-283): the identity an index names it by (`Q1…` of a v2 package,
 * `Q2…` of a v3 one) and a v2 package's datahash; none for a file the metadata does not list.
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
  return out;
}
