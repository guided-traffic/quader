import { Component, computed, inject, input, output } from '@angular/core';
import type { PackageSortKey } from '../../api/package-reads';
import { PackageSummary } from '../../api/packages-api';
import { PagedResource } from '../../shared/paged-resource';
import { SignatureBadge } from '../signatures/signature-badge';
import { DataTable, SortableColumn, TableSort } from '../../shared/ui/data-table';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { KindMark } from './kind-mark';
import { RowDescription } from '../../shared/ui/row-description';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { NoValue } from '../../shared/ui/no-value';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { gradesShown } from '../../shared/vulnerability/grade-words';
import { SecurityCell, packageSecurityColumns } from '../../shared/vulnerability/security-cell';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { packageCommands } from '../../features/packages/package-links';
import { clientsOf } from '../../features/setup/clients';
import { contentShapeOf } from '../repositories/content-shape';
import { ClientCommandMenu } from './client-command-menu';
import { latestName } from './commit-name';
import { FormatWord, LatestCell, latestColumn } from './package-list-cells';
import { PackageName } from './package-name';
import { PackageTags } from './package-tags';
import { versionCommandReads } from './version-command';

/**
 * The table of a list of packages (R-UI-006, R-UI-223): what a reader chooses a package by (Q-UI-314), a row per package of the list the
 * page reads, sorted by the column headers, "Load more" and its Retry the table's. The page owns the list, its filters and its sort.
 */
