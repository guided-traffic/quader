import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../../shared/agent-fill';
import { RouterLink } from '@angular/router';
import { Job, JobReference, jobActive } from '../../../api/jobs-api';
import { Page } from '../../../api/pagination';
import { ApiError } from '../../../api/problem';
import { TrashApi, TrashEntry, TrashOperation, TrashPurgeFailure, TrashRestoreResult } from '../../../api/trash-api';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live } from '../../../core/live-refresh';
import { Notifier } from '../../../core/notifier';
import { fileWords, fileTitle } from '../../../shared/blob-name';
import { Confirm } from '../../../shared/confirm-dialog';
import { CopyButton } from '../../../shared/copy-button';
import { ErrorNotice } from '../../../shared/error-notice';
import { InFront, InFrontNotice } from '../../../shared/in-front';
import { JobProgress } from '../../../shared/job-progress';
import { PagedResource, asApiError } from '../../../shared/paged-resource';
import { personName } from '../../../shared/person-name';
import { TechnicalDetails } from '../../../shared/technical-details';
import { Busy } from '../../../shared/ui/busy';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { HashDetails, HashFact, fileNameFact, realNameOf } from '../../../shared/ui/hash-details';
import { Loading } from '../../../shared/ui/loading';
import { TimeAgo, timeAgo } from '../../../shared/ui/time-ago';
import { formatSize } from '../../packages/format-size';
import {
  RestoreOutcome,
  causeText,
  daysLeft,
  deletedPart,
  deletionHashes,
  deletionName,
  entryHashes,
  entryName,
  keptText,
  namedByPath,
  restoreOutcome,
  restoreRefusalText,
} from './trash-model';

/** A row's details show at most this many files (R-UI-215: a list opened in a row is bounded); the rest is a count. */
export const DETAIL_FILES = 8;

/** What a row is doing or answered: its act under way, a restore's job, a restore's outcome, a failure of its act. */
interface RowState {
  readonly busy?: 'restore' | 'replace' | 'remove';
  readonly job?: JobReference;
  readonly outcome?: RestoreOutcome;
  readonly failure?: ApiError;
}

/** The files a row's details read, or the failure of the read. */
interface RowFiles {
  readonly page?: Page<TrashEntry>;
  readonly failure?: ApiError;
}

/**
 * The deletions of a trash can (api-and-ui.md R-UI-014, Q-UI-2076): one row per deletion, named by what was deleted ("lib 4.3", or the
 * path the person named), with who deleted it and when, its size and how long it is kept; **Restore** brings it back where it was, and
 * **Delete permanently** removes it for good after a question. A row's chevron opens its files with their checksums (R-UI-283: a hash is
 * a detail). A restore that leaves files behind says why in the row, and offers **Restore and replace** where another file holds a path; a
 * restore above the synchronous bound runs as a job whose progress the row shows. The list grows the page (R-UI-215) and reads itself
 * again while it is seen, fast while a restore runs (R-UI-213). A deletion the purge could not remove for good says so below its row, with
 * the next attempt and the reason in its technical details (Q-STOR-859). A restore whose package stands in front of a remote repository's
 * says so above the list (Q-REPO-219780). One repository's (`repository`, narrowed by `path`), or every repository's
 * with the repository named in its column (the admin area's).
 */
