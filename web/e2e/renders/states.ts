import { Locator, Page, Route, expect } from '@playwright/test';
import { amend, answer, read, problem, Schema } from './answer';
import { bitbucketIssuer, bitbucketMapping, cachedSources, ciIssuer, delegatedPolicy, exposureRule, instancePolicy, kinds, mainProject, otherProject, projectMapping, projectPolicy, systemMapping } from './seed';
import { locale } from './paths';
import { stage, testStream } from './assistant';
import { settleAct } from './settle';
import { ui } from '../texts';

/**
 * The states of the pages and the shell that need the real page behind them (WP3 of the render guard's plan, R-UI-173, R-UI-175):
 * the menus of the shell and of the pages, the filter drawers no other walk opens, a person search inside a drawer, the selections of
 * the lists that revoke in bulk, the closed sections and folds opened, the notices above the content, the pages of a finding, an
 * advisory, a CI issuer, a mapping and a policy, and a save the server refuses in the editors of a policy, a mapping and a rule. An
 * overlay is taken at 1,440 and 390 px and in dark at 1,440 px only (`states` and `only` of screens.ts, Q-UI-1172, Q-UI-1231); the
 * overlays without a page behind them are `make ui-states`'.
 */

const P = `/ui/projects/${mainProject}`;
const REQUEST_ID = '4b7e2c9d1a3f46e8b5c0d7a2e9f81c63';

/** Waits until every finite animation of the page has run: a menu, a drawer or a section that opens animates. */
async function still(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** The one menu of the overlay container, open. */
function openMenu(page: Page): Locator {
  return page.locator('.cdk-overlay-container [role="menu"]');
}

/** Clicks a menu's trigger and waits until the menu stands. */
async function menuFrom(page: Page, trigger: Locator): Promise<void> {
  await trigger.click();
  await expect(openMenu(page).first()).toBeVisible();
  await still(page);
}

/** Closes the open menus with Escape, as a keyboard does. */
async function escape(page: Page): Promise<void> {
  await page.keyboard.press('Escape');
  await expect(openMenu(page)).toHaveCount(0);
}

/** Cancels the open question (a confirm dialog) by its Cancel, the button before its confirmation. */
async function cancel(page: Page): Promise<void> {
  const dialog = page.getByRole('dialog');
  await dialog.locator('.dialog-actions button, [mat-dialog-actions] button, footer button').first().click();
  await expect(dialog).toHaveCount(0);
}

/**
 * A walk with more states after some of its own (`after`: the inner walk's state, then the states of `extra`). The extra states run
 * while the inner walk waits at its state, so they start from the page that state shows and leave it as they found it (a menu opened
 * and closed). So a menu of a page that another walk sets up is taken without copying that walk.
 */
export function withStates(
  walk: (page: Page) => AsyncGenerator<string>,
  after: Readonly<Record<string, (page: Page) => AsyncGenerator<string>>>,
): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    for await (const state of walk(page)) {
      yield state;
      const extra = after[state];
      if (extra) yield* extra(page);
    }
  };
}

/** A problem document of a refused save, with its field problems (R-API-008), as the server writes one. */
function refused(
  route: Route,
  errors: readonly (Schema<'FieldError'> & { repository?: string })[],
): Promise<void> {
  return problem(route, {
    type: '/api/v1/problems/validation_failed',
    title: 'Validation failed',
    status: 422,
    code: 'validation_failed',
    detail: `the request has ${errors.length} problems`,
    requestId: REQUEST_ID,
    errors: [...errors],
  }, { headers: { 'X-Request-Id': REQUEST_ID } });
}

// ---- The shell ----

/**
 * The shell's menus (R-UI-002, R-API-021): the user menu and its language submenu, the same for every kind of user, then the top bar
 * after its light and dark toggle switched the view, which stores nothing (the owner, 2026-12-03). Found by their place, so the German
 * pass takes them too.
 */
export async function* shellMenus(page: Page): AsyncGenerator<string> {
  await menuFrom(page, page.locator('header button.user-button'));
  yield 'user';
  const language = openMenu(page).locator('[aria-haspopup="menu"]');
  await language.click();
  await expect(openMenu(page)).toHaveCount(2);
  await still(page);
  yield 'language';
  await page.keyboard.press('Escape');
  await escape(page);
  const scheme = await page.locator('html').getAttribute('data-scheme');
  await page.locator('header button.scheme-toggle').click();
  await expect(page.locator('html')).not.toHaveAttribute('data-scheme', scheme ?? '');
  await still(page);
  yield 'scheme-toggled';
  await page.reload();
}

/** The notices above the content (R-UI-002, R-UI-033): the read-only maintenance mode and a critical banner with a link, answered in the browser. */
async function answerNotices(page: Page, maintenance: boolean): Promise<void> {
  await page.route('**/api/v1/system/banner', (route) =>
    answer<'Banner'>(route, {
      enabled: true,
      severity: 'critical',
      title: 'Storage migration tonight',
      message:
        'From 22:00 to 23:30 CET the object storage moves to the new cluster. Uploads and pushes fail during that time; downloads from the cache keep working. Details and the timeline: [the change record CHG-2026-1184](https://status.example.com/changes/CHG-2026-1184).',
    }),
  );
  if (maintenance) {
    await page.route('**/api/v1/system/maintenance', (route) =>
      answer<'MaintenanceMode'>(route, {
        mode: 'read_only',
        cacheFill: true,
        message: 'The database is being upgraded to PostgreSQL 18. Publishing, deleting and every change of a setting wait until about 21:15 CET.',
        retryAfterSeconds: 1800,
        since: new Date(Date.now() - 25 * 60_000).toISOString(),
        by: 'Ada Example',
      }),
    );
  }
}

