import german from '../../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { CopyFetchFailure, CopyMessage } from '../../../api/copy-api';
import { refusalOf, refusedGroups } from './copy-model';
import { fetchFailureText } from './copy-fetch-words';

// The copy dialog's sentence of a version whose source remote could not fetch a file (storage.md R-STOR-019, R-UI-299): what the copy
// lacks, whose the failure was, whether copying again can help. Pure functions, milliseconds.

const failure = (over: Partial<CopyFetchFailure>, reason: 'may_pass' | 'repeats' = 'repeats'): CopyFetchFailure => ({
  class: 'gate_refused', side: 'quader', step: 'gate', code: 'x', retry: { decision: 'none', reason, at: null }, ...over,
});

const upstreamError = failure({ class: 'upstream_error', side: 'upstream', step: 'status', code: 'upstream_error', status: 502 }, 'may_pass');
const rateLimited = failure({ class: 'upstream_rate_limited', side: 'upstream', step: 'status', code: 'upstream_rate_limited', status: 429, retryAfter: 30 }, 'may_pass');
const offline = failure({ class: 'circuit_open', step: 'request', code: 'not_cached_offline' });

/** One failure per side and recourse, and every code whose sentence is a copy's own. */
const FAILURES: readonly CopyFetchFailure[] = [
  upstreamError,
  rateLimited,
  offline,
  failure({ class: 'upstream_unexpected', side: 'upstream', step: 'status', code: 'upstream_unexpected_status', status: 418 }),
  failure({ class: 'upstream_auth', side: 'upstream', step: 'status', code: 'upstream_auth_failed', status: 401 }),
  failure({ class: 'upstream_invalid', side: 'upstream', step: 'parse', code: 'upstream_error', status: 200 }),
  failure({ class: 'network', side: 'connection', step: 'connect', code: 'upstream_unreachable' }, 'may_pass'),
  failure({ class: 'network', side: 'connection', step: 'request', code: 'upstream_timeout' }, 'may_pass'),
  failure({ class: 'tls', side: 'connection', step: 'tls', code: 'tls_untrusted' }),
  failure({ class: 'circuit_open', step: 'request', code: 'upstream_assumed_offline', retryAfter: 20 }, 'may_pass'),
  failure({ class: 'circuit_open', step: 'request', code: 'upstream_pause', retryAfter: 20 }, 'may_pass'),
  failure({ class: 'internal', step: 'request', code: 'preempted' }, 'may_pass'),
  failure({ class: 'bound', step: 'body', code: 'upstream_item_too_large', bound: { key: 'provenance_bytes', limit: 10, value: 20, raisedBy: 'nobody' } }),
  failure({ class: 'bound', step: 'body', code: 'upstream_item_too_large' }),
  failure({ class: 'storage', step: 'store', code: 'quota_exceeded' }),
  failure({ class: 'storage', step: 'store', code: 'object_store_unavailable' }, 'may_pass'),
  failure({ class: 'internal', step: 'request', code: 'internal' }, 'may_pass'),
  ...['populate_not_permitted', 'not_allowed_in_repository', 'forbidden', 'conflict'].map((code) => failure({ code })),
  ...[
    'download_limit_reached', 'too_many_parallel_transfers', 'upstream_limit_reached', 'fetch_queue_timeout', 'upstream_paced', 'content_unavailable',
    'server_busy',
  ].map((code) => failure({ class: 'bound', step: 'request', code, retryAfter: 60 }, 'may_pass')),
];

/** The German units, as the application loads them: a placeholder of the file is one of the message. */
function germanUnits(): Record<string, string> {
  const xml = new DOMParser().parseFromString(german, 'application/xml');
  const out: Record<string, string> = {};
  for (const unit of xml.querySelectorAll('unit')) {
    const target = unit.querySelector('target');
    if (!target) continue;
    out[unit.id] = [...target.childNodes].map((n) => (n.nodeType === Node.ELEMENT_NODE ? `{$${(n as Element).getAttribute('equiv')}}` : n.textContent)).join('');
  }
  return out;
}

