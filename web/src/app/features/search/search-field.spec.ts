import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { afterEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { SearchApi } from '../../api/search-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { FakeSearchApi, fileHit } from '../../api/testing/fakes-search';
import { BrowserStorage } from '../../core/storage';
import { spokenText } from '../../testing/axe';
import { expectAccessible, renderScreen, settle, text, waitUntil } from '../../testing/screen';
import { SearchField } from './search-field';
import { SearchLayout } from './search-layout';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;

/** The personas of the plan: ada holds the role admin, sam reads two projects, an anonymous visitor of public content. */
type Persona = 'ada' | 'sam' | 'anonymous';

const SAM = '00000000-0000-0000-0000-00000000005a';

function as(persona: Persona) {
  return (get: Get): void => {
    const session = get(SessionApi) as FakeSessionApi;
    if (persona === 'anonymous') {
      session.whoamiResult = new ApiError(401, null, null);
    } else if (persona === 'sam') {
      session.whoamiResult = { principal: { kind: 'user', name: 'sam', id: SAM } } as never;
      session.meResult = { capabilities: [], roles: [], projects: [{ key: 'web', role: 'reader' }] };
    }
  };
}

async function render(persona: Persona = 'ada', options: { narrow?: boolean; setup?: (get: Get) => void } = {}) {
  const r = await renderScreen(SearchField, {
    providers: [{ provide: SearchLayout, useValue: { narrow: signal(options.narrow ?? false) } }],
    setup: (get) => {
      as(persona)(get);
      options.setup?.(get);
    },
  });
  document.body.appendChild(r.root);
  return { ...r, search: r.get(SearchApi) as FakeSearchApi };
}

afterEach(() => {
  document.body.replaceChildren();
  new BrowserStorage().clear('local');
});

const input = (root: HTMLElement): HTMLInputElement => root.querySelector<HTMLInputElement>('#global-search')!;
function typeText(root: HTMLElement, value: string): void {
  const i = input(root);
  i.value = value;
  i.dispatchEvent(new Event('input', { bubbles: true }));
}
function press(root: HTMLElement, key: string, init: KeyboardEventInit = {}): KeyboardEvent {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init });
  input(root).dispatchEvent(e);
  return e;
}
const options = (root: ParentNode): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('[role="option"]')];
const groupNames = (root: HTMLElement): string[] =>
  [...root.querySelectorAll('[role="listbox"] [role="group"]')].map((g) => spokenText(g));
/** What a screen reader says for each entry or item. */
const said = (items: readonly Element[]): string[] => items.map((i) => spokenText(i));
const status = (root: HTMLElement): string => text(root.querySelector('.search-status') ?? document.createElement('p'));

/**
 * Waits until the suggestions of the text typed last have answered: the list is no longer busy (`aria-busy`, from the text's change
 * through the pause and the request). Not a time: a fixed 300 ms measured the host, not the field.
 */
async function answered(fixture: Parameters<typeof settle>[0], root: HTMLElement): Promise<void> {
  await waitUntil(fixture, () => root.querySelector('[role="listbox"][aria-busy="true"]') === null, 'the answer of the suggestions');
}

/**
 * Puts the field on the test's clock (`setTimeout`, `Date`, `performance`) and returns the step that lets `ms` of it pass and settles
 * the screen. No time passes but the steps, so a pause of the field is shown to end neither a millisecond early nor late; a bound on
 * the host's clock showed only that it was not early, and a loaded host stretched what it measured. Call it after the screen has
 * rendered; a helper that waits on the host's clock (`answered`, `waitUntil`) does not run on it.
 */
function steppedClock(fixture: Parameters<typeof settle>[0]): (ms: number) => Promise<void> {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date', 'performance'] });
  onTestFinished(() => void vi.useRealTimers());
  return async (ms) => {
    await vi.advanceTimersByTimeAsync(ms);
    await settle(fixture);
  };
}

/** Waits until the field has sent its `n`th request: for a request the fake holds, whose answer does not come. */
async function requested(fixture: Parameters<typeof settle>[0], search: FakeSearchApi, n: number): Promise<void> {
  await waitUntil(fixture, () => search.requests.length >= n, `request ${n} of the suggestions`);
}

async function open(fixture: Parameters<typeof settle>[0], root: HTMLElement): Promise<void> {
  input(root).focus();
  input(root).dispatchEvent(new Event('focus'));
  await settle(fixture);
}

