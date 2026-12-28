import { afterEach } from 'vitest';
import { ApiError } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { BrowserStorage } from '../../core/storage';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { ProjectsHome } from './projects-home';

/** The fakes' signed-in principal (`alice`). */
const ALICE = '00000000-0000-0000-0000-000000000001';

/** Stores visits of repositories as the search's store keeps them, newest last visit first in the array's order of `last`. */
function visited(...refs: string[]): void {
  const now = Date.now();
  const repositories = refs.map((id, i) => ({ id, visits: 1, last: now - i * 1000 }));
  new BrowserStorage().set('local', `quader.frequent.${ALICE}`, JSON.stringify({ repositories, projects: [] }));
}

afterEach(() => new BrowserStorage().clear('local'));

describe('Start page', () => {
  it('R-UI-067 R-UI-041 names each project by its display name with the key under it, once', async () => {
    const { root } = await renderScreen(ProjectsHome);
    const heads = [...root.querySelectorAll('thead th')].map((th) => text(th));
    expect(heads.some((h) => h.startsWith('Key'))).toBe(false);
    expect(heads.some((h) => h.startsWith('Display name'))).toBe(false);
    const first = root.querySelector('tbody th[scope="row"]');
    expect(first?.querySelector('.secondary')?.getAttribute('translate')).toBe('no');
    await expectAccessible(root);
  });

  it('R-UI-292 the level and the size are the facts of a compact card, the size with its meter under the figure in the table; the counts and the role keep their names', async () => {
    const { root } = await renderScreen(ProjectsHome, {
      setup: (get) => {
        const fake = get(ProjectsApi) as FakeProjectsApi;
        fake.projects = fake.projects.map((p, i) => (i === 0 ? { ...p, logicalBytes: 9 * 2 ** 20, quotaBytes: 10 * 2 ** 20 } : p));
      },
    });
    expect(root.querySelector('quader-data-table')!.classList.contains('fact-cards')).toBe(true);
    const row = root.querySelector('tbody tr')!;
    const cells = [...row.querySelectorAll('td')];
    expect(cells.filter((c) => c.hasAttribute('data-fact')).map((c) => c.className)).toEqual(['level', 'num']);
    expect(cells.filter((c) => c.hasAttribute('data-label')).map((c) => c.getAttribute('data-label'))).toEqual(['Your role', 'Repositories', 'Members']);
    expect(row.querySelector('td.num[data-fact] quader-quota-size')!.classList.contains('under')).toBe(true);
    expect(row.querySelector('td.num[data-fact] quader-storage-meter')).not.toBeNull();
  });

  it("R-UI-292 R-UI-190 the built-in project's level, the bare dash, is left off its card's line of facts; another project's level stays", async () => {
    const { root } = await renderScreen(ProjectsHome, {
      setup: (get) => {
        const fake = get(ProjectsApi) as FakeProjectsApi;
        fake.projects = [sampleProject({ key: 'upstream', displayName: 'Upstream', owners: [], members: 0, logicalBytes: 0 }), ...fake.projects];
      },
    });
    const level = (key: string) =>
      [...root.querySelectorAll('tbody tr')].find((tr) => tr.querySelector('th')!.textContent!.includes(key))!.querySelector('td.level')!;
    // The dash says nothing without its column's name (Q-UI-1050): the card leaves it out and shows the size alone. Heard in the table.
    expect(level('upstream').hasAttribute('data-empty')).toBe(true);
    expect(text(level('upstream'))).toContain('Each registry has its own visibility.');
    expect(level('web').hasAttribute('data-empty')).toBe(false);
  });

  it('R-UI-166 the start page is the list of projects under one heading: no Recently opened, no address field, no Set up client', async () => {
    const { root, fixture, get } = await renderScreen(ProjectsHome, { setup: () => visited('web/generic-local', 'web/releases') });
    await settle(fixture);
    expect([...root.querySelectorAll('h1, h2')].map((h) => `${h.tagName} ${text(h)}`)).toEqual(['H1 Projects']);
    expect(text(root)).not.toContain('Recently opened');
    expect(root.querySelector('quader-address-field')).toBeNull();
    expect([...root.querySelectorAll('a, button')].some((a) => text(a) === 'Set up client')).toBe(false);
    // The start page resolves no remembered repository: that is the side bar's (R-UI-167).
    expect((get(RepositoriesApi) as FakeRepositoriesApi).listFilters.filter((f) => f.name)).toEqual([]);
  });

  it('R-UI-166 the sentence under the title says what the page is for, for a caller with projects, without one and anonymous', async () => {
    const description = (root: HTMLElement) => root.querySelector('.page-header-description')?.textContent?.trim() ?? null;
    const member = await renderScreen(ProjectsHome);
    expect(description(member.root)).toBe('Find a project and explore the repositories and packages it holds.');

    const none = await renderScreen(ProjectsHome, { setup: (get) => ((get(ProjectsApi) as FakeProjectsApi).projects = []) });
    await settle(none.fixture);
    // The empty list says how to get a project; the header adds nothing.
    expect(description(none.root)).toBeNull();
    expect(text(none.root)).toContain('You are not a member of a project yet.');

    const anonymous = await renderScreen(ProjectsHome, {
      setup: (get) => ((get(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, null, null)),
    });
    await settle(anonymous.fixture);
    expect(description(anonymous.root)).toBe('The projects with public content. Sign in to see your own.');
  });

  it('R-UI-098 the start page has no package search of its own: the top bar\'s field is the one search', async () => {
    const { root } = await renderScreen(ProjectsHome);
    // The one field of the page filters its list of projects (Q-UI-421); none searches packages.
    expect([...root.querySelectorAll('input[type="search"]')].map((i) => i.getAttribute('aria-label'))).toEqual(['Filter projects']);
    expect(text(root)).not.toContain('Find a package');
  });

  it('R-UI-146 a project the caller sees through a system role shows the dash as its role, and one without a description the dash too', async () => {
    const { root, fixture } = await renderScreen(ProjectsHome, {
      setup: (get) => {
        const fake = get(ProjectsApi) as FakeProjectsApi;
        fake.projects = fake.projects.map((p) => ({ ...p, role: undefined, description: '' }));
      },
    });
    await settle(fixture);
    const heads = [...root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''));
    const cells = [...root.querySelectorAll('tbody tr:first-child > td')];
    for (const column of ['Your role', 'Description']) {
      const cell = cells[heads.findIndex((h) => h.startsWith(column)) - 1]!;
      expect(cell.querySelector('quader-no-value'), column).not.toBeNull();
    }
  });

  it('R-UI-041 keeps the projects of one level, without the built-in one', async () => {
    const key = (tr: Element) => tr.querySelector('.secondary')!.textContent!.trim();
    const { root, fixture } = await renderScreen(ProjectsHome, {
      setup: (g) => {
        (g(ProjectsApi) as FakeProjectsApi).projects = [
          sampleProject(),
          sampleProject({ key: 'docs', displayName: 'Docs', visibility: 'public' }),
          sampleProject({ key: 'upstream', displayName: 'Upstream', visibility: 'public', owners: [] }),
        ];
      },
    });
    await settle(fixture);
    const select = root.querySelector<HTMLSelectElement>('[data-testid="projects-visibility"]')!;
    expect(select.labels![0]!.textContent).toContain('Visibility');
    const choose = async (value: string) => {
      select.value = value;
      select.dispatchEvent(new Event('change'));
      await settle(fixture);
      return [...root.querySelectorAll('tbody tr')].map(key);
    };
    expect(await choose('public')).toEqual(['docs']);
    expect(await choose('internal')).toEqual([]);
    expect(text(root)).toContain('No project matches.');
    expect(await choose('')).toEqual(['upstream', 'docs', 'web']);
    await expectAccessible(root);
  });

  it('R-UI-041 offers no choice of a level where every project seen has the same one', async () => {
    const { root, fixture } = await renderScreen(ProjectsHome, {
      setup: (g) => {
        (g(ProjectsApi) as FakeProjectsApi).projects = [sampleProject(), sampleProject({ key: 'upstream', displayName: 'Upstream', visibility: 'public', owners: [] })];
      },
    });
    await settle(fixture);
    expect(root.querySelector('[data-testid="projects-visibility"]')).toBeNull();
  });

  it('R-UI-095 an anonymous visitor sees the public projects without a role column', async () => {
    const { root, fixture } = await renderScreen(ProjectsHome, {
      setup: (get) => ((get(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, null, null)),
    });
    await settle(fixture);
    expect(text(root.querySelector('caption')!)).toBe('Public projects');
    const heads = [...root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''));
    expect(heads.some((h) => h.startsWith('Your role'))).toBe(false);
    await expectAccessible(root);
  });
});
