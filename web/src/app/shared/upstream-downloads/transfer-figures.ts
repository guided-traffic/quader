import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Tooltip } from '../ui/tooltip';
import { Figure } from './download-words';

/**
 * A transfer's figures in one line, separated by dots, each with its tooltip that says what it is (api-and-ui.md R-UI-300, Q-UI-2523):
 * shown on hover, on keyboard focus and on a tap, and read as the figure's description. A figure wraps as a whole. The top bar's
 * downloads panel and the tab Downloads of a remote show the same figures.
 */
@Component({
  selector: 'quader-transfer-figures',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Tooltip],
  host: { class: 'dot-separated' },
  template: `@for (f of figures(); track $index) {
    <span class="figure" tabindex="0" [quaderTooltip]="f.tip" [quaderTooltipPin]="true">{{ f.text }}</span>
  }`,
  styles: `
    .figure {
      white-space: nowrap;
      cursor: default;
      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 1px;
      }
    }
  `,
})
export class TransferFigures {
  readonly figures = input.required<readonly Figure[]>();
}
