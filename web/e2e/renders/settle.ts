import { Page, Request, test } from '@playwright/test';
import { Watched, begunAt, callsBegun, filesOf, openCalls } from './requests';
import { isHeld } from './routes';

/**
 * Waits until the screen stands still: the document loaded, the app's first navigation ended (its spinner of the first paint,
 * `.quader-boot`, gone), no finite animation running and no call of the app's API open for 400 ms after both, and then no timer of the
 * document due within SOON_MS and no idle callback waiting (at most 15 s: a screen that polls never gets there and is taken as it is),
 * the fonts loaded and every finite animation finished. It looks every 100 ms; on a page that watches its calls (watchCalls of
 * requests.ts) a call that began since the last look counts as open, also one answered before it. The renders (render.spec.ts) and the
 * documentation's screenshots (docs-shots.spec.ts) take their pictures of a screen that stands still.
 *
 * The 400 ms pass by the test's clock, also while the page is starved and its look waits: a timer a chain of calls set between two of
 * them ran late, or was set late, after a look that found no call begun and none open, and the wait ended 5 calls before the chain did
 * (CI run 50170593259 in Firefox; requests.spec.ts starves its page twice). So a timer due soon, or overdue, holds the quiet's end, as
 * it holds the frames' wait of `settleAct`; what it begins is waited for as any call.
 *
 * A running animation ends before the quiet begins, so what its end begins (a dialog that loads once it stands) falls into the quiet
 * and is waited for. Asked only after the quiet, a fade of 1 s outlasted it and the call its end began was open when the wait ended
 * (requests.spec.ts).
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
  // The calls the page's document began, as watchCalls counts them in the page: a call answered between two looks is open at
  // neither, and a chain of calls 100 ms apart ended the quiet after the sixth of eight (requests.spec.ts).
  let begun = (await page.evaluate(look, SOON_MS).catch(() => null))?.begun;
  // Why the last look was not quiet, and whether the quiet was reached.
  let why = '';
  let still = false;
  while (Date.now() < deadline) {
    await page.waitForTimeout(100);
    // A call a walk holds open to picture a load (R-UI-217) is not waited for, nor is the first paint while one is held (the walk of the
    // boot holds the session's read to picture it). A held call begins once, and is waited for as open by neither count.
    const held = [...pending].some((r) => isHeld(r));
    const seen = await page.evaluate(look, SOON_MS).catch(() => null);
    const booting = !held && (seen === null || seen.booting);
    const began = seen !== null && seen.begun !== begun;
    const animating = seen !== null && seen.animating;
    if (seen !== null) begun = seen.begun;
    const waiting = [...pending].filter((r) => !isHeld(r));
    const open = waiting.map((r) => r.url());
    if (booting || began || animating || open.length > 0) {
      quietSince = Date.now();
      why = [
        booting ? 'the first paint still shows' : '',
        open.length > 0 ? `still open: ${waiting.map((r) => `${r.url()} (${callTiming(r)})`).join(', ')}` : '',
        began ? 'a call began' : '',
        animating ? 'an animation runs' : '',
      ]
        .filter((w) => w !== '')
        .join('; ');
    } else if (Date.now() - quietSince >= 400) {
      if (seen !== null && seen.timer) {
        why = 'a timer is due';
        continue;
      }
      still = true;
      break;
    }
  }
  if (!still) console.log(`settle: on ${new URL(page.url()).pathname}, after 15 s ${why}`);
  const t0 = Date.now();
  await page.evaluate(finished);
  // The time a call was open or the first paint showed, the quiet after it, and the fonts and animations.
  debug(`settle: open ${quietSince - start} ms, quiet ${t0 - quietSince} ms, animations ${Date.now() - t0} ms`);
}

/**
 * How far ahead a timer counts as one that may still begin a call `settle` would wait for: its quiet of 400 ms and the 100 ms between
 * its looks. `settle` itself ends its quiet only once no timer is due within it.
 */
export const SOON_MS = 500;

