import { Component, computed, input, signal } from '@angular/core';
import { Tooltip } from './tooltip';

/**
 * One cell of a strip: its text (the interval and what happened in it), and how it is shaded: a tone the server gave (a warning, an
 * error) or a level of a count from 0 to 4, where 0 is empty and every higher level a deeper shade.
 */
export interface StripCell {
  /** Unique within the strip: the cell's start. */
  readonly key: string;
  readonly text: string;
  readonly tone?: 'none' | 'warning' | 'error';
  readonly level?: 0 | 1 | 2 | 3 | 4;
}

/**
 * The strip of a period, the one design of Settings › Storage's cells (api-and-ui.md R-UI-265, Q-UI-1600) and of the audit log's counts
 * (R-UI-037): one cell per interval, oldest first, sharing the strip's width, never scrolling sideways (52 cells at 358 px are 6 px
 * each). A cell is shaded by its tone or its level; the text is its tooltip, so the shade is never the only carrier. Three forms:
 *
 * - `pick` (storage): every cell is a button named by its text; a click names it under the strip;
 * - `hover` (the audit log): the cells are no click target; each shows its text as its tooltip, and the strip is one image named by
 *   its label and summary for assistive technology;
 * - `compact` (the Connections table): tone only, one image named by its label and summary, no tooltip.
 */
@Component({
  selector: 'quader-cell-strip',
  imports: [Tooltip],
  template: `
    @switch (mode()) {
      @case ('pick') {
        <div class="strip" role="group" [attr.aria-label]="label()">
          @for (c of cells(); track c.key; let i = $index) {
            <button
              type="button"
              class="cell"
              [attr.data-tone]="c.tone ?? null"
              [attr.data-level]="c.level ?? null"
              [attr.aria-pressed]="selected() === i"
              [attr.aria-label]="c.text"
              [quaderTooltip]="c.text"
              (click)="select(i)"
            ></button>
          }
        </div>
        <p class="visually-hidden">{{ summary() }}</p>
        @if (picked(); as c) {
          <p class="picked" role="status" [attr.data-tone]="c.tone ?? null">{{ c.text }}</p>
        }
      }
      @case ('hover') {
        <div class="strip" role="img" [attr.aria-label]="label() + ': ' + summary()">
          @for (c of cells(); track c.key) {
            <span class="cell" [attr.data-tone]="c.tone ?? null" [attr.data-level]="c.level ?? null" [quaderTooltip]="c.text"></span>
          }
        </div>
      }
      @default {
        <span class="strip compact" role="img" [attr.aria-label]="label() + ': ' + summary()">
          @for (c of cells(); track c.key) {
            <span class="cell" [attr.data-tone]="c.tone ?? null" [attr.data-level]="c.level ?? null"></span>
          }
        </span>
      }
    }
  `,
  styles: `
    :host {
      display: block;
      min-inline-size: 0;
    }
    .strip {
      display: flex;
      gap: 2px;
      inline-size: 100%;
      block-size: 1.5rem;
      align-items: stretch;
    }
    .strip.compact {
      block-size: 0.75rem;
      gap: 1px;
      margin-block: calc((var(--quader-line) - 0.75rem) / 2);
    }
    .cell {
      flex: 1 1 0;
      min-inline-size: 2px;
      padding: 0;
      border: 0;
      border-radius: 2px;
      background: var(--quader-card-bg);
      box-shadow: inset 0 0 0 1px var(--quader-border);
    }
    button.cell {
      cursor: pointer;
    }
    .compact .cell {
      box-shadow: none;
    }
    .cell[data-tone='warning'] {
      background: var(--quader-status-warn);
      box-shadow: none;
    }
    .cell[data-tone='error'] {
      background: var(--quader-status-bad);
      box-shadow: none;
    }
    /* A count's levels in the colour of the charts: an empty cell keeps the card's ground and its border, the first level is a clear
       shade apart from it, the fourth the full colour. */
    .cell[data-level='1'] {
      background: color-mix(in srgb, var(--quader-chart-usage) 30%, var(--quader-card-bg));
      box-shadow: none;
    }
    .cell[data-level='2'] {
      background: color-mix(in srgb, var(--quader-chart-usage) 52%, var(--quader-card-bg));
      box-shadow: none;
    }
    .cell[data-level='3'] {
      background: color-mix(in srgb, var(--quader-chart-usage) 76%, var(--quader-card-bg));
      box-shadow: none;
    }
    .cell[data-level='4'] {
      background: var(--quader-chart-usage);
      box-shadow: none;
    }
    button.cell:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 1px;
    }
    button.cell[aria-pressed='true'] {
      outline: 2px solid var(--quader-on-surface);
      outline-offset: 1px;
    }
    .picked {
      margin: var(--quader-space-1) 0 0;
      color: var(--quader-text-muted);
      overflow-wrap: anywhere;
    }
  `,
})
export class CellStrip {
  /** The cells, oldest first. */
  readonly cells = input.required<readonly StripCell[]>();
  /** The strip's name: what it is of. */
  readonly label = input.required<string>();
  /** What the strip says as a whole, for assistive technology. */
  readonly summary = input.required<string>();
  readonly mode = input<'pick' | 'hover' | 'compact'>('pick');

  protected readonly selected = signal<number | null>(null);
  protected readonly picked = computed(() => {
    const i = this.selected();
    return i === null ? null : (this.cells()[i] ?? null);
  });

  protected select(i: number): void {
    this.selected.set(this.selected() === i ? null : i);
  }
}

/** The level of a count against the strip's largest: 0 for none, else 1 to 4 by quarters of the largest, so 1 is never 0's shade. */
export function countLevel(count: number, most: number): 0 | 1 | 2 | 3 | 4 {
  if (count <= 0 || most <= 0) return 0;
  return Math.min(4, Math.max(1, Math.ceil((4 * count) / most))) as 1 | 2 | 3 | 4;
}

/** The counts each level of a strip whose largest count is `most` stands for, as `[level, least, most]`; a level that no count reaches is left out. */
export function levelRanges(most: number): readonly (readonly [level: 1 | 2 | 3 | 4, least: number, most: number])[] {
  const out: [1 | 2 | 3 | 4, number, number][] = [];
  for (const level of [1, 2, 3, 4] as const) {
    const least = Math.floor(((level - 1) * most) / 4) + 1;
    const upto = Math.floor((level * most) / 4);
    if (least <= upto) out.push([level, least, upto]);
  }
  return out;
}
