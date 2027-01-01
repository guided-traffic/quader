import { ComponentFixture } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { StorageQuotaApi } from '../../api/storage-quota-api';
import { FakeStorageQuotaApi } from '../../api/testing/fakes-storage-quota';
import { Project, ProjectsApi } from '../../api/projects-api';
import { seriousViolations } from '../../testing/axe';
import { answerOf, buttonByText, choosePrincipal, expectAccessible, renderScreen, settle, text, type, typeInto } from '../../testing/screen';
import { ProjectSettings } from './project-settings';
import { ProjectPoliciesPage, ProjectServiceAccountsPage } from './project-list-pages';
import { ProjectsHome } from './projects-home';
import { BrowserStorage } from '../../core/storage';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

/** A caller without any capability that is Owner of `web` (Q-AUTHZ-181). */
function asProjectAdministrator() {
  return (get: <A>(token: abstract new (...args: never[]) => A) => A): void => {
    (get(SessionApi) as FakeSessionApi).meResult = {
      roles: [],
      capabilities: [],
      principals: ['user:alice'],
      projects: [{ key: 'web', role: 'owner' }],
    };
  };
}

/** Ticks **Show Owners** in the head of the start page (Q-UI-1041). */
async function showDetails(r: { root: HTMLElement; fixture: ComponentFixture<unknown> }): Promise<void> {
  const box = [...r.root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].find((i) =>
    text(i.closest('label') ?? i.parentElement!).includes('Show Owners'),
  )!;
  box.click();
  await settle(r.fixture);
}

const headsOf = (root: HTMLElement): string[] => [...root.querySelectorAll('thead th')].map((h) => text(h).replace(/info$/, '').trim());

