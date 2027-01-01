import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { afterEach, describe, expect, it } from 'vitest';
import { PackagesApi } from '../../api/packages-api';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { SearchApi } from '../../api/search-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { FakeRepositoriesApi, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeProjectsApi } from '../../api/testing/fakes-projects';
import { FakeSearchApi } from '../../api/testing/fakes-search';
import { UpstreamApi } from '../../api/upstream-api';
import { CLAMAV_ENDPOINT, FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { addressValues, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { SearchResults } from './search-results';
import { ApiError } from '../../api/problem';
import { sampleGrade } from '../../api/testing/fakes-vulnerabilities';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;

async function open(q: string | undefined, kind?: string, setup?: (get: Get) => void) {
  const r = await renderScreen(SearchResults, {
    inputs: { q, kind },
    setup: (get) => {
      (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [PACKAGE_FORMAT];
      setup?.(get);
    },
  });
  await settle(r.fixture);
  return { ...r, repos: r.get(RepositoriesApi) as FakeRepositoriesApi, pkgs: r.get(PackagesApi) as FakePackagesApi };
}

/** Every link of the page: none may lead into the admin area (R-UI-099). */
const hrefs = (root: HTMLElement) => [...root.querySelectorAll<HTMLAnchorElement>('a[href]')].map((a) => a.getAttribute('href') ?? '');
const selectedTab = (root: HTMLElement) => text(root.querySelector('[role="tab"][aria-selected="true"]')!);

afterEach(() => history.replaceState(null, ''));

describe('The results page of the search (R-UI-098)', () => {
  it('R-UI-098 R-UI-015 the heading says what it shows; the tabs are Repositories, Packages, Files, Projects and Documentation without counts; Repositories by default', async () => {
    const r = await open('generic');
    expect(text(r.root.querySelector('h1')!)).toBe('Search');
    expect(text(r.root)).toContain('What you may read that matches “generic”.');
    expect([...r.root.querySelectorAll('[role="tab"]')].map((t) => text(t))).toEqual(['Repositories', 'Packages', 'Files', 'Projects', 'Documentation']);
    expect(selectedTab(r.root)).toBe('Repositories');
    expect(r.repos.listFilters.at(-1)).toEqual({ q: 'generic' });
    await expectAccessible(r.root);
  });

  it('R-UI-098 R-UI-102 R-UI-292 the Repositories tab is built from the parts of the repository list: the format icon before the key, the project by its mark and name, visibility and class, Set up client as its icon, no address', async () => {
    const r = await open('generic');
    const rows = [...r.root.querySelectorAll('tbody tr')];
    expect(rows.length).toBeGreaterThan(0);
    const first = rows[0]!;
    expect(first.querySelector('th .icon-name > quader-format-mark [role="img"]')?.getAttribute('aria-label')).toBeTruthy();
    expect(first.querySelector('td.level quader-visibility-icon')).toBeTruthy();
    expect(first.querySelector('th a')!.getAttribute('href')).toMatch(/^\/projects\/[^/]+\/repositories\/[^/]+$/);
    const project = first.querySelector('td.project-cell quader-project-link')!;
    expect(project.querySelector('quader-project-mark')).toBeTruthy();
    expect(project.querySelector('a')!.getAttribute('href')).toMatch(/^\/projects\/[^/]+$/);
    const heads = [...r.root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''));
    expect(heads.map((h) => h.split(' ')[0])).toEqual(['Repository', 'Project', 'Visibility', 'Class', 'Actions']);
    // The address means nothing without its client (Q-UI-426): no field and no copy button; Set up client leads to it, the repository
    // list's icon button named for its row (R-UI-292).
    expect(addressValues(r.root)).toEqual([]);
    expect(first.querySelector('quader-copy-button')).toBeNull();
    const key = text(first.querySelector('th .icon-name-text > a')!);
    const setup = first.querySelector<HTMLAnchorElement>('td.actions a.row-setup.btn-icon')!;
    expect(setup.getAttribute('aria-label')).toBe(`Set up client for ${key}`);
    expect(setup.getAttribute('href')).toBe(`${first.querySelector('th a')!.getAttribute('href')}/setup`);
    // The repository list's least widths and compact cards: the repository and the project 10 rem, visibility and class the facts.
    expect([...r.root.querySelectorAll<HTMLElement>('thead th')].map((th) => th.style.minInlineSize)).toEqual(['10rem', '10rem', '', '', '']);
    expect(r.root.querySelector('quader-data-table')!.classList.contains('fact-cards')).toBe(true);
    expect([...first.querySelectorAll('td[data-fact]')].map((c) => c.className)).toEqual(['level', 'class-cell']);
  });

  it('R-UI-098 kind=package opened directly shows the Packages tab with where each is, and Load more after 25 rows', async () => {
    const r = await open('pkg', 'package', (get) => {
      const fake = get(PackagesApi) as FakePackagesApi;
      fake.packages = Array.from({ length: 30 }, (_, i) => ({
        ...fake.packages[0]!,
        id: `pkg_${i}`,
        name: `pkg-${String(i).padStart(2, '0')}`,
        repositories: ['web/npm-local'],
      }));
    });
    expect(selectedTab(r.root)).toBe('Packages');
    // The best match first (R-ANS-057).
    expect(r.pkgs.listFilters.at(-1)).toEqual({ q: 'pkg', sort: 'relevance', include: ['vulnerabilities'] });
    expect(r.root.querySelectorAll('tbody tr')).toHaveLength(25);
    const first = r.root.querySelector('tbody tr')!;
    expect(first.querySelector('th a')!.getAttribute('href')).toBe('/projects/web/packages/npm/pkg-00');
    // Where it is: one column, the repository's one-string name with a link per part and a break only after the slash.
    const heads = [...r.root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''));
    // The format after the name, the time under the version (the owner's "Paketliste bei 1024 px: Option e"): no columns Format and
    // Updated, and Latest sorts nothing, the results' order is the best match or the grade.
    expect(heads.slice(0, 3)).toEqual(['Package', 'Where', 'Latest']);
    expect(text(first.querySelector('th .name-line quader-format-word')!)).toBe('npm');
    expect(first.querySelector('td .latest-when time')).not.toBeNull();
    expect(r.root.querySelector('thead th:nth-child(3) .th-sort')).toBeNull();
    const where = first.querySelector('td.where-cell')!;
    expect(text(where)).toBe('web/npm-local');
    expect([...where.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/projects/web', '/projects/web/repositories/npm-local']);
    expect(where.querySelector('.piece + wbr + .piece')).not.toBeNull();
    // Only the columns that wrap declare a least (Q-UI-563): the version and its time are as wide as their values.
    const least = [...r.root.querySelectorAll<HTMLElement>('thead th')].map((th) => th.style.minInlineSize);
    expect(least.slice(0, 3)).toEqual(['12rem', '7rem', '']);
    expect(least.at(-1)).toBe('');
    const more = [...r.root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === 'Load more')!;
    more.click();
    await settle(r.fixture);
    expect(r.root.querySelectorAll('tbody tr')).toHaveLength(30);
    await expectAccessible(r.root);
  });

  it('R-ANS-058 the tab Documentation lists the entries found across collections; an entry opens its page in its collection', async () => {
    const r = await open('firewall', 'documentation');
    expect(selectedTab(r.root)).toBe('Documentation');
    const rows = [...r.root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(1);
    const entry = rows[0]!.querySelector<HTMLAnchorElement>('th a')!;
    expect(text(entry)).toBe('firewall_rule');
    expect(entry.getAttribute('href')).toBe('/projects/platform/packages/ansible/acme.tools?doc=module%2Ffirewall_rule');
    expect(text(rows[0]!)).toContain('Manage a rule of the host firewall');
    expect(text(rows[0]!)).toContain('1.2.0');
    // Where it is, as the packages say it (R-UI-098).
    const where = rows[0]!.querySelector('td.where-cell')!;
    expect(text(where)).toBe('platform/collections');
    expect([...where.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/projects/platform', '/projects/platform/repositories/collections']);
    await expectAccessible(r.root);
  });

  it('R-ANS-058 R-UI-216 a text the documentation search refuses is said in the tab\'s own sentence, without Retry', async () => {
    const r = await open('ab', 'documentation', (get) => {
      (get(SearchApi) as FakeSearchApi).documentation = () => async () => {
        throw new ApiError(422, { code: 'validation_failed', detail: 'The search text matches the documentation of more collections than one request decides; type more of it.', errors: [{ pointer: 'q', code: 'invalid_value', reason: 'too_broad', detail: 'matches the documentation of more collections than one request decides; type more of it' }] }, 'rid-422', null, {
          call: { method: 'GET', path: '/api/v1/search/documentation?q=ab' },
        });
      };
    });
    const notice = r.root.querySelector('[data-testid="error-notice"]')!;
    expect(text(notice.querySelector('.text')!)).toBe(
      'The documentation cannot be searched for this text: it is too long, or it matches the documentation of too many collections. Type a shorter or more specific text.',
    );
    expect([...notice.querySelectorAll('.actions button')].map((b) => b.textContent!.replace('content_copy', '').trim())).toEqual(['Copy report']);
    await expectAccessible(r.root);
  });

  it('R-ANS-058 R-UI-098 a text longer than the documentation is searched for is said in a sentence, without a request and without an error', async () => {
    const asked: string[] = [];
    const r = await open('f'.repeat(101), 'documentation', (get) => {
      (get(SearchApi) as FakeSearchApi).documentation = (q: string) => {
        asked.push(q);
        return async () => ({ items: [], nextCursor: null }) as never;
      };
    });
    expect(text(r.root)).toContain('The documentation is searched for at most 100');
    expect(r.root.querySelector('[data-testid="error-notice"]')).toBeNull();
    expect(asked).toEqual([]);
  });

  it('R-ANS-058 R-ANS-060 an entry of a deprecated collection has the mark beside the collection, with its message as the title', async () => {
    const r = await open('firewall', 'documentation', (get) => {
      const fake = get(SearchApi) as FakeSearchApi;
      fake.documentationHits = [{ ...fake.documentationHits[0]!, deprecation: { scope: 'package', message: 'Use acme.network.' } }];
    });
    const mark = r.root.querySelector('tbody tr td [data-testid="deprecated-mark"]');
    expect(mark?.getAttribute('title')).toBe('Use acme.network.');
    await expectAccessible(r.root);
  });

  it('R-UI-220 R-ANS-057 a package hit links its namespace to the page across every project, shows its tags and a verified badge', async () => {
    const r = await open('acme', 'package', (get) => {
      const fake = get(PackagesApi) as FakePackagesApi;
      fake.packages = [
        { ...fake.packages[0]!, id: 'pkg_acme', format: 'npm', name: '@acme/ui', keywords: ['ui', 'design'], signature: 'verified_internal' },
      ];
    });
    const row = r.root.querySelector('tbody tr')!;
    expect(row.querySelector('[data-testid="namespace-link"]')!.getAttribute('href')).toBe('/namespaces/npm/@acme');
    expect(row.querySelector('th quader-package-name a:last-of-type')!.getAttribute('aria-label')).toBe('@acme/ui');
    expect([...row.querySelectorAll('.tag')].map((t) => t.getAttribute('href'))).toEqual(['/search?q=ui&kind=package', '/search?q=design&kind=package']);
    expect(row.querySelector('[data-testid="signature-badge"]')?.getAttribute('data-state')).toBe('verified_internal');
    await expectAccessible(r.root);
  });

  it('R-UI-098 without kind the tab is the first group that had a suggestion when Enter was pressed', async () => {
    history.replaceState({ firstKind: 'project' }, '');
    const r = await open('web');
    expect(selectedTab(r.root)).toBe('Projects');
    expect(r.root.querySelectorAll('tbody tr').length).toBeGreaterThan(0);
    const users = await open('web', 'user');
    expect(selectedTab(users.root)).toBe('Projects');
  });

  it('R-UI-094 R-UI-098 the packages found sort by grade on the server once its header is chosen, the best match first before', async () => {
    const grade = (get: Get) => {
      const fake = get(PackagesApi) as FakePackagesApi;
      const grades = [sampleGrade('A', { low: 2 }), sampleGrade('E', { critical: 7 })];
      fake.packages = Array.from({ length: 4 }, (_, i) => ({
        ...fake.packages[0]!,
        id: `pkg_${i}`,
        name: `pkg-${i}`,
        repositories: ['web/npm-local'],
        vulnerabilityGrade: grades[i % grades.length],
      }));
    };
    const r = await open('pkg', 'package', grade);
    expect(r.pkgs.listFilters.at(-1)?.sort).toBe('relevance');
    const header = [...r.root.querySelectorAll('thead th')].find((th) => th.textContent?.includes('Vulnerabilities'))!;
    expect(header.getAttribute('aria-sort')).toBe('none');
    header.querySelector<HTMLButtonElement>('.th-sort')!.click();
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=pkg&kind=package&sort=grade');
    // Q-UI-373: the server's sort by the stored grade over every result, paged like every other sort.
    const sorted = await renderScreen(SearchResults, {
      inputs: { q: 'pkg', kind: 'package', sort: '-grade' },
      setup: (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [PACKAGE_FORMAT];
        grade(get);
      },
    });
    await settle(sorted.fixture);
    expect((sorted.get(PackagesApi) as FakePackagesApi).listFilters.at(-1)).toEqual({ q: 'pkg', sort: '-grade', include: ['vulnerabilities'] });
    expect(sorted.root.querySelector('th[aria-sort="descending"]')?.textContent).toContain('Vulnerabilities');
    expect(text(sorted.root.querySelector('tbody tr quader-grade-shield .letter')!)).toBe('E');
  });

  it('R-UI-098 every tab marks a hit whose name only resembles the text, with the reason; a hit a name or a description holds has no mark', async () => {
    const marked = (root: HTMLElement) =>
      [...root.querySelectorAll('tbody tr')].map((tr) => [
        text(tr.querySelector('th a')!),
        // What each mark stands beside.
        ...[...tr.querySelectorAll('quader-similar-mark')].map((m) => `${text(m.previousElementSibling!)}: ${text(m)}`),
      ]);
    const list = <T>(items: readonly T[]) => () => async () => ({ items, nextCursor: null });
    const setup = (get: Get) => {
      const repos = get(RepositoriesApi) as FakeRepositoriesApi;
      const [row] = repos.repositories;
      const named = (project: string, key: string, description: string, similarNames?: string[]) =>
        ({ ...row!, project, key, description, visibility: { artifacts: 'internal', wiki: 'internal' }, ...(similarNames ? { similarNames } : {}) });
      repos.list = list([
        named('web', 'npm-local', '', ['key']),
        named('local-team', 'npm', '', ['project']),
        named('local-team', 'local', '', ['project', 'key']),
        named('web', 'generic', 'Files of the locla team'),
      ]) as never;
      const pkgs = get(PackagesApi) as FakePackagesApi;
      pkgs.packages = [
        { ...pkgs.packages[0]!, id: 'pkg_a', name: 'locla-tools', description: null },
        { ...pkgs.packages[0]!, id: 'pkg_b', name: 'local-tools', description: null, similar: true },
      ];
      const projects = get(ProjectsApi) as FakeProjectsApi;
      const [project] = projects.projects;
      projects.list = list([
        { ...project!, key: 'loc', displayName: 'Local tools', similarNames: ['displayName'] },
        { ...project!, key: 'local', displayName: 'Tools', similarNames: ['key'] },
        { ...project!, key: 'local-web', displayName: 'Local web', similarNames: ['key', 'displayName'] },
        { ...project!, key: 'locla', displayName: 'Another' },
      ]) as never;
      const search = get(SearchApi) as FakeSearchApi;
      const [entry] = search.documentationHits;
      search.documentationHits = [
        { ...entry!, name: 'local_rule' },
        { ...entry!, name: 'rule', shortDescription: 'A rule of the locla host' },
      ];
    };
    const expected = {
      repository: [
        ['npm-local', 'npm-local: Similar name'],
        ['npm', 'local-team: Similar name'],
        ['local', 'local: Similar name', 'local-team: Similar name'],
        ['generic'],
      ],
      package: [['local-tools', 'local-tools: Similar name'], ['locla-tools']],
      project: [['Local tools', 'Local tools: Similar name'], ['Tools', 'local: Similar name'], ['Local web', 'Local web: Similar name'], ['Another']],
      documentation: [['rule'], ['local_rule', 'local_rule: Similar name']],
    };
    for (const [kind, want] of Object.entries(expected)) {
      const r = await open('locla', kind, setup);
      expect(marked(r.root), kind).toEqual(want);
      const mark = r.root.querySelector<HTMLElement>('quader-similar-mark .badge')!;
      expect(mark.tabIndex, kind).toBe(0);
      await expectAccessible(r.root);
    }
  });

  it('R-UI-098 choosing a tab puts its kind into the address', async () => {
    const r = await open('web');
    const tabs = [...r.root.querySelectorAll<HTMLElement>('[role="tab"]')];
    tabs[3]!.click();
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=web&kind=project');
  });

  it('R-UI-098 says when nothing matches, and asks for two characters without asking the server', async () => {
    const none = await open('no-such-repository-anywhere');
    expect(text(none.root)).toContain('Nothing you may read matches “no-such-repository-anywhere”.');
    const short = await open('w');
    expect(text(short.root)).toContain('Type at least two characters.');
    expect(short.repos.listFilters.filter((f) => f.q !== undefined)).toEqual([]);
  });

  it('R-UI-193 a system repository is found and carries the badge System and no Set up client; a repository of upstream that clients use does not', async () => {
    const r = await open('upstream', undefined, (get) => {
      const repos = get(RepositoriesApi) as FakeRepositoriesApi;
      repos.repositories = [
        { key: 'npmjs', project: 'upstream', class: 'remote', format: 'npm', description: 'npm public registry' },
        { key: 'scanner-trivy', project: 'upstream', class: 'remote', format: 'oci', description: 'Image scanning database (Trivy)' },
      ];
    });
    const badges = [...r.root.querySelectorAll('tbody tr')].map((tr) => [text(tr.querySelector('th a')!), [...tr.querySelectorAll('th .badge')].map((b) => text(b))]);
    expect(badges).toEqual([
      ['npmjs', []],
      ['scanner-trivy', ['System']],
    ]);
    // It answers no client (Q-UI-896): its row offers no Set up client.
    expect([...r.root.querySelectorAll('tbody tr')].map((tr) => tr.querySelectorAll('td.actions a.row-setup').length)).toEqual([1, 0]);
  });

  it('R-UI-193 upstream/clamav found offers Set up client while ClamAV definition updates is on, and none while it is off', async () => {
    const hits = (on: boolean) =>
      open('upstream', undefined, (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).repositories = [
          { key: 'clamav', project: 'upstream', class: 'local', format: 'clamav', description: 'ClamAV definitions' },
          { key: 'scanner-trivy', project: 'upstream', class: 'remote', format: 'oci', description: 'Image scanning database (Trivy)' },
        ];
        if (on) (get(UpstreamApi) as FakeUpstreamApi).set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] } });
      });
    const setups = (root: HTMLElement) => [...root.querySelectorAll<HTMLAnchorElement>('tbody td.actions a.row-setup')].map((a) => a.getAttribute('href'));
    // It answers its clients while the switch is on (Q-UI-908), so its row offers what every repository's does; scanner-trivy never.
    expect(setups((await hits(true)).root)).toEqual(['/projects/upstream/repositories/clamav/setup']);
    expect(setups((await hits(false)).root)).toEqual([]);
  });

  it('R-UI-098 R-UI-099 no link of the page leads into the admin area', async () => {
    for (const [kind, q] of [['repository', 'web'], ['package', 'ui'], ['file', 'setup'], ['project', 'web'], ['documentation', 'firewall']] as const) {
      const r = await open(q, kind);
      expect(hrefs(r.root).length).toBeGreaterThan(0);
      expect(hrefs(r.root).filter((h) => h.startsWith('/admin'))).toEqual([]);
    }
  });
});
