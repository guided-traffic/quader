import { Component, DestroyRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { AgentForms } from '../../shared/agent-fill';
import { newIdempotencyKey } from '../../api/client';
import { IndexStateApi } from '../../api/index-state-api';
import { Job, JobReference, jobActive } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { RepositoryClass } from '../../api/repositories-api';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress, jobStateText } from '../../shared/job-progress';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';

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
 * the others (a Conda or RubyGems build, R-CONDA-018, R-GEMS-020). It reads the newest job of the format's reindex kind as it opens (for
 * a format with a job-built index the kind of every build, the automatic ones too) and again while it is seen (R-UI-213): every few
 * seconds while the job waits or runs, every half minute after. **Rebuild all indexes** asks first, then requests `POST …/reindex`; a
 * request that meets a rebuild already queued or running follows that one. `built` tells the page that a job it saw waiting or running
 * ended, so the index state shows the new generation at once.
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
          (click)="reindex()"
          data-testid="index-state-reindex"
          i18n="@@index-state.reindex"
        >
          Rebuild all indexes
        </button>
      </div>
      <p class="hint">{{ what() }}</p>

      @if (loadFailure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (!loaded()) {
        <quader-loading i18n="@@index-rebuild.loading">Loading the last build of the indexes.</quader-loading>
      } @else if (latest(); as j) {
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
  private readonly destroyed = inject(DestroyRef);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** The repository's class, which names what its indexes are built from. */
  readonly source = input<RepositoryClass>('local');
  /** The wait between two reads while a build waits or runs. */
  readonly intervalMs = input(LIVE_FAST_MS);
  /** A build this panel saw waiting or running has ended. */
  readonly built = output<Job>();

  /** The newest build as last read; null when none is kept. */
  protected readonly latest = signal<Job | null>(null);
  protected readonly loaded = signal(false);
  protected readonly loadFailure = signal<ApiError | null>(null);
  protected readonly requesting = signal(false);
  /** The job this page requested; one its request met was started elsewhere or by a change. */
  protected readonly requested = signal<string | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);

  protected readonly running = computed(() => {
    const j = this.latest();
    return j !== null && jobActive(j.state);
  });
  protected readonly what = computed(() => rebuildText(this.source()));
  protected readonly stateText = jobStateText;
  protected readonly progressLabel = $localize`:@@index-rebuild.progress:Building the indexes`;

  private generation = 0;
  private readonly refresh = live({
    reload: async () => {
      if (!this.loaded()) return;
      await this.read(this.generation);
    },
    every: () => (this.running() ? this.intervalMs() : LIVE_SLOW_MS),
  });

  constructor() {
    const forms = inject(AgentForms);
    // The rebuild's confirmation, opened for the assistant as by its button (R-AGENT-011).
    forms.registerOpener(
      'reindexRepository',
      () => (this.running() ? 'A build of the indexes is queued or running.' : void this.reindex()),
      this.destroyed,
    );
    this.destroyed.onDestroy(() => this.generation++);
    effect(() => {
      this.key();
      untracked(() => void this.load());
    });
  }

  /** The first read, and the notice's Retry: a failure stays until the answer, so its notice stays in place (R-UI-216). */
  protected async load(): Promise<void> {
    const run = ++this.generation;
    try {
      await this.read(run);
      if (run === this.generation) this.loaded.set(true);
    } catch (e) {
      if (run === this.generation) this.loadFailure.set(asApiError(e));
    }
  }

  /** Reads the newest build; a failure is thrown, so a live read waits longer and keeps what is shown. */
  private async read(run: number): Promise<void> {
    const job = await this.api.latestReindex(this.key());
    if (run !== this.generation) return;
    const before = this.latest();
    this.loadFailure.set(null);
    this.latest.set(job);
    if (before && jobActive(before.state) && job && job.id === before.id && !jobActive(job.state)) this.built.emit(job);
  }

  protected async reindex(): Promise<void> {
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
      await this.refresh.now();
    } catch (e) {
      const error = asApiError(e);
      if (error.code === 'reindex_running' && (error.problem?.['job'] as JobReference | undefined)) await this.refresh.now();
      else this.actionFailure.set(error);
    } finally {
      this.requesting.set(false);
    }
  }
}