@Component({
  selector: 'quader-trash-list',
  imports: [
    Busy,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    CopyButton,
    DataTable,
    ErrorNotice,
    HashDetails,
    InFrontNotice,
    JobProgress,
    Loading,
    RouterLink,
    TechnicalDetails,
    TimeAgo,
  ],
  template: `
    <!-- The row of what came back is gone, so what it stands in front of is said here, until the next act (Q-REPO-219780). -->
    @if (inFront(); as f) {
      <quader-in-front [of]="f.notes" [name]="f.name" />
    }
    <quader-data-table
      [caption]="caption()"
      [columns]="columns()"
      [loaded]="list.loaded()"
      [loading]="list.loading()"
      loadingText="Loading the trash can."
      i18n-loadingText="@@trash.loading"
      [error]="list.error()"
      [empty]="list.loaded() && list.items().length === 0"
      [emptyText]="emptyText()"
      [hasMore]="list.hasMore()"
      (more)="list.more()"
      (retry)="load()"
      data-testid="trash-table"
    >
      @for (op of list.items(); track op.id) {
        @let state = rowState(op.id);
        <tr data-testid="trash-row">
          <th scope="row">
            <div class="name-cell">
              <button
                type="button"
                class="btn btn-tertiary btn-icon on-line"
                data-testid="trash-row-toggle"
                [attr.aria-expanded]="isOpen(op.id)"
                [attr.aria-controls]="'trash-' + op.id"
                [attr.aria-label]="detailsLabel(op)"
                [title]="detailsLabel(op)"
                (click)="toggle(op)"
              >
                <span class="material-icons expand-chevron" aria-hidden="true">expand_more</span>
              </button>
              <span class="name-text">
                <span class="name" translate="no">{{ name(op) }}</span>
                @if (contentText(op); as content) {
                  &ngsp;<span class="secondary" data-testid="trash-content">{{ content }}</span>
                }
              </span>
            </div>
          </th>
          @if (showRepository()) {
            <td class="repository">
              <a translate="no" [routerLink]="trashLink(op.repository)">{{ op.repository }}</a>
            </td>
          }
          <td class="deleted">
            <quader-time-ago [at]="op.trashedAt" absolute="title" />
            &ngsp;<span class="secondary">{{ cause(op) }}</span>
          </td>
          <td class="num">{{ size(op.bytes) }}</td>
          <td class="kept">
            <time [attr.datetime]="op.expiresAt" [attr.title]="op.expiresAt">{{ kept(op) }}</time>
          </td>
          <td class="actions end">
            @if (canRestore()) {
              <button
                class="btn btn-tertiary"
                type="button"
                data-testid="trash-restore"
                [disabled]="!!state.busy || !!state.job"
                [quaderBusy]="state.busy === 'restore'"
                (click)="restore(op, false)"
              >
                <ng-container i18n="@@trash.restore">Restore</ng-container
                ><span class="visually-hidden" translate="no">&ngsp;{{ name(op) }}</span>
              </button>
            }
            @if (canRemove()) {
              <!-- The row's other act is its menu (R-UI-163): Restore stays a word, Delete permanently is asked for. -->
              <button
                class="btn btn-tertiary btn-icon"
                type="button"
                data-testid="trash-acts"
                [attr.aria-label]="actsLabel(op)"
                [title]="actsLabel(op)"
                [disabled]="!!state.busy || !!state.job"
                [quaderBusy]="state.busy === 'remove'"
                [cdkMenuTriggerFor]="rowMenu"
              >
                <span class="material-icons" aria-hidden="true">more_vert</span>
              </button>
              <ng-template #rowMenu>
                <div class="menu" cdkMenu>
                  <button
                    class="menu-item"
                    cdkMenuItem
                    type="button"
                    data-testid="trash-remove"
                    (cdkMenuItemTriggered)="remove(op)"
                    i18n="@@trash.remove"
                  >
                    Delete permanently
                  </button>
                </div>
              </ng-template>
            }
          </td>
        </tr>
        @if (op.purgeFailure; as f) {
          <tr class="answer" data-testid="trash-purge-failure">
            <td [attr.colspan]="columns().length">
              <div class="fold">
                <p class="outcome-line">
                  <span class="material-icons warn" aria-hidden="true">warning</span>
                  <span>{{ purgeFailedText(f) }}</span>
                </p>
                <quader-technical-details [text]="f.reason" [code]="f.code">
                  <dl class="facts">
                    <dt i18n="@@trash.purge-failed.at">Last attempt</dt>
                    <dd><quader-time-ago [at]="f.failedAt" /></dd>
                    <dt i18n="@@trash.purge-failed.failures">Failed attempts</dt>
                    <dd>{{ f.failures }}</dd>
                  </dl>
                </quader-technical-details>
              </div>
            </td>
          </tr>
        }
        @if (state.job || state.outcome || state.failure) {
          <!-- What the row's act answered stays beside it until the next act (R-UI-214: the reason in the reader's words). -->
          <tr class="answer" data-testid="trash-answer">
            <td [attr.colspan]="columns().length">
              <div class="fold">
                @if (state.job; as job) {
                  <quader-job-progress
                    [jobId]="job.id"
                    [label]="restoreJobLabel"
                    (finished)="jobEnded(op, $event)"
                  />
                }
                @if (state.outcome; as o) {
                  <p class="outcome-line">
                    <span class="material-icons warn" aria-hidden="true">warning</span>
                    <span>{{ outcomeText(o) }}</span>
                  </p>
                  <ul class="reasons">
                    @for (r of o.reasons; track r.code) {
                      <li>
                        <p class="reason">
                          <span>{{ refusal(r.code) }}</span>
                          <span class="paths dot-separated">
                            @for (p of r.paths.slice(0, detailFiles); track $index) {
                              <code translate="no">{{ fileName(p) }}</code>
                            }
                            @if (r.paths.length > detailFiles) {
                              <span>{{ moreText(r.paths.length - detailFiles) }}</span>
                            }
                          </span>
                        </p>
                        <quader-technical-details [text]="r.text" [code]="r.code" />
                      </li>
                    }
                  </ul>
                  @if (o.taken && canRestore()) {
                    <div class="row-actions">
                      <button
                        class="btn btn-default"
                        type="button"
                        data-testid="trash-replace"
                        [disabled]="!!state.busy"
                        [quaderBusy]="state.busy === 'replace'"
                        (click)="restore(op, true)"
                        i18n="@@trash.replace"
                      >
                        Restore and replace
                      </button>
                      <span class="hint" i18n="@@trash.replace.hint"
                        >The files at those paths now go to the trash can in their place.</span
                      >
                    </div>
                  }
                }
                @if (state.failure; as f) {
                  <quader-error-notice [error]="f" />
                }
              </div>
            </td>
          </tr>
        }
        <tr class="expansion">
          <td [attr.colspan]="columns().length">
            <div [id]="'trash-' + op.id" class="collapse-region" [class.open]="isOpen(op.id)">
              <div>
                @if (isOpen(op.id)) {
                  <div class="fold" data-testid="trash-details" data-detail>
                    <dl class="facts">
                      @if (!byPath(op)) {
                        <dt i18n="@@trash.details.path">Deleted path</dt>
                        <dd>
                          <code translate="no">{{ op.path }}</code>
                        </dd>
                      }
                      @for (h of versionHashes(op); track h.value) {
                        <dt>{{ h.label }}</dt>
                        <dd class="with-copy">
                          <code translate="no">{{ h.value }}</code><quader-copy-button class="on-line" [value]="h.value" [label]="h.copyLabel" [quiet]="true" />
                        </dd>
                      }
                      <dt i18n="@@trash.details.until">Kept until</dt>
                      <dd><quader-time-ago [at]="op.expiresAt" /></dd>
                    </dl>
                    @let f = files()[op.id];
                    @if (f?.failure; as e) {
                      <quader-error-notice [error]="e" (retry)="readFiles(op)" />
                    } @else if (f?.page; as page) {
                      <ul class="files" [attr.aria-label]="filesLabel(op)">
                        @for (e of page.items.slice(0, detailFiles); track e.id) {
                          <li>
                            <span class="file-name" translate="no">{{ entryName(op, e.path, e.label, e.committedAt ?? e.revisedAt) }}</span>
                            <span class="muted">{{ size(e.size) }}</span>
                            <quader-hash-details
                              [hashes]="hashes(op, e)"
                              [label]="checksumsLabel(e)"
                            />
                          </li>
                        }
                      </ul>
                      @if (op.items > detailFiles) {
                        <!-- The rest is a count that leads to the page of every file of the deletion (Q-UI-2091, R-UI-215). -->
                        <p class="hint">
                          <a [routerLink]="deletionLink(op)" data-testid="trash-all-files">{{
                            moreText(op.items - detailFiles)
                          }}</a>
                        </p>
                      }
                    } @else {
                      <quader-loading i18n="@@trash.details.loading"
                        >Loading the files.</quader-loading
                      >
                    }
                  </div>
                }
              </div>
            </div>
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../../shared/access/access.scss',
  styles: `
    .name-cell {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .name-cell > .btn {
      flex: none;
    }
    .name-text {
      min-inline-size: 0;
    }
    .name,
    code,
    .file-name {
      overflow-wrap: anywhere;
    }
    /* A hash with its copy action: the button stands on the value's first line (R-UI-175, .on-line). */
    .with-copy {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
    .with-copy > quader-copy-button {
      flex: none;
    }
    .secondary {
      display: block;
      font-weight: normal;
      color: var(--quader-text-muted);
    }
    td.actions {
      white-space: nowrap;
    }
    tr.expansion > td,
    tr.answer > td {
      padding: 0;
      border-block-end: 0;
    }
    .fold {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      padding: var(--quader-space-2) var(--quader-space-4) var(--quader-space-3);
    }
    /* A long reason under a row asks for no width: the columns keep what their own values need. */
    tr.answer .fold {
      contain: inline-size;
    }
    /* The list of facts is the global dl.facts: two columns, its terms above their values where the content is narrow. */
    .files,
    .reasons {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .files li {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    /* The files stand below the sentence that holds for them, at every width. */
    .reason {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin: 0;
    }
    .outcome-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin: 0;
    }
    quader-technical-details .facts {
      margin-block-end: var(--quader-space-2);
    }
    .outcome-line .material-icons {
      flex: none;
      color: var(--quader-status-warn);
    }
    .row-actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-3);
    }
    .hint {
      margin: 0;
      color: var(--quader-text-muted);
    }
  `,
})
export class TrashList {
  private readonly api = inject(TrashApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);

  /** The qualified name `<project>/<key>` of the repository whose deletions are listed; null for every repository's (the admin area). */
  readonly repository = input<string | null>(null);
  /** Only the deletions at this path or below it; '' for all. */
  readonly path = input('');
  /** Offer **Restore** (the caller's `deploy` and `delete`, which the server decides on every path). */
  readonly canRestore = input(false);
  /** Offer **Delete permanently** (the caller's `delete` or `manage`). */
  readonly canRemove = input(false);
  /** Only the deletions the purge could not remove for good (an administrator's). */
  readonly purgeFailed = input(false);
  /** A change starts the list again from its first page: an emptied trash can. */
  readonly revision = input(0);
  /** The time it is now in milliseconds; a test sets it, the page leaves it to the clock. */
  readonly now = input<number | null>(null);

  protected readonly list = new PagedResource<TrashOperation>((op) => op.id);
  protected readonly detailFiles = DETAIL_FILES;
  protected readonly size = formatSize;
  protected readonly name = deletionName;
  protected readonly byPath = namedByPath;
  protected readonly versionHashes = deletionHashes;
  protected readonly fileName = fileWords;
  protected readonly entryName = entryName;
  protected readonly refusal = restoreRefusalText;
  protected readonly restoreJobLabel = $localize`:@@trash.restore.job:Restore`;

  private readonly states = signal<Readonly<Record<string, RowState>>>({});
  protected readonly files = signal<Readonly<Record<string, RowFiles>>>({});
  /** What the last restore put in front of a remote repository's packages, null for nothing. */
  protected readonly inFront = signal<{ readonly name: string; readonly notes: readonly InFront[] } | null>(null);
  private readonly open = signal<ReadonlySet<string>>(new Set());
  /** A restore runs as a job in a row: the list reads itself again fast (R-UI-213). */
  private readonly running = computed(() => Object.values(this.states()).some((s) => !!s.job));

  protected readonly showRepository = computed(() => this.repository() === null);
  protected readonly caption = computed(() =>
    this.showRepository()
      ? $localize`:@@trash.caption.all:Deletions of every repository`
      : $localize`:@@trash.caption.repository:Deletions of this repository`,
  );
  protected readonly emptyText = computed(() =>
    this.path() !== ''
      ? $localize`:@@trash.empty.path:Nothing deleted at this path is in the trash can.`
      : $localize`:@@trash.empty:The trash can is empty.`,
  );
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'name', label: $localize`:@@trash.col.name:Deleted item`, prefer: true, width: '12rem' },
    ...(this.showRepository()
      ? [{ id: 'repository', label: $localize`:@@trash.col.repository:Repository` }]
      : []),
    { id: 'deleted', label: $localize`:@@trash.col.deleted:Deleted` },
    { id: 'size', label: $localize`:@@trash.col.size:Size`, numeric: true },
    { id: 'kept', label: $localize`:@@trash.col.kept:Kept for` },
    { id: 'actions', label: $localize`:@@trash.col.actions:Actions`, hideLabel: true, end: true },
  ]);

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // The confirmation of a row is asked from that row's own button (R-AGENT-011).
    forms.registerOpener('deleteTrashItems', () => rowConfirmation('deletion'), destroyed);
    effect(() => {
      this.repository();
      this.path();
      this.purgeFailed();
      this.revision();
      untracked(() => this.load());
    });
    live({
      reload: () => this.list.refresh(),
      every: () => (this.running() ? LIVE_FAST_MS : LIVE_SLOW_MS),
    });
  }

  protected load(): void {
    const repository = this.repository() ?? undefined;
    void this.list.start(
      this.api.operations({ repository, path: repository ? this.path() : undefined, purgeFailed: this.purgeFailed() || undefined }),
    );
  }

  protected rowState(id: string): RowState {
    return this.states()[id] ?? {};
  }

  private setState(id: string, state: RowState | null): void {
    this.states.update((all) => {
      const next = { ...all };
      if (state) next[id] = state;
      else delete next[id];
      return next;
    });
  }

  protected isOpen(id: string): boolean {
    return this.open().has(id);
  }

  protected toggle(op: TrashOperation): void {
    const open = new Set(this.open());
    if (open.has(op.id)) {
      open.delete(op.id);
    } else {
      open.add(op.id);
      if (!this.files()[op.id]?.page) void this.readFiles(op);
    }
    this.open.set(open);
  }

  protected async readFiles(op: TrashOperation): Promise<void> {
    this.files.update((all) => ({ ...all, [op.id]: {} }));
    try {
      const page = await this.api.items(op.id, DETAIL_FILES);
      this.files.update((all) => ({ ...all, [op.id]: { page } }));
    } catch (e) {
      this.files.update((all) => ({ ...all, [op.id]: { failure: asApiError(e) } }));
    }
  }

  /**
   * Brings the deletion back where it was (Q-STOR-747); with `overwrite` a live file at one of its paths goes to the trash can in its
   * place. Everything restored: the row goes and a status says so. Files left behind: the row stays and says why. A job: the row shows
   * its progress.
   */
  protected async restore(op: TrashOperation, overwrite: boolean): Promise<void> {
    if (this.rowState(op.id).busy) return;
    this.inFront.set(null);
    this.setState(op.id, {
      ...this.rowState(op.id),
      busy: overwrite ? 'replace' : 'restore',
      failure: undefined,
    });
    try {
      const outcome = await this.api.restore(op.id, overwrite);
      if (!outcome.done) {
        this.setState(op.id, { job: outcome.job });
        return;
      }
      if (this.showRestored(op, outcome.result)) await this.list.refresh();
    } catch (e) {
      this.setState(op.id, { failure: asApiError(e) });
    }
  }

  /** What a restore did, by its request or by its job: a status where everything is back, else the row says what stayed and why. True where
   *  the list has changed. */
  private showRestored(op: TrashOperation, result: TrashRestoreResult): boolean {
    const o = restoreOutcome(result);
    if (result.inFront?.length) this.inFront.set({ name: deletionName(op), notes: result.inFront });
    if (o.skipped > 0) {
      this.setState(op.id, { outcome: o });
      return o.restored > 0;
    }
    this.setState(op.id, null);
    this.notifier.status($localize`:@@trash.restored:${deletionName(op)}:name: is restored.`);
    return true;
  }

  /** A restore's job ended: its result is the restore's (R-API-015), shown as the request's answer is, and the list reads again. */
  protected async jobEnded(op: TrashOperation, job: Job): Promise<void> {
    if (jobActive(job.state)) return;
    if (job.state === 'succeeded' && job.result) {
      this.showRestored(op, job.result as unknown as TrashRestoreResult);
    } else {
      this.setState(op.id, null);
      this.notifier.alert(
        $localize`:@@trash.restore.failed:The restore of ${deletionName(op)}:name: did not finish. What it restored stays restored.`,
      );
    }
    await this.list.refresh();
  }

  /** Removes the deletion for good after a question that names it (R-UI-014). */
  protected async remove(op: TrashOperation): Promise<void> {
    if (this.rowState(op.id).busy) return;
    const name = deletionName(op);
    const answer = await this.confirm.ask({
      agentForm: 'deleteTrashItems',
      title: $localize`:@@trash.remove.title:Delete ${name}:name: permanently?`,
      lines: [
        op.items === 1
          ? $localize`:@@trash.remove.line-one:Its file is removed for good and cannot be restored.`
          : $localize`:@@trash.remove.line:Its ${op.items}:count:\u00a0files are removed for good and cannot be restored.`,
      ],
      confirmLabel: $localize`:@@trash.remove.confirm:Delete permanently`,
    });
    if (!answer) return;
    this.setState(op.id, { busy: 'remove' });
    try {
      await this.api.remove(op.id);
      this.setState(op.id, null);
      this.notifier.status($localize`:@@trash.removed:${name}:name: is deleted permanently.`);
      await this.list.refresh();
    } catch (e) {
      this.setState(op.id, { failure: asApiError(e) });
    }
  }

  protected trashLink(repository: string): string[] {
    const at = repository.indexOf('/');
    return [
      '/projects',
      repository.slice(0, at),
      'repositories',
      repository.slice(at + 1),
      'trash',
    ];
  }

  /** The page of every file of a deletion (Q-UI-2091), in its repository's trash can. */
  protected deletionLink(op: TrashOperation): string[] {
    return [...this.trashLink(op.repository), op.id];
  }

  protected cause(op: TrashOperation): string {
    return causeText(op, personName);
  }

  protected kept(op: TrashOperation): string {
    return keptText(daysLeft(op.expiresAt, this.now() ?? Date.now()));
  }

  /** That an error of Quader keeps the deletion, and when the cleanup tries again. */
  protected purgeFailedText(f: TrashPurgeFailure): string {
    const now = this.now() ?? Date.now();
    return Date.parse(f.retryAt) > now
      ? $localize`:@@trash.purge-failed.later:An error in Quader keeps it from being removed for good. The next attempt is ${timeAgo(f.retryAt, now)}:when:.`
      : $localize`:@@trash.purge-failed.next:An error in Quader keeps it from being removed for good. The next cleanup tries again.`;
  }

  /** What the row's name does not say: the part of the version a deletion took, and how many files it has where that is not one. */
  protected contentText(op: TrashOperation): string {
    return [deletedPart(op), op.items === 1 ? null : this.filesText(op.items)].filter((t) => t !== null).join(', ');
  }

  protected filesText(n: number): string {
    return n === 1
      ? $localize`:@@trash.files-one:1\u00a0file`
      : $localize`:@@trash.files:${n}:count:\u00a0files`;
  }

  protected moreText(n: number): string {
    return n === 1
      ? $localize`:@@trash.more-one:and 1\u00a0more file`
      : $localize`:@@trash.more:and ${n}:count:\u00a0more files`;
  }

  protected outcomeText(o: RestoreOutcome): string {
    if (o.restored === 0) {
      return o.skipped === 1
        ? $localize`:@@trash.outcome.none-one:Not restored: its file stays in the trash can.`
        : $localize`:@@trash.outcome.none:Not restored: its ${o.skipped}:count:\u00a0files stay in the trash can.`;
    }
    return $localize`:@@trash.outcome.part:${o.restored}:restored: restored, ${o.skipped}:skipped: left in the trash can.`;
  }

  protected actsLabel(op: TrashOperation): string {
    return $localize`:@@trash.acts:More actions for ${this.name(op)}:name:`;
  }

  protected detailsLabel(op: TrashOperation): string {
    return $localize`:@@trash.details.label:Details of ${deletionName(op)}:name:`;
  }

  protected filesLabel(op: TrashOperation): string {
    return $localize`:@@trash.details.files:Files of ${deletionName(op)}:name:`;
  }

  protected checksumsLabel(e: TrashEntry): string {
    if (e.label) return realNameOf(fileTitle(e.path, e.label));
    return $localize`:@@trash.details.checksums:Checksums of ${fileWords(e.path)}:name:`;
  }

  protected hashes(op: TrashOperation, e: TrashEntry): readonly HashFact[] {
    return [
      ...(e.label ? [fileNameFact(e.path)] : []),
      {
        label: 'SHA-256',
        value: e.sha256,
        copyLabel: $localize`:@@trash.details.copy-sha256:Copy SHA-256`,
      },
      ...entryHashes(op, e.path),
    ];
  }
}
