import { formatNumber } from '@angular/common';
import { Component, DestroyRef, LOCALE_ID, computed, inject, input, linkedSignal, resource, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { ApiError } from '../../api/problem';
import { describeProblem } from '../../core/http/problem-messages';
import { RepositoriesApi } from '../../api/repositories-api';
import { UpstreamApi, UpstreamRepository, UpstreamVisibilityLevel } from '../../api/upstream-api';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { FormatIconView, FormatMark } from '../../shared/format-icon';
import { asApiError, valueOf, readAgainWhileFailed } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { ListHead } from '../../shared/ui/list-head';
import { Figure, FigureText, NamedCount } from '../../shared/ui/figure';
import { NoValue } from '../../shared/ui/no-value';
import { PageHeader } from '../../shared/ui/page-header';
import { Switch } from '../../shared/ui/switch';
import { VisibilityIcon, installationReasons, levelName } from '../../shared/ui/visibility-level';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { RegistryPresets } from './registry-presets';
import { UpstreamActions, switchedOnAlone } from './upstream-actions';
import { ProviderTermsNote } from '../repositories/upstream/provider-terms';
import { UpstreamStatus } from './upstream-status';
import {
  cardStatus,
  cardsOnCount,
  clientsSwitchLabel,
  clientsWord,
  inUseBadge,
  levelOptions,
  offListedHint,
  offStoredHint,
  onOffWord,
  privateRowNote,
  retiredWord,
  rowNotes,
  statusHelp,
  switchLabel,
} from './upstream-words';
import { Busy } from '../../shared/ui/busy';
import { formatSize } from '../packages/format-size';
import { AgentForms, lacks, openWhen } from '../../shared/agent-fill';

/** One group of the list: a format and its well-known repositories, in catalog order. */
interface FormatGroup {
  readonly format: string;
  readonly rows: readonly UpstreamRepository[];
}

/** The answer of a write in place of the row it changed, the others as they are. */
function replaced(items: readonly UpstreamRepository[], next: readonly UpstreamRepository[]): UpstreamRepository[] {
  const byKey = new Map(next.map((r) => [r.key, r] as const));
  return items.map((r) => byKey.get(r.key) ?? r);
}

/**
 * **Upstream registries** of the admin area (R-UI-187, Q-UI-830, the owner's page of 2026-11-20): every well-known repository of
 * the built-in project `upstream` in one list grouped by format in catalog order (`listUpstreamRepositories`), each row with its
 * switch, its level, its status as symbols (the owner, 2026-12-03), the number of virtual repositories that list it and the gross size its
 * cache holds (`storedBytes`, R-STOR-049), the registry's name taking the room the others leave at the end of the row, and the system repositories under **System repositories**
 * (Q-UI-834, named as on the project's page by Q-UI-900). **Switch all on** and **Set visibility of all** are the header's actions; a switch and a level are saved at once,
 * with the questions of `UpstreamActions`. A reader (`repositories:read-config` without `repositories:write-config`) sees the
 * words, no control. The search filters by display name and key in the browser: the list is the catalog's and not paged. The list is
 * live (R-UI-213): a switch, a membership or a cache another administrator or a client changes shows within `LIVE_SLOW_MS`.
 * Where the table would stack, the registries stand as cards, as many to a line as fit (Q-UI-2271): the table's own measurement
 * decides (`stackedElsewhere`), and the cards hold the same controls and the status in words.
 */
@Component({
  selector: 'quader-upstream-registries',
  imports: [
    Busy,
    DataTable,
    ErrorNotice,
    ProviderTermsNote,
    FormatIconView,
    FigureText,
    FormatMark,
    DistributionMark,
    ListHead,
    NoValue,
    PageHeader,
    RegistryPresets,
    RouterLink,
    Switch,
    UpstreamStatus,
    VisibilityIcon,
  ],
  template: `
    <quader-page-header [heading]="heading" [counts]="counts()" [description]="description">
      @if (canWrite()) {
        <button quaderBusy actions class="btn btn-default" type="button" [disabled]="bulkBusy() || items() === null" (click)="setAll()" i18n="@@wellknown.set-all">
          Set visibility of all
        </button>
      }
      @if (canWrite()) {
        <button quaderBusy
          actions
          class="btn btn-confirm"
          type="button"
          [disabled]="bulkBusy() || offRows().length === 0"
          [attr.aria-describedby]="allOn() || onlyAloneOff() ? 'upstream-all-on' : null"
          (click)="switchAllOn()"
          i18n="@@wellknown.all-on"
        >
          Switch all on
        </button>
      }
    </quader-page-header>
    @if (canWrite() && allOn()) {
      <p id="upstream-all-on" class="hint all-on" i18n="@@wellknown.all-on.none">Every registry is on.</p>
    } @else if (canWrite() && onlyAloneOff()) {
      <p id="upstream-all-on" class="hint all-on" i18n="@@wellknown.all-on.only-alone">
        The registries that are off carry their provider's terms or hold old releases: each is switched on in its row.
      </p>
    }

    @if (actionError(); as e) {
      <quader-error-notice [error]="e" />
    }

    <quader-list-head [searchLabel]="searchLabel" [search]="search()" (searchChange)="find($event)" [filters]="false" />

    <!-- Where the table would stack, the registries stand as cards below it (Q-UI-2271): the table keeps its rows for its own
         measurement and shows no frame while stacked (stackedElsewhere), and the cards show by the same class, so the two never
         stand together and nothing measures twice. -->
    <quader-data-table
      class="registries"
      [stackedElsewhere]="true"
      [caption]="heading"
      [columns]="columns()"
      [loaded]="items() !== null"
      [loading]="items() === null && !loadError()"
      loadingText="Loading the registries."
      i18n-loadingText="@@registries.loading"
      [error]="loadError()"
      (retry)="load()"
      [empty]="groups().length === 0"
      [emptyText]="search() ? noMatch : noRegistry"
    >
      @for (g of groups(); track g.format) {
        <!-- The group's head: the format's icon and its name (R-UI-145), across the row. -->
        <tr class="group-row">
          <th scope="rowgroup" [attr.colspan]="columns().length">
            <span class="format-name"><quader-format-icon [format]="g.format" /><span translate="no">{{ formatLabel(g.format) }}</span></span>
          </th>
        </tr>
        @for (r of g.rows; track r.key) {
          <tr>
            <th scope="row">
              <span class="icon-name-text">
                <a [routerLink]="[r.key]" translate="no">{{ r.displayName }}</a>
                <!-- The mark of the terms of the registry's provider, where it attaches any, on the name's line (R-REPO-062, Q-UI-2322):
                     its note on hover, its link to the terms; switching on asks to confirm them. -->
                @if (r.terms; as terms) {
                  <quader-provider-terms [terms]="terms" />
                }
                <span class="secondary" translate="no">{{ r.name }}</span>
                @for (note of notes(r); track note) {
                  <span class="secondary">{{ note }}</span>
                }
                <!-- The note of a private registry that is on stands with the row's other notes, so that the level's cell holds its
                     control alone and its line is the row's (R-UI-176, Q-UI-839). -->
                @if (r.visibility === 'private' && r.state === 'active') {
                  <span class="secondary">{{ privateNote }}</span>
                }
              </span>
            </th>
            <!-- The switch says on and off; nothing beside it changes the column's width (the owner, 2026-12-03). A retired
                 registry has no switch: its word stands in its place. -->
            <td class="state-cell end">
              @if (retired(r); as w) {
                <span class="word">{{ w }}</span>
              } @else if (canWrite()) {
                <quader-switch
                  [checked]="r.state === 'active'"
                  [label]="switchName(r)"
                  [busy]="busy().has(r.key)"
                  (checkedChange)="toggle(r, $event)"
                />
              } @else {
                <span class="word">{{ word(r) }}</span>
              }
            </td>
            <td class="level-cell end">
              @if (canWrite() && r.state !== 'retired') {
                <!-- The level's icon and its select as one control, the icon on the select's middle in a row and in a block. -->
                <span class="level-control">
                <quader-visibility-icon [level]="r.visibility" subject="upstream" />
                <select
                  class="select-input level-select"
                  [attr.aria-label]="levelLabel(r)"
                  [attr.aria-invalid]="levelErrors().get(r.key) ? 'true' : null"
                  [attr.aria-describedby]="levelErrors().get(r.key) ? 'level-error-' + r.key : null"
                  [disabled]="busy().has(r.key)"
                  (change)="setLevel(r, $any($event.target))"
                >
                  @for (o of levels; track o.value) {
                    <option [value]="o.value" [selected]="o.value === r.visibility" [disabled]="!!reasons()[o.value] && o.value !== r.visibility">
                      {{ o.label }}
                    </option>
                  }
                </select>
                </span>
              } @else {
                <quader-visibility-icon [level]="r.visibility" subject="upstream" />{{ levelText(r.visibility) }}
              }
              @if (levelErrors().get(r.key); as message) {
                <span class="field-error" role="alert" [id]="'level-error-' + r.key">{{ message }}</span>
              }
            </td>
            <!-- The status as symbols, each explained on hover and focus: the Bastion's tower, the virtual repositories that get nothing
                 while it is off, the cache that still takes storage while it is off (the owner, 2026-12-03). The dash where none applies,
                 as every cell without a value (R-UI-146). -->
            <td class="status-cell end">
              @if (hasStatus(r)) {
                <quader-upstream-status [registry]="r" />
              } @else {
                <quader-no-value />
              }
            </td>
            <td class="num">
              @if (r.listedBy > 0) {
                {{ r.listedBy }}
              } @else {
                <quader-no-value />
              }
            </td>
            <!-- The gross size of what the registry's cache holds, the figure and the form of every list of repositories (R-UI-020,
                 R-STOR-049; the owner, 2026-12-03): the exact bytes its title. -->
            <td class="num" [attr.title]="exactBytes(r.storedBytes)">{{ size(r.storedBytes) }}</td>
            <td class="actions">
              <a class="btn btn-tertiary" [routerLink]="[r.key]"
                ><ng-container i18n="@@wellknown.details">Details</ng-container
                ><span class="visually-hidden" translate="no">&ngsp;{{ r.displayName }}</span></a
              >
            </td>
          </tr>
        }
      }
    </quader-data-table>
    <div class="registry-cards listed-links">
      @for (g of groups(); track g.format) {
        <section class="card-group">
          <!-- bare-number: the group's count says its words ("2 of 5 on"). -->
          <h2 class="card-group-head" [id]="'registry-cards-' + g.format">
            <quader-format-icon [format]="g.format" /><span translate="no">{{ formatLabel(g.format) }}</span
            ><span class="group-count">{{ onCount(g) }}</span>
          </h2>
          <ul class="cards" role="list" [attr.aria-labelledby]="'registry-cards-' + g.format">
            @for (r of g.rows; track r.key) {
              <li class="registry-card">
                <div class="card-head">
                  <!-- The name is the link to the registry's page; a card has no Details, which names the same page (Q-UI-2271). -->
                  <span class="card-name">
                    <span class="card-title">
                      <a [routerLink]="[r.key]" translate="no">{{ r.displayName }}</a>
                      @if (r.terms; as terms) {
                        <quader-provider-terms [terms]="terms" />
                      }
                    </span>
                    <span class="secondary" translate="no">{{ r.name }}</span>
                    @for (note of notes(r); track note) {
                      <span class="secondary">{{ note }}</span>
                    }
                    @if (r.visibility === 'private' && r.state === 'active') {
                      <span class="secondary">{{ privateNote }}</span>
                    }
                  </span>
                  @if (retired(r); as w) {
                    <span class="word">{{ w }}</span>
                  } @else if (canWrite()) {
                    <quader-switch
                      [checked]="r.state === 'active'"
                      [label]="switchName(r)"
                      [busy]="busy().has(r.key)"
                      (checkedChange)="toggle(r, $event)"
                    />
                  } @else {
                    <span class="word">{{ word(r) }}</span>
                  }
                </div>
                <div class="card-level">
                  @if (canWrite() && r.state !== 'retired') {
                    <span class="level-control">
                      <quader-visibility-icon [level]="r.visibility" subject="upstream" />
                      <select
                        class="select-input level-select"
                        [attr.aria-label]="levelLabel(r)"
                        [attr.aria-invalid]="levelErrors().get(r.key) ? 'true' : null"
                        [attr.aria-describedby]="levelErrors().get(r.key) ? 'card-level-error-' + r.key : null"
                        [disabled]="busy().has(r.key)"
                        (change)="setLevel(r, $any($event.target))"
                      >
                        @for (o of levels; track o.value) {
                          <option [value]="o.value" [selected]="o.value === r.visibility" [disabled]="!!reasons()[o.value] && o.value !== r.visibility">
                            {{ o.label }}
                          </option>
                        }
                      </select>
                    </span>
                  } @else {
                    <span class="level-word"><quader-visibility-icon [level]="r.visibility" subject="upstream" />{{ levelText(r.visibility) }}</span>
                  }
                  <quader-figure class="card-size" [figure]="cacheSize(r)" />
                </div>
                @if (levelErrors().get(r.key); as message) {
                  <span class="field-error" role="alert" [id]="'card-level-error-' + r.key">{{ message }}</span>
                }
                <!-- The status in words, a line each, only where one applies: the Bastion's tower, the virtual repositories that get
                     nothing while it is off (warn), the cache it still holds while off, with its link to the line Cache where the
                     table's symbol has one, and the virtual repositories that list it while it is on. -->
                @if (cardStatus(r); as s) {
                  <div class="card-status">
                    <quader-distribution-mark [bastions]="r.bastions" />
                    @if (s.listed; as t) {
                      <span class="status-line off-listed" data-testid="card-off-listed"
                        ><span class="material-icons inline" aria-hidden="true">link_off</span>{{ t }}</span
                      >
                    }
                    @if (s.stored; as t) {
                      <span class="status-line" data-testid="card-off-stored"
                        ><span class="material-icons inline" aria-hidden="true">inventory_2</span
                        >@if (canWrite()) {<a [routerLink]="['/admin/upstream', r.key]" fragment="cache">{{ t }}</a>} @else {<span>{{ t }}</span>}</span
                      >
                    }
                    @if (s.used; as t) {
                      <span class="status-line used">{{ t }}</span>
                    }
                  </div>
                }
              </li>
            }
          </ul>
        </section>
      }
    </div>

    <!-- The installation's own registries, offered as buttons in the form of a new remote repository (R-UI-195, Q-UI-906). -->
    <quader-registry-presets [formats]="formatList()" [canWrite]="canWrite()" />

    @if (system().length > 0) {
      <!-- The name of the project's page for the same two, one unit of the catalogue for both (R-UI-193, Q-UI-900). -->
      <h2 class="system-heading" id="upstream-system">{{ systemCaption }}</h2>
      <p class="hint system-hint" i18n="@@wellknown.system.hint">Repositories Quader reads for its own work, which decides their state.</p>
      <quader-data-table class="system" [caption]="systemCaption" [columns]="systemColumns">
        @for (r of system(); track r.key) {
          <!-- Its rows are of several formats and no group heads them: the format's icon leads the row, its name the tooltip
               (R-UI-020). -->
          <tr>
            <th scope="row">
              <span class="icon-name">
                <quader-format-mark [format]="r.format" [name]="formatLabel(r.format)" />
                <span class="icon-name-text">
                  <a [routerLink]="[r.key]" translate="no">{{ r.displayName }}</a>
                  <span class="secondary" translate="no">{{ r.name }}</span>
                  @for (note of notes(r); track note) {
                    <span class="secondary">{{ note }}</span>
                  }
                </span>
              </span>
            </th>
            <td>
              @if (r.inUse) {
                <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span>{{ inUse(r) }}</span>
              } @else {
                <span class="badge">{{ inUse(r) }}</span>
              }
            </td>
            <!-- The one switch of the table: ClamAV definition updates of clamav (R-UI-187, Q-UI-903); the other rows serve no client.
                 Each row says in its cell what holds for it, in words every reader sees, never in the column's help (Q-UI-1500). -->
            <td class="state-cell clients-cell">
              @if (r.clients; as c) {
                @if (canWrite()) {
                  <quader-switch [checked]="c.enabled" [label]="clientsLabel" [describedBy]="'clients-' + r.key" [busy]="busy().has(r.key)" (checkedChange)="toggleClients(r, $event)" />
                } @else {
                  <span class="word">{{ clientsWord(r) }}</span>
                }
                <span class="secondary" [id]="'clients-' + r.key" i18n="@@wellknown.clients.clamav">Serves the definitions to your ClamAV installations.</span>
              } @else {
                <span class="secondary" i18n="@@wellknown.clients.none">Not offered: Quader alone reads it.</span>
              }
            </td>
            <td class="level-cell">
              <quader-visibility-icon [level]="r.visibility" subject="upstream" />{{ levelText(r.visibility) }}
              <quader-distribution-mark [bastions]="r.bastions" />
            </td>
            <td class="actions">
              <a class="btn btn-tertiary" [routerLink]="[r.key]"
                ><ng-container i18n="@@wellknown.details">Details</ng-container
                ><span class="visually-hidden" translate="no">&ngsp;{{ r.displayName }}</span></a
              >
            </td>
          </tr>
        }
      </quader-data-table>
    }
  `,
  styleUrl: './upstream.scss',
})
export class UpstreamRegistries {
  private readonly api = inject(UpstreamApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly actions = inject(UpstreamActions);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);

  /** The search of the address (`?q=`, R-UI-003). */
  readonly q = input<string | undefined>();

  protected readonly heading = $localize`:@@wellknown.heading:Upstream registries`;
  protected readonly description = $localize`:@@wellknown.description:The public registries this installation offers to every project. Each is off until you switch it on.`;
  protected readonly searchLabel = $localize`:@@wellknown.search:Filter registries`;
  protected readonly noRegistry = $localize`:@@wellknown.empty:Quader offers no registry yet.`;
  protected readonly noMatch = $localize`:@@wellknown.empty-filtered:No registry matches.`;
  /** **System repositories**, as the project's page names its section of the same repositories (R-UI-192, Q-UI-900). */
  protected readonly systemCaption = $localize`:@@repo.system.heading:System repositories`;
  protected readonly privateNote = privateRowNote();
  protected readonly levels = levelOptions();
  protected readonly levelText = levelName;
  protected readonly word = onOffWord;
  protected readonly retired = retiredWord;
  protected readonly notes = rowNotes;
  protected readonly switchName = switchLabel;
  protected readonly inUse = inUseBadge;
  protected readonly clientsLabel = clientsSwitchLabel();
  protected readonly clientsWord = clientsWord;
  protected readonly size = formatSize;
  protected readonly cardStatus = cardStatus;
  private readonly locale = inject(LOCALE_ID);
  /** The exact bytes of a size, the title of its cell: "734,003,200 B". */
  /** What a registry's cache holds, on its card, which has no column header (R-UI-300). */
  protected cacheSize(r: UpstreamRepository): Figure {
    const size = this.size(r.storedBytes);
    return { text: size, tip: $localize`:@@wellknown.size.tip:The cache holds ${size}:size: (${this.exactBytes(r.storedBytes)}:bytes:)` };
  }

  protected exactBytes(bytes: number): string {
    return `${formatNumber(bytes, this.locale, '1.0-0')}\u00a0B`;
  }

  protected readonly canWrite = computed(() => this.session.has('repositories:write-config'));
  protected readonly items = signal<readonly UpstreamRepository[] | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly actionError = signal<ApiError | null>(null);
  /** The keys whose write is open: their controls hold. */
  protected readonly busy = signal<ReadonlySet<string>>(new Set());
  protected readonly bulkBusy = signal(false);
  /** The writes this page answered; a live read that a write overtook is dropped. */
  private written = 0;
  /** A refusal of a level, at the row's select (R-UI-187: `public_not_allowed`, `visibility_level_restricted`). */
  protected readonly levelErrors = signal<ReadonlyMap<string, string>>(new Map());

  protected readonly search = linkedSignal(() => this.q() ?? '');
  private readonly formats = resource({ loader: () => this.repositories.formats() });
  /** The catalog's formats, for the section of the installation's registries; empty while they load. */
  protected readonly formatList = computed(() => valueOf(this.formats) ?? []);
  private readonly choices = resource({ loader: () => this.actions.choices() });
  /** The levels the caller may not choose, by level (R-UI-141); a row keeps the level it has. */
  protected readonly reasons = computed(() => installationReasons(valueOf(this.choices) ?? null));

  protected readonly presets = computed(() => (this.items() ?? []).filter((r) => r.kind === 'preset'));
  /**
   * The list's two sizes beside the title, each with its word (Q-UI-2551): the formats that have a registry and the central registries
   * themselves. They count the whole list, whatever the search shows of it; none before it is read.
   */
  protected readonly counts = computed((): readonly NamedCount[] => {
    if (this.items() === null) return [];
    const registries = this.presets().length;
    const formats = new Set(this.presets().map((r) => r.format)).size;
    return [
      { value: formats, noun: formats === 1 ? $localize`:@@wellknown.count.format:format` : $localize`:@@wellknown.count.formats:formats` },
      {
        value: registries,
        noun: registries === 1 ? $localize`:@@wellknown.count.registry:central registry` : $localize`:@@wellknown.count.registries:central registries`,
      },
    ];
  });
  protected readonly system = computed(() => (this.items() ?? []).filter((r) => r.kind === 'system'));
  private readonly off = computed(() => this.presets().filter((r) => r.state === 'not-switched-on' || r.state === 'switched-off'));
  /**
   * The registries **Switch all on** switches on: every one that is off but one that says something when it is switched on
   * ({@link switchedOnAlone}), which the server leaves off.
   */
  protected readonly offRows = computed(() => this.off().filter((r) => !switchedOnAlone(r)));
  /** Nothing is off: **Switch all on** is disabled and says why. */
  protected readonly allOn = computed(() => this.items() !== null && this.off().length === 0);
  /** Only registries that are switched on in their row alone are off: **Switch all on** is disabled and says why. */
  protected readonly onlyAloneOff = computed(() => this.off().length > 0 && this.offRows().length === 0);
  /** The preset repositories that match the search, grouped by format in the list's order (catalog order). */
  protected readonly groups = computed<readonly FormatGroup[]>(() => {
    const q = this.search().trim().toLowerCase();
    const out: { format: string; rows: UpstreamRepository[] }[] = [];
    for (const r of this.presets()) {
      if (q && !r.key.includes(q) && !r.displayName.toLowerCase().includes(q)) continue;
      const group = out.find((g) => g.format === r.format);
      if (group) group.rows.push(r);
      else out.push({ format: r.format, rows: [r] });
    }
    return out;
  });

  /**
   * The registry names it and says what it is (its least width holds "Ubuntu security updates" beside its address) and takes the room
   * the others leave; the state, the level, the status, the count and the size stand at the row's end, never break and are as wide as their
   * values (the owner, 2026-12-03: "Dann lieber die Spalten alle außer Registry rechts ausgerichtet und Registry bekommt den
   * Rest-Platz."); Details is the row's one action (R-UI-163).
   */
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'registry', label: $localize`:@@wellknown.col.registry:Registry`, width: '14rem', prefer: true },
    // Stacked, the switch and its word say the state; "On" before "Off" would say both (R-UI-174).
    { id: 'state', label: $localize`:@@wellknown.col.on:On`, stackLabel: false, end: true },
    { id: 'visibility', label: $localize`:@@projects.col.visibility:Visibility`, end: true },
    { id: 'status', label: $localize`:@@wellknown.col.status:Status`, end: true, help: statusHelp() },
    {
      id: 'listed',
      // As short as the 1 to 3 digits under it (the owner, 2026-12-03: "Aufgenommen von" made the column too wide for its count).
      label: $localize`:@@wellknown.col.virtual:Virtual`,
      numeric: true,
      help: $localize`:@@wellknown.help.listed:The number of virtual repositories, in every project, that list the registry as a member.`,
    },
    {
      id: 'size',
      label: $localize`:@@wellknown.col.size:Size`,
      numeric: true,
      help: $localize`:@@wellknown.help.size:The gross size of what the registry's cache holds: every file in full, also where the store keeps one copy for several.`,
    },
    { id: 'actions', label: $localize`:@@projects.col.actions:Actions`, hideLabel: true },
  ]);
  protected readonly systemColumns: readonly TableColumn[] = [
    { id: 'repository', label: $localize`:@@wellknown.col.repository:Repository`, width: '14rem' },
    { id: 'use', label: $localize`:@@wellknown.col.use:Use` },
    {
      id: 'clients',
      label: $localize`:@@wellknown.col.clients:Clients`,
      // What the column means for every row; what holds for one row is said in its cell (Q-UI-1500).
      help: $localize`:@@wellknown.help.clients:Whether the repository answers clients.`,
    },
    { id: 'visibility', label: $localize`:@@projects.col.visibility:Visibility` },
    { id: 'actions', label: $localize`:@@projects.col.actions:Actions`, hideLabel: true },
  ];

  constructor() {
    // The page's two buttons open their dialog and their question for the assistant; each registry's switch and level stand in its
    // row and act at once (Public and switching off ask first), so the model reads which the user uses (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    const page = (): string | null => {
      if (!this.canWrite()) return lacks('repositories:write-config');
      if (this.items() === null) return 'The list has not been read yet.';
      return this.bulkBusy() ? 'A change of every registry is being saved.' : null;
    };
    forms.registerOpener('setAllUpstreamRepositoriesVisibility', openWhen(() => this.setAll(), page), destroyed);
    forms.registerOpener(
      'switchOnAllUpstreamRepositories',
      openWhen(() => this.switchAllOn(), () => page() ?? (this.allOn() ? 'Every registry is on.' : this.onlyAloneOff() ? "The registries that are off carry their provider's terms or hold old releases: each is switched on in its row." : null)),
      destroyed,
    );
    const row = (what: string) => (): string =>
      this.canWrite() ? `Each registry has its own ${what} in its row, which acts at once: tell the user which row's to use.` : lacks('repositories:write-config');
    forms.registerOpener('setUpstreamRepositoryState', row('switch (switching off asks first while virtual repositories list it, switching on an archive of old releases always)'), destroyed);
    forms.registerOpener('setUpstreamRepositoryVisibility', row('level (Public asks first)'), destroyed);
    forms.registerOpener('setUpstreamRepositoryClients', row('switch for ClamAV installations (it asks first)'), destroyed);
    // A read beside the page's own that failed reads again by itself (R-UI-216).
    readAgainWhileFailed(this.formats, this.choices);
    void this.load();
    // Live (R-UI-213): read again in place while nothing of the page's own is being written, so a read that started before a write
    // never puts back the row the write replaced (`written`).
    live({
      reload: () => this.refresh(),
      every: () => LIVE_SLOW_MS,
      when: () => this.items() !== null && this.busy().size === 0 && !this.bulkBusy(),
    });
  }

  /** Whether a row shows a symbol in its column **Status**: a Bastion distributes it, or it is off and listed or holding a cache. */
  protected hasStatus(r: UpstreamRepository): boolean {
    return r.bastions.length > 0 || offListedHint(r) !== null || offStoredHint(r) !== null;
  }

  /** The live read: the list in place, its answer dropped where a write of this page came in between; a failure is thrown. */
  private async refresh(): Promise<void> {
    const before = this.written;
    const next = await this.api.list();
    if (this.written === before) this.items.set(next);
  }

  /**
   * Reads the registries; the list's Retry (R-UI-216). The failure stays until the answer, so the notice stays in place while it reads
   * again; the formats and the level choices that failed are read with it, so the page that comes back is the page of a fresh load.
   */
  protected async load(): Promise<void> {
    for (const r of [this.formats, this.choices]) if (r.error()) r.reload();
    try {
      this.items.set(await this.api.list());
      this.loadError.set(null);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
  }

  /** The count after a format's head among the cards (Q-UI-2271): how many of the group's registries shown are on. */
  protected onCount(g: FormatGroup): string {
    return cardsOnCount(g.rows.filter((r) => r.state === 'active').length, g.rows.length);
  }

  protected formatLabel(name: string): string {
    return (valueOf(this.formats) ?? []).find((f) => f.name === name)?.displayName ?? name;
  }

  protected levelLabel(r: UpstreamRepository): string {
    return $localize`:@@wellknown.level.label:Visibility of ${r.displayName}:name:`;
  }

  /** The search is the address's `q`, as on every list, so a filtered list can be linked; the list filters in the browser. */
  protected find(text: string): void {
    this.search.set(text);
    void this.router.navigate([], { queryParams: { q: text.trim() || null }, queryParamsHandling: 'merge' });
  }

  protected async toggle(r: UpstreamRepository, on: boolean): Promise<void> {
    this.actionError.set(null);
    await this.hold(r.key, async () => {
      const saved = await this.actions.toggle(r, on);
      if (saved) this.take([saved]);
    });
  }

  /** **ClamAV definition updates** of `clamav` (R-UI-187, Q-UI-903): saved at once, after the question of `UpstreamActions`. */
  protected async toggleClients(r: UpstreamRepository, on: boolean): Promise<void> {
    this.actionError.set(null);
    await this.hold(r.key, async () => {
      const saved = await this.actions.toggleClients(r, on, valueOf(this.choices)?.publicAvailable !== false);
      if (saved) this.take([saved]);
    });
  }

  protected async setLevel(r: UpstreamRepository, select: HTMLSelectElement): Promise<void> {
    const level = select.value as UpstreamVisibilityLevel;
    this.actionError.set(null);
    this.levelErrors.update((m) => {
      const next = new Map(m);
      next.delete(r.key);
      return next;
    });
    await this.hold(r.key, async () => {
      try {
        const saved = await this.actions.setLevel(r, level);
        if (saved) this.take([saved]);
        else select.value = r.visibility;
      } catch (e) {
        select.value = r.visibility;
        const error = asApiError(e);
        if (error.code === 'public_not_allowed' || error.code === 'visibility_level_restricted') {
          this.levelErrors.update((m) => new Map(m).set(r.key, describeProblem(error).text));
        } else {
          throw e;
        }
      }
    });
  }

  protected async switchAllOn(): Promise<void> {
    await this.bulk(async () => {
      const result = await this.actions.switchAllOn(this.offRows());
      if (result) this.take(result.items);
    });
  }

  protected async setAll(): Promise<void> {
    await this.bulk(async () => {
      const result = await this.actions.setAllVisibility();
      if (result) this.take(result.items);
    });
  }

  private take(next: readonly UpstreamRepository[]): void {
    this.written++;
    this.items.update((items) => (items ? replaced(items, next) : items));
  }

  private async hold(key: string, run: () => Promise<void>): Promise<void> {
    if (this.busy().has(key)) return;
    this.busy.update((s) => new Set(s).add(key));
    try {
      await run();
    } catch (e) {
      this.actionError.set(asApiError(e));
    } finally {
      this.busy.update((s) => {
        const next = new Set(s);
        next.delete(key);
        return next;
      });
    }
  }

  private async bulk(run: () => Promise<void>): Promise<void> {
    if (this.bulkBusy()) return;
    this.bulkBusy.set(true);
    this.actionError.set(null);
    try {
      await run();
    } catch (e) {
      this.actionError.set(asApiError(e));
      await this.load();
    } finally {
      this.bulkBusy.set(false);
    }
  }
}
