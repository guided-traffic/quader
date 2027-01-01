import { ApiError } from '../../api/problem';
import { RepositoriesApi, Repository } from '../../api/repositories-api';
import { SessionApi } from '../../api/session-api';
import { StorageQuotaApi } from '../../api/storage-quota-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeStorageQuotaApi } from '../../api/testing/fakes-storage-quota';
import {
  DEB_FORMAT,
  DEB_SETTINGS_SCHEMA,
  FakeRepositoriesApi,
  GENERIC_FORMAT,
  NUGET_FORMAT,
  OCI_FORMAT,
} from '../../api/testing/fakes-catalog';
import { IndexStateApi } from '../../api/index-state-api';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { NUGET_REINDEX_JOB, nugetReindexJob } from '../../api/testing/fakes-nuget';
import {
  button,
  expectAccessible,
  openSection,
  renderScreen,
  saveButton,
  sectionHeadings,
  settle,
  text,
  type,
} from '../../testing/screen';
import { RepositoryDetail } from './repository-detail';
import { EMPTY_FORM, FormatMemberOf, RepositoryForm } from './repository-model';
import { SettingSchema } from './settings-schema';
import { rebaseForm, sectionPatch } from './settings-sections';

const DEB: FormatMemberOf = { name: 'deb', schema: DEB_SETTINGS_SCHEMA as SettingSchema, formatMirror: true, remote: 'structural', mirror: true };

/** A local repository: the include and exclude patterns are a local's or a virtual's (R-CUR-002). */
const GENERIC_LOCAL = {
  key: 'files',
  project: 'web',
  class: 'local',
  format: 'generic',
  description: 'Build output',
  visibility: { artifacts: 'private', wiki: 'private' },
} as unknown as Repository;

const OCI_REMOTE = {
  key: 'docker-hub',
  project: 'web',
  class: 'remote',
  format: 'oci',
  description: 'Docker Hub, cached',
  visibility: { artifacts: 'private', wiki: 'private' },
  remote: { url: 'https://registry-1.docker.io/', mode: 'pullThrough', mirror: {} },
} as unknown as Repository;

