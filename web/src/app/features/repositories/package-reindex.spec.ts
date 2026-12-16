import { NpmApi, npmReindexResultOf } from '../../api/npm-api';
import { NuGetApi, reindexResultOf } from '../../api/nuget-api';
import { ApiError } from '../../api/problem';
import { FakeNpmApi, NPM_REINDEX_JOB, npmReindexJob } from '../../api/testing/fakes-npm';
import { FakeNuGetApi, NUGET_REINDEX_JOB, nugetReindexJob } from '../../api/testing/fakes-nuget';
import { LIVE_FAST_MS, LIVE_SLOW_MS } from '../../core/live-refresh';
import { buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { PackageReindexPanel, ReindexFormat } from './package-reindex';

/** The panel of a format's repository, the fakes of both APIs beside it: a panel calls its own format's alone. */
async function render(format: ReindexFormat, setup?: (apis: { npm: FakeNpmApi; nuget: FakeNuGetApi }) => void) {
  const r = await renderScreen(PackageReindexPanel, {
    inputs: { format, key: `web/${format}-local` },
    setup: (get) => setup?.({ npm: get(NpmApi) as FakeNpmApi, nuget: get(NuGetApi) as FakeNuGetApi }),
  });
  return { r, npm: r.get(NpmApi) as FakeNpmApi, nuget: r.get(NuGetApi) as FakeNuGetApi, body: r.root.ownerDocument.body };
}

const actionButton = (root: HTMLElement) => root.querySelector<HTMLButtonElement>('[data-testid="reindex"]')!;
const notice = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="reindex-notice"]');
const outcome = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="reindex-outcome"]');
const confirmButton = (body: HTMLElement, label: string) =>
  [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === label);
const NUGET_RESULT = { read: 12, rewritten: 3, refused: 1, cleared: 0, queued: 0 };
const NPM_RESULT = { packages: 12, versions: 30, rewritten: 3, damaged: 1, refused: 0, damagedVersions: ['left-pad@1.0.0'] };

