import { Page, expect } from '@playwright/test';
import { createHash } from 'node:crypto';
import { ui } from '../texts';
import { locale } from './paths';
import { Api, expectStatus, longDebKey, longProject, mainProject, otherProject, patient } from './seed';

/**
 * The file search's renders (R-UI-015, R-API-028): generic files whose names sit on every rung of the ladder for `setup` (equal, starts
 * with, a word starts with, holds it, a similar name), a long name, and one content in two repositories. The npm tarballs, the images'
 * blobs and the malware renders' files (the same bytes in three repositories, malware.ts) are the seed's already; the icons of
 * `assets/icons/material` are the long answer. Uploaded by the break-glass account through the content route, idempotently.
 */
export const searchText = 'setup';

/** The bytes of the installer two repositories hold: one checksum, every copy found by it. */
export const installerBytes = 'renders: the installer of the customer portal\n';
export const installerSha256 = createHash('sha256').update(installerBytes).digest('hex');

const files: readonly { readonly project: string; readonly repo: string; readonly path: string; readonly content: string }[] = [
  { project: mainProject, repo: 'assets', path: 'installers/setup', content: 'renders: a file named as the text\n' },
  { project: mainProject, repo: 'assets', path: 'installers/setup-guide.pdf', content: 'renders: a name that starts with the text\n' },
  { project: mainProject, repo: 'assets', path: 'installers/readme-setup.txt', content: 'renders: a word that starts with the text\n' },
  { project: mainProject, repo: 'assets', path: 'installers/1.4/QuaderSetup.msi', content: installerBytes },
  { project: mainProject, repo: 'assets', path: 'installers/settup.exe', content: 'renders: a name spelled like the text\n' },
  {
    project: mainProject,
    repo: 'assets',
    path: 'installers/2026-12/QuaderSetup-customer-portal-frontend-offline-installer-for-windows-x64-with-every-language-pack.msi',
    content: 'renders: a long name\n',
  },
  { project: longProject, repo: 'signed-release-artifacts', path: 'installers/QuaderSetup.msi', content: installerBytes },
];

export async function seedSearchFiles(admin: Api): Promise<void> {
  for (const f of files) {
    const url = `/api/v1/projects/${f.project}/repositories/${f.repo}/content/${f.path.split('/').map(encodeURIComponent).join('/')}`;
    const res = await patient(() => admin.put(url, Buffer.from(f.content), { 'Content-Type': 'application/octet-stream' }));
    await expectStatus(res, [200, 201], `upload ${f.project}/${f.repo}/${f.path}`);
  }
}

/** The rows of the tab Files, once its answer stands. */
const hits = (page: Page) => page.locator('main quader-search-files tbody tr');

/**
 * The tab Files for `setup`: the hits as they open, ranked from the equal name to the similar one; then the drawer of its filters; then
 * the drawer with repositories chosen and searched. Found by their places, never by an English word, so the German pass walks it too.
 */
export async function* fileHits(page: Page): AsyncGenerator<string> {
  await expect(hits(page).first()).toBeVisible();
  await expect(page.locator('main quader-search-files .similar-mark').first()).toBeVisible();
  yield '';
  await page.locator('main quader-search-files .filter-toggle').click();
  const drawer = page.getByRole('dialog', { name: ui('filters.title', locale) });
  await expect(drawer.locator('form.filter-form')).toBeVisible();
  yield 'filters';
  // Two repositories every kind of reader reads chosen, one with a long name, and the matches of a third text open under the field (R-UI-015, Q-UI-43610).
  const field = drawer.locator('quader-principal-field input[role="combobox"]');
  const matches = drawer.locator('quader-principal-field [role="option"]');
  for (const name of [`${mainProject}/assets`, `${otherProject}/${longDebKey}`]) {
    await field.fill(name);
    await matches.filter({ hasText: name }).first().click();
    await expect(drawer.locator('quader-principal-field .chip-name', { hasText: name })).toBeVisible();
  }
  await field.fill('npm');
  await expect(matches.first()).toBeVisible();
  yield 'filters-repository';
  // Escape closes an open list first: the drawer's turn comes once the list is gone.
  await field.fill('');
  await expect(drawer.locator('quader-principal-field [role="listbox"]')).toBeHidden();
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
}

/**
 * The top bar's field with files among its suggestions (R-UI-015, Q-API-501): under **All** the generic files after the packages, then
 * the filter **Files** chosen, every format's files for the same text. Below 36 rem in the sheet.
 */
export async function* fileSuggestions(page: Page): AsyncGenerator<string> {
  yield '';
  const narrow = (page.viewportSize()?.width ?? 1440) < 576;
  const field = page.locator('#global-search');
  const list = page.locator('#search-suggestions');
  if (narrow) await page.locator('quader-search-field .search-sheet-button').click();
  else await field.click();
  await field.fill(searchText);
  // The group Files after Packages: its heading's group is named by the word, found by its place among the groups instead.
  await expect(list.locator('[role=option][id*="live-f-"]').first()).toBeVisible();
  yield 'search-files-all';
  await page.locator('.search-filter').click();
  await expect(page.locator('.search-filter-menu')).toBeVisible();
  // The fourth item: All, Repositories, Packages, Files.
  await page.locator('.search-filter-menu [role=menuitemradio]').nth(3).click();
  await field.fill(searchText);
  await expect(page.locator('.search-chip')).toBeVisible();
  // Ten files of every format; the similar name `settup.exe` among them carries its mark.
  await expect(list.locator('[role=option]').filter({ has: page.locator('.badge') }).first()).toBeVisible();
  yield 'search-files-kind';
}
