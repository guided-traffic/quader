import { TrashOperation, TrashRestoreResult, TrashSettings } from '../../../api/trash-api';
import { fileTitle, fileWords } from '../../../shared/blob-name';
import { hashFolderOf, pathHashes, storedPathWords } from '../../../shared/folder-names';
import { formatTime } from '../../../shared/time-format';
import { VersionWords, versionWords } from '../../../shared/upstream-downloads/download-subject';
import { HashFact } from '../../../shared/ui/hash-details';
import { deletedCommitName } from '../../../views/packages/commit-name';
import { MODEL_FORMAT } from '../../../views/packages/model-commit';

/*
 * The pure part of the trash screens (api-and-ui.md R-UI-014, Q-UI-2076): what a deletion is named by, how long it is kept, what a
 * restore's answer says, and what the delete dialog says of the trash. repository-trash.ts, admin-trash.ts and trash-list.ts draw them.
 */

const DAY_MS = 86_400_000;

/** The version a deletion took as a person reads it, a model's commit by its time in full, and the hash it is written as. */
function versionOf(op: Pick<TrashOperation, 'format' | 'version' | 'committedAt'>): VersionWords {
  const words = versionWords(op.format, { version: op.version ?? '' });
  return words.hash && op.format === MODEL_FORMAT ? { ...words, text: deletedCommitName(op.committedAt) } : words;
}

/**
 * What a deletion is named by (Q-UI-2076, R-UI-283): the version it took, "lib 4.3", a model's commit by its time, "acme/tiny, Commit from
 * 03.12.2026 10:00:00 (Thu.)", since its branches may name another commit now; the package alone where its files are one package's and
 * name no version (an image without a tag); otherwise the path the person named, a file named by its digest by the image it belongs to
 * ("Manifest of image web/app"). Never a hash: it stands in the row's details ({@link deletionHashes}).
 */
export function deletionName(op: Pick<TrashOperation, 'format' | 'package' | 'version' | 'path' | 'label' | 'committedAt'>): string {
  if (op.package && op.version) {
    const v = versionOf(op);
    return v.hash ? `${op.package}, ${v.text}` : `${op.package} ${v.text}`;
  }
  if (op.package) return op.package;
  if (op.label) return fileTitle(op.path, op.label);
  return storedPathWords(op.path, op.format);
}

/**
 * The hashes of what a deletion took, a detail of the row: the one its version is written as (a model's commit, an image's commit tag),
 * else those of the folders its path names (a Conan recipe revision, a package's ID and revision); none for another.
 */
export function deletionHashes(op: Pick<TrashOperation, 'format' | 'path' | 'version' | 'committedAt'>): readonly HashFact[] {
  const { hash } = versionOf(op);
  return hash ? [hash] : pathHashes(op.path, op.format);
}

/** The hashes of the commit or the revision a deletion's file lies in, beside the file's own in its checksums; none for another file. */
export function entryHashes(op: Pick<TrashOperation, 'format'>, path: string): readonly HashFact[] {
  return pathHashes(path, op.format);
}

/**
 * A file of a deletion as its details name it: by its path below the deleted folder, by its name where the deletion was the file, and a
 * file named by its digest by the image it belongs to (R-UI-283), an image's tag (`<image>/_tags/<tag>`) by its tag and image, a file of a
 * commit or a revision that is not the deleted folder's own by its name there and the time of it (`at`), "config.json in acme/tiny, Commit
 * from 03.12.2026 10:00:00 (Thu.)", and a file its upstream names by a content address by its `label` (Q-UI-2625).
 */
export function entryName(op: Pick<TrashOperation, 'format' | 'path'>, path: string, label?: string, at?: string | null): string {
  if (label) return fileTitle(path, label);
  const tag = /^(.+)\/_tags\/([^/]+)$/.exec(path);
  if (tag) return $localize`:@@trash.details.tag:Tag ${tag[2]}:tag: of image ${tag[1]}:image:`;
  const words = fileWords(path);
  if (path === op.path || !path.endsWith(words)) return words;
  const folder = hashFolderOf(path, op.format);
  if (folder && folder !== hashFolderOf(op.path, op.format)) return storedPathWords(path, op.format, at);
  return path.startsWith(`${op.path}/`) ? path.slice(op.path.length + 1) : path;
}

/**
 * A path at or below one recipe revision of a Conan repository: `<name>/<version>/<user>/<channel>/<rrev>`, then `/export[/<file>]` or
 * `/package[/<pkgid>[/<prev>[/<file>]]]`. A path below a revision's `metadata/` does not match: it belongs to no part that goes whole.
 */
const CONAN_PART =
  /^(?:[^/]+\/){4}[0-9a-f]{32}(?:[0-9a-f]{8})?(?:(\/export)(?:\/(?!metadata(?:\/|$))(.+))?|\/package(?:(\/[0-9a-f]{40})(?:\/[0-9a-f]{32}(?:\/(?!metadata(?:\/|$))(.+))?)?)?)?$/;

interface ConanPart {
  readonly kind: 'recipe' | 'binaries' | 'binary';
  /** Whether the path names a file or a folder in the revision, not the revision. */
  readonly within: boolean;
}