/**
 * Waits after a screen's load (page.goto) until the screen stands still, without the 400 ms of quiet `settle` asks for after its
 * last call where they are equivalent. The pointer leaves the screen first, as in `settle`. Then, as `settle` does, until no call of
 * the app's API is open and the first paint is gone, and besides until no file of the page (a module the first navigation loads) is
 * open; then the wait of `settleAct`: three frames in a row without a change of the document, every timer due within SOON_MS and every
 * idle callback run out, the fonts and the finite animations. When a call began or is open, a file began or ended, the first paint
 * shows or the document loads by then, it waits for that again, as `settle` waits for a call that begins in its quiet; at most five
 * times. When the document changed for 3 s without a pause, timers kept coming, a call is held (holdCalls of routes.ts), the page
 * does not watch its calls (watchCalls of requests.ts), or after five times, it waits as `settle` does. Answers which of the two it
 * waited: `calls` or `frames` (docs/developer/build-and-test.md#a-screens-loads).
 */
export async function settleLoad(page: Page): Promise<'calls' | 'frames'> {
  const t0 = Date.now();
  await page.mouse.move(0, 0);
  await page.waitForLoadState('load');
  let why = '';
  for (let round = 1; round <= 5; round++) {
    why = await loadOpen(page, t0 + 15_000);
    if (why !== '') break;
    why = await standing(page);
    if (why === '') {
      debug(`load: frames ${Date.now() - t0} ms, ${round} ${round === 1 ? 'round' : 'rounds'}`);
      return 'frames';
    }
    if (!AGAIN.has(why)) break;
  }
  debug(`load: calls (${why}) after ${Date.now() - t0} ms`);
  await settle(page);
  return 'calls';
}

/** The reasons of `standing` after which a load waits for what is open again: what `settle` waits for as its calls. */
const AGAIN = new Set(['a call began', 'a call is open', 'a call of the browser is open', 'a file loads', 'the first paint shows', 'the document loads']);

/**
 * Waits until the page has no call of the app's API and no file open, by the browser's events, and the first paint is gone, at most
 * until `deadline`. Answers '' then, or why the load waits as `settle` does: a call held, or the deadline passed.
 */
async function loadOpen(page: Page, deadline: number): Promise<string> {
  for (;;) {
    const calls = [...openCalls(page)];
    if (calls.some((r) => isHeld(r))) return 'a call is held';
    if (calls.length === 0 && filesOf(page).open === 0) {
      const booting = await page.evaluate(() => document.querySelector('.quader-boot') !== null).catch(() => true);
      if (!booting) return '';
    }
    if (Date.now() >= deadline) return 'open after 15 s';
    await page.waitForTimeout(20);
  }
}

/**
 * The frames' wait of `settleAct` and `settleLoad`: three frames without a change of the document, the timers due within SOON_MS and
 * the idle callbacks run out (`quiet`, in the page), then the fonts and the finite animations. When a finite animation ran at any look
 * of that wait or was still running after it, all of it once more, at most five times: what its end begins (a dialog that loads once
 * it stands) is the act's. An animation that ended during the frames is no longer listed by the time they are over, and its end event
 * may come a frame after its end, so the frames of the next look are the ones that show what the event began. Answers '' when nothing
 * is left that begins a call, or why the screen may not stand still yet.
 */
async function standing(page: Page): Promise<string> {
  // Why the screen may not stand still yet, from the browser's events: a call of the API open (one that is no fetch), or a file (a
  // module a view loads, which begins its calls once it has arrived) open, or begun or ended while the page waited.
  const files = filesOf(page).changes;
  const busy = (): string =>
    [...openCalls(page)].some((r) => !isHeld(r)) ? 'a call of the browser is open' : filesOf(page).open > 0 || filesOf(page).changes !== files ? 'a file loads' : '';
  let before: number | undefined;
  for (let look = 1; look <= 5; look++) {
    const still = await page.evaluate(quiet, { soon: SOON_MS, bound: 3_000 }).catch(() => null);
    if (still === null) return 'not watched';
    if (still.reason !== '') return still.reason;
    if (before !== undefined && still.begun !== before) return 'a call began';
    const why = busy();
    if (why !== '') return why;
    const running = await page.evaluate(finished);
    if (!still.ran && running === 0) return '';
    debug(`frames: an animation ran, look ${look + 1}`);
    before = still.begun;
  }
  return 'animations kept coming';
}

