import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { PackageSummary, PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { ANSIBLE_FORMAT, FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeClientSetupReads, FakePackagesApi, NPM_REPOSITORIES, ociFixture } from '../../api/testing/fakes-packages';
import { ClientSetupReads } from '../../api/package-reads';
import { BrowserStorage } from '../../core/storage';
import { spokenText } from '../../testing/axe';
import {
  applyFilters,
  button,
  chipTexts,
  expectAccessible,
  filterDrawer,
  openFilters,
  searchList,
  inProject,
  renderScreen,
  settle,
  text,
  type,
} from '../../testing/screen';
import { PackageList } from './package-list';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';

type Opened = Awaited<ReturnType<typeof open>>;

const API = '/api';
const NUGET ={ ...PACKAGE_FORMAT, name: 'nuget', displayName: 'NuGet', protocolBasePath: API + '/nuget/{project}/{key}/' };

async function open(
  inputs: Record<string, unknown> = {},
  setup?: (packages: FakePackagesApi, repositories: FakeRepositoriesApi) => void,
) {
  new BrowserStorage().clear('local');
  const r = await renderScreen(PackageList, inProject({
    inputs,
    setup: (get) => {
      const repositories = get(RepositoriesApi) as FakeRepositoriesApi;
      repositories.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, NUGET];
      repositories.repositories = [...repositories.repositories, ...NPM_REPOSITORIES];
      setup?.(get(PackagesApi) as FakePackagesApi, repositories);
    },
  }));
  return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
}

const rows = (r: Opened) => [...r.root.querySelectorAll('tbody tr')];
/** The link of a row's package: the last link of its name, whose namespace is a link of its own (R-UI-220). */
const packageLink = (row: Element) => row.querySelector<HTMLAnchorElement>('th quader-package-name a:last-of-type')!;
/** The name a row's package link says: the whole name, also where its namespace is a link of its own. */
const nameOf = (row: Element) => packageLink(row).getAttribute('aria-label') ?? text(packageLink(row));
const names = (r: Opened) => rows(r).map((row) => nameOf(row));
/** Opens the menu of a saved view and chooses an entry (R-UI-163). */
async function chooseFor(r: Opened, view: string, entry: string): Promise<void> {
  r.root.querySelector<HTMLButtonElement>(`.plain-list button[aria-label="Actions for ${view}"]`)!.click();
  await settle(r.fixture);
  const item = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === entry);
  if (!item) throw new Error(`no menu entry ${entry}`);
  item.click();
  await settle(r.fixture);
}

const navigateSpy = () => vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

function many(n: number): PackageSummary[] {
  return Array.from({ length: n }, (_, i) => ({
    id: `pkg_${String(i).padStart(4, '0')}`,
    format: 'npm',
    name: `pkg-${String(i).padStart(3, '0')}`,
    description: null,
    latestVersion: '1.0.0',
    keywords: [],
    repositories: ['web/npm-local'],
    createdAt: '2026-10-01T00:00:00.000Z',
    updatedAt: '2026-10-01T00:00:00.000Z',
    versionCount: 1,
    downloadCount: 0,
  }));
}

