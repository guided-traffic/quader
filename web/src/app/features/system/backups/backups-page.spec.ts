import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { BackupsApi, HttpBackupsApi } from '../../../api/backups-api';
import { ApiError } from '../../../api/problem';
import {
  FakeBackupsApi,
  RUN_ACTIVE,
  RUN_FAILED,
  SIGNING_KEY,
  VERIFICATION_FAILED,
  VERIFICATION_FINDINGS,
  sampleFinding,
  sampleRun,
  sampleSummary,
  sampleVerification,
} from '../../../api/testing/fakes-backups';
import { problemInterceptor } from '../../../core/http/interceptors';
import { describeBackupProblem } from '../../../core/http/problem-messages-backup';
import { SessionStore } from '../../../core/session-store';
import { Router } from '@angular/router';
import { applyFilters, button, chipTexts, expectAccessible, helpSigns, openFilters, renderScreen, settle, text, type } from '../../../testing/screen';
import { REFRESH_INTERVAL_MS } from '../system-status';
import { BackupsPage } from './backups-page';
import { JOB_NAME_MAX, manualRunCommand, stateView, verificationView } from './backups-model';
import { durationText } from '../../../shared/duration-text';
import { SystemRefresh } from '../system-refresh';

function fake(get: <A>(token: abstract new (...args: never[]) => A) => A): FakeBackupsApi {
  return get(BackupsApi) as FakeBackupsApi;
}

describe('The backups screen: status (R-UI-048)', () => {
  afterEach(() => vi.useRealTimers());

  it('R-UI-048 shows the last success with its age, the expected interval and no overdue mark', async () => {
    const { root } = await renderScreen(BackupsPage);
    const card = root.querySelector('section[aria-labelledby="bk-status"]')!;
    expect(text(card)).toContain('Last success');
    expect(text(card)).toMatch(/ago|yesterday|last /); // a fixed date: the relative words move with the calendar
    expect(text(card)).toContain('Expected interval1 d');
    expect(text(card)).not.toContain('Overdue');
    expect(text(card)).not.toContain('Last failure');
  });

  it('R-UI-048 marks a last success older than the rule allows as overdue', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) => (fake(get).summaryResult = sampleSummary({ overdue: true })),
    });
    expect(text(root.querySelector('section[aria-labelledby="bk-status"]')!)).toContain('Overdue');
  });

  it('R-UI-048 says "No backup yet" as a warning when no run has succeeded', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).summaryResult = sampleSummary({
          lastSuccessAt: null,
          overdue: null,
          storedBackups: null,
          retention: null,
          target: null,
        })),
    });
    const badge = root.querySelector('section[aria-labelledby="bk-status"] .badge.warn')!;
    expect(text(badge)).toBe('warningNo backup yet');
    expect(text(root.querySelector('section[aria-labelledby="bk-stored"]')!)).toContain(
      'No run has listed the target yet.',
    );
  });

  it('R-UI-048 R-UI-042 shows the last failure with the translated code', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).summaryResult = sampleSummary({
          lastFailure: { runId: RUN_FAILED, at: '2026-10-28T02:10:00Z', code: 'pool_damaged' },
        })),
    });
    const t = text(root.querySelector('section[aria-labelledby="bk-status"]')!);
    expect(t).toContain('Last failure');
    expect(t).toContain('A blob of an earlier backup is missing in the target. Run quader backup verify.');
    expect(t).toContain('pool_damaged');
  });

  it('R-UI-048 shows the phase and the growing blob count of a run in progress, and refreshes without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const running = sampleRun({
      id: RUN_ACTIVE,
      state: 'copying',
      finishedAt: null,
      result: null,
      progress: { phase: 'copying', tablesDone: 41, tablesTotal: 58, blobsToCopy: 1204, blobsCopied: 830, bytesCopied: 1_048_576 },
    });
    const { root, fixture, get } = await renderScreen(BackupsPage, {
      setup: (get) => {
        const api = fake(get);
        api.runList = [running, ...api.runList];
        api.summaryResult = sampleSummary({
          active: { id: RUN_ACTIVE, operation: 'create', state: 'copying', startedAt: running.startedAt, leaseExpired: false },
        });
      },
    });
    const card = root.querySelector('section[aria-labelledby="bk-active"]')!;
    expect(text(card)).toContain('Copying');
    expect(text(card)).toContain('Phasecopying');
    expect(text(card)).toContain('Tables exported41 / 58');
    expect(text(card)).toContain('830 / 1204');
    expect(text(card)).toContain('1.0 MiB');
    expect(text(card)).toContain(running.pod);

    const api = fake(get);
    api.runList[0] = { ...running, progress: { ...running.progress, blobsCopied: 900 } };
    vi.advanceTimersByTime(REFRESH_INTERVAL_MS);
    await settle(fixture, 10);
    expect(text(root.querySelector('section[aria-labelledby="bk-active"]')!)).toContain('900 / 1204');
  });

  it('R-UI-048 shows a run whose lease has passed as stopped, with what happens next', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) => {
        const api = fake(get);
        api.runList = [sampleRun({ id: RUN_ACTIVE, state: 'copying', leaseExpired: true, finishedAt: null, result: null })];
        api.summaryResult = sampleSummary({
          active: { id: RUN_ACTIVE, operation: 'create', state: 'copying', startedAt: '2026-10-28T02:00:04Z', leaseExpired: true },
        });
      },
    });
    const card = root.querySelector('section[aria-labelledby="bk-active"]')!;
    expect(text(card)).toContain('Stopped');
    expect(text(card)).toContain('Stopped without finishing; the next run marks it abandoned.');
    expect(card.querySelector('.badge.warn')).toBeTruthy();
  });

  it('R-UI-048 R-UI-164 the page\'s pause stops the automatic refresh and its Refresh now reloads the tab', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const { root, fixture, get } = await renderScreen(BackupsPage);
    const api = fake(get);
    const before = api.summaryCalls;
    // The controls are the page's header's (system-page.spec.ts); the tab has none of its own.
    expect(root.querySelector('button[aria-pressed]')).toBeNull();
    const refresh = get(SystemRefresh);
    refresh.togglePause();
    await settle(fixture);
    vi.advanceTimersByTime(REFRESH_INTERVAL_MS * 3);
    await settle(fixture);
    expect(api.summaryCalls).toBe(before);
    refresh.now();
    await settle(fixture);
    expect(api.summaryCalls).toBe(before + 1);
  });

  it('R-UI-048 shows a failed load with its translated message', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) => (fake(get).failure = new ApiError(403, { code: 'forbidden', requestId: 'r1' }, 'r1')),
    });
    expect(text(root.querySelector('[role="alert"]')!)).toContain('You do not have the permission for this.');
  });
});

