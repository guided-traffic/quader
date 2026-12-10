import { signal } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { CleanupApi } from '../../api/cleanup-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeCleanupApi, cleanupMark, cleanupRule, cleanupRun, cleanupRunItem } from '../../api/testing/fakes-cleanup';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { Notifier } from '../../core/notifier';
import { Confirm, ConfirmData } from '../../shared/confirm-dialog';
import { answerOf, button, renderScreen, text } from '../../testing/screen';
import { CLEANUP_KEEP_ACT } from '../../views/acts';
import { CleanupBadge } from '../../views/packages/cleanup-badge';
import { CleanupKeepAct } from '../packages/cleanup-keep-act';
import { CleanupAdmin } from './cleanup-admin';
import { CleanupRuleEditor } from './cleanup-rule-editor';
import { CleanupRulePage } from './cleanup-rule-page';
import { RepositoryCleanup } from './repository-cleanup';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const cleanup = (get: Get): FakeCleanupApi => get(CleanupApi) as FakeCleanupApi;

/** The questions the screen asked, answered with `answer` (null: cancelled). */
function confirmations(answer: { checked: boolean } | null): { asked: ConfirmData[]; provider: { provide: typeof Confirm; useValue: unknown } } {
  const asked: ConfirmData[] = [];
  return { asked, provider: { provide: Confirm, useValue: { ask: async (d: ConfirmData) => (asked.push(d), answer) } } };
}

/** A repository of the fake catalog: `web/<key>` of the format and class. */
function withRepository(get: Get, key: string, format: string, cls: 'local' | 'remote'): void {
  (get(RepositoriesApi) as FakeRepositoriesApi).repositories.push({ key, project: 'web', class: cls, format, disabled: false });
}

describe('The cleanup rule editor (R-STOR-037, R-STOR-038)', () => {
  it('R-STOR-038 offers npm every condition and Debian none of the two order conditions, and names the repository in its title', async () => {
    const npm = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npm-internal' }, setup: (get) => withRepository(get, 'npm-internal', 'npm', 'local') });
    expect(text(npm.root.querySelector('h1')!)).toBe('New cleanup rule for web/npm-internal');
    expect(text(npm.root)).toContain('Not in the current major version');
    expect(text(npm.root)).toContain('Older patch levels of older minor versions');
    const deb = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'debian' }, setup: (get) => withRepository(get, 'debian', 'deb', 'local') });
    expect(text(deb.root)).not.toContain('Not in the current major version');
    expect(text(deb.root)).not.toContain('Pre-releases only');
    expect(text(deb.root)).toContain('All but the newest');
    expect(deb.root.querySelector('[data-testid="cleanup-remote"]')).toBeNull();
  });

  it('R-STOR-037 warns on a remote repository that a version the upstream removed cannot come back', async () => {
    const { root } = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npmjs' }, setup: (get) => withRepository(get, 'npmjs', 'npm', 'remote') });
    expect(text(root.querySelector('[data-testid="cleanup-remote"]')!)).toContain('a version the upstream no longer has is gone for good');
  });

  it('R-STOR-037 creates a rule with the values of its fields and refuses one without a name first', async () => {
    const { root, fixture, get } = await renderScreen(CleanupRuleEditor, {
      inputs: { project: 'web', key: 'npm-internal' },
      setup: (g) => withRepository(g, 'npm-internal', 'npm', 'local'),
    });
    await answerOf(fixture, () => button(root, 'Create rule').click());
    expect(text(root.querySelector('quader-error-summary')!)).toContain('Use 3 to 64 letters, digits, hyphens or underscores.');
    expect(cleanup(get).calls).toEqual([]);
    const name = root.querySelector<HTMLInputElement>('input[name="key"]')!;
    name.value = 'stale-builds';
    name.dispatchEvent(new Event('input'));
    await answerOf(fixture, () => button(root, 'Create rule').click());
    expect(cleanup(get).calls[0]).toEqual({
      op: 'create',
      key: 'stale-builds',
      body: {
        key: 'stale-builds',
        description: '',
        enabled: true,
        lifetime: 'permanent',
        action: 'schedule',
        schedule: '30 2 * * *',
        execute: { mode: 'button' },
        spec: { conditions: { notDownloadedForDays: 180, keepNewest: 5 } },
      },
    });
  });

  it('R-STOR-040 previews the unsaved rule without storing anything and shows its counts and the first versions it selects', async () => {
    const { root, fixture, get } = await renderScreen(CleanupRuleEditor, {
      inputs: { project: 'web', key: 'npm-internal' },
      setup: (g) => {
        withRepository(g, 'npm-internal', 'npm', 'local');
        cleanup(g).items = [cleanupRunItem(), cleanupRunItem({ seq: 2, version: '1.1.0' })];
      },
    });
    const name = root.querySelector<HTMLInputElement>('input[name="key"]')!;
    name.value = 'stale-builds';
    name.dispatchEvent(new Event('input'));
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-editor-preview"]')!.click());
    // One read of the engine's preview of an unsaved rule (Q-STOR-554): no rule is created, so no event is written.
    expect(cleanup(get).calls.map((c) => c.op)).toEqual(['previewDraft']);
    expect(cleanup(get).stored).toEqual([]);
    const result = text(root.querySelector('[data-testid="cleanup-preview-result"]')!);
    expect(result).toContain('2 versions selected');
    expect(result).toContain('1.1.0');
  });

  it('R-STOR-041 asks with the preview\'s numbers before it saves a rule that deletes, and saves nothing when cancelled', async () => {
    const confirm = confirmations(null);
    const { root, fixture, get } = await renderScreen(CleanupRuleEditor, {
      inputs: { project: 'web', key: 'npm-internal' },
      providers: [confirm.provider],
      setup: (g) => {
        withRepository(g, 'npm-internal', 'npm', 'local');
        cleanup(g).draftAnswer = { selected: 3, bytes: 3_145_728, bytesFreed: 1_048_576 };
      },
    });
    const name = root.querySelector<HTMLInputElement>('input[name="key"]')!;
    name.value = 'purge';
    name.dispatchEvent(new Event('input'));
    await answerOf(fixture, () => root.querySelectorAll<HTMLInputElement>('input[name="action"]')[1]!.click());
    await answerOf(fixture, () => button(root, 'Create rule').click());
    expect(confirm.asked[0]!.title).toBe('Delete 3\u00a0versions?');
    expect(String(confirm.asked[0]!.lines[0])).toContain('3.0\u00a0MiB, of which 1.0\u00a0MiB are freed');
    // A preview, and nothing stored after the cancel.
    expect(cleanup(get).calls.map((c) => c.op)).toEqual(['previewDraft']);
  });
});

