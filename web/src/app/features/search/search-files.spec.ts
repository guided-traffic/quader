import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { SearchApi } from '../../api/search-api';
import { FakeRepositoriesApi, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeSearchApi, fileHit } from '../../api/testing/fakes-search';
import { LIVE_SLOW_MS } from '../../core/live-refresh';
import { applyFilters, choosePrincipal, expectAccessible, openFilters, renderScreen, settle, text } from '../../testing/screen';
import { endOfDay, fileQuery, isChecksum, NO_FILE_FILTERS, startOfDay } from './file-search';
import { SearchResults } from './search-results';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;

async function open(inputs: Record<string, unknown>, setup?: (get: Get) => void) {
  const r = await renderScreen(SearchResults, {
    inputs: { kind: 'file', ...inputs },
    setup: (get) => {
      (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [PACKAGE_FORMAT];
      setup?.(get);
    },
  });
  await settle(r.fixture);
  return { ...r, search: r.get(SearchApi) as FakeSearchApi };
}

const rows = (root: HTMLElement): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('tbody tr')];
const names = (root: HTMLElement): string[] => rows(root).map((tr) => text(tr.querySelector('th .entry-name')!));
/** The address after a navigation, its parameters in a fixed order. */
const address = (): string => {
  const url = new URL(TestBed.inject(Router).url, 'http://x');
  url.searchParams.sort();
  return `${url.pathname}${url.search}`;
};

