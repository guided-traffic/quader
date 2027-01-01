import { BackupRun, BackupSummary, BackupVerification, BACKUP_ACTIVE_STATES } from '../../../api/backups-api';
import { blobName } from '../../../shared/blob-name';

/** How a status badge looks: the class of `.badge`, the Material icon and the word (R-UI-048: icon and text). */
export interface StateView {
  readonly tone: 'ok' | 'warn' | 'bad' | 'info' | '';
  readonly icon: string;
  readonly text: string;
  /** A sentence under the badge where the state alone does not say what it means. */
  readonly hint: string | null;
}

/**
 * The badge of a run (R-UI-048, Q-BAK-37). Green only for a run that ended well; a run in progress is blue; `interrupted`
 * is neutral because a drain is not a failure (R-BAK-012); a run whose lease has passed reads as stopped, in a warning
 * colour, because its process is gone but the row does not say so yet (R-BAK-010).
 */
export function stateView(state: string, leaseExpired: boolean): StateView {
  if (leaseExpired && BACKUP_ACTIVE_STATES.includes(state)) {
    return {
      tone: 'warn',
      icon: 'report_problem',
      text: $localize`:@@backups.state.stopped:Stopped`,
      hint: $localize`:@@backups.state.stopped-hint:Stopped without finishing; the next run marks it abandoned.`,
    };
  }
  switch (state) {
    case 'starting':
      return active($localize`:@@backups.state.starting:Starting`);
    case 'snapshot':
      return active($localize`:@@backups.state.snapshot:Snapshot`);
    case 'copying':
      return active($localize`:@@backups.state.copying:Copying`);
    case 'finalizing':
      return active($localize`:@@backups.state.finalizing:Finalizing`);
    case 'pruning':
      return active($localize`:@@backups.state.pruning:Pruning`);
    case 'completed':
      return { tone: 'ok', icon: 'check_circle', text: $localize`:@@backups.state.completed:Completed`, hint: null };
    case 'completed_with_warnings':
      return {
        tone: 'warn',
        icon: 'warning',
        text: $localize`:@@backups.state.completed-with-warnings:Completed with warnings`,
        hint: null,
      };
    case 'failed':
      return { tone: 'bad', icon: 'error', text: $localize`:@@backups.state.failed:Failed`, hint: null };
    case 'interrupted':
      return {
        tone: '',
        icon: 'pause_circle',
        text: $localize`:@@backups.state.interrupted:Interrupted`,
        hint: $localize`:@@backups.state.interrupted-hint:Interrupted by a drain or eviction; the Job retries it.`,
      };
    case 'abandoned':
      return { tone: 'bad', icon: 'error', text: $localize`:@@backups.state.abandoned:Abandoned`, hint: null };
    default:
      return { tone: '', icon: 'help', text: state, hint: null };
  }
}

function active(text: string): StateView {
  return { tone: 'info', icon: 'autorenew', text, hint: null };
}

/** The translated name of an operation. */
export function operationText(operation: string): string {
  switch (operation) {
    case 'create':
      return $localize`:@@backups.op.create:Create`;
    case 'delete':
      return $localize`:@@backups.op.delete:Delete`;
    default:
      return operation;
  }
}

/** The translated name of a phase of a running create (R-BAK-009). */
export function phaseText(phase: string | undefined): string {
  switch (phase) {
    case 'starting':
      return $localize`:@@backups.phase.starting:starting`;
    case 'snapshot':
      return $localize`:@@backups.phase.snapshot:snapshot`;
    case 'copying':
      return $localize`:@@backups.phase.copying:copying`;
    case 'finalizing':
      return $localize`:@@backups.phase.finalizing:finalizing`;
    case 'pruning':
      return $localize`:@@backups.phase.pruning:pruning`;
    default:
      return phase ?? '–';
  }
}

/** The seconds a run took: to its end, or to `now` while it runs; `null` for a timestamp that does not parse. */
export function runSeconds(run: BackupRun, now: number): number | null {
  const start = Date.parse(run.startedAt);
  const end = run.finishedAt === null ? now : Date.parse(run.finishedAt);
  return Number.isNaN(start) || Number.isNaN(end) ? null : (end - start) / 1000;
}

/** A number the result carries under `key`, or `null` when the run's result has none (a run that failed has no result). */
export function resultNumber(run: BackupRun, key: string): number | null {
  const v = run.result?.[key];
  return typeof v === 'number' ? v : null;
}

/** The warnings of a run's result (R-BAK-017: a sweep stopped by a foreign key, a damaged blob, an unregistered table). */
export function resultWarnings(run: BackupRun): readonly string[] {
  const v = run.result?.['warnings'];
  return Array.isArray(v) ? v.filter((w): w is string => typeof w === 'string') : [];
}

