import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../../api/problem';
import { DOWNLOAD_FAILURE_CLASSES, RemoteDownloadExchange, RemoteDownloadFailure, RemoteDownloadsApi } from '../../../api/remote-downloads-api';
import { RepositoriesApi } from '../../../api/repositories-api';
import { SessionApi } from '../../../api/session-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../../api/testing/fakes-catalog';
import { FakeSessionApi } from '../../../api/testing/fakes';
import { FakeRemoteDownloadsApi, downloadBulk, downloadFailure, downloadLimit, downloadRow, downloadSync } from '../../../api/testing/fakes-remote-downloads';
import { LIVE_SLOW_MS } from '../../../core/live-refresh';
import { Notifier } from '../../../core/notifier';
import { drawUntil, expectAccessible, holdCalls, renderScreen, settle, text, waitUntil } from '../../../testing/screen';
import { QuaderDialog } from '../../../shared/ui/dialog';
import { RepositoryContent } from '../content/repository-content';
import { DownloadPreviewDialog } from '../upstream/download-preview-dialog';
import { RemoteDownloads, DOWNLOADS_REFRESH_MS } from './remote-downloads';
import { failureSentence, requestStageRows } from './download-words';
import { plainText } from '../../../shared/value-list';

const SELF = '00000000-0000-0000-0000-000000000001';

function setVisibility(state: 'visible' | 'hidden'): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state });
  document.dispatchEvent(new Event('visibilitychange'));
}
const REMOTE = { key: 'npmjs', project: 'web', class: 'remote', format: 'npm', description: '', remote: { url: 'https://registry.npmjs.org', cacheFillAction: 'read' } };
const LOCAL = { key: 'npm-local', project: 'web', class: 'local', format: 'npm', description: '' };
const GENERIC_REMOTE = { key: 'github', project: 'web', class: 'remote', format: 'generic', description: '', remote: { url: 'https://github.com/', cacheFillAction: 'read' } };

/** The queue of the cases: one row in each state and of each origin the tab words differently. */
function queue(fake: FakeRemoteDownloadsApi): void {
  fake.rows = [
    downloadRow({ id: 'r-run', name: '@acme/a', version: '1.2.0', origin: 'bulk', bulk: 'b-1', state: 'running', attempts: 1, files: 1, stored: 1, bytes: 2_202_009 }),
    downloadRow({
      id: 'r-wait',
      mayAct: true,
      name: 'lodash',
      version: '4.17.21',
      origin: 'person',
      startedBy: { id: SELF, name: 'Alice' },
      state: 'waiting',
      attempts: 2,
      nextAttemptAt: '2099-01-01T00:00:00Z',
      failure: downloadFailure({ class: 'upstream_rate_limited', status: 429, attempt: 2, retryAfter: 120 }),
    }),
    downloadRow({ id: 'r-fail', name: 'left-pad', version: '1.3.0', origin: 'client', mayAct: true, occurrences: 14, state: 'failed', attempts: 5, failure: downloadFailure() }),
    downloadRow({
      id: 'r-tls',
      name: 'internal-tool',
      version: '2.0.0',
      origin: 'person',
      startedBy: { id: null, name: null },
      state: 'failed',
      attempts: 1,
      failure: downloadFailure({
        class: 'tls',
        step: 'tls',
        code: 'tls_untrusted',
        status: null,
        excerpt: null,
        address: 'https://registry.example.com:8443/internal-tool/-/internal-tool-2.0.0.tgz',
        detail: 'The TLS certificate of registry.example.com:8443 is not trusted by this installation; add its CA to outbound.tls.ca_file.',
        attempt: 1,
      }),
    }),
    downloadRow({ id: 'r-done', name: 'react', version: '19.0.0', origin: 'probe', state: 'done', outcome: 'completed', files: 1, stored: 1, bytes: 1024 }),
  ];
  fake.bulks = [downloadBulk({ id: 'b-1', subject: '@acme/a' })];
}

async function open(
  options: {
    manage?: boolean;
    url?: string;
    rows?: (fake: FakeRemoteDownloadsApi) => void;
    upstreamName?: string;
    repository?: string;
    format?: string;
    capabilities?: readonly string[];
  } = {},
) {
  const r = await renderScreen(RemoteDownloads, {
    inputs: { repository: options.repository ?? 'web/npmjs', format: options.format ?? 'npm', ...(options.upstreamName ? { upstreamName: options.upstreamName } : {}) },
    setup: async (get) => {
      const session = get(SessionApi) as FakeSessionApi;
      session.meResult = { capabilities: [...(options.capabilities ?? [])] as never, roles: [] };
      session.allow = (c) => c.action !== 'manage' || options.manage === true;
      (options.rows ?? queue)(get(RemoteDownloadsApi) as FakeRemoteDownloadsApi);
      await get(Router).navigateByUrl(options.url ?? '/projects/web/repositories/npmjs/downloads');
    },
  });
  await settle(r.fixture);
  return { ...r, fake: r.get(RemoteDownloadsApi) as FakeRemoteDownloadsApi };
}

function rowOf(root: HTMLElement, name: string): HTMLTableRowElement {
  return [...root.querySelectorAll<HTMLTableRowElement>('[data-testid="download-rows"] tbody tr:not(.expansion)')].find((tr) =>
    tr.querySelector('th')?.textContent?.includes(name),
  )!;
}

/** The bulk the owner started on 2026-11-24: its expansion failed before it queued a row (the catalogue host was refused). */
function refusedBulk() {
  return downloadBulk({
    id: 'b-hub',
    subject: 'guidedtraffic/valkey-operator',
    // Started with pre-releases, which **Start again** keeps whatever a new download takes by default (Q-CUR-304).
    bounds: { maxVersions: 100, maxBytes: 107374182400, includePrereleases: true, fromVersion: null, toVersion: null, toInclusive: true },
    state: 'failed',
    versionsFound: 0,
    versionsQueued: 0,
    rows: {},
    startedBy: { id: SELF, name: 'Alice' },
    finishedAt: '2026-11-24T10:05:03Z',
    failure: downloadFailure({
      class: 'upstream_unexpected',
      step: 'status',
      code: 'foreign_host_denied',
      file: null,
      address: null,
      target: 'https://hub.docker.com/v2/namespaces/guidedtraffic/repositories/valkey-operator/tags',
      status: null,
      excerpt: null,
      attempt: 0,
      detail:
        'The download failed at the step status. The upstream document points to the host hub.docker.com, which is neither the upstream of the repository upstream/docker-hub nor one of its extraHosts.',
    }),
  });
}

/** The trace ID of the attempt's run, as the API answers it (R-CUR-035). */
const TRACE = '4bf92f3577b34da6a3ce929d0e0e4736';
const FILE_EXCHANGE: RemoteDownloadExchange = {
  role: 'file',
  method: 'GET',
  address: 'https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz',
  status: 503,
  contentType: 'text/html',
  received: 46,
  expected: 300,
  ms: 1234,
  answeredHost: null,
};

/**
 * A failure as `GET downloads/{id}` answers it (R-CUR-036): the upstream answered the tarball 503 on the second attempt, the first
 * could not connect; the next attempt follows. Its stages, its exchanges and its earlier attempt the list leaves out.
 */
function wholeFailure(over: Partial<RemoteDownloadFailure> = {}): RemoteDownloadFailure {
  return downloadFailure({
    attempt: 2,
    retry: { decision: 'retry', reason: 'may_pass', at: '2099-01-01T00:00:00Z' },
    received: 46,
    expected: 300,
    trace: TRACE,
    job: '01900000-0000-7000-8000-0000000000f1',
    exchanges: [
      { role: 'plan', method: 'GET', address: 'https://registry.npmjs.org/left-pad', status: 200, contentType: 'application/json', received: 1200, expected: 1200, ms: 80, answeredHost: null },
      FILE_EXCHANGE,
    ],
    earlier: [{ attempt: 1, at: '2026-11-24T08:01:00Z', class: 'network', step: 'connect', code: 'upstream_unreachable', status: null, side: 'connection', continuedFrom: null, restarted: null }],
    stages: [
      { stage: 'plan', state: 'passed', reason: null, facts: [{ name: 'files', value: '1' }], exchange: null },
      { stage: 'gate', state: 'passed', reason: null, facts: [{ name: 'admitted', value: '1' }, { name: 'refused', value: '0' }], exchange: null },
      {
        stage: 'transfer',
        state: 'failed',
        reason: 'upstream_error',
        facts: [{ name: 'bytes', value: '0' }, { name: 'file', value: 'left-pad/-/left-pad-1.3.0.tgz' }, { name: 'received', value: '46' }, { name: 'expected', value: '300' }],
        exchange: FILE_EXCHANGE,
      },
      { stage: 'verify', state: 'not_reached', reason: null, facts: [], exchange: null },
      { stage: 'store', state: 'not_reached', reason: null, facts: [], exchange: null },
    ],
    ...over,
  });
}

/** The owner's model of 2026-12-20: its manifest names more layers than Quader reads, a refusal of Quader's own (R-CUR-034). */
function boundFailure(): RemoteDownloadFailure {
  return downloadFailure({
    class: 'bound',
    side: 'quader',
    step: 'parse',
    code: 'ollama_manifest_invalid',
    bound: { key: 'model_layers', limit: 10_000, value: 10_001, raisedBy: 'nobody' },
    retry: { decision: 'none', reason: 'repeats', at: null },
    file: null,
    address: 'https://registry.ollama.ai/v2/library/muse-glimmer-1.5/manifests/30b-mlx-bf16',
    status: 200,
    excerpt: null,
    attempt: 1,
    detail: "Quader does not take this model: its manifest names 10001 layers, more than the 10000 it reads. Another attempt ends the same.",
  });
}

