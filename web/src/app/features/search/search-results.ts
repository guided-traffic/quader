import { Component, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import {
  isSystemRepository,
  isUpstreamProject,
  projectDescription,
  repositoryDescription,
  systemBadge,
  wordedByProduct,
} from '../../core/upstream-project';
import { NoValue } from '../../shared/ui/no-value';
import { RowDescription } from '../../shared/ui/row-description';
import { Router, RouterLink } from '@angular/router';
import { PackageSummary, PackagesApi } from '../../api/packages-api';
import { DocumentationHit, SearchApi } from '../../api/search-api';
import { SignatureBadge } from '../../views/signatures/signature-badge';
import { PackageName } from '../../views/packages/package-name';
import { PackageTags } from '../../views/packages/package-tags';
import { FormatWord, LatestCell, latestColumn } from '../../views/packages/package-list-cells';
import { Project, ProjectRole, ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi, RepositorySummary, refOf } from '../../api/repositories-api';
import { FormatMark } from '../../shared/format-icon';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { PagedResource, valueOf, readAgainWhileFailed } from '../../shared/paged-resource';
import { DataTable, SortableColumn, TableColumn, TableSort, sortValue, tableSortOf } from '../../shared/ui/data-table';
import { PageHeader } from '../../shared/ui/page-header';
import { TabContent, TabGroup, TabPage } from '../../shared/ui/tabs';
import { VisibilityIcon, levelName } from '../../shared/ui/visibility-level';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { ProjectLink } from '../../shared/ui/project-link';
import { ProjectLevel, ProjectMark } from '../../shared/ui/project-mark';
import { packageCommands } from '../packages/package-links';
import { projectRoleLabel } from '../projects/project-roles';
import {
  classIcon,
  classLabel,
  classTip,
  repositoryActionsColumn,
  repositoryClassColumn,
  repositoryKeyColumn,
  repositoryProjectColumn,
  repositoryVisibilityColumn,
  setupClientLabel,
  setupClientTip,
  shownClass,
} from '../repositories/repository-class';
import { setupCommands } from '../../core/project-links';
import { systemRowsClosed } from '../../core/system-clients';
import { Tooltip } from '../../shared/ui/tooltip';
import { SHORT_SEARCH_MAX, characters } from '../../shared/ui/search-text';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { ProjectContext } from '../../core/project-context';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { gradesShown } from '../../shared/vulnerability/grade-words';
import { SecurityCell, packageSecurityColumns } from '../../shared/vulnerability/security-cell';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { FileFilters, dayOf } from './file-search';
import { SearchFiles } from './search-files';
import { SimilarMark } from './similar-mark';

type Param = string | readonly string[] | undefined;

function many(value: Param): string[] {
  return value === undefined ? [] : typeof value === 'string' ? [value] : [...value];
}

/** The tabs of the page, in their order (R-UI-098). */
export const RESULT_KINDS = ['repository', 'package', 'file', 'project', 'documentation'] as const;
export type ResultKind = (typeof RESULT_KINDS)[number];

/** Rows per page of each tab, with **Load more** (R-API-010). */
const PAGE = 25;

/**
 * Where a package or an entry of documentation is (R-UI-098): its repository's one-string name `<project>/<repository>` (R-REPO-002) in
 * one column. With the project (11 rem) and the repository (8 rem) in two, the packages needed 1,270 px and stood as blocks at 1,440 px
 * with the side bar pinned (1,113 px of room). Each part is whole on its line while it fits, a break only after the slash; a part longer
 * than 7 rem breaks inside itself. At 9 rem the German packages needed 1,130 px once their header Schwachstellen was sortable (it never
 * wraps) and a format's name was Ansible Galaxy.
 */
const whereColumn: TableColumn = { id: 'where', label: $localize`:@@search.col.where:Where`, width: '7rem' };

/**
 * The results page of the main area (R-UI-098, Q-UI-411): Enter in the top bar's field without a picked suggestion opens it. Its
 * tabs are the lists of the three kinds with `q`, each the list the caller may read: Repositories (`GET /repositories?q=`) from the
 * parts of the repository list (Q-UI-430, R-UI-020: the format's icon, the key with its description, the project by its mark and its
 * name, visibility and class, Set up client as an icon, R-UI-292; no address, Q-UI-426), Packages (`GET /packages?q=`, the columns of Q-UI-314 with where each is), Projects (`GET
 * /projects?q=`, the start page's columns). `kind` chooses the tab; without it, the first group that had a suggestion when Enter
 * was pressed (navigation state `firstKind`), else Repositories. The page has no users, groups or admin pages and no link into the
 * admin area (R-UI-099). It takes over the stopgap's page of Q-UI-390 (Q-UI-415).
 */
@Component({
  selector: 'quader-search-results',
  imports: [
    GradeLabel,
    MalwareMark, SecurityCell,
    RouterLink,
    DataTable,
    DeprecationMark,
    SearchFiles,
    FormatMark,
    FormatWord,
    LatestCell,
    PackageName,
    PackageTags,
    PageHeader,
    NoValue,
    ProjectLevel,
    ProjectLink,
    ProjectMark,
    SignatureBadge,
    SimilarMark,
    TabContent,
    TabGroup,
    TabPage,
    Tooltip,
    DistributionMark, RowDescription, VisibilityIcon,
  ],
  template: `
    <quader-page-header [heading]="heading" [description]="description()" />

    <quader-tab-group [selectedIndex]="tab()" (selectedIndexChange)="choose($event)">
      <quader-tab [label]="labels.repository">
        <ng-template quaderTabContent>
          <quader-data-table
            [caption]="labels.repository"
            [columns]="repositoryColumns"
            [loaded]="tooShort() || repositories.loaded()"
            [loading]="repositories.loading()"
            loadingText="Searching."
            i18n-loadingText="@@search.results.loading"
            [error]="repositories.error()"
            [empty]="tooShort() || repositories.items().length === 0"
            [emptyText]="emptyText()"
            [hasMore]="repositories.hasMore()"
            (more)="repositories.more()"
            (retry)="retry(repositories)"
          >
            @for (row of repositories.items(); track refOf(row)) {
              <!-- The parts of the repository list (Q-UI-430, R-UI-020): the format's icon before the key, the description under it,
                   the project by its mark and its name, visibility and class, and Set up client as its icon (R-UI-292, Q-UI-2341); no
                   address, which means nothing without its client (Q-UI-426). -->
              <tr>
                <th scope="row">
                  <span class="icon-name">
                    <quader-format-mark [format]="row.format" [name]="formatLabel(row.format)" [imageUrl]="row.avatarUrl" />
                    <span class="icon-name-text">
                      <a [routerLink]="['/projects', row.project, 'repositories', row.key]" translate="no">{{ row.key }}</a>
                      @if (row.similarNames?.includes('key')) {
                        &ngsp;<quader-similar-mark [text]="term()" />
                      }
                      <quader-distribution-mark [bastions]="row.bastions" />
                      <!-- A system repository of upstream is found and marked, so that it does not read as one more repository of
                           its project (R-UI-193, Q-UI-902); where its class cell says System, that is the mark (Q-UI-1203). -->
                      @if (system(row) && shownClassOf(row) !== 'system') {
                        &ngsp;<span class="badge">{{ systemText }}</span>
                      }
                      @if (repositoryDescriptionOf(row.project, row.key, row.description); as description) {
                        <quader-row-description class="secondary" [text]="description" [of]="row.key" [asWritten]="!wordedByProduct(row.project, row.key)" />
                      }
                    </span>
                  </span>
                </th>
                <td class="project-cell">
                  <quader-project-link [key]="row.project" />
                  @if (row.similarNames?.includes('project')) {
                    &ngsp;<quader-similar-mark [text]="term()" />
                  }
                </td>
                <td class="level"><quader-visibility-icon [level]="row.visibility.artifacts" [project]="row.project" />{{ levelText(row.visibility.artifacts) }}</td>
                <td class="class-cell">
                  @let k = shownClassOf(row);
                  <span class="class-name" [quaderTooltip]="classTip(k)" [attr.tabindex]="classTip(k) ? 0 : null"
                    ><span class="material-icons" aria-hidden="true">{{ classIcon(k) }}</span>{{ classText(k) }}</span
                  >
                </td>
                <!-- None for a system repository, which answers no client (Q-UI-896). -->
                <td class="actions">
                  @if (setupLink(row); as setup) {
                    <a class="btn btn-tertiary btn-icon row-setup" [routerLink]="setup" [quaderTooltip]="setupTip" [attr.aria-label]="setupLabel(row)"
                      ><span class="material-icons" aria-hidden="true">terminal</span></a
                    >
                  }
                </td>
              </tr>
            }
          </quader-data-table>
        </ng-template>
      </quader-tab>
      <quader-tab [label]="labels.package">
        <ng-template quaderTabContent>
          <quader-data-table
            class="package-list"
            [caption]="labels.package"
            [columns]="packageColumns()"
            [sort]="packageTableSort()"
            (sortChange)="sortPackages($event)"
            [loaded]="tooShort() || packages.loaded()"
            [loading]="packages.loading()"
            loadingText="Searching."
            i18n-loadingText="@@search.results.loading"
            [error]="packages.error()"
            [empty]="tooShort() || packages.items().length === 0"
            [emptyText]="emptyText()"
            [hasMore]="packages.hasMore()"
            (more)="packages.more()"
            (retry)="retry(packages)"
          >
            @for (row of packages.items(); track row.id) {
              @let at = placeOf(row);
              <tr>
                <th scope="row" class="wrap-name">
                  <!-- A hit crosses projects: its namespace leads to the name's page in every project (R-UI-220), its tags to the
                       search for them; the deprecation of its latest version (R-API-085) and a verified latest version's badge
                       (R-ANS-057) beside the name. -->
                  <span class="name-line">
                    <quader-package-name [format]="row.format" [name]="row.name" [key]="row.key" [link]="packageLink(row)" />
                    @if (row.similar) {
                      <quader-similar-mark [text]="term()" />
                    }
                    <quader-deprecation-mark [format]="row.format" [deprecation]="row.deprecation" />
                    <quader-signature-badge [state]="row.signature" [reason]="null" />
                    <!-- The format after the name, the time under the version: no columns Format and Updated, as in a project's list
                         (the owner's "Paketliste bei 1024 px: Option e"). -->
                    <quader-format-word [format]="row.format" [label]="formatLabel(row.format)" />
                  </span>
                  @if (row.description) {
                    <quader-row-description class="secondary" [text]="row.description" [of]="row.name" />
                  }
                  <quader-package-tags [tags]="row.keywords" />
                </th>
                <!-- Where it is, as one string <project>/<repository>, each part a link (R-UI-098). -->
                <td class="where-cell">
                  <span class="repository-name" translate="no"
                    ><span class="piece"><a [routerLink]="['/projects', at.project]">{{ at.project }}</a>/</span><wbr /><span class="piece"
                      ><a [routerLink]="['/projects', at.project, 'repositories', at.key]">{{ at.key }}</a></span
                    ></span
                  >
                </td>
                <td><quader-latest-cell [package]="row" /></td>
                <!-- The newest version's grade (R-UI-094) and malware scan in one word, its details on demand (R-UI-255). -->
                <!-- With both, a cell each and one for the two in the column Security: the table shows the two apart where they fit,
                     joined where they do not (Q-UI-1708). -->
                @if (graded()) {
                  <td>
                    @if (row.vulnerabilityGrade; as g) {
                      <quader-grade [grade]="g" [image]="row.format === 'oci'" [format]="row.format" />
                    } @else {
                      <quader-no-value />
                    }
                  </td>
                }
                @if (malware()) {
                  <td>
                    @if (row.malware; as m) {
                      <quader-malware-mark [malware]="m" kind="package" [newest]="row.latestVersion" [image]="row.format === 'oci'" />
                    } @else {
                      <quader-no-value />
                    }
                  </td>
                }
                @if (graded() && malware()) {
                  <td>
                    <quader-security-cell
                      [grade]="row.vulnerabilityGrade"
                      [malware]="row.malware"
                      kind="package"
                      [newest]="row.latestVersion"
                      [image]="row.format === 'oci'"
                      [format]="row.format"
                    />
                  </td>
                }
              </tr>
            }
          </quader-data-table>
        </ng-template>
      </quader-tab>
      <quader-tab [label]="labels.file">
        <ng-template quaderTabContent>
          <!-- Every file the caller may list, of every format, by its name, its checksum or its path (R-UI-015, R-API-028). -->
          <quader-search-files
            [term]="term()"
            [filters]="fileFilters()"
            [sort]="sort()"
            [formats]="formatList()"
            [formatLabel]="formatLabelOf"
          />
        </ng-template>
      </quader-tab>
      <quader-tab [label]="labels.project">
        <ng-template quaderTabContent>
          <quader-data-table
            [caption]="labels.project"
            [columns]="projectColumns"
            [loaded]="tooShort() || projects.loaded()"
            [loading]="projects.loading()"
            loadingText="Searching."
            i18n-loadingText="@@search.results.loading"
            [error]="projects.error()"
            [empty]="tooShort() || projects.items().length === 0"
            [emptyText]="emptyText()"
            [hasMore]="projects.hasMore()"
            (more)="projects.more()"
            (retry)="retry(projects)"
          >
            @for (p of projects.items(); track p.key) {
              <tr>
                <th scope="row">
                  <span class="icon-name">
                    <quader-project-mark [key]="p.key" [name]="p.displayName" [imageUrl]="context.pictureOf(p.key)" size="medium" />
                    <span class="icon-name-text">
                      <a [routerLink]="['/projects', p.key]">{{ p.displayName || p.key }}</a>
                      @if (p.similarNames?.includes('displayName')) {
                        &ngsp;<quader-similar-mark [text]="term()" />
                      }
                      <!-- The product's project, as the start page shows it (R-UI-190): its badge, no role and no members. -->
                      @if (builtIn(p.key)) {
                        &ngsp;<span class="badge" i18n="@@projects.built-in">Built-in</span>
                      }
                      <span class="secondary"
                        ><span translate="no">{{ p.key }}</span>
                        @if (p.similarNames && !p.similarNames.includes('displayName')) {
                          &ngsp;<quader-similar-mark [text]="term()" />
                        }
                      </span>
                    </span>
                  </span>
                </th>
                <td>
                  @if (descriptionOf(p.key, p.description); as description) {
                    <!-- A project's own description is what a person wrote; the built-in project's is the UI's (R-UI-214). -->
                    <quader-row-description [text]="description" [of]="p.displayName || p.key" [asWritten]="!builtIn(p.key)" />
                  } @else {
                    <quader-no-value />
                  }
                </td>
                <td class="level"><quader-project-level [key]="p.key" [level]="p.visibility" /></td>
                <!-- No role: a caller who sees the project through a system role and is no member (Q-UI-561). -->
                <td>
                  @if (p.role) {
                    {{ roleLabel(p.role) }}
                  } @else {
                    <quader-no-value />
                  }
                </td>
                <td class="num">{{ p.repositories }}</td>
                <td class="num">
                  @if (builtIn(p.key) || p.members === undefined) {
                    <quader-no-value />
                  } @else {
                    {{ p.members }}
                  }
                </td>
              </tr>
            }
          </quader-data-table>
        </ng-template>
      </quader-tab>
      <quader-tab [label]="labels.documentation">
        <ng-template quaderTabContent>
          <!-- The modules, plugins and roles of the newest version of every collection the reader may read, whose documentation
               the reader may read (R-ANS-058); an entry opens its page in its collection, the package's address with ?doc=. -->
          <quader-data-table
            [caption]="labels.documentation"
            [columns]="documentationColumns"
            [loaded]="tooShort() || tooLong() || documentation.loaded()"
            [loading]="documentation.loading()"
            loadingText="Searching."
            i18n-loadingText="@@search.results.loading"
            [error]="tooLong() ? null : documentation.error()"
            [errorText]="documentationRefusal()"
            [empty]="tooShort() || tooLong() || documentation.items().length === 0"
            [emptyText]="tooLong() ? tooLongText : emptyText()"
            [hasMore]="!tooLong() && documentation.hasMore()"
            (more)="documentation.more()"
            (retry)="retry(documentation)"
          >
            @for (d of documentation.items(); track d.project + '/' + d.repository + '/' + d.package + '/' + d.type + '/' + d.name) {
              <tr>
                <th scope="row" class="wrap-name">
                  <a [routerLink]="docLink(d)" [queryParams]="{ doc: d.type + '/' + d.name }" translate="no">{{ d.name }}</a>
                  @if (d.similar) {
                    &ngsp;<quader-similar-mark [text]="term()" />
                  }
                  <!-- The entry's type, then its short description, muted and bounded as every description in a list (R-UI-275). -->
                  <quader-row-description class="secondary" [text]="d.shortDescription ? d.type + ' · ' + d.shortDescription : d.type" [of]="d.name" />
                </th>
                <td class="wrap-name">
                  <!-- The collection, with its deprecation in the hit's repository beside its name (R-ANS-060, R-API-085). -->
                  <span class="name-line">
                    <quader-package-name [format]="d.format" [name]="d.package" [link]="docLink(d)" />
                    <quader-deprecation-mark [format]="d.format" [deprecation]="d.deprecation" />
                  </span>
                  <span class="secondary" translate="no">{{ d.version }}</span>
                </td>
                <td class="where-cell">
                  <span class="repository-name" translate="no"
                    ><span class="piece"><a [routerLink]="['/projects', d.project]">{{ d.project }}</a>/</span><wbr /><span class="piece"
                      ><a [routerLink]="['/projects', d.project, 'repositories', d.repository]">{{ d.repository }}</a></span
                    ></span
                  >
                </td>
              </tr>
            }
          </quader-data-table>
        </ng-template>
      </quader-tab>
    </quader-tab-group>
  `,
})
export class SearchResults {
  /** The projects' own icons, for their marks (R-UI-051). */
  protected readonly context = inject(ProjectContext);
  private readonly router = inject(Router);
  private readonly repositoriesApi = inject(RepositoriesApi);
  private readonly packagesApi = inject(PackagesApi);
  private readonly projectsApi = inject(ProjectsApi);
  private readonly searchApi = inject(SearchApi);

  /** The text of the search, the query parameter `q`. */
  readonly q = input<string | undefined>();
  /** The tab, the query parameter `kind`. */
  readonly kind = input<string | undefined>();
  /** The packages' sort, the query parameter `sort`: the best match first, or by grade when its header was chosen (Q-UI-373). */
  readonly sort = input<string | undefined>();
  protected readonly packageSort = computed<'relevance' | 'grade' | '-grade'>(() => {
    const s = this.sort();
    return s === 'grade' || s === '-grade' ? s : 'relevance';
  });
  protected readonly packageTableSort = computed<TableSort<'grade'> | null>(() => {
    const s = this.packageSort();
    return s === 'relevance' ? null : tableSortOf(s);
  });

  /** The filters of the tab Files (R-UI-015), each a parameter of the address named as the API names it. */
  readonly pathGlob = input<string | undefined>();
  readonly property = input<string | undefined>();
  readonly repository = input<Param>();
  readonly project = input<string | undefined>();
  readonly format = input<Param>();
  readonly createdFrom = input<string | undefined>();
  readonly createdTo = input<string | undefined>();
  readonly modifiedFrom = input<string | undefined>();
  readonly modifiedTo = input<string | undefined>();
  readonly lastDownloadedFrom = input<string | undefined>();
  readonly lastDownloadedTo = input<string | undefined>();
  readonly notDownloadedSince = input<string | undefined>();
  protected readonly fileFilters = computed<FileFilters>(() => ({
    pathGlob: this.pathGlob() ?? '',
    property: this.property() ?? '',
    repository: many(this.repository()),
    project: this.project() ?? '',
    format: many(this.format()),
    createdFrom: dayOf(this.createdFrom()),
    createdTo: dayOf(this.createdTo()),
    modifiedFrom: dayOf(this.modifiedFrom()),
    modifiedTo: dayOf(this.modifiedTo()),
    lastDownloadedFrom: dayOf(this.lastDownloadedFrom()),
    lastDownloadedTo: dayOf(this.lastDownloadedTo()),
    notDownloadedSince: dayOf(this.notDownloadedSince()),
  }));

  /** The first group that had a suggestion when Enter was pressed, handed over by the field (navigation state). */
  private readonly firstKind = signal<ResultKind | null>(
    ((): ResultKind | null => {
      const state = this.router.getCurrentNavigation()?.extras.state ?? (typeof history === 'undefined' ? null : history.state);
      const k = (state as Record<string, unknown> | null)?.['firstKind'];
      return RESULT_KINDS.includes(k as ResultKind) ? (k as ResultKind) : null;
    })(),
  );

  protected readonly term = computed(() => (this.q() ?? '').trim());
  protected readonly tooShort = computed(() => this.term().length < 2);
  /** Longer than the documentation search takes, though the other tabs take it (Q-UI-2626): the tab says so and asks nothing. */
  protected readonly tooLong = computed(() => characters(this.term()) > SHORT_SEARCH_MAX);
  protected readonly tooLongText = $localize`:@@search.documentation.too-long:The documentation is searched for at most 100\u00a0characters. Type a shorter text.`;
  /** The selected tab: `kind`; without it (or with `user` or `group`) the field's first group, else Repositories. */
  protected readonly tab = computed(() => {
    const k = this.kind();
    const chosen = RESULT_KINDS.includes(k as ResultKind) ? (k as ResultKind) : (this.firstKind() ?? 'repository');
    return RESULT_KINDS.indexOf(chosen);
  });

  protected readonly repositories = new PagedResource<RepositorySummary>(refOf, PAGE);
  protected readonly packages = new PagedResource<PackageSummary>((p) => p.id, PAGE);
  protected readonly projects = new PagedResource<Project>((p) => p.key, PAGE);
  /**
   * The sentence of a text the documentation search refuses (`422 validation_failed` at `q`, R-ANS-058): longer than it takes, or matching the
   * documentation of more collections than one request decides. The code's sentence for a refused read says neither, and the notice offers no Retry for it (Q-UI-2409, Q-UI-2410).
   */
  protected readonly documentationRefusal = computed(() =>
    this.documentation.error()?.code === 'validation_failed'
      ? $localize`:@@search.documentation.refused:The documentation cannot be searched for this text: it is too long, or it matches the documentation of too many collections. Type a shorter or more specific text.`
      : null,
  );
  protected readonly documentation = new PagedResource<DocumentationHit>((d) => d.project + '/' + d.repository + '/' + d.package + '/' + d.type + '/' + d.name, PAGE);
  private readonly formats = resource({ loader: () => this.repositoriesApi.formats() });
  protected readonly formatList = computed(() => valueOf(this.formats) ?? []);
  protected readonly formatLabelOf = (name: string): string => this.formatLabel(name);

  protected readonly heading = $localize`:@@search.results.heading:Search`;
  protected readonly labels: Record<ResultKind, string> = {
    repository: $localize`:@@search.group.repositories:Repositories`,
    package: $localize`:@@search.group.packages:Packages`,
    file: $localize`:@@search.group.files:Files`,
    project: $localize`:@@search.group.projects:Projects`,
    documentation: $localize`:@@search.group.documentation:Documentation`,
  };
  protected readonly description = computed(() =>
    this.term() ? $localize`:@@search.results.description:What you may read that matches “${this.term()}:text:”.` : '',
  );
  protected readonly emptyText = computed(() =>
    this.tooShort()
      ? $localize`:@@search.results.too-short:Type at least two characters.`
      : $localize`:@@search.results.none:Nothing you may read matches “${this.term()}:text:”.`,
  );

  /**
   * The columns of the list of every project's repositories (Q-UI-430, R-UI-292): the repository and the project hold 10 rem and share the
   * rest by their content (Q-UI-330), visibility and class are the facts of a compact card, and the row's Set up client is an icon
   * (Q-UI-2339, Q-UI-2341).
   */
  protected readonly repositoryColumns: readonly TableColumn[] = [
    repositoryKeyColumn(false),
    repositoryProjectColumn(),
    repositoryVisibilityColumn(),
    repositoryClassColumn(),
    repositoryActionsColumn(),
  ];
  protected readonly setupTip = setupClientTip();
  protected setupLabel(row: RepositorySummary): string {
    return setupClientLabel(row.key);
  }
  /**
   * Set up client of a row's repository (R-UI-126); none for a system repository while it answers no client (Q-UI-896), so
   * `upstream/clamav` has it while ClamAV definition updates is on (Q-UI-908, Q-UI-2347).
   */
  protected setupLink(row: RepositorySummary): string[] | null {
    return setupCommands(refOf(row), !this.systemRowClosed(row.project, row.key));
  }
  private readonly systemRowClosed = systemRowsClosed(() => this.repositories.items());
  /** What a reader chooses a package by (Q-UI-314), with where it is: the project and the repository that hold it. */
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The hits carry the malware state of their newest version (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.packages.items()));
  /** The hits carry their newest version's grade (`include=vulnerabilities`): the column **Vulnerabilities** (R-UI-094). */
  protected readonly graded = computed(() => gradesShown(this.packages.items()));
  protected readonly packageColumns = computed<readonly SortableColumn<'grade'>[]>(() => [
    // The columns that wrap declare their least (Q-UI-563): the name 12 rem as in a project's list (PackageTable), where it is 7 rem;
    // the version and its time never break and are as wide as their values. The format stands after the name and the time under the
    // version, as in a project's list (the owner's "Paketliste bei 1024 px: Option e"); the results sort by the best match or by grade,
    // not by time, so **Latest** sorts nothing.
    { id: 'name', label: $localize`:@@pkg.col.package:Package`, width: '12rem', prefer: true },
    whereColumn,
    latestColumn(false),
    // The server sorts the whole result by the stored grade (Q-UI-373); without a chosen header the best match comes first.
    ...packageSecurityColumns(this.graded(), this.malware(), true),
  ]);
  /** What a reader chooses an entry of the documentation by (R-ANS-058): the entry, the collection it documents, where it is. */
  protected readonly documentationColumns: readonly TableColumn[] = [
    { id: 'entry', label: $localize`:@@search.col.entry:Entry`, width: '14rem', prefer: true },
    { id: 'collection', label: $localize`:@@search.col.collection:Collection`, width: '12rem' },
    whereColumn,
  ];
  /** The start page's columns (Q-UI-311), the project's mark before its name (Q-UI-424). */
  protected readonly projectColumns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@projects.col.project:Project`, width: '14rem' },
    { id: 'description', label: $localize`:@@projects-home.col.description:Description` },
    { id: 'visibility', label: $localize`:@@projects.col.visibility:Visibility`, width: '8rem' },
    {
      id: 'role',
      label: $localize`:@@projects.col.role:Your role`,
      help: $localize`:@@projects.help.role:Your role in the project; a dash when you see it through a system role and are no member.`,
      width: '7rem',
    },
    { id: 'repositories', label: $localize`:@@projects.col.repositories:Repositories`, numeric: true, width: '7rem' },
    { id: 'members', label: $localize`:@@projects.col.members:Members`, numeric: true, width: '5rem' },
  ];
  protected readonly refOf = refOf;
  protected readonly classText = classLabel;

  constructor() {
    // A read beside the page's own that failed reads again by itself (R-UI-216).
    readAgainWhileFailed(this.formats);
    // Each tab reads its list when it is shown, with the text; a text of fewer than two characters asks nothing.
    effect(() => {
      const q = this.term();
      const tab = RESULT_KINDS[this.tab()]!;
      const sort = this.packageSort();
      if (q.length < 2) return;
      untracked(() => {
        if (tab === 'repository') void this.repositories.start(this.repositoriesApi.list({ q }));
        else if (tab === 'package') void this.packages.start(this.packagesApi.list({ q, sort, include: ['vulnerabilities'] }));
        else if (tab === 'documentation' && !this.tooLong()) void this.documentation.start(this.searchApi.documentation(q));
        else if (tab === 'project') void this.projects.start(this.projectsApi.list({ q }));
        // The tab Files reads its own list, with its filters (search-files.ts).
      });
    });
    // What the server changes (a push, a scan's verdict, a new repository) shows without a reload (R-UI-213): the shown tab's rows are
    // read again in place every 30 s while the page is seen; the tab Files does the same for its own.
    live({
      reload: () => this.shownList()?.refresh(),
      every: () => (this.tooShort() || this.shownList() === null ? null : LIVE_SLOW_MS),
    });
  }

  /** The list of the tab shown, null for the tab Files, which reads its own. */
  private readonly shownList = computed((): Pick<PagedResource<unknown>, 'refresh'> | null => {
    const tab = RESULT_KINDS[this.tab()];
    if (tab === 'repository') return this.repositories;
    if (tab === 'package') return this.packages;
    if (tab === 'project') return this.projects;
    if (tab === 'documentation') return this.tooLong() ? null : this.documentation;
    return null;
  });

  /** The header of the grades chosen: the sort goes into the address with the text and the tab. */
  protected sortPackages(s: TableSort<'grade'>): void {
    void this.router.navigate(['/search'], { queryParams: { q: this.term() || null, kind: 'package', sort: sortValue(s) }, replaceUrl: true });
  }

  /** A tab chosen: its kind goes into the address, so a reload and a link show the same tab. */
  protected choose(index: number): void {
    const kind = RESULT_KINDS[index];
    if (!kind || index === this.tab()) return;
    void this.router.navigate(['/search'], { queryParams: { q: this.term() || null, kind }, replaceUrl: true });
  }

  /** The project and the repository of a package: the first repository the caller reads that holds it (`<project>/<key>`). */
  protected placeOf(row: PackageSummary): { project: string; key: string } {
    const [project = '', key = ''] = (row.repositories[0] ?? '').split('/');
    return { project, key };
  }

  protected packageLink(row: PackageSummary): string[] {
    // The address is the key, the name the rules see (an Ansible role's role/<id>, R-ANS-056); the row shows the name.
    return packageCommands(this.placeOf(row).project, row.format, row.key ?? row.name);
  }

  /** The address of the collection an entry documents: its newest version's page, which `?doc=` opens on the entry (R-ANS-049). */
  protected docLink(d: DocumentationHit): string[] {
    return packageCommands(d.project, d.format, d.package);
  }

  /**
   * A list's Retry (R-UI-216): the list, and the formats whose names the rows show when they failed with it (the rows named a format by
   * its key until a reload).
   */
  protected retry(list: Pick<PagedResource<unknown>, 'reload'>): void {
    void list.reload();
    if (this.formats.error()) this.formats.reload();
  }

  protected formatLabel(name: string): string {
    return (valueOf(this.formats) ?? []).find((f) => f.name === name)?.displayName ?? name;
  }

  protected readonly classIcon = classIcon;
  protected readonly classTip = classTip;
  protected readonly levelText = levelName;
  /** What a row's class cell shows: System for a repository of a system-only format (Q-UI-1203), else its class. */
  protected shownClassOf(row: { readonly class: string; readonly format: string }): string {
    return shownClass(row, valueOf(this.formats));
  }

  protected readonly builtIn = isUpstreamProject;
  /** A system repository of the project `upstream`, with its mark (R-UI-193, Q-UI-902). */
  protected system(row: RepositorySummary): boolean {
    return isSystemRepository(row.project, row.key);
  }
  protected readonly systemText = systemBadge();
  /** The built-in project's description is the UI's localized sentence (Q-UI-895). */
  protected readonly descriptionOf = projectDescription;
  /** A repository the product declares has the UI's words for its description (R-UI-272). */
  protected readonly repositoryDescriptionOf = repositoryDescription;
  protected readonly wordedByProduct = wordedByProduct;

  protected roleLabel(role: ProjectRole): string {
    return projectRoleLabel(role);
  }

}
