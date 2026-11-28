import { Page } from '@playwright/test';
import { openCalls } from './requests';
import { isHeld } from './routes';

/**
 * Waits until the screen stands still: the document loaded, no call of the app's API open for 400 ms (at most 15 s: a
 * screen that polls never gets there and is taken as it is), the fonts loaded and every finite animation finished. The renders
 * (render.spec.ts) and the documentation's screenshots (docs-shots.spec.ts) take their pictures of a screen that stands still.
 */
export async function settle(page: Page): Promise<void> {
  await page.waitForLoadState('load');
  const pending = openCalls(page);
  const deadline = Date.now() + 15_000;
  let quietSince = Date.now();
  while (Date.now() < deadline) {
    await page.waitForTimeout(100);
    // A call a walk holds open to picture a load (R-UI-217) is not waited for.
    if ([...pending].some((r) => !isHeld(r))) quietSince = Date.now();
    else if (Date.now() - quietSince >= 400) break;
  }
  if ([...pending].some((r) => !isHeld(r)) && Date.now() >= deadline) {
    console.log(`settle: on ${new URL(page.url()).pathname}, still open after 15 s: ${[...pending].map((r) => r.url()).join(', ')}`);
  }
  const t0 = Date.now();
  await page.evaluate(async () => {
    await document.fonts.ready;
    await Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity)
        .map((a) => a.finished.catch(() => undefined)),
    );
  });
  if (process.env['UI_RENDERS_DEBUG']) console.log(`settle: network ${t0 - deadline + 15_000} ms, animations ${Date.now() - t0} ms`);
  await page.mouse.move(0, 0);
}
