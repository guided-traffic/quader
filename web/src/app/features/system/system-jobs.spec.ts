import { LOCALE_ID } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { ApiError } from '../../api/problem';
import { EncryptionApi, EncryptionStatus } from '../../api/system-api';
import { JobsApi } from '../../api/jobs-api';
import { FakeEncryptionApi } from '../../api/testing/fakes';
import { FakeJobsApi, sampleJob } from '../../api/testing/fakes-catalog';
import { applyFilters, button, chipTexts, expectAccessible, openFilters, renderScreen, settle, text, type } from '../../testing/screen';
import { formatCount } from '../../shared/format-count';
import { JobProgress, jobProgressText } from '../../shared/job-progress';
import { JobsPage } from './jobs-page';
import { SystemStatus } from './system-status';
import { ringGaps, rotationStep } from './system-status-model';
import { SystemRefresh } from './system-refresh';

const RING: EncryptionStatus = {
  answeredBy: 'quader-api-0',
  activeKeyId: '2026-10',
  keys: [
    { id: '2026-10', active: true, sealedValues: 14, canary: 'ok' },
    { id: '2026-04', active: false, sealedValues: 3, canary: 'ok' },
  ],
  replicas: [
    {
      name: 'quader-api-0',
      role: 'api',
      activeKeyId: '2026-10',
      keyIds: ['2026-04', '2026-10'],
    },
    {
      name: 'quader-packages-0',
      role: 'packages',
      activeKeyId: '2026-04',
      keyIds: ['2026-04'],
    },
    {
      name: 'quader-worker-0',
      role: 'worker',
      activeKeyId: '2026-10',
      keyIds: ['2026-04', '2026-10'],
    },
  ],
  ringsCompatible: false,
  lastReencryption: { jobId: 'j1', state: 'succeeded', finishedAt: '2026-09-01T10:00:00Z' },
};

const UNTIL = '2026-10-02T08:13:59Z';

describe('Stored-secret keys card (E1.9)', () => {
  it('R-UI-038 the card shows the same ring state the API reports, including the replica whose ring lacks a key', async () => {
    const { root } = await renderScreen(SystemStatus, {
      setup: (get) => ((get(EncryptionApi) as FakeEncryptionApi).statusResult = RING),
    });
    const card = root.querySelector('section[aria-labelledby="card-keys"]')!;
    const t = text(card);
    expect(t).toContain('Key rings are not compatible');
    expect(t).toContain('Canary (reported by quader-api-0)');
    expect(t).toContain('quader-packages-0');
    expect(t).toContain('Lacks 2026-10');
    expect(t).toContain('Next step: give every replica the key files it lacks');
    expect(t).toContain('Last re-encryption');
    const rows = [...card.querySelectorAll('tbody tr')].map((r) => text(r));
    expect(rows.find((r) => r.startsWith('quader-worker-0'))).toContain('Complete');
    await expectAccessible(root);
  });

  it('R-UI-038 ringGaps names what each replica lacks, from the active IDs and the IDs that still seal values', () => {
    expect(ringGaps(RING)).toEqual([{ replica: 'quader-packages-0', role: 'packages', missing: ['2026-10'] }]);
    expect(
      ringGaps({
        ...RING,
        replicas: RING.replicas.map((r) => ({ ...r, keyIds: ['2026-04', '2026-10'] })),
      }),
    ).toEqual([]);
  });

  it('R-UI-038 the next rotation step follows the state: equalise the rings, re-encrypt, then remove the old key file', () => {
    expect(rotationStep(RING).kind).toBe('incompatible');
    expect(rotationStep({ ...RING, ringsCompatible: true })).toEqual({
      kind: 'reencrypt',
      keyIds: ['2026-04'],
    });
    const drained = {
      ...RING,
      ringsCompatible: true,
      keys: RING.keys.map((k) => ({ ...k, sealedValues: k.active ? 14 : 0 })),
    };
    expect(rotationStep(drained)).toEqual({ kind: 'remove', keyIds: ['2026-04'] });
    expect(rotationStep({ ...drained, keys: [drained.keys[0]!] }).kind).toBe('none');
    const signed = { ...drained, keys: drained.keys.map((k) => ({ ...k, journalEntriesUntil: UNTIL })) };
    expect(rotationStep(signed)).toEqual({ kind: 'keep', keyIds: ['2026-04'] });
  });

  it('R-UI-038 a retired key that signed journal entries is not offered for removal: the card says until when a restore needs it', async () => {
    const { root } = await renderScreen(SystemStatus, {
      setup: (get) =>
        ((get(EncryptionApi) as FakeEncryptionApi).statusResult = {
          ...RING,
          ringsCompatible: true,
          keys: RING.keys.map((k) => ({ ...k, sealedValues: k.active ? 14 : 0, journalEntriesUntil: UNTIL })),
        }),
    });
    const card = root.querySelector('section[aria-labelledby="card-keys"]')!;
    expect(card.querySelector(`td time[datetime="${UNTIL}"]`)).toBeTruthy();
    expect(text(card)).toContain('Needed for a restore to a point in time before');
    expect(text(card)).not.toContain('its key file can be removed.');
    await expectAccessible(root);
  });

  it('R-UI-038 beside a retired key a restore still needs, the next step names the key file that can be removed', async () => {
    const { root } = await renderScreen(SystemStatus, {
      setup: (get) =>
        ((get(EncryptionApi) as FakeEncryptionApi).statusResult = {
          ...RING,
          ringsCompatible: true,
          keys: [
            RING.keys[0]!,
            { id: '2026-04', active: false, sealedValues: 0, canary: 'ok', journalEntriesUntil: UNTIL },
            { id: '2025-10', active: false, sealedValues: 0, canary: 'ok' },
          ],
        }),
    });
    const step = text(root.querySelector('section[aria-labelledby="card-keys"]')!).match(/Next step: [^.]*\./)?.[0];
    expect(step).toContain('the key file of 2025-10 can be removed from every replica');
    expect(step).not.toContain('2026-04');
  });

  it('R-UI-038 after "Re-encrypt now" the card follows the job', async () => {
    const { root, fixture, get } = await renderScreen(SystemStatus, {
      setup: (get) => {
        const enc = get(EncryptionApi) as FakeEncryptionApi;
        enc.statusResult = { ...RING, ringsCompatible: true };
        const jobs = get(JobsApi) as FakeJobsApi;
        jobs.jobList.push(
          sampleJob({ id: 'job-1', kind: 'secrets-reencrypt', state: 'running', result: null }),
        );
      },
    });
    button(root, 'Re-encrypt now').click();
    await settle(fixture, 10);
    expect((get(EncryptionApi) as FakeEncryptionApi).reencryptKeys).toHaveLength(1);
    expect(root.querySelector('quader-job-progress')).toBeTruthy();
  });
});