describe('The backups screen: runs (R-UI-048)', () => {
  it('R-UI-048 lists the runs with start, operation, pod, state, backup ID, duration, database size and warnings', async () => {
    const { root } = await renderScreen(BackupsPage);
    const rows = [...root.querySelectorAll('section[aria-labelledby="bk-runs"] tbody tr')].map((r) => text(r));
    expect(rows).toHaveLength(2);
    expect(rows[0]).toContain('Create');
    expect(rows[0]).toContain('quader-backup-29885880-x7k2q');
    expect(rows[0]).toContain('Completed');
    expect(rows[0]).toContain('20261027T020000Z-1c9e');
    expect(rows[0]).toContain('47 min');
    expect(rows[0]).toContain('175.0 MiB');
    expect(rows[0]).toContain('1204');
  });

  it('R-UI-048 shows an interrupted run as interrupted with its explanation, not as a failure', async () => {
    const { root } = await renderScreen(BackupsPage);
    const row = [...root.querySelectorAll('section[aria-labelledby="bk-runs"] tbody tr')].find((r) =>
      text(r).includes('Interrupted'),
    )!;
    expect(text(row)).toContain('Interrupted by a drain or eviction; the Job retries it.');
    expect(row.querySelector('.badge.bad')).toBeNull();
    expect(root.querySelector('section[aria-labelledby="bk-status"] .badge.bad')).toBeNull();
    expect(stateView('interrupted', false).tone).toBe('');
  });

  it('R-UI-048 uses green only for a run that ended well', () => {
    const tones = ['starting', 'snapshot', 'copying', 'finalizing', 'pruning', 'completed', 'completed_with_warnings', 'failed', 'interrupted', 'abandoned']
      .filter((s) => stateView(s, false).tone === 'ok');
    expect(tones).toEqual(['completed']);
    expect(stateView('copying', true).tone).toBe('warn');
  });

  it('R-UI-048 R-UI-146 filters by operation and state through the query parameters, shown as chips beside Filters', async () => {
    const { root, get, fixture } = await renderScreen(BackupsPage, { inputs: { operation: 'create', state: 'interrupted' } });
    const api = fake(get);
    expect(api.filterCalls.at(-1)).toEqual({ operation: 'create', state: 'interrupted' });
    const runs = root.querySelector('section[aria-labelledby="bk-runs"]')!;
    expect(runs.querySelectorAll('tbody tr')).toHaveLength(1);
    // The head of every list: no form of its own and no Search button, the filters that are set as chips (Q-UI-420).
    expect(runs.querySelector('quader-list-head')).toBeTruthy();
    expect(runs.querySelector('form')).toBeNull();
    expect(chipTexts(runs)).toHaveLength(2);
    expect(chipTexts(runs)[0]).toContain('Operation');
    expect(chipTexts(runs)[1]).toContain('State');
    const drawer = await openFilters(fixture, runs);
    const selects = [...drawer.querySelectorAll<HTMLSelectElement>('select')];
    expect(selects.map((s) => s.value)).toEqual(['create', 'interrupted']);
  });

  it('R-UI-048 R-UI-146 Apply filters puts the drawer\'s values into the address, and a chip removes its filter alone', async () => {
    const { root, get, fixture } = await renderScreen(BackupsPage, {
      inputs: { operation: 'create' },
      setup: (g) => vi.spyOn(g(Router), 'navigate').mockResolvedValue(true),
    });
    const navigate = get(Router).navigate as ReturnType<typeof vi.fn>;
    const drawer = await openFilters(fixture, root);
    type(drawer.querySelectorAll<HTMLSelectElement>('select')[1]!, 'failed');
    await settle(fixture);
    await applyFilters(fixture);
    expect(navigate.mock.calls.at(-1)![1]).toMatchObject({ queryParams: { operation: 'create', state: 'failed' }, queryParamsHandling: 'merge' });
    root.querySelector<HTMLButtonElement>('.list-filters .chip button')!.click();
    await settle(fixture);
    expect(navigate.mock.calls.at(-1)![1]).toMatchObject({ queryParams: { operation: null } });
  });

  it('R-UI-048 ignores a filter value that is not a state of the API', async () => {
    const { get } = await renderScreen(BackupsPage, { inputs: { state: 'nonsense' } });
    expect(fake(get).filterCalls.at(-1)).toEqual({ operation: '', state: '' });
  });

  it('R-UI-048 says so when no run matches, and loads more pages on request', async () => {
    const many = Array.from({ length: 30 }, (_, i) => sampleRun({ id: `0193aaaa-0000-7000-8000-${String(i).padStart(12, '0')}` }));
    const { root, fixture } = await renderScreen(BackupsPage, { setup: (get) => (fake(get).runList = many) });
    expect(root.querySelectorAll('section[aria-labelledby="bk-runs"] tbody tr')).toHaveLength(25);
    button(root, 'Load more').click();
    await settle(fixture);
    expect(root.querySelectorAll('section[aria-labelledby="bk-runs"] tbody tr')).toHaveLength(30);

    const empty = await renderScreen(BackupsPage, { setup: (get) => (fake(get).runList = []) });
    expect(text(empty.root)).toContain('There is no backup run yet.');
    const none = await renderScreen(BackupsPage, { inputs: { state: 'failed' }, setup: (get) => (fake(get).runList = []) });
    expect(text(none.root)).toContain('No backup run matches.');
  });

  it('R-UI-048 R-UI-042 the detail panel shows the translated error code and the result', async () => {
    const { root, fixture } = await renderScreen(BackupsPage, {
      setup: (get) => {
        const api = fake(get);
        api.runList = [
          sampleRun({ id: RUN_FAILED, state: 'failed', result: null, error: { code: 'foreign_target' } }),
          sampleRun({ result: { backupId: '20261027T020000Z-1c9e', warnings: ['pool sweep stopped at a foreign key'] } }),
        ];
      },
    });
    const rows = root.querySelectorAll('section[aria-labelledby="bk-runs"] tbody tr');
    (rows[0]!.querySelector('button') as HTMLButtonElement).click();
    await settle(fixture, 10);
    let detail = text(root.querySelector('section[aria-labelledby="bk-detail"]')!);
    expect(detail).toContain('The target belongs to another installation or incarnation.');
    expect(detail).toContain('foreign_target');
    expect(detail).toContain('The run has no result yet.');

    (rows[1]!.querySelector('button') as HTMLButtonElement).click();
    await settle(fixture, 10);
    detail = text(root.querySelector('section[aria-labelledby="bk-detail"]')!);
    expect(detail).toContain('pool sweep stopped at a foreign key');
    expect(detail).toContain('"backupId": "20261027T020000Z-1c9e"');

    button(root.querySelector('section[aria-labelledby="bk-detail"]')!, 'Close').click();
    await settle(fixture);
    expect(root.querySelector('section[aria-labelledby="bk-detail"]')).toBeNull();
  });
});

