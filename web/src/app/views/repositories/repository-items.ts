import { DecimalPipe } from '@angular/common';
import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PackageSort, PackageSummary } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import type { SortKey } from '../../api/types';
import { splitRef } from '../../api/refs';
import { PagedResource } from '../../shared/paged-resource';
import { DataTable, SortableColumn, TableSort, sortValue, tableSortOf } from '../../shared/ui/data-table';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { breakParts } from '../../shared/break-parts';
import { KindMark } from '../packages/kind-mark';
import { RowDescription } from '../../shared/ui/row-description';
import { SearchText, SearchTextHint } from '../../shared/ui/search-text';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { NoValue } from '../../shared/ui/no-value';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { gradesShown } from '../../shared/vulnerability/grade-words';
import { SecurityCell, packageSecurityColumns } from '../../shared/vulnerability/security-cell';
import { systemClosed } from '../../core/system-clients';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { ClientCommandMenu } from '../packages/client-command-menu';
import { LatestCell, latestColumn } from '../packages/package-list-cells';
import { latestName } from '../packages/commit-name';
import { packageCommands } from '../../features/packages/package-links';
import { clientsOf } from '../../features/setup/clients';
import { ContentShape, emptyContentText } from './content-shape';
import { RepositoryItemVersions } from './repository-item-versions';

/** How long a change of the filter waits before it asks the server. */
export const FILTER_DEBOUNCE_MS = 250;

/** The sorts of the list, all the server's: the grade too, over the whole list (Q-UI-373). */
export type ItemSort = (typeof ITEM_SORTS)[number];
/** The sorts of a repository's list, by its columns' headers and from its address. */
export const ITEM_SORTS = ['name', '-name', 'updatedAt', '-updatedAt', 'grade', '-grade'] as const satisfies readonly PackageSort[];

/**
 * The items of a repository of a package format (R-UI-052), a view both applications compose (R-UI-223, Q-UI-1630): its images or
 * packages, with a filter and paging on the server
 * (R-API-029; `repository` expands a virtual repository to its members, and a remote repository answers with what it has cached),
 * the latest version, the number of versions, the grade of each item's latest version (R-UI-094), the button of the latest version's
 * commands (Pull, Install; Q-UI-1066), and a row that opens the item's versions, each with the same button. The filter and the sort live in the URL (R-UI-003), owned by the content page. The column of
 * grades appears only when the answer carries them (Q-UI-377); the server sorts by it over the whole list, worst last ascending and first
 * descending, a package without a grade last either way (Q-UI-373). It reads through `PackageReads` and acts nowhere: the act that fills the
 * list (Upload collection, Upload package) is the page's, projected as `[listActs]` at the end of the toolbar (Q-UI-1402).
 */
@Component({
  selector: 'quader-repository-items',
  imports: [DecimalPipe, RouterLink, DataTable, DeprecationMark, KindMark, GradeLabel, LatestCell, RowDescription, MalwareMark, SecurityCell, NoValue, RepositoryItemVersions, ClientCommandMenu, SearchText, SearchTextHint],
  template: `
    <div class="toolbar">
      <div class="filter">
        <input
          #bound="quaderSearchText"
          class="text-input"
          type="search"
          [quaderSearchText]="draft()"
          [attr.aria-label]="shape().filterLabel"
          [attr.placeholder]="shape().filterLabel"
          [value]="draft()"
          (input)="onFilter($any($event.target).value)"
        />
        <span class="material-icons" aria-hidden="true">search</span>
      </div>
      <quader-search-text-hint [of]="bound" />
      <!-- The act that fills the list from the screen (Upload collection, R-ANS-061), where a generic repository's folder has Upload
           files: the page's, projected at the end of the toolbar (Q-UI-512, Q-UI-1320, Q-UI-1630). -->
      <ng-content select="[listActs]" />
    </div>

    <quader-data-table
      class="package-list"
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
      @for (p of list.items(); track p.id) {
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
                <!-- A name breaks after its slashes, dots and underscores first ("symfony/" / "console"), inside a piece only where one does
                     not fit (Q-UI-969); plain text and <wbr>, so that the link's accessible name stays the name. -->
                <a class="item-name" [routerLink]="detailLink(p)" translate="no"
                  >@for (part of nameParts(p.name); track $index) {{{ part }}<wbr />}</a
                >
                <!-- The deprecation of its latest version (R-API-085, Q-UI-1300). -->
                &ngsp;<quader-deprecation-mark [format]="p.format" [deprecation]="p.deprecation" />
                <!-- A model is marked as one, so that the list tells it from an image (R-UI-287). -->
                &ngsp;<quader-kind-mark [format]="p.format" [kind]="p.kind" />
                @if (p.description; as d) {
                  <quader-row-description class="item-description" [text]="d" [of]="p.name" />
                }
              </span>
            </div>
          </th>
          <td><quader-latest-cell [package]="p" /></td>
          <td class="num">{{ p.versionCount | number }}</td>
          <!-- The newest version's grade and malware scan: with both, a cell each and one for the two in the column Security; the
               table shows the two apart where they fit, joined where they do not (Q-UI-1708). -->
          @if (graded()) {
            <td>
              @if (p.vulnerabilityGrade; as g) {
                <quader-grade [grade]="g" [image]="p.format === 'oci'" [format]="p.format" />
              } @else {
                <quader-no-value />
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
          @if (graded() && malware()) {
            <td>
              <quader-security-cell
                [grade]="p.vulnerabilityGrade"
                [malware]="p.malware"
                kind="package"
                [newest]="p.latestVersion"
                [image]="p.format === 'oci'"
                [format]="p.format"
              />
            </td>
          }
          @if (downloads()) {
            <td class="num">{{ p.downloadCount | number }}</td>
          }
          <!-- The commands of the item's latest version, the version of the column Latest, without opening the row (Q-UI-1066); none
               where no client is answered (Q-UI-898, Q-UI-965) and for a format without a client's command (R-UI-269). -->
          @if (commanded()) {
            <td class="actions">
              <quader-client-command-menu
                [format]="p.format"
                [name]="p.name"
                [version]="p.latestVersion"
                [versionName]="latestName(p)"
                [kind]="p.kind ?? null"
                [packaging]="p.modelPackaging ?? null"
                [repository]="repository()"
                [verb]="shape().commandVerb"
                [icon]="true"
              />
            </td>
          }
        </tr>
        <tr class="expansion">
          <!-- Across the row: the table spans it over the columns it shows, which a pair of columns changes (Q-UI-1708). -->
          <td data-row-span>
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
  `,
  styleUrl: './repository-lists.scss',
})
export class RepositoryItems {
  private readonly api = inject(PackageReads);