describe('The start page holds what the admin area\'s list of projects held (R-UI-041, the owner\'s T-25)', () => {
  // The choice of the columns is kept in the browser per viewer (Q-UI-1041): each case starts without it.
  beforeEach(() => new BrowserStorage().clear('local'));
  afterEach(() => new BrowserStorage().clear('local'));

  it('R-UI-041 R-UI-146 a holder of projects:read sees the size and adds the Owners on demand; the role stays, and axe passes', async () => {
    const r = await renderScreen(ProjectsHome, {
      setup: (get) => {
        (get(ProjectsApi) as FakeProjectsApi).projects = [
          sampleProject({ repositories: 2, role: 'owner' }),
          sampleProject({ key: 'data', displayName: 'Data', owners: [], members: 0 }),
        ];
      },
    });
    // The size needs no click (the owner, 2026-12-03: "Die größe aller Artefakte zusammen für ein projekt fehlt").
    expect(headsOf(r.root)).toEqual(['Project', 'Description', 'Visibility', 'Your role', 'Repositories', 'Members', 'Size']);
    await showDetails(r);
    expect(headsOf(r.root)).toEqual(['Project', 'Description', 'Visibility', 'Your role', 'Owners', 'Repositories', 'Members', 'Size']);
    const row = [...r.root.querySelectorAll('tbody tr')].find((x) => text(x).includes('Web platform'))!;
    // The Owners are named, not referenced (UI-A-27).
    expect(text(row)).toContain('web-leads');
    expect(text(row)).not.toContain('group:web-leads');
    await expectAccessible(r.root);
  });

  it('R-UI-146 the counts and the size stand at their column\'s end; no Owners is the dash', async () => {
    const r = await renderScreen(ProjectsHome, {
      setup: (get) => {
        (get(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ key: 'data', displayName: 'Data', owners: [], members: 0 })];
      },
    });
    await showDetails(r);
    const heads = [...r.root.querySelectorAll('thead th')].map((h) => [text(h).replace(/info$/, '').trim(), h.classList.contains('num')]);
    expect(heads.filter(([, num]) => num).map(([label]) => label)).toEqual(['Repositories', 'Members', 'Size']);
    const row = r.root.querySelector('tbody tr')!;
    expect(row.querySelectorAll('td.num')).toHaveLength(3);
    // No Owners and, for this caller, no role: each the dash.
    expect(row.querySelectorAll('td quader-no-value')).toHaveLength(2);
  });

  it('R-AUTHZ-026 a project whose members the caller may not list shows the dash in Members, never 0', async () => {
    const visited = sampleProject({ key: 'open', displayName: 'Open', visibility: 'public' });
    delete visited.members;
    const r = await renderScreen(ProjectsHome, {
      capabilities: [],
      setup: (get) => {
        (get(ProjectsApi) as FakeProjectsApi).projects = [visited];
      },
    });
    const column = headsOf(r.root).indexOf('Members');
    const cell = [...r.root.querySelector('tbody tr')!.querySelectorAll('th, td')][column]!;
    expect(cell.querySelector('quader-no-value')).toBeTruthy();
    expect(text(cell)).not.toContain('0');
  });

  it('R-UI-041 R-STOR-049 shows the gross size of each project without a click, the exact bytes its title', async () => {
    const r = await renderScreen(ProjectsHome, {
      setup: (get) => {
        (get(ProjectsApi) as FakeProjectsApi).projects = [
          sampleProject({ logicalBytes: 3 * 1024 ** 3 }),
          sampleProject({ key: 'data', displayName: 'Data', logicalBytes: 0 }),
        ];
      },
    });
    const column = headsOf(r.root).indexOf('Size');
    expect(column).toBeGreaterThan(-1);
    const cells = (row: Element): Element[] => [...row.querySelectorAll('th, td')];
    const rows = [...r.root.querySelectorAll('tbody tr')];
    const data = rows.find((x) => text(x).includes('Data'))!;
    const web = rows.find((x) => text(x).includes('Web platform'))!;
    expect(text(cells(data)[column]!)).toBe('0 B');
    expect(text(cells(web)[column]!)).toBe('3.0 GiB');
    expect(cells(web)[column]!.getAttribute('title')).toBe('3,221,225,472\u00a0B');
  });

  it('R-UI-041 the choice of the Owners is kept for the viewer, and a plain user is offered no Owners', async () => {
    const first = await renderScreen(ProjectsHome);
    await showDetails(first);
    const again = await renderScreen(ProjectsHome);
    expect(headsOf(again.root)).toContain('Owners');

    const plain = await renderScreen(ProjectsHome, { capabilities: [] });
    expect(text(plain.root)).not.toContain('Show Owners');
    expect(headsOf(plain.root)).not.toContain('Owners');
  });

  it('R-UI-041 R-STOR-049 a plain user and an anonymous visitor see the size the API counts for them, without a click', async () => {
    // The figure is the caller's share, counted by the API over the repositories it reads (Q-STOR-545): the list shows it as answered.
    const share = (get: <A>(token: abstract new (...args: never[]) => A) => A): void => {
      (get(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ visibility: 'public', repositories: 2, logicalBytes: 1200 })];
    };
    const plain = await renderScreen(ProjectsHome, { capabilities: [], setup: share });
    expect(headsOf(plain.root)).toEqual(['Project', 'Description', 'Visibility', 'Your role', 'Repositories', 'Members', 'Size']);
    const cell = plain.root.querySelector('tbody tr')!.querySelectorAll('td.num')[2]!;
    expect(text(cell)).toBe('1.2 KiB');
    expect(cell.getAttribute('title')).toBe('1,200\u00a0B');
    const help = [...plain.root.querySelectorAll<HTMLElement>('.help-sign')].find((b) => b.getAttribute('aria-label') === 'About the column Size')!;
    const described = (help.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '');
    expect(described.join(' ')).toContain("the project's repositories you can read");

    const anonymous = await renderScreen(ProjectsHome, {
      setup: (get) => {
        share(get);
        (get(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, null, null);
      },
    });
    await settle(anonymous.fixture);
    expect(headsOf(anonymous.root)).toEqual(['Project', 'Description', 'Visibility', 'Repositories', 'Members', 'Size']);
    expect(text(anonymous.root.querySelector('tbody tr')!.querySelectorAll('td.num')[2]!)).toBe('1.2 KiB');
  });

  it('R-UI-041 an Owner without projects:write reads the list and is offered no New project', async () => {
    const { root } = await renderScreen(ProjectsHome, { capabilities: [], setup: asProjectAdministrator() });
    expect([...root.querySelectorAll('button')].some((b) => text(b) === 'New project')).toBe(false);
    expect(text(root)).toContain('Web platform');
  });

  it('R-UI-041 R-AUTHZ-026 R-UI-150 R-UI-152 creates a project with a first Owner group chosen from the search, then opens it', async () => {
    const { fixture, root, get } = await renderScreen(ProjectsHome);
    buttonByText(root, 'New project').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-project-dialog') as HTMLElement;
    typeInto(dialog, 'Key', 'team-a');
    typeInto(dialog, 'Display name', 'Team A');
    await choosePrincipal(fixture, dialog, 'First Owners', 'leads', 'web-leads');
    await answerOf(fixture, () => buttonByText(dialog, 'Create project').click());
    const api = get(ProjectsApi) as FakeProjectsApi;
    expect(api.calls).toEqual(['create team-a']);
    expect(api.keys).toHaveLength(1);
    expect(api.projects.find((x) => x.key === 'team-a')?.owners).toEqual(['group:web-leads']);
  });

  it('R-UI-041 a key that does not match the pattern is refused before any request', async () => {
    const { fixture, root, get } = await renderScreen(ProjectsHome);
    buttonByText(root, 'New project').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-project-dialog') as HTMLElement;
    typeInto(dialog, 'Key', 'Team_A');
    buttonByText(dialog, 'Create project').click();
    await settle(fixture);
    expect(text(dialog)).toContain('The key does not match the pattern.');
    expect((get(ProjectsApi) as FakeProjectsApi).calls).toEqual([]);
  });
});