/** A project's repositories under the maintenance mode's notice and a critical banner (R-UI-002, R-UI-033); nothing is changed on the server. */
export async function* shellNotices(page: Page): AsyncGenerator<string> {
  await answerNotices(page, true);
  await page.reload();
  await expect(page.locator('quader-banner .banner')).toHaveCount(2);
  yield 'notices';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** The sign-in page with the banner (R-UI-002: the banner is public, the maintenance mode is read for a session only). */
export async function* loginNotice(page: Page): AsyncGenerator<string> {
  await answerNotices(page, false);
  await page.reload();
  await expect(page.locator('quader-banner .banner')).toHaveCount(1);
  yield 'banner';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A legal page for a visitor who has no shell to return to (R-UI-225, Q-UI-1421): the seed makes a project public, so the login options
 * are answered here without public content, and the page stands alone with the wordmark and the legal line at the window's end.
 */
export async function* legalAlone(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/auth/login-options', (route) => amend<'LoginOptions'>(route, { publicContent: false }));
  await page.reload();
  await expect(page.locator('quader-legal-page .bare-panel')).toHaveCount(1);
  yield 'alone';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The legal bar at the end of the page (R-UI-226): the support note left of the legal links on one line where it fits, else on a line
 * of its own above them, the two legal links always on one line (the check `legal-apart` measures it).
 */
export async function* legalBar(page: Page): AsyncGenerator<string> {
  const bar = page.locator('quader-legal-bar .legal-bar');
  await expect(bar.locator('a.support-note')).toBeVisible();
  await bar.scrollIntoViewIfNeeded();
  yield 'bar';
}

/**
 * The legal bar and its drawer (R-UI-226, the owner's redesign of 2026-12-02), in the main application and the Bastion alike: the bar at
 * the end of the page; the imprint in the drawer, opened by its link and closed by Escape; the privacy notice of about two pages
 * (deploy/ui-dev/config.sh), at its start and scrolled to its end inside the drawer, closed by a click beside the drawer, or at a phone's
 * width, where the drawer takes the whole window, by its close button.
 */
export async function* legalDrawers(page: Page): AsyncGenerator<string> {
  const bar = page.locator('quader-legal-bar .legal-bar');
  await bar.scrollIntoViewIfNeeded();
  yield 'bar';
  const drawer = page.locator('.cdk-overlay-container .quader-drawer [role="dialog"]');
  await bar.locator('nav.legal-links a').first().click();
  await expect(drawer).toBeVisible();
  await still(page);
  yield 'imprint';
  await page.keyboard.press('Escape');
  await expect(drawer).toHaveCount(0);
  await bar.locator('nav.legal-links a').last().click();
  await expect(drawer.locator('quader-package-readme')).toBeVisible();
  await still(page);
  yield 'privacy';
  await drawer.locator('.legal-drawer-body').evaluate((body) => body.scrollTo(0, body.scrollHeight));
  yield 'privacy-end';
  // Beside the drawer where there is room beside it; at a phone's width it takes the whole window, and its close button is the way out.
  const box = await drawer.boundingBox();
  if (box && box.x >= 16) await page.mouse.click(8, 8);
  else await drawer.getByRole('button', { name: /close|schließen/i }).click();
  await expect(drawer).toHaveCount(0);
}

// ---- The menus of the pages ----

/**
 * The page menus a project's Owner meets (R-UI-163): a repository's **More**; the package list's saved views, two of them with a long
 * name and the first the default, and a view's menu; the menu of a CI mapping's row on the project's CI page. Each menu is opened and
 * closed; the views live in the browser only.
 */
export async function* ownerMenus(page: Page): AsyncGenerator<string> {
  await menuFrom(page, page.locator('main quader-page-header button.btn-default.btn-icon[aria-haspopup="menu"]'));
  yield 'repository-more';
  await escape(page);

  // The views of the width before are the browser's: forgotten, so each width saves the same two.
  await page.evaluate(() => {
    for (const key of Object.keys(localStorage)) if (key.startsWith('quader.packages.')) localStorage.removeItem(key);
  });
  await page.goto(`${P}/packages`);
  // The third tab, Saved views, by its place: the German pass walks this screen too.
  await page.locator('main nav.tab-nav a.tab-link').nth(2).click();
  const name = page.locator('main form.save-view input');
  for (const view of ['Internal packages of the design system, newest first', 'Fixable findings']) {
    await name.fill(view);
    await page.locator('main form.save-view button[type=submit]').click();
    await expect(name).toHaveValue('');
  }
  const menus = page.locator('main button.view-menu');
  await expect(menus).toHaveCount(2);
  await menus.first().click();
  await openMenu(page).locator('[role=menuitem]').nth(1).click();
  await expect(page.locator('main .plain-list .badge')).toHaveCount(1);
  yield 'views';
  await menuFrom(page, menus.first());
  yield 'view-menu';
  await escape(page);

  await page.goto(`${P}/ci`);
  await menuFrom(page, page.locator('main quader-ci-mapping-list td.actions button[aria-haspopup="menu"]').first());
  yield 'mapping-menu';
  await escape(page);
}

/** The menu of an open request on the tab Upstream, for who decides (R-CUR-018): after the walk's state `search`. */
export async function* upstreamRequestMenu(page: Page): AsyncGenerator<string> {
  const trigger = page.locator('main [data-testid="upstream-requests"] button.request-menu').first();
  if ((await trigger.count()) === 0) return;
  await menuFrom(page, trigger);
  yield 'request-menu';
  await escape(page);
}

/** The menu of **Run a pass now** of a stored mirror (R-CUR-017): after the walk's state `stored`. */
export async function* mirrorRunMenu(page: Page): AsyncGenerator<string> {
  await menuFrom(page, page.locator('main quader-mirror-status .split button.more'));
  yield 'run-menu';
  await escape(page);
}

// ---- Drawers, the person search in a drawer, selections ----

/** Opens the drawer of the list whose head is `head` and waits until it stands. */
async function drawerOf(page: Page, head: Locator): Promise<Locator> {
  // The page above the list's head loads and moves it (Q-UI-2612).
  await expect(head.locator('.filter-toggle')).toBeVisible();
  await settleAct(page);
  await head.locator('.filter-toggle').click();
  const drawer = page.locator('.cdk-overlay-container [role="dialog"]').filter({ has: page.locator('form.filter-form') });
  await expect(drawer).toBeVisible();
  await still(page);
  return drawer;
}

/** Closes a drawer by its close button and waits until it is gone. */
async function closeDrawer(page: Page, drawer: Locator): Promise<void> {
  await drawer.locator('button.drawer-close').click();
  await expect(drawer).toHaveCount(0);
}

/**
 * The lists of the admin area in the states no other walk opens (R-UI-163, Q-UI-420, R-UI-150): the filter drawers of the jobs, the
 * backups and the refused downloads; the tokens' drawer with the matches of the owner's person search open inside it (W-12's shape);
 * two tokens selected with **Revoke selected** and its question; the issued CI tokens filtered by an issuer and a project to the seed's
 * active CI token, with **Revoke matching tokens** offered, then its question of that one token. Nothing is revoked: each question is
 * cancelled.
 */
export async function* adminLists(page: Page): AsyncGenerator<string> {
  let drawer = await drawerOf(page, page.locator('main quader-list-head'));
  yield 'jobs-filters';
  await closeDrawer(page, drawer);

  await page.goto('/ui/admin/system/backups');
  drawer = await drawerOf(page, page.locator('main quader-list-head'));
  yield 'backups-filters';
  await closeDrawer(page, drawer);

  // The refused downloads' head is the first of the page Signatures (R-SIG-074).
  await page.goto('/ui/security/signatures');
  drawer = await drawerOf(page, page.locator('main quader-list-head').first());
  yield 'refusals-filters';
  await closeDrawer(page, drawer);

  await page.goto('/ui/admin/tokens');
  drawer = await drawerOf(page, page.locator('main quader-list-head'));
  await drawer.locator('quader-principal-field input[role="combobox"]').fill('re');
  await expect(page.locator('quader-principal-field [role="option"]').first()).toBeVisible();
  await still(page);
  yield 'owner-search';
  await closeDrawer(page, drawer);

  const boxes = page.locator('main quader-token-table tbody input[type="checkbox"]');
  await boxes.nth(0).check();
  await boxes.nth(1).check();
  await expect(page.locator('main quader-list-head button.btn-confirm')).toBeVisible();
  yield 'tokens-selected';
  await page.locator('main quader-list-head button.btn-confirm').click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await still(page);
  yield 'tokens-revoke';
  await cancel(page);

  await page.goto('/ui/admin/ci?tab=issuances');
  drawer = await drawerOf(page, page.locator('main quader-list-head'));
  await drawer.locator('input[name="issuer"]').fill(ciIssuer);
  await drawer.locator('input[name="repositoryId"]').fill('4711');
  await drawer.locator('button[type="submit"]').click();
  await expect(drawer).toHaveCount(0);
  const revoke = page.locator('main quader-list-head button.btn-default:not(.filter-toggle)');
  await expect(revoke).toBeEnabled();
  yield 'issuances-matching';
  await revoke.click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await still(page);
  yield 'issuances-revoke';
  await cancel(page);
}

// ---- Closed sections and folds ----

/**
 * Every closed section of the page opened, then every fold inside them (`inline`: a certificate, the messages of a row, the roles of a
 * principal), until none is closed; a section that loads its content when it opens is waited for by the run's `settle`. One picture of
 * the page with everything open, beside the screen's own pictures as it opens: the details a person opens one by one stand together.
 */
export async function* everySection(page: Page): AsyncGenerator<string> {
  await openEverySection(page, page.locator('main'));
  yield 'sections';
}

/** A page of its own as it opens, then with every closed section and fold opened (`everySection`). */
export async function* openedAndSections(page: Page): AsyncGenerator<string> {
  yield '';
  yield* everySection(page);
}

async function openEverySection(page: Page, within: Locator): Promise<void> {
  const closed = within.locator('quader-disclosure button[aria-expanded="false"]:is(.toggle, .inline-toggle)');
  await expect(closed.first()).toBeVisible();
  // The sections before the folds inside them: a section's list may hold a fold per row (a page of 50 import tasks on an instance
  // many runs have imported into), and the sections after it are opened whatever the list's length.
  for (const each of [within.locator('quader-disclosure button[aria-expanded="false"].toggle'), closed]) {
    for (let round = 0; round < 200 && (await each.count()) > 0; round++) {
      // The toggle is named by the region it controls; the page writes `aria-expanded` a moment after the click (allSections).
      const region = await each.first().getAttribute('aria-controls');
      const toggle = within.locator(`quader-disclosure button[aria-controls="${region}"]`);
      await toggle.click();
      await expect(toggle).toHaveAttribute('aria-expanded', 'true');
      await still(page);
    }
  }
  await expect(closed).toHaveCount(0);
}

/**
 * A Debian repository's signing keys (R-UI-290, R-DEB-018) with a key in each state that has actions, answered in the browser: the section
 * opened with the next key's public certificate unfolded; the menu of the next key; and a promotion the server refuses with a code the
 * page has no sentence for, so the shared error notice stands inside the section (R-UI-216). Nothing is changed on the server.
 */
export async function* debianKeys(page: Page): AsyncGenerator<string> {
  const keys = '**/api/v1/projects/*/repositories/*/signing-keys';
  await page.route(keys, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const real = await route.fetch();
    const body = await read<'SigningKeyList'>(real);
    const primary = body.keys[0];
    if (!primary) return route.fulfill({ response: real });
    const key = (state: Schema<'SigningKey'>['state'], fingerprint: string, extra: Partial<Schema<'SigningKey'>> = {}): Schema<'SigningKey'> => ({
      ...primary,
      fingerprint,
      state,
      origin: 'generated',
      promotedAt: null,
      // A generated key is dated an hour before it was made, as the server dates it (`keyLead` of internal/repokeys/custody.go, Q-DEB-30).
      keyCreatedAt: new Date(Date.now() - 3 * 86_400_000 - 3_600_000).toISOString(),
      createdAt: new Date(Date.now() - 3 * 86_400_000).toISOString(),
      ...extra,
    });
    return answer<'SigningKeyList'>(
      route,
      {
        ...body,
        keys: [
          ...body.keys,
          key('next', '7D2A4C9E1B3F5A6D8C0E2F4A6B8D0C2E4F6A8B0C'),
          // An imported key made long before, so that each key's row is named by a date of its own (R-UI-283).
          key('withheld', '0C3E5A7B9D1F2A4C6E8B0D2F4A6C8E0B2D4F6A8C', {
            origin: 'imported',
            promotedAt: null,
            keyCreatedAt: new Date(Date.now() - 40 * 86_400_000).toISOString(),
            withheldAt: new Date(Date.now() - 86_400_000).toISOString(),
          }),
        ],
      },
      { response: real },
    );
  });
  await page.reload();
  // The section renders its keys once it is opened: found by its heading.
  const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('ci.issuer.keys', locale) });
  await toggle.click();
  const section = toggle.locator('xpath=ancestor::quader-disclosure[1]');
  const table = section.locator('[data-testid="signing-key-table"]');
  await expect(table.locator('tbody tr')).toHaveCount(3);
  // The opening section moves its certificates: the press waits for it (Q-UI-2584).
  await settleAct(page);
  // The next key's certificate, at the table's full width below it (Q-UI-2062).
  const certificate = section.locator('quader-public-keys button.inline-toggle').filter({ hasText: ui('signing-key.state.next', locale) });
  await certificate.click();
  await expect(certificate).toHaveAttribute('aria-expanded', 'true');
  await still(page);
  yield 'keys';
  await menuFrom(page, table.locator('tr[data-state="next"] td.actions button'));
  yield 'key-menu';
  await page.route('**/api/v1/projects/*/repositories/*/signing-keys/promote', (route) =>
    problem(route, {
      type: '/api/v1/problems/signing_key_store_unavailable',
      title: 'Key store unavailable',
      status: 500,
      code: 'signing_key_store_unavailable',
      detail: 'the key ring of debian-internal-packages-for-bookworm-and-trixie could not be written: the key store answered 503',
      requestId: REQUEST_ID,
    }, { headers: { 'X-Request-Id': REQUEST_ID } }),
  );
  await openMenu(page).locator('[role=menuitem]').first().click();
  // A promotion asks first (the old primary key's private key is erased): confirmed here.
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('.dialog-actions button.btn-confirm').click();
  await expect(section.locator('quader-error-notice')).toBeVisible();
  yield 'key-failed';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A Debian repository's index (R-UI-291, R-API-090) with a unit in each state, answered in the browser: a current suite whose release has
 * ended, one waiting for a build behind by three changes, one whose last build failed for want of a signing key, and two whose builds wait
 * for the object store. The section is opened by its heading. Nothing is changed on the server.
 */
export async function* debianIndex(page: Page): AsyncGenerator<string> {
  const index = '**/api/v1/projects/*/repositories/*/index';
  const at = (days: number): string => new Date(Date.now() - days * 86_400_000).toISOString();
  const fingerprint = '3F2A0000000000000000000000000000000090C0';
  const state: Schema<'IndexState'> = {
    units: [
      {
        unit: 'bullseye-security',
        changeSeq: 128,
        publishedSeq: 128,
        generation: 61,
        publishedAt: at(2),
        state: 'current',
        signedBy: [fingerprint, '7D2A4C9E1B3F5A6D8C0E2F4A6B8D0C2E4F6A8B0C'],
        deb: {
          components: ['main'],
          release: { product: 'debian', name: 'Debian 11', declared: 'bullseye-security', state: 'end_of_life', since: '2026-08-31' },
        },
      },
      {
        unit: 'trixie-platform-backports',
        changeSeq: 47,
        publishedSeq: 44,
        generation: 20,
        publishedAt: at(0.01),
        state: 'pending',
        signedBy: [fingerprint],
        deb: { components: ['main', 'contrib'], release: { product: 'debian', name: 'Debian 13', declared: 'trixie', state: 'supported', since: null } },
      },
      { unit: 'internal', changeSeq: 9, publishedSeq: 8, generation: 3, publishedAt: at(9), state: 'failed', reason: 'no_signing_key', deb: { components: ['main'] } },
      { unit: 'bookworm', changeSeq: 212, publishedSeq: 210, generation: 88, publishedAt: at(0.2), state: 'failed', reason: 'store_full', signedBy: [fingerprint], deb: { components: ['main'] } },
      { unit: 'bookworm-updates', changeSeq: 31, publishedSeq: 30, generation: 12, publishedAt: at(1.4), state: 'failed', reason: 'store_unavailable', signedBy: [fingerprint], deb: { components: ['main'] } },
    ],
  };
  await page.route(index, (route) => (route.request().method() === 'GET' ? answer<'IndexState'>(route, state) : route.fallback()));
  await page.reload();
  const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('repo.settings.index-state', locale) });
  await toggle.click();
  const section = toggle.locator('xpath=ancestor::quader-disclosure[1]');
  await expect(section.locator('[data-testid="index-state-table"] tbody tr')).toHaveCount(5);
  await still(page);
  yield 'index';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * What a Debian remote holds of its upstream (R-UI-291, R-API-090), answered in the browser: a supported suite with its security updates,
 * one whose release has ended, a rolling one that names no release, and a suite of Ubuntu; then a remote that has fetched nothing yet.
 */
