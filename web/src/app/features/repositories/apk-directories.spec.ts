import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { vi } from 'vitest';
import { RepositoriesApi, Repository } from '../../api/repositories-api';
import { ALPINE_DIRECTORIES, APK_FORMAT, FakeRepositoriesApi, GENERIC_FORMAT, OPENWRT_DIRECTORIES } from '../../api/testing/fakes-catalog';
import { apkUpstreamTest } from '../../api/testing/fakes-upstream-test';
import { button, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { RepositoryCreate } from './repository-create';
import { RepositoryDetail } from './repository-detail';
import { EMPTY_UPSTREAM, upstreamTestBody } from './upstream-model';

// The directories of an Alpine remote's tree in its forms and its connection test (formats/alpine.md R-APK-017, Q-APK-108070, Q-APK-108080).

const URL = 'https://mirror.example.org/alpine/v3.25/';
const DIRECTORIES = '#f-apk-directories';
const KEPT = '#f-apk-mirror-directories';
const OFFERED = ['main/x86_64', 'community/x86_64'];

const lines = (r: { root: ParentNode }, selector: string) =>
  r.root.querySelector<HTMLTextAreaElement>(selector)!.value.split('\n').filter((l) => l !== '');

describe('The directories of an Alpine remote', () => {
  /** The creation form of an Alpine remote with its key, in the mode given, for a reader with the capabilities given. */
  async function openRemote(options: { mode?: 'cache' | 'mirror'; capabilities?: readonly string[] } = {}) {
    const r = await renderScreen(RepositoryCreate, {
      inputs: { project: 'web', format: 'apk' },
      ...(options.capabilities ? { capabilities: options.capabilities } : {}),
      setup: (get) => ((get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, APK_FORMAT]),
    });
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    r.root.querySelector<HTMLInputElement>('input[name="class"][value="remote"]')!.click();
    await settle(r.fixture);
    type(r.root.querySelector<HTMLInputElement>('#f-key')!, 'alpine-cache');
    button(r.root, /Advanced settings/).click();
    await settle(r.fixture);
    if (options.mode === 'mirror') {
      r.root.querySelector<HTMLInputElement>('input[name="remote-mode"][value="mirror"]')!.click();
      await settle(r.fixture);
    }
    return { ...r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
  }

  /** Tests the connection to `URL`, which answers `state`. */
  async function testAt(r: Awaited<ReturnType<typeof openRemote>>, state: Parameters<typeof apkUpstreamTest>[1]) {
    type(r.root.querySelector<HTMLInputElement>('#f-remote-url')!, URL);
    r.fake.upstreamTestResult = apkUpstreamTest(URL, state);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
  }

  for (const mode of ['cache', 'mirror'] as const) {
    it(`R-APK-017 the field of a ${mode} holds the directories in effect, those of the well-known registry chosen, and an untouched one is not sent`, async () => {
      const r = await openRemote({ mode });
      expect(lines(r, DIRECTORIES)).toEqual([...ALPINE_DIRECTORIES]);
      [...r.root.querySelectorAll<HTMLButtonElement>('quader-upstream-settings button.preset')].find((b) => text(b).includes('OpenWrt'))!.click();
      await settle(r.fixture);
      expect(lines(r, DIRECTORIES)).toEqual(OPENWRT_DIRECTORIES);
      if (mode === 'mirror') expect(lines(r, KEPT)).toEqual([]);
      else expect(r.root.querySelector(KEPT)).toBeNull();
      button(r.root, 'Create repository').click();
      await settle(r.fixture);
      const sent = r.fake.repositories.find((x) => x.key === 'alpine-cache') as Repository;
      expect(sent.remote?.url).toBe('https://downloads.openwrt.org/');
      expect(sent.apk ?? {}).not.toHaveProperty('directories');
      expect(sent.apk ?? {}).not.toHaveProperty('mirror');
    });
  }

  it('R-APK-017 R-UI-288 the directories a test found stand in its stage, and Use these directories puts them in the field and tests again', async () => {
    const r = await openRemote();
    await testAt(r, 'offer');
    const stage = r.root.querySelector('[data-testid="connection-test"] [data-stage="directories"]')!;
    expect(text(stage)).toContain('Directories');
    expect([...stage.querySelectorAll('dt')].filter((dt) => text(dt) === 'Missing')).not.toHaveLength(0);
    const offer = r.root.querySelector('[data-testid="upstream-directories-offer"]')!;
    expect([...offer.querySelectorAll('dd')].map(text)).toEqual(OFFERED);
    // Nothing is filled before the click, and a cache stores nothing ahead of a request.
    expect(lines(r, DIRECTORIES)).toEqual([...ALPINE_DIRECTORIES]);
    expect(r.root.querySelector('[data-testid="upstream-directories-mirror"]')).toBeNull();
    await expectAccessible(r.root);
    r.fake.upstreamTestResult = apkUpstreamTest(URL, 'named');
    button(r.root, 'Use these directories').click();
    await settle(r.fixture);
    expect(lines(r, DIRECTORIES)).toEqual(OFFERED);
    expect(r.fake.upstreamTests.at(-1)!.settings).toEqual({ directories: OFFERED });
    expect(r.root.querySelector('[data-testid="upstream-asked-setting"]')).toBeNull();
  });

  it('R-APK-017 a mirror that keeps no directory whole is told what is stored from the directories found, and its own list stays as it is', async () => {
    const r = await openRemote({ mode: 'mirror' });
    await testAt(r, 'offer');
    expect(text(r.root.querySelector('[data-testid="upstream-directories-mirror"]')!)).toContain('No whole directory is copied');
    button(r.root, 'Use these directories').click();
    await settle(r.fixture);
    expect(lines(r, DIRECTORIES)).toEqual(OFFERED);
    expect(lines(r, KEPT)).toEqual([]);
    type(r.root.querySelector<HTMLTextAreaElement>(KEPT)!, 'main/x86_64');
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="upstream-directories-offer"]')).not.toBeNull();
    expect(r.root.querySelector('[data-testid="upstream-directories-mirror"]')).toBeNull();
  });

  it('R-APK-017 a test that finds no index says so and leads to the field', async () => {
    const r = await openRemote();
    await testAt(r, 'absent');
    expect(text(r.root.querySelector('[data-testid="connection-test-reason"]')!)).toContain("Name the tree's directories under Advanced settings");
    expect(r.root.querySelector('[data-testid="upstream-use-offer"]')).toBeNull();
    button(r.root, 'Name the directories yourself').click();
    await settle(r.fixture);
    expect(document.activeElement?.id).toBe('f-apk-directories');
  });

  it('R-APK-017 R-UI-021 without repositories:write-config the field is read-only with the reason, and a test shows what it found without a button', async () => {
    const restricted = ['repositories:read-config'];
    const r = await openRemote({ capabilities: restricted });
    expect(r.root.querySelector<HTMLTextAreaElement>(DIRECTORIES)!.readOnly).toBe(true);
    expect(text(r.root)).toContain('Only an administrator of the installation can change this list.');
    await testAt(r, 'offer');
    expect(r.root.querySelector('[data-testid="upstream-directories-offer"]')).not.toBeNull();
    expect(r.root.querySelector('[data-testid="upstream-use-offer"], [data-testid="upstream-open-setting"]')).toBeNull();
    await testAt(r, 'absent');
    expect(r.root.querySelector('[data-testid="upstream-asked-setting"]')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-APK-017 R-UI-021 the settings page shows the stored directories, read-only without repositories:write-config', async () => {
    const open = (capabilities?: readonly string[]) =>
      renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'alpine-remote' },
        ...(capabilities ? { capabilities } : {}),
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, APK_FORMAT];
          fake.repositories.push({
            ...fake.repositories[0]!,
            key: 'alpine-remote',
            project: 'web',
            class: 'remote',
            format: 'apk',
            remote: { url: URL, mode: 'mirror' } as never,
            apk: { directories: OFFERED, mirror: { directories: ['main/x86_64'] } } as never,
          });
        },
      });
    const admin = await open();
    expect(lines(admin, DIRECTORIES)).toEqual(OFFERED);
    expect(admin.root.querySelector<HTMLTextAreaElement>(DIRECTORIES)!.readOnly).toBe(false);
    expect(admin.root.querySelector(KEPT)!.matches(':disabled')).toBe(false);
    const owner = await open(['repositories:read-config']);
    expect(lines(owner, DIRECTORIES)).toEqual(OFFERED);
    expect(owner.root.querySelector<HTMLTextAreaElement>(DIRECTORIES)!.readOnly).toBe(true);
    expect(owner.root.querySelector(KEPT)!.matches(':disabled')).toBe(true);
  });

  it('R-APK-017 the test of an unsaved remote sends the directories the form names, and none that are in effect without being named', () => {
    const sent = (url: string, directories: readonly string[]) =>
      upstreamTestBody({ ...EMPTY_UPSTREAM, url }, APK_FORMAT, [], null, { directories: [...directories] }).settings;
    expect(sent(URL, OFFERED)).toEqual({ directories: OFFERED });
    expect(sent(URL, ALPINE_DIRECTORIES)).toBeUndefined();
    expect(sent('https://downloads.openwrt.org/', OPENWRT_DIRECTORIES)).toBeUndefined();
    expect(sent('https://downloads.openwrt.org/', ALPINE_DIRECTORIES)).toEqual({ directories: [...ALPINE_DIRECTORIES] });
  });
});