/** The `code` of a stored problem object, or `null`. */
export function errorCode(error: Readonly<Record<string, unknown>> | null): string | null {
  const c = error?.['code'];
  return typeof c === 'string' ? c : null;
}

/** A Job name is a DNS label of at most 63 characters ([Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/)). */
export const JOB_NAME_MAX = 63;

const MANUAL_INFIX = '-manual-';

/**
 * The command of the "Start a backup now" panel (R-UI-048): `kubectl -n <namespace> create job --from=cronjob/<name>
 * <name>-manual-<unix seconds>`. A CronJob name may have 52 characters, so a Job name built from it can exceed 63; the
 * browser then shortens the CronJob part of the Job name (not the `--from` reference), dropping a trailing separator that
 * would make the name end in a non-alphanumeric character. A value `manualRun` does not carry shows as a placeholder.
 */
export function manualRunCommand(manualRun: BackupSummary['manualRun'], unixSeconds: number): string {
  const namespace = manualRun.namespace ?? '<namespace>';
  const cronJob = manualRun.cronJob ?? '<cronjob>';
  const suffix = `${MANUAL_INFIX}${Math.floor(unixSeconds)}`;
  const room = Math.max(1, JOB_NAME_MAX - suffix.length);
  const base = cronJob.length > room ? cronJob.slice(0, room).replace(/(?<![^a-z0-9])[^a-z0-9]+$/, '') : cronJob;
  return `kubectl -n ${namespace} create job --from=cronjob/${cronJob} ${base}${suffix}`;
}

/**
 * What is known of a stored backup's signature (R-UI-048, backup-and-restore.md R-BAK-034), or `null` for a state this screen does not
 * know. Only `verified` is green and reads "Signed" alone: a signature nobody checked says nothing about who made the backup.
 */
export function signatureView(signature: string): StateView | null {
  switch (signature) {
    case 'verified':
      return { tone: 'ok', icon: 'verified', text: $localize`:@@backups.signature.verified:Signed`, hint: null };
    case 'unknown_key':
      return { tone: 'warn', icon: 'gpp_maybe', text: $localize`:@@backups.signature.unknown-key:Key not trusted`, hint: null };
    case 'not_checked':
      return { tone: '', icon: 'help_outline', text: $localize`:@@backups.signature.not-checked:Signed, not checked`, hint: null };
    case 'unsigned':
      return { tone: '', icon: 'key_off', text: $localize`:@@backups.signature.unsigned:Not signed`, hint: null };
    case 'invalid':
      return { tone: 'warn', icon: 'gpp_maybe', text: $localize`:@@backups.signature.invalid:Signature not valid`, hint: null };
    default:
      return null;
  }
}

/** Why Quader refused a backup of the target (R-BAK-034): what it found out about its signature. */
export function refusedReason(signature: string): string {
  switch (signature) {
    case 'unsigned':
      return $localize`:@@backups.refused.unsigned:not signed`;
    case 'unknown_key':
      return $localize`:@@backups.refused.unknown-key:signed with an unknown key`;
    case 'invalid':
      return $localize`:@@backups.refused.invalid:its signature is not valid`;
    default:
      return signature;
  }
}

/** The key a create signed its backup with, by its ID, or `null` where the run signed none (R-BAK-033). */
export function resultKeyId(run: BackupRun): string | null {
  const v = run.result?.['signatureKeyId'];
  return typeof v === 'string' && v !== '' ? v : null;
}

/** A count in the viewer's language, with grouping: "12,345". */
export function grouped(n: number): string {
  return new Intl.NumberFormat(($localize as { locale?: string }).locale || 'en-US').format(n);
}

/** "1 finding", "12,345 findings": a count of findings in the viewer's language. */
export function findingsText(count: number): string {
  if (count === 1) return $localize`:@@backups.verify.one-finding:1\u00a0finding`;
  const n = grouped(count);
  return $localize`:@@backups.verify.findings:${n}:count:\u00a0findings`;
}

/**
 * The badge of a verification (R-UI-048, R-BAK-019, Q-UI-1740): what it says about the target, not only whether it ran. Green only for a
 * verification that ended and found nothing; one that found something is red with its count, because the target does not hold what a
 * backup lists; one that could not end is red; one interrupted by a drain is neutral, as a run's (R-BAK-012): it says nothing about the
 * target.
 */
