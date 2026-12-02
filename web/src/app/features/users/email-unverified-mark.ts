import { Component } from '@angular/core';
import { Tooltip } from '../../shared/ui/tooltip';

/**
 * The mark of an e-mail address the identity provider did not verify (R-AUTH-007, R-UI-024), wherever an administrator reads a
 * user's address: the users list and the user's page. Any account of a configured provider can claim any address; the mark keeps
 * an administrator who looks a person up by address from taking such an account for its owner. The caller renders it only for a
 * user with an address and `emailVerified: false`.
 */
@Component({
  selector: 'quader-email-unverified-mark',
  imports: [Tooltip],
  template: `
    <span class="badge warn" tabindex="0" data-testid="email-unverified" [quaderTooltip]="help">
      <span class="material-icons" aria-hidden="true">warning</span>
      <ng-container i18n="@@users.email-unverified">Not verified</ng-container>
    </span>
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class EmailUnverifiedMark {
  protected readonly help = $localize`:@@users.email-unverified.help:The identity provider did not confirm that this user owns the address. Do not rely on it to recognize the person.`;
}
