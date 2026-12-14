import { provideHttpClient } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RepositoriesApi } from '../api/repositories-api';
import { provideFakeApis } from '../api/testing/fakes';
import { FakeRepositoriesApi, GENERIC_FORMAT, OCI_FORMAT } from '../api/testing/fakes-catalog';
import { routes } from '../app.routes';
import { ApiError } from '../api/problem';
import { SessionApi } from '../api/session-api';
import { LoginApi } from '../api/login-api';
import { FakeLoginApi, FakeSessionApi } from '../api/testing/fakes';
import { Breadcrumbs } from './breadcrumbs';
import { SessionStore } from './session-store';

/** The trail of a URL of the real route map (R-UI-003), as the shell would render it. */
async function trailAt(url: string, setup?: () => void) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [provideRouter(routes), provideHttpClient(), ...provideFakeApis()],
  });
  setup?.();
  const router = TestBed.inject(Router);
  const crumbs = TestBed.inject(Breadcrumbs);
  await router.navigateByUrl(url);
  return crumbs.trail().map((c) => ({ label: c.label, link: c.commands?.join('/') ?? null, literal: c.literal }));
}

describe('Breadcrumbs', () => {
  it('R-UI-002 a list screen reads area, then screen; the area is a name without a link', async () => {
    expect(await trailAt('/admin/users')).toEqual([
      { label: 'Admin area', link: null, literal: false },
      { label: 'Users', link: '//admin/users', literal: false },
    ]);
  });

  it('R-UI-002 a property set\'s editor reads Settings, Property sets, then the set: the list is a step of its trail', async () => {
    const trail = await trailAt('/admin/settings/property-sets/build-info');
    expect(trail.slice(-2)).toEqual([
      { label: 'Property sets', link: '//admin/settings/property-sets', literal: false },
      { label: 'build-info', link: '//admin/settings/property-sets/build-info', literal: false },
    ]);
  });

  it('R-UI-002 the files of one deletion read the trash can, then the deletion: the trash can is a step of its trail', async () => {
    const trail = await trailAt('/projects/web/repositories/my-repo/trash/op-msi');
    expect(trail.slice(-2)).toEqual([
      { label: 'Trash can', link: '//projects/web/repositories/my-repo/trash', literal: false },
      { label: 'op-msi', link: '//projects/web/repositories/my-repo/trash/op-msi', literal: true },
    ]);
  });

  it('R-UI-002 the repositories of every project are a page of the main area: a trail of one step, which is not shown', async () => {
    expect(await trailAt('/repositories?format=npm')).toEqual([]);
  });

  it('R-UI-002 a detail screen of a project reads projects, the project, the section, then the parameter value', async () => {
    expect(await trailAt('/projects/web/repositories/my-repo')).toEqual([
      { label: 'Projects', link: '//projects', literal: false },
      { label: 'web', link: '//projects/web', literal: true },
      { label: 'Repositories', link: '//projects/web/repositories', literal: false },
      { label: 'my-repo', link: '//projects/web/repositories/my-repo', literal: true },
    ]);
  });

  it('R-UI-224 a visitor without a session reads the project\'s Vulnerabilities as a name: the report needs a session', async () => {
    const anonymous = async () => {
      const store = TestBed.inject(SessionStore);
      (TestBed.inject(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, { code: 'unauthenticated', detail: 'no session' }, 'rid');
      // Some repository is public: the application runs for the visitor instead of sending it to the sign-in (R-UI-057).
      const login = TestBed.inject(LoginApi) as FakeLoginApi;
      login.optionsResult = { ...login.optionsResult, publicContent: true };
      await store.load();
    };
    const url = '/projects/web/vulnerabilities/advisories/npm/GHSA-aaaa-aaaa-0001';
    const signedIn = await trailAt(url);
    expect(signedIn[2]).toEqual({ label: 'Vulnerabilities', link: '//projects/web/vulnerabilities', literal: false });
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideRouter(routes), provideHttpClient(), ...provideFakeApis()] });
    await anonymous();
    const router = TestBed.inject(Router);
    const crumbs = TestBed.inject(Breadcrumbs);
    await router.navigateByUrl(url);
    const trail = crumbs.trail();
    expect(trail[2]).toEqual({ label: 'Vulnerabilities', commands: null, literal: false });
    expect(trail[1]?.commands).not.toBeNull();
  });

  it('R-UI-002 no step of a project screen links to a route that does not exist', async () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideRouter(routes), provideHttpClient(), ...provideFakeApis()] });
    const router = TestBed.inject(Router);
    const crumbs = TestBed.inject(Breadcrumbs);
    // Not the screens that ask before they are left (the repository and the mapping editors): without an outlet they have no component to ask.
    for (const url of [
      '/projects/web/repositories/generic-local/files/releases/1.0',
      '/projects/web/packages/npm/@team-a/ui',
      '/projects/web/packages/npm/@team-a/ui@1.4.0',
      '/projects/web/policies/team-a',
      '/projects/web/service-accounts/ci-bot',
      '/projects/web/vulnerabilities/findings/abc',
      '/projects/web/vulnerabilities/advisories/npm/GHSA-aaaa-aaaa-0001',
      '/projects/web/ci/test',
    ]) {
      await router.navigateByUrl(url);
      // The last step is the page itself, shown without a link.
      for (const crumb of crumbs.trail().slice(0, -1)) {
        if (!crumb.commands) continue;
        const target = crumb.commands.join('/').replace(/^\/\//, '/');
        expect(router.parseUrl(target)).toBeTruthy();
        expect(await router.navigateByUrl(target), `${url}: ${crumb.label} -> ${target}`).toBe(true);
        expect(router.url).not.toContain('**');
        await router.navigateByUrl(url);
      }
    }
  });

  it('R-UI-124 the guides name a format as people read it, not by its key', async () => {
    const catalog = (): void => {
      (TestBed.inject(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
    };
    expect(await trailAt('/guides/oci', catalog)).toEqual([
      { label: 'Guides', link: '//guides', literal: false },
      { label: 'OCI (Docker)', link: '//guides/oci', literal: true },
    ]);
    expect((await trailAt('/guides/oci/local', catalog)).map((c) => c.label)).toEqual(['Guides', 'OCI (Docker)', 'Set up client']);
    // A format the catalog does not know keeps its key.
    expect((await trailAt('/guides/zzz', catalog)).map((c) => c.label)).toEqual(['Guides', 'zzz']);
  });

  it('R-UI-002 a literal child route such as "new" uses its title', async () => {
    const trail = await trailAt('/projects/web/repositories/new');
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Repositories', 'New repository']);
  });

  it('R-UI-002 R-UI-080 the creation form of a format adds its resolved title after the chooser', async () => {
    const trail = await trailAt('/projects/web/repositories/new/generic');
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Repositories', 'New repository', 'New Generic repository']);
    expect(trail[3]?.link).toBe('//projects/web/repositories/new');
  });

  it('R-UI-002 R-UI-080 the creation form of an unknown format is the chooser: its trail ends at one step New repository', async () => {
    const trail = await trailAt('/projects/web/repositories/new/no-such-format');
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Repositories', 'New repository']);
  });

  it('R-UI-002 a multi-segment route skips the fixed word and keeps the parameters', async () => {
    expect((await trailAt('/admin/endpoints/customers/rules/docs')).map((c) => c.label)).toEqual([
      'Admin area',
      'Endpoints',
      'customers',
      'docs',
    ]);
    expect((await trailAt('/admin/endpoints/customers/rules/new')).map((c) => c.label)).toEqual([
      'Admin area',
      'Endpoints',
      'customers',
      'New exposure rule',
    ]);
  });

  it('R-UI-002 R-UI-010 the trail of a folder or a file ends at its repository: the page shows the folders once, in its own path', async () => {
    const trail = await trailAt('/projects/web/repositories/generic-local/files/docs/guide');
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Repositories', 'generic-local']);
    expect(trail.at(-1)).toEqual({ label: 'generic-local', link: '//projects/web/repositories/generic-local', literal: true });
  });

  it('R-UI-002 R-UI-003 a package adds one step with its whole name, scope slash included, linking the package', async () => {
    const trail = await trailAt('/projects/web/packages/npm/@team-a/ui');
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Packages', '@team-a/ui']);
    expect(trail[2]?.link).toBe('//projects/web/packages');
    expect(trail[3]).toEqual({ label: '@team-a/ui', link: '//projects/web/packages/npm/@team-a/ui', literal: true });
  });

  it('R-UI-002 R-UI-111 a version adds the package, linking its page without the version, and then the version', async () => {
    const trail = await trailAt('/projects/web/packages/npm/@team-a/ui@1.4.0');
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Packages', '@team-a/ui', '1.4.0']);
    expect(trail[3]).toEqual({ label: '@team-a/ui', link: '//projects/web/packages/npm/@team-a/ui', literal: true });
    expect(trail[4]).toEqual({ label: '1.4.0', link: '//projects/web/packages/npm/@team-a/ui@1.4.0', literal: true });
  });

  it('R-UI-111 a package whose address holds its key is named by its name once its page has it, the link kept', async () => {
    await trailAt('/projects/web/packages/ansible/role/16@1.2.0');
    const crumbs = TestBed.inject(Breadcrumbs);
    crumbs.name('role/16', 'geerlingguy.pip');
    crumbs.name('@team-a/ui', '@team-a/ui');
    const trail = crumbs.trail().map((c) => ({ label: c.label, link: c.commands?.join('/') ?? null }));
    expect(trail.map((c) => c.label)).toEqual(['Projects', 'web', 'Packages', 'geerlingguy.pip', '1.2.0']);
    expect(trail[3]?.link).toBe('//projects/web/packages/ansible/role/16');
  });

  it('R-UI-002 a nested system screen reads area, screen group, screen', async () => {
    expect((await trailAt('/admin/system/jobs')).map((c) => c.label)).toEqual(['Admin area', 'System status', 'Jobs']);
  });

  it('R-UI-002 a trail of one step is left out because it repeats the page title', async () => {
    expect(await trailAt('/guides')).toEqual([]);
  });

  it('R-UI-029 a page of the user settings reads the area, then the category; the area is a name without a link', async () => {
    const trail = await trailAt('/user-settings/preferences');
    expect(trail.map((c) => c.label)).toEqual(['User settings', 'Preferences']);
    expect(trail[0]).toEqual(expect.objectContaining({ link: null }));
  });
});
