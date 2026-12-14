import { TrashOperation, TrashRestoreResult, TrashSettings } from '../../../api/trash-api';
import { fileWords } from '../../../shared/blob-name';

/*
 * The pure part of the trash screens (api-and-ui.md R-UI-014, Q-UI-2076): what a deletion is named by, how long it is kept, what a
 * restore's answer says, and what the delete dialog says of the trash. repository-trash.ts, admin-trash.ts and trash-list.ts draw them.
 */

const DAY_MS = 86_400_000;

/**
 * What a deletion is named by (Q-UI-2076, R-UI-283): the version it took, "lib 4.3"; the package alone where its files are one package's
 * and name no version (an image without a tag); otherwise the path the person named, a file named by its digest by the image it belongs
 * to ("Manifest of image web/app"). Never a hash: a digest stands in the row's details.
 */
export function deletionName(op: Pick<TrashOperation, 'package' | 'version' | 'path'>): string {
  if (op.package && op.version) return `${op.package} ${op.version}`;
  if (op.package) return op.package;
  return fileWords(op.path) === lastSegment(op.path) ? op.path : fileWords(op.path);
}

/**
 * A file of a deletion as its details name it: by its path below the deleted folder, by its name where the deletion was the file, and a
 * file named by its digest by the image it belongs to (R-UI-283), and an image's tag (`<image>/_tags/<tag>`) by its tag and image.
 */
export function entryName(op: Pick<TrashOperation, 'path'>, path: string): string {
  const tag = /^(.+)\/_tags\/([^/]+)$/.exec(path);
  if (tag) return $localize`:@@trash.details.tag:Tag ${tag[2]}:tag: of image ${tag[1]}:image:`;
  const words = fileWords(path);
  if (path === op.path || !path.endsWith(words)) return words;
  return path.startsWith(`${op.path}/`) ? path.slice(op.path.length + 1) : path;
}

/** Whether the row's name is the path itself: then the details need not repeat it. */
export function namedByPath(op: Pick<TrashOperation, 'package' | 'version' | 'path'>): boolean {
  return deletionName(op) === op.path;
}

function lastSegment(path: string): string {
  const parts = path.split('/').filter((p) => p !== '');
  return parts[parts.length - 1] ?? path;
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
      return $localize`:@@trash.refusal.shadow-check:Whether a remote repository serves this package name could not be checked; try again later.`;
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
