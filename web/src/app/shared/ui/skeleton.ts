import { Component, input } from '@angular/core';

/**
 * `<quader-skeleton [width] [height] i18n="@@…">Loading the command.</quader-skeleton>`: a grey bar that stands for content inside a
 * popover while it loads, in the size the content will have, so that the popover opens at its final size and nothing moves when the
 * content arrives (R-UI-217's exception, the owner, 2026-12-02: "zunächst mit so einem grauen Platzhalter-Balken andeuten … und dann bei
 * fertig-laden ersetzen"). Pages, lists and acts that wait keep the spinner (`<quader-loading>`); the rule of busy-rule.mjs admits a
 * skeleton only in the popovers it names.
 *
 * The bar is the host's own box and says nothing; the sentence of what loads is its content, for assistive technology only, as a
 * status, and the region the bar stands in carries `aria-busy`. A bar that stands beside another of the same load gives no sentence. A
 * slow pulse shows that it loads; it stands still under `prefers-reduced-motion`. `width` and `height` are CSS lengths; the default is
 * the place's width and one control's height (a field, a select).
 */
@Component({
  selector: 'quader-skeleton',
  template: `<span class="visually-hidden" role="status"><ng-content /></span>`,
  host: {
    class: 'quader-skeleton',
    '[style.inline-size]': 'width()',
    '[style.block-size]': 'height()',
  },
  styles: `
    :host {
      display: block;
      flex: none;
      max-inline-size: 100%;
      border-radius: var(--quader-radius-s);
      background: var(--quader-skeleton);
      animation: quader-skeleton-pulse 1.2s ease-in-out infinite alternate;
    }
    @keyframes quader-skeleton-pulse {
      from {
        opacity: 1;
      }
      to {
        opacity: 0.5;
      }
    }
    @media (prefers-reduced-motion: reduce) {
      :host {
        animation: none;
      }
    }
  `,
})
export class Skeleton {
  /** The width of what it stands for; the place's width by default. */
  readonly width = input('100%');
  /** The height of what it stands for; one control's (a field, a select) by default. */
  readonly height = input('var(--quader-control-height)');
}
