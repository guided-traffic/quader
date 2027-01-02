import { DocumentBlock } from '../../shared/document-block';
import { TimePipe } from '../../shared/time-pipe';
import {
  Component,
  ElementRef,
  afterRenderEffect,
  computed,
  effect,
  inject,
  input,
  resource,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Router, RouterLink } from '@angular/router';
import { AUDIT_CATEGORIES, AuditApi, AuditEvent, AuditFilters, AuditGroup, AuditRow, AuditTimeline, ExportFormat } from '../../api/audit-api';
import { PageFetcher } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { AdminRepositories } from '../upstream/admin-repositories';
import { SuggestionKind } from '../../api/search-api';
import { TokensApi } from '../../api/tokens-api';
import { filesCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { NamespaceRules } from '../../views/packages/namespaces';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice, refusedAsAsked } from '../../shared/error-notice';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { NoValue } from '../../shared/ui/no-value';
import { TimeAgo } from '../../shared/ui/time-ago';
import { Tooltip } from '../../shared/ui/tooltip';
import { PagedResource, failureOf, valueOf } from '../../shared/paged-resource';
import { actionSuggestions, auditActionLabel, categoryLabel, outcomeLabel } from './audit-labels';
import { PageHeader } from '../../shared/ui/page-header';
import { StickyWhenFits } from '../../shared/ui/sticky-when-fits';
import { ADDRESS_MARKS, IDENTITY_MARKS, KEY_MARKS, PartsText, VersionText, breakParts } from '../../shared/break-parts';
import { Loading } from '../../shared/ui/loading';
import { localAdministratorName } from '../../shared/access/local-administrator';
import { actLabel, auditVersion, groupSize, groupSubject, groupTook, isFileItem } from './audit-group';
import { AuditSearch, SearchChoice, SearchKind, tokenStateWord } from './audit-search';
import { AuditStrip } from './audit-strip';
import { Target, auditPathHashes, eventTarget, groupTarget, serviceAccountCommands } from './audit-target';
import { providerFacts } from './provider-answer';
import { pathHashes, storedPathWords } from '../../shared/folder-names';
import { VersionWords } from '../../shared/upstream-downloads/download-subject';
import { HashDetails, HashFact, checksumsOf, digestFact, fingerprintFact, fingerprintsOf, sha256Fact } from '../../shared/ui/hash-details';

/**
 * The kinds of resource the events name most (the `resource.type` of an event), offered by the filter's field; any other kind can be
 * typed (Q-UI-998).
 */
const RESOURCE_KINDS: readonly string[] = [
  'bastion',
  'blob',
  'ci_issuer',
  'ci_mapping',
  'exposure_rule',
  'finding',
  'group',
  'package',
  'permission_policy',
  'project',
  'repository',
  'role_binding',
  'service_account',
  'settings',
  'signature_anchor',
  'signature_block',
  'signing_identity',
  'task',
  'technical_token',
  'token',
  'user',
  'vulnerability_source',
];

/** The page size of the table (the server default and a good fit for one screen). */
export const AUDIT_PAGE_SIZE = 100;

const HOUR_MS = 3_600_000;
const DAY_MS = 24 * HOUR_MS;
/**
 * The horizons of the log and its strip, the storage page's periods (R-UI-265): the strip cuts each into the same cells (24 hours, 28 of
 * six hours, 30 days, 30 of three days, 52 weeks); a year is 52 weeks.
 */
export const HORIZONS: Readonly<Record<string, number>> = {
  '24h': DAY_MS,
  '7d': 7 * DAY_MS,
  '30d': 30 * DAY_MS,
  '90d': 90 * DAY_MS,
  '1y': 364 * DAY_MS,
};
/** The horizon of a log without one in its address, a value in the control (R-UI-037). */
export const DEFAULT_HORIZON = '24h';

