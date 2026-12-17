import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { NgTemplateOutlet, formatNumber } from '@angular/common';
import { VisibilityIcon, levelName } from '../../shared/ui/visibility-level';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { RowDescription } from '../../shared/ui/row-description';
import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { FormatDescriptor, JobReference, RepositoriesApi, RepositoryFilters, RepositorySummary, refOf } from '../../api/repositories-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { ProjectContext } from '../../core/project-context';
import {
  CLAMAV_KEY,
  UPSTREAM_PROJECT,
  isSystemRepository,
  isUpstreamProject,
  mayServeClients,
  projectDescription,
  repositoryDescription,
  systemBadge,
  systemRepositoryNames,
  upstreamName,
  wordedByProduct,
} from '../../core/upstream-project';
import { SystemClients } from '../../core/system-clients';
import { UpstreamApi } from '../../api/upstream-api';
import { stateBadge } from '../upstream/upstream-words';
import { Confirm } from '../../shared/confirm-dialog';
import { Disclosure } from '../../shared/ui/disclosure';
import { PageHeader } from '../../shared/ui/page-header';
import { ErrorNotice } from '../../shared/error-notice';
import { NoAccess, isNoAccess } from '../../shared/no-access';
import { ProjectsApi } from '../../api/projects-api';
import { JobProgress } from '../../shared/job-progress';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { FilterCategory, FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { NoValue } from '../../shared/ui/no-value';
import { ProjectLink } from '../../shared/ui/project-link';
import { TimeAgo } from '../../shared/ui/time-ago';
import { PagedResource, asApiError, failureOf, valueOf, readAgainWhileFailed } from '../../shared/paged-resource';
import { collectAll } from '../../api/pagination';
import { FormatMark } from '../../shared/format-icon';
import { FrequentPlaces } from '../../core/frequent-places';
import { setupCommands } from '../../core/project-links';
import { Tooltip } from '../../shared/ui/tooltip';
import { classFilterQuery, classFilterValues, classIcon, classLabel, classTip, repositoryVisibilityColumn, shownClass } from './repository-class';
import { Busy } from '../../shared/ui/busy';
import { QuotaSize, sizeCellTitle } from '../../shared/quota/quota-size';
import { ShadowingConfirm } from './shadowing-dialog';

/**
 * Whether the list's filters admit a repository, by the rules the server applies to the list (R-REPO-012): `q` a case-insensitive
 * substring of `<project>/<key>` or of the description (Q-API-279, `queryMatches` of internal/repository/service.go), `class` the
 * shown class (System for a repository of a system-only format, Q-UI-1203), `format` the value, `state=inactive` a disabled
 * repository. The section of the system repositories filters its rows with it in the browser, so the head's filter covers both
 * tables (Q-UI-893, Q-UI-894).
 */
export function listAdmits(
  r: RepositorySummary,
  f: RepositoryFilters,
  formats?: readonly Pick<FormatDescriptor, 'name' | 'systemOnly'>[] | null,
): boolean {
  const q = (f.q ?? '').toLowerCase();
  return (
    (!q || refOf(r).toLowerCase().includes(q) || r.description.toLowerCase().includes(q)) &&
    (!f.class || shownClass(r, formats) === f.class) &&
    (!f.format || r.format === f.format) &&
    (f.state !== 'inactive' || r.disabled)
  );
}

/**
 * The repository list (R-UI-020), its columns from the job of its kind of user (Q-UI-330). Inside a project, the plain user's:
 * the repository (the format's icon with the format's name as its tooltip, key and description), visibility, class, the gross size
 * (`logicalBytes`, R-STOR-049; the owner, 2026-12-03) with the meter of its share where the repository has a storage quota
 * (R-STOR-029), and the row's **Set up client**, an icon button, beside its menu: the
 * address is no column (Q-UI-426), it stands where its client is set up. The list stays a table as long as these columns fit at their
 * least, and its cards are compact where they do not: the facts on one line, the buttons in the card's corner (R-UI-292). At `/repositories` under Your work, the repositories the
 * caller can see in every project (Q-UI-1040, Q-UI-1042): the same columns with the project (mark and name) after the repository,
 * the last activity for a holder of `repositories:write-config`, the project as a filter, and no **New repository**: a repository
 * is created in its project. Where its columns do not fit the rows stack (Q-UI-680). The head of the list is the search by key or
 * description, **Filters** and the filters that are set (Q-UI-420 to Q-UI-422); the filters live in the query parameters
 * (R-UI-003) and restart the cursor walk; "Load more" continues it. A repository is addressed inside its project (R-REPO-002): its key links to
 * the content page `/projects/<project>/repositories/<key>` (R-UI-052), its Settings action to `…/settings`. Delete asks for the key, may offer to detach the repository from
 * the virtual repositories that include it, and follows the deletion job until the row is gone.
 *
 * The page of the built-in project `upstream` keeps its system repositories out of the list: they stand below it in the closed
 * section **System repositories**, with their number, one sentence and a table of the same columns, without **Set up client**
 * (R-UI-192, the owner's Q-UI-891). The filter of the head covers both tables (Q-UI-894).
 */
@Component({
  selector: 'quader-repository-list',
  imports: [Busy,
    FormatMark,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    NgTemplateOutlet,
    RouterLink,
    DataTable,
    Disclosure,
    ErrorNotice,
    NoAccess,
    FilterCategory,
    FilterPanel,
    JobProgress,
    ListHead,
    NoValue,
    PageHeader,
    ProjectLink,
    QuotaSize,
    TimeAgo,
    Tooltip,
    DistributionMark, RowDescription, VisibilityIcon,
  ],
  templateUrl: './repository-list.html',
  styleUrl: './repository-list.scss',
})
export class RepositoryList {
  private readonly api = inject(RepositoriesApi);
  private readonly router = inject(Router);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly route = inject(ActivatedRoute);
  private readonly frequent = inject(FrequentPlaces);
  private readonly shadowing = inject(ShadowingConfirm);

  /** Query parameters, bound by the router's component input binding. */
  readonly q = input<string | undefined>();
  readonly class = input<string | undefined>();
  readonly format = input<string | undefined>();
  readonly state = input<string | undefined>();
  /**
   * Route parameter `:project` below `/projects/:project/repositories`: the list is that project's (Q-UI-129). At
   * `/repositories` it is the query parameter `project`, a filter of the list of every project (Q-UI-1042).
   */
  readonly project = input<string | undefined>();

  protected readonly formats = resource({ loader: () => this.api.formats() });
  /** A format's name as the catalog spells it for people (`OCI (Docker)`), its key while the catalog loads. */
  protected formatLabel(name: string): string {
    return (valueOf(this.formats) ?? []).find((f) => f.name === name)?.displayName ?? name;
  }
  protected readonly list = new PagedResource<RepositorySummary>(refOf);
  /**
   * The list's Retry (R-UI-216): the list, and the formats when they failed with it, so the rows that come back name their formats as
   * a fresh load does (Q-UI-1196).
   */
  protected retryList(): void {
    void this.list.more();
    if (this.formats.error()) this.formats.reload();
  }
  /** Repositories whose deletion job is being followed, by qualified name. */
  protected readonly deleting = signal<ReadonlyMap<string, JobReference>>(new Map());
  protected readonly deleteFailure = signal<ApiError | null>(null);
  protected readonly stagedClass = signal('');
  protected readonly stagedFormat = signal('');
  protected readonly stagedInactive = signal(false);
  protected readonly stagedProject = signal('');
  protected readonly panelOpen = signal(false);

  /** The list belongs to a project: its screens drop the project column and the project filter. */
  protected readonly inProject = (): boolean => this.route.snapshot.paramMap.has('project');
  /** The project the list is limited to: the project of the screen, or the filter of the list of every project. */
  protected readonly projectKey = computed(() => this.project() || null);
  /**
   * **New repository** stands on a project's list, for who may create in that project; nothing is created in `upstream`. The list
   * of every project has none: a repository is created in its project (Q-UI-1042).
   */
  protected readonly canCreateHere = computed(
    () =>
      this.inProject() &&
      !isUpstreamProject(this.projectKey()) &&
      (this.session.has('repositories:write-config') || this.session.canWriteRepositories(this.projectKey())),
  );
  /** A repository may be deleted by the capability and by the Owners of its project; a well-known one never (R-UI-190). */
  protected canDeleteRow(row: RepositorySummary): boolean {
    return !isUpstreamProject(row.project) && this.session.canWriteRepositories(row.project);
  }

  private readonly upstreamApi = inject(UpstreamApi);
  private readonly systemClients = inject(SystemClients);
  /**
   * The retired well-known repositories, by key, for a caller who reads every repository's configuration (R-UI-190): their rows say
   * **No longer offered**, every other one that is off **Off**. Read only once the list shows one of them that is off.
   */
  private readonly retired = resource({
    params: () =>
      this.session.has('repositories:read-config') && this.list.items().some((r) => isUpstreamProject(r.project) && r.disabled)
        ? true
        : undefined,
    loader: async (): Promise<ReadonlySet<string>> => {
      try {
        return new Set((await this.upstreamApi.list()).filter((r) => r.state === 'retired').map((r) => r.key));
      } catch {
        return new Set();
      }
    },
  });
  /** The state's badge of a row of the project `upstream` that is off (R-UI-190); null for any other row. */
  protected wellKnownBadge(row: RepositorySummary): string | null {
    if (!isUpstreamProject(row.project) || !row.disabled) return null;
    return (valueOf(this.retired)?.has(row.key) ?? false) ? stateBadge('retired') : stateBadge('off');
  }
  /** The settings are offered to who may read or change the configuration (UI-A-06). */
  protected canConfigureRow(row: RepositorySummary): boolean {
    return this.session.has('repositories:read-config') || this.session.canWriteRepositories(row.project);
  }
  private readonly projects = inject(ProjectContext);
  private readonly projectsApi = inject(ProjectsApi);
  /**
   * The project of the page, read only where the projects the caller sees do not hold it (R-UI-003, Q-UI-1903): its answer is the
   * refusal the no-access state shows, with its call and request ID. A project the caller sees is not read again.
   */
  private readonly unseenProject = resource({
    params: () => {
      const key = this.projectKey();
      return this.inProject() && key && this.projects.loaded() && !this.projects.failure() && !this.projects.current() ? key : undefined;
    },
    loader: ({ params }) => this.projectsApi.get(params),
  });
  private readonly unseenFailure = failureOf(this.unseenProject);
  /**
   * The no-access state in place of the page (Q-UI-1903): the project refused its read with `404` or `403`, and the list, unfiltered,
   * holds no repository. A caller who reads some of the project's repositories by a grant, but not the project, sees those.
   */
  protected readonly noAccess = computed<ApiError | null>(() => {
    const f = this.unseenFailure();
    if (!f || !isNoAccess(f) || this.filtered()) return null;
    return this.list.loaded() && !this.list.error() && this.list.items().length === 0 ? f : null;
  });
  /** The state's read once a minute (R-UI-213): the projects, the project and the list, so access granted shows the page. */
  protected readAgainRefused(): void {
    void this.projects.refresh();
    this.unseenProject.reload();
    void this.list.reload();
  }
  protected readonly heading = $localize`:@@repo.list.heading:Repositories`;
  /**
   * The one muted line under the heading in a project (Q-UI-317): its description, and for its plain user (at most a reader, no
   * system role) whom to ask, since their sidebar has no members or settings. The built-in project's description is the UI's
   * localized sentence, not the stored English one (Q-UI-895).
   */
  protected readonly headerLine = computed(() => {
    // The list of every project says what it holds and where a new repository is made (Q-UI-1042).
    if (!this.inProject()) return this.acrossLine;
    const key = this.projectKey();
    if (!key) return '';
    const p = this.projects.projects().find((x) => x.key === key);
    const description = projectDescription(key, p?.description);
    const plain = !this.session.isAdministrator() && (this.session.projectRole(key) ?? 'reader') === 'reader';
    const owners = (p?.owners ?? []).map((o) => o.replace(/^(user|group):/, ''));
    if (!plain || owners.length === 0) return description;
    const ask = $localize`:@@repo.list.ask:Ask ${owners.join(', ')}:owners: for access or a new repository.`;
    return description ? `${description} ${ask}` : ask;
  });
  private readonly acrossLine = $localize`:@@repo.list.across:The repositories you can see, in every project. A new repository is created in its project.`;
  protected readonly refOf = refOf;
  /** A row's description: the UI's words for a repository the product declares (R-UI-272), else as its author wrote it. */
  protected readonly descriptionOf = (r: RepositorySummary): string => repositoryDescription(r.project, r.key, r.description);
  protected readonly wordedByProduct = (r: RepositorySummary): boolean => wordedByProduct(r.project, r.key);
  protected readonly formatOptions = computed(() =>
    (valueOf(this.formats) ?? []).map((f) => f.name),
  );
  /** The values of the filter by class: System beside the three where the catalog has a system-only format (Q-UI-1203). */
  protected readonly classOptions = computed(() => classFilterValues(valueOf(this.formats)));
  /**
   * The class and the format the list asks the server for (Q-UI-1203): Local and System are the class `local` of the formats that are
   * not, and that are, system only, so they wait for the catalog; `null` where no repository can match. The other classes ask
   * without it, so a list filtered by them, or by none, is not read twice when the catalog arrives.
   */
  private readonly classQuery = computed<{ readonly class?: string; readonly format?: string } | null | undefined>(() => {
    const cls = this.class();
    if (cls !== 'local' && cls !== 'system') return { class: cls, format: this.format() };
    if (this.formats.isLoading()) return undefined;
    return classFilterQuery(cls, this.format(), valueOf(this.formats));
  });
  /** The list waits for the catalog before its first request (a class filter of Local or System): it shows its load meanwhile. */
  protected readonly serverFiltersWait = computed(() => this.classQuery() === undefined);
  /** The filters of the list's request; `null` while the class waits for the catalog. */
  private serverFilters(): RepositoryFilters | null {
    const cq = this.classQuery();
    if (cq === undefined) return null;
    return {
      q: this.q(),
      class: cq?.class,
      format: cq === null ? undefined : cq.format,
      state: this.state(),
      project: this.projectKey() ?? undefined,
    };
  }
  /** The list's rows from the server, or none at all where the class and the format exclude each other (System with npm). */
  private startList(): void {
    const filters = this.serverFilters();
    if (filters === null) return;
    void this.list.start(this.classQuery() === null ? () => Promise.resolve({ items: [], nextCursor: null }) : this.api.list(filters));
  }
  /** The project filter of the panel: the list of every project only, the project's list is that project whatever the filter says. */
  protected readonly filterProject = computed(() => (this.inProject() ? undefined : this.project()));
  /**
   * The projects the filter offers: those the caller sees, the built-in one first (Q-UI-837), each by its display name (Q-UI-1042).
   * A key in the address that is not among them stays an option, so that the filter shows what the list is filtered by.
   */
  protected readonly projectOptions = computed<readonly { readonly key: string; readonly label: string }[]>(() => {
    const seen = this.projects.projects().map((p) => ({ key: p.key, label: this.projectLabel(p.key) }));
    const set = this.filterProject();
    return set && !seen.some((p) => p.key === set) ? [...seen, { key: set, label: set }] : seen;
  });
  /** A project by its display name, its key while the projects load or where the caller sees none of that key. */
  protected projectLabel(key: string): string {
    return this.projects.projects().find((p) => p.key === key)?.displayName || key;
  }
  protected readonly filtered = computed(
    () => !!(this.q() || this.class() || this.format() || this.state() || this.filterProject()),
  );

  // ---- The system repositories of the project `upstream` (R-UI-192) ----

  /** The page of the built-in project: its system repositories stand apart, below the list (the owner's Q-UI-891). */
  protected readonly upstreamPage = computed(() => this.inProject() && isUpstreamProject(this.projectKey()));
  /** The rows of the list: on the page of `upstream` without its system repositories, which its section holds. */
  protected readonly rows = computed(() =>
    this.upstreamPage() ? this.list.items().filter((r) => !isSystemRepository(r.project, r.key)) : this.list.items(),
  );
  /**
   * The system repositories the caller may see, asked for by name once per visit (Q-UI-893): two at most, so the section neither
   * depends on the page of the list they would fall on nor asks again for each filter. A caller who reads none (they are always
   * Private) gets an empty answer and no section.
   */
  protected readonly systemLoad = resource({
    params: () => (this.upstreamPage() ? systemRepositoryNames() : undefined),
    loader: ({ params }) => collectAll(this.api.list({ project: UPSTREAM_PROJECT, name: params })),
  });
  /** The section's failure, kept while it reads again (R-UI-216). */
  protected readonly systemFailure = failureOf(this.systemLoad);
  /** The section's rows: those the filters of the head admit, by the list's own rules (Q-UI-894). */
  protected readonly systemRows = computed(() => {
    const filters = { q: this.q(), class: this.class(), format: this.format(), state: this.state() };
    return (valueOf(this.systemLoad) ?? []).filter((r) => listAdmits(r, filters, valueOf(this.formats)));
  });
  /** The section stands where the caller reads a system repository, or where their read failed and says so. */
  protected readonly showSystem = computed(
    () => this.upstreamPage() && ((valueOf(this.systemLoad) ?? []).length > 0 || this.systemFailure() !== null),
  );
  /** The number after the heading: the matches of the filters, every one without a filter; none while the read failed. */
  protected readonly systemCount = computed(() => (this.systemLoad.hasValue() ? this.systemRows().length : null));
  /** Closed at every visit; a filter opens it where it matches one of them and closes it where it matches none (Q-UI-894). */
  protected readonly systemOpen = signal(false);
  protected readonly systemHeading = $localize`:@@repo.system.heading:System repositories`;
  protected readonly systemHint = $localize`:@@repo.system.hint:Quader writes these repositories itself, and its scanners read them.`;
  protected readonly systemEmptyText = $localize`:@@repo.system.empty-filtered:No system repository matches.`;
  /** The filters of the drawer that are set, as the head's chips (Q-UI-422); the search text is the field's. */
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const out: ListChip[] = [];
    const project = this.filterProject();
    if (project) out.push({ key: 'project', label: $localize`:@@repo.col.project:Project`, value: this.projectLabel(project) });
    const format = this.format();
    if (format) out.push({ key: 'format', label: $localize`:@@repo.col.format:Format`, value: this.formatLabel(format) });
    const cls = this.class();
    if (cls) out.push({ key: 'class', label: $localize`:@@repo.col.class:Class`, value: this.classText(cls) });
    if (this.state() === 'inactive') {
      out.push({ key: 'state', label: $localize`:@@repo.filter.state:State`, value: $localize`:@@repo.filter.inactive:Disabled only` });
    }
    return out;
  });
  protected readonly searchLabel = $localize`:@@repo.list.search:Filter repositories`;
  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // A delete is asked from the repository's row (R-AGENT-011).
    forms.registerOpener('deleteRepository', () => rowConfirmation('repository'), destroyed);
    // A read beside the page's own that failed reads again by itself (R-UI-216).
    readAgainWhileFailed(this.formats);
    effect(() => {
      this.q();
      this.class();
      this.format();
      this.state();
      this.projectKey();
      this.classQuery();
      untracked(() => {
        this.restage();
        this.startList();
      });
    });
    // The rows carry what the server changes (the size, the last push, a disabled repository): read again every minute in place
    // while the list is seen (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_IDLE_MS });
    // The section of the system repositories follows each change of the filters, and the arrival of its rows: open where a filter
    // matches one of them, closed where none or no filter is set; the reader's own toggle holds until the next change (Q-UI-894).
    effect(() => {
      const open = this.filtered() && this.systemRows().length > 0;
      untracked(() => this.systemOpen.set(open));
    });
  }

  protected classText = classLabel;
  protected readonly tableCaption = $localize`:@@repo.list.caption:Repositories`;
  protected readonly emptyText = $localize`:@@repo.list.empty:There is no repository yet.`;
  protected readonly emptyFilteredText = $localize`:@@repo.list.empty-filtered:No repository matches.`;
  /** No sort control: the repository list is ordered by key and the API takes no sort parameter. */
  protected readonly columns = computed<readonly TableColumn[]>(() => {
    const across = !this.inProject();
    return this.allColumns().filter((c) => {
      if (c.id === 'project') return across;
      if (c.id === 'activity') return this.showActivity();
      return true;
    });
  });
  /**
   * The last activity is a fact of maintenance: the administrator's (Q-UI-330), on the list of every project, and only while a
   * loaded row has one, so that it is no column of dashes (Q-UI-305). A project's list is the plain user's; its maintainers find
   * it in the repository's Details.
   */
  protected readonly showActivity = computed(
    () =>
      !this.inProject() && this.session.has('repositories:write-config') && this.list.items().some((r) => !!r.lastActivityAt),
  );
  /**
   * The columns take their widths from their content (Q-UI-563): a level, a class, a time and the actions never break, so each is
   * as wide as its longest value and declares no width; the repository and the project wrap and declare their least (Q-UI-308).
   * Inside a project the repository is the one column that wraps, and it takes what the others leave (`prefer`, Q-UI-330). On the
   * list of every project the repository and the project share that room in proportion to their content: a pinned project of 11 rem
   * broke **Customer portal release engineering and delivery** into three lines beside a Last activity of 7.5 rem that held
   * "4 minutes ago" (2026-11-18). The project is its mark and its name (Q-UI-424). Both least widths are 10 rem, the least of a name
   * (Q-UI-308), so the list stays a table as long as it can (the owner, 2026-12-17, R-UI-292): with Set up client an icon, the meter
   * under the size and the description one line, the project's list stacks below about 620 px of its own width. Visibility, class and
   * size are `fact`s: on a card they stand on one line under the name, and the project on a line of its own above them (R-UI-292).
   */
  private readonly allColumns = computed<readonly TableColumn[]>(() => [
    { id: 'key', label: $localize`:@@repo.col.repository:Repository`, width: '10rem', prefer: this.inProject() },
    // Its mark and "Customer portal" on one line where the list is at its least; wider, the columns share the room by their content.
    // On a card it is a line of its own under the name, its mark saying what it is (R-UI-292).
    { id: 'project', label: $localize`:@@repo.col.project:Project`, width: '10rem', stackLabel: false },
    { ...repositoryVisibilityColumn(), fact: true },
    {
      id: 'class',
      label: $localize`:@@repo.col.class:Class`,
      help: $localize`:@@repo.help.class:Local repositories hold what you upload, remote repositories fetch and cache from another registry, virtual repositories combine other repositories behind one address.`,
      fact: true,
    },
    {
      id: 'size',
      label: $localize`:@@repo.col.size:Size`,
      numeric: true,
      fact: true,
      help: $localize`:@@repo.help.size:The gross size of the files the repository holds: every file in full, also where the store keeps one copy for several. A virtual repository holds only what it generates.`,
    },
    {
      id: 'activity',
      label: $localize`:@@repo.col.activity:Last activity`,
      help: $localize`:@@repo.help.activity:The last time a client read from or wrote to the repository. A dash means nothing has been recorded yet.`,
      // Below 64 rem of the list's width the other columns take this room: the list of every project at 1280 px.
      narrow: true,
    },
    // **Set up client** and the menu.
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true },
  ]);

  protected readonly classIcon = classIcon;
  protected readonly classTip = classTip;
  protected readonly sizeTitle = sizeCellTitle;
  private readonly locale = inject(LOCALE_ID);
  /** The exact bytes of a size, the title of its cell: "734,003,200 B". */
  protected exactBytes(bytes: number): string {
    return `${formatNumber(bytes, this.locale, '1.0-0')}\u00a0B`;
  }
  protected readonly levelText = levelName;
  /** What a row's class cell shows: its class, or System for a repository of a system-only format (Q-UI-1203). */
  protected kind(row: RepositorySummary): string {
    return shownClass(row, valueOf(this.formats));
  }
  /**
   * Set up client of a row's repository (R-UI-126); none for a system repository while it answers no client (Q-UI-896), and for
   * `upstream/clamav` while ClamAV definition updates is on (R-UI-192, Q-UI-908).
   */
  protected setupLink(row: RepositorySummary): string[] | null {
    return setupCommands(refOf(row), !this.closed(row));
  }

  /** The list holds `upstream/clamav`: its switch is asked once, so that its row offers what it answers (Q-UI-908). */
  private readonly listsClamav = computed(() =>
    [...this.list.items(), ...(valueOf(this.systemLoad) ?? [])].some((r) => isUpstreamProject(r.project) && r.key === CLAMAV_KEY),
  );
  private readonly clamavServed = resource({
    params: () => (this.listsClamav() ? upstreamName(CLAMAV_KEY) : undefined),
    loader: ({ params }) => this.systemClients.served(params),
  });
  /** A system repository that answers no client now (R-UI-193): `scanner-trivy` always, `clamav` while its switch is off. */
  protected closed(row: RepositorySummary): boolean {
    return this.system(row) && !(mayServeClients(row.key) && valueOf(this.clamavServed) === true);
  }
  /** The repository of the ClamAV definitions, whose menu leads to its databases and their versions (R-UI-192, R-UI-194). */
  protected isClamav(row: RepositorySummary): boolean {
    return isUpstreamProject(row.project) && row.key === CLAMAV_KEY;
  }
  protected readonly deleteLabel = $localize`:@@repo.delete.progress:Repository deletion`;

  /** A system repository of the project `upstream` (R-UI-192, R-UI-193). */
  protected system(row: RepositorySummary): boolean {
    return isSystemRepository(row.project, row.key);
  }
  protected readonly systemBadge = systemBadge();

  /** The tooltip of a row's Set up client, an icon button (R-UI-292); its accessible name names the repository. */
  protected readonly setupTip = $localize`:@@repo.content.tab.setup:Set up client`;
  protected setupLabel(row: RepositorySummary): string {
    return $localize`:@@repo.list.setup-for:Set up client for ${row.key}:key:`;
  }

  protected actionsLabel(row: RepositorySummary): string {
    return $localize`:@@repo.actions-of:Actions for ${row.key}:key:`;
  }

  protected applyFilter(change: Readonly<Record<string, string | null>>): void {
    void this.router.navigate([], { queryParams: change, queryParamsHandling: 'merge' });
  }

  /** The drawer's values back to the applied ones: after a change of the query, and when the drawer closes without **Apply**. */
  protected restage(): void {
    this.stagedClass.set(this.class() ?? '');
    this.stagedFormat.set(this.format() ?? '');
    this.stagedInactive.set(this.state() === 'inactive');
    this.stagedProject.set(this.filterProject() ?? '');
  }

  protected removeChip(chip: ListChip): void {
    this.applyFilter({ [chip.key]: null });
  }

  /** The drawer's apply button: all staged values reach the query at once. */
  protected submitFilters(): void {
    this.applyFilter({
      class: this.stagedClass() || null,
      format: this.stagedFormat() || null,
      state: this.stagedInactive() ? 'inactive' : null,
      ...(this.inProject() ? {} : { project: this.stagedProject().trim() || null }),
    });
  }

  /** **Clear all** of the drawer: its filters go; the search text is the field's and stays. */
  protected clearFilters(): void {
    this.applyFilter({ class: null, format: null, state: null, ...(this.inProject() ? {} : { project: null }) });
  }

  /**
   * Delete asks for the key; a repository a virtual repository lists is asked again with the detach option (R-UI-020), and a delete
   * that leaves names its claims kept to other members asks to confirm them (Q-REPO-530). Each request takes a key of its own: the
   * server stores a refusal under the key it came with.
   */
  protected async remove(row: RepositorySummary): Promise<void> {
    this.deleteFailure.set(null);
    let offerDetach = false;
    for (;;) {
      const answer = await this.confirm.ask({
        agentForm: 'deleteRepository',
        title: $localize`:@@repo.delete.title:Delete repository ${row.key}:key:?`,
        lines: [
          $localize`:@@repo.delete.text:The repository and everything in it are deleted for good. Deletion runs as a background job; the key stays taken until it has finished.`,
        ],
        confirmLabel: $localize`:@@repo.delete.confirm:Delete repository`,
        typeToConfirm: row.key,
        choice: offerDetach
          ? $localize`:@@repo.delete.detach:Also remove it from the virtual repositories that include it`
          : undefined,
      });
      if (answer === null) return;
      try {
        const ref = refOf(row);
        const outcome = await this.shadowing.run(
          (confirm) => this.api.delete(ref, newIdempotencyKey(), answer.checked, confirm),
          'delete',
        );
        if (outcome === null) return;
        // The deletion is accepted: the repository leaves the remembered places at once, also while its job runs (R-UI-167).
        this.frequent.forgetRepository(row.project, row.key);
        if (outcome.done) this.gone(ref);
        else this.deleting.update((m) => new Map(m).set(ref, outcome.job));
        return;
      } catch (e) {
        const error = asApiError(e);
        if (error.code === 'repository_referenced' && !offerDetach) {
          // The choice of R-UI-020: ask again, this time with the detach option.
          offerDetach = true;
          continue;
        }
        this.deleteFailure.set(error);
        return;
      }
    }
  }

  protected gone(ref: string): void {
    this.deleting.update((m) => {
      const next = new Map(m);
      next.delete(ref);
      return next;
    });
    this.list.remove((r) => refOf(r) === ref);
    this.notifier.status($localize`:@@repo.delete.done:Repository ${ref}:key: deleted.`);
  }

  protected deletionFailed(ref: string): void {
    this.deleting.update((m) => {
      const next = new Map(m);
      next.delete(ref);
      return next;
    });
    this.notifier.alert(
      $localize`:@@repo.delete.failed:Deleting repository ${ref}:key: failed. Its row is kept; try again.`,
    );
    this.startList();
  }

  protected jobEnded(ref: string, state: string): void {
    if (state === 'succeeded') this.gone(ref);
    else this.deletionFailed(ref);
  }

  /** Records the opening of a row's repository; one in deletion is no place to go back to (R-UI-167). */
  protected visit(row: RepositorySummary): void {
    if (row.lifecycle === 'deleting' || this.deleting().has(refOf(row))) return;
    this.frequent.visitRepository(row.project, row.key);
  }
}
