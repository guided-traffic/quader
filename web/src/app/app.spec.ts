import { provideHttpClient } from '@angular/common/http';
import { WritableSignal, getDebugNode, signal } from '@angular/core';
import { CdkMenuTrigger } from '@angular/cdk/menu';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { App, currentRouteOf } from './app';
import { Navigation } from './core/navigation';
import { HELP_TOPICS } from './core/help-topics';
import { pages } from './features/search/search-model';
import { routes } from './app.routes';
import { FakePreferencesApi, FakeSessionApi, FakeSystemApi, provideFakeApis } from './api/testing/fakes';
import { PreferencesApi } from './api/preferences-api';
import { SystemApi } from './api/system-api';
import { ApiError } from './api/problem';
import { SessionApi, Whoami } from './api/session-api';
import { BannerStore } from './core/banner-store';
import { Layout } from './core/layout';
import { NavState } from './core/nav-state';
import { BrowserStorage } from './core/storage';
import { SessionStore } from './core/session-store';
import { PreferencesStore } from './core/preferences-store';
import { seriousViolations } from './testing/axe';
import { settle } from './testing/screen';
import { robotDataUri } from './shared/ui/robot';
import { IdentityApi } from './api/identity-api';
import { FakeIdentityApi, sampleUser } from './api/testing/access-fakes';
import { AvatarStore } from './core/avatar-store';

async function render(url = '/', setup?: (api: FakeSessionApi) => void, pinned?: boolean, keepStorage = false) {
  if (!keepStorage) new BrowserStorage().clear('local');
  await TestBed.configureTestingModule({
    imports: [App],
    providers: [
      provideRouter(routes, withComponentInputBinding()),
      provideHttpClient(),
      ...provideFakeApis(),
      // jsdom has no viewport: the sidebar is pinned unless a spec asks for the drawer.
      { provide: Layout, useValue: { pinned: signal(pinned ?? true) } },
    ],
  }).compileComponents();
  setup?.(TestBed.inject(SessionApi) as FakeSessionApi);
  const fixture = TestBed.createComponent(App);
  await TestBed.inject(Router).navigateByUrl(url);
  await fixture.whenStable();
  return { fixture, root: fixture.nativeElement as HTMLElement };
}

