import { Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';
import {
  at,
  bulk,
  bulkUrl,
  bulksUrl,
  failure,
  listUrl,
  listed,
  noRange,
  readBy,
  row,
  rowUrl,
  rowsOfTab,
  whoReads,
  whole,
} from './downloads';
import { settleAct } from './settle';

/**
 * The tab Downloads of an Ollama remote with failed downloads, each saying why (R-UI-299): a model above Quader's layer bound, not
 * retried; a 503 of the upstream's blob store, waiting for attempt 3 of 5; a file whose digest does not match; an attempt that ran out
 * of Quader's time and goes on from what it stored; a TLS certificate the installation does not trust; a client's fetch of a tag the
 * upstream does not have; and a bulk whose versions could not be read. The rows are answered in the browser as the API answers them
 * to the session's reader (R-CUR-036): the list without stages, `GET downloads/{id}` whole, and what the upstream wrote only to who
 * manages the repository. Nothing is changed on the server.
 */

type Row = Schema<'RemoteDownload'>;
type Bulk = Schema<'RemoteDownloadBulk'>;
type Exchange = Schema<'RemoteDownloadExchange'>;

const id = (n: number): string => `0193a1b2-0000-7000-8000-000000000f${String(n).padStart(2, '0')}`;
/** The id of the walk's row `n`: the tab Upstream's **Details** of a failed version names it. */
export const failedRowId = id;
const BULK_UNREAD = '0193a1b2-0000-7000-8000-0000000000f0';
const registry = 'https://registry.ollama.ai/v2';
const priya = { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' };
const blob = (name: string, digest: string): string => `${name}/blobs/sha256:${digest}`;

function exchange(over: Partial<Exchange>): Exchange {
  return { role: 'file', method: 'GET', address: '', status: 200, contentType: null, received: 0, expected: null, ms: 0, answeredHost: null, ...over };
}

const busyPage =
  '<html><head><title>503 Service Temporarily Unavailable</title></head><body><center><h1>503 Service Temporarily Unavailable</h1>' +
  '</center><hr><center>blob-cache-eu-2</center></body></html>';

/** The rows of the walk, failed ones first as the owner met them, then one running and one done. */
function failedRows(): Row[] {
  const qwen = blob('library/qwen3', 'a3de86cd1c132c822487ededd47a324c50491393e6565cd14bafa40d0b8e686f');
  const llama = blob('library/llama3.2', 'dde5aa3fc5ffc17176b5e8bdc82f587b24b2678c6c66101bf7da77af9f7ccdff');
  const deepseek = blob('library/deepseek-r1', '9801e7fce27dbf3d0bfb468b7b21f1d132131a546dfc43e50518631b8b1800a9');
  return [
    // The owner's report of 2026-12-20: a manifest above Quader's layer bound, Quader's refusal, not retried.
    row({
      id: id(1),
      name: 'library/muse-glimmer-1.5',
      version: '30b-mlx-bf16',
      origin: 'person',
      startedBy: priya,
      state: 'failed',
      attempts: 1,
      finishedAt: at(-6),
      failure: failure({
        class: 'bound',
        step: 'parse',
        code: 'upstream_failed',
        retry: { decision: 'none', reason: 'repeats', at: null },
        bound: { key: 'model_layers', limit: 10_000, value: 10_001, raisedBy: 'nobody' },
        received: 316_007,
        address: `${registry}/library/muse-glimmer-1.5/manifests/30b-mlx-bf16`,
        status: 200,
        trace: '4bf92f3577b34da6a3ce929d0e0e4736',
        job: '0193a1b2-0000-7000-8000-00000000a001',
        exchanges: [
          exchange({
            role: 'plan',
            address: `${registry}/library/muse-glimmer-1.5/manifests/30b-mlx-bf16`,
            contentType: 'application/vnd.docker.distribution.manifest.v2+json',
            received: 316_007,
            ms: 412,
          }),
        ],
        earlier: [],
        detail: "Quader does not take this: 10,001 layers of a model's manifest, more than the 10,000 it reads. No setting raises this limit. Another attempt ends the same.",
        at: at(-6),
      }),
    }),
    // The upstream's blob store answered 503: retried, attempt 3 of 5 waits.
    row({
      id: id(2),
      name: 'library/qwen3',
      version: '8b',
      origin: 'person',
      startedBy: priya,
      state: 'waiting',
      attempts: 2,
      nextAttemptAt: at(3),
      files: 4,
      stored: 3,
      bytes: 12_738,
      createdAt: at(-20),
      failure: failure({
        class: 'upstream_error',
        step: 'status',
        code: 'upstream_error',
        retry: { decision: 'retry', reason: 'may_pass', at: at(3) },
        file: qwen,
        address: `${registry}/${qwen}`,
        status: 503,
        excerpt: busyPage,
        trace: '0af7651916cd43dd8448eb211c80319c',
        job: '0193a1b2-0000-7000-8000-00000000a002',
        exchanges: [
          exchange({ role: 'plan', address: `${registry}/library/qwen3/manifests/8b`, contentType: 'application/vnd.docker.distribution.manifest.v2+json', received: 856, ms: 188 }),
          exchange({ address: `${registry}/${qwen}`, status: 503, contentType: 'text/html', received: 171, ms: 30_001, answeredHost: 'blob-cache-eu-2.registry.example.net' }),
        ],
        earlier: [{ attempt: 1, at: at(-14), class: 'upstream_error', step: 'status', code: 'upstream_error', status: 503, side: 'upstream', continuedFrom: null, restarted: null }],
        detail: 'The upstream registry.ollama.ai answered with an error (status 503). A later attempt may succeed.',
        attempt: 2,
        at: at(-2),
      }),
    }),
    // A file whose digest does not match what the manifest announced: the upstream's, not retried.
    row({
      id: id(3),
      name: 'library/llama3.2',
      version: '3b',
      origin: 'bulk',
      bulk: bulk.id,
      state: 'failed',
      attempts: 1,
      files: 4,
      stored: 2,
      bytes: 13_015,
      finishedAt: at(-9),
      failure: failure({
        class: 'integrity',
        step: 'verify',
        code: 'upstream_integrity_mismatch',
        retry: { decision: 'none', reason: 'repeats', at: null },
        file: llama,
        received: 2_019_377_376,
        expected: 2_019_377_376,
        address: `${registry}/${llama}`,
        status: 200,
        trace: 'b7ad6b7169203331d4f0d1a6c2b0e8f3',
        job: '0193a1b2-0000-7000-8000-00000000a003',
        exchanges: [
          exchange({
            address: `${registry}/${llama}`,
            contentType: 'application/octet-stream',
            received: 2_019_377_376,
            expected: 2_019_377_376,
            ms: 48_210,
            answeredHost: 'blob-cache-eu-2.registry.example.net',
          }),
        ],
        earlier: [],
        detail: 'The file does not match the digest the upstream announced. Another attempt ends the same.',
        at: at(-9),
      }),
    }),
    // A model of 404 GB that ran out of Quader's time per attempt twice; each attempt stored something, so the next goes on.
    row({
      id: id(4),
      name: 'library/deepseek-r1',
      version: '671b',
      origin: 'person',
      startedBy: priya,
      state: 'waiting',
      attempts: 3,
      nextAttemptAt: at(25),
      files: 5,
      stored: 3,
      bytes: 251_658_240_000,
      createdAt: at(-60 * 18),
      failure: failure({
        class: 'bound',
        step: 'body',
        code: 'download_timeout',
        retry: { decision: 'retry', reason: 'progress', at: at(25) },
        trace: 'e3b0c44298fc1c149afbf4c8996fb924',
        job: '0193a1b2-0000-7000-8000-00000000a004',
        exchanges: [
          exchange({
            address: `${registry}/${deepseek}`,
            contentType: 'application/octet-stream',
            received: 81_604_378_624,
            expected: 404_430_188_544,
            ms: 21_600_000,
            answeredHost: 'blob-cache-eu-2.registry.example.net',
          }),
        ],
        earlier: [
          { attempt: 2, at: at(-60 * 6), class: 'bound', step: 'body', code: 'download_timeout', status: null, side: 'quader', continuedFrom: 79_808_167_936, restarted: null },
          { attempt: 1, at: at(-60 * 12), class: 'bound', step: 'body', code: 'download_timeout', status: null, side: 'quader', continuedFrom: null, restarted: null },
        ],
        continuedFrom: 161_212_268_544,
        detail: 'Quader ended the download after 6h0m0s; what it stored stays and the next attempt goes on from it.',
        attempt: 3,
        at: at(-1),
      }),
    }),
    // A TLS certificate the installation does not trust, as an inspecting proxy presents it: an administrator adds its CA.
    row({
      id: id(5),
      name: 'library/nomic-embed-text',
      version: 'v1.5',
      origin: 'probe',
      state: 'failed',
      attempts: 1,
      finishedAt: at(-11),
      failure: failure({
        class: 'tls',
        step: 'tls',
        code: 'tls_untrusted',
        retry: { decision: 'none', reason: 'repeats', at: null },
        address: `${registry}/library/nomic-embed-text/manifests/v1.5`,
        trace: '3c1f0e8a9b2d4c6e8f0a1b3c5d7e9f10',
        job: '0193a1b2-0000-7000-8000-00000000a005',
        exchanges: [],
        earlier: [],
        detail: 'The TLS certificate of registry.ollama.ai is not trusted by this installation; add its CA to outbound.tls.ca_file.',
        at: at(-11),
      }),
    }),
    // A client asked for a tag the upstream does not have, three times: no attempt numbers, no retry of Quader's own.
    row({
      id: id(6),
      name: 'library/phi4',
      version: '14b-q8',
      origin: 'client',
      occurrences: 3,
      state: 'failed',
      attempts: 1,
      maxAttempts: 1,
      finishedAt: at(-4),
      failure: failure({
        class: 'upstream_not_found',
        step: 'status',
        code: 'upstream_not_found',
        file: 'library/phi4/manifests/14b-q8',
        address: `${registry}/library/phi4/manifests/14b-q8`,
        status: 404,
        excerpt: '{"errors":[{"code":"MANIFEST_UNKNOWN","message":"manifest unknown","detail":{"Tag":"14b-q8"}}]}',
        trace: '7d2a1c4b5e6f40718293a4b5c6d7e8f9',
        exchanges: [exchange({ address: `${registry}/library/phi4/manifests/14b-q8`, status: 404, contentType: 'application/json', received: 94, ms: 96 })],
        earlier: [
          { attempt: 1, at: at(-35), class: 'upstream_not_found', step: 'status', code: 'upstream_not_found', status: 404, side: 'upstream', continuedFrom: null, restarted: null },
          { attempt: 1, at: at(-80), class: 'upstream_not_found', step: 'status', code: 'upstream_not_found', status: 404, side: 'upstream', continuedFrom: null, restarted: null },
        ],
        detail: 'The upstream registry.ollama.ai does not have what was asked (status 404). Another attempt ends the same.',
        at: at(-4),
      }),
    }),
    row({
      id: id(7), name: 'library/gemma3', version: '4b', origin: 'person', startedBy: priya, state: 'running', attempts: 1, startedAt: at(-1),
      progress: { bytes: 1_843_200_000, resumedBytes: 0, restarted: null, waitsForTurnUntil: null, total: 3_338_665_984, bytesPerSecond: 31_457_280, elapsedSeconds: 61 },
    }),
    row({ id: id(8), name: 'library/mistral', version: '7b', origin: 'person', startedBy: priya, state: 'done', outcome: 'completed', attempts: 1, files: 4, stored: 4, bytes: 4_113_301_504, finishedAt: at(-30) }),
  ];
}

/** A bulk of every version of a model whose versions could not be read: the upstream's 502 before its first row. */
const unreadBulk: Bulk = {
  ...bulk,
  id: BULK_UNREAD,
  subject: 'library/gpt-oss',
  bounds: noRange,
  state: 'failed',
  versionsFound: 0,
  versionsQueued: 0,
  rows: {},
  startedBy: priya,
  createdAt: at(-25),
  finishedAt: at(-25),
  failure: failure({
    class: 'upstream_error',
    step: 'status',
    code: 'upstream_error',
    address: 'https://ollama.com/library/gpt-oss/tags',
    status: 502,
    excerpt: '<html><head><title>502 Bad Gateway</title></head><body><center><h1>502 Bad Gateway</h1></center></body></html>',
    trace: '5f8e2d1c0b9a48776655443322110ffe',
    exchanges: [exchange({ role: 'plan', address: 'https://ollama.com/library/gpt-oss/tags', status: 502, contentType: 'text/html', received: 113, ms: 1_204 })],
    earlier: [],
    detail: 'The upstream ollama.com answered with an error (status 502). A later attempt may succeed.',
    attempt: 0,
    at: at(-25),
  }),
};

const bulkOfRows: Bulk = { ...bulk, subject: 'library/llama3.2', bounds: noRange, startedBy: priya, versionsFound: 6, versionsQueued: 6, rows: { done: 5 } };

const opener = (r: string) => `main quader-remote-downloads button[aria-controls="dl-${id(Number(r))}"]`;
const opened = 'main quader-remote-downloads .collapse-region.open';

/**
 * Answers the tab's reads in the browser with the walk's rows, its bulks and each row whole, as the API answers them to the session's
 * reader (R-CUR-036); a list asked for one package's `name` holds that package's rows. The tab Upstream's **Details** of a failed
 * version leads here (R-UI-299), so its walk answers the same rows. Returns the rows.
 */
export async function answerFailedRows(p: Page): Promise<Row[]> {
  // The remote's upstream is the format's preset Ollama: a reader without the configuration reads its name for the addresses.
  const who = await whoReads(p, 'Ollama');
  const rows = failedRows();
  const read = (r: Row): Row => readBy(r, who);
  await p.route(listUrl, (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const name = new URL(route.request().url()).searchParams.get('name');
    const items = rows.filter((r) => name === null || r.name === name).map(listed).map(read);
    const count = (s: Row['state']): number => items.filter((r) => r.state === s).length;
    return answer<'RemoteDownloadPage'>(route, {
      items,
      nextCursor: null,
      counts: { waiting: count('waiting'), running: count('running'), failed: count('failed'), done: count('done') },
      limit: null,
    });
  });
  await p.route(rowUrl, (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const r = rows.find((x) => x.id === new URL(route.request().url()).pathname.split('/').at(-1));
    return r ? answer<'RemoteDownload'>(route, read(whole(r))) : route.fallback();
  });
  await p.route(bulksUrl, (route) =>
    answer<'RemoteDownloadBulkPage'>(route, { items: [readBy(unreadBulk, who), readBy(bulkOfRows, who)], nextCursor: null }),
  );
  await p.route(bulkUrl, (route) => {
    const b = new URL(route.request().url()).pathname.split('/').at(-1) === BULK_UNREAD ? unreadBulk : bulkOfRows;
    return answer<'RemoteDownloadBulk'>(route, readBy(b, who));
  });
  return rows;
}

/**
 * The walk: the queue with each failure's sentence and what follows it; the model above the bound opened; the 503 opened with its
 * failed stage's exchange; the digest mismatch and the timeout opened together; the client's fetch; the bulk whose versions could
 * not be read, its failure opened. A reader who neither manages the repository nor started a row reads the withheld line in place of
 * what the upstream wrote.
 */
export async function* downloadsFailedWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator('main quader-remote-downloads [data-testid="download-rows"]')).toBeVisible();
  const rows = await answerFailedRows(p);
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(rows.length);
  yield 'queue';
  // Each row that opens or closes moves the rows under it: every press waits for the fold before it (Q-UI-2584).
  const toggle = async (row: string): Promise<void> => {
    await p.locator(opener(row)).click();
    await settleAct(p);
  };
  // The model above the layer bound (the owner's report): the plan's stage failed with the bound's facts, not retried.
  await toggle('1');
  await expect(p.locator(`${opened} [data-testid="download-stages"]`)).toBeVisible();
  yield 'bound';
  await toggle('1');
  // The 503, waiting for its third attempt: its attempts, the next one's time, and the failed stage's exchange unfolded.
  await toggle('2');
  const stages = p.locator(`${opened} [data-testid="download-stages"]`);
  await expect(stages).toBeVisible();
  await stages.locator('quader-technical-details button').first().click();
  await expect(stages.locator('quader-technical-details .collapse-region.open')).toBeVisible();
  yield 'retried';
  await toggle('2');
  // The digest that does not match, and the attempt that ran out of Quader's time with the two before it.
  await toggle('3');
  await toggle('4');
  await expect(p.locator(`${opened} [data-testid="download-stages"]`)).toHaveCount(2);
  yield 'verify-timeout';
  await toggle('3');
  await toggle('4');
  // A client's fetch: no plan of Quader's, its fetches by their times.
  await toggle('6');
  await expect(p.locator(`${opened} [data-testid="download-stages"]`)).toBeVisible();
  yield 'client';
  // The bulk whose versions could not be read, its failure opened.
  await p.goto(`${new URL(p.url()).pathname}?bulk=${BULK_UNREAD}`);
  await expect(p.locator('main [data-testid="download-bulk"] .bulk-failure')).toBeVisible();
  await p.locator('main [data-testid="download-bulk"] quader-technical-details button').first().click();
  await expect(p.locator('main [data-testid="download-bulk"] quader-technical-details .collapse-region.open')).toBeVisible();
  yield 'bulk';
  await p.unroute(listUrl);
  await p.unroute(rowUrl);
  await p.unroute(bulkUrl);
  await p.unroute(bulksUrl);
}
