import { Router } from '@angular/router';
import { EndpointClientCertificates, EndpointsApi } from '../../api/endpoints-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import {
  CLAMAV_DEFINITIONS_FORMAT,
  FakeEndpointsApi,
  FakeRepositoriesApi,
  GENERIC_FORMAT,
  PACKAGE_FORMAT,
  sampleRule,
} from '../../api/testing/fakes-catalog';
import { addressValues, button, expectAccessible, holdCalls, renderScreen, settle, text, type } from '../../testing/screen';
import { EndpointDetail } from './endpoint-detail';
import { EndpointList } from './endpoint-list';
import { ExposureRuleEditor, PREVIEW_DEBOUNCE_MS } from './exposure-rule-editor';

describe('Endpoint list', () => {
  it('R-EP-017 lists name, base URL, hosts, surface, exposure mode, rule count and pool; an inert name is flagged', async () => {
    const { root } = await renderScreen(EndpointList, {
      setup: (get) => {
        const fake = get(EndpointsApi) as FakeEndpointsApi;
        fake.endpoints = [
          ...fake.endpoints,
          { name: 'old', inert: true, ruleCount: 3, enabledRuleCount: 2, configuration: null },
        ];
      },
    });
    const t = text(root);
    expect(t).toContain('https://packages.example.net');
    expect(t).toContain('ep-customers');
    expect(t).toContain('1 (1)');
    expect(t).toContain('all (rules have no effect)');
    expect(t).toContain('Not configured');
    expect(t).toContain('No longer configured: 3 rules without effect.');
    await expectAccessible(root);
  });

  it('R-EP-017 a failing list shows the error and passes the accessibility check', async () => {
    const { root } = await renderScreen(EndpointList, {
      setup: (get) =>
        ((get(EndpointsApi) as FakeEndpointsApi).list = () =>
          Promise.reject(new ApiError(403, { code: 'forbidden' }, null))),
    });
    expect(text(root)).toContain('You do not have the permission');
    await expectAccessible(root);
  });
});

