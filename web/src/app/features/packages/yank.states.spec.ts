import { describe, it } from 'vitest';
import { PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { REQUEST_ID, click, expectState, failNext, openDialog } from '../../testing/states';
import { YankDialog, YankDialogData } from './yank-dialog';

/**
 * The dialog of **Yank version** and **Change reason** (R-API-085, Q-UI-2016), as the version's head opens it (package-version.ts
 * `openYank`, width 40 rem): a long package name and version, a long reason and two repositories to choose from; and its refusal by the
 * server, whole.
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
});
