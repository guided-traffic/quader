import { fileTitle, pathWords } from './blob-name';
import { formatTime } from './time-format';
import type { HashFact } from './ui/hash-details';

/**
 * What the files of a repository name a folder by whose own name is a hash (R-UI-283, Q-UI-143390): of a Conan repository, a recipe
 * revision's folder, a package's and a package revision's (formats/conan.md R-CONAN-005). The API says what tells each from the folders
 * beside it, a revision's time and a package's settings; the hash is a detail and stays in the address.
 */

/** What the API says of such a folder (`PathName`, and the members `label` and `revisedAt` of a listing's entry). */
export interface PathName {
  readonly path: string;
  readonly label?: string;
  readonly revisedAt?: string;
}

/** `<name>/<version>/<user>/<channel>/<rrev>[/package/<pkgid>[/<prev>]]` at the start of a path, and what follows it. */
const CONAN_PATH =
  /^([^/]+)\/([^/]+)\/([^/]+)\/([^/]+)\/([0-9a-f]{32}(?:[0-9a-f]{8})?)(?:\/package\/([0-9a-f]{40})(?:\/([0-9a-f]{32}))?(?=\/|$))?(?:\/(.+))?$/;

interface HashFolder {
  readonly rrev: string;
  readonly pkg?: string;
  readonly prev?: string;
  /** The folder's own path, which ends in the last of its hashes. */
  readonly folder: string;
  /** What lies below it, '' for the folder itself. */
  readonly within: string;
  /** The recipe and its version, "acme/1.0.0@team/stable". */
  readonly recipe: string;
}

/** The deepest folder named by a hash at or above a path; null where a path has none. */
function hashFolder(path: string, format: string): HashFolder | null {
  const m = format === 'conan' ? CONAN_PATH.exec(path) : null;
  if (!m) return null;
  const [, name, version, user, channel, rrev, pkg, prev, within = ''] = m;
  const owner = [user, channel].filter((p) => p !== '_').join('/');
  const folder = within ? path.slice(0, -within.length - 1) : path;
  return { rrev: rrev!, pkg, prev, folder, within, recipe: `${name}/${version}${owner && `@${owner}`}` };
}

/**
 * A folder named by a hash as a row or a step of the path names it; null for every entry that has a name of its own. `named` is what the
 * API says of it: undefined where it says nothing, which is a revision that is not complete, and null while the answer is not there.
 */
export function folderWords(path: string, named: Omit<PathName, 'path'> | null | undefined, format: string): string | null {
  const f = hashFolder(path, format);
  if (!f || f.within) return null;
  if (named === null) {
    if (f.prev) return $localize`:@@hash.package-revision:Package revision`;
    return f.pkg ? $localize`:@@folder.package:Package` : $localize`:@@trash.part.conan-recipe:Recipe revision`;
  }
  const at = formatTime(named?.revisedAt);
  if (f.prev) {
    return at ? $localize`:@@folder.package-revision-at:Package revision of ${at}:time:` : $localize`:@@folder.package-revision-open:Package revision, not complete`;
  }
  if (f.pkg) {
    if (named?.label) return named.label;
    return at ? $localize`:@@folder.package-at:Package of ${at}:time:` : $localize`:@@folder.package-open:Package, not complete`;
  }
  return at ? $localize`:@@trash.part.conan-recipe-at:Recipe revision of ${at}:time:` : $localize`:@@folder.recipe-open:Recipe revision, not complete`;
}

/** What tells a folder named by a hash from those beside it, behind its recipe in a title: a package's settings, a revision's time. */
function folderLabel(f: HashFolder, names: readonly PathName[]): string {
  const at = (path: string): string => formatTime(names.find((n) => n.path === path)?.revisedAt);
  const parts: string[] = [];
  if (f.pkg) {
    const folder = f.prev ? f.folder.slice(0, -f.prev.length - 1) : f.folder;
    parts.push(names.find((n) => n.path === folder)?.label ?? (f.prev ? '' : at(folder)));
  }
  if (!f.pkg || f.prev) parts.push(at(f.folder));
  return parts.filter((p) => p !== '').join(', ') || $localize`:@@folder.open:not complete`;
}

/**
 * A file or a folder as a title, a question and a notice name it: a folder named by a hash by {@link fileTitle} with what tells it
 * apart, "acme/1.0.0, 30.12.2026 09:00:00 (Wed.)", "Package of acme/1.0.0, Linux · x86_64"; what lies in one by its name there and
 * the folder; a file its upstream names by a content address by its label (Q-UI-2625), one
 * named by its digest by its image; anything else by its path.
 */
export function itemTitle(item: { readonly path: string; readonly label?: string; readonly pathNames?: readonly PathName[] }, format: string): string {
  if (item.label) return fileTitle(item.path, item.label);
  const f = hashFolder(item.path, format);
  if (!f) return pathWords(item.path);
  const folder = fileTitle(f.folder, folderLabel(f, item.pathNames ?? []), format);
  return f.within ? $localize`:@@folder.within:${f.within}:name: in ${folder}:folder:` : folder;
}

/** The recipe and its version a folder named by a hash belongs to, "acme/1.0.0": what a person types to confirm; null for another path. */
export function recipeOf(path: string, format: string): string | null {
  return hashFolder(path, format)?.recipe ?? null;
}

/** The hashes of a path, each a detail with its copy action; none for a path without one. */
export function folderHashes(path: string, format: string): HashFact[] {
  const f = hashFolder(path, format);
  if (!f) return [];
  const facts: HashFact[] = [
    { label: $localize`:@@trash.part.conan-recipe:Recipe revision`, value: f.rrev, copyLabel: $localize`:@@hash.copy-recipe-revision:Copy recipe revision` },
  ];
  if (f.pkg) facts.push({ label: $localize`:@@hash.package-id:Package ID`, value: f.pkg, copyLabel: $localize`:@@hash.copy-package-id:Copy package ID` });
  if (f.prev) facts.push({ label: $localize`:@@hash.package-revision:Package revision`, value: f.prev, copyLabel: $localize`:@@hash.copy-package-revision:Copy package revision` });
  return facts;
}
