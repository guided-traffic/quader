import { DecimalPipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * How many characters that change the reading direction the server left out of a text a package's file carries: a script (R-UI-221), the
 * changelog and the copyright file of a Debian package (R-DEB-039). With a text below it the page says how that is shown.
 */
@Component({
  selector: 'quader-bidi-note',
  imports: [DecimalPipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (count(); as n) {
      <p class="banner-warning" role="note">
        <span class="material-icons inline warn" aria-hidden="true">warning</span>
        <span><span i18n="@@pkg.scripts.bidi">{n, plural, =1 {1&nbsp;character that changes the reading direction was left out.} other {{{ n | number }}&nbsp;characters that change the reading direction were left out.}}</span>
          @if (text() !== '') {
            &ngsp;<span i18n="@@pkg.scripts.byte-order">The text is shown in the order of its bytes.</span>
          }</span>
      </p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class BidiNote {
  readonly count = input<number | undefined>();
  /** The text the characters were left out of, as it is shown; empty where none is. */
  readonly text = input.required<string>();
}
