import { DecimalPipe } from '@angular/common';
import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TimeAgo } from '../../shared/ui/time-ago';
import { PackageSort, PackageSummary } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { splitRef } from '../../api/refs';
import { PagedResource } from '../../shared/paged-resource';
import { DataTable, TableColumn, TableSort } from '../../shared/ui/data-table';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { RowDescription } from '../../shared/ui/row-description';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { MalwareMark, malwareColumn, malwareShown } from '../../shared/malware/malware-mark';
import { NoValue } from '../../shared/ui/no-value';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { gradeColumnHelp, gradeRank } from '../../shared/vulnerability/grade-words';
import { systemClosed } from '../../core/system-clients';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { ClientCommandMenu } from '../packages/client-command-menu';
import { packageCommands } from '../../features/packages/package-links';
import { ContentShape, emptyContentText } from './content-shape';
import { RepositoryItemVersions } from './repository-item-versions';

/** How long a change of the filter waits before it asks the server. */
export const FILTER_DEBOUNCE_MS = 250;

/** The sorts of the list: the server's, and the grade, which the browser sorts (Q-UI-373). */
export type ItemSort = PackageSort | 'grade' | '-grade';

/** Sorting by grade loads the list in pages of this size, up to GRADE_SORT_MAX entries, and sorts them in the browser (Q-UI-373, H-980). */
const GRADE_SORT_PAGE = 500;
export const GRADE_SORT_MAX = 1000;

/**
 * The items of a repository of a package format (R-UI-052), a view both applications compose (R-UI-223, Q-UI-1630): its images or
 * packages, with a filter and paging on the server
 * (R-API-029; `repository` expands a virtual repository to its members, and a remote repository answers with what it has cached),
 * the latest version, the number of versions, the grade of each item's latest version (R-UI-094), the button of the latest version's
 * commands (Pull, Install; Q-UI-1066), and a row that opens the item's versions, each with the same button. The filter and the sort live in the URL (R-UI-003), owned by the content page. The column of
 * grades appears only when the answer carries them (Q-UI-377), and sorting by it loads the list up to 1,000 entries and sorts in the
 * browser, worst last ascending and first descending (Q-UI-373). It reads through `PackageReads` and acts nowhere: the act that fills the
 * list (Upload collection, Upload package) is the page's, projected as `[listActs]` at the end of the toolbar (Q-UI-1402).
 */
