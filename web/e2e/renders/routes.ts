import { Page, Request, Route } from '@playwright/test';

type Url = Parameters<Page['route']>[0];
type Handler = (route: Route, request: Request) => unknown;

/** One `page.route` of a walk: the handler as the walk wrote it, the one Playwright calls, and the calls still running. */
interface Registration {
  readonly url: Url;
  readonly handler: Handler;
  readonly wrapped: Handler;
  stopped: boolean;
  readonly calls: Set<Promise<unknown>>;
}

/** How long `unroute` waits for a call in flight; one that takes longer is left to Playwright as before. */
const IN_FLIGHT_MS = 15_000;

/** A page's `replaceRoutes`, set by {@link awaitAnswersOnUnroute}. */
const replacers = new WeakMap<Page, (register: () => Promise<void>) => Promise<void>>();

/** Whether the answer a walk's handler gave a request was taken (`route.fulfill`, `route.abort`), and the writes it sent to the server. */
const answered = new WeakMap<Request, Promise<boolean>>();
const fetched = new WeakSet<Request>();

/**
 * Whether a walk's handler answered the write in the browser and never sent it to the server (writes.ts): `route.fulfill` or
 * `route.abort` without a `route.fetch` of the write before. A handler that fetches the server's answer and changes it let the write
 * reach the server; one that reads the stored object instead (`route.fetch({ method: 'GET' })`) did not. An answer given after the
 * request had gone on to the server fails and is none.
 */
export async function answeredInBrowser(request: Request): Promise<boolean> {
  return !fetched.has(request) && ((await answered.get(request)) ?? false);
}

/** The route as the walk's handler sees it, with its answer recorded for {@link answeredInBrowser}. */
function recorded(rt: Route, request: Request): Route {
  const fulfill = rt.fulfill.bind(rt);
  const abort = rt.abort.bind(rt);
  const fetch = rt.fetch.bind(rt);
  const given = (answer: Promise<void>): Promise<void> => {
    answered.set(request, answer.then(() => true, () => false));
    return answer;
  };
  rt.fulfill = (options) => given(fulfill(options));
  rt.abort = (code) => given(abort(code));
  rt.fetch = (options) => {
    if ((options?.method ?? request.method()) !== 'GET') fetched.add(request);
    return fetch(options);
  };
  return rt;
}

/**
 * Makes the page's `unroute` wait for the walk's answers in flight before it takes their handlers away (R-UI-213).
 *
 * A walk changes an answer in the browser with `page.route` and a handler that fetches the real answer and fulfils a changed one,
 * and ends with `page.unroute`. Every view that shows what the server changes reads itself again (`live()` of
 * `web/src/app/core/live-refresh.ts`), so such a read can arrive while the walk ends. Playwright's `unroute` does not wait for a
 * handler that runs: once the page's last route is gone, the server lets the request go on to the network at once, and the
 * handler's `route.fulfill` throws "Route is already handled!" into the test, which stopped `package-version-signature-gate-oci` at its
 * next width (Test and Release 45388064566, 2026-11-24). Here `unroute` marks the handlers it removes, waits for their calls in
 * flight, then removes them; a request that arrives in between is passed on (`route.fallback()`), as it would be after the removal.
 * `unrouteAll` marks every handler and then does what Playwright does with the walk's `behavior`.
 */
export function awaitAnswersOnUnroute(page: Page): void {
  let registrations: Registration[] = [];
  const route = page.route.bind(page);
  const unroute = page.unroute.bind(page);
  const unrouteAll = page.unrouteAll.bind(page);

  page.route = async (url, handler, options) => {
    const calls = new Set<Promise<unknown>>();
    const r: Registration = {
      url,
      handler,
      stopped: false,
      calls,
      wrapped: (rt, request) => {
        if (r.stopped) return rt.fallback();
        const call = Promise.resolve(handler(recorded(rt, request), request));
        calls.add(call);
        const done = (): void => void calls.delete(call);
        call.then(done, done);
        return call;
      },
    };
    registrations.push(r);
    return route(url, r.wrapped, options);
  };

  page.unroute = async (url, handler) => {
    const removed = registrations.filter((r) => sameUrl(r.url, url) && (!handler || r.handler === handler));
    for (const r of removed) r.stopped = true;
    await settled(removed.flatMap((r) => [...r.calls]));
    registrations = registrations.filter((r) => !removed.includes(r));
    if (!handler) return unroute(url);
    for (const r of removed) await unroute(r.url, r.wrapped);
  };

  page.unrouteAll = async (options) => {
    for (const r of registrations) r.stopped = true;
    registrations = [];
    return unrouteAll(options);
  };

  replacers.set(page, async (register) => {
    const old = registrations;
    registrations = [];
    try {
      await register();
    } catch (e) {
      registrations = [...old, ...registrations];
      throw e;
    }
    for (const r of old) r.stopped = true;
    await settled(old.flatMap((r) => [...r.calls]));
    for (const r of old) await unroute(r.url, r.wrapped).catch(() => undefined);
  });
}