describe('Why a copy could not fetch a file, in the dialog (R-UI-299)', () => {
  afterEach(() => clearTranslations());

  it('R-STOR-019 a refused version says what the copy lacks, why, and whether copying again can help', () => {
    const lacks = 'Whether this chart is signed is not known: the source could not fetch its provenance file. ';
    expect(refusalOf('helm_provenance_unavailable', upstreamError)).toBe(
      `${lacks}The upstream answered 502 Bad Gateway, an error of its own. A later attempt may succeed. Copy it again later.`,
    );
    expect(refusalOf('helm_provenance_unavailable', rateLimited)).toBe(`${lacks}The upstream limits how often Quader may ask it. Copy it again in 30\u00a0s.`);
    expect(refusalOf('helm_provenance_unavailable', offline)).toBe(
      `${lacks}The repository is offline and the file is not in its cache, so Quader sent no request. Copying it again ends the same until that is changed.`,
    );
    expect(refusalOf('conan_not_cached', failure({ code: 'populate_not_permitted' }))).toBe(
      'The source lacks a file of a revision and could not fetch it. You may read the source, but not bring new files into its cache. Copying it again ends the same until that is changed.',
    );
    // The page of a PyPI project is stored and out of date: offline says nothing of a file that is not in the cache.
    const page = "The source's page of this project is out of date and could not be renewed, so whether this release was yanked since is not known. ";
    expect(refusalOf('pypi_page_stale', offline)).toBe(
      `${page}The source is offline, so Quader sent no request. Copying it again ends the same until that is changed.`,
    );
    expect(refusalOf('pypi_page_stale', upstreamError)).toBe(
      `${page}The upstream answered 502 Bad Gateway, an error of its own. A later attempt may succeed. Copy it again later.`,
    );
    // The time is Quader's, and the upstream may only be slow.
    expect(refusalOf('pypi_page_stale', failure({ class: 'network', side: 'connection', step: 'request', code: 'upstream_timeout' }, 'may_pass'))).toBe(
      `${page}The upstream had not answered when the time was over that Quader gives this request in a copy; it may only be slow. Copy it again later.`,
    );
    // A limit no setting raises: there is nothing to change before another copy; without its bound a limit says whose it is.
    const ratio = { key: 'archive_ratio', limit: 100, value: 101 } as const;
    const tooLarge = { class: 'bound', step: 'parse', code: 'upstream_item_too_large' } as const;
    expect(fetchFailureText(failure({ ...tooLarge, bound: { ...ratio, raisedBy: 'nobody' } }))).toBe(
      'Quader refused the archive the upstream sent: it unpacks to more than 100\u00a0times its packed size and 64\u00a0MiB, or one file in it to more than that many times its own. No setting raises this limit. Copying it again ends the same.',
    );
    // A read that did not end in time may end at the next copy.
    expect(fetchFailureText(failure({ ...tooLarge, bound: { key: 'read_seconds', limit: 30, value: 30, raisedBy: 'nobody' } }, 'may_pass'))).toBe(
      'Quader did not finish reading the file the upstream sent within 30\u00a0seconds, so nothing was stored. No setting raises this limit. Copy it again later.',
    );
    expect(fetchFailureText(failure(tooLarge))).toBe("A limit of Quader's own refused what the upstream sent. Copying it again ends the same until that is changed.");
    // Without a failed fetch the remote holds no whole revision: the sentence says what helps then.
    expect(refusalOf('conan_not_cached', undefined)).toBe('The remote lacks a file of a revision and could not fetch it; copy the folder of a revision it holds whole.');
    expect(refusalOf('exists', undefined)).toBe('The target holds other content here.');
  });

  it('R-STOR-019 in both languages no two causes share a sentence, none names the next attempt of a queue, and no refusal of Quader\'s own blames the upstream', () => {
    for (const language of ['en', 'de']) {
      if (language === 'de') loadTranslations(germanUnits());
      const said = FAILURES.map((f) => fetchFailureText(f));
      expect(fetchFailureText(offline, true), language).toMatch(language === 'en' ? /^The source is offline/ : /^Die Quelle ist offline/);
      expect(new Set(said).size, language).toBe(FAILURES.length);
      said.forEach((sentence, i) => {
        expect(sentence).not.toMatch(/next attempt|nächste[rn]? Versuch|\{\$/);
        expect(sentence).toMatch(language === 'en' ? /Copy it again|ends the same/ : /Kopieren Sie|endet genauso/);
        if (FAILURES[i]!.side === 'quader') expect(sentence).not.toMatch(/upstream (answered|failed|did not|refused)|Upstream (hat|antwortete)/i);
      });
    }
  });

  it('R-STOR-019 files refused for one code and two causes are two lines, those of one cause one', () => {
    const file = (path: string, fetch: CopyFetchFailure): CopyMessage => ({ level: 'error', path, code: 'conan_not_cached', text: 't', fetch });
    const groups = refusedGroups([file('d/a', upstreamError), file('d/b', offline), file('d/c', { ...upstreamError, trace: 'other' })], 'd');
    expect(groups.map((g) => [g.fetch?.code, g.paths])).toEqual([
      ['upstream_error', ['a', 'c']],
      ['not_cached_offline', ['b']],
    ]);
  });
});
