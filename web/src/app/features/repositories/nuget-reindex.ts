import { Component, DestroyRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { newIdempotencyKey } from '../../api/client';
import { Job, JobReference, jobActive } from '../../api/jobs-api';
import { NuGetApi, NuGetReindexResult, reindexResultOf } from '../../api/nuget-api';
import { ApiError } from '../../api/problem';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress } from '../../shared/job-progress';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';

/**
 * The reindex of a local NuGet repository (formats/nuget.md R-NUGET-025, Q-NUGET-182, Q-NUGET-183), in its settings for whoever may manage
 * it, in the place of Debian's **Indexes**. It reads the repository's newest reindex (`GET …/reindex`) once as the page opens, also while
 * its section is closed, and reads it again while it is seen (R-UI-213): every few seconds while the job waits or runs, whether the
 * section is open or not, so its heading can say that one runs (`runningChange`, Q-NUGET-184); every half minute while none does and the
 * section is open, and at once when it opens, so a reindex started in another session, through the API or by another administrator
 * shows in place with its progress. A closed section with no reindex reads nothing. **Read all packages again** asks first, then
 * requests `POST …/reindex`; a request that meets a reindex already queued or running follows that one. A job seen running on this page
 * stays shown when it ends, with what it read, rewrote and left as stored.
 */
@Component({
  selector: 'quader-nuget-reindex',
  imports: [Busy, ErrorNotice, JobProgress, Loading],
  template: `
    <section class="reindex" aria-labelledby="nuget-reindex-heading">
      <h2 id="nuget-reindex-heading" class="visually-hidden" i18n="@@nuget.reindex.heading">Package metadata</h2>
      <p class="hint" i18n="@@nuget.reindex.intro">
        Quader keeps what it read of each package when it was pushed: its description, dependencies, package types and search words.
        After an upgrade whose release notes name a fix of the NuGet package reader, read all packages again. Clients are served
        throughout, and the stored files never change.
      </p>
      <div class="buttons">
        <button
          quaderBusy
          class="btn btn-default"
          type="button"
          [disabled]="requesting() || running()"
          (click)="reindex()"
          data-testid="nuget-reindex"
          i18n="@@nuget.reindex.action"
        >
          Read all packages again
        </button>
      </div>

      @if (loadFailure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (!loaded()) {
        <quader-loading i18n="@@nuget.reindex.loading">Loading the state of the reindex.</quader-loading>
      } @else if (shown(); as j) {
        <div class="state" data-testid="nuget-reindex-notice">
          @if (running()) {
            <p class="hint" role="status">
              @if (j.id === requested()) {
                <ng-container i18n="@@nuget.reindex.started">The packages are being read again.</ng-container>
              } @else {
                <ng-container i18n="@@nuget.reindex.running">The packages are already being read again.</ng-container>
              }
            </p>
          }
          <quader-job-progress [snapshot]="j" [label]="progressLabel" />
        </div>
        @if (outcome(); as o) {
          <p class="hint" data-testid="nuget-reindex-outcome">{{ outcomeText(o) }}</p>
        }
      }
      @if (actionFailure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </section>
  `,
  styles: `
    .reindex {
      margin-block-end: var(--quader-space-6);
    }
    .reindex > .hint {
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
    }
    .state .hint {
      margin: 0;
    }
  `,
})
export class NuGetReindexPanel {
  private readonly api = inject(NuGetApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly destroyed = inject(DestroyRef);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** The wait between two reads while a reindex waits or runs. */
  readonly intervalMs = input(LIVE_FAST_MS);
  /** Whether the section that holds the panel is open: closed, it reads again only while a reindex waits or runs. */
  readonly open = input(true);
  /** Whether a reindex waits or runs, for the section's heading (Q-NUGET-184). */
  readonly runningChange = output<boolean>();

  /** The repository's newest reindex as last read; null when none is kept. */
  protected readonly latest = signal<Job | null>(null);
  protected readonly loaded = signal(false);
  protected readonly loadFailure = signal<ApiError | null>(null);
  protected readonly requesting = signal(false);
  /** The job this page requested; one its request met running was started elsewhere. */
  protected readonly requested = signal<string | null>(null);
  /** The job seen waiting or running on this page: it stays shown when it ends, with its outcome. */
  private readonly watched = signal<string | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);

