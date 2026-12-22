import { Component, DestroyRef, WritableSignal, computed, effect, inject, resource, signal, untracked } from '@angular/core';
import { ApiError, isApiError } from '../../api/problem';
import { SystemApi, WorkerLoad, WorkerQueue } from '../../api/system-api';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { AgentMark, lacks } from '../../shared/agent-fill';
import { agentFill, whole } from '../../shared/agent-fill-map';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { NoValue } from '../../shared/ui/no-value';
import { Figure } from '../../shared/ui/figure';
import { TransferFigures } from '../../shared/upstream-downloads/transfer-figures';
import { SystemRefresh } from './system-refresh';
import { LongQueue, busyFigure, queueWords, runningFigure, speedFigure, waitingFigure, works } from './worker-load-model';

/**
 * The section **Workers** of the tab Status (R-UI-038, architecture.md R-ARCH-016, Q-UI-2527 to Q-UI-2529): the long-running work by its
 * kind, with what runs, what waits and how much of it each worker does at once, which an instance administrator chooses up to the
 * maximum of the Helm chart; then each worker with its download speed and its busy places. It is read again by itself every 3 s while a
 * worker works and every 30 s while none does (R-UI-213), and pauses with the page's other automatic reads. A number the person typed
 * and has not saved is kept while the section is read again.
 */
@Component({
  selector: 'quader-worker-load',
  imports: [AgentMark, Busy, DataTable, ErrorNotice, Loading, NoValue, TextField, TransferFigures],
  template: `
    <section class="card" aria-labelledby="card-workers">
      <h2 id="card-workers" i18n="@@system.workers.heading">Workers</h2>
      <p class="lead" i18n="@@system.workers.lead">
        Workers do the work that takes long: each does several pieces of it at once, so that one large download does not hold up the others.
      </p>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="failure.retry()" />
      } @else if (load(); as l) {
        <form data-agent-form="putWorkerSlots" (submit)="save($event)" novalidate>
          @if (saveFailure(); as e) {
            @if (!fieldFailed()) {
              <quader-error-notice [error]="e" />
            }
          }
          <quader-data-table [caption]="workCaption" [columns]="workColumns">
            @for (q of l.queues; track q.queue) {
              <tr [attr.data-queue]="q.queue">
                <th scope="row">
                  {{ words(q.queue).name }}&ngsp;<span class="what">{{ words(q.queue).what }}</span>
                </th>
                <td><quader-transfer-figures [figures]="[running(q)]" /></td>
                <td><quader-transfer-figures [figures]="[waiting(q)]" /></td>
                <td class="choice">
                  @if (q.maximum === 0) {
                    <span i18n="@@system.workers.none-runs">No worker does this work.</span>
                  } @else if (canWrite()) {
                    <quader-text-field
                      [label]="fieldLabel(q.queue)"
                      [labelHidden]="true"
                      width="number"
                      type="number"
                      [name]="'slots-' + q.queue"
                      [value]="fields[q.queue]()"
                      (valueChange)="fields[q.queue].set($event)"
                      [hint]="atMost(q.maximum)"
                      [error]="localError(q)"
                      [refusal]="saveFailure()"
                      [pointer]="'/slots/' + q.queue"
                    />
                    <quader-agent-mark [on]="marks.has('slots.' + q.queue)" />
                  } @else {
                    <span i18n="@@system.workers.chosen">{{ q.slots }} of at most {{ q.maximum }}</span>
                  }
                </td>
              </tr>
            }
          </quader-data-table>
          @if (canWrite()) {
            <p class="note" i18n="@@system.workers.note">
              Workers take a new number over within seconds. A lower one ends nothing: what already runs finishes, and nothing new starts above
              the number. The most a worker can do at once is set in the Helm chart (worker.slots).
            </p>
            <div class="row-actions">
              <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
                <ng-container i18n="@@system.workers.save">Save changes</ng-container>
                <span class="visually-hidden" i18n="@@system.workers.save-for"> (work at once on each worker)</span>
              </button>
            </div>
          }
        </form>
        @if (l.workers.length === 0) {
          <p class="empty" i18n="@@system.workers.empty">No worker is running, so nothing of this is done.</p>
        } @else {
          <quader-data-table [caption]="workersCaption" [columns]="workerColumns">
            @for (w of l.workers; track w.name; let n = $index) {
              <tr>
                <th scope="row">
                  <ng-container i18n="@@system.workers.worker">Worker {{ n + 1 }}</ng-container>&ngsp;<span class="what" translate="no">{{ w.name }}</span>
                </th>
                <td><quader-transfer-figures [figures]="[speed(w)]" /></td>
                @for (q of queues; track q) {
                  <td>
                    @if (busyOf(w, q); as f) {
                      <quader-transfer-figures [figures]="[f]" />
                    } @else {
                      <quader-no-value />
                    }
                  </td>
                }
              </tr>
            }
          </quader-data-table>
        }
      } @else {
        <quader-loading i18n="@@system.workers.loading">Loading the workers.</quader-loading>
      }
    </section>
  `,
  styleUrl: './worker-load.scss',
})
export class WorkerLoadSection {
  private readonly api = inject(SystemApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly refresh = inject(SystemRefresh);

  protected readonly queues: readonly LongQueue[] = ['downloads', 'mirror', 'index', 'contents'];
  protected readonly workCaption = $localize`:@@system.workers.work.caption:Long-running work by kind`;
  protected readonly workersCaption = $localize`:@@system.workers.caption:The workers and what each one does now`;
  protected readonly workColumns: readonly TableColumn[] = [
    { id: 'work', label: $localize`:@@system.workers.col.work:Work`, width: '14rem', prefer: true },
    { id: 'running', label: $localize`:@@system.workers.col.running:Running`, width: '5rem' },
    { id: 'waiting', label: $localize`:@@system.workers.col.waiting:Waiting`, width: '5rem' },
    { id: 'slots', label: $localize`:@@system.workers.col.slots:At once on each worker`, width: '12rem' },
  ];
  protected readonly workerColumns: readonly TableColumn[] = [
    { id: 'worker', label: $localize`:@@system.workers.col.worker:Worker`, width: '14rem', prefer: true },
    { id: 'speed', label: $localize`:@@system.workers.col.speed:Download speed`, width: '8rem' },
    ...this.queues.map((q) => ({ id: q, label: queueWords(q).name, width: '7rem' })),
  ];
  protected readonly words = queueWords;
  protected readonly running = runningFigure;
  protected readonly waiting = waitingFigure;
  protected readonly speed = speedFigure;

  protected readonly read = resource({ loader: () => this.api.workers() });
  protected readonly load = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);
  protected readonly canWrite = computed(() => this.session.has('settings:write'));

