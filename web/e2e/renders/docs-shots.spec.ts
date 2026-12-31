import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { SHOT_LOCALE, SHOT_WIDTH, ariaOf, docsShots, shootRegion, shotDir, shotReady, staleShot } from './docs-shots';
import { locale } from './paths';
import { trackRequests, watchCalls } from './requests';
import { awaitAnswersOnUnroute } from './routes';
import { KEEP_OPEN, screens } from './screens';
import { settle, settlePictures } from './settle';

/**
 * `make docs-shots [GREP=<id>]` (R-UI-276, Q-UI-1674; docs-shots.ts): each screenshot of the documentation, taken from the render seed
 * against the UI development profile, as `make ui-renders` takes its pictures: the screen's path as the shot's kind of user, its walk
 * up to the shot's state, then the region in the light and the dark scheme at 1,024 px and its masked accessibility snapshot, written
 * into docs/manual/shots, which are committed as part of the documentation. Run by deploy/ui-dev/renders.sh with UI_DOCS_SHOTS=1.
 * With UI_DOCS_SHOTS=check (renders.sh, for `make ui-renders GREP=…`) it writes nothing and compares the region's snapshot with the
 * committed one instead, as the renders do (staleShot).
 */
const check = process.env['UI_DOCS_SHOTS'] === 'check';
for (const shot of docsShots) {
  test(`docs shot ${shot.id}`, { tag: `@${shot.kind}` }, async ({ page }) => {
    expect(locale, 'a docs shot is taken in the manual language only').toBe(SHOT_LOCALE);
    const screen = screens.find((s) => s.id === shot.screen);
    expect(screen, `the screen ${shot.screen} of the docs shot ${shot.id}`).toBeTruthy();
    expect(screen!.kinds, `the kinds of the screen ${shot.screen}`).toContain(shot.kind);
    trackRequests(page);
    // The calls of the page's documents, counted in the page, as the renders do: settle waits for a call answered between two of its
    // looks too (settle.ts).
    await watchCalls(page);
    awaitAnswersOnUnroute(page);
    // As the renders: a walk's Details are not reopened from the browser's memory.
    await page.addInitScript((keep) => {
      // The blank page a walk leaves to (leaveRoutes of routes.ts) has no storage to read.
      if (location.protocol === 'about:') return;
      if (sessionStorage.getItem(keep) === null) {
        for (const key of Object.keys(localStorage)) if (key.startsWith('quader.open.')) localStorage.removeItem(key);
      }
      sessionStorage.removeItem(keep);
    }, KEEP_OPEN);
    await page.setViewportSize({ width: SHOT_WIDTH, height: 768 });
    await page.emulateMedia({ colorScheme: 'light' });
    if (screen!.answers) await screen!.answers(page);
    await page.goto(screen!.path);
    await settle(page);
    // A screen with a walk is walked to the shot's state, '' too, as the renders compare it: a walk's first state may wait for a part of
    // the screen (the installation's registries of admin-upstream).
    if (shot.state !== '' || screen!.walk) {
      expect(screen!.walk, `the screen ${shot.screen} has no walk to reach ${shot.state}`).toBeTruthy();
      let reached = false;
      for await (const state of screen!.walk!(page)) {
        if (state === shot.state) {
          reached = true;
          break;
        }
      }
      expect(reached, `the walk of ${shot.screen} reaches the state ${shot.state}`).toBe(true);
      await settle(page);
    }
    if (check) {
      expect(await staleShot(page, shot), `the committed snapshot of the docs shot ${shot.id}`).toBeNull();
      return;
    }
    const region = page.locator(shot.region);
    await expect(region).toHaveCount(1);
    mkdirSync(shotDir, { recursive: true });
    // The snapshot first, in the light scheme the renders compare it in (staleDocsShots): taken after the dark picture, a region that
    // holds the scheme's switch (search-open, region body) recorded the dark scheme's label, which the app had not yet set back.
    await shotReady(region, shot);
    writeFileSync(join(shotDir, `${shot.id}.aria`), await ariaOf(region, shot));
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      expect(await settlePictures(page), `the pictures of the docs shot ${shot.id}`).toEqual([]);
      await shootRegion(page, region, shot, scheme);
    }
    await page.emulateMedia({ colorScheme: 'light' });
  });
}
