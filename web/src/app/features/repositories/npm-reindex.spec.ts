import { NpmApi, npmReindexResultOf } from '../../api/npm-api';
import { FakeNpmApi, NPM_REINDEX_JOB, npmReindexJob } from '../../api/testing/fakes-npm';
import { LIVE_FAST_MS, LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { NpmReindexPanel } from './npm-reindex';

async function render(setup?: (npm: FakeNpmApi) => void) {
  const r = await renderScreen(NpmReindexPanel, {
    inputs: { key: 'web/npm-local' },
    setup: (get) => setup?.(get(NpmApi) as FakeNpmApi),
  });
  return { r, npm: r.get(NpmApi) as FakeNpmApi, body: r.root.ownerDocument.body };
}

const actionButton = (root: HTMLElement) => root.querySelector<HTMLButtonElement>('[data-testid="npm-reindex"]')!;
const notice = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="npm-reindex-notice"]');
const outcome = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="npm-reindex-outcome"]');
const confirmButton = (body: HTMLElement, label: string) =>
  [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === label);
const RESULT = { packages: 12, versions: 30, rewritten: 3, damaged: 1, refused: 0, damagedVersions: ['left-pad@1.0.0'] };

describe('npm reindex panel', () => {
  it('R-NPM-035 asks first, then requests the reindex and shows it in place', async () => {
    const { r, npm, body } = await render();
    expect(notice(r.root)).toBeNull();
    buttonByText(r.root, 'Read all packages again').click();
    await settle(r.fixture);
    expect(npm.reindexed).toEqual([]);
    confirmButton(body, 'Read again')!.click();
    await settle(r.fixture);
    expect(npm.reindexed.map((c) => c.ref)).toEqual(['web/npm-local']);
    expect(text(notice(r.root)!)).toContain('The packages are being read again.');
    expect(actionButton(r.root).disabled).toBe(true);
    await expectAccessible(r.root);
  });

  it('R-NPM-035 a request that meets a reindex already running follows that one', async () => {
    const { r, npm, body } = await render((npm) => (npm.reindexJob = null));
    npm.latest = npmReindexJob(npm.runningJob.id, 'running', 1);
    buttonByText(r.root, 'Read all packages again').click();
    await settle(r.fixture);
    confirmButton(body, 'Read again')!.click();
    await settle(r.fixture);
    expect(text(notice(r.root)!)).toContain('The packages are already being read again.');
    expect(r.root.querySelector('[role="alert"]')).toBeNull();
  });

  it('R-NPM-035 the result is read only when it carries the five counts', () => {
    expect(npmReindexResultOf(RESULT)).toEqual({ ...RESULT, refusedVersions: [] });
    expect(npmReindexResultOf({ read: 2, rewritten: 0, refused: 0 })).toBeNull();
    expect(npmReindexResultOf(null)).toBeNull();
  });

  describe('live', () => {
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
    afterEach(() => void vi.useRealTimers());
    const elapse = async (r: { fixture: Parameters<typeof settle>[0] }, ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };

    it('R-NPM-035 R-UI-213 a reindex started elsewhere shows by itself, and its end names the versions left as stored', async () => {
      const { r, npm } = await render();
      npm.latest = npmReindexJob(NPM_REINDEX_JOB, 'running', 3);
      await elapse(r, LIVE_SLOW_MS);
      expect(text(notice(r.root)!)).toContain('The packages are already being read again.');
      expect(r.root.querySelector('progress')?.getAttribute('value')).toBe('3');

      npm.latest = npmReindexJob(NPM_REINDEX_JOB, 'succeeded', 12, RESULT);
      await elapse(r, LIVE_FAST_MS);
      expect(text(outcome(r.root)!)).toContain('Packages read: 12, versions read: 30, packages rewritten: 3.');
      expect(text(r.root.querySelector('[data-testid="npm-reindex-damaged"]')!)).toBe(
        'Versions left as stored because their tarball no longer has its integrity: 1 (left-pad@1.0.0).',
      );
      expect(r.root.querySelector('[data-testid="npm-reindex-refused"]')).toBeNull();
      expect(actionButton(r.root).disabled).toBe(false);
    });

    it('R-NPM-035 R-UI-213 a closed section reads once, then only while a reindex waits or runs', async () => {
      const { r, npm } = await render();
      r.fixture.componentRef.setInput('open', false);
      await settle(r.fixture);
      await elapse(r, 10 * LIVE_SLOW_MS);
      expect(npm.latestReads).toBe(1);
      npm.latest = npmReindexJob(NPM_REINDEX_JOB, 'running', 3);
      r.fixture.componentRef.setInput('open', true);
      await settle(r.fixture);
      expect(npm.latestReads).toBe(2);
    });
  });
});
