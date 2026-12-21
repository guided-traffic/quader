import { ChangeDetectionStrategy, Component, LOCALE_ID, computed, inject, input, output } from '@angular/core';
import { ApiError } from '../../../api/problem';
import { RemoteDownloadFailure } from '../../../api/remote-downloads-api';
import { Notifier } from '../../../core/notifier';
import { CopyButton } from '../../../shared/copy-button';
import { ErrorNotice } from '../../../shared/error-notice';
import { Loading } from '../../../shared/ui/loading';
import { Stages } from '../../../shared/ui/stages';
import { TechnicalDetails } from '../../../shared/technical-details';
import { TimeAgo } from '../../../shared/ui/time-ago';
import { exchangeStatus } from '../../../shared/ui/connection-test-words';
import { headerEntries } from './download-limit-notice';
import {
  DOWNLOAD_DETAIL_WORDS,
  FollowLine,
  attemptLines,
  downloadReport,
  downloadStageRows,
  failureClassText,
  failureSideText,
  failureStepText,
  followText,
  requestStageRows,
} from './download-words';

/**
 * A failure of a download from a remote with its technical details (api-and-ui.md R-UI-299, remote-curation.md R-CUR-035): the
 * stages of the run in order, the failed one with its reason, its facts and its exchange folded; the attempts, newest first, and what
 * follows; the facts a script and an administrator need, the trace ID with its copy action; and **Copy report**, the text of all of it
 * for a ticket. Only what the API answered this reader is shown: where it withholds the upstream's answer, one line says who reads it
 * (R-CUR-036). The stages come with `GET downloads/{id}` alone: until they are read the spinner stands in their place; a bulk's
 * failure has none, and its server sentence and the upstream's answer stand under the facts. A failure of one request that the API
 * answers without stages (a mirror's package, R-REPO-086) shows the stages of that request, composed from its step (`request`,
 * Q-UI-2490), and what follows in its place's words (`followed`). It is the row's details, the place of a file's digest and the trace ID
 * (R-UI-283, `data-detail`).
 */
@Component({
  selector: 'quader-download-failure',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'data-detail': '' },
  imports: [CopyButton, ErrorNotice, Loading, Stages, TechnicalDetails, TimeAgo],
  templateUrl: './download-failure.html',
  styleUrl: './download-failure.scss',
})
export class DownloadFailure {
  /** The failure, whole where `GET downloads/{id}` answered it, else as the list answered it. */
  readonly failure = input.required<RemoteDownloadFailure>();
  /** The row's subject ("left-pad 1.3.0") or the bulk's title, the report's first line. */
  readonly subject = input.required<string>();
  /** The row's origin and state in words, the report's second line. */
  readonly origin = input<string | null>(null);
  readonly state = input('');
  /** A client's failed fetch: its attempts are told apart by their times, not by numbers (Q-CUR-321). */
  readonly client = input(false);
  /** The run has stages (a row's failure): they are read, or being read. A bulk's has none. */
  readonly staged = input(false);
  /**
   * A failure of one request without the API's stages (a mirror's package): the stages of that request are composed from its step and
   * its exchanges (Q-UI-2490), the failed one folding the last exchange.
   */
  readonly request = input(false);
  /** What follows the failure in its place's words (a mirror's pass, Q-REPO-697), in place of the queue's; undefined says the queue's. */
  readonly followed = input<FollowLine | null | undefined>(undefined);
  /** The read of the whole failure failed: its notice stands in the stages' place. */
  readonly error = input<ApiError | null>(null);
  readonly retry = output<void>();

  private readonly locale = inject(LOCALE_ID);
  private readonly notifier = inject(Notifier);

  protected readonly words = DOWNLOAD_DETAIL_WORDS;
  protected readonly stages = computed(() =>
    this.request() ? requestStageRows(this.failure(), this.locale) : downloadStageRows(this.failure(), this.locale),
  );
  /** The stages of one request, composed: they stand where a row's stages stand, and the upstream's answer is folded in them. */
  protected readonly composed = computed(() => this.request() && this.stages().length > 0);
  protected readonly attempts = computed(() => attemptLines(this.failure(), this.client()));
  protected readonly follow = computed(() => {
    const own = this.followed();
    return own === undefined ? followText(this.failure()) : own;
  });
  /** The failed stage shows its request and answer: the address and the status stand there, not twice in the facts. */
  protected readonly exchanged = computed(() =>
    this.composed() ? (this.failure().exchanges ?? []).length > 0 : (this.failure().stages ?? []).some((s) => s.exchange !== null),
  );
  protected readonly classText = failureClassText;
  protected readonly stepText = failureStepText;
  protected readonly sideText = failureSideText;
  protected readonly status = exchangeStatus;
  protected readonly headerList = headerEntries;

  protected async copyReport(): Promise<void> {
    const report = downloadReport(
      {
        subject: this.subject(),
        origin: this.origin(),
        state: this.state(),
        failure: this.failure(),
        stages: this.stages(),
        client: this.client(),
      },
      new Date(),
      this.locale,
    );
    try {
      await navigator.clipboard.writeText(report);
      this.notifier.status($localize`:@@copy.done:Copied to the clipboard.`);
    } catch {
      this.notifier.alert($localize`:@@copy.failed:The clipboard is not available. Select the text and copy it.`);
    }
  }
}
