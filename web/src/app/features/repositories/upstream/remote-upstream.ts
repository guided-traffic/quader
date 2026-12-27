import { Component, DestroyRef, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../../shared/agent-fill';
import { UpstreamPopularity } from './upstream-popularity';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom, map } from 'rxjs';
import { appendPage } from '../../../api/pagination';
import { ApiError } from '../../../api/problem';
import { RemoteDownload, downloadActive } from '../../../api/remote-downloads-api';
import { UpstreamCatalogue, UpstreamCatalogueApi, UpstreamHit, UpstreamUnknownLevel } from '../../../api/upstream-catalogue-api';
import { SessionStore } from '../../../core/session-store';
import { LIVE_FAST_MS, LIVE_IDLE_MS, live, refreshResource } from '../../../core/live-refresh';
import { ErrorNotice } from '../../../shared/error-notice';
import { asApiError, failureOf, valueOf } from '../../../shared/paged-resource';
import { Checkbox } from '../../../shared/ui/checkbox';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { DeprecationMark } from '../../../shared/ui/deprecation-mark';
import { QuaderDialog } from '../../../shared/ui/dialog';
import { NoValue } from '../../../shared/ui/no-value';
import { RowDescription } from '../../../shared/ui/row-description';
import { Switch } from '../../../shared/ui/switch';
import { ContentShape } from '../../../views/repositories/content-shape';
import { DeliveryRequestsPanel } from './delivery-requests-panel';
import { DeliveryRulesData, DeliveryRulesDialog } from './delivery-rules-dialog';
import { OtherLevel, OtherLevelKind } from './other-level';
import { UpstreamActions } from './upstream-actions';
import { UpstreamPackageView, groupedCount } from './upstream-package';
import {
  catalogueState,
  levelKindText,
  modeSentence,
  nameRuleText,
  searchHintText,
  sectionExample,
  stateBadge,
  suggestionText,
  switchLabel,
  unknownLevelText,
} from './upstream-words';
import { Loading } from '../../../shared/ui/loading';
import { Busy } from '../../../shared/ui/busy';
import { TechnicalDetails } from '../../../shared/technical-details';
import { ValueTextView } from '../../../shared/value-list';
import { failureSentence } from '../downloads/download-words';
import { Disclosure } from '../../../shared/ui/disclosure';
import { UpstreamNameGuide, UpstreamSiteLinks } from './name-guide';

/** One page of packages the tab lists: a search's hits or a level's packages, with what the answer says about them. */
interface ListPage {
  readonly hits: readonly UpstreamHit[];
  readonly levels: readonly string[];
  /** The levels the upstream names whose index Quader has not read yet (Debian, Q-CUR-272); none for a search. */
  readonly unread: readonly string[];
  readonly total: number | null;
  readonly truncated: boolean;
  readonly withheld: number | null;
  /** The search guard kept the search or the level from the upstream (R-CUR-008, Q-CUR-278): the page is what the repository holds. */
  readonly guarded: boolean;
  readonly next: string | null;
  /** The upstream does not have the level (Q-CUR-165); null for a search and for a level it has or does not tell apart. */
  readonly unknown: UpstreamUnknownLevel | null;
}

/** The query of the tab, in its address (R-CUR-018): a search text, a package looked up by name, a level, names only. */
interface UpstreamQuery {
  readonly q: string;
  readonly name: string;
  readonly level: readonly string[];
  readonly namesOnly: boolean;
}

/** A read of the index the tab started (Read the index, Q-CUR-270): the level and its row in the queue. */
interface IndexRead {
  readonly path: readonly string[];
  readonly row: RemoteDownload;
}

/** A level as a sentence names it: its parts joined by a slash with spaces (`trixie / main`). */
function levelName(path: readonly string[]): string {
  return path.join(' / ');
}

function levelOf(param: string | null): readonly string[] {
  return (param ?? '').split('/').filter((p) => p !== '').map((p) => decodeURIComponent(p));
}

