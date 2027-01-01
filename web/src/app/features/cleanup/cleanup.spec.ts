import { signal } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { CleanupApi, ScheduledDeletion } from '../../api/cleanup-api';
import { ApiError } from '../../api/problem';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeCleanupApi, cleanupMark, cleanupRule, cleanupRun, cleanupRunItem } from '../../api/testing/fakes-cleanup';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { Notifier } from '../../core/notifier';
import { Confirm, ConfirmData } from '../../shared/confirm-dialog';
import { answerOf, button, renderScreen, text } from '../../testing/screen';
import { CLEANUP_MARK_ACTS } from '../../views/acts';
import { CleanupBadge } from '../../views/packages/cleanup-badge';
import { CleanupMarkActs } from '../packages/cleanup-mark-acts';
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

  it('R-UI-282 says at the description of an instance-wide rule who reads it, and nothing at a repository\'s own', async () => {
    const hint = (root: HTMLElement): string | undefined =>
      root.querySelector('#cleanup-description .hint')?.textContent?.trim();
    const instance = await renderScreen(CleanupRuleEditor);
    expect(hint(instance.root)).toBe('Everyone who manages a repository the rule reaches can read this.');
    const own = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npm-internal' }, setup: (get) => withRepository(get, 'npm-internal', 'npm', 'local') });
    expect(own.root.querySelector('#cleanup-description input')).not.toBeNull();
    expect(hint(own.root)).toBeUndefined();
  });

  it('R-STOR-037 warns on a remote repository that a version the upstream removed cannot come back', async () => {
    const { root } = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npmjs' }, setup: (get) => withRepository(get, 'npmjs', 'npm', 'remote') });
    expect(text(root.querySelector('[data-testid="cleanup-remote"]')!)).toContain('a version the upstream no longer has is gone for good');
  });

  it('R-STOR-037 R-REPO-050 says on a mirror, in the editor, on the rule\'s page and on the tab, that its next pass fetches a removed version again', async () => {
    const mirror = 'This repository mirrors its upstream: the mirror\'s next pass fetches again what it covers, also what a rule removed.';
    const remote = (g: Get, key: string, mode: 'mirror' | 'pullThrough') =>
      (g(RepositoriesApi) as FakeRepositoriesApi).repositories.push({
        key, project: 'web', class: 'remote', format: 'npm', disabled: false, remote: { mode, url: 'https://registry.npmjs.org' },
      } as never);
    const editor = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npm-mirror' }, setup: (g) => remote(g, 'npm-mirror', 'mirror') });
    const note = editor.root.querySelector('[data-testid="cleanup-remote"]')!;
    expect(text(note)).toContain('a version the upstream no longer has is gone for good');
    expect(text(note)).toContain(`gone for good. ${mirror} Change what the mirror covers`);
    expect(note.querySelector('[data-testid="cleanup-mirror-link"]')!.getAttribute('href')).toBe('/projects/web/repositories/npm-mirror/settings#mirror');

    const page = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-mirror', rule: 'stale-versions' },
      setup: (g) => {
        remote(g, 'npm-mirror', 'mirror');
        cleanup(g).stored = [cleanupRule({ repository: 'web/npm-mirror', warnings: [{ code: 'remote_cache', message: '' }] as never })];
      },
    });
    expect(text(page.root.querySelector('[data-testid="cleanup-remote"]')!)).toContain(mirror);

    const tab = await renderScreen(RepositoryCleanup, { inputs: { project: 'web', key: 'npm-mirror', format: 'npm', remote: true, mirror: true } });
    expect(text(tab.root.querySelector('[data-testid="cleanup-remote"]')!)).toContain(mirror);

    const pull = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npmjs' }, setup: (g) => remote(g, 'npmjs', 'pullThrough') });
    expect(text(pull.root.querySelector('[data-testid="cleanup-remote"]')!)).not.toContain('mirrors its upstream');
    expect(pull.root.querySelector('[data-testid="cleanup-mirror-link"]')).toBeNull();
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

  it('R-STOR-038 offers no revisions to keep for a format whose versions have none', async () => {
    const { root } = await renderScreen(CleanupRuleEditor, {
      inputs: { project: 'web', key: 'npm-internal' },
      setup: (g) => withRepository(g, 'npm-internal', 'npm', 'local'),
    });
    expect(root.querySelector('#cleanup-keepNewest')).not.toBeNull();
    expect(root.querySelector('#cleanup-keepNewestRevisions')).toBeNull();
  });

  it('R-STOR-038 offers to keep the newest revisions in the advanced settings of a Conan repository, and says what it unticks', async () => {
    const { root, fixture } = await renderScreen(CleanupRuleEditor, {
      inputs: { project: 'web', key: 'conan-internal' },
      setup: (g) => withRepository(g, 'conan-internal', 'conan', 'local'),
    });
    const field = root.querySelector('quader-disclosure #cleanup-keepNewestRevisions')!;
    const newest = root.querySelector<HTMLInputElement>('#cleanup-keepNewest input[type="checkbox"]')!;
    expect(newest.checked).toBe(true);
    await answerOf(fixture, () => field.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click());
    expect(newest.checked).toBe(false);
    expect(text(root)).toContain('The rule selects revisions.');
    expect(text(root.querySelector('#cleanup-conditions legend')!)).toContain('Which revisions');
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

  it('R-STOR-042 the unsaved rule\'s preview counts what it kept and names why behind the fold', async () => {
    const { root, fixture } = await renderScreen(CleanupRuleEditor, {
      inputs: { project: 'web', key: 'debian' },
      setup: (g) => {
        withRepository(g, 'debian', 'deb', 'local');
        cleanup(g).items = [
          cleanupRunItem({ package: 'agent', version: '1.0-1' }),
          cleanupRunItem({ seq: 2, package: 'agent', version: '1.2-1', status: 'kept', reasons: [{ kind: 'suite-newest', detail: 'bookworm/main/amd64' }] }),
        ];
      },
    });
    const name = root.querySelector<HTMLInputElement>('input[name="key"]')!;
    name.value = 'old-agents';
    name.dispatchEvent(new Event('input'));
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-editor-preview"]')!.click());
    const result = root.querySelector('[data-testid="cleanup-preview-result"]')!;
    expect(text(result.querySelector('.preview-line')!)).toContain('1 version kept');
    const fold = result.querySelector('[data-testid="cleanup-kept"]')!;
    await answerOf(fixture, () => fold.querySelector<HTMLButtonElement>('button')!.click());
    expect(text(fold.querySelector('tbody tr')!)).toBe('agent1.2-1The newest version in bookworm/main/amd64');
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

  it('R-STOR-041 lists the scheduled versions with Keep, the runs with their reports in their details, and the rule in sentences', async () => {
    const { root, fixture } = await renderScreen(CleanupRulePage, { inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' }, setup: seeded });
    expect(text(root)).toContain('Schedules for deletion');
    expect(text(root)).toContain('not downloaded for 180 days');
    expect(text(root)).toContain('Every day at 02:30 UTC');
    expect(text(root.querySelector('quader-cleanup-marks')!)).toContain('On the button');
    // One word per run (R-UI-163): Details, which holds the report.
    expect(root.querySelector('quader-cleanup-runs a[download]')).toBeNull();
    await answerOf(fixture, () => button(root.querySelector('quader-cleanup-runs')!, 'Details').click());
    const report = root.querySelector('[data-testid="cleanup-preview-result"] a[download]')!;
    expect(report.getAttribute('href')).toBe('/api/v1/cleanup-runs/0193f000-0000-7000-8000-0000000000a1/report');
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
    expect(text(root.querySelector('[data-testid="cleanup-execute"]')!)).toBe('Delete scheduled versions now');
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-execute"]')!.click());
    expect(confirm.asked[0]!.title).toBe('Delete 2\u00a0versions now?');
    expect(confirm.asked[0]!.lines).toEqual([
      'The rule stale-versions scheduled 2\u00a0versions for deletion. Each is checked again: one downloaded since it was scheduled, or now the newest of its package, stays.',
      'A deleted version cannot be brought back from here. The newest version of every package stays.',
    ]);
    expect(cleanup(get).calls.map((c) => c.op)).toEqual(['execute']);
  });

  it('R-STOR-040 Run now without a waiting place says that runs are waiting, not that there were too many requests', async () => {
    const detail = 'As many cleanup runs of the project web wait as cleanup.queue_size allows (2); try again once runs have ended.';
    const { root, fixture } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      setup: (g) => {
        seeded(g).failure = new ApiError(429, { code: 'cleanup_queue_full', status: 429, detail }, 'rid-1', 60);
      },
    });
    await answerOf(fixture, () => button(root, 'Run now').click());
    const notice = text(root.querySelector('quader-error-notice')!);
    expect(notice).toContain('As many cleanup runs are waiting as may wait. Try again once one has ended.');
    // The number and the setting's name are the administrator's, in the server's text.
    expect(notice).toContain('cleanup.queue_size');
    expect(notice).not.toContain('Too many requests');
  });

  it('R-STOR-042 a run names how many versions it kept, and its Details say why for each, one row per version', async () => {
    const run = cleanupRun({ kept: 3 });
    const kept = [
      cleanupRunItem({ seq: 4, version: '2.0.0', status: 'kept', reasons: [{ kind: 'latest', detail: '' }, { kind: 'dist-tag', detail: 'latest' }] }),
      cleanupRunItem({ seq: 5, version: '2.1.0-rc.1', status: 'kept', reasons: [{ kind: 'dist-tag', detail: 'next' }] }),
      cleanupRunItem({ seq: 6, version: '1.0.0', status: 'kept', message: 'Its scheduled deletion was removed.', reasons: [{ kind: 'exception', detail: '' }] }),
    ];
    const { root, fixture } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      setup: (g) => {
        const api = seeded(g);
        api.runList = [run];
        api.items = [cleanupRunItem({ status: 'marked' }), ...kept];
      },
    });
    // The plain screen: the count in the run's outcome, no reason.
    expect(text(root.querySelector('quader-cleanup-runs tbody tr')!)).toContain('3 versions kept');
    expect(root.querySelector('[data-testid="cleanup-kept"]')).toBeNull();
    await answerOf(fixture, () => button(root.querySelector('quader-cleanup-runs')!, 'Details').click());
    const detail = root.querySelector('[data-testid="cleanup-preview-result"]')!;
    expect(text(detail.querySelector('h2')!)).toBe('Scheduling');
    expect(text(detail.querySelector('quader-data-table[group="cleanup-units"]')!)).toContain('What the run scheduled for deletion');
    // Details on demand: why stands behind the fold, which opens on the count.
    const fold = detail.querySelector('[data-testid="cleanup-kept"]')!;
    expect(text(fold.querySelector('button')!)).toContain('3 versions kept');
    await answerOf(fixture, () => fold.querySelector<HTMLButtonElement>('button')!.click());
    const rows = [...fold.querySelectorAll('quader-cleanup-kept tbody tr')].map((r) => text(r));
    expect(rows).toEqual([
      '@acme/build-helpers2.0.0The latest version of its packageNamed by the npm tag latest',
      '@acme/build-helpers2.1.0-rc.1Named by the npm tag next',
      '@acme/build-helpers1.0.0Kept against this rule by a personIts scheduled deletion was removed.',
    ]);
  });

  it('R-STOR-042 a run that listed fewer kept versions than it kept says under the fold how many the report lists and how many are only counted', async () => {
    const kept = ['2.0.0', '2.1.0', '3.0.0'].map((v, i) => cleanupRunItem({ seq: i + 1, version: v, status: 'kept', reasons: [{ kind: 'latest', detail: '' }] }));
    const { root, fixture } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      setup: (g) => {
        const api = seeded(g);
        api.runList = [cleanupRun({ kept: 5, keptUnlisted: 2 })];
        api.items = kept;
      },
    });
    await answerOf(fixture, () => button(root.querySelector('quader-cleanup-runs')!, 'Details').click());
    const fold = root.querySelector('[data-testid="cleanup-kept"]')!;
    await answerOf(fixture, () => fold.querySelector<HTMLButtonElement>('button')!.click());
    expect(fold.querySelectorAll('quader-cleanup-kept tbody tr').length).toBe(3);
    expect([...fold.querySelectorAll('p.hint')].map((p) => text(p))).toContain(
      'The first 3 of them; the report lists 3 with why, the other 2 are only counted.',
    );
  });

  it('R-STOR-042 R-UI-283 a kept Hugging Face commit is named by the ref that keeps it, never by its hash', async () => {
    const hash = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
    const { root, fixture } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'npm-internal', rule: 'stale-versions' },
      setup: (g) => {
        const api = seeded(g);
        api.runList = [cleanupRun({ kind: 'preview', kept: 1 })];
        api.items = [cleanupRunItem({ package: 'acme/bert', version: hash, status: 'kept', reasons: [{ kind: 'ref', detail: 'main' }] })];
      },
    });
    const fold = root.querySelector('[data-testid="cleanup-kept"]')!;
    await answerOf(fixture, () => fold.querySelector<HTMLButtonElement>('button')!.click());
    expect(text(fold.querySelector('tbody tr')!)).toBe('acme/bertmainNamed by the branch or tag main');
    expect(text(root)).not.toContain(hash);
  });

  it('R-STOR-041 R-UI-283 a scheduled and a kept commit tag of an image read Commit tag, the tag behind the button beside it', async () => {
    const { root, fixture } = await renderScreen(CleanupRulePage, {
      inputs: { project: 'web', key: 'images', rule: 'stale-versions' },
      setup: (g) => {
        withRepository(g, 'images', 'oci', 'local');
        const api = cleanup(g);
        api.stored = [cleanupRule({ marks: 2 })];
        api.markList = [cleanupMark({ package: 'team/app', version: 'sha-4f2a9c1' }), cleanupMark({ id: '0193f000-0000-7000-8000-0000000000b2', package: 'team/app', version: '1.1.0' })];
        api.exceptionList = [{ id: '0193f000-0000-7000-8000-0000000000e1', repository: 'web/images', package: 'team/app', version: 'sha-5a33731', revisedAt: null, createdAt: '2026-12-19T02:30:00Z', createdBy: null }];
      },
    });
    const cells = (at: string) => [...root.querySelectorAll(`${at} tbody tr`)].map((tr) => text(tr.querySelector('td [translate="no"]')!));
    expect(cells('quader-cleanup-marks')).toEqual(['Commit tag', '1.1.0']);
    expect(cells('quader-cleanup-exceptions')).toEqual(['Commit tag']);
    expect(text(root)).not.toMatch(/sha-[0-9a-f]{7}/);
    const buttons = [...root.querySelectorAll<HTMLButtonElement>('quader-hash-details button')];
    expect(buttons.map((b) => b.getAttribute('aria-label'))).toEqual(['Checksums of team/app', 'Checksums of team/app']);
    await answerOf(fixture, () => buttons[0]!.click());
    expect(text(document.querySelector('.hash-facts code')!)).toBe('sha-4f2a9c1');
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
    // Its last run is the installation's: the cell says who sees it, not that there was none.
    expect(rows[1]).toContain('Administrators only');
    expect(text(root)).toContain('New cleanup rule');
  });

  it("R-UI-174 the tab's rules, runs and scheduled versions hold the widest stamp in their columns of times, so midnight keeps their form", async () => {
    // A run started today reads "Today 23:49", the same run after midnight "14.12.2026 23:49" (Q-UI-2145); a rule's When says its next
    // run after its schedule, "Next run today 23:49" until midnight (Q-UI-2419).
    const today = new Date().toISOString();
    const { root } = await renderScreen(RepositoryCleanup, {
      inputs: { project: 'web', key: 'npm-internal', format: 'npm' },
      setup: (g) => {
        cleanup(g).stored = [cleanupRule({ marks: 1, lastRun: cleanupRun(), nextRunAt: today })];
        cleanup(g).runList = [cleanupRun({ queuedAt: today, startedAt: today }), cleanupRun({ id: 'b' })];
        cleanup(g).markList = [cleanupMark({ markedAt: today, executeAt: '2026-12-28T23:49:00Z' })];
      },
    });
    const columns = (table: string): string[] =>
      [...root.querySelectorAll(`${table} thead th`)].filter((th) => th.classList.contains('time-column')).map((th) => text(th));
    expect(columns('quader-cleanup-rules')).toEqual(['When']);
    expect(text(root.querySelector('quader-cleanup-rules tbody')!)).toMatch(/Next run today \d\d:\d\d/);
    expect(columns('quader-cleanup-runs')).toEqual(['Started']);
    expect(columns('quader-cleanup-marks')).toEqual(['Scheduled on', expect.stringContaining('Deletion on')]);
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
      'Every enabled rule of every repository and of the instance stops running and deleting what it scheduled. Every open run stops too: a waiting run at once, a running one before its next batch.',
    ]);
    expect(cleanup(get).calls.map((c) => c.op)).toEqual(['disableAll']);
    expect(get(Notifier).notices().map((n) => n.text)).toContain('1\u00a0cleanup rule is disabled. 2\u00a0open runs stop.');
    expect(cleanup(get).runList.map((r) => r.status)).toEqual(['stopping', 'stopped', 'completed']);
  });
});

