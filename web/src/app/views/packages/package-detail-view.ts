import { cranVersionMark } from './cran-facts';
import { CleanupBadge } from './cleanup-badge';
import { DecimalPipe, NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { NamespaceOf } from './namespace-of';
import { LIVE_FAST_MS, LIVE_IDLE_MS, live, refreshResource, renewing, slowingWhile } from '../../core/live-refresh';
import { Component, Directive, computed, effect, inject, input, linkedSignal, output, resource, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { PackageSummary, PackageVersionSummary, VersionFilters } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { DEFAULT_PAGE_LIMIT, PageFetcher, collectAll, collectList } from '../../api/pagination';
import { VulnerabilityGrade, VulnerabilityPackageReport } from '../../api/vulnerabilities-api';
import { VulnerabilityReads } from '../../api/vulnerability-reads';
import { ErrorNotice } from '../../shared/error-notice';
import { FormatIconView } from '../../shared/format-icon';
import { formatName } from '../../core/format-names';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { noneOnRefusal } from '../../shared/none-on-refusal';
import { DataTable, SortableColumn, TableSort } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { SEARCH_DEBOUNCE_MS } from '../../shared/ui/list-head';
import { PageHeader } from '../../shared/ui/page-header';
import { TimeAgo } from '../../shared/ui/time-ago';
import { packageCommands, versionCommands } from '../../features/packages/package-links';
import { majorRoot, otherMajors } from './go-facts';
import { PackageReadmeView } from './package-readme';
import {
  VERSION_PAGE,
  distTagsOf,
  filterVersions,
  parseVersionSort,
  repositoriesDiffer,
  repositoryLabel,
  sortVersions,
  splitCommitBuilds,
  type VersionRow,
  type VersionSortColumn,
  versionRows,
  versionSortParam,
} from './package-versions-model';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { SecurityCell, securityColumns } from '../../shared/vulnerability/security-cell';
import { VersionSize } from './version-size';
import { DistTags } from './dist-tags';
import { SignatureBadge } from '../signatures/signature-badge';
import { CLAMAV_FORMAT, clamavState, stateRank, stateText } from './clamav-definitions';
import { arrivalColumn, arrivalWord } from '../repositories/content-shape';
import { PackageTags } from './package-tags';
import { CommitTagsSection, commitTagsHeading } from './commit-tags-section';
import { ImageTags, listsByContent } from './image-tags';
import { listLeftOutText } from './list-left-out';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { Loading } from '../../shared/ui/loading';
import { NoValue } from '../../shared/ui/no-value';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { REPOSITORIES_SHOWN } from '../../core/repositories-shown';
import { clientsOf } from '../../features/setup/clients';
import { contentShapeOf } from '../repositories/content-shape';
import { ClientCommandMenu } from './client-command-menu';
import { StatusBadgeMenu } from './status-badge-menu';
import { BadgeHolder } from './status-badges';
import { versionCommandReads } from './version-command';
import { MODEL_DOWNLOADING, PACKAGE_OWNERS_ACT, PackageOwnersActInputs } from '../acts';
import { HeldSize, MODEL_FORMAT, committedColumn, isDataset } from './model-commit';
import { commitParts, latestName, rowVersionName } from './commit-name';
import { HashDetails, checksumsOf } from '../../shared/ui/hash-details';
import { imageHashes, imageTitle } from '../../shared/commit-tag';
import { NoAccess, isNoAccess } from '../../shared/no-access';
import { versionSizeHelp } from '../../shared/file-size';

/**
 * A package's page is its versions (R-UI-007, R-UI-110, the owner's walk of 2026-11-18): the name, the format and the
 * description in the header, then every version the reader may read as one table, newest first, with its size (or that it is not
 * known, R-API-080), its vulnerabilities (the grade, the total of the open findings and how many have a fix), when it was published
 * and when a client last downloaded it (R-API-079). A
 * field above the table narrows it to the versions that hold the typed text; the columns sort; 50 rows show at first. A version's
 * row links to the version's own page (R-UI-111). The README of the latest version follows the table, the facts of the package
 * are its Details. Search and sort are the `q` and `sort` parameters of the address. An image's rows are its images, each with all
 * its tags, found by any of them, while the header counts its tags (the owner's word of 2026-11-25, Q-UI-1130).
 *
 * A view (R-UI-223): it reads through `PackageReads` and `VulnerabilityReads` and acts nowhere; it tells the page that composes it the
 * package it opened (`packageOpened`).
 */
/** Two answers name the same version. */
function sameVersion(a: { id: string; version: string } | undefined, b: { id: string; version: string } | undefined): boolean {
  return a === b || (!!a && !!b && a.id === b.id && a.version === b.version);
}

/** Every so many live reads the versions are read for the marks a cleanup run set (storage.md R-STOR-041): five minutes. */
const MARKS_EVERY = 5;

/** The longest tag of an image, in characters (the distribution specification): no tag holds a longer text, so none is searched for. */
const LONGEST_TAG = 128;

/** The template of a version's row, which the table and its commit tags share: `let-v` is a VersionRow to the template's type check. */
@Directive({ selector: 'ng-template[quaderVersionRow]' })
export class VersionRowTemplate {
  /** Read by the template compiler alone, which finds it only as a method: it types what the template is rendered with. */
  static ngTemplateContextGuard(template: VersionRowTemplate, context: unknown): context is { readonly $implicit: VersionRow } {
    return template instanceof VersionRowTemplate && context !== null;
  }
}

@Component({
  selector: 'quader-package-detail-view',
  imports: [Loading, DeprecationMark,
    CleanupBadge,
    ClientCommandMenu,
    StatusBadgeMenu,
    MalwareMark,
    NoValue,
    SecurityCell,
    NamespaceOf,
    SignatureBadge,
    DecimalPipe,
    NgComponentOutlet,
    NgTemplateOutlet,
    VersionRowTemplate,
    CommitTagsSection,
    RouterLink,
    TimeAgo,
    PageHeader,
    Disclosure,
    DataTable,
    ErrorNotice,
    NoAccess,
    FormatIconView,
    PackageReadmeView,
    GradeLabel,
    VersionSize,
    ImageTags,
    DistTags,
    PackageTags,
    HashDetails,
    HeldSize,
  ],
  templateUrl: './package-detail-view.html',
  styleUrl: './package-detail-view.scss',
})
export class PackageDetailView {
  private readonly api = inject(PackageReads);
  private readonly vulnerabilityApi = inject(VulnerabilityReads);
  private readonly router = inject(Router);

  /** Route parameters: the project of `/projects/:project/packages`, then the matcher's, bound by component input binding. */
  readonly project = input.required<string>();
  readonly format = input.required<string>();
  /** Whether the name's namespace links to its page; false where the application has none (the Bastion's, Q-UI-1443). */
  readonly namespaceLinks = input(true);
  /**
   * Whether the application has download figures; false where it has none (the Bastion's catalogue carries no download count and no
   * time of a last download, Q-BAS-358): no column Last download, no count, no "never" (Q-UI-1449).
   */
  readonly downloads = input(true);
  /**
   * Whether a refused read of the package (404, 403) shows the no-access state of a signed-in reader (R-UI-003, Q-UI-1812); false where
   * the application has no sign-in (the Bastion's), which keeps the failure's notice.
   */
  readonly noAccessState = input(false);
  protected readonly noAccess = (f: Parameters<typeof isNoAccess>[0]): boolean => this.noAccessState() && isNoAccess(f);
  /** The format's name in the header, never its key (R-UI-006): **OCI (Docker)**, not `oci`. */
  protected readonly formatName = formatName(() => this.format());
  readonly name = input.required<string>();
  /** Query parameters: the text the versions are narrowed to and their sort. */
  readonly q = input<string | undefined>();
  readonly sort = input<string | undefined>();
  /** The package the view opened, once it has answered and whenever it answers anew: the page records it (R-UI-007). */
  readonly packageOpened = output<PackageSummary>();

  protected readonly summary = resource({
    params: () => ({ format: this.format(), name: this.name() }),
    loader: ({ params }) => this.api.lookup(params.format, params.name),
  });
  protected readonly pkg = computed(() => valueOf(this.summary));
  /** A remote renews the upstream's page of the package, or did at the read before (`renewing`, Q-UI-2206). */
  private readonly renewal = renewing(() => this.pkg(), (p) => p.refreshing);
  /**
   * The repositories that hold the package with the newest version's mark of each whose status badges answer a state (R-API-087): the
   * badge without a version shows the newest.
   */
  protected readonly badgeHolders = computed<readonly BadgeHolder[]>(() => {
    const held = valueOf(this.latest)?.repositories ?? [];
    return (this.pkg()?.repositories ?? []).map((key) => ({ key, badge: held.find((r) => r.key === key)?.badge ?? false }));
  });
  /**
   * Every version in the format's order, the highest first, every page while a cursor is set (a page of a list by content may be
   * short or empty, R-API-010): the table sorts, searches and pages it in the browser (Q-UI-452).
   */
  protected readonly versions = resource({
    params: () => this.pkg()?.id,
    loader: ({ params }) => collectList(this.api.versions(params, this.versionQuery())),
  });
  /** The application does not hold the list (`Page.leftOut`): the table says so, and there is nothing to filter. */
  protected readonly leftOut = computed(() => valueOf(this.versions)?.leftOut ?? false);
  /** A database of the ClamAV definitions: its versions show their state, the version in use first (R-UI-194, Q-UI-904). */
  protected readonly clamav = computed(() => this.format() === CLAMAV_FORMAT);
  /** The rows are images, each with all its tags (`group=content`, Q-UI-1130): the words say tags and images. */
  protected readonly images = computed(() => listsByContent(this.format()));
  /**
   * The rows are a model's commits (formats/huggingface.md R-HF-014): each with its refs and the size held of its declared size, the
   * words say commits.
   */
  protected readonly model = computed(() => this.format() === MODEL_FORMAT);
  /** A Hugging Face dataset, whose card is its dataset card (formats/huggingface.md R-HF-049): its name begins with `datasets/`. */
  protected readonly dataset = computed(() => isDataset(this.format(), this.name()));
  /** The heading of a Hugging Face package's card: its dataset card or its model card. */
  protected readonly cardHeading = computed(() => (this.dataset() ? $localize`:@@pkg.dataset-card:Dataset card` : $localize`:@@pkg.model-card:Model card`));
  /**
   * The query of the version list: the format's order, a ClamAV database's states and an R package's (formats/cran.md R-CRAN-024), a
   * commit's refs and size, a gem's platforms (formats/rubygems.md R-GEMS-024), an image's list by content.
   */
  private versionQuery(): VersionFilters {
    return {
      sort: '-version',
      ...(this.clamav() || this.format() === 'cran' ? { include: ['state'] } : {}),
      ...(this.model() ? { include: ['refs', 'declaredSize'] } : {}),
      ...(this.format() === 'rubygems' ? { include: ['platforms'] } : {}),
      ...(this.images() ? { group: 'content' as const } : {}),
    };
  }
  protected readonly commitParts = commitParts;
  protected readonly rowVersionName = rowVersionName;
  protected readonly checksumsOf = checksumsOf;
  protected readonly imageHashes = imageHashes;
  protected readonly imageTitle = imageTitle;
  /**
   * The header's Latest, named as a reader knows it (R-UI-283): the package's latest version, a model's commit by its branches and tags
   * as the lists name it (latestName).
   */
  protected readonly latestShown = computed<{ readonly version: string; readonly name: string } | null>(() => {
    const p = this.pkg();
    return p ? { version: p.latestVersion, name: latestName(p) } : null;
  });
  /** The latest version's details: its distribution tags, which are the package's, and whether it has a README. */
  /** The latest version by value: reading the package again (R-UI-213) is no new latest version unless it changed. */
  private readonly latestKey = computed(
    () => {
      const p = this.pkg();
      return p ? { id: p.id, version: p.latestVersion } : undefined;
    },
    { equal: sameVersion },
  );
  protected readonly latest = resource({
    params: () => this.latestKey(),
    loader: ({ params }) => this.api.version(params.id, params.version),
  });
  /**
   * A model's card is the README of its latest commit, the one its branch main names (formats/huggingface.md R-HF-018, Q-HF-56): the
   * package's `latestVersion`, read with the package and not from its commits; the heading names it as Latest does. Null for another
   * format.
   */
  protected readonly modelCard = computed(() => {
    const p = this.pkg();
    return p && this.model() ? { id: p.id, version: p.latestVersion } : null;
  });
  private readonly readmeKey = computed(
    () => {
      // A commit without a card answers no README, so a model's page asks for the card without the commit's details first.
      if (this.model()) {
        return this.modelCard() ?? undefined;
      }
      const d = valueOf(this.latest);
      // The README of an Ansible collection is the first page of its documentation, on the version's page (R-UI-060).
      return d?.hasReadme && d.format !== 'ansible' ? { id: d.packageId, version: d.version } : undefined;
    },
    { equal: sameVersion },
  );
  protected readonly readme = resource({
    params: () => this.readmeKey(),
    loader: ({ params }) => this.api.readme(params.id, params.version),
  });
  /**
   * The grade of every version (R-VULN-039, R-VULN-040). The page works without it: a refusal (no scanning, a reader who may not ask)
   * leaves the column out (Q-UI-377); a failure that may pass is shown above the versions and read again (R-UI-216).
   */
  protected readonly report = resource({
    params: () => this.pkg()?.id,
    loader: ({ params }): Promise<VulnerabilityPackageReport | null> => noneOnRefusal(this.vulnerabilityApi.packageReport(params)),
  });
  private readonly grades = computed(
    () => new Map<string, VulnerabilityGrade>((valueOf(this.report)?.versions ?? []).map((v) => [v.version, v.grade])),
  );
  /**
   * The column Vulnerabilities is there unless every version is of a format that is not scanned (an Ansible collection, a generic file:
   * the formats without the vulnerability adapter, Q-UI-377), which the page says once. A version that is not checked for any other cause says why in its cell (R-VULN-039, Q-UI-1121):
   * an image that waits for its scan, a repository whose scanning is off, an internal name.
   */
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The versions carry their malware state (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malwareShown = computed(() => malwareShown(this.malwareMarks, this.rows()));
  protected readonly graded = computed(() => [...this.grades().values()].some((g) => g.state !== 'format_not_scanned'));

  protected readonly rows = computed(() =>
    versionRows(valueOf(this.versions)?.items ?? [], this.grades(), distTagsOf(valueOf(this.latest)?.metadata)),
  );
  /**
   * The rows are a model's commits of which one carries the upstream's date (formats/huggingface.md Q-HF-55): the column Committed. A list
   * without one (commits whose remote recorded no date) has none and its date sort is the store's.
   */
  protected readonly dated = computed(() => this.model() && this.rows().some((r) => r.committedAt !== null));
  /** The sort of the address; a model's commits by their date, never by their hash (formats/huggingface.md Q-HF-55). */
  protected readonly sortState = computed<TableSort<VersionSortColumn>>(() => {
    const s = parseVersionSort(this.sort(), this.model());
    return s.column === 'committed' && !this.dated() ? { column: 'published', direction: s.direction } : s;
  });
  /** The text as typed: the table follows at once, the address with it. The server is asked only where `asksServer` says so. */
  protected readonly draft = linkedSignal(() => this.q() ?? '');
  protected readonly text = computed(() => this.draft().trim());
  /**
   * The text is searched by the server (Q-UI-51470): an image of the page has more tags than its row names (`aliasesMore`), so the rows
   * cannot tell which image it is a tag of. Every other list holds what it is filtered by, and the browser filters it.
   */
  private readonly asksServer = computed(
    () => this.api.searchesTags && this.images() && this.text() !== '' && this.text().length <= LONGEST_TAG && this.rows().some((r) => r.aliasesMore),
  );
  /** The text no key followed for a moment: the one the server is asked for. */
  private readonly asked = signal<string | null>(null);
  private readonly tagQuestion = computed(
    () => {
      const id = this.pkg()?.id;
      return id !== undefined && this.asksServer() && this.asked() === this.text() ? { id, q: this.text() } : undefined;
    },
    { equal: (a, b) => a === b || (!!a && !!b && a.id === b.id && a.q === b.q) },
  );
  /** The images one of whose tags holds the text, as the server answers them; a text that replaces it ends its walk. */
  private readonly tagSearch = resource({
    params: () => this.tagQuestion(),
    loader: ({ params, abortSignal }) => collectAll(whileAsked(this.imagesHolding(params), abortSignal)),
  });
  protected readonly tagFailure = failureOf(this.tagSearch);
  /** The server has not answered the text yet, the moment before it is asked included: no row of another text stands meanwhile (R-UI-217). */
  protected readonly searching = computed(() => this.asksServer() && !this.tagSearch.hasValue() && !this.tagFailure());
  protected readonly searchingText = $localize`:@@pkg.ver.searching-tags:Searching the tags.`;
  /** What "+ more" of an image's row says: how the tags the row does not name are found, or that this page cannot find them. */
  protected readonly moreTip = this.api.searchesTags
    ? $localize`:@@pkg.ver.more-tags-tip:This image has more tags than its row names. Filter tags finds each of them.`
    : $localize`:@@pkg.ver.more-tags-tip-named:This image has more tags than this page names. Filter tags finds only those named here.`;
  private imagesHolding(question: { readonly id: string; readonly q: string }): PageFetcher<PackageVersionSummary> {
    return this.api.versions(question.id, { ...this.versionQuery(), q: question.q });
  }
  /** The rows the text leaves: the server's where it was asked, else the page's own. */
  private readonly found = computed(() =>
    this.asksServer()
      ? versionRows(valueOf(this.tagSearch) ?? [], this.grades(), distTagsOf(valueOf(this.latest)?.metadata))
      : filterVersions(this.rows(), this.draft()),
  );
  protected readonly matching = computed(() => {
    const sorted = sortVersions(this.found(), this.sortState());
    // The version in use first, then the one before it, in the table's default order (R-UI-194): the history follows.
    const byDefault = this.sort() === undefined || this.sort() === null;
    return this.clamav() && byDefault
      ? [...sorted].sort((a, b) => stateRank(clamavState(a.state)) - stateRank(clamavState(b.state)))
      : sorted;
  });
  /**
   * The mark of an R package's version, Current or Archived (formats/cran.md R-CRAN-024); null for none and for another format. A Current
   * names in its tip the repositories it is current in, and in its text too where the page marks more than one version Current, a local
   * and a remote each their own (H-4660, Q-UI-2576); a page that may not name repositories (Q-UI-1632) names none.
   */
  protected cranMark(v: VersionRow): ReturnType<typeof cranVersionMark> {
    if (this.format() !== 'cran') return null;
    const where = this.repositoriesShown() && v.currentIn.length > 0 ? v.currentIn.map((r) => this.repositoryText(r)).join(', ') : null;
    return cranVersionMark(v.state, where, this.currentsDiffer());
  }
  /** The page marks more than one version Current: each mark names its repositories (H-4660, Q-UI-2576). */
  private readonly currentsDiffer = computed(() => this.rows().filter((r) => r.state === 'current').length > 1);
  /** The badge of a version's state; null where the version has none. */
  protected stateBadge(state: string | null): { readonly text: string; readonly cls: string } | null {
    const s = clamavState(state);
    if (!s) return null;
    return { text: stateText(s), cls: s === 'in_use' ? 'ok' : 'badge' };
  }
  /**
   * The matching rows as the page lists them (Q-UI-2395, the owner's word of 2026-12-26): the images a name names in the table, those only
   * commit tags name behind **Commit tags** below it, in either sort. Where no matching image has a name (an image of commit tags alone, a
   * filter only they match) the table lists them, as the tab Upstream does.
   */
  private readonly parts = computed(() => splitCommitBuilds(this.matching()));
  protected readonly tableRows = computed(() => (this.parts().named.length > 0 ? this.parts().named : this.matching()));
  protected readonly commitBuilds = computed(() => (this.parts().named.length > 0 ? this.parts().commits : []));
  protected readonly commitTagsHeading = commitTagsHeading();
  /** The commit tags are closed at first, on each package's page. */
  protected readonly commitsOpen = linkedSignal({ source: () => `${this.format()} ${this.name()}`, computation: () => false });
  /** How many rows are shown, of the table and of its commit tags; a new search or sort starts again at one page. */
  protected readonly shownCount = linkedSignal({ source: () => this.question(), computation: () => VERSION_PAGE });
  private readonly shownCommitCount = linkedSignal({ source: () => this.question(), computation: () => VERSION_PAGE });
  protected readonly shown = computed(() => this.tableRows().slice(0, this.shownCount()));
  protected readonly shownCommits = computed(() => this.commitBuilds().slice(0, this.shownCommitCount()));
  /** Whether the page may name the repositories (a Bastion that hides them does not, Q-UI-1632): the column and the fact. */
  protected readonly repositoriesShown = inject(REPOSITORIES_SHOWN);
  protected readonly showRepositories = computed(() => this.repositoriesShown() && repositoriesDiffer(this.rows()));
  /**
   * A row's command (R-UI-269, Q-UI-1633): every row of a format a client installs a package of has the verb's button; the panel reads
   * the row's version when it opens (Q-UI-1634). A file's command needs its path, which a package's version has not.
   */
  protected readonly commanded = computed(() => this.format() !== 'generic' && clientsOf(this.format()).length > 0);
  protected readonly verb = computed(() => contentShapeOf(this.format()).commandVerb);
  protected readonly readCommand = versionCommandReads();

  /**
   * The failure of the package's read, kept while its notice reads it again (R-UI-216); the reads beside the versions are read again
   * with it when they failed too, so the page that comes back is the page of a fresh load: the latest version (its distribution tags,
   * its README, its documentation's link), the README, the grades.
   */
  protected readonly loadFailure = failureOf([this.summary, this.versions], { also: [this.latest, this.readme, this.report] });
  /** The README's failure, and the latest version's that decides whether there is one: shown where the README stands. */
  protected readonly readmeFailure = failureOf([this.latest, this.readme]);
  /** The grades' failure that may pass: without it the column was left out as if the package were not scanned. */
  protected readonly reportFailure = failureOf(this.report);

  protected readonly columns = computed<readonly SortableColumn<VersionSortColumn>[]>(() => [
    {
      id: 'version',
      label: this.images()
        ? $localize`:@@pkg.ver.tag:Tag`
        : this.model()
          ? $localize`:@@repo.content.hf.version:Commit`
          : $localize`:@@pkg.ver.version:Version`,
      // A model's commit sorts by its date, in its own column, never by its hash (formats/huggingface.md Q-HF-55).
      sortable: !this.model(),
      // The size under each version is said once for the column, not by a tab stop per row (R-UI-300); a commit's "held of declared" says itself.
      ...(this.model() ? {} : { help: versionSizeHelp() }),
    },
    // The grade and the malware scan apart where they fit and in one column where they do not (Q-UI-1708), sorted by the grade; a table
    // with only one of them keeps its own column (an Ansible collection or a generic file has no grade).
    ...securityColumns('version', this.graded(), this.malwareShown(), 'vulnerabilities', true),
    // A model's commits by their date; the store's date then gives its room below 64 rem (Q-UI-308).
    ...(this.dated() ? [committedColumn()] : []),
    { id: 'published', label: this.arrived().label, sortable: true, ...(this.dated() ? { narrow: true } : {}) },
    ...(this.downloads()
      ? [
          {
            id: 'fetched' as const,
            label: $localize`:@@pkg.ver.last-download:Last download`,
            help: $localize`:@@pkg.help.last-download:When a client last downloaded this version through Quader. Never for a version nobody downloaded yet, such as one a mirror pass fetched.`,
            sortable: true,
          },
        ]
      : []),
    ...(this.showRepositories() ? [{ id: 'repositories', label: $localize`:@@pkg.ver.repositories:Repositories` }] : []),
    ...(this.commanded() ? [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true }] : []),
  ]);
  /**
   * The column of the dates the versions arrived (Q-UI-1314, Q-UI-2140), by how each row came to the repository whose date it shows: an
   * image's Pushed, Copied or Fetched, one word for the column where the rows share it, else **Stored** with each row's word under its
   * date; every other format's Published. While no row is read, the word every format shares.
   */
  protected readonly arrived = computed(() => arrivalColumn(this.format(), this.rows().map((r) => r.arrivedBy)));
  protected readonly arrivalWord = arrivalWord;
  protected readonly imagesText = $localize`:@@pkg.ver.images:Images`;
  protected readonly caption = computed(() =>
    this.images()
      ? this.imagesText
      : this.model()
        ? $localize`:@@repo.content.hf.versions:Commits`
        : $localize`:@@pkg.ver.caption:Versions`,
  );
  protected readonly filterLabel = computed(() =>
    this.images()
      ? $localize`:@@pkg.ver.filter-tags:Filter tags`
      : this.model()
        ? $localize`:@@pkg.ver.filter-commits:Filter commits`
        : $localize`:@@pkg.ver.filter:Filter versions`,
  );
  protected readonly detailsHeading = $localize`:@@pkg.details:Details`;
  /** The package's owners in its Details, where the page provides them (the main installation's, R-API-048). */
  protected readonly ownersAct = inject(PACKAGE_OWNERS_ACT, { optional: true });
  /**
   * The package and every repository that holds it: the act asks only those that keep owners (R-AUTHZ-018), by their class and
   * format, as a repository that holds no newest version is no less local. By value: reading the package again (R-UI-213) gives the
   * act no new inputs unless its name or its repositories changed.
   */
  protected readonly ownersInputs = computed<PackageOwnersActInputs | null>(
    () => {
      const p = this.pkg();
      if (!p) return null;
      return { name: p.key ?? p.name, repositories: p.repositories };
    },
    { equal: (a, b) => a === b || (!!a && !!b && a.name === b.name && a.repositories.join('\n') === b.repositories.join('\n')) },
  );
  protected readonly detailsText = computed(() => {
    if (!this.repositoriesShown()) return $localize`:@@pkg.details-hint-no-repositories:The package's keywords and when it was first published.`;
    if (this.ownersAct?.offered()) {
      return this.downloads()
        ? $localize`:@@pkg.details-hint-owners:The repositories that hold the package, its keywords, its downloads and its owners.`
        : $localize`:@@pkg.details-hint-owners-no-downloads:The repositories that hold the package, its keywords and its owners.`;
    }
    return this.downloads()
      ? $localize`:@@pkg.details-hint:The repositories that hold the package, its keywords and its downloads.`
      : $localize`:@@pkg.details-hint-no-downloads:The repositories that hold the package and its keywords.`;
  });
  protected readonly emptyText = computed(() =>
    this.leftOut()
      ? listLeftOutText(this.images() ? 'images' : this.model() ? 'commits' : 'versions')
      : this.images()
        ? $localize`:@@pkg.ver.none-matching-tags:No image has a tag that matches “${this.draft().trim()}:text:”.`
        : this.model()
          ? $localize`:@@pkg.ver.none-matching-commits:No commit or ref matches “${this.draft().trim()}:text:”.`
          : $localize`:@@pkg.ver.none-matching:No version matches “${this.draft().trim()}:text:”.`,
  );

  protected readonly neverTitle = $localize`:@@pkg.ver.never-title:No client has downloaded this version through Quader yet.`;
  /** The page of a tag, for the image's leading tag (quader-image-tags). */
  protected readonly versionLinkOf = (version: string): string[] => this.versionLink(version);
  protected versionLink(version: string): string[] {
    return versionCommands(this.project(), this.format(), this.name(), version);
  }
  /**
   * A Go module's other major versions the project holds (formats/go.md R-GO-019): the root and its `/vN` paths, read once with the
   * module by the start of their path; a refused or failed read names none.
   */
  protected readonly majors = resource({
    params: () => (this.format() === 'go' ? { project: this.project(), name: this.name() } : undefined),
    loader: async ({ params }) => {
      const page = await this.api.list({ project: params.project, format: ['go'], namePrefix: majorRoot(params.name), sort: 'name' })(
        null,
        DEFAULT_PAGE_LIMIT,
      );
      return otherMajors(params.name, page.items.map((p) => p.name));
    },
  });
  protected readonly majorsShown = computed(() => (this.majors.hasValue() ? this.majors.value() : []));
  protected majorLink(name: string): string[] {
    return packageCommands(this.project(), this.format(), name);
  }
  protected repositoryText(qualified: string): string {
    return repositoryLabel(qualified, this.project());
  }
  /** A repository's page, inside its own project. */
  protected repositoryLink(qualified: string): string[] {
    const i = qualified.indexOf('/');
    return ['/projects', qualified.slice(0, i), 'repositories', qualified.slice(i + 1)];
  }
  protected readonly ansibleDocsLink = computed(() => {
    const d = valueOf(this.latest);
    return d?.format === 'ansible' && d.metadata.docs && d.metadata.docs.state !== 'none'
      ? versionCommands(this.project(), d.format, d.name, d.version)
      : null;
  });

  /** What the package's summary says changed: a version, the latest, a download. The list of versions is read again only then. */
  private readonly stamp = computed(() => {
    const p = this.pkg();
    return p ? `${p.versionCount} ${p.latestVersion} ${p.updatedAt} ${p.downloadCount}` : '';
  });

  /** The live reads since the versions were last read for a mark a cleanup run set. */
  private ticks = 0;
  /** A version carries a cleanup rule's mark. */
  private readonly marked = computed(() => (valueOf(this.versions)?.items ?? []).some((v) => !!v.cleanup));
  private readonly reread = live({
    reload: async () => {
      const id = this.pkg()?.id;
      if (id) await this.readVersionsAgain(id);
    },
    every: () => null,
  });
  /** Reads the versions again in place, and with them the images the server found for the text (R-UI-213). */
  private async readVersionsAgain(id: string): Promise<void> {
    const question = untracked(this.tagQuestion);
    await Promise.all([
      refreshResource(this.versions, () => collectList(this.api.versions(id, this.versionQuery()))),
      ...(question && untracked(() => this.tagSearch.hasValue())
        ? [refreshResource(this.tagSearch, () => collectAll(this.imagesHolding(question)))]
        : []),
    ]);
  }
  /** After Keep: the versions are read again at once, so the badge goes. */
  protected readonly kept = (): void => void this.reread.now();

  /** The main installation's read of a model's background downloads; null where the application has none (the Bastion's). */
  private readonly modelDownloading = inject(MODEL_DOWNLOADING, { optional: true });
  /** A background download of the model waits or runs (formats/huggingface.md R-HF-014): its commits are read every few seconds. */
  private readonly downloading = signal(false);
  /** The package read, by its ID: a new read of the same package is no new package. */
  private readonly packageId = computed(() => this.pkg()?.id);
  /**
   * While a background download of a model runs, its package and commits are read again fast, slower the longer it runs (R-UI-213):
   * the size held of each commit grows as its files are stored, and a commit appears once its first file is.
   */
  private readonly modelWatch = live({
    reload: async () => {
      const p = this.pkg();
      if (!p || !this.modelDownloading) return;
      const running = await this.modelDownloading(p.repositories, p.name);
      if (running || this.downloading()) {
        await refreshResource(this.summary, () => this.api.lookup(this.format(), this.name()));
        await this.readVersionsAgain(p.id);
      }
      this.downloading.set(running);
    },
    every: slowingWhile(() => this.downloading()),
    when: () => this.model() && this.modelDownloading !== null,
  });

  constructor() {
    // The package is read again every minute while the page is seen (R-UI-213): its summary and the grades, one request each, and
    // its versions (a request per 500) only when the summary says a version was added, removed or downloaded. While a remote renews
    // the upstream's page of the package, and once after, every 3 s with its versions: a yank, a deprecation or the mark of a version
    // the upstream no longer offers changes no summary (Q-UI-2206).
    live({
      reload: async () => {
        const id = this.pkg()?.id;
        if (!id) return;
        const before = this.stamp();
        await refreshResource(this.summary, () => this.api.lookup(this.format(), this.name()));
        const reads: Promise<void>[] = [];
        if (this.report.hasValue()) {
          reads.push(refreshResource(this.report, () => noneOnRefusal(this.vulnerabilityApi.packageReport(id))));
        }
        // A cleanup rule's marks change no summary (storage.md R-STOR-041): while a version carries one its Keep or its deletion is
        // read every minute, and a mark a run sets shows within the fifth minute.
        this.ticks = (this.ticks + 1) % MARKS_EVERY;
        if (this.stamp() !== before || this.renewal() || this.clamav() || this.marked() || this.ticks === 0) {
          reads.push(this.readVersionsAgain(id));
        }
        await Promise.all(reads);
      },
      every: () => (this.renewal() ? LIVE_FAST_MS : LIVE_IDLE_MS),
    });
    // The server is asked for a text once no key followed it for a moment, for the address's own at once (Q-UI-51470).
    let opened = false;
    effect((onCleanup) => {
      const text = this.text();
      if (!opened || text === '') {
        opened = true;
        this.asked.set(text);
        return;
      }
      const timer = setTimeout(() => this.asked.set(text), SEARCH_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });
    // The page records the package it opened in "recently opened" (R-UI-007) and names it in the trail.
    effect(() => {
      const s = valueOf(this.summary);
      if (s) untracked(() => this.packageOpened.emit(s));
    });
    // A model's page asks at once whether a background download of it runs (formats/huggingface.md R-HF-014), not a minute later.
    effect(() => {
      if (this.packageId() !== undefined && this.model()) untracked(() => void this.modelWatch.now());
    });
  }

  protected onFilter(value: string): void {
    this.draft.set(value);
    void this.router.navigate([], { queryParams: { q: value.trim() === '' ? null : value }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected changeSort(next: TableSort<VersionSortColumn>): void {
    void this.router.navigate([], { queryParams: { sort: versionSortParam(next, this.model()) }, queryParamsHandling: 'merge' });
  }

  protected more(): void {
    this.shownCount.update((n) => n + VERSION_PAGE);
  }

  protected moreCommits(): void {
    this.shownCommitCount.update((n) => n + VERSION_PAGE);
  }

  /** What the rows shown answer: the search and the sort. */
  private question(): readonly [string, TableSort<VersionSortColumn>] {
    return [this.draft(), this.sortState()];
  }
}

/** Reads the pages while the question stands: the walk of a list of many tags ends with the text it was asked for. */
function whileAsked<T>(read: PageFetcher<T>, asked: AbortSignal): PageFetcher<T> {
  return (cursor, limit) => {
    asked.throwIfAborted();
    return read(cursor, limit);
  };
}
