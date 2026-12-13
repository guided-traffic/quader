import { Page, test } from '@playwright/test';
import { Watched, callsBegun, filesOf, openCalls } from './requests';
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
  const start = Date.now();
  const deadline = start + 15_000;
  let quietSince = start;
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
  // The time a call was open or the first paint showed, the quiet after it, and the fonts and animations.
  debug(`settle: open ${quietSince - start} ms, quiet ${t0 - quietSince} ms, animations ${Date.now() - t0} ms`);
}

/**
 * How far ahead a timer counts as one that may still begin a call `settle` would wait for: its quiet of 400 ms and the 100 ms between
 * its looks.
 */
export const SOON_MS = 500;

/**
 * Waits after a walk's act (a click, a key, a load the walk awaited) until the screen stands still, without the 400 ms of quiet
 * `settle` asks for where they are equivalent: when the act began no call, or every call it began has answered whole, and nothing
 * can begin one within those 400 ms. The pointer leaves the screen first, as in `settle`. Then the document must change in none of
 * three frames in a row, with every timer the document set that is due within SOON_MS run out and every idle callback run (a debounced
 * search, a tooltip that hides, a poll about to read), and then the fonts and the finite animations; when an animation was still
 * running, all of it again, as what its end begins (a dialog that loads once it stands). It waits as `settle` does when a call began in
 * that time or is open (the document's own count, or the browser's events for a call that is no fetch), when a file of the page (a
 * module a view loads before it begins its calls) is open or began or ended in that time, when the first paint shows or the document
 * is still loading, when it changed for 3 s without a pause, and on a page that does not watch its calls (watchCalls of requests.ts).
 * A poll due later than SOON_MS is not waited for, as `settle` does not wait for it. Answers which of the two it waited: `calls` or
 * `frames` (docs/developer/build-and-test.md#a-walks-acts).
 */
export async function settleAct(page: Page): Promise<'calls' | 'frames'> {
  const t0 = Date.now();
  await page.mouse.move(0, 0);
  // Why the screen may not stand still yet, from the browser's events: a call of the API open (one that is no fetch), or a file (a
  // module the act's view loads, which begins its calls once it has arrived) open, or begun or ended while the page waited.
  const files = filesOf(page).changes;
  const busy = (): string =>
    [...openCalls(page)].some((r) => !isHeld(r)) ? 'a call of the browser is open' : filesOf(page).open > 0 || filesOf(page).changes !== files ? 'a file loads' : '';
  const still = await page.evaluate(quiet, { soon: SOON_MS, bound: 3_000 }).catch(() => null);
  let why = still === null ? 'not watched' : still.reason || busy();
  // What the end of an animation begins or schedules (a dialog that loads once it stands) is waited for as what the act did.
  if (why === '' && (await page.evaluate(finished)) > 0) {
    const again = await page.evaluate(quiet, { soon: SOON_MS, bound: 3_000 }).catch(() => null);
    why = again === null ? 'not watched' : again.reason || (again.begun !== still?.begun ? 'a call began' : busy());
  }
  if (why !== '') {
    debug(`act: calls (${why}) after ${Date.now() - t0} ms`);
    await settle(page);
    return 'calls';
  }
  debug(`act: frames ${Date.now() - t0} ms`);
  return 'frames';
}

/**
 * Sets the window's size and waits until the screen stands still in it. A change of the window's height begins no call of the app's
 * API: its observers of the window lay out and measure, and its breakpoints are widths. So when the resize began no call (watchCalls of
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
  debug(`resize: frames ${Date.now() - t0} ms`);
  return 'frames';
}

/** A line of UI_RENDERS_DEBUG, named after the test that wrote it: the workers' lines interleave. */
export function debug(line: string): void {
  if (!process.env['UI_RENDERS_DEBUG']) return;
  let title = '';
  try {
    title = test.info().title;
  } catch {
    // Outside a test.
  }
  console.log(`${title ? `[${title}] ` : ''}${line}`);
}

/** Waits for the fonts and every finite animation, and answers how many had not finished yet (run in the page). */
async function finished(): Promise<number> {
  await document.fonts.ready;
  const finite = document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity);
  const running = finite.filter((a) => a.playState !== 'finished').length;
  await Promise.all(finite.map((a) => a.finished.catch(() => undefined)));
  return running;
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
  return (window as unknown as { __renders?: { begun: number } }).__renders?.begun;
}

/**
 * The wait of `settleAct` in the page (it holds what it needs, since the page runs it alone): three frames in a row without a change of
 * the document, then every timer due within `soon` ms run out and every idle callback run, and again, until neither is left, at most
 * `bound` ms. Answers the calls the document began by then and why the wait is not over: '' when it is, null on a page that does not
 * watch its calls.
 */
async function quiet({ soon, bound }: { soon: number; bound: number }): Promise<{ begun: number; reason: string } | null> {
  const watched = (window as unknown as { __renders?: Watched }).__renders;
  if (!watched) return null;
  const begun = watched.begun;
  const end = performance.now() + bound;
  const frames = (): Promise<boolean> =>
    new Promise((done) => {
      let still = 0;
      const changes = new MutationObserver(() => (still = 0));
      changes.observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
      const frame = (): void => {
        if (++still >= 3 || performance.now() > end) {
          changes.disconnect();
          done(still >= 3);
        } else requestAnimationFrame(frame);
      };
      requestAnimationFrame(frame);
    });
  for (;;) {
    if (!(await frames())) return { begun, reason: 'the document kept changing' };
    if (watched.begun !== begun) return { begun, reason: 'a call began' };
    const now = performance.now();
    let next = watched.idle.size > 0 ? now : Infinity;
    for (const due of watched.timers.values()) if (due - now <= soon) next = Math.min(next, due);
    if (next === Infinity) break;
    if (now > end) return { begun, reason: 'timers kept coming' };
    await watched.wait(Math.max(0, next - now) + 4);
  }
  if (watched.open > 0) return { begun, reason: 'a call is open' };
  if (document.readyState !== 'complete') return { begun, reason: 'the document loads' };
  if (document.querySelector('.quader-boot') !== null) return { begun, reason: 'the first paint shows' };
  return { begun, reason: '' };
}
