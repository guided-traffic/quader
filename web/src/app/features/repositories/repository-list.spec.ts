import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { ApiError } from '../../api/problem';
import { Project, ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { FrequentPlaces } from '../../core/frequent-places';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { FakeSessionApi, provideFakeApis } from '../../api/testing/fakes';
import { SessionApi } from '../../api/session-api';
import { SessionStore } from '../../core/session-store';
import { addressValues, browserStorage, button, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { RepositoryList } from './repository-list';

/** The list as the router opens it at `url`, its route and query bound to its inputs: a project's list or the list of every project. */
async function routed(url: string, capabilities?: string[], setup?: (repositories: FakeRepositoriesApi) => void): Promise<HTMLElement> {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      provideRouter(
        [
          { path: 'projects/:project/repositories', component: RepositoryList },
          { path: 'repositories', component: RepositoryList },
          { path: '**', children: [] },
        ],
        withComponentInputBinding(),
      ),
      ...provideFakeApis(),
    ],
  });
  if (capabilities) (TestBed.inject(SessionApi) as FakeSessionApi).meResult = { capabilities };
  setup?.(TestBed.inject(RepositoriesApi) as FakeRepositoriesApi);
  await TestBed.inject(SessionStore).load();
  const harness = await RouterTestingHarness.create();
  await harness.navigateByUrl(url);
  for (let i = 0; i < 6; i++) {
    await harness.fixture.whenStable();
    harness.detectChanges();
  }
  return harness.routeNativeElement as HTMLElement;
}

