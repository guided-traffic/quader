import { Component, computed, inject, input, output } from '@angular/core';
import { PackageSummary } from '../../api/packages-api';
import { FormatIconView } from '../../shared/format-icon';
import { PagedResource } from '../../shared/paged-resource';
import { SignatureBadge } from '../signatures/signature-badge';
import { DataTable, TableColumn, TableSort } from '../../shared/ui/data-table';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { RowDescription } from '../../shared/ui/row-description';
import { TimeAgo } from '../../shared/ui/time-ago';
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
import { PackageName } from './package-name';
import { PackageTags } from './package-tags';
import { versionCommandReads } from './version-command';

/**
 * The table of a list of packages (R-UI-006, R-UI-223): what a reader chooses a package by (Q-UI-314), a row per package of the list the
 * page reads, sorted by the column headers, "Load more" and its Retry the table's. The page owns the list, its filters and its sort.
 */
@Component({
  selector: 'quader-package-table',
  imports: [ClientCommandMenu, DataTable, DeprecationMark, FormatIconView, GradeLabel, MalwareMark, NoValue, PackageName, PackageTags, RowDescription, SecurityCell, SignatureBadge, TimeAgo],
  template: `
    <quader-data-table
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
             changed. Counts and the first publication are on the package's page. -->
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
              <quader-deprecation-mark [deprecation]="row.deprecation" />
              <quader-signature-badge [state]="row.signature" />
            </span>
            @if (row.description) {
              <quader-row-description class="secondary" [text]="row.description" [of]="row.name" />
            }
            <quader-package-tags [tags]="row.keywords" [project]="project()" [format]="row.format" />
          </th>
          <td>
            <span class="type-cell">
              <quader-format-icon [format]="row.format" />
              <span translate="no">{{ formatLabel()(row.format) }}</span>
            </span>
          </td>
          <td translate="no">{{ row.latestVersion }}</td>
          <!-- The newest version's grade (R-UI-094) and malware scan (R-UI-255), the owner's "Übersichtsseite" of 2026-11-29; a row of
               a format the installation does not scan has no grade and shows the dash. -->
          @if (graded() && malware()) {
            <!-- Both in one column (H-2173): the grade, the malware scan's word under it. -->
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
          } @else if (graded()) {
            <td>
              @if (row.vulnerabilityGrade; as g) {
                <quader-grade [grade]="g" [image]="row.format === 'oci'" [format]="row.format" />
              } @else {
                <quader-no-value />
              }
            </td>
          } @else if (malware()) {
            <td>
              @if (row.malware; as m) {
                <quader-malware-mark [malware]="m" kind="package" [newest]="row.latestVersion" [image]="row.format === 'oci'" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          <td><quader-time-ago [at]="row.updatedAt" absolute="title" /></td>
          <!-- The latest version's command (R-UI-269): the panel reads the version when it opens and offers what its page's head
               offers; nothing for a format no client installs from a list. -->
          @if (actions()) {
            <td class="actions">
              @if (commanded(row.format)) {
                <quader-client-command-menu
                  [format]="row.format"
                  [name]="row.name"
                  [version]="row.latestVersion"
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
  readonly sort = input<TableSort | null>(null);
  /** What the table says without a row. */
  readonly emptyText = input.required<string>();
  /** A format's name, never its key (R-UI-006). */
  readonly formatLabel = input.required<(format: string) => string>();
  /** Whether a name's namespace links to its page; false where the application has none (Q-UI-1443). */
  readonly namespaceLinks = input(true);
  readonly sortChange = output<TableSort>();
  /** The list's Retry: the page reads the failed page again, and what failed with it. */
  readonly retry = output<void>();

  protected readonly tableCaption = $localize`:@@pkg.list.caption:Packages`;
  /**
   * The columns a reader chooses by (Q-UI-314). The name wraps after its hyphens and declares its least (Q-UI-308); the format,
   * the version and the time never break and are as wide as their values (Q-UI-563). Their guessed widths summed to 46 rem, and
   * the list stood as blocks at 1,024 px with the side bar open (R-UI-174). The name takes what the others leave at their values'
   * widths, and its description is bounded under it (R-UI-275).
   */
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The rows carry the malware state of their newest version (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list().items()));
  /** The rows carry their newest version's grade (`include=vulnerabilities`, Q-VULN-158): the column **Vulnerabilities** (R-UI-094). */
  protected readonly graded = computed(() => gradesShown(this.list().items()));
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    // 12 rem: at 11 rem "Acme.Logging.Abstractions" broke before its last letter. With the column Vulnerabilities (R-UI-094, 2026-11-29)
    // the list no longer fits 1,024 px and stacks there, at the Bastion too (seen in the renders), as a repository's list does (Q-UI-1666); it is a table
    // at 1,440 px.
    { id: 'name', label: $localize`:@@pkg.col.package:Package`, sortable: true, width: '12rem', prefer: true },
    { id: 'type', label: $localize`:@@pkg.col.format:Format`, stackLabel: false },
    // The words of the repository page's package table (Q-UI-432): **Latest**, not **Latest version**.
    {
      id: 'latest',
      label: $localize`:@@pkg.col.latest:Latest`,
      help: $localize`:@@pkg.help.latest:The highest stable version you may see. A pre-release is shown only while no stable version exists.`,
    },
    // Sorted on the server over the whole list by the stored grade (Q-UI-373).
    ...packageSecurityColumns(this.graded(), this.malware(), true),
    {
      id: 'updatedAt',
      label: $localize`:@@pkg.col.updated:Updated`,
      sortable: true,
      help: $localize`:@@pkg.help.updated:When the latest version you may see was published.`,
    },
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