describe('The backups screen: stored backups, the manual command and a restore (R-UI-048)', () => {
  it('R-UI-048 lists the stored backups headed with the recording run, the target, the retention and the interval', async () => {
    const { root } = await renderScreen(BackupsPage);
    const card = root.querySelector('section[aria-labelledby="bk-stored"]')!;
    const t = text(card);
    expect(t).toContain('As recorded by run 01933a1b-8c22-7e41-b0f3-2a6d9e4c7b10 at');
    expect(t).toContain('quader backup list');
    // The two sentences are two messages: a space stands between them.
    expect(t).toMatch(/\. Backups written or removed outside Quader/);
    expect(t).toContain('20261027T020000Z-1c9e');
    expect(t).toContain('0.4.0');
    expect(t).toContain('42');
    expect(t).toContain('175.0 MiB');
    expect(t).toContain('384.0 GiB');
    expect(t).toContain('Targets3://quader-backups/quader');
    expect(t).toContain('Keep the newest7');
    expect(t).toContain('Keep newer thanNot set');
    expect(t).toContain('Expected interval1 d');
    expect(card.querySelector('.badge.bad')).toBeNull();
  });

  it('R-UI-048 marks a damaged backup', async () => {
    const summary = sampleSummary();
    summary.storedBackups!.items = [{ ...summary.storedBackups!.items[0]!, damaged: true }];
    const { root } = await renderScreen(BackupsPage, { setup: (get) => (fake(get).summaryResult = summary) });
    // The mark stands beside the backup's ID; a backup without damage has none.
    expect(text(root.querySelector('section[aria-labelledby="bk-stored"] tbody th .badge.bad')!)).toContain('Damaged');
  });

  it('R-UI-048 R-BAK-034 says of each stored backup what is known of its signature, and calls none signed that no trusted key signed', async () => {
    const one = sampleSummary().storedBackups!.items[0]!;
    const summary = sampleSummary();
    summary.storedBackups!.items = [
      one,
      { ...one, backupId: 'b-2', signature: 'not_checked' },
      { ...one, backupId: 'b-3', signature: 'unsigned', signatureKeyId: null },
      { ...one, backupId: 'b-4', signature: 'invalid', signatureKeyId: null },
      { ...one, backupId: 'b-5', signature: '', signatureKeyId: null },
      { ...one, backupId: 'b-6', signature: 'unknown_key' },
    ];
    const { root } = await renderScreen(BackupsPage, { setup: (get) => (fake(get).summaryResult = summary) });
    const card = root.querySelector('section[aria-labelledby="bk-stored"]')!;
    const cells = [...card.querySelectorAll('tbody tr')].map((r) => r.querySelectorAll('td')[1]!);
    expect(cells.map((c) => text(c.querySelector('.badge') ?? c).replace(/^[a-z_]+ /, ''))).toEqual([
      'Signed',
      'Signed, not checked',
      'Not signed',
      'Signature not valid',
      text(cells[4]!),
      'Key not trusted',
    ]);
    expect(text(cells[4]!)).not.toMatch(/sign/i);
    expect(cells.map((c) => c.querySelector('.badge.ok') !== null)).toEqual([true, false, false, false, false, false]);
    // A key's ID is a detail (R-UI-283): no text of a cell, a button where the signature names a key.
    expect(text(card)).not.toContain('bk-');
    expect(cells.map((c) => c.querySelector('quader-hash-details button')?.getAttribute('aria-label') ?? null)).toEqual([
      `Key named by the signature of backup ${one.backupId}`,
      'Key named by the signature of backup b-2',
      null,
      null,
      null,
      'Key named by the signature of backup b-6',
    ]);
    expect(helpSigns(card.querySelector('thead')!)).toEqual([
      [
        'About the column Signature',
        'Signed: a key this installation trusts signed the backup. Key not trusted: it is signed with a key this installation does not trust. Not checked: it is signed, but the run had no trusted key, or none is trusted now. A restore takes only a backup that a trusted key signed, unless another is accepted for that restore.',
      ],
    ]);
    expect(card.querySelector('[data-testid="refused-backups"]')).toBeNull();
  });

  it('R-UI-048 R-BAK-034 names the backups of the target that were refused, each with its reason', async () => {
    const summary = sampleSummary();
    summary.storedBackups!.items = [];
    summary.storedBackups!.refused = [
      { backupId: 'f-1', signature: 'unsigned', signatureKeyId: null },
      { backupId: 'f-2', signature: 'unknown_key', signatureKeyId: 'bk-00112233aabbccdd' },
      { backupId: 'f-3', signature: 'invalid', signatureKeyId: SIGNING_KEY },
    ];
    summary.storedBackups!.refusedTotal = 3;
    const { root } = await renderScreen(BackupsPage, { setup: (get) => (fake(get).summaryResult = summary) });
    const refused = root.querySelector('[data-testid="refused-backups"]')!;
    expect(text(refused)).toContain('Refused backups: no trusted key signed them. A restore refuses them, and the retention neither counts nor deletes them.');
    expect([...refused.querySelectorAll('li')].map((li) => text(li).replace(/ ?fingerprint$/, ''))).toEqual([
      'f-1: not signed',
      'f-2: signed with an unknown key',
      'f-3: its signature is not valid',
    ]);
    expect(text(refused)).not.toContain('bk-');
    expect(refused.querySelectorAll('quader-hash-details button')).toHaveLength(2);
    expect(text(refused)).not.toContain('quader backup list');
  });

  it('R-UI-048 R-BAK-034 says how many backups were refused and where all are named when the list holds only the newest', async () => {
    const summary = sampleSummary();
    summary.storedBackups!.refused = Array.from({ length: 10 }, (_, i) => ({ backupId: `f-${i}`, signature: 'unsigned', signatureKeyId: null }));
    summary.storedBackups!.refusedTotal = 1234;
    const { root } = await renderScreen(BackupsPage, { setup: (get) => (fake(get).summaryResult = summary) });
    expect(text(root.querySelector('[data-testid="refused-backups"]')!)).toContain('These are the newest 10 of 1,234; quader backup list names all.');
  });

  it('R-UI-048 a run\'s detail names its trigger in the words of the verification beside it', async () => {
    for (const [trigger, word] of [['schedule', 'Scheduled'], ['manual', 'Manual']] as const) {
      const { root, fixture } = await renderScreen(BackupsPage, { setup: (get) => (fake(get).runList = [sampleRun({ trigger })]) });
      button(root, 'Details').click();
      await settle(fixture);
      expect(text(root.querySelector('section[aria-labelledby="bk-detail"] dl')!)).toContain(`Trigger${word}`);
      TestBed.resetTestingModule();
    }
  });

  it('R-UI-048 R-UI-283 the run\'s detail says that it signed with a key, whose ID is behind the button', async () => {
    const { root, fixture } = await renderScreen(BackupsPage, {
      setup: (get) => (fake(get).runList = [sampleRun({ result: { backupId: 'b-1', signatureKeyId: SIGNING_KEY } })]),
    });
    button(root, 'Details').click();
    await settle(fixture);
    const facts = root.querySelector('section[aria-labelledby="bk-detail"] dl')!;
    expect(text(facts)).toContain('Signed with a key');
    expect(text(facts)).not.toContain(SIGNING_KEY);
    expect(facts.querySelector('quader-hash-details button')?.getAttribute('aria-label')).toBe('Signing key of this run');
  });

  it('R-UI-048 shows the command filled from manualRun with a copy button, and no button that starts a backup', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const { root, fixture } = await renderScreen(BackupsPage);
    const panel = root.querySelector('section[aria-labelledby="bk-manual"]')!;
    const command = text(panel.querySelector('pre')!);
    expect(command).toMatch(/^kubectl -n quader create job --from=cronjob\/quader-backup quader-backup-manual-\d{10}$/);
    (panel.querySelector('quader-copy-button button') as HTMLButtonElement).click();
    await settle(fixture);
    expect(writeText).toHaveBeenCalledWith(command);
    expect(text(panel)).toContain('One backup runs at a time');
    expect(text(panel)).toContain('pod name');
    expect(text(panel)).toContain('Its trigger is Scheduled');
    const labels = [...root.querySelectorAll('button, a')].map((b) => text(b));
    expect(labels.filter((l) => /^(start|run|create|delete|verify|restore)\b/i.test(l))).toEqual([]);
  });

  it('R-UI-048 shows placeholders when manualRun is empty', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).summaryResult = sampleSummary({ manualRun: { namespace: null, cronJob: null } })),
    });
    const panel = root.querySelector('section[aria-labelledby="bk-manual"]')!;
    expect(text(panel.querySelector('pre')!)).toMatch(
      /^kubectl -n <namespace> create job --from=cronjob\/<cronjob> <cronjob>-manual-\d{10}$/,
    );
    expect(text(panel)).toContain('Replace the placeholders');
  });

  it('R-UI-048 shortens the CronJob part of the Job name so that it has at most 63 characters', () => {
    const cronJob = 'a'.repeat(51) + '-';
    expect(cronJob).toHaveLength(52);
    const command = manualRunCommand({ namespace: 'quader', cronJob }, 1_793_000_000);
    const name = command.split(' ').at(-1)!;
    expect(name.length).toBeLessThanOrEqual(JOB_NAME_MAX);
    expect(name).toBe('a'.repeat(45) + '-manual-1793000000');
    expect(command).toContain(`--from=cronjob/${cronJob} `);
    const dashed = manualRunCommand({ namespace: 'quader', cronJob: 'a'.repeat(44) + '-' + 'b'.repeat(7) }, 1_793_000_000);
    expect(dashed.split(' ').at(-1)).toBe('a'.repeat(44) + '-manual-1793000000');
  });

  it('R-UI-048 names the backup a restored installation came from and offers no restore action', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).summaryResult = sampleSummary({
          restoredFrom: {
            installationId: 'inst-1',
            incarnation: 'inc-2',
            backupId: '20261020T020000Z-aaaa',
            snapshotAt: '2026-10-20T02:00:08Z',
          },
        })),
    });
    const notice = root.querySelector('.restored')!;
    expect(text(notice)).toContain('20261020T020000Z-aaaa');
    expect(text(notice)).toContain('this screen offers no restore action');
    // Two messages and a link: a space stands between each.
    expect(text(notice)).toMatch(/\)\. Restoring is .* restore action\. Operator documentation/);
    expect(notice.querySelector('a')?.getAttribute('href')).toBe('/docs/operate/backup-and-restore');
    expect([...root.querySelectorAll('button')].some((b) => /restore/i.test(text(b)) && !/restored/i.test(text(b)))).toBe(false);
  });

  it('R-UI-044 passes the accessibility check with a run in progress and a detail open', async () => {
    const { root, fixture } = await renderScreen(BackupsPage, {
      setup: (get) => {
        const api = fake(get);
        api.runList = [sampleRun({ id: RUN_ACTIVE, state: 'copying', finishedAt: null, result: null }), ...api.runList];
        api.summaryResult = sampleSummary({
          active: { id: RUN_ACTIVE, operation: 'create', state: 'copying', startedAt: '2026-10-28T02:00:04Z', leaseExpired: false },
        });
      },
    });
    (root.querySelector('section[aria-labelledby="bk-runs"] tbody button') as HTMLButtonElement).click();
    await settle(fixture, 10);
    await expectAccessible(root);
  });
});

