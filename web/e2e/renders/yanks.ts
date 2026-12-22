import { Page, Route, expect } from '@playwright/test';
import { Schema, amend, answer, problem } from './answer';
import { longNamePackage } from './seed';
import { versionHead } from './version-heads';

/*
 * The yank of a version (R-API-085, Q-UI-2016, Q-UI-2019): the mark in the table of versions and the switch, the banner with the reason,
 * the menu of the version's head with its acts below the deprecation's, the dialog of the reason and its refusal. No format of the seed
 * yanks yet (PyPI's Yanker comes with its format), so the walks answer in the browser: the format list says npm yanks, and the long-named
 * npm package's version 0.4.0 is yanked with a long reason; the yank's operation keeps that state, or refuses as the server does today.
 */

/** The version the walks yank: beside 0.3.0, which the seed deprecates, so a list shows both marks. */
export const yankedNpm = { ...longNamePackage, version: '0.4.0' } as const;

/** A reason long enough to wrap the banner at 390 px, with an address that stays text. */
const reason =
  'The build of 0.4.0 shipped the models of the 2025 schema under the 2026 names, so every call of the orders API fails to parse its ' +
  'answer. Pin 0.4.1 or later; see https://git.example.invalid/portal/api-client/-/issues/412 for the details.';

const formats = (url: URL): boolean => url.pathname === '/api/v1/formats';
const versions = (url: URL): boolean => /^\/api\/v1\/packages\/[^/]+\/versions$/.test(url.pathname);
const details = (url: URL): boolean => /^\/api\/v1\/packages\/[^/]+\/versions\/[^/]+$/.test(url.pathname);
const yanks = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/packages\/[^/]+\/yank$/.test(url.pathname);

/**
 * Answers the format list with npm as a format that yanks and the long-named package's version as yanked, and the yank's operation
 * against that state; with `refuse`, a write is refused as the server refuses it for npm today. Returns the routes' removal.
 */
async function yankedInBrowser(page: Page, state: { yank: Schema<'PackageYank'> | null; refuse: boolean }): Promise<() => Promise<void>> {
  const mark = <T extends { version: string; yanked?: Schema<'PackageYank'> }>(v: T): T =>
    v.version === yankedNpm.version && state.yank ? { ...v, yanked: state.yank } : v;
  const onFormats = (route: Route) =>
    amend<'FormatList'>(route, (body) => ({ ...body, formats: body.formats.map((f) => (f.name === 'npm' ? { ...f, yanks: true } : f)) }));
  const onVersions = (route: Route) => amend<'PackageVersionList'>(route, (body) => ({ ...body, items: body.items.map(mark) }));
  const onDetails = (route: Route) => amend<'PackageVersion'>(route, (body) => mark(body));
  const onYank = (route: Route) => {
    const method = route.request().method();
    if (state.refuse) {
      return problem(route, { type: 'about:blank', title: 'Unprocessable Content', status: 422, code: 'not_applicable', detail: 'The format npm has no yank its clients read.' });
    }
    if (method === 'DELETE') {
      state.yank = null;
      return route.fulfill({ status: 204 });
    }
    const body = route.request().postDataJSON() as Schema<'PackageYankInput'>;
    state.yank = { reason: body.reason ?? '' };
    return answer<'PackageYank'>(route, state.yank);
  };
  await page.route(formats, onFormats);
  await page.route(versions, onVersions);
  await page.route(details, onDetails);
  await page.route(yanks, onYank);
  return async () => {
    await page.unroute(yanks, onYank);
    await page.unroute(details, onDetails);
    await page.unroute(versions, onVersions);
    await page.unroute(formats, onFormats);
  };
}

/**
 * The page of the yanked version: its banner and the switch with the marks; the head's menu with Change reason and Undo yank below the
 * deprecation's act; the dialog of the reason, and the server's refusal in it.
 */
export async function* yankActs(page: Page): AsyncGenerator<string> {
  const state = { yank: { reason } as Schema<'PackageYank'> | null, refuse: false };
  const done = await yankedInBrowser(page, state);
  await page.reload();
  await expect(page.locator('main [data-testid="yank-banner"]')).toBeVisible();
  yield* versionHead(page);
  const acts = page.locator('main [data-testid="version-acts"]');
  await acts.click();
  await expect(page.locator('.cdk-overlay-container .menu')).toBeVisible();
  yield 'acts';
  // Change reason by its test id: the items above it (Copy to…, the deprecation's acts) change with the page, its name with the language.
  await page.locator('.cdk-overlay-container [data-testid="version-change-yank"]').click();
  const dialog = page.locator('.quader-dialog');
  await expect(dialog.locator('textarea')).toBeVisible();
  yield 'dialog';
  state.refuse = true;
  await dialog.locator('.dialog-actions button').last().click();
  await expect(dialog.locator('quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.keyboard.press('Escape');
  await done();
}

/** The table of the package's versions: 0.4.0 marked Yanked, with its reason as the mark's title, beside 0.3.0's Deprecated. */
export async function* yankedVersions(page: Page): AsyncGenerator<string> {
  const done = await yankedInBrowser(page, { yank: { reason }, refuse: false });
  await page.reload();
  await expect(page.locator('main [data-testid="yanked-mark"]').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await done();
}

/** The answer of the walk that is its state: the refusal of a yank, which the dialog shows. */
export const yankRefused = [
  { match: /^PUT \/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/packages\/[^/]+\/yank answered 422$/, why: 'the walk answers the yank 422 to render the refusal in its dialog' },
] as const;
