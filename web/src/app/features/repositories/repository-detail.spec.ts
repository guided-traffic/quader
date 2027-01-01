import { GuidesApi } from '../../api/guides-api';
import { ApiError } from '../../api/problem';
import { FormatDescriptor, RepositoriesApi } from '../../api/repositories-api';
import { FakeGuidesApi } from '../../api/testing/fakes-guides';
import {
  ANSIBLE_FORMAT,
  CONDA_FORMAT,
  DEB_FORMAT,
  FakeRepositoriesApi,
  GENERIC_FORMAT,
  NUGET_FORMAT,
  OCI_FORMAT,
  PACKAGE_FORMAT,
  RPM_FORMAT,
  sampleMirrorStatus,
} from '../../api/testing/fakes-catalog';
import { AnsibleApi } from '../../api/ansible-api';
import { FakeAnsibleApi } from '../../api/testing/fakes-ansible';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { IndexStateApi } from '../../api/index-state-api';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { FakeSigningKeysApi } from '../../api/testing/fakes-signing-keys';
import { SigningKeysApi } from '../../api/signing-keys-api';
import { ProjectsApi } from '../../api/projects-api';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { FrequentPlaces } from '../../core/frequent-places';
import {
  addressValues,
  browserStorage,
  button,
  expectAccessible,
  openSection,
  renderScreen,
  saveButton,
  sectionHeadings,
  settle,
  text,
  type,
  unavailableReason,
} from '../../testing/screen';
import { RepositoryDetail } from './repository-detail';

/** Opens the section of the settings page that holds what a tab held; the standard sections are open already (R-UI-087). */
async function openTab(r: Awaited<ReturnType<typeof open>>, label: string) {
  if (['General', 'Upstream', 'Members'].includes(label)) return;
  await openSection(r.fixture, r.root, label);
}

function withNpmLocal(npm?: Record<string, unknown>) {
  return (fake: FakeRepositoriesApi) => {
    fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
    fake.repositories.push({
      key: 'npm-local',
      project: 'web',
      class: 'local',
      format: 'npm',
      description: 'Internal packages',
      ...(npm ? { npm: npm as never } : {}),
    });
  };
}

/** The server's answer to the index state or the reindex of a repository that keeps no index of its own (Q-REPO-682, R-REPO-016). */
const NOT_APPLICABLE = new ApiError(422, { code: 'not_applicable', detail: 'The repository keeps no index of its own.' }, null);

async function open(setup?: (fake: FakeRepositoriesApi) => void, key = 'generic-local') {
  return renderScreen(RepositoryDetail, {
    inputs: { project: 'web', key },
    setup: (get) => setup?.(get(RepositoriesApi) as FakeRepositoriesApi),
  });
}

