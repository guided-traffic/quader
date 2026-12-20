import { createHash } from 'node:crypto';
import { Page, expect } from '@playwright/test';
import { answer } from './answer';
import { deb, debPackage, debSuites, otherProject } from './seed';
import { answerUploadToken } from './upload-token';

/**
 * Upload package on a local Debian repository (R-DEB-006, Q-DEB-152): the dialog as it opens, with the suite published last and `main` in
 * its fields and the repository's suites offered, then the newest version the seed uploaded chosen, and the result of the upload, which the
 * walk answers as the server answers a replay of the seed's own bytes. The controls are found by their place, so that the German pass
 * walks it too.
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
  const file = `${debPackage.name}_${version}_amd64.deb`;
  const bytes = deb(debPackage.name, version);
  await dialog.locator('input[type=file]').setInputFiles({ name: file, mimeType: 'application/vnd.debian.binary-package', buffer: bytes });
  yield 'upload';
  const publishPath = `/api/deb/${otherProject}/${debPackage.repo}/upload/`;
  const tokenEnds = await answerUploadToken(page, publishPath);
  const upload = `**${publishPath}**`;
  const suites = [...debSuites].sort();
  await page.route(upload, (r) =>
    r.request().method() === 'PUT'
      ? answer<'DebPackageAnswer'>(r, {
          path: `pool/${debPackage.name[0]}/${debPackage.name}/${file}`,
          package: debPackage.name,
          version,
          architecture: 'amd64',
          sha256: createHash('sha256').update(bytes).digest('hex'),
          coordinates: suites.map((distribution) => ({ distribution, component: 'main' })),
          index: suites.map((distribution) => ({ distribution, changeSeq: 1, publishedSeq: 1 })),
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="deb-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.unroute(upload);
  await tokenEnds();
  await page.keyboard.press('Escape');
}
