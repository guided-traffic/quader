import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { upstreamFirst } from '../../core/upstream-project';
import { Router, RouterLink } from '@angular/router';
import {
  LimitMode,
  LimitsApi,
  UsagePeriod,
  UsageQuery,
  UsageRow,
  UsageScope,
  UsageSort,
  UsageStateFilter,
  UsageSubjectKind,
  usageExportUrl,
} from '../../api/limits-api';
import { appendPage, collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import { knownSort } from '../../api/query';
import { BastionsApi } from '../../api/bastions-api';
import { SessionStore } from '../../core/session-store';
import { ProjectContext } from '../../core/project-context';
import { SelectField, SelectOption } from '../../shared/access/fields';
import { asApiError } from '../../shared/paged-resource';
import { Checkbox } from '../../shared/ui/checkbox';
import { DataTable, SortableColumn, TableSort } from '../../shared/ui/data-table';
import { FilterCategory, FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { NoValue } from '../../shared/ui/no-value';
import { PageHeader } from '../../shared/ui/page-header';
import { TabStrip } from '../../shared/ui/tab-strip';
import { Tooltip } from '../../shared/ui/tooltip';
import { CallerCell } from '../limits/caller-cell';
import { placeText, subjectKindFilterLabel, subjectView } from '../limits/callers';
import { figureName, formatBytes, formatCount } from '../limits/figures';
import { UsageMeter } from './usage-meter';
import { PERIODS, periodLabel, periodPhrase, placeFilterLabel, reachedFilter, stateFilterLabel } from './usage-words';

const KINDS: readonly UsageSubjectKind[] = ['user', 'technicalToken', 'ci', 'certificate', 'anonymous', 'system'];
const SORTS: readonly UsageSort[] = ['requests', 'cachedBytes', 'uncachedBytes', 'upstreamRequests', 'refused', 'utilisation', 'name'];

/** The column a sort is shown on; the caller's column sorts by name, **Now** by the utilisation. */
const SORT_COLUMN = {
  name: 'caller',
  requests: 'requests',
  cachedBytes: 'cached',
  uncachedBytes: 'uncached',
  upstreamRequests: 'upstream',
  refused: 'refused',
  utilisation: 'now',
} as const satisfies Readonly<Record<UsageSort, string>>;
type UsageColumn = (typeof SORT_COLUMN)[UsageSort];

/** A row's subject, unique among the rows: a subject whose counts grew between two pages comes again on the next and stays one row. */
function usageRowKey(r: UsageRow): string {
  return `${r.subject.kind}/${r.subject.id}`;
}

function parsePeriod(v: string | undefined): UsagePeriod {
  return PERIODS.includes(v as UsagePeriod) ? (v as UsagePeriod) : 'day';
}

function parseKinds(v: string | undefined): UsageSubjectKind[] {
  return (v ?? '').split(',').filter((k): k is UsageSubjectKind => KINDS.includes(k as UsageSubjectKind));
}

function parseState(v: string | undefined): UsageStateFilter | undefined {
  return ['close', 'limitReached', 'wouldBeLimited', 'blocked'].includes(v ?? '') ? (v as UsageStateFilter) : undefined;
}

/**
 * The usage overview (R-UI-183, Q-UI-730, Q-UI-732): every caller with its consumption in the period, sortable by each figure,
 * filtered by kind, state and, in the instance, project and place (R-UI-242: **This installation** or one Bastion's, "Through
 * <name>"), with the meter of the tightest hour or day figure now. The address
 * holds the filters, so a link opens the overview filtered (the mode switch's preview, R-UI-182). The instance scope is
 * `/admin/usage` for `usage:read`; the project scope `/projects/{project}/usage` for an Owner, `?repository=` narrows it to one
 * repository.
 */
@Component({
  selector: 'quader-usage-overview',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CallerCell, Checkbox, DataTable, FilterCategory, FilterPanel, ListHead, NoValue, PageHeader, RouterLink, SelectField, TabStrip, Tooltip, UsageMeter],
  templateUrl: './usage-overview.html',
  styleUrl: './usage.scss',
})
export class UsageOverview {
  private readonly api = inject(LimitsApi);
  private readonly projectsApi = inject(ProjectsApi);
  private readonly bastionsApi = inject(BastionsApi);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);
  private readonly context = inject(ProjectContext);
  private readonly locale = inject(LOCALE_ID);

  /** `instance` for `/admin/usage`, `project` below a project (route data). */
  readonly scope = input<'instance' | 'project'>('instance');
  /** The project: the route's `:project`, or in the instance scope the filter **Project**. */
  readonly project = input<string | undefined>(undefined);
  readonly repository = input<string | undefined>(undefined);
  /** The instance's filter **Place** (R-UI-242): `installation` or `bastion:<name>`. */
  readonly place = input<string | undefined>(undefined);
  readonly period = input<string | undefined>(undefined);
  readonly kind = input<string | undefined>(undefined);
  readonly state = input<string | undefined>(undefined);
  readonly q = input<string | undefined>(undefined);
  readonly sort = input<string | undefined>(undefined);
  readonly order = input<string | undefined>(undefined);

  protected readonly searchLabel = $localize`:@@usage.search:Filter by name or address`;
  protected readonly kinds = KINDS;
  protected readonly periods = PERIODS;

  /** The project scope reads the project's list; the instance's filter **Project** narrows the instance's list (Q-UI-755). */
  protected readonly usageScope = computed<UsageScope>(() =>
    this.scope() === 'instance'
      ? { projectFilter: this.project() ?? null, place: this.place() ?? null }
      : { project: this.project() ?? null, repository: this.repository() ?? null },
  );
  protected readonly query = computed<UsageQuery>(() => {
    const sort = knownSort(this.sort(), SORTS);
    return {
      period: parsePeriod(this.period()),
      kind: parseKinds(this.kind()),
      state: parseState(this.state()),
      q: this.q()?.trim() || undefined,
      sort,
      order: this.order() === 'asc' ? 'asc' : sort ? 'desc' : undefined,
    };
  });
  protected readonly activePeriod = computed(() => this.query().period ?? 'day');

  protected readonly rows = signal<readonly UsageRow[]>([]);
  protected readonly next = signal<string | null>(null);
  protected readonly mode = signal<LimitMode>('audit');
  protected readonly loaded = signal(false);
  /** The scope and the query the rows shown answer. */
  private shownQuestion = '';
  protected readonly loading = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  private generation = 0;
  /** The pages the list holds: one after a load, one more for each **Load more**. */
  private pages = 0;

  /** The staged values of the drawer. */
  protected readonly stagedKinds = signal<readonly UsageSubjectKind[]>([]);
  protected readonly stagedState = signal('');
  protected readonly stagedProject = signal('');
  protected readonly stagedPlace = signal('');
  /** The Bastions the filter **Place** offers, by name; read where the viewer may read the registrations (`endpoints:read`). */
  protected readonly bastionNames = signal<readonly string[]>([]);
  protected readonly placeOptions = computed<readonly SelectOption[]>(() => {
    const names = new Set(this.bastionNames());
    // A place the address names stays a choice, also where the registrations cannot be read.
    const current = this.place();
    if (current?.startsWith('bastion:')) names.add(current.slice('bastion:'.length));
    return [
      { value: '', label: $localize`:@@usage.place.all:All` },
      { value: 'installation', label: $localize`:@@usage.place.installation:This installation` },
      ...[...names].sort().map((n) => ({ value: `bastion:${n}`, label: placeFilterLabel(`bastion:${n}`) })),
    ];
  });
  protected readonly panelOpen = signal(false);
  protected readonly projectOptions = signal<readonly SelectOption[]>([]);

  protected readonly heading = computed(() => {
    if (this.scope() === 'instance') return $localize`:@@usage.heading:Usage`;
    const repo = this.repository();
    if (repo) return $localize`:@@usage.heading-repository:Usage of ${repo}:repository:`;
    const name = this.context.current()?.displayName || this.project() || '';
    return $localize`:@@usage.heading-project:Usage of ${name}:project:`;
  });

  protected readonly chips = computed<readonly ListChip[]>(() => {
    const q = this.query();
    const out: ListChip[] = [];
    if (q.kind?.length) {
      out.push({ key: 'kind', label: $localize`:@@usage.filter.kind:Kind`, value: q.kind.map(subjectKindFilterLabel).join(', ') });
    }
    if (q.state) out.push({ key: 'state', label: $localize`:@@usage.filter.state:State`, value: stateFilterLabel(q.state, this.mode()) });
    if (this.scope() === 'instance' && this.project()) {
      out.push({ key: 'project', label: $localize`:@@usage.filter.project:Project`, value: this.project()! });
    }
    if (this.scope() === 'instance' && this.place()) {
      out.push({ key: 'place', label: $localize`:@@usage.filter.place:Place`, value: placeFilterLabel(this.place()!) });
    }
    return out;
  });

  protected readonly stateOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: $localize`:@@usage.filter.any:Any` },
    { value: 'close', label: stateFilterLabel('close', this.mode()) },
    { value: reachedFilter(this.mode()), label: stateFilterLabel(reachedFilter(this.mode()), this.mode()) },
    { value: 'blocked', label: stateFilterLabel('blocked', this.mode()) },
  ]);

  protected readonly tableSort = computed<TableSort<UsageColumn> | null>(() => {
    const q = this.query();
    return q.sort ? { column: SORT_COLUMN[q.sort], direction: q.order ?? 'desc' } : null;
  });

  protected readonly columns = computed<readonly SortableColumn<UsageColumn>[]>(() => [
    { id: 'caller', label: $localize`:@@usage.col.caller:Caller`, width: '9rem', prefer: true, sortable: true },
    { id: 'requests', label: $localize`:@@usage.col.requests:Requests`, numeric: true, sortable: true },
    { id: 'cached', label: $localize`:@@usage.col.cached:From the cache`, numeric: true, sortable: true },
    { id: 'uncached', label: $localize`:@@usage.col.uncached:From the upstream`, numeric: true, sortable: true },
    { id: 'upstream', label: $localize`:@@usage.col.upstream:Upstream requests`, numeric: true, sortable: true, narrow: true },
    { id: 'refused', label: $localize`:@@usage.col.refused:Refused`, numeric: true, sortable: true, narrow: true },
    // The meter is as wide as its figure and its state, no least width. Upstream requests and Refused give way below 80 rem of the
    // list (narrowBelow, Q-UI-760): beside the side bar at 1440 px the seven figure headers leave the caller no room.
    { id: 'now', label: $localize`:@@usage.col.now:Now`, sortable: true },
  ]);

  protected readonly emptyText = computed(() => {
    const q = this.query();
    if (q.q || q.kind?.length || q.state || (this.scope() === 'instance' && (this.project() || this.place()))) {
      return $localize`:@@usage.empty.filtered:No caller matches.`;
    }
    if (this.scope() === 'project' && !this.repository() && q.period === 'day') {
      return $localize`:@@usage.empty.project:Nobody downloaded from this project in the last 24\u00a0hours.`;
    }
    return $localize`:@@usage.empty:No downloads ${periodPhrase(q.period ?? 'day')}:period:.`;
  });

  protected readonly exportUrl = computed(() => usageExportUrl(this.usageScope(), this.query()));
  protected readonly reachedState = computed(() => reachedFilter(this.mode()));

  constructor() {
    effect(() => {
      const scope = this.usageScope();
      const query = this.query();
      untracked(() => void this.load(scope, query));
    });
    effect(() => {
      if (this.scope() === 'instance') untracked(() => void this.loadProjects());
    });
    effect(() => {
      if (this.scope() === 'instance' && this.session.has('endpoints:read')) untracked(() => void this.loadBastions());
    });
    // Downloads count up all the time: the first page is read again every minute in place while the page is seen (R-UI-213). A list
    // extended with **Load more** stays as it is until its query changes.
    live({
      reload: async () => {
        if (!this.loaded() || this.loading() || this.pages > 1) return;
        const generation = this.generation;
        const page = await this.api.usage(this.usageScope(), this.query(), null);
        if (generation !== this.generation || this.loading()) return;
        this.rows.set(page.items);
        this.next.set(page.nextCursor);
        this.mode.set(page.mode);
      },
      every: () => LIVE_IDLE_MS,
    });
  }

  private async loadProjects(): Promise<void> {
    try {
      const all = upstreamFirst(await collectAll(this.projectsApi.list({})), (p) => p.key);
      this.projectOptions.set([
        { value: '', label: $localize`:@@usage.filter.any:Any` },
        ...all.map((p) => ({ value: p.key, label: p.displayName || p.key })),
      ]);
      this.projectsFailed = false;
    } catch {
      this.projectOptions.set([]);
      this.projectsFailed = true;
    }
  }
  /** The Bastions of the filter **Place**; without them it offers the place the address names, the installation and all. */
  private async loadBastions(): Promise<void> {
    try {
      this.bastionNames.set((await this.bastionsApi.list()).map((b) => b.name));
    } catch {
      this.bastionNames.set([]);
    }
  }

  /** The project filter's choices failed to read: the list's next read reads them again. */
  private projectsFailed = false;

  protected async load(scope = this.usageScope(), query = this.query()): Promise<void> {
    const generation = ++this.generation;
    // Another scope, period or filter is a new question: its load shows, not the rows of the one before (R-UI-217, Q-UI-1234).
    const question = JSON.stringify([scope, query]);
    if (question !== this.shownQuestion) {
      this.rows.set([]);
      this.loaded.set(false);
    }
    this.shownQuestion = question;
    this.loading.set(true);
    // The project filter's choices read again with the list after their read failed (R-UI-216).
    if (this.projectsFailed && this.scope() === 'instance') void this.loadProjects();
    try {
      const page = await this.api.usage(scope, query, null);
      if (generation !== this.generation) return;
      // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
      this.failure.set(null);
      this.rows.set(page.items);
      this.next.set(page.nextCursor);
      this.mode.set(page.mode);
      this.loaded.set(true);
      this.pages = 1;
    } catch (e) {
      if (generation !== this.generation) return;
      this.failure.set(asApiError(e));
      this.rows.set([]);
    } finally {
      if (generation === this.generation) this.loading.set(false);
    }
  }

  protected async more(): Promise<void> {
    const cursor = this.next();
    if (!cursor || this.loading()) return;
    const generation = this.generation;
    this.loading.set(true);
    try {
      const page = await this.api.usage(this.usageScope(), this.query(), cursor);
      if (generation !== this.generation) return;
      this.rows.update((r) => appendPage(r, page.items, usageRowKey));
      this.pages++;
      this.next.set(page.nextCursor);
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }

  /** Changes the address's filters; the list follows the address. */
  protected navigate(params: Record<string, string | null>): void {
    void this.router.navigate([], { queryParams: params, queryParamsHandling: 'merge' });
  }

  protected setPeriod(p: UsagePeriod): void {
    this.navigate({ period: p === 'day' ? null : p });
  }

  protected searchFor(text: string): void {
    this.navigate({ q: text || null });
  }

  protected setSort(sort: TableSort<UsageColumn>): void {
    const entry = (Object.entries(SORT_COLUMN) as [UsageSort, string][]).find(([, c]) => c === sort.column);
    if (entry) this.navigate({ sort: entry[0], order: sort.direction });
  }

  protected openedDrawer(): void {
    this.stagedKinds.set(this.query().kind ?? []);
    this.stagedState.set(this.query().state ?? '');
    this.stagedProject.set(this.scope() === 'instance' ? (this.project() ?? '') : '');
    this.stagedPlace.set(this.scope() === 'instance' ? (this.place() ?? '') : '');
  }

  protected toggleKind(kind: UsageSubjectKind, on: boolean): void {
    this.stagedKinds.update((list) => (on ? [...list.filter((k) => k !== kind), kind] : list.filter((k) => k !== kind)));
  }

  protected applyFilters(): void {
    const params: Record<string, string | null> = {
      kind: this.stagedKinds().length ? KINDS.filter((k) => this.stagedKinds().includes(k)).join(',') : null,
      state: this.stagedState() || null,
    };
    if (this.scope() === 'instance') {
      params['project'] = this.stagedProject() || null;
      params['place'] = this.stagedPlace() || null;
    }
    this.navigate(params);
  }

  protected clearFilters(): void {
    const params: Record<string, string | null> = { kind: null, state: null };
    if (this.scope() === 'instance') {
      params['project'] = null;
      params['place'] = null;
    }
    this.stagedPlace.set('');
    this.stagedKinds.set([]);
    this.stagedState.set('');
    this.stagedProject.set('');
    this.navigate(params);
    this.panelOpen.set(false);
  }

  protected removeChip(chip: ListChip): void {
    this.navigate({ [chip.key]: null });
  }

  protected setStateView(state: UsageStateFilter | null): void {
    this.navigate({ state });
  }

  protected kindLabel(kind: UsageSubjectKind): string {
    return subjectKindFilterLabel(kind);
  }

  protected periodText(p: UsagePeriod): string {
    return periodLabel(p);
  }

  protected caller(r: UsageRow) {
    return subjectView(r.subject);
  }

  protected readonly rowKey = usageRowKey;

  /** The caller's page in the scope of the overview (R-UI-184). */
  protected link(r: UsageRow): readonly unknown[] {
    return this.scope() === 'project'
      ? ['/projects', this.project(), 'usage', r.subject.kind, r.subject.id]
      : ['/admin/usage', r.subject.kind, r.subject.id];
  }

  protected count(n: number): string {
    return formatCount(n, this.locale);
  }

  protected bytes(n: number): string {
    return formatBytes(n, this.locale);
  }

  protected exactBytes(n: number): string {
    return n === 1 ? $localize`:@@usage.exact-bytes-one:1\u00a0byte` : $localize`:@@usage.exact-bytes:${formatCount(n, this.locale)}:bytes:\u00a0bytes`;
  }

  /** The meter's tooltip: "From the cache per hour at the instance: 82 %". */
  protected meterTooltip(r: UsageRow): string {
    const u = r.utilisation;
    if (!u) return '';
    const percent = Math.round(u.ratio * 100);
    return $localize`:@@usage.meter-tooltip:${figureName(u.figure)}:figure: ${placeText(u.place)}:place:: ${percent}:percent:\u00a0% of the limit`;
  }

  protected meterLabel(r: UsageRow): string {
    const u = r.utilisation;
    return u ? `${figureName(u.figure)} ${placeText(u.place)}` : '';
  }
}
