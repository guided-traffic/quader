import { Page, Request } from '@playwright/test';

/**
 * The calls of the app's API a page has open, which the render run's `settle` waits for (render.spec.ts), and the GETs a screen's
 * load sends (UI_RENDERS_COUNT). Tested on a page of its own in `make ui-layout-test` (requests.spec.ts): no stack.
 */

/** The calls of the app's API that are open, per page. */
const open = new WeakMap<Page, Set<Request>>();
/** The GETs of the app's API since the page's last document. */
const gets = new WeakMap<Page, number>();
/** The page's other requests (a module of the app, a style, a font, an image) that are open, and how many began or ended. */
const files = new WeakMap<Page, { readonly open: Set<Request>; changes: number }>();

/**
 * When the tracker saw each call of the app's API begin (Date.now()): the browser's request.timing() has no start of a call that is
 * still open (Chromium fills it with the answer), and settle's line of a timeout says how long each one is open.
 */
const begun = new WeakMap<Request, number>();

/** When the tracker saw the call begin, in ms since the epoch; undefined for a request it did not track. */
export function begunAt(r: Request): number | undefined {
  return begun.get(r);
}

/** The calls of the app's API the page has open; empty for a page that is not tracked. */
export function openCalls(page: Page): ReadonlySet<Request> {
  return open.get(page) ?? new Set();
}

/**
 * The page's requests that are no call of the app's API, as trackRequests sees them: how many are open, and how many began or ended
 * since the page was tracked. A module the app loads when a view opens is one: it begins no call of the API until it has arrived.
 */
export function filesOf(page: Page): { open: number; changes: number } {
  const f = files.get(page);
  return { open: f?.open.size ?? 0, changes: f?.changes ?? 0 };
}

/** The GETs of the app's API the page's document sent (UI_RENDERS_COUNT). */
export function getsOf(page: Page): number {
  return gets.get(page) ?? 0;
}

/**
 * The header with which a watched page's document tags the calls it begins of its own origin (`watchCalls`): its time origin, the
 * moment its navigation began, so a later document of the page has a greater one. trackRequests tells a document's calls from its
 * predecessor's by it.
 */
export const DOCUMENT_HEADER = 'x-quader-renders-document';

/** A call of a watched document that is open. */
export interface OpenCall {
  /** The path it asks. */
  readonly path: string;
  /** Asked for once the answer's headers are in and before the app has them: the app gets the answer when it resolves (presses.ts). */
  hold?: () => Promise<void>;
  /** Resolves once the app has the answer whole, or the call failed. */
  readonly ended: Promise<void>;
}

/** What a document of a watched page keeps of its calls and its timers (`watchCalls`, run in the page), which settle.ts reads. */
export interface Watched {
  /** The calls the document began: `fetch` and `XMLHttpRequest`, any address. */
  begun: number;
  /** Of them, those not answered whole: a fetch until its body has arrived, an XHR until its `loadend`. */
  open: number;
  /** Of the open ones, those the app has no answer of yet: a press asks which they are (presses.ts). An XHR (an upload) is none of them. */
  readonly unanswered: Set<OpenCall>;
  /** The document's timers that are set, each with when it is due (`performance.now()`); an interval with its next time. */
  readonly timers: Map<number, number>;
  /** The idle callbacks that are asked for and not yet run. */
  readonly idle: Set<number>;
  /** A wait of the document's own clock that is no timer of the screen's. */
  readonly wait: (ms: number) => Promise<void>;
}

/**
 * Watches in the page the calls its documents begin and the timers they set, before any script of a document runs: settle.ts reads
 * them (`callsBegun`, `Watched`), and trackRequests the document a call carries (DOCUMENT_HEADER). Counted where a call begins, not
 * from the browser's events: an event of a call the page began may reach the test after the answer of an evaluation the page ran later,
 * a routed call's (page.route) in particular, and Firefox reports a new document's first call before the document's commit.
 */
