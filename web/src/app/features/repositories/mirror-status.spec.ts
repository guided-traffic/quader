import { outputToObservable } from '@angular/core/rxjs-interop';
import { firstValueFrom } from 'rxjs';
import { afterEach, beforeEach, vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { MirrorStatus, RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, sampleMirrorStatus } from '../../api/testing/fakes-catalog';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { MIRROR_POLL_INTERVAL_MS, MirrorStatusPanel, mirrorActive, stateInfo } from './mirror-status';

const JOB = {
  id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10',
  kind: 'mirror-pass',
  state: 'running' as const,
  href: '/api/v1/system/jobs/0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10',
};

const PASS = {
  kind: 'incremental' as const,
  method: 'feed' as const,
  startedAt: '2026-11-04T10:00:00Z',
  namesDiscovered: 120,
  packagesDone: 80,
  packagesPending: 40,
  packagesFailed: 0,
  itemsStored: 311,
  bytesStored: 52428800,
  discoveryDone: false,
  readingIndexes: null,
  job: JOB,
};

async function render(
  statuses: readonly MirrorStatus[],
  options: { canChange?: boolean; canRun?: boolean; canSetBound?: boolean; intervalMs?: number; busy?: boolean } = {},
) {
  const r = await renderScreen(MirrorStatusPanel, {
    inputs: {
      key: 'web/npm-remote',
      canChange: options.canChange ?? true,
      canRun: options.canRun ?? false,
      canSetBound: options.canSetBound ?? true,
      intervalMs: options.intervalMs ?? 60_000,
      busy: options.busy ?? false,
    },
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm' });
      fake.mirrorStatuses = [...statuses];
    },
  });
  return { r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

/** The terms of a description list with their descriptions. */
const facts = (root: Element): Record<string, string> =>
  Object.fromEntries(
    [...root.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]),
  );

const stateOf = (root: HTMLElement) => root.querySelector('[data-testid="mirror-state"]')!;

describe('Mirror status panel', () => {
  describe('the state in words (R-UI-021, R-REPO-056)', () => {
    const states: readonly [MirrorStatus['state'], string, Partial<MirrorStatus>][] = [
      ['off', 'Off', { mode: 'pullThrough', lastCompletePass: null, nextPassAt: null }],
      ['paused', 'Paused', {}],
      ['unbounded', 'No bound', {}],
      ['scheduled', 'Scheduled', {}],
      ['running', 'Running', { pass: PASS }],
      ['waiting', 'Waiting', { pass: { ...PASS, job: null } }],
      ['bound_reached', 'Bound reached', { bound: { reached: 'bytes', at: '2026-11-04T10:30:00Z', maxBytes: 1048576, usedBytes: 1048577 } }],
      ['failing', 'Failing', { errors: { consecutiveFailures: 4, lastAt: '2026-11-04T10:30:00Z', lastCode: 'upstream_unavailable', lastMessage: 'registry.example.org answered 500' } }],
    ];

    for (const [state, label, over] of states) {
      it(`R-UI-021 state ${state} reads "${label}" as a word, with an icon and a sentence`, async () => {
        const { r } = await render([sampleMirrorStatus({ state, ...over })]);
        const line = stateOf(r.root);
        expect(line.querySelector('strong')?.textContent).toBe(label);
        expect(line.getAttribute('data-state')).toBe(state);
        expect(line.querySelector('.material-icons')?.getAttribute('aria-hidden')).toBe('true');
        expect(line.querySelector('.sentence')?.textContent?.trim().length).toBeGreaterThan(10);
      });
    }

    it('R-UI-021 green (ok) marks only a scheduled mirror after a complete pass; a failing one is bad, a bound one a warning', async () => {
      const tone = async (over: Partial<MirrorStatus>) => {
        const { r } = await render([sampleMirrorStatus(over)]);
        return stateOf(r.root).querySelector('.chip')!.className;
      };
      expect(await tone({})).toContain('ok');
      expect(await tone({ lastCompletePass: null })).not.toContain('ok');
      expect(await tone({ state: 'paused' })).not.toContain('ok');
      expect(await tone({ state: 'running', pass: PASS })).not.toContain('ok');
      expect(await tone({ state: 'failing' })).toContain('bad');
      expect(await tone({ state: 'bound_reached' })).toContain('warn');
      expect(await tone({ state: 'unbounded' })).toContain('warn');
    });

    it('stateInfo names the number of failures; mirrorActive is true for running and waiting only', () => {
      const status = sampleMirrorStatus({ state: 'failing', errors: { consecutiveFailures: 5, lastAt: null, lastCode: null, lastMessage: null } });
      expect(stateInfo(status).sentence).toContain('5');
      expect(['running', 'waiting'].every((s) => mirrorActive(s as never))).toBe(true);
      expect(['off', 'paused', 'unbounded', 'scheduled', 'bound_reached', 'failing'].some((s) => mirrorActive(s as never))).toBe(false);
    });
  });

  describe('the facts', () => {
    it('R-UI-021 R-REPO-056 shows the pass in progress with its counts and its job link', async () => {
      const { r } = await render([sampleMirrorStatus({ state: 'running', pass: PASS })]);
      const pass = facts(r.root.querySelector('[data-testid="mirror-pass"]')!);
      expect(pass).toMatchObject({
        'Names discovered': '120',
        'Packages done': '80',
        'Packages pending': '40',
        'Packages failed': '0',
        'Items stored': '311',
        'Bytes stored': '50.0 MiB',
        Discovery: 'still running',
      });
      expect(pass['Job']).toContain(JOB.id);
      const link = r.root.querySelector<HTMLAnchorElement>('[data-testid="mirror-pass"] a')!;
      expect(link.getAttribute('href')).toBe('/admin/system/jobs?kind=mirror-pass');
    });

    it('R-UI-021 R-REPO-056 shows how far a pass is with the package indexes it reads, with what is counted as its help', async () => {
      const { r } = await render([sampleMirrorStatus({ state: 'running', pass: { ...PASS, readingIndexes: { read: 7, total: 24 } } })]);
      const pass = r.root.querySelector('[data-testid="mirror-pass"]')!;
      expect(text(pass)).toContain('Reading the package indexes: 7 of 24');
      expect(text(pass)).not.toContain('still running');
      expect(pass.querySelector('quader-help button')?.getAttribute('aria-label')).toBe('About the package indexes');
      await expectAccessible(r.root);

      const waiting = await render([sampleMirrorStatus({ state: 'waiting', pass: { ...PASS, readingIndexes: { read: 7, total: 24 }, job: { ...JOB, state: 'queued' } } })]);
      expect(facts(waiting.r.root.querySelector('[data-testid="mirror-pass"]')!)['Discovery']).toBe('still running');
    });

    it('R-UI-021 shows no pass section while none is in progress, and says so for a missing last pass', async () => {
      const { r } = await render([sampleMirrorStatus({ lastCompletePass: null })]);
      expect(r.root.querySelector('[data-testid="mirror-pass"]')).toBeNull();
      expect(text(r.root)).toContain('No pass has completed yet.');
    });

    describe('R-DEB-024 R-UI-214 what a pass left out of a Debian mirror', () => {
      const lastPass = async (discoveryNote: string) => {
        const { r } = await render([
          sampleMirrorStatus({ lastCompletePass: { ...sampleMirrorStatus().lastCompletePass!, method: 'names', discoveryComplete: false, discoveryNote } }),
        ]);
        const last = r.root.querySelector('[data-testid="mirror-last-pass"]')!;
        return {
          root: r.root,
          sentences: [...last.querySelectorAll('[data-testid="mirror-left-out"] li')].map((li) => text(li)),
          raw: text(last.querySelector('[data-testid="technical-details"]')!),
        };
      };

      it('is a sentence for each suite and each index, beside the note as a technical detail', async () => {
        const note = 'suite_unavailable: bookworm-backports; release_expired: bookworm-updates; release_unverified: trixie; release_rollback: trixie/updates; index_unlisted: dists/bookworm/main/i18n/Translation-de';
        const seen = await lastPass(note);
        expect(seen.sentences).toEqual([
          'The archive did not answer for the suite bookworm-backports.',
          'The release of bookworm-updates is past its end date.',
          'The release of trixie is not signed by a key of this repository.',
          'The archive offers an older release of trixie/updates than the one stored.',
          'The release does not list the index dists/bookworm/main/i18n/Translation-de.',
        ]);
        expect(seen.raw).toBe(note);
        await expectAccessible(seen.root);
      });

      it('is told by the note alone where a part has no known code or was cut, with nothing lost', async () => {
        const unknown = 'suite_unavailable: sid; suite_renamed: testing; the names stop at 10,000';
        expect(await lastPass(unknown)).toMatchObject({ sentences: ['The archive did not answer for the suite sid.'], raw: unknown });
        // The server keeps 256 characters of a note: its last part can be a part of a name.
        const cut = `release_expired: bookworm; ${'index_unlisted: dists/bookworm/main/'.padEnd(300, 'x')}`.slice(0, 256);
        expect(await lastPass(cut)).toMatchObject({ sentences: ['The release of bookworm is past its end date.'], raw: cut });
        expect((await lastPass('the upstream search stops at 10000 results')).sentences).toEqual([]);
      });
    });

    it('R-UI-021 R-UI-214 shows the last complete pass: outcome, kind, method, times, counts and the discovery note as a technical detail', async () => {
      const { r } = await render([
        sampleMirrorStatus({
          lastCompletePass: {
            ...sampleMirrorStatus().lastCompletePass!,
            outcome: 'partial',
            packagesFailed: 3,
            discoveryComplete: false,
            discoveryNote: 'the upstream search stops at 10000 results',
          },
        }),
      ]);
      const last = facts(r.root.querySelector('[data-testid="mirror-last-pass"]')!);
      expect(last).toMatchObject({
        Outcome: 'Partial: some packages failed',
        Kind: 'Full',
        'Discovery method': 'Change feed',
        Packages: '1,200',
        'Packages failed': '3 Show them',
        'Items stored': '5,021',
        'Bytes stored': '8.5 GiB',
      });
      expect(last['Discovery saw everything']).toContain('No');
      expect(text(r.root.querySelector('[data-testid="mirror-last-pass"] [data-testid="technical-details"]')!)).toBe(
        'the upstream search stops at 10000 results',
      );
      expect(r.root.querySelector('[data-testid="mirror-last-pass"] time')?.getAttribute('datetime')).toBe(
        '2026-11-03T10:00:00Z',
      );
    });

    it('R-UI-021 shows the next pass, or that it is due at the next dispatch, or that none is planned', async () => {
      const due = await render([sampleMirrorStatus({ nextPassAt: '2026-11-04T11:00:00Z' })]);
      expect(due.r.root.querySelector('[data-testid="mirror-next"] time')?.getAttribute('datetime')).toBe(
        '2026-11-04T11:00:00Z',
      );
      const dispatch = await render([sampleMirrorStatus({ nextPassAt: null })]);
      expect(text(dispatch.r.root.querySelector('[data-testid="mirror-next"]')!)).toContain(
        'At the next dispatch, within a minute.',
      );
      const paused = await render([sampleMirrorStatus({ state: 'paused' })]);
      expect(text(paused.r.root.querySelector('[data-testid="mirror-next"]')!)).toContain('No pass is planned.');
      // Q-CUR-43: a mirror without its bound does not run, whatever its stored next pass says.
      const unbounded = await render([sampleMirrorStatus({ state: 'unbounded', nextPassAt: '2026-11-04T11:00:00Z' })]);
      expect(text(unbounded.r.root.querySelector('[data-testid="mirror-next"]')!)).toContain('No pass is planned.');
    });

    it('R-UI-021 R-UI-214 shows the last error in words with its time, the message and the code as a technical detail, and "No error." without one', async () => {
      const none = await render([sampleMirrorStatus()]);
      expect(text(none.r.root)).toContain('No error.');
      const { r } = await render([
        sampleMirrorStatus({
          errors: {
            consecutiveFailures: 2,
            lastAt: '2026-11-04T10:30:00Z',
            lastCode: 'upstream_unavailable',
            lastMessage: 'registry.example.org did not answer',
          },
        }),
      ]);
      const error = facts(r.root.querySelector('[data-testid="mirror-error"]')!);
      expect(error['Reason']).toContain('The upstream could not be reached.');
      expect(error['Failures in a row']).toBe('2');
      expect(text(r.root.querySelector('[data-testid="mirror-error"] [data-testid="technical-details"]')!)).toBe(
        'registry.example.org did not answer upstream_unavailable',
      );
      expect(error['Time']).not.toBe('–');
    });

    it('R-UI-021 shows the rate-limit waits with the last answer and until when the mirror waits', async () => {
      const { r } = await render([
        sampleMirrorStatus({
          rateLimit: {
            waits: 12,
            waitSeconds: 340,
            lastAt: '2026-11-04T10:20:31Z',
            lastStatus: 429,
            until: '2026-11-04T10:25:00Z',
          },
        }),
      ]);
      const rate = facts(r.root.querySelector('[data-testid="mirror-rate"]')!);
      expect(rate['Waits']).toBe('12');
      expect(rate['Seconds waited']).toBe('340');
      expect(rate['Last answer']).toContain('HTTP 429');
      expect(Object.keys(rate)).toContain('Waiting until');
    });

    it('R-UI-021 R-REPO-052 shows the bound: limit, used bytes and what was reached', async () => {
      const { r } = await render([
        sampleMirrorStatus({
          state: 'bound_reached',
          bound: { reached: 'quota', at: '2026-11-04T10:30:00Z', maxBytes: 107374182400, usedBytes: 9200000000 },
        }),
      ]);
      const bound = facts(r.root.querySelector('[data-testid="mirror-bound"]')!);
      expect(bound['Storage limit']).toBe('100.0 GiB');
      expect(bound['Stored']).toBe('8.6 GiB');
      expect(bound['Reached']).toContain('Yes by the storage quota of the project');
      const open = await render([sampleMirrorStatus()]);
      expect(text(open.r.root.querySelector('[data-testid="mirror-bound"]')!)).toContain('No limit of its own');
    });

    it('R-UI-021 a failed read of the status is shown with a retry', async () => {
      const r = await renderScreen(MirrorStatusPanel, {
        inputs: { key: 'web/npm-remote', canChange: true },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm' });
          fake.mirrorStatusError = new ApiError(503, { code: 'unavailable' }, null);
        },
      });
      expect(r.root.querySelector('[role="alert"]')).not.toBeNull();
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      fake.mirrorStatusError = null;
      button(r.root, 'Retry').click();
      await settle(r.fixture);
      expect(stateOf(r.root).getAttribute('data-state')).toBe('scheduled');
    });
  });

  describe('polling', () => {
    // The panel's waits run on the test's clock, stepped to the millisecond, at the real intervals: on the host's clock a loaded
    // machine fired 15 ms waits late, and a fixed real wait of 80 or 150 ms saw one read less than it counted ("expected 2 to be
    // greater than 2"). Stepped, a read is shown not to come a millisecond early and to come on time.
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
    afterEach(() => void vi.useRealTimers());
    /** Lets `ms` of the panel's time pass, and the reads it started answer. */
    const elapse = async (r: { fixture: Parameters<typeof settle>[0] }, ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };

    it('R-UI-021 R-UI-213 reads the status again while a pass runs and slows to every 30 s when it has ended', async () => {
      const statuses = [
        sampleMirrorStatus({ state: 'running', pass: PASS }),
        sampleMirrorStatus({ state: 'waiting', pass: { ...PASS, packagesDone: 90 } }),
        sampleMirrorStatus(),
      ];
      const { r, fake } = await render(statuses, { intervalMs: MIRROR_POLL_INTERVAL_MS });
      expect(fake.mirrorStatusCalls).toBe(1);
      await elapse(r, MIRROR_POLL_INTERVAL_MS - 1);
      expect(fake.mirrorStatusCalls).toBe(1);
      await elapse(r, 1);
      expect(fake.mirrorStatusCalls).toBe(2);
      expect(stateOf(r.root).getAttribute('data-state')).toBe('waiting');
      await elapse(r, MIRROR_POLL_INTERVAL_MS);
      expect(fake.mirrorStatusCalls).toBe(3);
      expect(stateOf(r.root).getAttribute('data-state')).toBe('scheduled');
      // The pass has ended: the next read waits half a minute.
      await elapse(r, LIVE_SLOW_MS - 1);
      expect(fake.mirrorStatusCalls).toBe(3);
      await elapse(r, 1);
      expect(fake.mirrorStatusCalls).toBe(4);
    });

    it('R-UI-021 R-UI-213 reads a mirror that is not running once in its first 30 s, and stops polling when the panel is left', async () => {
      const idle = await render([sampleMirrorStatus()], { intervalMs: MIRROR_POLL_INTERVAL_MS });
      await elapse(idle.r, LIVE_SLOW_MS - 1);
      expect(idle.fake.mirrorStatusCalls).toBe(1);

      const running = await render([sampleMirrorStatus({ state: 'running', pass: PASS })], { intervalMs: MIRROR_POLL_INTERVAL_MS });
      await elapse(running.r, MIRROR_POLL_INTERVAL_MS);
      await elapse(running.r, MIRROR_POLL_INTERVAL_MS);
      expect(running.fake.mirrorStatusCalls).toBe(3);
      running.r.fixture.destroy();
      await vi.advanceTimersByTimeAsync(LIVE_SLOW_MS * 2);
      expect(running.fake.mirrorStatusCalls).toBe(3);
    });

    it('R-UI-021 a changed refresh input reads the status at once', async () => {
      const { r, fake } = await render([sampleMirrorStatus(), sampleMirrorStatus({ state: 'paused' })]);
      expect(stateOf(r.root).getAttribute('data-state')).toBe('scheduled');
      r.fixture.componentRef.setInput('refresh', 1);
      await settle(r.fixture);
      expect(fake.mirrorStatusCalls).toBe(2);
      expect(stateOf(r.root).getAttribute('data-state')).toBe('paused');
    });
  });

  describe('the buttons (R-UI-021)', () => {
    it('R-UI-021 a caller who may change the repository sees Pause and Run; a paused mirror shows Resume instead of Pause', async () => {
      const running = await render([sampleMirrorStatus()]);
      expect(button(running.r.root, 'Pause')).toBeDefined();
      expect(button(running.r.root, 'Run a pass now')).toBeDefined();
      expect(() => button(running.r.root, 'Resume')).toThrow();

      const paused = await render([sampleMirrorStatus({ state: 'paused' })]);
      expect(button(paused.r.root, 'Resume')).toBeDefined();
      expect(() => button(paused.r.root, 'Pause')).toThrow();
    });

    it('R-UI-021 a caller the API refuses sees the status and no button', async () => {
      const { r } = await render([sampleMirrorStatus()], { canChange: false });
      expect(r.root.querySelectorAll('button')).toHaveLength(0);
      expect(stateOf(r.root)).not.toBeNull();
    });

    it('R-REPO-056 R-UI-087 a holder of manage who may not edit the settings requests a pass, and has no Pause or Resume', async () => {
      const paused = await render([sampleMirrorStatus({ state: 'paused' })], { canChange: false, canRun: true });
      expect(() => button(paused.r.root, 'Resume')).toThrow();
      const { r, fake } = await render([sampleMirrorStatus()], { canChange: false, canRun: true });
      expect(() => button(r.root, 'Pause')).toThrow();
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(fake.mirrorRuns.map((m) => [m.key, m.full])).toEqual([['web/npm-remote', false]]);
    });

    it('R-UI-021 Pause and Resume ask the parent, which patches the document with If-Match', async () => {
      const { r } = await render([sampleMirrorStatus()]);
      const pause = firstValueFrom(outputToObservable(r.fixture.componentInstance.setPaused));
      button(r.root, 'Pause').click();
      expect(await pause).toBe(true);

      const paused = await render([sampleMirrorStatus({ state: 'paused' })]);
      const resume = firstValueFrom(outputToObservable(paused.r.fixture.componentInstance.setPaused));
      button(paused.r.root, 'Resume').click();
      expect(await resume).toBe(false);
    });

    it('R-UI-021 a mirror without its bound has "Run a pass now" and its menu disabled, with the reason beside them', async () => {
      const { r, fake } = await render([sampleMirrorStatus({ state: 'unbounded' })]);
      const run = button(r.root, 'Run a pass now');
      const more = r.root.querySelector<HTMLButtonElement>('button[aria-label="More ways to run a pass"]')!;
      expect(run.disabled).toBe(true);
      expect(more.disabled).toBe(true);
      const why = r.root.querySelector(`#${run.getAttribute('aria-describedby')}`)!;
      expect(text(why)).toBe('No pass runs until the mirror has a bound.');
      expect(more.getAttribute('aria-describedby')).toBe(why.id);
      expect(why.parentElement).toBe(run.closest('.buttons'));
      run.click();
      await settle(r.fixture);
      expect(fake.mirrorRuns).toHaveLength(0);
      // Pause stays: a mirror without a bound may still be paused.
      expect(button(r.root, 'Pause').disabled).toBe(false);

      const bounded = await render([sampleMirrorStatus()]);
      expect(button(bounded.r.root, 'Run a pass now').disabled).toBe(false);
      expect(button(bounded.r.root, 'Run a pass now').hasAttribute('aria-describedby')).toBe(false);
      expect(bounded.r.root.querySelector('#mirror-run-why')).toBeNull();
    });

    it('R-UI-021 the sentence of a mirror without its bound says "Set one in the mirror settings" only to a reader who can set it', async () => {
      const admin = await render([sampleMirrorStatus({ state: 'unbounded' })], { canSetBound: true });
      const adminSentence = text(stateOf(admin.r.root).querySelector('.sentence')!);
      expect(adminSentence).toContain('Set one in the mirror settings and save.');
      expect(adminSentence).not.toContain('Only an administrator');

      // An Owner without repositories:write-config keeps the mirror's settings as stored (Q-REPO-142).
      const owner = await render([sampleMirrorStatus({ state: 'unbounded' })], { canSetBound: false });
      const ownerSentence = text(stateOf(owner.r.root).querySelector('.sentence')!);
      expect(ownerSentence).toContain('Only an administrator of the installation can set one.');
      expect(ownerSentence).not.toContain('Set one in the mirror settings');

      const reader = await render([sampleMirrorStatus({ state: 'unbounded' })], { canChange: false, canSetBound: false });
      expect(text(stateOf(reader.r.root).querySelector('.sentence')!)).toContain('Only an administrator of the installation can set one.');
    });

    it('R-UI-021 Pause is disabled while the document is being written', async () => {
      const { r } = await render([sampleMirrorStatus()], { busy: true });
      expect(button(r.root, 'Pause').disabled).toBe(true);
    });
  });

  describe('run a pass (R-REPO-056)', () => {
    it('R-UI-021 R-REPO-056 "Run a pass now" posts {"full": false} with an idempotency key, announces the queued job with its link and reads the status again', async () => {
      const { r, fake } = await render([sampleMirrorStatus(), sampleMirrorStatus({ state: 'running', pass: PASS })]);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(fake.mirrorRuns).toHaveLength(1);
      expect(fake.mirrorRuns[0]).toMatchObject({ key: 'web/npm-remote', full: false });
      expect(fake.mirrorRuns[0]!.idempotencyKey).toMatch(/^[0-9a-f-]{36}$/);
      const notice = r.root.querySelector('.notices')!;
      expect(text(notice)).toContain('A pass is queued.');
      expect(text(notice)).toContain(fake.runMirrorResult.id);
      expect(notice.querySelector('a')?.getAttribute('href')).toBe('/admin/system/jobs?kind=mirror-pass');
      expect(stateOf(r.root).getAttribute('data-state')).toBe('running');
    });

    it('R-UI-021 "Run a full pass" is in the menu of the run button and posts {"full": true}', async () => {
      const { r, fake } = await render([sampleMirrorStatus()]);
      r.root.querySelector<HTMLButtonElement>('button[aria-label="More ways to run a pass"]')!.click();
      await settle(r.fixture);
      const item = [...r.root.ownerDocument.body.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')].find((b) =>
        b.textContent?.includes('Run a full pass'),
      )!;
      item.click();
      await settle(r.fixture);
      expect(fake.mirrorRuns[0]).toMatchObject({ full: true });
      expect(text(r.root.querySelector('.notices')!)).toContain('A full pass is queued.');
    });

    it('R-UI-021 R-REPO-056 a 409 mirror_pass_running shows the running job with a link instead of an error', async () => {
      const { r, fake } = await render([sampleMirrorStatus({ state: 'running', pass: PASS })]);
      fake.runMirrorError = new ApiError(409, { code: 'mirror_pass_running', job: JOB }, null);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      const notice = r.root.querySelector('.notices')!;
      expect(text(notice)).toContain('A pass is already queued or running.');
      expect(text(notice)).toContain(JOB.id);
      expect(notice.querySelector('a')?.getAttribute('href')).toBe('/admin/system/jobs?kind=mirror-pass');
      expect(notice.querySelector('[role="alert"]')).toBeNull();
    });

    it('R-UI-021 R-REPO-056 mirror_off, mirror_paused and mirror_unbounded are shown inline, in words', async () => {
      const { r, fake } = await render([sampleMirrorStatus()]);
      fake.runMirrorError = new ApiError(409, { code: 'mirror_off' }, null);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(text(r.root.querySelector('.notices')!)).toContain('pull-through mode; there is no mirror to run');

      fake.runMirrorError = new ApiError(409, { code: 'mirror_paused' }, null);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(text(r.root.querySelector('.notices')!)).toContain('The mirror is paused. Resume it to run a pass.');

      fake.runMirrorError = new ApiError(422, { code: 'mirror_unbounded' }, null);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(text(r.root.querySelector('.notices')!)).toContain('The mirror has no bound, so no pass runs.');
    });

    it('R-UI-021 a 422 not_applicable is shown inline; another failure is an error notice', async () => {
      const { r, fake } = await render([sampleMirrorStatus()]);
      fake.runMirrorError = new ApiError(422, { code: 'not_applicable' }, null);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(text(r.root.querySelector('.notices')!)).toContain('Only a remote repository has a mirror.');

      fake.runMirrorError = new ApiError(403, { code: 'forbidden' }, null);
      button(r.root, 'Run a pass now').click();
      await settle(r.fixture);
      expect(r.root.querySelector('.notices [role="alert"]')?.textContent).toContain('permission');
    });
  });

  it('R-UI-021 R-UI-044 the panel passes the accessibility check in a running and in a failing state', async () => {
    const running = await render([sampleMirrorStatus({ state: 'running', pass: PASS })]);
    await expectAccessible(running.r.root);
    const failing = await render([
      sampleMirrorStatus({
        state: 'failing',
        errors: { consecutiveFailures: 3, lastAt: '2026-11-04T10:30:00Z', lastCode: 'internal', lastMessage: 'y' },
        bound: { reached: 'bytes', at: '2026-11-04T10:30:00Z', maxBytes: 1048576, usedBytes: 2000000 },
      }),
    ]);
    await expectAccessible(failing.r.root);
  });
});
