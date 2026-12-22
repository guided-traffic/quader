import { provideHttpClient } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { App } from './app';
import { routes } from './app.routes';
import { ApiError } from './api/problem';
import { ProjectsApi } from './api/projects-api';
import { SessionApi } from './api/session-api';
import { FakeSessionApi, provideFakeApis } from './api/testing/fakes';
import { FakeProjectsApi, sampleProject } from './api/testing/fakes-projects';
import { Layout } from './core/layout';
import { BrowserStorage } from './core/storage';
import { QuaderTitleStrategy } from './core/title-strategy';
import { seriousViolations } from './testing/axe';

type Me = Exclude<FakeSessionApi['meResult'], ApiError>;

async function render(url: string, me?: Me, setup?: (projects: FakeProjectsApi) => void, keepStorage = false) {
  if (!keepStorage) new BrowserStorage().clear('local');
  TestBed.resetTestingModule();
  await TestBed.configureTestingModule({
    imports: [App],
    providers: [
      provideRouter(routes, withComponentInputBinding()),
      { provide: TitleStrategy, useExisting: QuaderTitleStrategy },
      provideHttpClient(),
      ...provideFakeApis(),
      // jsdom has no viewport: the sidebar is pinned.
      { provide: Layout, useValue: { pinned: signal(true) } },
    ],
  }).compileComponents();
  if (me) (TestBed.inject(SessionApi) as FakeSessionApi).meResult = me;
  setup?.(TestBed.inject(ProjectsApi) as FakeProjectsApi);
  const fixture = TestBed.createComponent(App);
  await TestBed.inject(Router).navigateByUrl(url);
  await settleApp(fixture);
  return { fixture, root: fixture.nativeElement as HTMLElement };
}

async function settleApp(fixture: { whenStable(): Promise<unknown>; detectChanges(): void }): Promise<void> {
  for (let i = 0; i < 6; i++) {
    await fixture.whenStable();
    fixture.detectChanges();
  }
}

const navLabels = (root: HTMLElement): string[] =>
  [...root.querySelectorAll('nav[aria-label] .nav-label')].map((l) => l.textContent?.trim() ?? '');

const TWO = (api: FakeProjectsApi): void => {
  api.projects = [sampleProject(), sampleProject({ key: 'data', displayName: 'Data' })];
};

const OWNER: Me = {
  roles: [],
  capabilities: [],
  principals: ['user:alice'],
  projects: [{ key: 'web', role: 'owner' }],
};
const READER: Me = { ...OWNER, projects: [{ key: 'web', role: 'reader' }] };