describe('A cleanup rule\'s page (R-STOR-041, R-STOR-042)', () => {
  function seeded(g: Get): FakeCleanupApi {
    withRepository(g, 'npm-internal', 'npm', 'local');
    const api = cleanup(g);
    api.stored = [cleanupRule({ marks: 2 })];
    api.markList = [cleanupMark(), cleanupMark({ id: '0193f000-0000-7000-8000-0000000000b2', version: '1.1.0', executeAt: '2026-12-19T02:30:00Z' })];
    api.runList = [cleanupRun()];
    return api;
  }

  it('R-STOR-041 lists the scheduled versions with Keep, the runs with their reports, and the rule in sentences', async () => {
    const { root } = await renderScreen(CleanupRulePage, { inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' }, setup: seeded });
    expect(text(root)).toContain('Schedules for deletion');
    expect(text(root)).toContain('not downloaded for 180 days');
    expect(text(root)).toContain('Every day at 02:30 UTC');
    expect(text(root.querySelector('quader-cleanup-marks')!)).toContain('On the button');
    expect(root.querySelector('quader-cleanup-runs a[download]')!.getAttribute('href')).toBe('/api/v1/cleanup-runs/0193f000-0000-7000-8000-0000000000a1/report');
  });

  it('R-STOR-040 R-HA-025 a run the deletion pause stopped says Deletions paused and leads to the pause on Settings › Storage', async () => {
    const paused = cleanupRun({
      status: 'stopped',
      error: { code: 'deletions_paused', detail: 'Deletions are paused (R-HA-025); nothing more is removed until an instance administrator resumes them on Settings › Storage.' },
    });
    const { root } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      setup: (g) => (seeded(g).runList = [paused]),
    });
    const runs = root.querySelector('quader-cleanup-runs')!;
    expect(text(runs.querySelector('.badge')!)).toBe('Deletions paused');
    expect(runs.querySelector('a[fragment="deletions"], a[href="/admin/settings/storage#deletions"]')).toBeTruthy();
    const reader = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      capabilities: ['repositories:read'],
      setup: (g) => (seeded(g).runList = [paused]),
    });
    expect(reader.root.querySelector('quader-cleanup-runs a[href="/admin/settings/storage#deletions"]')).toBeNull();
  });

  it('R-STOR-041 asks with the count before it deletes the scheduled versions, and deletes them once confirmed', async () => {
    const confirm = confirmations({ checked: false });
    const { root, fixture, get } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      providers: [confirm.provider],
      setup: seeded,
    });
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-execute"]')!.click());
    expect(confirm.asked[0]!.title).toBe('Delete 2\u00a0versions now?');
    expect(cleanup(get).calls.map((c) => c.op)).toEqual(['execute']);
  });

  it('R-STOR-041 keeps a scheduled version: the mark goes and the list is read again', async () => {
    const { root, fixture, get } = await renderScreen(CleanupRulePage, { inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' }, setup: seeded });
    await answerOf(fixture, () => button(root.querySelector('quader-cleanup-marks')!, 'Keep').click());
    expect(cleanup(get).calls).toContainEqual({ op: 'keep', body: '0193f000-0000-7000-8000-0000000000b1' });
    expect(root.querySelectorAll('quader-cleanup-marks tbody tr').length).toBe(1);
  });
});

