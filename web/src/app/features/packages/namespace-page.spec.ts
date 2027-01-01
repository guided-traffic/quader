import { describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { PackageSummary, PackagesApi } from '../../api/packages-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { ANSIBLE_FORMAT, FakeRepositoriesApi, OCI_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { NamespacePage } from './namespace-page';
import { isNamespace, nameParts, namespaceCommands, namespacesOf } from '../../views/packages/namespaces';
import { allNamespacesMatcher, namespaceMatcher } from './packages.routes';
import { OwnershipApi } from '../../api/ownership-api';
import { FakeOwnershipApi, effective, holder, packageOwner } from '../../api/testing/fakes-ownership';
import { UrlSegment, UrlSegmentGroup, Route } from '@angular/router';

const pkg = (format: string, name: string, extra: Partial<PackageSummary> = {}): PackageSummary => ({
  id: `pkg_${name.replace(/[^a-z0-9]/g, '')}`,
  format,
  name,
  description: `About ${name}`,
  latestVersion: '1.0.0',
  keywords: [],
  repositories: ['platform/collections'],
  createdAt: '2026-11-01T00:00:00.000Z',
  updatedAt: '2026-11-20T00:00:00.000Z',
  versionCount: 1,
  downloadCount: 0,
  ...extra,
});

async function open(inputs: Record<string, unknown>, setup?: (fake: FakePackagesApi) => void) {
  const r = await renderScreen(NamespacePage, {
    inputs,
    setup: (get) => {
      (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [ANSIBLE_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
      const fake = get(PackagesApi) as FakePackagesApi;
      fake.packages = [
        pkg('ansible', 'acme.tools', { keywords: ['linux'], signature: 'verified_public' }),
        pkg('ansible', 'acme.net'),
        pkg('ansible', 'other.docker'),
        pkg('oci', 'team/app/web', { repositories: ['platform/images'] }),
      ];
      setup?.(fake);
    },
  });
  await settle(r.fixture);
  return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
}

describe('The namespaces of a name (R-UI-220)', () => {
  const ansible = ANSIBLE_FORMAT.namespaces!;
  const npm = PACKAGE_FORMAT.namespaces!;
  const oci = OCI_FORMAT.namespaces!;

  it('R-UI-220 finds the namespace of a collection, the scope of an npm package and every path prefix of an image', () => {
    expect(namespacesOf(ansible, 'acme.tools')).toEqual(['acme']);
    expect(namespacesOf(npm, '@acme/ui')).toEqual(['@acme']);
    expect(namespacesOf(npm, 'left-pad')).toEqual([]);
    expect(namespacesOf(oci, 'team/app/web')).toEqual(['team', 'team/app']);
    expect(nameParts(oci, 'team/app/web')).toEqual([
      { text: 'team', namespace: 'team' },
      { text: 'app', namespace: 'team/app' },
      { text: 'web', namespace: null },
    ]);
    expect(nameParts(null, 'Contoso.Logging')).toEqual([{ text: 'Contoso.Logging', namespace: null }]);
    expect([isNamespace(ansible, 'acme'), isNamespace(ansible, 'acme.tools'), isNamespace(npm, 'acme'), isNamespace(oci, 'team//app')]).toEqual([
      true,
      false,
      false,
      false,
    ]);
    expect(namespaceCommands('platform', 'oci', 'team/app')).toEqual(['/projects', 'platform', 'packages', '-', 'namespaces', 'oci', 'team', 'app']);
    expect(namespaceCommands(null, 'npm', '@acme')).toEqual(['/namespaces', 'npm', '@acme']);
  });
});

describe('The addresses of a name (R-UI-220)', () => {
  const segs = (...p: string[]) => p.map((x) => new UrlSegment(x, {}));
  const params = (m: ReturnType<typeof namespaceMatcher>) => m && { format: m.posParams!['format']!.path, name: m.posParams!['name']!.path };
  const group = new UrlSegmentGroup([], {});
  const route: Route = {};

  it('R-UI-220 the address in a project and the address across projects name the format and the whole name', () => {
    expect(params(namespaceMatcher(segs('-', 'namespaces', 'oci', 'team', 'app'), group, route))).toEqual({ format: 'oci', name: 'team/app' });
    expect(params(allNamespacesMatcher(segs('oci', 'team', 'app'), group, route))).toEqual({ format: 'oci', name: 'team/app' });
    expect(namespaceMatcher(segs('npm', '@acme', 'ui'), group, route)).toBeNull();
    expect(allNamespacesMatcher(segs('ansible'), group, route)).toBeNull();
  });
});

describe('The page of a name (R-UI-220)', () => {
  it('R-ANS-061 R-UI-220 an Ansible namespace offers Upload collection with the repositories of its scope the reader may publish into', async () => {
    const page = async (inputs: Record<string, unknown>, deploy: (repository: string) => boolean, served = true) => {
      const r = await renderScreen(NamespacePage, {
        inputs,
        setup: (get) => {
          const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
          const repo = (project: string, key: string, cls: 'local' | 'remote' | 'virtual') => ({ key, project, class: cls, format: 'ansible', description: '', disabled: false });
          catalog.repositories = [...catalog.repositories, repo('platform', 'collections', 'local'), repo('platform', 'galaxy', 'remote'), repo('web', 'ansible-local', 'local')];
          catalog.formatsResult = [{ ...ANSIBLE_FORMAT, screenUpload: { served, hosts: served ? [] : ['clients.example.com'] } }, OCI_FORMAT];
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'deploy' || deploy(c.repository ?? '');
        },
      });
      await settle(r.fixture);
      return r;
    };
    const inProject = await page({ project: 'platform', format: 'ansible', name: 'acme' }, () => true);
    const act = inProject.root.querySelector<HTMLButtonElement>('[data-testid="namespace-upload"]')!;
    expect(text(act)).toContain('Upload collection');
    act.click();
    await settle(inProject.fixture);
    expect(text(document.querySelector('quader-ansible-upload-dialog .target')!)).toBe('platform/collections');
    // Across every project, the repositories of each project the reader may publish into.
    const everywhere = await page({ format: 'ansible', name: 'acme' }, () => true);
    everywhere.root.querySelector<HTMLButtonElement>('[data-testid="namespace-upload"]')!.click();
    await settle(everywhere.fixture);
    expect([...document.querySelectorAll<HTMLOptionElement>('quader-ansible-upload-dialog select option')].map((o) => o.value)).toEqual([
      'platform/collections',
      'web/ansible-local',
    ]);
    // A reader who may publish nowhere, and a name of another format, have none.
    expect((await page({ project: 'platform', format: 'ansible', name: 'acme' }, () => false)).root.querySelector('[data-testid="namespace-upload"]')).toBeNull();
    expect((await page({ project: 'platform', format: 'oci', name: 'team' }, () => true)).root.querySelector('[data-testid="namespace-upload"]')).toBeNull();
    // On a host that takes no publish, a sentence names the one that does (Q-EP-25990), for a reader who may publish.
    const elsewhere = await page({ project: 'platform', format: 'ansible', name: 'acme' }, () => true, false);
    expect(elsewhere.root.querySelector('[data-testid="namespace-upload"]')).toBeNull();
    expect(text(elsewhere.root.querySelector('[data-testid="upload-elsewhere"]')!)).toBe('This host takes no uploads. Publish with a client through clients.example.com.');
    expect((await page({ project: 'platform', format: 'ansible', name: 'acme' }, () => false, false)).root.querySelector('[data-testid="upload-elsewhere"]')).toBeNull();
  });

  it('R-UI-220 lists the packages of a namespace in the project with their tags and badge; a reader of the packages sees no publishing', async () => {
    const r = await open({ project: 'platform', format: 'ansible', name: 'acme' });
    expect(text(r.root.querySelector('h1')!)).toBe('Namespace acme');
    expect(r.fake.listFilters.at(-1)).toEqual({ project: 'platform', format: ['ansible'], namespace: 'acme', sort: 'name', include: ['vulnerabilities'] });
    const names = [...r.root.querySelectorAll('tbody tr th quader-package-name a:last-of-type')].map((a) => a.getAttribute('aria-label'));
    expect(names).toEqual(['acme.net', 'acme.tools']);
    const tools = r.root.querySelectorAll('tbody tr')[1]!;
    expect(tools.querySelector('[data-testid="signature-badge"]')?.getAttribute('data-state')).toBe('verified_public');
    // The chip of every list, a version's Details' too: the package list filtered by the format and the keyword (R-UI-221).
    expect(tools.querySelector('.tag')?.getAttribute('href')).toBe('/projects/platform/packages?format=ansible&keyword=linux');
    expect(r.root.querySelector('[data-testid="namespace-publishing"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="namespace-every-project"]')?.getAttribute('href')).toBe('/namespaces/ansible/acme');
    await expectAccessible(r.root);
  });

  it('R-UI-094 R-UI-220 the column of grades sorts the namespace\'s packages on the server, from the address and from its header', async () => {
    const r = await open({ project: 'platform', format: 'ansible', name: 'acme', sort: '-grade' }, (fake) => {
      fake.packages = fake.packages.map((p) =>
        p.name === 'acme.net' ? { ...p, vulnerabilityGrade: sampleGrade('E', { critical: 7 }) } : { ...p, vulnerabilityGrade: sampleGrade('A', { low: 1 }) },
      );
    });
    // Q-UI-373: the server's sort by the stored grade over the whole list, the reader's row filter applied.
    expect(r.fake.listFilters.at(-1)).toEqual({ project: 'platform', format: ['ansible'], namespace: 'acme', sort: '-grade', include: ['vulnerabilities'] });
    const names = [...r.root.querySelectorAll('tbody tr th quader-package-name a:last-of-type')].map((a) => a.getAttribute('aria-label'));
    expect(names).toEqual(['acme.net', 'acme.tools']);
    expect(r.root.querySelector('th[aria-sort="descending"]')?.textContent).toContain('Vulnerabilities');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    r.root.querySelector<HTMLButtonElement>('thead th:nth-child(1) .th-sort')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: 'name' }, queryParamsHandling: 'merge', replaceUrl: true });
    const unknown = await open({ project: 'platform', format: 'ansible', name: 'acme', sort: 'downloads' });
    expect(unknown.fake.listFilters.at(-1)?.sort).toBe('name');
  });

  it('R-UI-220 tells a reader of the configuration in plain words what decides a publish, repository by repository', async () => {
    const r = await open({ project: 'platform', format: 'ansible', name: 'acme' }, (fake) => {
      fake.namespaceFixtures.set('ansible:acme', {
        format: 'ansible',
        name: 'acme',
        kind: 'namespace',
        publishing: {
          repositories: [
            {
              project: 'platform',
              key: 'collections',
              packageOwnership: 'enforce',
              autoClaim: true,
              autoClaims: 1234,
              claims: [{ pattern: 'acme.*', scope: 'members', covers: 'all', reservation: null }],
            },
            { project: 'platform', key: 'first', packageOwnership: 'off', autoClaim: true, autoClaims: 1, claims: [] },
            { project: 'platform', key: 'sandbox', packageOwnership: 'off', autoClaim: true, autoClaims: 0, claims: [] },
          ],
        },
      });
    });
    const section = r.root.querySelector('[data-testid="namespace-publishing"]')!;
    expect(text(section)).toContain('Who may publish into the name');
    expect(text(section)).toContain('acme.');
    const repos = [...section.querySelectorAll('.ns-repo')];
    expect(repos.map((li) => text(li.querySelector('.ns-repo-name')!))).toEqual(['platform/collections', 'platform/first', 'platform/sandbox']);
    expect(text(repos[0]!)).toContain('Package ownership is enforced');
    expect(text(repos[0]!)).toContain('Claims acme.* (every name of it; in the virtual repositories that contain this repository)');
    expect(text(repos[0]!)).not.toContain('A first publish of a new name claims');
    // Of the names first publishes claimed the page gives the number, with the way to the repository's section Names.
    const auto = repos.map((li) => li.querySelector('[data-testid="namespace-auto-claims"]'));
    expect(text(auto[0]!)).toContain('1,234 names under it were claimed by their first publish.');
    expect(text(auto[1]!)).toContain('1 name under it was claimed by its first publish.');
    expect(auto[2]).toBeNull();
    expect(repos.map((li) => text(li).includes('No claim of this repository covers a name of it.'))).toEqual([false, false, true]);
    expect(text(repos[2]!)).toContain('Package ownership is off');
    expect(text(repos[2]!)).toContain('A first publish of a new name claims that name for this repository.');
    expect([...repos[0]!.querySelectorAll('.ns-line a')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/platform/members',
      '/projects/platform/policies',
      '/projects/platform/repositories/collections/settings#names',
    ]);
    await expectAccessible(r.root);
  });

  it('R-UI-220 R-AUTHZ-024 a reservation names its owners, and who may publish a new name opens for a caller the effective read admits', async () => {
    const reserved = { owners: [packageOwner('group:team-web'), packageOwner('sa:platform/release')] };
    const fixture = (fake: FakePackagesApi) =>
      fake.namespaceFixtures.set('ansible:acme', {
        format: 'ansible',
        name: 'acme',
        kind: 'namespace',
        publishing: {
          repositories: [
            {
              project: 'platform',
              key: 'collections',
              packageOwnership: 'enforce',
              autoClaim: true,
              autoClaims: 0,
              claims: [
                { pattern: 'acme.*', scope: 'members', covers: 'all', reservation: reserved },
                { pattern: 'acme.old*', scope: 'members', covers: 'some', reservation: { owners: [] } },
              ],
            },
          ],
        },
      });
    const r = await renderScreen(NamespacePage, {
      inputs: { project: 'platform', format: 'ansible', name: 'acme' },
      setup: (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [ANSIBLE_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
        fixture(get(PackagesApi) as FakePackagesApi);
        const own = get(OwnershipApi) as FakeOwnershipApi;
        own.reads.set(
          FakeOwnershipApi.target('platform/collections', { namespace: 'acme' }),
          effective('platform/collections', [holder('group:team-web', { publish: 'owner', covers: 'all' }), holder('user:dev', { publish: 'not-owner', covers: 'some' })], {
            namespace: 'acme',
            ownership: { checked: true, state: null, versions: false, owners: [], reservation: { pattern: 'acme.*', owners: reserved.owners } },
          }),
        );
      },
    });
    await settle(r.fixture);
    const repo = r.root.querySelector('.ns-repo')!;
    const reservations = [...repo.querySelectorAll('[data-testid="namespace-reservation"]')];
    expect(reservations.map((s) => [...s.querySelectorAll('quader-principal-line .primary')].map((p) => text(p)))).toEqual([['team-web', 'platform/release'], []]);
    expect(text(reservations[0]!)).toContain('Reserved for');
    expect(text(reservations[1]!)).toBe('Reserved, no owner left: only whoever manages the repository starts a new name under it.');
    const own = r.get(OwnershipApi) as FakeOwnershipApi;
    expect(own.effectiveReads).toEqual([]);
    const toggle = [...repo.querySelectorAll<HTMLButtonElement>('quader-disclosure .inline-toggle')].find((b) => text(b).includes('Who may publish a new name'))!;
    toggle.click();
    await settle(r.fixture);
    expect(own.effectiveReads).toEqual(['platform/collections|namespace:acme']);
    const rows = [...repo.querySelectorAll('[data-testid="publishers-table"] tbody tr')].map((tr) => [...tr.querySelectorAll('td')].map((td) => text(td)));
    expect(rows.map((cells) => cells.slice(1))).toEqual([
      ['Every name', 'As an owner of the reservation'],
      ['Some names', 'Only if named in the reservation'],
    ]);
    await expectAccessible(r.root);
  });

  it('R-AUTHZ-024 a reader of the configuration who may not list the holders gets no such fold', async () => {
    const r = await renderScreen(NamespacePage, {
      inputs: { project: 'platform', format: 'ansible', name: 'acme' },
      capabilities: ['repositories:read-config'],
      setup: (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [ANSIBLE_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
        (get(SessionApi) as FakeSessionApi).allow = () => false;
        (get(PackagesApi) as FakePackagesApi).namespaceFixtures.set('ansible:acme', {
          format: 'ansible',
          name: 'acme',
          kind: 'namespace',
          publishing: { repositories: [{ project: 'platform', key: 'collections', packageOwnership: 'enforce', autoClaim: true, autoClaims: 0, claims: [] }] },
        });
      },
    });
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="namespace-publishing"]')).toBeTruthy();
    expect(r.root.querySelector('.ns-publishers')).toBeNull();
  });

  it('R-UI-220 a path prefix across every project names its outer levels and the project of each package', async () => {
    const r = await open({ format: 'oci', name: 'team/app' });
    expect(text(r.root.querySelector('h1')!)).toBe('Path team/app');
    expect(r.fake.listFilters.at(-1)).toEqual({ project: undefined, format: ['oci'], namespace: 'team/app', sort: 'name', include: ['vulnerabilities'] });
    expect([...r.root.querySelectorAll('.ns-parents a')].map((a) => a.getAttribute('href'))).toEqual(['/namespaces/oci/team']);
    expect(r.root.querySelector('[data-testid="namespace-every-project"]')).toBeNull();
    const row = r.root.querySelector('tbody tr')!;
    expect(row.querySelector('td.project-cell a')?.getAttribute('href')).toBe('/projects/platform');
    expect(row.querySelector('th quader-package-name a:last-of-type')?.getAttribute('href')).toBe('/projects/platform/packages/oci/team/app/web');
    expect([...row.querySelectorAll('[data-testid="namespace-link"]')].map((a) => a.getAttribute('href'))).toEqual([
      '/namespaces/oci/team',
      '/namespaces/oci/team/app',
    ]);
  });
});
