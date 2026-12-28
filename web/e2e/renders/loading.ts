import { Page, expect } from '@playwright/test';
import { problem } from './answer';
import { holdCalls } from './routes';
import { settleAct } from './settle';
import { answerNpm, open, packageUrl, previewUrl, searchUrl, tab } from './upstream';

/**
 * The loads of R-UI-217, held open so that each picture shows the spinner of the mark (Q-UI-1229) where it stands: a list's load in the
 * table's place (a search whose answer is held), the busy **Search** button with it, an opened row's line ("Reading the package from
 * the upstream."), a dialog's line (the preview of a download ahead) and a page's load (the repository's first read). The seed's npm
 * remote is answered in the browser as the tab Upstream's walk answers it (upstream.ts); each held call is released before the next
 * state, and its answer goes on to those routes. The controls are found by their place, never by their words: the German pass walks it.
 */
export async function* loadingWalk(p: Page): AsyncGenerator<string> {
  await answerNpm(p);

  // A list that loads a new question: the table's place holds the spinner and the sentence of the search (Q-UI-1234).
  let release = await holdCalls(p, searchUrl);
  await open(p, '?q=gitlab');
  await expect(p.locator(`${tab} quader-data-table quader-loading`)).toBeVisible();
  yield 'list';
  await release();
  await expect(p.locator(`${tab} tbody tr:not(.expansion)`)).toHaveCount(6);

  // A busy act: the next search sent with the Search button, which is held and spins while the table loads.
  release = await holdCalls(p, searchUrl);
  await p.locator(`${tab} form.search input`).first().fill('gitbeaker');
  await p.locator(`${tab} form.search button[type="submit"]`).first().click();
  await expect(p.locator(`${tab} form.search button[aria-busy="true"] quader-spinner`)).toBeVisible();
  yield 'search-busy';
  await release();
  await expect(p.locator(`${tab} tbody tr:not(.expansion)`)).toHaveCount(6);

  // An opened row whose package is read from the upstream: the line under the row.
  release = await holdCalls(p, packageUrl);
  await p.locator(`${tab} button[aria-controls="up-gitlab-ai-provider"]`).click();
  await expect(p.locator(`${tab} quader-upstream-package quader-loading`)).toBeVisible();
  yield 'package';
  await release();
  await expect(p.locator(`${tab} quader-upstream-package tbody tr`).first()).toBeVisible();
  // The opening row moves its versions, and the state `package` is no wait at a width that skips it: the press waits (Q-UI-2584).
  await settleAct(p);

  // A dialog that reads before it shows: the preview of a download ahead.
  const every = p.locator(`${tab} [data-testid="upstream-download-every"]`).first();
  if ((await every.count()) > 0) {
    release = await holdCalls(p, previewUrl, 'POST');
    await every.click();
    await expect(p.locator('quader-download-preview-dialog quader-loading')).toBeVisible();
    yield 'preview';
    await release();
    await p.keyboard.press('Escape');
    await expect(p.locator('quader-download-preview-dialog')).toBeHidden();
  }

  // A page's first load: the repository's own read held, the page's spinner of 48 px above its sentence.
  release = await holdCalls(p, (url) => /^\/api\/v1\/projects\/[^/]+\/repositories\/npmjs$/.test(url.pathname));
  await open(p, '');
  await expect(p.locator('main quader-loading.quader-loading-page').first()).toBeVisible();
  yield 'page';
  await release();
  await p.unrouteAll({ behavior: 'ignoreErrors' });
}

const isSession = (url: URL): boolean => url.pathname === '/api/v1/auth/whoami';
const isAccount = (url: URL): boolean => url.pathname === '/api/v1/users/me';

/**
 * Where a load stands (R-UI-252), on the Profile page: the first screen while the session is read (the spinner of the first paint in the
 * middle of the window, no scrollbar), the page's first load (the spinner and its sentence in the middle of the content below the
 * page's title), and the page that reads its account again after a 503: the error above, the page's load below it. The render's check
 * `loading-place` measures each; the calls are held or answered in the browser, nothing is written.
 */
export async function* pageLoadWalk(p: Page): AsyncGenerator<string> {
  let release = await holdCalls(p, isSession);
  await p.reload();
  await expect(p.locator('.quader-boot').first()).toBeVisible();
  yield 'boot';
  await release();

  release = await holdCalls(p, isAccount);
  await p.reload();
  await expect(p.locator('main quader-loading.quader-loading-page')).toBeVisible();
  yield 'page';
  await release();

  await p.route(isAccount, (route) =>
    route.request().method() === 'GET'
      ? problem(route, { type: 'about:blank', title: 'Service Unavailable', status: 503, code: 'unavailable', detail: 'The service is unavailable.' })
      : route.fallback(),
  );
  await p.reload();
  const notice = p.locator('main [data-testid="error-notice"]');
  await expect(notice).toHaveCount(1);
  // The read again, held: the error stays above while the page's load stands below it.
  release = await holdCalls(p, isAccount);
  await notice.getByRole('button', { name: /^(Retry|Erneut versuchen)$/ }).click();
  await expect(p.locator('main quader-loading.quader-loading-page')).toBeVisible();
  await expect(notice).toHaveCount(1);
  yield 'failed';
  await release();
  await p.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The Pull panel of an image's row (R-UI-217's exception, the owner, 2026-12-02): opened while its commands are held, with a bar where
 * each command will stand, then with the commands answered. The panel's box is the same in both pictures (±0.5 px): it opens at its
 * final size and nothing moves when the commands arrive. The row's From line is the page's read, made before the panel opens.
 */
export async function* pullPanelWalk(p: Page): AsyncGenerator<string> {
  const release = await holdCalls(p, /\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/client-setup\?/);
  // An image's row, whose panel has Docker's and Podman's tabs (the owner's screen), found by its name.
  const row = p.locator('main tbody tr', { has: p.locator('.name-cell a', { hasText: /^portal\/worker$/ }) });
  await row.locator('quader-client-command-menu button.command-trigger').click();
  const panel = p.locator('.cdk-overlay-container .client-command-panel');
  await expect(panel.locator('[role="tabpanel"]:not([inert]) quader-skeleton').first()).toBeVisible();
  const held = await panel.boundingBox();
  yield 'pull-held';
  await release();
  await expect(panel.locator('[role="tabpanel"]:not([inert]) quader-address-field input').first()).toBeVisible();
  await expect(panel.locator('quader-skeleton')).toHaveCount(0);
  const answered = await panel.boundingBox();
  for (const k of ['x', 'y', 'width', 'height'] as const) {
    expect(Math.abs((answered?.[k] ?? 0) - (held?.[k] ?? -1)), `the panel's ${k} while its commands load and once they answered`).toBeLessThanOrEqual(0.5);
  }
  yield 'pull-answered';
}

/** The answers the walk gives in the browser. */
export const pageLoadExpected = [{ match: /^GET \/api\/v1\/users\/me answered 503$/, why: 'the walk answers the account with a 503 to picture the load below the error' }];
/** The walk's notice is the state it renders. */
export const pageLoadNotices = [{ match: /^/, why: "the 503 of the account's read, which the walk renders above the page's load" }];