describe("The badge Deletion scheduled on every format's versions and files (R-STOR-041, R-UI-282)", () => {
  const acts = { provide: CLEANUP_MARK_ACTS, useValue: { component: CleanupMarkActs, offered: signal(true) } };
  const mark = (over: Partial<ScheduledDeletion> = {}): ScheduledDeletion => ({
    scheduled: true,
    markId: 'm1',
    rule: 'stale-versions',
    scope: 'repository',
    repository: 'web/npm-internal',
    markedAt: '2026-12-05T02:30:00Z',
    executeAt: '2027-12-19T02:30:00Z',
    ...over,
  });
  /** A reader who may do what `allowed` names (`<repository> <action>`) and holds `roles`. */
  const reader = (allowed: readonly string[], roles: readonly string[] = []) => (get: Get) => {
    const session = get(SessionApi) as FakeSessionApi;
    session.meResult = { ...(session.meResult as object), roles: [...roles] } as never;
    session.allow = (c) => allowed.includes(`${c.repository} ${c.action}`);
  };
  const tipOf = (el: Element): string => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? '';

  it("R-UI-282 a holder of manage and delete in the mark's repository has the rule's link and Keep", async () => {
    const { root, fixture, get } = await renderScreen(CleanupBadge, {
      providers: [acts],
      inputs: { cleanup: mark() },
      setup: reader(['web/npm-internal delete', 'web/npm-internal manage']),
    });
    const badge = root.querySelector('[data-testid="cleanup-badge"]')!;
    expect(text(badge)).toMatch(/^auto_deleteDeletion scheduled for 19\.12\.2027 \d\d:30$/);
    expect(tipOf(badge)).toMatch(/^Scheduled for deletion on .* by the cleanup rule stale-versions\. It is deleted on .*, unless a client downloads it/);
    expect(root.querySelector('[data-testid="cleanup-rule"]')?.getAttribute('href')).toBe('/projects/web/repositories/npm-internal/cleanup/stale-versions');
    expect(text(root.querySelector('[data-testid="cleanup-rule"]')!)).toBe('Rule stale-versions');
    expect((get(SessionApi) as FakeSessionApi).checkCalls.flat()).toEqual([
      { repository: 'web/npm-internal', action: 'delete' },
      { repository: 'web/npm-internal', action: 'manage' },
    ]);
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-keep"]')!.click());
    expect(cleanup(get).calls).toEqual([{ op: 'keep', body: 'm1' }]);
    expect(get(Notifier).notices().map((n) => n.text)).toContain('The version is kept: the rule no longer schedules it for deletion.');
  });

  it("R-UI-282 a plain reader has the badge alone, the rule named by its tooltip; Keep and the link are decided in the mark's repository only", async () => {
    const plain = await renderScreen(CleanupBadge, { providers: [acts], inputs: { cleanup: mark() }, setup: reader([]) });
    expect(plain.root.querySelector('[data-testid="cleanup-badge"]')).not.toBeNull();
    expect(plain.root.querySelector('[data-testid="cleanup-rule"], [data-testid="cleanup-keep"]')).toBeNull();
    expect(tipOf(plain.root.querySelector('[data-testid="cleanup-badge"]')!)).toContain('by the cleanup rule stale-versions.');
    // Who may delete and manage in another repository that holds the version gets neither here (Q-UI-2153).
    const elsewhere = await renderScreen(CleanupBadge, { providers: [acts], inputs: { cleanup: mark() }, setup: reader(['web/npm-remote delete', 'web/npm-remote manage']) });
    expect(elsewhere.root.querySelector('[data-testid="cleanup-rule"], [data-testid="cleanup-keep"]')).toBeNull();
    // Who may delete but not manage keeps it without the rule's link.
    const deleter = await renderScreen(CleanupBadge, { providers: [acts], inputs: { cleanup: mark() }, setup: reader(['web/npm-internal delete']) });
    expect(deleter.root.querySelector('[data-testid="cleanup-keep"]')).not.toBeNull();
    expect(deleter.root.querySelector('[data-testid="cleanup-rule"]')).toBeNull();
  });

  it("R-UI-282 an instance-wide rule links the admin area's page for an administrator alone, and a row of a list names no rule", async () => {
    const instance = mark({ scope: 'instance', rule: 'stale-everywhere', executeAt: null });
    const admin = await renderScreen(CleanupBadge, { providers: [acts], inputs: { cleanup: instance }, setup: reader([], ['admin']) });
    expect(admin.root.querySelector('[data-testid="cleanup-rule"]')?.getAttribute('href')).toBe('/admin/cleanup/stale-everywhere');
    expect(text(admin.root.querySelector('[data-testid="cleanup-badge"]')!)).toBe('auto_deleteDeletion scheduled');
    const manager = await renderScreen(CleanupBadge, { providers: [acts], inputs: { cleanup: instance }, setup: reader(['web/npm-internal delete', 'web/npm-internal manage']) });
    expect(manager.root.querySelector('[data-testid="cleanup-rule"]')).toBeNull();
    const row = await renderScreen(CleanupBadge, {
      providers: [acts],
      inputs: { cleanup: mark(), compact: true },
      setup: reader(['web/npm-internal delete', 'web/npm-internal manage']),
    });
    expect(text(row.root.querySelector('[data-testid="cleanup-badge"]')!)).toMatch(/^auto_deleteDeletion 19\.12\.2027 /);
    expect(row.root.querySelector('[data-testid="cleanup-rule"]')).toBeNull();
    expect(row.root.querySelector('[data-testid="cleanup-keep"]')).not.toBeNull();
  });

  it("R-STOR-041 a file of a version carries its version's mark: the badge leads to the version, and Keep keeps the version", async () => {
    const { root, fixture, get } = await renderScreen(CleanupBadge, {
      providers: [acts],
      inputs: { cleanup: mark({ version: { format: 'npm', key: '@acme/w', name: '@acme/w', version: '1.0.0' } }), file: true },
      setup: reader(['web/npm-internal delete']),
    });
    const badge = root.querySelector('a[data-testid="cleanup-badge"]')!;
    expect(badge.getAttribute('href')).toBe('/projects/web/packages/npm/@acme/w@1.0.0');
    expect(tipOf(badge)).toMatch(/^The file is deleted with its version @acme\/w 1\.0\.0\. Scheduled for deletion on /);
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-keep"]')!.click());
    expect(get(Notifier).notices().map((n) => n.text)).toContain('The version is kept: the rule no longer schedules it for deletion.');
  });

  it("R-STOR-041 a recipe revision's mark: the tooltip says what goes with it, and Keep keeps the revision", async () => {
    const { root, fixture, get } = await renderScreen(CleanupBadge, {
      providers: [acts],
      inputs: { cleanup: mark(), revision: true, compact: true },
      setup: reader(['web/npm-internal delete']),
    });
    expect(tipOf(root.querySelector('[data-testid="cleanup-badge"]')!)).toMatch(
      /^This recipe revision is deleted with its binaries; the version's other revisions stay\. Scheduled for deletion on /,
    );
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="cleanup-keep"]')!.click());
    expect(get(Notifier).notices().map((n) => n.text)).toContain('The revision is kept: the rule no longer schedules it for deletion.');
  });

  it('R-STOR-041 draws nothing for a version without a mark, and no act without the place', async () => {
    const none = await renderScreen(CleanupBadge, { inputs: { cleanup: null } });
    expect(none.root.querySelector('[data-testid="cleanup-badge"]')).toBeNull();
    const bare = await renderScreen(CleanupBadge, { inputs: { cleanup: mark({ scope: 'instance', rule: 'r', executeAt: null }) } });
    expect(text(bare.root)).toBe('auto_deleteDeletion scheduled');
    expect(bare.root.querySelector('[data-testid="cleanup-keep"], [data-testid="cleanup-rule"]')).toBeNull();
  });
});
