import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { codePointOf, partsOf, withFewMarks } from '../direction-marks';
import { Tooltip } from './tooltip';

/**
 * A free text shown as it is stored (storage.md R-STOR-020, Q-STOR-80000): its characters stand in their stored order, and each
 * bidirectional control, which would change that order and is drawn as nothing itself, is a small mark with its short name. What the
 * mark is stands in its name and its tooltip, on hover, on keyboard focus and on a tap, which pins it (R-UI-300). The control is not put
 * into the page, and each run between two marks is an isolate, so letters of a right-to-left script read naturally inside their run and
 * move nothing beside it. Each mark is a stop of the keyboard, so a text draws its first {@link MAX_MARKS} and names every later control in
 * brackets in the run after them. The host has no box: the text stands in its place's layout and font.
 */
@Component({
  selector: 'quader-literal-text',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Tooltip],
  template: `@for (p of parts(); track $index) {@if (p.mark) {<span
    class="direction-mark"
    role="img"
    tabindex="0"
    [attr.aria-label]="p.tip"
    [quaderTooltip]="p.tip"
    [quaderTooltipPin]="true"
    >{{ p.mark }}</span>} @else {<bdi>{{ p.text }}</bdi>}}`,
  styles: `
    :host {
      display: contents;
    }
    /* The neutral badge's colours at a size of its own: a sign inside a word of code, no status. */
    .direction-mark {
      margin-inline: 1px;
      padding-inline: 3px;
      border-radius: 3px;
      background: var(--quader-badge-neutral-bg);
      box-shadow: inset 0 0 0 var(--quader-pill-outline) var(--quader-badge-neutral-border);
      color: var(--quader-badge-neutral-fg);
      font: var(--quader-type-label-small);
      white-space: nowrap;
      cursor: inherit;
      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 1px;
      }
    }
  `,
})
export class LiteralText {
  readonly text = input.required<string>();
  protected readonly parts = computed(() => withFewMarks(partsOf(this.text()), MAX_MARKS).map((p) => ({ ...p, tip: p.mark === null ? '' : directionMarkTip(p.text) })));
}

/** The most marks one text draws. */
const MAX_MARKS = 16;

/** What a mark stands for: the control's name, its code point, and what the character does. */
function directionMarkTip(control: string): string {
  return $localize`:@@bidi.tip:${directionMarkName(control)}:name:, ${codePointOf(control)}:code:: an invisible character that changes the order in which text is shown`;
}

function directionMarkName(control: string): string {
  switch (control) {
    case '\u061c':
      return $localize`:@@bidi.alm:Arabic letter mark`;
    case '\u200e':
      return $localize`:@@bidi.lrm:Left-to-right mark`;
    case '\u200f':
      return $localize`:@@bidi.rlm:Right-to-left mark`;
    case '\u202a':
      return $localize`:@@bidi.lre:Left-to-right embedding`;
    case '\u202b':
      return $localize`:@@bidi.rle:Right-to-left embedding`;
    case '\u202c':
      return $localize`:@@bidi.pdf:End of an embedding or override`;
    case '\u202d':
      return $localize`:@@bidi.lro:Left-to-right override`;
    case '\u202e':
      return $localize`:@@bidi.rlo:Right-to-left override`;
    case '\u2066':
      return $localize`:@@bidi.lri:Left-to-right isolate`;
    case '\u2067':
      return $localize`:@@bidi.rli:Right-to-left isolate`;
    case '\u2068':
      return $localize`:@@bidi.fsi:Isolate in the direction of its first letter`;
    default:
      return $localize`:@@bidi.pdi:End of an isolate`;
  }
}