/**
 * Waits after a walk's act (a click, a key, a load the walk awaited) until the screen stands still, without the 400 ms of quiet `settle`
 * asks for where they are equivalent: when the act began no call, or every call it began has answered whole, and nothing can begin one
 * within those 400 ms. The pointer leaves the screen first, as in `settle`. Then the document must change in none of three frames in a
 * row, with every timer the document set that is due within SOON_MS run out and every idle callback run (a debounced search, a tooltip
 * that hides, a poll about to read), and then the fonts and the finite animations; when an animation ran in that time, all of it again, as
 * what its end begins (a dialog that loads once it stands), at most five times (`standing`). It waits as `settle` does when a call began
 * in that time or is open (the document's own count, or the browser's events for a call that is no fetch), when a file of the page (a
 * module a view loads before it begins its calls) is open or began or ended in that time, when the first paint shows or the document is
 * still loading, when it changed for 3 s without a pause, when animations kept coming for five looks, and on a page that does not watch
 * its calls (watchCalls of requests.ts). A poll due later than SOON_MS is not waited for, as `settle` does not wait for it. Answers which
 * of the two it waited: `calls` or `frames` (docs/developer/build-and-test.md#a-walks-acts).
 */
export async function settleAct(page: Page): Promise<'calls' | 'frames'> {
  const t0 = Date.now();
  await page.mouse.move(0, 0);
  const why = await standing(page);
  if (why !== '') {
    debug(`act: calls (${why}) after ${Date.now() - t0} ms`);
    await settle(page);
    return 'calls';
  }
  debug(`act: frames ${Date.now() - t0} ms`);
  return 'frames';
}

/**
 * Waits until every picture the page shows has come and is decoded, also one below the window that loads lazily: each is told to load at
 * once, so the page is not scrolled. One that is not shown (the other scheme's) is neither loaded nor waited for, so a change of the
 * scheme asks again. Answers a sentence for each picture still shown that failed or had not come after `bound` ms, by its address; one
 * the app replaced after its error is the app's own answer to it. Without it a pass pictured a documentation page whose screenshot had
 * not come: the window had just grown to the page's length.
 */
export async function settlePictures(page: Page, bound = 10_000): Promise<string[]> {
  const t0 = Date.now();
  const missing = await page.evaluate(pictures, bound);
  debug(`pictures: ${Date.now() - t0} ms`);
  return missing;
}

/** The wait of `settlePictures` in the page. */
async function pictures(bound: number): Promise<string[]> {
  const shown = [...document.images].filter((img) => (img.getAttribute('src') ?? img.getAttribute('srcset') ?? '') !== '' && img.checkVisibility());
  const state = new Map<HTMLImageElement, string>();
  let timer = 0;
  const late = new Promise<string>((done) => (timer = window.setTimeout(done, bound, `had not come after ${bound / 1000} s`)));
  await Promise.all(
    shown.map(async (img) => {
      img.loading = 'eager';
      img.decoding = 'sync';
      state.set(img, await Promise.race([img.decode().then(() => '', () => 'did not load'), late]));
    }),
  );
  // A timer left behind is one of the page's, which the next look of `settle` would wait for.
  clearTimeout(timer);
  if (![...state.values()].some((why) => why !== '')) return [];
  // The app puts something else in the place of a picture that failed, a frame after its error; a changed address fails the first decode.
  await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  return shown
    .filter((img) => state.get(img) !== '' && img.isConnected && img.checkVisibility() && !(img.complete && img.naturalWidth > 0))
    .map((img) => {
      const url = new URL(img.currentSrc || img.src, location.href);
      return `the picture ${url.pathname}${url.search} ${state.get(img)}`;
    });
}

