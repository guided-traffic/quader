import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { formatSize } from '../../features/packages/format-size';
import { formatCount } from '../../shared/format-count';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact } from '../../shared/ui/hash-details';
import { TimeAgo } from '../../shared/ui/time-ago';
import { ConanBinaries, ConanBinary, configurationName } from './conan-facts';
import { ConanUncheckedMark } from './conan-unchecked-mark';

/**
 * The binaries of a Conan version's newest recipe revision on the tab **Details** of its page (formats/conan.md R-CONAN-026, R-CONAN-027):
 * one row each, named by its configuration (Q-CONAN-31), with when its newest package revision arrived and the size of its archive. Its
 * package ID, its package revision and every setting and option of its conaninfo.txt stand behind the details button at the end of its
 * name, each whole with its copy action (R-UI-283); an archive a remote stored past the bounds of its check carries the mark of
 * Q-CONAN-49. Its heading stands in the page's template, where the tab's headings take their size and their room.
 */
@Component({
  selector: 'quader-conan-binaries',
  imports: [DataTable, HashDetails, TimeAgo, ConanUncheckedMark],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <quader-data-table [caption]="caption" [columns]="columns" [empty]="binaries().rows.length === 0" [emptyText]="none" data-testid="conan-binaries">
      @for (b of binaries().rows; track b.packageId) {
        <tr>
          <th scope="row" class="wrap-name">
            <span translate="no">{{ name(b) }}</span>
            <quader-hash-details [hashes]="details(b)" [label]="detailsLabel(b)" />
            @if (b.unchecked) {
              <span class="mark"><quader-conan-unchecked-mark /></span>
            }
          </th>
          <td>
            @if (b.time) {
              <quader-time-ago [at]="b.time" absolute="title" />
            }
          </td>
          <td class="num">{{ size(b.size) }}</td>
        </tr>
      }
    </quader-data-table>
    @if (binaries().total > binaries().rows.length) {
      <p class="secondary-inline" data-testid="conan-binaries-cut">{{ cut() }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    /* The button follows the configuration on its last line (R-UI-175). */
    quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
    .mark {
      display: block;
    }
  `,
})
export class ConanBinariesTable {
  readonly binaries = input.required<ConanBinaries>();

  protected readonly caption = $localize`:@@pkg.conan.binaries.caption:Binaries of the newest recipe revision`;
  protected readonly none = $localize`:@@pkg.conan.binaries.none:No binary of this recipe revision is in the repository: a client builds it from source.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'configuration', label: $localize`:@@pkg.conan.binaries.configuration:Configuration`, prefer: true },
    { id: 'published', label: $localize`:@@pkg.conan.binaries.published:Published`, width: '7rem' },
    { id: 'size', label: $localize`:@@pkg.conan.binaries.size:Size`, numeric: true, width: '5rem' },
  ];
  protected readonly size = formatSize;
  protected readonly name = configurationName;

  /** The binary's details: its package ID, its newest package revision and its settings and options, each with its copy action. */
  protected details(b: ConanBinary): HashFact[] {
    const out: HashFact[] = [
      { label: $localize`:@@pkg.conan.package-id:Package ID`, value: b.packageId, copyLabel: $localize`:@@pkg.conan.copy-package-id:Copy the package ID` },
      {
        label: $localize`:@@pkg.conan.package-revision:Package revision`,
        value: b.revision,
        copyLabel: $localize`:@@pkg.conan.copy-package-revision:Copy the package revision`,
      },
    ];
    if (b.settings.length > 0) {
      out.push({
        label: $localize`:@@pkg.conan.binary-settings:Settings and options`,
        value: b.settings.join(' '),
        copyLabel: $localize`:@@pkg.conan.copy-settings:Copy the settings and options`,
      });
    }
    return out;
  }

  protected detailsLabel(b: ConanBinary): string {
    return $localize`:@@pkg.conan.binary-details:Details of the binary ${configurationName(b)}:configuration:`;
  }

  protected cut(): string {
    const b = this.binaries();
    return $localize`:@@pkg.conan.binaries.cut:Shown by package ID:\u00a0${formatCount(b.rows.length)}:shown:\u00a0of\u00a0${formatCount(b.total)}:total:.`;
  }
}