describe('The backups screen: the verification of the target (R-UI-048, R-BAK-019)', () => {
  afterEach(() => vi.useRealTimers());

  const card = (root: Element) => root.querySelector('section[aria-labelledby="bk-verification"]')!;
  const rows = (root: Element) => [...root.querySelectorAll('section[aria-labelledby="bk-verifications"] tbody tr:not(.expansion)')];
  const verification = (over: Partial<ReturnType<typeof sampleSummary>['verification']>) =>
    sampleSummary({ verification: { ...sampleSummary().verification, ...over } });

  it('R-UI-048 R-BAK-019 the card beside Status names the last verification, a green "No findings", the newest backup in the target, the trigger and the pod', async () => {
    const { root } = await renderScreen(BackupsPage);
    const t = text(card(root));
    expect(t).toContain('Last verification');
    expect(t).toMatch(/ago|yesterday|last /);
    expect(text(card(root).querySelector('.badge.ok')!)).toBe('check_circle No findings');
    expect(t).toContain('Newest backup in the target20261027T020000Z-1c9e');
    expect(t).toContain('TriggerScheduled');
    expect(t).toContain('quader-backup-verify-29884740-k2m4p');
    expect(t).toContain('Expected interval1 d');
    expect(t).not.toContain('Overdue');
    expect(card(root).querySelector('.badge.warn, .badge.bad')).toBeNull();
    // The backup has a login of its own: nothing to note.
    expect(helpSigns(card(root))).toEqual([]);
  });

  it('R-UI-048 R-BAK-019 findings are red with their count, an old verification is overdue, and a target behind its backup is a warning', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).summaryResult = verification({
          overdue: true,
          targetBehind: true,
          last: { ...sampleSummary().verification.last!, findingsCount: 1234 },
        })),
    });
    expect(text(card(root).querySelector('.badge.bad')!)).toBe('error 1,234 findings');
    expect([...card(root).querySelectorAll('.badge.warn')].map((b) => text(b))).toEqual(['warningOverdue', 'warningOlder than expected']);
    expect(card(root).querySelector('.badge.ok')).toBeNull();
  });

  it('R-UI-048 R-UI-042 a failed verification is red with the sentence of its code, the code and the server\'s message under Technical details', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).summaryResult = verification({
          last: {
            ...sampleSummary().verification.last!,
            state: 'failed',
            newestBackup: null,
            error: { code: 'temporary', message: 'list s3://quader-backups/quader/backups/: dial tcp 10.0.4.7:443: i/o timeout' },
          },
        })),
    });
    const t = text(card(root));
    expect(text(card(root).querySelector('.badge.bad')!)).toBe('error Failed');
    expect(t).toContain('The database or the target was not reachable. The Job retries the run.');
    expect(t).toContain('temporary');
    expect(card(root).querySelector('quader-technical-details')).toBeTruthy();
    expect(t).not.toContain('No findings');
  });

  it('R-UI-048 R-BAK-019 an installation never verified says so as a warning, and a backup holding the replicas\' login has the note behind the sign', async () => {
    const { root } = await renderScreen(BackupsPage, {
      setup: (get) => (fake(get).summaryResult = verification({ last: null, overdue: null, targetBehind: null, backupLoginSeparate: false })),
    });
    expect(text(card(root).querySelector('.badge.warn')!)).toBe('warningNever verified');
    expect(text(card(root))).not.toContain('Result');
    expect(helpSigns(card(root))).toEqual([
      ['About Verification', "The backup uses the replicas' database login (database.backup_role is empty), so it could write this record too."],
    ]);
  });

  it('R-UI-048 uses green only for a verification that ended without a finding', () => {
    expect(verificationView('completed', 0).tone).toBe('ok');
    expect(verificationView('completed', 1).tone).toBe('bad');
    expect(verificationView('failed', 0).tone).toBe('bad');
    expect(verificationView('interrupted', 0).tone).toBe('');
  });

  it('R-UI-048 R-BAK-019 lists the verifications with start, trigger, pod, state, the backup verified, findings and duration', async () => {
    const { root } = await renderScreen(BackupsPage);
    const list = rows(root).map((r) => text(r));
    expect(list).toHaveLength(2);
    expect(list[0]).toContain('Scheduled');
    expect(list[0]).toContain('quader-backup-verify-29884740-k2m4p');
    expect(list[0]).toContain('No findings');
    expect(list[0]).toContain('20261027T020000Z-1c9e');
    expect(list[0]).toContain('3 min');
    expect(list[1]).toContain('2 findings');
    // The column help says what a column means for every row (Q-UI-1500).
    expect(helpSigns(root.querySelector('section[aria-labelledby="bk-verifications"] thead')!).map(([name]) => name)).toEqual([
      'About the column State',
      'About the column Newest backup',
    ]);
  });

  it('R-UI-048 R-UI-215 an opened verification shows the first 20 findings, Show all grows the page with the rest, and the findings the record does not keep are a count', async () => {
    const { root, fixture } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).verificationList = [
          sampleVerification({
            id: VERIFICATION_FINDINGS,
            findingsCount: 1_500,
            result: {
              verified: ['20261026T020000Z-0b2e'],
              findings: Array.from({ length: 25 }, (_, i) => sampleFinding(i)),
              findingsTruncated: true,
              notAuthenticated: 0,
              superseded: [],
            },
          }),
        ]),
    });
    const toggle = rows(root)[0]!.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    toggle.click();
    await settle(fixture);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    const detail = root.querySelector('[data-testid="verification-detail"]')!;
    expect(detail.querySelectorAll('[data-testid="verification-findings"] li')).toHaveLength(20);
    expect(text(detail)).toContain('Missing');
    expect(text(detail)).toContain('Findings the record does not keep: 1,475. quader backup verify prints every one.');
    button(detail, 'Show all findings (25)').click();
    await settle(fixture);
    expect(detail.querySelectorAll('[data-testid="verification-findings"] li')).toHaveLength(25);
    expect([...detail.querySelectorAll('button')].some((b) => /Show all/.test(text(b)))).toBe(false);
    // Nothing in the opened row scrolls by itself (R-UI-215): the list is no box with an overflow of its own.
    expect(getComputedStyle(detail.querySelector('ul')!).overflowY).not.toMatch(/auto|scroll/);
  });

  it('R-UI-283 a missing pool object is named by the file that holds it with its size, else as a blob no artifact holds; its digest is behind the button', async () => {
    const { root, fixture } = await renderScreen(BackupsPage);
    rows(root)[1]!.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const items = [...root.querySelectorAll('[data-testid="verification-findings"] li')];
    expect(text(items[0]!)).toContain('inventory-0.3.0.tgz in web/npm-local · 18');
    expect(text(items[1]!)).toContain('A blob no artifact holds');
    for (const li of items) {
      expect(text(li)).not.toMatch(/[0-9a-f]{12}/);
      expect(li.querySelector('quader-hash-details button')).not.toBeNull();
    }
  });

  it('R-UI-048 R-UI-042 an opened failed verification shows the sentence, the code and the server\'s message', async () => {
    const { root, fixture } = await renderScreen(BackupsPage, {
      setup: (get) =>
        (fake(get).verificationList = [
          sampleVerification({
            id: VERIFICATION_FAILED,
            state: 'failed',
            newestBackup: null,
            completeBackups: 0,
            result: null,
            error: { code: 'stalled', message: 'no progress for 30m0s' },
          }),
        ]),
    });
    expect(text(rows(root)[0]!)).toContain('Failed');
    rows(root)[0]!.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const detail = text(root.querySelector('[data-testid="verification-detail"]')!);
    expect(detail).toContain('The run made no progress for the stall timeout and was stopped.');
    expect(detail).toContain('stalled');
    expect(detail).toContain('Technical details');
  });

  it('R-UI-048 R-UI-213 reads the verifications again with the status, without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const { root, fixture, get } = await renderScreen(BackupsPage);
    fake(get).verificationList = [sampleVerification({ id: VERIFICATION_FAILED, state: 'failed', error: { code: 'stalled' } }), ...fake(get).verificationList];
    vi.advanceTimersByTime(REFRESH_INTERVAL_MS);
    await settle(fixture, 10);
    expect(rows(root)).toHaveLength(3);
    expect(text(rows(root)[0]!)).toContain('Failed');
  });

  it('R-UI-048 the runs\' operation filter has no Verify: a verification is no run', async () => {
    const { root, fixture } = await renderScreen(BackupsPage);
    const drawer = await openFilters(fixture, root.querySelector('section[aria-labelledby="bk-runs"]')!);
    const options = [...drawer.querySelectorAll<HTMLSelectElement>('select')[0]!.options].map((o) => o.value);
    expect(options).toEqual(['', 'create', 'delete']);
  });

  it('R-UI-044 passes the accessibility check with a verification opened', async () => {
    const { root, fixture } = await renderScreen(BackupsPage, {
      setup: (get) => (fake(get).summaryResult = verification({ backupLoginSeparate: false })),
    });
    rows(root)[1]!.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture, 10);
    await expectAccessible(root);
  });
});

