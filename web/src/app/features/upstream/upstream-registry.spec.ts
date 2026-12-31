import { UpstreamApi } from '../../api/upstream-api';
import { VisibilityApi } from '../../api/visibility-api';
import { SystemApi } from '../../api/system-api';
import { FakeSystemApi, sampleScanners, withUpdater } from '../../api/testing/fakes';
import { MalwareApi } from '../../api/malware-api';
import { FakeMalwareApi, malwareSettings } from '../../api/testing/fakes-malware';
import { CLAMAV_ENDPOINT, FakeUpstreamApi, configuredAccount, noAccount } from '../../api/testing/fakes-upstream';
import { REACHED, upstreamTestFailed } from '../../api/testing/fakes-upstream-test';
import { FakeVisibilityApi } from '../../api/testing/fakes-projects';
import { button, buttonByText, expectAccessible, renderScreen, settle, text, type, unavailableReason } from '../../testing/screen';
import { UpstreamRegistry } from './upstream-registry';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { ApiError } from '../../api/problem';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

async function render(
  key: string,
  options: { capabilities?: readonly string[]; setup?: (api: FakeUpstreamApi) => void; publicAvailable?: boolean } = {},
) {
  const r = await renderScreen(UpstreamRegistry, {
    inputs: { key },
    ...(options.capabilities ? { capabilities: options.capabilities } : {}),
    setup: (get) => {
      options.setup?.(get(UpstreamApi) as FakeUpstreamApi);
      if (options.publicAvailable === false) {
        const v = get(VisibilityApi) as FakeVisibilityApi;
        v.stored = { ...v.stored, settings: { ...v.stored.settings, publicAvailable: false } };
      }
    },
  });
  return { ...r, api: r.get(UpstreamApi) as FakeUpstreamApi };
}

const urlField = (root: HTMLElement): HTMLInputElement =>
  [...root.querySelectorAll<HTMLInputElement>('input')].find((i) => i.name === 'wkUrl')!;

