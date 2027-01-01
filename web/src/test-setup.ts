import { afterAll, vi } from 'vitest';
import { failOnAngularWarnings } from './app/testing/angular-warnings';
import { freshTemplatesPerLanguage } from './app/testing/templates';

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

/**
 * A 2D context of a canvas on jsdom, which has none: axe-core's check `label-content-name-mismatch` (R-UI-044) asks one to tell an icon
 * font's ligature (a Material icon's name drawn as one glyph) from text, and without it the check failed with an error, which axe
 * reports as "incomplete", not as a violation, so the rule judged nothing. Text is as wide as its characters at 0.6 em, but in an icon
 * font, where a ligature draws no glyph for its first letter (width 0), as axe tells a ligature in a browser; every drawn pixel is set.
 * Only on jsdom: the states' browser has a canvas of its own.
 */
function canvasTextOnJsdom(): void {
  if (!navigator.userAgent.includes('jsdom')) return;
  // The icon font's rule of src/styles/_icons.scss, which no spec loads: axe reads the font of a text's element.
  if (!document.getElementById('quader-icon-font')) {
    const style = document.createElement('style');
    style.id = 'quader-icon-font';
    style.textContent = ".material-icons { font-family: 'Material Icons'; }";
    document.head.append(style);
  }
  const contexts = new WeakMap<HTMLCanvasElement, object>();
  const context = (canvas: HTMLCanvasElement): object => {
    const ctx = {
      canvas,
      font: '10px sans-serif',
      textAlign: 'start',
      textBaseline: 'alphabetic',
      measureText(text: string): { width: number } {
        const size = Number(/(\d+(?:\.\d+)?)px/.exec(this.font)?.[1] ?? 10);
        return { width: /Material Icons/i.test(this.font) ? 0 : [...text].length * size * 0.6 };
      },
      // Drawing leaves no trace: getImageData answers every pixel set.
      fillText: (): void => undefined,
      clearRect: (): void => undefined,
      drawImage: (): void => undefined,
      getImageData(_x: number, _y: number, w: number, h: number): { data: Uint8ClampedArray } {
        return { data: new Uint8ClampedArray(Math.max(1, Math.ceil(w) * Math.ceil(h)) * 4).fill(255) };
      },
    };
    return ctx;
  };
  HTMLCanvasElement.prototype.getContext = function (this: HTMLCanvasElement, kind: string) {
    if (kind !== '2d') return null;
    if (!contexts.has(this)) contexts.set(this, context(this));
    return contexts.get(this);
  } as unknown as typeof HTMLCanvasElement.prototype.getContext;
}

canvasTextOnJsdom();

/** Marks the window's getClientRects of renderedBoxesOnJsdom: the spec files of a worker share it (`isolate: false`). */
const RENDERED_BOXES = Symbol.for('quader.rendered-boxes');

/**
 * A box for every rendered element on jsdom, which lays nothing out: the CDK's focus trap takes an element for focusable only where it
 * has one (`InteractivityChecker.isVisible`), so a dialog's `cdkFocusInitial` was never focused and every opening warned that it is not
 * focusable. As in a browser, an element outside the document, `hidden` or under `display: none` has none; one empty box at the origin
 * stands for the rest, which no layout measures.
 */
function renderedBoxesOnJsdom(): void {
  const proto = Element.prototype as Element & { [RENDERED_BOXES]?: true };
  if (!navigator.userAgent.includes('jsdom') || proto[RENDERED_BOXES]) return;
  const none = proto.getClientRects;
  const rendered = (element: Element): boolean => {
    if (!element.isConnected) return false;
    for (let e: Element | null = element; e; e = e.parentElement) {
      if (e.hasAttribute('hidden') || getComputedStyle(e).display === 'none') return false;
    }
    return true;
  };
  proto.getClientRects = function (this: Element): DOMRectList {
    if (!rendered(this)) return none.call(this);
    const box = { x: 0, y: 0, width: 0, height: 0, top: 0, right: 0, bottom: 0, left: 0, toJSON: () => ({}) } as DOMRect;
    return Object.assign([box], { item: (i: number) => (i === 0 ? box : null) }) as unknown as DOMRectList;
  };
  proto[RENDERED_BOXES] = true;
}

renderedBoxesOnJsdom();

// A component keeps no text of a language another test loaded.
freshTemplatesPerLanguage();

// A warning of Angular's development mode that marks a fault fails the test it came in (Q-UI-2242).
failOnAngularWarnings();

// A spec file that leaves the test's clock on fails here, not the spec file after it, whose timers and frames would never come.
afterAll(() => {
  if (!vi.isFakeTimers()) return;
  vi.useRealTimers();
  throw new Error("this spec file left the test's clock on: every spec file after it in the worker would wait for its timers");
});
