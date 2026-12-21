import { Page, Route, expect } from '@playwright/test';
import { Schema, answer } from './answer';

/**
 * The section Workers of the System page (R-UI-038, architecture.md R-ARCH-016, Q-UI-2527): two workers, the first with downloads and a
 * mirror pass and the second at rest while twelve downloads wait; then the download number lowered to 1 while three still run, a worker
 * pool that takes the downloads alone, and work no worker does; then a number above the maximum, refused at its field. The render
 * profile runs one replica that does nothing, so the load is answered in the browser.
 */
type Load = Schema<'WorkerLoad'>;
type Slots = Load['workers'][number]['queues'];

const long = ['downloads', 'mirror', 'index', 'contents'] as const;
const slots = (busy: readonly number[], downloads: number): Slots =>
  long.map((queue, i) => ({ queue, maximum: [4, 2, 2, 4][i]!, slots: queue === 'downloads' ? downloads : [4, 2, 2, 4][i]!, busy: busy[i]! }));

const twoWorkers: Load = {
  queues: [
    { queue: 'downloads', maximum: 4, slots: 3, busy: 3, waiting: 1_212 },
    { queue: 'mirror', maximum: 2, slots: 2, busy: 1, waiting: 0 },
    { queue: 'index', maximum: 2, slots: 2, busy: 0, waiting: 0 },
    { queue: 'contents', maximum: 4, slots: 4, busy: 0, waiting: 0 },
  ],
  workers: [
    { name: 'quader-worker-7f9c6d5b8-x2v4q', node: 'wds18-k8s-w1', pool: null, state: 'ready', bytesPerSecond: 128_734_496, downloads: 4, queues: slots([3, 1, 0, 0], 3) },
    { name: 'quader-worker-7f9c6d5b8-h5j7k', node: 'wds18-k8s-storage-node-07', pool: null, state: 'ready', bytesPerSecond: 0, downloads: 0, queues: slots([0, 0, 0, 0], 3) },
  ],
};

const lowered: Load = {
  queues: twoWorkers.queues.map((q) =>
    q.queue === 'downloads' ? { ...q, slots: 1, busy: 5 } : q.queue === 'contents' ? { ...q, maximum: 0, slots: 0, busy: 0 } : q,
  ),
  workers: [
    { ...twoWorkers.workers[0]!, queues: slots([3, 1, 0, 0], 1).slice(0, 3) },
    { ...twoWorkers.workers[1]!, queues: slots([0, 0, 0, 0], 1).slice(1, 3) },
    { name: 'quader-worker-downloads-5c7d9f8b64-m2k9t', node: 'wds18-k8s-w2', pool: 'downloads', state: 'ready', bytesPerSecond: 3_412_000, downloads: 2, queues: slots([2, 0, 0, 0], 1).slice(0, 1) },
  ],
};

export async function* workerLoad(page: Page): AsyncGenerator<string> {
  let load = twoWorkers;
  await page.route('**/api/v1/system/workers', (route: Route) => answer<'WorkerLoad'>(route, load));
  await page.reload();
  const section = page.locator('main quader-worker-load');
  await expect(section.locator('tbody th .what').filter({ hasText: 'x2v4q' })).toBeVisible();
  yield '';
  const figure = section.locator('.figure').filter({ hasText: 'MiB/s' }).first();
  await figure.click();
  await expect(page.locator('quader-tooltip')).toBeVisible();
  yield 'speed-tooltip';
  await page.keyboard.press('Escape');
  const downloads = section.locator('input[name="slots-downloads"]');
  await downloads.fill('9');
  await section.locator('button[type="submit"]').click();
  await expect(section.locator('.field-error')).toBeVisible();
  yield 'above-the-maximum';
  load = lowered;
  await page.reload();
  await expect(section.locator('tbody th .what').filter({ hasText: 'm2k9t' })).toBeVisible();
  yield 'lowered';
  await page.unroute('**/api/v1/system/workers');
}