/**
 * Puts the routes `register` adds in the place of every route the walk holds, with no moment between in which the page has none.
 *
 * `unrouteAll` followed by new routes leaves a gap of a few milliseconds per route added: a view that reads itself again (`live()`,
 * every 3 s while something on it runs) can send its read inside it, and the read goes on to the server, which asks the remote's real
 * upstream (the nightly's part 1 of 6, run 49678236850: `repository-npm-remote-upstream` asked registry.npmjs.org for
 * `gitlab-ai-provider`). Here the new routes are added first, which Playwright asks before the older ones; then the older ones are
 * stopped, their calls in flight are waited for, and they are removed. Without {@link awaitAnswersOnUnroute} the page is a plain one:
 * its routes are removed first, as before.
 */
export async function replaceRoutes(page: Page, register: () => Promise<void>): Promise<void> {
  const replace = replacers.get(page);
  if (replace) return replace(register);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await register();
}

/**
 * Ends a walk whose last state shows what an upstream answered: the page leaves the screen before its routes are removed, so no read of
 * the screen's own goes to the server, and through it to the upstream, between the walk's end and the next width's load.
 *
 * The page asks nothing any more before it leaves: Firefox offers a request that begins while its page goes to no route, neither the
 * page's nor its context's, and it goes on to the server.
 */
export async function leaveRoutes(page: Page): Promise<void> {
  await page.evaluate(() => {
    window.fetch = () => new Promise<Response>(() => undefined);
    XMLHttpRequest.prototype.send = () => undefined;
  });
  await page.goto('about:blank');
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * Ends a screen of the render run: `judge` answers its failures while the routes a walk left for the whole screen still answer, and only
 * then are they removed. A view reads itself again until its page is gone (a running job's progress every 2 s, `live()`), and judging a
 * screen can take as long as that: with the routes gone first, such a read went on to the server, which knows nothing a walk made up, and
 * its 404 failed a screen that is right. The page of a screen without a failure is left before its routes go ({@link leaveRoutes}), so
 * nothing of it reaches the server afterwards either; a failed one stays as it stood, which Playwright keeps as the failure's evidence.
 * Either way the calls of a handler still at work are dropped: their error would fall outside every test and fail the run.
 */
export async function endScreen(page: Page, judge: () => Promise<string[]>): Promise<string[]> {
  const failed = await judge();
  if (failed.length > 0) await page.unrouteAll({ behavior: 'ignoreErrors' });
  else await leaveRoutes(page);
  return failed;
}

/** Playwright's own test of two route patterns (`urlMatchesEqual`): a regular expression by its source and flags, else the same value. */
function sameUrl(a: Url, b: Url): boolean {
  if (a instanceof RegExp && b instanceof RegExp) return a.source === b.source && a.flags === b.flags;
  return a === b;
}

/** The calls a walk holds open on purpose, to picture a load (R-UI-217): `settle` of the render run does not wait for them. */
const held = new WeakSet<Request>();

/** Whether a call is held open by a walk. */
export function isHeld(request: Request): boolean {
  return held.has(request);
}

/**
 * Holds every call of `url` (of `method`, GET by default) open until the returned function releases them: the screen as it loads, with
 * its spinner and its sentence. A released call goes on to the walk's earlier routes or the server (`route.fallback()`), or is answered
 * by `answer` where the server must not see it (a switch whose act would change the server), and the handler is removed. The run's
 * `settle` leaves held calls out of the calls it waits for, so the picture is taken while they are open.
 */
export async function holdCalls(
  page: Page,
  url: Url,
  method = 'GET',
  answer: (route: Route) => Promise<unknown> = (route) => route.fallback(),
): Promise<() => Promise<void>> {
  const waiting: Route[] = [];
  const handler = (route: Route): unknown => {
    if (route.request().method() !== method) return route.fallback();
    held.add(route.request());
    waiting.push(route);
    return undefined;
  };
  await page.route(url, handler);
  return async () => {
    for (const r of waiting.splice(0)) await answer(r).catch(() => undefined);
    await page.unroute(url, handler);
  };
}

/** Resolves when every call has ended, however it ended, or after `IN_FLIGHT_MS`. */
async function settled(calls: Promise<unknown>[]): Promise<void> {
  if (calls.length === 0) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([Promise.allSettled(calls), new Promise<void>((resolve) => (timer = setTimeout(resolve, IN_FLIGHT_MS)))]);
  clearTimeout(timer);
}