@Component({
  selector: 'quader-repository-items',
  imports: [TimeAgo, DecimalPipe, RouterLink, DataTable, DeprecationMark, GradeLabel, RowDescription, MalwareMark, NoValue, RepositoryItemVersions, ClientCommandMenu],
  template: `
    <div class="toolbar">
      <div class="filter">
        <input
          class="text-input"
          type="search"
          [attr.aria-label]="shape().filterLabel"
          [attr.placeholder]="shape().filterLabel"
          [value]="draft()"
          (input)="onFilter($any($event.target).value)"
        />
        <span class="material-icons" aria-hidden="true">search</span>
      </div>
      <!-- The act that fills the list from the screen (Upload collection, R-ANS-061), where a generic repository's folder has Upload
           files: the page's, projected at the end of the toolbar (Q-UI-512, Q-UI-1320, Q-UI-1630). -->
      <ng-content select="[listActs]" />
    </div>

    <quader-data-table
      [caption]="caption()"
      [columns]="columns()"
      [sort]="sort()"
      (sortChange)="changeSort($event)"
      [loaded]="list.loaded()"
      [loading]="list.loading()"
      loadingText="Loading the repository's content."
      i18n-loadingText="@@repo.content.loading"
      [error]="list.error()"
      [empty]="list.items().length === 0"
      [emptyText]="q() ? shape().emptyFilteredText : emptyText()"
      [hasMore]="list.hasMore()"
      (more)="list.more()"
      (retry)="list.more()"
    >
      @for (p of rows(); track p.id) {
        <tr>
          <th scope="row" class="wrap-name">
            <div class="name-cell">
              <button
                type="button"
                class="btn btn-tertiary btn-icon on-line"
                [attr.aria-expanded]="isOpen(p.id)"
                [attr.aria-controls]="'versions-' + p.id"
                [attr.aria-label]="openLabel(p)"
                (click)="toggle(p.id)"
              >
                <span class="material-icons expand-chevron" aria-hidden="true">expand_more</span>
              </button>
              <span>
                <a class="item-name" [routerLink]="detailLink(p)" translate="no">{{ p.name }}</a>
                <!-- The deprecation of its latest version (R-API-085, Q-UI-1300). -->
                &ngsp;<quader-deprecation-mark [deprecation]="p.deprecation" />
                @if (p.description; as d) {
                  <quader-row-description class="item-description" [text]="d" [of]="p.name" />
                }
              </span>
            </div>
          </th>
          <td translate="no">{{ p.latestVersion }}</td>
          <td class="num">{{ p.versionCount | number }}</td>
          @if (graded()) {
            <td>
              @if (p.vulnerabilityGrade; as g) {
                <quader-grade [grade]="g" [image]="p.format === 'oci'" [format]="p.format" />
              }
            </td>
          }
          @if (malware()) {
            <td>
              @if (p.malware; as m) {
                <quader-malware-mark [malware]="m" kind="package" [newest]="p.latestVersion" [image]="p.format === 'oci'" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          <td>
            <quader-time-ago [at]="p.updatedAt" absolute="title" />
          </td>
          @if (downloads()) {
            <td class="num">{{ p.downloadCount | number }}</td>
          }
          <!-- The commands of the item's latest version, the version of the column Latest, without opening the row (Q-UI-1066); none
               where no client is answered (Q-UI-898, Q-UI-965). -->
          @if (!closed()) {
            <td class="actions">
              <quader-client-command-menu
                [format]="p.format"
                [name]="p.name"
                [version]="p.latestVersion"
                [kind]="p.kind ?? null"
                [repository]="repository()"
                [verb]="shape().commandVerb"
              />
            </td>
          }
        </tr>
        <tr class="expansion">
          <td [attr.colspan]="columns().length">
            <div [id]="'versions-' + p.id" class="collapse-region" [class.open]="isOpen(p.id)">
              <div>
                @if (opened().has(p.id)) {
                  <quader-repository-item-versions [pkg]="p" [repository]="repository()" [shape]="shape()" [scanned]="graded()" [disabled]="disabled()" />
                }
              </div>
            </div>
          </td>
        </tr>
      }
    </quader-data-table>
    @if (gradeSorted() && list.hasMore()) {
      <p class="content-note" i18n="@@repo.content.grade-sort-partial">
        Sorted by grade among the first {{ list.items().length }} entries; the list holds more.
      </p>
    }
  `,
  styleUrl: './repository-lists.scss',
})
export class RepositoryItems {
  private readonly api = inject(PackageReads);

  /** The qualified name of the repository. */
  readonly repository = input.required<string>();
  readonly format = input.required<string>();
  readonly shape = input.required<ContentShape>();
  /** The format is matched against advisories: the column of findings is shown. */
  readonly scanned = input(false);
  /** The filter and the sort, from the URL of the page. */
  readonly q = input<string>('');
  readonly sortParam = input<ItemSort>('name');
  /**
   * What the empty state says fills the repository, for this caller (R-UI-144, Q-UI-555): `publisher` who may publish to it,
   * `other` who may not, `none` for a disabled repository. It offers no button: **Set up client** is the header's.
   */
  readonly fill = input<'publisher' | 'other' | 'none'>('other');
  /** The repository is disabled: no row offers an install or pull command (Q-UI-965). */
  readonly disabled = input(false);
  /**
   * The rows say how often each item was downloaded: the column **Downloads**. An application whose data carry no download count (the
   * Bastion's) passes false (Q-UI-1449).
   */
  readonly downloads = input(true);
  /** Counts the changes the page made itself (a collection uploaded): the list is read again on each. */
  readonly revision = input(0);
  /** No client reaches the items: a system repository that answers no client (Q-UI-898), or a disabled one. */
  private readonly system = systemClosed(() => this.repository());
  protected readonly closed = computed(() => this.system() || this.disabled());
  readonly filterChange = output<string>();
  readonly sortParamChange = output<ItemSort>();

  protected readonly list = new PagedResource<PackageSummary>();
  /** The filter as typed; the URL follows after a short pause. */
  protected readonly draft = signal('');
  /** The items whose versions are open now. */
  private readonly open = signal<ReadonlySet<string>>(new Set());
  /** The items whose versions were opened at least once: the first request is lazy, and a closed item keeps its list. */
  protected readonly opened = signal<ReadonlySet<string>>(new Set());
  private debounce: ReturnType<typeof setTimeout> | undefined;

