import { Component, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { ApiError } from '../../api/problem';
import { RepositoriesApi, refOf } from '../../api/repositories-api';
import { FileHit, SearchApi } from '../../api/search-api';
import type { FormatDescriptor } from '../../api/repositories-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { ProjectContext } from '../../core/project-context';
import { filesCommands } from '../../core/project-links';
import { isSystemRepository } from '../../core/upstream-project';
import { MalwareMark, malwareColumn, malwareShown } from '../../shared/malware/malware-mark';
import { PagedResource, readAgainWhileFailed, valueOf } from '../../shared/paged-resource';
import { DataTable, SortableColumn, TableSort } from '../../shared/ui/data-table';
import { FilterCategory, FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { NoValue } from '../../shared/ui/no-value';
import { Loading } from '../../shared/ui/loading';
import { TimeAgo } from '../../shared/ui/time-ago';
import { Tooltip } from '../../shared/ui/tooltip';
import { formatTime } from '../../shared/time-format';
import { ClientCommandMenu } from '../../views/packages/client-command-menu';
import { contentShapeOf } from '../../views/repositories/content-shape';
import { formatSize } from '../packages/format-size';
import { versionCommands } from '../packages/package-links';
import { creatableFormats } from '../repositories/repository-class';
import { iconOf } from '../repositories/content/file-paths';
import {
  FILE_DATE_KEYS,
  FILE_FILTER_KEYS,
  FileDateKey,
  FileFilters,
  NO_FILE_FILTERS,
  fileQuery,
  fileSortOf,
  folderOf,
  isChecksum,
  nameTooLong,
} from './file-search';
import { Segment, highlight } from './highlight';
import { fileTitle } from '../../shared/blob-name';
import { HashDetails, HashFact, fileNameFact, realNameOf, sha256Fact } from '../../shared/ui/hash-details';

/** Rows per page, with **Load more** (R-API-010), as every tab of the results page. */
const PAGE = 25;

/** One chip of a filter that is set, with the change of the address that removes it. */
interface Chip extends ListChip {
  readonly remove: Readonly<Record<string, string | readonly string[] | null>>;
}

/**
 * The tab **Files** of the results page (R-UI-015, R-API-028): every file the caller may list, of every format, found by the top bar's
 * text: a checksum by its content, any other text by its name, ranked as the API ranks it (equal, starts with, a word starts with,
 * holds it, a similar name; Q-API-500). The matched part of a name is bold and a hit by a similar spelling says so. The other filters
 * (path, property, repository, project, format, the dates) stand in the drawer, each a parameter of the address and a chip while it is set; the
 * page has no field of its own (R-UI-098). A row shows the file with its folder and its package's version, where it is, its size, its
 * malware scan, its last change and the folder's act (the clients' commands of a generic file, else its download address). The list
 * reads itself again every 30 s while it is seen (R-UI-213); a search without a name, a checksum or a path asks for one instead of a
 * request the server would refuse with `filter_required`, and an empty answer says what was searched and what finds more.
 */
@Component({
  selector: 'quader-search-files',
  imports: [
    HashDetails,
    ClientCommandMenu,
    DataTable,
    FilterCategory,
    FilterPanel,
    ListHead,
    Loading,
    MalwareMark,
    NoValue,
    RouterLink,
    TimeAgo,
    Tooltip,
  ],
  template: `
    <quader-list-head
      [chips]="chips()"
      (removeChip)="removeChip($event)"
      [(filtersOpen)]="panelOpen"
      [controls]="panel.panelId"
    />
    <quader-filter-panel
      #panel
      [(open)]="panelOpen"
      [activeCount]="chips().length"
      (apply)="applyFilters()"
      (clearAll)="clearFilters()"
      (dismissed)="restage()"
    >
      <label class="field">
        <span class="field-label" i18n="@@search.files.filter.path">Path</span>
        <input
          class="text-input field-w-full"
          type="text"
          autocomplete="off"
          spellcheck="false"
          translate="no"
          placeholder="releases/**/*.tar.gz"
          aria-describedby="search-files-path-hint"
          [value]="staged().pathGlob"
          (input)="stage('pathGlob', $any($event.target).value)"
        />
        <span class="field-hint" id="search-files-path-hint" i18n="@@search.files.filter.path-hint"
          >* within a folder, ** across folders, ? one character.</span
        >
      </label>
      <label class="field">
        <span class="field-label" i18n="@@search.files.filter.property">Property</span>
        <input
          class="text-input field-w-full"
          type="text"
          autocomplete="off"
          spellcheck="false"
          translate="no"
          placeholder="qa.status=passed"
          aria-describedby="search-files-property-hint"
          [value]="staged().property"
          (input)="stage('property', $any($event.target).value)"
        />
        <span class="field-hint" id="search-files-property-hint" i18n="@@search.files.filter.property-hint"
          >A key and one of its values, as key=value.</span
        >
      </label>
      <label class="field">
        <span class="field-label" i18n="@@search.files.filter.project">Project</span>
        <select class="select-input" (change)="stage('project', $any($event.target).value)">
          <option value="" [selected]="!staged().project" i18n="@@search.files.filter.any-project">Every project</option>
          @for (p of projectOptions(); track p.key) {
            <option [value]="p.key" [selected]="staged().project === p.key">{{ p.name }}</option>
          }
        </select>
      </label>
      <quader-filter-category i18n-label="@@search.files.filter.repository" label="Repository">
        @if (repositoriesLoading()) {
          <quader-loading i18n="@@search.files.filter.repository-loading">Loading the repositories.</quader-loading>
        }
        <div class="check-list">
          @for (r of repositoryOptions(); track r) {
            <label class="check-row">
              <input type="checkbox" [checked]="staged().repository.includes(r)" (change)="stageMany('repository', r, $any($event.target).checked)" />
              <span translate="no">{{ r }}</span>
            </label>
          }
        </div>
      </quader-filter-category>
      <quader-filter-category i18n-label="@@search.files.filter.format" label="Format">
        @for (f of formatOptions(); track f.name) {
          <label class="check-row">
            <input type="checkbox" [checked]="staged().format.includes(f.name)" (change)="stageMany('format', f.name, $any($event.target).checked)" />
            <span translate="no">{{ f.displayName || f.name }}</span>
          </label>
        }
      </quader-filter-category>
      @for (range of ranges; track range.label) {
        <quader-filter-category [label]="range.label">
          <div class="date-range">
            <label class="field">
              <span class="field-label" i18n="@@search.files.filter.from">From</span>
              <input class="text-input field-w-bytes" type="date" [value]="staged()[range.from]" (input)="stage(range.from, $any($event.target).value)" />
            </label>
            <label class="field">
              <span class="field-label" i18n="@@search.files.filter.to">To (included)</span>
              <input class="text-input field-w-bytes" type="date" [value]="staged()[range.to]" (input)="stage(range.to, $any($event.target).value)" />
            </label>
          </div>
        </quader-filter-category>
      }
      <label class="field">
        <span class="field-label" i18n="@@search.files.filter.not-downloaded">Not downloaded since</span>
        <input
          class="text-input field-w-bytes"
          type="date"
          [value]="staged().notDownloadedSince"
          (input)="stage('notDownloadedSince', $any($event.target).value)"
        />
      </label>
    </quader-filter-panel>

    <quader-data-table
      class="file-hits"
      [caption]="caption"
      [columns]="columns()"
      [sort]="tableSort()"
      (sortChange)="sortBy($event)"
      [loaded]="!query() || required() || list.loaded()"
      [loading]="list.loading()"
      loadingText="Searching."
      i18n-loadingText="@@search.results.loading"
      [error]="!query() || required() ? null : list.error()"
      [empty]="!query() || required() || list.items().length === 0"
      [emptyText]="emptyText()"
      [hasMore]="!!query() && list.hasMore()"
      (more)="list.more()"
      (retry)="list.more()"
    >
      @if (query() && !required()) {
        <div emptyAction class="file-hits-next">
          @if (filtered()) {
            <button type="button" class="btn btn-default" (click)="clearFilters()" i18n="@@search.files.clear">Clear all filters</button>
          } @else {
            <p class="hint" i18n="@@search.files.empty-hint">
              A file is found by a part of its name of three characters or more, a similar spelling, its checksum (SHA-256, SHA-1, MD5 or
              SHA-512), or its path or a property under Filters.
            </p>
          }
        </div>
      }
      @for (h of list.items(); track h.project + '/' + h.repository + '/' + h.path) {
        @let folder = folderOf(h.path);
        <tr>
          <th scope="row" class="wrap-name">
            <!-- The file's icon on the first line of its name, the name with the match bold and, where it only resembles the text, the
                 mark that says why it is here (Q-API-500); then its folder, size and version. As a repository's row (Q-UI-430). -->
            <span class="icon-name">
              <span class="material-icons hit-icon" aria-hidden="true">{{ fileIcon }}</span>
              <span class="icon-name-text">
                <a class="hit-name" [routerLink]="fileLink(h)" translate="no"
                  ><span class="entry-name">@for (s of segments(h); track $index) {@if (s.match) {<b>{{ s.text }}</b>} @else {{{ s.text }}}}</span></a
                >
                @if (h.match === 'similar') {
                  &ngsp;<span class="badge similar-mark" tabindex="0" [quaderTooltip]="similarTip()">{{ similarText }}</span>
                }
                <!-- Its folder, which the link opens ("show in its folder"), its size, and the version it belongs to, where it belongs to one:
                     the size here, not in a column of its own, keeps the hits a table at 1,024 px with where each is. -->
                <span class="secondary hit-facts" translate="no"
                  ><a class="hit-folder" [routerLink]="folderLink(h)" [attr.aria-label]="folderLabel(h)"
                    ><span class="material-icons" aria-hidden="true">folder</span><span class="hit-folder-text">{{ folder ? folder + '/' : '/' }}</span></a
                  ><span class="hit-size">&ngsp;·&ngsp;{{ size(h.size) }}</span
                  >@if (h.label) {&ngsp;<quader-hash-details [hashes]="realName(h)" [label]="realNameOf(title(h))" />}@if (h.package; as p) {<span class="hit-package"
                      >&ngsp;·&ngsp;<a [routerLink]="versionLink(h)">{{ p.name }}&nbsp;{{ p.version }}</a></span
                    >}</span
                >
              </span>
            </span>
          </th>
          <!-- Where it is, as one string <project>/<repository>, each part a link (R-UI-098); a disabled repository says so after its
               name, as the list of repositories does, which is why the row offers no address (Q-UI-2139). -->
          <td class="where-cell">
            <span class="repository-name" translate="no"
              ><span class="piece"><a [routerLink]="['/projects', h.project]">{{ h.project }}</a>/</span><wbr /><span class="piece"
                ><a [routerLink]="['/projects', h.project, 'repositories', h.repository]">{{ h.repository }}</a></span
              ></span
            >
            @if (h.disabled) {
              <span class="badge disabled-mark" data-testid="hit-disabled" [quaderTooltip]="disabledTip" tabindex="0" i18n="@@repo.badge.disabled">Disabled</span>
            }
          </td>
          <!-- The file's malware scan in one word, its details on demand (R-UI-255), as in its folder. -->
          @if (malware()) {
            <td>
              @if (h.malware; as m) {
                <quader-malware-mark [malware]="m" [digest]="h.sha256" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          <td><quader-time-ago [at]="h.modifiedAt" absolute="title" /></td>
          <td class="actions">
            <!-- Every file downloads by its path, whatever its format (R-API-025): the terminal sign of a list's row (Q-UI-1633) opens its
                 address and the clients' commands that fetch it, the same act in every row; a system repository answers no client and
                 offers none (Q-UI-898), nor does a disabled one, which answers every download 404 (Q-UI-965, Q-UI-2139). -->
            @if (!system(h) && !h.disabled) {
              <quader-client-command-menu
                format="generic"
                [name]="title(h)"
                version=""
                [repository]="h.project + '/' + h.repository"
                [path]="h.path"
                [sha256]="h.sha256"
                [address]="h.downloadUrl"
                [verb]="verb"
                [icon]="true"
              />
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: './search-files.scss',
})
export class SearchFiles {
  private readonly router = inject(Router);
  private readonly api = inject(SearchApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly context = inject(ProjectContext);
  private readonly malwareMarks = inject(MalwareSignaturesStore);

  /** The top bar's text, trimmed. */
  readonly term = input('');
  /** The filters of the address. */
  readonly filters = input<FileFilters>(NO_FILE_FILTERS);
  /** The `sort` of the address. */
  readonly sort = input<string | undefined>();
  /** The formats of the catalog, which the page reads once for every tab. */
  readonly formats = input<readonly FormatDescriptor[]>([]);
  /** A format's name as the catalog says it. */
  readonly formatLabel = input<(name: string) => string>((name) => name);

  protected readonly list = new PagedResource<FileHit>((h) => h.project + '/' + h.repository + '/' + h.path, PAGE);
  protected readonly panelOpen = signal(false);
  protected readonly staged = signal<FileFilters>(NO_FILE_FILTERS);
  /** The drawer was opened, or a repository filter is set: the repositories are read once, for its choices and nothing else. */
  private readonly wantRepositories = signal(false);
  private readonly repositoryList = resource({
    params: () => (this.wantRepositories() ? true : undefined),
    loader: () => this.repositories.listAll(),
  });

  /** The drawer's repositories are on their way (R-UI-217). */
  protected readonly repositoriesLoading = computed(() => this.repositoryList.isLoading());
  protected readonly fileSort = computed(() => fileSortOf(this.sort()));
  /** The search's parameters, or null while nothing selects the files. */
  protected readonly query = computed(() => fileQuery(this.term(), this.filters(), this.fileSort()));
  /** The server asked for a name, a checksum, a property or a selective path (`filter_required`, Q-API-503): an answer, not a failure. */
  protected readonly required = computed(() => filterRequired(this.list.error()));

  protected readonly caption = $localize`:@@search.group.files:Files`;
  protected readonly fileIcon = iconOf('file');
  protected readonly folderOf = folderOf;
  protected readonly verb = contentShapeOf('generic').commandVerb;
  protected readonly disabledTip = $localize`:@@search.files.disabled-tip:The repository is disabled: nobody can download this file until it is enabled again.`;
  protected readonly similarText = $localize`:@@search.files.similar:Similar name`;
  protected readonly similarTip = computed(
    () => $localize`:@@search.files.similar-tip:Found because a word of its name is spelled like “${this.term()}:text:”: one letter missing, too many or another, or two letters swapped.`,
  );

  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list.items()));
  /**
   * A folder's columns (R-UI-010) with where each file is after its name (R-UI-098); the size stands under the name with its folder, so
   * that the hits stay a table at 1,024 px with the side bar pinned.
   */
  protected readonly columns = computed<readonly SortableColumn<'name' | 'modified'>[]>(() => [
    {
      id: 'name',
      label: $localize`:@@repo.content.col.name:Name`,
      width: '10rem',
      prefer: true,
      sortable: true,
      help: $localize`:@@search.col.name.help:Under each name stand the file's folder, its size and the version it belongs to.`,
    },
    { id: 'where', label: $localize`:@@search.col.where:Where`, width: '7rem' },
    ...(this.malware() ? [malwareColumn('file')] : []),
    { id: 'modified', label: $localize`:@@repo.content.col.modified:Last change`, sortable: true },
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true },
  ]);
  protected readonly tableSort = computed<TableSort<'name' | 'modified'> | null>(() => {
    const s = this.fileSort();
    if (s === 'name') return { column: 'name', direction: 'asc' };
    if (s === 'modifiedAt') return { column: 'modified', direction: 'asc' };
    if (s === '-modifiedAt') return { column: 'modified', direction: 'desc' };
    return null;
  });

  protected readonly ranges: readonly { readonly label: string; readonly from: FileDateKey; readonly to: FileDateKey }[] = [
    { label: $localize`:@@search.files.filter.created:Created`, from: 'createdFrom', to: 'createdTo' },
    { label: $localize`:@@search.files.filter.modified:Last change`, from: 'modifiedFrom', to: 'modifiedTo' },
    { label: $localize`:@@search.files.filter.downloaded:Last download`, from: 'lastDownloadedFrom', to: 'lastDownloadedTo' },
  ];

  protected readonly projectOptions = computed(() => {
    const known = this.context.projects().map((p) => ({ key: p.key, name: p.displayName || p.key }));
    const chosen = this.filters().project;
    return chosen && !known.some((p) => p.key === chosen) ? [...known, { key: chosen, name: chosen }] : known;
  });
  /** Every repository the caller reads, and one the address names that is not among them, so that the drawer can take it off. */
  protected readonly repositoryOptions = computed(() => {
    const names = (valueOf(this.repositoryList) ?? []).map((r) => refOf(r)).sort((a, b) => a.localeCompare(b));
    return [...names, ...this.filters().repository.filter((r) => !names.includes(r))];
  });
  /** The formats a person keeps files of, and one the address names. */
  protected readonly formatOptions = computed(() => {
    const shown = creatableFormats(this.formats());
    const extra = this.filters()
      .format.filter((f) => !shown.some((x) => x.name === f))
      .map((name) => ({ name, displayName: name }));
    return [...shown.map((f) => ({ name: f.name, displayName: f.displayName ?? f.name })), ...extra];
  });

  protected readonly chips = computed<readonly Chip[]>(() => fileChips(this.filters(), this.formatLabel()));
  protected readonly filtered = computed(() => this.chips().length > 0);

  /** What was searched, in the sentence of an empty answer: the checksum, the name or the path. */
  protected readonly emptyText = computed(() => {
    const q = this.query();
    if (nameTooLong(this.term())) return $localize`:@@search.files.too-long:Files are searched by name for at most 100\u00a0characters. Type a shorter text.`;
    if (!q || this.required()) return $localize`:@@search.files.required:Type a name, a checksum or a path.`;
    const term = this.term();
    if (q.checksum) return $localize`:@@search.files.none-checksum:No file you may read has the checksum “${term}:text:”.`;
    if (q.name) return $localize`:@@search.results.none:Nothing you may read matches “${this.term()}:text:”.`;
    const property = q.property?.[0];
    if (!q.pathGlob && property) return $localize`:@@search.files.none-property:No file you may read has the property “${property}:property:”.`;
    return $localize`:@@search.files.none-path:No file you may read lies at “${q.pathGlob ?? ''}:path:”.`;
  });

  constructor() {
    // The drawer's repositories heal by themselves after a failed read (R-UI-216).
    readAgainWhileFailed(this.repositoryList);
    effect(() => {
      const q = this.query();
      untracked(() => {
        if (q) void this.list.start(this.api.files(q));
      });
    });
    effect(() => {
      const f = this.filters();
      untracked(() => {
        this.staged.set(f);
        if (f.repository.length > 0) this.wantRepositories.set(true);
      });
    });
    effect(() => {
      if (this.panelOpen()) untracked(() => this.wantRepositories.set(true));
    });
    // A scan's verdict, an upload and a delete change the hits: they are read again in place while the tab is seen (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => (this.query() && !this.required() ? LIVE_SLOW_MS : null) });
  }

  protected segments(h: FileHit): Segment[] {
    const name = this.title(h);
    return h.match && h.match !== 'similar' && !isChecksum(this.term()) ? highlight(name, this.term()) : [{ text: name, match: false }];
  }

  /** The hit's name, or what a file its upstream names by a content address is built for (Q-UI-2625). */
  protected title(h: FileHit): string {
    return h.label ? fileTitle(h.path, h.label) : h.name;
  }
  protected readonly realNameOf = realNameOf;
  protected realName(h: FileHit): HashFact[] {
    return [fileNameFact(h.path), sha256Fact(h.sha256)];
  }

  protected fileLink(h: FileHit): string[] {
    return filesCommands(`${h.project}/${h.repository}`, h.path.split('/'));
  }

  protected folderLink(h: FileHit): string[] {
    return filesCommands(`${h.project}/${h.repository}`, folderOf(h.path).split('/'));
  }

  protected folderLabel(h: FileHit): string {
    const folder = folderOf(h.path) || '/';
    return $localize`:@@search.files.show-folder:Show in its folder ${folder}:folder:`;
  }

  protected versionLink(h: FileHit): string[] {
    const p = h.package!;
    return versionCommands(h.project, h.format, p.key, p.version);
  }

  protected system(h: FileHit): boolean {
    return isSystemRepository(h.project, h.repository);
  }

  protected size(bytes: number): string {
    return formatSize(bytes);
  }

  // ---- the address ----

  private navigate(change: Readonly<Record<string, string | readonly string[] | null>>): void {
    void this.router.navigate(['/search'], { queryParams: { ...change, kind: 'file' }, queryParamsHandling: 'merge' });
  }

  /** A header chosen (Q-API-503): the name in its order, chosen again the ladder; the last change newest first, then oldest first. */
  protected sortBy(s: TableSort<'name' | 'modified'>): void {
    const now = this.fileSort();
    const sort = s.column === 'name' ? (now === 'name' ? null : 'name') : now === '-modifiedAt' ? 'modifiedAt' : '-modifiedAt';
    this.navigate({ sort });
  }

  protected stage<K extends 'pathGlob' | 'property' | 'project' | FileDateKey>(key: K, value: string): void {
    this.staged.update((s) => ({ ...s, [key]: value }));
  }

  protected stageMany(key: 'repository' | 'format', value: string, on: boolean): void {
    this.staged.update((s) => ({ ...s, [key]: on ? [...new Set([...s[key], value])] : s[key].filter((x) => x !== value) }));
  }

  protected restage(): void {
    this.staged.set(this.filters());
  }

  protected applyFilters(): void {
    const s = this.staged();
    const change: Record<string, string | readonly string[] | null> = {
      pathGlob: s.pathGlob.trim() || null,
      property: s.property.trim() || null,
      repository: s.repository.length > 0 ? [...s.repository] : null,
      project: s.project || null,
      format: s.format.length > 0 ? [...s.format] : null,
    };
    for (const k of FILE_DATE_KEYS) change[k] = s[k] || null;
    this.navigate(change);
  }

  protected clearFilters(): void {
    this.navigate(Object.fromEntries(FILE_FILTER_KEYS.map((k) => [k, null])));
  }

  protected removeChip(chip: ListChip): void {
    const c = this.chips().find((x) => x.key === chip.key);
    if (c) this.navigate(c.remove);
  }
}

