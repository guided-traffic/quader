import { Component, LOCALE_ID, computed, effect, inject, input, resource, untracked } from '@angular/core';
import { SecurityCell, securityColumns } from '../../shared/vulnerability/security-cell';
import { formatNumber } from '@angular/common';
import { LIVE_FAST_MS, live, refreshResource } from '../../core/live-refresh';
import { RouterLink } from '@angular/router';
import { TimeAgo } from '../../shared/ui/time-ago';
import { PackageSummary, PackageVersionSummary } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { splitRef } from '../../api/refs';
import { VulnerabilityGrade } from '../../api/vulnerabilities-api';
import { VulnerabilityReads } from '../../api/vulnerability-reads';
import { systemClosed } from '../../core/system-clients';
import { PagedResource, readAgainWhileFailed } from '../../shared/paged-resource';
import { DataTable, SortableColumn } from '../../shared/ui/data-table';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { NoValue } from '../../shared/ui/no-value';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { checkWaits } from '../../shared/vulnerability/grade-words';
import { ClientCommandMenu } from '../packages/client-command-menu';
import { VersionSize } from '../packages/version-size';
import { versionCommands, versionsCommands } from '../../features/packages/package-links';
import { clientsOf } from '../../features/setup/clients';
import { ImageTags } from '../packages/image-tags';
import { listLeftOutText } from '../packages/list-left-out';
import { CleanupBadge } from '../packages/cleanup-badge';
import { arrivalColumn, arrivalWord, ContentShape } from './content-shape';
import { HashDetails, checksumsOf } from '../../shared/ui/hash-details';
import { imageHashes, imageTitle } from '../../shared/commit-tag';
import { HeldSize, MODEL_FORMAT, committedColumn } from '../packages/model-commit';
import { commitParts, newestCommitsFirst, rowVersionName } from '../packages/commit-name';
import { versionSizeHelp } from '../../shared/file-size';

/**
 * How many versions an opened item lists: its newest, and a link to the package's page for all of them (R-UI-215, Q-UI-1111). The
 * opened row grows the page by at most this many rows, so a list of a hundred tags never fills the screen inside a row.
 */
export const OPENED_VERSIONS = 10;

/** How many of an image's other tags its row in an opened item names before "+N more" (Q-UI-1130); the package's page names all. */
export const OPENED_OTHER_TAGS = 4;

/**
 * The versions of one item of a repository's content page, opened in its row (R-UI-052): its ten newest by the format's order
 * (R-API-029) under a head of their own and, where it holds more than they show, a link to the package's page that lists them all
 * (R-UI-215, Q-UI-1111); no scroll and no **Load more**. For an image its ten newest images (`group=content`, Q-UI-1130): the leading
 * tag with the image's other tags and its signatures' badge, the size and pushed time of the leading tag, its digest a detail behind the
 * checksums button (R-UI-283); for a package its versions, a model's commits by their branches and tags, its ten newest by their date
 * (formats/huggingface.md Q-HF-55); the grade of each in this repository (R-UI-094), and at the end of each row the button with
 * the format's client verb (**Pull**, **Install**) that opens the version's commands, one per client (`<quader-client-command-menu>`,
 * Q-UI-1066). A command is the server's install snippet (R-API-030) for this repository, so it carries this installation's real
 * address. A system repository of the project `upstream` and a disabled repository have no command: they answer no client (Q-UI-898,
 * Q-UI-965). A view both applications compose (R-UI-223, Q-UI-1630): it reads through `PackageReads` and `VulnerabilityReads`.
 */
