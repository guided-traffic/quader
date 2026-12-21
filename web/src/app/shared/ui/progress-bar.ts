import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Tooltip } from './tooltip';

/**
 * A transfer's progress bar (api-and-ui.md R-UI-211, remote-curation.md R-CUR-018, Q-UI-2522): one bar of the bytes against the whole in
 * the accent, on a thin track in the border's tone; without a whole (`max` null) an indeterminate bar whose stripe moves, still where the
 * reader asked for less motion. The bar is named by `label` ("Progress of llama3 8b"), says its value in `valueText` ("42 % of
 * 30.1 GiB"), and shows `tip`, the same words, as its tooltip on hover, on keyboard focus and on a tap (R-UI-300). It takes the width
 * its place gives it.
 */
@Component({
  selector: 'quader-progress-bar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Tooltip],
  template: `<progress
    class="bar"
    tabindex="0"
    [attr.value]="known() ? shown() : null"
    [attr.max]="known() ? max() : null"
    [attr.aria-label]="label()"
    [attr.aria-valuetext]="valueText()"
    [quaderTooltip]="tip()"
    [quaderTooltipPin]="true"
  ></progress>`,
  styles: `
    :host {
      display: block;
      min-inline-size: 0;
    }
    .bar {
      display: block;
      box-sizing: border-box;
      inline-size: 100%;
      block-size: 0.5rem;
      margin: 0;
      border: 0;
      border-radius: var(--quader-radius-full);
      background: var(--quader-border);
      overflow: hidden;
      appearance: none;
      accent-color: var(--quader-tab-indicator);
      // The bar is a tooltip's anchor, reached by the keyboard: its focus is the ring every control has.
      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 2px;
      }
    }
    .bar::-webkit-progress-bar {
      border-radius: var(--quader-radius-full);
      background: var(--quader-border);
    }
    .bar::-webkit-progress-value {
      border-radius: var(--quader-radius-full);
      background: var(--quader-tab-indicator);
    }
    .bar::-moz-progress-bar {
      border-radius: var(--quader-radius-full);
      background: var(--quader-tab-indicator);
    }
    // Without a whole: a third of the track in the accent that moves across it; the engines' own pseudo-elements stay empty.
    .bar:indeterminate {
      background: linear-gradient(90deg, transparent 0 35%, var(--quader-tab-indicator) 35% 65%, transparent 65% 100%) no-repeat,
        var(--quader-border);
      background-size: 200% 100%, 100% 100%;
      animation: quader-progress-run 1.6s linear infinite;
    }
    .bar:indeterminate::-webkit-progress-bar {
      background: transparent;
    }
    .bar:indeterminate::-moz-progress-bar {
      background: transparent;
    }
    @keyframes quader-progress-run {
      from {
        background-position: 150% 0, 0 0;
      }
      to {
        background-position: -50% 0, 0 0;
      }
    }
    // Less motion: the stripe stands in the middle of the track, which still reads as "not known how far".
    @media (prefers-reduced-motion: reduce) {
      .bar:indeterminate {
        animation: none;
        background-position: 50% 0, 0 0;
      }
    }
  `,
})
export class ProgressBar {
  /** What has been done, in the unit of `max` (bytes). */
  readonly value = input.required<number>();
  /** The whole; null while it is not known, which draws the indeterminate bar. */
  readonly max = input<number | null>(null);
  /** The bar's accessible name: what progresses. */
  readonly label = input.required<string>();
  /** The bar's value in words, read with its name ("42 % of 30.1 GiB"). */
  readonly valueText = input.required<string>();
  /** The tooltip: what the bar says, in a short sentence with its value. */
  readonly tip = input.required<string>();

  protected readonly known = computed(() => {
    const m = this.max();
    return m !== null && m > 0;
  });
  /** The value within the whole: a total the bytes outran (a file larger than its manifest named) fills the bar, never more. */
  protected readonly shown = computed(() => Math.min(Math.max(this.value(), 0), this.max() ?? 0));
}
