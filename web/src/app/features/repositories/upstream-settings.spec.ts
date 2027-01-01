import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { ApiError } from '../../api/problem';
import { FormatDescriptor, RepositoriesApi, Repository } from '../../api/repositories-api';
import {
  CONDA_FORMAT,
  DEB_FORMAT,
  FakeRepositoriesApi,
  GENERIC_FORMAT,
  HUGGINGFACE_FORMAT,
  NUGET_FORMAT,
  OCI_FORMAT,
  PACKAGE_FORMAT,
  TERRAFORM_FORMAT,
} from '../../api/testing/fakes-catalog';
import { upstreamTestFailed, upstreamTestPassed } from '../../api/testing/fakes-upstream-test';
import {
  button,
  expectAccessible,
  openSection,
  renderScreen,
  saveButton,
  settle,
  storedText,
  text,
  type,
} from '../../testing/screen';
import { formatTime } from '../../shared/time-format';
import { EMPTY_FORM, formOf, maskSecrets, settingsOf } from './repository-model';
import {
  EMPTY_UPSTREAM,
  UpstreamForm,
  initialUpstream,
  upstreamDefaultsOf,
  upstreamOf,
  upstreamTestBody,
} from './upstream-model';
import { RepositoryDetail } from './repository-detail';
import { RepositoryCreate } from './repository-create';
import { UpstreamSettings, upstreamPointerLabel, upstreamTarget } from './upstream-settings';
import { SOURCE_HOSTS, sourceHostsAdded, withSourceHosts } from './upstream/source-access';

const NPM: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  mirror: true,
  mirrorReach: 'list',
  defaultMetadataTtlSeconds: 7200,
  defaultNotFoundTtlSeconds: 1800,
};
/** A format whose remote cannot mirror, with its well-known upstream. */
const NUGET: FormatDescriptor = {
  ...NUGET_FORMAT,
  mirror: false,
  mirrorReach: null,
  defaultMetadataTtlSeconds: 300,
  defaultNotFoundTtlSeconds: 1800,
};
/** A format with no well-known upstream. */
const PRIVATE_ONLY: FormatDescriptor = { ...NUGET, name: 'nuget', upstreamPresets: [] };

/** A format whose preset carries a pace (R-REPO-3270). */
const PACED: FormatDescriptor = {
  ...NPM,
  upstreamPresets: NPM.upstreamPresets.map((p) => ({ ...p, maxUpstreamRequestsPerMinute: 30 })),
};

/** The stage of the connection test with its name. */
const stage = (root: Element, name: string): Element => root.querySelector(`[data-testid="connection-test"] [data-stage="${name}"]`)!;

/** The terms of a description list with their descriptions. */
const facts = (root: Element): Record<string, string> =>
  Object.fromEntries([...root.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));

const SECRET = 'correct-horse-battery-staple';
const defaults = upstreamDefaultsOf(NPM);
const up = (over: Partial<UpstreamForm>): UpstreamForm => ({ ...initialUpstream(NPM), ...over });

