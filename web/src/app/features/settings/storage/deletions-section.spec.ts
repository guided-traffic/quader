import { describe, expect, it } from 'vitest';
import { ApiError } from '../../../api/problem';
import { DeletionsApi } from '../../../api/system-api';
import { FakeDeletionsApi, samplePause } from '../../../api/testing/fakes';
import { Notifier } from '../../../core/notifier';
import { expectAccessible, renderScreen, settle, text } from '../../../testing/screen';
import { formatSize } from '../../packages/format-size';
import { StoragePage } from './storage-page';
import { pauseOrphans, pauseWaiting } from './storage-model';

/**
 * The deletion pause on Settings › Storage (api-and-ui.md R-UI-262, backup-and-restore.md Q-BAK-130, Q-UI-1830) over the in-memory fakes:
 * nothing while deletions run; the notice with since, why and what waits; **Resume deletions** for an instance administrator only,
 * behind a confirmation that sends the request itself and keeps a refusal with everything it carried.
 */

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const deletions = (get: Get) => get(DeletionsApi) as FakeDeletionsApi;
const notice = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="deletions-paused"]');
const dialog = () => document.querySelector<HTMLElement>('quader-resume-deletions-dialog');
const buttonIn = (el: ParentNode, label: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === label);

describe('The deletion pause on Settings › Storage (R-UI-262)', () => {
  it('R-UI-047 one orphan is said in the singular, many with their count grouped', () => {
    const restore = { backupId: 'b', orphans: 1, orphanBytes: 2048 };
    expect(pauseWaiting(restore, formatSize)).toBe('Nothing is deleted. 1\u00a0object (2.0\u00a0KiB) the restored database does not reference waits for the orphan sweep.');
    expect(pauseOrphans({ ...restore, orphans: 12_345 }, formatSize)).toBe('12,345\u00a0objects (2.0\u00a0KiB) the restored database does not reference');
  });

  it('R-UI-262 while deletions run the page says nothing of them', async () => {
    const { root } = await renderScreen(StoragePage);
    expect(notice(root)).toBeNull();
    expect(text(root)).not.toContain('Deletions paused');
  });

  it('R-UI-262 R-BAK-025 a restore\'s pause names since when, the backup and the objects that wait for the orphan sweep, above the figures', async () => {
    const { root } = await renderScreen(StoragePage, { setup: (get) => (deletions(get).current = samplePause()) });
    const n = notice(root)!;
    expect(text(n.querySelector('h2')!)).toContain('Deletions paused since 07.12.2026');
    expect(text(n)).toContain('Restore of backup 20261206T020000Z-4f1c onto existing blob stores');
    expect(text(n)).toContain('Nothing is deleted. 1,284 objects (6.8 GiB) the restored database does not reference wait for the orphan sweep.');
    expect(n.compareDocumentPosition(root.querySelector('.figures-line')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(buttonIn(n, 'Resume deletions')).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-HA-025 a pause set by hand shows its reason as written and says that nothing is deleted', async () => {
    const { root } = await renderScreen(StoragePage, {
      setup: (get) => (deletions(get).current = { paused: true, since: '2026-12-07T09:12:40Z', reason: 'restore drill of the platform team' }),
    });
    const n = notice(root)!;
    expect(n.querySelector('p[translate="no"]')?.textContent).toBe('restore drill of the platform team');
    expect(text(n)).toContain('Nothing is deleted from the storage until deletions resume.');
  });

  it('R-UI-262 R-HA-025 a reader who is no instance administrator sees the pause and is offered no resume', async () => {
    const { root } = await renderScreen(StoragePage, {
      capabilities: ['settings:read'],
      setup: (get) => (deletions(get).current = samplePause()),
    });
    expect(notice(root)).toBeTruthy();
    expect(buttonIn(notice(root)!, 'Resume deletions')).toBeUndefined();
  });

  it('R-UI-262 R-HA-025 Resume deletions asks first, names the condition, resumes in the dialog, and the notice goes', async () => {
    const { root, fixture, get } = await renderScreen(StoragePage, { setup: (g) => (deletions(g).current = samplePause()) });
    buttonIn(notice(root)!, 'Resume deletions')!.click();
    await settle(fixture);
    const d = dialog()!;
    expect(text(d.querySelector('h2')!)).toBe('Resume deletions?');
    expect(text(d)).toContain('Restore of backup 20261206T020000Z-4f1c onto existing blob stores');
    expect(text(d)).toContain('1,284 objects (6.8 GiB) the restored database does not reference');
    expect(text(d)).toContain('Resume only once the old installation is stopped for good');
    expect(deletions(get).resumes).toBe(0);
    buttonIn(d, 'Resume deletions')!.click();
    await settle(fixture);
    await settle(fixture);
    expect(deletions(get).resumes).toBe(1);
    expect(dialog()).toBeNull();
    expect(notice(root)).toBeNull();
    expect(get(Notifier).notices().map((n) => n.text)).toContain('Deletions resumed. The next runs delete again.');
  });

  it('R-BAK-025 while an installation the restore replaced still signals, the notice names its last signal and offers no resume', async () => {
    const { root } = await renderScreen(StoragePage, {
      setup: (get) =>
        (deletions(get).current = {
          ...samplePause(),
          predecessors: [
            { connection: 'default', incarnation: 'a1', seenAt: '2026-12-14T10:01:00Z' },
            { connection: 'archive', incarnation: 'a1', seenAt: '2026-12-14T10:02:00Z' },
          ],
        }),
    });
    const n = notice(root)!;
    const p = n.querySelector<HTMLElement>('[data-testid="deletions-predecessor"]')!;
    expect(text(p)).toContain('An installation the restore replaced still runs: it last signalled on connection archive at');
    expect(text(p)).toContain('deletions can be resumed 10 minutes after its last signal');
    expect(buttonIn(n, 'Resume deletions')).toBeUndefined();
    await expectAccessible(root);
  });

  it('R-UI-216 a refused resume stays in the dialog with everything the answer carried, and the pause stays', async () => {
    const { root, fixture, get } = await renderScreen(StoragePage, {
      setup: (g) => {
        deletions(g).current = samplePause();
        deletions(g).resumeFailure = new ApiError(503, { code: 'unavailable', title: 'Service unavailable', detail: 'The installation is in read-only mode.' }, 'req-7');
      },
    });
    buttonIn(notice(root)!, 'Resume deletions')!.click();
    await settle(fixture);
    buttonIn(dialog()!, 'Resume deletions')!.click();
    await settle(fixture);
    expect(text(dialog()!.querySelector('quader-error-notice')!)).toContain('read-only mode');
    expect(deletions(get).resumes).toBe(0);
    expect(notice(root)).toBeTruthy();
  });

  it('R-UI-213 the notice comes and goes with the page\'s own reads, without a reload', async () => {
    const { root, fixture, get } = await renderScreen(StoragePage);
    expect(notice(root)).toBeNull();
    deletions(get).current = samplePause();
    await (fixture.componentInstance as unknown as { refresh(): Promise<void> }).refresh();
    await settle(fixture);
    expect(notice(root)).toBeTruthy();
  });
});