/**
 * Sets the window's size and waits until the screen stands still in it. A change of the window's height begins no call of the app's
 * API: its observers of the window lay out and measure, and its breakpoints are widths. So when the resize began no call (watchCalls of
 * requests.ts counts them in the page) and none is open, the screen stands still once its document changed in none of three frames in a
 * row (at most 2 s), again after every finite animation that ran in them has ended (at most five times), and the fonts are loaded: the
 * 400 ms of quiet `settle` asks for are not waited. A resize
 * that began a call, a call open, or a page that does not count, waits as `settle` does. Answers which of the two it waited: `calls`
 * or `frames`. The render run grows a window to the page's length in rounds, each of which waited at least 500 ms before
 * (docs/developer/build-and-test.md#the-render-walks-resizes); it shrinks the window back without a wait (render.spec.ts).
 */
export async function resizeAndSettle(page: Page, size: { width: number; height: number }): Promise<'calls' | 'frames'> {
  const t0 = Date.now();
  const before = await page.evaluate(callsBegun);
  const from = page.viewportSize();
  const changes = !from || from.width !== size.width || from.height !== size.height;
  const resized = changes ? await page.evaluateHandle(resizeSeen) : undefined;
  await page.setViewportSize(size);
  // The page gets its resize event by the browser's own time, not within a count of frames: Playwright's Firefox returns at once when the
  // window has its size already, the event still to come, and on a loaded machine it comes after more frames than the wait below counts.
  // So the still frames are counted from the event.
  await resized?.evaluate((r) => r.seen);
  await resized?.dispose();
  // What the event starts comes in it or in a frame after it, so the still frames come first. An animation that ran in them or still
  // runs is waited for, and the still frames again, so a call its end begins (its end event may come a frame after
  // its end) falls into them. Asked for before the frames, a fade the resize's event started was not running yet on a loaded runner,
  // and its call began after the wait (CI run 49768271967; 3 of 30 under a CPU throttled twentyfold).
  let still = await page.evaluate(stillFrames);
  for (let round = 1; round <= 5 && ((await page.evaluate(finished)) > 0 || still.ran); round++) still = await page.evaluate(stillFrames);
  const after = still.begun;
  if (before === undefined || after !== before || [...openCalls(page)].some((r) => !isHeld(r))) {
    await settle(page);
    return 'calls';
  }
  await page.evaluate(finished);
  debug(`resize: frames ${Date.now() - t0} ms`);
  return 'frames';
}

/**
 * Where a call `settle` still waits for stands, for the line of a timeout: how long it has been open since the tracker saw it begin
 * (begunAt of requests.ts), then from the browser's request.timing() the milliseconds after its start at which the connection was
 * ready, the request was sent and the answer's first byte came, `-` for a step the browser has not reported. Chromium reports the steps
 * of a call only with its answer, so a call that has none waits for its answer's headers, in the browser, at the dev server or at
 * quader alike; the backend's request log then tells whether quader had it (a record whose `time` minus `duration_ms` falls in the
 * wait). A call with a first byte waits for the rest of its body.
 */