@Component({
  selector: 'quader-package-table',
  imports: [ClientCommandMenu, DataTable, DeprecationMark, FormatWord, KindMark, GradeLabel, LatestCell, MalwareMark, NoValue, PackageName, PackageTags, RowDescription, SecurityCell, SignatureBadge],
  template: `
    <quader-data-table
      class="package-list"
      [caption]="tableCaption"
      [columns]="columns()"
      [sort]="sort()"
      [loaded]="list().loaded()"
      [loading]="list().loading()"
      loadingText="Loading the packages."
      i18n-loadingText="@@pkg.list.loading"
      [error]="list().error()"
      [empty]="list().items().length === 0"
      [emptyText]="emptyText()"
      [hasMore]="list().hasMore()"
      (sortChange)="sortChange.emit($event)"
      (more)="list().more()"
      (retry)="retry.emit()"
    >
      @for (row of list().items(); track row.id) {
        <!-- What a reader chooses a package by (Q-UI-314): its name and description, format, latest version, when it
             changed. Counts and the first publication are on the package's page. The format stands after the name and the time
             under the version (the owner's "Paketliste bei 1024 px: Option e"): the list is a table at 1,024 px. -->
        <tr>
          <th scope="row" class="wrap-name">
            <!-- The name's namespace links to its page, the rest to the package by its key (R-UI-220, R-ANS-056); the deprecation of
                 the version the row names, its latest (R-API-085, Q-UI-1300), and a verified latest version's badge beside it; the tags
                 filter the list by one of them (R-ANS-057). -->
            <span class="name-line">
              <quader-package-name
                [format]="row.format"
                [name]="row.name"
                [key]="row.key"
                [link]="commands(row.format, row.key ?? row.name)"
                [project]="project()"
                [namespaceLinks]="namespaceLinks()"
              />
              <quader-deprecation-mark [format]="row.format" [deprecation]="row.deprecation" />
              <quader-kind-mark [format]="row.format" [kind]="row.kind" />
              <quader-signature-badge [state]="row.signature" [reason]="null" />
              <quader-format-word [format]="row.format" [label]="formatLabel()(row.format)" />
            </span>
            @if (row.description) {
              <quader-row-description class="secondary" [text]="row.description" [of]="row.name" />
            }
            <quader-package-tags [tags]="row.keywords" [project]="project()" [format]="row.format" />
          </th>
          <td><quader-latest-cell [package]="row" /></td>
          <!-- The newest version's grade (R-UI-094) and malware scan (R-UI-255), the owner's "Übersichtsseite" of 2026-11-29; a row of
               a format the installation does not scan has no grade and shows the dash. With both, a cell each and one for the two in
               the column Security: the table shows the two apart where they fit, joined where they do not (Q-UI-1708). -->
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
          <!-- The latest version's command (R-UI-269): the panel reads the version when it opens and offers what its page's head
               offers; nothing for a format no client installs from a list. -->
          @if (actions()) {
            <td class="actions">
              @if (commanded(row.format)) {
                <quader-client-command-menu
                  [format]="row.format"
                  [name]="row.name"
                  [version]="row.latestVersion"
                  [versionName]="latestName(row)"
                  [verb]="verbOf(row.format)"
                  [resolve]="readCommand(row.id, row.latestVersion)"
                  [icon]="true"
                />
              }
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: './package-table.scss',
})
export class PackageTable {
  /** The packages, read by the page with its filters and its sort. */
  readonly list = input.required<PagedResource<PackageSummary>>();
  /** The project of the list: the rows link into it. */
  readonly project = input.required<string>();
  readonly sort = input<TableSort<PackageSortKey> | null>(null);
  /** What the table says without a row. */
  readonly emptyText = input.required<string>();
  /** A format's name, never its key (R-UI-006). */
  readonly formatLabel = input.required<(format: string) => string>();
  /** Whether a name's namespace links to its page; false where the application has none (Q-UI-1443). */
  readonly namespaceLinks = input(true);
  readonly sortChange = output<TableSort<PackageSortKey>>();
  /** The latest version as the column Latest names it: the name of its commands' button (R-UI-283). */
  protected readonly latestName = latestName;
  /** The list's Retry: the page reads the failed page again, and what failed with it. */
  readonly retry = output<void>();

  protected readonly tableCaption = $localize`:@@pkg.list.caption:Packages`;
  /**
   * The columns a reader chooses by (Q-UI-314). The name wraps after its hyphens and declares its least (Q-UI-308); the version and
   * its time never break and are as wide as their values (Q-UI-563). The name takes what the others leave at their values' widths,
   * and its description is bounded under it (R-UI-275).
   */
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The rows carry the malware state of their newest version (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list().items()));
  /** The rows carry their newest version's grade (`include=vulnerabilities`, Q-VULN-158): the column **Vulnerabilities** (R-UI-094). */
  protected readonly graded = computed(() => gradesShown(this.list().items()));
  protected readonly columns = computed<readonly SortableColumn<PackageSortKey>[]>(() => [
    // 12 rem: at 11 rem "Acme.Logging.Abstractions" broke before its last letter. With the format after the name, the time under the
    // version (no columns Format and Updated) and 12 px each side of a cell, the list is a table at 1,024 px beside the side bar, in
    // German and at the Bastion too (the owner's "Paketliste bei 1024 px: Option e", 2026-12-05; Q-UI-1702).
    { id: 'name', label: $localize`:@@pkg.col.package:Package`, sortable: true, width: '12rem', prefer: true },
    // The words of the repository page's package table (Q-UI-432): **Latest**, not **Latest version**; it is the list's sort by time.
    latestColumn(true),
    // Sorted on the server over the whole list by the stored grade (Q-UI-373).
    ...packageSecurityColumns(this.graded(), this.malware(), true),
    ...(this.actions() ? [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true }] : []),
  ]);
  /** The read of a row's command, one per version, kept (R-UI-269, Q-UI-1634). */
  protected readonly readCommand = versionCommandReads();
  /** A row's command: the latest version's, for a format whose clients install a package (not a file, whose command needs its path). */
  protected commanded(format: string): boolean {
    return format !== 'generic' && clientsOf(format).length > 0;
  }
  /** The column **Actions** stands where a row has a command. */
  protected readonly actions = computed(() => this.list().items().some((r) => this.commanded(r.format)));
  /** The format's client verb, the button's word: Pull, Install (Q-UI-1066). */
  protected verbOf(format: string): string {
    return contentShapeOf(format).commandVerb;
  }
  protected commands = (format: string, name: string): string[] => packageCommands(this.project(), format, name);
}