describe('The backup service (R-API-050)', () => {
  it('R-UI-048 sends GET requests only: the runs, one run, the summary and the verifications', async () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([problemInterceptor])),
        provideHttpClientTesting(),
        { provide: BackupsApi, useClass: HttpBackupsApi },
        { provide: SessionStore, useValue: { markEnded: () => undefined, markReauthRequired: () => undefined, dropCheckCache: () => undefined } },
      ],
    });
    const api = TestBed.inject(BackupsApi);
    const http = TestBed.inject(HttpTestingController);

    const list = api.runs({ operation: 'create', state: '' })(null, 25);
    const listReq = http.expectOne((r) => r.url === '/api/v1/system/backups');
    expect(listReq.request.method).toBe('GET');
    expect(listReq.request.params.get('operation')).toBe('create');
    expect(listReq.request.params.has('state')).toBe(false);
    listReq.flush({ items: [], nextCursor: null });
    await list;

    const one = api.run('01933c4e-2f10-7b3a-9c1d-5e8f7a6b4c21');
    const oneReq = http.expectOne('/api/v1/system/backups/01933c4e-2f10-7b3a-9c1d-5e8f7a6b4c21');
    expect(oneReq.request.method).toBe('GET');
    oneReq.flush(sampleRun());
    await one;

    const summary = api.summary();
    const summaryReq = http.expectOne('/api/v1/system/backups/summary');
    expect(summaryReq.request.method).toBe('GET');
    summaryReq.flush(sampleSummary());
    await summary;

    const verifications = api.verifications()(null, 25);
    const verificationsReq = http.expectOne((r) => r.url === '/api/v1/system/backups/verifications');
    expect(verificationsReq.request.method).toBe('GET');
    verificationsReq.flush({ items: [sampleVerification()], nextCursor: null });
    expect((await verifications).items).toHaveLength(1);
    http.verify();
  });
});

