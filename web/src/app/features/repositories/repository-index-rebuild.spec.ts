import { vi } from 'vitest';
import { IndexStateApi } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { FakeIndexStateApi, jobOf } from '../../api/testing/fakes-index-state';
import { LIVE_FAST_MS, LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { RepositoryIndexRebuild } from './repository-index-rebuild';

const REF = { id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10', kind: 'conda-index', state: 'queued' as const, href: '/api/v1/system/jobs/x' };

async function render(source: 'local' | 'virtual' | 'remote' = 'virtual', setup?: (fake: FakeIndexStateApi) => void) {
  const r = await renderScreen(RepositoryIndexRebuild, {
    inputs: { key: 'web/conda', source },
    setup: (get) => setup?.(get(IndexStateApi) as FakeIndexStateApi),
  });
  return { r, fake: r.get(IndexStateApi) as FakeIndexStateApi, body: r.root.ownerDocument.body };
}

const confirmButton = (body: HTMLElement, label: string) =>
  [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === label)!;
const stateOf = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="index-rebuild-state"]');

describe('Index rebuild', () => {
  it('R-UI-291 R-CONDA-018 the rebuild says what it builds from, asks first, then shows the queued build in place', async () => {
    const { r, fake, body } = await render('virtual');
    fake.reindexJob = REF;
    expect(text(r.root)).toContain('Every index is built again from the members.');
    expect(stateOf(r.root)).toBeNull();
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    expect(text(body.querySelector('.dialog-body')!)).toContain('Every index is built again from the members.');
    expect(fake.calls).not.toContain('reindex');
    confirmButton(body, 'Rebuild').click();
    await settle(r.fixture);
    expect(fake.calls).toContain('reindex');
    expect(text(stateOf(r.root)!)).toContain('The indexes are being rebuilt.');
    expect(r.root.querySelector('quader-job-progress [data-state]')?.getAttribute('data-state')).toBe('queued');
    expect(r.root.querySelector<HTMLButtonElement>('[data-testid="index-state-reindex"]')!.disabled).toBe(true);
    await expectAccessible(r.root);
  });

  it('R-UI-291 R-GEMS-020 the words follow the class: a local repository builds from its packages, a remote with rules from its upstream', async () => {
    expect(text((await render('local')).r.root)).toContain('Every index is built again from the stored packages.');
    expect(text((await render('remote')).r.root)).toContain("The upstream's index is read whole again and every index is built anew.");
  });

  it('R-UI-291 a request that meets a build already queued or running follows that one instead of failing', async () => {
    const { r, fake, body } = await render('virtual', (f) => (f.reindexJob = null));
    fake.latest = jobOf(REF, { state: 'running', progress: { done: 2, total: 5, unit: 'steps' } });
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    confirmButton(body, 'Rebuild').click();
    await settle(r.fixture);
    expect(text(stateOf(r.root)!)).toContain('A build of the indexes is queued or running.');
    expect(r.root.querySelector('progress')?.getAttribute('value')).toBe('2');
    expect(r.root.querySelector('[role="alert"]')).toBeNull();
  });

  it('R-UI-291 the last build that ended is named with its state, a failed one with its detail', async () => {
    const failed = jobOf(REF, { state: 'failed', finishedAt: '2026-12-19T09:00:00Z', error: { code: 'job_failed', detail: 'member conda-forge: 502' } });
    const { r } = await render('virtual', (f) => (f.latest = failed));
    expect(stateOf(r.root)!.getAttribute('data-state')).toBe('failed');
    expect(text(stateOf(r.root)!.querySelector('p')!)).toMatch(/^Last build: failed, \d/);
    expect(stateOf(r.root)!.querySelector('time')?.getAttribute('datetime')).toBe('2026-12-19T09:00:00Z');
    expect(text(r.root.querySelector('[data-testid="index-rebuild-error"]')!)).toBe('member conda-forge: 502');
    expect(r.root.querySelector<HTMLButtonElement>('[data-testid="index-state-reindex"]')!.disabled).toBe(false);
  });

  it('R-UI-291 a refused request shows the problem, and nothing is requested when the question is declined', async () => {
    const { r, fake, body } = await render('virtual', (f) => (f.reindexJob = REF));
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    confirmButton(body, 'Cancel').click();
    await settle(r.fixture);
    expect(fake.calls).not.toContain('reindex');
    fake.failure = new ApiError(403, { code: 'forbidden', detail: 'You may not manage web/conda.' }, 'req-1');
    buttonByText(r.root, 'Rebuild all indexes').click();
    await settle(r.fixture);
    confirmButton(body, 'Rebuild').click();
    await settle(r.fixture);
    expect(text(r.root.querySelector('[role="alert"]')!)).toContain('You do not have the permission for this.');
  });

  describe('live', () => {
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
    afterEach(() => void vi.useRealTimers());
    const elapse = async (r: { fixture: Parameters<typeof settle>[0] }, ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };
    const reads = (fake: FakeIndexStateApi) => fake.calls.filter((c) => c === 'latestReindex').length;

    it('R-UI-291 R-UI-213 a build started elsewhere shows by itself, is read every few seconds while it runs, and tells the page when it ended', async () => {
      const { r, fake } = await render('virtual');
      const built = vi.spyOn(r.fixture.componentInstance.built, 'emit');
      expect(reads(fake)).toBe(1);
      fake.latest = jobOf(REF, { state: 'running' });
      await elapse(r, LIVE_SLOW_MS);
      expect(reads(fake)).toBe(2);
      expect(text(stateOf(r.root)!)).toContain('A build of the indexes is queued or running.');
      fake.latest = jobOf(REF, { state: 'succeeded', finishedAt: '2026-12-19T10:01:00Z' });
      await elapse(r, LIVE_FAST_MS);
      expect(reads(fake)).toBe(3);
      expect(text(stateOf(r.root)!)).toContain('Last build: succeeded');
      expect(built).toHaveBeenCalledTimes(1);
    });
  });
});
