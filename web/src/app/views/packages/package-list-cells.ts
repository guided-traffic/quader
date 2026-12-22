import { Component, computed, input } from '@angular/core';
import { PackageSummary } from '../../api/packages-api';
import { latestName } from './commit-name';
import { FormatIconView } from '../../shared/format-icon';
import { SortableColumn, TableColumn } from '../../shared/ui/data-table';
import { TimeAgo } from '../../shared/ui/time-ago';

/**
 * The parts every list of packages shares (R-UI-006, the owner's "Paketliste bei 1024 px: Option e" of 2026-12-05): a project's list
 * and the Bastion's (`PackageTable`), the search results' packages, a name's page and a repository's images and packages. Each stays a
 * table at 1,024 px beside the side bar because the format and the time of the latest version have no column of their own: the time
 * stands under the version, as a version's size stands under it in the table of versions (Q-UI-450), and the format after the name.
 */

/**
 * The cell **Latest**: the latest version, and under it, muted, when it was published (relative, the absolute time its title,
 * R-UI-103). Neither line breaks. A model's latest commit is named by its branches and tags, never by its hash (R-UI-283).
 */
@Component({
  selector: 'quader-latest-cell',
  imports: [TimeAgo],
  template: `<span class="latest-version" translate="no">{{ name() }}</span
    ><span class="secondary latest-when"><quader-time-ago [at]="package().updatedAt" absolute="title" /></span>`,
  styles: `
    .latest-version,
    .latest-when {
      display: block;
      white-space: nowrap;
    }
  `,
})
export class LatestCell {
  /** The package: its latest version the reader may see, and when it was published (`updatedAt`). */
  readonly package = input.required<PackageSummary>();
  protected readonly name = computed(() => latestName(this.package()));
}

/**
 * A package's format after its name, in the name's cell (Option e): the format's icon and its name (never the icon alone, R-UI-006,
 * Q-UI-225), small and muted as a second line is, on one line. On the name's line it sits on the name's baseline; where the name's line
 * wraps it starts the next, and a badge beside it keeps the middle of its line (R-UI-175).
 */
@Component({
  selector: 'quader-format-word',
  imports: [FormatIconView],
  template: `<quader-format-icon [format]="format()" /><span translate="no">{{ label() }}</span>`,
  host: { class: 'format-word' },
  styles: `
    /* Centred on the name's line, as a badge beside it is (R-UI-175): on the name's baseline the small word stood 1.5 px under the
       middle of a Deprecated badge on the same line. Inside, the box's baseline is its word's; the icon, centred on the word, would
       otherwise lend the box its bottom edge as the baseline, and the name's first line grew 3 px taller than the row's other cells. */
    :host {
      display: inline-flex;
      align-self: center;
      align-items: baseline;
      gap: var(--quader-space-1);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
      font-weight: 400;
      white-space: nowrap;
    }
    quader-format-icon {
      align-self: center;
      font-size: 1rem;
    }
  `,
})
export class FormatWord {
  /** The format's key: it picks the icon. */
  readonly format = input.required<string>();
  /** The format's name, never its key (R-UI-006). */
  readonly label = input.required<string>();
}

/**
 * The column **Latest** of a list of packages. Where the list sorts by the time its latest version was published, the column is that
 * sort (`updatedAt`, the server's, R-API-029), and its help says so; the column **Updated** is gone (Option e).
 */
export function latestColumn(sortsByTime: false): TableColumn;
export function latestColumn(sortsByTime: boolean): SortableColumn<'updatedAt'>;
export function latestColumn(sortsByTime: boolean): SortableColumn<'updatedAt'> {
  return sortsByTime
    ? {
        id: 'updatedAt',
        label: $localize`:@@pkg.col.latest:Latest`,
        sortable: true,
        help: $localize`:@@pkg.help.latest-sorted:The highest stable version you may see, and under it when it was published. A pre-release is shown only while no stable version exists. The column sorts by that time.`,
      }
    : {
        id: 'latest',
        label: $localize`:@@pkg.col.latest:Latest`,
        help: $localize`:@@pkg.help.latest-when:The highest stable version you may see, and under it when it was published. A pre-release is shown only while no stable version exists.`,
      };
}
