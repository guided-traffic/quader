import { Component } from '@angular/core';
import { Tooltip } from '../../shared/ui/tooltip';

/**
 * The mark of a policy that grants nothing (R-AUTHZ-004, R-UI-027): every repository it named was deleted, and a repository created
 * later under the same key is not covered. It says why and what helps, in both lists of policies (Q-UI-2602).
 */
@Component({
  selector: 'quader-inert-policy-mark',
  imports: [Tooltip],
  template: `
    <span class="badge warn" tabindex="0" [quaderTooltip]="help"><span class="material-icons" aria-hidden="true">warning</span><ng-container i18n="@@policies.inert">Grants nothing</ng-container></span>
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class InertPolicyMark {
  protected readonly help = $localize`:@@policies.inert.help:The repositories this policy named were deleted. Choose others in the policy, or delete it.`;
}