describe('Repository edit form', () => {
  it('R-UI-021 key, class and format are read-only; the settings are editable; the page passes the accessibility check', async () => {
    const r = await open();
    const t = text(r.root);
    expect(t).toContain('generic-local');
    expect(r.root.querySelector<HTMLInputElement>('input#f-key')?.readOnly).toBe(true);
    expect(r.root.querySelector<HTMLTextAreaElement>('#f-description')?.value).toBe(
      'Installers and build outputs',
    );
    await expectAccessible(r.root);
  });

  it('R-UI-020 deleting the repository is a danger button last on its settings, behind Advanced, and asks for the key first', async () => {
    const { root, fixture, get } = await open();
    const fake = get(RepositoriesApi) as FakeRepositoriesApi;
    const save = saveButton(root);
    expect(save.parentElement!.textContent).not.toContain('Delete');
    const advanced = [...root.querySelectorAll('quader-disclosure')].at(-1)!;
    expect(text(advanced.querySelector('.heading span:not(.material-icons)')!)).toBe('Advanced');
    expect(save.compareDocumentPosition(advanced) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const remove = button(advanced, 'Delete repository');
    expect(remove.classList).toContain('btn-danger');
    remove.click();
    await settle(fixture);
    const dialog = root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
    type(dialog.querySelector<HTMLInputElement>('#confirm-name')!, 'generic-local');
    await settle(fixture);
    button(dialog, 'Delete repository').click();
    await settle(fixture);
    expect(fake.deleteCalls.map((c) => c.key)).toEqual(['web/generic-local']);
  });

  it('R-REPO-048 R-REPO-013 the delete of a virtual repository asks with the words of its members\' claims', async () => {
    const r = await open((fake) => {
      fake.repositories.push({ key: 'all', project: 'web', class: 'virtual', format: 'generic', description: 'Everything', virtual: { members: ['generic-local'], deployTarget: null } });
      fake.deleteErrors = [
        new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'Deleting the repository would let…', shadowed: ['acme-x'], unchecked: [], confirmation: 'c'.repeat(64) }, null),
      ];
    }, 'all');
    button(r.root, 'Delete repository').click();
    await settle(r.fixture);
    const body = r.root.ownerDocument.body;
    type(body.querySelector<HTMLInputElement>('#confirm-name')!, 'all');
    await settle(r.fixture);
    button(body.querySelector<HTMLElement>('[role="dialog"]')!, 'Delete repository').click();
    await settle(r.fixture);
    expect(text(body.querySelector('[data-testid="shadowing-dialog"]')!)).toContain('which the claims of its members kept until now');
  });

  it('R-VULN-002 the section Vulnerability scanning is a closed detail of a scanned format and saves its member alone; a generic repository has none', async () => {
    const r = await open(withNpmLocal(), 'npm-local');
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    const section = r.root.querySelector('quader-repository-vulnerabilities')!;
    expect(section.querySelector('button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('false');
    await openSection(r.fixture, r.root, 'Vulnerability scanning');
    section.querySelectorAll<HTMLInputElement>('.check-row input')[2]!.click();
    await settle(r.fixture);
    section.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await settle(r.fixture);
    expect(fake.patches.map((p) => p.patch)).toEqual([
      { vulnerabilities: { enabled: true, matchPublicAdvisories: 'auto', blockMalicious: true, onMissingData: 'block' } },
    ]);
    const generic = await open();
    expect(generic.root.querySelector('quader-repository-vulnerabilities')).toBeNull();
  });

  it('R-UI-021 saving sends a merge patch of the changed members only, with the loaded ETag', async () => {
    const r = await open();
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    expect(saveButton(r.root).disabled).toBe(true);

    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'Changed');
    await settle(r.fixture);
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(true);
    saveButton(r.root).click();
    await settle(r.fixture);

    expect(fake.patches).toHaveLength(1);
    expect(fake.patches[0]).toMatchObject({
      key: 'web/generic-local',
      patch: { description: 'Changed' },
      etag: '"1"',
    });
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
    expect(fake.repositories[0]?.description).toBe('Changed');
  });

  it('R-UI-021 and R-UI-042 saving after another administrator saved first opens the conflict dialog; Overwrite stores the draft with the new ETag', async () => {
    const r = await open((fake) => {
      fake.beforePatch = () => {
        // The other administrator saved first.
        fake.repositories[0] = { ...fake.repositories[0]!, description: 'Theirs' };
        fake.versions.set('web/generic-local', 2);
        fake.beforePatch = null;
      };
    });
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'Mine');
    await settle(r.fixture);
    saveButton(r.root).click();
    await settle(r.fixture);

    const body = r.root.ownerDocument.body;
    expect(text(body)).toContain('Changed by someone else since you opened it');
    expect(text(body)).toContain('Theirs');
    expect(text(body)).toContain('Mine');
    await expectAccessible(body.querySelector('[role="dialog"]')!);

    button(body, 'Overwrite').click();
    await settle(r.fixture);
    expect(fake.repositories[0]?.description).toBe('Mine');
    expect(fake.patches.at(-1)?.etag).toBe('"2"');
  });

  it('R-UI-042 a 412 on a retried PATCH whose first attempt committed is a success, not a conflict', async () => {
    const r = await open();
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    const original = fake.patch.bind(fake);
    fake.patch = async (key, patch, etag) => {
      await original(key, patch, etag);
      const error = new ApiError(412, { code: 'precondition_failed' }, null);
      error.afterRetry = true;
      throw error;
    };
    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'Once');
    await settle(r.fixture);
    saveButton(r.root).click();
    await settle(r.fixture);
    expect(r.root.ownerDocument.body.querySelector('[role="dialog"]')).toBeNull();
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
  });

  it('R-UI-021 a server field error appears at its field and in the summary', async () => {
    const r = await open((fake) => {
      fake.patch = async () => {
        throw new ApiError(
          422,
          {
            code: 'invalid_pattern',
            errors: [{ pointer: '/description', code: 'out_of_range', max: 2000, unit: 'characters', detail: 'too long' }],
          },
          null,
        );
      };
    });
    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'x');
    await settle(r.fixture);
    saveButton(r.root).click();
    await settle(r.fixture);
    expect(r.root.querySelector('[role="alert"]')?.textContent).toContain(
      'Some entries are not valid',
    );
    const area = r.root.querySelector('#f-description')!;
    expect(area.getAttribute('aria-invalid')).toBe('true');
    // The text stands under the field too, named by the field's description (R-UI-044).
    const error = r.root.querySelector(`#${area.getAttribute('aria-describedby')}`);
    expect(error?.textContent).toContain('Enter at most 2,000');
    await expectAccessible(r.root);
    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'shorter');
    await settle(r.fixture);
    expect(r.root.querySelector('#f-description-error')).toBeNull();
    expect(area.getAttribute('aria-invalid')).toBeNull();
  });

  it('R-UI-021 R-ARCH-004 the npm settings tab is rendered from the schema for the class; turning the guard off patches the npm member only', async () => {
    const r = await open(withNpmLocal(), 'npm-local');
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    await openTab(r, 'npm settings');
    const guard = r.root.querySelector<HTMLInputElement>('#f-npm-latestGuard')!;
    expect(guard.checked).toBe(true);
    expect(r.root.querySelector('#f-npm-latestStrategy')).toBeNull();
    expect(saveButton(r.root).disabled).toBe(true);
    await expectAccessible(r.root);

    guard.checked = false;
    guard.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(r.fixture);
    saveButton(r.root).click();
    await settle(r.fixture);
    expect(fake.patches.at(-1)?.patch).toEqual({ npm: { latestGuard: false } });
    expect(fake.repositories.find((x) => x.key === 'npm-local')?.npm).toEqual({
      latestGuard: false,
    });
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
  });

  it('R-UI-021 setting a value back to its default removes it from the document, and a stored default is no change', async () => {
    const r = await open(withNpmLocal({ latestGuard: false }), 'npm-local');
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    await openTab(r, 'npm settings');
    const guard = r.root.querySelector<HTMLInputElement>('#f-npm-latestGuard')!;
    expect(guard.checked).toBe(false);
    guard.checked = true;
    guard.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(r.fixture);
    saveButton(r.root).click();
    await settle(r.fixture);
    expect(fake.patches.at(-1)?.patch).toEqual({ npm: null });

    const stored = await open(withNpmLocal({ latestGuard: true }), 'npm-local');
    expect(stored.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
  });

  it('R-UI-021 a repository of a format without settings has no section of format settings', async () => {
    const r = await open((fake) => (fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT]));
    expect(sectionHeadings(r.root)).toEqual(['Access details', 'Malware scan', 'Signatures', 'Download links', 'Storage quota', 'Property sets', 'Administrator notes', 'Service accounts', 'Details', 'API', 'Advanced']);
  });

  it('R-UI-021 R-UI-169 a caller who may use but not configure the repository sees the consumer view without a form and without an address field', async () => {
    const r = await open((fake) => (fake.consumerOnly = true));
    expect(text(r.root)).toContain(
      'You may use this repository but not read or change its configuration.',
    );
    expect(r.root.querySelector('textarea')).toBeNull();
    expect(r.root.querySelector('quader-address-field')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-087 R-REPO-056 a holder of manage finds the mirror\'s status with Run a pass now under the consumer view; a pull-through remote shows only Cache, a reader nothing', async () => {
    const consumerOf = (manage: boolean, mode: 'mirror' | 'pullThrough' = 'mirror') =>
      renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'npm-remote' },
        capabilities: [],
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
          fake.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm', description: 'npmjs, cached' });
          fake.consumerOnly = true;
          fake.mirrorStatuses = [sampleMirrorStatus(mode === 'mirror' ? {} : { mode: 'pullThrough', state: 'off' })];
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage' || manage;
          // A remote npm repository keeps no index of its own: the server refuses its reindex (R-REPO-016).
          (get(IndexStateApi) as FakeIndexStateApi).reindexRefusal = NOT_APPLICABLE;
        },
      });
    const manager = await consumerOf(true);
    expect(sectionHeadings(manager.root)).toEqual(['Mirror', 'Cache']);
    await openSection(manager.fixture, manager.root, 'Mirror');
    expect(text(manager.root)).toContain('Mirror status');
    expect(() => button(manager.root, 'Pause')).toThrow();
    button(manager.root, 'Run a pass now').click();
    await settle(manager.fixture);
    const fake = manager.get(RepositoriesApi) as FakeRepositoriesApi;
    expect(fake.mirrorRuns.map((m) => m.key)).toEqual(['web/npm-remote']);
    await expectAccessible(manager.root);

    const pullThrough = await consumerOf(true, 'pullThrough');
    expect(sectionHeadings(pullThrough.root)).toEqual(['Cache']);
    const reader = await consumerOf(false);
    expect(sectionHeadings(reader.root)).toEqual([]);
    expect((reader.get(RepositoriesApi) as FakeRepositoriesApi).mirrorStatusCalls).toBe(0);
  });

  it('R-UI-120 the settings have no section about the client: the guide is on Set up client of the repository\'s header', async () => {
    const r = await open(withNpmLocal(), 'npm-local');
    expect(sectionHeadings(r.root)).toEqual(['npm settings', 'Access details', 'Malware scan', 'Vulnerability scanning', 'Signatures', 'Download links', 'Storage quota', 'Property sets', 'Administrator notes', 'Package metadata', 'Service accounts', 'Details', 'API', 'Advanced']);
    const guides = r.get(GuidesApi) as FakeGuidesApi;
    expect(guides.calls).toEqual([]);
    const consumer = await open((fake) => {
      withNpmLocal()(fake);
      fake.consumerOnly = true;
    }, 'npm-local');
    expect(text(consumer.root)).not.toContain('How to use');
    expect(consumer.root.querySelector('a[href$="/setup"]')).toBeNull();
    await expectAccessible(consumer.root);
  });

  it('R-UI-021 an unknown repository shows the not-found error and passes the accessibility check', async () => {
    const r = await open(undefined, 'no-such-repo');
    expect(text(r.root)).toContain('does not exist');
    await expectAccessible(r.root);
  });

  it('R-REPO-002 R-UI-021 R-UI-169 the curl command carries the configured base URL even though the page is served from another origin; the client address is Set up client\'s', async () => {
    const r = await open((fake) => (fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT]));
    expect(location.origin).not.toBe('https://quader.example.net');
    expect(addressValues(r.root)).toEqual([]);
    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'Api');
    await settle(r.fixture);
    await openSection(r.fixture, r.root, 'API');
    await settle(r.fixture);
    expect(text(r.root)).toContain(
      "quader_curl --fail -X PATCH 'https://quader.example.net/api/v1/projects/web/repositories/generic-local'",
    );
    expect(text(r.root)).not.toContain(location.origin);
  });

  it('R-REPO-002 R-UI-021 R-UI-066 a server without a configured base URL leaves the client address out instead of showing the page origin', async () => {
    const r = await renderScreen(RepositoryDetail, {
      inputs: { project: 'web', key: 'generic-local' },
      capabilities: ['repositories:read-config', 'repositories:write-config'],
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.baseUrlResult = null;
      },
    });
    expect(text(r.root)).not.toContain(location.origin);
    expect(r.root.querySelector('quader-address-field')).toBeNull();
  });

  it('R-UI-021 the section API shows the stored document and the request that saves the change', async () => {
    const r = await open();
    type(r.root.querySelector<HTMLTextAreaElement>('#f-description')!, 'Api');
    await settle(r.fixture);
    await openSection(r.fixture, r.root, 'API');
    await settle(r.fixture);
    expect(text(r.root)).toContain('quader_curl --fail -X PATCH');
    expect(text(r.root)).toContain('If-Match: "1"');
  });

  it('R-REPO-033 a credential file the replica cannot read is a banner with the replica, the time and the server\'s reason; a resolved one shows none', async () => {
    const withRef = (state: 'resolved' | 'unresolved') => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
      fake.repositories.push({
        key: 'partner-remote',
        project: 'web',
        class: 'remote',
        format: 'npm',
        description: 'Partner registry',
        remote: { url: 'https://registry.partner.example/', authMode: 'bearer', password: { secretRef: { file: 'partner.example/token' } } } as never,
        credentialCheck: {
          state,
          since: '2026-12-03T09:00:00Z',
          replica: 'quader-api-7d9f-x2',
          ...(state === 'unresolved' ? { detail: 'the file partner.example/token cannot be read: no such file or directory' } : {}),
        },
      });
    };
    const failing = await open(withRef('unresolved'), 'partner-remote');
    const banner = failing.root.querySelector<HTMLElement>('[data-testid="credential-unresolved"]');
    expect(banner).not.toBeNull();
    expect(text(banner!)).toContain('The replica quader-api-7d9f-x2 cannot read the upstream credential since');
    banner!.querySelector<HTMLButtonElement>('quader-technical-details button.inline-toggle')!.click();
    await settle(failing.fixture);
    expect(text(banner!)).toContain('partner.example/token cannot be read');
    expect(text(banner!)).toContain('upstream_secret_unavailable');
    await expectAccessible(failing.root);

    const fine = await open(withRef('resolved'), 'partner-remote');
    expect(fine.root.querySelector('[data-testid="credential-unresolved"]')).toBeNull();
  });

  it('R-REPO-044 the section Cache of a remote whose format can pass through holds Keep a copy, saved on its own; a gate that needs the copy holds it', async () => {
    // A format whose routes need a stored copy of every artifact: none of the catalog's today (Q-REPO-595), a later one may.
    const storing = { ...PACKAGE_FORMAT, name: 'storing', displayName: 'Storing', passThrough: false };
    const remote = (key: string, format: string, more: Record<string, unknown> = {}) => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, storing];
      fake.repositories.push({ key, project: 'web', class: 'remote', format, description: 'Releases', disabled: false, ...more } as never);
    };
    const keep = (root: ParentNode) => root.querySelector<HTMLInputElement>('[data-testid="cache-store"] .check-row input');
    const r = await open(remote('downloads-remote', 'generic', { remote: { url: 'https://downloads.example/', cache: { storeArtifacts: true } } }), 'downloads-remote');
    await openSection(r.fixture, r.root, 'Cache');
    expect(keep(r.root)!.checked).toBe(true);
    keep(r.root)!.click();
    await settle(r.fixture);
    saveButton(r.root, 'cache').click();
    await settle(r.fixture);
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    expect(fake.patches.at(-1)?.patch).toEqual({ remote: { cache: { storeArtifacts: false } } });
    expect(text(r.root)).toContain('Downloaded artifacts are not kept.');
    await expectAccessible(r.root);

    const gated = await open(remote('gated-remote', 'generic', { malware: { onlyChecked: true } }), 'gated-remote');
    await openSection(gated.fixture, gated.root, 'Cache');
    expect(keep(gated.root)!.getAttribute('aria-disabled')).toBe('true');

    const stored = await open(remote('storing-remote', 'storing'), 'storing-remote');
    await openSection(stored.fixture, stored.root, 'Cache');
    expect(keep(stored.root)).toBeNull();
  });

  it('R-RPM-018 R-UI-288 a remote whose stored upstream signature no key checks says so under Upstream, with the test and the field; one that is checked says nothing', async () => {
    const rpmRemote = (key: string, rpm: Record<string, unknown>, unchecked: string[]) => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, RPM_FORMAT];
      fake.repositories.push({
        key,
        project: 'web',
        class: 'remote',
        format: 'rpm',
        description: 'A vendor',
        remote: { url: 'https://packages.vendor.example.com/el10/x86_64/' },
        rpm,
      } as never);
      fake.upstreamSignatureAnswers[`web/${key}`] = { setting: '/rpm/upstreamKeys', uncheckedRoots: unchecked };
    };
    const r = await open(rpmRemote('vendor-remote', {}, ['']), 'vendor-remote');
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    expect(fake.upstreamSignatureCalls).toEqual(['web/vendor-remote']);
    const notice = r.root.querySelector<HTMLElement>('[data-testid="upstream-unchecked-signature"]')!;
    expect(text(notice)).toContain('The upstream signs its metadata, but no key is entered to check them.');
    // The notice's Test the connection is the test's one button while it stands.
    expect([...r.root.querySelectorAll('quader-upstream-settings button')].filter((b) => text(b) === 'Test connection')).toHaveLength(0);
    await expectAccessible(r.root);
    // Enter the keys yourself opens the format's section at its field.
    button(notice, 'Enter the keys yourself').click();
    await settle(r.fixture);
    expect(document.activeElement?.id).toBe('f-rpm-upstreamKeys');
    expect(document.activeElement?.closest('quader-disclosure')?.querySelector('.collapse-region.open')?.classList).not.toContain('still');
    // Test the connection runs the test, whose stage Signature offers the upstream's key (Q-RPM-95).
    button(notice, 'Test the connection').click();
    await settle(r.fixture);
    expect(fake.upstreamTests).toHaveLength(1);
    // A key typed into the field ends the notice before it is saved.
    type(r.root.querySelector<HTMLTextAreaElement>('#f-rpm-upstreamKeys')!, '-----BEGIN PGP PUBLIC KEY BLOCK-----');
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="upstream-unchecked-signature"]')).toBeNull();

    // A remote whose stored signatures a key checks, or whose upstream signs nothing, shows no notice.
    const checked = await open(rpmRemote('rocky', { upstreamKeys: 'BLOCK' }, []), 'rocky');
    expect(checked.root.querySelector('[data-testid="upstream-unchecked-signature"]')).toBeNull();
    expect(button(checked.root.querySelector('quader-upstream-settings')!, 'Test connection')).not.toBeNull();
    // A format whose remotes store no signature is not asked.
    const npm = await open((fake) => {
      fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
      fake.repositories.push({ key: 'npm-remote', project: 'web', class: 'remote', format: 'npm', description: 'npmjs' } as never);
    }, 'npm-remote');
    expect((npm.get(RepositoriesApi) as FakeRepositoriesApi).upstreamSignatureCalls).toEqual([]);
  });

  it('R-RPM-027 the settings of an RPM remote show the distribution its host names, a stored one before it, and none for a mirror', async () => {
    const shown = async (url: string, distribution: string | null) => {
      const r = await open((fake) => {
        fake.formatsResult = [GENERIC_FORMAT, RPM_FORMAT];
        fake.repositories.push({
          key: 'el', project: 'web', class: 'remote', format: 'rpm', description: 'A remote', remote: { url }, rpm: { distribution },
        } as never);
      }, 'el');
      const field = r.root.querySelector<HTMLSelectElement>('#f-rpm-distribution')!;
      return field.options[field.selectedIndex]?.textContent?.trim();
    };
    expect(await shown('https://dl.rockylinux.org/pub/rocky/', null)).toBe('Rocky Linux');
    expect(await shown('https://dl.rockylinux.org/pub/rocky/', 'alma')).toBe('AlmaLinux');
    expect(await shown('https://mirror.example.com/rocky/', null)).toBe('None');
    expect(await shown('https://mirror.example.com/rocky/', 'rocky')).toBe('Rocky Linux');
  });

  it('R-REPO-044 the image gate of an OCI remote holds Keep a copy with its reason; the same gate of a package format does not', async () => {
    const remote = (key: string, format: string, onMissingData: 'block' | 'allow') => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
      fake.repositories.push({
        key,
        project: 'web',
        class: 'remote',
        format,
        description: 'Images',
        disabled: false,
        vulnerabilities: { enabled: true, matchPublicAdvisories: 'auto', blockMalicious: true, onMissingData },
      } as never);
    };
    const keep = (root: ParentNode) => root.querySelector<HTMLInputElement>('[data-testid="cache-store"] .check-row input')!;
    const gated = await open(remote('hub-remote', 'oci', 'block'), 'hub-remote');
    await openSection(gated.fixture, gated.root, 'Cache');
    expect(keep(gated.root).getAttribute('aria-disabled')).toBe('true');
    expect(unavailableReason(keep(gated.root))).toBe(
      'Only images scanned for vulnerabilities can be downloaded from this repository, and only a kept copy is scanned.',
    );
    await expectAccessible(gated.root);
    // A remote that keeps a copy says nothing of a copy it lacks. Asked before the next screen opens, which ends this one's.
    await openSection(gated.fixture, gated.root, 'Mirror');
    await openSection(gated.fixture, gated.root, 'Delivery');
    expect(gated.root.querySelector<HTMLInputElement>('quader-mirror-settings input[value="mirror"]')!.disabled).toBe(false);
    expect(gated.root.querySelector('[data-testid="mirror-no-copy"], [data-testid="delivery-no-copy"]')).toBeNull();

    for (const [key, format, onMissingData] of [['hub-allow', 'oci', 'allow'], ['npm-remote', 'npm', 'block']] as const) {
      const free = await open(remote(key, format, onMissingData), key);
      await openSection(free.fixture, free.root, 'Cache');
      expect(keep(free.root).getAttribute('aria-disabled')).toBeNull();
    }
  });

  it('R-REPO-044 a remote that passes its artifacts through holds the choices that need a stored copy read-only, each with the reason', async () => {
    // The platforms of an image act only on what the remote downloads ahead.
    const platforms = { type: 'array', items: { type: 'string' }, description: 'The platforms of a multi-platform image this repository downloads ahead.' };
    const oci = { ...OCI_FORMAT, settingsSchema: { type: 'object', additionalProperties: false, properties: { platforms } } };
    const remote = (key: string, format: string) => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, oci];
      fake.repositories.push({
        key,
        project: 'web',
        class: 'remote',
        format,
        description: 'Passed through',
        disabled: false,
        remote: { url: 'https://registry.example/', mode: 'pullThrough', cache: { storeArtifacts: false } },
      } as never);
    };
    const r = await open(remote('hub-pass', 'oci'), 'hub-pass');
    const boxIn = (host: string, nth = 0) => r.root.querySelectorAll<HTMLInputElement>(`${host} .check-row input`)[nth]!;
    await openSection(r.fixture, r.root, 'Malware scan');
    expect(boxIn('quader-repository-malware').getAttribute('aria-disabled')).toBe('true');
    expect(unavailableReason(boxIn('quader-repository-malware'))).toBe(
      'This repository keeps no copy of downloaded artifacts, and only a kept copy is checked.',
    );
    await openSection(r.fixture, r.root, 'Vulnerability scanning');
    // The second box of a section of images, which has no Block malicious packages: Block versions that cannot be checked yet.
    expect(unavailableReason(boxIn('quader-repository-vulnerabilities', 1))).toBe(
      'This repository keeps no copy of downloaded images, and only a kept copy is scanned.',
    );
    await openSection(r.fixture, r.root, 'Signatures');
    expect(unavailableReason(boxIn('quader-repository-signatures'))).toBe(
      'This repository keeps no copy of downloaded artifacts, and only a kept copy is verified.',
    );
    // No count of what the gate would let pass: it cannot be switched on. The fetch stays: its help says it asks for the signatures of
    // what the repository stores.
    expect(r.root.querySelector('[data-testid="gate-state"]')).toBeNull();
    expect(boxIn('quader-repository-signatures', 1).hasAttribute('aria-disabled')).toBe(false);
    await openSection(r.fixture, r.root, 'Mirror');
    expect(r.root.querySelector<HTMLInputElement>('quader-mirror-settings input[value="mirror"]')!.disabled).toBe(true);
    expect(text(r.root.querySelector('[data-testid="mirror-no-copy"]')!)).toBe(
      'A mirror keeps every package it discovers, and this repository keeps no copy of downloaded artifacts.',
    );
    expect(text(r.root.querySelector('quader-mirror-settings .mirror > p.hint')!)).toBe(
      'This repository fetches what clients ask for and, as the section Cache sets, keeps no copy of it.',
    );
    // What the save accepts beside pass-through and that acts only through a stored copy keeps its value and says that it rests.
    await openSection(r.fixture, r.root, 'Delivery');
    expect(text(r.root.querySelector('[data-testid="delivery-no-copy"]')!)).toBe(
      'While this repository keeps no copy of downloaded artifacts, nothing is fetched for examination.',
    );
    expect(r.root.querySelector<HTMLInputElement>('quader-repository-delivery .check-row input')!.checked).toBe(true);
    await openSection(r.fixture, r.root, 'Kept in sync');
    // One sentence for the state: the line under the interval says that the syncs download nothing, not what they download how often.
    expect(text(r.root.querySelector('[data-testid="syncs-no-copy"]')!)).toBe(
      'While this repository keeps no copy of downloaded artifacts, its syncs download nothing.',
    );
    expect(text(r.root.querySelector('quader-repository-syncs')!)).not.toContain('downloads what is new');
    // Nothing is downloaded ahead: the probe's box and the platforms say so in place of what they download.
    const ahead = 'While this repository keeps no copy of downloaded artifacts, nothing is downloaded ahead.';
    expect(text(r.root.querySelector('[data-testid="probe-no-copy"]')!)).toBe(ahead);
    await openSection(r.fixture, r.root, 'OCI (Docker) settings');
    expect(text(r.root.querySelector('quader-format-settings')!)).toContain(ahead);
    expect(text(r.root.querySelector('quader-format-settings')!)).not.toContain('downloads ahead.');
    await expectAccessible(r.root);

    // A package format's scanning needs no stored copy to block what it cannot check yet (Q-REPO-617): that box stays free.
    const npm = await open(remote('npm-pass', 'npm'), 'npm-pass');
    await openSection(npm.fixture, npm.root, 'Vulnerability scanning');
    expect(npm.root.querySelectorAll('quader-repository-vulnerabilities .check-row input')[2]!.hasAttribute('aria-disabled')).toBe(false);
  });

  describe('Debian', () => {
    const withDeb = (cls: 'local' | 'remote' | 'virtual', deb?: Record<string, unknown>) => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, DEB_FORMAT];
      fake.repositories.push({
        key: `deb-${cls}`,
        project: 'web',
        class: cls,
        format: 'deb',
        description: 'APT',
        ...(deb ? { deb: deb as never } : {}),
      });
    };
    const openDeb = (cls: 'local' | 'remote' | 'virtual', deb?: Record<string, unknown>, capabilities?: string[], manage = true) =>
      renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: `deb-${cls}` },
        ...(capabilities ? { capabilities } : {}),
        setup: (get) => {
          withDeb(cls, deb)(get(RepositoriesApi) as FakeRepositoriesApi);
          if (!manage) (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
        },
      });
    const tabNames = (r: Awaited<ReturnType<typeof openDeb>>) =>
      sectionHeadings(r.root);

    it('R-DEB-030 R-UI-021 a local repository has the sections of its format settings, signing keys, indexes and the APT guide', async () => {
      const r = await openDeb('local');
      expect(tabNames(r)).toEqual(['Debian (APT) settings', 'Access details', 'Malware scan', 'Signatures', 'Download links', 'Storage quota', 'Property sets', 'Administrator notes', 'Signing keys', 'Indexes', 'Service accounts', 'Details', 'API', 'Advanced']);
      await openTab(r, 'Signing keys');
      // The key is named by its creation; its fingerprint stands behind its button (R-UI-283).
      expect(text(r.root)).toContain('01.11.2026 09:00:00');
      expect((r.get(SigningKeysApi) as FakeSigningKeysApi).calls).toContain('list');
      // The page asks the index state once to learn whether the repository keeps one (Q-REPO-682); the panel reads it when opened.
      const api = r.get(IndexStateApi) as FakeIndexStateApi;
      expect(api.calls.filter((c) => c === 'state')).toEqual(['state']);
      await openTab(r, 'Index');
      expect(api.calls.filter((c) => c === 'state')).toEqual(['state', 'state']);
      expect(text(r.root)).toContain('Waiting for a build');
      await expectAccessible(r.root);
    });

    it('R-UI-042 the section of the signing keys is open again after the sign-in the creation of a key asked for', async () => {
      browserStorage.set('session', 'quader.draft:/#signing-keys', '{"choice":"import"}');
      const r = await openDeb('local');
      expect(r.root.querySelector('#signing-import-key')).not.toBeNull();
      expect(browserStorage.get('session', 'quader.draft:/#signing-keys')).toBeNull();
    });

    it('R-UI-290 R-DEB-015 someone who may write repositories or holds manage can promote; a reader of the configuration sees the keys without the buttons', async () => {
      const writer = await openDeb('virtual', undefined, undefined, false);
      await openTab(writer, 'Signing keys');
      expect(text(writer.root)).toContain('Generate a next key');
      const reader = await openDeb('virtual', undefined, ['repositories:read-config'], false);
      await openTab(reader, 'Signing keys');
      // The key is named by its creation; its fingerprint stands behind its button (R-UI-283).
      expect(text(reader.root)).toContain('01.11.2026 09:00:00');
      expect(text(reader.root)).not.toContain('Generate a next key');
      await openTab(reader, 'Index');
      expect(text(reader.root)).not.toContain('Rebuild all indexes');
      // A permission policy grants manage on the repository to someone who may not edit its settings (deb-signing.md).
      const manager = await openDeb('virtual', undefined, ['repositories:read-config']);
      await openTab(manager, 'Signing keys');
      expect(text(manager.root)).toContain('Generate a next key');
      await openTab(manager, 'Index');
      expect(text(manager.root)).toContain('Rebuild all indexes');
    });

    it('R-UI-087 R-DEB-015 a holder of manage who may not read the configuration finds the keys and the indexes under the consumer view; a reader finds none', async () => {
      const consumerOf = (manage: boolean) =>
        renderScreen(RepositoryDetail, {
          inputs: { project: 'web', key: 'deb-local' },
          // A plain user: no capability and no system role, so the permission check alone decides.
          capabilities: [],
          setup: (get) => {
            const fake = get(RepositoriesApi) as FakeRepositoriesApi;
            withDeb('local')(fake);
            fake.consumerOnly = true;
            (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage' || (manage && c.repository === 'web/deb-local');
          },
        });
      const manager = await consumerOf(true);
      expect(text(manager.root)).toContain('You may use this repository but not read or change its configuration.');
      expect(tabNames(manager)).toEqual(['Signing keys', 'Indexes']);
      expect(manager.root.querySelector('textarea, form')).toBeNull();
      await openTab(manager, 'Signing keys');
      // The key is named by its creation; its fingerprint stands behind its button (R-UI-283).
      expect(text(manager.root)).toContain('01.11.2026 09:00:00');
      expect(text(manager.root)).toContain('Generate a next key');
      await openTab(manager, 'Index');
      expect(text(manager.root)).toContain('Rebuild all indexes');
      await expectAccessible(manager.root);

      const reader = await consumerOf(false);
      expect(text(reader.root)).toContain('You may use this repository but not read or change its configuration.');
      expect(tabNames(reader)).toEqual([]);
      expect((reader.get(IndexStateApi) as FakeIndexStateApi).calls).toEqual([]);
      expect((reader.get(SigningKeysApi) as FakeSigningKeysApi).calls).toEqual([]);
    });

    it('R-HEX-006 R-UI-290 a remote of a format that declares keys for its remotes shows its keys and rotates them as a local does', async () => {
      // No format declares remotes yet (Hex will, HEX-6): the test gives Debian's descriptor the declaration.
      const r = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'deb-remote' },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          withDeb('remote')(fake);
          fake.formatsResult = [GENERIC_FORMAT, { ...DEB_FORMAT, signingKeys: { kind: 'rsa', rotation: 'announce', remotes: true } }];
        },
      });
      expect(tabNames(r)).toContain('Signing keys');
      await openTab(r, 'Signing keys');
      // The key is named by its creation; its fingerprint stands behind its button (R-UI-283).
      expect(text(r.root)).toContain('01.11.2026 09:00:00');
      expect(text(r.root)).toContain('Generate a next key');
      expect((r.get(SigningKeysApi) as FakeSigningKeysApi).calls).toContain('list');
      await expectAccessible(r.root);
    });

    const KEYS = [
      { fingerprint: 'AAAA000000000000000000000000000000001111', userId: 'Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>', created: '2023-01-21T21:30:12Z' },
      { fingerprint: 'BBBB000000000000000000000000000000002222', userId: '', created: '2025-04-26T10:56:43Z' },
    ];

    it('R-DEB-020 a remote repository has no signing keys and no index state of its own and shows its upstream keys by user ID and date, the block never', async () => {
      const r = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: KEYS });
      const names = tabNames(r);
      expect(names).not.toContain('Signing keys');
      expect(names).not.toContain('Index');
      await openTab(r, 'Debian (APT)');
      const section = r.root.querySelector('[data-testid="upstream-keys"]')!;
      // Each key by what a person recognises; its fingerprint is a detail behind the button (R-UI-283, Q-UI-2064).
      expect(
        [...section.querySelectorAll('[data-testid="archive-keys"] li')].map((li) => [
          text(li.querySelector('.key-name span')!),
          text(li.querySelector('.key-created')!).startsWith('Created '),
          li.querySelector('time')?.getAttribute('datetime'),
        ]),
      ).toEqual([
        ['Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>', true, '2023-01-21T21:30:12Z'],
        ['Key without a user ID', true, '2025-04-26T10:56:43Z'],
      ]);
      expect(text(section)).not.toContain('AAAA');
      expect(section.querySelector('quader-hash-details button')?.getAttribute('aria-label')).toBe(
        'Fingerprints of Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>',
      );
      // The armored block stays the value the remote verifies with: no field shows it, the fold to replace it is closed and empty.
      const field = r.root.querySelector<HTMLTextAreaElement>('#f-deb-upstreamKeys')!;
      expect(field.value).toBe('');
      expect(field.closest('quader-disclosure')?.querySelector('[aria-expanded]')?.getAttribute('aria-expanded')).toBe('false');
      expect(section.closest('form')?.textContent).not.toContain('BLOCK');
    });

    it('R-DEB-020 R-RPM-017 each upstream key of a Debian and of an RPM remote says how long it is valid: until its end, its end within 30 days, that it has ended', async () => {
      const day = 24 * 60 * 60 * 1000;
      const at = (days: number) => new Date(Date.now() + days * day).toISOString();
      const ends = [at(31), at(29), at(-1), undefined];
      const list = ends.map((expiresAt, i) => ({ fingerprint: `${i}`.repeat(40), userId: `Key ${i}`, created: '2025-04-26T10:56:43Z', expiresAt }));
      const rows = (root: HTMLElement) =>
        [...root.querySelectorAll('[data-testid="upstream-keys"] li')].map((li) => {
          const end = li.querySelector('[data-testid="archive-key-end"]');
          return [end ? text(end).replace(/\s*\S*\d.*$/, '') : '', end?.querySelector('time')?.getAttribute('datetime'), end?.className.replace('key-end', '').trim()];
        });
      const want = [
        ['Valid until', ends[0], ''],
        ['Ends on', ends[1], 'soon'],
        ['Ended on', ends[2], 'ended'],
        ['', undefined, undefined],
      ];
      const deb = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: list });
      await openTab(deb, 'Debian (APT)');
      expect(rows(deb.root)).toEqual(want);
      const rpm = await open((fake) => {
        fake.formatsResult = [GENERIC_FORMAT, RPM_FORMAT];
        fake.repositories.push({
          key: 'rocky',
          project: 'web',
          class: 'remote',
          format: 'rpm',
          description: 'Rocky Linux',
          remote: { url: 'https://dl.rockylinux.org/pub/rocky/' },
          rpm: { upstreamKeys: 'BLOCK', upstreamKeyList: list },
        } as never);
      }, 'rocky');
      expect(rows(rpm.root)).toEqual(want);
      expect(rpm.root.querySelector<HTMLTextAreaElement>('#f-rpm-upstreamKeys')!.value).toBe('');
      await expectAccessible(rpm.root);
      // Remove the keys says what an RPM remote does without them.
      button(rpm.root.querySelector<HTMLElement>('[data-testid="upstream-keys"]')!, 'Remove the keys').click();
      await settle(rpm.fixture);
      const dialog = rpm.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
      expect(text(dialog)).toContain('stores what its upstream sends without checking its signature');
      expect(text(dialog)).not.toContain('apt');
      button(dialog, 'Remove the keys').click();
      await settle(rpm.fixture);
      expect((rpm.get(RepositoriesApi) as FakeRepositoriesApi).patches.map((p) => p.patch)).toEqual([{ rpm: { upstreamKeys: null } }]);
    });

    it('R-DEB-020 Replace the keys sends the new block, an emptied field keeps the stored one, and the list is never written back', async () => {
      const r = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: KEYS });
      await openTab(r, 'Debian (APT)');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const field = r.root.querySelector<HTMLTextAreaElement>('#f-deb-upstreamKeys')!;
      type(field, 'NEW BLOCK');
      await settle(r.fixture);
      expect(text(r.root)).toContain('Unsaved changes');
      type(field, '');
      await settle(r.fixture);
      expect(saveButton(r.root, 'Debian (APT)').disabled).toBe(true);
      type(field, 'NEW BLOCK');
      await settle(r.fixture);
      saveButton(r.root, 'Debian (APT)').click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ deb: { upstreamKeys: 'NEW BLOCK' } });
    });

    it('R-DEB-020 Remove the keys asks first naming every key, then patches upstreamKeys null at once; a typed replacement goes, a refusal stands in the section', async () => {
      const r = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: KEYS });
      await openTab(r, 'Debian (APT)');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const section = r.root.querySelector<HTMLElement>('[data-testid="upstream-keys"]')!;
      type(r.root.querySelector<HTMLTextAreaElement>('#f-deb-upstreamKeys')!, 'NEW BLOCK');
      await settle(r.fixture);
      const removeButton = button(section, 'Remove the keys');
      expect(removeButton.classList).toContain('btn-danger');
      const dialog = async () => {
        button(section, 'Remove the keys').click();
        await settle(r.fixture);
        return r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
      };
      // Cancel sends nothing.
      let d = await dialog();
      expect(text(d)).toContain('Remove the upstream keys of web/deb-remote?');
      expect(text(d)).toContain('stores what its upstream sends without checking its signature');
      expect([...d.querySelectorAll('.items li')].map((li) => text(li))).toEqual([
        'Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>',
        'Key without a user ID',
      ]);
      button(d, 'Cancel').click();
      await settle(r.fixture);
      expect(fake.patches).toEqual([]);
      // A mirror needs keys: the server's refusal stands in the section, and nothing changes.
      const patch = fake.patch.bind(fake);
      fake.patch = async () => {
        throw new ApiError(
          422,
          { code: 'validation_failed', errors: [{ pointer: '/deb/upstreamKeys', code: 'required', detail: 'A mirror needs upstream keys.' }] },
          null,
        );
      };
      d = await dialog();
      button(d, 'Remove the keys').click();
      await settle(r.fixture);
      const form = section.closest('form')!;
      expect(form.querySelector('[role="alert"]')).not.toBeNull();
      expect(form.querySelectorAll('.field-error')).toHaveLength(1); // under the keys' field alone, not above the other settings too
      expect(section.querySelectorAll('[data-testid="archive-keys"] li').length).toBe(2);
      // Confirmed, the removal is sent alone; the server derives the empty list from the removed block.
      fake.patch = patch;
      fake.beforePatch = () => {
        const i = fake.repositories.findIndex((x) => x.key === 'deb-remote');
        fake.repositories[i] = { ...fake.repositories[i]!, deb: { upstreamKeys: 'BLOCK', upstreamKeyList: [] } as never };
        fake.beforePatch = null;
      };
      d = await dialog();
      button(d, 'Remove the keys').click();
      await settle(r.fixture);
      expect(fake.patches.map((p) => p.patch)).toEqual([{ deb: { upstreamKeys: null } }]);
      expect(text(section)).toContain('No key is stored.');
      expect([...section.querySelectorAll('button')].some((b) => text(b) === 'Remove the keys')).toBe(false);
      expect(r.root.querySelector<HTMLTextAreaElement>('#f-deb-upstreamKeys')!.value).toBe('');
      expect(saveButton(r.root, 'Debian (APT)').disabled).toBe(true);
      await expectAccessible(r.root);
    });

    it('R-DEB-020 Accept signatures of expired keys stands under the keys, warns as long as it is stored, and goes with the keys', async () => {
      const warning = 'The remote accepts signatures of keys that have expired since';
      const r = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: KEYS });
      await openTab(r, 'Debian (APT)');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const keys = r.root.querySelector<HTMLElement>('[data-testid="upstream-keys"]')!;
      const box = r.root.querySelector<HTMLInputElement>('#f-deb-acceptExpiredKeys')!;
      expect(box.checked).toBe(false);
      expect(keys.compareDocumentPosition(box) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(text(r.root)).not.toContain(warning);
      box.click();
      await settle(r.fixture);
      saveButton(r.root, 'Debian (APT)').click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ deb: { acceptExpiredKeys: true } });
      expect([...r.root.querySelectorAll('.banner-warning')].filter((b) => text(b).includes(warning))).toHaveLength(1);
      button(keys, 'Remove the keys').click();
      await settle(r.fixture);
      button(r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, 'Remove the keys').click();
      await settle(r.fixture);
      expect(fake.patches[1]?.patch).toEqual({ deb: { upstreamKeys: null, acceptExpiredKeys: null } });
      expect(text(r.root)).not.toContain(warning);
      expect(saveButton(r.root, 'Debian (APT)').disabled).toBe(true);
    });

    it('R-DEB-019 Accept releases past their Valid-Until warns as long as it is stored, and goes with the keys', async () => {
      const warning = 'The remote takes releases past their Valid-Until';
      const r = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: KEYS, acceptExpiredReleases: true });
      await openTab(r, 'Debian (APT)');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      expect(r.root.querySelector<HTMLInputElement>('#f-deb-acceptExpiredReleases')!.checked).toBe(true);
      expect([...r.root.querySelectorAll('.banner-warning')].filter((b) => text(b).includes(warning))).toHaveLength(1);
      expect(text(r.root)).not.toContain('signatures of keys that have expired since');
      button(r.root.querySelector<HTMLElement>('[data-testid="upstream-keys"]')!, 'Remove the keys').click();
      await settle(r.fixture);
      button(r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, 'Remove the keys').click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ deb: { upstreamKeys: null, acceptExpiredReleases: null } });
      expect(text(r.root)).not.toContain(warning);
    });

    it('R-DEB-020 the read-only list of keys is never written back: changing another setting patches that setting only', async () => {
      const r = await openDeb('remote', { upstreamKeys: 'BLOCK', upstreamKeyList: KEYS });
      await openTab(r, 'Mirror');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const mirror = r.root.querySelector<HTMLInputElement>('input[name="remote-mode"][value="mirror"]')!;
      mirror.checked = true;
      mirror.dispatchEvent(new Event('change', { bubbles: true }));
      await settle(r.fixture);
      type(r.root.querySelector<HTMLTextAreaElement>('#f-deb-mirror-suites')!, 'stable');
      await settle(r.fixture);
      saveButton(r.root, 'Mirror').click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ remote: { mode: 'mirror' }, deb: { mirror: { suites: ['stable'] } } });
    });
  });

  describe('Indexes', () => {
    // The formats as the catalog names them: apk's index state, Conda's and RubyGems' rebuild without one (Q-UI-2407).
    const APK = { ...DEB_FORMAT, name: 'apk', signingKeys: null };
    const RUBYGEMS = { ...PACKAGE_FORMAT, name: 'rubygems' };
    /** The page of `<format>-<class>`; `manage` is the permission check's answer, `refused` the server's refusals of the two reads. */
    const openIndex = (
      format: FormatDescriptor,
      cls: 'local' | 'remote' | 'virtual',
      options: { manage?: boolean; capabilities?: string[]; refused?: { state?: boolean; reindex?: boolean } } = {},
    ) =>
      renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: `${format.name}-${cls}` },
        ...(options.capabilities ? { capabilities: options.capabilities } : {}),
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, format];
          fake.repositories.push({ key: `${format.name}-${cls}`, project: 'web', class: cls, format: format.name });
          const index = get(IndexStateApi) as FakeIndexStateApi;
          if (options.refused?.state) index.stateRefusal = NOT_APPLICABLE;
          if (options.refused?.reindex) index.reindexRefusal = NOT_APPLICABLE;
          if (options.manage === false) (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
        },
      });
    const calls = (r: Awaited<ReturnType<typeof openIndex>>) => (r.get(IndexStateApi) as FakeIndexStateApi).calls;
    /** The hint below the heading of the section Indexes. */
    const indexHint = (root: HTMLElement) => {
      const toggle = [...root.querySelectorAll<HTMLElement>('quader-disclosure .toggle')].find((b) => text(b).endsWith('Indexes'))!;
      return text(toggle.closest('quader-disclosure')!.querySelector(':scope > .disclosure > .hint')!);
    };

    it('R-UI-291 R-APK-018 a virtual apk repository, whose index state and rebuild the server refuses, has no section Indexes; a local one has both', async () => {
      const virtual = await openIndex(APK, 'virtual', { refused: { state: true, reindex: true } });
      expect(sectionHeadings(virtual.root)).not.toContain('Indexes');
      expect(calls(virtual)).toEqual(['state', 'latestReindex']);
      // The refusals are the answers, not errors of the page.
      expect(virtual.root.querySelector('[role="alert"]')).toBeNull();

      const local = await openIndex(APK, 'local');
      expect(sectionHeadings(local.root)).toContain('Indexes');
      await openSection(local.fixture, local.root, 'Indexes');
      expect(local.root.querySelector('[data-testid="index-state-table"]')).not.toBeNull();
      expect(local.root.querySelector('[data-testid="index-state-reindex"]')).not.toBeNull();
    });

    it('R-UI-291 R-CONDA-018 R-GEMS-020 a Conda virtual repository and a RubyGems remote with rules offer the rebuild alone, through the same read', async () => {
      const conda = await openIndex(CONDA_FORMAT, 'virtual');
      expect(sectionHeadings(conda.root)).toContain('Indexes');
      // No index state: the format has none (indexState), so the page does not ask for one.
      expect(calls(conda)).toEqual(['latestReindex']);
      await openSection(conda.fixture, conda.root, 'Indexes');
      expect(conda.root.querySelector('[data-testid="index-state-table"]')).toBeNull();
      expect(text(conda.root.querySelector('quader-index-rebuild')!)).toContain('Every index is built again from the members.');
      await expectAccessible(conda.root);

      const gems = await openIndex(RUBYGEMS, 'remote');
      await openSection(gems.fixture, gems.root, 'Indexes');
      expect(text(gems.root.querySelector('quader-index-rebuild')!)).toContain("The upstream's index is read whole again");
      // A remote without delivery rules: the server refuses, and the page offers nothing.
      const plain = await openIndex(RUBYGEMS, 'remote', { refused: { reindex: true } });
      expect(sectionHeadings(plain.root)).not.toContain('Indexes');
    });

    it('R-UI-291 R-DEB-014 R-RPM-017 a Debian remote shows the suites it holds in the section Indexes, an RPM remote its folders; a remote of another format is not asked', async () => {
      const deb = await openIndex(DEB_FORMAT, 'remote', { refused: { reindex: true } });
      expect(sectionHeadings(deb.root)).toContain('Indexes');
      expect(indexHint(deb.root)).toBe('The suites fetched from the upstream, and the end of life of their releases.');
      await openSection(deb.fixture, deb.root, 'Indexes');
      expect(deb.root.querySelector('[data-testid="upstream-index-table"]')).not.toBeNull();
      expect(deb.root.querySelector('[data-testid="index-state-table"]')).toBeNull();
      expect(deb.root.querySelector('[data-testid="index-state-reindex"]')).toBeNull();
      const rpm = await openIndex(RPM_FORMAT, 'remote', { refused: { reindex: true } });
      expect(indexHint(rpm.root)).toBe('The folders fetched from the upstream, when each last changed, and why new metadata was refused.');
      const apk = await openIndex(APK, 'remote', { refused: { reindex: true } });
      expect(sectionHeadings(apk.root)).not.toContain('Indexes');
      expect(calls(apk)).not.toContain('state');
    });

    it('R-UI-291 R-REPO-016 the rebuild is asked of the server only for whoever may manage the repository; a reader of the configuration is offered none', async () => {
      const reader = await openIndex(CONDA_FORMAT, 'virtual', { manage: false, capabilities: ['repositories:read-config'] });
      expect(sectionHeadings(reader.root)).not.toContain('Indexes');
      expect(calls(reader)).not.toContain('latestReindex');
    });

    it('R-NPM-035 R-NUGET-025 Package metadata stands where the server answers the reindex of an npm or NuGet repository', async () => {
      const local = await openIndex(PACKAGE_FORMAT, 'local');
      expect(sectionHeadings(local.root)).toContain('Package metadata');
      expect(sectionHeadings(local.root)).not.toContain('Indexes');
      const virtual = await openIndex(NUGET_FORMAT, 'virtual', { refused: { reindex: true } });
      expect(sectionHeadings(virtual.root)).not.toContain('Package metadata');
      expect(sectionHeadings(virtual.root)).not.toContain('Indexes');
    });

    it('R-UI-291 the section\'s hint says what it shows: the state and the rebuild, the rebuild alone, or the state alone', async () => {
      expect(indexHint((await openIndex(APK, 'local')).root)).toBe("The state of the repository's indexes, and a rebuild.");
      expect(indexHint((await openIndex(CONDA_FORMAT, 'virtual')).root)).toBe("A rebuild of the repository's indexes.");
      const reader = await openIndex(DEB_FORMAT, 'local', { manage: false, capabilities: ['repositories:read-config'] });
      expect(indexHint(reader.root)).toBe("The state of the repository's indexes.");
      expect(calls(reader)).not.toContain('latestReindex');
    });

    describe('one read', () => {
      // Date follows the test's clock: a section opened at once after the page's read asks nothing more, at any load of the machine.
      beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] }));
      afterEach(() => void vi.useRealTimers());

      it('R-UI-291 R-NPM-035 R-UI-213 the page reads the newest reindex once as it opens, for the panel that shows it', async () => {
        const npm = await openIndex(PACKAGE_FORMAT, 'local');
        await openSection(npm.fixture, npm.root, 'Package metadata');
        expect(npm.root.querySelector('[data-testid="reindex"]')).not.toBeNull();
        expect(calls(npm)).toEqual(['latestReindex']);
        const conda = await openIndex(CONDA_FORMAT, 'virtual');
        await openSection(conda.fixture, conda.root, 'Indexes');
        expect(conda.root.querySelector('[data-testid="index-state-reindex"]')).not.toBeNull();
        expect(calls(conda)).toEqual(['latestReindex']);
      });
    });
  });

  describe('Ansible Galaxy', () => {
    const withAnsible = (cls: 'local' | 'remote' | 'virtual', ansible?: Record<string, unknown>) => (fake: FakeRepositoriesApi) => {
      fake.formatsResult = [GENERIC_FORMAT, ANSIBLE_FORMAT];
      fake.repositories.push({
        key: `ansible-${cls}`,
        project: 'web',
        class: cls,
        format: 'ansible',
        description: 'Galaxy',
        ...(ansible ? { ansible: ansible as never } : {}),
      });
    };
    const openAnsible = (cls: 'local' | 'remote' | 'virtual', ansible?: Record<string, unknown>, capabilities?: string[]) =>
      renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: `ansible-${cls}` },
        ...(capabilities ? { capabilities } : {}),
        setup: (get) => withAnsible(cls, ansible)(get(RepositoriesApi) as FakeRepositoriesApi),
      });
    const tabNames = (r: Awaited<ReturnType<typeof openAnsible>>) =>
      sectionHeadings(r.root);

    it('R-ANS-026 a local repository has the tabs for its import tasks, its tombstones and the ansible-galaxy guide, loaded when opened', async () => {
      const r = await openAnsible('local');
      expect(tabNames(r)).toEqual(expect.arrayContaining(['Import tasks', 'Tombstones']));
      const api = r.get(AnsibleApi) as FakeAnsibleApi;
      expect(api.calls).toEqual([]);
      await openTab(r, 'Import tasks');
      expect(api.calls).toEqual(['importTasks']);
      expect(text(r.root)).toContain('acme.tools');
      await openTab(r, 'Tombstones');
      expect(api.calls).toContain('tombstones');
      await expectAccessible(r.root);
    });

    it('R-ANS-026 a virtual repository shows the import tasks of its deployment target and has no tombstones', async () => {
      const r = await openAnsible('virtual');
      expect(tabNames(r)).toContain('Import tasks');
      expect(tabNames(r)).not.toContain('Tombstones');
    });

    it('R-ANS-026 a remote repository has neither tab, and its hub settings are the format settings', async () => {
      const r = await openAnsible('remote', { authUrl: 'https://sso.example.com/token', clientId: 'cloud-services' });
      expect(tabNames(r)).not.toContain('Import tasks');
      expect(tabNames(r)).not.toContain('Tombstones');
      const settings = tabNames(r).find((n) => n.includes('Ansible Galaxy'))!;
      await openTab(r, settings);
      expect(r.root.querySelector<HTMLInputElement>('#f-ansible-authUrl')?.value).toBe('https://sso.example.com/token');
      expect(r.root.querySelector<HTMLInputElement>('#f-ansible-clientId')?.value).toBe('cloud-services');
    });

    it('R-ANS-012 someone who cannot write the configuration sees the tombstones without the clearing, unless a policy grants manage', async () => {
      const r = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'ansible-local' },
        capabilities: ['repositories:read-config'],
        setup: (get) => {
          withAnsible('local')(get(RepositoriesApi) as FakeRepositoriesApi);
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
        },
      });
      await openTab(r, 'Tombstones');
      expect(text(r.root)).toContain('acme.tools');
      expect([...r.root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Clear acme.tools 1.0.0');
      const manager = await openAnsible('local', undefined, ['repositories:read-config']);
      await openTab(manager, 'Tombstones');
      expect(manager.root.querySelector('[data-testid="ansible-tombstone-clear"]')).not.toBeNull();
    });

    it('R-UI-087 R-ANS-009 every reader finds the import tasks under the consumer view, of a local and of a virtual repository', async () => {
      for (const cls of ['local', 'virtual'] as const) {
        const reader = await renderScreen(RepositoryDetail, {
          inputs: { project: 'web', key: `ansible-${cls}` },
          capabilities: [],
          setup: (get) => {
            const fake = get(RepositoriesApi) as FakeRepositoriesApi;
            withAnsible(cls)(fake);
            fake.consumerOnly = true;
            (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
          },
        });
        expect(tabNames(reader)).toEqual(['Import tasks']);
        await openTab(reader, 'Import tasks');
        expect((reader.get(AnsibleApi) as FakeAnsibleApi).calls).toEqual(['importTasks']);
        expect(text(reader.root)).toContain('acme.tools');
        await expectAccessible(reader.root);
      }
    });

    it('R-UI-087 R-ANS-012 a holder of manage who may not read the configuration finds the tombstones under the consumer view; a reader does not', async () => {
      const consumerOf = (manage: boolean) =>
        renderScreen(RepositoryDetail, {
          inputs: { project: 'web', key: 'ansible-local' },
          // A plain user: no capability and no system role, so the permission check alone decides.
          capabilities: [],
          setup: (get) => {
            const fake = get(RepositoriesApi) as FakeRepositoriesApi;
            withAnsible('local')(fake);
            fake.consumerOnly = true;
            (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage' || manage;
          },
        });
      const manager = await consumerOf(true);
      // The rebuild of the Galaxy's index, which the server accepts for a local repository (R-REPO-016, Q-UI-2407).
      expect(tabNames(manager)).toEqual(['Indexes', 'Import tasks', 'Tombstones']);
      await openTab(manager, 'Tombstones');
      expect(text(manager.root)).toContain('acme.tools');
      expect(manager.root.querySelector('[data-testid="ansible-tombstone-clear"]')).not.toBeNull();
      await expectAccessible(manager.root);
      const reader = await consumerOf(false);
      expect(tabNames(reader)).toEqual(['Import tasks']);
      expect((reader.get(AnsibleApi) as FakeAnsibleApi).calls).toEqual([]);
    });
  });
});