  protected readonly running = computed(() => {
    const j = this.latest();
    return j !== null && jobActive(j.state);
  });
  /** The reindex the panel shows: one that waits or runs, or one that ended after this page saw it waiting or running. */
  protected readonly shown = computed(() => {
    const j = this.latest();
    return j && (jobActive(j.state) || j.id === this.watched()) ? j : null;
  });
  protected readonly outcome = computed<NuGetReindexResult | null>(() => {
    const j = this.shown();
    return j?.state === 'succeeded' ? reindexResultOf(j.result) : null;
  });

  protected readonly progressLabel = $localize`:@@nuget.reindex.progress:Reading the packages again`;

  private generation = 0;
  private readonly refresh = live({
    reload: async () => {
      if (!this.loaded()) return;
      await this.read(this.generation);
    },
    every: () => (this.running() ? this.intervalMs() : this.open() ? LIVE_SLOW_MS : null),
  });

  constructor() {
    this.destroyed.onDestroy(() => this.generation++);
    effect(() => {
      this.key();
      untracked(() => this.load());
    });
    // A section that opens shows the reindex as it is now: one started elsewhere while it was closed was not read.
    let wasOpen: boolean | null = null;
    effect(() => {
      const open = this.open();
      untracked(() => {
        if (open && wasOpen === false && this.loaded()) void this.refresh.now();
        wasOpen = open;
      });
    });
    effect(() => {
      const running = this.running();
      untracked(() => this.runningChange.emit(running));
    });
  }

  protected outcomeText(o: NuGetReindexResult): string {
    return o.refused > 0
      ? $localize`:@@nuget.reindex.outcome-refused:Packages read: ${o.read}:read:, rewritten: ${o.rewritten}:rewritten:, left as stored because the reader refuses them now: ${o.refused}:refused:.`
      : $localize`:@@nuget.reindex.outcome:Packages read: ${o.read}:read:, rewritten: ${o.rewritten}:rewritten:.`;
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

  /** Reads the newest reindex; a failure is thrown, so a live read waits longer and keeps what is shown. */
  private async read(run: number): Promise<void> {
    const job = await this.api.latestReindex(this.key());
    if (run !== this.generation) return;
    this.loadFailure.set(null);
    this.latest.set(job);
    if (job && jobActive(job.state)) this.watched.set(job.id);
  }

  protected async reindex(): Promise<void> {
    if (this.requesting() || this.running()) return;
    const answer = await this.confirm.ask({
      title: $localize`:@@nuget.reindex.confirm-title:Read all packages again`,
      lines: [
        $localize`:@@nuget.reindex.confirm-line:Every stored package of this repository is read again as a push reads it, and what Quader keeps of it is rewritten where it now reads differently. Clients are served throughout; the stored files are not changed.`,
      ],
      confirmLabel: $localize`:@@nuget.reindex.confirm:Read again`,
    });
    if (!answer) return;
    this.requesting.set(true);
    this.actionFailure.set(null);
    try {
      const job = await this.api.reindex(this.key(), newIdempotencyKey());
      this.notifier.status($localize`:@@nuget.reindex.requested:Reading the packages again was requested.`);
      await this.follow(job.id, true);
    } catch (e) {
      const error = asApiError(e);
      const met = error.code === 'reindex_running' ? (error.problem?.['job'] as JobReference | undefined) : undefined;
      if (met) await this.follow(met.id, false);
      else this.actionFailure.set(error);
    } finally {
      this.requesting.set(false);
    }
  }

  /** Follows a job this page requested or met, read at once: the button stays busy until it shows. */
  private async follow(id: string, own: boolean): Promise<void> {
    if (own) this.requested.set(id);
    this.watched.set(id);
    await this.refresh.now();
  }
}