  protected readonly sort = computed<TableSort>(() => {
    const raw = this.sortParam();
    return { column: raw.replace('-', ''), direction: raw.startsWith('-') ? 'desc' : 'asc' };
  });
  protected readonly caption = computed(() => this.shape().itemsLabel);
  protected readonly emptyText = computed(() => emptyContentText(this.shape(), this.fill()));
  /** The answer carries grades: a signed-in caller of an installation that scans, for a format it scans (Q-VULN-158, Q-UI-377). */
  protected readonly graded = computed(() => this.scanned() && this.list.items().some((p) => p.vulnerabilityGrade !== undefined));
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The rows carry the malware state of their newest version (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list.items()));
  protected readonly gradeSorted = computed(() => this.sortParam().replace('-', '') === 'grade');
  /** The rows in the order asked: the server's, or by grade (R-VULN-038), then by name. */
  protected readonly rows = computed<readonly PackageSummary[]>(() => {
    const items = this.list.items();
    if (!this.gradeSorted()) return items;
    const sign = this.sortParam().startsWith('-') ? -1 : 1;
    return [...items].sort(
      (a, b) => sign * (gradeRank(a.vulnerabilityGrade) - gradeRank(b.vulnerabilityGrade)) || a.name.localeCompare(b.name),
    );
  });
  protected readonly columns = computed<readonly TableColumn[]>(() => {
    const s = this.shape();
    const columns: TableColumn[] = [
      // The name takes 10 rem at least, which keeps the list a table at 1,440 px in German with its eight columns, and wraps beyond
      // (Q-UI-303, Q-UI-1666); it takes the room the others leave at their natural widths, and its description is bounded under it
      // (R-UI-275). The date is the day, its time the title.
      { id: 'name', label: s.itemLabel, sortable: true, width: '10rem', prefer: true },
      { id: 'latest', label: $localize`:@@repo.content.col.latest:Latest` },
      { id: 'versions', label: s.versionsLabel, numeric: true },
    ];
    if (this.graded()) {
      columns.push({
        id: 'grade',
        label: $localize`:@@repo.content.col.vulnerabilities:Vulnerabilities`,
        help: gradeColumnHelp('package'),
        sortable: true,
      });
    }
    if (this.malware()) columns.push(malwareColumn('package'));
    columns.push({ id: 'updatedAt', label: $localize`:@@repo.content.col.updated:Updated`, sortable: true });
    if (this.downloads()) columns.push({ id: 'downloads', label: $localize`:@@repo.content.col.downloads:Downloads`, numeric: true });
    if (!this.closed()) columns.push({ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true });
    return columns;
  });

  constructor() {
    effect(() => {
      const repository = this.repository();
      const q = this.q();
      const sort = this.sortParam();
      const format = this.format();
      // The format's catalog entry can arrive after the first request: a list asked before it knew that the format is scanned
      // is asked again with the grades (R-UI-094).
      const scanned = this.scanned();
      this.revision();
      untracked(() => {
        this.draft.set(q);
        this.open.set(new Set());
        this.opened.set(new Set());
        const byGrade = sort.replace('-', '') === 'grade';
        const fetcher = this.api.list({
          repository: [repository],
          format: [format],
          q: q || undefined,
          sort: byGrade ? 'name' : (sort as PackageSort),
          include: scanned ? ['vulnerabilities'] : [],
        });
        void (byGrade ? this.loadForGrade(fetcher) : this.list.start(fetcher));
      });
    });
    // A client's push or pull adds an item or a version, a scan changes a grade: the rows shown are read again in place (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_SLOW_MS });
  }

  /** The whole list up to GRADE_SORT_MAX entries, so that the browser sorts it by grade (Q-UI-373). */
  private async loadForGrade(fetcher: ReturnType<PackageReads['list']>): Promise<void> {
    await this.list.start(fetcher, GRADE_SORT_PAGE);
    while (this.list.hasMore() && !this.list.error() && this.list.items().length < GRADE_SORT_MAX) await this.list.more();
  }

  protected isOpen(id: string): boolean {
    return this.open().has(id);
  }

  protected toggle(id: string): void {
    const next = new Set(this.open());
    if (next.has(id)) {
      next.delete(id);
    } else {
      next.add(id);
      this.opened.update((o) => new Set([...o, id]));
    }
    this.open.set(next);
  }

  protected openLabel(p: PackageSummary): string {
    return $localize`:@@repo.content.open-versions:Show the versions of ${p.name}:name:`;
  }

  protected detailLink(p: PackageSummary): string[] {
    return packageCommands(splitRef(this.repository()).project, p.format, p.key ?? p.name);
  }

  protected onFilter(value: string): void {
    this.draft.set(value);
    clearTimeout(this.debounce);
    this.debounce = setTimeout(() => this.filterChange.emit(value.trim()), FILTER_DEBOUNCE_MS);
  }

  protected changeSort(next: TableSort): void {
    this.sortParamChange.emit(`${next.direction === 'desc' ? '-' : ''}${next.column}` as ItemSort);
  }
}