/**
 * The tab **Upstream** of a remote repository (remote-curation.md R-CUR-018, `…/repositories/{key}/upstream`): the line about the
 * delivery mode with **Change** and **Rules (n)**, the requests set apart, the search of the upstream where it answers one (or of the
 * index Quader holds, with **Names only**), the lookup by exact name, which is all an upstream without a search offers and which says
 * so, the levels where the upstream has them, and the packages, each opened in place to its versions and acts. Everything a person
 * types is in the address (`q`, `name`, `level`, `namesOnly`), so the refusal's link of R-CUR-004 (`?name=`) opens the package.
 */
@Component({
  selector: 'quader-remote-upstream',
  imports: [
    Busy,
    Loading,
    Checkbox,
    DataTable,
    DeliveryRequestsPanel,
    DeprecationMark,
    Disclosure,
    ErrorNotice,
    NoValue,
    OtherLevel,
    RowDescription,
    RouterLink,
    Switch,
    TechnicalDetails,
    UpstreamNameGuide,
    UpstreamPackageView,
    UpstreamPopularity,
    UpstreamSiteLinks,
    ValueTextView,
  ],
  providers: [UpstreamActions],
  templateUrl: './remote-upstream.html',
  styleUrl: './remote-upstream.scss',
})
export class RemoteUpstream {
  private readonly api = inject(UpstreamCatalogueApi);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly dialog = inject(QuaderDialog);
  protected readonly actions = inject(UpstreamActions);

  /** The qualified name `<project>/<key>` of the remote repository. */
  readonly repository = input.required<string>();
  readonly project = input.required<string>();
  readonly format = input.required<string>();
  readonly shape = input.required<ContentShape>();
  /** The action a client's fill needs here (`remote.cacheFillAction`); a reader's view does not name it, then `read`. */
  readonly fillAction = input<'read' | 'deploy'>('read');
  /** A remote of a format without package names (Q-REPO-545): the tab holds the mode and the path rules alone (Q-UI-2012). */
  readonly byPath = input(false);
  /** The capabilities after every answer, for the tab's label in the strip (`Upstream 3`). */
  readonly capsChange = output<UpstreamCatalogue>();

  private readonly query = toSignal(
    this.route.queryParamMap.pipe(
      map((q): UpstreamQuery => ({ q: q.get('q') ?? '', name: q.get('name') ?? '', level: levelOf(q.get('level')), namesOnly: q.get('namesOnly') === 'true' })),
    ),
    { initialValue: { q: '', name: '', level: [], namesOnly: false } as UpstreamQuery },
  );
  protected readonly q = computed(() => this.query().q.trim());
  protected readonly lookupName = computed(() => this.query().name.trim());
  /** The name a person knows the looked-up package by, as its answer named it (an Ansible role's `<owner>.<name>`, Q-ANS-169). */
  protected readonly titles = signal<{ readonly name: string; readonly title: string } | null>(null);
  protected readonly lookupTitle = computed(() => {
    const t = this.titles();
    return t && t.name === this.lookupName() ? t.title : null;
  });
  protected readonly level = computed(() => this.query().level);
  protected readonly namesOnly = computed(() => this.query().namesOnly);
  /** The text of the field: what the address holds until the person types. */
  protected readonly text = signal('');
  /**
   * The lookup the person asked with this tab's field, by repository and name: a read of the index it names starts at once. A lookup
   * opened from an address, which a link of another site can be, offers that read as a button (remote-curation.md Q-CUR-297).
   */
  private readonly asked = signal<{ readonly repository: string; readonly name: string } | null>(null);
  protected readonly askedHere = computed(() => {
    const a = this.asked();
    return !!a && a.repository === this.repository() && a.name === this.lookupName();
  });

