import { Component, DestroyRef, computed, inject, input, signal } from '@angular/core';
import { AgentForms } from '../../shared/agent-fill';
import { newIdempotencyKey } from '../../api/client';
import { IndexStateApi } from '../../api/index-state-api';
import { JobReference } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { RepositoryClass } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress, jobStateText } from '../../shared/job-progress';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { ReindexRead } from './reindex-read';

/** What a rebuild does, by the class of the repository: what its indexes are built from (R-REPO-016). */
export function rebuildText(source: RepositoryClass): string {
  switch (source) {
    case 'virtual':
      return $localize`:@@index-rebuild.what.virtual:Every index is built again from the members. Clients keep reading the published indexes until the new ones are ready.`;
    case 'remote':
      return $localize`:@@index-rebuild.what.remote:The upstream's index is read whole again and every index is built anew. Clients keep reading the published indexes until the new ones are ready.`;
    default:
      return $localize`:@@index-rebuild.what.local:Every index is built again from the stored packages. Clients keep reading the published indexes until the new ones are ready.`;
  }
}

/**
 * The rebuild of a repository's indexes (R-UI-291, R-REPO-016, Q-UI-2407), one for every format, shown by the repository page in its
 * section **Indexes** where `GET …/reindex` answered a holder of `manage`: below the index state of a format that has one, alone for
 * the others (a Conda or RubyGems build, R-CONDA-018, R-GEMS-020). It shows the newest job of the format's reindex kind (for a format with
 * a job-built index the kind of every build, the automatic ones too) from the page's one read of it (`reindexRead`, Q-UI-2408), which
 * reads it again while it is seen (R-UI-213). **Rebuild all indexes** asks first, then requests `POST …/reindex`; a request that meets a
 * rebuild already queued or running follows that one.
 */
@Component({
  selector: 'quader-index-rebuild',
  imports: [Busy, ErrorNotice, JobProgress, Loading, TimePipe],
  template: `
    <div class="rebuild" data-testid="index-rebuild">
      <div class="buttons">
        <button
          quaderBusy
          class="btn btn-default"
          type="button"
          [disabled]="requesting() || running()"
          (click)="request()"
          data-testid="index-state-reindex"
          i18n="@@index-state.reindex"
        >
          Rebuild all indexes
        </button>
      </div>
      <p class="hint">{{ what() }}</p>

      @if (reindex().failure(); as f) {
        <quader-error-notice [error]="f" (retry)="reindex().load()" />
      } @else if (reindex().answered() !== true) {
        <quader-loading i18n="@@index-rebuild.loading">Loading the last build of the indexes.</quader-loading>
      } @else if (reindex().latest(); as j) {
        <div class="state" data-testid="index-rebuild-state" [attr.data-state]="j.state">
          @if (running()) {
            <p class="hint" role="status">
              @if (j.id === requested()) {
                <ng-container i18n="@@index-rebuild.started">The indexes are being rebuilt.</ng-container>
              } @else {
                <ng-container i18n="@@index-rebuild.running">A build of the indexes is queued or running.</ng-container>
              }
            </p>
            <quader-job-progress [snapshot]="j" [label]="progressLabel" />
          } @else {
            <p class="hint">
              <ng-container i18n="@@index-rebuild.last">Last build:</ng-container>&ngsp;<span [class.failed]="j.state === 'failed'">{{
                stateText(j.state)
              }}</span
              >@if (j.finishedAt ?? j.enqueuedAt; as at) {<span class="at">,&ngsp;<time [attr.datetime]="at">{{ at | time }}</time></span>}
            </p>
            @if (j.state === 'failed' && j.error?.detail; as detail) {
              <p class="hint detail" translate="no" data-testid="index-rebuild-error">{{ detail }}</p>
            }
          }
        </div>
      }
      @if (actionFailure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </div>
  `,
  styles: `
    .rebuild {
      margin-block-end: var(--quader-space-6);
    }
    .rebuild > .hint {
      max-width: 48rem;
    }
    .buttons {
      display: flex;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-3);
    }
    .state {
      display: grid;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-3);
    }
    .state .hint {
      margin: 0;
    }
    .failed {
      color: var(--quader-status-bad);
    }
    .detail {
      max-width: 48rem;
      overflow-wrap: anywhere;
    }
  `,
})
export class RepositoryIndexRebuild {
  private readonly api = inject(IndexStateApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** The repository's class, which names what its indexes are built from. */
  readonly source = input<RepositoryClass>('local');
  /** The page's read of the newest build (`reindexRead`). */
  readonly reindex = input.required<ReindexRead>();

  protected readonly requesting = signal(false);
  /** The job this page requested; one its request met was started elsewhere or by a change. */
  protected readonly requested = signal<string | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);

  protected readonly running = computed(() => this.reindex().running());
  protected readonly what = computed(() => rebuildText(this.source()));
  protected readonly stateText = jobStateText;
  protected readonly progressLabel = $localize`:@@index-rebuild.progress:Building the indexes`;

  constructor() {
    // The rebuild's confirmation, opened for the assistant as by its button (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'reindexRepository',
      () => (this.running() ? 'A build of the indexes is queued or running.' : void this.request()),
      inject(DestroyRef),
    );
  }

  protected async request(): Promise<void> {
    if (this.requesting() || this.running()) return;
    const answer = await this.confirm.ask({
      agentForm: 'reindexRepository',
      title: $localize`:@@index-state.reindex.title:Rebuild all indexes`,
      lines: [this.what()],
      confirmLabel: $localize`:@@index-state.reindex.confirm:Rebuild`,
    });
    if (!answer) return;
    this.requesting.set(true);
    this.actionFailure.set(null);
    try {
      const job = await this.api.reindex(this.key(), newIdempotencyKey());
      this.requested.set(job.id);
      this.notifier.status($localize`:@@index-state.reindex.done:The rebuild was requested.`);
      await this.reindex().follow(job.id);
    } catch (e) {
      const error = asApiError(e);
      const met = error.code === 'reindex_running' ? (error.problem?.['job'] as JobReference | undefined) : undefined;
      if (met) await this.reindex().follow(met.id);
      else this.actionFailure.set(error);
    } finally {
      this.requesting.set(false);
    }
  }
}