  /** The numbers as they stand in the fields, and as the installation last gave them. */
  protected readonly fields: Readonly<Record<LongQueue, WritableSignal<string>>> = {
    downloads: signal(''),
    mirror: signal(''),
    index: signal(''),
    contents: signal(''),
  };
  private readonly known = signal<Readonly<Partial<Record<LongQueue, string>>>>({});
  protected readonly dirty = computed(() => this.queues.some((q) => this.known()[q] !== undefined && this.fields[q]().trim() !== this.known()[q]));
  protected readonly busy = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  /** The save refused a queue's figure: its problem stands at the field (by its pointer, until the figure changes), so no notice beside it. */
  protected readonly fieldFailed = computed(() => [...(this.saveFailure()?.refusedFields.keys() ?? [])].some((p) => p.startsWith('/slots/')));

  protected readonly marks = agentFill(
    'putWorkerSlots',
    {
      'slots.downloads': whole(this.fields.downloads, 1, 64),
      'slots.mirror': whole(this.fields.mirror, 1, 64),
      'slots.index': whole(this.fields.index, 1, 64),
      'slots.contents': whole(this.fields.contents, 1, 64),
    },
    {
      closed: () => {
        if (!this.canWrite()) return lacks('settings:write');
        return this.load() ? null : 'The section has not read the workers yet.';
      },
    },
  );

  private readonly live = live({
    reload: () => refreshResource(this.read, () => this.api.workers()),
    every: () => (works(this.load()) ? LIVE_FAST_MS : LIVE_SLOW_MS),
    when: () => !this.refresh.paused(),
  });

  constructor() {
    this.refresh.register(() => void this.live.now(), inject(DestroyRef));
    effect(() => {
      const l = this.load();
      if (l) untracked(() => this.take(l));
    });
  }

  /** Takes the installation's numbers over into the fields the person has not changed. */
  private take(l: WorkerLoad): void {
    const known = this.known();
    const next: Partial<Record<LongQueue, string>> = {};
    for (const q of l.queues) {
      if (q.maximum === 0) continue;
      const value = String(q.slots);
      const before = known[q.queue];
      if (before === undefined || this.fields[q.queue]().trim() === before) this.fields[q.queue].set(value);
      next[q.queue] = value;
    }
    this.known.set(next);
  }

  protected fieldLabel(q: LongQueue): string {
    const name = queueWords(q).name;
    return $localize`:@@system.workers.field:${name}:work: at once`;
  }

  protected atMost(maximum: number): string {
    return $localize`:@@system.workers.at-most:At most ${maximum}:maximum:`;
  }

  protected busyOf(w: WorkerLoad['workers'][number], q: LongQueue): Figure | null {
    const slots = w.queues.find((s) => s.queue === q);
    return slots ? busyFigure(slots) : null;
  }

  protected localError(q: WorkerQueue): string | null {
    const n = Number(this.fields[q.queue]().trim());
    return Number.isInteger(n) && n >= 1 && n <= q.maximum
      ? null
      : $localize`:@@system.workers.range:Enter a whole number from 1 to ${q.maximum}:maximum:.`;
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const offered = this.load()?.queues.filter((q) => q.maximum > 0) ?? [];
    if (this.busy() || offered.some((q) => this.localError(q) !== null)) return;
    this.busy.set(true);
    try {
      await this.api.setWorkerSlots({ slots: Object.fromEntries(offered.map((q) => [q.queue, Number(this.fields[q.queue]().trim())])) });
      this.saveFailure.set(null);
      this.marks.clear();
      this.known.set(Object.fromEntries(offered.map((q) => [q.queue, this.fields[q.queue]().trim()])));
      this.notifier.status($localize`:@@system.workers.saved:The numbers are saved. The workers take them over within seconds.`);
      await this.live.now();
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