  protected readonly capsRead = resource({
    params: () => ({ repository: this.repository(), changed: this.actions.changed() }),
    loader: ({ params }) => this.api.caps(params.repository),
  });
  /** The last capabilities stay while they are read again after a write. */
  private lastCaps: UpstreamCatalogue | undefined;
  protected readonly caps = computed(() => {
    const c = valueOf(this.capsRead);
    if (c) this.lastCaps = c;
    return c ?? this.lastCaps;
  });
  /** The counts the tab reads every minute (R-UI-213): the requests panel reads its entries again when they change. */
  protected readonly capsStamp = computed(() => {
    const c = this.caps();
    return c ? JSON.stringify([c.openRequests, c.queue]) : '';
  });
  /**
   * The capabilities' failure, kept while they read again (R-UI-216); the caller's rights are read again with them, so the tab that
   * comes back offers its actions as a fresh load does (Q-UI-1196).
   */
  protected readonly capsFailure = failureOf(this.capsRead, { also: [this.actions.rights] });
  protected readonly capsState = computed(() => {
    const f = this.capsFailure();
    return f ? catalogueState(f) : null;
  });

  /** The upstream answers a text query, by itself or over Quader's index. */
  protected readonly searches = computed(() => {
    const c = this.caps();
    return !!c && c.search !== 'none';
  });
  /** The sentence under the search field, in the screen's language, by the code the server sends (Q-CUR-166). */
  protected readonly hintText = computed(() => searchHintText(this.caps()?.searchHint));
  /** The searches of the provider's site where the upstream answers none (R-CUR-029). */
  protected readonly sites = computed(() => (this.searches() ? [] : (this.caps()?.sites ?? [])));
  /** The guide "How to find a package's name" under the lookup of an upstream without a search (R-CUR-029). */
  protected readonly guide = computed(() => (this.searches() ? null : (this.caps()?.guide ?? null)));
  /** The levels above a package, outermost first; none where the upstream lists none. */
  protected readonly levelKinds = computed(() => this.caps()?.levels ?? []);
  protected readonly hasLevels = computed(() => this.levelKinds().length > 0 && !this.caps()?.levelsReason);

  protected readonly modeText = computed(() => {
    const c = this.caps();
    return c ? modeSentence(c.mode) : null;
  });
  /** **Change** leads to the settings' section Delivery for those who may set the configuration (R-CUR-005). */
  protected readonly mayChangeMode = computed(
    () => this.session.has('repositories:write-config') || this.session.canWriteRepositories(this.project()),
  );
  protected readonly settingsLink = computed(() => {
    const slash = this.repository().indexOf('/');
    return ['/projects', this.project(), 'repositories', this.repository().slice(slash + 1), 'settings'];
  });

  // ---- The list: a search's hits or a level's packages ----

  protected readonly page = signal<ListPage | null>(null);
  protected readonly listLoading = signal(false);
  protected readonly listFailure = signal<ApiError | null>(null);
  protected readonly listState = computed(() => {
    const f = this.listFailure();
    return f ? catalogueState(f) : null;
  });
  private generation = 0;
  /** The pages the list holds: one after a new query, one more for each **Load more**. */
  private pages = 0;
  private shownKey = '';
  protected readonly opened = signal<ReadonlySet<string>>(new Set());

  /** What the list shows: a search, a level, or nothing (yet, or beside a package looked up). */
  protected readonly listing = computed<'search' | 'level' | null>(() => {
    // A package looked up stands alone; **Close** returns to the list.
    if (this.lookupName() !== '') return null;
    if (this.q() !== '' && this.searches()) return 'search';
    if (this.hasLevels()) return 'level';
    return null;
  });

  /** The root of the levels lists nothing (an npm scope, a Docker Hub namespace is entered by its name, Q-CUR-63): no list. */
  protected readonly emptyRoot = computed(() => {
    const p = this.page();
    return this.listing() === 'level' && this.level().length === 0 && !!p && p.levels.length === 0 && p.hits.length === 0;
  });

  /** A level that lists levels and no package (a Debian suite's components, an RPM tree's roots): the levels are the answer, no table. */
  protected readonly levelsOnly = computed(() => {
    const p = this.page();
    return this.listing() === 'level' && !!p && p.levels.length > 0 && p.hits.length === 0 && !p.next && !p.guarded && !p.unknown && !p.withheld;
  });

  protected readonly badge = stateBadge;
  protected readonly kindText = levelKindText;
  protected readonly count = groupedCount;

