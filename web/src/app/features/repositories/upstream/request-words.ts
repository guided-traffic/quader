import { DeliveryRequest } from '../../../api/delivery-requests-api';

/** Why a request's examination did not start, as the API answers it (R-CUR-015, Q-CUR-284). */
export type ExaminationRefusal = NonNullable<DeliveryRequest['examinationRefused']>;

/** The codes of an examination's refusal, in the order the spec lists them. */
export const EXAMINATION_REFUSALS: readonly ExaminationRefusal[] = ['guarded', 'budget', 'upstreamLimit', 'blocked', 'queueFull'];

/**
 * Why a request was not examined, in the reader's language (R-UI-214, Q-CUR-284): one sentence per code, which the deciders read after
 * "Not examined". The server answers a code, never a sentence.
 */
export function examinationRefusalText(code: ExaminationRefusal): string {
  switch (code) {
    case 'guarded':
      return $localize`:@@requests.refused.guarded:this repository keeps the name away from its upstream, so the request did not send it there`;
    case 'budget':
      return $localize`:@@requests.refused.budget:the asker's download limits were used up`;
    case 'upstreamLimit':
      return $localize`:@@requests.refused.upstream-limit:the repository's upstream limit was used up`;
    case 'blocked':
      return $localize`:@@requests.refused.blocked:the asker's requests were refused for a while after too many refusals`;
    case 'queueFull':
      return $localize`:@@requests.refused.queue-full:the repository's download queue was full`;
  }
}
