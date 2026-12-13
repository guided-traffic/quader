import { Page, test as playwrightTest } from '@playwright/test';

/**
 * The test of `make ui-layout-test` (playwright.layout.config.ts): one page per worker, and a new document for each case. A new page
 * cost 45 to 60 ms in Chromium, 160 to 730 ms in Firefox and 200 ms in WebKit, a case's document and checks 20 to 40 ms (2026-12-12,
 * docs/developer/build-and-test.md#the-layout-checks-fixtures-time). `page` starts on a blank document of its own (a new window: nothing
 * a case before it declared, scheduled or laid out is left) in the project's window size. A case that follows the page's own requests
 * or navigations opens a page of its own (`context.newPage()`). Every file of the config takes this test, so its workers keep their
 * browser from one file to the next.
 */
export const test = playwrightTest.extend<object, { fixturePage: Page }>({
  fixturePage: [
    async ({ browser }, use, workerInfo) => {
      const { viewport, userAgent, screen, deviceScaleFactor, isMobile, hasTouch } = workerInfo.project.use;
      const context = await browser.newContext({ viewport, userAgent, screen, deviceScaleFactor, isMobile, hasTouch });
      await use(await context.newPage());
      await context.close();
    },
    { scope: 'worker' },
  ],
  page: async ({ fixturePage, viewport }, use) => {
    await fixturePage.goto('about:blank');
    if (viewport) await fixturePage.setViewportSize(viewport);
    await use(fixturePage);
  },
});

export { expect } from '@playwright/test';
