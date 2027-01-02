import type { PackageVersionRef } from '../api/packages-api';
import { commitName, deletedCommitName } from '../views/packages/commit-name';
import { MODEL_FORMAT } from '../views/packages/model-commit';
import { fileTitle, isImageFile, pathWords } from './blob-name';
import { formatTime } from './time-format';
import { HashFact, commitHashFact, digestFact } from './ui/hash-details';

/**
 * What the files of a repository name a folder by whose own name is a hash (R-UI-283): of a Conan repository, a recipe revision's folder, a
 * package's and a package revision's (formats/conan.md R-CONAN-005, Q-UI-143390); of a Hugging Face repository, a commit's
 * (formats/huggingface.md R-HF-014, Q-UI-158560). The API says what tells each from the folders beside it, a revision's time, a package's
 * settings, a commit's branches, tags and time; the hash is a detail and stays in the address.
 */

/** What the API says of such a folder (`PathName`, and the members of the same names of a listing's entry). */
export interface PathName {
  readonly path: string;
  readonly label?: string;
  readonly revisedAt?: string;
  readonly refs?: readonly PackageVersionRef[];
  readonly committedAt?: string;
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

/** `models/<id>/<commit>` or `datasets/<id>/<commit>` at the start of a path of a Hugging Face repository, and what follows it. */
const COMMIT_PATH = /^(?:models|datasets)\/((?:[^/]+\/)?[^/]+)\/([0-9a-f]{40})(?:\/(.+))?$/;

interface CommitFolder {
  /** The model or dataset, "acme/tiny". */
  readonly id: string;
  readonly commit: string;
  readonly folder: string;
  /** What lies below it, '' for the folder itself. */
  readonly within: string;
}

/**
 * The commit's folder at or above a path: by the layout of a Hugging Face repository, and in the merged listing of a generic virtual
 * repository by what the API says of it. Null where a path has none.
 */
function commitFolder(path: string, format: string, names: readonly PathName[]): CommitFolder | null {
  const known = format === MODEL_FORMAT ? path : names.find((n) => (n.refs || n.committedAt) && `${path}/`.startsWith(`${n.path}/`))?.path;
  const m = known === undefined ? null : COMMIT_PATH.exec(path);
  if (!m) return null;
  const [, id, commit, within = ''] = m;
  return { id: id!, commit: commit!, within, folder: within ? path.slice(0, -within.length - 1) : path };
}

/** A commit's folder as its model's page names the commit: its branches and tags, else its date, else "Commit". */
function commitWords(named: Omit<PathName, 'path'> | null | undefined): string {
  return commitName(named?.refs, named?.committedAt, null);
}

/**
 * A folder named by a hash as a row or a step of the path names it; null for every entry that has a name of its own. `named` is what the
 * API says of it: undefined where it says nothing, which is a revision that is not complete, and null while the answer is not there.
 */
export function folderWords(path: string, named: Omit<PathName, 'path'> | null | undefined, format: string): string | null {
  const commit = commitFolder(path, format, named ? [{ ...named, path }] : []);
  if (commit) return commit.within ? null : commitWords(named);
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
 * apart, "acme/1.0.0, 30.12.2026 09:00:00 (Wed.)", "Package of acme/1.0.0, Linux · x86_64", a commit's by its model, "acme/tiny, main";
 * what lies in one by its name there and the folder; a file its upstream names by a content address by its label (Q-UI-2625), one
 * named by its digest by its tags or its image; anything else by its path.
 */
export function itemTitle(item: { readonly path: string; readonly label?: string; readonly pathNames?: readonly PathName[] }, format: string): string {
  if (item.label) return fileTitle(item.path, item.label);
  const names = item.pathNames ?? [];
  const commit = commitFolder(item.path, format, names);
  const f = commit ?? hashFolder(item.path, format);
  if (!f) return pathWords(item.path);
  const folder = 'commit' in f ? `${f.id}, ${commitWords(names.find((n) => n.path === f.folder))}` : fileTitle(f.folder, folderLabel(f, names), format);
  return inFolder(f.within, folder);
}

/** What lies in a folder by its name there and the folder's words; the folder's alone where `within` is ''. */
function inFolder(within: string, folder: string): string {
  return within ? $localize`:@@folder.within:${within}:name: in ${folder}:folder:` : folder;
}

/**
 * What a folder named by a hash, or what lies in one, belongs to: the recipe and its version, "acme/1.0.0", or the model, "acme/tiny". It is
 * what a person types to confirm; null for another path.
 */
export function packageOf(path: string, format: string, names: readonly PathName[] = []): string | null {
  return commitFolder(path, format, names)?.id ?? hashFolder(path, format)?.recipe ?? null;
}

/**
 * The hashes of a path, each a detail with its copy action: those of its folders and the digest an image's file is named by; none for a path
 * without one.
 */
export function folderHashes(path: string, format: string, names: readonly PathName[] = []): HashFact[] {
  if (isImageFile(path)) return [digestFact(path.slice(path.lastIndexOf('/') + 1))];
  const commit = commitFolder(path, format, names);
  if (commit) return [commitHashFact(commit.commit)];
  const f = hashFolder(path, format);
  if (!f) return [];
  const facts: HashFact[] = [
    { label: $localize`:@@trash.part.conan-recipe:Recipe revision`, value: f.rrev, copyLabel: $localize`:@@hash.copy-recipe-revision:Copy recipe revision` },
  ];
  if (f.pkg) facts.push({ label: $localize`:@@hash.package-id:Package ID`, value: f.pkg, copyLabel: $localize`:@@hash.copy-package-id:Copy package ID` });
  if (f.prev) facts.push({ label: $localize`:@@hash.package-revision:Package revision`, value: f.prev, copyLabel: $localize`:@@hash.copy-package-revision:Copy package revision` });
  return facts;
}

/** A path below a recipe revision as only a Conan repository lays it out, for a screen that does not know the repository's format. */
const CONAN_ONLY = /^(?:[^/]+\/){4}[0-9a-f]{32}(?:[0-9a-f]{8})?\/(?:export|package\/[0-9a-f]{40})(?:\/|$)/;

/** The deepest folder named by a hash at or above a stored path: by the repository's format, and where it is null by the path's layout. */
function storedFolder(path: string, format: string | null): CommitFolder | HashFolder | null {
  const commit = commitFolder(path, format ?? MODEL_FORMAT, []);
  return commit ?? (format === null && !CONAN_ONLY.test(path) ? null : hashFolder(path, format ?? 'conan'));
}

/**
 * A path as a list names it that carries no names of the folders (the audit log, a deletion's files, a find's): what lies in a commit's
 * folder by its name there and the model, "config.json in acme/tiny, Commit", what lies in a revision's by its name and the recipe,
 * "export/conanfile.py in acme/1.0.0", "conaninfo.txt in Package of acme/1.0.0"; any other by {@link pathWords}. `at` is the time of that
 * commit or revision where the list has it (a deletion's files), written in full, which tells it from the others.
 * The `format` is null where the list does not say it, it is not read yet or the repository is gone. The hashes are {@link pathHashes}.
 */
export function storedPathWords(path: string, format: string | null = null, at?: string | null): string {
  const f = storedFolder(path, format);
  if (!f) return pathWords(path);
  if ('commit' in f) return inFolder(f.within, `${f.id}, ${deletedCommitName(at)}`);
  if (at) return itemTitle({ path, pathNames: [{ path: f.folder, revisedAt: at }] }, 'conan');
  const folder = fileTitle(f.folder, f.pkg || f.within ? null : $localize`:@@trash.part.conan-recipe:Recipe revision`, 'conan');
  return inFolder(f.within, folder);
}

/** The hashes of the folders a stored path names or lies in, each a detail with its copy action: a commit, a recipe revision, a package. */
export function pathHashes(path: string, format: string | null = null): readonly HashFact[] {
  const f = storedFolder(path, format);
  return f ? folderHashes(path, 'commit' in f ? MODEL_FORMAT : 'conan') : [];
}

/** The path of the deepest folder named by a hash at or above a stored path; null for a path without one. */
export function hashFolderOf(path: string, format: string | null): string | null {
  return storedFolder(path, format)?.folder ?? null;
}
