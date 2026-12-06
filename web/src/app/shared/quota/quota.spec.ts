import { ApiError } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { StorageQuotaApi } from '../../api/storage-quota-api';
import { ADMIN_CAPABILITIES } from '../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { FakeStorageQuotaApi } from '../../api/testing/fakes-storage-quota';
import { describeProblem } from '../../core/http/problem-messages';
import { ProjectSettings } from '../../features/projects/project-settings';
import { RepositoryQuotaNotice, fullestQuota } from '../../features/repositories/content/repository-quota-notice';
import { RepositoryList } from '../../features/repositories/repository-list';
import { RepositoryStorageQuotaSection } from '../../features/repositories/repository-storage-quota';
import { expectAccessible, openSection, renderScreen, saveButton, settle, text } from '../../testing/screen';
import { quotaPercent, quotaTone, readSizeField, sizeFieldOf } from './quota-model';

const MiB = 1024 ** 2;
/** An instance administrator: the capabilities of the fakes and `limits:write`. */
const ADMIN = [...ADMIN_CAPABILITIES, 'limits:write'];
const GiB = 1024 ** 3;

describe('Storage quotas on the screens (R-STOR-029)', () => {
  it('R-STOR-029 the tone is neutral below 80 %, the warning from 80 %, the danger from 100 %, and the share is rounded down', () => {
    expect(quotaTone(0.79)).toBe('neutral');
    expect(quotaTone(0.8)).toBe('warn');
    expect(quotaTone(1)).toBe('bad');
    expect(quotaTone(1.4)).toBe('bad');
    expect(quotaPercent(0.996)).toBe(99);
    expect(quotaPercent(0.001)).toBe(1);
    expect(quotaPercent(1.25)).toBe(125);
  });

  it('R-STOR-029 the size field reads a number in its unit, empty as none, and refuses less than 1 MiB', () => {
    expect(readSizeField('', 'GiB')).toEqual({ ok: true, bytes: null });
    expect(readSizeField('50', 'GiB')).toEqual({ ok: true, bytes: 50 * GiB });
    expect(readSizeField('1,5', 'TiB')).toEqual({ ok: true, bytes: 1.5 * 1024 ** 4 });
    expect(readSizeField('0.5', 'MiB').ok).toBe(false);
    expect(readSizeField('ten', 'GiB').ok).toBe(false);
    expect(sizeFieldOf(50 * GiB, 'en-US')).toEqual({ text: '50', unit: 'GiB' });
    expect(sizeFieldOf(768 * MiB, 'en-US')).toEqual({ text: '768', unit: 'MiB' });
    expect(sizeFieldOf(1.5 * 1024 ** 4, 'de')).toEqual({ text: '1,5', unit: 'TiB' });
    expect(sizeFieldOf(null, 'en-US')).toEqual({ text: '', unit: 'GiB' });
  });

  it('R-STOR-029 a 507 quota_exceeded says the repository or the project, its quota and what it holds', () => {
    const refusal = (members: Record<string, unknown>): ApiError =>
      new ApiError(507, { code: 'quota_exceeded', detail: 'The storage quota …', requestId: 'r', ...members }, 'r');
    expect(describeProblem(refusal({ quota: 'web/npm-local', scope: 'repository', limitBytes: 10 * MiB, usedBytes: 10 * MiB })).text).toBe(
      'The storage quota of the repository web/npm-local is reached: it holds 10.0\u00a0MiB of 10.0\u00a0MiB, so the upload was refused. Delete content, or ask whoever configures the repository to raise the quota.',
    );
    expect(describeProblem(refusal({ quota: 'web', scope: 'project', limitBytes: 50 * GiB, usedBytes: 49 * GiB })).text).toBe(
      'The upload would take the project web above its storage quota: it holds 49.0\u00a0GiB of 50.0\u00a0GiB. Delete content, or ask an administrator to raise the quota.',
    );
    expect(describeProblem(refusal({})).text).toContain('A storage quota is reached');
    // The capacity guard's refusal names the installation's storage and its level.
    expect(describeProblem(refusal({ quota: 'system', scope: 'system', limitBytes: 95 * GiB, usedBytes: 96 * GiB })).text).toBe(
      "The installation's storage is full: it holds 96.0 GiB, and uploads and new downloads into a cache are refused from 95.0 GiB. Delete content, or ask an administrator to raise the level or the capacity.",
    );
  });

  it('R-STOR-029 the project settings: Size against the quota with its meter, and the section Storage quota sets, replaces and removes it', async () => {
    const r = await renderScreen(ProjectSettings, {
      inputs: { project: 'web' },
      capabilities: ADMIN,
      setup: (get) => {
        (get(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ logicalBytes: 1 * GiB })];
        const quotas = get(StorageQuotaApi) as FakeStorageQuotaApi;
        quotas.used.set('web', 4 * GiB);
        quotas.quotas.set('web', { bytes: 5 * GiB, version: 3 });
      },
    });
    const size = [...r.root.querySelectorAll('dt')].find((t) => text(t) === 'Size')!.nextElementSibling!;
    // The quota's read counts every repository: 4 GiB, not the caller's 1 GiB.
    expect(text(size)).toBe('4.0 GiB of 5.0 GiB');
    expect(size.querySelector('[role="meter"]')!.getAttribute('aria-label')).toBe('4.0\u00a0GiB of 5.0\u00a0GiB, 80\u00a0%');
    expect(size.querySelector('.fill')!.getAttribute('data-tone')).toBe('warn');

    await openSection(r.fixture, r.root, 'Storage quota');
    const field = r.root.querySelector<HTMLInputElement>('quader-project-storage-quota input[name="quota"]')!;
    expect(field.value).toBe('5');
    field.value = '8';
    field.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    saveButton(r.root, 'storage quota').click();
    await settle(r.fixture);
    const fake = r.get(StorageQuotaApi) as FakeStorageQuotaApi;
    expect(fake.calls.at(-1)).toEqual({ op: 'set', project: 'web', bytes: 8 * GiB, etag: '"3"' });
    expect(text(size)).toBe('4.0 GiB of 8.0 GiB');

    field.value = '';
    field.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    saveButton(r.root, 'storage quota').click();
    await settle(r.fixture);
    expect(fake.calls.at(-1)).toEqual({ op: 'remove', project: 'web', etag: '"4"' });
    expect(text(size)).toBe('4.0 GiB');
    await expectAccessible(r.root);
  });

  it('R-STOR-029 a project without a quota is set without If-Match, and a value under 1 MiB is refused in the field', async () => {
    const r = await renderScreen(ProjectSettings, { inputs: { project: 'web' }, capabilities: ADMIN });
    await openSection(r.fixture, r.root, 'Storage quota');
    const field = r.root.querySelector<HTMLInputElement>('quader-project-storage-quota input[name="quota"]')!;
    expect(field.value).toBe('');
    expect(field.placeholder).toBe('No quota');
    field.value = '0.1';
    field.dispatchEvent(new Event('input'));
    const unit = r.root.querySelector<HTMLSelectElement>('quader-project-storage-quota select')!;
    unit.value = 'MiB';
    unit.dispatchEvent(new Event('change'));
    await settle(r.fixture);
    saveButton(r.root, 'storage quota').click();
    await settle(r.fixture);
    const fake = r.get(StorageQuotaApi) as FakeStorageQuotaApi;
    expect(fake.calls).toEqual([]);
    expect(text(r.root.querySelector('quader-project-storage-quota .field-error')!)).toContain('at least 1 MiB');
    field.value = '512';
    field.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    saveButton(r.root, 'storage quota').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual([{ op: 'set', project: 'web', bytes: 512 * MiB, etag: null }]);
  });

  it('R-STOR-029 without limits:write there is no section; a set quota is a read-only line, none says nothing', async () => {
    const r = await renderScreen(ProjectSettings, {
      inputs: { project: 'web' },
      capabilities: ['projects:read'],
      setup: (get) => {
        const quotas = get(StorageQuotaApi) as FakeStorageQuotaApi;
        quotas.used.set('web', 6 * GiB);
        quotas.quotas.set('web', { bytes: 5 * GiB, version: 1 });
        quotas.cached.set('web', 2 * GiB);
      },
    });
    expect(r.root.querySelector('quader-project-storage-quota')).toBeNull();
    const terms = [...r.root.querySelectorAll('dt')];
    const line = terms.find((t) => text(t) === 'Storage quota')!.nextElementSibling!;
    expect(text(line)).toBe('5.0 GiB, set by an administrator');
    const size = terms.find((t) => text(t) === 'Size')!.nextElementSibling!;
    expect(size.querySelector('.fill')!.getAttribute('data-tone')).toBe('bad');
    expect(text(size.querySelector('.bad')!)).toBe('errorQuota reached');
    expect(text(size)).toContain("Uploads to the project's repositories are refused.");
    // A cache fill is never refused and counts (the owner's choice of 2026-12-06): the line says how much of the figure it is.
    expect(text(size)).toContain("2.0 GiB of it is cached content of the project's remote repositories, which a quota does not refuse.");

    const none = await renderScreen(ProjectSettings, { inputs: { project: 'web' }, capabilities: ['projects:read'] });
    expect([...none.root.querySelectorAll('dt')].some((t) => text(t) === 'Storage quota')).toBe(false);
  });

  it('R-STOR-029 the repository list shows the meter only where a quota is set, the exact figures its title', async () => {
    const { root } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.sizes.set('web/releases', 9 * MiB);
        fake.quotas.set('web/releases', 10 * MiB);
      },
    });
    const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
    const column = heads.findIndex((h) => text(h).replace(/info$/, '').trim() === 'Size');
    const cell = (key: string): Element =>
      [...[...root.querySelectorAll('tbody tr')].find((tr) => text(tr).includes(key))!.querySelectorAll('th, td')][column]!;
    expect(cell('releases').getAttribute('title')).toBe('9.0\u00a0MiB of 10.0\u00a0MiB, 90\u00a0%');
    expect(cell('releases').querySelector('.fill')!.getAttribute('data-tone')).toBe('warn');
    expect(text(cell('releases'))).toBe('9.0 MiB');
    expect(cell('generic-local').querySelector('[role="meter"]')).toBeNull();
    expect(cell('generic-local').getAttribute('title')).toBe('734,003,200\u00a0B');
  });

  it("R-STOR-029 a local repository's section Storage quota emits the bytes, or null for an emptied field", async () => {
    const r = await renderScreen(RepositoryStorageQuotaSection, {
      inputs: { project: 'web', repository: 'npm-local', stored: 2 * GiB, canChange: true },
      setup: (get) => {
        (get(StorageQuotaApi) as FakeStorageQuotaApi).repositories.set('web/npm-local', {
          quotaBytes: 2 * GiB,
          usedBytes: 1 * GiB,
          scheduledBytes: 0,
          reached: false,
        });
      },
    });
    const saved = vi.spyOn(r.fixture.componentInstance.save, 'emit');
    expect(text(r.root.querySelector('.toggle')!)).toContain('1.0 GiB of 2.0 GiB');
    await openSection(r.fixture, r.root, 'Storage quota');
    const field = r.root.querySelector<HTMLInputElement>('input[name="quota"]')!;
    expect(field.value).toBe('2');
    field.value = '';
    field.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    saveButton(r.root, 'storage quota').click();
    expect(saved.mock.calls).toEqual([[null]]);

    const reader = await renderScreen(RepositoryStorageQuotaSection, { inputs: { project: 'web', repository: 'npm-local', stored: 2 * GiB, canChange: false } });
    await openSection(reader.fixture, reader.root, 'Storage quota');
    expect(reader.root.querySelector<HTMLInputElement>('input[name="quota"]')!.readOnly).toBe(true);
    expect(reader.root.querySelector('button[type="submit"]')).toBeNull();
  });

  it("R-STOR-029 the repository page's line: from 80 % the fuller quota, at 100 % that uploads are refused, the scheduled bytes and Cleanup", async () => {
    expect(fullestQuota({ repository: 'web/a', quotaBytes: 10, usedBytes: 7, scheduledBytes: 0, reached: false }, 'web')).toBeNull();
    const r = await renderScreen(RepositoryQuotaNotice, {
      inputs: { project: 'web', repository: 'npm-local' },
      setup: (get) => {
        const fake = get(StorageQuotaApi) as FakeStorageQuotaApi;
        fake.repositories.set('web/npm-local', { quotaBytes: 10 * GiB, usedBytes: 8.5 * GiB, scheduledBytes: 1.5 * GiB, reached: false });
        fake.used.set('web', 52 * GiB);
        fake.quotas.set('web', { bytes: 50 * GiB, version: 1 });
      },
    });
    const line = r.root.querySelector('[data-testid="quota-notice"]')!;
    expect(text(line)).toContain(
      'The project web has reached its storage quota: it holds 52.0 GiB of 50.0 GiB. Uploads to its repositories are refused.',
    );
    expect(text(line)).toContain("Its cleanup rules' scheduled deletions would free 1.5 GiB.");
    expect(line.querySelector('a')!.getAttribute('href')).toBe('/projects/web/repositories/npm-local/cleanup');

    const own = await renderScreen(RepositoryQuotaNotice, {
      inputs: { project: 'web', repository: 'npm-local' },
      setup: (get) => {
        const fake = get(StorageQuotaApi) as FakeStorageQuotaApi;
        fake.forbidden.add('web');
        fake.repositories.set('web/npm-local', { quotaBytes: 10 * GiB, usedBytes: 9 * GiB, scheduledBytes: 0, reached: false });
      },
    });
    expect(text(own.root.querySelector('[data-testid="quota-notice"]')!)).toContain(
      'This repository is near its storage quota: it holds 9.0 GiB of 10.0 GiB (90 %).',
    );
    expect(text(own.root)).not.toContain('scheduled deletions');
  });
});
