import { Component, DestroyRef, ElementRef, afterRenderEffect, computed, inject, input, resource, signal, untracked, viewChild } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../../api/client';
import { DownloadLinkSettings } from '../../../api/download-links-api';
import { JobsApi, jobActive } from '../../../api/jobs-api';
import { DEFAULT_STORAGE_PERIOD, STORAGE_PERIODS, StorageApi, StoragePeriod } from '../../../api/storage-api';
import { StorageSettingsApi } from '../../../api/storage-settings-api';
import { DeletionsApi, DeletionsResumed, EncryptionApi } from '../../../api/system-api';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live, refreshResource } from '../../../core/live-refresh';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { Needs } from '../../../shared/access/needs';
import { ErrorNotice } from '../../../shared/error-notice';
import { FailureToasts } from '../../../shared/failure-dialog';
import { asApiError, failureOf, valueOf, readAgainWhileFailed } from '../../../shared/paged-resource';
import { TimePipe } from '../../../shared/time-pipe';
import { formatCount } from '../../../shared/format-count';
import { Busy } from '../../../shared/ui/busy';
import { Figure, FigureText } from '../../../shared/ui/figure';
import { Loading } from '../../../shared/ui/loading';
import { PageHeader } from '../../../shared/ui/page-header';
import { Tooltip } from '../../../shared/ui/tooltip';
import { AvailabilitySection } from './availability-section';
import { CapacitySection } from './capacity-section';
import { TrashSection } from './trash-section';
import { OfflineSection } from './offline-section';
import { DAMAGED_SHOWN, DamagedBlobs } from './damaged-blobs';
import { ConnectionsSection } from './connections-section';
import { DeletionsSection } from './deletions-section';
import { DownloadLinksSection } from './download-links-section';
import { EncryptionSection } from './encryption-section';
import { IntegritySection } from './integrity-section';
import { ProblemsSection } from './problems-section';
import { UntaggedImagesSection } from './untagged-images-section';
import { periodLong, periodWord } from './storage-history';
import { levelsOf, shownConnections } from './storage-model';
import { StorageSummary } from './storage-summary';
import { docHref } from '../../../core/help-topics';
import { AgentForms, FillOutcome } from '../../../shared/agent-fill';
import { joinOutcomes } from '../../../shared/agent-fill-map';

/** The tasks a holder of `settings:write` runs from the page (B.11): the count of the figures, the reconciliation and the scrub. */
export type StorageTask = 'storage-summary' | 'storage-reconcile' | 'scrub';

/** A run started from the page, while it runs: the page reads every `LIVE_FAST_MS` until it ends (Q-UI-1583). */
interface Run {
  readonly task: StorageTask;
  /** The connection a scrub was started for; null for the other tasks. */
  readonly connection: string | null;
  readonly job: string | null;
}

/** The period of the address's `period`; the default for none or one the page does not know (Q-UI-1602). */
export function periodOf(value: string | undefined): StoragePeriod {
  return STORAGE_PERIODS.find((p) => p === value) ?? DEFAULT_STORAGE_PERIOD;
}

/**
 * **Admin area › Settings › Storage** (api-and-ui.md R-UI-262, ADR-316): one page for the stored content, in the order of the owner's
 * questions. The header with the period (24 h, 7 d, 30 d, 90 d, 1 year, kept in the address, Q-UI-1602), the time the figures were
 * counted and **Count now**; the summary's six tiles (R-UI-266 shows the same on the dashboard); **Connections** and **Availability**
 * (R-UI-263); **Encryption** (R-UI-264); **Integrity** and **Problems** (R-UI-265); and **Download links** (R-UI-200), the one setting the
 * page changes. Every state is the server's (Q-STOR-505); the page reads the overview, the connections' list, the history of the period,
 * the blobs no connection holds whole, the root key's ring and the lists of the period again every 30 s while it is seen and every 3 s
 * while a run it started runs (R-UI-213, Q-UI-1583). It takes the content panel's width (Q-UI-1580), and no list scrolls by itself
 * (R-UI-215). An explanation is on demand: a column's or a section's help, never a paragraph above a section.
 */