export function callTiming(r: Request, now = Date.now()): string {
  const t = r.timing();
  const at = (ms: number): string => (ms >= 0 ? `${Math.round(ms)} ms` : '-');
  const since = begunAt(r) ?? (t.startTime > 0 ? t.startTime : now);
  return `open ${((now - since) / 1000).toFixed(1)} s, connected ${at(t.connectEnd)}, sent ${at(t.requestStart)}, first byte ${at(t.responseStart)}`;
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

/**
 * What `settle` reads at each look (run in the page): whether the first paint shows, whether a finite animation runs, the calls the
 * page's document began, as callsBegun of requests.ts counts them (undefined on a page that does not watch them), and whether a timer
 * of the document is due within `soon` ms, or overdue, or an idle callback waits (false on a page that does not watch them).
 */
function look(soon: number): { booting: boolean; animating: boolean; begun: number | undefined; timer: boolean } {
  const watched = (window as unknown as { __renders?: Watched }).__renders;
  const now = performance.now();
  return {
    booting: document.querySelector('.quader-boot') !== null,
    animating: document.getAnimations().some((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity),
    begun: watched?.begun,
    timer: watched !== undefined && (watched.idle.size > 0 || [...watched.timers.values()].some((due) => due - now <= soon)),
  };
}

/**
 * A promise, in an object so that asking for it does not wait for it, that ends with the window's next resize event, or after 2 s on a
 * page that gets none (run in the page, before its window changes).
 */
function resizeSeen(): { seen: Promise<void> } {
  const watched = (window as unknown as { __renders?: Watched }).__renders;
  // The watched page's own clock where there is one: a timer of the page's is one `settle` waits for.
  const bound = watched ? watched.wait(2000) : new Promise<void>((done) => setTimeout(done, 2000));
  return { seen: Promise.race([new Promise<void>((done) => addEventListener('resize', () => done(), { once: true })), bound]) };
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
 * callsBegun of requests.ts counts them, and whether a finite animation ran in one of the frames (run in the page; the function holds
 * what it needs, since the page runs it alone).
 */
async function stillFrames(): Promise<{ begun: number | undefined; ran: boolean }> {
  let ran = false;
  await new Promise<void>((done) => {
    let still = 0;
    const changes = new MutationObserver(() => (still = 0));
    changes.observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
    const end = performance.now() + 2000;
    const frame = (): void => {
      ran ||= document.getAnimations().some((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity);
      if (++still >= 3 || performance.now() > end) {
        changes.disconnect();
        done();
      } else requestAnimationFrame(frame);
    };
    requestAnimationFrame(frame);
  });
  return { begun: (window as unknown as { __renders?: { begun: number } }).__renders?.begun, ran };
}

/**
 * The wait of `settleAct` in the page (it holds what it needs, since the page runs it alone): three frames in a row without a change of
 * the document, then every timer due within `soon` ms run out and every idle callback run, and again, until neither is left, at most
 * `bound` ms. Answers the calls the document began by then, whether a finite animation was running at its start or in one of its
 * frames, and why the wait is not over: '' when it is, null on a page that does not watch its calls.
 */
async function quiet({ soon, bound }: { soon: number; bound: number }): Promise<{ begun: number; ran: boolean; reason: string } | null> {
  const watched = (window as unknown as { __renders?: Watched }).__renders;
  if (!watched) return null;
  const begun = watched.begun;
  const end = performance.now() + bound;
  // Whether a finite animation ran at a look: at the start or in one of the frames.
  let ran = false;
  const look = (): void => {
    ran ||= document.getAnimations().some((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity);
  };
  look();
  const frames = (): Promise<boolean> =>
    new Promise((done) => {
      let still = 0;
      const changes = new MutationObserver(() => (still = 0));
      changes.observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
      const frame = (): void => {
        look();
        if (++still >= 3 || performance.now() > end) {
          changes.disconnect();
          done(still >= 3);
        } else requestAnimationFrame(frame);
      };
      requestAnimationFrame(frame);
    });
  for (;;) {
    if (!(await frames())) return { begun, ran, reason: 'the document kept changing' };
    if (watched.begun !== begun) return { begun, ran, reason: 'a call began' };
    const now = performance.now();
    let next = watched.idle.size > 0 ? now : Infinity;
    for (const due of watched.timers.values()) if (due - now <= soon) next = Math.min(next, due);
    if (next === Infinity) break;
    if (now > end) return { begun, ran, reason: 'timers kept coming' };
    await watched.wait(Math.max(0, next - now) + 4);
  }
  if (watched.open > 0) return { begun, ran, reason: 'a call is open' };
  if (document.readyState !== 'complete') return { begun, ran, reason: 'the document loads' };
  if (document.querySelector('.quader-boot') !== null) return { begun, ran, reason: 'the first paint shows' };
  return { begun, ran, reason: '' };
}
