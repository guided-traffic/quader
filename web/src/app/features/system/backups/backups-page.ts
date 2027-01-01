import { DocumentBlock } from '../../../shared/document-block';
import { TimePipe } from '../../../shared/time-pipe';
import { Component, DestroyRef, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { live } from '../../../core/live-refresh';
import { Router } from '@angular/router';
import {
  BACKUP_OPERATIONS,
  BACKUP_STATES,
  BackupRun,
  BackupsApi,
  BackupVerification,
} from '../../../api/backups-api';
import { describeBackupProblem } from '../../../core/http/problem-messages-backup';
import { SelectField, SelectOption } from '../../../shared/access/fields';
import { ErrorNotice } from '../../../shared/error-notice';
import { EmptyState } from '../../../shared/ui/empty-state';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';
import { FilterPanel } from '../../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../../shared/ui/list-head';
import { NoValue } from '../../../shared/ui/no-value';
import { PagedResource, failureOf, valueOf } from '../../../shared/paged-resource';
import { formatSize } from '../../packages/format-size';
import { REFRESH_INTERVAL_MS } from '../system-status';
import { BackupState } from './backup-state';
import { durationText } from '../../../shared/duration-text';
import {
  VerificationFinding,
  findingObject,
  errorCode,
  errorMessage,
  findingKindText,
  grouped,
  operationText,
  phaseText,
  refusedReason,
  resultKeyId,
  resultNumber,
  resultWarnings,
  resultIds,
  runSeconds,
  signatureView,
  stateView,
  triggerText,
  verificationFindings,
  verificationSeconds,
  verificationView,
} from './backups-model';
import { Help } from '../../../shared/ui/help';
import { TechnicalDetails } from '../../../shared/technical-details';
import { ManualRunPanel } from './manual-run-panel';
import { SystemRefresh } from '../system-refresh';
import { Loading } from '../../../shared/ui/loading';
import { Busy } from '../../../shared/ui/busy';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { docHref } from '../../../core/help-topics';
import { HashDetails, checksumsOf, keyIdFact, sha256Fact } from '../../../shared/ui/hash-details';

/** Runs per page of the list; the automatic refresh keeps the first page current and leaves a longer list alone. */
export const RUNS_PAGE_SIZE = 25;

/** Verifications per page of their list, as the runs. */
export const VERIFICATIONS_PAGE_SIZE = 25;

/** The findings an opened verification shows before **Show all**; all of them grow the page, never a box of its own (R-UI-215). */
export const FINDINGS_SHOWN = 20;

/**
 * The tab Backups of the page System status (R-UI-048, R-UI-164, R-API-050): the status of the backup job, the run in progress,
 * the runs, the stored backups the newest listing run found, the command for a manual run and, after a restore, where this
 * installation came from. The screen only reads: every request it sends is a GET. It refreshes with the status screen's
 * interval; the page's header pauses and refreshes it (Q-UI-651). The runs' filters are the head of every list: **Filters**
 * opens the drawer, the filters that are set stand beside it as chips (Q-UI-566).
 */
@Component({
  selector: 'quader-backups-page',
  imports: [
    Busy,
    FigureText,
    DataTable,
    Loading,
    DocumentBlock,
    TimePipe,
    EmptyState,
    ErrorNotice,
    FilterPanel,
    ListHead,
    NoValue,
    SelectField,
    BackupState,
    Help,
    ManualRunPanel,
    HashDetails,
    TechnicalDetails,
  ],
  templateUrl: './backups-page.html',
  styleUrl: './backups-page.scss',
})
export class BackupsPage {
  /** The documentation's address of a page and a heading, typed (R-UI-050); a link opens it in a tab of its own. */
  protected readonly docHref = docHref;
  private readonly api = inject(BackupsApi);
  private readonly router = inject(Router);
  private readonly pageRefresh = inject(SystemRefresh);

  /** Query parameters of the run filters. */
  readonly operation = input<string | undefined>();
  readonly state = input<string | undefined>();

  protected readonly operations = BACKUP_OPERATIONS;
  protected readonly states = BACKUP_STATES;
  protected readonly operationText = operationText;
  protected readonly phaseText = phaseText;
  protected readonly durationText = durationText;
  protected readonly formatSize = formatSize;

  /** The size of a file that a finding names (R-UI-300). */
  protected readonly objectSize = fileSize;
  protected readonly describeBackupProblem = describeBackupProblem;
  protected readonly errorCode = errorCode;
  protected readonly resultNumber = resultNumber;
  protected readonly resultWarnings = resultWarnings;
  protected readonly caption = $localize`:@@backups.runs.caption:Backup runs, newest first`;
  protected readonly blobsLabel = $localize`:@@backups.active.blobs-label:Blobs copied`;
  protected readonly storedCaption = $localize`:@@backups.stored.caption:Complete backups found in the target`;
  /**
   * The runs' and the stored backups' columns: each as wide as its values on one line (a pod's name, a backup's ID, a time, a size), the
   * rows stacked where they do not fit (R-UI-174). In a table of their own the pod's name broke into four lines and the list scrolled
   * sideways at every width once the render seed held runs (2026-11-29).
   */
  protected readonly runColumns: readonly TableColumn[] = [
    { id: 'started', label: $localize`:@@backups.col.started:Started` },
    { id: 'operation', label: $localize`:@@backups.col.operation:Operation` },
    { id: 'pod', label: $localize`:@@backups.col.pod:Pod` },
    { id: 'state', label: $localize`:@@backups.col.state:State` },
    { id: 'backupId', label: $localize`:@@backups.col.backup-id:Backup ID` },
    { id: 'snapshot', label: $localize`:@@backups.col.snapshot:Snapshot` },
    { id: 'duration', label: $localize`:@@backups.col.duration:Duration` },
    { id: 'database', label: $localize`:@@backups.col.database:Database`, numeric: true },
    { id: 'blobsCopied', label: $localize`:@@backups.col.blobs-copied:Blobs copied`, numeric: true, wrap: true },
    { id: 'warnings', label: $localize`:@@backups.col.warnings:Warnings`, numeric: true },
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true },
  ];
  protected readonly storedColumns: readonly TableColumn[] = [
    { id: 'backupId', label: $localize`:@@backups.col.backup-id:Backup ID` },
    { id: 'snapshot', label: $localize`:@@backups.col.snapshot:Snapshot` },
    {
      id: 'signature',
      label: $localize`:@@backups.stored.signature:Signature`,
      help: $localize`:@@backups.stored.signature-help:Signed: a key this installation trusts signed the backup. Key not trusted: it is signed with a key this installation does not trust. Not checked: it is signed, but the run had no trusted key, or none is trusted now. A restore takes only a backup that a trusted key signed, unless another is accepted for that restore.`,
    },
    { id: 'version', label: $localize`:@@backups.stored.version:Quader version`, wrap: true },
    { id: 'schema', label: $localize`:@@backups.stored.schema:Schema step`, wrap: true },
    { id: 'database', label: $localize`:@@backups.col.database:Database`, numeric: true },
    { id: 'blobs', label: $localize`:@@backups.stored.blobs:Blobs`, numeric: true },
    { id: 'blobSize', label: $localize`:@@backups.stored.blob-size:Blob size`, numeric: true, wrap: true },
  ];

  protected readonly now = signal(Date.now());
  /** The drawer's values; they reach the address with **Apply filters** and go back to it when the drawer closes without. */
  protected readonly operationDraft = signal('');
  protected readonly stateDraft = signal('');
  protected readonly panelOpen = signal(false);
  protected readonly noRun = $localize`:@@backups.runs.empty-none:There is no backup run yet.`;
  protected readonly noMatch = $localize`:@@backups.runs.empty:No backup run matches.`;
  protected readonly operationOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@backups.filter.any:Any` },
    ...BACKUP_OPERATIONS.map((o) => ({ value: o, label: operationText(o) })),
  ];
  protected readonly stateOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@backups.filter.any:Any` },
    ...BACKUP_STATES.map((st) => ({ value: st, label: stateView(st, false).text })),
  ];
  protected readonly selectedId = signal<string | null>(null);

  protected readonly runs = new PagedResource<BackupRun>((r) => r.id, RUNS_PAGE_SIZE);
  protected readonly verifications = new PagedResource<BackupVerification>((v) => v.id, VERIFICATIONS_PAGE_SIZE);

  protected readonly triggerText = triggerText;
  protected readonly findingKindText = findingKindText;
  protected readonly errorMessage = errorMessage;
  protected readonly resultIds = resultIds;
  protected readonly verificationView = verificationView;
  protected readonly findingsShown = FINDINGS_SHOWN;
  protected readonly verificationHeading = $localize`:@@backups.verify.heading:Verification`;
  /** Where the backup holds the replicas' login, it could write the verification's record too (H-555, Q-BAK-85). */
  protected readonly loginNote = $localize`:@@backups.verify.login-note:The backup uses the replicas' database login (database.backup_role is empty), so it could write this record too.`;
  protected readonly verificationsCaption = $localize`:@@backups.verifications.caption:Verifications of the target, newest first`;
  protected readonly noVerification = $localize`:@@backups.verifications.empty:There is no verification yet.`;
  /** The verifications' columns (R-UI-048, R-UI-174): the help of a column says what it means for every row (Q-UI-1500). */
  protected readonly verificationColumns: readonly TableColumn[] = [
    { id: 'started', label: $localize`:@@backups.col.started:Started` },
    { id: 'trigger', label: $localize`:@@backups.col.trigger:Trigger` },
    { id: 'pod', label: $localize`:@@backups.col.pod:Pod` },
    {
      id: 'state',
      label: $localize`:@@backups.col.state:State`,
      help: $localize`:@@backups.verifications.state-help:What the verification found in the target, or that it could not end.`,
    },
    {
      id: 'backup',
      label: $localize`:@@backups.col.backup-verified:Newest backup`,
      help: $localize`:@@backups.verifications.backup-help:The newest complete backup the target held when the verification ran, which it checked.`,
    },
    { id: 'findings', label: $localize`:@@backups.col.findings:Findings`, numeric: true },
    { id: 'duration', label: $localize`:@@backups.col.duration:Duration` },
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true },
  ];
  /** The verifications opened in their rows, and those whose findings show all. */
  private readonly openVerifications = signal<ReadonlySet<string>>(new Set());
  private readonly allFindings = signal<ReadonlySet<string>>(new Set());

  /** The summary and, while a run is active, that run with its progress: one load, so the two never disagree. */
  protected readonly status = resource({
    loader: async () => {
      const summary = await this.api.summary();
      const active = summary.active ? await this.api.run(summary.active.id).catch(() => null) : null;
      return { summary, active };
    },
  });
  protected readonly detail = resource({
    params: () => this.selectedId() ?? undefined,
    loader: ({ params }) => this.api.run(params),
  });

  protected readonly summary = computed(() => valueOf(this.status)?.summary ?? null);
  protected readonly activeRun = computed(() => valueOf(this.status)?.active ?? null);
  /** The status's failure, kept while it reads again (R-UI-216); its notice's Retry reads the page again (`refresh`). */
  protected readonly statusFailure = failureOf(this.status);
  protected readonly detailFailure = failureOf(this.detail);
  protected readonly detailRun = computed(() => valueOf(this.detail) ?? null);

  /** The age of the last success, against the clock that ticks with the refresh. */
  protected readonly lastSuccessAge = computed(() => {
    const at = this.summary()?.lastSuccessAt;
    return at ? durationText((this.now() - Date.parse(at)) / 1000) : null;
  });
  protected readonly lastFailureText = computed(() => {
    const failure = this.summary()?.lastFailure;
    if (!failure) return null;
    return failure.code ? (describeBackupProblem(failure.code) ?? null) : null;
  });
  protected readonly storedAsOf = computed(() => this.summary()?.storedBackups ?? null);
  /** The verification of the target (R-BAK-019): the newest that ended, its age, and its badge. */
  protected readonly verification = computed(() => this.summary()?.verification ?? null);
  protected readonly lastVerificationAge = computed(() => {
    const at = this.verification()?.last?.finishedAt;
    return at ? durationText(Math.max(0, (this.now() - Date.parse(at)) / 1000)) : null;
  });
  protected readonly lastVerificationView = computed(() => {
    const last = this.verification()?.last;
    return last ? verificationView(last.state, last.findingsCount) : null;
  });

  private readonly appliedOperation = computed(() => (this.operations as readonly string[]).includes(this.operation() ?? '') ? this.operation()! : '');
  private readonly appliedState = computed(() => (this.states as readonly string[]).includes(this.state() ?? '') ? this.state()! : '');

  /** The filters in the address as the head's chips (Q-UI-422). */
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const out: ListChip[] = [];
    const operation = this.appliedOperation();
    if (operation) out.push({ key: 'operation', label: $localize`:@@backups.filter.operation:Operation`, value: operationText(operation) });
    const state = this.appliedState();
    if (state) out.push({ key: 'state', label: $localize`:@@backups.filter.state:State`, value: this.stateName(state) });
    return out;
  });

  constructor() {
    this.pageRefresh.register(() => this.refresh(), inject(DestroyRef));
    effect(() => {
      this.appliedOperation();
      this.appliedState();
      untracked(() => {
        this.restage();
        this.loadRuns();
      });
    });
    // Read again while the page is seen and not paused, at once when it is seen again (R-UI-213).
    live({ reload: () => this.refresh(), every: () => REFRESH_INTERVAL_MS, when: () => !this.pageRefresh.paused() });
    void this.verifications.start(this.api.verifications());
  }

  private loadRuns(): void {
    void this.runs.start(
      this.api.runs({ operation: this.appliedOperation(), state: this.appliedState() }),
    );
  }

  /** Reloads the status and the open run, and the first page of the list unless the user has loaded further pages. */
  protected refresh(): void {
    this.now.set(Date.now());
    this.status.reload();
    if (this.selectedId() !== null) this.detail.reload();
    // The runs shown are read again in place: the rows, the open run and what **Load more** added stay (R-UI-213).
    void this.runs.refresh().catch(() => undefined);
    void this.verifications.refresh().catch(() => undefined);
  }

  /** The verifications' notice's Retry, as the runs' (R-UI-216). */
  protected retryVerifications(): void {
    void (this.verifications.loaded() ? this.verifications.more() : this.verifications.reload());
  }

  protected isOpen(v: BackupVerification): boolean {
    return this.openVerifications().has(v.id);
  }

  protected toggle(v: BackupVerification): void {
    this.openVerifications.update((open) => toggled(open, v.id));
  }

  protected openLabel(v: BackupVerification): string {
    return $localize`:@@backups.verifications.open:Details of the verification of pod ${v.pod}:pod:`;
  }

  protected readonly findingObject = findingObject;
  protected readonly checksumsOf = checksumsOf;
  protected readonly digestOf = sha256Fact;

  protected readonly signatureView = signatureView;
  protected readonly refusedReason = refusedReason;
  protected readonly grouped = grouped;
  protected readonly resultKeyId = resultKeyId;
  /** A key's ID is a detail (R-UI-283): it opens from the button beside what is known of the signature. */
  protected readonly keyOf = keyIdFact;
  protected readonly runKeyLabel = $localize`:@@backups.signature.key-of-run:Signing key of this run`;

  protected keyLabel(backupId: string): string {
    return $localize`:@@backups.signature.key-of:Key named by the signature of backup ${backupId}:id:`;
  }

  /** The findings an opened verification shows: the first `FINDINGS_SHOWN`, or every one the record stores after **Show all**. */
  protected shownFindings(v: BackupVerification): readonly VerificationFinding[] {
    const all = verificationFindings(v);
    return this.allFindings().has(v.id) ? all : all.slice(0, FINDINGS_SHOWN);
  }

  protected storedFindings(v: BackupVerification): number {
    return verificationFindings(v).length;
  }

  protected showAll(v: BackupVerification): void {
    this.allFindings.update((all) => new Set(all).add(v.id));
  }

  protected showingAll(v: BackupVerification): boolean {
    return this.allFindings().has(v.id) || verificationFindings(v).length <= FINDINGS_SHOWN;
  }

  /** The findings the record does not keep (beyond the first 1,000, R-BAK-019): counted, never listed. */
  protected unstoredFindings(v: BackupVerification): number {
    return Math.max(0, v.findingsCount - verificationFindings(v).length);
  }

  protected showAllLabel(v: BackupVerification): string {
    const n = grouped(this.storedFindings(v));
    return $localize`:@@backups.verifications.show-all:Show all findings (${n}:count:)`;
  }

  protected unstoredText(v: BackupVerification): string {
    const n = grouped(this.unstoredFindings(v));
    return $localize`:@@backups.verifications.unstored:Findings the record does not keep:\u00a0${n}:count:. quader backup verify prints every one.`;
  }

  protected verificationDuration(v: BackupVerification): string {
    const seconds = verificationSeconds(v);
    return seconds === null ? '' : durationText(seconds);
  }

  protected notAuthenticated(v: BackupVerification): number {
    const n = v.result?.['notAuthenticated'];
    return typeof n === 'number' ? n : 0;
  }

  /**
   * The runs' notice's Retry (R-UI-216): a first page that failed is read again from the start, a **Load more** that failed is
   * loaded again. `refresh` reads only a list that has its first page.
   */
  protected retryRuns(): void {
    void (this.runs.loaded() ? this.runs.more() : this.runs.reload());
  }

  /** The drawer's fields back to the filters the list shows. */
  protected restage(): void {
    this.operationDraft.set(this.appliedOperation());
    this.stateDraft.set(this.appliedState());
  }

  protected apply(): void {
    this.navigate({ operation: this.operationDraft() || null, state: this.stateDraft() || null });
  }

  protected removeChip(chip: ListChip): void {
    this.navigate({ [chip.key]: null });
  }

  protected clear(): void {
    this.navigate({ operation: null, state: null });
  }

  private navigate(queryParams: Record<string, string | null>): void {
    void this.router.navigate([], { queryParams, queryParamsHandling: 'merge' });
  }

  protected open(run: BackupRun): void {
    this.selectedId.set(run.id);
  }

  protected close(): void {
    this.selectedId.set(null);
  }

  protected duration(run: BackupRun): string {
    const seconds = runSeconds(run, this.now());
    return seconds === null ? '' : durationText(seconds);
  }

  protected databaseBytes(run: BackupRun): string {
    const bytes = resultNumber(run, 'databaseBytes');
    return bytes === null ? '' : formatSize(bytes);
  }

  protected blobsCopied(run: BackupRun): string {
    const copied = run.progress.blobsCopied;
    return copied === undefined ? '' : String(copied);
  }

  /** The pretty-printed result of an open run. */
  protected readonly copyResult = $localize`:@@backups.copy-result:Copy the result`;

  protected stateName(state: string): string {
    return stateView(state, false).text;
  }

  protected detailLabel(run: BackupRun): string {
    return $localize`:@@backups.details.label:Details of the run of pod ${run.pod}:pod:`;
  }
}

/** A copy of `set` with `id` added, or removed where it was there. */
function toggled(set: ReadonlySet<string>, id: string): ReadonlySet<string> {
  const next = new Set(set);
  if (!next.delete(id)) next.add(id);
  return next;
}