describe('The project is the context of the content (R-UI-041)', () => {
  it('R-UI-041 a caller with exactly one project starts in it, with the project sidebar', async () => {
    const { root } = await render('/', OWNER);
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories');
    expect(root.querySelector('.project-switcher .switcher-name')?.textContent).toContain('Web platform');
    // A name longer than the side bar is cut with an ellipsis: its title offers it whole (R-UI-171).
    expect(root.querySelector('.project-switcher .switcher-name')?.getAttribute('title')).toBe('Web platform');
    // The button names the project without its visibility icon, so the name keeps the side bar's room (Q-UI-2495).
    expect(root.querySelector('.project-switcher .switcher-button quader-visibility-icon')).toBeNull();
    expect(navLabels(root)).toEqual([
      'Repositories',
      'Packages',
      'Vulnerabilities',
      'Access',
      'Members',
      'Permission policies',
      'Service accounts',
      // The project's usage for its Owner (R-UI-180).
      'Usage',
      'CI identity',
      'Settings',
    ]);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-041 a caller with several projects starts on the list of them, and an entry opens the project', async () => {
    const { fixture, root } = await render('/', undefined, TWO);
    expect(TestBed.inject(Router).url).toBe('/projects');
    expect(root.querySelector('main h1')?.textContent?.trim()).toBe('Projects');
    // A project is named by its display name, with its key under it (Q-UI-311).
    expect([...root.querySelectorAll('main tbody tr th .secondary')].map((t) => t.textContent?.trim())).toEqual(['data', 'web']);
    // Outside a project the sidebar is the start sidebar, without a switcher.
    expect(root.querySelector('.project-switcher')).toBeNull();
    // The fake session reads the audit log: its entry under Security audit (R-UI-037).
    expect(navLabels(root)).toEqual(['Projects', 'Repositories', 'Guides', 'Audit log']);
    root.querySelector<HTMLAnchorElement>('main tbody a[href="/projects/data"]')!.click();
    await settleApp(fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/data/repositories');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('a caller without a project is told how to get one', async () => {
    const { root } = await render('/', { roles: [], capabilities: [], principals: ['user:alice'], projects: [] }, (api) => {
      api.projects = [];
    });
    expect(TestBed.inject(Router).url).toBe('/projects');
    expect(root.querySelector('main')?.textContent).toContain('You are not a member of a project yet');
  });

  it('R-UI-041 the top bar has no project filter any more', async () => {
    const { root } = await render('/', undefined, TWO);
    expect(root.querySelector('button.project-button')).toBeNull();
    expect(root.querySelector('header')?.textContent).not.toContain('All projects');
  });

  it('R-UI-041 a reader sees the project without the screens that need the Owner role or a capability', async () => {
    const { root } = await render('/projects/web/packages', READER);
    // A plain user gets the content alone; members and settings are the About section of the list (Q-UI-317).
    expect(navLabels(root)).toEqual(['Repositories', 'Packages', 'Vulnerabilities']);
  });

  it('R-UI-002 the switcher is a disclosure: it lists the recent projects and the matches, narrows by typing and closes with Escape', async () => {
    const { fixture, root } = await render('/projects/web/packages', undefined, TWO);
    // Visiting a project remembers it.
    TestBed.inject(Router).navigateByUrl('/projects/data/packages');
    await settleApp(fixture);
    await TestBed.inject(Router).navigateByUrl('/projects/web/packages');
    await settleApp(fixture);
    const trigger = root.querySelector<HTMLButtonElement>('.switcher-button')!;
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    trigger.click();
    await settleApp(fixture);
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    const panel = root.querySelector('#project-switcher-panel')!;
    // The search field has the focus, not the button: a focused button lit its project mark in the accent (Q-UI-2568).
    expect(document.activeElement).toBe(panel.querySelector('input[type="search"]'));
    expect(panel.textContent).toContain('Recently opened');
    expect([...panel.querySelectorAll('a.switcher-item')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/data',
      '/projects/data',
      '/projects/web',
    ]);
    expect(panel.querySelector('a[aria-current="true"]')?.getAttribute('href')).toBe('/projects/web');
    // A name or a key longer than the panel is cut with an ellipsis: its title offers it whole (R-UI-171).
    const parts = [...panel.querySelectorAll('.switcher-item .switcher-name, .switcher-item .switcher-key')];
    expect(parts).toHaveLength(6);
    expect(parts.map((p) => p.getAttribute('title'))).toEqual(parts.map((p) => p.textContent?.trim()));
    expect(await seriousViolations(root)).toEqual([]);

    const search = panel.querySelector<HTMLInputElement>('input[type="search"]')!;
    search.value = 'dat';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await settleApp(fixture);
    expect([...panel.querySelectorAll('a.switcher-item')].map((a) => a.getAttribute('href'))).toEqual(['/projects/data']);
    search.value = 'zzz';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await settleApp(fixture);
    expect(panel.textContent).toContain('No project matches.');

    panel.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settleApp(fixture);
    expect(root.querySelector('#project-switcher-panel')).toBeNull();
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(trigger);
  });

  it('R-UI-002 choosing a project in the switcher opens it', async () => {
    const { fixture, root } = await render('/projects/web/members', undefined, TWO);
    root.querySelector<HTMLButtonElement>('.switcher-button')!.click();
    await settleApp(fixture);
    root.querySelector<HTMLAnchorElement>('#project-switcher-panel a[href="/projects/data"]')!.click();
    await settleApp(fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/data/repositories');
    expect(root.querySelector('#project-switcher-panel')).toBeNull();
    expect(root.querySelector('.switcher-name')?.textContent).toContain('Data');
  });

  it('R-UI-096 the recent projects are kept per signed-in principal in the search\'s store', async () => {
    await render('/projects/web/packages', undefined, TWO);
    const stored = JSON.parse(new BrowserStorage().get('local', 'quader.frequent.00000000-0000-0000-0000-000000000001') ?? '{}');
    expect(stored.projects.map((v: { id: string }) => v.id)).toEqual(['web']);
  });

  it('the breadcrumbs of a project screen read projects, the project, the section', async () => {
    const { root } = await render('/projects/web/repositories', undefined, TWO);
    const crumbs = [...root.querySelectorAll('nav.breadcrumbs li')].map((li) => li.textContent?.trim());
    expect(crumbs).toEqual(['Projects', 'web', 'Repositories']);
    expect([...root.querySelectorAll('nav.breadcrumbs a')].map((a) => a.getAttribute('href'))).toEqual(['/projects', '/projects/web']);
  });

  it('R-UI-020 inside a project the repository list has the columns repository, visibility, class and size, no client address and no project', async () => {
    const { root } = await render('/projects/web/repositories', undefined, TWO);
    const heads = [...root.querySelectorAll('main thead th')].map((th) => th.textContent?.replace(/info$/, '').trim());
    expect(heads).toEqual(['Repository', 'Visibility', 'Class', 'Size', 'Actions']);
    const row = root.querySelector('main tbody tr')!;
    expect(row.querySelector('td.level quader-visibility-icon')).toBeTruthy();
    expect(row.querySelector('td.class-cell .class-name')).toBeTruthy();
    expect(row.querySelector('th[scope="row"] .secondary:not(:last-child)')).toBeNull();
    expect(row.querySelector('td.project-cell')).toBeNull();
    expect(root.querySelector('main quader-address-field')).toBeNull();
    expect(heads).not.toContain('Last activity');
  });

  it('R-UI-102 R-UI-292 a row of a project\'s list offers Set up client for its repository as an icon button, and its key stands beside its format icon', async () => {
    const { root } = await render('/projects/web/repositories', undefined, TWO);
    const row = root.querySelector('main tbody tr')!;
    const name = row.querySelector('th[scope="row"] .icon-name')!;
    expect(name.querySelector(':scope > quader-format-mark')).toBeTruthy();
    expect(name.querySelector(':scope > .icon-name-text > a')?.textContent?.trim()).toBeTruthy();
    const setup = row.querySelector<HTMLAnchorElement>('td.actions a.btn')!;
    expect(setup.getAttribute('aria-label')).toMatch(/^Set up client for \S+$/);
    expect(setup.classList.contains('btn-icon')).toBe(true);
    expect(setup.getAttribute('href')).toMatch(/^\/projects\/web\/repositories\/[^/]+\/setup$/);
    expect(setup.classList.contains('btn-tertiary')).toBe(true);
  });
});

describe('The administration area (R-UI-041)', () => {
  it('R-UI-041 an Owner without any capability manages the project inside it and has no admin area', async () => {
    const { root } = await render('/projects/web/policies', OWNER);
    expect(root.querySelector('header a.admin-button')).toBeNull();
    expect(root.querySelector('#nav-admin')).toBeNull();
  });

  it('R-UI-041 a caller that administers no project and holds no capability sees no administration area', async () => {
    const { root } = await render('/projects', { roles: [], capabilities: [], principals: [], projects: [] });
    expect(root.querySelector('header a.admin-button')).toBeNull();
    expect(root.querySelector('#nav-admin')).toBeNull();
  });

  it('R-UI-041 the admin area has no Projects and no Repositories: they are entries of Your work, for the administrator and the auditor too', async () => {
    const admin = await render('/admin/dashboard');
    expect(navLabels(admin.root)).not.toContain('Projects');
    expect(navLabels(admin.root)).not.toContain('Repositories');
    expect(navLabels(admin.root)[0]).toBe('Dashboard');
    const auditor = await render('/projects', {
      roles: ['auditor'],
      capabilities: ['projects:read', 'repositories:read-config', 'audit:read'],
      principals: [],
      projects: [],
    });
    expect(navLabels(auditor.root).slice(0, 3)).toEqual(['Projects', 'Repositories', 'Guides']);
    // The old addresses are not found, and nothing redirects from them (R-UI-003).
    for (const url of ['/admin/projects', '/admin/repositories', '/admin/repositories/new', '/admin/repositories/new/npm']) {
      const old = await render(url);
      expect(old.root.querySelector('main h1')?.textContent?.trim(), url).toBe('Page not found');
      expect(TestBed.inject(Router).url, url).toBe(url);
    }
  });

  it('R-UI-041 a caller with projects:read and no entry of the admin area has no Admin button', async () => {
    const { root } = await render('/projects', { roles: [], capabilities: ['projects:read'], principals: [], projects: [] });
    expect(root.querySelector('header a.admin-button')).toBeNull();
    expect(root.querySelector('#nav-admin')).toBeNull();
  });

  it('R-UI-041 the lists across projects name the project in a column and link to it', async () => {
    const repositories = await render('/repositories');
    expect([...repositories.root.querySelectorAll('th[scope="col"]')].map((h) => h.textContent?.trim())).toContain('Project');
    expect(repositories.root.querySelector('tbody td.project-cell a[href="/projects/web"]')).toBeTruthy();
    expect(repositories.root.querySelector('tbody a[href^="/projects/web/repositories/"]')).toBeTruthy();
    expect(repositories.root.querySelector('tbody a[href="/projects/web"]')).toBeTruthy();
    // A page of the main area: the start side bar, no admin breadcrumb, no link into /admin (Q-UI-1040).
    expect(repositories.root.querySelector('#nav-admin')).toBeNull();
    expect([...repositories.root.querySelectorAll('main a')].some((a) => (a.getAttribute('href') ?? '').startsWith('/admin'))).toBe(false);
    const accounts = await render('/admin/service-accounts');
    expect([...accounts.root.querySelectorAll('th[scope="col"]')].map((h) => h.textContent?.trim())).toContain('Project');
    const policies = await render('/admin/permissions');
    expect([...policies.root.querySelectorAll('th[scope="col"]')].map((h) => h.textContent?.trim() ?? '')).toContainEqual(expect.stringMatching(/^Project/));
    // The audit log names a repository's project as the first part of its target, a link that opens it in a new tab (R-UI-037).
    const audit = await render('/admin/audit');
    const project = audit.root.querySelector<HTMLAnchorElement>('tbody th.target a[href="/projects/web"]')!;
    expect(project.getAttribute('target')).toBe('_blank');
  });
});
