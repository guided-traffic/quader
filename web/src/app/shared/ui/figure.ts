import { ChangeDetectionStrategy, Component, ElementRef, afterNextRender, computed, inject, input, signal } from '@angular/core';
import { formatCount } from '../format-count';
import { Tooltip } from './tooltip';

/**
 * A number as it stands (`text`) with what it is in a short sentence with its value (`tip`), its tooltip and its accessible description
 * (api-and-ui.md R-UI-300, Q-UI-2523).
 */
export interface Figure {
  readonly text: string;
  readonly tip: string;
}

/**
 * How many entries a title, a section or a tab has (`value`) with the sentence that names them, its value in it (`tip`: "12 members of
 * this project"). The components take the two together, so no page shows a count that says nothing (R-UI-300, Q-UI-2550).
 */
export interface Count {
  readonly value: number;
  readonly tip: string;
}

/** A count that names itself, where a page has more than one beside its title: "50 central registries" (Q-UI-2551). */
export interface NamedCount {
  readonly value: number;
  /** What is counted, in the form of its number ("central registry" for one). */
  readonly noun: string;
}

/** What acts on a press and on Enter by itself: a figure inside one is part of it and no tab stop of its own. */
const CONTROL = 'button, a[href], [role="tab"], [role="treeitem"]';

/**
 * One number that no label beside it explains (R-UI-300): its text with its sentence as tooltip and description, shown on hover, on
 * keyboard focus and on a tap, which pins it. Inside a control (a tab, a section's toggle) it is no tab stop: the control's keyboard
 * focus shows it and the sentence describes the control (`quaderTooltipControl`). `pill` draws it as the neutral badge of a count.
 * The host has no box, so the figure stands in its place's layout as a plain span would; `--quader-figure-gap` is the room before it.
 */
@Component({
  selector: 'quader-figure',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Tooltip],
  template: `<span
    [class]="pill() ? 'figure badge heading-count' : 'figure'"
    [attr.translate]="pill() ? 'no' : null"
    [attr.tabindex]="control() ? null : 0"
    [quaderTooltip]="figure().tip"
    [quaderTooltipPin]="!control()"
    [quaderTooltipControl]="control()"
    >{{ figure().text }}</span
  >`,
  styles: `
    :host {
      display: contents;
    }
    /* As wide as its text also where its place lays it out in a column, so the bubble points at the number. */
    .figure {
      inline-size: fit-content;
      margin-inline-start: var(--quader-figure-gap, 0);
      white-space: nowrap;
      cursor: inherit;
      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 1px;
      }
    }
  `,
})
export class FigureText {
  readonly figure = input.required<Figure>();
  /** The neutral badge of a count beside a title, a heading or a label. */
  readonly pill = input(false);

  /** The control the figure is a part of; null where it stands by itself. */
  protected readonly control = signal<HTMLElement | null>(null);

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    afterNextRender({ read: () => this.control.set(host.nativeElement.parentElement?.closest<HTMLElement>(CONTROL) ?? null) });
  }
}

/** A count's pill after a title, a section's heading or a tab's label: its number, grouped as the reader's language does. */
@Component({
  selector: 'quader-count',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FigureText],
  template: `<quader-figure [figure]="figure()" [pill]="true" />`,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class CountPill {
  readonly count = input.required<Count>();
  protected readonly figure = computed<Figure>(() => ({ text: formatCount(this.count().value), tip: this.count().tip }));
}