@Component({
  selector: 'quader-repository-item-versions',
  imports: [TimeAgo, RouterLink, HashDetails, HeldSize, DataTable, DeprecationMark, GradeLabel, MalwareMark, NoValue, ClientCommandMenu, SecurityCell, VersionSize, ImageTags, CleanupBadge],
  template: `
    <quader-data-table
      [caption]="caption()"
      [columns]="columns()"
      group="item-versions"
      [loaded]="versions.loaded()"
      [loading]="versions.loading()"
      loadingText="Loading the versions."
      i18n-loadingText="@@repo.versions.loading"
      [error]="versions.error()"
      [empty]="versions.items().length === 0"
      [emptyText]="versions.leftOut() ? leftOutText() : shape().emptyText"
      (retry)="retryVersions()"
    >
      @for (v of versions.items(); track v.digest ?? v.version) {
        <tr>
          <!-- A model's commit name is words: it may wrap between them (R-UI-283). -->
          <th scope="row" [class.wrap-name]="model()">
            @if (shape().digest) {
              <!-- An image: its leading tag, its other tags and its signatures' badge (Q-UI-1130). -->
              <quader-image-tags
                [tag]="v.version"
                [linkOf]="versionLinkOf"
                [prerelease]="v.prerelease"
                [name]="pkg().name"
                [aliases]="v.aliases ?? []"
                [more]="v.aliasesMore ?? false"
                [limit]="otherTags"
                [signatures]="v.signatures ?? null"
              />
              <quader-cleanup-badge [cleanup]="v.cleanup" [changed]="kept" [compact]="true" />
            } @else {
              <!-- A commit's time one <time>, which no line breaks inside: a long summary wraps before it and never pushes it out. -->
              <a [routerLink]="versionLink(v.version)" translate="no"
                >@if (model()) {@let c = commitParts(v.refs, v.committedAt, v.publishedAt, v.commitSummary);{{ c.before }}@if (c.time) {<time [attr.datetime]="c.at">{{ c.time }}</time>}{{ c.after }}} @else {<ng-container>{{ v.version }}</ng-container>}</a
              >
              @if (v.prerelease) {
                <span class="badge" i18n="@@repo.content.prerelease">Pre-release</span>
              }
              <quader-deprecation-mark [format]="pkg().format" [deprecation]="v.deprecation" [yanked]="v.yanked" [unlisted]="v.unlisted" [upstreamGone]="v.upstreamGone" />
              <!-- A cleanup rule scheduled it for deletion (storage.md R-STOR-041), with Keep for whoever may delete it. -->
              <quader-cleanup-badge [cleanup]="v.cleanup" [changed]="kept" [compact]="true" />
            }
            <!-- Its size under it, muted, as on the package's page (Q-UI-450): the size has no column of its own; a model's commit "held of
                 declared" while files of its listing are not stored (R-HF-014). An image's digest is a
                 detail behind the checksums button at the end of the size's line (R-UI-283). -->
            <span class="secondary size-line"
              >@if (model()) {<quader-held-size [held]="v.sizeBytes ?? null" [declared]="v.declaredSizeBytes ?? null" />} @else {<quader-version-size
                  [bytes]="v.sizeBytes ?? null"
                  [partial]="v.sizePartial"
                />}@if (shape().digest && v.digest; as d) {&ngsp;<quader-hash-details
                  [hashes]="imageHashes(v, d)"
                  [label]="checksumsOf(imageTitle(v))"
                />}</span
            >
          </th>
          @if (dated()) {
            <td>
              @if (v.committedAt; as at) {
                <quader-time-ago [at]="at" absolute="title" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          <td>
            <quader-time-ago [at]="v.publishedAt" absolute="title" />
            <!-- How the row came to this repository, where the rows came differently (Q-UI-2140). -->
            @if (arrived().perRow) {
              <span class="secondary block" data-testid="item-version-arrival">{{ arrivalWord(pkg().format, v.arrivedBy) }}</span>
            }
          </td>
          <!-- The grade and the malware scan: with both, a cell each and one for the two in the column Security, as on the package's
               page; the table shows the two apart where they fit, joined where they do not (Q-UI-1708). -->
          @if (scanned()) {
            <td>
              @if (gradeOf(v.version); as g) {
                <quader-grade [grade]="g" [image]="pkg().format === 'oci'" [format]="pkg().format" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          @if (malwareCells()) {
            <td>
              @if (v.malware; as m) {
                <quader-malware-mark [malware]="m" kind="version" [image]="pkg().format === 'oci'" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          @if (malwareCells() && scanned()) {
            <td>
              <quader-security-cell [grade]="gradeOf(v.version)" [malware]="v.malware" kind="version" [image]="pkg().format === 'oci'" [format]="pkg().format" />
            </td>
          }
          <!-- A system repository and a disabled one answer every client's request 404: their versions have no command, and no row
               offers the button (Q-UI-898, Q-UI-965); nor does a format without a client's command (R-UI-269). -->
          @if (commanded()) {
            <td class="actions">
              <quader-client-command-menu
                [format]="pkg().format"
                [name]="pkg().name"
                [version]="v.version"
                [versionName]="rowVersionName(pkg().format, v)"
                [digest]="v.digest ?? null"
                [kind]="v.kind ?? null"
                [packaging]="v.modelPackaging ?? null"
                [repository]="repository()"
                [verb]="shape().commandVerb"
                [icon]="true"
              />
            </td>
          }
        </tr>
      }
    </quader-data-table>
    @if (more() > 0) {
      <p class="all-versions">
        <a [routerLink]="packageLink()">{{ allText() }}<span class="visually-hidden">: <span translate="no">{{ pkg().name }}</span></span></a>
      </p>
    }
  `,
  styles: `
    :host {
      display: block;
      padding: var(--quader-space-3) 0 var(--quader-space-3) var(--quader-space-6);
    }
    /* Under the last row, closed by a hairline as a row is: the next item's row stood without a line above it. */
    .all-versions {
      margin: 0;
      padding: var(--quader-space-3) var(--quader-space-4);
      border-block-end: 1px solid var(--quader-border);
    }
    /* The size, a line of its own under the version and its marks (Q-UI-450), with an image's checksums button at its end (R-UI-283). */
    .size-line {
      display: block;
      white-space: nowrap;
    }
    .num {
      text-align: end;
      font-variant-numeric: tabular-nums;
    }
    .actions {
      text-align: end;
      white-space: nowrap;
    }
  `,
})
export class RepositoryItemVersions {
  private readonly api = inject(PackageReads);
  private readonly vulnerabilities = inject(VulnerabilityReads);