/**
 * The audit log (R-UI-037): the rows of a horizon, newest first, under the strip of the horizon's counts, with the search by person,
 * token and address beside the drawer of the other filters, and "Load more" over the keyset cursor. One screen under two entries, the
 * admin area's and Security audit's (R-UI-168). A row is an event, or one act of several items as one
 * row (`GET /api/v1/audit/rows`, R-OPS-055, R-OPS-056): a download, a push or a publish, a delete, the
 * data keys handed for a download or the writes allowed for an act. It names the act and the unit, its
 * items and their bytes, and opens in place to its first ten items with a link to all of them, the log
 * of that row's events (`?group=`). The target stands first, each part of its path a link that opens its page in a new tab; the
 * row's **Details** open the event in a panel with links to the actor and the target. Times follow the user's locale, with a switch to
 * UTC. The export links download the current filter as CSV or JSON Lines, one line per event. The search, the filters, the horizon, the
 * open event, the row whose events are listed and the time zone live in the query parameters (R-UI-003), so Back returns to them.
 */
@Component({
  selector: 'quader-audit-log',
  imports: [
    AuditSearch,
    AuditStrip,
    Loading,
    PageHeader,
    TimePipe,
    RouterLink,
    CopyButton,
    DocumentBlock,
    DataTable,
    ErrorNotice,
    FilterPanel,
    HashDetails,
    ListHead,
    NoValue,
    PartsText,
    VersionText,
    StickyWhenFits,
    TimeAgo,
    Tooltip,
  ],
  templateUrl: './audit-log.html',
  styleUrl: './audit-log.scss',
})
export class AuditLog {
  protected readonly valueOf = valueOf;
  private readonly api = inject(AuditApi);
  private readonly router = inject(Router);
  private readonly repositories = inject(AdminRepositories);
  private readonly tokens = inject(TokensApi);
  private readonly namespaces = inject(NamespaceRules);
  private readonly session = inject(SessionStore);

  /** Query parameters, bound by the router's component input binding. */
  readonly range = input<string | undefined>();
  readonly from = input<string | undefined>();
  readonly to = input<string | undefined>();
  readonly actor = input<string | undefined>();
  readonly token = input<string | undefined>();
  readonly address = input<string | undefined>();
  readonly action = input<string | undefined>();
  readonly category = input<string | undefined>();
  readonly repository = input<string | undefined>();
  readonly resourceType = input<string | undefined>();
  readonly resourceId = input<string | undefined>();
  readonly outcome = input<string | undefined>();
  readonly event = input<string | undefined>();
  readonly utc = input<string | undefined>();
  /** The first event of a row of several events whose events the log lists instead of its rows (R-OPS-055, R-OPS-056). */
  readonly group = input<string | undefined>();

  protected readonly list = new PagedResource<AuditRow>((r) => r.event.id);
  /** The rows of several events opened in place, by their first event's ID: they stay open while the log reads itself again (R-UI-213). */
  protected readonly opened = signal<ReadonlySet<string>>(new Set());
  protected readonly now = signal(Date.now());
  protected readonly categories = AUDIT_CATEGORIES;
  protected readonly knownActions = actionSuggestions();

  // The form controls hold their text until "Apply" puts it into the URL.
  protected readonly draft = signal<Readonly<Record<string, string>>>({});
  protected readonly panelOpen = signal(false);
  protected readonly horizons = Object.keys(HORIZONS);
  protected readonly caption = $localize`:@@audit.caption:Audit events, newest first`;
  protected readonly groupCaption = $localize`:@@audit.group.caption:The events of one row, in the order they were written`;
  /** The log of a horizon without a filter says there is none; a filtered one that nothing matches (Q-UI-565). */
  protected readonly noEvent = $localize`:@@audit.empty-none:There is no event in this time range.`;
  protected readonly noMatch = $localize`:@@audit.empty:No event matches.`;
  /**
   * No sort control: the log is always newest first, and the API takes no sort parameter. The target first, the time after it (the
   * owner's word of 2026-12-04); the address an event came from stands under its actor; the row's **Details** under its outcome, so the
   * log keeps five columns beside an opened event (Q-UI-997).
   */
  protected readonly columns: readonly TableColumn[] = [
    {
      id: 'target',
      label: $localize`:@@audit.col.target:Target`,
      help: $localize`:@@audit.help.target:What the event was about. Each part with a page of its own, the project, the repository, the package, its namespace and its version, a person or a group, opens that page in a new tab, so the log stays where it is.`,
    },
    {
      id: 'time',
      label: $localize`:@@audit.col.time:Time`,
      help: $localize`:@@audit.help.time:Events are listed newest first. Choose a longer time range above the strip to reach older ones.`,
    },
    { id: 'actor', label: $localize`:@@audit.col.actor:Actor` },
    // An action's name and key wrap in 7.5 rem; a longer key breaks where it must (audit-log.scss).
    { id: 'action', label: $localize`:@@audit.col.action:Action`, width: '7.5rem' },
    {
      id: 'outcome',
      label: $localize`:@@audit.col.outcome:Outcome`,
      help: $localize`:@@audit.help.outcome:Success: the action was carried out. Failure: it was allowed but did not work. Denied: the caller was not permitted. Warning: it was carried out, and an administrator should look at it.`,
    },
  ];