describe('Repository list', () => {
  it('R-UI-020 the list of every project has the columns repository, project, visibility and class, the format as the icon before the key, and no address field, and has no serious violation', async () => {
    const { root } = await renderScreen(RepositoryList);
    const t = text(root);
    expect(t).toContain('generic-local');
    expect(t).toContain('Installers and build outputs');
    expect(root.querySelectorAll('tbody tr').length).toBe(2);
    const heads = [...root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, '').split(' ')[0]);
    expect(heads.slice(0, 4)).toEqual(['Repository', 'Project', 'Visibility', 'Class']);
    expect(heads).not.toContain('Format');
    const row = [...root.querySelectorAll('tbody tr')].find((tr) => text(tr).includes('generic-local'))!;
    expect(row.querySelector('td.project-cell a')?.getAttribute('href')).toBe('/projects/web');
    // The format is the icon before the key, its name the icon's name and tooltip (the owner, 2026-12-02); the level a column.
    const mark = row.querySelector('th[scope="row"] .icon-name > quader-format-mark [role="img"]')!;
    expect(mark.getAttribute('aria-label')).toBe('Generic');
    expect(row.querySelector('th[scope="row"] quader-visibility-icon')).toBeNull();
    expect(text(row.querySelector('td.level')!)).toMatch(/(Private|Internal|Public)$/);
    expect(row.querySelector('td.level quader-visibility-icon')).toBeTruthy();
    // The line under the heading says what the list holds and where a repository is created.
    expect(text(root.querySelector('.page-header-description')!)).toBe(
      'The repositories you can see, in every project. A new repository is created in its project.',
    );
    expect(row.querySelector('td.format-cell')).toBeNull();
    expect(text(row.querySelector('td.class-cell')!)).toContain('Local');
    expect(root.querySelector('quader-address-field')).toBeNull();
    expect(addressValues(root)).toEqual([]);
    await expectAccessible(root);
  });

  it('R-UI-020 R-UI-051 a repository with an icon of its own shows it with its format\'s on the corner, its neighbour the format\'s alone', async () => {
    const { root } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const api = get(RepositoriesApi) as FakeRepositoriesApi;
        api.repositories = api.repositories.map((r) => (r.key === 'generic-local' ? { ...r, avatarUrl: '/api/v1/avatars/a1' } : r));
      },
    });
    const badges = [...root.querySelectorAll('tbody quader-format-mark')].map((m) => m.querySelectorAll('.quader-picture + .format-on-picture').length);
    expect(badges.sort()).toEqual([0, 1]);
    await expectAccessible(root);
  });

  it('R-UI-145 R-UI-292 the columns of the list of every project take their widths from their content: the repository and the project wrap and share the room at 10 rem least, the rest is as wide as its values', async () => {
    const { root } = await renderScreen(RepositoryList);
    const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
    // No column is pinned to its least while another takes every pixel (the project broke into three lines beside an empty column).
    expect(heads.map((h) => h.style.inlineSize).every((w) => w === '')).toBe(true);
    expect(heads.map((h) => h.style.minInlineSize)).toEqual(['10rem', '10rem', ...heads.slice(2).map(() => '')]);
    // On a card visibility, class and size stand on one line of facts without their names, the project on a line of its own (R-UI-292).
    const row = root.querySelector('tbody tr')!;
    expect(root.querySelector('quader-data-table')!.classList.contains('fact-cards')).toBe(true);
    expect([...row.querySelectorAll('td[data-fact]')].map((c) => c.className)).toEqual(['level', 'class-cell', 'num']);
    expect(row.querySelector('td.project-cell')!.hasAttribute('data-label')).toBe(false);
    const empty = [...root.querySelectorAll('tbody td.narrow-drop quader-no-value')];
    for (const cell of empty) expect(cell.parentElement!.hasAttribute('data-empty')).toBe(true);
  });

  it('R-UI-020 R-STOR-049 every row carries its gross size at the column\'s end, as wide as its values, the exact bytes its title', async () => {
    const { root } = await renderScreen(RepositoryList, {
      setup: (get) => (get(RepositoriesApi) as FakeRepositoriesApi).sizes.set('web/releases', 2 * 1024 ** 4),
    });
    const heads = [...root.querySelectorAll<HTMLElement>('thead th')];
    const column = heads.findIndex((h) => text(h).replace(/info$/, '').trim() === 'Size');
    expect(column).toBeGreaterThan(-1);
    expect(heads[column]!.classList.contains('num')).toBe(true);
    expect(heads[column]!.style.minInlineSize).toBe('');
    const cell = (key: string): Element =>
      [...[...root.querySelectorAll('tbody tr')].find((tr) => text(tr).includes(key))!.querySelectorAll('th, td')][column]!;
    expect(text(cell('generic-local'))).toBe('700.0 MiB');
    expect(cell('generic-local').getAttribute('title')).toBe('734,003,200\u00a0B');
    expect(text(cell('releases'))).toBe('2.0 TiB');
    expect(cell('releases').classList.contains('num')).toBe(true);
  });

  it('R-UI-145 a class is one element, the icon and the name, centred on the line of the cell by the shared table', async () => {
    const { root } = await renderScreen(RepositoryList);
    const row = root.querySelector('tbody tr')!;
    // _list-screens.scss gives `.class-name` in a data table's cell the negative margin that keeps a 20 px icon on the cell's 16 px
    // line, and keeps a level's cell on one line; the test holds the structure the rules select.
    expect(row.querySelector('td.class-cell > .class-name > .material-icons')).toBeTruthy();
    expect(row.querySelector('td.level > quader-visibility-icon')).toBeTruthy();
    expect(row.closest('quader-data-table table.data tbody')).toBeTruthy();
  });

  it('R-UI-169 R-UI-292 a row of the list of every project offers Set up client as an icon button named for its row, and no copy of the address', async () => {
    const { root, fixture } = await renderScreen(RepositoryList);
    const row = [...root.querySelectorAll('tbody tr')].find((tr) => text(tr).includes('generic-local'))!;
    const setup = row.querySelector<HTMLAnchorElement>('td.actions a.row-setup')!;
    // The terminal icon, no word: its name says what and for which repository, its tooltip what (R-UI-292).
    expect(setup.classList.contains('btn-icon')).toBe(true);
    expect(text(setup)).toBe('terminal');
    expect(setup.querySelector('.material-icons')?.getAttribute('aria-hidden')).toBe('true');
    expect(setup.getAttribute('aria-label')).toBe('Set up client for generic-local');
    const tip = root.ownerDocument.getElementById(setup.getAttribute('aria-describedby') ?? '');
    expect(tip?.textContent?.trim()).toBe('Set up client');
    expect(setup.getAttribute('href')).toBe('/projects/web/repositories/generic-local/setup');
    expect(row.querySelector('quader-copy-button')).toBeNull();
    row.querySelector<HTMLButtonElement>('button[aria-label="Actions for generic-local"]')!.click();
    await settle(fixture);
    const items = [...root.ownerDocument.body.querySelectorAll('.menu [role="menuitem"]')].map((i) => i.textContent?.trim());
    expect(items).not.toContain('Copy client address');
  });

  it('R-UI-020 the description is the second line of the first column, and the row actions are one menu named for the row', async () => {
    const { root, fixture } = await renderScreen(RepositoryList);
    const first = [...root.querySelectorAll('tbody th[scope="row"]')].find((th) => th.textContent?.includes('generic-local'))!;
    const lines = [...first.querySelectorAll('.secondary')].map((s) => s.textContent?.replace(/\s+/g, ' ').trim());
    expect(lines.at(-1)).toContain('Installers and build outputs');
    const heads = [...root.querySelectorAll('thead th')].map((th) => th.textContent?.trim());
    expect(heads).not.toContain('Description');
    const row = first.closest('tr')!;
    // The description is the only line under the key: every other property is a column (Q-UI-330).
    expect(first.querySelectorAll('.secondary')).toHaveLength(1);
    // No row has a last activity: the column is left out (a column of dashes says nothing).
    expect(heads).not.toContain('Last activity');
    expect(root.querySelector('quader-data-table')?.classList.contains('stack')).toBe(true);
    // Set up client and the menu.
    expect(row.querySelectorAll('td.actions a.row-setup')).toHaveLength(1);
    expect(row.querySelectorAll('td.actions button')).toHaveLength(1);
    row.querySelector<HTMLButtonElement>('button[aria-label="Actions for generic-local"]')!.click();
    await settle(fixture);
    const menu = root.ownerDocument.body.querySelector('.menu')!;
    expect([...menu.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent?.trim())).toEqual(
      expect.arrayContaining(['Settings', 'Files']),
    );
  });

  it('R-UI-020 R-UI-067 a reader is offered no Settings in a row: there is nothing to read or change for them there', async () => {
    const { root, fixture } = await renderScreen(RepositoryList, { capabilities: [] });
    root.querySelector<HTMLButtonElement>('button[aria-label="Actions for generic-local"]')!.click();
    await settle(fixture);
    const items = [...root.ownerDocument.body.querySelectorAll('.menu [role="menuitem"]')].map((i) => i.textContent?.trim());
    expect(items).toContain('Files');
    expect(items).not.toContain('Settings');
  });

  it('R-UI-020 the filters reach the API and restart the walk (class and format)', async () => {
    const { root, get } = await renderScreen(RepositoryList, {
      inputs: { class: 'local', format: 'generic', state: 'inactive' },
    });
    const fake = get(RepositoriesApi) as FakeRepositoriesApi;
    expect(fake.listFilters.at(-1)).toEqual({
      q: undefined,
      class: 'local',
      format: 'generic',
      state: 'inactive',
    });
    expect(text(root)).toContain('releases');
    expect(text(root)).not.toContain('generic-local');
  });

  it('R-UI-020 an empty list and an empty filter result are explained, and pass the accessibility check', async () => {
    const empty = await renderScreen(RepositoryList, {
      setup: (get) => ((get(RepositoriesApi) as FakeRepositoriesApi).repositories = []),
    });
    expect(text(empty.root)).toContain('There is no repository yet.');
    await expectAccessible(empty.root);

    const filtered = await renderScreen(RepositoryList, { inputs: { q: 'nothing-like-this' } });
    expect(text(filtered.root)).toContain('No repository matches.');
    await expectAccessible(filtered.root);
  });

  it('R-UI-020 a failing list shows the error with its request ID and a retry, and passes the accessibility check', async () => {
    const { root } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.list = () => () => Promise.reject(new ApiError(503, { code: 'unavailable' }, 'rid-1'));
      },
    });
    expect(text(root)).toContain('temporarily unavailable');
    expect(text(root)).toContain('Retry');
    await expectAccessible(root);
  });

  it('R-UI-020 R-UI-146 "New repository" stands on a project\'s list for who may write repository configuration, and on the list of every project for nobody', async () => {
    const admin = await routed('/projects/web/repositories');
    const create = [...admin.querySelectorAll('a')].find((a) => text(a) === 'New repository')!;
    expect(create.getAttribute('href')).toBe('/projects/web/repositories/new');
    const reader = await routed('/projects/web/repositories', ['repositories:read-config']);
    expect(text(reader)).not.toContain('New repository');
    const across = await routed('/repositories');
    expect(text(across)).toContain('generic-local');
    expect(text(across)).not.toContain('New repository');
    expect([...across.querySelectorAll('a')].some((a) => (a.getAttribute('href') ?? '').startsWith('/admin'))).toBe(false);
  });

  it('R-UI-003 a project the caller may not see, with no repository it reads there, says not found or no access and never which', async () => {
    const hidden = await routed('/projects/secret/repositories');
    const state = hidden.querySelector('[data-testid="no-access"]')!;
    expect(text(state.querySelector('h1')!)).toBe('Not found, or no access');
    expect(text(state)).toContain('This project does not exist, or you may not see it.');
    expect(text(state)).toContain('ask whoever gave you the address, or an administrator');
    expect(text(state.querySelector('quader-technical-details')!)).toContain('404');
    expect(hidden.querySelector('quader-data-table')).toBeNull();
    expect(text(hidden)).not.toContain('New repository');
    await expectAccessible(hidden);
    // A repository of the project that the caller reads by a grant is listed: the project's refusal hides nothing it may read (Q-UI-1903).
    const granted = await routed('/projects/shared/repositories', undefined, (fake) =>
      fake.repositories.push({ ...fake.repositories[0]!, key: 'npm-shared', project: 'shared', format: 'npm' }),
    );
    expect(granted.querySelector('[data-testid="no-access"]')).toBeNull();
    expect(text(granted)).toContain('npm-shared');
    // A project the caller sees is not read again, and its list stands.
    const seen = await routed('/projects/web/repositories');
    expect(seen.querySelector('[data-testid="no-access"]')).toBeNull();
    expect(text(seen)).toContain('generic-local');
  });

  it('R-UI-020 R-AUTHZ-026 the line of a project names whom to ask only where the API names the Owners: withheld or none, it is the description alone', async () => {
    const line = async (owners: Project['owners']): Promise<string> => {
      const root = await routed('/projects/web/repositories', [], () => {
        (TestBed.inject(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ description: 'Web things.', owners })];
      });
      return text(root.querySelector('.page-header-description')!);
    };
    expect(await line(['group:web-leads', 'user:olga'])).toBe('Web things. Ask web-leads, olga for access or a new repository.');
    expect(await line(null)).toBe('Web things.');
    expect(await line([])).toBe('Web things.');
  });

  it('R-UI-020 "Load more" continues the cursor walk', async () => {
    const { root, fixture } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.repositories = Array.from({ length: 120 }, (_, i) => ({
          key: `repo-${String(i).padStart(3, '0')}`,
          class: 'local' as const,
          format: 'generic',
        }));
      },
    });
    expect(root.querySelectorAll('tbody tr').length).toBe(50);
    button(root, 'Load more').click();
    await settle(fixture);
    expect(root.querySelectorAll('tbody tr').length).toBe(100);
  });

  it('R-UI-020 delete asks for the key, runs as a job and follows its progress until the row is gone', async () => {
    const { root, fixture, get } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.deleteResult = {
          done: false,
          job: {
            id: 'job-1',
            kind: 'repository-delete',
            state: 'queued',
            href: '/api/v1/system/jobs/job-1',
          },
        };
      },
    });
    const row = [...root.querySelectorAll('tbody tr')].find((r) =>
      r.textContent?.includes('generic-local'),
    )!;
    // The row's actions are a menu (Q-UI-302): open it, then choose Delete.
    row.querySelector<HTMLButtonElement>('button[aria-label="Actions for generic-local"]')!.click();
    await settle(fixture);
    const body = root.ownerDocument.body;
    button(body.querySelector<HTMLElement>('.menu')!, 'Delete').click();
    await settle(fixture);

    const confirm = button(body, 'Delete repository');
    expect(confirm.disabled).toBe(true);
    type(body.querySelector<HTMLInputElement>('#confirm-name')!, 'generic-local');
    await settle(fixture);
    expect(confirm.disabled).toBe(false);
    confirm.click();
    await settle(fixture);

    const fake = get(RepositoriesApi) as FakeRepositoriesApi;
    expect(fake.deleteCalls).toHaveLength(1);
    expect(fake.deleteCalls[0]?.idempotencyKey).toBeTruthy();
    expect(text(root)).toContain('Deleting');
  });

  it('R-UI-020 R-REPO-048 a referenced repository is asked again with the detach option, a delete that leaves claimed names asks to confirm them, and each request has a key of its own', async () => {
    const { root, fixture, get } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const fake = get(RepositoriesApi) as FakeRepositoriesApi;
        fake.deleteErrors = [
          new ApiError(409, { code: 'repository_referenced', detail: 'The repository is referenced by the virtual repositories all.' }, null),
          new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'Deleting the repository would let…', shadowed: ['acme-x'], unchecked: [], confirmation: 'c'.repeat(64) }, null),
        ];
        fake.deleteResult = { done: false, job: { id: 'job-1', kind: 'repository-delete', state: 'queued', href: '/api/v1/system/jobs/job-1' } };
      },
    });
    const body = root.ownerDocument.body;
    const ask = async () => {
      type(body.querySelector<HTMLInputElement>('#confirm-name')!, 'generic-local');
      await settle(fixture);
    };
    const row = [...root.querySelectorAll('tbody tr')].find((r) => r.textContent?.includes('generic-local'))!;
    row.querySelector<HTMLButtonElement>('button[aria-label="Actions for generic-local"]')!.click();
    await settle(fixture);
    button(body.querySelector<HTMLElement>('.menu')!, 'Delete').click();
    await settle(fixture);
    await ask();
    button(body, 'Delete repository').click();
    await settle(fixture);

    // Asked again with the detach option.
    await ask();
    body.querySelector<HTMLInputElement>('[role="dialog"] input[type="checkbox"]')!.click();
    await settle(fixture);
    button(body, 'Delete repository').click();
    await settle(fixture);

    // The names the repository's claims kept, with the delete's own title and button.
    expect(body.querySelector('[role="dialog"] h2')?.textContent?.trim()).toBe('Let other members answer for these names?');
    expect([...body.querySelectorAll('[data-testid="shadowing-shadowed"] li')].map((li) => li.textContent?.trim())).toEqual(['acme-x']);
    const confirm = body.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!;
    expect(confirm.textContent?.trim()).toBe('Delete repository');
    confirm.click();
    await settle(fixture);

    const calls = (get(RepositoriesApi) as FakeRepositoriesApi).deleteCalls;
    expect(calls.map((c) => [c.detach, c.confirmShadowing])).toEqual([
      [false, null],
      [true, null],
      [true, 'c'.repeat(64)],
    ]);
    expect(new Set(calls.map((c) => c.idempotencyKey)).size).toBe(3);
    expect(text(root)).toContain('Deleting');
  });

  it('R-UI-167 a repository deleted from its row leaves the remembered places at once, and opening it while its job runs records nothing', async () => {
    const store = 'quader.frequent.00000000-0000-0000-0000-000000000001';
    browserStorage.clear('local');
    const { root, fixture, get } = await renderScreen(RepositoryList, {
      setup: (get) => {
        const entries = ['web/generic-local', 'web/releases'].map((id, i) => ({ id, visits: 1, last: 1000 - i }));
        browserStorage.set('local', store, JSON.stringify({ repositories: entries, projects: [] }));
        (get(RepositoriesApi) as FakeRepositoriesApi).deleteResult = {
          done: false,
          job: { id: 'job-1', kind: 'repository-delete', state: 'queued', href: '/api/v1/system/jobs/job-1' },
        };
      },
    });
    const remembered = () => get(FrequentPlaces).recentRepositories().map((v) => v.id);
    const row = [...root.querySelectorAll('tbody tr')].find((r) => r.textContent?.includes('generic-local'))!;
    row.querySelector<HTMLButtonElement>('button[aria-label="Actions for generic-local"]')!.click();
    await settle(fixture);
    const body = root.ownerDocument.body;
    button(body.querySelector<HTMLElement>('.menu')!, 'Delete').click();
    await settle(fixture);
    type(body.querySelector<HTMLInputElement>('#confirm-name')!, 'generic-local');
    await settle(fixture);
    button(body, 'Delete repository').click();
    await settle(fixture);
    expect(remembered()).toEqual(['web/releases']);

    row.querySelector<HTMLAnchorElement>('th a')!.click();
    await settle(fixture);
    expect(remembered()).toEqual(['web/releases']);
    browserStorage.clear('local');
  });
});