describe('Endpoint screen', () => {
  it('R-EP-017 R-UI-066 shows the configuration read-only and the rule list with enable switch, repository, a copy button for the client address and a menu', async () => {
    const { root } = await renderScreen(EndpointDetail, { inputs: { endpoint: 'customers' } });
    const t = text(root);
    expect(t).toContain('Read-only: from endpoints of the Helm configuration.');
    expect(t).toContain('releases');
    expect(root.querySelector('input[role="switch"]')).toBeTruthy();
    // An address this endpoint does not serve is a warning glyph named by its sentence; a served one a copy button (Q-UI-331).
    expect(root.querySelector('[role="img"][aria-label="This endpoint does not serve this address."]')).toBeTruthy();
    expect(addressValues(root)).toEqual([]);
    expect(root.querySelector('button[aria-label="Actions for releases"]')).toBeTruthy();
    await expectAccessible(root);
    // Where the endpoint serves the address, the row's copy button carries it in its name and tooltip.
    const served = await renderScreen(EndpointDetail, {
      inputs: { endpoint: 'customers' },
      setup: (get) => {
        const fake = get(EndpointsApi) as FakeEndpointsApi;
        const customers = fake.endpoints.find((e) => e.name === 'customers')!;
        fake.endpoints = fake.endpoints.map((e) =>
          e === customers ? { ...e, configuration: { ...e.configuration!, surface: [...e.configuration!.surface, 'files'] } } : e,
        );
      },
    });
    const copy = served.root.querySelector<HTMLButtonElement>('td.actions quader-copy-button button')!;
    expect(copy.getAttribute('aria-label')).toMatch(/^Copy client address https?:\/\/.*generic-local\/$/);
    expect(copy.getAttribute('title')).toBe(copy.getAttribute('aria-label'));
    expect(served.root.querySelector('[role="img"][aria-label="This endpoint does not serve this address."]')).toBeNull();
  });

  it('R-EP-017 the rule list is the shared data table: rule, repository, packages and paths, versions, pre-releases, enabled, the row actions; versions and pre-releases give way first; the rows stack', async () => {
    const { root } = await renderScreen(EndpointDetail, { inputs: { endpoint: 'customers' } });
    const table = root.querySelector<HTMLElement>('quader-data-table')!;
    expect(table.classList.contains('stack')).toBe(true);
    const heads = [...table.querySelectorAll<HTMLElement>('thead th')];
    expect(heads.map((h) => text(h))).toEqual(['Rule', 'Repository', 'Packages and paths', 'Versions', 'Pre-releases', 'Enabled', 'Actions']);
    expect(heads.map((h) => h.classList.contains('narrow-drop'))).toEqual([false, false, false, true, true, false, false]);
    const row = table.querySelector('tbody tr')!;
    expect([...row.children].map((c) => c.classList.contains('narrow-drop'))).toEqual([false, false, false, true, true, false, false]);
    expect(row.querySelector('th[scope="row"] a')?.getAttribute('href')).toBe('/admin/endpoints/customers/rules/releases');
  });

  it('R-EP-017 the configuration is read-only fields in one column, not a key-value list', async () => {
    const { root } = await renderScreen(EndpointDetail, { inputs: { endpoint: 'customers' } });
    expect(root.querySelector('dl.facts')).toBeNull();
    for (const name of ['baseUrl', 'exposure', 'surface', 'hosts', 'credentials']) {
      expect(root.querySelector<HTMLInputElement>(`input[name="${name}"]`)!.readOnly).toBe(true);
    }
    expect(root.querySelector('section.card')).toBeNull();
    // The surface lists up to five parts: a line of its own, never half of a phone's column beside the exposure (R-UI-085).
    const surface = root.querySelector<HTMLInputElement>('input[name="surface"]')!;
    expect(surface.classList).toContain('field-w-name');
    expect(surface.closest('.row')).toBeNull();
  });

  it('R-EP-017 the configuration names the web interface the page links name, or none', async () => {
    const value = (root: HTMLElement) => root.querySelector<HTMLInputElement>('input[name="uiBaseUrl"]')!.value;
    const { root } = await renderScreen(EndpointDetail, { inputs: { endpoint: 'customers' } });
    expect(value(root)).toBe('https://quader.example.net');
    const sealed = await renderScreen(EndpointDetail, {
      inputs: { endpoint: 'customers' },
      setup: (get) => {
        const fake = get(EndpointsApi) as FakeEndpointsApi;
        fake.endpoints = fake.endpoints.map((e) =>
          e.name === 'customers' ? { ...e, configuration: { ...e.configuration!, uiBaseUrl: null } } : e,
        );
      },
    });
    expect(value(sealed.root)).toBe('None: its answers name no page');
  });

  it('R-EP-017 the configuration names the client certificates the endpoint admits while the answer tells them', async () => {
    const shown = async (clientCertificates?: EndpointClientCertificates | null) => {
      const { root } = await renderScreen(EndpointDetail, {
        inputs: { endpoint: 'customers' },
        setup: (get) => {
          const fake = get(EndpointsApi) as FakeEndpointsApi;
          fake.endpoints = fake.endpoints.map((e) => ({ ...e, configuration: { ...e.configuration!, clientCertificates } }));
        },
      });
      const fields = [...root.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('input[name="clientCertificates"], textarea[name="clientDnsNames"], input[name="revocationList"]')];
      expect(fields.every((f) => f.readOnly)).toBe(true);
      return fields.map((f) => f.value);
    };
    expect(await shown({ required: true, dnsNames: ['*.devices.example.net', 'gate.example.net'], revocationList: true })).toEqual([
      'Required',
      '*.devices.example.net\ngate.example.net',
      'Read',
    ]);
    expect(await shown({ required: false, dnsNames: [], revocationList: false })).toEqual([
      'Checked where one is sent',
      'Every certificate of the configured authorities',
      'None',
    ]);
    expect(await shown(null)).toEqual(['None asked']);
    expect(await shown()).toEqual([]);
  });

  it('R-EP-017 an endpoint in mode "all" shows a banner that its rules have no effect', async () => {
    const { root } = await renderScreen(EndpointDetail, { inputs: { endpoint: 'default' } });
    expect(text(root)).toContain('mode "all"');
    expect(text(root)).toContain('no effect');
    await expectAccessible(root);
  });

  it('R-EP-017 the enable switch sends a one-member merge patch with the ETag of the row', async () => {
    const { root, fixture, get } = await renderScreen(EndpointDetail, {
      inputs: { endpoint: 'customers' },
    });
    const fake = get(EndpointsApi) as FakeEndpointsApi;
    const toggle = root.querySelector<HTMLInputElement>('input[role="switch"]')!;
    toggle.checked = false;
    toggle.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(fixture);
    expect(fake.patched).toEqual([{ name: 'releases', patch: { enabled: false }, etag: '"1"' }]);
    expect(fake.ruleStore[0]?.enabled).toBe(false);
  });

  it('R-EP-017 a toggle that meets a changed rule reloads the table and tells the user', async () => {
    const { root, fixture, get } = await renderScreen(EndpointDetail, {
      inputs: { endpoint: 'customers' },
    });
    const fake = get(EndpointsApi) as FakeEndpointsApi;
    fake.ruleStore[0] = { ...fake.ruleStore[0]!, revision: 5 };
    const toggle = root.querySelector<HTMLInputElement>('input[role="switch"]')!;
    toggle.checked = false;
    toggle.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(fixture);
    expect(fake.ruleStore[0]?.enabled).toBe(true);
    expect(toggle.checked).toBe(true);
  });

  it('R-EP-017 an unknown endpoint shows the not-found error and passes the accessibility check', async () => {
    const { root } = await renderScreen(EndpointDetail, { inputs: { endpoint: 'nope' } });
    expect(text(root)).toContain('does not exist');
    await expectAccessible(root);
  });

  it('R-EP-017 deleting a rule asks first and sends the ETag', async () => {
    const { root, fixture, get } = await renderScreen(EndpointDetail, {
      inputs: { endpoint: 'customers' },
    });
    const fake = get(EndpointsApi) as FakeEndpointsApi;
    root.querySelector<HTMLButtonElement>('button[aria-label="Actions for releases"]')!.click();
    await settle(fixture);
    button(root.ownerDocument.body, 'Delete').click();
    await settle(fixture);
    button(root.ownerDocument.body, 'Delete rule').click();
    await settle(fixture);
    expect(fake.deleted).toEqual(['releases']);
  });

  it('R-EP-017 R-UI-163 a caller without endpoints:write sees no new-rule button, a disabled switch, and no menu of the one entry Edit', async () => {
    const { root } = await renderScreen(EndpointDetail, {
      inputs: { endpoint: 'customers' },
      capabilities: ['endpoints:read'],
    });
    expect(text(root)).not.toContain('New rule');
    expect(root.querySelector<HTMLInputElement>('input[role="switch"]')?.disabled).toBe(true);
    // The rule's address is not served here, so the menu would hold only Edit, which the rule's name already is.
    expect(root.querySelector('[role="img"][aria-label="This endpoint does not serve this address."]')).toBeTruthy();
    expect(root.querySelector('button[aria-label="Actions for releases"]')).toBeNull();
    expect(root.querySelector('th a')?.textContent?.trim()).toBe('releases');
  });
});

