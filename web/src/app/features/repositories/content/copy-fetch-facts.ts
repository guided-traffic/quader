import { Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CopyFetchFailure } from '../../../api/copy-api';
import { splitRef } from '../../../api/refs';
import { CopyButton } from '../../../shared/copy-button';
import { exchangeStatus } from '../../../shared/ui/connection-test-words';
import { DOWNLOAD_DETAIL_WORDS, failureSideText } from '../downloads/download-words';

/** The fetch in the tab Downloads of its remote repository: the repository (`<project>/<key>`) and the package the tab is narrowed to. */
export interface FetchDownload {
  readonly repository: string;
  readonly name: string;
}

/**
 * The facts of a copy's failed fetch under **Technical details** (R-UI-299, Q-STOR-21860): the cause's code, whose failure it was, the
 * upstream's status and the trace ID with its copy action, in the words of a failed download's facts. The refusal's own code and the
 * server's text follow in `<quader-technical-details>`. Where the remote repository's tab Downloads lists the fetch, a link leads to it
 * there, with its stages.
 */
@Component({
  selector: 'quader-copy-fetch-facts',
  imports: [CopyButton, RouterLink],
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
    @if (download(); as d) {
      <p class="downloads">
        <a [routerLink]="tab()" [queryParams]="{ name: d.name }" (click)="followed.emit()" data-testid="copy-fetch-downloads" i18n="@@copy.fetch.downloads"
          >Show this download in Downloads of <span translate="no">{{ d.repository }}</span></a
        >
      </p>
    }
  `,
  styles: `
    dl {
      margin-block-end: var(--quader-space-2);
    }
    .downloads {
      margin-block: 0 var(--quader-space-2);
      overflow-wrap: anywhere;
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
  /** Where the fetch is listed with its stages; null where no list holds it or the reader does not see the repository. */
  readonly download = input<FetchDownload | null>(null);
  /** The link was followed: a dialog around it closes. */
  readonly followed = output<void>();

  protected readonly tab = computed(() => {
    const { project, key } = splitRef(this.download()?.repository ?? '');
    return ['/projects', project, 'repositories', key, 'downloads'];
  });

  protected readonly words = DOWNLOAD_DETAIL_WORDS;
  protected readonly side = failureSideText;
  protected readonly status = exchangeStatus;
}