export function verificationView(state: string, findingsCount: number): StateView {
  switch (state) {
    case 'completed':
      return findingsCount === 0
        ? { tone: 'ok', icon: 'check_circle', text: $localize`:@@backups.verify.clean:No findings`, hint: null }
        : { tone: 'bad', icon: 'error', text: findingsText(findingsCount), hint: null };
    case 'failed':
      return { tone: 'bad', icon: 'error', text: $localize`:@@backups.state.failed:Failed`, hint: null };
    case 'interrupted':
      return {
        tone: '',
        icon: 'pause_circle',
        text: $localize`:@@backups.state.interrupted:Interrupted`,
        hint: $localize`:@@backups.verify.interrupted-hint:Interrupted by a drain or eviction; it says nothing about the target.`,
      };
    default:
      return { tone: '', icon: 'help', text: state, hint: null };
  }
}

/** The translated name of what started a run or a verification (`schedule`: the CronJob or a Job made from it, R-BAK-012, R-BAK-019). */
export function triggerText(trigger: string): string {
  switch (trigger) {
    case 'schedule':
      return $localize`:@@backups.trigger.schedule:Scheduled`;
    case 'manual':
      return $localize`:@@backups.trigger.manual:Manual`;
    default:
      return trigger;
  }
}

/** The translated name of a finding's kind (R-BAK-019). */
export function findingKindText(kind: string): string {
  switch (kind) {
    case 'missing':
      return $localize`:@@backups.finding.missing:Missing`;
    case 'size_mismatch':
      return $localize`:@@backups.finding.size-mismatch:Wrong size`;
    case 'digest_mismatch':
      return $localize`:@@backups.finding.digest-mismatch:Wrong content`;
    case 'file_checksum_mismatch':
      return $localize`:@@backups.finding.file-checksum-mismatch:Wrong checksum`;
    case 'backup_not_authenticated':
      return $localize`:@@backups.finding.not-authenticated:Not signed with a trusted key`;
    default:
      return kind;
  }
}

/** One finding of a verification's stored result (R-BAK-019). */
export interface VerificationFinding {
  readonly kind: string;
  readonly backupId: string;
  readonly object: string;
  /** The server's English words where the kind does not say it all; shown under **Technical details** (R-UI-214). */
  readonly detail: string | null;
}

/** The findings the record stores (at most the first 1,000, R-BAK-019); an entry that is no object is left out. */
export function verificationFindings(v: BackupVerification): readonly VerificationFinding[] {
  const list = v.result?.['findings'];
  if (!Array.isArray(list)) return [];
  return list.flatMap((f: unknown) => {
    if (typeof f !== 'object' || f === null) return [];
    const r = f as Record<string, unknown>;
    const str = (k: string): string => (typeof r[k] === 'string' ? (r[k] as string) : '');
    return [{ kind: str('kind'), backupId: str('backupId'), object: str('object'), detail: str('detail') || null }];
  });
}

/** What a finding names: a blob by the file that holds it with its size and its digest for the button, else the target's object. */
export interface FindingObject {
  readonly name: string;
  readonly sha256: string | null;
  readonly size: number | null;
}

/**
 * A finding's object as a person knows it (R-UI-283): a pool object is a blob, named by the first file of the installation that holds
 * it ("inventory-0.3.0.tgz in web/npm-local") or as a blob no artifact holds, with its size where the installation still stores it; its
 * digest is a detail. The target's other objects (its marker, a backup's files) are named by their key.
 */
export function findingObject(v: Pick<BackupVerification, 'blobs'>, f: Pick<VerificationFinding, 'object'>): FindingObject {
  const hex = /^(?:sha256:)?([0-9a-f]{64})(?:\.[a-z0-9-]+)?$/.exec(f.object)?.[1];
  if (!hex) return { name: f.object, sha256: null, size: null };
  const held = v.blobs.find((b) => b.sha256 === hex);
  return { name: blobName(held?.item), sha256: hex, size: held?.size ?? null };
}

/** The backup IDs a verification's result lists under `key`: the backups it verified, or those retention deleted meanwhile. */
export function resultIds(v: BackupVerification, key: 'verified' | 'superseded'): readonly string[] {
  const list = v.result?.[key];
  return Array.isArray(list) ? list.filter((id): id is string => typeof id === 'string') : [];
}

/** The seconds a verification took, or `null` for a timestamp that does not parse. */
export function verificationSeconds(v: Pick<BackupVerification, 'startedAt' | 'finishedAt'>): number | null {
  const start = Date.parse(v.startedAt);
  const end = Date.parse(v.finishedAt);
  return Number.isNaN(start) || Number.isNaN(end) ? null : Math.max(0, (end - start) / 1000);
}

/** The server's English `message` of a stored problem object, for **Technical details** (R-UI-214), or `null`. */
export function errorMessage(error: Readonly<Record<string, unknown>> | null): string | null {
  const m = error?.['message'];
  return typeof m === 'string' && m !== '' ? m : null;
}