export async function* debianRemoteIndex(page: Page): AsyncGenerator<string> {
  const index = '**/api/v1/projects/*/repositories/debian/index';
  const at = (days: number): string => new Date(Date.now() - days * 86_400_000).toISOString();
  const state: Schema<'IndexState'> = {
    units: [],
    upstream: [
      { unit: 'bookworm', publishedAt: at(43), storedAt: at(42.8), release: { product: 'debian', name: 'Debian 12', declared: 'bookworm', state: 'supported', since: null } },
      { unit: 'bookworm-security', publishedAt: at(1.2), storedAt: at(1), release: { product: 'debian', name: 'Debian 12', declared: 'bookworm-security', state: 'supported', since: null } },
      { unit: 'bullseye', publishedAt: at(118), storedAt: at(97), release: { product: 'debian', name: 'Debian 11', declared: 'bullseye', state: 'end_of_life', since: '2026-08-31' } },
      { unit: 'sid', publishedAt: at(0.3), storedAt: at(0.2) },
    ],
  };
  const open = async (answered: Schema<'IndexState'>): Promise<Locator> => {
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await page.route(index, (route) => answer<'IndexState'>(route, answered));
    await page.reload();
    const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('repo.settings.index-state', locale) });
    await toggle.click();
    return toggle.locator('xpath=ancestor::quader-disclosure[1]').locator('[data-testid="upstream-index-table"]');
  };
  await expect((await open(state)).locator('tbody tr')).toHaveCount(4);
  await still(page);
  yield 'index';
  await expect(await open({ units: [], upstream: [] })).toBeVisible();
  await still(page);
  yield 'index-none';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

