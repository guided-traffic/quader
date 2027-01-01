import { Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';
import { at, bulksUrl, failure, listUrl, listed, readBy, row, rowUrl, rowsOfTab, whoReads, whole } from './downloads';

/**
 * The tab Downloads of an Ollama remote while models download (R-CUR-018, the owner's report of 2026-12-21): the column Status says each
 * row's present under its badge, and Progress shows a running row's bar with its figures, each with a tooltip that says what it is
 * (R-UI-300, Q-UI-2521 to Q-UI-2523). The owner's model runs its second attempt at 40 % of its 30.1 GiB, the failure of its first attempt
 * kept in its details; a model whose size is not known yet runs without a whole; one has just begun; one waits for its next attempt after a
 * 503; one that runs waits for its turn under the upstream's limit per minute, one waits for that turn in the queue (R-CUR-011); one waits
 * behind the others; one failed; one is done. The rows are answered in the browser; nothing is changed on the server.
 */

type Row = Schema<'RemoteDownload'>;

const id = (n: number): string => `0193a1b2-0000-7000-8000-000000000e${String(n).padStart(2, '0')}`;
const registry = 'https://registry.ollama.ai/v2';
const priya = { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' };
const GiB = 1024 ** 3;
const MiB = 1024 ** 2;

/** The 503 of the upstream's blob store, as an attempt that may pass on the next one. */
function busy(attempt: number, next: string | null): Schema<'RemoteDownloadFailure'> {
  return failure({
    class: 'upstream_error',
    step: 'status',
    code: 'upstream_error',
    retry: next ? { decision: 'retry', reason: 'may_pass', at: next } : null,
    address: `${registry}/library/muse-glimmer-1.5/blobs/sha256:5b0c2d8a4e1f`,
    status: 503,
    attempt,
    at: at(-12),
    detail: 'The upstream registry.ollama.ai answered with an error (status 503). A later attempt may succeed.',
  });
}

function runningRows(): Row[] {
  return [
    // The owner's model: its second attempt runs and goes on where a rollout cut it; the first one's 503 stays in its details.
    row({
      id: id(1),
      name: 'library/muse-glimmer-1.5',
      version: '30b-mlx-bf16',
      origin: 'person',
      startedBy: priya,
      state: 'running',
      attempts: 2,
      startedAt: at(-9),
      failure: busy(1, null),
      progress: { bytes: Math.round(12.5 * GiB), resumedBytes: Math.round(8.1 * GiB), restarted: null, waitsForTurnUntil: null, total: Math.round(30.1 * GiB), bytesPerSecond: Math.round(22.5 * MiB), elapsedSeconds: 547 },
    }),
    // A list's child names no size: its bar runs without a whole until every file has begun. It was cut, and its upstream sends no range.
    row({
      id: id(2),
      name: 'library/llava',
      version: '13b',
      origin: 'probe',
      state: 'running',
      attempts: 1,
      startedAt: at(-2),
      progress: { bytes: Math.round(2.3 * GiB), resumedBytes: 0, restarted: 'range_ignored', waitsForTurnUntil: null, total: null, bytesPerSecond: Math.round(15.3 * MiB), elapsedSeconds: 154 },
    }),
    // Just begun: its run has not published its first figures.
    row({ id: id(3), name: 'library/phi4', version: '14b', origin: 'bulk', state: 'running', attempts: 1, startedAt: at(0) }),
    row({
      id: id(4),
      name: 'library/qwen3',
      version: '8b',
      origin: 'person',
      startedBy: priya,
      state: 'waiting',
      attempts: 1,
      nextAttemptAt: at(3),
      failure: busy(1, at(3)),
    }),
    row({
      id: id(8),
      name: 'library/gemma3',
      version: '27b',
      origin: 'person',
      startedBy: priya,
      state: 'running',
      attempts: 1,
      startedAt: at(-3),
      progress: { bytes: Math.round(1.2 * GiB), resumedBytes: 0, restarted: null, waitsForTurnUntil: at(4), total: Math.round(17.4 * GiB), bytesPerSecond: null, elapsedSeconds: 181 },
    }),
    row({
      id: id(9),
      name: 'library/mixtral',
      version: '8x7b',
      origin: 'bulk',
      state: 'waiting',
      attempts: 0,
      nextAttemptAt: at(6),
      failure: failure({
        class: 'bound',
        step: 'request',
        code: 'upstream_paced',
        retry: { decision: 'held', reason: 'turn_waits', at: at(6) },
        detail: "Quader holds this download until the remote's requests a minute (limits.maxUpstreamRequestsPerMinute) leave a turn for it.",
      }),
    }),
    row({ id: id(5), name: 'library/llama3.2', version: '3b', origin: 'bulk', state: 'waiting' }),
    row({
      id: id(6),
      name: 'library/deepseek-r1',
      version: '671b',
      origin: 'person',
      startedBy: priya,
      state: 'failed',
      attempts: 5,
      finishedAt: at(-40),
      failure: { ...busy(5, null), retry: { decision: 'none', reason: 'attempts_spent', at: null } },
    }),
    row({ id: id(7), name: 'library/mistral', version: '7b', origin: 'person', startedBy: priya, state: 'done', outcome: 'completed', attempts: 1, files: 4, stored: 4, bytes: 4_113_301_504, finishedAt: at(-30) }),
  ];
}

const opener = (n: number) => `main quader-remote-downloads button[aria-controls="dl-${id(n)}"]`;

/**
 * The walk: the queue as it runs; the tooltip of the owner's bytes, opened by the keyboard's focus; the owner's row opened, with the
 * failure of its first attempt in its details.
 */
export async function* downloadsRunningWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator('main quader-remote-downloads [data-testid="download-rows"]')).toBeVisible();
  const who = await whoReads(p, 'Ollama');
  const rows = runningRows();
  const read = (r: Row): Row => readBy(r, who);
  await p.route(listUrl, (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const items = rows.map(listed).map(read);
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
  await p.route(bulksUrl, (route) => answer<'RemoteDownloadBulkPage'>(route, { items: [], nextCursor: null }));
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(rows.length);
  yield 'queue';
  await p.locator(`${rowsOfTab} .progress-cell .figure`).first().focus();
  await expect(p.locator('quader-tooltip')).toBeVisible();
  yield 'tooltip';
  await p.locator(`${rowsOfTab} .progress-cell .figure`).first().blur();
  await p.locator(opener(1)).click();
  await expect(p.locator('main quader-remote-downloads .collapse-region.open [data-testid="download-stages"]')).toBeVisible();
  yield 'earlier';
  await p.unroute(listUrl);
  await p.unroute(rowUrl);
  await p.unroute(bulksUrl);
}