describe('A repository that is gone leaves the remembered places (R-UI-167)', () => {
  /** The store of the fakes' signed-in principal, as the search and the side bar read it. */
  const STORE = 'quader.frequent.00000000-0000-0000-0000-000000000001';
  const remember = (...refs: string[]) =>
    browserStorage.set('local', STORE, JSON.stringify({ repositories: refs.map((id, i) => ({ id, visits: 1, last: 1000 - i })), projects: [] }));
  const remembered = (r: Awaited<ReturnType<typeof open>>) => r.get(FrequentPlaces).recentRepositories().map((v) => v.id);

  beforeEach(() => browserStorage.clear('local'));
  afterEach(() => browserStorage.clear('local'));

  it('R-UI-167 the deletion the person confirmed forgets the repository at once, also while its job runs', async () => {
    const r = await open((fake) => {
      remember('web/releases');
      fake.deleteResult = { done: false, job: { id: 'job-1', kind: 'repository-delete', state: 'queued', href: '/api/v1/system/jobs/job-1' } };
    });
    // Opening the page recorded the visit.
    expect(remembered(r)).toEqual(['web/generic-local', 'web/releases']);
    button(r.root, 'Delete repository').click();
    await settle(r.fixture);
    const dialog = r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
    type(dialog.querySelector<HTMLInputElement>('#confirm-name')!, 'generic-local');
    await settle(r.fixture);
    button(dialog, 'Delete repository').click();
    await settle(r.fixture);
    expect((r.get(RepositoriesApi) as FakeRepositoriesApi).deleteCalls).toHaveLength(1);
    expect(remembered(r)).toEqual(['web/releases']);
  });

  it('R-UI-167 a move forgets the name the repository had', async () => {
    const r = await renderScreen(RepositoryDetail, {
      inputs: { project: 'web', key: 'generic-local' },
      setup: (get) => {
        (get(ProjectsApi) as FakeProjectsApi).projects = [sampleProject(), sampleProject({ key: 'platform', displayName: 'Platform' })];
      },
    });
    expect(remembered(r)).toEqual(['web/generic-local']);
    const target = r.root.querySelector<HTMLSelectElement>('select[name="moveTarget"]')!;
    target.value = 'platform';
    target.dispatchEvent(new Event('change'));
    await settle(r.fixture);
    button(r.root, 'Move repository').click();
    await settle(r.fixture);
    button(r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!, 'Move repository').click();
    await settle(r.fixture);
    expect((r.get(RepositoriesApi) as FakeRepositoriesApi).moves).toEqual([{ ref: 'web/generic-local', project: 'platform' }]);
    expect(remembered(r)).toEqual([]);
  });

  it('R-UI-167 a repository its settings page does not find is forgotten, and one that is being deleted is not recorded', async () => {
    const missing = await open(() => remember('web/missing', 'web/releases'), 'missing');
    expect(text(missing.root)).not.toContain('Save changes');
    expect(remembered(missing)).toEqual(['web/releases']);

    browserStorage.clear('local');
    const deleting = await open((fake) => {
      fake.repositories[0] = { ...fake.repositories[0]!, lifecycle: 'deleting' };
    });
    expect(text(deleting.root)).toContain('This repository is being deleted.');
    expect(remembered(deleting)).toEqual([]);
  });
});