describe('Packages list', () => {
  it('R-UI-269 every row offers its latest version\'s command with its format\'s verb, read when its panel opens', async () => {
    const r = await open({}, (fake) => ociFixture(fake));
    document.body.appendChild(r.root);
    const setup = r.get(ClientSetupReads) as FakeClientSetupReads;
    const menu = (name: string) => rows(r).find((row) => nameOf(row) === name)!.querySelector<HTMLButtonElement>('td.actions quader-client-command-menu button')!;
    expect(spokenText(menu('@team-a/ui'))).toBe('1.4.0: Install');
    expect(spokenText(menu('team/app'))).toBe('1.2.0: Pull');
    expect(setup.calls).toEqual([]);
    menu('team/app').click();
    await settle(r.fixture);
    const panel = document.getElementById(menu('team/app').getAttribute('aria-controls')!)!;
    expect([...panel.querySelectorAll('[role="tab"]')].map((t) => text(t))).toEqual(['Docker', 'Podman']);
    expect(setup.calls.map((c) => `${c.repository} ${c.query.client} ${c.query.version}`)).toEqual(['web/oci-local docker 1.2.0', 'web/oci-local podman 1.2.0']);
    menu('team/app').click();
    await settle(r.fixture);
    r.root.remove();
  });

  it('R-UI-006 lists the packages by name with the format after it and the description under it, the latest version with its time under it, and has no serious violation', async () => {
    const r = await open();
    expect(r.root.querySelector('h1')?.textContent).toBe('Packages');
    const headers = [...r.root.querySelectorAll('thead th')].map((th) => text(th.querySelector('.th-sort, .th-inner > span:first-child') ?? th));
    // What a reader chooses by (Q-UI-314); the counts and the first publication are on the package's page.
    // The words of the repository page's package table (Q-UI-432): Latest, not Latest version. No columns Format and Updated: the
    // format stands after the name, the time under the version (the owner's "Paketliste bei 1024 px: Option e").
    expect(headers).toEqual([expect.stringContaining('Package'), expect.stringContaining('Latest'), 'Actions']);
    expect(names(r)).toHaveLength(3);
    const ui = rows(r).find((row) => text(row).includes('@team-a/ui'))!;
    const cells = [...ui.children].map((c) => text(c));
    expect(nameOf(ui)).toBe('@team-a/ui');
    // The scope links to its page in the project, the rest to the package (R-UI-220).
    expect(ui.querySelector('th [data-testid="namespace-link"]')?.getAttribute('href')).toBe('/projects/web/packages/-/namespaces/npm/@team-a');
    expect(text(ui.querySelector('th .secondary')!)).toBe('Shared UI components');
    expect(text(ui.querySelector('th .name-line quader-format-word')!)).toBe('npm');
    expect(text(ui.children[1]!.querySelector('.latest-version')!)).toBe('1.4.0');
    expect(cells).toHaveLength(3);
    expect(ui.querySelector('.ellipsis')).toBeNull();
    // The time under the version is relative, with the absolute time in the element's datetime and title (R-UI-006).
    const updated = ui.children[1]!.querySelector('.latest-when time')!;
    expect(updated.getAttribute('datetime')).toBe('2026-10-20T09:12:44.512Z');
    expect(updated.getAttribute('title')).toContain('2026');
    expect(text(updated)).not.toBe('');
    expect(text(updated)).not.toContain('2026');
    await expectAccessible(r.root);
  });

  it('R-UI-006 every row is a link to the package page; a scoped name keeps its slash as a path separator', async () => {
    const r = await open();
    const link = rows(r)
      .map((row) => packageLink(row))
      .find((a) => (a.getAttribute('aria-label') ?? a.textContent) === '@team-a/ui')!;
    expect(link.getAttribute('href')).toBe('/projects/web/packages/npm/@team-a/ui');
  });

  it('R-UI-220 a role read through a remote is one link to its key: its display name names no namespace (R-ANS-056)', async () => {
    const r = await open({}, (fake, repositories) => {
      repositories.formatsResult = [...repositories.formatsResult, ANSIBLE_FORMAT];
      fake.packages = [{ ...many(1)[0]!, name: 'geerlingguy.pip', key: 'role/16', format: 'ansible', repositories: ['web/galaxy-remote'] }];
    });
    const row = rows(r)[0]!;
    expect(row.querySelector('[data-testid="namespace-link"]')).toBeNull();
    expect(text(packageLink(row))).toBe('geerlingguy.pip');
    expect(packageLink(row).getAttribute('href')).toBe('/projects/web/packages/ansible/role/16');
  });

  it('R-UI-006 a format is shown as icon and text, never as icon alone: the owner logo or Quader own icon, and the name said once', async () => {
    const r = await open();
    const typeOf = (name: string) =>
      rows(r).find((row) => nameOf(row) === name)!.querySelector('th quader-format-word')!;
    const nuget = typeOf('Contoso.Logging');
    expect(nuget.querySelector('quader-format-icon img')?.getAttribute('src')).toBe('formats/nuget/nuget.svg');
    expect(nuget.querySelector('quader-format-icon img')?.getAttribute('alt')).toBe('');
    expect(spokenText(nuget)).toBe('NuGet');
    const npm = typeOf('left-pad');
    expect(npm.querySelector('quader-format-icon img')).toBeNull();
    expect(npm.querySelector('quader-format-icon svg.custom')?.getAttribute('aria-hidden')).toBe('true');
    expect(spokenText(npm)).toBe('npm');
  });

  it('R-UI-006 the sort is the one the API offers: the package and Latest, by its time, are sortable, the others carry a help text instead', async () => {
    const r = await open();
    // The button's label without its arrow's glyph name.
    const sortable = [...r.root.querySelectorAll('thead th[aria-sort] .th-sort')].map((b) =>
      text(b).replace(b.querySelector('.th-arrow')!.textContent!, '').trim(),
    );
    expect(sortable).toEqual(['Package', 'Latest']);
    // Latest's help says that it sorts by the time under the version.
    const latest = [...r.root.querySelectorAll('thead th')].find((th) => text(th).includes('Latest'))!;
    expect(latest.querySelector('quader-help')).not.toBeNull();
    expect(r.root.querySelector('th[aria-sort="ascending"]')?.textContent).toContain('Package');
    expect(r.fake.listFilters.at(-1)?.sort).toBe('name');
  });

  it('R-UI-006 R-API-029 a column header asks the server for the sort: clicking Package again sorts descending, Latest starts ascending by time', async () => {
    const r = await open();
    const navigate = navigateSpy();
    r.root.querySelector<HTMLButtonElement>('thead th:nth-child(1) .th-sort')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: '-name' }, queryParamsHandling: 'merge' });
    r.root.querySelector<HTMLButtonElement>('thead th:nth-child(2) .th-sort')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: 'updatedAt' }, queryParamsHandling: 'merge' });
  });

  it('R-UI-006 the sort in the URL reaches the API, restarts the list and marks the column', async () => {
    const r = await open({ sort: '-updatedAt' });
    expect(r.fake.listFilters.at(-1)?.sort).toBe('-updatedAt');
    expect(names(r)[0]).toBe('Contoso.Logging');
    expect(r.root.querySelector('th[aria-sort="descending"]')?.textContent).toContain('Latest');
    const unknown = await open({ sort: 'downloads' });
    expect(unknown.fake.listFilters.at(-1)?.sort).toBe('name');
  });

  it('R-UI-094 the column of grades sorts the project\'s packages on the server: the sort in the URL reaches the API, the header asks for it', async () => {
    const grades = [sampleGrade('A', { low: 2 }), sampleGrade('E', { critical: 7 }), sampleGrade('C', { high: 1 })];
    const r = await open({ sort: '-grade' }, (packages) => {
      packages.packages = packages.packages.map((p, i) => ({ ...p, vulnerabilityGrade: grades[i % grades.length] }));
    });
    // Q-UI-373: the server sorts the whole list by the stored grade, paged like every other sort; the browser keeps its order.
    expect(r.fake.listFilters.at(-1)?.sort).toBe('-grade');
    expect(r.root.querySelector('th[aria-sort="descending"]')?.textContent).toContain('Vulnerabilities');
    const letters = rows(r).map((row) => text(row.querySelector('quader-grade-shield .letter')!));
    expect(letters[0]).toBe('E');
    const navigate = navigateSpy();
    r.root.querySelector<HTMLButtonElement>('th[aria-sort="descending"] .th-sort')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: 'grade' }, queryParamsHandling: 'merge' });
  });

  it('R-UI-006 R-UI-100 R-UI-101 the head searches by name or description; the drawer offers package type, repository, keyword and created', async () => {
    const r = await open();
    expect(r.root.querySelector('.list-search input')?.getAttribute('aria-label')).toBe('Filter packages');
    const drawer = await openFilters(r.fixture, r.root);
    const legends = [...drawer.querySelectorAll('fieldset > legend')].map((c) => text(c));
    expect(legends).toEqual(['Package type', 'Repository', 'Keyword', 'State', 'Created']);
    await expectAccessible(drawer);
    await expectAccessible(r.root);
  });

  it('R-UI-100 the search field sends the text to the query', async () => {
    const r = await open();
    const navigate = navigateSpy();
    await searchList(r.fixture, r.root, ' logging ');
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { q: 'logging' }, queryParamsHandling: 'merge' });
  });

  it('R-UI-006 choosing a type and applying sends all staged values to the query at once', async () => {
    const r = await open();
    const navigate = navigateSpy();
    const drawer = await openFilters(r.fixture, r.root);
    const check = [...drawer.querySelectorAll<HTMLInputElement>('quader-filter-category input[type="checkbox"]')].find(
      (i) => text(i.parentElement!) === 'NuGet',
    )!;
    check.checked = true;
    check.dispatchEvent(new Event('change', { bubbles: true }));
    type(drawer.querySelector<HTMLInputElement>('input[aria-label="Keyword"]')!, 'log');
    await settle(r.fixture);
    await applyFilters(r.fixture);
    expect(navigate).toHaveBeenLastCalledWith([], {
      queryParams: { format: ['nuget'], repository: [], keyword: 'log', namespace: null, signed: null, deprecated: null, period: null, from: null, to: null },
      queryParamsHandling: 'merge',
    });
  });

  it('R-API-085 the drawer filters the packages whose latest version is deprecated; the row marks it; the chip removes it', async () => {
    const r = await open({}, (fake) => {
      fake.packages = fake.packages.map((p) => (p.name === 'left-pad' ? { ...p, deprecation: { scope: 'version', message: 'Use padStart.' } } : p));
    });
    const row = [...r.root.querySelectorAll('tbody tr')].find((tr) => text(tr).includes('left-pad'))!;
    expect(row.querySelector('[data-testid="deprecated-mark"]')?.getAttribute('title')).toBe('Use padStart.');
    const navigate = navigateSpy();
    const drawer = await openFilters(r.fixture, r.root);
    const check = [...drawer.querySelectorAll<HTMLInputElement>('quader-filter-category input[type="checkbox"]')].find(
      (i) => text(i.parentElement!) === 'Deprecated only',
    )!;
    check.checked = true;
    check.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(r.fixture);
    await applyFilters(r.fixture);
    expect(navigate).toHaveBeenLastCalledWith([], {
      queryParams: { format: [], repository: [], keyword: null, namespace: null, signed: null, deprecated: 'true', period: null, from: null, to: null },
      queryParamsHandling: 'merge',
    });
    const filtered = await open({ deprecated: 'true' }, (fake) => {
      fake.packages = fake.packages.map((p) => (p.name === 'left-pad' ? { ...p, deprecation: { scope: 'version' } } : p));
    });
    expect(filtered.fake.listFilters.at(-1)?.deprecated).toBe(true);
    expect(names(filtered)).toEqual(['left-pad']);
    expect(chipTexts(filtered.root)).toEqual(['State: Deprecated']);
  });

  it("R-COMPOSER-025 a list says each format's word: an abandoned Composer package Abandoned beside a deprecated npm package's Deprecated", async () => {
    const r = await open({}, (fake) => {
      const pad = fake.packages.find((p) => p.name === 'left-pad')!;
      fake.packages = [
        ...fake.packages.map((p) => (p === pad ? { ...p, deprecation: { scope: 'version' as const } } : p)),
        { ...pad, id: 'pkg_01JBQ7COMPOSR', format: 'composer', name: 'acme/billing', repositories: ['web/composer-local'], deprecation: { scope: 'package' as const } },
      ];
    });
    const word = (name: string): string | undefined =>
      [...r.root.querySelectorAll('tbody tr')].find((tr) => text(tr).includes(name))?.querySelector('[data-testid="deprecated-mark"]')?.textContent?.trim();
    expect(word('acme/billing')).toMatch(/Abandoned$/);
    expect(word('left-pad')).toMatch(/Deprecated$/);
  });

  it('R-API-086 the list "Used by" leads to asks for the packages that depend on a name; its chip goes with the package type', async () => {
    const r = await open({ format: 'npm', dependsOn: '@team-a/ui' });
    expect(r.fake.listFilters.at(-1)?.dependsOn).toBe('@team-a/ui');
    expect(chipTexts(r.root)).toEqual(['Package type: npm', 'Depends on: @team-a/ui']);
    const navigate = navigateSpy();
    r.root.querySelector<HTMLButtonElement>('.chip button')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { format: null, dependsOn: null }, queryParamsHandling: 'merge' });
    // Without exactly one package type a name means nothing: the filter is not asked.
    const loose = await open({ dependsOn: 'left-pad' });
    expect(loose.fake.listFilters.at(-1)?.dependsOn).toBeUndefined();
  });

  it('R-UI-006 acceptance: with format=nuget the list shows one row; the filter is a chip beside Filters, the drawer stays closed', async () => {
    const r = await open({ format: 'nuget' });
    expect(names(r)).toEqual(['Contoso.Logging']);
    expect(r.fake.listFilters.at(-1)?.format).toEqual(['nuget']);
    expect(chipTexts(r.root)).toEqual(['Package type: NuGet']);
    expect(filterDrawer()).toBeNull();
  });

  it('R-UI-006 several formats and repositories repeat the parameter (OR within a field)', async () => {
    const r = await open({ format: ['npm', 'nuget'], repository: ['web/npm-remote', 'web/nuget-local'] });
    const sent = r.fake.listFilters.at(-1)!;
    expect(sent.format).toEqual(['npm', 'nuget']);
    expect(sent.repository).toEqual(['web/npm-remote', 'web/nuget-local']);
    expect(names(r).sort()).toEqual(['Contoso.Logging', 'left-pad']);
  });

  it('R-UI-006 every applied filter is a removable chip with an accessible name; removing one changes only that filter', async () => {
    const r = await open({ format: ['npm', 'nuget'], q: 'team', keyword: 'ui' });
    // The search text is the field's, not a chip (Q-UI-421).
    expect(chipTexts(r.root)).toEqual(['Package type: npm', 'Package type: NuGet', 'Keyword: ui']);
    expect(r.root.querySelector<HTMLInputElement>('.list-search input')?.value).toBe('team');
    const navigate = navigateSpy();
    expect(r.root.querySelector('.chip button')?.getAttribute('aria-label')).toBe('Remove the filter Package type: npm');
    r.root.querySelector<HTMLButtonElement>('.chip button')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { format: ['nuget'] }, queryParamsHandling: 'merge' });
    const last = [...r.root.querySelectorAll<HTMLButtonElement>('.chip button')].at(-1)!;
    last.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { keyword: null }, queryParamsHandling: 'merge' });
    await expectAccessible(r.root);
  });

  it('R-UI-046 changing a filter asks the router for the new URL, and the one API request follows from the URL', async () => {
    const r = await open({ format: ['npm', 'nuget'] });
    const navigate = navigateSpy();
    const before = r.fake.listFilters.length;
    r.root.querySelector<HTMLButtonElement>('.chip button')!.click();
    await settle(r.fixture);
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { format: ['nuget'] }, queryParamsHandling: 'merge' });
    expect(r.fake.listFilters.length).toBe(before);
    r.fixture.componentRef.setInput('format', ['nuget']);
    await settle(r.fixture);
    expect(r.fake.listFilters.length).toBe(before + 1);
    expect(r.fake.listFilters.at(-1)?.format).toEqual(['nuget']);
  });

  it('R-UI-006 the text filter and the keyword reach the server; the screen filters nothing itself', async () => {
    const r = await open({ q: 'team', keyword: 'components' });
    const sent = r.fake.listFilters.at(-1)!;
    expect(sent.q).toBe('team');
    expect(sent.keyword).toBe('components');
    expect(names(r)).toEqual(['@team-a/ui']);
  });

  it('R-UI-006 the created period: last 7, 30 or 90 days becomes createdFrom; a custom period includes its end day', async () => {
    const week = await open({ period: '7' });
    const from = Date.parse(week.fake.listFilters.at(-1)!.createdFrom!);
    expect(Date.now() - from).toBeGreaterThan(6.9 * 86_400_000);
    expect(Date.now() - from).toBeLessThan(7.1 * 86_400_000);
    expect(week.fake.listFilters.at(-1)?.createdTo).toBeUndefined();
    expect(chipTexts(week.root)).toEqual(['Created: Last 7 days']);

    const custom = await open({ period: 'custom', from: '2026-09-01', to: '2026-09-30' });
    const sent = custom.fake.listFilters.at(-1)!;
    expect(sent.createdFrom).toBe('2026-09-01T00:00:00.000Z');
    expect(sent.createdTo).toBe('2026-10-01T00:00:00.000Z');
    expect(names(custom)).toEqual(['@team-a/ui']);
  });

  it('R-UI-006 an empty installation offers the client setup; a filter without a match offers to clear the filters', async () => {
    const empty = await open({}, (fake) => (fake.packages = []));
    expect(text(empty.root)).toContain('No package has been published yet.');
    const setup = [...empty.root.querySelectorAll('a')].find((a) => text(a).includes('Set up a client to publish the first package'));
    expect(setup?.getAttribute('href')).toBe('/guides');

    const none = await open({ q: 'no-such-package' });
    expect(text(none.root)).toContain('No package matches the filters.');
    const navigate = navigateSpy();
    button(none.root, 'Clear all filters').click();
    expect(navigate).toHaveBeenLastCalledWith([], {
      queryParams: {
        format: null, repository: null, q: null, keyword: null, namespace: null, signed: null, deprecated: null, dependsOn: null, period: null, from: null, to: null,
      },
      queryParamsHandling: 'merge',
    });
    await expectAccessible(none.root);
  });

  it('R-UI-006 "Load more" continues the list with an explicit button, not by scrolling', async () => {
    const r = await open({}, (fake) => (fake.packages = many(60)));
    expect(rows(r)).toHaveLength(50);
    button(r.root, 'Load more').click();
    await settle(r.fixture);
    expect(rows(r)).toHaveLength(60);
    expect(r.root.textContent).not.toContain('Load more');
  });

  it('R-UI-006 a failing list shows the error with a retry', async () => {
    const r = await open({}, (fake) => (fake.listError = new ApiError(503, { code: 'unavailable' }, null)));
    expect(text(r.root.querySelector('[role="alert"]')!)).toContain('temporarily unavailable');
    expect(rows(r)).toHaveLength(0);
    button(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(rows(r)).toHaveLength(3);
  });

  describe('recently viewed and saved views', () => {
    it('R-UI-006 offers three views of the list: all, recently viewed and saved views', async () => {
      const r = await open();
      const links = [...r.root.querySelectorAll('nav.tab-nav a')];
      expect(links.map((a) => text(a))).toEqual(['All packages', 'Recently opened', 'Saved views']);
      expect(links[0]?.getAttribute('aria-current')).toBe('page');
      await expectAccessible(r.root);
    });

    it('R-UI-006 "Recently opened" lists the packages opened, newest first, as links', async () => {
      const r = await open({ tab: 'recent' });
      expect(text(r.root)).toContain('You have not opened a package yet.');
      const memory = (await import('./package-memory')).PackageMemory;
      const m = r.get(memory);
      m.addRecent({ format: 'npm', name: 'left-pad' });
      m.addRecent({ format: 'npm', name: '@team-a/ui' });
      m.addRecent({ format: 'nuget', name: 'Contoso.Logging' });
      await settle(r.fixture);
      const items = [...r.root.querySelectorAll('.plain-list a')];
      expect(items.map((a) => a.getAttribute('href'))).toEqual([
        '/projects/web/packages/nuget/Contoso.Logging',
        '/projects/web/packages/npm/@team-a/ui',
        '/projects/web/packages/npm/left-pad',
      ]);
      // The type in front of each link is the same icon as the table's (Q-UI-225), with the format's name said once.
      const types = [...r.root.querySelectorAll('.plain-list .type-cell')];
      expect(types[0]?.querySelector('img')?.getAttribute('src')).toBe('formats/nuget/nuget.svg');
      expect(types.map((t) => spokenText(t))).toEqual(['NuGet', 'npm', 'npm']);
      expect(r.root.querySelector('nav.tab-nav a[aria-current="page"]')?.textContent).toContain('Recently opened');
      await expectAccessible(r.root);
    });

    it('R-UI-006 R-UI-163 saves the current filters and sort under a name, renames, sets a default and deletes a view from its menu', async () => {
      const r = await open({ tab: 'views', format: 'npm', sort: '-updatedAt' });
      const memory = r.get((await import('./package-memory')).PackageMemory);
      type(r.root.querySelector<HTMLInputElement>('.save-view input')!, 'Recent npm');
      await settle(r.fixture);
      button(r.root, 'Save the current filters and sort').click();
      await settle(r.fixture);
      expect(memory.views()).toHaveLength(1);
      expect(memory.views()[0]).toMatchObject({ name: 'Recent npm', query: { format: 'npm', sort: '-updatedAt' } });
      const view = r.root.querySelector('.plain-list a')!;
      expect(view.getAttribute('href')).toBe('/projects/web/packages?format=npm&sort=-updatedAt');

      // The view's three actions are its menu (R-UI-163).
      expect(r.root.querySelectorAll('.plain-list li .btn:not(.btn-icon)')).toHaveLength(0);
      await chooseFor(r, 'Recent npm', 'Rename');
      const field = r.root.querySelector<HTMLInputElement>('.plain-list input')!;
      type(field, 'Newest npm');
      await settle(r.fixture);
      button(r.root, 'Save name').click();
      await settle(r.fixture);
      expect(memory.views()[0]?.name).toBe('Newest npm');

      await chooseFor(r, 'Newest npm', 'Make default');
      expect(memory.defaultView()?.name).toBe('Newest npm');
      expect(text(r.root)).toContain('Default');
      await chooseFor(r, 'Newest npm', 'Remove default');
      expect(memory.defaultView()).toBeNull();

      await chooseFor(r, 'Newest npm', 'Delete');
      expect(memory.views()).toEqual([]);
      expect(text(r.root)).toContain('You have no saved views.');
    });

    it('R-UI-006 at most eight views: the save button is disabled and says why', async () => {
      const r = await open({ tab: 'views' });
      const memory = r.get((await import('./package-memory')).PackageMemory);
      for (let i = 0; i < 8; i++) memory.saveView(`view ${i}`, {});
      type(r.root.querySelector<HTMLInputElement>('.save-view input')!, 'ninth');
      await settle(r.fixture);
      expect(button(r.root, 'Save the current filters and sort').disabled).toBe(true);
      expect(text(r.root)).toContain('at most 8 saved views');
    });

    it('R-UI-006 a list opened without a query lands on the default saved view once', async () => {
      new BrowserStorage().set(
        'local',
        'quader.packages.alice.web',
        JSON.stringify({ recent: [], views: [{ id: 'v1', name: 'NuGet only', query: { format: 'nuget' } }], defaultView: 'v1' }),
      );
      let navigate: ReturnType<typeof navigateSpy> | undefined;
      await renderScreen(PackageList, inProject({
        setup: (get) => {
          navigate = vi.spyOn(get(Router), 'navigate').mockResolvedValue(true);
        },
      }));
      expect(navigate).toHaveBeenCalledWith([], { queryParams: { format: 'nuget' }, replaceUrl: true });
      expect(navigate).toHaveBeenCalledTimes(1);
    });

    it('R-UI-006 acceptance: with browser storage blocked the page works and the two storage tabs are hidden', async () => {
      const spy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new DOMException('blocked', 'SecurityError');
      });
      try {
        const r = await renderScreen(PackageList, inProject());
        expect(r.root.querySelector('nav.tab-nav')).toBeNull();
        expect(rows({ root: r.root } as Opened)).toHaveLength(3);
        const forced = await renderScreen(PackageList, inProject({ inputs: { tab: 'views' } }));
        expect(forced.root.querySelector('.save-view')).toBeNull();
        expect(rows({ root: forced.root } as Opened)).toHaveLength(3);
      } finally {
        spy.mockRestore();
      }
    });
  });
});