function conanPart(path: string): ConanPart | null {
  const part = CONAN_PART.exec(path);
  if (!part) return null;
  const [, exported, recipeFile, binary, binaryFile] = part;
  if (binary) return { kind: 'binary', within: binaryFile !== undefined };
  return { kind: exported || !path.endsWith('/package') ? 'recipe' : 'binaries', within: recipeFile !== undefined };
}

/**
 * Which part of a version a deletion took, where a version goes in parts: a Conan recipe revision with its binaries, or binaries alone
 * (formats/conan.md R-CONAN-015), which share the version's name and differ by hashes only (R-UI-283), so the part is named by the time
 * of its revision where the server sends it (`revisedAt`, Q-UI-2432): a binary by its package revision's, the rest by its recipe
 * revision's. One file that took more with it took its whole revision. Null for every other deletion.
 */
export function deletedPart(op: Pick<TrashOperation, 'package' | 'version' | 'path' | 'items'> & { readonly revisedAt?: string | null }): string | null {
  const part = op.package && op.version ? conanPart(op.path) : null;
  if (!part || (part.within && op.items === 1)) return null;
  const at = formatTime(op.revisedAt);
  switch (part.kind) {
    case 'recipe':
      return at
        ? $localize`:@@trash.part.conan-recipe-at:Recipe revision of ${at}:time:`
        : $localize`:@@trash.part.conan-recipe:Recipe revision`;
    case 'binaries':
      return at
        ? $localize`:@@trash.part.conan-binaries-at:Every binary of the recipe revision of ${at}:time:`
        : $localize`:@@trash.part.conan-binaries:Every binary of a recipe revision`;
    default:
      return at ? $localize`:@@trash.part.conan-binary-at:Binary of ${at}:time:` : $localize`:@@trash.part.conan-binary:Binary`;
  }
}

/**
 * What a deletion in a local Conan repository takes beyond the file or folder it names, for the question before it: a complete revision
 * goes whole (formats/conan.md Q-CONAN-54). Null where nothing more goes.
 */
export function conanAlsoDeleted(path: string): string | null {
  const part = conanPart(path);
  if (part?.kind === 'recipe' && (part.within || path.endsWith('/export'))) {
    return $localize`:@@files.delete.conan-recipe:A recipe revision goes whole: its other files and its binaries go with it.`;
  }
  return part?.kind === 'binary' && part.within
    ? $localize`:@@files.delete.conan-binary:A binary goes whole: its other files go with it.`
    : null;
}

/** Whether the row's name is the path itself: then the details need not repeat it. */
export function namedByPath(op: Pick<TrashOperation, 'format' | 'package' | 'version' | 'path' | 'label' | 'committedAt'>): boolean {
  return deletionName(op) === op.path;
}

/**
 * The whole days a deletion is still kept at `now` (R-STOR-022: it expires at `expiresAt` under the retention in force, and the next
 * collection run after that removes it): 0 once the time has passed, so the row says it goes with the next run.
 */
export function daysLeft(expiresAt: string, now: number): number {
  const left = Date.parse(expiresAt) - now;
  return left <= 0 ? 0 : Math.ceil(left / DAY_MS);
}

/** The cell **Kept for**: "12 more days", "1 more day", or "Until the next cleanup" once its time has passed. */
export function keptText(days: number): string {
  if (days <= 0) return $localize`:@@trash.kept.next-run:Until the next cleanup`;
  return days === 1
    ? $localize`:@@trash.kept.one:1\u00a0more day`
    : $localize`:@@trash.kept.days:${days}:days:\u00a0more days`;
}

/** Who or what deleted it, as the column **Deleted** says under its time (Q-UI-1006: a person by name, never `user:anna`). */
export function causeText(
  op: Pick<TrashOperation, 'cause' | 'trashedBy'>,
  person: (ref: string | null) => string,
): string {
  switch (op.cause) {
    case 'overwrite':
      return $localize`:@@trash.cause.overwrite:Replaced by ${person(op.trashedBy)}:person:`;
    case 'cleanup':
      return $localize`:@@trash.cause.cleanup:Removed by a cleanup rule`;
    case 'unfinished':
      return $localize`:@@trash.cause.unfinished:Unfinished upload, removed automatically`;
    default:
      return $localize`:@@trash.cause.delete:Deleted by ${person(op.trashedBy)}:person:`;
  }
}

/** What a restore answered, as the row says it: done, or what stayed behind and why. */
export interface RestoreOutcome {
  readonly restored: number;
  readonly skipped: number;
  /** The reasons the skipped files stayed, each once, in the order of their first message. */
  readonly reasons: readonly RestoreReason[];
  /** A live file holds a path: **Restore and replace** is offered (Q-UI-2076). */
  readonly taken: boolean;
}

/** One reason a restore left files behind: its code, the server's text for **Technical details** (R-UI-214) and the paths it names. */
export interface RestoreReason {
  readonly code: string;
  readonly text: string;
  readonly paths: readonly string[];
}