describe('Scheduled tasks and recent jobs on the status screen', () => {
  it('R-UI-038 lists the tasks with schedule, next run and last outcome, and the recent jobs, and passes the accessibility check', async () => {
    const { root } = await renderScreen(SystemStatus);
    const tasks = root.querySelector('section[aria-labelledby="card-tasks"]')!;
    expect(text(tasks)).toContain('0 3 * * *');
    expect(text(tasks)).toContain('manual only');
    expect(text(tasks)).toContain('succeeded');
    const jobs = root.querySelector('section[aria-labelledby="card-jobs"]')!;
    expect(text(jobs)).toContain('gc-full');
    expect(text(jobs)).toContain('3/10 items');
    await expectAccessible(root);
  });

  it('R-UI-038 R-UI-042 R-UI-163 "Run now", the row\'s quiet word, sends one run with an Idempotency-Key and follows the job', async () => {
    const { root, fixture, get } = await renderScreen(SystemStatus, {
      setup: (get) =>
        (get(JobsApi) as FakeJobsApi).jobList.push(
          sampleJob({ id: 'job-run-1', kind: 'gc', state: 'queued', result: null }),
        ),
    });
    const jobs = get(JobsApi) as FakeJobsApi;
    const run = button(root.querySelector('section[aria-labelledby="card-tasks"]')!, 'Run now');
    expect(run.classList).toContain('btn-tertiary');
    // The row's action cell, which every list places at the row's end and a stacked card's corner (Q-UI-2369).
    expect(run.closest('td')?.classList).toContain('actions');
    run.click();
    run.click();
    await settle(fixture, 10);
    expect(jobs.runs).toHaveLength(1);
    expect(jobs.runs[0]?.key).toBeTruthy();
    // The run's progress stands under the last run, not in the action cell.
    const progress = root.querySelector('section[aria-labelledby="card-tasks"] quader-job-progress');
    expect(progress).toBeTruthy();
    expect(progress?.closest('td')?.classList).not.toContain('actions');
  });

  it('R-UI-038 a run that is refused shows the reason and offers the next click as a new run', async () => {
    const { root, fixture, get } = await renderScreen(SystemStatus, {
      setup: (get) =>
        ((get(JobsApi) as FakeJobsApi).runError = new ApiError(
          409,
          { code: 'key_ring_incompatible', detail: 'x' },
          null,
        )),
    });
    button(root.querySelector('section[aria-labelledby="card-tasks"]')!, 'Run now').click();
    await settle(fixture, 10);
    expect(text(root)).toContain('do not hold the same key IDs');
    expect((get(JobsApi) as FakeJobsApi).runs).toHaveLength(1);
  });

  it('R-UI-038 "Run now" is offered only to a caller who holds settings:write', async () => {
    const { root } = await renderScreen(SystemStatus, { capabilities: ['settings:read'] });
    expect(root.querySelector('section[aria-labelledby="card-tasks"]')?.textContent).not.toContain(
      'Run now',
    );
  });

  it('R-UI-038 "Cancel" is offered only for queued and running jobs', async () => {
    const { root, fixture, get } = await renderScreen(SystemStatus);
    const card = root.querySelector('section[aria-labelledby="card-jobs"]')!;
    const cancels = [...card.querySelectorAll('button')].filter(
      (b) => b.textContent?.trim() === 'Cancel',
    );
    expect(cancels).toHaveLength(1);
    cancels[0]!.click();
    await settle(fixture);
    expect((get(JobsApi) as FakeJobsApi).cancelled).toEqual([
      '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d12',
    ]);
  });

  it('R-UI-038 a failing task list shows its own error and leaves the rest of the screen alone', async () => {
    const { root } = await renderScreen(SystemStatus, {
      setup: (get) =>
        ((get(JobsApi) as FakeJobsApi).tasks = () =>
          Promise.reject(new ApiError(403, { code: 'forbidden' }, null))),
    });
    expect(text(root.querySelector('section[aria-labelledby="card-tasks"]')!)).toContain(
      'You do not have the permission',
    );
    expect(text(root)).toContain('Installation');
  });
});

