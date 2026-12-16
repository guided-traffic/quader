import { afterAll, vi } from 'vitest';
import { failOnAngularWarnings } from './app/testing/angular-warnings';

// The accessibility check renders and audits a whole screen in jsdom (R-UI-044). For the large
// editors that takes several seconds on a shared CI runner, above vitest's default of 5 s, which is
// a guard against hanging tests and not a performance budget.
vi.setConfig({ testTimeout: 30_000 });

/** Marks a window whose animation frames run on the host's clock: the spec files of a worker share it (`isolate: false`). */
const FRAMES_ON_THE_HOSTS_CLOCK = Symbol.for('quader.frames-on-the-hosts-clock');

/**
 * The window's animation frames on the host's clock, whatever a spec puts on the test's clock (Q-ARCH-1115). jsdom draws them on a
 * Node interval that its first frame asked for starts through the global `setInterval` of that moment: a spec that faked
 * `setInterval` then started it on the test's clock and lost it with the clock, and every later spec of the worker that waited for
 * a frame, or rendered with `setTimeout` faked (Angular renders on a frame then), waited for good. Here a frame is drawn by the
 * host's `setTimeout`, taken once before any spec of the worker ran, about every 16 ms as jsdom draws them. Only on jsdom: the
 * states' browser has frames of its own.
 */
function framesOnTheHostsClock(): void {
  const win = globalThis as typeof globalThis & { [FRAMES_ON_THE_HOSTS_CLOCK]?: true };
  if (!navigator.userAgent.includes('jsdom') || win[FRAMES_ON_THE_HOSTS_CLOCK]) return;
  const { setTimeout: hostSetTimeout, clearTimeout: hostClearTimeout } = globalThis;
  const asked = new Map<number, FrameRequestCallback>();
  let last = 0;
  let next: ReturnType<typeof setTimeout> | undefined;
  // As jsdom draws a frame: the callbacks asked for before it, in their order, less those a callback of the frame cancelled; a
  // callback's exception is the window's `error` event, which the test run turns into a failure, and the other callbacks still run.
  const draw = (): void => {
    next = undefined;
    const now = performance.now();
    for (const handle of [...asked.keys()]) {
      const callback = asked.get(handle);
      if (!callback) continue;
      asked.delete(handle);
      try {
        callback(now);
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        window.dispatchEvent(new ErrorEvent('error', { error, message, cancelable: true }));
      }
    }
  };
  win.requestAnimationFrame = (callback) => {
    asked.set(++last, callback);
    next ??= hostSetTimeout(draw, 1000 / 60);
    return last;
  };
  win.cancelAnimationFrame = (handle) => {
    asked.delete(handle);
    if (asked.size > 0 || next === undefined) return;
    hostClearTimeout(next);
    next = undefined;
  };
  win[FRAMES_ON_THE_HOSTS_CLOCK] = true;
}

framesOnTheHostsClock();

// A warning of Angular's development mode that marks a fault fails the test it came in (Q-UI-2242).
failOnAngularWarnings();

// A spec file that leaves the test's clock on fails here, not the spec file after it, whose timers and frames would never come.
afterAll(() => {
  if (!vi.isFakeTimers()) return;
  vi.useRealTimers();
  throw new Error("this spec file left the test's clock on: every spec file after it in the worker would wait for its timers");
});