  protected readonly preset = computed(() => this.range() ?? DEFAULT_HORIZON);
  protected readonly timeZone = computed(() => (this.utc() === '1' ? 'UTC' : undefined));

  /** The API filter for the current URL; a preset is resolved against `now`. */
  protected readonly filters = computed<AuditFilters & { from: string; to: string }>(() => this.filtersAt(this.now()));

  /** The filter of the URL at the time `now`: a horizon, and a custom range without an end, end at `now`. */
  private filtersAt(now: number): AuditFilters & { from: string; to: string } {
    const preset = this.preset();
    const span = HORIZONS[preset];
    const from =
      span !== undefined
        ? new Date(now - span).toISOString()
        : toIso(this.from(), new Date(now - DAY_MS).toISOString());
    const to =
      span !== undefined
        ? new Date(now).toISOString()
        : toIso(this.to(), new Date(now).toISOString());
    return {
      from,
      to,
      actor: this.actor(),
      token: this.token(),
      address: this.address(),
      action: this.action(),
      category: this.category(),
      repository: this.repository(),
      resourceType: this.resourceType(),
      resourceId: this.resourceId(),
      outcome: this.outcome(),
    };
  }

  protected readonly filtered = computed(
    () =>
      !!(
        this.actor() ||
        this.token() ||
        this.address() ||
        this.action() ||
        this.category() ||
        this.repository() ||
        this.resourceType() ||
        this.resourceId() ||
        this.outcome() ||
        this.range()
      ),
  );
  /**
   * The drawer's filters in the URL as the head's chips (Q-UI-422), a custom time range among them; the horizon stands in its control
   * and the search's person, token and address in the search's field.
   */
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const out: ListChip[] = [];
    if (this.range() === 'custom') out.push({ key: 'range', label: $localize`:@@audit.filter.range:Time range`, value: this.rangeText('custom') });
    const action = this.action();
    if (action) out.push({ key: 'action', label: $localize`:@@audit.col.action:Action`, value: this.actionLabel(action) });
    const category = this.category();
    if (category) out.push({ key: 'category', label: $localize`:@@audit.filter.category:Category`, value: this.categoryText(category) });
    const repository = this.repository();
    if (repository) out.push({ key: 'repository', label: $localize`:@@audit.filter.repository:Repository`, value: repository });
    const resourceType = this.resourceType();
    if (resourceType) out.push({ key: 'resourceType', label: $localize`:@@audit.filter.resource-type:Resource kind`, value: resourceType });
    const resourceId = this.resourceId();
    if (resourceId) out.push({ key: 'resourceId', label: $localize`:@@audit.filter.resource-id:Resource ID`, value: resourceId });
    const outcome = this.outcome();
    if (outcome) out.push({ key: 'outcome', label: $localize`:@@audit.col.outcome:Outcome`, value: this.outcomeText(outcome) });
    if (this.group()) out.push({ key: 'group', label: $localize`:@@audit.filter.group:Events of`, value: this.groupName() });
    return out;
  });

  /** The name of the row whose events are listed: its unit as its first event names it, its ID until that is read. */
  protected readonly groupName = computed(() => {
    const first = this.list.items()[0]?.event;
    const d = (first?.details ?? {}) as Record<string, unknown>;
    const name = typeof d['package'] === 'string' ? d['package'] : typeof d['unit'] === 'string' ? d['unit'] : null;
    if (!name) return this.group() ?? '';
    return first && typeof d['version'] === 'string' ? `${name} ${this.versionWords(first, d['version']).text}` : name;
  });
  /** The exports of the filter, or of the one row whose events the list shows (R-OPS-055). */
  protected readonly csvUrl = computed(() => this.exportUrl('csv'));
  protected readonly jsonlUrl = computed(() => this.exportUrl('jsonl'));

  private exportUrl(format: ExportFormat): string {
    const group = this.group();
    return group ? this.api.rowExportUrl(group, format) : this.api.exportUrl(this.filters(), format);
  }

  protected readonly selected = resource({
    params: () => this.event() ?? null,
    loader: async ({ params }) => {
      if (params === null) return null;
      return this.list.items().find((r) => r.event.id === params)?.event ?? (await this.api.event(params));
    },
  });
  protected readonly selectedFailure = failureOf(this.selected);
  protected readonly details = computed(() => valueOf(this.selected)?.details ?? {});
  /** What the identity provider answered a failed sign-in, none for every other event. */
  protected readonly providerFacts = computed(() => providerFacts(this.details() as Record<string, unknown>));
  /** The fingerprint an event keeps in its details (an Ollama key's, R-UI-283): a detail of its resource, behind its button. */
  protected readonly fingerprint = computed(() => {
    const f = (this.details() as Record<string, unknown>)['fingerprint'];
    return typeof f === 'string' && f !== '' ? f : null;
  });

  constructor() {
    effect(() => {
      const filters = this.filters();
      const group = this.group();
      // A preset moves with the clock; the explicit refresh and a filter change reload.
      untracked(() => void this.list.start(this.fetcher(filters, group), AUDIT_PAGE_SIZE));
    });
    // The strip asks the same question as the list: a new one shows the spinner, never the strip of the one before (R-UI-217).
    effect(() => {
      const filters = this.filters();
      untracked(() => {
        this.strip.set(null);
        void this.readStrip(filters);
      });
    });
    // A row's repository is read once for its format, the address of its packages' pages (R-UI-037).
    effect(() => {
      for (const r of this.list.items()) {
        if (r.event.repository) untracked(() => this.wantFormat(r.event.repository!));
      }
    });
    // The token of the search's chip by its description, read where the search did not name it (a link, a reload).
    effect(() => {
      const id = this.token();
      if (id && !untracked(() => this.known().has(`token:${id}`))) untracked(() => void this.readToken(id));
    });
    // New events arrive all the time: the rows shown are read again every half minute with the range moved to now, in place, so an
    // open event, an opened row, the scroll and the filters stay, and a download that goes on grows in its row (R-UI-213). A
    // custom range with an end stays where it is.
    live({
      reload: async () => {
        const filters = untracked(() => this.filtersAt(Date.now()));
        await Promise.all([this.list.refresh(this.fetcher(filters, untracked(() => this.group()))), this.stripDue() ? this.readStrip(filters) : null]);
      },
      every: () => LIVE_SLOW_MS,
    });
    effect(() => this.restage());
    // An event opened from the list takes the focus, so the page brings it into view where it stands above the log (Q-UI-997). It
    // is given after the render, once the event beside the log sticks where it fits (`quaderStickyWhenFits`, R-UI-215): the focus
    // finds it in view there and the page stays at the row.
    afterRenderEffect(() => {
      const heading = this.eventHeading();
      if (heading && this.focusEvent) {
        this.focusEvent = false;
        heading.nativeElement.focus();
      }
    });
  }

  /**
   * The rows of the filter (R-OPS-055); with a row of several events, that row's events, oldest first, each a row of its own: the
   * whole of what its opened row lists ten of (R-UI-215).
   */
  private fetcher(filters: AuditFilters, group: string | undefined): PageFetcher<AuditRow> {
    if (!group) return this.api.rows(filters);
    const events = this.api.rowEvents(group);
    return async (cursor, limit) => {
      const page = await events(cursor, limit);
      return { items: page.items.map((event) => ({ event, group: null })), nextCursor: page.nextCursor };
    };
  }

  protected isOpen(id: string): boolean {
    return this.opened().has(id);
  }

  protected toggle(id: string): void {
    this.opened.update((s) => {
      const next = new Set(s);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }

  protected openLabel(r: AuditRow & { group: AuditGroup }): string {
    const s = groupSubject(r.group, this.formatOf(r.event));
    return $localize`:@@audit.group.open:Show the items: ${this.act(r.group)}:act: ${s.title}:subject:`;
  }

  protected readonly subject = groupSubject;
  protected readonly took = groupTook;
  protected readonly size = groupSize;
  protected readonly isFile = isFileItem;
  protected act(g: AuditGroup): string {
    return actLabel(g.act);
  }
  protected readonly pathHashes = auditPathHashes;
  protected readonly checksumsOf = checksumsOf;
  protected readonly digestFact = digestFact;
  protected readonly fingerprintFact = fingerprintFact;
  protected readonly fingerprintsOf = fingerprintsOf;
  protected readonly itemsCaption = $localize`:@@audit.group.items-caption:The first items of the row, in the order they were written`;
  protected readonly itemColumns: readonly TableColumn[] = [
    { id: 'time', label: $localize`:@@audit.col.time:Time` },
    { id: 'item', label: $localize`:@@audit.download.col.item:Item` },
    { id: 'size', label: $localize`:@@audit.download.col.size:Size`, numeric: true },
  ];

  /** The rows of the log that begin a group of several events, with their group (a type guard for the template). */
  protected groupOf(r: AuditRow): (AuditRow & { group: AuditGroup }) | null {
    return r.group ? (r as AuditRow & { group: AuditGroup }) : null;
  }

  /** A path of an event as the log names it (R-UI-283): a file a layout names by a hash by what it is of. */
  protected pathText(e: AuditEvent, path: string): string {
    return storedPathWords(path, this.formatOf(e));
  }

  /** The hashes of a file of an opened row: its own, and those of the commit or the revision it lies in. */
  protected fileHashes(e: AuditEvent, path: string, sha256: string): readonly HashFact[] {
    return [sha256Fact(sha256), ...pathHashes(path, this.formatOf(e))];
  }

  /** A version of an event in the log's words, and the hash it is written as. */
  protected versionWords(e: AuditEvent, version: string): VersionWords {
    return auditVersion(version, this.formatOf(e));
  }

  /** Whether an identifier is a digest: `sha256:` and 64 hex digits, or the 64 hex digits alone. */
  protected isDigest(id: string): boolean {
    return /^(?:sha256:)?[0-9a-f]{64}$/.test(id);
  }

  private readonly eventHeading = viewChild<ElementRef<HTMLElement>>('eventHeading');
  /** An event was opened from the list: its heading takes the focus once it is shown. */
  private focusEvent = false;

  /** The drawer's values back to the ones in the URL: after a change of the URL, and when the drawer closes without **Apply**. */
  protected restage(): void {
    this.draft.set({
      action: this.action() ?? '',
      category: this.category() ?? '',
      repository: this.repository() ?? '',
      resourceType: this.resourceType() ?? '',
      resourceId: this.resourceId() ?? '',
      outcome: this.outcome() ?? '',
      from: this.from() ?? '',
      to: this.to() ?? '',
    });
  }

  protected setDraft(name: string, value: string): void {
    this.draft.update((d) => ({ ...d, [name]: value }));
  }

  protected apply(): void {
    const d = this.draft();
    // A range typed in the drawer is the custom range; without one the horizon stays.
    const custom = !!(d['from'] || d['to']);
    this.now.set(Date.now());
    void this.router.navigate([], {
      queryParams: {
        range: custom ? 'custom' : this.range() === 'custom' ? null : (this.range() ?? null),
        from: custom ? d['from'] || null : null,
        to: custom ? d['to'] || null : null,
        action: d['action']?.trim() || null,
        category: d['category'] || null,
        repository: d['repository']?.trim() || null,
        resourceType: d['resourceType']?.trim() || null,
        resourceId: d['resourceId']?.trim() || null,
        outcome: d['outcome'] || null,
        event: null,
        group: null,
      },
      queryParamsHandling: 'merge',
    });
  }

  /** The horizon of the log and its strip (R-UI-037): a preset, which ends a custom range. */
  protected setHorizon(h: string): void {
    this.now.set(Date.now());
    void this.router.navigate([], {
      queryParams: { range: h === DEFAULT_HORIZON ? null : h, from: null, to: null, event: null },
      queryParamsHandling: 'merge',
    });
  }

  protected horizonWord(h: string): string {
    switch (h) {
      case '24h':
        return $localize`:@@storage.period.24h:24\u00a0h`;
      case '7d':
        return $localize`:@@storage.period.7d:7\u00a0d`;
      case '30d':
        return $localize`:@@storage.period.30d:30\u00a0d`;
      case '90d':
        return $localize`:@@storage.period.90d:90\u00a0d`;
    }
    return $localize`:@@storage.period.1y:1\u00a0year`;
  }

  protected horizonTitle(h: string): string {
    switch (h) {
      case '24h':
        return $localize`:@@audit.horizon.24h:Events of the last 24\u00a0hours`;
      case '7d':
        return $localize`:@@audit.horizon.7d:Events of the last 7\u00a0days`;
      case '30d':
        return $localize`:@@audit.horizon.30d:Events of the last 30\u00a0days`;
      case '90d':
        return $localize`:@@audit.horizon.90d:Events of the last 90\u00a0days`;
    }
    return $localize`:@@audit.horizon.1y:Events of the last year`;
  }
  protected readonly horizonLabel = $localize`:@@audit.horizon.label:Time range`;

  // ---- The search (R-UI-037): who acted, with which token, from which address --------------------------------------------------

  /** The kinds of the server's matches the reader may ask for: people and accounts with identities:read, tokens with tokens:read. */
  protected readonly searchKinds = computed<readonly SuggestionKind[]>(() => [
    ...(this.session.has('identities:read') ? (['user', 'service_account'] as const) : []),
    ...(this.session.has('tokens:read') ? (['token'] as const) : []),
  ]);
  /** What the search learned of a value it chose or read, by `<kind>:<value>`, so a chip names a person, not only its username. */
  private readonly known = signal<ReadonlyMap<string, SearchChoice>>(new Map());

  /** The search's chips from the address: the actor, the token and the address, each named as the search named it. */
  protected readonly searchChips = computed<readonly SearchChoice[]>(() => {
    const out: SearchChoice[] = [];
    const named = (kind: SearchKind, value: string | undefined, icon: string): void => {
      if (value) out.push(this.known().get(`${kind}:${value}`) ?? { kind, value, label: value, under: '', icon });
    };
    named('actor', this.actor(), 'person');
    named('token', this.token(), 'key');
    named('address', this.address(), 'router');
    return out;
  });

  protected choose(c: SearchChoice): void {
    this.known.update((m) => new Map(m).set(`${c.kind}:${c.value}`, c));
    this.now.set(Date.now());
    void this.router.navigate([], { queryParams: { [c.kind]: c.value, event: null, group: null }, queryParamsHandling: 'merge' });
  }

  protected unchoose(kind: SearchKind): void {
    this.now.set(Date.now());
    void this.router.navigate([], { queryParams: { [kind]: null, event: null }, queryParamsHandling: 'merge' });
  }

  /** A token's description and owner for its chip; its ID where the token is gone or out of reach. */
  private async readToken(id: string): Promise<void> {
    try {
      const t = await this.tokens.get(id);
      const state = t.state === 'active' ? '' : ` · ${tokenStateWord(t.state)}`;
      const choice: SearchChoice = { kind: 'token', value: id, label: t.description || t.hint, under: `${t.hint} · ${t.owner.name}${state}` };
      this.known.update((m) => new Map(m).set(`token:${id}`, choice));
    } catch {
      // The chip keeps the ID.
    }
  }

  // ---- The strip (R-UI-037) -------------------------------------------------------------------------------------------------------

  /** The counts of the list's question; null while a new question is read. */
  protected readonly strip = signal<AuditTimeline | null>(null);
  /**
   * Why the counts are missing: `timeout` where the database did not count them within the request's bound (a long range of every
   * event; the search or a shorter range counts fewer), `refused` where the server refused the question as it was asked (a filter of
   * the address it does not take, `?outcome=maybe`), which no read again changes (R-UI-216), `failed` for any other failure.
   */
  protected readonly stripFailed = signal<'timeout' | 'refused' | 'failed' | null>(null);
  private stripGeneration = 0;
  private stripReadAt = 0;

  /**
   * Whether the live cycle reads the strip again: with the list every 30 s while a cell is an hour or shorter, every 5 minutes for
   * longer cells, whose counts a minute barely moves and whose count reads many events (R-UI-213).
   */
  private stripDue(): boolean {
    const cell = untracked(() => this.strip()?.cellSeconds ?? 0);
    return Date.now() - this.stripReadAt >= (cell <= 3_600 ? LIVE_SLOW_MS : 5 * 60_000);
  }

  /** Reads the strip of a question; an answer of an older question is dropped. A failure keeps the list and says so in place. */
  private async readStrip(filters: AuditFilters): Promise<void> {
    const generation = ++this.stripGeneration;
    this.stripReadAt = Date.now();
    try {
      const t = await this.api.timeline(filters);
      if (generation !== this.stripGeneration) return;
      this.strip.set(t);
      this.stripFailed.set(null);
    } catch (e) {
      if (generation !== this.stripGeneration) return;
      this.stripFailed.set(!(e instanceof ApiError) ? 'failed' : e.code === 'database_timeout' ? 'timeout' : refusedAsAsked(e) ? 'refused' : 'failed');
    }
  }

  // ---- The targets (R-UI-037) -----------------------------------------------------------------------------------------------------

  /** The format of each repository a row names, by `<project>/<key>`: undefined until read, null where it cannot be read. */
  private readonly formats = signal<ReadonlyMap<string, string | null>>(new Map());
  private formatsReadAt = 0;

  /**
   * The formats of the repositories the reader may see, read in one list (`AdminRepositories.listAll`: a registry of `upstream` that is
   * off as well, which the main area's list leaves out, Q-UI-2396) when a row names a repository the
   * screen does not know yet, at most once a minute: a repository that is gone has none, and its name stays text.
   */
  private wantFormat(ref: string): void {
    if (this.formats().has(ref) || Date.now() - this.formatsReadAt < 60_000) return;
    this.formatsReadAt = Date.now();
    void this.repositories.listAll().then(
      (all) => this.formats.set(new Map(all.map((r) => [`${r.project}/${r.key}`, r.format]))),
      () => undefined,
    );
  }

  /** The format of an event's repository; null while it is not read, and where it cannot be read. */
  protected formatOf(e: AuditEvent): string | null {
    return e.repository ? (this.formats().get(e.repository) ?? null) : null;
  }

  /** A row's target, part by part, each with its page where it has one (`audit-target.ts`). */
  protected targetOf(r: AuditRow): Target {
    const e = r.event;
    const format = this.formatOf(e);
    const rule = format ? this.namespaces.of(format) : null;
    return r.group ? groupTarget(e, r.group, format, rule, groupSubject(r.group, format)) : eventTarget(e, format, rule);
  }

  protected readonly newTab = $localize`:@@pkg.meta.new-tab:(opens in a new tab)`;

  /** The row's **Details**: its event in the panel, in the same tab, the search and the filters kept in the address. */
  protected detailsLabel(r: AuditRow): string {
    return $localize`:@@audit.details.label:Details of the event of ${r.event.occurredAt}:time:`;
  }

  protected removeChip(chip: ListChip): void {
    this.now.set(Date.now());
    const change: Record<string, null> = { [chip.key]: null, event: null };
    if (chip.key === 'range') Object.assign(change, { from: null, to: null });
    void this.router.navigate([], { queryParams: change, queryParamsHandling: 'merge' });
  }

  /** A time range's words: the preset's, or the custom bounds as typed. */
  private rangeText(range: string): string {
    switch (range) {
      case 'custom':
        return `${this.from() ?? '…'} – ${this.to() ?? '…'}`;
      default:
        return range;
    }
  }

  protected clear(): void {
    this.now.set(Date.now());
    void this.router.navigate([], {
      queryParams: {
        range: null,
        from: null,
        to: null,
        actor: null,
        token: null,
        address: null,
        action: null,
        category: null,
        repository: null,
        resourceType: null,
        resourceId: null,
        outcome: null,
        event: null,
        group: null,
      },
      queryParamsHandling: 'merge',
    });
  }

  protected refresh(): void {
    this.now.set(Date.now());
  }

  protected toggleUtc(utc: boolean): void {
    void this.router.navigate([], {
      queryParams: { utc: utc ? '1' : null },
      queryParamsHandling: 'merge',
    });
  }

  protected open(id: string): void {
    // An event already shown keeps its heading: it takes the focus at once; a first one when it is shown.
    const shown = this.eventHeading();
    this.focusEvent = !shown;
    void this.router.navigate([], { queryParams: { event: id }, queryParamsHandling: 'merge' }).then(() => shown?.nativeElement.focus());
  }

  /** A row's **Details** was followed: the event's heading takes the focus once the panel shows it (Q-UI-997). */
  protected opening(): void {
    const shown = this.eventHeading();
    this.focusEvent = !shown;
    if (shown) setTimeout(() => shown.nativeElement.focus());
  }

  /**
   * Closes the event and gives the focus back to the row it was opened from, so a reader who opened it far down the log goes on
   * from there (R-UI-215, Q-UI-1112): the page scrolls, and the row is where the focus brings the view.
   */
  protected close(): void {
    const opener = this.host.querySelector<HTMLElement>('.table-pane :is(a.details-link, button.link)[aria-current="true"]');
    void this.router.navigate([], { queryParams: { event: null }, queryParamsHandling: 'merge' }).then(() => {
      if (opener?.isConnected) opener.focus();
    });
  }
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  protected actionLabel = auditActionLabel;
  protected categoryText = categoryLabel;
  protected outcomeText = outcomeLabel;

  protected actorName(e: AuditEvent): string {
    // The local administrator in the screen's language (R-AUTH-014); its username stays in the event.
    if (e.actor.type === 'breakglass') return localAdministratorName();
    return e.actor.name ?? e.actor.id ?? e.actor.type;
  }

  /** A named actor in the pieces after which its name breaks (R-UI-171): plain text, so its hyphens stay places to break too. */
  protected actorParts(e: AuditEvent): string[] {
    return breakParts(this.actorName(e), IDENTITY_MARKS);
  }

  /** The admin screen of the actor, where one exists. */
  protected actorLink(e: AuditEvent): string[] | null {
    const name = e.actor.name;
    if (!name) return null;
    if (e.actor.type === 'user') return ['/admin/users', name];
    // A project's account is named `<project>/<name>` (R-AUTHZ-026) and lives in the project (Q-UI-129).
    if (e.actor.type === 'service_account') return serviceAccountCommands(name);
    return null;
  }

  /** The repository's own screen in its project. */
  protected repositoryLink(repository: string): string[] {
    const [project = '', key = ''] = repository.split('/');
    return ['/projects', project, 'repositories', key];
  }

  /** The page of the item in its repository's files, inside the project of the repository (Q-UI-510). */
  protected fileLink(repository: string, path: string): string[] {
    return filesCommands(repository, path.split('/'));
  }

  /**
   * An action's key in its parts, each with its dot or underscore, so it breaks after one of them and never inside a word (Q-UI-567):
   * `bastion.data_key.handed` broke as "bastion.data_key.hande" / "d" in a narrow event.
   */
  protected keyParts(action: string): string[] {
    return breakParts(action, KEY_MARKS);
  }

  /** The name of an action in the row: its name, or its key in parts where the action has no name of its own. */
  protected labelParts(action: string): string[] {
    const label = this.actionLabel(action);
    return label === action ? this.keyParts(action) : [label];
  }

  protected readonly copyId = $localize`:@@audit.copy-id:Copy the event ID`;
  protected readonly copyTrace = $localize`:@@audit.copy-trace:Copy the trace ID`;
  protected readonly addressMarks = ADDRESS_MARKS;
  /** A package's or a repository's name breaks after a slash, a dot or an at sign, never inside a word (R-UI-171). */
  protected readonly nameMarks = IDENTITY_MARKS;
  /** An item's path breaks after its slashes and after the algorithm of a digest. */
  protected readonly pathMarks = '/:';
  protected readonly copyDetails = $localize`:@@audit.copy-details:Copy the details`;
  protected readonly copyResource = $localize`:@@audit.copy-resource:Copy the resource ID`;
  /** The known kinds of a resource, the suggestions of the filter's field. */
  protected readonly resourceKinds = RESOURCE_KINDS;
}

/** A `datetime-local` value in the browser's zone as an RFC 3339 instant; the fallback for an empty or bad value. */
function toIso(value: string | undefined, fallback: string): string {
  if (!value) return fallback;
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? fallback : d.toISOString();
}
