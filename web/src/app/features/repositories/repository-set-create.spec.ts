import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, Router, convertToParamMap } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { FormatDescriptor, RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, NUGET_FORMAT, OCI_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { button, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { RepositorySetCreate } from './repository-set-create';
import { newSetTitle } from './repository-set-model';

const NO_VIRTUAL: FormatDescriptor = { ...NUGET_FORMAT, classes: ['local', 'remote'] };

type Form = Awaited<ReturnType<typeof renderScreen<RepositorySetCreate>>>;

async function openSet(format: string, setup?: (fake: FakeRepositoriesApi) => void): Promise<Form & { fake: FakeRepositoriesApi }> {
  const r = await renderScreen(RepositorySetCreate, {
    inputs: { project: 'web', format },
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.formatsResult = [PACKAGE_FORMAT, OCI_FORMAT, NO_VIRTUAL];
      setup?.(fake);
    },
  });
  return { ...r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

const $ = <T extends Element = HTMLInputElement>(r: Form, selector: string) => r.root.querySelector<T & Element>(selector)!;

async function createSet(r: Form) {
  button(r.root, 'Create repository set').click();
  await settle(r.fixture);
}

describe('The form of a repository set (R-UI-023)', () => {
  it('R-UI-023 is titled after the format, starts at the default registry with Test connection, and keeps the keys under Advanced settings', async () => {
    const r = await openSet('oci');
    expect(text($(r, 'h1'))).toBe('New OCI (Docker) repository set');
    // The one-click registries of the remote form, Docker Hub chosen (R-UI-082), and Test connection beside them.
    expect([...r.root.querySelectorAll('[aria-pressed]')].map((b) => text(b))).toEqual(['Docker Hub', 'Quay', 'GitHub (ghcr.io)', 'GitLab']);
    expect($(r, '[aria-pressed="true"]').textContent?.trim()).toBe('Docker Hub');
    expect(button(r.root, 'Test connection')).toBeTruthy();
    // The keys are values in their fields, inside the closed disclosure.
    const local = $(r, '#f-set-local-key');
    expect(local.closest('.advanced-settings')).not.toBeNull();
    expect([local.value, $(r, '#f-set-remote-key').value, $(r, '#f-set-virtual-key').value]).toEqual([
      'oci-local',
      'oci-remote',
      'oci-virtual',
    ]);
    await expectAccessible(r.root);
  });

  it('R-UI-023 R-REPO-015 creates the set in one request and opens the virtual repository\'s client setup', async () => {
    const r = await openSet('npm');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    button(r.root, /Advanced settings/).click();
    await settle(r.fixture);
    type($(r, '#f-set-virtual-key'), 'team-npm');
    await settle(r.fixture);
    await createSet(r);
    expect(r.fake.quickSetups).toHaveLength(1);
    const { body, project } = r.fake.quickSetups[0]!;
    // The default registry and the suggested keys are the server's defaults: the request names only the typed key.
    expect(project).toBe('web');
    expect(body).toEqual({ format: 'npm', local: { key: 'npm-local' }, remote: { key: 'npm-remote' }, virtual: { key: 'team-npm' } });
    expect(r.fake.repositories.find((x) => x.key === 'team-npm')?.virtual?.members).toEqual(['npm-local', 'npm-remote']);
    expect(navigate).toHaveBeenCalledWith(['/projects', 'web', 'repositories', 'team-npm', 'setup']);
  });

  it('R-UI-023 R-UI-083 a refused key opens Advanced settings and stands at its field; a refused URL at the upstream', async () => {
    const r = await openSet('npm', (fake) => {
      fake.quickSetupError = new ApiError(
        409,
        {
          code: 'already_exists',
          detail: 'Nothing was created.',
          errors: [
            { pointer: '/local/key', code: 'invalid_value', reason: 'taken', detail: 'a repository of the project has this key' },
            { pointer: '/remote/remote/url', code: 'invalid_value', reason: 'url', detail: 'not an https URL' },
          ],
        },
        null,
      );
    });
    await createSet(r);
    const summary = text($(r, 'quader-error-summary'));
    expect(summary).toContain('Key of the local repository');
    expect(summary).toContain('Upstream URL');
    expect($(r, '#f-set-local-key').getAttribute('aria-invalid')).toBe('true');
    expect($(r, '#f-set-local-key').closest('quader-disclosure')?.querySelector('[aria-expanded="true"]')).not.toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-086 a key of the wrong shape is refused before the request', async () => {
    const r = await openSet('npm');
    button(r.root, /Advanced settings/).click();
    await settle(r.fixture);
    type($(r, '#f-set-remote-key'), 'Not A Key');
    await settle(r.fixture);
    await createSet(r);
    expect(r.fake.quickSetups).toHaveLength(0);
    expect(text($(r, 'quader-error-summary'))).toContain('Key of the remote repository');
  });

  it('R-UI-023 a format without virtual repositories forms no set and leads to the form of one repository', async () => {
    const r = await openSet('nuget');
    expect(text($(r, 'h1'))).toBe('New repository');
    expect(text($(r, '[role="note"]'))).toContain('The format NuGet has no repository set.');
    expect($(r, '[role="note"] a').getAttribute('href')).toBe('/projects/web/repositories/new/nuget');
  });

  it('R-UI-023 the route is titled after the format and the set, the chooser\'s title for a format without one', async () => {
    const snapshot = (format: string) => ({ paramMap: convertToParamMap({ format }) }) as ActivatedRouteSnapshot;
    const titled = async (format: string) => {
      await openSet(format);
      return TestBed.runInInjectionContext(() => newSetTitle(snapshot(format), {} as never)) as Promise<string>;
    };
    expect(await titled('npm')).toBe('New npm repository set');
    expect(await titled('nuget')).toBe('New repository');
  });
});
