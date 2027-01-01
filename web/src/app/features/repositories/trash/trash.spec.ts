import { Router } from '@angular/router';
import { JobsApi } from '../../../api/jobs-api';
import { SessionApi } from '../../../api/session-api';
import { TrashApi } from '../../../api/trash-api';
import { FakeSessionApi } from '../../../api/testing/fakes';
import { FakeJobsApi, sampleJob } from '../../../api/testing/fakes-catalog';
import { FakeTrashApi, restoreResult, trashEntry, trashOperation } from '../../../api/testing/fakes-trash';
import { Notifier } from '../../../core/notifier';
import { answerOf, button, expectAccessible, renderScreen, settle, text, type } from '../../../testing/screen';
import { AdminTrash } from './admin-trash';
import { RepositoryTrash } from './repository-trash';
import { TrashDeletion } from './trash-deletion';

// The trash screens (api-and-ui.md R-UI-014, Q-UI-516, Q-UI-2076) over the fake trash API: a repository's page with one row per deletion
// named by what was deleted, its files with their checksums in the row's details, the restore that removes the row, the restore that
// meets a taken path and offers Restore and replace, the restore's job, Delete permanently after its question; the admin area's page with
// the repository column and Empty trash can behind the word `empty`. The components in jsdom, about a second for the file.

const LIB = trashOperation({ id: 'op-lib', repository: 'web/npm-local', path: 'lib/-/lib-4.3.0.tgz', package: 'lib', version: '4.3.0', bytes: 18342 });
const MSI = trashOperation({ id: 'op-msi', repository: 'web/generic-local', path: 'installers/1.4', items: 3, bytes: 3 * 48211 });

async function openRepository(setup: (trash: FakeTrashApi, session: FakeSessionApi) => void = () => undefined) {
  const screen = await renderScreen(RepositoryTrash, {
    inputs: { project: 'web', key: 'generic-local' },
    setup: (get) => {
      const trash = get(TrashApi) as FakeTrashApi;
      // A version in a generic repository: the screen names a deletion by what the server says, whatever the format.
      trash.deletions = [MSI, { ...LIB, repository: 'web/generic-local' }];
      trash.entries = [
        trashEntry({ id: 1, operationId: 'op-msi', path: 'installers/1.4/QuaderSetup.msi' }),
        trashEntry({ id: 2, operationId: 'op-msi', path: 'installers/1.4/QuaderSetup.msi.sig', size: 512 }),
        trashEntry({ id: 3, operationId: 'op-msi', path: 'installers/1.4/notes.txt', size: 120 }),
      ];
      vi.spyOn(get(Router), 'navigate').mockResolvedValue(true);
      setup(trash, get(SessionApi) as FakeSessionApi);
    },
  });
  await settle(screen.fixture);
  return { ...screen, trash: screen.get(TrashApi) as FakeTrashApi };
}

const rows = (root: HTMLElement) => [...root.querySelectorAll<HTMLTableRowElement>('tr[data-testid="trash-row"]')];
const confirmButton = (label: string) =>
  [...document.body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === label)!;