/** The answer asks for a name, a checksum, a property or a selective path (`422` with the reason `at_least_one`, R-API-028). */
export function filterRequired(e: ApiError | null): boolean {
  return e?.code === 'validation_failed' && (e.problem?.errors ?? []).some((f) => f.code === 'invalid_value' && f.reason === 'at_least_one');
}

/** The chips of the filters that are set, each with the change of the address that removes it (Q-UI-422). */
export function fileChips(f: FileFilters, formatLabel: (name: string) => string): Chip[] {
  const out: Chip[] = [];
  if (f.pathGlob) out.push({ key: 'pathGlob', label: $localize`:@@search.files.filter.path:Path`, value: f.pathGlob, remove: { pathGlob: null } });
  if (f.property) {
    out.push({ key: 'property', label: $localize`:@@search.files.filter.property:Property`, value: f.property, remove: { property: null } });
  }
  if (f.project) out.push({ key: 'project', label: $localize`:@@search.files.filter.project:Project`, value: f.project, remove: { project: null } });
  for (const r of f.repository) {
    out.push({
      key: `repository:${r}`,
      label: $localize`:@@search.files.filter.repository:Repository`,
      value: r,
      remove: { repository: f.repository.filter((x) => x !== r) },
    });
  }
  for (const name of f.format) {
    out.push({
      key: `format:${name}`,
      label: $localize`:@@search.files.filter.format:Format`,
      value: formatLabel(name),
      remove: { format: f.format.filter((x) => x !== name) },
    });
  }
  // A day in the reader's form of a date (R-UI-250), never the address's ISO form.
  const day = (d: string): string => formatTime(new Date(`${d}T00:00:00`), { part: 'date' });
  const range = (key: string, label: string, from: FileDateKey, to: FileDateKey): void => {
    if (!f[from] && !f[to]) return;
    const value = f[from] && f[to] ? `${day(f[from])} – ${day(f[to])}` : f[from] ? `≥ ${day(f[from])}` : `≤ ${day(f[to])}`;
    out.push({ key, label, value, remove: { [from]: null, [to]: null } });
  };
  range('created', $localize`:@@search.files.filter.created:Created`, 'createdFrom', 'createdTo');
  range('modified', $localize`:@@search.files.filter.modified:Last change`, 'modifiedFrom', 'modifiedTo');
  range('downloaded', $localize`:@@search.files.filter.downloaded:Last download`, 'lastDownloadedFrom', 'lastDownloadedTo');
  if (f.notDownloadedSince) {
    out.push({
      key: 'notDownloadedSince',
      label: $localize`:@@search.files.filter.not-downloaded:Not downloaded since`,
      value: day(f.notDownloadedSince),
      remove: { notDownloadedSince: null },
    });
  }
  return out;
}