describe('Jobs screen', () => {
  async function open(inputs: Record<string, unknown> = {}, setup?: (jobs: FakeJobsApi) => void) {
    const rendered = await renderScreen(JobsPage, {
      inputs,
      setup: (get) => {
        vi.spyOn(get(Router), 'navigate').mockResolvedValue(true);
        setup?.(get(JobsApi) as FakeJobsApi);
      },
    });
    return {
      ...rendered,
      jobs: rendered.get(JobsApi) as FakeJobsApi,
      router: rendered.get(Router),
    };
  }

  it('R-UI-038 lists the jobs with state, progress and result and passes the accessibility check', async () => {
    const { root } = await open();
    const t = text(root);
    expect(t).toContain('gc-full');
    expect(t).toContain('deleted: 2');
    await expectAccessible(root);
  });

  it('R-UI-038 R-UI-214 a failed job says why in words, the attempt it failed in, and the detail under Technical detail, and passes the accessibility check', async () => {
    const detail = 'the archive is not a valid zip archive: entry "MAL-2026-16369.json" is larger than the limit';
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [
        sampleJob({
          kind: 'vuln-sync-osv',
          state: 'failed',
          attempt: 2,
          maxAttempts: 3,
          result: null,
          error: { code: 'job_failed', detail, attempt: 2 },
        }),
      ];
    });
    const cell = root.querySelector('tbody tr td:nth-child(6)')!;
    expect(text(cell)).toContain('The attempt failed.');
    expect(text(cell)).toContain('Attempt 2 of 3');
    const raw = cell.querySelector('quader-technical-details [data-testid="technical-details"]')!;
    expect(text(raw)).toBe(`${detail} job_failed`);
    expect(raw.getAttribute('lang')).toBe('en');
    expect(raw.getAttribute('translate')).toBe('no');
    await expectAccessible(root);
  });

  it('R-UI-146 a running job without a result yet shows the dash in Result, not an empty cell', async () => {
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [sampleJob({ kind: 'gc', state: 'running', result: null, error: null })];
    });
    const cell = root.querySelector('tbody tr td:nth-child(6)')!;
    expect(cell.querySelector('quader-no-value')).not.toBeNull();
  });

  it('R-UI-038 a job queued again after a failed attempt shows the attempt of its error, not its own', async () => {
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [
        sampleJob({
          state: 'queued',
          attempt: 3,
          maxAttempts: 5,
          result: null,
          error: { code: 'job_timeout', detail: 'the job ran past its timeout', attempt: 2 },
        }),
      ];
    });
    expect(text(root)).toContain('Attempt 2 of 5');
    expect(text(root)).not.toContain('Attempt 3 of 5');
  });

  it('R-UI-038 R-ARCH-016 a job that waits for the object store says for what, how often it was tried and since when, and names no attempt', async () => {
    const waiting = (reason: 'store_full' | 'store_unavailable', tries: number) =>
      sampleJob({
        id: `01933b2a-7c41-7d1e-9a52-3f0e4b8c2d2${tries}`,
        kind: 'deb-index',
        state: 'queued',
        attempt: 0,
        maxAttempts: 5,
        result: null,
        error: { code: 'waiting_for_store', reason, detail: 'quota_exceeded: full', since: '2027-01-02T05:06:07Z', tries },
      });
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [waiting('store_full', 6), waiting('store_unavailable', 1)];
    });
    const [full, down] = [...root.querySelectorAll('tbody tr td:nth-child(6)')].map(text);
    expect(full).toMatch(/^Waiting for the object store: it is full\. ?Tried 6 times since .*2027/);
    expect(down).toMatch(/^Waiting for the object store: it does not answer\. ?Tried once since .*2027/);
    expect(text(root)).not.toContain('Attempt');
    expect(text(root.querySelector('quader-technical-details [data-testid="technical-details"]')!)).toBe('quota_exceeded: full waiting_for_store');
  });

  it('R-UI-038 R-UI-214 an error without a detail says it in words and folds nothing', async () => {
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [sampleJob({ state: 'cancelled', result: null, error: { code: 'cancelled' } })];
    });
    const cell = root.querySelector('tbody tr td:nth-child(6)')!;
    expect(text(cell)).toBe('The job was cancelled.');
    expect(cell.querySelector('quader-technical-details')).toBeNull();
  });

  it('R-UI-038 the result of a job whose result holds a list shows the length of the list', async () => {
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [sampleJob({ kind: 'vuln-sync-osv', result: { ecosystems: [{ ecosystem: 'npm' }, { ecosystem: 'NuGet' }] } })];
    });
    expect(text(root)).toContain('ecosystems: 2');
  });

  it('R-UI-038 R-UI-145 a state is a badge, its icon and its word with a capital in one element, and the kind and the replica are not let break', async () => {
    const { root } = await open({}, (jobs) => {
      jobs.jobList = [sampleJob({ kind: 'gc-full', state: 'succeeded', replica: 'ms2022.local-39645' })];
    });
    const row = root.querySelector('tbody tr')!;
    const state = row.querySelector('td:nth-child(2) > span.ok')!;
    expect(state.firstElementChild!.classList).toContain('material-icons');
    expect(state.textContent!.replace(state.firstElementChild!.textContent!, '').trim()).toBe('Succeeded');
    // The row's header is an identifier (translate="no"), which the shared table keeps on one line; the replica is a td with
    // translate="no" and without .wrap, which it keeps whole too (_list-screens.scss).
    expect(row.querySelector('th[scope="row"]')!.getAttribute('translate')).toBe('no');
    const replica = row.querySelector<HTMLElement>('td:nth-child(5)')!;
    expect(replica.getAttribute('translate')).toBe('no');
    expect(replica.classList.contains('wrap')).toBe(false);
    expect(text(replica)).toBe('ms2022.local-39645');
  });

  it('R-UI-038 R-UI-146 the filters are the head of every list: Filters, the drawer and the chips; no form of its own', async () => {
    const { root, fixture, router } = await open({ kind: 'gc,gc-full', state: ['failed'] });
    expect(root.querySelector('quader-list-head')).toBeTruthy();
    expect(root.querySelector('form.toolbar')).toBeNull();
    expect(chipTexts(root)).toEqual(['Kind: gc, gc-full', 'State: Failed']);
    const drawer = await openFilters(fixture, root);
    const kind = drawer.querySelector<HTMLInputElement>('#j-kind')!;
    expect(kind.value).toBe('gc, gc-full');
    type(kind, 'gc');
    await settle(fixture);
    await applyFilters(fixture);
    const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
    expect(extras.queryParams).toEqual({ kind: 'gc', state: ['failed'] });
    root.querySelector<HTMLButtonElement>('.list-filters .chip button')!.click();
    await settle(fixture);
    expect((router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)![1].queryParams).toEqual({ kind: null });
  });

  it('R-UI-038 filters by kind and state reach the API', async () => {
    const { jobs, root } = await open({ kind: 'gc,gc-full', state: ['running', 'cancelling'] });
    expect(jobs.filterCalls.at(-1)).toEqual({
      kind: ['gc', 'gc-full'],
      state: ['running', 'cancelling'],
    });
    expect(text(root)).toContain('gc-full');
    expect(root.querySelectorAll('tbody tr')).toHaveLength(1);
  });

  it('R-UI-038 cancelling a running job lists it as cancelling under that state filter until it stops', async () => {
    const { root, fixture, jobs } = await open();
    const cancel = [...root.querySelectorAll('button')].find(
      (b) => b.textContent?.trim() === 'Cancel',
    )!;
    cancel.click();
    await settle(fixture);
    expect(jobs.cancelled).toHaveLength(1);
    expect(text(root)).toContain('Cancelling');
    expect(root.querySelectorAll('tbody button')).toHaveLength(0);

    const filtered = await open(
      { state: 'cancelling' },
      (j) => (j.jobList[1] = { ...j.jobList[1]!, state: 'cancelling' }),
    );
    expect(filtered.root.querySelectorAll('tbody tr')).toHaveLength(1);
    expect(text(filtered.root.querySelector('tbody')!)).toContain('Cancelling');
  });

  it('R-UI-038 the empty result and a failing list are explained and pass the accessibility check', async () => {
    const empty = await open({ kind: 'nothing' });
    expect(text(empty.root)).toContain('No job matches.');
    await expectAccessible(empty.root);
    const none = await open({}, (j) => (j.jobList = []));
    expect(text(none.root)).toContain('There is no job yet.');

    const failing = await open(
      {},
      (j) =>
        (j.jobs = () => () => Promise.reject(new ApiError(503, { code: 'unavailable' }, null))),
    );
    expect(text(failing.root)).toContain('temporarily unavailable');
    await expectAccessible(failing.root);
  });

  it('R-UI-038 R-UI-164 R-UI-213 the jobs are read again in place every 5 s while one runs, every 30 s while none does, and not while paused (WCAG 2.2.2)', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      let reads = 0;
      const { root, fixture, jobs } = await open({}, (j) => {
        // Each page is read from the jobs as they are now, as the server answers.
        const list = j.jobs.bind(j);
        j.jobs = (filters) => (cursor, limit) => {
          reads++;
          return list(filters)(cursor, limit);
        };
      });
      const rows = root.querySelectorAll('tbody tr');
      const calls = reads;
      vi.advanceTimersByTime(5_000);
      await settle(fixture);
      expect(reads).toBe(calls + 1);
      // In place: the same rows.
      expect(root.querySelectorAll('tbody tr')[0]).toBe(rows[0]);
      // The control is the page's header's (system-page.spec.ts); the tab has none of its own.
      expect(root.querySelector('button[aria-pressed]')).toBeNull();
      TestBed.inject(SystemRefresh).togglePause();
      await settle(fixture);
      vi.advanceTimersByTime(30_000);
      await settle(fixture);
      expect(reads).toBe(calls + 1);

      // Nothing runs any more: the next read comes after 30 s, not 5 s.
      jobs.jobList = jobs.jobList.map((j) => ({ ...j, state: 'succeeded' as const }));
      TestBed.inject(SystemRefresh).togglePause();
      await settle(fixture);
      expect(reads).toBe(calls + 2);
      vi.advanceTimersByTime(5_000);
      await settle(fixture);
      expect(reads).toBe(calls + 2);
      vi.advanceTimersByTime(25_000);
      await settle(fixture);
      expect(reads).toBe(calls + 3);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('Job progress', () => {
  it('R-API-015 says the unit a job counts in words, in the singular for one, and the counts beside it', () => {
    expect(jobProgressText({ done: 3, total: 10, unit: 'items' }, 'en-US')).toBe('3/10\u00a0items');
    expect(jobProgressText({ done: 0, total: 1, unit: 'versions' }, 'en-US')).toBe('0/1\u00a0version');
    expect(jobProgressText({ done: 120, total: 120, unit: 'packages' }, 'en-US')).toBe('120/120\u00a0packages');
    expect(jobProgressText({ done: 1, total: null, unit: 'manifests' }, 'en-US')).toBe('1\u00a0manifest');
    expect(jobProgressText({ done: 5, total: null, unit: 'records' }, 'en-US')).toBe('5\u00a0records');
    expect(jobProgressText({ done: 2, total: 4, unit: 'steps' }, 'en-US')).toBe('2/4\u00a0steps');
    expect(jobProgressText({ done: 2, total: 4, unit: null }, 'en-US')).toBe('2/4');
  });

  it('R-API-015 groups the counts as the reader\'s language does, in English and in German', () => {
    expect(jobProgressText({ done: 1240, total: 3000, unit: 'items' }, 'en-US')).toBe('1,240/3,000\u00a0items');
    expect(jobProgressText({ done: 1240, total: 3000, unit: 'items' }, 'de')).toBe('1.240/3.000\u00a0items');
    expect(jobProgressText({ done: 12500, total: null, unit: null }, 'de')).toBe('12.500');
    expect(formatCount(999, 'de')).toBe('999');
  });

  it('R-UI-042 the progress line and its announcement group the counts by the page\'s locale', async () => {
    const { fixture } = await renderScreen(JobProgress, {
      inputs: { jobId: 'j-1', label: 'Re-encryption' },
      providers: [{ provide: LOCALE_ID, useValue: 'de' }],
      setup: (get) => {
        (get(JobsApi) as FakeJobsApi).jobList = [
          sampleJob({ id: 'j-1', state: 'running', progress: { done: 1240, total: 3000, unit: 'items' }, result: null }),
        ];
      },
    });
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    expect(root.querySelector('.counts')?.textContent).toBe('1.240/3.000\u00a0items');
    expect(root.querySelector('[role="status"]')?.textContent).toContain('1.240 of 3.000');
    fixture.destroy();
  });

  it('R-UI-042 polls a job until it ends, shows progress and announces at most every 10 seconds', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      const { fixture, get } = await renderScreen(JobProgress, {
        inputs: { jobId: 'j-1', intervalMs: 1000 },
        setup: (get) => {
          (get(JobsApi) as FakeJobsApi).jobList = [
            sampleJob({
              id: 'j-1',
              state: 'running',
              progress: { done: 1, total: 4, unit: 'items' },
              result: null,
            }),
          ];
        },
      });
      const jobs = get(JobsApi) as FakeJobsApi;
      await settle(fixture);
      const root = fixture.nativeElement as HTMLElement;
      expect(root.querySelector('progress')?.getAttribute('value')).toBe('1');
      const first = root.querySelector('[role="status"]')?.textContent;
      expect(first).toContain('1 of 4');

      jobs.jobList[0] = { ...jobs.jobList[0]!, progress: { done: 2, total: 4, unit: 'items' } };
      vi.advanceTimersByTime(1000);
      await settle(fixture);
      expect(root.querySelector('progress')?.getAttribute('value')).toBe('2');
      expect(root.querySelector('[role="status"]')?.textContent).toBe(first);

      jobs.jobList[0] = {
        ...jobs.jobList[0]!,
        state: 'succeeded',
        progress: { done: 4, total: 4, unit: 'items' },
      };
      vi.advanceTimersByTime(1000);
      await settle(fixture);
      expect(root.querySelector('[role="status"]')?.textContent).toContain('succeeded');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-213 a running job is not polled while the window is hidden, and is read at once when it is seen again', async () => {
    const setVisibility = (state: 'visible' | 'hidden'): void => {
      Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state });
      document.dispatchEvent(new Event('visibilitychange'));
    };
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      const { fixture, get } = await renderScreen(JobProgress, {
        inputs: { jobId: 'j-1', intervalMs: 1000 },
        setup: (get) => {
          (get(JobsApi) as FakeJobsApi).jobList = [sampleJob({ id: 'j-1', state: 'running', result: null })];
        },
      });
      const jobs = get(JobsApi) as FakeJobsApi;
      const reads = vi.spyOn(jobs, 'job');
      await settle(fixture);
      vi.advanceTimersByTime(1000);
      await settle(fixture);
      const seen = reads.mock.calls.length;
      expect(seen).toBeGreaterThan(0);

      setVisibility('hidden');
      await settle(fixture);
      vi.advanceTimersByTime(30_000);
      await settle(fixture);
      // The poll that came due while the window was hidden waits for it to be seen; none is sent meanwhile.
      expect(reads.mock.calls.length).toBe(seen);
      const hidden = seen;

      setVisibility('visible');
      await settle(fixture);
      expect(reads.mock.calls.length).toBe(hidden + 1);
      vi.advanceTimersByTime(1000);
      await settle(fixture);
      expect(reads.mock.calls.length).toBe(hidden + 2);
    } finally {
      setVisibility('visible');
      vi.useRealTimers();
    }
  });
});
