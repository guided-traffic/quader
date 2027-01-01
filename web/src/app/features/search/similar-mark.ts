import { Component, computed, input } from '@angular/core';
import { Tooltip } from '../../shared/ui/tooltip';

/** The words of the mark, in the results page's tabs and in the field's suggestions. */
export const similarName = $localize`:@@search.files.similar:Similar name`;

/**
 * The mark of a hit whose name only resembles the text of the search (Q-UI-13410): it says why the hit is listed, with the reason on hover,
 * focus and tap. It stands after the name, before the other marks, in every tab of the results page (R-UI-098).
 */
@Component({
  selector: 'quader-similar-mark',
  imports: [Tooltip],
  template: `<span class="badge similar-mark" tabindex="0" [quaderTooltip]="tip()">{{ word }}</span>`,
  styles: `
    /* The badge itself stands on the name's line (R-UI-175). */
    :host {
      display: contents;
    }
    /* A margin, since a stacked row's cell drops the space between the name and the mark. */
    .similar-mark {
      margin-inline-start: var(--quader-space-1);
    }
    /* A line of marks sets their distance itself, and its badges stand on the name from its top. */
    :host-context(.name-line) .similar-mark {
      align-self: flex-start;
      margin-inline-start: 0;
    }
  `,
})
export class SimilarMark {
  /** The text of the search. */
  readonly text = input.required<string>();

  protected readonly word = similarName;
  protected readonly tip = computed(
    () => $localize`:@@search.files.similar-tip:Found because a word of its name is spelled like “${this.text()}:text:”: one letter missing, too many or another, or two letters swapped.`,
  );
}