export async function watchCalls(page: Page): Promise<void> {
  await page.addInitScript((header) => {
    const doc = String(performance.timeOrigin);
    const timers = new Map<number, number>();
    const idle = new Set<number>();
    // The window's timers, typed as the page has them (the test's types are Node's).
    type Arm = (handler: unknown, ms?: number, ...rest: unknown[]) => number;
    type Clear = (id?: number) => void;
    type Idle = (callback: (deadline: unknown) => void, options?: unknown) => number;
    const w = window as unknown as {
      setTimeout: Arm;
      clearTimeout: Clear;
      setInterval: Arm;
      clearInterval: Clear;
      requestIdleCallback?: Idle;
      cancelIdleCallback?: (id: number) => void;
    };
    const setT = w.setTimeout;
    const clearT = w.clearTimeout;
    const setI = w.setInterval;
    const clearI = w.clearInterval;
    const watched = {
      begun: 0,
      open: 0,
      unanswered: new Set<OpenCall>(),
      timers,
      idle,
      wait: (ms: number) => new Promise<void>((done) => setT.call(window, done, ms)),
    };
    (window as unknown as { __renders: typeof watched }).__renders = watched;
    const own = (url: string): boolean => {
      try {
        return new URL(url, location.href).origin === location.origin;
      } catch {
        return false;
      }
    };
    const fetch = window.fetch;
    window.fetch = function (input: RequestInfo | URL, init?: RequestInit) {
      watched.begun++;
      watched.open++;
      let answer: Promise<Response>;
      let end = (): void => undefined;
      const call: OpenCall = { path: '', ended: new Promise<void>((ended) => (end = ended)) };
      try {
        // The window's Request: this file's `Request` is Playwright's, which the test's compiler names in the page's code too.
        const request = new window.Request(input, init);
        (call as { path: string }).path = new URL(request.url).pathname;
        if (own(request.url)) request.headers.set(header, doc);
        answer = fetch.call(window, request);
      } catch (e) {
        watched.open--;
        return Promise.reject(e);
      }
      // Open until its body has arrived: the app reads the body after the answer's headers (Angular's fetch backend).
      const done = (): void => {
        watched.open--;
        end();
      };
      watched.unanswered.add(call);
      const given = answer.finally(async () => {
        await call.hold?.();
        watched.unanswered.delete(call);
      });
      given.then((r) => r.clone().arrayBuffer()).then(done, done);
      return given;
    };
    const urls = new WeakMap<XMLHttpRequest, string>();
    const xhrOpen = XMLHttpRequest.prototype.open as (
      this: XMLHttpRequest,
      ...args: unknown[]
    ) => void;
    XMLHttpRequest.prototype.open = function (this: XMLHttpRequest, ...args: unknown[]) {
      urls.set(this, String(args[1]));
      return xhrOpen.apply(this, args);
    } as typeof XMLHttpRequest.prototype.open;
    const send = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.send = function (...args: Parameters<typeof send>) {
      if (own(urls.get(this) ?? '')) this.setRequestHeader(header, doc);
      watched.begun++;
      watched.open++;
      this.addEventListener('loadend', () => void watched.open--, { once: true });
      try {
        return send.apply(this, args);
      } catch (e) {
        watched.open--;
        throw e;
      }
    };
    // A timer of a function is kept with when it is due; one of a string of code is no timer of the app's.
    w.setTimeout = (handler, ms, ...rest) => {
      if (typeof handler !== 'function') return setT.call(window, handler, ms, ...rest);
      const id = setT.call(
        window,
        (...a: unknown[]) => {
          timers.delete(id);
          handler.apply(window, a);
        },
        ms,
        ...rest,
      );
      timers.set(id, performance.now() + Math.max(0, Number(ms) || 0));
      return id;
    };
    w.setInterval = (handler, ms, ...rest) => {
      if (typeof handler !== 'function') return setI.call(window, handler, ms, ...rest);
      const every = Math.max(0, Number(ms) || 0);
      const id = setI.call(
        window,
        (...a: unknown[]) => {
          if (timers.has(id)) timers.set(id, performance.now() + every);
          handler.apply(window, a);
        },
        ms,
        ...rest,
      );
      timers.set(id, performance.now() + every);
      return id;
    };
    w.clearTimeout = (id) => {
      if (id !== undefined) timers.delete(id);
      clearT.call(window, id);
    };
    w.clearInterval = (id) => {
      if (id !== undefined) timers.delete(id);
      clearI.call(window, id);
    };
    const request = w.requestIdleCallback;
    const cancel = w.cancelIdleCallback;
    if (typeof request === 'function' && typeof cancel === 'function') {
      w.requestIdleCallback = (callback, options) => {
        const id = request.call(
          window,
          (deadline) => {
            idle.delete(id);
            callback(deadline);
          },
          options,
        );
        idle.add(id);
        return id;
      };
      w.cancelIdleCallback = (id) => {
        idle.delete(id);
        cancel.call(window, id);
      };
    }
  }, DOCUMENT_HEADER);
}