describe('Package reindex panel', () => {
  // The words of what the format's reader keeps, in the intro and in the question, and the API the request goes to.
  const words: Record<ReindexFormat, { intro: string; question: string }> = {
    npm: { intro: 'install scripts or carries a shrinkwrap', question: 'Every stored tarball of this repository is read again as a publish reads it' },
    nuget: { intro: 'its description, dependencies, package types and search words', question: 'Every stored package of this repository is read again as a push reads it' },
  };
  for (const format of ['npm', 'nuget'] as const) {
    it(`R-NPM-035 R-NUGET-025 a ${format} repository's panel says what its reader keeps, asks first, then requests the reindex and shows it in place`, async () => {
      const { r, npm, nuget, body } = await render(format);
      const [own, other] = format === 'npm' ? [npm, nuget] : [nuget, npm];
      expect(text(r.root)).toContain(words[format].intro);
      expect(notice(r.root)).toBeNull();
      buttonByText(r.root, 'Read all packages again').click();
      await settle(r.fixture);
      expect(text(body.querySelector('.dialog-body')!)).toContain(words[format].question);
      expect(own.reindexed).toEqual([]);
      confirmButton(body, 'Read again')!.click();
      await settle(r.fixture);
      expect(own.reindexed.map((c) => c.ref)).toEqual([`web/${format}-local`]);
      expect(other.reindexed).toEqual([]);
      expect(other.latestReads).toBe(0);
      expect(text(notice(r.root)!)).toContain('The packages are being read again.');
      expect(r.root.querySelector('quader-job-progress [data-state]')?.getAttribute('data-state')).toBe('queued');
      expect(actionButton(r.root).disabled).toBe(true);
      await expectAccessible(r.root);
    });
  }

  it('R-NUGET-025 a request that meets a reindex already running follows that one, with its progress', async () => {
    const { r, nuget, body } = await render('nuget', ({ nuget }) => (nuget.reindexJob = null));
    nuget.latest = nugetReindexJob(nuget.runningJob.id, 'running', 1);
    buttonByText(r.root, 'Read all packages again').click();
    await settle(r.fixture);
    confirmButton(body, 'Read again')!.click();
    await settle(r.fixture);
    expect(nuget.reindexed.length).toBe(1);
    expect(text(notice(r.root)!)).toContain('The packages are already being read again.');
    expect(r.root.querySelector('progress')?.getAttribute('value')).toBe('1');
    expect(r.root.querySelector('[role="alert"]')).toBeNull();
  });

  it('R-NUGET-025 a reindex that ended before the page opened is not shown', async () => {
    const { r } = await render('nuget', ({ nuget }) => (nuget.latest = nugetReindexJob('job-of-yesterday', 'succeeded', 12, NUGET_RESULT)));
    expect(notice(r.root)).toBeNull();
    expect(outcome(r.root)).toBeNull();
    expect(actionButton(r.root).disabled).toBe(false);
  });

  it('R-NUGET-025 a refused request shows the problem, and nothing is requested when the question is declined', async () => {
    const { r, nuget, body } = await render('nuget', ({ nuget }) => {
      nuget.reindexJob = new ApiError(403, { code: 'forbidden', detail: 'You may not manage web/nuget-local.' }, 'req-1');
    });
    buttonByText(r.root, 'Read all packages again').click();
    await settle(r.fixture);
    confirmButton(body, 'Cancel')!.click();
    await settle(r.fixture);
    expect(nuget.reindexed).toEqual([]);
    buttonByText(r.root, 'Read all packages again').click();
    await settle(r.fixture);
    confirmButton(body, 'Read again')!.click();
    await settle(r.fixture);
    expect(text(r.root.querySelector('[role="alert"]')!)).toContain('You do not have the permission for this.');
  });

  it('R-NUGET-025 R-NPM-035 a result is read only when it carries the format\'s counts', () => {
    expect(reindexResultOf({ read: 2, rewritten: 0, refused: 0, cleared: 1 })).toEqual({ read: 2, rewritten: 0, refused: 0 });
    expect(reindexResultOf({ cleared: 1, queued: 1 })).toBeNull();
    expect(reindexResultOf(null)).toBeNull();
    expect(npmReindexResultOf(NPM_RESULT)).toEqual({ ...NPM_RESULT, refusedVersions: [] });
    expect(npmReindexResultOf({ read: 2, rewritten: 0, refused: 0 })).toBeNull();
    expect(npmReindexResultOf(null)).toBeNull();
  });

  describe('live', () => {
    // The panel's reads run on the test's clock, stepped to the millisecond, at the real intervals (as mirror-status.spec.ts does).
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
    afterEach(() => void vi.useRealTimers());
    const elapse = async (r: { fixture: Parameters<typeof settle>[0] }, ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };

    it('R-NUGET-025 R-UI-213 a reindex started elsewhere shows by itself with its progress, and with its outcome when it ends', async () => {
      const { r, nuget } = await render('nuget');
      expect(nuget.latestReads).toBe(1);
      expect(notice(r.root)).toBeNull();

      // Another administrator starts a reindex: nobody on this page acts, and the next read of the idle panel shows it.
      nuget.latest = nugetReindexJob(NUGET_REINDEX_JOB, 'running', 3);
      await elapse(r, LIVE_SLOW_MS - 1);
      expect(notice(r.root)).toBeNull();
      await elapse(r, 1);
      expect(nuget.latestReads).toBe(2);
      expect(text(notice(r.root)!)).toContain('The packages are already being read again.');
      expect(r.root.querySelector('progress')?.getAttribute('value')).toBe('3');
      expect(actionButton(r.root).disabled).toBe(true);

      // While it runs the panel reads every few seconds; the end shows what the job did, and the action is offered again.
      nuget.latest = nugetReindexJob(NUGET_REINDEX_JOB, 'succeeded', 12, NUGET_RESULT);
      await elapse(r, LIVE_FAST_MS);
      expect(nuget.latestReads).toBe(3);
      expect(text(outcome(r.root)!)).toBe('Packages read: 12, rewritten: 3, left as stored because the reader refuses them now: 1.');
      expect(text(notice(r.root)!)).not.toContain('being read again');
      expect(actionButton(r.root).disabled).toBe(false);
    });

    it('R-NPM-035 R-UI-213 an npm reindex\'s end names the versions it left as stored', async () => {
      const { r, npm } = await render('npm');
      npm.latest = npmReindexJob(NPM_REINDEX_JOB, 'running', 3);
      await elapse(r, LIVE_SLOW_MS);
      npm.latest = npmReindexJob(NPM_REINDEX_JOB, 'succeeded', 12, NPM_RESULT);
      await elapse(r, LIVE_FAST_MS);
      expect(text(outcome(r.root)!)).toContain('Packages read: 12, versions read: 30, packages rewritten: 3.');
      expect(text(r.root.querySelector('[data-testid="reindex-damaged"]')!)).toBe(
        'Versions left as stored because their tarball no longer has its integrity: 1 (left-pad@1.0.0).',
      );
      expect(r.root.querySelector('[data-testid="reindex-refused"]')).toBeNull();
      expect(actionButton(r.root).disabled).toBe(false);
    });

    it('R-NUGET-025 R-UI-213 a closed section reads once, then only while a reindex waits or runs, and reads at once when it opens', async () => {
      const { r, nuget } = await render('nuget');
      r.fixture.componentRef.setInput('open', false);
      const emit = vi.spyOn(r.fixture.componentInstance.runningChange, 'emit');
      await settle(r.fixture);
      expect(nuget.latestReads).toBe(1);
      // Nothing runs: a closed section reads nothing more, however long the page is seen.
      await elapse(r, 10 * LIVE_SLOW_MS);
      expect(nuget.latestReads).toBe(1);
      // Opened, it reads at once: a reindex started elsewhere while it was closed shows with its progress.
      nuget.latest = nugetReindexJob(NUGET_REINDEX_JOB, 'running', 3);
      r.fixture.componentRef.setInput('open', true);
      await settle(r.fixture);
      expect(nuget.latestReads).toBe(2);
      expect(emit).toHaveBeenLastCalledWith(true);
      // Closed again while it runs, it follows the job at the fast cadence, and says when it ends.
      r.fixture.componentRef.setInput('open', false);
      await settle(r.fixture);
      nuget.latest = nugetReindexJob(NUGET_REINDEX_JOB, 'succeeded', 12, NUGET_RESULT);
      await elapse(r, LIVE_FAST_MS);
      expect(nuget.latestReads).toBe(3);
      expect(emit).toHaveBeenLastCalledWith(false);
      await elapse(r, 10 * LIVE_SLOW_MS);
      expect(nuget.latestReads).toBe(3);
    });
  });
});
