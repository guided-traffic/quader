import { ApiError } from '../../api/problem';
import { UpstreamApi } from '../../api/upstream-api';
import { FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { RepositoriesApi } from '../../api/repositories-api';
import { ANSIBLE_FORMAT, CLAMAV_DEFINITIONS_FORMAT, DEB_FORMAT, FakeRepositoriesApi, NUGET_FORMAT, OCI_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { Location } from '@angular/common';
import { button, buttonByText, expectAccessible, renderScreen, searchList, settle, text, type } from '../../testing/screen';
import { UpstreamRegistries } from './upstream-registries';
import { LIVE_SLOW_MS } from '../../core/live-refresh';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const dialog = (): HTMLElement | null => overlay()?.querySelector('quader-confirm-dialog') ?? null;

async function render(options: { capabilities?: readonly string[]; setup?: (api: FakeUpstreamApi) => void } = {}) {
  const r = await renderScreen(UpstreamRegistries, {
    ...(options.capabilities ? { capabilities: options.capabilities } : {}),
    setup: (get) => {
      (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [ANSIBLE_FORMAT, DEB_FORMAT, PACKAGE_FORMAT, NUGET_FORMAT, OCI_FORMAT, CLAMAV_DEFINITIONS_FORMAT];
      options.setup?.(get(UpstreamApi) as FakeUpstreamApi);
    },
  });
  return { ...r, api: r.get(UpstreamApi) as FakeUpstreamApi };
}

/** The row of a registry, by its display name. */
function row(root: HTMLElement, name: string): HTMLTableRowElement {
  const found = [...root.querySelectorAll<HTMLTableRowElement>('tbody tr')].find((tr) => text(tr.querySelector('th a') ?? tr) === name);
  if (!found) throw new Error(`no row ${name}`);
  return found;
}

describe('Upstream registries (R-UI-187)', () => {
  it('R-UI-187 groups the sixteen registries by format in catalog order and puts scanner-trivy under System repositories, the name of the project\'s page', async () => {
    const { root } = await render();
    // The two counts beside the title name themselves (R-UI-300): the formats with a registry and the registries.
    expect(text(root.querySelector('h1')!)).toBe('Upstream registries');
    expect([...root.querySelectorAll('.page-header-counts .badge')].map((b) => b.textContent)).toEqual(['5\u00a0formats', '16\u00a0central registries']);
    const groups = [...root.querySelectorAll('tr.group-row .format-name > span')].map((name) => text(name));
    expect(groups).toEqual(['Ansible Galaxy', 'Debian (APT)', 'npm', 'NuGet', 'OCI (Docker)']);
    const oci = [...root.querySelectorAll('tbody tr')];
    const at = oci.findIndex((tr) => text(tr).endsWith('OCI (Docker)'));
    expect(oci.slice(at + 1, at + 5).map((tr) => text(tr.querySelector('th a')!))).toEqual(['Docker Hub', 'Quay', 'GitHub (ghcr.io)', 'GitLab']);
    expect(text(row(root, 'Docker Hub').querySelector('th')!)).toContain('upstream/docker-hub');
    const system = root.querySelector('#upstream-system')!;
    expect(text(system)).toBe('System repositories');
    expect(text(row(root, 'Image scanning database (Trivy)'))).toContain('In use by the image scanning');
    expect(row(root, 'Image scanning database (Trivy)').querySelector('[role="switch"], select')).toBeNull();
    // R-REPO-075: clamav stands below it the same way, with the malware scan's words, and the table's one switch (Q-UI-903).
    const systemRows = [...root.querySelectorAll('tbody tr')].map((tr) => text(tr.querySelector('th a') ?? tr));
    expect(systemRows.slice(-2)).toEqual(['Image scanning database (Trivy)', 'ClamAV definitions']);
    expect(text(row(root, 'ClamAV definitions'))).toContain('upstream/clamav');
    expect(text(row(root, 'ClamAV definitions'))).toContain('In use by the malware scan');
    expect(text(row(root, 'ClamAV definitions'))).toContain('Private');
    expect(row(root, 'ClamAV definitions').querySelector('select')).toBeNull();
    expect(row(root, 'ClamAV definitions').querySelector('[role="switch"]')!.getAttribute('aria-label')).toBe('ClamAV definition updates');
    // R-UI-020: the system rows, which no format's head names, lead with their format's icon; a registry's row under its head does not.
    const mark = (name: string) => row(root, name).querySelector('th quader-format-mark [role="img"]')?.getAttribute('aria-label');
    expect(mark('Image scanning database (Trivy)')).toBe('OCI (Docker)');
    expect(mark('ClamAV definitions')).toBe('ClamAV definitions');
    expect(row(root, 'Docker Hub').querySelector('quader-format-mark')).toBeNull();
    await expectAccessible(root);
  });

  it('R-UI-187 R-UI-002 the help of Clients says what the column means; each row says in its cell, in words, what holds for it', async () => {
    const { root } = await render();
    const help = [...root.querySelectorAll<HTMLElement>('.help-sign')].find((b) => b.getAttribute('aria-label') === 'About the column Clients')!;
    // The help is the description the tooltip gives its button.
    const described = (help.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '');
    expect(described).toEqual(['Whether the repository answers clients.']);
    expect(text(root.querySelector('.system-hint')!)).toBe('Repositories Quader reads for its own work, which decides their state.');
    const clients = (name: string): HTMLElement => row(root, name).querySelector<HTMLElement>('td.clients-cell')!;
    expect(text(clients('Image scanning database (Trivy)'))).toBe('Not offered: Quader alone reads it.');
    const sentence = clients('ClamAV definitions').querySelector('.secondary')!;
    expect(text(sentence)).toBe('Serves the definitions to your ClamAV installations.');
    expect(clients('ClamAV definitions').querySelector('[role="switch"]')!.getAttribute('aria-describedby')).toBe(sentence.id);
  });

  it('R-UI-187 switching ClamAV definition updates on asks with the address and Public, sends PUT …/clamav/clients, and shows the level', async () => {
    const { fixture, root, api } = await render();
    const toggle = row(root, 'ClamAV definitions').querySelector<HTMLButtonElement>('[role="switch"]')!;
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    toggle.click();
    await settle(fixture);
    expect(text(dialog()!)).toContain('Offer the ClamAV definitions to your ClamAV installations?');
    expect(text(dialog()!)).toContain('They update from https://quader.example.com/api/clamav/upstream/clamav.');
    buttonByText(dialog()!, 'Switch on').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'clients', key: 'clamav', body: { enabled: true, level: 'public' } });
    expect(row(root, 'ClamAV definitions').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    expect(text(row(root, 'ClamAV definitions'))).toContain('Public');
    // An auditor reads the word, no switch.
    const auditor = await render({ capabilities: ['repositories:read-config'] });
    expect(row(auditor.root, 'ClamAV definitions').querySelector('[role="switch"]')).toBeNull();
    expect(text(row(auditor.root, 'ClamAV definitions'))).toContain('Off');
  });

  it('R-UI-187 an auditor sees the words, no switch, no select and no header actions', async () => {
    const { root } = await render({ capabilities: ['repositories:read-config', 'settings:read', 'audit:read'] });
    expect(root.querySelector('[role="switch"]')).toBeNull();
    expect(root.querySelector('select')).toBeNull();
    expect(root.querySelector('quader-page-header button')).toBeNull();
    expect(text(row(root, 'Docker Hub'))).toContain('Off');
    expect(text(row(root, 'Docker Hub'))).toContain('Internal');
  });

  it('R-UI-187 switching Docker Hub on sends its state at once and says so; switching off npmjs, which a virtual repository lists, asks first', async () => {
    const { fixture, root, api } = await render({
      setup: (a) => a.set('npmjs', { state: 'active', listedBy: 3, listedByProjects: 2, listedByNames: ['ops/npm-all', 'web/npm-all', 'web/npm-build'] }),
    });
    row(root, 'Docker Hub').querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(dialog()).toBeNull();
    expect(api.calls).toContainEqual({ op: 'state', key: 'docker-hub', body: { state: 'on' } });
    expect(row(root, 'Docker Hub').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');

    row(root, 'npm public registry').querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(text(dialog()!)).toContain('3 virtual repositories in 2 projects list it.');
    expect(api.calls.some((c) => c.key === 'npmjs')).toBe(false);
    buttonByText(dialog()!, 'Switch off').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'state', key: 'npmjs', body: { state: 'off' } });
    // The owner, 2026-12-03: the switch says it is off, no pill beside it; the status column says what off means for those three.
    const npm = row(root, 'npm public registry');
    expect(npm.querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('false');
    expect(npm.querySelector('.badge')).toBeNull();
    expect(text(npm)).not.toContain('Switched off');
    expect(npm.querySelector('td.status-cell [data-testid="status-off-listed"]')).not.toBeNull();
  });

  it('R-UI-187 R-REPO-062 Switch all on names the registries that are off but one under its provider\'s terms and the archives of old releases and sends switch-on-all; with nothing it can switch on it is disabled and says why', async () => {
    const { fixture, root, api } = await render({ setup: (a) => a.set('galaxy', { state: 'active' }) });
    button(root, 'Switch all on').click();
    await settle(fixture);
    const asked = dialog()!;
    expect(text(asked)).toContain('Switch on 12 registries?');
    expect(text(asked)).toContain('Each is Internal once it is on');
    const names = [...asked.querySelectorAll('li')].map((li) => text(li));
    expect(names).toHaveLength(12);
    expect(names).toContain('Docker Hub');
    expect(names).not.toContain('Ansible Galaxy');
    // The server leaves a registry under its provider's terms off: it is switched on alone, with their confirmation.
    expect(names).not.toContain('Chocolatey community');
    // So it does the archives of old releases, which their rows name as such first.
    expect(names.filter((n) => n.includes('old releases'))).toEqual([]);
    buttonByText(asked, 'Switch all on').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'switch-on-all' });
    expect(button(root, 'Switch all on').disabled).toBe(true);
    expect(text(root)).toContain("The registries that are off carry their provider's terms or hold old releases: each is switched on in its row.");
    expect(button(root, 'Switch all on').getAttribute('aria-describedby')).toBe('upstream-all-on');
  });

  it('R-UI-187 switching on an archive of old releases in its row says first that they get no security updates; Cancel leaves it off', async () => {
    const { fixture, root, api } = await render();
    for (const name of ['Debian archive (old releases)', 'Ubuntu old releases']) {
      const state = () => row(root, name).querySelector<HTMLButtonElement>('[role="switch"]')!;
      for (const answer of ['Cancel', 'Switch on']) {
        expect(state().getAttribute('aria-checked')).toBe('false');
        api.calls.length = 0;
        state().click();
        await settle(fixture);
        expect(text(dialog()!)).toContain(`Switch on ${name}?`);
        expect(text(dialog()!)).toContain('Releases that no longer get security updates.');
        expect(api.calls.filter((c) => c.op === 'state')).toEqual([]);
        buttonByText(dialog()!, answer).click();
        await settle(fixture);
      }
      expect(state().getAttribute('aria-checked')).toBe('true');
    }
  });

  it('R-UI-187 with every registry on, Switch all on is disabled and says so', async () => {
    const { root } = await render({ setup: (a) => (a.items = a.items.map((i) => (i.kind === 'preset' ? { ...i, state: 'active' as const } : i))) });
    expect(button(root, 'Switch all on').disabled).toBe(true);
    expect(text(root)).toContain('Every registry is on.');
  });

  it('R-REPO-048 switching on a registry that serves names of local packages says the registry answers for every name beside the local packages; Switch on sends their confirmation', async () => {
    const confirmation = 'c'.repeat(64);
    const { fixture, root, api } = await render({
      setup: (a) => (a.shadowing = { shadowed: ['@acme/widget', 'lodash'], unchecked: ['flaky'], confirmation }),
    });
    row(root, 'npm public registry').querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    const asked = overlay().querySelector<HTMLElement>('[data-testid="shadowing-dialog"]')!;
    // The registry answers for the names, beside the local packages: the dialog says so, not that a local package replaces them.
    expect(text(overlay().querySelector('h2')!)).toBe('Switch on npm public registry beside local packages?');
    expect(text(asked)).toContain('After switching on, npm public registry answers for these names in every virtual repository that lists it');
    expect(text(asked)).toContain('2 names served from upstream as well');
    expect(text(asked)).not.toContain('a local package answers');
    expect([...asked.querySelectorAll('[data-testid="shadowing-shadowed"] li')].map((li) => text(li))).toEqual(['@acme/widget', 'lodash']);
    expect([...asked.querySelectorAll('[data-testid="shadowing-unchecked"] li')].map((li) => text(li))).toEqual(['flaky']);
    expect(row(root, 'npm public registry').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('false');
    buttonByText(overlay(), 'Switch on').click();
    await settle(fixture);
    expect(api.calls.filter((c) => c.op === 'state')).toEqual([
      { op: 'state', key: 'npmjs', body: { state: 'on' } },
      { op: 'state', key: 'npmjs', body: { state: 'on' }, confirmShadowing: confirmation },
    ]);
    expect(row(root, 'npm public registry').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
  });

  it('R-REPO-048 Cancel leaves the registry off and sends nothing more; Switch all on asks the same way and sends the confirmation', async () => {
    const confirmation = 'd'.repeat(64);
    const { fixture, root, api } = await render({ setup: (a) => (a.shadowing = { shadowed: ['lodash'], unchecked: [], confirmation }) });
    row(root, 'npm public registry').querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    buttonByText(overlay(), 'Cancel').click();
    await settle(fixture);
    expect(api.calls.filter((c) => c.op === 'state')).toHaveLength(1);
    expect(row(root, 'npm public registry').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('false');

    button(root, 'Switch all on').click();
    await settle(fixture);
    buttonByText(dialog()!, 'Switch all on').click();
    await settle(fixture);
    expect(text(overlay().querySelector('[data-testid="shadowing-shadowed"]')!)).toBe('lodash');
    expect(text(overlay().querySelector('quader-shadowing-dialog h2')!)).toBe('Switch on the registries beside local packages?');
    buttonByText(overlay(), 'Switch on').click();
    await settle(fixture);
    expect(api.calls.filter((c) => c.op === 'switch-on-all')).toEqual([{ op: 'switch-on-all' }, { op: 'switch-on-all', confirmShadowing: confirmation }]);
    expect(text(root)).toContain("The registries that are off carry their provider's terms or hold old releases: each is switched on in its row.");
  });

  it('R-UI-187 choosing Public in a row asks with the owner sentence before it is sent', async () => {
    const { fixture, root, api } = await render();
    type(row(root, 'Quay').querySelector('select')!, 'public');
    await settle(fixture);
    expect(text(dialog()!)).toContain('Public: anyone on the internet can pull through this installation');
    buttonByText(dialog()!, 'Make public').click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'visibility', key: 'quay', body: { level: 'public' } });
  });

  it('R-UI-187 a refusal of a level stands at the row select, and a retired registry has no switch', async () => {
    const { fixture, root, api } = await render({ setup: (a) => a.set('ubuntu-ports', { state: 'retired' }) });
    expect(row(root, 'Ubuntu ports').querySelector('[role="switch"]')).toBeNull();
    expect(text(row(root, 'Ubuntu ports'))).toContain('No longer offered');
    api.failure = new ApiError(409, { code: 'public_not_allowed', detail: 'The installation admits no request without a credential.' }, 'rid');
    type(row(root, 'Quay').querySelector('select')!, 'public');
    await settle(fixture);
    buttonByText(dialog()!, 'Make public').click();
    await settle(fixture);
    const select = row(root, 'Quay').querySelector('select')!;
    expect(select.value).toBe('internal');
    expect(select.getAttribute('aria-invalid')).toBe('true');
    expect(text(row(root, 'Quay'))).toContain('The Helm configuration admits no request without a credential (endpoints.default.auth.anonymous), so nothing can be public.');
  });

  it('R-UI-187 the filter writes its text into the address as every list does, and filters the rows', async () => {
    const { fixture, root, get } = await render();
    await searchList(fixture, root, 'zzz');
    expect(text(root)).toContain('No registry matches.');
    expect(get(Location).path()).toContain('q=zzz');
  });
});

const bastion = { name: 'artifacts', addresses: ['https://pkgs.example.com'], disabled: false };

/** Every case of the column Status (the owner, 2026-12-03), one row each. */
function statusCases(a: FakeUpstreamApi): void {
  a.set('docker-hub', { state: 'active', bastions: [bastion], storedFiles: 40, storedBytes: 9_000_000, listedBy: 2, listedByNames: ['web/oci-all', 'ops/oci-all'] });
  a.set('quay', { state: 'switched-off' });
  a.set('npmjs', {
    state: 'switched-off',
    listedBy: 5,
    listedByProjects: 3,
    listedByNames: ['ops/npm-all', 'web/npm-all', 'web/npm-build'],
  });
  a.set('nuget-org', { state: 'switched-off', storedFiles: 12, storedBytes: 1_610_612_736 });
  a.set('debian', { state: 'switched-off', listedBy: 1, listedByProjects: 1, listedByNames: ['web/apt-all'], storedFiles: 1, storedBytes: 2048 });
  a.set('ghcr', { listedBy: 1, listedByProjects: 1, listedByNames: ['web/oci-all'] });
  a.set('gitlab', { state: 'active', listedBy: 1, listedByProjects: 1, listedByNames: ['web/oci-all'] });
}

describe('Upstream registries: the column Status (R-UI-187)', () => {
  const symbols = (root: HTMLElement, name: string): string[] =>
    [...row(root, name).querySelectorAll<HTMLElement>('td.status-cell [role="img"], td.status-cell a[data-testid]')].map((s) => s.getAttribute('aria-label') ?? '');

  it('R-UI-187 every column but Registry stands at the end, the switch alone says the state and no pill widens its column', async () => {
    const { root } = await render({ setup: statusCases });
    const heads = [...root.querySelectorAll<HTMLElement>('quader-data-table.registries thead th')];
    expect(heads.map((th) => text(th).replace(/info$/, ''))).toEqual(['Registry', 'On', 'Visibility', 'Status', 'Virtual', 'Size', 'Actions']);
    expect(heads.map((th) => th.classList.contains('end') || th.classList.contains('num'))).toEqual([false, true, true, true, true, true, false]);
    for (const name of ['Quay', 'npm public registry', 'nuget.org']) {
      expect(row(root, name).querySelector('td.state-cell .badge')).toBeNull();
      // The cell holds the switch alone, as the cell of a registry never switched on does.
      expect(text(row(root, name).querySelector('td.state-cell')!)).toBe(text(row(root, 'Ubuntu').querySelector('td.state-cell')!));
    }
    expect(text(root)).not.toContain('Switched off');
    // The Bastion's tower left the level's cell for the column Status.
    expect(row(root, 'Docker Hub').querySelector('td.level-cell [data-testid="distribution-mark"]')).toBeNull();
    await expectAccessible(root);
  });

  it('R-UI-187 each symbol shows exactly in its case: the Bastion, off and listed, off with a cache; an off registry nothing lists shows none', async () => {
    const { root } = await render({ setup: statusCases });
    // On, distributed through a Bastion, listed and holding a cache: only the tower, since it is on.
    expect(symbols(root, 'Docker Hub')).toEqual(['Also distributed through the Bastion artifacts (pkgs.example.com)']);
    // Off, listed by nothing, holding nothing: the dash of a cell without a value (R-UI-146).
    expect(symbols(root, 'Quay')).toEqual([]);
    expect(row(root, 'Quay').querySelector('td.status-cell > quader-no-value')).not.toBeNull();
    // Off and listed: the first three names and the rest counted.
    expect(symbols(root, 'npm public registry')).toEqual([
      'Off: the 5\u00a0virtual repositories that list it get nothing from it until it is on: ops/npm-all, web/npm-all, web/npm-build and 2\u00a0more.',
    ]);
    // Off with a cache: how much it takes.
    expect(symbols(root, 'nuget.org')).toEqual([
      "Off, and its cache still holds 12\u00a0files of 1.5\u00a0GiB. They take storage and can be deleted on the registry's page; switched on, the registry serves them again.",
    ]);
    // Both, one virtual repository and one file.
    expect(symbols(root, 'Debian')).toEqual([
      'Off: the virtual repository web/apt-all lists it and gets nothing from it until it is on.',
      "Off, and its cache still holds 1\u00a0file of 2.0\u00a0KiB. It takes storage and can be deleted on the registry's page; switched on, the registry serves it again.",
    ]);
    // Never switched on and listed: the same hint; on and listed: none.
    expect(symbols(root, 'GitHub (ghcr.io)')).toEqual(['Off: the virtual repository web/oci-all lists it and gets nothing from it until it is on.']);
    expect(symbols(root, 'GitLab')).toEqual([]);
  });

  it('R-UI-187 a symbol explains itself on hover and on focus, and the column help says what the column means for every row', async () => {
    const { fixture, root } = await render({ setup: statusCases });
    const off = row(root, 'npm public registry').querySelector<HTMLElement>('[data-testid="status-off-listed"]')!;
    expect(off.getAttribute('tabindex')).toBe('0');
    off.dispatchEvent(new Event('mouseenter'));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')?.textContent).toContain('get nothing from it until it is on');
    off.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')).toBeNull();
    const stored = row(root, 'nuget.org').querySelector<HTMLElement>('[data-testid="status-off-stored"]')!;
    stored.dispatchEvent(new Event('focus'));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')?.textContent).toContain('12\u00a0files of 1.5\u00a0GiB');
    const help = [...root.querySelectorAll<HTMLElement>('.help-sign')].find((b) => b.getAttribute('aria-label') === 'About the column Status')!;
    const described = (help.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '');
    expect(described).toEqual([
      'Symbols that explain themselves on hover: the Bastions that distribute the registry; virtual repositories that get nothing from it while it is off; cached artifacts it still holds while it is off.',
    ]);
  });

  it("R-UI-187 the cache's symbol leads a writer to the registry's line Cache, and stays a symbol for a reader", async () => {
    const writer = await render({ setup: statusCases });
    const link = row(writer.root, 'nuget.org').querySelector<HTMLAnchorElement>('a[data-testid="status-off-stored"]')!;
    expect(link.getAttribute('href')).toBe('/admin/upstream/nuget-org#cache');
    expect(link.getAttribute('aria-label')).toContain("can be deleted on the registry's page");
    await expectAccessible(writer.root);
    const reader = await render({ capabilities: ['settings:read'], setup: statusCases });
    expect(row(reader.root, 'nuget.org').querySelector('a[data-testid="status-off-stored"]')).toBeNull();
    expect(row(reader.root, 'nuget.org').querySelector('[role="img"][data-testid="status-off-stored"]')).not.toBeNull();
  });

  it('R-UI-187 R-STOR-049 the column Size shows the gross size each registry\'s cache holds, on or off, the exact bytes its title', async () => {
    const { root } = await render({ setup: statusCases });
    const heads = [...root.querySelectorAll<HTMLElement>('quader-data-table.registries thead th')].map((th) => text(th).replace(/info$/, ''));
    const sizeOf = (name: string): HTMLElement => row(root, name).querySelectorAll<HTMLElement>('th, td')[heads.indexOf('Size')]!;
    // On with a cache, off with a cache, off and empty: the figure of storedBytes in the form of every list of repositories.
    expect(text(sizeOf('Docker Hub'))).toBe('8.6 MiB');
    expect(sizeOf('Docker Hub').getAttribute('title')).toBe('9,000,000\u00a0B');
    expect(text(sizeOf('nuget.org'))).toBe('1.5 GiB');
    expect(sizeOf('nuget.org').classList.contains('num')).toBe(true);
    expect(text(sizeOf('Quay'))).toBe('0 B');
    // The size of the symbol's sentence and of the column are one figure.
    expect(symbols(root, 'nuget.org')[0]).toContain('of 1.5\u00a0GiB');
    const help = [...root.querySelectorAll<HTMLElement>('.help-sign')].find((b) => b.getAttribute('aria-label') === 'About the column Size')!;
    const described = (help.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '');
    expect(described).toEqual(["The gross size of what the registry's cache holds: every file in full, also where the store keeps one copy for several."]);
  });

  it('R-UI-213 the list reads again by itself: a registry another administrator switched off shows its hint without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { fixture, root, api } = await render();
      expect(symbols(root, 'Quay')).toEqual([]);
      api.set('quay', { state: 'switched-off', storedFiles: 3, storedBytes: 3072 });
      vi.advanceTimersByTime(LIVE_SLOW_MS);
      await settle(fixture);
      expect(row(root, 'Quay').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('false');
      expect(symbols(root, 'Quay')).toHaveLength(1);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("Upstream registries: the mark of a provider's terms (R-REPO-062)", () => {
  const terms = { url: 'https://www.anaconda.com/legal/terms/terms-of-service', note: 'anaconda', version: '2025-07-15' } as const;

  it("R-REPO-062 a registry whose provider attaches terms has their mark on its name's line, in the row and in the card; another has none", async () => {
    const { root } = await render({ setup: (api) => (api.items = api.items.map((i) => (i.key === 'quay' ? { ...i, terms } : i))) });
    const inRow = row(root, 'Quay').querySelector<HTMLAnchorElement>('th [data-testid="provider-terms"]')!;
    // Right after the name's link, before the key's line: the name's line, no line of its own.
    expect(inRow.closest('quader-provider-terms')!.previousElementSibling!.matches('a')).toBe(true);
    expect(text(inRow.closest('quader-provider-terms')!.previousElementSibling!)).toBe('Quay');
    expect(inRow.getAttribute('href')).toBe(terms.url);
    expect(inRow.getAttribute('aria-label')).toBe("Anaconda's terms of service");
    const inCard = [...root.querySelectorAll<HTMLElement>('li.registry-card .card-title')].find((t) => t.querySelector('a')?.textContent?.trim() === 'Quay')!;
    expect(inCard.querySelector('[data-testid="provider-terms"]')!.getAttribute('href')).toBe(terms.url);
    expect(row(root, 'Docker Hub').querySelector('[data-testid="provider-terms"]')).toBeNull();
    // Quay's in its row and its card, and Chocolatey's, the fake catalog's preset with terms, in both.
    expect(root.querySelectorAll('[data-testid="provider-terms"]')).toHaveLength(4);
    await expectAccessible(root);
  });
});


describe('Upstream registries: the cards where the table would stack (R-UI-187)', () => {
  /** The card of a registry, by its display name. */
  const card = (root: HTMLElement, name: string): HTMLElement => {
    const found = [...root.querySelectorAll<HTMLElement>('li.registry-card')].find((li) => text(li.querySelector('.card-title > a')!) === name);
    if (!found) throw new Error(`no card ${name}`);
    return found;
  };
  const status = (root: HTMLElement, name: string): string[] =>
    [...card(root, name).querySelectorAll<HTMLElement>('.card-status > .status-line')].map((l) => text(l).replace(/^(link_off|inventory_2)/, ''));

  it('R-UI-187 each format is a list of cards labelled by its head, which says how many are on; a card names its registry by the link to its page and has no Details', async () => {
    const { root } = await render({ setup: statusCases });
    const lists = [...root.querySelectorAll<HTMLElement>('.registry-cards ul.cards[role="list"]')];
    const heads = lists.map((ul) => text(document.getElementById(ul.getAttribute('aria-labelledby')!)!));
    expect(heads).toEqual(['Ansible Galaxy0 of 1 on', 'Debian (APT)0 of 7 on', 'npm0 of 1 on', 'NuGet0 of 3 on', 'OCI (Docker)2 of 4 on']);
    const oci = lists[4]!;
    expect([...oci.querySelectorAll(':scope > li .card-title > a')].map((a) => text(a))).toEqual(['Docker Hub', 'Quay', 'GitHub (ghcr.io)', 'GitLab']);
    const docker = card(root, 'Docker Hub');
    expect(docker.querySelector('.card-title > a')!.getAttribute('href')).toBe(row(root, 'Docker Hub').querySelector('th a')!.getAttribute('href'));
    expect(text(docker.querySelector('.card-name > .secondary')!)).toBe('upstream/docker-hub');
    expect(text(docker)).not.toContain('Details');
    expect(docker.querySelector('.btn')).toBeNull();
    // The tab order of a card: the name, the switch, the level's select.
    const stops = [...docker.querySelectorAll<HTMLElement>('a[href], button, select')].slice(0, 3);
    expect(stops.map((e) => e.getAttribute('aria-label') ?? text(e))).toEqual(['Docker Hub', 'Switch on Docker Hub', 'Visibility of Docker Hub']);
    // The size at the end of the level's line, which says what it is with the exact bytes (R-UI-300): a card has no column header.
    const size = docker.querySelector<HTMLElement>('.card-level > .card-size .figure')!;
    expect(text(size)).toBe('8.6 MiB');
    expect(document.getElementById(size.getAttribute('aria-describedby')!)?.textContent).toBe('The cache holds 8.6\u00a0MiB (9,000,000\u00a0B)');
    await expectAccessible(root);
  });

  it('R-UI-187 the status of a card is a line of words for each case of the column Status, and none where nothing applies', async () => {
    const { root } = await render({ setup: statusCases });
    // On, distributed through a Bastion, listed twice: the tower and the virtual repositories that list it.
    expect(card(root, 'Docker Hub').querySelector('.card-status [data-testid="distribution-mark"]')!.getAttribute('aria-label')).toBe(
      'Also distributed through the Bastion artifacts (pkgs.example.com)',
    );
    expect(status(root, 'Docker Hub')).toEqual(['In 2 virtual repositories']);
    expect(status(root, 'GitLab')).toEqual(['In 1 virtual repository']);
    // Off, listed by nothing, holding nothing: no status line.
    expect(card(root, 'Quay').querySelector('.card-status')).toBeNull();
    // Off and listed, in the warn colour with the symbol of the table.
    const npm = card(root, 'npm public registry').querySelector<HTMLElement>('[data-testid="card-off-listed"]')!;
    expect(npm.classList.contains('off-listed')).toBe(true);
    expect(text(npm)).toBe('link_off5 virtual repositories get nothing while it is off');
    expect(status(root, 'GitHub (ghcr.io)')).toEqual(['1 virtual repository gets nothing while it is off']);
    // Off with a cache: the cache's symbol and the size, for a writer the link to the line Cache.
    expect(status(root, 'nuget.org')).toEqual(['Off, but its cache still holds 1.5 GiB']);
    expect(card(root, 'nuget.org').querySelector('[data-testid="card-off-stored"] a')!.getAttribute('href')).toBe('/admin/upstream/nuget-org#cache');
    expect(status(root, 'Debian')).toEqual(['1 virtual repository gets nothing while it is off', 'Off, but its cache still holds 2.0 KiB']);
  });

  it('R-UI-187 a card switches and sets the level as the row does, and both forms show the answer', async () => {
    const { fixture, root, api } = await render({ setup: (a) => a.set('quay', { state: 'active', visibility: 'private' }) });
    // A private registry that is on says so under its key.
    expect(text(card(root, 'Quay').querySelector('.card-name')!)).toContain("Only administrators and the principals a global policy names read it; teams' virtual repositories skip it.");
    card(root, 'Docker Hub').querySelector<HTMLButtonElement>('[role="switch"]')!.click();
    await settle(fixture);
    expect(api.calls).toContainEqual({ op: 'state', key: 'docker-hub', body: { state: 'on' } });
    expect(card(root, 'Docker Hub').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    expect(row(root, 'Docker Hub').querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    // The head's count follows: Docker Hub and Quay of the four are on.
    expect(text(card(root, 'Docker Hub').closest('section')!.querySelector('h2')!)).toContain('2 of 4 on');
    // A refusal of a level stands at the card's select, under its own id.
    api.failure = new ApiError(409, { code: 'public_not_allowed', detail: 'The installation admits no request without a credential.' }, 'rid');
    type(card(root, 'GitLab').querySelector('select')!, 'public');
    await settle(fixture);
    buttonByText(dialog()!, 'Make public').click();
    await settle(fixture);
    const select = card(root, 'GitLab').querySelector('select')!;
    expect(select.value).toBe('internal');
    const error = document.getElementById(select.getAttribute('aria-describedby')!)!;
    expect(text(error)).toBe('The Helm configuration admits no request without a credential (endpoints.default.auth.anonymous), so nothing can be public.');
    expect(card(root, 'GitLab').contains(error)).toBe(true);
  });

  it('R-UI-187 a reader sees the words in a card, no control, and the cache as words; a retired registry shows its word in place of the switch', async () => {
    const reader = await render({ capabilities: ['repositories:read-config', 'settings:read'], setup: statusCases });
    const docker = card(reader.root, 'Docker Hub');
    expect(docker.querySelector('[role="switch"], select')).toBeNull();
    expect(text(docker.querySelector('.card-head > .word')!)).toBe('On');
    expect(text(docker.querySelector('.card-level > .level-word')!)).toContain('Internal');
    expect(card(reader.root, 'nuget.org').querySelector('[data-testid="card-off-stored"] a')).toBeNull();
    const writer = await render({ setup: (a) => a.set('ubuntu-ports', { state: 'retired', listedBy: 2, listedByNames: ['ops/apt-all', 'web/apt-all'] }) });
    const retired = card(writer.root, 'Ubuntu ports');
    expect(retired.querySelector('[role="switch"], select')).toBeNull();
    expect(text(retired.querySelector('.card-head > .word')!)).toBe('No longer offered');
    expect(status(writer.root, 'Ubuntu ports')).toEqual(['2 virtual repositories still list it and get nothing']);
  });
});
