import { DecimalPipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * How many addresses of the main installation the text below holds a mark for (bastion.md R-BAS-107): a Bastion's catalogue counts them
 * beside a text it quotes from a package's file (`masked`), and the main installation never does. The page goes by the count: the mark's
 * own words could be the author's.
 */
@Component({
  selector: 'quader-masked-note',
  imports: [DecimalPipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (count(); as n) {
      <p data-testid="masked-note" i18n="@@pkg.masked">{n, plural, =1 {1&nbsp;internal address was replaced by [internal address].} other {{{ n | number }}&nbsp;internal addresses were replaced by [internal address].}}</p>
    }
  `,
  styles: `
    p {
      margin: 0 0 var(--quader-space-3);
      color: var(--quader-text-muted);
    }
  `,
})
export class MaskedNote {
  readonly count = input<number | undefined>();
}