/** The outcome of a restore's result: the skipped files grouped by code. */
export function restoreOutcome(result: TrashRestoreResult): RestoreOutcome {
  const groups = new Map<string, { text: string; paths: string[] }>();
  for (const m of result.messages) {
    if (m.level !== 'error') continue;
    const g = groups.get(m.code) ?? { text: m.text, paths: [] };
    g.paths.push(m.path);
    groups.set(m.code, g);
  }
  const reasons = [...groups].map(([code, g]) => ({ code, text: g.text, paths: g.paths }));
  return {
    restored: result.restored,
    skipped: result.skipped,
    reasons,
    taken: groups.has('exists'),
  };
}

/**
 * A restore's per-unit code in the reader's language (storage.md R-STOR-023; R-UI-214: the server's text stands only under **Technical
 * details**). A code the screen does not know, a format's own, is said generally.
 */
export function restoreRefusalText(code: string): string {
  switch (code) {
    case 'exists':
      return $localize`:@@trash.refusal.exists:Another file is at this path now.`;
    case 'type_conflict':
      return $localize`:@@trash.refusal.type-conflict:A folder is at this path now.`;
    case 'version_republished':
      return $localize`:@@trash.refusal.republished:This version was published again after it was deleted.`;
    case 'not_in_trash':
      return $localize`:@@trash.refusal.gone:It left the trash can meanwhile.`;
    case 'not_admitted':
      return $localize`:@@trash.refusal.not-admitted:The repository's include and exclude patterns no longer admit this path.`;
    case 'quota_exceeded':
      return $localize`:@@trash.refusal.quota:The repository's storage quota would be exceeded.`;
    case 'shadows_remote_package':
      return $localize`:@@trash.refusal.shadows:A remote repository beside it serves this package name now.`;
    case 'shadow_check_unavailable':
      return $localize`:@@trash.refusal.shadow-check:Whether a remote repository serves this package name could not be checked. Try again later. If it stays so, someone who may manage the repository restores it or claims the name.`;
    case 'package_owned_by_other_owner':
      return $localize`:@@trash.refusal.package-owned:This package has other owners: one of them, or someone who manages the repository, restores it.`;
    case 'conan_recipe_missing':
      return $localize`:@@trash.refusal.conan-recipe:The recipe revision of this binary is not in the repository: restore that first.`;
    case 'nuget_package_missing':
      return $localize`:@@trash.refusal.nuget-package:The package of these symbols is not in the repository: restore that first.`;
    case 'huggingface_too_many_refs':
      return $localize`:@@trash.refusal.huggingface-refs:The model or dataset would then have more than 10,000\u00a0branches and tags: delete some of them first.`;
    case 'package_exists':
      return $localize`:@@trash.refusal.package-exists:It was created again under the same name after the deletion: delete the new one first.`;
    default:
      return $localize`:@@trash.refusal.other:The repository refused it.`;
  }
}

/**
 * Whether a delete in a repository of `repositoryClass` goes to the trash can (storage.md Q-STOR-745, the server's `trashes`): a local
 * repository's, while the trash can is on. A remote's cache and a virtual repository never trash; unknown settings say nothing.
 */
export function trashApplies(
  settings: TrashSettings | null | undefined,
  repositoryClass: string | undefined,
): boolean {
  return !!settings?.enabled && repositoryClass === 'local';
}

/**
 * The delete dialog's sentence of where a file, a folder's one item or its items go (R-UI-014, Q-UI-2076): to the trash can for the days it
 * keeps them (`trash`, where it applies), or away for good (null).
 */
export function deleteFate(kind: 'file' | 'item' | 'items', trash: TrashSettings | null): string {
  if (!trash) {
    switch (kind) {
      case 'file':
        return $localize`:@@files.delete.fate.file-gone:The file is deleted for good.`;
      case 'item':
        return $localize`:@@files.delete.fate.item-gone:It is deleted for good.`;
      default:
        return $localize`:@@files.delete.fate.items-gone:They are deleted for good.`;
    }
  }
  const days = trash.retentionDays;
  switch (kind) {
    case 'file':
      if (days === 0) return $localize`:@@files.delete.fate.file-next-run:The file goes to the trash can until the next cleanup.`;
      return days === 1
        ? $localize`:@@files.delete.fate.file-one:The file goes to the trash can and can be restored for 1\u00a0day.`
        : $localize`:@@files.delete.fate.file-days:The file goes to the trash can and can be restored for ${days}:days:\u00a0days.`;
    case 'item':
      if (days === 0) return $localize`:@@files.delete.fate.item-next-run:It goes to the trash can until the next cleanup.`;
      return days === 1
        ? $localize`:@@files.delete.fate.item-one:It goes to the trash can and can be restored for 1\u00a0day.`
        : $localize`:@@files.delete.fate.item-days:It goes to the trash can and can be restored for ${days}:days:\u00a0days.`;
    default:
      if (days === 0) return $localize`:@@files.delete.fate.items-next-run:They go to the trash can until the next cleanup.`;
      return days === 1
        ? $localize`:@@files.delete.fate.items-one:They go to the trash can and can be restored for 1\u00a0day.`
        : $localize`:@@files.delete.fate.items-days:They go to the trash can and can be restored for ${days}:days:\u00a0days.`;
  }
}
