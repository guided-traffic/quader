import { Component, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { MalwareMark, malwareColumn, malwareShown } from '../../../shared/malware/malware-mark';
import { MalwareSignaturesStore } from '../../../core/malware-signatures';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { map } from 'rxjs';
import { newIdempotencyKey } from '../../../api/client';
import { DEFAULT_PAGE_LIMIT, MAX_PAGE_LIMIT } from '../../../api/pagination';
import { ApiError } from '../../../api/problem';
import {
  DOWNLOAD_FAILURE_CLASSES,
  RemoteDownload,
  RemoteDownloadBulk,
  RemoteDownloadLimit,
  RemoteDownloadRequest,
  RemoteDownloadCounts,
  RemoteDownloadFailureClass,
  RemoteDownloadFilters,
  RemoteDownloadProgress,
  RemoteDownloadState,
  RemoteDownloadsApi,
  downloadActive,
  downloadRetryable,
} from '../../../api/remote-downloads-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../../core/live-refresh';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { ErrorNotice } from '../../../shared/error-notice';
import { asApiError, failureOf, valueOf } from '../../../shared/paged-resource';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { TechnicalDetails } from '../../../shared/technical-details';
import { NoValue } from '../../../shared/ui/no-value';
import { TimeAgo } from '../../../shared/ui/time-ago';
import { VersionText } from '../../../shared/break-parts';
import { UPSTREAM_PROJECT, isUpstreamProject } from '../../../core/upstream-project';
import {
  AccountOfferReader,
  accountOfferText,
  limitBulkText,
  limitRowText,
  limitSentence,
} from '../../../shared/upstream-downloads/limit-words';
import { formatSize } from '../../packages/format-size';
import {
  downloadStateText,
  downloadSubject,
  failureClassText,
  failureSentence,
  queueOriginText,
  rowAttemptText,
  bulkStatus,
  packageRenamed,
  rowStatus,
  versionRangeText,
} from './download-words';
import { barText, runningFigures } from '../../../shared/upstream-downloads/download-words';
import { TransferFigures } from '../../../shared/upstream-downloads/transfer-figures';
import { ProgressBar } from '../../../shared/ui/progress-bar';
import { Tooltip } from '../../../shared/ui/tooltip';
import { FailureToasts } from '../../../shared/failure-dialog';
import { DOWNLOADS_REFRESH_MS } from './downloads-refresh';
import { DownloadSyncs } from './download-syncs';
import { DownloadLimitNotice } from './download-limit-notice';
import { DownloadFailure } from './download-failure';
import { Loading } from '../../../shared/ui/loading';
import { Busy } from '../../../shared/ui/busy';
import { ValueTextView } from '../../../shared/value-list';
import { formatCount } from '../../../shared/format-count';
import { Count, CountPill, Figure } from '../../../shared/ui/figure';

export { DOWNLOADS_REFRESH_MS };

/** The bulks the tab shows at first and adds per **Show more** (Q-CUR-168). */
export const BULKS_PAGE = 5;

/** The states the tab offers as filters, with the counts of the list's answer (R-CUR-018). Cancelled rows are under All. */
const FILTER_STATES = ['waiting', 'running', 'failed', 'done'] as const;
type FilterState = (typeof FILTER_STATES)[number];

/**
 * The tab **Downloads** of a remote repository (remote-curation.md R-CUR-018, `…/repositories/{key}/downloads`): the repository's
 * download queue (R-CUR-011, R-CUR-012), with the downloads it keeps in sync above its bulks (R-CUR-027, `DownloadSyncs`). The counts by state are the filter, with **Failure** by class; the filters and a bulk live
 * in the address (`state`, `failure`, `bulk`, `name`). A row names its subject, its origin, its status (the state's badge, its present in
 * one sentence and the attempt, Q-UI-2521) and its progress (a running row's bar with its bytes, speed and time, each saying what it is,
 * Q-UI-2522, Q-UI-2523), and opens in place to its whole failure: the step, the code, the address without its query, the upstream's
 * status, the excerpt of its answer and Quader's sentence. A row offers **Retry** or **Cancel** to whoever may (R-CUR-005); a
 * holder of `manage` retries every failed row that matches. Above the rows, the repository's bulk downloads, newest first, each with
 * its state, its counters and, where its expansion failed, the cause in words, so that a bulk that failed before it queued a row is
 * seen (Q-CUR-168); a failed bulk of a person can be started again. An upstream's rate limit that holds the queue is said in one
 * sentence above the list, on its waiting rows and on a bulk's line (R-CUR-011, Q-UI-1100). The list reads itself again in place every
 * five seconds while a row waits or runs or a bulk expands, every 30 s otherwise, only while the window is seen and until **Pause
 * automatic refresh** (the form of the page System status, Q-UI-651; `live()` of R-UI-213, Q-UI-1102).
 *
 * A failure says in the status, in one sentence, what went wrong, whose it was and what helps, and the attempt under it what follows,
 * "Not retried" with why (R-UI-299, Q-UI-2461); a running row says that it runs, never an earlier attempt's failure. An opened failed row reads the row whole (`GET downloads/{id}`, R-CUR-036) and shows its
 * stages, its attempts and its facts with the trace ID and **Copy report** (`DownloadFailure`), and reads them again with the list.
 */
@Component({
  selector: 'quader-remote-downloads',
  imports: [
    Busy,
    CountPill,
    Loading,
    DataTable,
    DownloadFailure,
    DownloadLimitNotice,
    DownloadSyncs,
    ErrorNotice,
    MalwareMark,
    NoValue,
    ProgressBar,
    RouterLink,
    TechnicalDetails,
    TimeAgo,
    Tooltip,
    TransferFigures,
    ValueTextView,
    VersionText,
  ],
  templateUrl: './remote-downloads.html',
  styleUrls: ['./download-lists.scss', './remote-downloads.scss'],
})
export class RemoteDownloads {
  private readonly api = inject(RemoteDownloadsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly failureToasts = inject(FailureToasts);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  /** The qualified name `<project>/<key>` of the remote repository. */
  readonly repository = input.required<string>();
  /**
   * The action a client's fill needs in this repository (`remote.cacheFillAction`, R-AUTHZ-008): the full document has it; a reader's
   * view does not, and then the default, `read`, is asked.
   */
  readonly fillAction = input<'read' | 'deploy'>('read');
  /** The repository holds images: a mark counts an image's parts, not files (R-UI-255). */
  readonly image = input(false);
  /**
   * The name of the upstream preset the remote's address is (Docker Hub), for a bulk's failure in words; null names the upstream
   * plainly. Only the full document has the address.
   */
  readonly upstreamName = input<string | null>(null);
  /**
   * The repository's format has no package names (`packageNames` of its descriptor, repositories-and-proxy.md Q-REPO-545): the tab holds
   * the queue alone, the rows of clients' fetches named by the file's path (api-and-ui.md Q-UI-2021). Such a remote has no download ahead,
   * no bulk and no sync, so neither is read.
   */
  readonly byPath = input(false);
  /** The queue's counts after every answer, for the tab's label in the strip (`Downloads · 2 failed`). */
  readonly countsChange = output<RemoteDownloadCounts>();

  private readonly query = toSignal(
    this.route.queryParamMap.pipe(
      map((q) => ({ state: q.get('state'), failure: q.get('failure'), bulk: q.get('bulk'), name: q.get('name'), row: q.get('row') })),
    ),
    { initialValue: { state: null, failure: null, bulk: null, name: null, row: null } },
  );

  /** The state the list shows; none shows every row. */
  protected readonly state = computed<FilterState | null>(() => {
    const s = this.query().state;
    return (FILTER_STATES as readonly string[]).includes(s ?? '') ? (s as FilterState) : null;
  });
  /** The failure class the list shows; none shows every row. */
  protected readonly failure = computed<RemoteDownloadFailureClass | null>(() => {
    const c = this.query().failure;
    return (DOWNLOAD_FAILURE_CLASSES as readonly string[]).includes(c ?? '') ? (c as RemoteDownloadFailureClass) : null;
  });
  /** The bulk whose rows the list shows (the link of a row's origin **Bulk**). */
  protected readonly bulkId = computed(() => this.query().bulk || null);
  /** The package whose rows the list shows (the link **Show in queue** of the top bar's downloads panel, api-and-ui.md R-UI-211). */
  protected readonly name = computed(() => this.query().name || null);
  private readonly filters = computed<RemoteDownloadFilters>(() => ({
    state: this.state() ?? undefined,
    class: this.failure() ?? undefined,
    bulk: this.bulkId() ?? undefined,
    name: this.name() ?? undefined,
  }));
  protected readonly filtered = computed(() => this.state() !== null || this.failure() !== null || this.name() !== null);

  protected readonly rows = signal<readonly RemoteDownload[]>([]);
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The rows that name a stored version carry its malware state (R-MAL-039, Q-API-467): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.rows()));
  protected readonly counts = signal<RemoteDownloadCounts | null>(null);
  /** The upstream's rate limit of the queue as the list answered it last (R-CUR-012, Q-CUR-175); null for none. */
  protected readonly limit = signal<RemoteDownloadLimit | null>(null);
  /** The limit holds the queue: its rows wait, none starts until its time (Q-CUR-170). */
  protected readonly holds = computed(() => this.limit()?.holds === true);
  /** The one sentence above the list while the limit holds the queue (Q-UI-1100). */
  protected readonly limitText = computed(() => {
    const l = this.limit();
    return l && l.holds ? limitSentence(l) : null;
  });
  /**
   * The project and the key of the repository: a key of the project `upstream` is a well-known repository, whose account an administrator
   * adds on its page in the admin area or in the Helm values (Q-UI-1160).
   */
  private readonly qualified = computed(() => {
    const ref = this.repository();
    const at = ref.indexOf('/');
    return { project: ref.slice(0, at), key: ref.slice(at + 1) };
  });
  private readonly wellKnown = computed(() => isUpstreamProject(this.qualified().project));
  /** Who reads the offer of an account: the administrator of a well-known repository, the writer of a project's remote, or another reader. */
  protected readonly offerReader = computed((): AccountOfferReader => {
    if (this.wellKnown()) return this.session.has('repositories:write-config') ? 'upstream-admin' : 'upstream-reader';
    return this.session.canWriteRepositories(this.qualified().project) ? 'remote-writer' : 'remote-reader';
  });
  /** The sentence that offers an account while the limit holds and an account would lift it (Q-UI-1160); null otherwise. */
  protected readonly accountOffer = computed(() => {
    const l = this.limit();
    return l && l.holds && l.accountRaisesLimit && l.upstream ? accountOfferText(l.upstream, this.offerReader()) : null;
  });
  /** The page of the well-known repository in the admin area, where its account is added (R-UI-188 section 3). */
  protected readonly accountLink = computed(() => ['/admin/upstream', this.qualified().key]);
  protected readonly upstreamProject = UPSTREAM_PROJECT;
  protected readonly loaded = signal(false);
  protected readonly loading = signal(false);
  protected readonly listError = signal<ApiError | null>(null);
  private readonly nextCursor = signal<string | null>(null);
  protected readonly hasMore = computed(() => this.nextCursor() !== null);
  /** A new filter starts a new traversal; an answer of an earlier one that arrives late is dropped. */
  private generation = 0;

  protected readonly opened = signal<ReadonlySet<string>>(new Set());
  /** The rows `?row=` opened once (R-UI-299): a row the person closed stays closed while the list reads itself again. */
  private readonly linkedOpen = new Set<string>();
  /** The opened failed rows read whole (`GET downloads/{id}`): the stages and the earlier attempts the list leaves out (R-CUR-036). */
  private readonly details = signal<ReadonlyMap<string, RemoteDownload>>(new Map());
  /** The opened rows whose whole read failed, with the failure the notice shows in the stages' place. */
  private readonly detailErrors = signal<ReadonlyMap<string, ApiError>>(new Map());
  protected readonly paused = signal(false);
  protected readonly busy = signal<ReadonlySet<string>>(new Set());

  protected readonly bulkRead = resource({
    params: () => {
      const id = this.bulkId();
      return id ? { repository: this.repository(), id } : null;
    },
    loader: ({ params }) => (params ? this.api.bulk(params.repository, params.id) : Promise.resolve(null)),
  });
  protected readonly bulk = computed<RemoteDownloadBulk | null>(() => valueOf(this.bulkRead) ?? null);

  // ---- The repository's bulks (Q-CUR-168) ----

  protected readonly bulkList = signal<readonly RemoteDownloadBulk[]>([]);
  protected readonly bulkListLoaded = signal(false);
  protected readonly bulkListLoading = signal(false);
  protected readonly bulkListError = signal<ApiError | null>(null);
  private readonly bulkListCursor = signal<string | null>(null);
  protected readonly bulkListHasMore = computed(() => this.bulkListCursor() !== null);
  private bulkGeneration = 0;
  /** The list of bulks stands over the rows where the address names neither a bulk nor a package, once the repository has one. */
  protected readonly showsBulkList = computed(
    () => !this.byPath() && this.bulkId() === null && this.name() === null && (this.bulkList().length > 0 || this.bulkListError() !== null),
  );
  protected readonly bulksCaption = $localize`:@@downloads.bulks.caption:Bulk downloads of this repository, newest first`;
  protected readonly bulkBusy = signal<ReadonlySet<string>>(new Set());

  private readonly self = computed(() => this.session.whoami()?.principal.id ?? null);
  /** The reader's principal, for the syncs' "Set up by you". */
  protected readonly selfId = this.self;
  /**
   * What the caller may do in the repository (R-CUR-005): `manage` (the roles Maintainer and Owner) or the system role `admin`, and
   * the fill of a client, which retries and cancels a row a probe or a client caused.
   */
  private readonly rights = resource({
    params: () => ({ repository: this.repository(), fill: this.fillAction() }),
    loader: async ({ params }) => {
      if (this.session.state() !== 'authenticated') return { manage: false, fill: false };
      const [manage, read, fill] = await this.session.check([
        { repository: params.repository, action: 'manage' },
        { repository: params.repository, action: 'read' },
        { repository: params.repository, action: params.fill },
      ]);
      return { manage: !!manage || this.session.hasRole('admin'), fill: !!read && !!fill };
    },
  });
  protected readonly manager = computed(() => valueOf(this.rights)?.manage ?? false);
  private readonly mayFill = computed(() => valueOf(this.rights)?.fill ?? false);
  /** The bulk's failure, kept while it reads again (R-UI-216); the caller's rights are read again with it (Q-UI-1196). */
  protected readonly bulkFailure = failureOf(this.bulkRead, { also: [this.rights] });

  /** The list reads itself again while the repository has a row that waits or runs, or a bulk shown expands or waits. */
  protected readonly live = computed(() => {
    const c = this.counts();
    const b = this.bulk();
    return (
      (c !== null && c.waiting + c.running > 0) ||
      (b !== null && bulkActive(b)) ||
      (this.showsBulkList() && this.bulkList().some(bulkActive))
    );
  });
  /**
   * The wait between two reads (R-UI-213, Q-UI-1102): fast while something waits or runs, slow while nothing does (a bulk another
   * person starts, a client's failed fetch) and while an upstream's limit holds the queue with nothing running, which changes nothing
   * before the limit's time.
   */
  private readonly every = computed(() => {
    const standing = this.holds() && (this.counts()?.running ?? 0) === 0;
    return this.live() && !standing ? DOWNLOADS_REFRESH_MS : LIVE_SLOW_MS;
  });
  /**
   * The tab is live (R-UI-213): read again in place while the window is seen and the refresh is not paused, at once when either
   * returns, and with the back-off of a failed read, which keeps what is shown.
   */
  private readonly liveReads = live({ reload: () => this.reread(), every: () => this.every(), when: () => !this.paused() });

  protected readonly states = FILTER_STATES;
  protected readonly classes = DOWNLOAD_FAILURE_CLASSES;
  protected readonly classText = failureClassText;
  protected readonly stateText = downloadStateText;
  protected readonly subject = downloadSubject;
  /** A failure in the screen's language, written from its code (Q-CUR-169); the server's English sentence folds under it. */
  protected readonly sentence = failureSentence;
  protected readonly size = formatSize;

  protected readonly caption = $localize`:@@downloads.caption:Downloads of this repository, running and waiting first`;
  protected readonly emptyText = $localize`:@@downloads.empty:There is no download yet.`;
  protected readonly emptyFiltered = $localize`:@@downloads.empty-filtered:No download matches.`;
  protected readonly stateGroupLabel = $localize`:@@downloads.filter.state:State`;

  /**
   * Subject, origin, status, progress: the subject and the status wrap and share the room the others leave by what they hold, the origin
   * never breaks (Q-UI-563). With a sentence preferring the room, a long package name broke into seven lines beside an empty failure
   * (2026-11-24). The status is the state's badge with its sentence, one column (the owner, 2026-12-21, Q-UI-2521); a running row's
   * progress is its bar with its figures, which wrap between them. The action column is there only while a row offers one.
   */
  protected readonly hasActions = computed(() => this.rows().some((r) => this.action(r) !== null));
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    {
      id: 'subject',
      label: this.byPath() ? $localize`:@@downloads.col.file:File` : $localize`:@@downloads.col.subject:Package`,
      // 12 rem and 11 rem leave a German row the room an English one has at 1,440 px (Q-UI-2506).
      width: '12rem',
    },
    { id: 'origin', label: $localize`:@@downloads.col.origin:Origin` },
    { id: 'status', label: $localize`:@@downloads.col.status:Status`, width: '13rem' },
    ...(this.malware() ? [malwareColumn('version')] : []),
    { id: 'progress', label: $localize`:@@downloads.col.progress:Progress`, width: '11rem' },
    ...(this.hasActions() ? [{ id: 'actions', label: $localize`:@@downloads.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  /** A bulk, its status (the state with one sentence, Q-UI-2553), its versions with its rows by state; the actions only while a bulk offers one. */
  protected readonly bulkHasActions = computed(() => this.bulkList().some((b) => this.bulkAction(b) !== null));
  protected readonly bulkColumns = computed<readonly TableColumn[]>(() => [
    { id: 'bulk', label: $localize`:@@downloads.bulks.col.bulk:Bulk download`, width: '14rem' },
    { id: 'status', label: $localize`:@@downloads.col.status:Status`, width: '18rem' },
    { id: 'versions', label: $localize`:@@downloads.bulks.col.versions:Versions` },
    ...(this.bulkHasActions() ? [{ id: 'actions', label: $localize`:@@downloads.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  constructor() {
    effect(() => {
      const repository = this.repository();
      const filters = this.filters();
      untracked(() => {
        this.opened.set(new Set());
        void this.load(repository, filters, true);
      });
    });
    // The row a link names (`?row=`, the tab Upstream's Details and the top bar's Show in queue, R-UI-299) opens once it is listed.
    effect(() => {
      const id = this.query().row;
      const listed = this.rows().find((r) => r.id === id);
      if (!id || !listed) return;
      untracked(() => {
        if (this.linkedOpen.has(id)) return;
        this.linkedOpen.add(id);
        if (!this.isOpen(listed)) this.toggle(listed);
      });
    });
    effect(() => {
      const repository = this.repository();
      if (this.byPath()) return;
      untracked(() => void this.loadBulks(repository, true));
    });
  }

  /** A live read: the rows as far as they are shown, the bulk the list shows or the repository's bulks; a failure is thrown. */
  private async reread(): Promise<void> {
    const repository = this.repository();
    const bulk = this.bulkId();
    await Promise.all([
      ...this.rows()
        .filter((r) => r.failure && this.isOpen(r))
        .map((r) => this.loadDetail(r.id)),
      this.load(repository, this.filters(), false, true),
      bulk
        ? refreshResource(this.bulkRead, () => this.api.bulk(repository, bulk))
        : this.byPath()
          ? Promise.resolve()
          : this.loadBulks(repository, false, true),
    ]);
  }

  /**
   * Reads the first page again: as many rows as are shown (at least one page, at most the largest), so a refresh keeps what
   * **Load more** added and the rows that are open. A new filter starts over with one page. A quiet read (a live one) keeps what is
   * shown when it fails and throws, so that the next read waits longer (R-UI-213).
   */
  private async load(repository: string, filters: RemoteDownloadFilters, fresh: boolean, quiet = false): Promise<void> {
    const generation = fresh ? ++this.generation : this.generation;
    if (fresh) {
      this.loaded.set(false);
      this.rows.set([]);
      this.nextCursor.set(null);
    }
    const limit = Math.min(MAX_PAGE_LIMIT, Math.max(DEFAULT_PAGE_LIMIT, this.rows().length));
    // A live read keeps what is shown and says no load (R-UI-213, Q-UI-1238): an empty list would show the spinner in its place.
    if (!quiet) this.loading.set(true);
    try {
      const page = await this.api.list(repository, filters, null, limit);
      if (generation !== this.generation) return;
      this.rows.set(page.items);
      this.nextCursor.set(page.nextCursor);
      this.counts.set(page.counts);
      this.limit.set(page.limit ?? null);
      this.countsChange.emit(page.counts);
      this.listError.set(null);
      this.loaded.set(true);
      // The caller's rights failed with the list: read again with it, so the rows that came back offer their actions (Q-UI-1196).
      if (this.rights.error()) this.rights.reload();
    } catch (e) {
      if (quiet && this.loaded()) throw e;
      if (generation === this.generation) this.listError.set(asApiError(e));
    } finally {
      if (generation === this.generation) this.loading.set(false);
    }
  }

  /** The read after the person's own act: the rows, the bulk the list shows, and the repository's bulks, at once (R-UI-213). */
  protected refresh(): void {
    void this.liveReads.now();
  }

  /**
   * Reads the repository's bulks again, as many as are shown (at least one page); a new repository starts over. A quiet read keeps
   * the bulks shown when it fails and throws.
   */
  private async loadBulks(repository: string, fresh: boolean, quiet = false): Promise<void> {
    const generation = fresh ? ++this.bulkGeneration : this.bulkGeneration;
    if (fresh) {
      this.bulkList.set([]);
      this.bulkListCursor.set(null);
      this.bulkListLoaded.set(false);
    }
    const limit = Math.min(MAX_PAGE_LIMIT, Math.max(BULKS_PAGE, this.bulkList().length));
    if (!quiet) this.bulkListLoading.set(true);
    try {
      const page = await this.api.listBulks(repository, null, limit);
      if (generation !== this.bulkGeneration) return;
      this.bulkList.set(page.items);
      this.bulkListCursor.set(page.nextCursor);
      this.bulkListError.set(null);
      this.bulkListLoaded.set(true);
    } catch (e) {
      if (quiet && this.bulkListLoaded()) throw e;
      if (generation === this.bulkGeneration) this.bulkListError.set(asApiError(e));
    } finally {
      if (generation === this.bulkGeneration) this.bulkListLoading.set(false);
    }
  }

  protected retryBulks(): void {
    void this.loadBulks(this.repository(), true);
  }

  protected async moreBulks(): Promise<void> {
    const cursor = this.bulkListCursor();
    if (cursor === null || this.bulkListLoading()) return;
    const generation = this.bulkGeneration;
    this.bulkListLoading.set(true);
    try {
      const page = await this.api.listBulks(this.repository(), cursor, BULKS_PAGE);
      if (generation !== this.bulkGeneration) return;
      const seen = new Set(this.bulkList().map((b) => b.id));
      this.bulkList.update((list) => [...list, ...page.items.filter((b) => !seen.has(b.id))]);
      this.bulkListCursor.set(page.nextCursor);
    } catch (e) {
      if (generation === this.bulkGeneration) this.bulkListError.set(asApiError(e));
    } finally {
      if (generation === this.bulkGeneration) this.bulkListLoading.set(false);
    }
  }

  protected retryList(): void {
    void this.load(this.repository(), this.filters(), true);
  }

  protected async more(): Promise<void> {
    const cursor = this.nextCursor();
    if (cursor === null || this.loading()) return;
    const generation = this.generation;
    this.loading.set(true);
    try {
      const page = await this.api.list(this.repository(), this.filters(), cursor, DEFAULT_PAGE_LIMIT);
      if (generation !== this.generation) return;
      const seen = new Set(this.rows().map((r) => r.id));
      this.rows.update((rows) => [...rows, ...page.items.filter((r) => !seen.has(r.id))]);
      this.nextCursor.set(page.nextCursor);
      this.counts.set(page.counts);
    } catch (e) {
      if (generation === this.generation) this.listError.set(asApiError(e));
    } finally {
      if (generation === this.generation) this.loading.set(false);
    }
  }

  // ---- The filters (in the address) ----

  protected setState(state: FilterState | null): void {
    this.navigate({ state });
  }

  protected setFailure(value: string): void {
    this.navigate({ failure: value || null });
  }

  protected bulkLink(id: string): Record<string, string | null> {
    return { bulk: id, state: null, failure: null };
  }

  protected clearBulk(): void {
    this.navigate({ bulk: null });
  }

  protected clearName(): void {
    this.navigate({ name: null });
  }

  private navigate(change: Readonly<Record<string, string | null>>): void {
    void this.router.navigate([], { relativeTo: this.route, queryParams: change, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected countOf(state: FilterState): number | null {
    const c = this.counts();
    return c ? c[state] : null;
  }

  /** What a state's number counts (R-UI-300): the repository's downloads in it. */
  protected stateCount(n: number): Count {
    return {
      value: n,
      tip:
        n === 1
          ? $localize`:@@downloads.filter.count-one:1\u00a0download in this state`
          : $localize`:@@downloads.filter.count:${formatCount(n)}:count:\u00a0downloads in this state`,
    };
  }

  /** A count of the queue or of a bulk as the template prints it, grouped as the reader's language does (Q-UI-1885). */
  protected readonly count = (n: number): string => formatCount(n);

  // ---- A row ----

  protected isOpen(r: RemoteDownload): boolean {
    return this.opened().has(r.id);
  }

  protected toggle(r: RemoteDownload): void {
    const open = !this.isOpen(r);
    this.opened.update((s) => {
      const next = new Set(s);
      if (open) next.add(r.id);
      else next.delete(r.id);
      return next;
    });
    if (open && r.failure) void this.loadDetail(r.id);
  }

  /**
   * Reads one row whole (R-CUR-036): its failure with the stages, the exchanges and the earlier attempts. A failed read keeps what was
   * read before and shows its notice only where nothing was.
   */
  protected async loadDetail(id: string): Promise<void> {
    try {
      const row = await this.api.row(this.repository(), id);
      this.details.update((m) => new Map(m).set(id, row));
      this.detailErrors.update((m) => {
        const next = new Map(m);
        next.delete(id);
        return next;
      });
    } catch (e) {
      if (!this.details().has(id)) this.detailErrors.update((m) => new Map(m).set(id, asApiError(e)));
    }
  }

  /**
   * The failure an opened row shows: the whole one read for it where it is of the attempt the list shows, else the list's, whose stages
   * come with the next read. A row that ended done failed nothing: one that was not tried carries another row's failure (R-CUR-011).
   */
  protected wholeFailure(r: RemoteDownload): NonNullable<RemoteDownload['failure']> | null {
    const f = r.failure;
    if (!f || r.state === 'done') return null;
    const whole = this.details().get(r.id)?.failure;
    return whole && whole.at === f.at && whole.attempt === f.attempt ? whole : f;
  }

  protected detailError(r: RemoteDownload): ApiError | null {
    return this.detailErrors().get(r.id) ?? null;
  }

  protected openLabel(r: RemoteDownload): string {
    return $localize`:@@downloads.row.open:Details of ${downloadSubject(r)}:subject:`;
  }

  /** Who or what put the row into the queue (R-CUR-018); a person's name only to whom the API names it (R-CUR-012). */
  protected originText(r: RemoteDownload): string {
    if (r.origin !== 'person') return queueOriginText(r.origin);
    const by = r.startedBy;
    if (by?.id && by.id === this.self()) return $localize`:@@downloads.origin.you:You`;
    return by?.name ?? queueOriginText('person');
  }

  /**
   * The name of another person who started a row or a bulk, where the API names them; null for nobody and for the reader, whose line is
   * a sentence of its own ("Started by you", "Gestartet von Ihnen", Q-UI-1219): a word for the reader is never put into another sentence.
   */
  protected starterText(by: RemoteDownload['startedBy']): string | null {
    if (!by?.id || by.id === this.self()) return null;
    return by.name ?? null;
  }

  /** The reader started the row or the bulk. */
  protected startedBySelf(by: RemoteDownload['startedBy']): boolean {
    return !!by?.id && by.id === this.self();
  }

  /** A waiting row's line while an upstream's rate limit holds the queue (Q-UI-1100): "Rate limit until 08:12"; null otherwise. */
  protected limitLine(r: RemoteDownload): string | null {
    const l = this.limit();
    return r.state === 'waiting' && l?.holds ? limitRowText(l.until) : null;
  }

  /** A bulk's line while the limit holds the rows it waits for (Q-UI-1100); null otherwise. */
  protected bulkLimitLine(b: RemoteDownloadBulk): string | null {
    const l = this.limit();
    if (!l?.holds || !bulkActive(b) || (b.state === 'queued' && (b.rows['waiting'] ?? 0) === 0)) return null;
    return limitBulkText(l);
  }

  /** The row's status under its badge (Q-UI-2521): its present in one sentence, a waiting row's limit in its place. */
  protected statusOf(r: RemoteDownload): ReturnType<typeof rowStatus> {
    return rowStatus(r, this.limitLine(r));
  }

  /** A bulk's status under its badge (Q-UI-2553). */
  protected bulkStatusOf(b: RemoteDownloadBulk): ReturnType<typeof bulkStatus> {
    return bulkStatus(b, this.bulkLimitLine(b));
  }

  /** The attempt under the status: a running retry's, a waiting row's with its next, a failed row's "Not retried" and why. */
  protected readonly attemptText = rowAttemptText;

  /** The files a row stored or found stored, of the files it named; nothing before it named any. */
  protected filesText(r: RemoteDownload): string | null {
    if (r.files <= 0) return null;
    const done = formatCount(r.stored + r.present);
    return $localize`:@@downloads.progress.files:Files: ${done}:done: of ${formatCount(r.files)}:files:`;
  }

  /** The bytes a row stored, with its tooltip (R-UI-300); nothing before it stored any. */
  protected storedFigure(r: RemoteDownload): Figure | null {
    if (r.bytes <= 0) return null;
    const size = formatSize(r.bytes);
    return { text: size, tip: $localize`:@@downloads.progress.stored-tip:Stored: ${size}:bytes:` };
  }

  /** The progress of a running row's run (Q-CUR-337): its figures, each with its tooltip; none before its first publication. */
  protected readonly runningFigures = (p: RemoteDownloadProgress): readonly Figure[] => runningFigures(p);
  protected readonly barText = barText;

  /** The bar's name: what progresses. */
  protected barLabel(r: RemoteDownload): string {
    const subject = downloadSubject(r);
    return $localize`:@@upstream-downloads.progress:Progress of ${subject}:subject:`;
  }

  /** A running row's bar before its run published its first figures: it has begun, and they follow. */
  protected readonly startingText = $localize`:@@downloads.progress.starting:Started; the first figures follow in a moment.`;

  /**
   * The row's one action (R-UI-163): **Retry** for a failed or cancelled row, **Cancel** for one that waits or runs, to the person
   * who started it, a holder of `manage` and the administrator, and for a row a probe or a client caused to whoever may fill the
   * repository with that version (R-CUR-005). The server decides again.
   */
  protected action(r: RemoteDownload): 'retry' | 'cancel' | null {
    const kind = downloadRetryable(r.state) ? 'retry' : downloadActive(r.state) ? 'cancel' : null;
    if (kind === null) return null;
    const own = !!r.startedBy?.id && r.startedBy.id === this.self();
    const caused = (r.origin === 'probe' || r.origin === 'client') && r.delivery === 'delivered' && this.mayFill();
    return own || this.manager() || caused ? kind : null;
  }

  protected isBusy(r: RemoteDownload): boolean {
    return this.busy().has(r.id);
  }

  protected async act(r: RemoteDownload): Promise<void> {
    const kind = this.action(r);
    if (kind === null || this.isBusy(r)) return;
    this.busy.update((s) => new Set([...s, r.id]));
    try {
      const updated =
        kind === 'retry'
          ? await this.api.retry(this.repository(), r.id, newIdempotencyKey())
          : await this.api.cancel(this.repository(), r.id, newIdempotencyKey());
      this.rows.update((rows) => rows.map((x) => (x.id === r.id ? updated : x)));
      this.notifier.status(
        kind === 'retry'
          ? $localize`:@@downloads.retried:${downloadSubject(r)}:subject: waits for its download again.`
          : $localize`:@@downloads.cancelled:The download of ${downloadSubject(r)}:subject: is cancelled.`,
      );
    } catch (e) {
      this.failureToasts.alert(e);
    } finally {
      this.busy.update((s) => {
        const next = new Set(s);
        next.delete(r.id);
        return next;
      });
      this.refresh();
    }
  }

  protected actionLabel(r: RemoteDownload): string {
    return this.action(r) === 'retry' ? $localize`:@@downloads.retry:Retry` : $localize`:@@downloads.cancel:Cancel`;
  }

  // ---- Every failed row, and the bulk ----

  /** **Retry all failed** with the class filter and the bulk the list shows: the holders of `manage` and the administrator. */
  protected readonly offersRetryAll = computed(() => this.manager() && (this.counts()?.failed ?? 0) > 0);
  protected readonly retryingAll = signal(false);

  protected async retryAll(): Promise<void> {
    if (this.retryingAll()) return;
    this.retryingAll.set(true);
    try {
      const n = await this.api.retryFailed(
        this.repository(),
        { class: this.failure() ?? undefined, bulk: this.bulkId() ?? undefined },
        newIdempotencyKey(),
      );
      this.notifier.status($localize`:@@downloads.retried-all:Failed downloads that wait again:\u00a0${formatCount(n)}:count:.`);
    } catch (e) {
      this.failureToasts.alert(e);
    } finally {
      this.retryingAll.set(false);
      this.refresh();
    }
  }

  /** **Cancel bulk** while it expands or its rows wait: the person who started it, a holder of `manage`, the administrator. */
  protected readonly offersCancelBulk = computed(() => {
    const b = this.bulk();
    return !!b && this.bulkAction(b) === 'cancel';
  });

  /** **Start again** of the bulk the address names, where it failed (Q-CUR-168). */
  protected readonly offersStartAgain = computed(() => {
    const b = this.bulk();
    return !!b && this.bulkAction(b) === 'again';
  });

  /**
   * A bulk's one action (R-UI-163): **Cancel** while it expands or its rows wait, to the person who started it, a holder of `manage`
   * and the administrator (R-CUR-012); **Start again** for a person's bulk whose expansion failed, to whoever may start a bulk
   * (`manage`, R-CUR-010), unless the upstream lists no such level. The server decides again.
   */
  protected bulkAction(b: RemoteDownloadBulk): 'cancel' | 'again' | null {
    if (bulkActive(b)) return this.manager() || (!!b.startedBy?.id && b.startedBy.id === this.self()) ? 'cancel' : null;
    if (b.state === 'failed' && b.origin === 'person' && b.failure?.code !== 'catalogue_not_offered' && this.manager()) return 'again';
    return null;
  }

  protected bulkActionLabel(b: RemoteDownloadBulk): string {
    return this.bulkAction(b) === 'again'
      ? $localize`:@@downloads.bulk.start-again:Start again`
      : $localize`:@@downloads.cancel:Cancel`;
  }

  protected isBulkBusy(b: RemoteDownloadBulk): boolean {
    return this.bulkBusy().has(b.id);
  }

  protected async actOnBulk(b: RemoteDownloadBulk): Promise<void> {
    const kind = this.bulkAction(b);
    if (kind === null || this.isBulkBusy(b)) return;
    this.bulkBusy.update((s) => new Set([...s, b.id]));
    try {
      if (kind === 'cancel') {
        await this.api.cancelBulk(this.repository(), b.id, newIdempotencyKey());
        this.notifier.status($localize`:@@downloads.bulk.cancelled:The bulk download of ${b.subject}:subject: is cancelled.`);
      } else {
        await this.api.start(this.repository(), bulkRequest(b), newIdempotencyKey());
        this.notifier.status(
          $localize`:@@downloads.bulk.started-again:The bulk download of ${b.subject}:subject: starts again: Quader reads its versions from the upstream.`,
        );
        if (this.bulkId()) this.clearBulk();
      }
    } catch (e) {
      this.failureToasts.alert(e);
    } finally {
      this.bulkBusy.update((s) => {
        const next = new Set(s);
        next.delete(b.id);
        return next;
      });
      this.refresh();
    }
  }

  /** The action of the bulk the address names: **Cancel bulk** or **Start again**. */
  protected async actOnShownBulk(): Promise<void> {
    const b = this.bulk();
    if (b) await this.actOnBulk(b);
  }

  /**
   * What failed of a bulk, in words (Q-CUR-168): its expansion reads the upstream's list of a package's versions or of a sub-section's
   * packages, so the failure says which list of which upstream could not be read; null for a bulk a bound stopped, whose note is no
   * failure, and for one whose package has another name, whose list was read.
   */
  protected bulkFailureLead(b: RemoteDownloadBulk): string | null {
    const f = b.failure;
    if (!f || f.class === 'bound' || packageRenamed(f)) return null;
    // The page knows the preset from the full document; a reader without it gets the name in the failure (Q-CUR-325).
    const name = this.upstreamName() ?? f.upstreamName ?? null;
    if (b.level === 'package') {
      return name
        ? $localize`:@@downloads.bulk.failed-versions-of:${name}:upstream:'s version list could not be read`
        : $localize`:@@downloads.bulk.failed-versions:The upstream's version list could not be read`;
    }
    return name
      ? $localize`:@@downloads.bulk.failed-section-of:${name}:upstream:'s list of the sub-section could not be read`
      : $localize`:@@downloads.bulk.failed-section:The upstream's list of the sub-section could not be read`;
  }

  /** A bulk's rows by state in one line: "Running 1 · Waiting 2". */
  protected bulkRowsLine(b: RemoteDownloadBulk): string {
    return this.bulkRows(b)
      .map((x) => `${downloadStateText(x.state)} ${formatCount(x.n)}`)
      .join(' · ');
  }

  protected bulkLinkLabel(b: RemoteDownloadBulk): string {
    return $localize`:@@downloads.bulk.open:The downloads of the bulk: ${this.bulkTitle(b)}:title:`;
  }

  /** What a bulk downloads: every version of a package, or a sub-section of the upstream. */
  protected bulkTitle(b: RemoteDownloadBulk): string {
    return b.level === 'package'
      ? $localize`:@@downloads.bulk.package:Every version of ${b.subject}:subject:`
      : $localize`:@@downloads.bulk.section:The sub-section ${b.subject}:subject:`;
  }

  /** A bulk's state as the rows' badges show theirs: failed in the error's colour, done in the positive one, the rest neutral. */
  protected bulkBadge(b: RemoteDownloadBulk): { readonly cls: string; readonly icon: string } {
    switch (b.state) {
      case 'failed':
        return { cls: 'bad', icon: 'error' };
      case 'done':
        return { cls: 'ok', icon: 'check_circle' };
      case 'expanding':
        return { cls: 'badge', icon: 'sync' };
      case 'queued':
        return { cls: 'badge', icon: 'hourglass_empty' };
      case 'cancelled':
        return { cls: 'badge', icon: 'cancel' };
      case 'bounded':
        return { cls: 'badge', icon: 'check' };
    }
  }

  protected bulkStateText(b: RemoteDownloadBulk): string {
    switch (b.state) {
      case 'expanding':
        return $localize`:@@downloads.bulk.state.expanding:Finding versions`;
      case 'queued':
        return $localize`:@@downloads.bulk.state.queued:Queued`;
      case 'done':
        return $localize`:@@downloads.bulk.state.done:Done`;
      case 'bounded':
        return $localize`:@@downloads.bulk.state.bounded:Stopped at a bound`;
      case 'cancelled':
        return $localize`:@@downloads.bulk.state.cancelled:Cancelled`;
      case 'failed':
        return $localize`:@@downloads.bulk.state.failed:Failed`;
    }
  }

  /** The versions of a bulk in a line of its own: "2 of 100 queued". */
  protected bulkVersions(b: RemoteDownloadBulk): string {
    return $localize`:@@downloads.bulks.versions:${formatCount(b.versionsQueued)}:queued: of ${formatCount(b.versionsFound)}:found: queued`;
  }

  protected bulkCounts(b: RemoteDownloadBulk): string {
    // The noun follows the versions found, the verb the versions queued: "1 of 3 versions found is queued".
    const found =
      b.versionsFound === 1
        ? $localize`:@@downloads.bulk.found-one:of 1\u00a0version found`
        : $localize`:@@downloads.bulk.found:of ${formatCount(b.versionsFound)}:found:\u00a0versions found`;
    return b.versionsQueued === 1
      ? $localize`:@@downloads.bulk.counts-one:1 ${found}:found: is queued`
      : $localize`:@@downloads.bulk.counts:${formatCount(b.versionsQueued)}:queued: ${found}:found: are queued`;
  }

  /** What a bulk of a package was asked for by version (Q-CUR-193): "From 5.0.0 up to 5.4.7"; null without a range. */
  protected bulkRange(b: RemoteDownloadBulk): string | null {
    return versionRangeText(b.bounds);
  }

  protected bulkBounds(b: RemoteDownloadBulk): string {
    const bytes = formatSize(b.bounds.maxBytes);
    if (b.bounds.maxVersions === 1) {
      return b.bounds.includePrereleases
        ? $localize`:@@downloads.bulk.bounds-one:At most 1\u00a0version and ${bytes}:bytes:, pre-releases included`
        : $localize`:@@downloads.bulk.bounds-no-pre-one:At most 1\u00a0version and ${bytes}:bytes:, without pre-releases`;
    }
    return b.bounds.includePrereleases
      ? $localize`:@@downloads.bulk.bounds:At most ${formatCount(b.bounds.maxVersions)}:versions:\u00a0versions and ${bytes}:bytes:, pre-releases included`
      : $localize`:@@downloads.bulk.bounds-no-pre:At most ${formatCount(b.bounds.maxVersions)}:versions:\u00a0versions and ${bytes}:bytes:, without pre-releases`;
  }

  protected bulkRows(b: RemoteDownloadBulk): readonly { readonly state: RemoteDownloadState; readonly n: number }[] {
    const order: readonly RemoteDownloadState[] = ['running', 'waiting', 'failed', 'done', 'cancelled'];
    return order.map((state) => ({ state, n: b.rows[state] ?? 0 })).filter((x) => x.n > 0);
  }
}

/** A bulk that expands or whose rows wait: the tab reads itself again while one is shown. */
function bulkActive(b: RemoteDownloadBulk): boolean {
  return b.state === 'expanding' || b.state === 'queued';
}

/** The start of a bulk again with its level, its subject and its bounds (R-CUR-010): what the preview of the tab Upstream started. */
function bulkRequest(b: RemoteDownloadBulk): RemoteDownloadRequest {
  const bounds = { maxVersions: b.bounds.maxVersions, maxBytes: b.bounds.maxBytes, includePrereleases: b.bounds.includePrereleases };
  if (b.level !== 'package') return { level: 'section', section: b.subject, ...bounds };
  // A package's range goes with it (Q-CUR-193): the same versions are asked for again.
  const range = {
    ...(b.bounds.fromVersion ? { fromVersion: b.bounds.fromVersion } : {}),
    ...(b.bounds.toVersion ? { toVersion: b.bounds.toVersion, toInclusive: b.bounds.toInclusive } : {}),
  };
  return { level: 'package', name: b.subject, ...bounds, ...range };
}
