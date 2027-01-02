import {
  Component,
  DestroyRef,
  LOCALE_ID,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { Job, JobProgressUnit, JobState, JobsApi, jobActive } from '../api/jobs-api';
import { ApiError } from '../api/problem';
import { PageVisibility } from '../core/page-visibility';
import { ErrorNotice } from './error-notice';
import { formatCount } from './format-count';
import { asApiError } from './paged-resource';
import { formatTime } from './time-format';
import { Figure, FigureText } from './ui/figure';

/** Poll interval of a running job (R-API-015 suggests it through `Retry-After`; the client uses a fixed one). */
export const JOB_POLL_INTERVAL_MS = 2_000;

/** The progress is announced to assistive technology at most this often (R-UI-042). */
export const JOB_ANNOUNCE_INTERVAL_MS = 10_000;

/** The translated name of a job state. */
export function jobStateText(state: JobState): string {
  switch (state) {
    case 'queued':
      return $localize`:@@job.state.queued:queued`;
    case 'running':
      return $localize`:@@job.state.running:running`;
    case 'cancelling':
      return $localize`:@@job.state.cancelling:cancelling`;
    case 'succeeded':
      return $localize`:@@job.state.succeeded:succeeded`;
    case 'failed':
      return $localize`:@@job.state.failed:failed`;
    case 'cancelled':
      return $localize`:@@job.state.cancelled:cancelled`;
  }
}

/**
 * The words of what a job counts (R-API-015, Q-UI-1885), for one and for more, by the code the server sends. The record holds every
 * value of the schema's `JobProgressUnit`, so a unit the server adds fails the type check until its words are here, and the German
 * build until they are translated.
 */
const UNIT_WORDS: Readonly<Record<JobProgressUnit, readonly [one: () => string, more: () => string]>> = {
  items: [() => $localize`:@@job.unit.item:item`, () => $localize`:@@job.unit.items:items`],
  versions: [() => $localize`:@@job.unit.version:version`, () => $localize`:@@job.unit.versions:versions`],
  packages: [() => $localize`:@@job.unit.package:package`, () => $localize`:@@job.unit.packages:packages`],
  manifests: [() => $localize`:@@job.unit.manifest:manifest`, () => $localize`:@@job.unit.manifests:manifests`],
  records: [() => $localize`:@@job.unit.record:record`, () => $localize`:@@job.unit.records:records`],
  steps: [() => $localize`:@@job.unit.step:step`, () => $localize`:@@job.unit.steps:steps`],
};

/** The unit's word for `count` of it: the singular for one, else the plural. */
export function jobUnitText(unit: JobProgressUnit, count: number): string {
  const [one, more] = UNIT_WORDS[unit];
  return count === 1 ? one() : more();
}

/**
 * A job's progress as "1,240/3,000 items" in the reader's `locale`, or "5 items" while the total is not known: the count and its unit
 * stay together, and the unit is in the plural unless the last number is one. A progress without a unit is its numbers alone.
 */
export function jobProgressText(p: NonNullable<Job['progress']>, locale: string): string {
  const counted = p.total === null ? formatCount(p.done, locale) : `${formatCount(p.done, locale)}/${formatCount(p.total, locale)}`;
  return p.unit ? `${counted}\u00a0${jobUnitText(p.unit, p.total ?? p.done)}` : counted;
}

/** Why a job's last attempt failed, as the job's row says it. */
export type JobError = NonNullable<Job['error']>;

/** What a job waits for that waits for the object store (R-ARCH-016): the same words in the list of jobs and beside an index's rebuild. */
export function jobWaitText(reason: JobError['reason']): string {
  return reason === 'store_full'
    ? $localize`:@@job.waits.full:Waiting for the object store: it is full.`
    : $localize`:@@job.waits.unavailable:Waiting for the object store: it does not answer.`;
}

/** How often such a job was tried and since when, in place of the attempt, which none of these tries counts as. */
export function jobTriesText(error: JobError, locale: string): string {
  const since = formatTime(error.since);
  const tries = error.tries ?? 1;
  return tries === 1
    ? $localize`:@@job.waits.tried-once:Tried once since ${since}:time:`
    : $localize`:@@job.waits.tried:Tried ${formatCount(tries, locale)}:count:\u00a0times since ${since}:time:`;
}

/** The error of a job that waits for the object store in the queue, null for every other job. */
export function jobWaiting(job: Job | null): JobError | null {
  return job?.state === 'queued' && job.error?.code === 'waiting_for_store' ? job.error : null;
}

/**
 * Polls a job until it ends and shows its state and progress (R-UI-042, R-API-015). The visible
 * progress is live; the text for assistive technology changes at most every 10 seconds and on the
 * final state. `finished` emits the last job once, so the screen can reload what the job changed.
 * The poll waits while the window is hidden and reads at once when it is seen again (R-UI-213).
 * Given `snapshot` instead of `jobId`, it shows the job its screen reads by itself and polls
 * nothing: a job the caller may follow through another read than `GET /api/v1/system/jobs/{id}`,
 * which answers only its starter and a reader of the settings (the NuGet reindex, Q-NUGET-183).
 */
@Component({
  selector: 'quader-job-progress',
  imports: [ErrorNotice, FigureText],
  template: `
    <div class="job">
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="resume()" />
      } @else {
        @if (job(); as j) {
          @if (bar(); as b) {
            <progress [attr.aria-label]="label()" [value]="b.done" [max]="b.total"></progress>
          } @else if (active()) {
            <progress [attr.aria-label]="label()"></progress>
          }
          <span class="state" [attr.data-state]="j.state">{{ stateText() }}</span>
          @if (counts(); as c) {
            <quader-figure class="counts" [figure]="c" />
          }
        }
        <span class="visually-hidden" role="status">{{ announcement() }}</span>
      }
    </div>
  `,
  styles: `
    .job {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3);
    }
    progress {
      inline-size: 12rem;
    }
    .visually-hidden {
      position: absolute;
      inline-size: 1px;
      block-size: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  `,
})
export class JobProgress {
  private readonly api = inject(JobsApi);
  private readonly destroyed = inject(DestroyRef);
  private readonly visibility = inject(PageVisibility);
  private readonly locale = inject(LOCALE_ID);

  /** The ID of the job to follow (from `Location` or the job reference). */
  readonly jobId = input<string | null>(null);
  /** The job as its screen last read it; shown as it is, with no poll of its own. */
  readonly snapshot = input<Job | null>(null);
  /** What the job does, for the accessible name of the bar. */
  readonly label = input<string>($localize`:@@job.progress.label:Job progress`);
  readonly intervalMs = input(JOB_POLL_INTERVAL_MS);
  readonly finished = output<Job>();

  protected readonly job = signal<Job | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly announcement = signal('');
  protected readonly active = computed(() => {
    const j = this.job();
    return j === null || jobActive(j.state);
  });
  protected readonly bar = computed(() => {
    const p = this.job()?.progress;
    return p && p.total ? { done: p.done, total: p.total } : null;
  });
  /** What the job has done, with the sentence that says so (R-UI-300). */
  protected readonly counts = computed((): Figure | null => {
    const p = this.job()?.progress;
    if (!p) return null;
    const text = jobProgressText(p, this.locale);
    const done = formatCount(p.done, this.locale);
    if (p.total === null) return { text, tip: $localize`:@@job.progress.tip:Done so far: ${text}:done:` };
    const total = formatCount(p.total, this.locale);
    const all = p.unit ? `${total}\u00a0${jobUnitText(p.unit, p.total)}` : total;
    return { text, tip: $localize`:@@job.progress.tip-of:Done so far: ${done}:done: of ${all}:all:` };
  });
  protected readonly stateText = computed(() => {
    const j = this.job();
    return j ? jobStateText(j.state) : '';
  });

  private lastAnnounced = 0;
  private run = 0;
  /** The job whose end was emitted. */
  private emitted: string | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** The run whose next poll came due while the window was hidden; it polls when the window is seen again. */
  private waiting: number | null = null;

  constructor() {
    this.destroyed.onDestroy(() => this.stop());
    effect(() => {
      const id = this.jobId();
      const snapshot = this.snapshot();
      untracked(() => {
        if (snapshot) {
          this.stop();
          this.show(snapshot);
        } else if (id !== null) {
          this.resume();
        }
      });
    });
    effect(() => {
      const visible = this.visibility.visible();
      untracked(() => {
        const run = this.waiting;
        if (!visible || run === null) return;
        this.waiting = null;
        if (run === this.run) void this.poll(run);
      });
    });
  }

  /** The notice's Retry: the failure stays until the job's read answers, so the notice stays in place (R-UI-216). */
  protected resume(): void {
    this.stop();
    const run = ++this.run;
    void this.poll(run);
  }

  /** Shows a job; an ended one is emitted once. */
  private show(job: Job): void {
    this.failure.set(null);
    this.job.set(job);
    this.announce(job);
    if (!jobActive(job.state) && this.emitted !== job.id) {
      this.emitted = job.id;
      this.finished.emit(job);
    }
  }

  private stop(): void {
    this.run++;
    this.waiting = null;
    clearTimeout(this.timer);
  }

  /** The poll's next read: now while the window is seen, else when it is seen again. */
  private next(run: number): void {
    if (run !== this.run) return;
    if (this.visibility.visible()) void this.poll(run);
    else this.waiting = run;
  }

  private async poll(run: number): Promise<void> {
    try {
      const id = this.jobId();
      if (id === null) return;
      const job = await this.api.job(id);
      if (run !== this.run) return;
      this.show(job);
      if (jobActive(job.state)) this.timer = setTimeout(() => this.next(run), this.intervalMs());
    } catch (e) {
      if (run === this.run) this.failure.set(asApiError(e));
    }
  }

  private announce(job: Job): void {
    const now = Date.now();
    if (jobActive(job.state) && now - this.lastAnnounced < JOB_ANNOUNCE_INTERVAL_MS) return;
    this.lastAnnounced = now;
    const progress = job.progress;
    const state = jobStateText(job.state);
    this.announcement.set(
      progress?.total
        ? $localize`:@@job.announce.progress:${this.label()}:label: ${state}:state:, ${formatCount(progress.done, this.locale)}:done: of ${formatCount(progress.total, this.locale)}:total:`
        : $localize`:@@job.announce.state:${this.label()}:label: ${state}:state:`,
    );
  }
}