describe('The trash screens', () => {
  it('R-UI-014 a repository\'s trash can lists its deletions, each named by what was deleted, with who, size and the days it is kept', async () => {
    const { root, trash } = await openRepository();
    expect(text(root.querySelector('h1')!)).toBe('Trash can');
    expect(text(root)).toContain('What was deleted in generic-local, kept for 14 days before it is removed for good.');
    expect(trash.reads[0]).toEqual({ repository: 'web/generic-local', path: '' });
    const msi = rows(root).find((r) => text(r).includes('installers/1.4'))!;
    expect(text(msi.querySelector('th .name-text')!)).toBe('installers/1.4 3 files');
    expect(text(msi)).toContain('Deleted by anna');
    expect(text(msi)).toContain('141.2 KiB');
    // No repository column on the repository's own page.
    expect(root.querySelector('td.repository')).toBeNull();
    await expectAccessible(root);
  });

  it('R-UI-014 R-UI-283 a row\'s details list its files with their checksums behind a button, never a hash as a name', async () => {
    const { root, fixture } = await openRepository();
    const msi = rows(root).find((r) => text(r).includes('installers/1.4'))!;
    msi.querySelector<HTMLButtonElement>('[data-testid="trash-row-toggle"]')!.click();
    await settle(fixture);
    const details = root.querySelector('[data-testid="trash-details"]')!;
    // Each file below the deleted folder by its path in it.
    expect([...details.querySelectorAll('.file-name')].map(text)).toEqual(['QuaderSetup.msi', 'QuaderSetup.msi.sig', 'notes.txt']);
    expect(details.querySelectorAll('quader-hash-details')).toHaveLength(3);
    expect(text(details)).not.toContain('9f2c1d0b');
    await expectAccessible(root);
  });

  it('R-UI-014 R-UI-283 an image deleted with its tag is named by its tag, and its manifest and tag by the image, never by a digest', async () => {
    const digest = 'sha256:' + 'ab'.repeat(32);
    const { root, fixture } = await openRepository((trash) => {
      trash.deletions = [trashOperation({ id: 'op-app', repository: 'web/generic-local', path: `app/_manifests/${digest}`, package: 'app', version: 'latest', items: 2 })];
      trash.entries = [
        trashEntry({ id: 7, operationId: 'op-app', path: `app/_manifests/${digest}` }),
        trashEntry({ id: 8, operationId: 'op-app', path: 'app/_tags/latest' }),
      ];
    });
    expect(text(rows(root)[0]!.querySelector('th .name-text')!)).toBe('app latest 2 files');
    rows(root)[0]!.querySelector<HTMLButtonElement>('[data-testid="trash-row-toggle"]')!.click();
    await settle(fixture);
    const details = root.querySelector('[data-testid="trash-details"]')!;
    expect([...details.querySelectorAll('.file-name')].map(text)).toEqual(['Manifest of image app', 'Tag latest of image app']);
  });

  it('R-UI-014 R-REPO-048 a restore whose package stands in front of a remote repository\'s says so above the list, by name, until the next one', async () => {
    const front = { repository: 'web/generic-local', claimed: false, pairs: [{ virtual: 'web/all', remote: 'web/remote' }], more: false };
    const { root, fixture } = await openRepository((trash) => {
      trash.restoreAnswer = (id) => ({ done: true, result: restoreResult(id === 'op-lib' ? { inFront: [front] } : {}) });
    });
    const restore = async (name: string) => {
      rows(root).find((r) => text(r).includes(name))!.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click();
      await settle(fixture);
    };
    await restore('lib');
    expect(text(root.querySelector('[data-testid="in-front"] .said')!)).toBe(
      'lib 4.3.0 With this version the package comes from web/generic-local first in web/all, before web/remote. To undo it, delete the version.',
    );
    expect(rows(root)).toHaveLength(1);
    await expectAccessible(root);
    await restore('installers/1.4');
    expect(root.querySelector('[data-testid="in-front"]')).toBeNull();
  });

  it('R-UI-014 R-UI-215 a deletion of more than eight files shows eight and links the count to the page of all its files', async () => {
    const { root, fixture } = await openRepository((trash) => {
      trash.deletions = [{ ...MSI, items: 9 }];
      trash.entries = Array.from({ length: 9 }, (_, i) => trashEntry({ id: i + 1, operationId: 'op-msi', path: `installers/1.4/f${i}.bin`, size: 1 }));
    });
    rows(root)[0]!.querySelector<HTMLButtonElement>('[data-testid="trash-row-toggle"]')!.click();
    await settle(fixture);
    expect(root.querySelectorAll('[data-testid="trash-details"] .file-name')).toHaveLength(8);
    const all = root.querySelector<HTMLAnchorElement>('[data-testid="trash-all-files"]')!;
    expect(text(all)).toBe('and 1 more file');
    expect(all.getAttribute('href')).toBe('/projects/web/repositories/generic-local/trash/op-msi');
  });

  it('R-UI-014 R-UI-283 the page of one deletion names it, lists its files a page at a time with their checksums as details', async () => {
    // Sixty tiny entries: the fake's page is fifty, so Load more reads the last ten.
    const { root, fixture } = await renderScreen(TrashDeletion, {
      inputs: { project: 'web', key: 'generic-local', operation: 'op-msi' },
      setup: (get) => {
        const trash = get(TrashApi) as FakeTrashApi;
        trash.deletions = [{ ...MSI, items: 60 }];
        trash.entries = Array.from({ length: 60 }, (_, i) =>
          trashEntry({ id: i + 1, operationId: 'op-msi', path: `installers/1.4/f${String(i).padStart(2, '0')}.bin`, size: 1 }),
        );
      },
    });
    await settle(fixture);
    expect(text(root.querySelector('h1')!)).toBe('installers/1.4');
    expect(text(root)).toContain('The 60 files this deletion holds in the trash can of generic-local.');
    const files = () => [...root.querySelectorAll('[data-testid="trash-deletion-file"] th')].map(text);
    expect(files()).toHaveLength(50);
    expect(files()[0]).toBe('f00.bin');
    expect(text(root)).not.toContain('9f2c1d0b');
    await expectAccessible(root);
    await answerOf(fixture, () => button(root, 'Load more').click());
    expect(files()).toHaveLength(60);
    expect(files()[59]).toBe('f59.bin');
  });

  it('R-UI-014 the page of a deletion that is gone says so and leads back to the trash can', async () => {
    const { root, fixture } = await renderScreen(TrashDeletion, {
      inputs: { project: 'web', key: 'generic-local', operation: 'op-gone' },
    });
    await settle(fixture);
    expect(text(root.querySelector('h1')!)).toBe('Not in the trash can');
    expect(text(root.querySelector('[data-testid="trash-deletion-gone"]')!)).toContain('it was restored or deleted permanently');
    await expectAccessible(root);
  });

  it('R-UI-014 Restore brings a deletion back: the row goes and a status says so', async () => {
    const { root, fixture, trash } = await openRepository();
    const lib = rows(root).find((r) => text(r).includes('lib 4.3.0'))!;
    await answerOf(fixture, () => lib.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click());
    expect(trash.calls).toEqual([{ op: 'restore', operationId: 'op-lib', overwrite: false }]);
    expect(rows(root).map((r) => text(r.querySelector('th .name-text')!))).toEqual(['installers/1.4 3 files']);
  });

  it('R-UI-014 a restore that meets a taken path says why in the row and offers Restore and replace, which overwrites', async () => {
    const { root, fixture, trash } = await openRepository((t) => {
      t.restoreAnswer = (_, overwrite) => ({
        done: true,
        result: overwrite
          ? restoreResult({ restored: 3 })
          : restoreResult({
              restored: 0,
              skipped: 3,
              messages: [{ level: 'error', path: 'installers/1.4/QuaderSetup.msi', code: 'exists', text: 'Another file holds the path and overwrite is false.' }],
            }),
      });
    });
    const msi = () => rows(root).find((r) => text(r).includes('installers/1.4'));
    await answerOf(fixture, () => msi()!.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click());
    const answer = root.querySelector('[data-testid="trash-answer"]')!;
    expect(text(answer)).toContain('Not restored: its 3 files stay in the trash can.');
    expect(text(answer)).toContain('Another file is at this path now.');
    expect(text(answer)).toContain('Restore and replace');
    await expectAccessible(root);
    await answerOf(fixture, () => button(root, 'Restore and replace').click());
    expect(trash.calls.map((c) => c.overwrite)).toEqual([false, true]);
    expect(msi()).toBeUndefined();
    expect(root.querySelector('[data-testid="trash-answer"]')).toBeNull();
  });

  it('R-UI-014 R-UI-213 a restore above the synchronous bound shows its job in the row until it ends', async () => {
    const { root, fixture, get } = await openRepository((t) => {
      t.restoreAnswer = () => ({ done: false, job: { id: 'job-restore', kind: 'trash-restore', state: 'queued', href: '/api/v1/system/jobs/job-restore' } });
    });
    (get(JobsApi) as FakeJobsApi).jobList.push(sampleJob({ id: 'job-restore', kind: 'trash-restore', state: 'running', finishedAt: null, result: null }));
    const lib = rows(root).find((r) => text(r).includes('lib 4.3.0'))!;
    await answerOf(fixture, () => lib.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click());
    expect(root.querySelector('[data-testid="trash-answer"] quader-job-progress')).not.toBeNull();
    expect(lib.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.disabled).toBe(true);
  });

  it('R-UI-014 a restore whose job left files behind says why in the row, as its request would have', async () => {
    const { root, fixture, get } = await openRepository((t) => {
      t.restoreAnswer = () => ({ done: false, job: { id: 'job-restore', kind: 'trash-restore', state: 'queued', href: '/api/v1/system/jobs/job-restore' } });
    });
    const result = restoreResult({
      restored: 0,
      skipped: 1,
      messages: [{ level: 'error', path: 'lib/-/lib-4.3.0.tgz', code: 'shadows_remote_package', text: 'A remote repository serves the name.' }],
    });
    (get(JobsApi) as FakeJobsApi).jobList.push(sampleJob({ id: 'job-restore', kind: 'trash-restore', state: 'succeeded', result: { ...result } }));
    const lib = rows(root).find((r) => text(r).includes('lib 4.3.0'))!;
    await answerOf(fixture, () => lib.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click());
    await settle(fixture);
    const answer = root.querySelector('[data-testid="trash-answer"]')!;
    expect(text(answer)).toContain('Not restored: its file stays in the trash can.');
    expect(text(answer)).toContain('A remote repository beside it serves this package name now.');
    expect(answer.querySelector('quader-job-progress')).toBeNull();
    expect(get(Notifier).notices().map((n) => n.text)).not.toContain('lib 4.3.0 is restored.');
    await expectAccessible(root);
  });

  it('R-UI-014 a restore whose job brought everything back leaves no answer in the row and says so', async () => {
    const { root, fixture, get } = await openRepository((t) => {
      t.restoreAnswer = () => ({ done: false, job: { id: 'job-restore', kind: 'trash-restore', state: 'queued', href: '/api/v1/system/jobs/job-restore' } });
    });
    (get(JobsApi) as FakeJobsApi).jobList.push(sampleJob({ id: 'job-restore', kind: 'trash-restore', state: 'succeeded', result: { ...restoreResult({ restored: 1 }) } }));
    const lib = rows(root).find((r) => text(r).includes('lib 4.3.0'))!;
    await answerOf(fixture, () => lib.querySelector<HTMLButtonElement>('[data-testid="trash-restore"]')!.click());
    await settle(fixture);
    expect(root.querySelector('[data-testid="trash-answer"]')).toBeNull();
    expect(get(Notifier).notices().map((n) => n.text)).toContain('lib 4.3.0 is restored.');
  });

  it('R-UI-014 Delete permanently asks first, naming the deletion, and removes it', async () => {
    const { root, fixture, trash } = await openRepository();
    const lib = rows(root).find((r) => text(r).includes('lib 4.3.0'))!;
    lib.querySelector<HTMLButtonElement>('[data-testid="trash-acts"]')!.click();
    await settle(fixture);
    document.querySelector<HTMLButtonElement>('.cdk-overlay-container [data-testid="trash-remove"]')!.click();
    await settle(fixture);
    expect(text(document.body)).toContain('Delete lib 4.3.0 permanently?');
    expect(text(document.body)).toContain('Its file is removed for good and cannot be restored.');
    await answerOf(fixture, () => confirmButton('Delete permanently').click());
    expect(trash.calls).toEqual([{ op: 'remove', operationId: 'op-lib' }]);
    expect(rows(root)).toHaveLength(1);
  });

  it('R-UI-014 a caller without delete sees the deletions without their acts', async () => {
    const { root } = await openRepository((_, session) => {
      session.allow = (c) => c.action === 'deploy';
    });
    expect(rows(root)).toHaveLength(2);
    expect(root.querySelector('[data-testid="trash-restore"]')).toBeNull();
    expect(root.querySelector('[data-testid="trash-acts"]')).toBeNull();
  });

  it('R-UI-014 the trash can switched off says so: a deletion is final', async () => {
    const { root } = await openRepository((t) => {
      t.settingsValue = { enabled: false, retentionDays: 14 };
    });
    expect(text(root)).toContain('The trash can is off: a deletion in generic-local is final.');
  });

  it('R-UI-014 the admin area lists every repository\'s deletions with their repository, and Empty trash can asks for the word empty', async () => {
    const { root, fixture, get } = await renderScreen(AdminTrash, {
      setup: (g) => {
        (g(TrashApi) as FakeTrashApi).deletions = [MSI, LIB];
      },
    });
    await settle(fixture);
    const trash = get(TrashApi) as FakeTrashApi;
    expect(trash.reads.find((r) => !r.purgeFailed)).toEqual({ repository: undefined, path: undefined });
    expect(root.querySelector('[data-testid="trash-stuck"]')).toBeNull();
    expect([...root.querySelectorAll('td.repository a')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/web/repositories/generic-local/trash',
      '/projects/web/repositories/npm-local/trash',
    ]);
    await expectAccessible(root);
    root.querySelector<HTMLButtonElement>('[data-testid="trash-empty"]')!.click();
    await settle(fixture);
    expect(text(document.body)).toContain('Type the word to confirm');
    expect(confirmButton('Empty trash can').disabled).toBe(true);
    type(document.body.querySelector<HTMLInputElement>('#confirm-name')!, 'empty');
    await settle(fixture);
    await answerOf(fixture, () => confirmButton('Empty trash can').click());
    expect(trash.calls).toEqual([{ op: 'purge' }]);
    expect(root.querySelector('[data-testid="trash-empty-job"] quader-job-progress')).not.toBeNull();
  });

  it('R-UI-014 a deletion that could not be removed for good is counted, says why in its row, and an emptied trash can says what is left', async () => {
    const failure = {
      failures: 3,
      failedAt: '2026-12-22T09:47:00Z',
      retryAt: '2100-01-01T00:00:00Z',
      code: 'internal',
      reason: 'the version lib 4.3.0 has a row no file belongs to',
    };
    const { root, fixture, get } = await renderScreen(AdminTrash, {
      setup: (g) => {
        const trash = g(TrashApi) as FakeTrashApi;
        trash.deletions = [MSI, { ...LIB, purgeFailure: failure }];
        (g(JobsApi) as FakeJobsApi).jobList.push(sampleJob({ id: trash.purgeJob.id, kind: 'trash-purge', state: 'succeeded', result: { purged: 3, failed: 1 } }));
      },
    });
    await settle(fixture);
    const notice = root.querySelector<HTMLElement>('[data-testid="trash-stuck"]')!;
    expect(text(notice)).toContain('1 deletion could not be removed for good.');
    expect(root.querySelectorAll('[data-testid="trash-purge-failure"]')).toHaveLength(1);
    expect(text(root.querySelector<HTMLElement>('[data-testid="trash-purge-failure"]')!)).toContain('An error in Quader keeps it from being removed for good. The next attempt is');
    await expectAccessible(root);

    root.querySelector<HTMLButtonElement>('[data-testid="trash-stuck-only"]')!.click();
    await settle(fixture);
    expect(rows(root).map((r) => text(r).includes('lib 4.3.0'))).toEqual([true]);
    expect(text(root.querySelector<HTMLElement>('[data-testid="trash-stuck-only"]')!)).toContain('Show every deletion');

    root.querySelector<HTMLButtonElement>('[data-testid="trash-empty"]')!.click();
    await settle(fixture);
    type(document.body.querySelector<HTMLInputElement>('#confirm-name')!, 'empty');
    await settle(fixture);
    await answerOf(fixture, () => confirmButton('Empty trash can').click());
    await settle(fixture);
    expect(get(Notifier).notices().map((n) => n.text)).toContain('The trash can is emptied but for 1\u00a0deletion, which could not be removed.');
  });
});