describe('The upstream settings of a remote repository (F-54, R-UI-021, R-UI-082, R-REPO-024, R-REPO-033)', () => {
  describe('the pure rules', () => {
    it('R-UI-021 a new remote starts with the format preset and writes nothing of the upstream', () => {
      expect(initialUpstream(NPM).url).toBe('https://registry.npmjs.org/');
      expect(initialUpstream(PRIVATE_ONLY)).toEqual(EMPTY_UPSTREAM);
      expect(upstreamOf(initialUpstream(NPM), defaults, 'sparse')).toEqual({});
      expect(settingsOf({ ...EMPTY_FORM, upstream: initialUpstream(NPM) }, { name: 'npm', schema: null, remote: 'sparse', mirror: false, upstream: defaults })['remote']).toBeUndefined();
    });

    it('R-UI-021 the URL is written when it names another upstream; an address that normalizes to the preset is not', () => {
      expect(upstreamOf(up({ url: 'https://npm.internal.example/' }), defaults, 'sparse')).toEqual({
        url: 'https://npm.internal.example/',
      });
      expect(upstreamOf(up({ url: 'HTTPS://Registry.NPMJS.org:443/' }), defaults, 'sparse')).toEqual({});
      // A format without a preset needs the URL whatever it is.
      expect(upstreamOf({ ...EMPTY_UPSTREAM, url: 'https://x.example/v3/index.json' }, upstreamDefaultsOf(PRIVATE_ONLY), 'sparse')).toEqual({
        url: 'https://x.example/v3/index.json',
      });
      // The edit form always names the stored URL, so the patch does not depend on how a removed URL reads.
      expect(upstreamOf(up({}), defaults, 'structural')).toEqual({
        url: 'https://registry.npmjs.org/',
        extraHosts: [],
        cache: {},
        availability: {},
        downloadOnProbe: true,
        limits: { maxArtifactBytes: null, maxUpstreamRequestsPerMinute: null },
        outboundProxy: { mode: 'default', name: null },
        clientCertificate: null,
        headers: [],
      });
    });

    it('R-REPO-033 a typed password is sent as a value, a stored one is never part of a request, and removing it is null', () => {
      const basic = up({ authMode: 'basic', username: ' ci ', password: SECRET });
      expect(upstreamOf(basic, defaults, 'sparse')).toEqual({
        authMode: 'basic',
        username: 'ci',
        password: { value: SECRET },
      });
      const keep = up({ authMode: 'basic', username: 'ci', passwordStored: 'sealed' });
      expect(upstreamOf(keep, defaults, 'structural')).not.toHaveProperty('password');
      expect(upstreamOf({ ...keep, clearPassword: true }, defaults, 'structural')).toHaveProperty('password', null);
      // Bearer ignores the username; none writes no credential at all.
      expect(upstreamOf(up({ authMode: 'bearer', username: 'x', password: SECRET }), defaults, 'sparse')).toEqual({
        authMode: 'bearer',
        password: { value: SECRET },
      });
      expect(upstreamOf(up({ authMode: 'none', username: 'x', password: SECRET }), defaults, 'sparse')).toEqual({});
    });

    it('R-UI-021 the cache periods are written only where they differ from the format default; an offline switch writes availability', () => {
      expect(upstreamOf(up({ metadataTtl: 7200, notFoundTtl: 1800 }), defaults, 'sparse')).toEqual({});
      expect(upstreamOf(up({ metadataTtl: 60, notFoundTtl: null }), defaults, 'sparse')).toEqual({
        cache: { metadataTtlSeconds: 60 },
      });
      // A value that is no number stays text, so the server rejects it at the field.
      expect(upstreamOf(up({ notFoundTtl: 'soon' }), defaults, 'sparse')).toEqual({ cache: { notFoundTtlSeconds: 'soon' } });
      expect(upstreamOf(up({ offline: true }), defaults, 'sparse')).toEqual({ availability: { mode: 'offline' } });
    });

    it('R-REPO-033 a stored document reads back as a password that is set, never as a value', () => {
      const repo = {
        key: 'npm-remote',
        class: 'remote',
        format: 'npm',
        remote: {
          url: 'https://npm.internal.example/',
          authMode: 'basic',
          username: 'ci',
          password: { set: true },
          cache: { metadataTtlSeconds: 60, notFoundTtlSeconds: 1800 },
          availability: { mode: 'offline' },
        },
      } as unknown as Repository;
      expect(formOf(repo).upstream).toEqual({
        url: 'https://npm.internal.example/',
        extraHosts: [],
        authMode: 'basic',
        username: 'ci',
        password: '',
        passwordStored: 'sealed',
        storedUrl: 'https://npm.internal.example/',
        clearPassword: false,
        metadataTtl: 60,
        notFoundTtl: 1800,
        unusedRetentionDays: null,
        offline: true,
        downloadOnProbe: true,
        maxArtifactBytes: null,
        requestsPerMinute: null,
        privateAddresses: null,
        proxyMode: 'default',
        proxyName: '',
        clientCertificate: '',
        headers: [],
        sources: null,
      });
      const reference = { ...repo, remote: { ...repo.remote, password: { secretRef: { file: 'registry.npmjs.org/npm-token' } } } } as unknown as Repository;
      expect(formOf(reference).upstream.passwordStored).toBe('reference');
    });

    it('R-HF-014 the largest file holds the format default; it is written only where it differs, and always on the edit form', () => {
      const hf = upstreamDefaultsOf(HUGGINGFACE_FORMAT);
      expect(hf.maxArtifactBytes).toBe(161_061_273_600);
      const hub = (over: Partial<UpstreamForm>): UpstreamForm => ({ ...initialUpstream(HUGGINGFACE_FORMAT), ...over });
      expect(upstreamOf(hub({}), hf, 'sparse')).toEqual({});
      expect(upstreamOf(hub({ maxArtifactBytes: 161_061_273_600 }), hf, 'sparse')).toEqual({});
      expect(upstreamOf(hub({ maxArtifactBytes: 2_000_000_000 }), hf, 'sparse')).toEqual({ limits: { maxArtifactBytes: 2_000_000_000 } });
      // The edit form names the member, one the document does not hold as the format default, so the merge patch carries only a change.
      expect(upstreamOf(hub({ maxArtifactBytes: null }), hf, 'structural')['limits']).toEqual({ maxArtifactBytes: 161_061_273_600, maxUpstreamRequestsPerMinute: null });
      // An emptied field is the installation's limit, null, on a create and on the edit form (Q-UI-1950).
      expect(upstreamOf(hub({ maxArtifactBytes: '' }), hf, 'sparse')).toEqual({ limits: { maxArtifactBytes: null } });
      expect(upstreamOf(hub({ maxArtifactBytes: '' }), hf, 'structural')['limits']).toEqual({ maxArtifactBytes: null, maxUpstreamRequestsPerMinute: null });
      expect(upstreamOf(up({ maxArtifactBytes: '' }), defaults, 'sparse')).toEqual({});
      // The test of the connection sends no limit: it fetches nothing.
      expect(upstreamTestBody(hub({ maxArtifactBytes: 2_000_000_000 }), HUGGINGFACE_FORMAT)['remote']).not.toHaveProperty('limits');
      const stored = { key: 'hf', class: 'remote', format: 'huggingface', remote: { url: 'https://huggingface.co/', limits: { maxArtifactBytes: 7 } } };
      expect(formOf(stored as unknown as Repository).upstream.maxArtifactBytes).toBe(7);
    });

    it("R-REPO-040 a stored null is the installation's limit: the form holds it apart from the format default and writes it back", () => {
      const hf = upstreamDefaultsOf(HUGGINGFACE_FORMAT);
      const remote = (limits: object | undefined): Repository =>
        ({ key: 'hf', class: 'remote', format: 'huggingface', remote: { url: 'https://huggingface.co/', limits } }) as unknown as Repository;
      const form = formOf(remote({ maxArtifactBytes: null, maxUpstreamRequestsPerMinute: null })).upstream;
      expect(form.maxArtifactBytes).toBe('');
      // Another member saved: the limit stays null and does not become the format default.
      expect(upstreamOf({ ...form, metadataTtl: 600 }, hf, 'structural')['limits']).toEqual({ maxArtifactBytes: null, maxUpstreamRequestsPerMinute: null });
      expect(formOf(remote({})).upstream.maxArtifactBytes).toBeNull();
      expect(formOf(remote(undefined)).upstream.maxArtifactBytes).toBeNull();
    });

    it('R-REPO-3270 the pace is written where it differs from the preset of the URL\'s host; an emptied field is no limit, always named on the edit form', () => {
      expect(upstreamOf(up({}), defaults, 'sparse')).toEqual({});
      expect(upstreamOf(up({ requestsPerMinute: 60 }), defaults, 'sparse')).toEqual({ limits: { maxUpstreamRequestsPerMinute: 60 } });
      expect(upstreamOf(up({ requestsPerMinute: 'many' }), defaults, 'sparse')).toEqual({ limits: { maxUpstreamRequestsPerMinute: 'many' } });
      const paced = upstreamDefaultsOf(PACED);
      expect(upstreamOf(up({}), paced, 'sparse')).toEqual({});
      expect(upstreamOf(up({ requestsPerMinute: 30 }), paced, 'sparse')).toEqual({});
      expect(upstreamOf(up({ requestsPerMinute: '' }), paced, 'sparse')).toEqual({ limits: { maxUpstreamRequestsPerMinute: null } });
      // Another host has no preset, so no pace follows it there.
      expect(upstreamOf(up({ url: 'https://npm.internal.example/' }), paced, 'sparse')).toEqual({ url: 'https://npm.internal.example/' });
      expect(upstreamOf(up({ requestsPerMinute: '' }), paced, 'structural')['limits']).toHaveProperty('maxUpstreamRequestsPerMinute', null);
      // A stored null is no limit, not the preset's value.
      const stored = (limits: unknown): Repository =>
        ({ key: 'n', class: 'remote', format: 'npm', remote: { url: 'https://registry.npmjs.org/', limits } }) as unknown as Repository;
      expect(formOf(stored({ maxUpstreamRequestsPerMinute: null })).upstream.requestsPerMinute).toBe('');
      expect(formOf(stored({ maxUpstreamRequestsPerMinute: 45 })).upstream.requestsPerMinute).toBe(45);
    });

    it('R-REPO-024 the test body carries the format and the URL the repository would use', () => {
      expect(upstreamTestBody(EMPTY_UPSTREAM, NPM)).toEqual({
        format: 'npm',
        remote: { url: 'https://registry.npmjs.org/', extraHosts: [] },
      });
      expect(upstreamTestBody(up({ url: 'https://npm.internal.example/', authMode: 'bearer', password: SECRET }), NPM)).toEqual({
        format: 'npm',
        remote: { url: 'https://npm.internal.example/', extraHosts: [], authMode: 'bearer', password: { value: SECRET } },
      });
      // A stored password cannot be part of an unsaved test.
      expect(upstreamTestBody(up({ authMode: 'bearer', passwordStored: 'sealed', clearPassword: true }), NPM).remote).not.toHaveProperty('password');
    });

    it('R-APK-017 the test of an unsaved apk remote sends the upstream keys the form holds as settings, and nothing for an empty member', () => {
      const apk: FormatDescriptor = {
        ...NPM,
        name: 'apk',
        upstreamPresets: [],
        settingsSchema: { type: 'object', properties: { upstreamKeys: { type: 'string' }, mirror: { type: 'object', properties: { directories: { type: 'array', default: [] } } } } },
      };
      const keys = '-----BEGIN PUBLIC KEY-----\nMFkw\n-----END PUBLIC KEY-----\n';
      const form = { ...EMPTY_UPSTREAM, url: 'https://mirror.example.org/alpine/' };
      expect(upstreamTestBody(form, apk, [], null, { upstreamKeys: keys, mirror: { directories: [] } })).toEqual({
        format: 'apk',
        remote: { url: 'https://mirror.example.org/alpine/', extraHosts: [] },
        settings: { upstreamKeys: keys },
      });
      expect(upstreamTestBody(form, apk, [], null, {})).not.toHaveProperty('settings');
    });

    it('R-UI-043 a request shown on screen never shows a password value', () => {
      const shown = maskSecrets({ remote: { authMode: 'basic', password: { value: SECRET } }, list: [{ password: { value: SECRET } }] });
      expect(JSON.stringify(shown)).not.toContain(SECRET);
      expect(shown.remote.password).toEqual({ value: '<the password>' });
      expect(maskSecrets({ remote: { password: null } })).toEqual({ remote: { password: null } });
    });

    it('R-UI-044 server pointers of the upstream settings map to their control and label; the mirror pointers are not theirs', () => {
      expect(upstreamTarget('/remote/url')).toBe('f-remote-url');
      expect(upstreamTarget('/remote/password/value')).toBe('f-remote-password');
      expect(upstreamTarget('/remote/cache/metadataTtlSeconds')).toBe('f-remote-cache-metadataTtlSeconds');
      expect(upstreamTarget('/remote/availability/mode')).toBe('f-remote-availability-mode');
      expect(upstreamTarget('/remote/extraHosts')).toBe('f-remote-extraHosts');
      expect(upstreamTarget('/remote/extraHosts/0/pattern')).toBe('f-remote-extraHosts-0-row');
      expect(upstreamTarget('/remote/limits/maxUpstreamRequestsPerMinute')).toBe('f-remote-limits-maxUpstreamRequestsPerMinute');
      expect(upstreamPointerLabel('/remote/limits/maxUpstreamRequestsPerMinute')).toBe('Requests to the upstream per minute, at most');
      expect(upstreamTarget('/remote/limits/maxConcurrentFetches')).toBe('f-remote-upstream');
      expect(upstreamTarget('/remote/mode')).toBeNull();
      expect(upstreamTarget('/remote/mirror/concurrency')).toBeNull();
      expect(upstreamTarget('/key')).toBeNull();
      expect(upstreamPointerLabel('/remote/url')).toBe('Upstream URL');
      expect(upstreamPointerLabel('/remote/mode')).toBeNull();
    });
  });

  describe('in the creation form', () => {
    type Form = Awaited<ReturnType<typeof renderScreen<RepositoryCreate>>>;
    const control = (root: ParentNode, id: string) => root.querySelector<HTMLInputElement>(`#${id}`)!;

    /** The creation form of `format` with the class Remote and the key `upstream-cache` (R-UI-080). */
    async function remoteStep(formats: readonly FormatDescriptor[], format: string): Promise<Form> {
      const r = await renderScreen(RepositoryCreate, {
        inputs: { project: 'web', format },
        setup: (get) => {
          (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = formats;
        },
      });
      vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      r.root.querySelector<HTMLInputElement>('input[name="class"][value="remote"]')!.click();
      await settle(r.fixture);
      type(control(r.root, 'f-key'), 'upstream-cache');
      await settle(r.fixture);
      return r;
    }

    it('R-UI-021 F-54 the form of a remote shows the upstream settings with the preset URL and the defaults of the format; nothing is written while they stay', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      expect(r.root.querySelector('quader-upstream-settings')).not.toBeNull();
      expect(control(r.root, 'f-remote-url').value).toBe('https://registry.npmjs.org/');
      expect(text(r.root.querySelector('#d-remote-url')!)).toContain('well-known registry');
      expect(control(r.root, 'f-remote-authMode').value).toBe('none');
      expect(r.root.querySelector('#f-remote-password')).toBeNull();
      expect(control(r.root, 'f-remote-cache-metadataTtlSeconds').value).toBe('7200');
      expect(control(r.root, 'f-remote-cache-notFoundTtlSeconds').value).toBe('1800');
      expect(r.root.querySelector('quader-upstream-settings')!.textContent).not.toContain('Default:');
      // Offline is not offered at creation (R-UI-083).
      expect(r.root.querySelector('#f-remote-availability-mode')).toBeNull();

      button(r.root, 'Create repository').click();
      await settle(r.fixture);
      expect((fake.repositories.find((x) => x.key === 'upstream-cache') as Repository).remote).toBeUndefined();
    });

    it('R-UI-021 F-54 a non-default upstream with credentials and periods is written as only what differs; the password is sealed and never shown', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      type(control(r.root, 'f-remote-url'), 'https://npm.internal.example/registry/');
      type(control(r.root, 'f-remote-authMode'), 'basic');
      await settle(r.fixture);
      type(control(r.root, 'f-remote-username'), 'ci-bot');
      type(control(r.root, 'f-remote-password'), SECRET);
      type(control(r.root, 'f-remote-cache-metadataTtlSeconds'), '60');
      type(control(r.root, 'f-remote-cache-notFoundTtlSeconds'), '1800');
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-password').type).toBe('password');

      // The request shown on screen names the member, never the secret.
      expect(r.root.textContent).not.toContain(SECRET);
      expect(r.root.textContent).toContain('<the password>');
      expect(storedText()).not.toContain(SECRET);

      button(r.root, 'Create repository').click();
      await settle(r.fixture);
      const created = fake.repositories.find((x) => x.key === 'upstream-cache') as Repository;
      expect(created.remote).toEqual({
        url: 'https://npm.internal.example/registry/',
        authMode: 'basic',
        username: 'ci-bot',
        password: { set: true },
        cache: { metadataTtlSeconds: 60 },
      });
    });

    it('R-UI-021 the password field is write-only: it sits only under an authentication that has one', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      type(control(r.root, 'f-remote-authMode'), 'bearer');
      await settle(r.fixture);
      expect(r.root.querySelector('#f-remote-username')).toBeNull();
      expect(control(r.root, 'f-remote-password')).not.toBeNull();
      expect(r.root.querySelector('#f-remote-clearPassword')).toBeNull();
      type(control(r.root, 'f-remote-authMode'), 'none');
      await settle(r.fixture);
      expect(r.root.querySelector('#f-remote-password')).toBeNull();
    });

    it('R-UI-021 R-UI-288 Test connection posts the unsaved section and shows its stages inline, in words', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      type(control(r.root, 'f-remote-url'), 'https://npm.internal.example/');
      type(control(r.root, 'f-remote-authMode'), 'bearer');
      await settle(r.fixture);
      type(control(r.root, 'f-remote-password'), SECRET);
      await settle(r.fixture);
      button(r.root, 'Test connection').click();
      await settle(r.fixture);

      expect(fake.upstreamTests).toEqual([
        {
          format: 'npm',
          remote: { url: 'https://npm.internal.example/', extraHosts: [], authMode: 'bearer', password: { value: SECRET } },
        },
      ]);
      const result = r.root.querySelector('[data-testid="connection-test"]')!;
      expect(text(result.querySelector('[data-testid="connection-test-heading"] strong')!)).toMatch(/^The connection works: 7\s+stages passed$/);
      expect([...result.querySelectorAll('.stage .title')].map((t) => text(t))).toEqual([
        'Address',
        'DNS',
        'TCP',
        'TLS',
        'HTTP',
        'Credential',
        'Format',
      ]);
      expect(facts(stage(r.root, 'http'))['Request']).toBe('GET https://registry.npmjs.org/-/ping');
      expect(facts(stage(r.root, 'http'))['Status']).toBe('200 OK');
      expect(facts(stage(r.root, 'credential'))['Credential sent']).toBe('User name and password');
      expect(facts(stage(r.root, 'format'))['Path the format asks']).toBe('-/ping');
      expect(facts(stage(r.root, 'tls'))['Names of the certificate']).toBe('registry.npmjs.org');
      expect(r.root.textContent).not.toContain(SECRET);
      expect(storedText()).not.toContain(SECRET);
      await expectAccessible(r.root);
    });

    it('R-UI-021 R-UI-288 R-REPO-024 an upstream that cannot be reached fails its stage with the reason in words and the server text folded; refused credentials fail the stage Credential', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const passed = upstreamTestPassed('https://registry.npmjs.org/-/ping');
      fake.upstreamTestResult = upstreamTestFailed(passed, 'dns', 'name_not_found', {
        detail: 'npm.internal.example does not resolve',
        facts: [{ name: 'name', value: 'npm.internal.example' }],
      });
      button(r.root, 'Test connection').click();
      await settle(r.fixture);
      let result = r.root.querySelector('[data-testid="connection-test"]')!;
      expect(text(result.querySelector('[data-testid="connection-test-heading"] strong')!)).toBe('Failed at stage 2 of 7: DNS');
      expect(text(stage(r.root, 'dns').querySelector('[data-testid="connection-test-reason"]')!)).toBe('The name does not exist in DNS.');
      expect(stage(r.root, 'http').className).toContain('state-not_reached');
      expect(text(stage(r.root, 'dns').querySelector('quader-technical-details')!)).toContain('Technical details');

      fake.upstreamTestResult = upstreamTestFailed(passed, 'credential', 'credential_refused', {
        facts: [{ name: 'credential', value: 'basic' }],
        exchange: { method: 'GET', url: 'https://registry.npmjs.org/-/ping', status: 401, header: [], body: '', bodyCut: false, bodyBinary: false },
      });
      button(r.root, 'Test connection').click();
      await settle(r.fixture);
      result = r.root.querySelector('[data-testid="connection-test"]')!;
      expect(text(result.querySelector('[data-testid="connection-test-heading"] strong')!)).toBe('Failed at stage 6 of 7: Credential');
      expect(text(stage(r.root, 'credential'))).toContain('The upstream or its token service refused the credential.');
      await expectAccessible(r.root);
    });

    it('R-UI-021 a result goes when the settings change, and a failed test is an error notice', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      button(r.root, 'Test connection').click();
      await settle(r.fixture);
      expect(r.root.querySelector('[data-testid="connection-test"]')).not.toBeNull();
      type(control(r.root, 'f-remote-url'), 'https://other.example/');
      await settle(r.fixture);
      expect(r.root.querySelector('[data-testid="connection-test"]')).toBeNull();

      fake.upstreamTestError = new ApiError(403, { code: 'forbidden' }, null);
      button(r.root, 'Test connection').click();
      await settle(r.fixture);
      expect(r.root.querySelector('[data-testid="connection-test"]')).toBeNull();
      expect(r.root.querySelector('quader-error-notice [role="alert"]')?.textContent).toContain('permission');
    });

    it('R-UI-021 a format without a well-known upstream starts with an empty URL and says it is required', async () => {
      const r = await remoteStep([GENERIC_FORMAT, PRIVATE_ONLY], 'nuget');
      expect(control(r.root, 'f-remote-url').value).toBe('');
      expect(text(r.root.querySelector('#d-remote-url')!)).toContain('no well-known upstream');
      type(control(r.root, 'f-remote-url'), 'https://feed.example.org/v3/index.json');
      await settle(r.fixture);
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      button(r.root, 'Create repository').click();
      await settle(r.fixture);
      expect((fake.repositories.find((x) => x.key === 'upstream-cache') as Repository).remote).toEqual({
        url: 'https://feed.example.org/v3/index.json',
      });
    });

    it('R-UI-021 a remote of a format that cannot mirror has the upstream settings and no Mirror section', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NUGET], 'nuget');
      expect(r.root.querySelector('quader-upstream-settings')).not.toBeNull();
      expect(r.root.querySelector('quader-mirror-settings')).toBeNull();
    });

    it('R-UI-021 the mirror bound notice follows the URL entered: the well-known upstream is refused, another one is saved with a warning', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const radio = r.root.querySelector<HTMLInputElement>('input[name="remote-mode"][value="mirror"]')!;
      radio.checked = true;
      radio.dispatchEvent(new Event('change', { bubbles: true }));
      await settle(r.fixture);
      expect(text(r.root.querySelector('#mirror-unbounded')!)).toContain('needs a bound');

      type(control(r.root, 'f-remote-url'), 'https://npm.internal.example/');
      await settle(r.fixture);
      expect(text(r.root.querySelector('#mirror-unbounded')!)).toContain('It is saved with a warning');

      type(control(r.root, 'f-remote-url'), 'https://registry.npmjs.org:443/');
      await settle(r.fixture);
      expect(text(r.root.querySelector('#mirror-unbounded')!)).toContain('needs a bound');
    });

    it('R-UI-021 a server error at the upstream URL appears at its field and in the summary', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      type(control(r.root, 'f-remote-url'), 'ftp://x');
      await settle(r.fixture);
      fake.create = async () => {
        throw new ApiError(
          422,
          { code: 'validation_failed', errors: [{ pointer: '/remote/url', code: 'invalid_value', reason: 'url', detail: 'http or https' }] },
          null,
        );
      };
      button(r.root, 'Create repository').click();
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-url').getAttribute('aria-invalid')).toBe('true');
      const summary = r.root.querySelector<HTMLButtonElement>('[role="alert"] button')!;
      expect(summary.textContent?.trim()).toBe('Upstream URL');
      summary.click();
      expect(document.activeElement).toBe(control(r.root, 'f-remote-url'));
    });

    it('R-UI-044 a removed host or header takes its refusal with it, and the refusal of the row below moves up, in the summary too', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const refuse = async (...pointers: string[]) => {
        fake.create = async () => {
          throw new ApiError(422, { code: 'validation_failed', errors: pointers.map((pointer) => ({ pointer, code: 'invalid_value', reason: 'host' })) }, null);
        };
        button(r.root, 'Create repository').click();
        await settle(r.fixture);
      };
      const rows = (selector: string) => [...r.root.querySelectorAll<HTMLInputElement>(selector)].map((i) => `${i.value} ${i.getAttribute('aria-invalid')}`);
      const hosts = () => rows('.host-row input[type="text"]');
      const headers = () => rows('.header-row input[id$="-name"]');
      const errors = () => r.root.querySelectorAll('quader-upstream-settings .field-error').length;
      for (const [i, host] of ['a_b', 'cdn.example.com'].entries()) {
        button(r.root, 'Add host').click();
        await settle(r.fixture);
        type(control(r.root, `f-remote-extraHosts-${i}`), host);
      }
      for (const [i, name] of ['X-Org', 'X Bad'].entries()) {
        button(r.root, 'Add header').click();
        await settle(r.fixture);
        type(control(r.root, `f-remote-headers-${i}-name`), name);
      }
      await settle(r.fixture);
      await refuse('/remote/extraHosts/0/pattern', '/remote/headers/0/name', '/remote/headers/1/name');
      expect([hosts(), headers(), errors()]).toEqual([['a_b true', 'cdn.example.com null'], ['X-Org true', 'X Bad true'], 3]);
      // A change in one row leaves the other rows' refusals.
      type(control(r.root, 'f-remote-headers-0-name'), 'X-Team');
      await settle(r.fixture);
      expect([headers(), errors()]).toEqual([['X-Team null', 'X Bad true'], 2]);
      r.root.querySelectorAll<HTMLButtonElement>('.host-row button')[0]!.click();
      r.root.querySelectorAll<HTMLButtonElement>('.header-row button')[0]!.click();
      await settle(r.fixture);
      expect([hosts(), headers(), errors()]).toEqual([['cdn.example.com null'], ['X Bad true'], 1]);
      expect(r.root.querySelectorAll('quader-error-summary li')).toHaveLength(1);
      r.root.querySelector<HTMLButtonElement>('quader-error-summary button')!.click();
      expect(document.activeElement).toBe(control(r.root, 'f-remote-headers-0-name'));
    });

    it('R-UI-080 another class starts the upstream settings afresh with the preset', async () => {
      const r = await remoteStep([GENERIC_FORMAT, NPM], 'npm');
      type(control(r.root, 'f-remote-url'), 'https://other.example/');
      await settle(r.fixture);
      r.root.querySelector<HTMLInputElement>('input[name="class"][value="local"]')!.click();
      await settle(r.fixture);
      r.root.querySelector<HTMLInputElement>('input[name="class"][value="remote"]')!.click();
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-url').value).toBe('https://registry.npmjs.org/');
    });
  });

  describe('the section alone (R-UI-082)', () => {
    type Section = Awaited<ReturnType<typeof renderScreen<UpstreamSettings>>>;
    const control = (root: ParentNode, id: string) => root.querySelector<HTMLInputElement>(`#${id}`)!;
    const presetButtons = (root: ParentNode) => [...root.querySelectorAll<HTMLButtonElement>('.presets button')];
    const pressed = (root: ParentNode) => presetButtons(root).filter((b) => b.getAttribute('aria-pressed') === 'true').map((b) => text(b));

    async function section(format: FormatDescriptor, options: { edit?: boolean; setup?: (fake: FakeRepositoriesApi) => void } = {}): Promise<Section> {
      return renderScreen(UpstreamSettings, {
        inputs: {
          form: { ...EMPTY_FORM, upstream: initialUpstream(format) },
          format,
          project: 'web',
          ...(options.edit ? { edit: true } : {}),
        },
        setup: (get) => options.setup?.(get(RepositoriesApi) as FakeRepositoriesApi),
      });
    }
    const upstreamOfSection = (r: Section) => r.fixture.componentInstance.form().upstream;
    const created = (r: Section, format: FormatDescriptor) => upstreamOf(upstreamOfSection(r), upstreamDefaultsOf(format), 'sparse');
    const hostRows = (root: ParentNode) =>
      [...root.querySelectorAll('.host-row')].map((row) => ({
        pattern: row.querySelector<HTMLInputElement>('input[type="text"]')!.value,
        send: row.querySelector<HTMLInputElement>('input[type="checkbox"]')!.checked,
      }));

    it('R-UI-082 an OCI remote offers Docker Hub, Quay, GitHub (ghcr.io) and GitLab; Docker Hub is pressed and its URL is the value', async () => {
      const r = await section(OCI_FORMAT);
      expect(presetButtons(r.root).map((b) => text(b))).toEqual(['Docker Hub', 'Quay', 'GitHub (ghcr.io)', 'GitLab']);
      expect(presetButtons(r.root).every((b) => b.getAttribute('translate') === 'no')).toBe(true);
      expect(pressed(r.root)).toEqual(['Docker Hub']);
      expect(control(r.root, 'f-remote-url').value).toBe('https://registry-1.docker.io/');
      expect(r.root.querySelector('[role="group"][aria-labelledby="upstream-presets-label"]')).not.toBeNull();
      expect(created(r, OCI_FORMAT)).toEqual({});
      await expectAccessible(r.root);
    });

    it("R-TF-018 a Terraform remote offers the Terraform Registry with its terms and the OpenTofu Registry without", async () => {
      const r = await section(TERRAFORM_FORMAT);
      expect(presetButtons(r.root).map((b) => text(b))).toEqual(['Terraform Registry', 'OpenTofu Registry']);
      expect(pressed(r.root)).toEqual(['Terraform Registry']);
      expect(text(r.root.querySelector('[data-testid="upstream-terms"]')!)).toContain("The Terraform Registry's terms allow its use with Terraform only");
      presetButtons(r.root).find((b) => text(b) === 'OpenTofu Registry')!.click();
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-url').value).toBe('https://registry.opentofu.org/');
      expect(r.root.querySelector('[data-testid="upstream-terms"]')).toBeNull();
      await expectAccessible(r.root);
    });

    it("R-REPO-062 a pressed preset whose provider attaches terms puts their mark on the label's line of the presets; another has none", async () => {
      const r = await section(CONDA_FORMAT);
      const group = r.root.querySelector('[role="group"][aria-labelledby="upstream-presets-label"]')!;
      expect(pressed(r.root)).toEqual(['conda-forge']);
      expect(group.querySelector('[data-testid="provider-terms"]')).toBeNull();
      presetButtons(r.root).find((b) => text(b) === 'Anaconda main')!.click();
      await settle(r.fixture);
      const mark = group.querySelector<HTMLAnchorElement>('[data-testid="provider-terms"]')!;
      // Beside the group's label, outside it (the group keeps its name) and outside every button.
      expect(mark.closest('.presets-head')!.querySelector('#upstream-presets-label')).not.toBeNull();
      expect(mark.closest('#upstream-presets-label, button')).toBeNull();
      expect(group.getAttribute('aria-labelledby')).toBe('upstream-presets-label');
      expect(text(document.getElementById('upstream-presets-label')!)).toBe('Well-known registries');
      expect(mark.getAttribute('href')).toBe('https://www.anaconda.com/legal/terms/terms-of-service');
      expect(mark.getAttribute('aria-label')).toBe("Anaconda's terms of service");
      presetButtons(r.root).find((b) => text(b) === 'bioconda')!.click();
      await settle(r.fixture);
      expect(group.querySelector('[data-testid="provider-terms"]')).toBeNull();
      await expectAccessible(r.root);
    });

    it('R-TF-017 a Terraform remote has the access to module sources in its details, written only when set; another format has none', async () => {
      const r = await section(TERRAFORM_FORMAT);
      const details = r.root.querySelector('.upstream-details')!;
      expect(details.querySelector('quader-source-access')).not.toBeNull();
      expect(created(r, TERRAFORM_FORMAT)).toEqual({});
      type(control(r.root, 'f-remote-sources-ssh-knownHosts'), 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE');
      type(control(r.root, 'f-remote-sources-s3-accessKeyId'), 'AKID' + 'EXAMPLE');
      type(control(r.root, 'f-remote-sources-s3-secretAccessKey'), SECRET);
      type(control(r.root, 'f-remote-sources-s3-allowedBuckets'), 'acme-modules\n\n shared/network ');
      await settle(r.fixture);
      expect(created(r, TERRAFORM_FORMAT)['sources']).toEqual({
        ssh: { privateKey: null, knownHosts: 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE', allowedRepositories: [] },
        s3: { accessKeyId: 'AKIDEXAMPLE', secretAccessKey: { value: SECRET }, allowedBuckets: ['acme-modules', 'shared/network'] },
        gcs: { serviceAccountKey: null, allowedBuckets: [] },
      });
      expect(upstreamTestBody(upstreamOfSection(r), TERRAFORM_FORMAT).remote['sources']).toBeUndefined();
      await expectAccessible(r.root);
      const npm = await section(NPM);
      expect(npm.root.querySelector('quader-source-access')).toBeNull();
    });

    it('R-TF-017 a Terraform remote offers the well-known module sources as further hosts: a click adds, a second adds nothing', async () => {
      const r = await section(TERRAFORM_FORMAT);
      const choices = () => [...r.root.querySelectorAll<HTMLButtonElement>('quader-source-hosts button')];
      // A button's name without its icon, which is hidden from a screen reader.
      const label = (b: HTMLButtonElement) => text(b).replace(/^check /, '');
      const choice = (name: string) => choices().find((b) => label(b) === name)!;
      const added = () => choices().filter((b) => b.getAttribute('aria-disabled') === 'true').map(label);
      expect(choices().map(label)).toEqual(['GitHub', 'GitLab', 'Bitbucket', 'Amazon S3', 'Amazon S3 China', 'Google Cloud Storage']);
      // The Terraform Registry's preset brings GitHub's two hosts (R-TF-018).
      expect(added()).toEqual(['GitHub']);
      choice('GitLab').click();
      choice('Google Cloud Storage').click();
      await settle(r.fixture);
      choice('GitLab').click();
      choice('GitHub').click();
      await settle(r.fixture);
      expect(hostRows(r.root).map((h) => h.pattern)).toEqual([
        'releases.hashicorp.com',
        'github.com',
        'codeload.github.com',
        'gitlab.com',
        'www.googleapis.com',
        'storage.googleapis.com',
      ]);
      expect(hostRows(r.root).slice(3)).toEqual([
        { pattern: 'gitlab.com', send: false },
        { pattern: 'www.googleapis.com', send: false },
        { pattern: 'storage.googleapis.com', send: false },
      ]);
      expect(added()).toEqual(['GitHub', 'GitLab', 'Google Cloud Storage']);
      await expectAccessible(r.root);
      const npm = await section(NPM);
      expect(npm.root.querySelector('quader-source-hosts')).toBeNull();
    });

    it('R-TF-017 a source host typed in another case is not added again; a source with a host missing adds only that one', () => {
      const s3 = SOURCE_HOSTS.find((c) => c.name === 'Amazon S3')!;
      const typed = [{ pattern: ' S3.*.AmazonAWS.com ', sendCredentials: true }];
      expect(sourceHostsAdded(typed, s3)).toBe(false);
      expect(withSourceHosts(typed, s3)).toEqual([...typed, { pattern: '*.s3.*.amazonaws.com', sendCredentials: false }]);
      const both = withSourceHosts(typed, s3);
      expect(sourceHostsAdded(both, s3)).toBe(true);
      expect(withSourceHosts(both, s3)).toBe(both);
    });

    it('R-TF-017 a stored source key is kept unseen, replaced when typed and removed on request', async () => {
      const stored = { ...initialUpstream(TERRAFORM_FORMAT), sources: { ...initialUpstream(TERRAFORM_FORMAT).sources!, gcsKey: { typed: '', stored: true, clear: false } } };
      const write = (u: UpstreamForm) => upstreamOf(u, upstreamDefaultsOf(TERRAFORM_FORMAT), 'structural')['sources'] as { gcs: unknown };
      expect(write(stored).gcs).toEqual({ serviceAccountKey: { set: true }, allowedBuckets: [] });
      expect(write({ ...stored, sources: { ...stored.sources, gcsKey: { typed: '{"type":"service_account"}', stored: true, clear: false } } }).gcs).toEqual({
        serviceAccountKey: { value: '{"type":"service_account"}' },
        allowedBuckets: [],
      });
      expect(write({ ...stored, sources: { ...stored.sources, gcsKey: { typed: '', stored: true, clear: true } } }).gcs).toEqual({ serviceAccountKey: null, allowedBuckets: [] });
    });

    it('R-UI-082 pressing GitLab sets its URL and shows gitlab.com receiving the credential; the create names the URL only', async () => {
      const r = await section(OCI_FORMAT);
      presetButtons(r.root).find((b) => text(b) === 'GitLab')!.click();
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-url').value).toBe('https://registry.gitlab.com/');
      expect(pressed(r.root)).toEqual(['GitLab']);
      expect(hostRows(r.root)).toEqual([{ pattern: 'gitlab.com', send: true }]);
      // The server stores the preset's hosts for its URL (R-REPO-062): the create need not name them.
      expect(created(r, OCI_FORMAT)).toEqual({ url: 'https://registry.gitlab.com/' });
    });

    it('R-UI-082 a typed URL presses no button; one that normalizes to a preset presses it', async () => {
      const r = await section(OCI_FORMAT);
      type(control(r.root, 'f-remote-url'), 'https://registry.example.com/');
      await settle(r.fixture);
      expect(pressed(r.root)).toEqual([]);
      expect(hostRows(r.root)).toEqual([]);
      type(control(r.root, 'f-remote-url'), 'HTTPS://Quay.io:443');
      await settle(r.fixture);
      expect(pressed(r.root)).toEqual(['Quay']);
    });

    it('R-UI-082 Debian offers its seven archives, npm its one, a format without presets none and an empty, required URL', async () => {
      let r = await section(DEB_FORMAT);
      expect(presetButtons(r.root).map((b) => text(b))).toEqual([
        'Debian',
        'Debian security updates',
        'Ubuntu',
        'Ubuntu security updates',
        'Ubuntu ports',
        'Debian archive (old releases)',
        'Ubuntu old releases',
      ]);
      r = await section(NPM);
      expect(presetButtons(r.root).map((b) => text(b))).toEqual(['npm public registry']);
      expect(pressed(r.root)).toEqual(['npm public registry']);
      r = await section(PRIVATE_ONLY);
      expect(r.root.querySelector('.presets')).toBeNull();
      expect(control(r.root, 'f-remote-url').value).toBe('');
      expect(r.root.querySelector('.field-error')).toBeNull();
      control(r.root, 'f-remote-url').dispatchEvent(new Event('blur'));
      await settle(r.fixture);
      expect(text(r.root.querySelector('.field-error')!)).toContain('Enter the address of the registry');
    });

    it('R-REPO-062 the archives of old releases say under the buttons that nothing there is mended any more, a live archive does not', async () => {
      const r = await section(DEB_FORMAT);
      const sentence = () => r.root.querySelector('[data-testid="upstream-ended"]');
      expect(pressed(r.root)).toEqual(['Debian']);
      expect(sentence()).toBeNull();
      for (const name of ['Debian archive (old releases)', 'Ubuntu old releases']) {
        presetButtons(r.root).find((b) => text(b) === name)!.click();
        await settle(r.fixture);
        expect(text(sentence()!)).toBe('Releases that no longer get security updates.');
      }
      await expectAccessible(r.root);
      presetButtons(r.root).find((b) => text(b) === 'Ubuntu')!.click();
      await settle(r.fixture);
      expect(sentence()).toBeNull();
    });

    it('R-UI-082 under the password a line names every host the credential goes to', async () => {
      const r = await section(OCI_FORMAT);
      presetButtons(r.root).find((b) => text(b) === 'GitLab')!.click();
      await settle(r.fixture);
      expect(r.root.querySelector('#d-remote-credential-hosts')).toBeNull();
      type(control(r.root, 'f-remote-authMode'), 'basic');
      await settle(r.fixture);
      expect(text(r.root.querySelector('#d-remote-credential-hosts')!)).toBe('The credential is sent to registry.gitlab.com and gitlab.com.');
      expect(control(r.root, 'f-remote-password').getAttribute('aria-describedby')).toContain('d-remote-credential-hosts');
    });

    it('R-UI-082 R-UI-288 a token service on a host the repository may not reach fails the stage Credential, and Allow adds it and tests again', async () => {
      const passed = upstreamTestPassed('https://registry.example.com/v2/');
      const r = await section(OCI_FORMAT, {
        setup: (fake) => {
          fake.upstreamTestResult = upstreamTestFailed(passed, 'credential', 'token_service_not_allowed', {
            detail: "the registry's token service is on gitlab.example.com, which is neither the upstream nor one of the repository's further hosts; Quader did not ask it",
            facts: [
              { name: 'credential', value: 'basic' },
              { name: 'tokenService', value: 'gitlab.example.com' },
              { name: 'realm', value: 'https://gitlab.example.com/jwt/auth' },
              { name: 'service', value: 'container_registry' },
              { name: 'tokenServiceAllowed', value: 'no' },
            ],
          });
        },
      });
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      type(control(r.root, 'f-remote-url'), 'https://registry.example.com/');
      type(control(r.root, 'f-remote-authMode'), 'basic');
      await settle(r.fixture);
      type(control(r.root, 'f-remote-username'), 'ci');
      type(control(r.root, 'f-remote-password'), SECRET);
      await settle(r.fixture);
      button(r.root, 'Test connection').click();
      await settle(r.fixture);
      const credential = stage(r.root, 'credential');
      expect(text(credential)).toContain('its login is on a host this repository may not reach');
      // Allow stands in the failed stage, under its reason.
      expect(text(credential.querySelector('.allow')!)).toContain('gitlab.example.com');
      const shown = facts(credential);
      expect(shown['Token service']).toBe('gitlab.example.com');
      expect(shown['Login address']).toBe('https://gitlab.example.com/jwt/auth');
      expect(shown['The repository may reach it']).toBe('No');
      await expectAccessible(r.root);

      fake.upstreamTestResult = passed;
      r.root.querySelector<HTMLButtonElement>('[data-testid="upstream-allow-host"]')!.click();
      await settle(r.fixture);
      expect(fake.upstreamTests).toHaveLength(2);
      expect(fake.upstreamTests[1]!.remote['extraHosts']).toEqual([{ pattern: 'gitlab.example.com', sendCredentials: true }]);
      expect(hostRows(r.root)).toEqual([{ pattern: 'gitlab.example.com', send: true }]);
      expect(text(r.root.querySelector('[data-testid="connection-test-heading"] strong')!)).toContain('The connection works');
      expect(r.root.querySelector('[data-testid="upstream-allow-host"]')).toBeNull();
      // The create names the list, which differs from what the server stores for that URL.
      expect(created(r, OCI_FORMAT)['extraHosts']).toEqual([{ pattern: 'gitlab.example.com', sendCredentials: true }]);
    });

    it('R-UI-082 R-UI-083 Upstream details is closed at first and holds the further hosts and the periods; Offline only on the settings page', async () => {
      const r = await section(OCI_FORMAT);
      const toggle = r.root.querySelector<HTMLButtonElement>('.upstream-details .inline-toggle')!;
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(r.root.querySelector('.upstream-details .collapse-region')!.classList).not.toContain('open');
      expect(r.root.querySelector('.upstream-details #f-remote-cache-metadataTtlSeconds')).not.toBeNull();
      expect(r.root.querySelector('#f-remote-availability-mode')).toBeNull();
      toggle.click();
      await settle(r.fixture);
      expect(toggle.getAttribute('aria-expanded')).toBe('true');
      expect(hostRows(r.root)).toEqual([{ pattern: 'auth.docker.io', send: true }]);
      button(r.root, 'Add host').click();
      await settle(r.fixture);
      const rows = r.root.querySelectorAll<HTMLInputElement>('.host-row input[type="text"]');
      type(rows[1]!, 'cdn.example.com');
      await settle(r.fixture);
      expect(created(r, OCI_FORMAT)['extraHosts']).toEqual([
        { pattern: 'auth.docker.io', sendCredentials: true },
        { pattern: 'cdn.example.com', sendCredentials: false },
      ]);
      await expectAccessible(r.root);

      const page = await section(OCI_FORMAT, { edit: true });
      expect(page.root.querySelector('.upstream-details #f-remote-availability-mode')).not.toBeNull();
    });

    it('R-GENERIC-033 a generic remote has Reach private addresses in Upstream details, off; read-only with who sets it for anyone without write-config', async () => {
      const open = (capabilities: readonly string[]) =>
        renderScreen(UpstreamSettings, {
          inputs: { form: { ...EMPTY_FORM, upstream: initialUpstream(GENERIC_FORMAT) }, format: GENERIC_FORMAT, project: 'web' },
          capabilities,
        });
      const owner = await open([]);
      const box = control(owner.root, 'f-remote-privateAddresses');
      expect(owner.root.querySelector('.upstream-details #f-remote-privateAddresses')).not.toBeNull();
      expect(box.checked).toBe(false);
      expect(box.disabled).toBe(true);
      expect(text(owner.root.querySelector('#d-remote-privateAddresses')!)).toContain('Only an administrator who may change the settings of every repository sets it.');
      expect(created(owner, GENERIC_FORMAT)['privateAddresses']).toBeUndefined();

      const admin = await open(['repositories:write-config']);
      const on = control(admin.root, 'f-remote-privateAddresses');
      expect(on.disabled).toBe(false);
      expect(text(admin.root.querySelector('#d-remote-privateAddresses')!)).not.toContain('Only an administrator');
      on.click();
      await settle(admin.fixture);
      expect(created(admin, GENERIC_FORMAT)['privateAddresses']).toBe(true);
      // Another format has no such setting.
      const npm = await section(NPM);
      expect(npm.root.querySelector('#f-remote-privateAddresses')).toBeNull();
    });

    it('R-REPO-037 Upstream details holds the outbound proxy at the installation default; an administrator names a proxy, an Owner reads it', async () => {
      const open = (capabilities: readonly string[], upstream = initialUpstream(NPM)) =>
        renderScreen(UpstreamSettings, { inputs: { form: { ...EMPTY_FORM, upstream }, format: NPM, project: 'web' }, capabilities });
      const admin = await open(['repositories:write-config', 'settings:read']);
      const select = control(admin.root, 'f-remote-outboundProxy') as unknown as HTMLSelectElement;
      expect(admin.root.querySelector('.upstream-details #f-remote-outboundProxy')).not.toBeNull();
      expect([...select.options].map((o) => o.text.trim())).toEqual(['Installation default', 'No proxy', 'corp-egress']);
      expect(select.value).toBe('default');
      expect(created(admin, NPM)).not.toHaveProperty('outboundProxy');
      select.value = 'named:corp-egress';
      select.dispatchEvent(new Event('change'));
      await settle(admin.fixture);
      expect(created(admin, NPM)['outboundProxy']).toEqual({ mode: 'named', name: 'corp-egress' });
      // The settings page always names the proxy, the name null outside the mode named, so that the merge patch removes a stored one.
      expect(upstreamOf(up({ proxyMode: 'direct', proxyName: '' }), defaults, 'structural')['outboundProxy']).toEqual({ mode: 'direct', name: null });

      const owner = await open([], { ...initialUpstream(NPM), proxyMode: 'named', proxyName: 'partner' });
      const read = control(owner.root, 'f-remote-outboundProxy') as unknown as HTMLSelectElement;
      expect(read.disabled).toBe(true);
      expect(read.value).toBe('named:partner');
      expect(text(owner.root.querySelector('#d-remote-outboundProxy')!)).toContain('Only an administrator who may change the settings of every repository chooses another.');
    });

    it('R-REPO-034 R-REPO-036 Upstream details holds the client certificate at None and the custom headers; a sensitive value is write-only', async () => {
      const open = (capabilities: readonly string[], upstream = initialUpstream(NPM)) =>
        renderScreen(UpstreamSettings, { inputs: { form: { ...EMPTY_FORM, upstream }, format: NPM, project: 'web' }, capabilities });
      const partner = { ...initialUpstream(NPM), url: 'https://registry.partner.example/' };
      const admin = await open(['repositories:write-config', 'settings:read'], partner);
      const select = control(admin.root, 'f-remote-clientCertificate') as unknown as HTMLSelectElement;
      expect(admin.root.querySelector('.upstream-details #f-remote-clientCertificate')).not.toBeNull();
      // A certificate is offered with its hosts where they fit the upstream's host (Q-UI-2117).
      expect([...select.options].map((o) => o.text.trim())).toEqual(['None', 'partner-mtls (registry.partner.example, *.cdn.partner.example)']);
      expect(created(admin, NPM)).not.toHaveProperty('clientCertificate');
      expect(created(admin, NPM)).not.toHaveProperty('headers');
      select.value = 'partner-mtls';
      select.dispatchEvent(new Event('change'));
      button(admin.root, 'Add header').click();
      await settle(admin.fixture);
      type(control(admin.root, 'f-remote-headers-0-name'), 'X-Api-Key');
      type(control(admin.root, 'f-remote-headers-0-value'), 'k-1');
      control(admin.root, 'f-remote-headers-0-sensitive').click();
      await settle(admin.fixture);
      expect(control(admin.root, 'f-remote-headers-0-value').type).toBe('password');
      expect(created(admin, NPM)['clientCertificate']).toBe('partner-mtls');
      expect(created(admin, NPM)['headers']).toEqual([{ name: 'X-Api-Key', value: { value: 'k-1' }, sensitive: true }]);
      await expectAccessible(admin.root);

      // A stored sensitive value is kept with {"set": true} and left out of an unsaved test; the settings page names both members always.
      const stored = up({ headers: [{ name: 'X-Api-Key', value: '', sensitive: true, stored: true }, { name: 'X-Tenant', value: 'a', sensitive: false, stored: false }] });
      expect(upstreamOf(stored, defaults, 'structural')['headers']).toEqual([
        { name: 'X-Api-Key', value: { set: true }, sensitive: true },
        { name: 'X-Tenant', value: 'a' },
      ]);
      expect(upstreamOf(up({}), defaults, 'structural')['clientCertificate']).toBeNull();
      expect(upstreamTestBody(stored, NPM).remote['headers']).toEqual([{ name: 'X-Tenant', value: 'a' }]);
      const repo = { key: 'm', class: 'remote', format: 'npm', remote: { url: 'https://r.example/', clientCertificate: 'partner-mtls', headers: [{ name: 'X-Api-Key', value: { set: true }, sensitive: true }] } };
      expect(formOf(repo as unknown as Repository).upstream.headers).toEqual([{ name: 'X-Api-Key', value: '', sensitive: true, stored: true }]);

      const owner = await open([], { ...initialUpstream(NPM), clientCertificate: 'partner-mtls' });
      const read = control(owner.root, 'f-remote-clientCertificate') as unknown as HTMLSelectElement;
      expect(read.disabled).toBe(true);
      expect(read.value).toBe('partner-mtls');

      // The npm public registry is none of the certificate's hosts: it is not offered, and a stored choice of it stays, marked (Q-UI-2117).
      const npmjs = await open(['repositories:write-config', 'settings:read']);
      expect([...(control(npmjs.root, 'f-remote-clientCertificate') as unknown as HTMLSelectElement).options].map((o) => o.text.trim())).toEqual(['None']);
      const kept = await open(['repositories:write-config', 'settings:read'], { ...initialUpstream(NPM), clientCertificate: 'partner-mtls' });
      const marked = control(kept.root, 'f-remote-clientCertificate') as unknown as HTMLSelectElement;
      expect(marked.value).toBe('partner-mtls');
      expect(marked.selectedOptions[0]?.text.trim()).toBe('partner-mtls (registry.partner.example, *.cdn.partner.example) – not for registry.npmjs.org');
      expect(text(kept.root.querySelector('.upstream-identity .warn-line > span:last-child')!)).toBe(
        'Presented only to registry.partner.example, *.cdn.partner.example, not to the upstream host registry.npmjs.org: choose another certificate or none.',
      );
    });

    it('R-UI-082 R-REPO-065 Upstream details holds the background download, checked; unchecked it is written as off, a stored off reads back', async () => {
      const r = await section(OCI_FORMAT);
      const box = r.root.querySelector<HTMLInputElement>('.upstream-details #f-remote-downloadOnProbe')!;
      expect(box).not.toBeNull();
      expect(box.checked).toBe(true);
      expect(text(r.root.querySelector('label[for="f-remote-downloadOnProbe"]')!)).toBe('Start the download when a version is asked for');
      expect(created(r, OCI_FORMAT)).not.toHaveProperty('downloadOnProbe');
      r.root.querySelector<HTMLButtonElement>('.upstream-details .inline-toggle')!.click();
      await settle(r.fixture);
      box.click();
      await settle(r.fixture);
      expect(created(r, OCI_FORMAT)['downloadOnProbe']).toBe(false);
      await expectAccessible(r.root);
      const stored = { key: 'hub', class: 'remote', format: 'oci', remote: { url: 'https://registry-1.docker.io/', downloadOnProbe: false } };
      expect(formOf(stored as unknown as Repository).upstream.downloadOnProbe).toBe(false);
    });

    it('R-UI-083 a server error at a further host opens Upstream details and sits at the host', async () => {
      const r = await section(OCI_FORMAT);
      r.fixture.componentRef.setInput(
        'fieldErrors',
        new Map([['/remote/extraHosts/0/pattern', { pointer: '/remote/extraHosts/0/pattern', code: 'invalid_value', reason: 'host', detail: 'a host name' }]]),
      );
      await settle(r.fixture);
      expect(r.root.querySelector('.upstream-details .inline-toggle')!.getAttribute('aria-expanded')).toBe('true');
      expect(control(r.root, 'f-remote-extraHosts-0').getAttribute('aria-invalid')).toBe('true');
    });

    it('R-UI-044 a refused further host and a refused header are said once, at their row; a refusal of the list itself under the list', async () => {
      const r = await section(OCI_FORMAT);
      const group = (id: string): HTMLElement => r.root.querySelector<HTMLElement>(`#f-remote-${id}`)!;
      const said = (id: string): string[] => [...group(id).querySelectorAll('.field-error')].map((e) => text(e));
      for (const id of ['extraHosts', 'headers']) {
        [...group(id).querySelectorAll<HTMLButtonElement>('button.btn-default')].at(-1)!.click();
        await settle(r.fixture);
      }
      const refuse = async (...pointers: string[]): Promise<void> => {
        r.fixture.componentRef.setInput('fieldErrors', new Map(pointers.map((pointer) => [pointer, { pointer, code: 'invalid_value', detail: '' }])));
        await settle(r.fixture);
      };
      await refuse('/remote/extraHosts/0/pattern', '/remote/headers/0/name');
      for (const [id, row] of [['extraHosts', '.host-row'], ['headers', '.header-row']] as const) {
        expect(said(id)).toHaveLength(1);
        expect(group(id).querySelector(row)!.nextElementSibling!.className).toBe('field-error');
      }
      await refuse('/remote/extraHosts', '/remote/headers');
      for (const [id, row] of [['extraHosts', '.host-row'], ['headers', '.header-row']] as const) {
        expect(said(id)).toHaveLength(1);
        expect(group(id).querySelector(row)!.nextElementSibling!.className).not.toBe('field-error');
      }
    });

    it('R-UI-084 the periods show the defaults as values; an emptied one shows its default again once left; untouched defaults write nothing', async () => {
      const r = await section(NPM);
      const ttl = control(r.root, 'f-remote-cache-metadataTtlSeconds');
      expect(ttl.value).toBe('7200');
      expect(control(r.root, 'f-remote-cache-notFoundTtlSeconds').value).toBe('1800');
      type(ttl, '');
      await settle(r.fixture);
      expect(ttl.value).toBe('');
      ttl.dispatchEvent(new Event('blur'));
      await settle(r.fixture);
      expect(ttl.value).toBe('7200');
      expect(created(r, NPM)).toEqual({});
      type(ttl, '600');
      await settle(r.fixture);
      expect(created(r, NPM)).toEqual({ cache: { metadataTtlSeconds: 600 } });
    });

    it('R-UI-084 the periods of getRepositoryDefaults win over the descriptor', async () => {
      const r = await renderScreen(UpstreamSettings, {
        inputs: {
          form: { ...EMPTY_FORM, upstream: initialUpstream(NPM) },
          format: NPM,
          project: 'web',
          defaults: { remote: { cache: { metadataTtlSeconds: 900, notFoundTtlSeconds: 60 } } },
        },
      });
      expect(control(r.root, 'f-remote-cache-metadataTtlSeconds').value).toBe('900');
      expect(control(r.root, 'f-remote-cache-notFoundTtlSeconds').value).toBe('60');
    });

    it('R-HF-014 a Hugging Face remote offers the Hub, an optional access token in place of the authentication, and the largest file', async () => {
      const r = await section(HUGGINGFACE_FORMAT);
      expect(presetButtons(r.root).map((b) => text(b))).toEqual(['Hugging Face']);
      expect(control(r.root, 'f-remote-url').value).toBe('https://huggingface.co/');
      // One token and nothing else: no choice of authentication, no user name; the sentence says whose reads the readers get (Q-HF-15).
      expect(r.root.querySelector('#f-remote-authMode')).toBeNull();
      expect(r.root.querySelector('#f-remote-username')).toBeNull();
      expect(text(r.root.querySelector('label[for="f-remote-password"]')!)).toBe('Hub access token (optional)');
      expect(text(r.root)).toContain('Everyone who may read this repository reads what this Hugging Face account may');
      expect(created(r, HUGGINGFACE_FORMAT)).toEqual({});
      type(control(r.root, 'f-remote-password'), SECRET);
      await settle(r.fixture);
      expect(created(r, HUGGINGFACE_FORMAT)).toEqual({ authMode: 'bearer', password: { value: SECRET } });
      type(control(r.root, 'f-remote-password'), '');
      await settle(r.fixture);
      expect(created(r, HUGGINGFACE_FORMAT)).toEqual({});
      // The largest file stands in Upstream details with the format default in it, as wide as twelve digits.
      const limit = r.root.querySelector<HTMLInputElement>('.upstream-details #f-remote-limits-maxArtifactBytes')!;
      expect(limit.value).toBe('161061273600');
      expect(limit.classList).toContain('field-w-bytes');
      r.root.querySelector<HTMLButtonElement>('.upstream-details .inline-toggle')!.click();
      await settle(r.fixture);
      type(limit, '2000000000');
      await settle(r.fixture);
      expect(created(r, HUGGINGFACE_FORMAT)).toEqual({ limits: { maxArtifactBytes: 2_000_000_000 } });
      // Emptied it is the installation's limit, as the hint says, and stays empty once it is left (Q-UI-1950).
      expect(text(r.root.querySelector('#d-remote-max-artifact')!)).toBe(
        "A larger file of the upstream is refused before it is fetched. Empty: the installation's limit.",
      );
      limit.dispatchEvent(new Event('focus'));
      type(limit, '');
      await settle(r.fixture);
      limit.dispatchEvent(new Event('blur'));
      await settle(r.fixture);
      expect(limit.value).toBe('');
      expect(created(r, HUGGINGFACE_FORMAT)).toEqual({ limits: { maxArtifactBytes: null } });
      await expectAccessible(r.root);
    });

    it('R-HF-014 a format without an artifact limit of its own shows the field empty, the installation\'s limit', async () => {
      const r = await section(NPM);
      const limit = control(r.root, 'f-remote-limits-maxArtifactBytes');
      expect(limit.value).toBe('');
      expect(text(r.root.querySelector('.upstream-details')!)).toContain("Empty: the installation's limit.");
      expect(created(r, NPM)).toEqual({});
    });

    it('R-REPO-3270 the pace stands in Upstream details, empty without a preset\'s, and is saved as typed', async () => {
      const r = await section(NPM);
      const pace = r.root.querySelector<HTMLInputElement>('.upstream-details #f-remote-limits-maxUpstreamRequestsPerMinute')!;
      expect(pace.value).toBe('');
      expect(pace.classList).toContain('field-w-number');
      expect(text(r.root.querySelector('#d-remote-pace')!)).toContain('Empty: no limit.');
      expect(created(r, NPM)).toEqual({});
      r.root.querySelector<HTMLButtonElement>('.upstream-details .inline-toggle')!.click();
      await settle(r.fixture);
      type(pace, '20');
      await settle(r.fixture);
      expect(created(r, NPM)).toEqual({ limits: { maxUpstreamRequestsPerMinute: 20 } });
      await expectAccessible(r.root);
    });

    it("R-REPO-3270 R-NUGET-046 a preset's pace is the value in the field while the URL is on its host: Chocolatey's 15, nuget.org none", async () => {
      const chocolatey = 'https://community.chocolatey.org/api/v2/';
      const r = await section(NUGET);
      const pace = control(r.root, 'f-remote-limits-maxUpstreamRequestsPerMinute');
      expect(pace.value).toBe('');
      type(control(r.root, 'f-remote-url'), chocolatey);
      await settle(r.fixture);
      expect(pace.value).toBe('15');
      expect(created(r, NUGET)).not.toHaveProperty('limits');
      type(control(r.root, 'f-remote-url'), 'https://nuget.internal.example/api/v2/');
      await settle(r.fixture);
      expect(pace.value).toBe('');
      type(control(r.root, 'f-remote-url'), chocolatey);
      await settle(r.fixture);
      expect(pace.value).toBe('15');
      type(pace, '');
      await settle(r.fixture);
      expect(pace.value).toBe('');
      expect(created(r, NUGET)).toHaveProperty('limits', { maxUpstreamRequestsPerMinute: null });
    });

    it('R-UI-085 each field takes the width of its kind of input', async () => {
      const r = await section(OCI_FORMAT, { edit: true });
      type(control(r.root, 'f-remote-authMode'), 'basic');
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-url').classList).toContain('field-w-full');
      expect(control(r.root, 'f-remote-authMode').classList).toContain('field-w-name');
      expect(control(r.root, 'f-remote-username').classList).toContain('field-w-name');
      expect(control(r.root, 'f-remote-password').classList).toContain('field-w-name');
      expect(control(r.root, 'f-remote-extraHosts-0').classList).toContain('field-w-name');
      expect(control(r.root, 'f-remote-cache-metadataTtlSeconds').classList).toContain('field-w-duration');
      expect(control(r.root, 'f-remote-cache-notFoundTtlSeconds').classList).toContain('field-w-duration');
    });
  });

  describe('on the edit form', () => {
    const stored = (remote: Record<string, unknown> = {}): Repository =>
      ({
        key: 'npm-remote',
        project: 'web',
        class: 'remote',
        format: 'npm',
        remote: {
          url: 'https://npm.internal.example/',
          authMode: 'basic',
          username: 'ci-bot',
          password: { set: true },
          cache: { metadataTtlSeconds: 60, notFoundTtlSeconds: 1800 },
          availability: { mode: 'online' },
          mode: 'pullThrough',
          mirror: {},
          ...remote,
        },
      }) as unknown as Repository;

    async function open(repo: Repository = stored()) {
      const r = await renderScreen(RepositoryDetail, {
        inputs: { project: repo.project ?? 'web', key: repo.key },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, NPM];
          fake.repositories.push(repo);
        },
      });
      return { r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
    }
    const control = (root: ParentNode, id: string) => root.querySelector<HTMLInputElement>(`#${id}`)!;
    const doc = (fake: FakeRepositoriesApi) => fake.repositories.find((x) => x.key === 'npm-remote') as Repository;

    it('R-UI-021 F-54 a remote has an open section Upstream with the stored values; a local one has none', async () => {
      const { r } = await open();
      expect(control(r.root, 'f-remote-url').value).toBe('https://npm.internal.example/');
      expect(control(r.root, 'f-remote-authMode').value).toBe('basic');
      expect(control(r.root, 'f-remote-username').value).toBe('ci-bot');
      expect(control(r.root, 'f-remote-cache-metadataTtlSeconds').value).toBe('60');
      expect(control(r.root, 'f-remote-cache-notFoundTtlSeconds').value).toBe('1800');
      expect(control(r.root, 'f-remote-availability-mode').checked).toBe(false);
      expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
      await expectAccessible(r.root);

      const local = await renderScreen(RepositoryDetail, {
        inputs: { project: 'web', key: 'npm-local' },
        setup: (get) => {
          const fake = get(RepositoriesApi) as FakeRepositoriesApi;
          fake.formatsResult = [GENERIC_FORMAT, NPM];
          fake.repositories.push({ key: 'npm-local', project: 'web', class: 'local', format: 'npm' });
        },
      });
      expect(local.root.querySelector('quader-upstream-settings')).toBeNull();
    });

    it("R-REPO-062 the upstream details say who confirmed which version of the provider's terms, without a name the date alone, and nothing without a confirmation", async () => {
      const confirmation = {
        preset: 'npmjs',
        version: '2025-07-15',
        url: 'https://terms.example/service',
        confirmedAt: '2027-03-03T12:00:00Z',
        confirmedBy: 'user:jane' as string | null,
      };
      const line = async (repo: Repository) => (await open(repo)).r.root.querySelector('[data-testid="terms-confirmation"]');
      const registry = NPM.upstreamPresets.find((p) => p.id === 'npmjs')!.displayName;
      const day = (at: string) => formatTime(at, { part: 'date', zone: 'UTC' });
      const words = `Terms of ${registry}, version of ${day('2025-07-15')}, confirmed on ${day('2027-03-03')}`;

      const named = await line({ ...stored(), termsConfirmation: confirmation });
      expect(text(named!)).toBe(`${words} by jane.`);
      expect(named!.querySelector('a')!.getAttribute('href')).toBe('https://terms.example/service');
      const unnamed = await line({ ...stored(), termsConfirmation: { ...confirmation, preset: 'gone', confirmedBy: null } });
      expect(text(unnamed!)).toBe(`${words.replace(registry, 'gone')}.`);
      expect(await line(stored())).toBeNull();
    });

    it('R-REPO-033 the stored password is never read into the field: it is empty, the page says one is stored, and no value of it exists anywhere', async () => {
      const { r } = await open();
      const password = control(r.root, 'f-remote-password');
      expect(password.value).toBe('');
      expect(password.type).toBe('password');
      expect(text(r.root.querySelector('#d-remote-password')!)).toContain('A password is stored and is not shown');
      expect(r.root.textContent).not.toContain(SECRET);
      expect(r.root.querySelector('#f-remote-clearPassword')).not.toBeNull();
    });

    it('R-REPO-033 while the address differs from the stored one the hint asks for the password again, and says to keep it once the address is back', async () => {
      const { r } = await open();
      const hint = () => text(r.root.querySelector('#d-remote-password')!);
      type(control(r.root, 'f-remote-url'), 'https://npm.other.example/');
      await settle(r.fixture);
      expect(hint()).toContain('The address differs from the stored one');
      expect(hint()).not.toContain('Leave the field empty to keep it');
      // Compared as the server stores URLs (Q-REPO-503): the host's case and the default port are no change.
      type(control(r.root, 'f-remote-url'), 'https://NPM.internal.example:443/');
      await settle(r.fixture);
      expect(hint()).toContain('Leave the field empty to keep it');
      const reference = await open(stored({ password: { secretRef: { file: 'npm.internal.example/token' } } }));
      type(control(reference.r.root, 'f-remote-url'), 'https://npm.other.example/');
      await settle(reference.r.fixture);
      expect(text(reference.r.root.querySelector('#d-remote-password')!)).toContain('A reference to a secret file or variable is stored');
    });

    it('R-TF-017 while the address differs from the stored one every stored source key is asked for again; a key that is not stored is not', async () => {
      const sources = (stored: boolean) => ({
        ssh: { privateKey: stored ? { set: true } : null, knownHosts: 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE' },
        s3: { accessKeyId: 'AKID' + 'EXAMPLE', secretAccessKey: { set: true } },
        gcs: { serviceAccountKey: stored ? { set: true } : null },
      });
      const ids = ['ssh-privateKey', 's3-secretAccessKey', 'gcs-serviceAccountKey'];
      const asked = (root: ParentNode) => ids.filter((id) => root.querySelector(`#a-remote-sources-${id}`) !== null);
      const placeholders = (root: ParentNode) => ids.map((id) => control(root, `f-remote-sources-${id}`).placeholder !== '');
      const { r } = await open(stored({ sources: sources(true) }));
      expect(asked(r.root)).toEqual([]);
      expect(placeholders(r.root)).toEqual([true, true, true]);
      type(control(r.root, 'f-remote-url'), 'https://npm.other.example/');
      await settle(r.fixture);
      expect(asked(r.root)).toEqual(ids);
      expect(placeholders(r.root)).toEqual([false, false, false]);
      expect(text(r.root.querySelector('#a-remote-sources-gcs-serviceAccountKey')!)).toContain('The address differs from the stored one');
      for (const id of ids) {
        expect(control(r.root, `f-remote-sources-${id}`).getAttribute('aria-describedby')).toContain(`a-remote-sources-${id}`);
      }
      await expectAccessible(r.root);
      type(control(r.root, 'f-remote-url'), 'https://NPM.internal.example:443/');
      await settle(r.fixture);
      expect(asked(r.root)).toEqual([]);
      const one = await open(stored({ sources: sources(false) }));
      type(control(one.r.root, 'f-remote-url'), 'https://npm.other.example/');
      await settle(one.r.fixture);
      expect(asked(one.r.root)).toEqual(['s3-secretAccessKey']);
      // A new further host is the server's to judge: its refusal stands at the key, whose field no longer says that empty keeps it.
      const refused = await open(stored({ sources: sources(true) }));
      refused.fake.patch = async () => {
        const pointer = '/remote/sources/s3/secretAccessKey';
        throw new ApiError(
          422,
          { code: 'secret_value_required', errors: [{ pointer, code: 'invalid_value', reason: 'value_needed', detail: 'given again' }] },
          null,
        );
      };
      type(control(refused.r.root, 'f-remote-sources-s3-accessKeyId'), 'AKID' + 'OTHER');
      await settle(refused.r.fixture);
      saveButton(refused.r.root).click();
      await settle(refused.r.fixture);
      expect(placeholders(refused.r.root)).toEqual([true, false, true]);
      expect(control(refused.r.root, 'f-remote-sources-s3-secretAccessKey').getAttribute('aria-invalid')).toBe('true');
    });

    it('R-TF-017 the stored lists of what the source keys may read stand one entry per line, and a refused entry marks its list', async () => {
      const { r, fake } = await open(
        stored({
          sources: {
            ssh: { privateKey: null, knownHosts: 'git.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE', allowedRepositories: ['git.example.com/net'] },
            s3: { accessKeyId: 'AKID' + 'EXAMPLE', secretAccessKey: { set: true }, allowedBuckets: ['acme-modules', 'shared/network'] },
            gcs: { serviceAccountKey: null, allowedBuckets: [] },
          },
        }),
      );
      const list = (id: string) => control(r.root, `f-remote-sources-${id}`);
      expect(['ssh-allowedRepositories', 's3-allowedBuckets', 'gcs-allowedBuckets'].map((id) => list(id).value)).toEqual([
        'git.example.com/net',
        'acme-modules\nshared/network',
        '',
      ]);
      const pointer = '/remote/sources/s3/allowedBuckets/1';
      const patch = vi.fn(async () => {
        throw new ApiError(422, { code: 'validation_failed', errors: [{ pointer, code: 'invalid_value', reason: 'syntax', detail: 'a wildcard' }] }, null);
      });
      fake.patch = patch;
      type(list('s3-allowedBuckets'), 'acme-modules\nshared/*');
      await settle(r.fixture);
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(patch).toHaveBeenCalledOnce();
      expect(list('s3-allowedBuckets').getAttribute('aria-invalid')).toBe('true');
      expect(list('ssh-allowedRepositories').getAttribute('aria-invalid')).toBeNull();
      await expectAccessible(r.root);
    });

    it('R-UI-021 R-REPO-033 changing the URL patches the URL only; leaving the password empty keeps it', async () => {
      const { r, fake } = await open();
      type(control(r.root, 'f-remote-url'), 'https://npm.other.example/');
      await settle(r.fixture);
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ remote: { url: 'https://npm.other.example/' } });
      expect(doc(fake).remote?.password).toEqual({ set: true });
    });

    it('R-REPO-033 a typed password is patched as a value and the API tab does not show it; after the save the field is empty again', async () => {
      const { r, fake } = await open();
      type(control(r.root, 'f-remote-password'), SECRET);
      await settle(r.fixture);
      await openSection(r.fixture, r.root, 'API');
      expect(r.root.textContent).not.toContain(SECRET);
      expect(r.root.textContent).toContain('<the password>');
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ remote: { password: { value: SECRET } } });
      expect(doc(fake).remote?.password).toEqual({ set: true });
      expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
      expect(control(r.root, 'f-remote-password').value).toBe('');
      expect(storedText()).not.toContain(SECRET);
    });

    it('R-REPO-033 Remove the stored password patches the member with null', async () => {
      const { r, fake } = await open();
      const box = control(r.root, 'f-remote-clearPassword');
      box.checked = true;
      box.dispatchEvent(new Event('change', { bubbles: true }));
      await settle(r.fixture);
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({ remote: { password: null } });
      expect(doc(fake).remote?.password).toBeUndefined();
    });

    it('R-UI-021 a period set back to its default and the offline switch are patched as null and as availability', async () => {
      const { r, fake } = await open();
      type(control(r.root, 'f-remote-cache-metadataTtlSeconds'), '7200');
      const offline = control(r.root, 'f-remote-availability-mode');
      offline.checked = true;
      offline.dispatchEvent(new Event('change', { bubbles: true }));
      await settle(r.fixture);
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(fake.patches[0]?.patch).toEqual({
        remote: { cache: { metadataTtlSeconds: null }, availability: { mode: 'offline' } },
      });
    });

    it('R-UI-021 Test connection from the edit form uses the unsaved section and does not claim to use the stored password', async () => {
      const { r, fake } = await open();
      expect(text(r.root.querySelector('.test')!)).toContain('does not use the stored password');
      button(r.root, 'Test connection').click();
      await settle(r.fixture);
      expect(fake.upstreamTests).toEqual([
        {
          format: 'npm',
          remote: {
            url: 'https://npm.internal.example/',
            extraHosts: [],
            authMode: 'basic',
            username: 'ci-bot',
            cache: { metadataTtlSeconds: 60 },
          },
        },
      ]);
      expect(r.root.querySelector('[data-testid="connection-test"]')).not.toBeNull();
    });

    it('R-UI-021 R-UI-044 a server error at the URL appears at its field and in the summary', async () => {
      const { r, fake } = await open();
      fake.patch = async () => {
        throw new ApiError(
          422,
          { code: 'validation_failed', errors: [{ pointer: '/remote/url', code: 'invalid_value', reason: 'url', detail: 'bad' }] },
          null,
        );
      };
      type(control(r.root, 'f-remote-url'), 'nope');
      await settle(r.fixture);
      saveButton(r.root).click();
      await settle(r.fixture);
      expect(control(r.root, 'f-remote-url').getAttribute('aria-invalid')).toBe('true');
      r.root.querySelector<HTMLButtonElement>('[role="alert"] button')!.click();
      expect(document.activeElement).toBe(control(r.root, 'f-remote-url'));
    });

    it('R-UI-021 on the edit form the mirror notice follows the URL typed, not only the stored one', async () => {
      const repo = stored({ url: 'https://registry.npmjs.org/', authMode: 'none', mode: 'pullThrough' });
      const { r } = await open(repo);
      await openSection(r.fixture, r.root, 'Mirror');
      const radio = r.root.querySelector<HTMLInputElement>('input[name="remote-mode"][value="mirror"]')!;
      radio.checked = true;
      radio.dispatchEvent(new Event('change', { bubbles: true }));
      await settle(r.fixture);
      expect(text(r.root.querySelector('#mirror-unbounded')!)).toContain('needs a bound');
      type(control(r.root, 'f-remote-url'), 'https://npm.internal.example/');
      await settle(r.fixture);
      await openSection(r.fixture, r.root, 'Mirror');
      expect(text(r.root.querySelector('#mirror-unbounded')!)).toContain('It is saved with a warning');
    });
  });
});
