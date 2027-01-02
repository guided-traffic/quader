import { TimePipe } from '../../shared/time-pipe';
import { Component, LOCALE_ID, computed, inject, input, output } from '@angular/core';
import { Job, JobState, jobCancellable } from '../../api/jobs-api';
import { JobError, jobProgressText, jobTriesText, jobWaitText } from '../../shared/job-progress';
import { TechnicalDetails } from '../../shared/technical-details';
import { SessionStore } from '../../core/session-store';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { NoValue } from '../../shared/ui/no-value';

/**
 * A job's state as a status, the word of its badge (Q-UI-560, Q-UI-564): with a capital, as every status of the app. A sentence
 * that names the state ("Deleting succeeded") takes `jobStateText` of job-progress.ts, in lower case.
 */
export function jobStatusText(state: JobState): string {
  switch (state) {
    case 'queued':
      return $localize`:@@job.status.queued:Queued`;
    case 'running':
      return $localize`:@@job.status.running:Running`;
    case 'cancelling':
      return $localize`:@@job.status.cancelling:Cancelling`;
    case 'succeeded':
      return $localize`:@@job.status.succeeded:Succeeded`;
    case 'failed':
      return $localize`:@@job.status.failed:Failed`;
    case 'cancelled':
      return $localize`:@@job.status.cancelled:Cancelled`;
  }
}

/**
 * Why a job's last attempt failed or why it ended, in the screen's words (R-UI-214); the handler's text is a technical detail. `reason` is
 * what a job waits for that waits for the object store.
 */
export function jobErrorText(code: JobError['code'], reason?: JobError['reason']): string {
  switch (code) {
    case 'job_failed':
      return $localize`:@@job.error.failed:The attempt failed.`;
    case 'job_timeout':
      return $localize`:@@job.error.timeout:The attempt took longer than the job may run.`;
    case 'attempts_exhausted':
      return $localize`:@@job.error.exhausted:Every attempt failed; the job is not tried again.`;
    case 'cancelled':
      return $localize`:@@job.error.cancelled:The job was cancelled.`;
    case 'superseded':
      return $localize`:@@job.error.superseded:A newer job of the same kind took its place.`;
    case 'waiting_for_store':
      return jobWaitText(reason);
  }
}

/**
 * A table of jobs (R-UI-038): kind, state as a badge (its icon and its word, never broken, Q-UI-560), start, progress, replica and
 * result. The kind and the replica are names that stay on one line; the result is read and wraps.
 * "Cancel" is offered only for `queued` and `running` jobs, and only to a holder of
 * `settings:write` or the principal that started the job (R-API-015).
 */