describe('The tab Cleanup and the admin area\'s page (R-STOR-037)', () => {
  it('R-STOR-037 lists a repository\'s rules with the instance-wide ones that reach it, read only', async () => {
    const { root } = await renderScreen(RepositoryCleanup, {
      inputs: { project: 'web', key: 'npm-internal', format: 'npm' },
      setup: (g) => {
        cleanup(g).stored = [cleanupRule({ marks: 3, lastRun: cleanupRun() }), cleanupRule({ id: 'i', key: 'everywhere', scope: 'instance', repository: null, readOnly: true })];
      },
    });
    const rows = [...root.querySelectorAll('quader-cleanup-rules tbody tr')].map((r) => text(r));
    expect(rows[0]).toContain('stale-versions');
    expect(rows[0]).toContain('3 versions scheduled for deletion');
    expect(rows[1]).toContain('Instance-wide');
    expect(text(root)).toContain('New cleanup rule');
  });

  it('R-API-043 disables every rule and stops every open run after asking, and says how many of each', async () => {
    const confirm = confirmations({ checked: false });
    const { root, fixture, get } = await renderScreen(CleanupAdmin, {
      providers: [confirm.provider],
      setup: (g) => {
        cleanup(g).stored = [cleanupRule({ scope: 'instance', repository: null })];
        cleanup(g).runList = [cleanupRun({ id: 'r1', status: 'running' }), cleanupRun({ id: 'r2', status: 'queued' }), cleanupRun({ id: 'r3' })];
      },
    });
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-disable-all"]')!.click());
    expect(confirm.asked[0]!.title).toBe('Disable every cleanup rule and stop every run?');
    expect(confirm.asked[0]!.lines).toEqual([
      'Every enabled rule of every repository and of the instance stops running and deleting scheduled versions. Every open run stops too: a waiting run at once, a running one before its next batch.',
    ]);
    expect(cleanup(get).calls.map((c) => c.op)).toEqual(['disableAll']);
    expect(get(Notifier).notices().map((n) => n.text)).toContain('1\u00a0cleanup rule is disabled. 2\u00a0open runs stop.');
    expect(cleanup(get).runList.map((r) => r.status)).toEqual(['stopping', 'stopped', 'completed']);
  });
});

describe('The badge Deletion scheduled on every format\'s versions (R-STOR-041)', () => {
  it('R-STOR-041 names the time of the deletion, and offers Keep to a reader who may delete the version', async () => {
    const { root, fixture, get } = await renderScreen(CleanupBadge, {
      providers: [{ provide: CLEANUP_KEEP_ACT, useValue: { component: CleanupKeepAct, offered: signal(true) } }],
      inputs: {
        cleanup: { scheduled: true, markId: 'm1', rule: 'stale-versions', scope: 'repository', markedAt: '2026-12-05T02:30:00Z', executeAt: '2027-12-19T02:30:00Z' },
        repositories: ['web/npm-internal'],
      },
    });
    expect(text(root.querySelector('[data-testid="cleanup-badge"]')!)).toMatch(/^auto_deleteDeletion scheduled for 19\.12\.2027 \d\d:30$/);
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-keep"]')!.click());
    expect(cleanup(get).calls).toEqual([{ op: 'keep', body: 'm1' }]);
  });

  it('R-STOR-041 draws nothing for a version without a mark, and no Keep without the place', async () => {
    const none = await renderScreen(CleanupBadge, { inputs: { cleanup: null } });
    expect(none.root.querySelector('[data-testid="cleanup-badge"]')).toBeNull();
    const bare = await renderScreen(CleanupBadge, {
      inputs: { cleanup: { scheduled: true, markId: 'm1', rule: 'r', scope: 'instance', markedAt: '2026-12-05T02:30:00Z', executeAt: null } },
    });
    expect(text(bare.root)).toBe('auto_deleteDeletion scheduled');
    expect(bare.root.querySelector('[data-testid="cleanup-keep"]')).toBeNull();
  });
});