/** A queue of one row the reader started, waiting after its second attempt failed: the whole failure behind it. */
function wholeQueue(fake: FakeRemoteDownloadsApi): void {
  fake.rows = [
    downloadRow({
      id: 'r-503',
      name: 'left-pad',
      version: '1.3.0',
      startedBy: { id: SELF, name: 'Alice' },
      state: 'waiting',
      attempts: 2,
      nextAttemptAt: '2099-01-01T00:00:00Z',
      files: 1,
      failure: wholeFailure(),
    }),
  ];
}

/** Opens the row of left-pad in the whole queue. */
function open503(root: HTMLElement): void {
  rowOf(root, 'left-pad').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
}

describe('The tab Downloads of a remote repository', () => {
  it('R-UI-299 R-CUR-018 a failure says in one sentence what went wrong and whose it was, and the state says what follows', async () => {
    const { root } = await open();
    const waiting = rowOf(root, 'lodash');
    expect(text(waiting)).toContain('You');
    expect(text(waiting)).toContain('Attempt 2 of 5');
    expect(text(waiting)).toContain('next');
    expect(text(waiting)).toContain('The upstream limits how often Quader may ask it and asked to wait 120 s');
    // The upstream's answer names the host that gave it and its status with the reason phrase; the class and the code are details.
    const client = rowOf(root, 'left-pad');
    expect(text(client)).toContain('Client');
    expect(text(client)).toContain('14 times');
    expect(text(client.querySelector('.failure-line')!)).toBe('registry.npmjs.org answered 503 Service Unavailable, an error of its own. A later attempt may succeed.');
    expect(client.querySelector('.failure-line code')?.textContent).toBe('registry.npmjs.org');
    // A client's failed fetch is retried by the client's next fetch, not by Quader: no attempt of a count.
    expect(text(client)).not.toContain('Attempt');
    const tls = rowOf(root, 'internal-tool');
    expect(text(tls.querySelector('.failure-line')!)).toBe(
      'This installation does not trust the certificate of registry.example.com:8443. An administrator adds the certificate authority that signed it.',
    );
    expect(text(tls)).toContain('A person');
    expect(text(rowOf(root, 'react'))).toContain('Probe');
    await expectAccessible(root);
  });

  it('R-UI-299 R-CUR-018 R-UI-300 one column Status says a running retry runs, never its earlier failure, and Progress shows its bar with figures that say what they are', async () => {
    const earlier = downloadFailure({ attempt: 1 });
    const { root } = await open({
      rows: (f) => {
        f.rows = [
          downloadRow({
            id: 'r-model', name: 'library/muse-glimmer-1.5', version: '30b-mlx-bf16', state: 'running', attempts: 2, failure: earlier,
            progress: { bytes: 12 * 1024 ** 3, resumedBytes: 0, restarted: null, waitsForTurnUntil: null, total: 30 * 1024 ** 3, bytesPerSecond: 22 * 1024 ** 2, elapsedSeconds: 547 },
          }),
          downloadRow({ id: 'r-open', name: 'open-size', version: '1.0.0', state: 'running', attempts: 1, progress: { bytes: 4 * 1024 ** 2, resumedBytes: 0, restarted: 'changed', waitsForTurnUntil: null, total: null, bytesPerSecond: null, elapsedSeconds: 2 } }),
          downloadRow({ id: 'r-cut', name: 'was-cut', version: '1.0.0', state: 'running', attempts: 1, progress: { bytes: 13 * 1024 ** 3, resumedBytes: 12.5 * 1024 ** 3, restarted: null, waitsForTurnUntil: null, total: 30 * 1024 ** 3, bytesPerSecond: null, elapsedSeconds: 2 } }),
          downloadRow({ id: 'r-turn', name: 'in-turn', version: '1.0.0', state: 'running', attempts: 1, progress: { bytes: 13 * 1024 ** 3, resumedBytes: 12.5 * 1024 ** 3, restarted: null, waitsForTurnUntil: '2026-12-21T10:41:00Z', total: 30 * 1024 ** 3, bytesPerSecond: 0, elapsedSeconds: 2 } }),
          downloadRow({ id: 'r-new', name: 'just-begun', version: '1.0.0', state: 'running', attempts: 1 }),
        ];
      },
    });
    const heads = [...root.querySelectorAll('[data-testid="download-rows"] thead th')].map((th) => text(th));
    expect(heads).toContain('Status');
    expect(heads).not.toContain('Failure');
    expect(heads).not.toContain('State');
    const model = rowOf(root, 'muse-glimmer');
    const status = text(model.querySelector('.status-cell')!);
    expect(status).toContain('Running');
    expect(status).toContain('Download in progress…');
    expect(status).toContain('Attempt 2 of 5');
    expect(status).not.toContain(plainText(failureSentence(earlier)));
    const bar = model.querySelector('progress')!;
    expect(bar.getAttribute('aria-label')).toBe('Progress of library/muse-glimmer-1.5 30b-mlx-bf16');
    expect(bar.getAttribute('aria-valuetext')).toBe('40% of 30.0\u00a0GiB');
    const figures = [...model.querySelectorAll('.progress-cell .figure')];
    expect(figures.map((f) => text(f))).toEqual(['12.0 GiB of 30.0 GiB', '22.0 MiB/s', '9 min 7 s', 'about 13 min 58 s left']);
    const tip = (el: Element): string => text(document.getElementById(el.getAttribute('aria-describedby')!)!);
    expect(figures.map(tip)).toEqual([
      'Downloaded so far: 12.0 GiB of 30.0 GiB',
      'Current speed: 22.0 MiB/s',
      'Running for 9 min 7 s',
      'About 13 min 58 s left at the current speed',
    ]);
    // Without a total the bar is indeterminate and the bytes stand alone; before the first figures the bar says that they follow.
    const unknown = rowOf(root, 'open-size').querySelector('progress')!;
    expect(unknown.hasAttribute('value')).toBe(false);
    expect([...rowOf(root, 'open-size').querySelectorAll('.progress-cell .figure')].map((f) => text(f))).toEqual(['4.0 MiB', '–', '2 s']);
    // One that was cut says where it goes on, or why it starts again; its bar holds the bytes that were there (storage.md R-STOR-118).
    expect(text(rowOf(root, 'was-cut').querySelector('.status-cell')!)).toContain('Continues at 12.5 GiB');
    expect(rowOf(root, 'was-cut').querySelector('progress')!.getAttribute('aria-valuetext')).toBe('43% of 30.0\u00a0GiB');
    expect(text(rowOf(root, 'open-size').querySelector('.status-cell')!)).toContain('Started again from the first byte: the file changed at the upstream');
    // One that waits for its turn under the remote's pace says so and keeps its bar (R-REPO-3270).
    expect(text(rowOf(root, 'in-turn').querySelector('.status-cell')!)).toContain(
      "Waits for its turn: the repository's settings limit how many requests a minute it sends its upstream.",
    );
    expect(rowOf(root, 'in-turn').querySelector('progress')!.getAttribute('aria-valuetext')).toBe('43% of 30.0\u00a0GiB');
    const begun = rowOf(root, 'just-begun').querySelector('progress')!;
    expect(begun.hasAttribute('value')).toBe(false);
    expect(begun.getAttribute('aria-valuetext')).toBe('Started; the first figures follow in a moment.');
    await expectAccessible(root);
  });

  it("R-UI-299 R-CUR-034 Quader's own bound is Quader's refusal, and a failure no attempt can change says that it is not retried and why", async () => {
    const { root } = await open({
      rows: (fake) => {
        fake.rows = [
          downloadRow({ id: 'r-bound', name: 'library/muse-glimmer-1.5', version: '30b-mlx-bf16', state: 'failed', attempts: 1, failure: boundFailure() }),
          downloadRow({
            id: 'r-spent',
            name: 'left-pad',
            version: '1.3.0',
            state: 'failed',
            attempts: 5,
            failure: downloadFailure({ retry: { decision: 'none', reason: 'attempts_spent', at: null } }),
          }),
        ];
      },
    });
    const bound = rowOf(root, 'library/muse-glimmer-1.5');
    expect(text(bound.querySelector('.failure-line')!)).toBe(
      "Quader refused what the upstream sent: 10,001 layers of a model's manifest, more than Quader's limit of 10,000. No setting raises this limit.",
    );
    expect(text(bound)).not.toContain('upstream answered');
    expect(text(bound)).toContain('Not retried: every attempt would end the same');
    expect(text(bound)).not.toContain('Attempt 1 of 5');
    const spent = rowOf(root, 'left-pad');
    expect(text(spent)).toContain('Not retried: the attempts are spent');
    expect(text(spent)).not.toContain('Attempt 5 of 5');
  });

  it('R-UI-299 R-CUR-035 an opened failed row reads the row whole: its stages, its attempts newest first with the next one, and its facts', async () => {
    const { root, fixture, fake } = await open({ manage: true, rows: wholeQueue });
    // The list leaves out the stages and the earlier attempts; the opened row asks for them.
    expect(fake.calls.some((c) => c.startsWith('row '))).toBe(false);
    open503(root);
    await settle(fixture);
    expect(fake.calls).toContain('row web/npmjs r-503');
    const detail = root.querySelector<HTMLElement>('#dl-r-503')!;
    expect(text(detail)).toContain('Failure of attempt 2');
    const stages = [...detail.querySelectorAll<HTMLElement>('quader-stages li.stage')];
    expect(stages.map((s) => s.querySelector('.title')!.textContent)).toEqual(['Name and manifest', 'Admission', 'Transfer', 'Verification', 'Storing']);
    expect(stages.map((s) => s.getAttribute('data-stage'))).toEqual(['plan', 'gate', 'transfer', 'verify', 'store']);
    expect(stages.map((s) => s.querySelector('.visually-hidden')!.textContent)).toEqual([': Passed', ': Passed', ': Failed', ': Not reached', ': Not reached']);
    expect(text(stages[0]!)).toContain('Files named1');
    // The failed stage says why in the screen's words and folds its exchange with the upstream's answer and the server's sentence.
    expect(text(stages[2]!.querySelector('[data-testid="download-stages-reason"]')!)).toBe(
      'registry.npmjs.org answered 503 Service Unavailable, an error of its own. A later attempt may succeed.',
    );
    const exchange = stages[2]!.querySelector<HTMLElement>('quader-technical-details [data-testid="download-stages-exchange"]')!;
    expect(text(exchange)).toContain('GET https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz');
    expect(text(exchange)).toContain('Shown without its query, which can carry a credential.');
    expect(text(exchange)).toContain('503 Service Unavailable');
    expect(text(exchange)).toContain('text/html');
    expect(text(exchange)).toContain('46 B of 300 B');
    expect(text(exchange)).toContain('1.2 s');
    expect(exchange.querySelector('pre.raw')?.textContent).toBe('<html><body>Service Unavailable</body></html>');
    expect(stages[2]!.querySelector('[data-testid="technical-details"]')?.textContent).toContain('answered 503 Service Unavailable');
    // The attempts, newest first, and when the next one starts.
    const attempts = [...detail.querySelectorAll<HTMLElement>('[data-testid="download-attempts"] li')].map((li) => text(li));
    expect(attempts[0]).toContain('Attempt 2');
    expect(attempts[0]).toContain('Upstream error');
    expect(attempts[1]).toContain('Attempt 1');
    expect(attempts[1]).toContain('Network');
    expect(text(detail.querySelector('[data-testid="download-follow"]')!)).toContain('Next attempt');
    // The facts: the code, the class, the step and whose it is, each in words with its value; the job and the trace ID.
    const values = [...detail.querySelectorAll('.failure-facts dd > code.secondary')].map((c) => c.textContent);
    expect(values).toEqual(['upstream_error', 'status', 'upstream']);
    expect(text(detail)).toContain('01900000-0000-7000-8000-0000000000f1');
    const trace = detail.querySelector<HTMLElement>('[data-testid="download-trace"]')!;
    expect(text(trace)).toContain(TRACE);
    expect(text(trace)).toContain('An administrator finds every log line of this attempt by this ID.');
    await expectAccessible(root);
  });

  it('R-UI-299 R-CUR-036 a reader the API withholds the upstream\'s answer from reads one line in its place; nothing withheld, no line', async () => {
    const withheld = wholeFailure({ excerpt: null, upstreamWithheld: true });
    const { root, fixture } = await open({
      rows: (fake) => {
        fake.rows = [
          downloadRow({ id: 'r-503', name: 'left-pad', version: '1.3.0', state: 'failed', attempts: 2, failure: withheld }),
          downloadRow({
            id: 'r-net',
            name: 'internal-tool',
            version: '2.0.0',
            state: 'failed',
            attempts: 1,
            failure: wholeFailure({ class: 'network', side: 'connection', step: 'connect', code: 'upstream_unreachable', status: null, excerpt: null, exchanges: [] }),
          }),
        ];
      },
    });
    for (const name of ['left-pad', 'internal-tool']) rowOf(root, name).querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const exchange = root.querySelector<HTMLElement>('#dl-r-503 [data-testid="download-stages-exchange"]')!;
    expect(exchange.querySelector('pre')).toBeNull();
    expect(text(exchange)).toContain("The start of the upstream's answerThe upstream's answer is shown to the repository's Maintainers and Owners.");
    expect(text(root.querySelector('#dl-r-net')!)).not.toContain('shown to the repository');
    await expectAccessible(root);
  });

  it('R-UI-299 R-UI-217 the stages load under the spinner the owner picked, a failed read says why and reads again, and an opened row is read again with the list', async () => {
    const { root, fixture, fake } = await open({ manage: true, rows: wholeQueue });
    const release = holdCalls(fake, 'row');
    open503(root);
    await settle(fixture);
    const detail = root.querySelector<HTMLElement>('#dl-r-503')!;
    expect(text(detail.querySelector('quader-loading')!)).toBe('Loading the stages of the download.');
    // The attempt's facts the list answered stand already.
    expect(text(detail)).toContain('upstream_error');
    release();
    await settle(fixture);
    expect(detail.querySelector('quader-loading')).toBeNull();
    expect(detail.querySelectorAll('quader-stages li.stage')).toHaveLength(5);
    const other = await open({ manage: true, rows: wholeQueue });
    const row = other.fake.row.bind(other.fake);
    other.fake.row = async () => {
      throw new ApiError(503, { code: 'unavailable', detail: 'The database is not reachable.' }, 'rid-503');
    };
    open503(other.root);
    await settle(other.fixture);
    const notice = other.root.querySelector<HTMLElement>('#dl-r-503 quader-error-notice')!;
    expect(notice).not.toBeNull();
    other.fake.row = row;
    [...notice.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Retry')!.click();
    await settle(other.fixture);
    expect(other.root.querySelectorAll('#dl-r-503 quader-stages li.stage')).toHaveLength(5);
  });

  it('R-UI-299 R-UI-213 an opened row reads its details again while it is seen, without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open({ manage: true, rows: wholeQueue });
      open503(root);
      await settle(fixture);
      const reads = fake.calls.filter((c) => c === 'row web/npmjs r-503').length;
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS);
      await settle(fixture);
      expect(fake.calls.filter((c) => c === 'row web/npmjs r-503').length).toBe(reads + 1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("R-UI-299 the trace ID's copy and Copy report give an administrator's ticket what this reader may see", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>(async () => undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const { root, fixture } = await open({ manage: true, rows: wholeQueue });
    open503(root);
    await settle(fixture);
    const detail = root.querySelector<HTMLElement>('#dl-r-503')!;
    detail.querySelector<HTMLButtonElement>('[data-testid="download-trace"] button')!.click();
    await settle(fixture);
    expect(writeText).toHaveBeenLastCalledWith(TRACE);
    expect(detail.querySelector('[data-testid="download-trace"] button')?.getAttribute('aria-label')).toBe('Copy trace ID');
    detail.querySelector<HTMLButtonElement>('[data-testid="download-copy-report"]')!.click();
    await settle(fixture);
    const report = writeText.mock.calls.at(-1)![0];
    const lines = report.split('\n');
    expect(lines[0]).toBe('left-pad 1.3.0');
    expect(lines[1]).toBe('You · Waiting');
    expect(lines[2]).toBe('registry.npmjs.org answered 503 Service Unavailable, an error of its own. A later attempt may succeed.');
    expect(report).toContain('3. Transfer: Failed');
    expect(report).toContain('   Request: GET https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz');
    expect(report).toContain('     <html><body>Service Unavailable</body></html>');
    expect(report).toContain('4. Verification: Not reached');
    expect(report).toMatch(/- Attempt 2, .* · Upstream error · 503 Service Unavailable/);
    expect(report).toMatch(/- Attempt 1, .* · Network/);
    expect(report).toContain('Next attempt: ');
    expect(report).toContain('Class: Upstream error (upstream_error)');
    expect(report).toContain(`Trace ID: ${TRACE}`);
    expect(report).toContain("Server's message: The upstream registry.npmjs.org answered 503 Service Unavailable");
  });

  it('R-CUR-018 the select Failure is as wide as its longest class, not as the row\'s room', async () => {
    const { root } = await open({ manage: true, url: '/projects/web/repositories/npmjs/downloads' });
    const select = root.querySelector<HTMLSelectElement>('#dl-failure')!;
    expect(select.options).toHaveLength(DOWNLOAD_FAILURE_CLASSES.length + 1);
    // Its box grows to the select's own width, its longest option and the arrow, and no further (CLAUDE.md, a field's width).
    expect(getComputedStyle(root.querySelector('.failure-filter')!).maxInlineSize).toBe('max-content');
  });

  it('R-CUR-005 R-CUR-012 a holder of manage retries a failed row, cancels a waiting one and retries every failed row of the class the address names', async () => {
    const { root, fixture, fake } = await open({ manage: true, url: '/projects/web/repositories/npmjs/downloads?failure=tls' });
    expect(fake.listCalls.at(-1)?.filters).toMatchObject({ class: 'tls' });
    const notifier = TestBed.inject(Notifier);
    const status = vi.spyOn(notifier, 'status');
    // The class filter leaves the TLS row; the cases below need every row.
    fake.listCalls.length = 0;
    await TestBed.inject(Router).navigateByUrl('/projects/web/repositories/npmjs/downloads');
    await settle(fixture);
    const failed = rowOf(root, 'left-pad');
    expect(failed.querySelector('td.actions button')?.textContent).toContain('Retry');
    failed.querySelector<HTMLButtonElement>('td.actions button')!.click();
    await settle(fixture);
    expect(fake.calls).toContain('retry web/npmjs r-fail');
    expect(status).toHaveBeenCalledWith('left-pad 1.3.0 waits for its download again.');
    rowOf(root, 'lodash').querySelector<HTMLButtonElement>('td.actions button')!.click();
    await settle(fixture);
    expect(fake.calls).toContain('cancel web/npmjs r-wait');
    await TestBed.inject(Router).navigateByUrl('/projects/web/repositories/npmjs/downloads?failure=tls');
    await settle(fixture);
    const all = [...root.querySelectorAll<HTMLButtonElement>('.head-end button')].find((b) => b.textContent?.includes('Retry all failed'))!;
    all.click();
    await settle(fixture);
    expect(fake.calls).toContain('retry-failed web/npmjs tls -');
    expect(status).toHaveBeenCalledWith('Failed downloads that wait again:\u00a01.');
  });

  it('R-CUR-005 R-CUR-012 a row offers Retry or Cancel only where the server says the caller may act on it, and a reader never retries every failed row', async () => {
    const { root } = await open({ manage: false });
    expect(text(root.querySelector('.head-end')!)).not.toContain('Retry all failed');
    expect(rowOf(root, 'lodash').querySelector('td.actions button')?.textContent).toContain('Cancel');
    expect(rowOf(root, 'left-pad').querySelector('td.actions button')?.textContent).toContain('Retry');
    for (const name of ['internal-tool', '@acme/a', 'react']) expect(rowOf(root, name).querySelector('td.actions button')).toBeNull();
  });

  it('R-UI-283 R-CUR-012 a row whose version is a model\'s commit reads by what names the commit; its hash stands behind the checksums button alone', async () => {
    const [named, moved, bare] = ['1f0c'.repeat(10), '2e1d'.repeat(10), '3d2e'.repeat(10)] as const;
    const failed = { origin: 'person', mayAct: true, state: 'failed', attempts: 1, failure: downloadFailure() } as const;
    const { root, fixture } = await open({
      format: 'huggingface',
      rows: (f) => {
        f.rows = [
          downloadRow({ ...failed, id: 'r-1', name: 'acme/named', version: named, refs: [{ name: 'main', kind: 'branch' }, { name: 'v1.0', kind: 'tag' }] }),
          downloadRow({ ...failed, id: 'r-2', name: 'acme/moved', version: moved, refs: [{ name: 'main', kind: 'former' }] }),
          downloadRow({ ...failed, id: 'r-3', name: 'acme/bare', version: bare }),
        ];
      },
    });
    const subject = (name: string): string => text(rowOf(root, name).querySelector('.subject-version')!);
    expect(['acme/named', 'acme/moved', 'acme/bare'].map(subject)).toEqual(['main, v1.0', 'formerly main', 'Commit']);
    // No text, no control's name and no title of the tab holds a hash.
    const told = [root.textContent ?? '', ...[...root.querySelectorAll('[aria-label], [title]')].flatMap((e) => [e.getAttribute('aria-label') ?? '', e.getAttribute('title') ?? ''])];
    expect(told.filter((t) => [named, moved, bare].some((h) => t.includes(h.slice(0, 7))))).toEqual([]);
    rowOf(root, 'acme/named').querySelector<HTMLButtonElement>('quader-hash-details button')!.click();
    await settle(fixture);
    expect(text(document.querySelector('.hash-facts')!)).toContain(named);
  });

  it('R-CUR-005 R-CUR-012 a failed row of a client offers no Retry to a reader whom the server does not let download its version', async () => {
    const { root } = await open({
      manage: false,
      rows: (f) => {
        f.rows = [downloadRow({ id: 'r-fail', name: 'left-pad', origin: 'client', state: 'failed', failure: downloadFailure() })];
      },
    });
    expect(rowOf(root, 'left-pad')).toBeTruthy();
    expect(root.querySelector('[data-testid="download-rows"] td.actions button')).toBeNull();
  });

  it('R-CUR-012 the bulk of the address stands above its rows with its counters, its bounds and Cancel bulk for a holder of manage', async () => {
    const { root, fixture, fake } = await open({ manage: true, url: '/projects/web/repositories/npmjs/downloads?bulk=b-1' });
    expect(fake.listCalls.at(-1)?.filters).toMatchObject({ bulk: 'b-1' });
    const bulk = root.querySelector<HTMLElement>('[data-testid="download-bulk"]')!;
    expect(text(bulk)).toContain('Every version of @acme/a');
    expect(text(bulk)).toContain('3 of 3 versions found are queued');
    expect(text(bulk)).toContain('At most 100 versions and 100.0 GiB, without pre-releases');
    [...bulk.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Cancel bulk'))!.click();
    await settle(fixture);
    expect(fake.calls).toContain('cancel-bulk web/npmjs b-1');
    await expectAccessible(root);
  });

  it('R-CUR-018 the counts of a row and of a bulk are grouped as the language of the build does, in English and in German', async () => {
    const big = (fake: FakeRemoteDownloadsApi) => {
      fake.rows = [
        downloadRow({ id: 'r-big', name: 'fonts', version: '1.0.0', origin: 'bulk', bulk: 'b-big', state: 'done', outcome: 'completed', attempts: 1, files: 12_500, stored: 1_240, present: 0, refused: 1_001, bytes: 0 }),
      ];
      fake.bulks = [downloadBulk({ id: 'b-big', subject: 'fonts', versionsFound: 3_000, versionsQueued: 1_240, rows: { running: 1_240 } })];
    };
    const lines = async () => {
      const { root } = await open({ rows: big, url: '/projects/web/repositories/npmjs/downloads?bulk=b-big' });
      return { row: text(rowOf(root, 'fonts')), bulk: text(root.querySelector<HTMLElement>('[data-testid="download-bulk"]')!) };
    };
    const english = await lines();
    expect(english.row).toContain('Files: 1,240 of 12,500');
    expect(english.row).toContain('1,001 refused by a gate');
    expect(english.bulk).toContain('1,240 of 3,000 versions found are queued');
    expect(english.bulk).toContain('Running 1,240');

    TestBed.resetTestingModule();
    const built = $localize.locale;
    $localize.locale = 'de';
    try {
      const german = await lines();
      expect(german.row).toContain('Files: 1.240 of 12.500');
      expect(german.row).toContain('1.001 refused by a gate');
      expect(german.bulk).toContain('1.240 of 3.000 versions found are queued');
      expect(german.bulk).toContain('Running 1.240');
    } finally {
      $localize.locale = built;
    }
  });

  it('R-CUR-018 R-CUR-012 a bulk that failed before its first row stands over the rows with its cause in words, and a holder of manage starts it again', async () => {
    const { root, fixture, fake } = await open({
      manage: true,
      upstreamName: 'Docker Hub',
      rows: (f) => {
        f.rows = [];
        f.bulks = [downloadBulk({ id: 'b-old', subject: '@acme/a', state: 'done', rows: { done: 3 } }), refusedBulk()];
      },
    });
    const bulks = root.querySelector<HTMLElement>('[data-testid="download-bulks"]')!;
    expect(text(bulks)).toContain('Bulk downloads');
    const [failed, done] = [...bulks.querySelectorAll<HTMLTableRowElement>('tbody tr')] as [HTMLTableRowElement, HTMLTableRowElement];
    expect(text(failed)).toContain('Every version of guidedtraffic/valkey-operator');
    expect(text(failed)).toContain('Started by you');
    expect(text(failed)).not.toContain('Started by You');
    expect(text(failed)).toContain('Failed');
    expect(text(failed)).not.toContain('0 of 0');
    expect(text(failed)).toContain("Docker Hub's version list could not be read");
    // The column Status is the row's form (Q-UI-2553): the state's badge, what could not be read, then one sentence (R-UI-299); the class
    // is a detail, and no column Failure or State is left.
    const heads = [...bulks.querySelectorAll('thead th')].map((h) => text(h));
    expect(heads).toEqual(expect.arrayContaining(['Status', 'Versions']));
    expect(heads).not.toContain('Failure');
    expect(heads).not.toContain('State');
    expect(text(failed.querySelector('.status-cell')!)).toContain("FailedDocker Hub's version list could not be readThe upstream points to hub.docker.com, which is neither the upstream nor");
    expect(text(done.querySelector('.status-cell')!)).toContain('Every download has ended.');
    expect(text(failed)).not.toContain('Unexpected answer of the upstream');
    expect(text(failed)).toContain('hub.docker.com');
    // The rows below say that there is none, and the bulk's title leads to the bulk.
    expect(text(root.querySelector('[data-testid="download-rows"]')!)).toContain('There is no download yet.');
    expect(failed.querySelector('a')?.getAttribute('href')).toContain('bulk=b-hub');
    // A done bulk offers nothing; the failed one starts again with its level, its subject and its bounds.
    expect(done.querySelector('button')).toBeNull();
    expect(text(done)).toContain('3 of 3 queued');
    const status = vi.spyOn(TestBed.inject(Notifier), 'status');
    failed.querySelector<HTMLButtonElement>('button')!.click();
    await settle(fixture);
    expect(fake.starts.at(-1)).toEqual({
      level: 'package',
      name: 'guidedtraffic/valkey-operator',
      maxVersions: 100,
      maxBytes: 107374182400,
      includePrereleases: true,
    });
    expect(status).toHaveBeenCalledWith(
      'The bulk download of guidedtraffic/valkey-operator starts again: Quader reads its versions from the upstream.',
    );
    await expectAccessible(root);
  });

  it('R-CUR-011 a renamed package: its bulk says so without a list that could not be read, and a row that was not tried opens on its facts alone', async () => {
    const renamed = wholeFailure({ class: 'upstream_unexpected', code: 'upstream_package_renamed', status: 200 });
    const { root, fixture } = await open({
      rows: (f) => {
        f.rows = [downloadRow({ id: 'r-skip', state: 'done', outcome: 'skipped', attempts: 0, failure: { ...renamed, attempt: 0, file: null } })];
        f.bulks = [downloadBulk({ id: 'b-ren', state: 'done', failure: renamed, versionsQueued: 2, rows: { failed: 1, done: 1 } })];
      },
    });
    const bulks = root.querySelector<HTMLElement>('[data-testid="download-bulks"]')!;
    expect(text(bulks)).toContain('The upstream has this package under another name now');
    expect(text(bulks)).not.toContain('version list could not be read');
    const rows = root.querySelector<HTMLElement>('[data-testid="download-rows"]')!;
    expect(text(rows)).toContain('Not tried: the upstream has the package under another name now.');
    rows.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    expect(rows.querySelector('.row-detail')).not.toBeNull();
    expect(text(rows)).not.toContain('Failure of attempt');
  });

  it('R-CUR-018 R-CUR-012 a reader sees a failed bulk with the upstream named plainly and cannot start it again; no bulk, no list', async () => {
    const { root } = await open({ rows: (f) => ((f.rows = []), (f.bulks = [refusedBulk()])) });
    const bulks = root.querySelector<HTMLElement>('[data-testid="download-bulks"]')!;
    expect(text(bulks)).toContain("The upstream's version list could not be read");
    expect(bulks.querySelector('button')).toBeNull();
    const none = await open({ rows: (f) => ((f.rows = []), (f.bulks = [])) });
    expect(none.root.querySelector('[data-testid="download-bulks"]')).toBeNull();
  });

  it('R-CUR-018 R-CUR-012 the bulk the address names says what failed and starts again; the list of bulks gives way to it', async () => {
    const { root, fixture, fake } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/downloads?bulk=b-hub',
      rows: (f) => ((f.rows = []), (f.bulks = [refusedBulk()])),
    });
    expect(root.querySelector('[data-testid="download-bulks"]')).toBeNull();
    const bulk = root.querySelector<HTMLElement>('[data-testid="download-bulk"]')!;
    expect(text(bulk)).toContain("The upstream's version list could not be read");
    expect(text(bulk)).toContain("The upstream points to hub.docker.com, which is neither the upstream nor one of the repository's further hosts");
    // Nothing found yet is the list's dash, never "0 of 0".
    expect(text(bulk)).not.toContain('0 of 0');
    expect(text(bulk)).toContain('Versions found');
    expect(bulk.querySelector('.bulk-facts quader-no-value')).not.toBeNull();
    // The server's English sentence folds under the screen's sentence, marked as English; the code stands once, in the facts.
    const technical = bulk.querySelector<HTMLElement>('quader-technical-details')!;
    expect(technical.querySelector('button[aria-expanded="false"]')?.textContent).toContain('Technical details');
    const engine = technical.querySelector<HTMLElement>('[data-testid="technical-details"]')!;
    expect(engine.lang).toBe('en');
    expect(engine.textContent).toContain('The upstream document points to the host hub.docker.com');
    expect(text(technical.querySelector('.failure-facts')!)).toContain('foreign_host_denied');
    // The bulk's failure in the row's form under it (R-UI-299): the stages of its one request, drawn as a mirror's package's are
    // (requestStageRows, Q-UI-2505), the failed one saying the tab's sentence; its attempts, its facts and Copy report.
    const stages = technical.querySelector<HTMLElement>('[data-testid="download-stages"]')!;
    expect(stages).not.toBeNull();
    const failed = requestStageRows(refusedBulk().failure!, 'en-US');
    for (const row of failed) expect(text(stages)).toContain(row.title);
    expect(text(stages.querySelector('[data-testid="download-stages-reason"]')!)).toBe(plainText(failureSentence(refusedBulk().failure!)));
    expect(text(technical.querySelector('[data-testid="download-attempts"]')!)).toContain('Unexpected answer of the upstream');
    expect(technical.querySelector('[data-testid="download-copy-report"]')).not.toBeNull();
    await expectAccessible(root);
    [...bulk.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Start again'))!.click();
    await settle(fixture);
    await settle(fixture);
    expect(fake.starts.at(-1)).toMatchObject({ level: 'package', name: 'guidedtraffic/valkey-operator' });
    // The new bulk is listed; the address no longer names the failed one.
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/npmjs/downloads');
  });

  it('R-CUR-018 R-CUR-012 the tab reads the bulks again while one expands, and shows its failure without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const expanding = downloadBulk({ id: 'b-hub', subject: 'guidedtraffic/valkey-operator', state: 'expanding', versionsFound: 0, versionsQueued: 0, rows: {} });
      const { root, fixture, fake } = await open({ rows: (f) => ((f.rows = []), (f.bulks = [expanding])) });
      expect(text(root.querySelector('[data-testid="download-bulks"]')!)).toContain('Finding versions');
      fake.bulks = [refusedBulk()];
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS);
      await settle(fixture);
      expect(text(root.querySelector('[data-testid="download-bulks"]')!)).toContain("The upstream's version list could not be read");
      // A failed bulk is no reason to read again.
      const reads = fake.calls.filter((c) => c.startsWith('bulks ')).length;
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS * 3);
      await settle(fixture);
      expect(fake.calls.filter((c) => c.startsWith('bulks ')).length).toBe(reads);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-CUR-018 R-UI-211 the name of the address shows the rows of that package, and Show every download clears it', async () => {
    const { root, fixture, fake } = await open({ url: '/projects/web/repositories/npmjs/downloads?name=left-pad' });
    expect(fake.listCalls.at(-1)?.filters).toMatchObject({ name: 'left-pad' });
    const line = root.querySelector<HTMLElement>('[data-testid="download-name-filter"]')!;
    expect(text(line)).toContain('Only the downloads of left-pad.');
    line.querySelector<HTMLButtonElement>('button')!.click();
    await settle(fixture);
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/npmjs/downloads');
    expect(fake.listCalls.at(-1)?.filters.name).toBeUndefined();
    expect(root.querySelector('[data-testid="download-name-filter"]')).toBeNull();
  });

  it('R-UI-299 a link that names a row (?row=, the tab Upstream\'s Details, the top bar\'s Show in queue) opens it once, and it stays closed when closed', async () => {
    const { root, fixture, fake } = await open({ url: '/projects/web/repositories/npmjs/downloads?name=left-pad&row=r-fail' });
    const opener = rowOf(root, 'left-pad').querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    expect(opener.getAttribute('aria-expanded')).toBe('true');
    expect(fake.calls).toContain('row web/npmjs r-fail');
    expect(root.querySelector('#dl-r-fail.collapse-region.open quader-download-failure')).not.toBeNull();
    opener.click();
    await settle(fixture);
    // A read again of the list does not open it again.
    fake.rows = [...fake.rows];
    await TestBed.inject(Router).navigateByUrl('/projects/web/repositories/npmjs/downloads?name=left-pad&row=r-fail&state=failed');
    await settle(fixture);
    expect(rowOf(root, 'left-pad').querySelector('button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('false');
  });

  it('R-CUR-018 the empty queue says so, and a filter that matches nothing says that nothing matches', async () => {
    const { root, fixture } = await open({ rows: (f) => (f.rows = []) });
    expect(text(root)).toContain('There is no download yet.');
    await TestBed.inject(Router).navigateByUrl('/projects/web/repositories/npmjs/downloads?state=failed');
    await settle(fixture);
    expect(text(root)).toContain('No download matches.');
  });

  it('R-CUR-018 the tab reads the queue every five seconds while a row waits or runs, and Pause automatic refresh stops it (WCAG 2.2.2)', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open();
      const calls = fake.listCalls.length;
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls + 1);
      const pause = root.querySelector<HTMLButtonElement>('.head-end button[aria-pressed]')!;
      expect(pause.textContent).toContain('Pause automatic refresh');
      pause.click();
      await settle(fixture);
      expect(pause.getAttribute('aria-pressed')).toBe('true');
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS * 6);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls + 1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-213 a queue where nothing waits or runs is read every 30 s, so that a bulk another person starts shows without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open({ rows: (f) => ((f.rows = [downloadRow({ state: 'done', outcome: 'completed' })]), (f.bulks = [])) });
      const calls = fake.listCalls.length;
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS * 3);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls);
      fake.bulks = [downloadBulk({ id: 'b-new', subject: 'guidedtraffic/s3-encryption-proxy' })];
      fake.rows = [...fake.rows, downloadRow({ id: 'r-new', name: 'guidedtraffic/s3-encryption-proxy', version: '3.8.50', origin: 'bulk', bulk: 'b-new' })];
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls + 1);
      expect(text(root.querySelector('[data-testid="download-bulks"]')!)).toContain('guidedtraffic/s3-encryption-proxy');
      expect(text(rowOf(root, 'guidedtraffic/s3-encryption-proxy'))).toContain('Waiting');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-217 an empty queue read again by itself keeps its empty sentence and shows no load', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open({ rows: (f) => ((f.rows = []), (f.bulks = [])) });
      const calls = fake.listCalls.length;
      const release = holdCalls(fake, 'list');
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(fixture);
      // The read again is open: the list says what it said, never the spinner (Q-UI-1238).
      expect(fake.listCalls.length).toBe(calls);
      expect(root.querySelector('[data-testid="download-rows"] quader-loading')).toBeNull();
      expect(root.querySelector('[data-testid="download-rows"] quader-empty-state')).toBeTruthy();
      release();
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-213 a hidden window is not read, and is read at once when it is seen again; a failed read keeps the rows', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open();
      const calls = fake.listCalls.length;
      setVisibility('hidden');
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS * 4);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls);
      fake.rows = fake.rows.map((r) => (r.id === 'r-run' ? { ...r, state: 'done' as const, outcome: 'completed' as const } : r));
      setVisibility('visible');
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls + 1);
      expect(text(rowOf(root, '@acme/a'))).toContain('Done');
      fake.listError = new ApiError(503, { code: 'unavailable', detail: 'down' }, 'rid-503');
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS);
      await settle(fixture);
      expect(rowOf(root, 'lodash')).toBeTruthy();
      expect(root.querySelector('[data-testid="download-rows"] quader-error-notice')).toBeNull();
    } finally {
      setVisibility('visible');
      vi.useRealTimers();
    }
  });

  /** The owner's queue of 2026-11-25: Docker Hub's limit holds 206 rows of a bulk, 105 are done, nothing runs. */
  function heldQueue(f: FakeRemoteDownloadsApi): void {
    f.rows = [
      downloadRow({ id: 'r-h1', name: 'guidedtraffic/s3-encryption-proxy', version: '3.8.50', origin: 'bulk', bulk: 'b-hub' }),
      downloadRow({ id: 'r-h2', name: 'guidedtraffic/s3-encryption-proxy', version: '3.8.49', origin: 'bulk', bulk: 'b-hub', state: 'done', outcome: 'completed' }),
    ];
    f.bulks = [downloadBulk({ id: 'b-hub', subject: 'guidedtraffic/s3-encryption-proxy', versionsFound: 315, versionsQueued: 315, rows: { waiting: 206, done: 105 } })];
    f.counts = { waiting: 206, running: 0, failed: 0, done: 105 };
    f.limit = downloadLimit({ until: new Date(Date.now() + 40 * 60_000).toISOString() });
  }

  it("R-CUR-011 R-CUR-018 an upstream's rate limit is said above the list, on its waiting rows and on the bulk, with its answer folded", async () => {
    const { root } = await open({ rows: heldQueue });
    const notice = root.querySelector<HTMLElement>('[data-testid="download-limit"]')!;
    expect(text(notice.querySelector('.limit-sentence span:last-child')!)).toMatch(
      /^Docker Hub limits how often Quader may ask it, since .+, and does not say until when\. Quader asks again at .+; the downloads that wait start once Docker Hub allows it\./,
    );
    const details = notice.querySelector('quader-technical-details')!;
    expect(text(details)).toContain('HTTP 429');
    expect(text(details)).toContain('RateLimit-Remaining: 0;w=3600');
    expect(text(details)).toContain('TOOMANYREQUESTS');
    expect(text(details)).toContain("(Quader's wait: the upstream named no time)");
    // The limit ends 40 minutes from now: a time of today, or a date and a time when that is past midnight (the case failed from 23:20 on).
    expect(text(rowOf(root, '3.8.50'))).toMatch(/Rate limit until (\d|[A-Z][a-z]{2} \d)/);
    expect(text(rowOf(root, '3.8.49'))).not.toContain('Rate limit');
    expect(text(root.querySelector('[data-testid="download-bulks"]')!)).toContain("Waits for Docker Hub's rate limit until");
    await expectAccessible(root);
  });

  it("R-CUR-012 a reader without manage reads the limit's times and one line where its answer stands", async () => {
    const { root } = await open({
      rows: (f) => {
        heldQueue(f);
        const l = downloadLimit({ until: new Date(Date.now() + 40 * 60_000).toISOString() });
        f.limit = { ...l, failure: { ...l.failure, excerpt: null, headers: null, upstreamWithheld: true } };
      },
    });
    const details = root.querySelector<HTMLElement>('[data-testid="download-limit"] quader-technical-details')!;
    expect(text(details)).toContain('HTTP 429');
    expect(text(details)).not.toContain('RateLimit-Remaining');
    expect(details.querySelector('pre.excerpt')).toBeNull();
    expect(text(details.querySelector('.upstream-withheld')!)).toBe("The upstream's answer is shown to the repository's Maintainers and Owners.");
  });

  it('R-UI-213 a queue a limit holds with nothing running is read every 30 s, and the sentence goes when the limit ends', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, fake } = await open({ rows: heldQueue });
      const calls = fake.listCalls.length;
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS * 3);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls);
      fake.limit = null;
      fake.counts = { waiting: 205, running: 1, failed: 0, done: 105 };
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(fixture);
      expect(fake.listCalls.length).toBe(calls + 1);
      expect(root.querySelector('[data-testid="download-limit"]')).toBeNull();
      expect(text(rowOf(root, '3.8.50'))).not.toContain('Rate limit');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-REPO-077 a limit an account would lift offers one where this reader adds it: the administrator of a well-known registry gets its page', async () => {
    const offer = async (repository: string, capabilities: readonly string[]) => {
      const { root } = await open({ rows: heldQueue, repository, capabilities });
      return root.querySelector<HTMLElement>('[data-testid="download-limit-account"]');
    };
    const admin = (await offer('upstream/docker-hub', ['repositories:read-config', 'repositories:write-config']))!;
    expect(text(admin)).toBe(
      'Docker Hub allows more requests with an account. This registry has none: add one on its page, or in the Helm configuration (secrets.upstreamAccounts). Add an account',
    );
    expect(admin.querySelector('a')!.getAttribute('href')).toBe('/admin/upstream/docker-hub');
    expect(text((await offer('upstream/docker-hub', []))!)).toBe('Docker Hub allows more requests with an account; an administrator of Quader can add one.');
    expect(text((await offer('web/hub', ['repositories:write-config']))!)).toBe(
      "Docker Hub allows more requests with an account. This repository has none: add one in the repository's settings under Upstream.",
    );
    const reader = (await offer('web/hub', []))!;
    expect(text(reader)).toBe('Docker Hub allows more requests with an account; an Owner of the project can add one.');
    expect(reader.querySelector('a')).toBeNull();
  });

  it('R-REPO-077 a limit no account lifts, or an upstream that has one, offers nothing', async () => {
    const { root } = await open({
      rows: (f) => (heldQueue(f), (f.limit = { ...f.limit!, accountRaisesLimit: false })),
      repository: 'upstream/docker-hub',
      capabilities: ['repositories:write-config'],
    });
    expect(root.querySelector('[data-testid="download-limit"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="download-limit-account"]')).toBeNull();
  });

  it('R-CUR-011 a limit the upstream named a time for says that time', async () => {
    const until = new Date(Date.now() + 2 * 3600_000).toISOString();
    const { root } = await open({ rows: (f) => ((f.rows = []), (f.limit = downloadLimit({ hinted: true, until, upstream: 'registry.npmjs.org' }))) });
    expect(text(root.querySelector('[data-testid="download-limit"] .limit-sentence span:last-child')!)).toMatch(
      /^registry\.npmjs\.org limits how often Quader may ask it, since .+\. The downloads that wait start at .+, the time registry\.npmjs\.org named\./,
    );
  });
});

