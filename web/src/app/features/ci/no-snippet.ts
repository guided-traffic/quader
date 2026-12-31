import { Component, computed, input, output } from '@angular/core';
import { ApiError } from '../../api/problem';
import { describeCiProblem } from '../../core/http/problem-messages-ci';
import { ErrorNotice } from '../../shared/error-notice';

/**
 * What stands in the place of a CI job's snippet the server did not write (R-CI-027): one sentence where no host can be named for the job
 * (endpoints.md Q-EP-65420), as the client setup says it, since nothing failed and no second try helps; the error notice for all else.
 */
@Component({
  selector: 'quader-no-snippet',
  imports: [ErrorNotice],
  template: `
    @if (nowhere(); as sentence) {
      <p role="status" data-testid="snippet-nowhere">{{ sentence }}</p>
    } @else {
      <quader-error-notice [error]="error()" (retry)="retry.emit()" />
    }
  `,
})
export class NoSnippet {
  readonly error = input.required<ApiError>();
  readonly retry = output();
  protected readonly nowhere = computed(() => (this.error().code === 'ci_host_unknown' ? describeCiProblem('ci_host_unknown') : null));
}