// ---- Pages of their own ----

/**
 * A finding's page, opened from the project's report as a person reaches it (R-VULN-022): its advisory, the version and the repository,
 * the history and, for who may triage, the actions; then the advisory's page its heading links to.
 */
export async function* findingAndAdvisory(page: Page): AsyncGenerator<string> {
  await page.locator('main quader-vulnerability-report tbody a[href*="/findings/"]').first().click();
  await expect(page.locator('main h1')).toBeVisible();
  yield 'finding';
  await page.locator('main a[href*="/advisories/"]').first().click();
  await expect(page).toHaveURL(/\/advisories\//);
  await expect(page.locator('main h1')).toBeVisible();
  yield 'advisory';
}

/**
 * The dismissal of a finding (R-VULN-031): the dialog as an accepted risk, *Dismissed for* on its default of 90 days, then *Until a date*
 * with its day field. Nothing is sent. Found by place and value, never by a word, for the German pass.
 */
export async function* dismissFinding(page: Page): AsyncGenerator<string> {
  await page.locator('main quader-vulnerability-report tbody a[href*="/findings/"]').first().click();
  await expect(page.locator('main h1')).toBeVisible();
  await page.locator('main .vuln-actions button').filter({ has: page.locator('.material-icons', { hasText: 'visibility_off' }) }).click();
  const dialog = page.locator('quader-triage-dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('select[name="dismissalReason"]').selectOption('risk_accepted');
  await expect(dialog.locator('select[name="dismissedFor"]')).toHaveValue('d90');
  yield 'dismiss';
  await dialog.locator('select[name="dismissedFor"]').selectOption('date');
  await expect(dialog.locator('input[type="date"]')).toBeVisible();
  yield 'dismiss-date';
  await escape(page);
}

/**
 * The dismissed findings under Security audit (R-VULN-031): the list's status reads *Dismissed until* the end; then the finding's page
 * with its row *Dismissed until*.
 */
export async function* dismissedFindings(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-vulnerability-report tbody quader-finding-status').first()).toBeVisible();
  yield '';
  await page.locator('main quader-vulnerability-report tbody a[href*="/findings/"]').first().click();
  await expect(page).toHaveURL(/\/security\/findings\//);
  await expect(page.locator('main h1')).toBeVisible();
  yield 'finding';
}

/** A finding's page under Security audit (R-UI-158), opened from the dashboard's list. */
export async function* securityFinding(page: Page): AsyncGenerator<string> {
  await page.locator('main quader-vulnerability-report tbody a[href*="/findings/"]').first().click();
  await expect(page).toHaveURL(/\/security\/findings\//);
  await expect(page.locator('main h1')).toBeVisible();
  yield 'finding';
}

/**
 * The CI issuer's page (R-UI-035): its settings with every section opened, and the menu of a mapping's row on its tab Mappings. The tabs
 * as the page opens are `admin-ci-issuer`'s pictures.
 */
export async function* issuerStates(page: Page): AsyncGenerator<string> {
  await page.goto(`/ui/admin/ci/${ciIssuer}?tab=settings`);
  await openEverySection(page, page.locator('main'));
  yield 'sections';
  await page.goto(`/ui/admin/ci/${ciIssuer}?tab=mappings`);
  await menuFrom(page, page.locator('main quader-ci-mapping-list td.actions button[aria-haspopup="menu"]').first());
  yield 'mapping-menu';
  await escape(page);
}

/**
 * The CI view (R-UI-279): the pipelines as the seed gives them (seedCiView), the first row opened, its menu at the row's end, the full
 * editor as a dialog, the question before its unsaved changes go, an inline grant's actions in a dialog, the repositories, and the empty states of both lists, answered empty in the browser. Found by
 * place and test id, never by a word, for the German pass.
 */
export async function* ciViewStates(page: Page): AsyncGenerator<string> {
  const list = page.locator('main quader-ci-pipeline-list');
  await expect(list.locator('tbody tr').first()).toBeVisible();
  yield '';
  await list.locator('th button[aria-expanded]').first().click();
  await expect(list.locator('.collapse-region.open .grant-row').first()).toBeVisible();
  await still(page);
  yield 'expanded';
  await list.locator('td.actions button').first().click();
  const menu = page.locator('.cdk-overlay-container .menu');
  await expect(menu).toBeVisible();
  yield 'row-menu';
  await menu.locator('.menu-item').first().click();
  await expect(page.locator('quader-ci-mapping-editor-dialog form')).toBeVisible();
  await still(page);
  yield 'editor';
  // A changed editor asks before its changes go (R-UI-021): Escape shows the question, its confirm closes both.
  await page.locator('quader-ci-mapping-editor-dialog input[name="description"]').fill('Changed in the dialog and not saved');
  await page.keyboard.press('Escape');
  const ask = page.locator('quader-confirm-dialog');
  await expect(ask).toBeVisible();
  await still(page);
  yield 'discard';
  await ask.locator('.btn-confirm').click();
  await expect(page.locator('quader-ci-mapping-editor-dialog')).toHaveCount(0);
  await list.locator('.collapse-region.open .grant-row button').first().click();
  await expect(menu).toBeVisible();
  await menu.locator('.menu-item').first().click();
  await expect(page.locator('quader-ci-inline-actions-dialog')).toBeVisible();
  await still(page);
  yield 'actions';
  await page.keyboard.press('Escape');
  await expect(page.locator('quader-ci-inline-actions-dialog')).toHaveCount(0);
  // The repositories as the seed gives them: the internal ones carry the line that every token of the private issuer reads them.
  await page.goto('/ui/admin/ci?tab=repositories');
  await expect(page.locator('main quader-ci-repository-reach-list th[scope="row"]').first()).toBeVisible();
  await still(page);
  yield 'repositories';
  for (const [tab, call, state] of [
    ['pipelines', '**/api/v1/ci/view/pipelines*', 'empty'],
    ['repositories', '**/api/v1/ci/view/repositories*', 'repositories-empty'],
  ] as const) {
    await page.route(call, (route) => answer<'CiViewPipelineList' | 'CiViewRepositoryList'>(route, { items: [], nextCursor: null }));
    await page.goto(`/ui/admin/ci?tab=${tab}`);
    await expect(page.locator('main quader-empty-state')).toBeVisible();
    yield state;
    await page.unroute(call);
  }
}

/**
 * The CI identity of a project as the issuers available to projects make it (R-CI-035): as the seed gives it, where the one issuer is
 * disabled and so offered to no project, "New mapping" unavailable with its reason; then one and three issuers available; then the
 * project's mapping suspended, its issuer withdrawn from projects. The issuers and the mapping are the server's answers changed in the
 * browser; nothing is written.
 */
export async function* projectCiChoices(page: Page): AsyncGenerator<string> {
  yield '';
  // The pin claims of the issuers' profile (internal/ci/profile/table.go): what a mapping of a public issuer pins its project by.
  const pinClaims = ['project_id', 'namespace_id', 'job_project_id', 'job_namespace_id'];
  const issuers = (n: number): Schema<'CiIssuerChoice'>[] =>
    [
      { name: ciIssuer, kind: 'gitlab', issuer: 'https://gitlab.renders.invalid', publicIssuer: true, pinClaims },
      { name: 'gitlab-com', kind: 'gitlab', issuer: 'https://gitlab.com', publicIssuer: true, pinClaims },
      { name: 'gitlab-internal-eu', kind: 'gitlab', issuer: 'https://gitlab.eu.example.com', publicIssuer: false, pinClaims },
    ].slice(0, n);
  const offer = async (n: number, suspended = false): Promise<void> => {
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await page.route('**/api/v1/projects/*/ci/issuers', (route) =>
      route.request().method() === 'GET' ? answer<'CiIssuerChoiceList'>(route, { items: issuers(n) }) : route.fallback(),
    );
    if (suspended) {
      await page.route('**/api/v1/projects/*/ci/mappings', (route) =>
        route.request().method() !== 'GET' ? route.fallback() : amend<'CiMappingList'>(route, (body) => ({ ...body, items: body.items.map((m) => ({ ...m, suspended: true })) })),
      );
    }
    await page.reload();
    await expect(page.locator('main section.card').first().locator('tbody tr')).toHaveCount(n);
    await page.waitForLoadState('networkidle');
  };
  await offer(1);
  yield 'one';
  await offer(3);
  yield 'several';
  await offer(0, true);
  await expect(page.locator('main quader-ci-mapping-list tbody th .help-sign').first()).toBeVisible();
  yield 'suspended';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * What every job of a private CI issuer reads (R-CI-039, R-UI-035): the section on, as the seed stores it; its editor, opened by its
 * first button; and off, the state of an issuer without the mapping, whose read the walk answers with 404 in the browser, so the seed's
 * mapping stays for the other screens. Found by place and test id, never by a word, for the German pass.
 */
export async function* everyJobStates(page: Page): AsyncGenerator<string> {
  const section = page.locator('main quader-ci-every-job');
  await expect(section.locator('[data-testid="every-job-on"]')).toBeVisible();
  yield 'on';
  await section.locator('.row-actions button').first().click();
  await expect(section.locator('textarea[name="every-job-repositories"]')).toBeVisible();
  yield 'editor';
  // Emptied and saved: the server refuses the grant as a whole (empty_grant at /grants), said at the policies; a repository typed
  // corrects it, and the sentence leaves before the next save (Q-UI-2578).
  const area = section.locator('textarea[name="every-job-repositories"]');
  await area.fill('');
  const chips = section.locator('quader-ci-name-picker .chip-remove');
  for (let left = await chips.count(); left > 0; left--) {
    await chips.first().click();
    await expect(chips).toHaveCount(left - 1);
  }
  await section.locator('button[type="submit"]').click();
  await expect(section.locator('quader-ci-name-picker .field-error')).toBeVisible();
  yield 'refused';
  await area.fill('upstream/*');
  await expect(section.locator('quader-ci-name-picker .field-error')).toHaveCount(0);
  yield 'refused-corrected';
  const read = '**/api/v1/ci/issuers/*/every-job';
  await page.route(read, (route) =>
    route.request().method() === 'GET'
      ? problem(route, { type: 'about:blank', status: 404, code: 'not_found', title: 'Not found', detail: 'The CI issuer has no every-job mapping.' })
      : route.fallback(),
  );
  await page.reload();
  await expect(section.locator('[data-testid="every-job-off"]')).toBeVisible();
  yield 'off';
  await page.unroute(read);
}

/**
 * The create form of a CI issuer with the help sign of "Public issuer" tapped (R-UI-267, R-CI-005): the switch's criterion, who can
 * create groups and projects on that GitLab, pinned in its bubble, inside the window at every width.
 */
export async function* issuerPublicHelp(page: Page): AsyncGenerator<string> {
  const sign = page.locator('main quader-ci-issuer-form quader-checkbox button.help-sign').first();
  await sign.scrollIntoViewIfNeeded();
  await sign.click();
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'public-help';
  await page.keyboard.press('Escape');
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toHaveCount(0);
}

/**
 * A new issuer of each kind of CI system (R-UI-035, R-CI-031): GitHub Actions with its hosts and a connection test the browser
 * answers in its stages up to two keys (R-UI-288); then the issuer URL typed with a slash at its end, whose discovery document names the
 * issuer without it: Discovery failed with both values, its technical details open; Bitbucket Pipelines with its workspace filled into
 * the issuer URL; Other CI system with its recipe and the advanced settings opened, where the claims of its roles stand. Nothing is
 * saved.
 */
export async function* issuerSystems(page: Page): AsyncGenerator<string> {
  const form = page.locator('main quader-ci-issuer-form');
  const test = '**/api/v1/ci/issuers:test';
  await form.locator('[data-testid="ci-kind-github"]').click();
  await expect(form.locator('[role="group"][aria-labelledby="ci-form-host-label"]')).toBeVisible();
  await page.route(test, (route) => testStream(route, githubTest(null)));
  await form.locator('[data-testid="ci-test-connection"]').click();
  await expect(form.locator('[data-testid="connection-test-copy"]')).toBeVisible();
  yield 'github';
  await page.unroute(test);
  await page.route(test, (route) => testStream(route, githubTest('https://token.actions.githubusercontent.com/')));
  await form.locator('input[name="issuer"]').fill('https://token.actions.githubusercontent.com/');
  await form.locator('[data-testid="ci-test-connection"]').click();
  await expect(form.locator('.conntest.failed')).toBeVisible();
  await form.locator('[data-stage="discovery"] quader-technical-details button').first().click();
  yield 'github-test-failed';
  await page.unroute(test);
  await form.locator('[data-testid="ci-kind-bitbucket"]').click();
  await form.locator('input[name="hostValue"]').fill('acme');
  yield 'bitbucket';
  await form.locator('[data-testid="ci-kind-generic"]').click();
  await openEverySection(page, page.locator('main'));
  yield 'generic';
}

/**
 * GitHub's issuer tested (R-CI-002, R-UI-288): every stage passed with GitHub's two RS256 keys; or, with an issuer URL `entered` other
 * than the one the document names, Discovery failed with both values and the answer it read, and Keys not reached.
 */
function githubTest(entered: string | null): Schema<'ConnectionTestResult'> {
  const issuer = 'https://token.actions.githubusercontent.com';
  const discovery = `${entered ?? issuer}${entered === null ? '/' : ''}.well-known/openid-configuration`;
  const document = `{"issuer":"${issuer}","jwks_uri":"${issuer}/.well-known/jwks","subject_types_supported":["public","pairwise"],"response_types_supported":["id_token"],"claims_supported":["sub","aud","exp","iat","iss","jti","nbf","ref","sha","repository","repository_id","repository_owner","repository_owner_id","enterprise","enterprise_id","run_id","run_number","run_attempt","actor","actor_id","workflow","workflow_ref","workflow_sha","head_ref","base_ref","event_name","ref_type","ref_protected","environment","environment_node_id","job_workflow_ref","job_workflow_sha","repository_visibility","runner_environment","issuer_scope"],"id_token_signing_alg_values_supported":["RS256"],"scopes_supported":["openid"]}`;
  const connection = [
    stage('address', 0, { url: discovery, allowed: '140.82.113.21', proxy: 'none' }),
    stage('dns', 9, { name: 'token.actions.githubusercontent.com', addresses: '140.82.113.21' }),
    stage('tcp', 14, { address: '140.82.113.21:443' }),
    stage('tls', 21, {
      version: 'TLS 1.3',
      alpn: 'h2',
      names: '*.actions.githubusercontent.com, actions.githubusercontent.com',
      issuer: 'DigiCert Global G2 TLS RSA SHA256 2020 CA1',
      notAfter: '2027-03-12',
      verifiedBy: 'system',
    }),
  ];
  const read = { request: `GET ${discovery}`, status: '200 OK', issuerStated: issuer };
  if (entered !== null)
    return {
      passed: false,
      durationMs: 83,
      stages: [
        ...connection,
        stage(
          'discovery',
          37,
          { ...read, issuerEntered: entered },
          {
            state: 'failed',
            reason: 'issuer_mismatch',
            detail: `the document names the issuer "${issuer}", and "${entered}" is entered: the iss of the issuer's tokens is compared exactly`,
            exchange: {
              method: 'GET',
              url: discovery,
              status: 200,
              header: [
                { name: 'Cache-Control', value: 'public, max-age=3600' },
                { name: 'Content-Type', value: 'application/json; charset=utf-8' },
              ],
              body: document.slice(0, 1024),
              bodyCut: document.length > 1024,
              bodyBinary: false,
            },
          },
        ),
        stage('keys', 0, {}, { state: 'not_reached' }),
      ],
    };
  return {
    passed: true,
    durationMs: 131,
    stages: [
      ...connection,
      stage('discovery', 37, { ...read, algorithms: 'RS256', jwksUri: `${issuer}/.well-known/jwks` }),
      stage('keys', 48, {
        request: `GET ${issuer}/.well-known/jwks`,
        status: '200 OK',
        keys: '2',
        usableKeys: '2',
        keyAlgorithms: 'RS256',
      }),
    ],
  };
}

/** The addresses of the seed's editors that have a page of their own (seed.ts, `seedPoliciesAndMappings`). */
export const editorPaths = {
  policy: `${P}/policies/${projectPolicy}`,
  delegatedPolicy: `/ui/projects/${otherProject}/policies/${delegatedPolicy}`,
  instancePolicy: `/ui/admin/permissions/${instancePolicy}`,
  systemMapping: `/ui/admin/ci/${ciIssuer}/mappings/${systemMapping}`,
  bitbucketMapping: `/ui/admin/ci/${bitbucketIssuer}/mappings/${bitbucketMapping}`,
  projectMapping: `${P}/ci/mappings/${projectMapping}?issuer=${ciIssuer}`,
  rule: `/ui/admin/endpoints/default/rules/${exposureRule}`,
} as const;

/**
 * A stored policy (R-UI-027, R-AUTHZ-004): as it opens; with its closed sections opened; then a change of its description and a path
 * pattern saved and refused by the server with a problem at the description, at an entry and at the path pattern, which a repository
 * whose packages have no path takes none of (Q-AUTHZ-343), each under its field and the notice above the form. The question of what
 * changes (`PolicyDiffDialog`, `make ui-states`) is confirmed on the way. Nothing is stored.
 */
export async function* policyStates(page: Page): AsyncGenerator<string> {
  yield '';
  await openEverySection(page, page.locator('main'));
  yield 'sections';
  await page.route('**/api/v1/projects/*/policies/*', (route) =>
    route.request().method() === 'PUT'
      ? refused(route, [
          { pointer: '/description', code: 'out_of_range', max: 1024, unit: 'characters', detail: 'The description has at most 1024 characters.' },
          { pointer: '/entries/2/principal', code: 'invalid_value', reason: 'unknown', detail: 'No principal sa:web-frontend/release-pipeline exists.' },
          debPathRefused('/resources/paths/exclude/0'),
        ])
      : route.fallback(),
  );
  await descriptionChanged(page);
  await page.locator('main textarea[name="pathsExclude"]').fill('pool/main/s/**');
  await page.locator('main form button.btn-confirm[type="submit"]').click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('button.btn-confirm').click();
  await expect(page.locator('main quader-error-notice')).toBeVisible();
  yield 'refused';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** The check box of `action` in an entry of the policy editor. */
function actionBox(entry: Locator, action: string): Locator {
  return entry.locator('quader-checkbox').filter({ hasText: new RegExp(`^\\s*${action}\\s*$`) }).locator('input');
}

/**
 * The delegate's view of a policy (R-AUTHZ-025): as it opens, its own entries and the actions it does not hold read-only; then a person
 * added with read, fewer actions than it holds; then the manage box of that entry focused, which says why it cannot change; then the
 * search of another new entry for the delegate's own name, which offers neither it nor its group. Nothing is saved.
 */
export async function* delegateStates(page: Page): AsyncGenerator<string> {
  yield '';
  const main = page.locator('main');
  await main.locator('button.add-entry').click();
  const added = main.locator('fieldset.entry').last();
  await added.locator('[role="combobox"]').fill('ad');
  await page.locator('quader-principal-field [role="option"]').first().click();
  await actionBox(added, 'read').check();
  yield 'adding';
  await actionBox(added, 'manage').click({ force: true });
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'manage-refused';
  await page.keyboard.press('Escape');
  await main.locator('button.add-entry').click();
  await main.locator('fieldset.entry').last().locator('[role="combobox"]').fill(kinds.power.slice(0, 3));
  await page.waitForTimeout(600);
  yield 'own-not-offered';
}

/**
 * A new policy whose one selector is the main project's virtual npm repository (R-AUTHZ-004, Q-AUTHZ-452): a project policy names it by
 * its bare key, an instance-wide one, which only an administrator writes, by project and key. The server's validation says the selectors
 * name only virtual repositories, so the editor offers no package names or paths and says where they belong. Nothing is saved.
 */
export async function* virtualOnlyPolicy(page: Page): AsyncGenerator<string> {
  const main = page.locator('main');
  await openEverySection(page, main);
  const instanceWide = new URL(page.url()).pathname.includes('/admin/');
  await main.locator('textarea[name="repositories"]').fill(instanceWide ? `${mainProject}/npm` : 'npm');
  await expect(main.locator('.virtual-only')).toBeVisible();
  yield 'virtual-only';
}

/**
 * The project's policy narrowed to the main project's Debian repository by a package include (R-AUTHZ-045): the server's validation
 * warns that APT, dnf and apk get no index of it, and the preview, opened where it folds, says what serves such readers. Nothing is
 * saved.
 */
export async function* indexWarningPolicy(page: Page): AsyncGenerator<string> {
  const main = page.locator('main');
  await openEverySection(page, main);
  await main.locator('textarea[name="repositories"]').fill(cachedSources.debCache);
  await main.locator('textarea[name="packagesInclude"]').fill('acme-*');
  const toggle = main.locator('.preview-toggle');
  if ((await toggle.isVisible()) && (await toggle.getAttribute('aria-expanded')) === 'false') {
    await toggle.click();
  }
  const warning = main.locator('.preview .material-icons.warn');
  await expect(warning).toBeVisible();
  await warning.scrollIntoViewIfNeeded();
  yield 'index-warning';
}

/**
 * The Owner names a manager (R-AUTHZ-025): manage ticked in the entry of the plain user, with the help of the actions above the entries
 * that says manage in a project's policy also manages who is in it. Nothing is saved.
 */
export async function* managerNamed(page: Page): AsyncGenerator<string> {
  const entry = page.locator('main fieldset.entry').filter({ hasText: kinds.plain }).first();
  await actionBox(entry, 'manage').check();
  await entry.scrollIntoViewIfNeeded();
  yield 'manager-named';
}

/** The refusal of a path pattern over the main project's Debian repository, whose packages have no path (Q-AUTHZ-343). */
function debPathRefused(pointer: string): { pointer: string; code: 'invalid_value'; reason: 'pattern'; detail: string; repository: string } {
  const repository = `${mainProject}/${cachedSources.debCache}`;
  return {
    pointer,
    code: 'invalid_value',
    reason: 'pattern',
    detail: `The path pattern "pool/main/s/**" cannot narrow ${repository}: an APT archive has no document per package, so its packages have no path to match; narrow it by package names instead, or leave the paths empty.`,
    repository,
  };
}

/** Changes a form's first description field, so that a save has something to send. */
async function descriptionChanged(page: Page): Promise<void> {
  const field = page.locator('main textarea[name="description"], main input[name="description"], main #f-description').first();
  await field.fill('Lets the release pipeline and the web team read the internal packages of the customer portal, and nothing else.');
}

/**
 * A mapping of a project's CI (R-UI-036, R-CI-009): as it opens, with its closed sections opened, then a change and an inline grant over
 * the project's Debian repository with a path pattern saved and refused by the server: the summary of the problems above the form links
 * each to its section (R-UI-041), and the path pattern's refusal stands at its field (Q-AUTHZ-343).
 */
export async function* mappingStates(page: Page): AsyncGenerator<string> {
  yield '';
  if ((await page.locator('main quader-disclosure button[aria-expanded="false"]').count()) > 0) {
    await openEverySection(page, page.locator('main'));
    yield 'sections';
  }
  await page.route('**/api/v1/projects/*/ci/mappings/**', (route) =>
    route.request().method() === 'PUT' || route.request().method() === 'PATCH'
      ? refused(route, [
          { pointer: '/priority', code: 'out_of_range', min: 1, max: 1000000, unit: 'number', detail: 'The priority is between 1 and 1000000.' },
          { pointer: '/match/all/1', code: 'invalid_value', reason: 'refused', problem: 'condition_invalid', detail: 'ref_type: equals takes one of branch and tag.' },
          {
            pointer: '/grants/policies/0',
            code: 'invalid_value', reason: 'refused', problem: 'policy_outside_project',
            detail: `The project "${mainProject}" has no policy named "${projectPolicy}"; a project's mapping names the project's own policies.`,
          },
          debPathRefused('/grants/inline/0/paths/exclude/0'),
        ])
      : route.fallback(),
  );
  await descriptionChanged(page);
  await page.locator('main section[aria-labelledby="ci-m-grants"] > button.btn-default').click();
  const grant = page.locator('main .inline-grant').first();
  await grant.locator('textarea[name="repositories-0"]').fill(cachedSources.debCache);
  await grant.locator('select[name="kind-0"]').selectOption('paths');
  await grant.locator('textarea[name="exclude-0"]').fill('pool/main/s/**');
  await page.locator('main form button.btn-confirm[type="submit"]').click();
  await expect(page.locator('main quader-error-summary')).toBeVisible();
  yield 'refused';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A mapping of a project's CI with an inline grant that reads the project's Debian repository by package (R-AUTHZ-045, Q-AUTHZ-459):
 * the save's answer warns that APT, dnf and apk get no index of it, said in the screen's words under the form. The save is answered in
 * the browser with the stored mapping, the sent members and the warning: nothing is written.
 */
export async function* indexWarningMapping(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/projects/*/ci/mappings/**', async (route) => {
    if (route.request().method() !== 'PUT') return route.fallback();
    const sent = route.request().postDataJSON() as Schema<'CiMappingInput'>;
    const res = await route.fetch({ method: 'GET', postData: undefined });
    const stored = await read<'CiMapping'>(res);
    await answer<'CiMapping'>(
      route,
      {
        ...stored,
        description: sent.description ?? stored.description,
        grants: { ...stored.grants, inline: sent.grants.inline ?? [] },
        version: stored.version + 1,
        warnings: [
          {
            code: 'package_patterns_hide_index',
            pointer: '/grants/inline/0/packages',
            detail: 'the grant narrows by package the read of a Debian, RPM or apk repository: APT, dnf and apk get no index of it and install nothing from it; let the grant read such a repository whole',
          },
        ],
      },
      { response: res, headers: { ETag: `"${stored.version + 1}"` } },
    );
  });
  await descriptionChanged(page);
  await page.locator('main section[aria-labelledby="ci-m-grants"] > button.btn-default').click();
  const grant = page.locator('main .inline-grant').first();
  await grant.locator('textarea[name="repositories-0"]').fill(cachedSources.debCache);
  await grant.locator('textarea[name="include-0"]').fill('acme-*');
  await page.locator('main form button.btn-confirm[type="submit"]').click();
  const warnings = page.locator('main quader-ci-warnings section');
  await expect(warnings).toBeVisible();
  await warnings.scrollIntoViewIfNeeded();
  yield 'index-warning';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A personal token whose scope reads the project's Debian repository by package (R-AUTHZ-045, Q-AUTHZ-459): the form with the server's
 * warning under the scope before **Create**, then the value shown once with the warning of the create's answer that APT, dnf and apk
 * get no index through the token. The create is answered in the browser: no token is made.
 */
export async function* indexWarningToken(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/tokens', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const sent = route.request().postDataJSON() as Schema<'CreateTokenRequest'>;
    await answer<'TokenCreated'>(
      route,
      {
        id: '9c1e0000-0000-4000-8000-0000000000c1',
        type: 'pat',
        token: 'qdr_pat_' + 'Zx7Kq2Lm9Rt4Vb8Nc3Hw6Jy1Pd5Sf0Ga',
        hint: 'qdr_pat_Zx7K',
        owner: { kind: 'user', name: kinds.power },
        description: sent.description,
        scope: sent.scope ?? { inherit: true },
        createdAt: new Date().toISOString(),
        expiresAt: new Date(Date.now() + 30 * 86_400_000).toISOString(),
        selfRotatable: false,
        rotatedFrom: null,
        warnings: [
          {
            code: 'package_patterns_hide_index',
            pointer: '/scope/repositories/0',
            detail: 'The element narrows by package the read of a Debian, RPM or apk repository: APT, dnf and apk get no index of it through this token and install nothing from it; a token that reads such a repository whole serves them.',
          },
        ],
      },
      { status: 201 },
    );
  });
  const main = page.locator('main');
  await main.locator('button.btn-confirm').first().click();
  const form = main.locator('quader-token-form');
  await form.locator('input[name="description"]').fill('apt on the build hosts');
  await form.locator('input[type="radio"][name="scope"]').last().check();
  await form.locator('textarea[name="repositories"]').fill(`${mainProject}/${cachedSources.debCache}`);
  await form.locator('textarea[name="packages"]').fill('acme-*');
  // The form's own question to the server, before the token exists (Q-AUTHZ-459): the seed's Debian remote read by package.
  await expect(form.locator('.note')).toBeVisible();
  yield 'index-warning-form';
  await form.locator('button.btn-confirm[type="submit"]').click();
  const secret = main.locator('quader-token-secret');
  await expect(secret.locator('.note')).toBeVisible();
  yield 'index-warning';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * An exposure rule's change saved and refused by the server (R-EP-017, R-UI-041): the question of what changes confirmed, then the
 * summary of the problems above the form. Taken after the walk's `advanced`.
 */
export async function* ruleRefused(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/endpoints/*/exposure-rules/*', (route) =>
    route.request().method() === 'PUT' || route.request().method() === 'PATCH'
      ? refused(route, [
          { pointer: '/repository', code: 'invalid_value', reason: 'unknown', detail: 'repository web-frontend/assets-archive: not found' },
          { pointer: '/paths/include/1', code: 'invalid_value', reason: 'pattern', detail: 'releases/**/[: unterminated character class' },
        ])
      : route.fallback(),
  );
  await descriptionChanged(page);
  await page.locator('main form button.btn-confirm[type="submit"]').click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('button.btn-confirm').click();
  await expect(page.locator('main quader-error-summary')).toBeVisible();
  yield 'refused';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A new exposure rule of a virtual repository with a local and a Docker Hub member, its preview answered as on an endpoint in mode
 * `rules` (the seed's is in mode `all`, R-EP-016): `library/postgres` included, then excluded, and `postgres` tested, each with the
 * sentence that says for which member the answer holds.
 */
export async function* ruleOfOneMember(page: Page): AsyncGenerator<string> {
  yield '';
  let warning = 'official_image_only';
  await page.route('**/api/v1/endpoints/default', (route) =>
    amend<'Endpoint'>(route, (body) => ({ ...body, configuration: body.configuration && { ...body.configuration, exposure: 'rules' } })),
  );
  await page.route('**/api/v1/endpoints/default/check-exposure', (route) =>
    answer<'ExposureCheck'>(route, {
      endpoint: 'default',
      repository: `${otherProject}/containers`,
      mode: 'rules',
      package: 'postgres',
      packageExposed: true,
      rule: 'official-images',
      reason: 'exposed',
      versions: ['17.2', '17.2-alpine'].map((version) => ({ version, exposed: true, rule: 'official-images', reason: 'exposed' })),
      paths: [],
      distTags: [],
      exposureFingerprint: '',
      warnings: [warning],
    }),
  );
  await page.reload();
  const form = page.locator('main form');
  await form.locator('#f-name').fill('official-images');
  await form.locator('#f-repository').selectOption(`${otherProject}/containers`);
  const preview = page.locator('main section.preview');
  await preview.locator('#t-package').fill('postgres');
  await preview.locator('#t-versions').fill('17.2\n17.2-alpine');
  const checked = async (field: string, other: string): Promise<void> => {
    await form.locator(other).fill('');
    const answered = page.waitForResponse((r) => r.url().endsWith('/check-exposure') && (r.request().postData() ?? '').includes('library/postgres'));
    await form.locator(field).fill('library/postgres');
    await answered;
    await expect(preview.locator('table')).toBeVisible();
    await preview.scrollIntoViewIfNeeded();
  };
  await checked('#f-packages-include', '#f-packages-exclude');
  yield 'one-member-exposed';
  warning = 'official_image_hidden';
  await checked('#f-packages-exclude', '#f-packages-include');
  yield 'one-member-hidden';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
