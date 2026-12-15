import { Page, expect } from '@playwright/test';
import { otherProject, remoteSource } from './seed';

/*
 * The copy and move dialog (R-UI-013, Q-UI-515, Q-UI-2077): a folder's menu with Copy to… and Move to…, the dialog with its target
 * repository, the folders of the target and the path the copy lands at, and the dry run's report the server gives for the seed; a
 * version's Copy to… in its menu, the dialog and the dry run's report by version; an image's, whose format renames, with Advanced open.
 * The dry runs change nothing, so the seed stays as the other screens expect it. The controls are found by their place, never by their
 * words: the German pass walks these too.
 */

const dialog = (page: Page) => page.locator('.quader-dialog');

/** The dialog with its targets read: the select of the target repository stands, the spinner is gone. */
async function dialogReady(page: Page): Promise<void> {
  await expect(dialog(page).locator('#copy-target')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/** The dry run of the dialog as it stands, and its report. */
async function dryRun(page: Page): Promise<void> {
  await dialog(page).locator('[data-testid="copy-dry-run"]').click();
  await expect(dialog(page).locator('[data-testid="copy-report"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/** A folder's menu with Copy to… and Move to…, the dialog with the target's folders and the path, the dry run's report. */
export async function* folderCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="folder-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await expect(page.locator('.cdk-overlay-container [data-testid="folder-copy"]')).toBeVisible();
  yield 'menu';
  await page.locator('.cdk-overlay-container [data-testid="folder-copy"]').click();
  await dialogReady(page);
  await expect(dialog(page).locator('[data-testid="copy-preview"]')).toBeVisible();
  yield 'dialog';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}

/** A file's Move to… behind the menu beside its Delete, and the dialog of the move. */
export async function* fileMove(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="file-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await expect(page.locator('.cdk-overlay-container [data-testid="file-move"]')).toBeVisible();
  yield 'menu';
  await page.locator('.cdk-overlay-container [data-testid="file-move"]').click();
  await dialogReady(page);
  yield 'dialog';
  await page.keyboard.press('Escape');
}

/** A version's menu with Copy to… first, the dialog and the dry run's report by version. */
export async function* versionCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await expect(page.locator('.cdk-overlay-container [data-testid="version-copy"]')).toBeVisible();
  yield 'acts';
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  yield 'dialog';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}

/**
 * An image's Copy to…, whose format renames (OCI's copier): Advanced opened with the name and the tag in the target, and the dry run. The
 * target is `image-source`, which no virtual repository shares with a remote: the first one offered, `base-images`, shares `containers`
 * with the Docker Hub remote, so the dry run asked Docker Hub whether it serves the name (R-REPO-048) and showed its refusal (Q-UI-2149).
 */
export async function* imageCopy(page: Page): AsyncGenerator<string> {
  const acts = page.locator('main [data-testid="version-acts"]');
  await expect(acts).toBeVisible();
  await acts.click();
  await page.locator('.cdk-overlay-container [data-testid="version-copy"]').click();
  await dialogReady(page);
  await dialog(page).locator('#copy-target').selectOption(`${otherProject}/${remoteSource.key}`);
  await dialog(page).locator('quader-disclosure.advanced button').first().click();
  await expect(dialog(page).locator('#copy-version')).toBeVisible();
  yield 'advanced';
  await dryRun(page);
  yield 'report';
  await page.keyboard.press('Escape');
}