@Component({
  selector: 'quader-job-table',
  imports: [DataTable, TimePipe, NoValue, TechnicalDetails],
  styles: `
    /* A result is read in full: it wraps in its column, at any character where it must. */
    .long {
      overflow-wrap: anywhere;
    }
  `,
  template: `
    <!-- The shared data table: a column budget and stacked rows where the columns do not fit, so the screen never scrolls sideways at 390 px. -->
    <quader-data-table [caption]="caption()" [columns]="columns" leastCard="28rem">
      @for (j of jobs(); track j.id) {
        <tr>
          <th scope="row" translate="no">{{ j.kind }}</th>
          <td>
            @switch (j.state) {
              @case ('succeeded') {
                <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span>{{ stateText(j) }}</span>
              }
              @case ('failed') {
                <span class="bad"><span class="material-icons" aria-hidden="true">error</span>{{ stateText(j) }}</span>
              }
              @case ('cancelled') {
                <span class="badge"><span class="material-icons" aria-hidden="true">cancel</span>{{ stateText(j) }}</span>
              }
              @default {
                <span class="badge"><span class="material-icons" aria-hidden="true">hourglass_empty</span>{{ stateText(j) }}</span>
              }
            }
          </td>
          <td>
            <time [attr.datetime]="j.enqueuedAt">{{ j.enqueuedAt | time }}</time>
          </td>
          <td>
            @if (progressText(j); as p) {
              {{ p }}
            } @else {
              <quader-no-value />
            }
          </td>
          <td translate="no">
            @if (j.replica) {
              {{ j.replica }}
            } @else {
              <quader-no-value />
            }
          </td>
          <td class="long">
            @if (j.error; as err) {
              <span>{{ errorText(err.code, err.reason) }}</span>
              @if (err.code === 'waiting_for_store') {
                <span class="error-detail">{{ triesText(err) }}</span>
              } @else if (err.detail) {
                <span class="error-detail" i18n="@@jobs.attempt">Attempt {{ attemptOf(j) }} of {{ j.maxAttempts }}</span>
              }
              @if (err.detail) {
                <quader-technical-details [text]="err.detail" [code]="err.code" />
              }
            } @else if (summary(j); as text) {
              <span translate="no">{{ text }}</span>
            } @else {
              <!-- A job without a result yet, or one that ended without one: the dash, as every cell without a value (R-UI-146). An
                   empty cell of a running job failed the render check empty-cell whenever a job ran at the picture's moment. -->
              <quader-no-value />
            }
          </td>
          <td class="actions">
            @if (canCancel(j)) {
              <button class="btn btn-tertiary"
                type="button"
                [attr.aria-label]="cancelLabel(j)"
                (click)="cancelRequested.emit(j)"
                i18n="@@jobs.cancel"
              >
                Cancel
              </button>
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
})
export class JobTable {
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  readonly jobs = input.required<readonly Job[]>();
  readonly caption = input.required<string>();
  readonly cancelRequested = output<Job>();

  /**
   * The kind, the state, the time, the progress, the replica and the action never break and are as wide as their content
   * (Q-UI-563); the result is the one column that wraps and takes what they leave. A replica of 7 rem broke "ms2022.local-39645"
   * at its hyphen beside a result column of half the page (2026-11-18).
   */
  protected readonly columns: readonly TableColumn[] = [
    { id: 'kind', label: $localize`:@@jobs.col.kind:Kind` },
    { id: 'state', label: $localize`:@@jobs.col.state:State` },
    { id: 'enqueued', label: $localize`:@@jobs.col.enqueued:Enqueued` },
    { id: 'progress', label: $localize`:@@jobs.col.progress:Progress`, wrap: true },
    { id: 'replica', label: $localize`:@@jobs.col.replica:Replica` },
    { id: 'result', label: $localize`:@@jobs.col.result:Result`, width: '10rem', prefer: true },
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true },
  ];

  private readonly self = computed(() => this.session.whoami()?.principal.id ?? null);

  protected readonly errorText = jobErrorText;

  protected stateText(job: Job): string {
    return jobStatusText(job.state);
  }

  /** The progress as "3/10 items" in the reader's language, or empty for a job that reports none. */
  protected progressText(job: Job): string {
    return job.progress ? jobProgressText(job.progress, this.locale) : '';
  }

  protected canCancel(job: Job): boolean {
    if (!jobCancellable(job.state)) return false;
    return (
      this.session.has('settings:write') ||
      (job.triggeredBy !== null && job.triggeredBy === this.self())
    );
  }

  protected cancelLabel(job: Job): string {
    return $localize`:@@jobs.cancel.label:Cancel job ${job.kind}:kind:`;
  }

  /** The attempt a job's error belongs to: the error's own, else the job's (Q-UI-172). */
  protected attemptOf(job: Job): number {
    return job.error?.attempt ?? job.attempt;
  }

  /** "Tried 6 times since …", in place of the attempt of a job that waits for the object store, whose tries count as none. */
  protected triesText(error: JobError): string {
    return jobTriesText(error, this.locale);
  }

  /** A compact summary of a result, or empty for none; the full object is in the API. A list shows its length, an object its JSON. */
  protected summary(job: Job): string {
    if (!job.result) return '';
    return Object.entries(job.result)
      .map(([k, v]) => `${k}: ${resultValue(v)}`)
      .join(', ');
  }
}

function resultValue(v: unknown): string {
  if (Array.isArray(v)) return String(v.length);
  return v !== null && typeof v === 'object' ? JSON.stringify(v) : String(v);
}
