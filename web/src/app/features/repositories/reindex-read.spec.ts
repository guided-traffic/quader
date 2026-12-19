import { Component, signal } from '@angular/core';
import { vi } from 'vitest';
import { IndexStateApi } from '../../api/index-state-api';
import { Job } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { FakeIndexStateApi, jobOf } from '../../api/testing/fakes-index-state';
import { LIVE_FAST_MS, LIVE_SLOW_MS } from '../../core/live-refresh';
import { renderScreen, settle } from '../../testing/screen';
import { reindexRead } from './reindex-read';

const REF = { id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10', kind: 'conda-index', state: 'queued' as const, href: '/api/v1/system/jobs/x' };

/** A page that holds the read, as the repository page does: the repository it reads, whether a section that shows it is open. */
@Component({ selector: 'quader-reindex-read-host', template: '' })
class Host {
  readonly key = signal<string | undefined>('web/conda');
  readonly open = signal(false);
  readonly ended: Job[] = [];
  readonly read = reindexRead({ ref: () => this.key(), open: () => this.open(), ended: (j) => this.ended.push(j) });
}

async function render(setup?: (fake: FakeIndexStateApi) => void) {
  const r = await renderScreen(Host, { setup: (get) => setup?.(get(IndexStateApi) as FakeIndexStateApi) });
  const fake = r.get(IndexStateApi) as FakeIndexStateApi;
  return { r, fake, host: r.fixture.componentInstance, reads: () => fake.calls.filter((c) => c === 'latestReindex').length };
}

describe('The page\'s read of the newest reindex', () => {
  it('R-UI-291 R-REPO-016 a refusal of the read is the answer that nothing is offered; another failure offers the panel with its notice', async () => {
    const refusal = new ApiError(405, { code: 'not_applicable', detail: 'The format has no reindex.' }, null);
    const refused = await render((f) => (f.reindexRefusal = refusal));
    expect(refused.host.read.answered()).toBe(false);
    expect(refused.host.read.offered()).toBe(false);
    expect(refused.host.read.failure()).toBeNull();

    const forbidden = await render((f) => (f.reindexRefusal = new ApiError(403, { code: 'forbidden', detail: 'No.' }, null)));
    expect(forbidden.host.read.offered()).toBe(false);

    const down = await render((f) => (f.reindexRefusal = new ApiError(503, { code: 'unavailable', detail: 'Try again.' }, null)));
    expect(down.host.read.offered()).toBe(true);
    expect(down.host.read.failure()?.status).toBe(503);
    // The notice's Retry reads again; the answer replaces the failure.
    down.fake.reindexRefusal = null;
    down.fake.latest = jobOf(REF, { state: 'succeeded' });
    await down.host.read.load();
    expect(down.host.read.failure()).toBeNull();
    expect(down.host.read.latest()?.state).toBe('succeeded');
  });

  it('R-UI-291 nothing is read where no repository is named (no reindex of its format, no manage), and a new repository is read anew', async () => {
    const { r, host, reads } = await render();
    expect(reads()).toBe(1);
    host.key.set(undefined);
    await settle(r.fixture);
    expect(reads()).toBe(1);
    expect(host.read.answered()).toBeUndefined();
    host.key.set('web/conda-other');
    await settle(r.fixture);
    expect(reads()).toBe(2);
    expect(host.read.answered()).toBe(true);
  });

  describe('live', () => {
    // The reads run on the test's clock, stepped to the millisecond, at the real intervals; Date follows it for the age of an answer.
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] }));
    afterEach(() => void vi.useRealTimers());
    const elapse = async (r: { fixture: Parameters<typeof settle>[0] }, ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };

    it('R-UI-213 R-NUGET-025 closed, it reads once, then only while a reindex waits or runs; a section that opens reads at once', async () => {
      const { r, fake, host, reads } = await render();
      expect(reads()).toBe(1);
      // Nothing runs and every section is closed: nothing more is read, however long the page is seen.
      await elapse(r, 10 * LIVE_SLOW_MS);
      expect(reads()).toBe(1);
      // A section opens: a reindex started elsewhere while it was closed shows at once.
      fake.latest = jobOf(REF, { state: 'running' });
      host.open.set(true);
      await settle(r.fixture);
      expect(reads()).toBe(2);
      expect(host.read.running()).toBe(true);
      expect(host.read.watched()).toBe(REF.id);
      // Closed again while it runs, it is followed every few seconds, and the page learns when it ended, once.
      host.open.set(false);
      await settle(r.fixture);
      fake.latest = jobOf(REF, { state: 'succeeded', finishedAt: '2026-12-19T10:01:00Z' });
      await elapse(r, LIVE_FAST_MS);
      expect(reads()).toBe(3);
      expect(host.read.running()).toBe(false);
      expect(host.ended.map((j) => j.state)).toEqual(['succeeded']);
      await elapse(r, 10 * LIVE_SLOW_MS);
      expect(reads()).toBe(3);
      expect(host.ended.length).toBe(1);
    });

    it('R-UI-213 R-UI-291 an open section reads every half minute; one opened as the page opens asks nothing more', async () => {
      const { r, host, reads } = await render();
      host.open.set(true);
      await settle(r.fixture);
      expect(reads()).toBe(1);
      await elapse(r, LIVE_SLOW_MS - 1);
      expect(reads()).toBe(1);
      await elapse(r, 1);
      expect(reads()).toBe(2);
    });
  });
});