describe('The search field (R-UI-095)', () => {
  it('R-UI-095 a signed-in caller without any role gets the combobox with the slash hint, a filter button and no admin kinds', async () => {
    const { root, fixture } = await render('sam');
    const field = input(root);
    expect(field.getAttribute('role')).toBe('combobox');
    expect(field.placeholder).toBe('Search or go to… (/)');
    expect(root.querySelector('[role="search"]')).not.toBeNull();
    const filter = root.querySelector<HTMLButtonElement>('.search-filter')!;
    expect(filter.getAttribute('aria-label')).toBe('Filter: All');
    filter.click();
    await settle(fixture);
    const items = said([...document.querySelectorAll('.search-filter-menu [role="menuitemradio"]')]);
    expect(items).toEqual(['All', 'Repositories', 'Packages', 'Files', 'Projects', 'Documentation']);
  });

  it('R-UI-095 R-UI-098 the results page keeps its text in the field; its kind is the tab, not the filter, so no chip shows', async () => {
    const { root, fixture } = await render('sam');
    await TestBed.inject(Router).navigateByUrl('/search?q=web&kind=package');
    await settle(fixture);
    expect(input(root).value).toBe('web');
    expect(root.querySelector('.search-chip')).toBeNull();
    expect(root.querySelector('.search-filter')!.getAttribute('aria-label')).toBe('Filter: All');
  });

  it('R-UI-095 R-API-011 a pasted text longer than a search takes is cut to 256 characters and says so; over 100 characters it asks no suggestions and points at Enter', async () => {
    const { root, fixture, search } = await render('sam');
    await open(fixture, root);
    typeText(root, 'npm error '.repeat(40));
    await settle(fixture);
    expect(input(root).value).toHaveLength(256);
    expect(text(root.querySelector('.search-popup quader-search-text-hint')!)).toContain('cut to 256');
    expect(status(root)).toBe('No suggestions for a text this long. Press Enter to search.');
    expect(search.requests).toEqual([]);
    await expectAccessible(root);
    press(root, 'Enter');
    await settle(fixture);
    expect(new URL(TestBed.inject(Router).url, 'http://x').searchParams.get('q')!.length).toBeLessThanOrEqual(256);
  });

  it('R-UI-095 an anonymous visitor of public content gets the field without the slash hint', async () => {
    const { root } = await render('anonymous');
    expect(input(root).placeholder).toBe('Search or go to…');
  });

  it('R-UI-095 R-UI-099 the filter offers an instance administrator Users and Groups, marked Admin area; the chip shows the kind and Backspace returns to All', async () => {
    const { root, fixture } = await render('ada');
    root.querySelector<HTMLButtonElement>('.search-filter')!.click();
    await settle(fixture);
    const items = [...document.querySelectorAll<HTMLElement>('.search-filter-menu [role="menuitemradio"]')];
    expect(said(items)).toEqual(['All', 'Repositories', 'Packages', 'Files', 'Projects', 'Documentation', 'Users, Admin area', 'Groups, Admin area']);
    items[2]!.click();
    await settle(fixture);
    expect(text(root.querySelector('.search-chip')!)).toContain('Packages');
    expect(root.querySelector('.search-filter')!.getAttribute('aria-label')).toBe('Filter: Packages');
    press(root, 'Backspace');
    await settle(fixture);
    expect(root.querySelector('.search-chip')).toBeNull();
    expect(root.querySelector('.search-filter')!.getAttribute('aria-label')).toBe('Filter: All');
  });

  it('R-UI-095 below 36 rem a button opens the sheet with the focus in its field; Escape closes the list, then the sheet, and the focus is on the button again', async () => {
    const { root, fixture } = await render('sam', { narrow: true });
    expect(input(root)).toBeNull();
    const button = root.querySelector<HTMLButtonElement>('.search-sheet-button')!;
    expect(button.getAttribute('aria-label')).toBe('Search');
    button.click();
    await settle(fixture);
    const sheet = root.querySelector('[role="dialog"]')!;
    expect(sheet.getAttribute('aria-label')).toBe('Search');
    expect(document.activeElement).toBe(input(root));
    input(root).dispatchEvent(new Event('focus'));
    await settle(fixture);
    expect(input(root).getAttribute('aria-expanded')).toBe('true');
    press(root, 'Escape');
    await settle(fixture);
    expect(input(root).getAttribute('aria-expanded')).toBe('false');
    press(root, 'Escape');
    await settle(fixture);
    expect(root.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(root.querySelector('.search-sheet-button'));
    await expectAccessible(root);
  });
});

describe('What the opened field offers (R-UI-096)', () => {
  it('R-UI-096 a plain user gets Places, View all my projects and no Admin area group', async () => {
    const { root, fixture } = await render('sam');
    await open(fixture, root);
    expect(groupNames(root)).toEqual(['Places']);
    expect(said(options(root))).toEqual(['Projects', 'Repositories', 'Guides', 'Profile', 'Personal tokens', 'View all my projects']);
    await expectAccessible(root);
  });

  it('R-UI-096 R-UI-099 an instance administrator gets the Admin area group last, its heading and every entry marked', async () => {
    const { root, fixture } = await render('ada');
    await open(fixture, root);
    expect(groupNames(root)).toEqual(['Places', 'Admin area']);
    const admin = [...root.querySelectorAll('[role="group"]')].at(-1)!;
    expect(admin.classList).toContain('admin-start');
    expect(said(options(admin))).toEqual([
      'Dashboard, Admin area',
      'Users, Admin area',
      'Groups, Admin area',
      'Settings, Admin area',
    ]);
    await expectAccessible(root);
  });

  it('R-UI-158 an auditor gets the security dashboard among the places and the pages of the main area, unmarked; a plain user does not', async () => {
    const auditor = (get: Get): void => {
      (get(SessionApi) as FakeSessionApi).meResult = {
        capabilities: ['audit:read', 'settings:read', 'content:metadata-read', 'vulnerabilities:triage'],
        roles: ['auditor'],
      };
    };
    const { root, fixture } = await render('sam', { setup: auditor });
    await open(fixture, root);
    // The entries of Security audit are places as every entry of the side bar is (Q-UI-1005), the audit log among them (R-UI-037).
    expect(said(options(root))).toEqual(['Projects', 'Repositories', 'Guides', 'Profile', 'Personal tokens', 'Security dashboard', 'Malware', 'Signatures', 'Audit log', 'View all my projects']);
    typeText(root, 'security');
    await answered(fixture, root);
    expect(groupNames(root)).toEqual(['Pages']);
    expect(said(options(root))).toEqual(['Security dashboard']);
    document.body.replaceChildren();

    const plain = await render('sam');
    await open(plain.fixture, plain.root);
    typeText(plain.root, 'security');
    await answered(plain.fixture, plain.root);
    expect(said(options(plain.root))).not.toContain('Security dashboard');
  });

  it('R-UI-096 an anonymous visitor gets Projects, Repositories and Guides only', async () => {
    const { root, fixture } = await render('anonymous');
    await open(fixture, root);
    expect(said(options(root))).toEqual(['Projects', 'Repositories', 'Guides']);
  });

  it('R-UI-096 the frequently visited repositories show after one name= request, in their order, and only those it returned; the others stay stored', async () => {
    const now = Date.now();
    const stored = {
      repositories: [
        { id: 'web/releases', visits: 3, last: now - 1000 },
        { id: 'platform/collections', visits: 1, last: now - 500 },
        { id: 'web/generic-local', visits: 1, last: now - 2000 },
      ],
      projects: [{ id: 'web', visits: 2, last: now }],
    };
    const { root, fixture, get } = await render('sam', {
      setup: () => new BrowserStorage().set('local', `quader.frequent.${SAM}`, JSON.stringify(stored)),
    });
    const repos = get(RepositoriesApi) as FakeRepositoriesApi;
    const before = repos.listFilters.length;
    await open(fixture, root);
    await settle(fixture);
    const named = repos.listFilters.slice(before).filter((f) => f.name);
    expect(named).toHaveLength(1);
    expect(named[0]!.name).toEqual(['web/releases', 'platform/collections', 'web/generic-local']);
    expect(groupNames(root)).toEqual(['Places', 'Frequently visited repositories', 'Frequently visited projects']);
    const frequent = [...root.querySelectorAll('[role="group"]')][1]!;
    expect(said(options(frequent))).toEqual(['releases · web', 'generic-local · web']);
    expect(new BrowserStorage().get('local', `quader.frequent.${SAM}`)).toContain('platform/collections');
    // Opened again, nothing changed: no second request.
    input(root).dispatchEvent(new Event('blur'));
    await open(fixture, root);
    expect(repos.listFilters.slice(before).filter((f) => f.name)).toHaveLength(1);
  });
});

describe('Live suggestions (R-UI-097)', () => {
  it('R-UI-051 R-UI-102 a suggested project shows its own icon, a suggested repository the icon of its format alone', async () => {
    const { root, fixture } = await render('sam', {
      setup: (get) => ((get(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ avatarUrl: '/api/v1/avatars/a1' })]),
    });
    await open(fixture, root);
    typeText(root, 'web');
    await answered(fixture, root);
    const icons = options(root).map((o) => ({ said: spokenText(o), src: o.querySelector('.quader-picture img')?.getAttribute('src') ?? null }));
    expect(icons.filter((i) => i.src)).toEqual([{ said: expect.stringMatching(/^Web/), src: '/api/v1/avatars/a1' }]);
    expect(options(root).some((o) => o.querySelector('quader-format-icon'))).toBe(true);
  });

  it('R-UI-097 one request 250 ms after the last key, with the kinds of the filter; a superseded text sends nothing', async () => {
    const { root, fixture, search } = await render('sam');
    await open(fixture, root);
    const step = steppedClock(fixture);
    // 'vend' supersedes 'ven' 100 ms into its pause: nothing leaves when the pause of 'ven' would have ended, and 'vend' leaves 250 ms
    // after its own key, not a millisecond earlier.
    typeText(root, 'ven');
    await step(100);
    typeText(root, 'vend');
    await step(249);
    expect(search.requests).toHaveLength(0);
    await step(1);
    expect(search.requests.map((r) => [r.q, r.kinds?.join(','), r.limit])).toEqual([['vend', 'repository,package,file,project,documentation', 5]]);
    vi.useRealTimers();
    await answered(fixture, root);
    expect(groupNames(root)).toEqual(['Repositories']);
    const first = options(root)[0]!;
    expect(spokenText(first)).toBe('npm-vendor · web-frontend');
    expect(first.querySelector('b')?.textContent).toBe('vend');
    expect(text(root.querySelector('[aria-live="polite"]')!)).toBe('1 suggestion.');
    await expectAccessible(root);
  });

  it('R-UI-097 a newer text cancels the pending request', async () => {
    const { root, fixture, search } = await render('sam');
    search.hold = true;
    await open(fixture, root);
    typeText(root, 'npm');
    await requested(fixture, search, 1);
    typeText(root, 'npm-l');
    await requested(fixture, search, 2);
    expect(search.requests.map((r) => r.q)).toEqual(['npm', 'npm-l']);
    expect(search.requests[0]!.signal?.aborted).toBe(true);
    expect(status(root)).toBe('Searching…');
    search.hold = false;
    search.release();
    await settle(fixture);
  });

  it('R-UI-097 the groups of an instance administrator: the main area first, then Admin pages, Users and Groups behind a line, each marked', async () => {
    const { root, fixture } = await render('ada', {
      setup: (get) => {
        const s = get(SearchApi) as FakeSearchApi;
        s.users = [{ id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a12', username: 'users-bot', displayName: null, origin: 'jit', disabled: true, avatarUrl: '/api/v1/avatars/a' }];
        s.groups = [{ name: 'users', description: '' }];
      },
    });
    await open(fixture, root);
    typeText(root, 'users');
    await answered(fixture, root);
    expect(groupNames(root)).toEqual(['Admin pages, Admin area', 'Users, Admin area', 'Groups, Admin area']);
    expect(said(options(root))).toEqual([
      'Users, Admin area',
      'users-bot · users-bot, Disabled, Admin area',
      'users, Admin area',
    ]);
    expect(root.querySelector('.search-group.admin-start')).toBe(root.querySelector('[role="group"]'));
    expect(root.querySelector('.search-avatar img')?.getAttribute('src')).toBe('/api/v1/avatars/a');
  });

  it('R-UI-097 the main area groups in their order, with the All … for line where the answer says more', async () => {
    const { root, fixture } = await render('sam', {
      setup: (get) => {
        const s = get(SearchApi) as FakeSearchApi;
        s.repositories = Array.from({ length: 6 }, (_, i) => ({ project: 'web', key: `web-${i}`, format: 'npm', class: 'local' as const }));
      },
    });
    await open(fixture, root);
    typeText(root, 'web');
    await answered(fixture, root);
    expect(groupNames(root)).toEqual(['Repositories', 'Packages', 'Projects']);
    const repos = options(root.querySelector('[role="group"]')!);
    expect(repos).toHaveLength(6);
    expect(spokenText(repos[5]!)).toBe('All repositories for “web”');
    repos[5]!.click();
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=web&kind=repository');
  });

  it('R-UI-015 R-API-060 files follow the packages: under All a generic file by its name, under Files every format\'s; a similar name is marked, not bold', async () => {
    const { root, fixture, search } = await render('sam', {
      setup: (get) => {
        const s = get(SearchApi) as FakeSearchApi;
        s.fileHits = [
          fileHit('web', 'generic-local', 'installers/setup-guide.pdf'),
          fileHit('web', 'generic-local', 'installers/settup.exe'),
          fileHit('web', 'npm-local', 'setup-kit/-/setup-kit-1.0.0.tgz', { format: 'npm', name: 'setup-kit-1.0.0.tgz' }),
        ];
      },
    });
    await open(fixture, root);
    typeText(root, 'setup');
    await answered(fixture, root);
    expect(groupNames(root)).toContain('Files');
    const files = options(root.querySelector('[role="group"][aria-label="Files"]')!);
    expect(said(files)).toEqual(['setup-guide.pdf · web / generic-local', 'settup.exe, Similar name · web / generic-local']);
    // A long name is cut with an ellipsis inside its entry: the title offers the entry's words whole (R-UI-171).
    expect(files.map((f) => f.querySelector('.search-option-text')?.getAttribute('title'))).toEqual([
      'setup-guide.pdf · web / generic-local',
      'settup.exe · web / generic-local',
    ]);
    expect(text(files[0]!.querySelector('b')!)).toBe('setup');
    expect(files[1]!.querySelector('b')).toBeNull();
    expect(text(files[1]!.querySelector('.badge')!)).toBe('Similar name');
    files[0]!.click();
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/generic-local/files/installers/setup-guide.pdf');
    // Under the kind Files, every format's file by its name, ten at most.
    root.querySelector<HTMLButtonElement>('.search-filter')!.click();
    await settle(fixture);
    [...document.querySelectorAll<HTMLElement>('.search-filter-menu [role="menuitemradio"]')].find((m) => text(m) === 'Files')!.click();
    await settle(fixture);
    typeText(root, 'setup');
    await answered(fixture, root);
    expect(search.requests.at(-1)).toMatchObject({ q: 'setup', kinds: ['file'], limit: 10 });
    expect(options(root)).toHaveLength(3);
  });

  it('R-UI-097 a suggestion of any kind whose name is only like the text says Similar name and has nothing bold; one that holds the text does not', async () => {
    const { root, fixture } = await render('ada', {
      setup: (get) => {
        const s = get(SearchApi) as FakeSearchApi;
        s.repositories = [
          { project: 'web', key: 'npm-local', format: 'npm', class: 'local' },
          { project: 'web', key: 'loacl', format: 'npm', class: 'local' },
          { project: 'local', key: 'npm', format: 'npm', class: 'local' },
          { project: 'local', key: 'rpm-local', format: 'rpm', class: 'local' },
        ];
        s.packages = [{ id: 'pkg_a', format: 'npm', name: '@web/local', project: 'web', repository: 'npm-local' }];
        s.fileHits = [];
        s.projects = [
          { key: 'loc', displayName: 'Local tools' },
          { key: 'local', displayName: 'Tools' },
          { key: 'local-web', displayName: 'Local web' },
        ];
        s.documentationHits = [{ ...s.documentationHits[0]!, name: 'local_rule' }];
        s.users = [
          { ...s.users[0]!, username: 'lo', displayName: 'Lo Local' },
          { ...s.users[0]!, username: 'local', displayName: 'Lo Reader' },
        ];
        s.groups = [{ name: 'local-admins', description: '' }];
      },
    });
    await open(fixture, root);
    typeText(root, 'loacl');
    await answered(fixture, root);
    const marked = options(root).filter((o) => spokenText(o).includes('Similar name'));
    expect(said(marked)).toEqual([
      // The mark stands beside the name that is like the text, and is heard after it; once in an entry, at its own name when that is like it.
      'npm-local, Similar name · web',
      'npm · local, Similar name',
      'rpm-local, Similar name · local',
      '@web/local, Similar name · web / npm-local',
      'Local tools, Similar name · loc',
      'Tools · local, Similar name',
      'Local web, Similar name · local-web',
      'local_rule, Similar name · module · acme.tools 1.2.0',
      'Lo Local, Similar name · lo, Admin area',
      'Lo Reader · local, Similar name, Admin area',
      'local-admins, Similar name, Admin area',
    ]);
    expect(marked.map((o) => text(o.querySelector('.similar')!.previousElementSibling!))).toEqual([
      'npm-local', '· local', 'rpm-local', '@web/local', 'Local tools', '· local', 'Local web', 'local_rule', 'Lo Local', '· local', 'local-admins',
    ]);
    expect(marked.every((o) => o.querySelector('b') === null)).toBe(true);
    expect(said(options(root))[0]).toBe('loacl · web');
  });

  it('R-UI-193 a system repository is suggested with the badge System, heard in its name; a team\'s repository of the same key is not marked', async () => {
    const { root, fixture } = await render('ada', {
      setup: (get) => {
        (get(SearchApi) as FakeSearchApi).repositories = [
          { project: 'upstream', key: 'scanner-trivy', format: 'oci', class: 'remote' as const },
          { project: 'web', key: 'scanner-trivy', format: 'oci', class: 'local' as const },
        ];
      },
    });
    await open(fixture, root);
    typeText(root, 'scanner');
    await answered(fixture, root);
    const repos = options(root.querySelector('[role="group"]')!);
    expect(said(repos.slice(0, 2))).toEqual(['scanner-trivy · upstream, System', 'scanner-trivy · web']);
    expect(text(repos[0]!.querySelector('.badge')!)).toBe('System');
    expect(repos[1]!.querySelector('.badge')).toBeNull();
  });

  it('R-UI-097 a kind chosen asks for that kind alone with ten', async () => {
    const { root, fixture, search } = await render('sam');
    root.querySelector<HTMLButtonElement>('.search-filter')!.click();
    await settle(fixture);
    [...document.querySelectorAll<HTMLElement>('.search-filter-menu [role="menuitemradio"]')][1]!.click();
    await settle(fixture);
    typeText(root, 'npm');
    await answered(fixture, root);
    expect(search.requests.at(-1)).toMatchObject({ q: 'npm', kinds: ['repository'], limit: 10 });
  });

  it('R-UI-097 no match says so; a 429 shows its notice and sends nothing before Retry-After; another error says the suggestions are not available', async () => {
    const { root, fixture, search } = await render('sam');
    await open(fixture, root);
    const step = steppedClock(fixture);
    typeText(root, 'zzz');
    await step(250);
    expect(status(root)).toBe('Nothing you may read matches “zzz”. Press Enter to search everything.');
    search.failure = new ApiError(429, { status: 429, code: 'rate_limited' }, null, 1);
    typeText(root, 'zzzz');
    await step(250);
    expect(status(root)).toBe('Too many searches. Suggestions return in 1 s.');
    const sent = search.requests.length;
    search.failure = new ApiError(500, null, null);
    typeText(root, 'zzzzz');
    // The field sends again when Retry-After has passed since the 429 answered, not 250 ms after the key, and its answer is the error.
    await step(999);
    expect(search.requests).toHaveLength(sent);
    await step(1);
    expect(search.requests.slice(sent).map((r) => r.q)).toEqual(['zzzzz']);
    expect(status(root)).toBe('Suggestions are not available.');
  });

  it('R-UI-097 an anonymous caller waits for three characters and 500 ms, and sends at most four requests in 4 s', async () => {
    const { root, fixture, search } = await render('anonymous');
    await open(fixture, root);
    // On the host's clock the window was measured between the fake's records, which come after the field's own reads of the clock: a
    // stall of the first request between the two (a loaded host) made 4 s measure 3993 ms.
    const step = steppedClock(fixture);
    typeText(root, 'we');
    await settle(fixture);
    // Two characters are no question: nothing is scheduled, so the list is not busy (a scheduled request makes it busy at once).
    expect(root.querySelector('[role="listbox"]')).not.toBeNull();
    expect(root.querySelector('[role="listbox"][aria-busy="true"]')).toBeNull();
    await step(1_000);
    expect(search.requests).toHaveLength(0);
    // Each text is typed when the request of the one before is out, and goes out 500 ms after its key.
    for (const [i, t] of ['web', 'webx', 'weby', 'webz'].entries()) {
      typeText(root, t);
      await step(499);
      expect(search.requests, `before the pause of ${t} is over`).toHaveLength(i);
      await step(1);
      expect(search.requests.map((r) => r.q).at(-1)).toBe(t);
    }
    // The fifth waits until the first has left the window of 4 s: 4,000 ms after the first went out, not 500 ms after its key.
    typeText(root, 'webq');
    await step(search.sentAt[0]! + 4_000 - performance.now() - 1);
    expect(search.requests).toHaveLength(4);
    await step(1);
    expect(search.requests.map((r) => r.q)).toEqual(['web', 'webx', 'weby', 'webz', 'webq']);
    expect(search.sentAt[4]! - search.sentAt[0]!).toBe(4_000);
  });

  it('R-UI-097 the keyboard: Down enters the list and crosses groups, Up from the first entry returns to the text, nothing wraps, Enter opens, Escape closes and then empties', async () => {
    const { root, fixture } = await render('sam');
    await open(fixture, root);
    typeText(root, 'web');
    await answered(fixture, root);
    const field = input(root);
    expect(field.getAttribute('aria-expanded')).toBe('true');
    expect(field.getAttribute('aria-controls')).toBe('search-suggestions');
    expect(field.getAttribute('aria-autocomplete')).toBe('list');
    expect(field.getAttribute('aria-activedescendant')).toBeNull();
    const all = options(root);
    const firstGroupSize = options(root.querySelector('[role="group"]')!).length;
    for (let i = 0; i < firstGroupSize + 1; i++) press(root, 'ArrowDown');
    await settle(fixture);
    expect(field.getAttribute('aria-activedescendant')).toBe(all[firstGroupSize]!.id);
    for (let i = 0; i < all.length + 3; i++) press(root, 'ArrowDown');
    await settle(fixture);
    expect(field.getAttribute('aria-activedescendant')).toBe(options(root).at(-1)!.id);
    for (let i = 0; i < all.length + 3; i++) press(root, 'ArrowUp');
    await settle(fixture);
    expect(field.getAttribute('aria-activedescendant')).toBeNull();
    press(root, 'ArrowDown');
    press(root, 'ArrowDown');
    await settle(fixture);
    expect(spokenText(options(root)[1]!)).toBe('npm-all · web');
    press(root, 'Enter');
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/npm-all');
    await open(fixture, root);
    typeText(root, 'web');
    await answered(fixture, root);
    press(root, 'Escape');
    await settle(fixture);
    expect(field.getAttribute('aria-expanded')).toBe('false');
    expect(field.value).toBe('web');
    press(root, 'Escape');
    await settle(fixture);
    expect(field.value).toBe('');
    press(root, 'ArrowDown', { altKey: true });
    await settle(fixture);
    expect(field.getAttribute('aria-expanded')).toBe('true');
    expect(field.getAttribute('aria-activedescendant')).toBeNull();
    press(root, 'Tab');
    await settle(fixture);
    expect(field.getAttribute('aria-expanded')).toBe('false');
  });

  it('R-UI-098 Enter without an active entry opens the results page with the text, never a route under /admin', async () => {
    const { root, fixture } = await render('ada');
    await open(fixture, root);
    typeText(root, 'test');
    await answered(fixture, root);
    press(root, 'Enter');
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=test');
  });
});

describe('The active entry when a newer answer replaces the list (R-UI-097)', () => {
  const NPM_CACHE = { project: 'web', key: 'npm-cache', format: 'npm', class: 'remote' as const };
  const activeName = (root: HTMLElement): string | null => {
    const id = input(root).getAttribute('aria-activedescendant');
    return id === null ? null : spokenText(document.getElementById(id)!);
  };
  const live = (root: HTMLElement): string => text(root.querySelector('[aria-live="polite"]')!);
  const move = (option: HTMLElement, x: number, y: number): void => {
    option.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, screenX: x, screenY: y }));
  };

  /**
   * sam's list for `npm` (npm-local, npm-all, npm-vendor); then `npm-` is typed and its answer held, so the reader walks the list
   * of `npm` while the newer answer is on its way.
   */
  async function walking() {
    const r = await render('sam');
    await open(r.fixture, r.root);
    typeText(r.root, 'npm');
    await answered(r.fixture, r.root);
    expect(said(options(r.root))).toEqual(['npm-local · web', 'npm-all · web', 'npm-vendor · web-frontend']);
    r.search.hold = true;
    typeText(r.root, 'npm-');
    await requested(r.fixture, r.search, 2);
    expect(status(r.root)).toBe('Searching…');
    return r;
  }

  async function answer(r: Awaited<ReturnType<typeof walking>>): Promise<void> {
    r.search.hold = false;
    r.search.release();
    await settle(r.fixture);
  }

  it('R-UI-097 the entry the reader walked to stays active where the new list holds it, under the same name, and Enter opens it', async () => {
    const r = await walking();
    press(r.root, 'ArrowDown');
    press(r.root, 'ArrowDown');
    await settle(r.fixture);
    const before = input(r.root).getAttribute('aria-activedescendant');
    expect(activeName(r.root)).toBe('npm-all · web');
    r.search.repositories = [NPM_CACHE, ...r.search.repositories];
    await answer(r);
    expect(said(options(r.root))).toEqual(['npm-cache · web', 'npm-local · web', 'npm-all · web', 'npm-vendor · web-frontend']);
    // The same entry under the same id: a screen reader is not told of a new entry, and the live region says the new count.
    expect(input(r.root).getAttribute('aria-activedescendant')).toBe(before);
    expect(activeName(r.root)).toBe('npm-all · web');
    expect(options(r.root).filter((o) => o.getAttribute('aria-selected') === 'true').map((o) => spokenText(o))).toEqual(['npm-all · web']);
    expect(live(r.root)).toBe('4 suggestions.');
    press(r.root, 'Enter');
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/npm-all');
  });

  it('R-UI-097 R-UI-098 a new list without the entry leaves none active, and Enter opens the results page', async () => {
    const r = await walking();
    press(r.root, 'ArrowDown');
    press(r.root, 'ArrowDown');
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-all · web');
    r.search.repositories = r.search.repositories.filter((x) => x.key !== 'npm-all');
    await answer(r);
    expect(said(options(r.root))).toEqual(['npm-local · web', 'npm-vendor · web-frontend']);
    expect(input(r.root).getAttribute('aria-activedescendant')).toBeNull();
    expect(options(r.root).some((o) => o.getAttribute('aria-selected') === 'true')).toBe(false);
    expect(live(r.root)).toBe('2 suggestions.');
    press(r.root, 'Enter');
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=npm-');
  });

  it('R-UI-097 R-UI-098 a new list that is empty leaves none active, says so, and Enter opens the results page', async () => {
    const r = await walking();
    press(r.root, 'ArrowDown');
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-local · web');
    r.search.repositories = [];
    await answer(r);
    expect(options(r.root)).toHaveLength(0);
    expect(input(r.root).getAttribute('aria-activedescendant')).toBeNull();
    expect(live(r.root)).toBe('No suggestions.');
    press(r.root, 'ArrowDown');
    await settle(r.fixture);
    expect(input(r.root).getAttribute('aria-activedescendant')).toBeNull();
    press(r.root, 'Enter');
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?q=npm-');
  });

  it('R-UI-097 a list that changes under a resting pointer keeps the keyboard’s entry; the pointer takes one when it moves', async () => {
    const r = await walking();
    move(options(r.root)[0]!, 10, 10);
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-local · web');
    press(r.root, 'ArrowDown');
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-all · web');
    r.search.repositories = [NPM_CACHE, ...r.search.repositories];
    await answer(r);
    // The browser reports the content moving under the pointer as a move at the same place, now over npm-cache.
    move(options(r.root)[0]!, 10, 10);
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-all · web');
    move(options(r.root)[1]!, 10, 40);
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-local · web');
  });

  it('R-UI-097 a held Down that meets a new list goes on from where its entry now stands; a held Enter acts once', async () => {
    const r = await walking();
    press(r.root, 'ArrowDown');
    press(r.root, 'ArrowDown', { repeat: true });
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-all · web');
    r.search.repositories = [NPM_CACHE, ...r.search.repositories];
    await answer(r);
    press(r.root, 'ArrowDown', { repeat: true });
    await settle(r.fixture);
    expect(activeName(r.root)).toBe('npm-vendor · web-frontend');
    // A repeat of an Enter held since before opens nothing; the press opens the entry, and its repeats open nothing more.
    const url = TestBed.inject(Router).url;
    const repeat = press(r.root, 'Enter', { repeat: true });
    await settle(r.fixture);
    expect(repeat.defaultPrevented).toBe(true);
    expect(TestBed.inject(Router).url).toBe(url);
    press(r.root, 'Enter');
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/web-frontend/repositories/npm-vendor');
    press(r.root, 'Enter', { repeat: true });
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/projects/web-frontend/repositories/npm-vendor');
  });
});