async function openSettings(repo: Repository, capabilities?: readonly string[], storage?: (fake: FakeStorageQuotaApi) => void) {
  const r = await renderScreen(RepositoryDetail, {
    inputs: { project: repo.project ?? 'web', key: repo.key },
    ...(capabilities ? { capabilities } : {}),
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.formatsResult = [GENERIC_FORMAT, OCI_FORMAT, DEB_FORMAT];
      fake.repositories.push(repo);
      storage?.(get(StorageQuotaApi) as FakeStorageQuotaApi);
    },
  });
  return { ...r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

describe('The sections of the repository settings page (R-UI-087)', () => {
  describe('the pure rules', () => {
    const base: RepositoryForm = { ...EMPTY_FORM, formatMember: { origin: 'acme', mirror: { suites: ['stable'] } } };

    it('R-UI-087 each section patches only its members, and the format member is split between Mirror and the format settings', () => {
      const now: RepositoryForm = {
        ...base,
        description: 'new',
        includePatterns: 'a/**',
        formatMember: { origin: 'other', mirror: { suites: ['stable', 'testing'] } },
      };
      expect(sectionPatch('general', base, now, DEB)).toEqual({ description: 'new' });
      // A remote has no include and exclude patterns (R-CUR-002): its Access details never write them; a local's do.
      expect(sectionPatch('access', base, now, DEB)).toEqual({});
      expect(sectionPatch('access', base, now, { name: 'deb', schema: DEB_SETTINGS_SCHEMA as SettingSchema })).toEqual({
        includePatterns: ['a/**'],
      });
      expect(sectionPatch('format', base, now, DEB)).toEqual({ deb: { origin: 'other' } });
      expect(sectionPatch('mirror', base, now, DEB)).toEqual({ deb: { mirror: { suites: ['stable', 'testing'] } } });
      expect(sectionPatch('notes', base, now, DEB)).toEqual({});
    });

    it('R-UI-087 emptying the format settings beside a mirror object clears members, never the whole member', () => {
      const now: RepositoryForm = { ...base, formatMember: { mirror: { suites: ['stable'] } } };
      expect(sectionPatch('format', base, now, DEB)).toEqual({ deb: { origin: null } });
      const plain: FormatMemberOf = { name: 'deb', schema: DEB_SETTINGS_SCHEMA as SettingSchema };
      expect(sectionPatch('format', { ...EMPTY_FORM, formatMember: { origin: 'acme' } }, EMPTY_FORM, plain)).toEqual({ deb: null });
    });

    it('R-UI-087 after a save the saved section takes the stored values and every other section keeps its unsaved edits', () => {
      const current: RepositoryForm = { ...base, description: 'mine', adminNotes: 'unsaved note' };
      const stored: RepositoryForm = { ...base, description: 'mine' };
      const next = rebaseForm(base, current, stored, DEB, 'general');
      expect(next.description).toBe('mine');
      expect(next.adminNotes).toBe('unsaved note');
      expect(rebaseForm(base, current, { ...stored, description: 'theirs' }, DEB, 'notes').adminNotes).toBe('');
    });
  });

  describe('the page', () => {
    it('R-UI-087 a remote OCI repository shows key, description, visibility and upstream open, every other section closed, and no tab', async () => {
      const r = await openSettings(OCI_REMOTE);
      expect(r.root.querySelector('[role="tab"]')).toBeNull();
      expect([...r.root.querySelectorAll('quader-page-header a')].map((a) => text(a))).toEqual(['Vulnerabilities']);
      expect(r.root.querySelector<HTMLInputElement>('#f-key')!.readOnly).toBe(true);
      expect(r.root.querySelector<HTMLTextAreaElement>('#f-description')!.value).toBe('Docker Hub, cached');
      expect(r.root.querySelector('quader-repository-visibility')).not.toBeNull();
      expect(r.root.querySelector('quader-upstream-settings')).not.toBeNull();
      expect(sectionHeadings(r.root)).toEqual(['Mirror', 'Delivery', 'Kept in sync', 'Access details', 'Malware scan', 'Vulnerability scanning', 'Signatures', 'Download links', 'Property sets', 'Administrator notes', 'Cache', 'Service accounts', 'Details', 'API', 'Advanced']);
      for (const toggle of r.root.querySelectorAll('quader-disclosure .toggle')) expect(toggle.getAttribute('aria-expanded')).toBe('false');
      for (const h of r.root.querySelectorAll('h1, h2, h3')) expect(text(h)).not.toMatch(/ and /);
      await expectAccessible(r.root);
    });

    it('R-UI-087 saving a changed description sends it and nothing else', async () => {
      const r = await openSettings(OCI_REMOTE);
      type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'Docker Hub');
      await settle(r.fixture);
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(r.fake.patches.map((p) => p.patch)).toEqual([{ description: 'Docker Hub' }]);
    });

    it('R-UI-087 an unsaved include pattern in the closed Access details says so after its title, and leaving asks', async () => {
      const r = await openSettings(GENERIC_LOCAL);
      await openSection(r.fixture, r.root, 'Access details');
      type(r.root.querySelector<HTMLTextAreaElement>('#f-includePatterns')!, 'library/**');
      await settle(r.fixture);
      button(r.root, /Access details/).click();
      await settle(r.fixture);
      const toggle = button(r.root, /Access details/);
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(text(toggle)).toContain('Unsaved changes');
      expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(true);
    });

    it('R-UI-087 R-UI-042 a 412 on one section opens the conflict dialog for that section, and another section keeps its unsaved edit', async () => {
      const r = await openSettings(OCI_REMOTE);
      await openSection(r.fixture, r.root, 'Administrator notes');
      type(r.root.querySelector<HTMLTextAreaElement>('#f-adminNotes')!, 'note of mine');
      type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'mine');
      await settle(r.fixture);
      r.fake.beforePatch = () => {
        r.fake.versions.set('web/docker-hub', 2);
        r.fake.beforePatch = null;
      };
      saveButton(r.root, 'Description (optional)').click();
      await settle(r.fixture);
      const dialog = r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
      expect(text(dialog)).toContain('Description (optional)'); // the form's label, Q-UI-1210
      expect(text(dialog)).not.toContain('adminNotes');
      button(dialog, /Overwrite/).click();
      await settle(r.fixture);
      expect(r.fake.patches.at(-1)).toMatchObject({ patch: { description: 'mine' }, etag: '"2"' });
      expect(r.root.querySelector<HTMLTextAreaElement>('#f-adminNotes')!.value).toBe('note of mine');
    });

    it('R-CUR-002 R-UI-087 the Access details of a remote hold Hide existence and no include or exclude patterns', async () => {
      const r = await openSettings(OCI_REMOTE);
      await openSection(r.fixture, r.root, 'Access details');
      expect(r.root.querySelector('#f-includePatterns')).toBeNull();
      expect(r.root.querySelector('#f-excludePatterns')).toBeNull();
      expect(r.root.querySelector('#f-hideExistence')).not.toBeNull();
      const access = [...r.root.querySelectorAll('quader-disclosure')].find((d) => d.querySelector('#f-hideExistence'))!;
      expect(text(access)).toContain('What callers without access learn about the repository.');
    });

    it('R-UI-087 a server error in a section is shown in that section only', async () => {
      const r = await openSettings(GENERIC_LOCAL);
      r.fake.patch = async () => {
        throw new ApiError(
          422,
          { code: 'validation_failed', errors: [{ pointer: '/includePatterns/0', code: 'invalid_value', reason: 'pattern', detail: 'bad' }] },
          null,
        );
      };
      await openSection(r.fixture, r.root, 'Access details');
      type(r.root.querySelector<HTMLTextAreaElement>('#f-includePatterns')!, '[');
      await settle(r.fixture);
      saveButton(r.root, 'Access details').click();
      await settle(r.fixture);
      expect(r.root.querySelector('#f-includePatterns')!.getAttribute('aria-invalid')).toBe('true');
      expect(r.root.querySelectorAll('[role="alert"]').length).toBe(1);
      const access = [...r.root.querySelectorAll('quader-disclosure')].find((d) => d.querySelector('#f-includePatterns'))!;
      expect(access.querySelector('[role="alert"]')).not.toBeNull();
    });

    it('R-UI-087 Disable repository asks first, patches disabled alone and shows the badge; Enable turns it back', async () => {
      const r = await openSettings(OCI_REMOTE);
      await openSection(r.fixture, r.root, 'Advanced');
      button(r.root, 'Disable repository').click();
      await settle(r.fixture);
      const dialog = r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
      expect(text(dialog)).toContain('Clients can no longer download from it or publish to it');
      button(dialog, 'Disable repository').click();
      await settle(r.fixture);
      expect(r.fake.patches.map((p) => p.patch)).toEqual([{ disabled: true }]);
      expect(text(r.root.querySelector('.subject')!)).toContain('Disabled');
      button(r.root, 'Enable repository').click();
      await settle(r.fixture);
      button(r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, 'Enable repository').click();
      await settle(r.fixture);
      expect(r.fake.patches.at(-1)?.patch).toEqual({ disabled: false });
    });

    it('R-UI-087 R-REPO-023 Enable repository shows the warnings of its answer at the act, and the next act clears them', async () => {
      const r = await openSettings({ ...OCI_REMOTE, disabled: true } as Repository);
      await openSection(r.fixture, r.root, 'Advanced');
      const patch = r.fake.patch.bind(r.fake);
      r.fake.patch = async (...args) => {
        const saved = await patch(...args);
        const warnings = [{ code: 'claim_overlaps' as const, pointer: '/disabled', detail: 'the API sentence' }];
        return { ...saved, value: { ...saved.value, warnings } };
      };
      const act = async (name: string) => {
        button(r.root, name).click();
        await settle(r.fixture);
        button(r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, name).click();
        await settle(r.fixture);
      };
      const shown = () => [...r.root.querySelectorAll('.banner-warning[data-testid="enable-warning"] span:last-child')].map((e) => text(e));
      await act('Enable repository');
      expect(shown()).toEqual([
        'At least one claim of this repository overlaps a claim of another repository; the more specific claim decides where a name is resolved from.',
      ]);
      await expectAccessible(r.root);
      await act('Disable repository');
      expect(shown()).toEqual([]);
    });

    it('R-UI-011 a disabled remote offers Delete cache under Advanced: a question that names what goes, then the job in its place', async () => {
      const held = (fake: FakeStorageQuotaApi) =>
        fake.repositories.set('web/docker-hub', { quotaBytes: null, usedBytes: 1_610_612_736, scheduledBytes: 0, reached: false });
      const r = await openSettings({ ...OCI_REMOTE, disabled: true } as Repository, undefined, held);
      await openSection(r.fixture, r.root, 'Advanced');
      const line = r.root.querySelector<HTMLElement>('#cache')!;
      expect(text(line)).toContain('Its cache holds 1.5 GiB that take storage while the repository is disabled.');
      button(line, 'Delete cache').click();
      await settle(r.fixture);
      const dialog = r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
      expect(text(dialog)).toContain('Delete the cache of web/docker-hub?');
      expect(text(dialog)).toContain('The 1.5 GiB it cached are deleted for good.');
      button(dialog, 'Delete cache').click();
      await settle(r.fixture);
      expect(r.fake.cacheDeletes).toEqual(['web/docker-hub']);
      expect(r.root.querySelector('#cache quader-job-progress')).not.toBeNull();
      await expectAccessible(r.root);
    });

    it('R-UI-011 a deletion that already runs is followed; a remote that serves, an empty cache and a local repository offer none', async () => {
      const held = (fake: FakeStorageQuotaApi) =>
        fake.repositories.set('web/docker-hub', { quotaBytes: null, usedBytes: 4096, scheduledBytes: 0, reached: false });
      const r = await openSettings({ ...OCI_REMOTE, disabled: true } as Repository, undefined, held);
      r.fake.deleteCacheError = new ApiError(
        409,
        { code: 'cache_delete_running', detail: 'A deletion is queued or running.', job: { id: 'job-1', kind: 'remote-cache-delete', state: 'running' } },
        'req-1',
      );
      await openSection(r.fixture, r.root, 'Advanced');
      button(r.root.querySelector<HTMLElement>('#cache')!, 'Delete cache').click();
      await settle(r.fixture);
      button(r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, 'Delete cache').click();
      await settle(r.fixture);
      expect(r.root.querySelector('#cache quader-job-progress')).not.toBeNull();
      expect(r.root.querySelector('#cache > quader-error-notice')).toBeNull();

      expect((await openSettings(OCI_REMOTE, undefined, held)).root.querySelector('#cache')).toBeNull();
      expect((await openSettings({ ...OCI_REMOTE, disabled: true } as Repository)).root.querySelector('#cache')).toBeNull();
      const local = await openSettings({ ...GENERIC_LOCAL, disabled: true } as Repository, undefined, (fake) =>
        fake.repositories.set('web/files', { quotaBytes: null, usedBytes: 4096, scheduledBytes: 0, reached: false }),
      );
      expect(local.root.querySelector('#cache')).toBeNull();
    });

    it('R-UI-011 Delete cache stands for exactly whom the server admits: a holder of delete alone under Advanced, a writer it refuses none', async () => {
      const held = (fake: FakeStorageQuotaApi) =>
        fake.repositories.set('web/docker-hub', { quotaBytes: null, usedBytes: 4096, scheduledBytes: 0, reached: false });
      // A holder of delete through a policy, who may not read the settings: the consumer view, with Advanced holding Delete cache alone.
      const holder = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'docker-hub' },
        capabilities: [],
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
          fake.repositories.push({ ...OCI_REMOTE, disabled: true } as Repository);
          fake.consumerOnly = true;
          held(get(StorageQuotaApi) as FakeStorageQuotaApi);
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action === 'delete';
        },
      });
      expect(sectionHeadings(holder.root)).toEqual(['Advanced']);
      await openSection(holder.fixture, holder.root, 'Advanced');
      button(holder.root.querySelector<HTMLElement>('#cache')!, 'Delete cache').click();
      await settle(holder.fixture);
      button(holder.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, 'Delete cache').click();
      await settle(holder.fixture);
      expect((holder.get(RepositoriesApi) as FakeRepositoriesApi).cacheDeletes).toEqual(['web/docker-hub']);
      await expectAccessible(holder.root);

      // A writer the server does not admit to delete finds Enable repository under Advanced and no Delete cache.
      const writer = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'docker-hub' },
        capabilities: ['repositories:read-config', 'repositories:write-config'],
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
          fake.repositories.push({ ...OCI_REMOTE, disabled: true } as Repository);
          held(get(StorageQuotaApi) as FakeStorageQuotaApi);
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'delete';
        },
      });
      await openSection(writer.fixture, writer.root, 'Advanced');
      expect(text(writer.root)).toContain('Enable repository');
      expect(writer.root.querySelector('#cache')).toBeNull();
    });

    it('R-UI-011 a well-known registry that is off offers Delete cache alone to a holder of delete; a system repository offers none', async () => {
      const wellKnown = (key: string, capabilities: readonly string[], consumerOnly: boolean) =>
        renderScreen(RepositoryDetail, {
          inputs: { project: 'upstream', key },
          capabilities,
          setup: (get) => {
            const fake = get(RepositoriesApi) as FakeRepositoriesApi;
            fake.formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
            fake.repositories.push({ ...OCI_REMOTE, project: 'upstream', key, disabled: true } as Repository);
            fake.consumerOnly = consumerOnly;
            (get(StorageQuotaApi) as FakeStorageQuotaApi).repositories.set(`upstream/${key}`, {
              quotaBytes: null,
              usedBytes: 4096,
              scheduledBytes: 0,
              reached: false,
            });
            (get(SessionApi) as FakeSessionApi).allow = (c) => c.action === 'delete';
          },
        });
      // A global policy's holder of delete on upstream/docker-hub, who reads the registry by its level: the consumer view.
      const holder = await wellKnown('docker-hub', [], true);
      expect(sectionHeadings(holder.root)).toEqual(['Advanced']);
      await openSection(holder.fixture, holder.root, 'Advanced');
      // It is a registry that is off, in the words of its page, never a disabled repository.
      expect(text(holder.root)).toContain('Delete the cache of this registry, which is off.');
      expect(text(holder.root)).toContain('that take storage while the registry is off.');
      expect(text(holder.root)).not.toContain('disabled');
      button(holder.root.querySelector<HTMLElement>('#cache')!, 'Delete cache').click();
      await settle(holder.fixture);
      const question = holder.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
      expect(text(question)).toContain('Switched on, the registry fetches what a client asks for from its upstream anew.');
      button(question, 'Delete cache').click();
      await settle(holder.fixture);
      expect((holder.get(RepositoriesApi) as FakeRepositoriesApi).cacheDeletes).toEqual(['upstream/docker-hub']);

      // An administrator on the registry's settings: no Advanced of the project's acts (R-UI-190), Delete cache alone.
      const admin = await wellKnown('docker-hub', ['repositories:read-config', 'repositories:write-config'], false);
      await openSection(admin.fixture, admin.root, 'Advanced');
      expect(admin.root.querySelector('#cache')).not.toBeNull();
      expect(text(admin.root)).not.toContain('Enable repository');
      // The administrator reads the registry's state: its badge and the line say the same, Not switched on.
      expect(text(admin.root)).toContain('Not switched on');
      expect(text(admin.root)).toContain('Delete the cache of this registry, which is not switched on.');

      // scanner-trivy keeps its cache, the product's (Q-REPO-505), in either view.
      expect((await wellKnown('scanner-trivy', [], true)).root.querySelector('#cache')).toBeNull();
      expect((await wellKnown('scanner-trivy', ['repositories:read-config'], false)).root.querySelector('#cache')).toBeNull();
    });

    it('R-UI-213 the closed section Package metadata says that a reindex runs, and says nothing once it ended', async () => {
      const r = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'nuget-local' },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, NUGET_FORMAT];
          fake.repositories.push({ key: 'nuget-local', project: 'web', class: 'local', format: 'nuget', description: '' } as unknown as Repository);
          (get(IndexStateApi) as FakeIndexStateApi).latest = nugetReindexJob(NUGET_REINDEX_JOB, 'running', 3);
        },
      });
      const section = () => [...r.root.querySelectorAll<HTMLElement>('quader-disclosure')].find((d) => d.querySelector('quader-package-reindex'))!;
      expect(text(section().querySelector('.toggle .note')!)).toBe('Reading the packages again');
      await openSection(r.fixture, r.root, 'Package metadata');
      expect(section().querySelector('.toggle .note')).toBeNull();
      await expectAccessible(r.root);
      const ended = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'nuget-local' },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, NUGET_FORMAT];
          fake.repositories.push({ key: 'nuget-local', project: 'web', class: 'local', format: 'nuget', description: '' } as unknown as Repository);
          (get(IndexStateApi) as FakeIndexStateApi).latest = nugetReindexJob(NUGET_REINDEX_JOB, 'succeeded', 3);
        },
      });
      expect(ended.root.querySelector('quader-package-reindex')).not.toBeNull();
      expect(ended.root.querySelector('quader-disclosure .toggle .note')).toBeNull();
    });

    it('R-UI-087 a caller who may read but not change the configuration sees the fields read-only and no save', async () => {
      const r = await openSettings(OCI_REMOTE, ['repositories:read-config']);
      expect(r.root.querySelector<HTMLTextAreaElement>('#f-description')!.readOnly).toBe(true);
      expect([...r.root.querySelectorAll('button')].some((b) => /Save changes/.test(b.textContent ?? ''))).toBe(false);
      expect(sectionHeadings(r.root)).not.toContain('Advanced');
      await expectAccessible(r.root);
    });
  });
});
