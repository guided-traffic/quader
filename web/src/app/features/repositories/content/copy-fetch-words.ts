import { CopyFetchFailure } from '../../../api/copy-api';
import { formatCount } from '../../../shared/format-count';
import { plainText } from '../../../shared/value-list';
import { failureSentence, readTimeSentence, statusSentence } from '../downloads/download-words';

/*
 * Why a copy could not fetch a file through its source remote, in the reader's language (storage.md R-STOR-019, Q-STOR-21860; R-UI-299):
 * the sentence the failed download of the file has (`failureSentence`), and whether copying again can help. The dialog puts what the copy
 * lacks before it (`refusalText` of copy-model.ts). Every sentence is written from the failure's code and members, never from the
 * server's text (R-UI-214).
 */

/**
 * The cause where the download's sentence does not fit a copy: a code only a client's own read ends with has none there, and some speak
 * of the download queue's next attempt or of who started the download. Null for every other code. No sentence of Quader's own refusals
 * names the upstream as the one that failed.
 */
function ownSentence(f: CopyFetchFailure): string | null {
  const unread = readTimeSentence(f);
  if (unread !== null) return plainText(unread);
  switch (f.code) {
    case 'populate_not_permitted':
      return $localize`:@@copy.fetch.populate:You may read the source, but not bring new files into its cache.`;
    case 'not_allowed_in_repository':
      return $localize`:@@copy.fetch.not-allowed:The source's rules do not deliver the file, so it was not fetched.`;
    case 'forbidden':
      return $localize`:@@copy.fetch.forbidden:You do not have a permission that fetching the file needs.`;
    case 'conflict':
      return $localize`:@@copy.fetch.not-kept:The source stores none of the files it fetches, so there is none to copy.`;
    case 'download_limit_reached':
      return $localize`:@@copy.fetch.download-limit:Your download limit is reached, so the file was not fetched.`;
    case 'too_many_parallel_transfers':
      return $localize`:@@copy.fetch.parallel:As many of your transfers run as your limit allows, so the file was not fetched.`;
    case 'upstream_limit_reached':
      return $localize`:@@copy.fetch.upstream-limit:The limit for requests to upstreams is reached, so the file was not fetched.`;
    case 'fetch_queue_timeout':
      return $localize`:@@copy.fetch.queue:The source fetches as many files at a time as its settings allow, and no place became free in time.`;
    case 'upstream_paced':
      return $localize`:@@copy.fetch.paced:The source's settings limit how many requests a minute it sends, and none was free in time.`;
    case 'upstream_assumed_offline':
      return $localize`:@@copy.fetch.circuit:Requests of the source failed several times in a row, so Quader sends none for a while.`;
    case 'upstream_pause':
      return $localize`:@@copy.fetch.pause:The upstream asked Quader to wait before it asks again, so nothing was sent.`;
    case 'preempted':
      return $localize`:@@copy.fetch.preempted:Downloads of clients went first, so this request had no turn.`;
    case 'upstream_rate_limited':
      return $localize`:@@copy.fetch.rate-limited:The upstream limits how often Quader may ask it.`;
    case 'upstream_timeout':
      return $localize`:@@copy.fetch.timeout:The upstream had not answered when the time was over that Quader gives this request in a copy; it may only be slow.`;
    case 'content_unavailable':
      return $localize`:@@copy.fetch.lost:The source's stored copy of the file cannot be read.`;
    case 'upstream_item_too_large':
    case 'payload_too_large':
    case 'npm_too_large':
      // The download's sentence without a bound sends the reader to the technical details, which a copy does not show.
      return f.bound ? null : $localize`:@@copy.fetch.own-limit:A limit of Quader's own refused what the upstream sent.`;
    case 'server_busy':
    case 'shutting_down':
    case 'unavailable':
      return $localize`:@@copy.fetch.busy:Quader could not run the fetch at that moment.`;
    default:
      // The download's sentence of this code sends the reader to the upstream's answer, which a copy does not show.
      return f.code === 'upstream_unexpected_status' && f.status ? plainText(statusSentence(f.class, null, f.status)!) : null;
  }
}

/** Whether the cause's sentence says already that another attempt ends the same. */
const SAYS_IT_REPEATS = (f: CopyFetchFailure): boolean => f.class === 'upstream_invalid' || f.code === 'quota_exceeded';

/** What follows (R-UI-299): when a copy may pass, where it may, or that it ends the same. "" where the cause's sentence says it. */
function followSentence(f: CopyFetchFailure): string {
  if (f.retry.reason !== 'may_pass') {
    if (SAYS_IT_REPEATS(f)) return '';
    // A limit no setting raises: there is nothing to change (Q-CUR-27530).
    return f.bound?.raisedBy === 'nobody'
      ? $localize`:@@copy.fetch.repeats-always:Copying it again ends the same.`
      : $localize`:@@copy.fetch.repeats:Copying it again ends the same until that is changed.`;
  }
  return f.retryAfter
    ? $localize`:@@copy.fetch.again-in:Copy it again in ${formatCount(f.retryAfter)}:seconds:\u00a0s.`
    : $localize`:@@copy.fetch.again:Copy it again later.`;
}

/** Why the fetch failed, and whether copying again can help; `stored` where the source holds a copy that is out of date. */
export function fetchFailureText(f: CopyFetchFailure, stored = false): string {
  const why =
    stored && f.code === 'not_cached_offline'
      ? $localize`:@@copy.fetch.offline-stored:The source is offline, so Quader sent no request.`
      : (ownSentence(f) ?? plainText(failureSentence({ ...f, address: null, target: null, retryAfter: f.retryAfter ?? null })));
  return [why, followSentence(f)].filter((s) => s !== '').join(' ');
}