@Component({
  selector: 'quader-storage-page',
  imports: [
    FigureText,
    RouterLink,
    AvailabilitySection,
    CapacitySection,
    TrashSection,
    OfflineSection,
    UntaggedImagesSection,
    Busy,
    ConnectionsSection,
    DamagedBlobs,
    DeletionsSection,
    DownloadLinksSection,
    EncryptionSection,
    ErrorNotice,
    IntegritySection,
    Loading,
    Needs,
    PageHeader,
    ProblemsSection,
    StorageSummary,
    TimePipe,
    Tooltip,
  ],
  templateUrl: './storage-page.html',
  styleUrl: './storage-page.scss',
})
export class StoragePage {
  /** The documentation's address of a page and a heading, typed (R-UI-050); a link opens it in a tab of its own. */
  protected readonly docHref = docHref;
  private readonly api = inject(StorageApi);
  private readonly encryptionApi = inject(EncryptionApi);
  private readonly settingsApi = inject(StorageSettingsApi);
  private readonly deletionsApi = inject(DeletionsApi);
  private readonly jobs = inject(JobsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly failureToasts = inject(FailureToasts);
  private readonly router = inject(Router);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  /** The address's `period` (withComponentInputBinding). */
  readonly period = input<string | undefined>(undefined);
  protected readonly activePeriod = computed(() => periodOf(this.period()));
  protected readonly periods = STORAGE_PERIODS;
  protected readonly periodWord = periodWord;

  protected readonly overviewResource = resource({ params: () => this.activePeriod(), loader: ({ params }) => this.api.overview(params) });
  protected readonly connectionsResource = resource({ loader: () => this.api.connections() });
  /** The capacity guard (storage.md R-STOR-029): the tile Stored, the section Capacity and the connections' levels read it. */
  protected readonly capacityResource = resource({ loader: () => this.settingsApi.get() });
  protected readonly capacity = computed(() => valueOf(this.capacityResource)?.settings ?? null);
  protected readonly capacityEtag = computed(() => valueOf(this.capacityResource)?.etag ?? '');
  protected readonly capacityFailure = failureOf(this.capacityResource);
  protected readonly levels = computed(() => levelsOf(this.capacity()?.capacity));
  protected readonly historyResource = resource({ params: () => this.activePeriod(), loader: ({ params }) => this.api.history(params) });
  protected readonly ringResource = resource({ loader: () => this.encryptionApi.status() });
  protected readonly damagedResource = resource({ loader: () => this.api.damagedBlobs(DAMAGED_SHOWN) });
  /** The deletion pause (Q-BAK-130): its notice stands above the figures while it is set. */
  protected readonly pauseResource = resource({ loader: () => this.deletionsApi.pause() });

  protected readonly overview = computed(() => valueOf(this.overviewResource) ?? null);
  protected readonly connections = computed(() => valueOf(this.connectionsResource) ?? null);
  protected readonly history = computed(() => valueOf(this.historyResource) ?? null);
  protected readonly ring = computed(() => valueOf(this.ringResource) ?? null);
  protected readonly damaged = computed(() => valueOf(this.damagedResource) ?? null);
  protected readonly pause = computed(() => valueOf(this.pauseResource) ?? null);
  protected readonly pauseFailure = failureOf(this.pauseResource);
  /** An instance administrator alone ends the pause (Q-BAK-130). */
  protected readonly canResume = computed(() => this.session.isInstanceAdmin());
  /** The download links' settings as their section read them, for the marks Links and Bastion of the connections. */
  protected readonly links = signal<DownloadLinkSettings | null>(null);
  protected readonly shownCount = computed((): Figure => {
    const n = shownConnections(this.connections() ?? []).length;
    return {
      text: formatCount(n),
      tip: n === 1 ? $localize`:@@storage.connections.count-one:1\u00a0connection of the object store` : $localize`:@@storage.connections.count:${formatCount(n)}:count:\u00a0connections of the object store`,
    };
  });

  /** The overview's failure is the page's (R-UI-216); its notice's Retry reads it again. */
  protected readonly failure = failureOf(this.overviewResource);
  protected readonly connectionsFailure = failureOf(this.connectionsResource);
  protected readonly historyFailure = failureOf(this.historyResource);
  protected readonly damagedFailure = failureOf(this.damagedResource);

  private readonly integrity = viewChild(IntegritySection);
  private readonly problems = viewChild(ProblemsSection);
  private readonly capacitySection = viewChild(CapacitySection);
  private readonly trashSection = viewChild(TrashSection);

  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly now = signal(Date.now());
  /** The runs started here that have not ended. */
  protected readonly runs = signal<readonly Run[]>([]);
  protected readonly starting = signal<string | null>(null);
  /** The connections whose scrub, started here, runs. */
  protected readonly scrubbing = computed<ReadonlySet<string>>(() => {
    const out = new Set<string>();
    for (const r of this.runs()) if (r.task === 'scrub' && r.connection) out.add(r.connection);
    const s = this.starting();
    if (s?.startsWith('scrub:')) out.add(s.slice('scrub:'.length));
    return out;
  });
  private readonly keys = new Map<string, string>();

  protected readonly periodLabel = $localize`:@@storage.period:Period`;
  protected readonly connectionsHelp = $localize`:@@storage.connections.help:Set in config.storage.connections and only shown here. The manual says how to add or remove one.`;
  protected readonly availabilityHelp = $localize`:@@storage.availability.help:Every connection without drain holds every blob. A blob whose only copy is lost is unavailable until a copy returns.`;
  protected readonly encryptionHelp = $localize`:@@storage.encryption.help:Quader's own encryption is set per connection (encrypted). The object store's server-side encryption is the store's.`;
  protected readonly integrityHelp = $localize`:@@storage.integrity.help:Repaired by itself from another copy. A blob without a whole copy is not served.`;
  protected readonly problemsHelp = $localize`:@@storage.problems.help:A cell is red when clients were refused, amber when Quader absorbed it. Reads and writes that went to another copy are counted in Availability.`;

  constructor() {
    // A read beside the page's own that failed reads again by itself (R-UI-216).
    readAgainWhileFailed(
      this.connectionsResource,
      this.historyResource,
      this.ringResource,
      this.damagedResource,
      this.capacityResource,
      this.pauseResource,
    );
    // Read again while the page is seen, fast while a run started here runs (R-UI-213, Q-UI-1583).
    live({ reload: () => this.refresh(), every: () => (this.runs().length > 0 ? LIVE_FAST_MS : LIVE_SLOW_MS) });
    // A tile of the dashboard leads here with its section as the fragment: the page shows it once the section stands.
    const fragment = inject(ActivatedRoute).snapshot.fragment;
    let moved = false;
    afterRenderEffect(() => {
      if (moved || !fragment || !this.connections()) return;
      const target = untracked(() => this.host.nativeElement.querySelector<HTMLElement>(`#${CSS.escape(fragment)}`));
      if (!target) return;
      moved = true;
      this.goTo(fragment);
    });
    inject(DestroyRef).onDestroy(() => this.keys.clear());
    // One document, two sections with a save each (R-AGENT-011): the capacity's levels go to the capacity section, the trash can's to
    // the trash section, and the user saves each section that took something.
    inject(AgentForms).register(
      {
        form: 'putStorageSettings',
        values: () => ({ capacity: this.capacitySection()?.agentValues() ?? null, trash: this.trashSection()?.agentValues() ?? null }),
        fill: (values) => this.agentFill(values),
      },
      inject(DestroyRef),
    );
  }

  /** Hands each section its members; each saves with its own button. */
  private agentFill(values: Readonly<Record<string, unknown>>): FillOutcome {
    const outcomes: FillOutcome[] = [];
    for (const [member, value] of Object.entries(values)) {
      const section = member === 'capacity' ? this.capacitySection() : member === 'trash' ? this.trashSection() : undefined;
      if (section) outcomes.push(section.agentFill({ [member]: value }));
      else {
        const reason = member === 'capacity' || member === 'trash' ? 'The page has not shown the section yet.' : `The form has no field for ${member}.`;
        outcomes.push({ set: [], refused: [{ member, reason }] });
      }
    }
    return joinOutcomes(...outcomes, { set: [], refused: [], note: 'The capacity and the trash can each save with their own button: the user saves each section that took a value.' });
  }

  /** The period's button's name for assistive technology and its tooltip: "the last 30 days". */
  protected periodTitle(p: StoragePeriod): string {
    return periodLong(p);
  }

  /** Another period: the address changes, and every read of the period asks anew with its spinner (Q-UI-1602, R-UI-217). */
  protected setPeriod(p: StoragePeriod): void {
    void this.router.navigate([], { queryParams: { period: p === DEFAULT_STORAGE_PERIOD ? null : p }, queryParamsHandling: 'merge', preserveFragment: false });
  }

  /** Reads the overview, the connections, the history, the ring and the lists again in place, and the jobs of the runs started here. */
  protected async refresh(): Promise<void> {
    this.now.set(Date.now());
    const period = untracked(() => this.activePeriod());
    await Promise.all([
      refreshResource(this.overviewResource, () => this.api.overview(period)),
      refreshResource(this.connectionsResource, () => this.api.connections()),
      refreshResource(this.capacityResource, () => this.settingsApi.get()),
      refreshResource(this.historyResource, () => this.api.history(period)),
      refreshResource(this.ringResource, () => this.encryptionApi.status()),
      refreshResource(this.damagedResource, () => this.api.damagedBlobs(DAMAGED_SHOWN)),
      refreshResource(this.pauseResource, () => this.deletionsApi.pause()),
      untracked(() => this.integrity())?.refresh(),
      untracked(() => this.problems())?.refresh(),
      this.followRuns(),
    ]);
  }

  /** An act of a section changed the history (a recheck, an acknowledgement): the figures of the period are read again. */
  protected async changed(): Promise<void> {
    const period = untracked(() => this.activePeriod());
    await Promise.all([
      refreshResource(this.overviewResource, () => this.api.overview(period)),
      refreshResource(this.historyResource, () => this.api.history(period)),
      untracked(() => this.problems())?.refresh(),
    ]);
  }

  /** The page notice's Retry: every read that failed. */
  protected retry(): void {
    this.overviewResource.reload();
    if (this.connectionsResource.error()) this.connectionsResource.reload();
    if (this.historyResource.error()) this.historyResource.reload();
    if (this.ringResource.error()) this.ringResource.reload();
    if (this.damagedResource.error()) this.damagedResource.reload();
    if (this.pauseResource.error()) this.pauseResource.reload();
  }

  /** **Resume deletions** ended the pause (or found none): the pause is read again and the page says what happened. */
  protected async resumed(r: DeletionsResumed): Promise<void> {
    this.notifier.status(
      r.resumed
        ? $localize`:@@storage.pause.resumed:Deletions resumed. The next runs delete again.`
        : $localize`:@@storage.pause.not-paused:Deletions were not paused any more.`,
    );
    await refreshResource(this.pauseResource, () => this.deletionsApi.pause());
  }

  protected running(task: StorageTask): boolean {
    return this.starting() === task || this.runs().some((r) => r.task === task);
  }

  /** Moves to a section of the page and puts the focus on its heading (Q-UI-1581). */
  protected goTo(section: string): void {
    const target = this.host.nativeElement.querySelector<HTMLElement>(`#${CSS.escape(section)}`);
    if (!target) return;
    target.scrollIntoView({ block: 'start' });
    target.querySelector<HTMLElement>('h2')?.focus({ preventScroll: true });
  }

  /**
   * **Count now**, **Run the reconciliation now** and **Scrub now** (B.11): the existing tasks, audited as `system.task_triggered`; a
   * scrub reads the copies of the one connection it names.
   */
  protected async run(task: StorageTask, connection: string | null = null): Promise<void> {
    const id = connection ? `${task}:${connection}` : task;
    if (this.starting() === id || this.runs().some((r) => r.task === task && r.connection === connection)) return;
    this.starting.set(id);
    const key = this.keys.get(id) ?? newIdempotencyKey();
    this.keys.set(id, key);
    try {
      const job = await this.jobs.runTask(task, connection ? { connection } : undefined, key);
      this.keys.delete(id);
      this.runs.update((r) => [...r, { task, connection, job: job.id }]);
    } catch (e) {
      const error = asApiError(e);
      if (error.status !== 0 && error.status !== 503) this.keys.delete(id);
      this.failureToasts.alert(error);
    } finally {
      this.starting.set(null);
    }
  }

  /** Drops the runs whose job ended, and says so: the figures read with them are the run's. */
  private async followRuns(): Promise<void> {
    const runs = untracked(() => this.runs());
    if (runs.length === 0) return;
    const ended: Run[] = [];
    await Promise.all(
      runs.map(async (r) => {
        if (!r.job) return;
        try {
          const job = await this.jobs.job(r.job);
          if (!jobActive(job.state)) ended.push(r);
        } catch {
          ended.push(r);
        }
      }),
    );
    if (ended.length === 0) return;
    this.runs.update((list) => list.filter((r) => !ended.includes(r)));
    if (ended.some((r) => r.task === 'storage-summary')) {
      this.notifier.status($localize`:@@storage.counted:The figures are counted again.`);
      await refreshResource(this.overviewResource, () => this.api.overview(untracked(() => this.activePeriod())));
      await refreshResource(this.connectionsResource, () => this.api.connections());
    }
    for (const r of ended) {
      if (r.task === 'scrub' && r.connection) {
        this.notifier.status($localize`:@@storage.scrubbed:The scrub of ${r.connection}:id: ended.`);
      }
    }
  }
}