/** The syncs of the cases (R-CUR-027): a run in progress, nothing new, a run that waits for its previous one, a limit, a paused one. */
function syncs(fake: FakeRemoteDownloadsApi): void {
  queue(fake);
  fake.syncs = [
    downloadSync({
      id: 's-run', subject: 'lodash', createdBy: { id: SELF, name: 'Alice' },
      lastBulk: downloadBulk({ id: 'b-s1', origin: 'sync', sync: 's-run', state: 'queued', versionsFound: 2, versionsQueued: 1, rows: { running: 1 } }),
    }),
    downloadSync({
      id: 's-none', subject: 'react', createdBy: { id: 'other', name: 'Bob' },
      bounds: { maxVersions: 5, maxBytes: 107374182400, includePrereleases: true, fromVersion: '19.0.0', toVersion: null, toInclusive: true },
      lastBulk: downloadBulk({ id: 'b-s2', origin: 'sync', sync: 's-none', state: 'done', versionsFound: 5, versionsQueued: 0, versionsRefused: 1, rows: {} }),
    }),
    downloadSync({ id: 's-over', subject: '@acme/build-helpers', lastOutcome: 'overlapped' }),
    downloadSync({ id: 's-lim', level: 'section', subject: '@acme', lastOutcome: 'limited' }),
    downloadSync({ id: 's-pause', subject: 'left-pad', state: 'paused', nextRunAt: null }),
  ];
}

