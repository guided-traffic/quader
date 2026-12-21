import { Component, computed, inject, input, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { RepositoriesApi, RepositorySummary, refOf } from '../../api/repositories-api';
import { repositoryCommands, setupCommands } from '../../core/project-links';
import { systemRowsClosed } from '../../core/system-clients';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { PageHeader } from '../../shared/ui/page-header';
import { VisibilityIcon, levelName } from '../../shared/ui/visibility-level';
import { FormatMark } from '../../shared/format-icon';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { RowDescription } from '../../shared/ui/row-description';
import { ProjectLink } from '../../shared/ui/project-link';
import {
  classIcon,
  classLabel,
  repositoryActionsColumn,
  repositoryClassColumn,
  repositoryKeyColumn,
  repositoryProjectColumn,
  repositoryVisibilityColumn,
  setupClientLabel,
  setupClientTip,
  shownClass,
} from '../repositories/repository-class';
import { Tooltip } from '../../shared/ui/tooltip';
import { Loading } from '../../shared/ui/loading';
import { formatModifier } from '../../core/format-names';

/**
 * The repositories of one format the reader may use (R-UI-124, Q-UI-481): a tile of **Guides** leads here. The rows are built from
 * the parts of every repository list (Q-UI-425, Q-UI-426, Q-UI-430, R-UI-020): the format's icon before the key with the description
 * under it, the project by its mark and its name, the visibility and the class with their icons, and **Set up client** as the row's action, an
 * icon button (R-UI-292), which opens the repository's page (R-UI-120). Where the columns do not fit the rows are compact cards. The virtual repositories come first, the recommended address. A reader without a repository of the format, or one who wants to read before choosing, finds the
 * guide of each class below the list: that page writes `<project>` and `<repository>` into the addresses.
 */
@Component({
  selector: 'quader-guide-format',
  imports: [Loading, RouterLink, PageHeader, ErrorNotice, DataTable, DistributionMark, FormatMark, RowDescription, Tooltip, VisibilityIcon, ProjectLink],
  template: `
    @if (formatFailure(); as f) {
      <quader-error-notice [error]="f" (retry)="formatFailure.retry()" />
    } @else if (descriptor(); as d) {
      <quader-page-header
        [heading]="heading()"
        i18n-description="@@guides.format.description"
        description="Choose the repository your package manager uses. Set up client shows its configuration and its commands, with the explanation."
      />

      <quader-data-table
        [caption]="caption()"
        [columns]="columns"
        [loaded]="repositories.hasValue()"
        [loading]="repositories.isLoading()"
        loadingText="Loading the repositories."
        i18n-loadingText="@@repo.list.loading"
        [error]="listFailure()"
        [empty]="rows().length === 0"
        [emptyText]="emptyText"
        (retry)="listFailure.retry()"
      >
        @for (r of rows(); track refOf(r)) {
          <!-- The parts of the repository list (Q-UI-430, R-UI-020): the format's icon before the key, the description under it, the
               project by its mark and its name, the visibility and the class with their icons; its columns and its compact cards
               (R-UI-292, Q-UI-2339). -->
          <tr>
            <th scope="row">
              <span class="icon-name">
                <quader-format-mark [format]="r.format" [name]="d.displayName ?? d.name" />
                <span class="icon-name-text">
                  <a [routerLink]="repositoryLink(r)" translate="no">{{ r.key }}</a>
                  <quader-distribution-mark [bastions]="r.bastions" />
                  @if (r.class === 'virtual') {
                    <span class="badge" i18n="@@guides.format.recommended">Recommended</span>
                  }
                  @if (r.description) {
                    <quader-row-description class="secondary" [text]="r.description" [of]="r.key" />
                  }
                </span>
              </span>
            </th>
            <td class="project-cell"><quader-project-link [key]="r.project" /></td>
            <td class="level"><quader-visibility-icon [level]="r.visibility.artifacts" [project]="r.project" />{{ levelText(r.visibility.artifacts) }}</td>
            <td class="class-cell">
              @let k = kind(r);
              <span class="class-name"><span class="material-icons" aria-hidden="true">{{ classIcon(k) }}</span>{{ classText(k) }}</span>
            </td>
            <td class="actions">
              <!-- The row's action, as in a project's list (R-UI-292): the quiet icon button with its tooltip, the key in its name.
                   Every row has one: a system repository of upstream, which answers no client, is not listed (Q-UI-901). -->
              @if (setupLink(r); as setup) {
                <a class="btn btn-tertiary btn-icon row-setup" [routerLink]="setup" [quaderTooltip]="setupTip" [attr.aria-label]="setupLabel(r)"
                  ><span class="material-icons" aria-hidden="true">terminal</span></a
                >
              }
            </td>
          </tr>
        }
      </quader-data-table>

      <section class="classes" aria-labelledby="guides-classes">
        <h2 id="guides-classes" i18n="@@guides.format.classes">Without a repository</h2>
        <p i18n="@@guides.format.classes-text">The guide of a kind of repository explains it before you choose one. Its addresses show where the project and the repository go.</p>
        <ul>
          @for (c of d.classes; track c) {
            <li>
              <a [routerLink]="['/guides', d.name, c]">{{ classGuideText(d.systemOnly ? 'system' : c) }}</a>
            </li>
          }
        </ul>
      </section>
    } @else if (formats.hasValue()) {
      <p i18n="@@guides.format.unknown">This installation has no guide for this package type.</p>
    } @else {
      <quader-loading size="page" i18n="@@guides.format.loading">Loading the guide.</quader-loading>
    }
  `,
  styles: `
    .badge {
      margin-inline-start: var(--quader-space-2);
    }
    .classes {
      margin-block-start: var(--quader-space-6);

      h2 {
        margin-block: 0 var(--quader-space-2);
        font: var(--quader-type-title-medium);
      }

      p,
      ul {
        max-inline-size: 70ch;
        margin-block: 0 var(--quader-space-2);
      }
    }
  `,
})
export class GuideFormat {
  private readonly api = inject(RepositoriesApi);

  /** The route parameter. */
  readonly format = input.required<string>();

  protected readonly refOf = refOf;
  protected readonly formats = resource({ loader: () => this.api.formats() });
  protected readonly repositories = resource({ loader: () => this.api.listAll() });
  protected readonly descriptor = computed(
    () => (valueOf(this.formats) ?? []).find((f) => f.name === this.format() && f.clients.length > 0) ?? null,
  );
  protected readonly heading = computed(() => {
    const name = formatModifier(this.format(), this.descriptor()?.displayName ?? this.format());
    return $localize`:@@guides.format.heading:${name}:format: repositories`;
  });
  protected readonly caption = computed(() => this.heading());
  /** The repositories of the page's format the reader reads, before the guides leave out those that answer no client. */
  private readonly ofFormat = computed(() => (valueOf(this.repositories) ?? []).filter((r) => r.format === this.format()));
  /** A system repository that answers no client now: `scanner-trivy` always, `upstream/clamav` while its switch is off (Q-UI-908). */
  private readonly systemRowClosed = systemRowsClosed(this.ofFormat);
  /**
   * The repositories of the format that clients can use: virtual first, then by name. A disabled repository refuses its clients and
   * a system repository of the project `upstream` answers every client 404 while it is closed, so neither is listed (R-UI-193,
   * Q-UI-901); `upstream/clamav` is listed while ClamAV definition updates is on (Q-UI-908, Q-UI-2347). The list is the whole one the
   * browser read, so leaving them out breaks no paging.
   */
  protected readonly rows = computed<readonly RepositorySummary[]>(() =>
    this.ofFormat()
      .filter((r) => !r.disabled && !this.systemRowClosed(r.project, r.key))
      .sort((a, b) => Number(b.class === 'virtual') - Number(a.class === 'virtual') || refOf(a).localeCompare(refOf(b))),
  );
  /**
   * The failure of the formats' read, kept while its notice reads it again (R-UI-216); the repositories' list, not shown while it
   * stands, is read again with it when it failed too.
   */
  protected readonly formatFailure = failureOf(this.formats, { also: [this.repositories] });
  protected readonly listFailure = failureOf(this.repositories);
  /**
   * The columns of the list of every project's repositories (Q-UI-330, R-UI-292): the repository and the project hold 10 rem and share
   * the rest by their content, so a project's name of two words keeps its line where a key leaves room; the visibility and the class are
   * the facts of a compact card, and the row's action is Set up client as an icon (Q-UI-2339).
   */
  protected readonly columns: readonly TableColumn[] = [
    repositoryKeyColumn(false),
    repositoryProjectColumn(),
    repositoryVisibilityColumn(),
    repositoryClassColumn(),
    repositoryActionsColumn(),
  ];
  protected readonly setupTip = setupClientTip();
  protected setupLabel(r: RepositorySummary): string {
    return setupClientLabel(r.key);
  }
  protected readonly emptyText = $localize`:@@guides.format.empty:You can use no repository of this package type. The guides below explain each kind.`;

  protected repositoryLink(r: RepositorySummary): string[] {
    return repositoryCommands(refOf(r));
  }

  /** Every row listed answers its clients, `upstream/clamav` too (above). */
  protected setupLink(r: RepositorySummary): string[] | null {
    return setupCommands(refOf(r), true);
  }

  protected readonly classText = classLabel;
  protected readonly classIcon = classIcon;
  protected readonly levelText = levelName;
  /** What a row's class cell shows: System for a repository of a system-only format (Q-UI-1203), else its class. */
  protected kind(r: RepositorySummary): string {
    return shownClass(r, valueOf(this.formats));
  }

  protected classGuideText(cls: string): string {
    switch (cls) {
      case 'system':
        return $localize`:@@guides.format.class.system:The system repository: filled by this installation itself`;
      case 'local':
        return $localize`:@@guides.format.class.local:A local repository: what you publish to`;
      case 'remote':
        return $localize`:@@guides.format.class.remote:A remote repository: a cache of another registry`;
      case 'virtual':
        return $localize`:@@guides.format.class.virtual:A virtual repository: several repositories behind one address`;
      default:
        return cls;
    }
  }
}