describe('The failure codes of the backup job (R-UI-042)', () => {
  // The codes of internal/backup/exit.go.
  const CODES = [
    'hold_lost', 'superseded', 'pool_damaged', 'invariant_violation', 'stalled', 'lease_expired', 'config', 'busy',
    'foreign_target', 'findings', 'precondition', 'temporary', 'restore_in_progress', 'interrupted', 'internal',
    'deletion_not_allowed', 'key_ring_mismatch', 'journal_unavailable', 'format_unknown', 'schema_step_mismatch',
    'database_not_empty', 'blob_prefix_not_empty', 'owner_privilege_missing', 'backup_grant_missing',
    'target_same_bucket', 'encryption_mismatch', 'database_in_recovery', 'migration_wait', 'table_lock_timeout',
    'catalog_changed', 'missing_pool_object', 'identity_mismatch', 'record_refused', 'backup_not_authenticated',
    'backup_record_mismatch', 'foreign_writer',
  ];

  it('R-UI-042 every failure code of the job has a translated sentence', () => {
    for (const code of CODES) expect(describeBackupProblem(code), code).toBeTruthy();
    expect(describeBackupProblem('no_such_code')).toBeNull();
    expect(describeBackupProblem(null)).toBeNull();
  });

  it('R-UI-048 writes durations in abbreviated units', () => {
    expect(durationText(12)).toBe('12\u00a0s');
    expect(durationText(7 * 60)).toBe('7\u00a0min');
    expect(durationText(2 * 3600 + 5 * 60)).toBe('2\u00a0h 5\u00a0min');
    expect(durationText(86_400)).toBe('1\u00a0d');
    expect(durationText(86_400 + 4 * 3600)).toBe('1\u00a0d 4\u00a0h');
  });
});