/** The calls the page's document began, as watchCalls counts them; undefined for a page that does not watch them. */
export function callsBegun(): number | undefined {
  return (window as unknown as { __renders?: { begun: number } }).__renders?.begun;
}

/**
 * Tracks the calls of the app's API (and a Bastion's data path below its pages, R-UI-230) the page has open. A new document drops
 * the calls of the ones before it when it commits, not when its navigation starts: the old document goes on sending until then (a
 * reload right after another sent the first document's sign-in call after the second navigation had begun), and Chromium cancels
 * what it left open without a "failed" when the server still works on the call, which kept `settle` waiting its 15 s on every
 * later state of the walk. A navigation inside the document (the router's) drops nothing: its view's calls are the screen's.
 *
 * Which document a call is of is not read from the order of the browser's events: Firefox reports a new document's first call before
 * its commit, and the commit dropped it (`requests.spec.ts`, about one run in 300). A watched page's call carries its document's time
 * origin (DOCUMENT_HEADER); at a commit the tracker reads the new document's, and drops the calls of an earlier one, also one reported
 * after the commit. A call that carries none (a page not watched, an image) is dropped at the commit as before.
 */
export function trackRequests(page: Page): void {
  const pending = new Set<Request>();
  open.set(page, pending);
  const other = { open: new Set<Request>(), changes: 0 };
  files.set(page, other);
  const api = (url: string): boolean => /^\/(api|auth|ui\/data)\//.test(new URL(url).pathname);
  const documentOf = (r: Request): number | undefined => {
    const origin = r.headers()[DOCUMENT_HEADER];
    return origin === undefined ? undefined : Number(origin);
  };
  const ended = (r: Request): void => {
    pending.delete(r);
    if (other.open.delete(r)) other.changes++;
  };
  // The navigation of the main frame to a new document that has begun and not yet committed.
  let navigation: Request | null = null;
  // The time origin of the main frame's newest document that the tracker has read.
  let current = 0;
  page.on('request', (r) => {
    if (r.isNavigationRequest() && r.frame() === page.mainFrame()) navigation = r;
    if (!api(r.url())) {
      other.open.add(r);
      other.changes++;
      return;
    }
    const of = documentOf(r);
    if (of !== undefined && of < current) return;
    pending.add(r);
    begun.set(r, Date.now());
    if (r.method() === 'GET') gets.set(page, getsOf(page) + 1);
  });
  page.on('framenavigated', (frame) => {
    if (frame !== page.mainFrame() || navigation === null) return;
    // The new document has committed: an open call that carries no document is the old document's, and so is every other request
    // but the navigation's own.
    const committed = navigation;
    navigation = null;
    for (const r of pending) if (documentOf(r) === undefined) pending.delete(r);
    for (const r of other.open) if (r !== committed) other.open.delete(r);
    gets.set(page, 0);
    void frame
      .evaluate(() => performance.timeOrigin)
      .then(
        (origin) => {
          if (origin <= current) return;
          current = origin;
          for (const r of pending) if ((documentOf(r) ?? origin) < origin) pending.delete(r);
        },
        () => undefined,
      );
  });
  page.on('requestfinished', ended);
  page.on('requestfailed', (r) => {
    ended(r);
    // A navigation that ends without a document (cancelled by the next one, a download) commits nothing.
    if (r === navigation) navigation = null;
  });
  // A redirected request gets its answer and no "finished" of its own.
  page.on('response', (r) => {
    if (r.status() >= 300 && r.status() < 400) ended(r.request());
  });
}