  protected readonly caption = computed(() =>
    this.listing() === 'search'
      ? $localize`:@@upstream.results.caption:Packages of the upstream that match the search`
      : $localize`:@@upstream.level.caption:Packages of the upstream at this level`,
  );
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'name', label: this.shape().itemLabel, width: '14rem', prefer: true },
    { id: 'latest', label: $localize`:@@upstream.col.latest:Latest` },
    { id: 'state', label: $localize`:@@upstream.col.state:State` },
    { id: 'stored', label: $localize`:@@upstream.col.stored:Cache` },
  ]);

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // A package's or a version's acts are asked from its row; the rules open as by their button (R-AGENT-011).
    const row = (): string => rowConfirmation('package or version');
    forms.registerOpener('askDeliveryRequest', row, destroyed);
    forms.registerOpener('discardExaminations', row, destroyed);
    forms.registerOpener('switchDeliveryRule', row, destroyed);
    forms.registerOpener('startRemoteDownload', row, destroyed);
    forms.registerOpener('createRemoteDownloadSync', row, destroyed);
    forms.registerOpener('putDeliveryRule', () => void this.openRules(), destroyed);
    effect(() => {
      this.actions.repository.set(this.repository());
      this.actions.fillAction.set(this.fillAction());
      this.actions.format.set(this.format());
    });
    effect(() => {
      const c = valueOf(this.capsRead);
      if (c) untracked(() => this.capsChange.emit(c));
    });
    // The tab is read again every minute while it is seen (R-UI-213): the counts of the strip (open requests, the queue) and the
    // state of the rows the list shows. An open package reads its own versions, faster while one of them downloads.
    live({
      reload: async () => {
        const repository = this.repository();
        await Promise.all([refreshResource(this.capsRead, () => this.api.caps(repository)), this.refreshList(), this.followIndexRead()]);
      },
      every: () => (this.actions.unsettled() > 0 || this.indexReading() ? LIVE_FAST_MS : LIVE_IDLE_MS),
    });
    // The field shows what the address holds: a search's text, else the name looked up.
    effect(() => {
      const value = this.q() || this.lookupName();
      untracked(() => this.text.set(value));
    });
    effect(() => {
      const listing = this.listing();
      const q = this.q();
      const level = this.level();
      const namesOnly = this.namesOnly();
      this.actions.changed();
      untracked(() => {
        if (listing === null) {
          this.page.set(null);
          return;
        }
        void this.load(listing, q, level, namesOnly, true);
      });
    });
  }

  /** One page of a search or of a level, as the list shows it. */
  private async readPage(listing: 'search' | 'level', q: string, level: readonly string[], namesOnly: boolean, cursor: string | null): Promise<ListPage> {
    if (listing === 'search') {
      const p = await this.api.search(this.repository(), { q, namesOnly, cursor });
      return {
        hits: this.settle(p.hits),
        levels: [],
        unread: [],
        total: p.total,
        truncated: p.truncated,
        withheld: p.withheld,
        guarded: p.note === 'guarded',
        next: p.done ? null : p.nextCursor,
        unknown: null,
      };
    }
    const p = await this.api.level(this.repository(), level, cursor);
    return {
      hits: this.settle(p.packages),
      levels: p.levels,
      unread: p.unread,
      total: p.total,
      truncated: false,
      withheld: p.withheld,
      guarded: p.note === 'guarded',
      next: p.done ? null : p.nextCursor,
      unknown: p.unknown,
    };
  }

  /** The hits as the rows show them: a package switch's answer stands until the catalogue's read agrees with it. */
  private settle(hits: readonly UpstreamHit[]): readonly UpstreamHit[] {
    return hits.map((h) => (h.level ? { ...h, level: this.actions.settled(h.name, h.level) } : h));
  }

  private async load(listing: 'search' | 'level', q: string, level: readonly string[], namesOnly: boolean, fresh: boolean): Promise<void> {
    const generation = fresh ? ++this.generation : this.generation;
    const cursor = fresh ? null : (this.page()?.next ?? null);
    if (fresh) {
      this.listFailure.set(null);
      // A new question (another search, level or filter) shows its load, never the answer of the question before under its words: the
      // count line and the empty sentence belong to the answer (R-UI-217, Q-UI-1234). A read after a write asks the same question and
      // keeps the rows while it reads.
      if (this.keyOf(listing, q, level, namesOnly) !== this.shownKey) this.page.set(null);
    }
    this.listLoading.set(true);
    try {
      const next = await this.readPage(listing, q, level, namesOnly, cursor);
      if (generation !== this.generation) return;
      const before = this.page();
      // The upstream's order is its own (a search ranks by its score, which moves): a package or a level a page shows again stays one row.
      this.page.set(
        fresh || !before
          ? next
          : {
              ...next,
              hits: appendPage(before.hits, next.hits, (h) => h.name),
              levels: appendPage(before.levels, next.levels, (l) => l),
              unread: appendPage(before.unread, next.unread, (l) => l),
              withheld: (before.withheld ?? 0) + (next.withheld ?? 0),
            },
      );
      this.pages = fresh || !before ? 1 : this.pages + 1;
      // A new query closes the rows; a read after a write keeps what is open.
      const key = this.keyOf(listing, q, level, namesOnly);
      if (fresh && key !== this.shownKey) this.opened.set(new Set());
      this.shownKey = key;
      this.listFailure.set(null);
    } catch (e) {
      if (generation === this.generation) {
        this.listFailure.set(asApiError(e));
        if (fresh) this.page.set(null);
      }
    } finally {
      if (generation === this.generation) this.listLoading.set(false);
    }
  }

  private keyOf(listing: 'search' | 'level', q: string, level: readonly string[], namesOnly: boolean): string {
    return `${listing} ${q} ${level.join('/')} ${namesOnly}`;
  }

  /**
   * The list's first page again, in place (R-UI-213): Quader's state of each row (delivered, stored, requested) is added at answer
   * time and never cached by the catalogue (R-CUR-008), so the read shows a download or a rule that took effect. A list of one page
   * takes the page whole; one the person extended with **Load more** keeps its rows and their order and only changes the rows the
   * first page names. A failure keeps the rows and is thrown (the back-off of `live`).
   */
  private async refreshList(): Promise<void> {
    const listing = this.listing();
    const before = this.page();
    if (listing === null || !before || this.listLoading()) return;
    const generation = this.generation;
    const first = await this.readPage(listing, this.q(), this.level(), this.namesOnly(), null);
    if (generation !== this.generation || this.page() !== before || this.listLoading()) return;
    if (this.pages <= 1) {
      this.page.set(first);
      return;
    }
    const hits = new Map(first.hits.map((h) => [h.name, h]));
    this.page.set({ ...before, hits: before.hits.map((h) => hits.get(h.name) ?? h) });
  }

  protected more(): void {
    const listing = this.listing();
    if (listing && this.page()?.next && !this.listLoading()) void this.load(listing, this.q(), this.level(), this.namesOnly(), false);
  }

  protected retryList(): void {
    const listing = this.listing();
    if (listing) void this.load(listing, this.q(), this.level(), this.namesOnly(), true);
  }

  // ---- The address ----

  private navigate(change: Readonly<Record<string, string | null>>, replaceUrl = false): void {
    void this.router.navigate([], { relativeTo: this.route, queryParams: change, queryParamsHandling: 'merge', replaceUrl });
  }

  /** The name looked up is named as the repository stores it (R-CUR-029): the address and the heading take it, in place. */
  protected resolveName(name: string): void {
    if (this.askedHere()) this.asked.set({ repository: this.repository(), name });
    this.navigate({ name }, true);
  }

  protected search(event: Event): void {
    event.preventDefault();
    const text = this.text().trim();
    // A search that runs is not started again by a second Enter; its button is busy (R-UI-217).
    if (text === '' || this.listLoading()) return;
    if (this.searches()) this.navigate({ q: text, name: null });
    else this.lookUp(text);
  }

  protected lookup(): void {
    const text = this.text().trim();
    if (text !== '') this.lookUp(text);
  }

  private lookUp(name: string): void {
    this.asked.set({ repository: this.repository(), name });
    this.navigate({ name, q: null });
  }

  protected clearLookup(): void {
    this.navigate({ name: null });
  }

  protected setNamesOnly(on: boolean): void {
    this.navigate({ namesOnly: on ? 'true' : null });
  }

  protected levelLink(path: readonly string[]): Record<string, string | null> {
    return { level: path.length > 0 ? path.map((p) => encodeURIComponent(p)).join('/') : null, q: null, name: null };
  }

  /** A child level as the list names it: an RPM remote's top of the tree, `.`, in words (Q-UI-2394). */
  protected childText(child: string): string {
    return child === '.' ? $localize`:@@upstream.level.top:The top of the tree` : child;
  }

  /** The path of a child level of the current one. */
  protected childPath(child: string): readonly string[] {
    return [...this.level(), child];
  }

  /** The kind of the level the list shows (`suite` at the root of a Debian remote), or of a level below it. */
  protected kindAt(depth: number): string {
    const kinds = this.levelKinds();
    return kinds[Math.min(depth, kinds.length - 1)] ?? '';
  }

  /** A level entered by its name, where the root lists none (an npm scope, a Docker Hub namespace, Q-CUR-63). */
  protected readonly levelText = signal('');

  protected enterLevel(event: Event): void {
    event.preventDefault();
    const name = this.levelText().trim();
    if (name !== '') {
      this.navigate(this.levelLink([name]));
      this.levelText.set('');
    }
  }

  // ---- Read the index (formats/debian.md R-DEB-036, Q-CUR-270) ----

  /**
   * Offered where the search reads the index Quader holds of the upstream (Debian), to whoever may fill the repository as a client
   * would or manages it; the server decides again.
   */
  protected readonly mayReadIndex = computed(() => this.caps()?.search === 'index' && (this.actions.mayFill() || this.actions.manager()));
  /**
   * The kind of level the field **Read another root** or directory reads (Q-UI-20610): at the top of an RPM or apk remote, whose
   * upstream lists none, so the tab may lack one. Debian's levels are reached by their names (Q-CUR-272).
   */
  protected readonly otherLevel = computed<OtherLevelKind | null>(() => {
    const kind = this.levelKinds()[0];
    return this.level().length === 0 && this.mayReadIndex() && (kind === 'root' || kind === 'directory') ? kind : null;
  });
  /** A start of the read of a level listed below the one shown is on its way to the server (R-UI-217). */
  protected childBusy(child: string): boolean {
    return this.actions.isBusy(`index ${this.childPath(child).map((p) => encodeURIComponent(p)).join('/')}`);
  }

  /** The accessible name of a listed level's **Read the index**: the level it reads. */
  protected readChildLabel(child: string): string {
    return $localize`:@@upstream.index.read-level:Read the index of ${levelName(this.childPath(child))}:level:`;
  }

  /** The read of the index started here, followed in place until it ends (R-UI-213). */
  protected readonly indexRead = signal<IndexRead | null>(null);
  /** A read waits or runs: the tab reads its row fast, and no second read starts. */
  protected readonly indexReading = computed(() => {
    const r = this.indexRead();
    return !!r && downloadActive(r.row.state);
  });
  /** A start of a read is on its way to the server (R-UI-217). */
  protected readonly indexBusy = computed(() => [...this.actions.busy()].some((k) => k.startsWith('index ')));

  /** **Read the index** of the level shown, or **Try again** of a read of it that failed within the hour (Q-CUR-301). */
  protected async readIndex(path: readonly string[], again = false): Promise<void> {
    if (this.indexReading()) return;
    const row = await this.actions.readIndex(path, again);
    if (row) this.indexRead.set({ path, row });
  }

  /** **Read the index** of the suite entered at a root that lists none yet: the read starts, and the tab opens the suite. */
  protected async readEnteredIndex(): Promise<void> {
    const name = this.levelText().trim();
    if (name === '' || this.indexReading()) return;
    const row = await this.actions.readIndex([name]);
    if (!row) return;
    this.indexRead.set({ path: [name], row });
    this.navigate(this.levelLink([name]));
    this.levelText.set('');
  }

  /** The row of a read that waits or runs, read again; when it ends done, the list and the counts are read again. */
  private async followIndexRead(): Promise<void> {
    const before = this.indexRead();
    if (!before || !downloadActive(before.row.state)) return;
    const row = await this.actions.readRow(before.row.id);
    if (this.indexRead()?.row.id !== row.id) return;
    this.indexRead.set({ ...before, row });
    if (row.state === 'done') this.actions.changed.update((n) => n + 1);
  }

  protected indexReadingText(r: IndexRead): string {
    return $localize`:@@upstream.index.reading:Reading the index of ${levelName(r.path)}:level: from the upstream.`;
  }

  protected indexDoneText(r: IndexRead): string {
    if (r.row.stored === 0) {
      return $localize`:@@upstream.index.current:The index of ${levelName(r.path)}:level: is up to date: Quader had read its index already.`;
    }
    return $localize`:@@upstream.index.done:The index of ${levelName(r.path)}:level: is read, and the search finds its packages. Index files read anew: ${r.row.stored}:read: of ${r.row.files}:files:.`;
  }

  protected indexFailedText(r: IndexRead): string {
    return $localize`:@@upstream.index.failed:Reading the index of ${levelName(r.path)}:level: failed.`;
  }

  /** Why a read failed, in the screen's language from the failure's code (R-CUR-011); the server's own text is a technical detail. */
  protected readonly sentence = failureSentence;

  protected indexCancelledText(r: IndexRead): string {
    return $localize`:@@upstream.index.cancelled:The read of the index of ${levelName(r.path)}:level: was cancelled.`;
  }

  /** **Download this sub-section…** at a level that holds packages: the preview first (R-CUR-010). */
  protected downloadSection(): void {
    const path = this.level();
    const section = path.map((p) => encodeURIComponent(p)).join('/');
    void this.actions.downloadBulk({ level: 'section', section }, $localize`:@@upstream.preview.title-section:The sub-section ${path.join(' / ')}:section:`);
  }

  // ---- A row ----

  protected isOpen(h: UpstreamHit): boolean {
    return this.opened().has(h.name);
  }

  protected toggle(h: UpstreamHit): void {
    this.opened.update((s) => {
      const next = new Set(s);
      if (next.has(h.name)) next.delete(h.name);
      else next.add(h.name);
      return next;
    });
  }

  protected openLabel(h: UpstreamHit): string {
    return $localize`:@@upstream.row.open:Versions of ${h.name}:name:`;
  }

  /** The name of a package's switch in its row: what it delivers (R-CUR-024). */
  protected switchLabel(h: UpstreamHit): string {
    return switchLabel(h.name);
  }

  /**
   * A package's switch turned in its row (R-CUR-024): the row takes the server's decision at once; the list is read again in place
   * through the counter of writes, and a refusal leaves the row as it was.
   */
  protected async switchPackage(h: UpstreamHit, on: boolean): Promise<void> {
    const out = await this.actions.switchPackage(h.name, on, h.versionRules);
    if (out === null) return;
    const p = this.page();
    if (p) this.page.set({ ...p, hits: p.hits.map((x) => (x.name === h.name ? { ...x, level: out.decision } : x)) });
  }

  protected rowId(h: UpstreamHit): string {
    return 'up-' + h.name.replace(/[^A-Za-z0-9_-]/g, '_');
  }

  // ---- The words of the list ----

  /**
   * "11,235 hits", and where the upstream's window ends before its total, how far it reaches; a list cut by the window of an upstream that
   * counts no hits (pub.dev, rubygems.org) names the window alone (Q-UI-2429).
   */
  protected totalText(p: ListPage): string | null {
    // A search the guard kept from the upstream counts nothing: its sentence says why (Q-UI-2142).
    if (this.listing() !== 'search' || p.guarded) return null;
    const window = this.caps()?.searchWindow ?? null;
    if (p.total === null) {
      return p.truncated && window !== null ? $localize`:@@upstream.results.window:The upstream shows at most the first ${groupedCount(window)}:window:\u00a0hits.` : null;
    }
    if (p.truncated && window !== null) {
      return $localize`:@@upstream.results.total-window:${groupedCount(p.total)}:total:\u00a0hits; the upstream shows at most the first ${groupedCount(window)}:window:`;
    }
    return p.total === 1 ? $localize`:@@upstream.results.total-one:1\u00a0hit` : $localize`:@@upstream.results.total:${groupedCount(p.total)}:total:\u00a0hits`;
  }

  /** In mode `onlyAllowed` the hits a reader does not see (Q-CUR-14). */
  protected withheldText(p: ListPage): string | null {
    const n = p.withheld ?? 0;
    if (n <= 0) return null;
    return n === 1
      ? $localize`:@@upstream.results.withheld-one:1\u00a0hit is not allowed in this repository; look a package up by its exact name to ask for it.`
      : $localize`:@@upstream.results.withheld:${n}:count:\u00a0hits are not allowed in this repository; look a package up by its exact name to ask for it.`;
  }

  /** Why the upstream was not asked (R-UI-214, Q-UI-2142): the search guard kept the search or the level from it (R-CUR-008, Q-CUR-278). */
  protected guardText(p: ListPage): string | null {
    if (!p.guarded) return null;
    return this.listing() === 'search'
      ? $localize`:@@upstream.results.guarded:The search was not sent to the upstream: a word of it names what this repository keeps away from its upstream.`
      : $localize`:@@upstream.level.guarded:This level was not asked of the upstream: it names what this repository keeps away from its upstream. The list shows what the repository holds of it.`;
  }

  /** What the list reads while it loads a new question (R-UI-217). */
  protected loadingText(): string {
    if (this.listing() === 'search') return $localize`:@@upstream.results.loading:Searching the upstream for “${this.q()}:query:”.`;
    return $localize`:@@upstream.level.loading:Reading the upstream's packages at this level.`;
  }

  protected emptyText(): string {
    const guarded = this.page()?.guarded ?? false;
    if (this.listing() === 'search') {
      return guarded
        ? $localize`:@@upstream.results.empty-guarded:Nothing was searched.`
        : $localize`:@@upstream.results.empty:No package of the upstream matches “${this.q()}:query:”.`;
    }
    if (guarded) return $localize`:@@upstream.level.empty-guarded:This repository holds no package of this level.`;
    const unknown = this.page()?.unknown;
    const path = this.level();
    if (unknown && path.length > 0) {
      const said = unknownLevelText(this.kindAt(path.length - 1), unknown.upstream, path.at(-1) ?? '');
      const rule = nameRuleText(unknown.rule, unknown.upstream, unknown.forbidden);
      return rule ? `${said} ${rule}` : said;
    }
    return $localize`:@@upstream.level.empty:This level lists no package.`;
  }

  /** The level the entered name may have meant (Q-CUR-165): the current path with its last part replaced; null without one. */
  protected readonly suggestion = computed(() => {
    const s = this.page()?.unknown?.suggestion;
    const path = this.level();
    if (!s || path.length === 0) return null;
    return { text: suggestionText(s), path: [...path.slice(0, -1), s] };
  });

  /** The label of the search field: a search of the upstream, of Quader's index, or a lookup by exact name. */
  protected readonly fieldLabel = computed(() => {
    switch (this.caps()?.search) {
      case 'upstream':
        return $localize`:@@upstream.search.label:Search the upstream`;
      case 'index':
        return $localize`:@@upstream.search.label-index:Search the index`;
      default:
        return $localize`:@@upstream.lookup.label:Look up by name`;
    }
  });

  /** **Rules (n)**: the rule list, read only for `repositories:read-config` (R-CUR-005). */
  protected async openRules(): Promise<void> {
    const ref = this.dialog.open<DeliveryRulesDialog, DeliveryRulesData, boolean>(DeliveryRulesDialog, {
      data: { repository: this.repository(), canChange: this.actions.manager(), example: sectionExample(this.format()), paths: this.byPath() },
      width: '52rem',
      maxWidth: '52rem',
    });
    const changed = await firstValueFrom(ref.closed);
    if (changed) this.actions.changed.update((n) => n + 1);
  }
}
