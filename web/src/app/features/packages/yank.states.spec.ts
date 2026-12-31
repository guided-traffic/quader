import { describe, it } from 'vitest';
import { Router } from '@angular/router';
import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { Get, REQUEST_ID, click, expectState, failNext, openDialog, openInPage, until } from '../../testing/states';
import { PackageVersionPage } from './package-version';
import { YankDialog, YankDialogData } from './yank-dialog';

/**
 * The dialog of **Yank version** and **Change reason** (R-API-085, Q-UI-2016), as the version's head opens it (package-version.ts
 * `openYank`, width 40 rem): a long package name and version, a long reason and two repositories to choose from; and its refusal by the
 * server, whole. And the menu of a gem of which one platform alone is yanked (R-GEMS-012): the version is not, and **Undo yank** stands
 * beside **Yank version**.
 */
const yanked: YankDialogData = {
  format: 'pypi',
  name: 'customer-portal-api-client-generated-from-the-openapi-document',
  version: '0.4.0rc1.post20261118',
  repositories: ['platform-engineering/pypi-internal-release-candidates', 'platform/pypi-internal'],
  current: {
    reason:
      'The wheel for CPython 3.13 on manylinux was built against the wrong ABI and fails to import; use 0.4.1, which fixes the build. ' +
      'See https://git.example.invalid/portal/api-client/-/issues/412.',
  },
};

const refusal = new ApiError(
  422,
  { code: 'not_applicable', status: 422, detail: 'A remote repository shows the yank its upstream records; it is set at the upstream.', requestId: REQUEST_ID },
  REQUEST_ID,
);

const GEM = 'customer-portal-native-extensions';

/** The version of the packages' fake as a gem of three platforms, one of them yanked. */
async function platformYanked(get: Get): Promise<void> {
  await get(Router).navigateByUrl('/projects/web/packages');
  (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [{ ...PACKAGE_FORMAT, name: 'rubygems', displayName: 'RubyGems', yanks: true, copies: true }];
  const packages = get(PackagesApi) as FakePackagesApi;
  for (const p of packages.packages) if (p.name === '@team-a/ui') Object.assign(p, { name: GEM, format: 'rubygems', scope: null });
  const metadata = { kind: 'rubygems-gem', platforms: [{ platform: 'arm64-darwin', yanked: true }, { platform: 'x86_64-linux-musl' }, { platform: 'ruby' }] };
  for (const v of packages.versionList) if (v.name === '@team-a/ui') Object.assign(v, { name: GEM, format: 'rubygems', metadata });
}

describe('the dialog of a yank in a browser (R-API-085, R-UI-042, R-UI-173, R-UI-175)', () => {
  it('a long name and reason and two repositories', async () => {
    await expectState('yank-dialog-change', () => openDialog(YankDialog, { width: '40rem', data: yanked }));
  });

  it('its refusal by the server, whole, under the field', async () => {
    await expectState('yank-dialog-refused', async () => {
      const { panel, get } = await openDialog(YankDialog, { width: '40rem', data: { ...yanked, current: null } });
      failNext(get(PackagesApi), 'setYank', refusal);
      await click(panel, 'Yank');
    });
  });

  it('R-GEMS-012 the menu of a version with one platform yanked', async () => {
    await expectState('yank-menu-platform', async () => {
      const page = (await openInPage(PackageVersionPage, { project: 'web', format: 'rubygems', name: GEM, version: '1.4.0' }, { setup: platformYanked }))
        .nativeElement as HTMLElement;
      await until(() => !!page.querySelector('[data-testid="version-acts"]'), 'the acts');
      page.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await until(() => document.querySelectorAll('.cdk-overlay-container .menu-item').length === 3, 'the menu with Undo yank');
    });
  });
});