describe("A well-known repository's page (R-UI-188)", () => {
  it('R-UI-188 names the registry in its header with its kind and its name, with Open repository, and the three open sections', async () => {
    const { root } = await render('docker-hub');
    expect(text(root.querySelector('h1')!)).toBe('Docker Hub');
    expect(text(root.querySelector('.subject')!)).toContain('upstream/docker-hub');
    expect(text(root.querySelector('.subject')!)).toContain('Upstream registry');
    expect(buttonByText(root, 'Open repository').getAttribute('href')).toBe('/projects/upstream/repositories/docker-hub');
    expect([...root.querySelectorAll('h2')].map((h) => text(h).replace('chevron_right', ''))).toEqual(['State and visibility', 'Address', 'Account', 'Details']);
    expect(text(root)).toContain("This is Quader's address.");
    expect(root.querySelector('[role="switch"]')!.getAttribute('aria-label')).toBe('Switch on Docker Hub');
    await expectAccessible(root);
  });

  it('R-UI-188 R-UI-187 a switched-off registry carries no pill beside its switch, only the hints of the status column that off brings', async () => {
    const { root } = await render('npmjs', {
      setup: (a) =>
        a.set('npmjs', { state: 'switched-off', listedBy: 1, listedByProjects: 1, listedByNames: ['web/npm-all'], storedFiles: 2, storedBytes: 4096 }),
    });
    const state = root.querySelector<HTMLElement>('.state-value')!;
    expect(state.querySelector('.badge')).toBeNull();
    expect(text(root)).not.toContain('Switched off');
    expect([...state.querySelectorAll('[role="img"]')].map((i) => i.getAttribute('data-testid'))).toEqual(['status-off-listed', 'status-off-stored']);
    await expectAccessible(root);
  });

  it("R-UI-188 R-REPO-062 a registry whose provider attaches terms has their mark on its switch's line; another has none", async () => {
    const terms = { url: 'https://www.anaconda.com/legal/terms/terms-of-service', note: 'anaconda', version: '2025-07-15' } as const;
    const { root } = await render('quay', { setup: (a) => (a.items = a.items.map((i) => (i.key === 'quay' ? { ...i, terms } : i))) });
    const mark = root.querySelector<HTMLAnchorElement>('.state-value > quader-provider-terms [data-testid="provider-terms"]')!;
    expect(mark.getAttribute('href')).toBe(terms.url);
    expect(mark.getAttribute('aria-label')).toBe("Anaconda's terms of service");
    expect(root.querySelectorAll('[data-testid="provider-terms"]')).toHaveLength(1);
    await expectAccessible(root);
  });

  it('R-UI-188 the cache of a registry that is off is deleted after a question, and the page follows the job and reads the registry again', async () => {
    const { fixture, root, get } = await render('nuget-org', {
      setup: (a) => a.set('nuget-org', { state: 'switched-off', storedFiles: 12, storedBytes: 1_610_612_736 }),
    });
    const line = root.querySelector<HTMLElement>('#cache')!;
    expect(text(line)).toContain('Holds 12 files of 1.5 GiB that take storage while the registry is off.');
    buttonByText(line, 'Delete cache').click();
    await settle(fixture);
    const asked = overlay().querySelector<HTMLElement>('quader-confirm-dialog')!;
    expect(text(asked)).toContain('Delete the cache of nuget.org?');
    expect(text(asked)).toContain('Its 12 files of 1.5 GiB are deleted for good.');
    buttonByText(asked, 'Delete cache').click();
    await settle(fixture);
    const repositories = get(RepositoriesApi) as FakeRepositoriesApi;
    expect(repositories.cacheDeletes).toEqual(['upstream/nuget-org']);
    expect(root.querySelector('#cache quader-job-progress')).not.toBeNull();
    await expectAccessible(root);
  });

  it('R-UI-188 a reader, a registry that is on and one whose cache is empty show no line Cache', async () => {
    const off = (a: FakeUpstreamApi) => a.set('nuget-org', { state: 'switched-off', storedFiles: 12, storedBytes: 4096 });
    expect((await render('nuget-org', { capabilities: ['settings:read'], setup: off })).root.querySelector('#cache')).toBeNull();
    expect((await render('nuget-org', { setup: (a) => a.set('nuget-org', { state: 'active', storedFiles: 12, storedBytes: 4096 }) })).root.querySelector('#cache')).toBeNull();
    expect((await render('nuget-org', { setup: (a) => a.set('nuget-org', { state: 'switched-off', storedFiles: 0, storedBytes: 0 }) })).root.querySelector('#cache')).toBeNull();
  });

  it('R-UI-188 a deletion that already runs is followed, and another refusal stands at the line', async () => {
    const off = (a: FakeUpstreamApi) => a.set('nuget-org', { state: 'switched-off', storedFiles: 2, storedBytes: 4096 });
    const { fixture, root, get } = await render('nuget-org', { setup: off });
    const repositories = get(RepositoriesApi) as FakeRepositoriesApi;
    repositories.deleteCacheError = new ApiError(409, { code: 'repository_enabled', detail: 'The remote repository upstream/nuget-org serves.' }, 'req-1');
    buttonByText(root.querySelector<HTMLElement>('#cache')!, 'Delete cache').click();
    await settle(fixture);
    buttonByText(overlay().querySelector<HTMLElement>('quader-confirm-dialog')!, 'Delete cache').click();
    await settle(fixture);
    expect(root.querySelector('#cache > quader-error-notice')).not.toBeNull();
    repositories.deleteCacheError = new ApiError(
      409,
      { code: 'cache_delete_running', detail: 'A deletion is queued or running.', job: { id: 'job-1', kind: 'remote-cache-delete', state: 'running' } },
      'req-2',
    );
    buttonByText(root.querySelector<HTMLElement>('#cache')!, 'Delete cache').click();
    await settle(fixture);
    buttonByText(overlay().querySelector<HTMLElement>('quader-confirm-dialog')!, 'Delete cache').click();
    await settle(fixture);
    expect(root.querySelector('#cache quader-job-progress')).not.toBeNull();
    expect(root.querySelector('#cache > quader-error-notice')).toBeNull();
  });

  it("R-UI-188 an overridden address of quay shows Differs from Quader's and a reset that sends DELETE with If-Match", async () => {
    const { fixture, root, api } = await render('quay', {
      setup: (a) =>
        a.set('quay', {
          address: {
            url: 'https://quay-mirror.example.com/',
            extraHosts: [],
            upstreamKeys: null,
            maxUpstreamRequestsPerMinute: null,
            overridden: true,
            product: { url: 'https://quay.io/', extraHosts: [], upstreamKeys: null, maxUpstreamRequestsPerMinute: null },
          },
          configVersion: 4,
        }),
    });
    expect(text(root)).toContain("Differs from Quader's");
    expect(text(root)).toContain("Quader's address is https://quay.io/.");
    button(root, "Reset to Quader's address").click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'reset-address', key: 'quay', etag: '"4"', removeAccount: false });
    expect(urlField(root).value).toBe('https://quay.io/');
    expect(text(root)).toContain("This is Quader's address.");
  });

  it('R-REPO-048 a new address of a registry asks for the names behind local packages, in the words of a registry; Save sends their confirmation', async () => {
    const confirmation = 'c'.repeat(64);
    const { fixture, root, api } = await render('quay', {
      setup: (a) => (a.shadowing = { shadowed: [], unchecked: ['billing-api', 'mail-relay'], uncheckedUnsaved: 2, confirmation }),
    });
    type(urlField(root), 'https://quay-mirror.example.com/');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    const asked = overlay().querySelector<HTMLElement>('quader-shadowing-dialog')!;
    expect(text(asked.querySelector('h2')!)).toBe('Let local packages answer first for these names?');
    expect(text(asked)).toContain('cancel, switch the registry off, save the address, then switch it on.');
    buttonByText(asked, 'Cancel').click();
    await settle(fixture);
    expect(text(root)).not.toContain("Differs from Quader's");
    expect(urlField(root).value).toBe('https://quay-mirror.example.com/');
    expect(button(root, 'Save address').disabled).toBe(false);

    button(root, 'Save address').click();
    await settle(fixture);
    buttonByText(overlay().querySelector<HTMLElement>('quader-shadowing-dialog')!, 'Save').click();
    await settle(fixture);
    expect(api.calls.filter((c) => c.op === 'address').map((c) => c.confirmShadowing)).toEqual([undefined, undefined, confirmation]);
    expect(text(root)).toContain("Differs from Quader's");
  });

  it("R-REPO-048 the reset to Quader's address asks for the names the same way, and after the question of the account it still removes the account", async () => {
    const confirmation = 'd'.repeat(64);
    const product = { url: 'https://quay.io/', extraHosts: [], upstreamKeys: null, maxUpstreamRequestsPerMinute: null };
    const { fixture, root, api } = await render('quay', {
      setup: (a) => {
        a.set('quay', {
          address: { ...product, url: 'https://quay-mirror.example.com/', overridden: true, product },
          account: { ...noAccount(), authMode: 'basic', username: 'ci-pull', password: { set: true } },
        });
        a.shadowing = { shadowed: [], unchecked: ['billing-api'], uncheckedUnsaved: 1, confirmation };
      },
    });
    button(root, "Reset to Quader's address").click();
    await settle(fixture);
    buttonByText(overlay().querySelector<HTMLElement>('quader-confirm-dialog')!, 'Reset and remove the account').click();
    await settle(fixture);
    buttonByText(overlay().querySelector<HTMLElement>('quader-shadowing-dialog')!, 'Save').click();
    await settle(fixture);
    expect(api.calls.filter((c) => c.op === 'reset-address').map((c) => [c.removeAccount, c.confirmShadowing])).toEqual([
      [false, undefined],
      [true, undefined],
      [true, confirmation],
    ]);
    expect(text(root)).toContain("This is Quader's address.");
  });

  it('R-UI-188 saving a new URL of docker-hub with an account stored asks for the account and sends it with the address in one PUT', async () => {
    const { fixture, root, api } = await render('docker-hub', {
      setup: (a) =>
        a.set('docker-hub', { account: { ...noAccount(), authMode: 'basic', username: 'ci-pull', password: { set: true } } }),
    });
    type(urlField(root), 'https://mirror.example.com/');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    const asked = overlay().querySelector('quader-account-again-dialog') as HTMLElement;
    expect(text(asked)).toContain('The account goes to auth.docker.io and registry-1.docker.io only.');
    expect(api.calls.some((c) => c.op === 'address')).toBe(false);
    type(asked.querySelector<HTMLInputElement>('input[type="password"]')!, 's3cret');
    await settle(fixture);
    buttonByText(asked, 'Save with this account').click();
    await settle(fixture);
    const sent = api.calls.filter((c) => c.op === 'address');
    expect(sent).toHaveLength(1);
    expect(sent[0]).toEqual({
      op: 'address',
      key: 'docker-hub',
      etag: '"1"',
      body: {
        url: 'https://mirror.example.com/',
        extraHosts: [{ pattern: 'auth.docker.io', sendCredentials: true }],
        maxUpstreamRequestsPerMinute: null,
        account: { authMode: 'basic', username: 'ci-pull', password: { value: 's3cret' } },
      },
    });
    expect(text(root)).toContain("Differs from Quader's");
  });

  it('R-REPO-3270 the section Address holds the pace: empty for none, saved as a number, emptied as null, and back with the reset', async () => {
    const { fixture, root, api } = await render('quay');
    const pace = (): HTMLInputElement => root.querySelector<HTMLInputElement>('input[name="wkPace"]')!;
    expect(pace().value).toBe('');
    expect(text(root)).toContain('Remotes of the same upstream host share it. Empty: no limit.');
    type(pace(), '120');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'address', key: 'quay', body: { url: 'https://quay.io/', maxUpstreamRequestsPerMinute: 120 } });
    expect(text(root)).toContain("Differs from Quader's");
    type(pace(), '');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'address', body: { maxUpstreamRequestsPerMinute: null } });
    expect(text(root)).toContain("This is Quader's address.");
    type(pace(), '5');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    button(root, "Reset to Quader's address").click();
    await settle(fixture);
    expect(pace().value).toBe('');
    await expectAccessible(root);
  });

  it("R-REPO-3270 R-NUGET-046 Chocolatey's address holds 15 requests a minute, may hold none, and the reset brings the 15 back", async () => {
    const { fixture, root, api } = await render('chocolatey');
    const pace = (): HTMLInputElement => root.querySelector<HTMLInputElement>('input[name="wkPace"]')!;
    expect(pace().value).toBe('15');
    expect(text(root)).toContain("This is Quader's address.");
    type(pace(), '');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'address', key: 'chocolatey', body: { maxUpstreamRequestsPerMinute: null } });
    expect(text(root)).toContain("Differs from Quader's");
    button(root, "Reset to Quader's address").click();
    await settle(fixture);
    expect(pace().value).toBe('15');
  });

  /** Types an address, a block of archive keys and an account into Debian's page and saves none of them. */
  async function typedAll(setup: (api: FakeUpstreamApi) => void = () => undefined) {
    const r = await render('debian', { setup });
    const { fixture, root } = r;
    type(urlField(root), 'https://mirror.example.com/debian/');
    button(root, /Replace the keys/).click();
    await settle(fixture);
    type(root.querySelector<HTMLTextAreaElement>('#wk-keys')!, 'a key block');
    type(root.querySelector<HTMLSelectElement>('select[name="wkAuth"]')!, 'basic');
    await settle(fixture);
    type(root.querySelector<HTMLInputElement>('input[name="wkUser"]')!, 'mirror-reader');
    type(root.querySelector<HTMLInputElement>('input[name="wkPassword"]')!, 'typed');
    await settle(fixture);
    const address = () => [urlField(root).value, root.querySelector<HTMLTextAreaElement>('#wk-keys')!.value];
    const account = () => ['wkAuth', 'wkUser', 'wkPassword'].map((n) => root.querySelector<HTMLInputElement | HTMLSelectElement>(`:is(input, select)[name="${n}"]`)?.value);
    return { ...r, address, account };
  }
  const TYPED_ADDRESS = ['https://mirror.example.com/debian/', 'a key block'];
  const TYPED_ACCOUNT = ['basic', 'mirror-reader', 'typed'];

  it('R-UI-188 switching the registry off keeps what is typed in Address and Account, and Save address sends the keys', async () => {
    const { fixture, root, api, address, account } = await typedAll((a) => a.set('debian', { state: 'active' }));
    root.querySelector<HTMLElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'state', body: { state: 'off' } });
    expect({ address: address(), account: account() }).toEqual({ address: TYPED_ADDRESS, account: TYPED_ACCOUNT });
    button(root, 'Save address').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'address', etag: '"2"', body: { url: TYPED_ADDRESS[0], upstreamKeys: TYPED_ADDRESS[1] } });
  });

  it('R-UI-188 R-REPO-048 Cancel of the question about names keeps what is typed in Address and Account', async () => {
    const { fixture, root, api, address, account } = await typedAll((a) => (a.shadowing = { shadowed: ['curl'], unchecked: [], confirmation: 'c1' }));
    root.querySelector<HTMLElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(overlay().querySelector('[data-testid="shadowing-dialog"]')).not.toBeNull();
    buttonByText(overlay(), 'Cancel').click();
    await settle(fixture);
    expect(api.calls.filter((c) => c.op === 'state')).toHaveLength(1);
    expect(address()).toEqual(TYPED_ADDRESS);
    expect(account()).toEqual(TYPED_ACCOUNT);
  });

  it('R-UI-188 saving the address keeps a typed account, which is saved after it', async () => {
    const { fixture, root, api, account } = await typedAll();
    button(root, 'Save address').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'address' });
    expect(account()).toEqual(TYPED_ACCOUNT);
    button(root, 'Save account').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'account', body: { username: 'mirror-reader', password: { value: 'typed' } } });
  });

  it('R-UI-188 saving the account keeps a typed address with its keys', async () => {
    const { fixture, root, api, address } = await typedAll();
    button(root, 'Save account').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toMatchObject({ op: 'account' });
    expect(address()).toEqual(TYPED_ADDRESS);
  });

  it('R-REPO-3270 R-UI-044 a pace the server refuses is named at its field', async () => {
    const { fixture, root, api } = await render('quay');
    const pace = root.querySelector<HTMLInputElement>('input[name="wkPace"]')!;
    type(pace, 'many');
    await settle(fixture);
    api.failure = new ApiError(
      422,
      { code: 'validation_failed', detail: 'Invalid.', errors: [{ pointer: '/maxUpstreamRequestsPerMinute', code: 'invalid_value', detail: 'Give a whole number from 1 to 60000.' }] },
      'rid-422',
    );
    button(root, 'Save address').click();
    await settle(fixture);
    expect(pace.getAttribute('aria-invalid')).toBe('true');
    expect(pace.value).toBe('many');
  });

  it('R-REPO-11280 a registry that asks for a contact says so under its address, with the link for a reader of the settings alone', async () => {
    const asks = (a: FakeUpstreamApi): void => a.set('quay', { asksContact: true });
    const line = (root: HTMLElement): HTMLElement | null => root.querySelector('[data-testid="asks-contact"]');
    const admin = await render('quay', { setup: asks });
    expect(text(line(admin.root)!)).toBe('Quay asks every client for a contact address. Quader sends the one set in General settings.');
    expect(line(admin.root)!.querySelector('a')!.getAttribute('href')).toBe('/admin/settings/general');
    const reader = await render('quay', { capabilities: ['repositories:read'], setup: asks });
    expect(text(line(reader.root)!)).toContain('Quader sends the one set in General settings.');
    expect(line(reader.root)!.querySelector('a')).toBeNull();
    const other = await render('docker-hub');
    expect(line(other.root)).toBeNull();
  });

  it('R-UI-188 scanner-trivy says its use and its fixed level in words, with no switch and no level to choose', async () => {
    const { root } = await render('scanner-trivy');
    expect(text(root)).toContain('In use by the image scanning. Its visibility is always Private.');
    expect(root.querySelector('[role="switch"]')).toBeNull();
    expect(root.querySelector('select#wk-level')).toBeNull();
    expect(text(root)).toContain('The registry must serve the image aquasec/trivy-db.');
  });

  it('R-UI-188 R-REPO-075 clamav says the malware scan uses it, and has no address and no account to set', async () => {
    const { root } = await render('clamav');
    expect(text(root)).toContain('In use by the malware scan.');
    expect(root.querySelector('#wk-address, #wk-account')).toBeNull();
    expect(text(root)).not.toContain('aquasec/trivy-db');
    // A repository listed by nobody and downloaded by no client: its badge and its Details say so (Q-UI-883). Its format is system
    // only, so the badge says System repository, and what that means as its tooltip (Q-UI-1203).
    const badge = [...root.querySelectorAll<HTMLElement>('.subject .badge')].find((b) => text(b) === 'System repository')!;
    expect(badge.getAttribute('tabindex')).toBe('0');
    expect(text(root.querySelector('.subject')!)).not.toContain('Local repository');
    expect(text(root.querySelector('.subject')!)).not.toContain('Upstream registry');
    expect(text(root)).toContain('Its settings page and its dates.');
    expect(text(root)).not.toContain('Who lists the registry');
    expect([...root.querySelectorAll('dt')].map((dt) => text(dt))).not.toContain('Virtual');
    const unused = await render('clamav', { setup: (a) => a.set('clamav', { inUse: false }) });
    expect(text(unused.root)).toContain('Not in use by the malware scan.');
  });

  it('R-UI-188 R-CLAMAV-006 the section ClamAV definition updates: off shows the switch alone; on shows the level and the one line, which names the address', async () => {
    const { fixture, root, api } = await render('clamav');
    expect(text(root.querySelector('h2')!)).toBe('ClamAV definition updates');
    const toggle = root.querySelector<HTMLButtonElement>('[role="switch"]')!;
    expect(toggle.getAttribute('aria-label')).toBe('ClamAV definition updates');
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    expect(text(root)).toContain("Serves these definitions to the ClamAV installations of your company. Quader's own malware scan uses them either way.");
    expect(root.querySelector('quader-address-field')).toBeNull();
    expect(text(root)).not.toContain('PrivateMirror');

    toggle.click();
    await settle(fixture);
    expect(text(overlay())).toContain('Offer the ClamAV definitions to your ClamAV installations?');
    expect(text(overlay())).toContain(`They update from ${CLAMAV_ENDPOINT}.`);
    expect(text(overlay())).toContain('Public: anyone who reaches this address can download them, without a credential.');
    buttonByText(overlay(), 'Switch on').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'clients', key: 'clamav', body: { enabled: true, level: 'public' } });
    expect(root.querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    expect(text(root.querySelector('.level-now')!)).toContain('Public');
    expect(root.querySelector<HTMLInputElement>('[data-testid="clamav-line"] quader-address-field input')!.value).toBe(`PrivateMirror ${CLAMAV_ENDPOINT}`);
    expect(text(root)).not.toContain('This installation allows no public level');
    await expectAccessible(root);
  });

  it('R-UI-188 R-EP-005 where no host serves the definitions, one sentence stands in place of the line and the script, and the question names no address', async () => {
    const certAddress = 'https://clamav.quader.example.com/api/clamav/upstream/clamav';
    const nowhere = 'This host serves no packages. Ask an administrator which host does.';
    const off = await render('clamav', { setup: (a) => a.set('clamav', { clients: { enabled: false, address: null, certificateAddresses: [] } }) });
    off.root.querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(off.fixture);
    expect(text(overlay())).toContain(nowhere);
    expect(text(overlay())).toContain('Public: anyone who reaches that host can download them, without a credential.');
    expect(text(overlay())).not.toContain('They update from');
    buttonByText(overlay(), 'Cancel').click();
    await settle(off.fixture);

    const on = await render('clamav', {
      setup: (a) => a.set('clamav', { clients: { enabled: true, address: null, certificateAddresses: [] }, visibility: 'public', fixed: ['state', 'address', 'account'] }),
    });
    const setup = on.root.querySelector<HTMLElement>('.clamav-setup')!;
    expect(text(setup.querySelector('[data-testid="clamav-nowhere"]')!)).toBe(nowhere);
    expect(setup.querySelector('quader-client-command')).toBeNull();
    expect(text(setup)).not.toContain('freshclam');
    await expectAccessible(on.root);

    // An endpoint that admits client certificates has an address of its own: its lines stay.
    const cert = await render('clamav', {
      setup: (a) =>
        a.set('clamav', { clients: { enabled: true, address: null, certificateAddresses: [certAddress] }, visibility: 'public', fixed: ['state', 'address', 'account'] }),
    });
    expect(cert.root.querySelector('[data-testid="clamav-nowhere"]')).not.toBeNull();
    expect([...cert.root.querySelectorAll<HTMLInputElement>('.clamav-setup quader-address-field input')].map((i) => i.value)).toEqual([`PrivateMirror ${certAddress}`]);
    expect(cert.root.querySelectorAll('.clamav-setup quader-client-command')).toHaveLength(3);
    await expectAccessible(cert.root);
  });

  it('R-UI-188 every line and script of the setup is a client\'s command with one copy button, and no address stands in a field of its own', async () => {
    const certAddress = 'https://clamav.quader.example.com/api/clamav/upstream/clamav';
    const { root } = await render('clamav', {
      setup: (a) =>
        a.set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [certAddress] }, visibility: 'public', fixed: ['state', 'address', 'account'] }),
    });
    const section = root.querySelector<HTMLElement>('.clients-section')!;
    // Every field and window of the section belongs to the shared command of a client (Q-UI-1240), none stands beside it.
    expect([...section.querySelectorAll('quader-address-field, quader-code-window')].filter((e) => !e.closest('quader-client-command'))).toEqual([]);
    const commands = [...section.querySelectorAll<HTMLElement>('quader-client-command')];
    // The line, the token's line, the certificate's line and drop-in, and the two scripts.
    expect(commands).toHaveLength(6);
    for (const c of commands) expect(c.querySelectorAll('quader-copy-button').length).toBe(1);
    expect(commands.slice(0, 3).map((c) => c.querySelector<HTMLInputElement>('quader-address-field input')!.value)).toEqual([
      `PrivateMirror ${CLAMAV_ENDPOINT}`,
      'PrivateMirror https://clamav:${QUADER_TOKEN}@quader.example.com/api/clamav/upstream/clamav',
      `PrivateMirror ${certAddress}`,
    ]);
    expect(commands.slice(3).map((c) => c.querySelector('quader-code-window') !== null)).toEqual([true, true, true]);
    await expectAccessible(root);
  });

  it('R-UI-188 the fold Visibility says what a ClamAV needs at each level and sets the level; below Public the line carries the token', async () => {
    const { fixture, root, api } = await render('clamav', {
      setup: (a) => a.set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] }, visibility: 'public', fixed: ['state', 'address', 'account'] }),
    });
    const fold = root.querySelector('.level-fold')!;
    expect(text(fold)).toContain('Every ClamAV that reaches this address updates, without credentials.');
    expect(text(fold)).toContain('A ClamAV authenticates with a token in its address, which freshclam writes into its log, or with a client certificate.');
    expect(text(fold)).toContain('Only tokens of members.');
    root.querySelector<HTMLInputElement>('.level-fold input[type="radio"][value="internal"]')!.click();
    await settle(fixture);
    button(root, 'Set visibility').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'visibility', key: 'clamav', body: { level: 'internal' } });
    expect(root.querySelector<HTMLInputElement>('[data-testid="clamav-line"] input')!.value).toBe('PrivateMirror https://clamav:${QUADER_TOKEN}@quader.example.com/api/clamav/upstream/clamav');
  });

  it('R-UI-188 R-CLAMAV-010 the certificate lines and the certificate variant show only while an endpoint admits client certificates', async () => {
    const certAddress = 'https://clamav.quader.example.com/api/clamav/upstream/clamav';
    const none = await render('clamav', {
      setup: (a) => a.set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] }, visibility: 'internal', fixed: ['state', 'address', 'account'] }),
    });
    const fold = none.root.querySelector('.level-fold')!;
    expect(text(fold)).toContain('or with a client certificate. Client certificates need an endpoint your operator sets up.');
    expect(text(fold)).toContain('Only tokens of members. Client certificates are not admitted.');
    expect(none.root.querySelector('[data-testid="cert-none"] a')!.getAttribute('href')).toBe('/docs/operate/endpoints#client-certificates-for-clamav-installations');
    expect(none.root.querySelector('[data-testid="cert-addresses"]')).toBeNull();
    expect(text(none.root.querySelector('.clamav-setup')!)).not.toContain('FRESHCLAM_CLIENT_CERT');
    expect(text(none.root.querySelector('[data-testid="clamav-without"]')!)).toContain('curl -fsS --config -');

    const some = await render('clamav', {
      setup: (a) =>
        a.set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [certAddress] }, visibility: 'internal', fixed: ['state', 'address', 'account'] }),
    });
    expect(some.root.querySelector('.level-fold quader-address-field')).toBeNull();
    expect(text(some.root.querySelector('.level-fold')!)).not.toContain('Client certificates need an endpoint');
    expect(some.root.querySelector<HTMLInputElement>('[data-testid="clamav-certificate-line"] input')!.value).toBe(`PrivateMirror ${certAddress}`);
    expect(some.root.querySelector('[data-testid="clamav-certificate-further"]')).toBeNull();
    const setup = text(some.root.querySelector('.clamav-setup')!);
    expect(setup).toContain('Environment=FRESHCLAM_CLIENT_CERT=/etc/clamav/tls/client.crt');
    expect(setup).toContain(`--cacert /etc/pki/quader-ca.pem`);
    await expectAccessible(some.root);

    // A second endpoint that admits certificates is named under the line, which takes the first.
    const second = 'https://clamav-dmz.quader.example.com/api/clamav/upstream/clamav';
    const two = await render('clamav', {
      setup: (a) =>
        a.set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [certAddress, second] }, visibility: 'internal', fixed: ['state', 'address', 'account'] }),
    });
    expect(two.root.querySelector<HTMLInputElement>('[data-testid="clamav-certificate-line"] input')!.value).toBe(`PrivateMirror ${certAddress}`);
    expect(text(two.root.querySelector('[data-testid="clamav-certificate-further"]')!)).toBe(`Further endpoints that admit client certificates: ${second}.`);
  });

  it('R-UI-188 R-REPO-075 where the installation allows no public level, switching on says Internal, and the section warns', async () => {
    const { fixture, root, api } = await render('clamav', {
      publicAvailable: false,
      setup: (a) => (a.publicAllowed = false),
    });
    root.querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(text(overlay())).toContain('This installation allows no public level, so the definitions are served at Internal');
    buttonByText(overlay(), 'Switch on').click();
    await settle(fixture);
    expect(api.calls.at(-1)).toEqual({ op: 'clients', key: 'clamav', body: { enabled: true, level: 'public' } });
    expect(text(root.querySelector('.level-now')!)).toContain('Internal');
    expect(text(root.querySelector('.clients-section .banner-warning')!)).toContain('every ClamAV needs a token in its address');
  });

  it('R-UI-188 switching ClamAV definition updates off asks first, and a reader sees the word and no switch', async () => {
    const on = { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] }, visibility: 'public' as const, fixed: ['state' as const, 'address' as const, 'account' as const] };
    const { fixture, root, api } = await render('clamav', { setup: (a) => a.set('clamav', on) });
    root.querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(text(overlay())).toContain("ClamAV installations that update from Quader get 404 until they are on again. Quader's own malware scan is not affected.");
    buttonByText(overlay(), 'Switch off').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'clients', key: 'clamav', body: { enabled: false } });
    expect(root.querySelector('quader-address-field')).toBeNull();
    const reader = await render('clamav', { capabilities: ['repositories:read-config'], setup: (a) => a.set('clamav', on) });
    expect(reader.root.querySelector('[role="switch"]')).toBeNull();
    expect(text(reader.root.querySelector('.clients-section .word')!)).toBe('On');
    expect(reader.root.querySelector('.level-fold button.btn-confirm')).toBeNull();
  });

  it('R-UI-188 a retired registry says so and shows only who lists it; a reader changes nothing', async () => {
    const retired = await render('galaxy', {
      setup: (a) => {
        a.set('galaxy', { state: 'retired', listedBy: 2, listedByProjects: 1 });
        a.listedByNames = { galaxy: ['web/roles', 'web/roles-all'] };
      },
    });
    expect(text(retired.root)).toContain(
      'Quader no longer offers this registry. It serves nothing, its cached content is removed, and a virtual repository that lists it skips it.',
    );
    expect(text(retired.root)).toContain('2 virtual repositories in 1 project list it.');
    expect([...retired.root.querySelectorAll('.listed-names a')].map((a) => text(a))).toEqual(['web/roles', 'web/roles-all']);
    expect(retired.root.querySelector('form')).toBeNull();

    const reader = await render('npmjs', { capabilities: ['repositories:read-config'] });
    expect(reader.root.querySelector('[role="switch"]')).toBeNull();
    expect([...reader.root.querySelectorAll('button')].some((b) => /Save|Reset|Remove/.test(text(b)))).toBe(false);
    expect(urlField(reader.root).readOnly).toBe(true);
  });

  it('R-UI-188 Details counts the listing virtual repositories in their projects, names them as links and counts the others', async () => {
    const { fixture, root } = await render('npmjs', {
      setup: (a) => {
        a.set('npmjs', { state: 'active', listedBy: 3, listedByProjects: 2 });
        a.listedByNames = { npmjs: ['payments/npm-all', 'web/npm'] };
      },
    });
    button(root, /Details/).click();
    await settle(fixture);
    const details = root.querySelector('dl.facts')!;
    expect(text(details)).toContain('3 virtual repositories in 2 projects list it.');
    const links = [...details.querySelectorAll<HTMLAnchorElement>('.listed-names a')];
    expect(links.map((a) => [text(a), a.getAttribute('href')])).toEqual([
      ['payments/npm-all', '/projects/payments/repositories/npm-all/settings'],
      ['web/npm', '/projects/web/repositories/npm/settings'],
    ]);
    expect(text(details)).toContain('And 1 more virtual repository.');
    await expectAccessible(root);
  });

  it('R-UI-188 R-STOR-049 Details shows the gross size of the cache beside Virtual, on or off, in the form and with the figure of the list', async () => {
    for (const [state, bytes, shown, exact] of [
      ['active', 9_000_000, '8.6 MiB', '9,000,000\u00a0B'],
      ['switched-off', 1_610_612_736, '1.5 GiB', '1,610,612,736\u00a0B'],
    ] as const) {
      const { fixture, root } = await render('nuget-org', { setup: (a) => a.set('nuget-org', { state, storedFiles: 12, storedBytes: bytes }) });
      button(root, /Details/).click();
      await settle(fixture);
      const terms = [...root.querySelectorAll('dl.facts dt')];
      expect(terms.map((dt) => text(dt)).slice(0, 2)).toEqual(['Virtual', 'Size']);
      const value = terms[1]!.nextElementSibling!;
      expect(text(value)).toBe(shown);
      expect(value.getAttribute('title')).toBe(exact);
    }
  });

  it('R-UI-188 the section Updater lists the updater\'s replicas, or says why there is none, and leads to the versions', async () => {
    const withRow = await renderScreen(UpstreamRegistry, {
      inputs: { key: 'clamav' },
      setup: (get) => ((get(SystemApi) as FakeSystemApi).scannersResult = withUpdater(sampleScanners())),
    });
    const section = withRow.root.querySelector('.updater-section')!;
    expect(text(section.querySelector('h2')!)).toBe('Updater');
    expect(text(section.querySelector('tbody tr')!)).toContain('quader-malware-updater-freshclam-7c9f5d6b8-m4k2t');
    expect(section.querySelector('a')!.getAttribute('href')).toBe('/projects/upstream/repositories/clamav');
    await expectAccessible(withRow.root);

    const note = async (setup: (m: FakeMalwareApi) => void) => {
      const r = await renderScreen(UpstreamRegistry, { inputs: { key: 'clamav' }, setup: (get) => setup(get(MalwareApi) as FakeMalwareApi) });
      return text(r.root.querySelector('[data-testid="updater-none"]')!);
    };
    expect(await note(() => undefined)).toBe('No updater reports: the definitions are not updated.');
    expect(await note((m) => (m.current = malwareSettings({ enabled: false })))).toBe('The malware scan is off, so the definitions are not updated.');
    expect(
      await note((m) => {
        const s = malwareSettings();
        m.current = { ...s, database: { ...s.database, source: 'repository', sourceRepository: 'ops/clamav-db' } };
      }),
    ).toBe('No updater runs: this installation takes its definitions from ops/clamav-db.');
  });
});

