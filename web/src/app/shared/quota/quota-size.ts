import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { formatSize } from '../../features/packages/format-size';
import { StorageMeter } from '../../features/settings/storage/storage-meter';
import { quotaRatio, quotaTitle, quotaTone } from './quota-model';

/**
 * The cell **Size** of a list of projects or repositories (storage.md R-STOR-029, R-STOR-049): the gross size, and where a storage
 * quota is set the meter of its share before it, in the warning tone from 80 % and the danger tone at 100 % (never green). The exact
 * figures ("12.4 MiB of 50.0 GiB, 25 %") are the meter's name; the cell's tooltip is the row's (the list sets it). Without a quota the
 * cell is the size alone, as before.
 */
@Component({
  selector: 'quader-quota-size',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [StorageMeter],
  host: { '[class.under]': 'meter() === "under"' },
  template: `@if (quota(); as q) {
      <span class="meter-line"
        ><quader-storage-meter [ratio]="ratio()" [tone]="tone()" [label]="title()" /><span class="figure">{{ size() }}</span></span
      >
    } @else {
      {{ size() }}
    }`,
  styles: `
    /* Its top on the line's top: on the baseline the box stood 2 px below the row's other cells (row-offset). */
    .meter-line {
      display: inline-flex;
      vertical-align: top;
      align-items: flex-start;
      justify-content: flex-end;
      gap: var(--quader-space-2);
      white-space: nowrap;
    }
    quader-storage-meter {
      inline-size: 3rem;
      flex: none;
    }
    /* Under the figure, at its end: the column is as wide as the figure (R-UI-292). A card's line of facts puts it before the figure
       again (_list-screens.scss). */
    :host(.under) .meter-line {
      flex-direction: column-reverse;
      align-items: flex-end;
      gap: var(--quader-space-1);
    }
    .figure {
      font-variant-numeric: tabular-nums;
    }
  `,
})
export class QuotaSize {
  /** The gross size in bytes. */
  readonly used = input.required<number>();
  /** The quota in bytes; null or absent where none is set. */
  readonly quota = input<number | null | undefined>(null);
  /** Where the meter stands: before the figure, or under it (the repositories' table, R-UI-292). */
  readonly meter = input<'before' | 'under'>('before');

  protected readonly size = computed(() => formatSize(this.used()));
  protected readonly ratio = computed(() => quotaRatio(this.used(), this.quota() ?? 0));
  protected readonly tone = computed(() => quotaTone(this.ratio()));
  protected readonly title = computed(() => quotaTitle(this.used(), this.quota() ?? 0));
}

/** The tooltip of a cell **Size**: the exact figures against the quota where one is set, else the exact bytes given. */
export function sizeCellTitle(used: number, quota: number | null | undefined, exactBytes: string): string {
  return quota ? quotaTitle(used, quota) : exactBytes;
}
