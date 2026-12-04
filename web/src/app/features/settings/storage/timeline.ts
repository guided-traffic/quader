import { Component, computed, input } from '@angular/core';
import { StorageHistoryBucket } from '../../../api/storage-api';
import { CellStrip, StripCell } from '../../../shared/ui/cell-strip';
import { cellSummary, stripSummary } from './storage-history';

/**
 * A connection's strip of the period (api-and-ui.md R-UI-265, Q-UI-1600, Q-UI-1601): one cell per bucket of the history, oldest first,
 * counted back from now (Q-STOR-527), drawn by the strip the audit log's counts share (`quader-cell-strip`, R-UI-037). A cell's tone is
 * the server's: an error when clients were refused, a warning when Quader absorbed it, none when nothing happened (Q-STOR-528). Every
 * cell is a button with its text summary as its name and its tooltip; a click names it under the strip, so the tone is never the only
 * carrier. The strip has its own summary for assistive technology. The compact form (the Connections table) is tone only and one image
 * named by its summary.
 */
@Component({
  selector: 'quader-storage-timeline',
  imports: [CellStrip],
  template: `<quader-cell-strip [cells]="cells()" [label]="label()" [summary]="summary()" [mode]="compact() ? 'compact' : 'pick'" />`,
  styles: `
    :host {
      display: block;
      min-inline-size: 0;
    }
  `,
})
export class Timeline {
  /** The cells of the period, oldest first. */
  readonly buckets = input.required<readonly StorageHistoryBucket[]>();
  readonly bucketSeconds = input.required<number>();
  /** The strip's name: the connection it belongs to. */
  readonly label = input.required<string>();
  /** Tone only, one image (the Connections table). */
  readonly compact = input(false);

  protected readonly summary = computed(() => stripSummary(this.buckets()));
  protected readonly cells = computed<readonly StripCell[]>(() =>
    this.buckets().map((b) => ({ key: b.start, tone: b.tone, text: cellSummary(b, this.bucketSeconds()) })),
  );
}