describe('The file search in the browser (R-UI-015)', () => {
  it('R-UI-015 a text is a checksum in the forms of the API, any other text a name', () => {
    expect(isChecksum('9f2c1d0b6a1e7b6f0c4e2a9d8b7f6e5d4c3b2a1908f7e6d5c4b3a2918f7e6d5c')).toBe(true);
    expect(isChecksum('sha256:9F2C1D0B6A1E7B6F0C4E2A9D8B7F6E5D4C3B2A1908F7E6D5C4B3A2918F7E6D5C')).toBe(true);
    expect(isChecksum('d41d8cd98f00b204e9800998ecf8427e')).toBe(true);
    expect(isChecksum('da39a3ee5e6b4b0d3255bfef95601890afd80709')).toBe(true);
    expect(isChecksum(`sha512-${'A'.repeat(86)}==`)).toBe(true);
    expect(isChecksum('sha1-2jmj7l5rSw0yVb/vlWAYkK/YBwk=')).toBe(true);
    for (const t of ['setup', 'deadbeef', 'sha256:abc', '9f2c1d0b6a1e7b6f0c4e2a9d8b7f6e5d4c3b2a1908f7e6d5c4b3a2918f7e6d5z']) {
      expect(isChecksum(t)).toBe(false);
    }
  });

  it('R-UI-015 R-API-011 a day of a date field is a time of the API: from its start, to the start of the day after', () => {
    const q = fileQuery('setup', { ...NO_FILE_FILTERS, createdFrom: '2026-12-01', createdTo: '2026-12-06', notDownloadedSince: '2026-11-01' }, 'relevance')!;
    expect(q.name).toBe('setup');
    expect(new Date(q.createdFrom!).getTime()).toBe(new Date('2026-12-01T00:00:00').getTime());
    expect(new Date(q.createdTo!).getTime()).toBe(new Date('2026-12-07T00:00:00').getTime());
    expect(new Date(q.notDownloadedSince!).getTime()).toBe(new Date('2026-11-01T00:00:00').getTime());
    expect(startOfDay('2026-12-06')).toMatch(/^2026-12-06T00:00:00(Z|[+-]\d\d:\d\d)$/);
    expect(endOfDay('2026-12-31')).toMatch(/^2027-01-01T00:00:00/);
    // Nothing selects a file: no request.
    expect(fileQuery('s', NO_FILE_FILTERS, 'relevance')).toBeNull();
    expect(fileQuery('', { ...NO_FILE_FILTERS, pathGlob: 'icons/**' }, 'name')).toEqual(
      expect.objectContaining({ pathGlob: 'icons/**', sort: 'name' }),
    );
  });

  it('R-UI-015 a name longer than files are searched by is said in a sentence, without a request; a checksum of any length is searched', async () => {
    expect(fileQuery('n'.repeat(100), NO_FILE_FILTERS, 'relevance')?.name).toHaveLength(100);
    expect(fileQuery('n'.repeat(101), { ...NO_FILE_FILTERS, pathGlob: 'icons/**' }, 'relevance')).toBeNull();
    expect(fileQuery('a'.repeat(128), NO_FILE_FILTERS, 'relevance')?.checksum).toHaveLength(128);
    const r = await open({ q: 'n'.repeat(101) });
    expect(text(r.root)).toContain('Files are searched by name for at most 100');
    expect(r.root.querySelector('[data-testid="error-notice"]')).toBeNull();
    expect(r.search.fileQueries).toEqual([]);
  });

  it('R-UI-015 R-API-028 the tab Files lists the hits as the API ranks them, the match bold and a similar name marked, each with its folder and where it is', async () => {
    const r = await open({ q: 'setup' });
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Files');
    expect(r.search.fileQueries.at(-1)).toEqual(expect.objectContaining({ name: 'setup' }));
    expect(r.search.fileQueries.at(-1)?.sort).toBeUndefined();
    expect(names(r.root)).toEqual(['setup', 'setup-guide.pdf', 'readme-setup.txt', 'QuaderSetup.msi', 'settup.exe']);
    const bold = rows(r.root).map((tr) => [...tr.querySelectorAll('th .entry-name b')].map((b) => text(b)));
    expect(bold).toEqual([['setup'], ['setup'], ['setup'], ['Setup'], []]);
    // A similar name holds nothing to mark: it says why it is here.
    expect(rows(r.root).map((tr) => tr.querySelector('.similar-mark') !== null)).toEqual([false, false, false, false, true]);
    const msi = rows(r.root)[3]!;
    expect(msi.querySelector('th a.hit-name')!.getAttribute('href')).toBe('/projects/web/repositories/generic-local/files/installers/1.4/QuaderSetup.msi');
    const folder = msi.querySelector<HTMLAnchorElement>('.hit-folder')!;
    expect(text(folder)).toContain('installers/1.4/');
    expect(folder.getAttribute('href')).toBe('/projects/web/repositories/generic-local/files/installers/1.4');
    expect(folder.getAttribute('aria-label')).toBe('Show in its folder installers/1.4');
    const where = msi.querySelector('td.where-cell')!;
    expect(text(where)).toBe('web/generic-local');
    // A generic file has the clients' commands of its folder; nothing leads into the admin area.
    expect(msi.querySelector('td.actions quader-client-command-menu')).not.toBeNull();
    const heads = [...r.root.querySelectorAll('thead th')].map((th) => text(th).replace(/(info|unfold_more)+$/, '').trim());
    // The size stands under the name with its folder (one column less, a table at 1,024 px), which the column's help says (R-UI-300).
    expect(heads.slice(0, 3)).toEqual(['Name', 'Where', 'Last change']);
    expect(text(msi.querySelector('.hit-facts')!)).toContain('47.1 KiB');
    expect([...r.root.querySelectorAll('a[href]')].map((a) => a.getAttribute('href')!).filter((h) => h.startsWith('/admin'))).toEqual([]);
    await expectAccessible(r.root);
  });

  it('R-UI-015 a file of a package names its version as a link and offers its download by path as every row does', async () => {
    const r = await open({ q: 'ui-kit' });
    const row = rows(r.root)[0]!;
    const version = row.querySelector<HTMLAnchorElement>('.hit-package a')!;
    expect(text(version)).toBe('@web/ui-kit 1.4.0');
    expect(version.getAttribute('href')).toBe('/projects/web/packages/npm/@web/ui-kit@1.4.0');
    expect(row.querySelector('td.actions quader-client-command-menu')).not.toBeNull();
  });

  it('R-UI-283 a hit its upstream names by a content address is named by its label, its real name a detail', async () => {
    const r = await open({ q: 'acme' }, (get) => {
      (get(SearchApi) as FakeSearchApi).fileHits = [fileHit('web', 'gems', 'gems/acme-1.0-a6fa4896.gem', { format: 'rubygems', label: 'java', match: 'prefix' })];
    });
    expect(names(r.root)).toEqual(['acme-1.0.gem, java']);
    expect(rows(r.root)[0]!.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toBe('File name and checksums of acme-1.0.gem, java');
    expect(rows(r.root)[0]!.querySelector('quader-client-command-menu button')!.getAttribute('aria-label')).not.toContain('a6fa4896');
  });

  it('R-UI-283 a hit in a Conan revision names its folder by the recipe, the revision a detail', async () => {
    const rrev = '5b'.repeat(16);
    const r = await open({ q: 'conanfile' }, (get) => {
      (get(SearchApi) as FakeSearchApi).fileHits = [fileHit('web', 'cpp', `acme/1.0.0/_/_/${rrev}/export/conanfile.py`, { format: 'conan', match: 'prefix' })];
    });
    const row = rows(r.root)[0]!;
    const folder = row.querySelector('.hit-folder')!;
    expect(text(folder)).toContain('export in acme/1.0.0');
    expect(text(folder)).not.toContain(rrev);
    expect(folder.getAttribute('aria-label')).toBe('Show in its folder export in acme/1.0.0');
    expect(folder.getAttribute('href')).toContain(rrev);
    expect(row.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toBe('Checksums of conanfile.py');
  });

  it('R-UI-015 a file of a disabled repository offers no address and no command, and its repository says Disabled', async () => {
    const r = await open({ q: 'setup' }, (get) => {
      const search = get(SearchApi) as FakeSearchApi;
      search.fileHits = search.fileHits.map((h) => (h.path === 'installers/setup' ? { ...h, repository: 'generic-off', disabled: true } : h));
    });
    const off = rows(r.root).find((tr) => text(tr.querySelector('th .entry-name')!) === 'setup')!;
    expect(off.querySelector('td.actions quader-client-command-menu')).toBeNull();
    expect(text(off.querySelector('[data-testid="hit-disabled"]')!)).toBe('Disabled');
    // The other rows keep their address and commands, and say nothing of it.
    const on = rows(r.root).filter((tr) => tr !== off);
    expect(on.every((tr) => tr.querySelector('td.actions quader-client-command-menu') !== null)).toBe(true);
    expect(on.some((tr) => tr.querySelector('[data-testid="hit-disabled"]') !== null)).toBe(false);
    await expectAccessible(r.root);
  });

  it('R-UI-015 a checksum in the top bar searches by content and finds every copy', async () => {
    const sha = 'ab'.repeat(32);
    const r = await open({ q: `sha256:${sha.toUpperCase()}` }, (get) => {
      const fake = get(SearchApi) as FakeSearchApi;
      fake.fileHits = [
        fileHit('web', 'generic-local', 'dist/app.tgz', { sha256: sha }),
        fileHit('web', 'scratch', 'app.tgz', { sha256: sha }),
        fileHit('platform', 'downloads', 'agent/app.tgz', { sha256: sha }),
      ];
    });
    expect(r.search.fileQueries.at(-1)).toEqual(expect.objectContaining({ checksum: `sha256:${sha.toUpperCase()}` }));
    expect(r.search.fileQueries.at(-1)?.name).toBeUndefined();
    expect(rows(r.root)).toHaveLength(3);
    expect(r.root.querySelector('th .entry-name b')).toBeNull();
  });

  it('R-UI-015 R-API-028 without a name, a checksum or a path the tab asks for one, also when the server answers so', async () => {
    const short = await open({ q: 's' });
    expect(text(short.root)).toContain('Type a name, a checksum or a path.');
    expect(short.search.fileQueries).toEqual([]);
    const refused = await open({ q: '', pathGlob: '**' }, (get) => {
      (get(SearchApi) as FakeSearchApi).filesFailure = new ApiError(
        422,
        { code: 'validation_failed', errors: [{ pointer: 'name', code: 'invalid_value', reason: 'at_least_one', detail: 'name, checksum or a selective pathGlob is required' }] },
        'req-1',
      );
    });
    expect(text(refused.root)).toContain('Type a name, a checksum or a path.');
    expect(refused.root.querySelector('quader-error-notice')).toBeNull();
  });

  it('R-UI-015 an empty answer says what was searched and offers the next step', async () => {
    const plain = await open({ q: 'zzqx' });
    expect(text(plain.root)).toContain('Nothing you may read matches “zzqx”.');
    expect(text(plain.root)).toContain('a similar spelling, its checksum');
    const filtered = await open({ q: 'zzqx', format: 'npm' });
    const clear = [...filtered.root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b) === 'Clear all filters')!;
    clear.click();
    await settle(filtered.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?kind=file');
  });

  it('R-UI-015 R-UI-100 every filter of the address goes to the API and stands as a chip; removing a chip changes only its filter', async () => {
    const r = await open({
      q: 'setup',
      pathGlob: 'installers/**',
      repository: ['web/generic-local'],
      project: 'web',
      format: 'generic',
      modifiedFrom: '2026-12-01',
      notDownloadedSince: 'not-a-day',
    });
    expect(r.search.fileQueries.at(-1)).toEqual(
      expect.objectContaining({ name: 'setup', pathGlob: 'installers/**', repository: ['web/generic-local'], project: 'web', format: ['generic'] }),
    );
    // A day typed by hand that is no day never reaches the API.
    expect(r.search.fileQueries.at(-1)?.notDownloadedSince).toBeUndefined();
    const chips = [...r.root.querySelectorAll('.chip-text')].map((c) => text(c));
    expect(chips.slice(0, 4)).toEqual(['Path: installers/**', 'Project: web', 'Repository: web/generic-local', 'Format: generic']);
    expect(chips[4]).toMatch(/^Last change: ≥ /);
    r.root.querySelector<HTMLButtonElement>('button[aria-label="Remove the filter Path: installers/**"]')!.click();
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?kind=file');
  });

  it('R-UI-015 the drawer finds a repository as one types it and never reads the list of every repository', async () => {
    let listed = 0;
    const r = await open({ q: 'setup', repository: ['web/gone'] }, (get) => {
      const repositories = get(RepositoriesApi) as FakeRepositoriesApi;
      const listAll = repositories.listAll.bind(repositories);
      repositories.listAll = (...args) => {
        listed++;
        return listAll(...args);
      };
    });
    const field = (await openFilters(r.fixture, r.root)).querySelector<HTMLElement>('quader-principal-field')!;
    // The one the address names stands as a chip and can be taken off, whatever became of it.
    expect(text(field.querySelector('.chips')!)).toContain('web/gone');
    const wanted = r.search.repositories[0]!;
    const name = `${wanted.project}/${wanted.key}`;
    await choosePrincipal(r.fixture, field, 'Repository', name, name);
    await applyFilters(r.fixture);
    expect(new URL(TestBed.inject(Router).url, 'http://x').searchParams.getAll('repository')).toEqual(['web/gone', name]);
    expect(listed).toBe(0);
  });

  it('R-UI-015 R-API-028 a property of the drawer selects files by itself, goes to the API as property and stands as a chip', async () => {
    expect(fileQuery('', { ...NO_FILE_FILTERS, property: ' qa.status=passed ' }, 'relevance')).toEqual(
      expect.objectContaining({ property: ['qa.status=passed'] }),
    );
    const r = await open({ q: '', property: 'qa.status=passed' }, (get) => {
      (get(SearchApi) as FakeSearchApi).fileHits = [];
    });
    expect(r.search.fileQueries.at(-1)).toEqual(expect.objectContaining({ property: ['qa.status=passed'] }));
    expect(r.search.fileQueries.at(-1)?.name).toBeUndefined();
    expect([...r.root.querySelectorAll('.chip-text')].map((c) => text(c))).toEqual(['Property: qa.status=passed']);
    expect(text(r.root)).toContain('No file you may read has the property “qa.status=passed”.');
    r.root.querySelector<HTMLButtonElement>('button[aria-label="Remove the filter Property: qa.status=passed"]')!.click();
    await settle(r.fixture);
    expect(TestBed.inject(Router).url).toBe('/search?kind=file');
  });

  it('R-UI-015 R-API-028 the headers Name and Last change sort on the server; Name chosen again returns to the best match', async () => {
    const r = await open({ q: 'setup' });
    const header = (label: string) => [...r.root.querySelectorAll('thead th')].find((th) => text(th).startsWith(label))!;
    header('Last change').querySelector<HTMLButtonElement>('.th-sort')!.click();
    await settle(r.fixture);
    expect(address()).toBe('/search?kind=file&sort=-modifiedAt');
    const named = await open({ q: 'setup', sort: 'name' });
    expect(named.search.fileQueries.at(-1)?.sort).toBe('name');
    const nameHeader = [...named.root.querySelectorAll('thead th')].find((th) => text(th).startsWith('Name'))!;
    expect(nameHeader.getAttribute('aria-sort')).toBe('ascending');
    nameHeader.querySelector<HTMLButtonElement>('.th-sort')!.click();
    await settle(named.fixture);
    expect(TestBed.inject(Router).url).not.toContain('sort=');
  });
});

describe('The results page reads itself again (R-UI-213)', () => {
  beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
  afterEach(() => void vi.useRealTimers());

  it('R-UI-213 the tab Files shows a new file within 30 s without a reload, the rows in place', async () => {
    const r = await open({ q: 'setup' });
    expect(rows(r.root)).toHaveLength(5);
    r.search.fileHits = [...r.search.fileHits, fileHit('web', 'generic-local', 'setup.sh')];
    await vi.advanceTimersByTimeAsync(LIVE_SLOW_MS);
    await settle(r.fixture);
    expect(names(r.root)).toContain('setup.sh');
  });

  it('R-UI-213 the other tabs read their rows again every 30 s while they are seen', async () => {
    // Every page the list reads, counted where the fetcher is called: a read again in place reuses the traversal's fetcher.
    let reads = 0;
    const r = await open({ q: 'generic', kind: 'repository' }, (get) => {
      const repos = get(RepositoriesApi) as FakeRepositoriesApi;
      const list = repos.list.bind(repos);
      repos.list = (filters) => {
        const fetch = list(filters);
        return (cursor, limit) => {
          reads++;
          return fetch(cursor, limit);
        };
      };
    });
    const before = reads;
    expect(before).toBeGreaterThan(0);
    await vi.advanceTimersByTimeAsync(LIVE_SLOW_MS - 1);
    await settle(r.fixture);
    expect(reads).toBe(before);
    await vi.advanceTimersByTimeAsync(1);
    await settle(r.fixture);
    expect(reads).toBe(before + 1);
  });
});
