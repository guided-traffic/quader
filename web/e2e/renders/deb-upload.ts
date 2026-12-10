import { Page, expect } from '@playwright/test';
import { deb, debPackage } from './seed';

/**
 * Upload package on a local Debian repository (R-DEB-006, Q-DEB-152), against the profile's own server: the dialog as it opens, with the
 * suite published last and `main` in its fields and the repository's suites offered, then the newest version the seed uploaded chosen,
 * and the result of the real upload with the upload token. The file is the seed's own bytes to a suite and component it is listed in
 * already, so the upload is a replay that adds nothing and no screen after it counts a change. The controls are found by their place, so
 * that the German pass walks it too.
 */
export async function* debUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  if ((await act.count()) === 0) return;
  yield '';
  await act.click();
  const dialog = page.locator('quader-deb-upload-dialog');
  await expect(dialog.locator('#deb-upload-distribution')).toBeVisible();
  yield 'open';
  const version = debPackage.versions.at(-1)!;
  await dialog.locator('input[type=file]').setInputFiles({
    name: `${debPackage.name}_${version}_amd64.deb`,
    mimeType: 'application/vnd.debian.binary-package',
    buffer: deb(debPackage.name, version),
  });
  yield 'upload';
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="deb-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.keyboard.press('Escape');
}
