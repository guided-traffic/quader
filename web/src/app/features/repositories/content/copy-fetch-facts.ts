import { Component, input } from '@angular/core';
import { CopyFetchFailure } from '../../../api/copy-api';
import { CopyButton } from '../../../shared/copy-button';
import { exchangeStatus } from '../../../shared/ui/connection-test-words';
import { DOWNLOAD_DETAIL_WORDS, failureSideText } from '../downloads/download-words';

/**
 * The facts of a copy's failed fetch under **Technical details** (R-UI-299, Q-STOR-21860): the cause's code, whose failure it was, the
 * upstream's status and the trace ID with its copy action, in the words of a failed download's facts. The refusal's own code and the
 * server's text follow in `<quader-technical-details>`.
 */
@Component({
  selector: 'quader-copy-fetch-facts',
  imports: [CopyButton],
  template: `
    @let f = failure();
    <dl class="facts">
      <dt i18n="@@copy.fetch.cause">Cause</dt>
      <dd>
        <code translate="no">{{ f.code }}</code>
      </dd>
      <dt>{{ words.side }}</dt>
      <dd>{{ side(f.side) }}</dd>
      @if (f.status) {
        <dt>{{ words.status }}</dt>
        <dd>{{ status(f.status) }}</dd>
      }
      @if (f.trace; as trace) {
        <dt>{{ words.trace }}</dt>
        <dd data-testid="copy-fetch-trace">
          <span class="with-copy"
            ><code translate="no">{{ trace }}</code
            ><quader-copy-button class="on-line" [value]="trace" [label]="words.copyTrace" [quiet]="true"
          /></span>
        </dd>
      }
    </dl>
  `,
  styles: `
    dl {
      margin-block-end: var(--quader-space-2);
    }
    /* The ID breaks inside itself where the line has no room for it and its button, which stays beside it (a phone). */
    .with-copy {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    code {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    quader-copy-button {
      flex: none;
    }
  `,
})
export class CopyFetchFacts {
  readonly failure = input.required<CopyFetchFailure>();

  protected readonly words = DOWNLOAD_DETAIL_WORDS;
  protected readonly side = failureSideText;
  protected readonly status = exchangeStatus;
}