function syncRow(root: HTMLElement, subject: string): HTMLTableRowElement {
  return [...root.querySelectorAll<HTMLTableRowElement>('[data-testid="download-syncs"] tbody tr')].find((tr) =>
    tr.querySelector('th')?.textContent?.includes(subject),
  )!;
}

describe('The downloads a remote repository keeps in sync', () => {
  it('R-CUR-027 R-CUR-018 the syncs stand above the bulks: what each keeps, its last run in words, its next run or Paused', async () => {
    const { root } = await open({ manage: true, rows: syncs, upstreamName: 'Docker Hub' });
    const section = root.querySelector<HTMLElement>('[data-testid="download-syncs"]')!;
    expect(section.compareDocumentPosition(root.querySelector('[data-testid="download-bulks"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(text(section)).toContain('Quader downloads what is new every hour, the interval of this repository. A sync stores only what the rules deliver and removes nothing.');
    expect(text(syncRow(root, 'lodash'))).toContain('Every version of lodash');
    expect(text(syncRow(root, 'lodash'))).toContain('The newest 2, without pre-releases');
    expect(text(syncRow(root, 'lodash'))).toContain('Set up by you');
    expect(text(syncRow(root, 'lodash'))).toContain('Downloading 1 new');
    expect(text(syncRow(root, 'react'))).toContain('From 19.0.0');
    expect(text(syncRow(root, 'react'))).toContain('Set up by Bob');
    expect(text(syncRow(root, 'react'))).toContain('Nothing new');
    expect(text(syncRow(root, 'react'))).toContain('1 not delivered');
    expect(syncRow(root, 'react').querySelector('a')?.getAttribute('href')).toContain('bulk=b-s2');
    expect(text(syncRow(root, '@acme/build-helpers'))).toContain('Its previous run has not ended yet.');
    expect(text(syncRow(root, 'The sub-section @acme'))).toContain('Docker Hub limits how often Quader may ask it.');
    expect(text(syncRow(root, 'left-pad'))).toContain('Paused');
    await expectAccessible(root);
  });

  it('R-CUR-027 R-UI-163 a holder of manage runs, pauses, resumes and removes a sync from its menu; a reader has no menu', async () => {
    const { root, fixture, fake } = await open({ manage: true, rows: syncs });
    const menu = (subject: string): HTMLButtonElement => syncRow(root, subject).querySelector<HTMLButtonElement>('td.actions button[aria-haspopup]')!;
    expect(menu('lodash').getAttribute('aria-label')).toBe('Actions for lodash');
    menu('lodash').click();
    await settle(fixture);
    expect([...document.querySelectorAll('.menu .menu-item')].map((e) => text(e))).toEqual(['Run now', 'Edit…', 'Pause', 'Remove…']);
    [...document.querySelectorAll<HTMLButtonElement>('.menu .menu-item')][0]!.click();
    await settle(fixture);
    expect(fake.calls).toContain('run-sync web/npmjs s-run');
    menu('left-pad').click();
    await settle(fixture);
    expect([...document.querySelectorAll('.menu .menu-item')].map((e) => text(e))).toEqual(['Run now', 'Edit…', 'Resume', 'Remove…']);
    [...document.querySelectorAll<HTMLButtonElement>('.menu .menu-item')][2]!.click();
    await settle(fixture);
    expect(fake.calls).toContain('resume-sync web/npmjs s-pause');
    menu('react').click();
    await settle(fixture);
    [...document.querySelectorAll<HTMLButtonElement>('.menu .menu-item')][3]!.click();
    await settle(fixture);
    const confirm = [...document.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Remove')!;
    expect(text(document.querySelector('.quader-dialog')!)).toContain('Stop keeping react in sync?');
    confirm.click();
    await settle(fixture);
    expect(fake.calls).toContain('remove-sync web/npmjs s-none');
    expect(syncRow(root, 'react')).toBeUndefined();

    const reader = await open({ rows: syncs });
    expect(reader.root.querySelector('[data-testid="download-syncs"] td.actions')).toBeNull();
  });

  /** Opens **Edit…** of a sync's row. */
  async function edit(r: { root: HTMLElement; fixture: Parameters<typeof settle>[0] }, subject: string): Promise<HTMLElement> {
    syncRow(r.root, subject).querySelector<HTMLButtonElement>('td.actions button[aria-haspopup]')!.click();
    await settle(r.fixture);
    [...document.querySelectorAll<HTMLButtonElement>('.menu .menu-item')].find((b) => text(b) === 'Edit…')!.click();
    await settle(r.fixture);
    return document.querySelector<HTMLElement>('.quader-dialog')!;
  }
  const field = (d: HTMLElement, id: string): HTMLInputElement => d.querySelector<HTMLInputElement>(id)!;
  const type = (d: HTMLElement, id: string, value: string): void => {
    field(d, id).value = value;
    field(d, id).dispatchEvent(new Event('change'));
  };
  const save = (d: HTMLElement): HTMLButtonElement => d.querySelector<HTMLButtonElement>('button[type="submit"]')!;

  it("R-CUR-027 Edit… opens the preview with the sync's bounds, saves them against its revision and shows them in the row at once", async () => {
    const r = await open({ manage: true, rows: syncs });
    const d = await edit(r, 'react');
    expect(text(d.querySelector('h2')!)).toBe('Edit the sync of react');
    // What it keeps in sync and how often is not asked again.
    expect(d.querySelector('input[name="download-mode"]')).toBeNull();
    expect([field(d, '#preview-from-version').value, field(d, '#preview-to-version').value]).toEqual(['19.0.0', '']);
    expect([field(d, '#preview-max-versions').value, field(d, '#preview-max-gib').value]).toEqual(['5', '100']);
    expect(d.querySelector<HTMLInputElement>('.bounds input[type="checkbox"]')!.checked).toBe(true);
    // The preview names the sync, so the server does not say that it stands in its own way (Q-CUR-303).
    expect(r.fake.previews.at(-1)).toEqual({ level: 'package', name: 'react', maxVersions: 5, maxBytes: 107374182400, includePrereleases: true, fromVersion: '19.0.0', sync: 's-none' });
    expect(text(d)).toContain('Next run');
    expect(text(save(d))).toBe('Save and run');
    expect(save(d).disabled).toBe(true);
    // More versions: nothing to say about what is stored. A narrower range says that it stays.
    type(d, '#preview-max-versions', '8');
    await settle(r.fixture);
    expect(d.querySelector('[data-testid="sync-edit-narrower"]')).toBeNull();
    type(d, '#preview-from-version', '19.1.0');
    type(d, '#preview-to-version', '20.0.0');
    const below = d.querySelector<HTMLSelectElement>('select.to-inclusive')!;
    below.value = 'below';
    below.dispatchEvent(new Event('change'));
    await settle(r.fixture);
    expect(text(d.querySelector('[data-testid="sync-edit-narrower"]')!)).toBe('Narrower bounds remove nothing: what is stored stays.');
    await expectAccessible(r.root);
    const status = vi.spyOn(TestBed.inject(Notifier), 'status');
    save(d).click();
    await settle(r.fixture);
    expect(r.fake.updates).toEqual([
      { id: 's-none', revision: 1, bounds: { maxVersions: 8, maxBytes: 107374182400, includePrereleases: true, fromVersion: '19.1.0', toVersion: '20.0.0', toInclusive: false } },
    ]);
    await waitUntil(r.fixture, () => !document.querySelector('.quader-dialog'), "the dialog to close");
    await waitUntil(r.fixture, () => status.mock.calls.length > 0, "the notice of the change");
    expect(status.mock.calls.at(-1)![0]).toBe('The bounds of react are changed, and a run with them has started.');
    expect(text(syncRow(r.root, 'react'))).toContain('From 19.1.0, below 20.0.0');
    expect(text(syncRow(r.root, 'react'))).toContain('The newest 8');
  });

  it('R-CUR-027 a bound that is no number, or more than the installation allows, is said at its field and is not previewed', async () => {
    const r = await open({
      manage: true,
      // Set up before the installation lowered its limit: the standing bound is over the ceiling.
      rows: (f) => (syncs(f), (f.syncs = [downloadSync({ id: 's-old', subject: 'vite', bounds: { ...f.syncs[0]!.bounds, maxVersions: 20_000 } })])),
    });
    const d = await edit(r, 'vite');
    expect(text(d.querySelector('#preview-max-versions-error')!)).toBe('Type a whole number from 1 to 10,000.');
    expect(field(d, '#preview-max-versions').getAttribute('aria-invalid')).toBe('true');
    expect(r.fake.previews).toEqual([]);
    type(d, '#preview-max-versions', '2.5');
    type(d, '#preview-max-gib', '0');
    await settle(r.fixture);
    expect(text(d.querySelector('#preview-max-gib-error')!)).toContain('Type a size of more than 0 and at most 100');
    expect(save(d).disabled).toBe(true);
    type(d, '#preview-max-versions', '30');
    type(d, '#preview-max-gib', '2');
    await settle(r.fixture);
    expect(d.querySelector('.field-error')).toBeNull();
    expect(r.fake.previews.at(-1)).toMatchObject({ maxVersions: 30, maxBytes: 2 * 1024 ** 3 });
    expect(save(d).disabled).toBe(false);
  });

  it('R-CUR-010 R-CUR-027 R-UI-217 while a changed bound is previewed its load stands in the place of the counts, nothing can be saved, and a late answer for older bounds is dropped', async () => {
    const r = await open({ manage: true, rows: syncs });
    const sync = r.fake.syncs.find((s) => s.id === 's-none')!;
    for (const edit of [undefined, { sync, limits: { maxVersions: 10_000, maxBytes: 100 * 1024 ** 3 } }]) {
      const answers = new Map<number, () => void>();
      vi.spyOn(r.fake, 'preview').mockImplementation((_, q) => {
        const of = { ...r.fake.previewAnswer, versions: q.maxVersions ?? 10_000, bounds: { ...r.fake.previewAnswer.bounds, maxVersions: 10_000 } };
        return new Promise((answer) => answers.set(q.maxVersions ?? 10_000, () => answer(of)));
      });
      TestBed.inject(QuaderDialog).open(DownloadPreviewDialog, { data: { repository: 'web/npmjs', request: { level: 'package', name: 'react' }, title: 'react', edit } });
      // A read held open keeps the application from being stable: each state is drawn, not settled.
      const drawn = (what: string, ready: () => boolean): Promise<void> => drawUntil(r.fixture, ready, what);
      await drawn('the first read', () => answers.size === 1);
      const d = document.querySelector<HTMLElement>('.quader-dialog')!;
      const counts = (): string | null => {
        const e = d.querySelector('[data-testid="download-preview"]');
        return e && getComputedStyle(e.parentElement!).visibility !== 'hidden' ? text(e) : null;
      };
      const load = (): string | null => (d.querySelector('quader-loading') ? text(d.querySelector('quader-loading')!) : null);
      answers.get(edit ? 5 : 10_000)!();
      await drawn('the first counts', () => counts() !== null);
      expect([load(), counts()]).toEqual([null, expect.stringContaining(edit ? '5' : '10,000')]);

      field(d, '#preview-max-versions').focus();
      type(d, '#preview-max-versions', '30');
      await drawn('the read of 30', () => answers.has(30));
      type(d, '#preview-max-versions', '40');
      await drawn('the read of 40', () => answers.has(40) && load() !== null);
      expect([load(), counts(), save(d).disabled]).toEqual(['Reading what the download would fetch.', null, true]);
      expect(document.activeElement).toBe(field(d, '#preview-max-versions'));
      answers.get(30)!();
      await new Promise((done) => setTimeout(done));
      r.fixture.detectChanges();
      expect([load(), counts(), save(d).disabled]).toEqual(['Reading what the download would fetch.', null, true]);
      answers.get(40)!();
      await settle(r.fixture);
      expect([load(), counts(), save(d).disabled]).toEqual([null, expect.stringContaining('40'), false]);
      [...d.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Cancel')!.click();
      await waitUntil(r.fixture, () => !document.querySelector('.quader-dialog'), 'the dialog to close');
    }
  });

  it('R-CUR-027 a paused sync and one with a run in progress say when the new bounds apply, and a sub-section has no range', async () => {
    const status: string[] = [];
    for (const [subject, hint, words] of [
      ['left-pad', 'This sync is paused. The new bounds apply once it is resumed.', 'The bounds of left-pad are changed. They apply once the sync is resumed.'],
      ['lodash', 'A run is in progress and ends with the bounds it started with. The next one starts after it, with the new bounds.', 'The bounds of lodash are changed. A run with them starts once the one in progress has ended.'],
    ] as const) {
      const r = await open({ manage: true, rows: syncs });
      vi.spyOn(TestBed.inject(Notifier), 'status').mockImplementation((s) => status.push(s));
      const d = await edit(r, subject);
      expect(text(d)).toContain(hint);
      expect(text(save(d))).toBe('Save changes');
      type(d, '#preview-max-versions', '9');
      await settle(r.fixture);
      save(d).click();
      await waitUntil(r.fixture, () => status.length > 0, "the notice of the change");
      expect(status.splice(0)).toEqual([words]);
    }
    const r = await open({ manage: true, rows: syncs });
    const d = await edit(r, 'The sub-section @acme');
    expect(text(d.querySelector('h2')!)).toBe('Edit the sync of the sub-section @acme');
    expect(field(d, '#preview-from-version')).toBeNull();
    expect(r.fake.previews.at(-1)).toMatchObject({ level: 'section', section: '@acme', sync: 's-lim' });
  });

  it('R-CUR-027 R-API-012 a sync somebody else changed or removed meanwhile is said in a sentence, and nothing is saved over it', async () => {
    const r = await open({ manage: true, rows: syncs });
    const d = await edit(r, 'react');
    r.fake.syncs = r.fake.syncs.map((s) => (s.id === 's-none' ? { ...s, revision: 2, bounds: { ...s.bounds, maxVersions: 3 } } : s));
    type(d, '#preview-max-versions', '9');
    await settle(r.fixture);
    save(d).click();
    await settle(r.fixture);
    expect(text(d.querySelector('[data-testid="sync-edit-overtaken"]')!)).toContain('Somebody else changed this sync meanwhile.');
    expect(save(d).disabled).toBe(true);
    // Closed, the list is read again: the dialog opens with the other person's bounds.
    [...d.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Cancel')!.click();
    await waitUntil(r.fixture, () => text(syncRow(r.root, 'react')).includes('The newest 3'), "the row to show the other person's bounds");
    r.fake.previewError = () => new ApiError(404, { code: 'not_found', detail: 'The sync does not exist in this repository.' }, 'rid-404');
    const gone = await edit(r, 'react');
    expect(text(gone.querySelector('[data-testid="sync-edit-overtaken"]')!)).toContain('This sync was removed meanwhile.');
    expect(save(gone).disabled).toBe(true);
  });

  it('R-CUR-027 R-UI-213 the syncs are read every five seconds while a run is in progress, every 30 s otherwise; a repository without one shows none', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { fixture, fake } = await open({ rows: syncs });
      const reads = () => fake.calls.filter((c) => c.startsWith('syncs ')).length;
      const before = reads();
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS);
      await settle(fixture);
      expect(reads()).toBe(before + 1);
      fake.syncs = fake.syncs.map((s) => ({ ...s, lastBulk: s.lastBulk && { ...s.lastBulk, state: 'done' as const } }));
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS);
      await settle(fixture);
      const settled = reads();
      vi.advanceTimersByTime(DOWNLOADS_REFRESH_MS * 3);
      await settle(fixture);
      expect(reads()).toBe(settled);
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(fixture);
      expect(reads()).toBe(settled + 1);
    } finally {
      vi.useRealTimers();
    }
    const none = await open();
    expect(none.root.querySelector('[data-testid="download-syncs"]')).toBeNull();
  });

  it("R-CUR-027 R-UI-216 a failed read of the syncs says every fact of the answer and reads again on Try again", async () => {
    const { root } = await open({
      rows: (f) => {
        syncs(f);
        f.listSyncs = async () => {
          throw new ApiError(503, { code: 'unavailable', detail: 'The download queue is not available on this replica.' }, 'rid-503');
        };
      },
    });
    const section = root.querySelector<HTMLElement>('[data-testid="download-syncs"]')!;
    expect(text(section)).toContain('rid-503');
    expect(text(section)).toContain('503');
  });
});

describe('The tab strip of a remote repository', () => {
  async function page(
    repo: object,
    options: { anonymous?: boolean; tab?: 'content' | 'downloads'; failed?: number; rows?: (fake: FakeRemoteDownloadsApi) => void } = {},
  ) {
    const r = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: (repo as { key: string }).key, ...(options.tab ? { tab: options.tab } : {}) },
      setup: (get) => {
        const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
        catalog.repositories = [...catalog.repositories, repo as never];
        catalog.formatsResult = [PACKAGE_FORMAT, GENERIC_FORMAT];
        const downloads = get(RemoteDownloadsApi) as FakeRemoteDownloadsApi;
        downloads.counts = { waiting: 0, running: 0, failed: options.failed ?? 0, done: 3 };
        options.rows?.(downloads);
        if (options.anonymous) (get(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, { code: 'unauthenticated', detail: 'no session' }, 'rid-401');
      },
    });
    await settle(r.fixture);
    return r;
  }

  it('R-CUR-018 a remote repository has the strip of its content, Upstream, Downloads and Details with addresses, the failed count on Downloads', async () => {
    const { root } = await page(REMOTE, { failed: 2 });
    const links = [...root.querySelectorAll<HTMLAnchorElement>('quader-repository-tabs a.tab-link')];
    expect(links.map((a) => text(a))).toEqual(['Packages', 'Upstream', 'Downloads · 2 failed', 'Cleanup', 'Details']);
    expect(links[0]!.getAttribute('aria-current')).toBe('page');
    expect(links[0]!.getAttribute('href')).toBe('/projects/web/repositories/npmjs');
    expect(links[1]!.getAttribute('href')).toBe('/projects/web/repositories/npmjs/upstream');
    expect(links[2]!.getAttribute('href')).toBe('/projects/web/repositories/npmjs/downloads');
    expect(links[3]!.getAttribute('href')).toBe('/projects/web/repositories/npmjs/cleanup');
    expect(links[4]!.getAttribute('href')).toBe('/projects/web/repositories/npmjs/details');
    await expectAccessible(root);
  });

  it('R-UI-213 the strip reads the queue itself on the content, every 30 s, so that a failed download shows without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, get } = await page(REMOTE);
      const label = (): string => text([...root.querySelectorAll<HTMLAnchorElement>('quader-repository-tabs a.tab-link')][2]!);
      expect(label()).toBe('Downloads');
      (get(RemoteDownloadsApi) as FakeRemoteDownloadsApi).counts = { waiting: 0, running: 0, failed: 1, done: 3 };
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(fixture);
      expect(label()).toBe('Downloads · 1 failed');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-CUR-018 the tab Downloads shows the queue under the strip, with Downloads current, and no content list', async () => {
    const { root } = await page(REMOTE, { tab: 'downloads' });
    const links = [...root.querySelectorAll<HTMLAnchorElement>('quader-repository-tabs a.tab-link')];
    expect(links[2]!.getAttribute('aria-current')).toBe('page');
    expect(root.querySelector('quader-remote-downloads')).not.toBeNull();
    expect(root.querySelector('quader-repository-items')).toBeNull();
  });

  it('R-GENERIC-031 the tab Downloads of a remote without package names holds the queue alone, its rows named by the file; no bulk or sync is read', async () => {
    const path = 'cli/cli/releases/download/v2.63.0/gh_2.63.0_linux_amd64.tar.gz';
    const { root, get } = await page(GENERIC_REMOTE, {
      tab: 'downloads',
      rows: (fake) => {
        fake.rows = [downloadRow({ id: 'r-file', name: path, version: '', origin: 'client', state: 'failed', attempts: 5, failure: downloadFailure() })];
      },
    });
    const tab = root.querySelector<HTMLElement>('quader-remote-downloads')!;
    expect(text(tab.querySelector('.downloads-note')!)).toBe(
      'The files this repository fetches in the background after a client asked for them, and the fetches of clients that failed, with their cause.',
    );
    expect(text(tab.querySelector('[data-testid="download-rows"] thead th')!)).toBe('File');
    expect(text(rowOf(tab, path))).toContain('Client');
    expect(tab.querySelector('[data-testid="download-syncs"], [data-testid="download-bulks"]')).toBeNull();
    const calls = (get(RemoteDownloadsApi) as FakeRemoteDownloadsApi).calls;
    expect(calls.filter((c) => c.startsWith('bulks ') || c.startsWith('syncs '))).toEqual([]);
    await expectAccessible(root);
  });

  it('R-CUR-018 a local repository has no tab Downloads, and the address of its tab Downloads leads to its content', async () => {
    const { root, get } = await page(LOCAL, { tab: 'downloads' });
    expect([...root.querySelectorAll('quader-repository-tabs a.tab-link')].map((a) => text(a))).not.toContain('Downloads');
    expect(root.querySelector('quader-remote-downloads')).toBeNull();
    expect(get(Router).url).toBe('/projects/web/repositories/npm-local');
  });

  it('R-CUR-018 a visitor without a session sees a remote repository without Upstream and Downloads: the queue answers signed-in readers only', async () => {
    const { root } = await page(REMOTE, { anonymous: true });
    expect([...root.querySelectorAll('quader-repository-tabs a.tab-link')].map((a) => text(a))).not.toContain('Downloads');
  });
});