  readonly pkg = input.required<PackageSummary>();
  /** The qualified name of the repository whose versions are shown. */
  readonly repository = input.required<string>();
  readonly shape = input.required<ContentShape>();
  /** The list carries grades: the column of grades is shown (Q-UI-377). */
  readonly scanned = input(false);
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The versions carry their malware state (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malwareCells = computed(() => malwareShown(this.malwareMarks, this.versions.items()));

  protected readonly versions = new PagedResource<PackageVersionSummary>((v) => v.digest ?? v.version, OPENED_VERSIONS);
  private readonly locale = inject(LOCALE_ID);

  /** The item's ID alone: the list above reads its rows again (R-UI-213), and a new row object is no new item. */
  private readonly pkgId = computed(() => this.pkg().id);
  /**
   * What the list above says changed about the item: a version added or removed, the latest, the grade. When it changes, the versions
   * shown here are read again in place; the list above is the one that is live, so an open row costs no requests of its own.
   */
  private readonly stamp = computed(() => {
    const p = this.pkg();
    const g = p.vulnerabilityGrade;
    return `${p.versionCount} ${p.latestVersion} ${p.updatedAt} ${g?.grade ?? ''} ${g?.checkedAt ?? ''} ${g?.state ?? ''}`;
  });
  /**
   * The grade of every version in this repository, in one request for the item (R-VULN-039), for every reader whose list carries grades:
   * a visitor without a session gets those the public levels admit (R-UI-224, Q-UI-1631).
   */
  protected readonly report = resource({
    params: () => (this.scanned() ? { id: this.pkgId(), repository: this.repository() } : undefined),
    loader: ({ params }) => this.vulnerabilities.packageReport(params.id, [params.repository]),
  });
  private readonly gradeByVersion = computed(() => {
    const report = this.report.hasValue() ? this.report.value() : undefined;
    return new Map((report?.versions ?? []).map((v) => [v.version, v.grade] as const));
  });

  protected readonly caption = computed(() => `${this.shape().versionsLabel}: ${this.pkg().name}`);
  protected readonly checksumsOf = checksumsOf;
  protected readonly imageHashes = imageHashes;
  protected readonly imageTitle = imageTitle;
  protected readonly commitParts = commitParts;
  protected readonly rowVersionName = rowVersionName;
  /** The item is a Hugging Face model: its commits are named by their branches and tags (R-UI-283, formats/huggingface.md R-HF-014). */
  protected readonly model = computed(() => this.pkg().format === MODEL_FORMAT);
  /** A commit shown carries the upstream's date: the column Committed (formats/huggingface.md Q-HF-55); the Bastion's carry none. */
  protected readonly dated = computed(() => this.model() && this.versions.items().some((v) => !!v.committedAt));
  /** How many of an image's other tags a row names (Q-UI-1130). */
  protected readonly otherTags = OPENED_OTHER_TAGS;
  /**
   * The item holds more than the rows show: the list goes on past them, or a row leaves some of its image's tags out. The link to all
   * of them stands under the list (R-UI-215, Q-UI-1111, Q-UI-1150); an image whose rows show every tag has none.
   */
  protected readonly more = computed(() => {
    if (!this.versions.loaded()) return 0;
    const cut = this.versions.items().some((v) => (v.aliases?.length ?? 0) > OPENED_OTHER_TAGS || v.aliasesMore === true);
    return this.versions.hasMore() || cut ? this.pkg().versionCount : 0;
  });
  /** "All 103 tags", "All 33 versions": the count the row above shows, which for an image counts its tags. */
  protected readonly allText = computed(() => this.shape().allVersionsText(formatNumber(this.more(), this.locale)));
  /** The package's page, which lists every version with filter, sort and **Load more** (R-UI-110). */
  protected packageLink(): string[] {
    return versionsCommands(splitRef(this.repository()).project, this.pkg().format, this.pkg().key ?? this.pkg().name);
  }
  /** The page of a tag, for the image's leading tag (quader-image-tags). */
  protected readonly versionLinkOf = (version: string): string[] => this.versionLink(version);
  /** The page of a version (R-UI-111). */
  protected versionLink(version: string): string[] {
    return versionCommands(splitRef(this.repository()).project, this.pkg().format, this.pkg().key ?? this.pkg().name, version);
  }
  /**
   * The column of the dates the rows came to this repository (Q-UI-1314, Q-UI-2140): the rows' one word (an image's Pushed, Copied or
   * Fetched), or **Stored** with each row's word under its date where they came differently.
   */
  protected readonly arrived = computed(() =>
    arrivalColumn(this.pkg().format, this.versions.items().map((v) => v.arrivedBy), this.shape().publishedLabel),
  );
  protected readonly arrivalWord = arrivalWord;
  protected readonly columns = computed<readonly SortableColumn<'committed' | 'vulnerabilities'>[]>(() => {
    const s = this.shape();
    const columns: SortableColumn<'committed' | 'vulnerabilities'>[] = [{ id: 'version', label: s.versionLabel, ...(this.model() ? {} : { help: versionSizeHelp() }) }];
    // A model's commits stand newest first by their date, which its own column shows (formats/huggingface.md Q-HF-55).
    if (this.dated()) columns.push(committedColumn(false));
    columns.push({ id: 'published', label: this.arrived().label });
    // The grade and the malware scan apart where they fit and in one column where they do not (Q-UI-1708); a table with only one of
    // them keeps its own.
    columns.push(...securityColumns('version', this.scanned(), this.malwareCells(), 'vulnerabilities', false));
    if (this.commanded()) columns.push({ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true });
    return columns;
  });
  protected readonly leftOutText = computed(() => listLeftOutText(this.shape().digest ? 'images' : this.model() ? 'commits' : 'versions'));
  /** A system repository of the project `upstream` (R-UI-193): no command for any of its versions (Q-UI-898). */
  protected readonly system = systemClosed(() => this.repository());
  /** The repository is disabled and answers no client: no command either (Q-UI-965). */
  readonly disabled = input(false);
  /** No client reaches the versions: a system repository that answers no client, or a disabled one. */
  protected readonly closed = computed(() => this.system() || this.disabled());
  /** The rows have a command: a client reaches the versions, and the format's clients have their commands here (R-UI-269). */
  protected readonly commanded = computed(() => !this.closed() && clientsOf(this.pkg().format).length > 0);

  constructor() {
    // A read beside the page's own that failed reads again by itself (R-UI-216).
    readAgainWhileFailed(this.report);
    let shownStamp: string | null = null;
    effect(() => {
      const stamp = this.stamp();
      untracked(() => {
        if (shownStamp !== null && shownStamp !== stamp) void this.readAgain();
        shownStamp = stamp;
      });
    });
    effect(() => {
      const id = this.pkgId();
      const repository = this.repository();
      const images = this.shape().digest;
      const model = this.model();
      untracked(() => {
        // The newest first by the format's order (R-API-029); an image's list by content, one row per manifest with its digest
        // (Q-API-432) and its kind, so that a chart's row offers Helm's commands (R-OCI-042), the images a name names before those only
        // commit tags name (Q-UI-115200). A short or empty page with a cursor is read on until the ten are there (R-API-010,
        // `PagedList`). A model's ten newest commits by their date, never by their hash: every
        // commit is read and sorted here (formats/huggingface.md Q-HF-55).
        const query = { repository: [repository], sort: '-version' as const };
        const fetch = images
          ? this.api.namedImagesFirst(id, { ...query, include: ['kind'] })
          : this.api.versions(id, { ...query, ...(model ? { include: ['refs', 'declaredSize'] } : {}) });
        void this.versions.start(model ? newestCommitsFirst(fetch) : fetch);
      });
    });
    // While a version shown here waits for its scan (queued, scanning), its grade passes on its own: the rows are read again every
    // few seconds, not only when the row above changes (R-UI-213, Q-UI-1151); otherwise the row above's changes are enough.
    live({ reload: () => this.readAgain(), every: () => (this.waiting() ? LIVE_FAST_MS : null) });
  }

  /** A version shown here waits for its scan: its grade's state passes on its own (R-VULN-039, `checkWaits`). */
  private readonly waiting = computed(() => {
    const grades = this.gradeByVersion();
    return this.versions.items().some((v) => {
      const g = grades.get(v.version);
      return g !== undefined && checkWaits(g.state);
    });
  });

  /**
   * The list's Retry (R-UI-216): the versions, and their grades when their read failed with them, so the rows that come back carry
   * their grades as a fresh load does (Q-UI-1196).
   */
  /** After Keep: the versions are read again in place, so the badge goes. */
  protected readonly kept = (): void => void this.readAgain();

  protected retryVersions(): void {
    void this.versions.reload();
    if (this.report.error()) this.report.reload();
  }

  /** The versions and their grades again, in place; a failure keeps what is shown, and the next change of the row tries again. */
  private async readAgain(): Promise<void> {
    try {
      await this.versions.refresh();
      const params = { id: this.pkgId(), repository: this.repository() };
      if (this.report.hasValue()) await refreshResource(this.report, () => this.vulnerabilities.packageReport(params.id, [params.repository]));
      // Grades whose read failed are read again with the versions, not only on the person's Retry.
      else if (this.report.error()) this.report.reload();
    } catch {
      // Keep what is shown.
    }
  }

  protected gradeOf(version: string): VulnerabilityGrade | undefined {
    return this.gradeByVersion().get(version);
  }
}