describe('Project settings (R-UI-041)', () => {
  it('R-UI-041 shows the facts of the project and passes axe', async () => {
    const { root } = await renderScreen(ProjectSettings, { inputs: { project: 'web' } });
    expect(root.querySelector<HTMLInputElement>('input[name="displayName"]')!.value).toBe('Web platform');
    expect(text(root)).toContain('group:web-leads');
    expect([...root.querySelectorAll('h2')].some((h) => text(h).endsWith('Details'))).toBe(true);
    // The members, repositories, policies and service accounts have screens of their own (Q-UI-129).
    for (const heading of ['Members', 'Repositories', 'Permission policies', 'Service accounts']) {
      expect([...root.querySelectorAll('h2')].some((h) => text(h) === heading)).toBe(false);
    }
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTHZ-026 the Owners the API withholds have no line and are not announced; a project without an Owner says so', async () => {
    const owners = async (value: Project['owners']): Promise<{ line: string | null; announced: boolean }> => {
      const { root } = await renderScreen(ProjectSettings, {
        inputs: { project: 'web' },
        setup: (g) => {
          (g(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ owners: value })];
        },
      });
      const term = [...root.querySelectorAll('dt')].find((t) => text(t) === 'Owners');
      const hints = [...root.querySelectorAll('.hint')].map((h) => text(h)).filter((h) => h.endsWith('what it holds.'));
      expect(hints.length).toBe(1);
      return { line: term ? text(term.nextElementSibling!) : null, announced: hints[0]!.includes('owns the project') };
    };
    expect(await owners(null)).toEqual({ line: null, announced: false });
    expect(await owners([])).toEqual({ line: 'None yet.', announced: true });
    expect(await owners(['group:web-leads'])).toEqual({ line: 'group:web-leads', announced: true });
  });

  it('R-STOR-049 shows the gross size of the project with the exact bytes and what they count', async () => {
    // The storage quota's read counts every repository of the project (R-STOR-029); a caller who may not read it (403) sees the
    // project's own figure, the sum over the repositories it reads (Q-STOR-545).
    const { root } = await renderScreen(ProjectSettings, {
      inputs: { project: 'web' },
      setup: (g) => {
        (g(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ logicalBytes: 1_610_612_736 })];
        (g(StorageQuotaApi) as FakeStorageQuotaApi).forbidden.add('web');
      },
    });
    const terms = [...root.querySelectorAll('dt')];
    const size = terms.find((t) => text(t) === 'Size');
    expect(size).toBeTruthy();
    const value = size!.nextElementSibling!;
    expect(text(value)).toBe('1.5 GiB');
    expect(value.getAttribute('title')).toContain('1,610,612,736\u00a0bytes, gross');
    expect(value.getAttribute('title')).toContain('also where the store keeps one copy for several');
  });

  it('R-AUTHZ-026 the Contents count only what the caller may list: nothing stands for a figure the answer leaves out', async () => {
    // The counts as read: each count's text, joined as the separator of the component's style shows them (the render checks it).
    const contents = async (project: Project): Promise<string> => {
      const { root } = await renderScreen(ProjectSettings, {
        inputs: { project: 'web' },
        setup: (g) => {
          (g(ProjectsApi) as FakeProjectsApi).projects = [project];
        },
      });
      const term = [...root.querySelectorAll('dt')].find((t) => text(t) === 'Contents')!;
      const counts = [...term.nextElementSibling!.querySelectorAll('span')];
      return counts.map((c) => text(c)).join(', ');
    };
    // A plain member reads the members, not the service accounts and the policies, which only an Owner may list.
    const plain = sampleProject({ members: 1, repositories: 2 });
    delete plain.serviceAccounts;
    delete plain.policies;
    expect(await contents(plain)).toBe('1 member, 2 repositories');
    // An Owner reads every figure, a zero one included.
    expect(await contents(sampleProject({ members: 3, repositories: 1, policies: 0, serviceAccounts: 1 }))).toBe(
      '3 members, 1 repository, 0 policies, 1 service account',
    );
    // A caller who may list none of them reads the repositories alone.
    const none = sampleProject({ repositories: 0 });
    delete none.members;
    delete none.serviceAccounts;
    delete none.policies;
    expect(await contents(none)).toBe('0 repositories');
  });

  it('R-UI-041 the settings are edited in place: the key is read-only and Save changes waits for a change', async () => {
    const { fixture, root, get } = await renderScreen(ProjectSettings, { inputs: { project: 'web' } });
    expect(root.querySelector<HTMLInputElement>('input[name="key"]')!.readOnly).toBe(true);
    const save = buttonByText(root, 'Save changes') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    typeInto(root, 'Display name', 'The web team');
    await settle(fixture);
    expect(save.disabled).toBe(false);
    await answerOf(fixture, () => save.click());
    const api = get(ProjectsApi) as FakeProjectsApi;
    expect(api.calls.some((c) => c.startsWith('replace web'))).toBe(true);
    expect(save.disabled).toBe(true);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-041 R-UI-042 a save sends If-Match; a 412 opens the conflict dialog', async () => {
    const { fixture, root, get } = await renderScreen(ProjectSettings, { inputs: { project: 'web' } });
    const api = get(ProjectsApi) as FakeProjectsApi;
    // Someone else changes the project while the page is open.
    api.bump('web');
    typeInto(root, 'Display name', 'Web crew');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save changes').click());
    expect(api.ifMatch).toEqual(['"1"']);
    expect(overlay().querySelector('quader-conflict-dialog')).toBeTruthy();
  });

  it('R-UI-041 a settings section folds and says whether it is open', async () => {
    const { fixture, root } = await renderScreen(ProjectSettings, { inputs: { project: 'web' } });
    const toggle = buttonByText(root, 'Advanced');
    const region = root.querySelector<HTMLElement>(`#${toggle.getAttribute('aria-controls')}`)!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(region.classList.contains('open')).toBe(false);
    toggle.click();
    await settle(fixture);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(region.classList.contains('open')).toBe(true);
  });

  it('R-UI-041 delete is offered only for an empty project, with the reason otherwise', async () => {
    const { root } = await renderScreen(ProjectSettings, {
      inputs: { project: 'web' },
      setup: (g) => {
        (g(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ serviceAccounts: 1 })];
      },
    });
    expect((buttonByText(root, 'Delete project') as HTMLButtonElement).disabled).toBe(true);
    expect(text(root)).toContain('no repository and no service account belongs to it');
  });

  it('R-UI-041 deletes an empty project after the key is typed', async () => {
    const { fixture, root, get } = await renderScreen(ProjectSettings, { inputs: { project: 'web' } });
    buttonByText(root, 'Delete project').click();
    await settle(fixture);
    const confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    type(confirm.querySelector<HTMLInputElement>('#confirm-name')!, 'web');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(confirm, 'Delete project').click());
    expect((get(ProjectsApi) as FakeProjectsApi).calls).toEqual(['delete web']);
  });

  it('R-UI-041 explains 409 project_not_empty when something arrived since the page was read', async () => {
    const { fixture, root, get } = await renderScreen(ProjectSettings, { inputs: { project: 'web' } });
    const api = get(ProjectsApi) as FakeProjectsApi;
    api.failure = new (await import('../../api/problem')).ApiError(409, { code: 'project_not_empty' }, 'req-1');
    buttonByText(root, 'Delete project').click();
    await settle(fixture);
    const confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    type(confirm.querySelector<HTMLInputElement>('#confirm-name')!, 'web');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(confirm, 'Delete project').click());
    expect(text(root)).toContain('still has repositories or service accounts');
  });

  it('R-UI-041 R-AUTHZ-026 an Owner edits the project but cannot delete it', async () => {
    const { root } = await renderScreen(ProjectSettings, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: asProjectAdministrator(),
    });
    expect(root.textContent).toContain('Save changes');
    expect(root.textContent).not.toContain('Delete project');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-041 the auditor reads the project and the edit action says whom to ask', async () => {
    const { root } = await renderScreen(ProjectSettings, {
      inputs: { project: 'web' },
      capabilities: ['projects:read'],
      setup: (g) => {
        (g(SessionApi) as FakeSessionApi).meResult = { roles: ['auditor'], capabilities: ['projects:read'] };
      },
    });
    // A project's screen names its Owners, not the capability (Q-UI-318).
    expect(text(root)).toMatch(/Read only\. (Ask .+, an Owner of web, to change this|An Owner of web can change this)\./);
    expect(text(root)).not.toContain('projects:write');
    expect(root.textContent).not.toContain('Save changes');
    expect(root.querySelector<HTMLInputElement>('input[name="displayName"]')!.readOnly).toBe(true);
  });

  it('R-UI-041 a project that is not visible answers 404 and says so', async () => {
    const { root } = await renderScreen(ProjectSettings, { inputs: { project: 'nope' } });
    expect(text(root)).toContain('does not exist, or you may not see it');
  });
});