describe('App shell', () => {
  it('R-UI-002 renders header, navigation, main region and the first content screen', async () => {
    const { root } = await render();
    expect(root.querySelector('header.topbar')?.textContent).toContain('Quader');
    expect(root.querySelector('nav[aria-label]')).toBeTruthy();
    expect(root.querySelector('main#main')).toBeTruthy();
    // The caller has exactly one project: the start page sends the caller into it (Q-UI-129).
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories');
    expect(root.querySelector('main h1')?.textContent).toContain('Repositories');
  });

  it('R-UI-002 the skip link is the first focusable element and focuses the main heading', async () => {
    const { root } = await render();
    document.body.appendChild(root);
    const first = root.querySelector<HTMLElement>('a, button, [tabindex="0"]');
    expect(first?.classList.contains('skip-link')).toBe(true);
    first?.click();
    expect(document.activeElement?.tagName).toBe('H1');
    root.remove();
  });

  it('R-UI-002 shows the banner area only while an enabled banner is stored', async () => {
    const { fixture, root } = await render();
    expect(root.querySelector('quader-banner [role="region"]')).toBeNull();
    const api = TestBed.inject(SystemApi) as FakeSystemApi;
    api.bannerResult = { enabled: true, severity: 'warning', message: 'Maintenance tonight' };
    await TestBed.inject(BannerStore).refresh();
    fixture.detectChanges();
    const banner = root.querySelector('quader-banner [role="region"]');
    expect(banner?.getAttribute('aria-label')).toBeTruthy();
    expect(banner?.textContent).toContain('Maintenance tonight');
  });

  it('R-UI-001 shows the not-found page for an unknown route', async () => {
    const { fixture, root } = await render();
    await TestBed.inject(Router).navigateByUrl('/no/such/page');
    await fixture.whenStable();
    expect(root.querySelector('main h1')?.textContent).toContain('Page not found');
  });

  it('R-UI-002 the admin area has a sidebar of its own behind the Admin button, which only its users see', async () => {
    const admin = await render();
    const sidebar = () => admin.root.querySelector('aside.sidebar')?.textContent ?? '';
    expect(sidebar()).toContain('Web platform');
    expect(sidebar()).toContain('Packages');
    expect(sidebar()).not.toContain('System status');
    const button = admin.root.querySelector<HTMLAnchorElement>('header a.admin-button')!;
    expect(button.getAttribute('href')).toBe('/admin');
    expect(button.getAttribute('aria-current')).toBeNull();
    await TestBed.inject(Router).navigateByUrl('/admin/system');
    await admin.fixture.whenStable();
    expect(sidebar()).toContain('Admin area');
    expect(sidebar()).toContain('System status');
    expect(sidebar()).not.toContain('Vulnerabilities');
    expect(button.getAttribute('aria-current')).toBe('true');
    // Inside the admin area the button keeps the default look of the reference; only aria-current tells it apart.
    expect([...button.classList]).toEqual(['btn', 'btn-default', 'admin-button']);
    TestBed.resetTestingModule();

    const plain = await render('/', (api) => (api.meResult = { capabilities: [] }));
    expect(plain.root.querySelector('aside.sidebar')?.textContent).toContain('Web platform');
    expect(plain.root.querySelector('header a.admin-button')).toBeNull();
  });

  it('R-UI-168 R-UI-158 the home side bar has the context titles Your work and Security audit for an auditor, and nobody else the second', async () => {
    const auditor = ['content:metadata-read', 'vulnerabilities:triage', 'settings:read', 'audit:read', 'projects:read', 'identities:read'];
    const { root } = await render('/security', (api) => (api.meResult = { capabilities: auditor }));
    const sidebar = root.querySelector('aside.sidebar')!;
    const titles = [...sidebar.querySelectorAll<HTMLElement>('nav .context-title')];
    expect(titles.map((t) => t.textContent?.trim())).toEqual(['Your work', 'Security audit']);
    // The same element and class for both: one look, one place (Q-UI-620).
    expect(titles.map((t) => `${t.tagName}.${t.className}`)).toEqual(['P.context-title', 'P.context-title']);
    // Each block is a group of the navigation, named by its title.
    const groups = [...sidebar.querySelectorAll<HTMLElement>('nav [role="group"]')];
    expect(groups.map((g) => root.querySelector(`#${g.getAttribute('aria-labelledby')}`)?.textContent?.trim())).toEqual(['Your work', 'Security audit']);
    expect([...groups[1]!.querySelectorAll('a .nav-label')].map((a) => a.textContent?.trim())).toEqual(['Security dashboard', 'Malware', 'Signatures', 'Audit log']);
    // Each link's accessible name is its word alone: the icon's ligature ("bug_report") is hidden from assistive technology, so a journey
    // names the entries by their accessible names (journey 16), not by their text, which holds the ligature.
    const accessibleName = (a: Element): string => {
      const copy = a.cloneNode(true) as Element;
      copy.querySelectorAll('[aria-hidden="true"]').forEach((n) => n.remove());
      return a.getAttribute('aria-label') ?? (copy.textContent ?? '').replace(/\s+/g, ' ').trim();
    };
    expect([...groups[1]!.querySelectorAll('a')].map(accessibleName)).toEqual(['Security dashboard', 'Malware', 'Signatures', 'Audit log']);
    expect([...groups[1]!.querySelectorAll('a')].map((a) => a.textContent?.trim())).not.toEqual(['Security dashboard', 'Malware', 'Signatures', 'Audit log']);
    // The entries are plain entries: no folding group, no chevron, in the home side bar.
    expect(sidebar.querySelector('button.group-toggle')).toBeNull();
    expect(sidebar.querySelector('.expand-chevron')).toBeNull();
    const entry = sidebar.querySelector<HTMLAnchorElement>('a[href="/security"]')!;
    expect(entry.textContent).toContain('Security dashboard');
    expect(entry.getAttribute('aria-current')).toBe('page');
    expect([...sidebar.querySelectorAll('nav a .nav-label')].map((a) => a.textContent?.trim())).toEqual(['Projects', 'Repositories', 'Guides', 'Security dashboard', 'Malware', 'Signatures', 'Audit log']);
    // Only the dashboard is current on its page: the entry of the longest route the page's path starts with (Q-UI-1005).
    expect(sidebar.querySelectorAll('a[aria-current="page"]')).toHaveLength(1);
    const sections = TestBed.inject(Navigation).area('home')!.sections;
    expect(currentRouteOf('/security', sections)).toBe('/security');
    expect(currentRouteOf('/security/malware?state=infected', sections)).toBe('/security/malware');
    expect(currentRouteOf('/security/signatures', sections)).toBe('/security/signatures');
    expect(currentRouteOf('/security/audit?actor=sam', sections)).toBe('/security/audit');
    expect(currentRouteOf('/security/findings/abc', sections)).toBe('/security');
    expect(currentRouteOf('/securityx', sections)).toBeNull();
    // The auditor holds pages of the admin area (the audit log, the users): the Admin button stays, not current here.
    const button = root.querySelector<HTMLAnchorElement>('header a.admin-button')!;
    expect(button.getAttribute('aria-current')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
    TestBed.resetTestingModule();

    // The dashboard's capabilities alone give no page of the admin area: no Admin button.
    const only = await render('/security', (api) => (api.meResult = { capabilities: ['content:metadata-read', 'vulnerabilities:triage'] }));
    expect(only.root.querySelector('aside.sidebar')?.textContent).toContain('Security audit');
    expect(only.root.querySelector('header a.admin-button')).toBeNull();
    TestBed.resetTestingModule();

    const other = await render('/projects', (api) => (api.meResult = { capabilities: [] }));
    expect(other.root.querySelector('aside.sidebar')?.textContent ?? '').not.toContain('Security audit');
    expect([...other.root.querySelectorAll('nav .context-title')].map((t) => t.textContent?.trim())).toEqual(['Your work']);
    TestBed.resetTestingModule();
    // A reader of the audit log without the findings (security-admin) has the block with the audit log alone (R-UI-037).
    const reader = await render('/projects', (api) => (api.meResult = { capabilities: ['vulnerabilities:triage', 'settings:read', 'audit:read'] }));
    const blocks = [...reader.root.querySelectorAll<HTMLElement>('aside.sidebar nav [role="group"]')];
    expect(blocks.map((g) => reader.root.querySelector(`#${g.getAttribute('aria-labelledby')}`)?.textContent?.trim())).toEqual(['Your work', 'Security audit']);
    expect([...blocks[1]!.querySelectorAll('a .nav-label')].map((a) => a.textContent?.trim())).toEqual(['Audit log']);
    TestBed.resetTestingModule();
  });

  it('R-UI-002 shows only the entries whose capability the caller holds, in each area', async () => {
    const { fixture, root } = await render('/', (api) => (api.meResult = { capabilities: ['audit:read'] }));
    const links = () => [...root.querySelectorAll('nav a .nav-label')].map((a) => a.textContent?.trim());
    expect(links()).toEqual(['Repositories', 'Packages', 'Vulnerabilities', 'Members', 'Settings']);
    await TestBed.inject(Router).navigateByUrl('/admin/audit');
    await fixture.whenStable();
    expect(links()).toEqual(['Audit log']);
  });

  it('R-UI-004 a missing session sends the caller to /login with the route as returnTo', async () => {
    const { root } = await render('/admin/users', (api) => {
      api.whoamiResult = new ApiError(401, { code: 'unauthenticated' }, null);
    });
    const router = TestBed.inject(Router);
    expect(router.url).toBe('/login?returnTo=%2Fadmin%2Fusers');
    expect(root.querySelector('main h1')?.textContent).toContain('Sign in');
    expect(TestBed.inject(SessionStore).state()).toBe('anonymous');
  });

  it('R-UI-004 the sign-in screen stands alone, whether opened directly or reached from a guarded route', async () => {
    const shellOf = (root: HTMLElement) => ({
      toolbar: root.querySelector('header.topbar') !== null,
      sidebar: root.querySelector('aside.sidebar') !== null,
      skipLink: root.querySelector('.skip-link') !== null,
      heading: root.querySelector('main h1')?.textContent?.trim(),
    });
    const guarded = await render('/admin/users', (api) => {
      api.whoamiResult = new ApiError(401, { code: 'unauthenticated' }, null);
    });
    const viaGuard = shellOf(guarded.root);
    TestBed.resetTestingModule();
    const direct = await render('/login');
    expect(viaGuard).toEqual({ toolbar: false, sidebar: false, skipLink: false, heading: 'Sign in' });
    expect(shellOf(direct.root)).toEqual(viaGuard);
    expect(await seriousViolations(direct.root)).toEqual([]);
  });

  it('R-UI-004 the signed-out screen stands alone, and the shell returns on the next screen', async () => {
    const { root, fixture } = await render('/logged-out');
    expect(root.querySelector('header.topbar')).toBeNull();
    expect(root.querySelector('main h1')?.textContent).toContain('Signed out');
    await TestBed.inject(Router).navigateByUrl('/admin/users');
    await fixture.whenStable();
    expect(root.querySelector('header.topbar')).toBeTruthy();
    expect(root.querySelector('nav[aria-label]')).toBeTruthy();
  });

  it('R-UI-044 reports no serious accessibility violation on the shell', async () => {
    const { root } = await render();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-002 the navigation groups its entries (identity, access, system, settings) with an icon per entry and folds a group', async () => {
    const { fixture, root } = await render('/admin/users');
    const toggles = [...root.querySelectorAll<HTMLButtonElement>('nav button.group-toggle')];
    expect(toggles.map((b) => b.querySelector('.nav-label')?.textContent)).toEqual(['Identity', 'Access', 'System', 'Settings']);
    // One group Settings with a page per topic, General first (Q-UI-326); System holds no settings entry.
    const settings = root.querySelector<HTMLElement>(`#${toggles[3]!.getAttribute('aria-controls')}`)!;
    expect([...settings.querySelectorAll('.nav-label')].map((l) => l.textContent)).toEqual(['General', 'Authentication', 'Malware scanning', 'Vulnerability scanning', 'Signatures', 'Storage', 'Outbound proxies', 'Client certificates', 'Assistant', 'Property sets', 'Cleanup rules']);
    const system = root.querySelector<HTMLElement>(`#${toggles[2]!.getAttribute('aria-controls')}`)!;
    expect([...system.querySelectorAll('.nav-label')].map((l) => l.textContent)).not.toContain('General settings');
    expect(root.querySelectorAll('nav .nav-icon').length).toBeGreaterThanOrEqual(10);
    expect(root.querySelector('nav a[aria-current="page"] .nav-label')?.textContent).toBe('Users');

    const identity = toggles[0]!;
    const list = root.querySelector<HTMLElement>(`#${identity.getAttribute('aria-controls')}`)!;
    expect(identity.getAttribute('aria-expanded')).toBe('true');
    expect(list.classList.contains('open')).toBe(true);
    // The group that holds the current page is marked when it is folded.
    identity.click();
    await fixture.whenStable();
    expect(identity.getAttribute('aria-expanded')).toBe('false');
    expect(list.classList.contains('open')).toBe(false);
    expect(identity.classList.contains('has-active')).toBe(true);
  });

  it('R-UI-215 R-UI-002 only the group of the current page starts open; a group the viewer opened stays open on another page', async () => {
    const { fixture, root } = await render('/admin/users');
    const toggles = () => [...root.querySelectorAll<HTMLButtonElement>('nav button.group-toggle')];
    const expanded = () => toggles().map((b) => b.getAttribute('aria-expanded'));
    // The page opened Identity: it stands open without a motion. A group slides from the viewer's first act on it (Q-UI-8322).
    const slides = () => toggles().map((b) => [b.querySelector('.chevron')!, root.querySelector(`#${b.getAttribute('aria-controls')}`)!].map((e) => !e.classList.contains('still')));
    const none = [false, false];
    expect(expanded()).toEqual(['true', 'false', 'false', 'false']);
    expect(slides()).toEqual([none, none, none, none]);
    toggles()[2]!.click();
    await fixture.whenStable();
    expect(slides()).toEqual([none, none, [true, true], none]);
    await TestBed.inject(Router).navigateByUrl('/admin/settings/assistant');
    await fixture.whenStable();
    // Settings holds the page now; System stays open as the viewer left it; Identity no longer holds the page and folds.
    expect(expanded()).toEqual(['false', 'false', 'true', 'true']);
    expect(slides()).toEqual([none, none, [true, true], none]);
  });

  it('R-UI-002 a folded group stays folded for the same viewer and not for another', async () => {
    const first = await render('/admin/users');
    first.root.querySelector<HTMLButtonElement>('nav button.group-toggle')!.click();
    await first.fixture.whenStable();
    const storage = new BrowserStorage();
    const key = storage.entries('local').find(([k]) => k.startsWith('quader.nav.'))![0];
    expect(JSON.parse(storage.get('local', key)!)).toEqual({ collapsed: false, closed: ['identity'], opened: [] });
    // Nothing of the layout is a secret (R-UI-043): the key carries the principal's name only.
    expect(key).toMatch(/^quader\.nav\.[^\s]+$/);

    TestBed.resetTestingModule();
    const second = await render('/admin/users', undefined, undefined, true);
    await second.fixture.whenStable();
    const toggle = second.root.querySelector<HTMLButtonElement>('nav button.group-toggle')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
  });

  it('R-UI-002 the pinned sidebar can be collapsed and opened again from the top bar, and the choice is stored', async () => {
    const { fixture, root } = await render('/admin/users', undefined, true);
    const open = () => root.querySelector<HTMLButtonElement>('header button[aria-label="Open navigation"]');
    expect(root.querySelector('aside.sidebar')).toBeTruthy();
    expect(open()).toBeNull();

    [...root.querySelectorAll<HTMLButtonElement>('aside button')].find((b) => b.textContent?.includes('Collapse sidebar'))!.click();
    await fixture.whenStable();
    expect(root.querySelector('aside.sidebar')).toBeNull();
    expect(TestBed.inject(NavState).collapsed()).toBe(true);
    expect(await seriousViolations(root)).toEqual([]);

    open()!.click();
    await fixture.whenStable();
    expect(root.querySelector('aside.sidebar')).toBeTruthy();
    expect(TestBed.inject(NavState).collapsed()).toBe(false);
  });

  it('R-UI-002 below the pinned width the sidebar is a drawer: closed at first, opened from the top bar, closed by Escape', async () => {
    const { fixture, root } = await render('/', undefined, false);
    expect(root.querySelector('aside.sidebar')).toBeNull();
    root.querySelector<HTMLButtonElement>('header button[aria-label="Open navigation"]')!.click();
    await fixture.whenStable();
    const drawer = root.querySelector<HTMLElement>('aside.sidebar.drawer')!;
    expect(drawer).toBeTruthy();
    expect(root.querySelector('.backdrop')).toBeTruthy();
    drawer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await fixture.whenStable();
    expect(root.querySelector('aside.sidebar')).toBeNull();
  });

  it('R-UI-002 the side bar slides when the viewer opens or closes it, and comes and goes with the page at once', async () => {
    const { fixture, root } = await render('/admin/users', undefined, true);
    const router = TestBed.inject(Router);
    const pinned = TestBed.inject(Layout).pinned as unknown as WritableSignal<boolean>;
    const bar = () => root.querySelector<HTMLElement>('aside.sidebar');
    // What the template binds: jsdom has no animations, so the class itself never shows here.
    const slides = () => (fixture.componentInstance as unknown as { sidebarSlides(): boolean }).sidebarSlides();
    const menu = () => root.querySelector<HTMLButtonElement>('header button[aria-label="Open navigation"]')!;
    const collapse = () => [...bar()!.querySelectorAll('button')].find((b) => b.textContent?.includes('Collapse sidebar'))!;
    /** Whether the side bar stands after an act, and whether it slid there. */
    const after = async (act: () => unknown): Promise<[boolean, boolean]> => {
      await act();
      await settle(fixture);
      return [bar() !== null, slides()];
    };
    // With the page: the first navigation, a screen that stands alone and back, the session read anew.
    expect([bar() !== null, slides()]).toEqual([true, false]);
    // The viewer's acts, then the page again: an act before does not make the page's change slide.
    expect(await after(() => collapse().click())).toEqual([false, true]);
    expect(await after(() => menu().click())).toEqual([true, true]);
    expect(await after(() => router.navigateByUrl('/logged-out'))).toEqual([false, false]);
    expect(await after(() => router.navigateByUrl('/admin/users'))).toEqual([true, false]);
    await after(() => collapse().click());
    expect(await after(() => menu().click())).toEqual([true, true]);
    const api = TestBed.inject(SessionApi) as FakeSessionApi;
    const me = api.whoamiResult as Whoami;
    let answer!: (me: Whoami) => void;
    api.whoami = () => new Promise((done) => (answer = done));
    expect(await after(() => void TestBed.inject(SessionStore).reload())).toEqual([false, false]);
    expect(await after(() => answer(me))).toEqual([true, false]);
    // The window's width crosses the pinned width, right after an act.
    await after(() => collapse().click());
    expect(await after(() => menu().click())).toEqual([true, true]);
    expect(await after(() => pinned.set(false))).toEqual([false, false]);
    // The drawer: opened from the top bar, closed by Escape; Escape again closes nothing.
    expect(await after(() => menu().click())).toEqual([true, true]);
    expect(await after(() => bar()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })))).toEqual([false, true]);
    expect(await after(() => pinned.set(true))).toEqual([true, false]);
    expect(await after(() => bar()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })))).toEqual([true, false]);
  });

  it('R-UI-002 the breadcrumb trail names the area and the screen and marks the current page', async () => {
    const { root } = await render('/admin/users');
    const crumbs = root.querySelector('nav[aria-label="Breadcrumb"]')!;
    expect([...crumbs.querySelectorAll('li')].map((li) => li.textContent?.trim())).toEqual(['Admin area', 'Users']);
    expect(crumbs.querySelector('[aria-current="page"]')?.textContent).toBe('Users');
    expect(crumbs.querySelectorAll('a')).toHaveLength(0);
  });

  it('R-UI-002 a detail screen links back to its list in the breadcrumb trail', async () => {
    const { root } = await render('/admin/users/alice');
    const crumbs = root.querySelector('nav[aria-label="Breadcrumb"]')!;
    expect([...crumbs.querySelectorAll('li')].map((li) => li.textContent?.trim())).toEqual([
      'Admin area',
      'Users',
      'alice',
    ]);
    expect(crumbs.querySelector('a')?.getAttribute('href')).toBe('/admin/users');
  });

  it('R-UI-002 R-UI-095 the search field is offered to every signed-in user, also without any capability, and Enter opens the results page of the main area, never the admin area', async () => {
    const { fixture, root } = await render('/', (api) => (api.meResult = { capabilities: [] }));
    const input = root.querySelector<HTMLInputElement>('header [role="search"] input[role="combobox"]')!;
    expect(input.placeholder).toBe('Search or go to… (/)');
    // No suggestion list of the browser's own: Quader's list is the combobox's.
    expect(input.getAttribute('autocomplete')).toBe('off');
    expect(input.getAttribute('list')).toBeNull();
    input.dispatchEvent(new Event('focus'));
    input.value = 'generic';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await fixture.whenStable();
    expect(TestBed.inject(Router).url).toBe('/search?q=generic');
    expect(TestBed.inject(Router).url).not.toContain('/admin');
  });

  it('R-UI-002 R-UI-099 a search typed in the admin area also ends in the main area, and the results page keeps its text in the field', async () => {
    const { fixture, root } = await render('/admin/users');
    const input = root.querySelector<HTMLInputElement>('header [role="search"] input')!;
    input.dispatchEvent(new Event('focus'));
    input.value = 'test';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await fixture.whenStable();
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=test');
    // The main shell: no admin side bar, no admin breadcrumb.
    expect(root.querySelector('aside.sidebar')?.textContent ?? '').not.toContain('Admin area');
    expect(root.querySelector('aside.sidebar')?.textContent ?? '').not.toContain('System status');
    expect(root.querySelector('header [role="search"] input')).toHaveProperty('value', 'test');
  });

  it('R-UI-095 / focuses the field while the preference is on and the focus is not in a text field; Ctrl+K and ⌘K always', async () => {
    const { fixture, root } = await render('/', (api) => (api.meResult = { capabilities: [] }));
    document.body.appendChild(root);
    const field = root.querySelector<HTMLInputElement>('header input[role="combobox"]')!;
    const key = (target: EventTarget, init: KeyboardEventInit): KeyboardEvent => {
      const e = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
      target.dispatchEvent(e);
      return e;
    };
    // On the page body: the field takes the focus, and the key is not typed.
    const slash = key(document.body, { key: '/' });
    expect(slash.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(field);
    // Typed into another text field, it is that field's.
    const other = document.createElement('input');
    document.body.appendChild(other);
    other.focus();
    expect(key(other, { key: '/' }).defaultPrevented).toBe(false);
    expect(document.activeElement).toBe(other);
    // The preference off: / does nothing; Ctrl+K and ⌘K still focus the field.
    TestBed.inject(PreferencesStore).adopt({ etag: '"2"', preferences: { locale: null, scheme: null, theme: null, timeFormat: null, keyboardShortcuts: false, revision: 2 } });
    await settle(fixture);
    other.focus();
    document.body.focus();
    (document.activeElement as HTMLElement | null)?.blur();
    expect(key(document.body, { key: '/' }).defaultPrevented).toBe(false);
    expect(document.activeElement).not.toBe(field);
    expect(field.placeholder).toBe('Search or go to…');
    expect(key(document.body, { key: 'k', ctrlKey: true }).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(field);
    other.focus();
    expect(key(other, { key: 'k', metaKey: true }).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(field);
    root.remove();
    other.remove();
  });

  it('R-UI-050 the Documentation link opens the documentation page of the current screen, or its start, in a tab of its own', async () => {
    const { fixture, root } = await render('/admin/endpoints');
    const help = () => root.querySelector<HTMLAnchorElement>('header a.docs-link');
    expect(help()?.getAttribute('href')).toBe('/docs/operate/endpoints');
    expect(help()?.getAttribute('target')).toBe('_blank');
    expect(help()?.getAttribute('rel')).toBe('noopener');
    await TestBed.inject(Router).navigateByUrl('/projects/web/repositories/generic-local/files/releases');
    await fixture.whenStable();
    expect(help()?.getAttribute('href')).toBe('/docs/formats/files');
    await TestBed.inject(Router).navigateByUrl('/admin/system/jobs');
    await fixture.whenStable();
    expect(help()?.getAttribute('href')).toBe('/docs/operate/monitor');
    await TestBed.inject(Router).navigateByUrl('/admin/system/backups');
    await fixture.whenStable();
    expect(help()?.getAttribute('href')).toBe('/docs/operate/backup-and-restore');
    // A screen without a documentation page of its own (here the not-found screen) opens the documentation's start.
    await TestBed.inject(Router).navigateByUrl('/no/such/page');
    await fixture.whenStable();
    expect(help()?.getAttribute('href')).toBe('/docs/');
  });

  it('R-UI-002 the button of the top bar switches light and dark for the current view and stores nothing; a reload shows the stored mode', async () => {
    const { fixture, root } = await render();
    const preferences = TestBed.inject(PreferencesApi) as FakePreferencesApi;
    preferences.stored = { ...preferences.stored, scheme: 'dark' };
    await TestBed.inject(PreferencesStore).load();
    await fixture.whenStable();
    const button = () => root.querySelector<HTMLButtonElement>('header button.scheme-toggle')!;
    expect(document.documentElement.getAttribute('data-scheme')).toBe('dark');
    expect(button().getAttribute('aria-label')).toBe('Switch to light mode temporarily (not saved)');
    expect(button().getAttribute('title')).toBe(button().getAttribute('aria-label'));
    // A toggle, not a menu: no choice of three in the top bar.
    expect(button().hasAttribute('aria-haspopup')).toBe(false);
    const revision = preferences.stored.revision;
    button().click();
    await fixture.whenStable();
    expect(document.documentElement.getAttribute('data-scheme')).toBe('light');
    expect(button().getAttribute('aria-label')).toBe('Switch to dark mode temporarily (not saved)');
    button().click();
    await fixture.whenStable();
    expect(document.documentElement.getAttribute('data-scheme')).toBe('dark');
    button().click();
    await fixture.whenStable();
    expect(document.documentElement.getAttribute('data-scheme')).toBe('light');
    // Nothing was written: the stored mode is still dark.
    expect(preferences.stored.revision).toBe(revision);
    expect(preferences.stored.scheme).toBe('dark');
    TestBed.resetTestingModule();
    document.documentElement.removeAttribute('data-scheme');

    // A new load of the page (a new store) shows the stored mode again, not the toggled one.
    const again = await render();
    const stored = TestBed.inject(PreferencesApi) as FakePreferencesApi;
    stored.stored = { ...stored.stored, scheme: 'dark' };
    await TestBed.inject(PreferencesStore).load();
    await again.fixture.whenStable();
    expect(document.documentElement.getAttribute('data-scheme')).toBe('dark');
    document.documentElement.removeAttribute('data-scheme');
  });

  it('R-UI-002 with System stored the toggle switches away from the scheme the view shows, and saving Preferences ends the toggle', async () => {
    const { fixture, root } = await render();
    const store = TestBed.inject(PreferencesStore);
    await store.load();
    await fixture.whenStable();
    const button = root.querySelector<HTMLButtonElement>('header button.scheme-toggle')!;
    expect(document.documentElement.hasAttribute('data-scheme')).toBe(false);
    // jsdom's scheme is light: the toggle offers dark.
    expect(button.getAttribute('aria-label')).toBe('Switch to dark mode temporarily (not saved)');
    button.click();
    await fixture.whenStable();
    expect(document.documentElement.getAttribute('data-scheme')).toBe('dark');
    const api = TestBed.inject(PreferencesApi);
    store.adopt(await api.patch({ scheme: null }, (await api.load()).etag));
    await fixture.whenStable();
    expect(document.documentElement.hasAttribute('data-scheme')).toBe(false);
    expect(button.getAttribute('aria-label')).toBe('Switch to dark mode temporarily (not saved)');
  });

  it('R-UI-051 the top bar shows the uploaded avatar of the user, and the robot again after its removal, without a reload', async () => {
    const { fixture, root } = await render();
    TestBed.inject(AvatarStore).set(`/api/v1/avatars/${'c'.repeat(64)}`);
    await fixture.whenStable();
    const img = () => root.querySelector<HTMLImageElement>('header .user-button .avatar img')!;
    expect(img().getAttribute('src')).toBe(`/api/v1/avatars/${'c'.repeat(64)}`);
    TestBed.inject(AvatarStore).set(null);
    await fixture.whenStable();
    expect(img().getAttribute('src')).toBe(robotDataUri('00000000-0000-0000-0000-000000000001'));
  });

  it('R-UI-051 the shell reads the avatar of the signed-in user from the user record', async () => {
    const url = `/api/v1/avatars/${'d'.repeat(64)}`;
    const { fixture, root } = await render();
    (TestBed.inject(IdentityApi) as FakeIdentityApi).meResult = sampleUser({ avatarUrl: url });
    await TestBed.inject(AvatarStore).refresh();
    await fixture.whenStable();
    expect(root.querySelector<HTMLImageElement>('header .user-button .avatar img')?.getAttribute('src')).toBe(url);
  });

  it('R-UI-002 the user menu shows the robot of the user ID and the name; the theme is not in it any more', async () => {
    const { fixture, root } = await render();
    const user = root.querySelector<HTMLButtonElement>('header .user-button')!;
    const name = user.querySelector('.user-name')?.textContent?.trim() ?? '';
    expect(name).toBe('alice');
    const img = user.querySelector<HTMLImageElement>('.avatar img')!;
    expect(img.getAttribute('alt')).toBe('');
    expect(img.getAttribute('src')).toBe(robotDataUri('00000000-0000-0000-0000-000000000001'));
    expect(user.querySelector('.avatar')?.getAttribute('aria-hidden')).toBe('true');
    user.click();
    await fixture.whenStable();
    const menu = [...document.querySelectorAll('.menu [role="menuitem"]')].map((e) => e.textContent?.trim());
    expect(menu.some((t) => t?.startsWith('Language'))).toBe(true);
    expect(menu).not.toContain('Theme');
    expect(menu).not.toContain('Profile and tokens');
    expect(menu[0]).toBe('Settings');
  });

  it('R-UI-029 Settings of the user menu opens the user settings, whose side bar replaces the main one and marks the current category', async () => {
    const { fixture, root } = await render();
    root.querySelector<HTMLButtonElement>('header .user-button')!.click();
    await fixture.whenStable();
    const settings = [...document.querySelectorAll<HTMLElement>('.menu [role="menuitem"]')].find((e) => e.textContent?.trim() === 'Settings')!;
    settings.click();
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/user-settings/profile');
    const sidebar = root.querySelector('aside.sidebar')!;
    expect([...sidebar.querySelectorAll('nav .context-title')].map((t) => t.textContent?.trim())).toEqual(['User settings']);
    const entries = () => [...sidebar.querySelectorAll<HTMLAnchorElement>('nav a.nav-link')];
    // Connected accounts is offered by the server's rule (R-UI-280): the fakes offer it. Ollama keys where the user has a key or sees an
    // Ollama repository (R-UI-284): the fakes hold a key.
    expect(entries().map((a) => a.querySelector('.nav-label')?.textContent?.trim())).toEqual([
      'Profile',
      'Personal tokens',
      'Ollama keys',
      'Preferences',
      'Sessions',
      'Connected accounts',
      'Usage',
    ]);
    expect(entries().map((a) => a.getAttribute('href'))).toEqual([
      '/user-settings/profile',
      '/user-settings/tokens',
      '/user-settings/ollama-keys',
      '/user-settings/preferences',
      '/user-settings/sessions',
      '/user-settings/connected-accounts',
      '/user-settings/usage',
    ]);
    // The main area's entries are gone while the area is open, as in the admin area.
    expect(sidebar.textContent).not.toContain('Recently opened');
    expect(sidebar.textContent).not.toContain('Guides');
    const current = () => entries().filter((a) => a.getAttribute('aria-current') === 'page').map((a) => a.querySelector('.nav-label')?.textContent?.trim());
    expect(current()).toEqual(['Profile']);
    const crumbs = () => [...root.querySelectorAll('nav.breadcrumbs li')].map((li) => li.textContent?.trim());
    expect(crumbs()).toEqual(['User settings', 'Profile']);
    // The area's name is a name, not a link, as the admin area's.
    expect(root.querySelector('nav.breadcrumbs li a')).toBeNull();
    entries()[3]!.click();
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/user-settings/preferences');
    expect(current()).toEqual(['Preferences']);
    expect(crumbs()).toEqual(['User settings', 'Preferences']);
    // The categories are the side bar's entries: no page of the area has a tab strip.
    for (const path of ['profile', 'tokens', 'ollama-keys', 'preferences', 'sessions', 'usage']) {
      await TestBed.inject(Router).navigateByUrl(`/user-settings/${path}`);
      await settle(fixture);
      expect(root.querySelector('main .tab-nav, main [role="tablist"]')).toBeNull();
      expect(current()).toHaveLength(1);
    }
    // The way back to the main area is the mark, as from the admin area.
    expect(root.querySelector('header a.product')?.getAttribute('href')).toBe('/');
  });

  it('R-UI-029 every in-app way into the user settings reaches its page there: the pages of the search, the help topics and the usage guard', async () => {
    const { fixture, root } = await render('/', (api) => (api.meResult = { capabilities: [] }));
    const router = TestBed.inject(Router);
    const targets = [
      '/user-settings',
      ...pages().filter((p) => p.route.startsWith('/user-settings')).map((p) => p.route),
      ...HELP_TOPICS.filter(([route]) => route.startsWith('/user-settings/')).map(([route]) => route),
    ];
    expect(targets).toEqual(expect.arrayContaining(['/user-settings/profile', '/user-settings/tokens', '/user-settings/preferences', '/user-settings/sessions', '/user-settings/usage']));
    const headings: Record<string, string> = {
      '/user-settings/profile': 'Profile',
      '/user-settings/tokens': 'Personal tokens',
      '/user-settings/preferences': 'Preferences',
      '/user-settings/sessions': 'Sessions',
      '/user-settings/usage': 'Usage',
      '/user-settings/connected-accounts': 'Connected accounts',
    };
    for (const target of targets) {
      await router.navigateByUrl(target);
      await settle(fixture);
      const landed = target === '/user-settings' ? '/user-settings/profile' : target;
      expect(router.url).toBe(landed);
      expect(root.querySelector('main h1')?.textContent?.trim()).toBe(headings[landed]);
      expect(root.querySelector('aside.sidebar a[aria-current="page"]')?.getAttribute('href')).toBe(landed);
    }
    // A caller without usage:read who opens the instance's usage is sent to their own (R-UI-185).
    await router.navigateByUrl('/admin/usage');
    await settle(fixture);
    expect(router.url).toBe('/user-settings/usage');
    // The old addresses are gone (pre-alpha: no redirects).
    await router.navigateByUrl('/profile/tokens');
    await settle(fixture);
    expect(root.querySelector('main h1')?.textContent).toContain('Page not found');
  });

  it('R-UI-045 the Language item opens a submenu whose languages are menu items', async () => {
    const { fixture, root } = await render();
    root.querySelector<HTMLButtonElement>('header .user-button')!.click();
    await fixture.whenStable();
    const language = [...document.querySelectorAll<HTMLElement>('.menu [role="menuitem"]')].find((e) =>
      e.textContent?.trim().startsWith('Language'),
    )!;
    // A pointer opens the submenu on entering the item; the click that follows must not close it again.
    language.dispatchEvent(new MouseEvent('mouseenter'));
    await fixture.whenStable();
    expect(language.getAttribute('aria-expanded')).toBe('true');
    language.click();
    await fixture.whenStable();
    expect(language.getAttribute('aria-expanded')).toBe('true');
    const languages = [...document.querySelectorAll<HTMLElement>('[role="menuitem"][lang]')];
    expect(languages.map((e) => e.textContent?.trim())).toEqual(['English', 'Deutsch']);
  });

  it('R-UI-171 the Language submenu opens beside its entry where there is room and below it where there is none', async () => {
    const { fixture, root } = await render();
    root.querySelector<HTMLButtonElement>('header .user-button')!.click();
    await fixture.whenStable();
    const language = [...document.querySelectorAll<HTMLElement>('.menu [role="menuitem"]')].find((e) =>
      e.textContent?.trim().startsWith('Language'),
    )!;
    const trigger = getDebugNode(language)?.injector.get(CdkMenuTrigger);
    expect(trigger?.menuPosition?.map((p) => `${p.originX}-${p.originY} ${p.overlayX}-${p.overlayY}`)).toEqual([
      'end-top start-top',
      'start-top end-top',
      'start-bottom start-top',
    ]);
  });
});
