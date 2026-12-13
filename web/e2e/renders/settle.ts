import { Page } from '@playwright/test';
import { callsBegun, openCalls } from './requests';
import { isHeld } from './routes';

/**
 * Waits until the screen stands still: the document loaded, the app's first navigation ended (its spinner of the first paint,
 * `.quader-boot`, gone) and no call of the app's API open for 400 ms after it (at most 15 s: a screen that polls never gets there and
 * is taken as it is), the fonts loaded and every finite animation finished. The renders (render.spec.ts) and the documentation's
 * screenshots (docs-shots.spec.ts) take their pictures of a screen that stands still.
 *
 * The first navigation loads the screen's code, which is no call of the API: on a busy runner 400 ms passed without a call between the
 * session's read and the screen's, and the run measured and pictured the first paint as the screen at 1,024 px (CI run 46312267845,
 * `loading-place` on the boot spinner, no tab pictured).
 *
 * The pointer leaves the screen first, so that what leaving starts ends inside the waits: a tooltip under the pointer hides 100 ms
 * after it left. Moved last, the light picture raced that timer and was taken with the bubble open, at the window's first height (the
 * renders grow no window while an overlay is open), and the dark one without it (`audit-search`, state `month`, after a click on a
 * time range). A state that pictures a bubble focuses its element or pins the bubble.
 */
export async function settle(page: Page): Promise<void> {
  await page.mouse.move(0, 0);
  await page.waitForLoadState('load');
  const pending = openCalls(page);
  const deadline = Date.now() + 15_000;
  let quietSince = Date.now();
  let booting = false;
  while (Date.now() < deadline) {
    await page.waitForTimeout(100);
    // A call a walk holds open to picture a load (R-UI-217) is not waited for, nor is the first paint while one is held (the walk of the
    // boot holds the session's read to picture it).
    const held = [...pending].some((r) => isHeld(r));
    booting = !held && (await page.evaluate(() => document.querySelector('.quader-boot') !== null).catch(() => true));
    if (booting || [...pending].some((r) => !isHeld(r))) quietSince = Date.now();
    else if (Date.now() - quietSince >= 400) break;
  }
  if (Date.now() >= deadline && (booting || [...pending].some((r) => !isHeld(r)))) {
    const open = [...pending].map((r) => r.url()).join(', ');
    console.log(`settle: on ${new URL(page.url()).pathname}, after 15 s ${booting ? 'the first paint still shows' : ''}${booting && open ? '; ' : ''}${open ? `still open: ${open}` : ''}`);
  }
  const t0 = Date.now();
  await page.evaluate(finished);
  if (process.env['UI_RENDERS_DEBUG']) console.log(`settle: network ${t0 - deadline + 15_000} ms, animations ${Date.now() - t0} ms`);
}

/**
 * Sets the window's size and waits until the screen stands still in it. A change of the window's height begins no call of the app's
 * API: its observers of the window lay out and measure, and its breakpoints are widths. So when the resize began no call (countCalls of
 * requests.ts counts them in the page) and none is open, the screen stands still once its document changed in none of three frames
 * in a row, at most 2 s, and the fonts and the finite animations are done: the 400 ms of quiet `settle` asks for are not waited. A resize
 * that began a call, a call open, or a page that does not count, waits as `settle` does. Answers which of the two it waited: `calls`
 * or `frames`. The render run grows a window to the page's length in rounds and shrinks it back for the next state; each round waited
 * at least 500 ms before (docs/developer/build-and-test.md#the-render-walks-resizes).
 */
export async function resizeAndSettle(page: Page, size: { width: number; height: number }): Promise<'calls' | 'frames'> {
  const t0 = Date.now();
  const before = await page.evaluate(callsBegun);
  await page.setViewportSize(size);
  const after = await page.evaluate(stillFrames);
  if (before === undefined || after !== before || [...openCalls(page)].some((r) => !isHeld(r))) {
    await settle(page);
    return 'calls';
  }
  await page.evaluate(finished);
  if (process.env['UI_RENDERS_DEBUG']) console.log(`resize: frames ${Date.now() - t0} ms`);
  return 'frames';
}

/** Waits for the fonts and every finite animation (run in the page). */
async function finished(): Promise<void> {
  await document.fonts.ready;
  await Promise.all(
    document
      .getAnimations()
      .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity)
      .map((a) => a.finished.catch(() => undefined)),
  );
}

/**
 * Waits until the document changed in none of three frames in a row, at most 2 s, and answers the calls the page began by then, as
 * callsBegun of requests.ts counts them (run in the page; the function holds what it needs, since the page runs it alone).
 */
async function stillFrames(): Promise<number | undefined> {
  await new Promise<void>((done) => {
    let still = 0;
    const changes = new MutationObserver(() => (still = 0));
    changes.observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
    const end = performance.now() + 2000;
    const frame = (): void => {
      if (++still >= 3 || performance.now() > end) {
        changes.disconnect();
        done();
      } else requestAnimationFrame(frame);
    };
    requestAnimationFrame(frame);
  });
  return (window as unknown as { __rendersCalls?: number }).__rendersCalls;
}
