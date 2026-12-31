import { Component, input } from '@angular/core';
import { AddressField } from '../../shared/address-field';
import { ShownLink } from './file-link-acts';
import { LinkAddress } from './file-link-model';

/** A live link with the copy button for each address it works at, or the sentence that its page's host opens none (R-UI-278, R-EP-005): in the dialog of a file, and at its row in a list. */
@Component({
  selector: 'quader-file-link-shown',
  imports: [AddressField],
  template: `
    @let s = shown();
    <section class="link-shown" aria-labelledby="link-shown-heading" data-testid="link-shown">
      <h3 id="link-shown-heading">
        @if (s.created) {
          <ng-container i18n="@@file-links.created">New link</ng-container>
        } @else {
          <ng-container i18n="@@file-links.shown">Link <span translate="no">{{ s.link.hint }}…</span></ng-container>
        }
      </h3>
      @for (a of s.addresses; track a.url) {
        <div class="address">
          <span class="field-label">{{ a.label }}</span>
          <quader-address-field [value]="a.url" [label]="a.label" [copyLabel]="copyLabel(a)" />
        </div>
      }
      @if (s.link.url === null) {
        <p class="hint" data-testid="link-nowhere" i18n="@@file-links.nowhere">This host opens no links. Ask an administrator which host does.</p>
      }
    </section>
  `,
  styles: `
    :host {
      display: block;
    }
    h3 {
      margin: 0;
      font: var(--quader-type-title-small);
    }
    .link-shown {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      padding: var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
    }
    .address {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
  `,
})
export class FileLinkShown {
  readonly shown = input.required<ShownLink>();

  protected copyLabel(a: LinkAddress): string {
    return $localize`:@@file-links.copy:Copy the link at ${a.label}:where:`;
  }
}