describe('The lists of a project (R-UI-041, R-AUTHZ-026)', () => {
  it('R-UI-041 an Owner creates policies in the project and service accounts', async () => {
    const { root } = await renderScreen(ProjectPoliciesPage, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: asProjectAdministrator(),
    });
    expect(buttonByText(root, 'Create policy').getAttribute('href')).toBe('/projects/web/policies/new');
    expect(text(root)).toContain('The project has no permission policy yet.');
    expect(await seriousViolations(root)).toEqual([]);
    const accounts = await renderScreen(ProjectServiceAccountsPage, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: asProjectAdministrator(),
    });
    expect((buttonByText(accounts.root, 'Create service account') as HTMLButtonElement).disabled).toBe(false);
    expect(text(accounts.root)).toContain('The project has no service account yet.');
  });

  it('R-UI-041 the auditor reads and every create action says what is missing', async () => {
    const { root } = await renderScreen(ProjectPoliciesPage, {
      inputs: { project: 'web' },
      capabilities: ['projects:read', 'policies:read'],
      setup: (g) => {
        (g(SessionApi) as FakeSessionApi).meResult = { roles: ['auditor'], capabilities: ['projects:read', 'policies:read'] };
      },
    });
    expect(text(root)).toContain('Read only: changing this needs the permission policies:write');
  });
});
