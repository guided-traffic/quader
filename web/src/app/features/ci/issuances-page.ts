import { Component } from '@angular/core';
import { IssuanceList } from './issuance-list';

/** The issued CI tokens of every issuer (R-UI-035, R-CI-020), for the token administrators: the tab Issuances of the CI view (R-UI-279). */
@Component({
  selector: 'quader-ci-issuances-page',
  imports: [IssuanceList],
  template: `
    <p class="hint" i18n="@@ci.issuances.hint">
      Every token a job received through the exchange, with the job it was issued to. A record holds no token. Filter to find the tokens of one pipeline or job and revoke them together.
    </p>
    <quader-ci-issuance-list />
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
  `,
})
export class IssuancesPage {}
