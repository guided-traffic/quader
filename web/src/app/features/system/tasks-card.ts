import { NoValue } from '../../shared/ui/no-value';
import { TimePipe } from '../../shared/time-pipe';
import { Component, computed, inject, resource, signal } from '@angular/core';
import { newIdempotencyKey } from '../../api/client';
import { ApiError } from '../../api/problem';
import { JobsApi, Task } from '../../api/jobs-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress, jobStateText } from '../../shared/job-progress';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { FailureToasts } from '../../shared/failure-dialog';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';

/**
 * The scheduled tasks card (R-UI-038): schedule, next run, last outcome, and "Run now", which only
 * enqueues the run; a `worker` replica executes it. The `Idempotency-Key` is generated at the click
 * and kept until the run was accepted or refused (R-UI-042), so a retry cannot start it twice. A
 * run in progress shows its progress and reloads the list when it ends.
 */
@Component({
  selector: 'quader-tasks-card',
  imports: [Busy, Loading, DataTable, TimePipe, ErrorNotice, JobProgress, NoValue],
  template: `
    <section class="card" aria-labelledby="card-tasks">
      <div class="head">
        <h2 id="card-tasks" i18n="@@tasks.heading">Scheduled tasks</h2>
        <button class="btn btn-tertiary" type="button" (click)="tasks.reload()" i18n="@@tasks.refresh">
          Refresh
        </button>
      </div>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="failure.retry()" />
      } @else if (valueOf(tasks); as list) {
        @if (list.length === 0) {
          <p class="empty" i18n="@@tasks.empty">No maintenance task is registered.</p>
        } @else {
          <quader-data-table [caption]="caption" [columns]="columns">
            @for (t of list; track t.name) {
              <tr>
                <th scope="row" translate="no">{{ t.name }}</th>
                <td translate="no">
                  @if (t.schedule; as v) {
                    {{ v }}
                  } @else {
                    <quader-no-value />
                  }
                </td>
                <td>
                  @if (t.nextRunAt; as at) {
                    <time [attr.datetime]="at">{{ at | time }}</time>
                  } @else if (t.schedule === null) {
                    <span i18n="@@tasks.manual">manual only</span>
                  } @else {
                    <quader-no-value />
                  }
                </td>
                <!-- A run in progress is the state of the task's runs, so it stands under the last one; the action cell holds only the
                     action, which every list places at a row's end and a stacked card's corner (Q-UI-2369). -->
                <td>
                  @if (t.lastRun; as r) {
                    {{ stateText(r.outcome) }}
                    @if (r.finishedAt; as at) {
                      <!-- The space before the time stands outside it: inside, a stacked card's time broke beside room for it. -->
                      &ngsp;<time [attr.datetime]="at">{{ at | time }}</time>
                    }
                  } @else if (!t.running && !active().get(t.name)) {
                    <quader-no-value />
                  }
                  @if (t.running || active().get(t.name)) {
                    <span class="running" i18n="@@tasks.running">A run is in progress.</span>
                  }
                  @if (active().get(t.name); as id) {
                    <quader-job-progress
                      [jobId]="id"
                      [label]="runLabel(t.name)"
                      (finished)="completed(t)"
                    />
                  }
                </td>
                <td class="actions">
                  @if (canRun() && !t.running && !active().get(t.name)) {
                    <!-- The row's one action is its quiet word (R-UI-163); its name says the task. -->
                    <button class="btn btn-tertiary"
                      type="button"
                      [disabled]="busy() === t.name" [quaderBusy]="busy() === t.name"
                      [attr.aria-label]="runLabel(t.name)"
                      (click)="run(t)"
                      i18n="@@tasks.run"
                    >
                      Run now
                    </button>
                  }
                </td>
              </tr>
            }
          </quader-data-table>
        }
        @if (runFailure(); as f) {
          <quader-error-notice [error]="f" />
        }
      } @else {
        <quader-loading i18n="@@system.tasks.loading">Loading the tasks.</quader-loading>
      }
    </section>
  `,
  styles: `
    /* The head stands as far above the list as every card's heading does (Q-UI-2357): with the heading's margin taken off for the
       Refresh button beside it, the list stood against the head. */
    .head {
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin-block-end: var(--quader-space-4);
    }
    .head h2 {
      margin: 0;
    }
    /* The run in progress on a line of its own under the last run's outcome. */
    .running {
      display: block;
    }
  `,
})
export class TasksCard {
  protected readonly caption = $localize`:@@tasks.caption:Maintenance tasks`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@tasks.col.name:Task`, width: '10rem' },
    { id: 'schedule', label: $localize`:@@tasks.col.schedule:Schedule (UTC)`, width: '7rem' },
    { id: 'next', label: $localize`:@@tasks.col.next:Next run`, width: '10rem' },
    { id: 'last', label: $localize`:@@tasks.col.last:Last run`, width: '10rem' },
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true },
  ];
  protected readonly valueOf = valueOf;
  private readonly api = inject(JobsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly failureToasts = inject(FailureToasts);

  protected readonly tasks = resource({ loader: () => this.api.tasks() });
  protected readonly busy = signal<string | null>(null);
  protected readonly runFailure = signal<ApiError | null>(null);
  /** Jobs of runs started from this card, by task name. */
  protected readonly active = signal<ReadonlyMap<string, string>>(new Map());
  private readonly keys = new Map<string, string>();

  protected readonly canRun = computed(() => this.session.has('settings:write'));
  /** The list's failure, kept while it reads again (R-UI-216). */
  protected readonly failure = failureOf(this.tasks);

  /** Reloads the list; the system screen calls this on its refresh. */
  reload(): void {
    this.tasks.reload();
  }

  protected stateText = jobStateText;

  protected runLabel(name: string): string {
    return $localize`:@@tasks.run.label:Run now: task ${name}:name:`;
  }

  protected async run(task: Task): Promise<void> {
    if (this.busy() !== null) return;
    this.busy.set(task.name);
    this.runFailure.set(null);
    const key = this.keys.get(task.name) ?? newIdempotencyKey();
    this.keys.set(task.name, key);
    try {
      const job = await this.api.runTask(task.name, undefined, key);
      this.keys.delete(task.name);
      this.active.update((m) => new Map(m).set(task.name, job.id));
      this.notifier.status(
        $localize`:@@tasks.started:Task ${task.name}:name: queued. A worker replica runs it.`,
      );
    } catch (e) {
      const error = asApiError(e);
      // A refusal (a run in progress, a failed precondition) is final: the next click is a new run.
      if (error.status !== 0 && error.status !== 503) this.keys.delete(task.name);
      this.runFailure.set(error);
      this.failureToasts.alert(error);
    } finally {
      this.busy.set(null);
    }
  }

  protected completed(task: Task): void {
    this.active.update((m) => {
      const next = new Map(m);
      next.delete(task.name);
      return next;
    });
    this.tasks.reload();
  }
}