describe('Exposure rule editor', () => {
  async function create(setup?: (endpoints: FakeEndpointsApi, repos: FakeRepositoriesApi) => void, loading?: true) {
    const rendered = await renderScreen(ExposureRuleEditor, {
      inputs: { endpoint: 'customers' },
      ...(loading ? { loading } : {}),
      setup: (get) => {
        vi.spyOn(get(Router), 'navigate').mockResolvedValue(true);
        setup?.(get(EndpointsApi) as FakeEndpointsApi, get(RepositoriesApi) as FakeRepositoriesApi);
      },
    });
    return { ...rendered, endpoints: rendered.get(EndpointsApi) as FakeEndpointsApi };
  }

  async function edit(setup?: (endpoints: FakeEndpointsApi, repos: FakeRepositoriesApi) => void) {
    const rendered = await renderScreen(ExposureRuleEditor, {
      inputs: { endpoint: 'customers', name: 'releases' },
      setup: (get) =>
        setup?.(get(EndpointsApi) as FakeEndpointsApi, get(RepositoriesApi) as FakeRepositoriesApi),
    });
    return { ...rendered, endpoints: rendered.get(EndpointsApi) as FakeEndpointsApi };
  }

  it('R-EP-017 deleting a rule is a danger button last on its page, behind Advanced, and asks first', async () => {
    const r = await edit();
    const advanced = [...r.root.querySelectorAll('quader-disclosure')].at(-1)!;
    expect(text(advanced.querySelector('.heading span:not(.material-icons)')!)).toBe('Advanced');
    // Last: after the form and after the preview.
    expect(r.root.querySelector('section.preview')!.compareDocumentPosition(advanced) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(r.root.querySelector('form')!.contains(advanced)).toBe(false);
    const remove = button(advanced, 'Delete rule');
    expect(remove.classList).toContain('btn-danger');
    expect(r.root.querySelector('.danger')).toBeNull();
    remove.click();
    await settle(r.fixture);
    const dialog = r.root.ownerDocument.body.querySelector<HTMLElement>('[role="dialog"]')!;
    expect(text(dialog)).toContain('Delete rule releases?');
    button(dialog, 'Delete rule').click();
    await settle(r.fixture);
    expect(r.endpoints.deleted).toEqual(['releases']);
  });

  it('R-EP-017 creating the rule through the editor stores the document the API takes, with the Idempotency-Key of the page', async () => {
    const r = await create();
    type(r.root.querySelector<HTMLInputElement>('#f-name')!, 'acme-releases');
    type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/generic-local');
    await settle(r.fixture);
    type(r.root.querySelector<HTMLTextAreaElement>('#f-paths-include')!, 'releases/**');
    await settle(r.fixture);
    await expectAccessible(r.root);
    button(r.root, 'Create rule').click();
    button(r.root, 'Create rule').click();
    await settle(r.fixture);

    expect(r.endpoints.created).toHaveLength(1);
    expect(r.endpoints.created[0]?.key).toBeTruthy();
    expect(r.endpoints.created[0]?.rule).toEqual({
      name: 'acme-releases',
      description: '',
      repository: 'web/generic-local',
      enabled: true,
      packages: { include: [], exclude: [] },
      paths: { include: ['releases/**'], exclude: [] },
      versions: { include: [], exclude: [], range: null },
      prereleases: false,
      distTags: { include: [], exclude: [] },
    });
  });

  it('R-EP-017 the preview asks check-exposure 500 ms after the last change with the unsaved draft and the test paths, and lists verdicts with reasons', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await create((endpoints) => {
        endpoints.checkResult = {
          ...(endpoints.checkResult as object),
          paths: [
            { path: 'releases/1.0/app.zip', exposed: true, rule: 'releases', reason: 'exposed' },
            { path: 'internal/x.bin', exposed: false, rule: null, reason: 'path_excluded' },
          ],
        } as never;
      });
      type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/generic-local');
      await settle(r.fixture);
      vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS);
      await settle(r.fixture);
      r.endpoints.checks.length = 0;

      type(
        r.root.querySelector<HTMLTextAreaElement>('#t-paths')!,
        'releases/1.0/app.zip\ninternal/x.bin',
      );
      await settle(r.fixture);
      vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS - 1);
      await settle(r.fixture);
      expect(r.endpoints.checks).toHaveLength(0);
      vi.advanceTimersByTime(1);
      await settle(r.fixture);

      expect(r.endpoints.checks).toHaveLength(1);
      expect(r.endpoints.checks[0]?.paths).toEqual(['releases/1.0/app.zip', 'internal/x.bin']);
      expect(r.endpoints.checks[0]?.rule?.name).toBe('draft');
      const preview = text(r.root);
      expect(preview).toContain('releases/1.0/app.zip');
      expect(preview).toContain('the path is excluded or not included');
      vi.useRealTimers(); // axe schedules its own timers
      await expectAccessible(r.root);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-EP-017 the preview of a draft for a package format sends the package and versions', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await create((endpoints, repos) => {
        repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
        repos.repositories.push({ key: 'npm-local', project: 'web', class: 'local', format: 'npm' });
        endpoints.checkResult = {
          ...(endpoints.checkResult as object),
          package: '@acme/sdk',
          versions: [
            { version: '2.0.0', exposed: true, rule: 'sdk', reason: 'exposed' },
            { version: '1.0.0', exposed: false, rule: null, reason: 'out_of_range' },
          ],
        } as never;
      });
      type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/npm-local');
      await settle(r.fixture);
      type(r.root.querySelector<HTMLInputElement>('#f-versions-range')!, '>=2.0.0');
      type(r.root.querySelector<HTMLInputElement>('#t-package')!, '@acme/sdk');
      await settle(r.fixture);
      vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS);
      await settle(r.fixture);
      const last = r.endpoints.checks.at(-1);
      expect(last?.package).toBe('@acme/sdk');
      expect(last?.rule?.versions?.range).toBe('>=2.0.0');
      expect(text(r.root)).toContain('the version is outside the range');
      expect(r.root.querySelector('#f-paths-include')).toBeNull();
      vi.useRealTimers(); // axe schedules its own timers
      await expectAccessible(r.root);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-EP-016 the preview explains an answer that lists no stored versions, and shows the tags of the package', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await create((endpoints, repos) => {
        repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
        repos.repositories.push({ key: 'npm-virtual', project: 'web', class: 'virtual', format: 'npm' });
        endpoints.checkResult = {
          ...(endpoints.checkResult as object),
          package: '@acme/sdk',
          versions: [],
          distTags: [{ tag: 'latest', version: '2.1.0', visible: false }],
          warnings: ['stored_versions_not_listed'],
        } as never;
      });
      type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/npm-virtual');
      await settle(r.fixture);
      type(r.root.querySelector<HTMLInputElement>('#t-package')!, '@acme/sdk');
      await settle(r.fixture);
      vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS);
      await settle(r.fixture);
      const t = text(r.root);
      expect(t).toContain('cannot list what it stores of the package');
      expect(t).toContain('latest');
      expect(t).toContain('2.1.0');
    } finally {
      vi.useRealTimers();
    }
  });

  for (const [warning, sentence] of [
    ['official_image_only', 'Exposed only as the official image of the Docker Hub member.'],
    ['official_image_hidden', 'Hidden as the official image of the Docker Hub member'],
  ] as const) {
    it(`R-EP-016 the preview says in a sentence for which member the answer holds: ${warning}`, async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await create((endpoints, repos) => {
          repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
          repos.repositories.push({ key: 'containers', project: 'web', class: 'virtual', format: 'npm' });
          endpoints.checkResult = { ...(endpoints.checkResult as object), package: 'postgres', warnings: [warning] } as never;
        });
        type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/containers');
        await settle(r.fixture);
        type(r.root.querySelector<HTMLInputElement>('#t-package')!, 'postgres');
        await settle(r.fixture);
        vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS);
        await settle(r.fixture);
        const t = text(r.root);
        expect(t).toContain(sentence);
        expect(t).not.toContain(warning);
      } finally {
        vi.useRealTimers();
      }
    });
  }

  it('R-EP-017 saving an existing rule shows a diff against the loaded revision, then sends PUT with If-Match', async () => {
    const r = await edit();
    type(r.root.querySelector<HTMLTextAreaElement>('#f-paths-include')!, 'releases/**\nextra/**');
    await settle(r.fixture);
    button(r.root, 'Review and save').click();
    await settle(r.fixture);
    const body = r.root.ownerDocument.body;
    expect(text(body)).toContain('Save changes to rule releases?');
    // The field by the editor's words, not its API member (Q-UI-1210).
    expect(text(body)).toContain('Paths · Include');
    expect(text(body)).not.toContain('paths.include');
    expect(r.endpoints.replaced).toHaveLength(0);
    button(body.querySelector('[role="dialog"]')!, 'Save').click();
    await settle(r.fixture);
    expect(r.endpoints.replaced).toHaveLength(1);
    expect(r.endpoints.replaced[0]?.etag).toBe('"1"');
    expect(r.endpoints.replaced[0]?.rule.paths?.include).toEqual(['releases/**', 'extra/**']);
  });

  it('R-EP-017 and R-UI-042 saving over a rule that changed opens the conflict dialog', async () => {
    const r = await edit((endpoints) => {
      endpoints.beforeReplace = () => {
        endpoints.ruleStore[0] = { ...endpoints.ruleStore[0]!, description: 'Theirs', revision: 2 };
        endpoints.beforeReplace = null;
      };
    });
    type(r.root.querySelector<HTMLInputElement>('#f-description')!, 'Mine');
    await settle(r.fixture);
    button(r.root, 'Review and save').click();
    await settle(r.fixture);
    button(r.root.ownerDocument.body.querySelector('[role="dialog"]')!, 'Save').click();
    await settle(r.fixture);
    const body = r.root.ownerDocument.body;
    expect(text(body)).toContain('Changed by someone else since you opened it');
    button(body, 'Overwrite').click();
    await settle(r.fixture);
    expect(r.endpoints.ruleStore[0]?.description).toBe('Mine');
    expect(r.endpoints.replaced.at(-1)?.etag).toBe('"2"');
  });

  it('R-EP-017 the repository select is held and says so while the repositories load, then offers them', async () => {
    let release!: () => void;
    const r = await create((_, repos) => (release = holdCalls(repos, 'listAll')), true);
    const select = r.root.querySelector<HTMLSelectElement>('#f-repository')!;
    expect(select.disabled).toBe(true);
    expect(select.getAttribute('aria-busy')).toBe('true');
    expect([...select.options].map((o) => text(o))).toEqual(['Loading repositories…']);
    expect(select.classList).toContain('field-w-name');
    release();
    await settle(r.fixture);
    expect(r.root.querySelector('#f-repository')).toBe(select);
    expect(select.disabled).toBe(false);
    expect(select.getAttribute('aria-busy')).toBeNull();
    expect(text(select.options[0]!)).toBe('Choose a repository');
    expect(select.options.length).toBeGreaterThan(1);
  });

  it('R-UI-193 the repository select offers no system repository of upstream, whose clients every endpoint answers 404; a registry of upstream it offers', async () => {
    const r = await create((_, repos) => {
      repos.repositories.push(
        { key: 'docker-hub', project: 'upstream', class: 'remote', format: 'oci' },
        { key: 'scanner-trivy', project: 'upstream', class: 'remote', format: 'oci' },
      );
    });
    const offered = [...r.root.querySelector<HTMLSelectElement>('#f-repository')!.options].map((o) => o.value);
    expect(offered).toContain('upstream/docker-hub');
    expect(offered).not.toContain('upstream/scanner-trivy');
  });

  it('R-EP-012 R-AUTHZ-005 a repository whose packages have no path offers no paths and says why in one line', async () => {
    const r = await create((_, repos) => {
      repos.formatsResult = [GENERIC_FORMAT, CLAMAV_DEFINITIONS_FORMAT];
      repos.repositories.push({ key: 'definitions', project: 'ops', class: 'local', format: 'clamav' });
    });
    type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'ops/definitions');
    await settle(r.fixture);
    expect(r.root.querySelector('#f-paths-include')).toBeNull();
    expect(r.root.querySelector('#f-paths-exclude')).toBeNull();
    expect(text(r.root)).toContain('Paths cannot narrow this repository: its packages have no path of their own. A rule exposes it whole.');
    await expectAccessible(r.root);
  });

  it('R-EP-012 R-AUTHZ-005 a stored rule\'s path patterns on such a repository stay shown, with the refusal at the field', async () => {
    const r = await edit((endpoints, repos) => {
      repos.formatsResult = [GENERIC_FORMAT, CLAMAV_DEFINITIONS_FORMAT];
      repos.repositories.push({ key: 'definitions', project: 'ops', class: 'local', format: 'clamav' });
      endpoints.ruleStore = [sampleRule({ repository: 'ops/definitions', paths: { include: [], exclude: ['daily/**'] } })];
      endpoints.replaceRule = async () => {
        throw new ApiError(
          422,
          {
            code: 'validation_failed',
            errors: [{ pointer: '/paths/exclude/0', code: 'invalid_value', reason: 'pattern', detail: 'The path pattern "daily/**" cannot narrow ops/definitions.', repository: 'ops/definitions' }],
          },
          null,
        );
      };
    });
    const exclude = r.root.querySelector<HTMLTextAreaElement>('#f-paths-exclude')!;
    expect(exclude.value).toBe('daily/**');
    type(r.root.querySelector<HTMLInputElement>('#f-description')!, 'changed');
    await settle(r.fixture);
    button(r.root, 'Review and save').click();
    await settle(r.fixture);
    button(r.root.ownerDocument.body.querySelector('[role="dialog"]')!, 'Save').click();
    await settle(r.fixture);
    expect(text(r.root)).toContain('A path pattern cannot narrow ops/definitions: its packages have no path of their own. A rule exposes it whole, so leave the paths empty.');
  });

  it('R-EP-017 name and repository of a stored rule cannot be edited', async () => {
    const r = await edit();
    expect(r.root.querySelector('input#f-name')).toBeNull();
    expect(r.root.querySelector<HTMLSelectElement>('#f-repository')?.disabled).toBe(true);
  });

  it('R-EP-017 a server field error is shown at its field and in the summary', async () => {
    const r = await create((endpoints, repos) => {
      repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT];
      repos.repositories.push({ key: 'npm-local', project: 'web', class: 'local', format: 'npm' });
      endpoints.createRule = async () => {
        throw new ApiError(
          422,
          {
            code: 'validation_failed',
            errors: [{ pointer: '/versions/range', code: 'invalid_value', reason: 'version_range', detail: 'bad' }],
          },
          null,
        );
      };
    });
    type(r.root.querySelector<HTMLInputElement>('#f-name')!, 'sdk');
    type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/npm-local');
    await settle(r.fixture);
    type(r.root.querySelector<HTMLInputElement>('#f-versions-range')!, '>>');
    await settle(r.fixture);
    button(r.root, 'Create rule').click();
    await settle(r.fixture);
    expect(r.root.querySelector('[role="alert"]')?.textContent).toContain(
      'Some entries are not valid',
    );
    expect(r.root.querySelector('#f-versions-range')?.getAttribute('aria-invalid')).toBe('true');
    expect(text(r.root)).toContain("Correct the version range: it does not follow the format's syntax.");
    await expectAccessible(r.root);
  });

  it('R-EP-017 an endpoint in mode "all" shows the banner on the editor too, once, and names the endpoint with a space', async () => {
    const r = await renderScreen(ExposureRuleEditor, {
      inputs: { endpoint: 'default' },
      setup: (get) => {
        // The stored rule's warnings and the preview's answer say it as well: the page says it once.
        const fake = get(EndpointsApi) as FakeEndpointsApi;
        fake.checkResult = { ...(fake.checkResult as object), mode: 'all', warnings: ['endpoint_not_in_rules_mode'] } as never;
      },
    });
    const t = text(r.root);
    expect(t).toContain('mode "all"');
    expect(t.split('mode "all"').length - 1).toBe(1);
    expect(r.root.querySelectorAll('.banner-warning')).toHaveLength(1);
    expect(t).toContain('on endpoint default');
    await expectAccessible(r.root);
  });

  it('R-EP-017 an exposed package is said to be exposed once, with the rule that exposes it after a space', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await create((endpoints) => {
        endpoints.checkResult = { ...(endpoints.checkResult as object), packageExposed: true, reason: 'exposed', rule: 'releases' } as never;
      });
      type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/generic-local');
      await settle(r.fixture);
      vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS);
      await settle(r.fixture);
      const t = text(r.root);
      expect(t).toContain('The repository or package is exposed (releases)');
      expect(t).not.toContain('exposed(');
      expect(t).not.toContain('(exposed');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-EP-017 an unknown rule shows the not-found error and passes the accessibility check', async () => {
    const r = await renderScreen(ExposureRuleEditor, {
      inputs: { endpoint: 'customers', name: 'missing' },
    });
    expect(text(r.root)).toContain('does not exist');
    await expectAccessible(r.root);
  });

  it('R-EP-017 an invalid name is refused before any request', async () => {
    const r = await create();
    type(r.root.querySelector<HTMLInputElement>('#f-name')!, 'Not Valid');
    type(r.root.querySelector<HTMLSelectElement>('#f-repository')!, 'web/generic-local');
    await settle(r.fixture);
    button(r.root, 'Create rule').click();
    await settle(r.fixture);
    expect(r.endpoints.created).toHaveLength(0);
    expect(text(r.root)).toContain('The name does not match the pattern.');
    expect(sampleRule().name).toBe('releases');
  });
});
