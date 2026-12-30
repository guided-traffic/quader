import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * The lines under a Bastion's figures that say whose they are (R-UI-240, Q-UI-85430), one sentence each: the muted colour of a fact, the
 * warning's colour with its icon where a replica cannot use the Bastion's Valkey.
 */
@Component({
  selector: 'quader-bastion-state-lines',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @for (l of lines(); track $index) {
      <p class="hint line" [class.warn]="l.warn" data-testid="bastion-state-line">
        @if (l.warn) {<span class="material-icons inline" aria-hidden="true">warning</span>}<span>{{ l.text }}</span>
      </p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .line {
      max-inline-size: var(--quader-settings-measure);
      margin-block: var(--quader-space-1) 0;
    }
  `,
})
export class BastionStateLines {
  readonly lines = input.required<readonly { readonly text: string; readonly warn: boolean }[]>();
}
