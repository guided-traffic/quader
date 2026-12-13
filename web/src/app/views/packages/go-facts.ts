import { DependencyEntry, DependencyGroup } from './version-metadata';

/*
 * A Go module version's facts as its page shows them (formats/go.md R-GO-019): the server's metadata of `kind: go-module` (view.go of the
 * format) read into the block **Module**, the `require` lines as the one block of dependencies, the state against the checksum database
 * and the two `go.sum` lines, which are details (R-UI-283): they stand in the details with a copy action, never as a title or a column.
 */

/** The state of a remote's version against the checksum database (R-GO-012); a local version has none. */
export type ChecksumState = 'verified' | 'notInDatabase' | 'notChecked';

/** The block **Module** of a version. */
export interface GoModule {
  readonly path: string;
  readonly version: string;
  /** The `go` line of its go.mod, "" for none. */
  readonly go: string;
  /** The `toolchain` line, "" for none. */
  readonly toolchain: string;
  /** The version whose go.mod retracts this one (R-GO-009), "" for none. */
  readonly retractedBy: string;
  readonly checksumDatabase: ChecksumState | null;
  /** The two lines `go.sum` records of the version, "" when the server sent no hashes. */
  readonly sumLines: string;
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});

/** The module of a version's metadata; null for metadata that is no Go module's. */
export function goModule(m: Record<string, unknown>): GoModule | null {
  if (m['kind'] !== 'go-module') return null;
  const mod = rec(m['module']);
  const path = str(mod['path']);
  const version = str(mod['version']);
  if (path === '' || version === '') return null;
  const hashes = rec(m['hashes']);
  const zip = str(hashes['zip']);
  const gomod = str(hashes['mod']);
  const state = str(m['checksumDatabase']);
  return {
    path,
    version,
    go: str(mod['go']),
    toolchain: str(mod['toolchain']),
    retractedBy: str(m['retractedBy']),
    checksumDatabase: state === 'verified' || state === 'notInDatabase' || state === 'notChecked' ? state : null,
    sumLines: zip !== '' && gomod !== '' ? `${path} ${version} ${zip}\n${path} ${version}/go.mod ${gomod}` : '',
  };
}

/**
 * The `require` lines of a version's go.mod as the one block of dependencies (R-UI-221): one group named by the directive, each module
 * with its version, an indirect one marked; the name links where the repositories hold the module (R-GO-019).
 */
export function goRequires(m: Record<string, unknown>): DependencyGroup[] {
  if (m['kind'] !== 'go-module' || !Array.isArray(m['requires'])) return [];
  const indirect = $localize`:@@pkg.go.indirect:indirect`;
  const entries = (m['requires'] as unknown[]).flatMap((r): DependencyEntry[] => {
    const req = rec(r);
    const path = str(req['path']);
    if (path === '') return [];
    return [{ alternatives: [{ name: path, written: path, qualifiers: str(req['version']) }], mark: req['indirect'] === true ? indirect : null }];
  });
  return entries.length > 0 ? [{ label: 'require', entries, text: null }] : [];
}

/** The words of a state against the checksum database (R-GO-012). */
export function checksumStateText(state: ChecksumState): string {
  switch (state) {
    case 'verified':
      return $localize`:@@pkg.go.sumdb.verified:Verified`;
    case 'notInDatabase':
      return $localize`:@@pkg.go.sumdb.absent:Not in the checksum database`;
    case 'notChecked':
      return $localize`:@@pkg.go.sumdb.unchecked:Not checked`;
  }
}

/** What a state means, under it: the reader learns why a version was stored without the database's word. */
export function checksumStateHint(state: ChecksumState): string {
  switch (state) {
    case 'verified':
      return $localize`:@@pkg.go.sumdb.verified-hint:The files' hashes are the ones the checksum database's signed log records for this version.`;
    case 'notInDatabase':
      return $localize`:@@pkg.go.sumdb.absent-hint:The checksum database does not know this version; it was stored as the upstream sent it.`;
    case 'notChecked':
      return $localize`:@@pkg.go.sumdb.unchecked-hint:The remote checks no checksum database for this module, so the version was stored as the upstream sent it.`;
  }
}

/** A module path's major version suffix, `/v2` and up (the go command's rule: `/v0` and `/v1` are no suffix). */
const MAJOR_SUFFIX = /\/v([2-9]|[1-9][0-9]+)$/;

/** The path of a module's first major version: the path without its `/vN` suffix (R-GO-019). */
export function majorRoot(path: string): string {
  return path.replace(MAJOR_SUFFIX, '');
}

/**
 * The other major versions of a module among the names of the packages a project holds (R-GO-019): the root and every `<root>/vN` but
 * the module itself, in the order of their major version. A path below the root that is no major version (`<root>/sub`) is none.
 */
export function otherMajors(path: string, names: readonly string[]): string[] {
  const root = majorRoot(path);
  const major = (n: string): number => (n === root ? 1 : Number(MAJOR_SUFFIX.exec(n)?.[1] ?? 0));
  return [...new Set(names)].filter((n) => n !== path && majorRoot(n) === root).sort((a, b) => major(a) - major(b));
}