describe('An account the configuration declares on a well-known repository (R-UI-188 section 3, R-REPO-077)', () => {
  const section = (root: HTMLElement): HTMLElement => root.querySelector<HTMLElement>('[aria-labelledby="wk-account"]')!;

  it('R-REPO-077 R-UI-270 shows where it comes from, its Secret, mode and files, Test connection, no field or Save, and Remove account unavailable', async () => {
    const { fixture, root, api } = await render('docker-hub', {
      setup: (a) => a.set('docker-hub', { account: configuredAccount('readable'), accountRaisesLimit: false }),
    });
    const s = section(root);
    const facts = Object.fromEntries([...s.querySelectorAll('.account-facts dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));
    // One line, where the paragraph it replaces stood: the source and the Secret.
    expect(facts['Source']).toBe('lock Helm configuration Secret quader-upstream-docker-hub');
    expect(facts['Authentication']).toBe('Username and password');
    expect(facts['Files']).toContain('Readable on this server');
    // No paragraph says where it is changed: Remove account's tooltip does.
    expect(text(s)).not.toContain('Change or remove it there');
    expect(text(s)).toContain('The credential is sent to');
    expect(s.querySelectorAll('input, select')).toHaveLength(0);
    expect([...s.querySelectorAll('button')].some((b) => text(b) === 'Save account')).toBe(false);
    const remove = buttonByText(s, 'Remove account');
    expect(unavailableReason(remove)).toBe('Set in secrets.upstreamAccounts of the Helm configuration: change or remove it there.');
    remove.click();
    await settle(fixture);
    expect(api.calls.some((c) => c.op === 'remove-account')).toBe(false);
    expect(text(s)).not.toContain('allows more requests');
    buttonByText(s, 'Test connection').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'test-saved', key: 'docker-hub' });
    await expectAccessible(root);
  });

  it("R-UI-082 R-UI-288 R-REPO-064 the account's test shows its stages: the token service that accepted the account passes the stage Credential, a refused one fails it", async () => {
    const credential = [
      { name: 'credential', value: 'basic' },
      { name: 'tokenService', value: 'auth.docker.io' },
      { name: 'realm', value: 'https://auth.docker.io/token' },
      { name: 'service', value: 'registry.docker.io' },
      { name: 'tokenServiceAllowed', value: 'yes' },
      { name: 'extraHost', value: 'auth.docker.io' },
      { name: 'receivesCredential', value: 'yes' },
    ];
    const accepted = {
      ...REACHED,
      stages: REACHED.stages.map((s) => (s.name === 'credential' ? { ...s, facts: [...credential, { name: 'login', value: '200 OK' }] } : s)),
    };
    const { fixture, root, api } = await render('docker-hub', {
      setup: (a) => {
        a.set('docker-hub', { account: configuredAccount('readable'), accountRaisesLimit: false });
        a.testResult = accepted;
      },
    });
    buttonByText(section(root), 'Test connection').click();
    await settle(fixture);
    const result = root.querySelector('quader-connection-test.test-result')!;
    expect(text(result.querySelector('[data-testid="connection-test-heading"] strong')!)).toMatch(/^The connection works: 7\s+stages passed$/);
    // What the test learned stands in its stage without a click (Q-UI-1226).
    const facts = Object.fromEntries(
      [...result.querySelectorAll('[data-stage="credential"] dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]),
    );
    expect(facts['Credential sent']).toBe('User name and password');
    expect(facts['Token service']).toBe('auth.docker.io');
    expect(facts['Further host']).toBe('auth.docker.io');
    expect(facts['Receives the credential']).toBe('Yes');
    expect(facts['Answer to the login']).toBe('200 OK');

    api.testResult = upstreamTestFailed(accepted, 'credential', 'credential_refused', {
      detail: 'the token service on auth.docker.io refused the credential: 401 Unauthorized',
      facts: [...credential, { name: 'login', value: '401 Unauthorized' }],
    });
    buttonByText(section(root), 'Test connection').click();
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="connection-test-heading"] strong')!)).toBe('Failed at stage 6 of 7: Credential');
    expect(text(root.querySelector('[data-stage="credential"] [data-testid="connection-test-reason"]')!)).toBe(
      'The upstream or its token service refused the credential.',
    );
    expect(text(root.querySelector('[data-stage="format"]')!)).toContain('Format');
    expect(root.querySelector('[data-stage="format"]')!.className).toContain('state-not_reached');
    await expectAccessible(root);
  });

  it('R-REPO-077 missing files warn that every request fails until the Secret exists; a configuration without the chart names no Secret', async () => {
    const { root } = await render('docker-hub', {
      setup: (a) => a.set('docker-hub', { account: configuredAccount('missing'), accountRaisesLimit: false }),
    });
    expect(text(section(root).querySelector('.banner-warning > span:last-child')!)).toBe(
      "The Secret's files are missing on this server, so every request to Docker Hub fails until the Secret exists with its keys; a Secret reaches the pods within two minutes.",
    );
    const plain = await render('docker-hub', {
      setup: (a) =>
        a.set('docker-hub', {
          account: configuredAccount('empty', { configuration: { secretName: '', since: null, files: 'empty' } }),
          accountRaisesLimit: false,
        }),
    });
    expect(text(section(plain.root).querySelector('.account-facts dd')!)).toBe('lock Helm configuration');
    expect(text(section(plain.root).querySelector('.banner-warning > span:last-child')!)).toContain('A file of the account is empty on this server');
  });

  it('R-REPO-077 an address that would send the declared account to other hosts is refused before it is sent', async () => {
    const { fixture, root, api } = await render('docker-hub', {
      setup: (a) => a.set('docker-hub', { account: configuredAccount('readable'), accountRaisesLimit: false }),
    });
    type(urlField(root), 'https://mirror.example.com/');
    await settle(fixture);
    button(root, 'Save address').click();
    await settle(fixture);
    expect(api.calls.some((c) => c.op === 'address')).toBe(false);
    expect(document.querySelector('quader-account-again-dialog')).toBeNull();
    const held = [...root.querySelectorAll<HTMLElement>('.banner-warning > span:last-child')].map((b) => text(b));
    expect(held).toContain(
      'The account of this registry comes from the Helm configuration, so an address that sends it to other hosts is changed there too.',
    );
  });

  it('R-REPO-077 a registry whose vendor allows an account more says so while it has none; another registry does not', async () => {
    const hub = await render('docker-hub');
    expect(text(section(hub.root))).toContain('Docker Hub allows more requests with an account.');
    const quay = await render('quay');
    expect(text(section(quay.root))).not.toContain('allows more requests');
  });
});