  /** The qualified name of the repository. */
  readonly repository = input.required<string>();
  readonly format = input.required<string>();
  readonly shape = input.required<ContentShape>();
  /** The latest version as the column Latest names it: the name of its commands' button (R-UI-283). */
  protected readonly latestName = latestName;
  /** A name in the pieces after which it may break: after a slash, a dot or an underscore (Q-UI-969), never after the `@` of a scope. */
  protected nameParts(name: string): string[] {
    return breakParts(name, './_');
  }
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
  /** The rows have a command: a client reaches the items, and the format's clients have their commands here (R-UI-269). */
  protected readonly commanded = computed(() => !this.closed() && clientsOf(this.format()).length > 0);
  readonly filterChange = output<string>();
  readonly sortParamChange = output<ItemSort>();

  protected readonly list = new PagedResource<PackageSummary>((p) => p.id);
  /** The filter as typed; the URL follows after a short pause. */
  protected readonly draft = signal('');
  /** The items whose versions are open now. */
  private readonly open = signal<ReadonlySet<string>>(new Set());
  /** The items whose versions were opened at least once: the first request is lazy, and a closed item keeps its list. */
  protected readonly opened = signal<ReadonlySet<string>>(new Set());
  private debounce: ReturnType<typeof setTimeout> | undefined;

  protected readonly sort = computed(() => tableSortOf(this.sortParam()));
  protected readonly caption = computed(() => this.shape().itemsLabel);
  protected readonly emptyText = computed(() => emptyContentText(this.shape(), this.fill()));
  /** The answer carries grades: a signed-in caller of an installation that scans, for a format it scans (Q-VULN-158, Q-UI-377). */
  protected readonly graded = computed(() => this.scanned() && gradesShown(this.list.items()));
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The rows carry the malware state of their newest version (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list.items()));
  protected readonly columns = computed<readonly SortableColumn<SortKey<ItemSort>>[]>(() => {
    const s = this.shape();
    const columns: SortableColumn<SortKey<ItemSort>>[] = [
      // The name takes 9 rem at least and wraps beyond (Q-UI-303, Q-UI-1666); it takes the room the others leave at their natural
      // widths, and its description is bounded under it (R-UI-275). The time stands under the latest version, which is the list's
      // sort by time, and the cells keep 12 px each side: the list is a table at 1,024 px (the owner's "Paketliste bei 1024 px:
      // Option e"). With 10 rem a German npm or NuGet list needed 698 px of the 697; with 9 rem 682. Less breaks "Mehr anzeigen" (99 px)
      // and "portal/gateway" inside themselves. The repository is one format's, so no format stands after the name.
      { id: 'name', label: s.itemLabel, sortable: true, width: '9rem', prefer: true },
      latestColumn(true),
      { id: 'versions', label: s.versionsLabel, numeric: true },
    ];
    columns.push(...packageSecurityColumns(this.graded(), this.malware(), true));
    if (this.downloads()) columns.push({ id: 'downloads', label: $localize`:@@repo.content.col.downloads:Downloads`, numeric: true });
    if (this.commanded()) columns.push({ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true });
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
        const fetcher = this.api.list({
          repository: [repository],
          format: [format],
          q: q || undefined,
          sort,
          include: scanned ? ['vulnerabilities'] : [],
        });
        void this.list.start(fetcher);
      });
    });
    // A client's push or pull adds an item or a version, a scan changes a grade: the rows shown are read again in place (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_SLOW_MS });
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

  protected changeSort(next: TableSort<SortKey<ItemSort>>): void {
    this.sortParamChange.emit(sortValue(next));
  }
}
