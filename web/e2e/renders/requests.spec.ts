import { EventEmitter } from 'node:events';
import { createServer, IncomingMessage, Server, ServerResponse } from 'node:http';
import { AddressInfo, Socket } from 'node:net';
import { BrowserContext, Page, Route } from '@playwright/test';
import { expect, test } from './fixture-page';
import { DOCUMENT_HEADER, callsBegun, openCalls, trackRequests, watchCalls } from './requests';
import { problem } from './answer';
import { egressDenied } from './egress';
import { awaitAnswersOnUnroute, endScreen, holdCalls, isHeld, replaceRoutes } from './routes';
import { resizeAndSettle, settle, settleAct, settleLoad, settlePictures } from './settle';

/**
 * The calls `settle` of the render run waits for (requests.ts), and what a screen's load (`settleLoad`), a resize (`resizeAndSettle`)
 * and a walk's act (`settleAct`) wait for, on pages of a server of this file: no stack, no seed, a second. The server never answers a call of `/api/hold`, as a
 * server still at work on a call does when its document goes, answers `/api/fast` at once and `/api/slow` after 200 ms, and holds a call of
 * `/api/late` until the case lets it go (`answerLate`), so that the call is open at the check however late a starved machine comes to it.
 * Each case follows the requests and navigations of a page of its own (`context.newPage()`), not the worker's page of the checks
 * (fixture-page.ts).
 */

let server: Server;
let base = '';
const sockets = new Set<Socket>();
/** The answers of `/api/late` the server holds. */
const late: ServerResponse[] = [];

/**
 * How many looks `settle` takes at a held call before it is answered: each takes 100 ms at least, so a `settle` that did not wait for the
 * call would have ended its quiet of 400 ms before.
 */
const LATE_LOOKS = 8;

/**
 * Lets the calls of `/api/late` go once `settle` has waited for them: at its look after LATE_LOOKS with a call held. A wait that ends by
 * its frames takes no such look, and the call stays open.
 */
function answerLate(page: Page): void {
  late.length = 0;
  let looks = 0;
  const wait = page.waitForTimeout.bind(page);
  page.waitForTimeout = (ms) => {
    if (late.length > 0 && ++looks > LATE_LOOKS) for (const res of late.splice(0)) res.writeHead(200, { 'content-type': 'text/plain' }).end('call-answer');
    return wait(ms);
  };
}

/**
 * A page whose document goes on sending calls that never end, one every 80 ms, four at most: a browser keeps six connections to a
 * server, and a fifth and sixth open call would hold the next document's navigation in its queue.
 */
const sending = `<!doctype html><title>one</title><script>
  let n = 0;
  const id = setInterval(() => {
    fetch('/api/hold?' + n).catch(() => undefined);
    if (++n === 4) clearInterval(id);
  }, 80);
</script>`;

/** A page that sends one call that never ends and then moves inside the document, as the router does. */
const routed = `<!doctype html><title>routed</title><script>
  fetch('/api/hold?routed').catch(() => undefined);
  history.pushState({}, '', '/routed/view');
</script>`;

/** A page whose first paint stands 1.2 s after its load, as the app's does while its first navigation loads the screen's code. */
const booting = `<!doctype html><title>boot</title><div class="quader-boot">Loading Quader.</div><script>
  setTimeout(() => document.querySelector('.quader-boot').remove(), 1200);
</script>`;

/**
 * A page whose resize begins a call answered at once, whose answer begins another 150 ms later, answered after 200 ms: the first may
 * be over before the resize's frames are, the second begins after them.
 */
const resizing = `<!doctype html><title>resizing</title><script>
  addEventListener('resize', () => {
    fetch('/api/fast').then((r) => r.text()).then(() => setTimeout(() => {
      fetch('/api/slow').then((r) => r.text()).then(() => { window.answered = true; });
    }, 150));
  }, { once: true });
</script>`;

/**
 * A page whose resize starts a fade of 300 ms two frames after its event, as a panel a layout observer slides in does, and whose end
 * begins a call answered after 200 ms: the document stands still while it fades. The fade starts after the resize has returned, as the
 * resize's event itself did on a loaded runner (CI run 49768271967).
 */
const fading = `<!doctype html><title>fading</title>
<style>.fade { animation: fade 300ms linear; } @keyframes fade { from { opacity: 0; } to { opacity: 1; } }</style>
<body><div id="panel">panel</div><script>
  addEventListener('resize', () => {
    panel.addEventListener('animationend', () => fetch('/api/slow').then((r) => r.text()).then(() => { window.answered = true; }));
    requestAnimationFrame(() => requestAnimationFrame(() => { panel.className = 'fade'; }));
  }, { once: true });
</script></body>`;

/** A page whose resize changes its document in eight frames in a row, as a list that fits its columns to the window does. */
const fitting = `<!doctype html><title>fitting</title><body><script>
  addEventListener('resize', () => {
    let n = 0;
    const step = () => {
      const p = document.createElement('p');
      p.className = 'step';
      p.textContent = String(++n);
      document.body.append(p);
      if (n < 8) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  }, { once: true });
</script></body>`;

/**
 * The pages of a walk's acts: a click on `#act` (a fill of `#q` on the search) does what the page's name says, and the answer of a
 * call lands in `#out`. A call the case waits for is held until `settle` has waited for it (`/api/late`, `answerLate`): when a loaded
 * machine's frames delay the act's first look past the moment the call begins, it is still open then. A call answered before the look
 * leaves the act waiting for the frames, with the answer shown, not as `settle` does.
 */
const acts: Record<string, string> = {
  // Changes the document in eight frames in a row and begins no call.
  none: `const n = { v: 0 }; act.onclick = () => { const step = () => { const p = document.createElement('p'); p.className = 'step';
    p.textContent = String(++n.v); document.body.append(p); if (n.v < 8) requestAnimationFrame(step); }; requestAnimationFrame(step); };`,
  // Begins a call answered at once.
  answered: `act.onclick = () => fetch('/api/fast').then((r) => r.text()).then((t) => (out.textContent = t));`,
  // Begins a call: it is open when the act's wait begins.
  open: `act.onclick = () => fetch('/api/late').then((r) => r.text()).then((t) => (out.textContent = t));`,
  // A search that asks 300 ms after the last key, as the app's searches do.
  search: `let t; q.oninput = () => { clearTimeout(t); t = setTimeout(() => fetch('/api/late').then((r) => r.text())
    .then((x) => (out.textContent = x)), 300); };`,
  // Reads in the sixth idle moment from now, frames after the act (a deferred view's prefetch waits for one); a browser without idle
  // callbacks runs it after timers.
  idle: `const later = window.requestIdleCallback ?? setTimeout; const read = (n) => later(() => n > 0 ? read(n - 1)
    : fetch('/api/late').then((r) => r.text()).then((x) => (out.textContent = x))); act.onclick = () => read(5);`,
  // Shows its answer and starts a poll whose first read is 5 s away.
  poll: `act.onclick = () => { out.textContent = 'shown'; setInterval(() => fetch('/api/fast'), 5000); };`,
  // Opens a dialog that loads once its animation of 300 ms has ended.
  dialog: `act.onclick = () => { const d = document.createElement('div'); d.className = 'dialog'; d.textContent = 'dialog';
    d.addEventListener('animationend', () => fetch('/api/late').then((r) => r.text()).then((x) => (out.textContent = x)));
    document.body.append(d); };`,
  // Loads a module that arrives after 300 ms and begins its call once it has arrived, as a view the router loads lazily does.
  module: `act.onclick = () => import('/module.js?call=late&t=' + Date.now());`,
};

const actPage = (script: string): string => `<!doctype html><title>act</title>
<style>.dialog { animation: in 300ms linear; } @keyframes in { from { opacity: 0; } to { opacity: 1; } }</style>
<link rel="icon" href="data:,"><body><button id="act">Act</button><input id="q"><p id="out"></p><script>${script}</script></body>`;

/** The pages of a screen's load: the script runs as the document loads, and the answer of a call lands in `#out`. */
const loads: Record<string, string> = {
  // Begins a call answered after 200 ms: it is open when the load's wait begins.
  slow: `fetch('/api/slow').then((r) => r.text()).then((t) => (out.textContent = t));`,
  // Begins a call whose answer begins another 150 ms later, as a screen reads what its first answer names.
  chained: `fetch('/api/fast').then((r) => r.text()).then(() => setTimeout(() => fetch('/api/slow').then((r) => r.text())
    .then((t) => (out.textContent = t)), 150));`,
  // Begins twenty calls, each 100 ms after the answer before it: one look of settle in 100 ms finds few of them open.
  twenty: `const next = (n) => fetch('/api/fast').then((r) => r.text()).then(() => { out.textContent = String(n);
    if (n < 20) setTimeout(() => next(n + 1), 100); }); next(1);`,
  // Begins five calls and starves the page's thread twice for 700 ms, 300 ms after an answer, when a look of settle has seen its call
  // begin (a loaded runner starves the browser so): after the second answer, while the timer of the third call waits, which then runs
  // 600 ms late; after the third answer, before the page sets the timer of the fourth call, due 250 ms after the page is free again.
  starved: `const busy = () => { const end = performance.now() + 700; while (performance.now() < end); };
    const next = (n) => fetch('/api/fast').then((r) => r.text()).then(() => { out.textContent = String(n);
      if (n === 2) { setTimeout(() => next(3), 400); setTimeout(busy, 300); }
      if (n === 3) setTimeout(() => { busy(); setTimeout(() => next(4), 250); }, 300);
      if (n === 1 || n === 4) setTimeout(() => next(n + 1), 250); }); next(1);`,
  // Loads its view's module, which arrives after 300 ms and begins its call, as the app's first navigation does.
  module: `import('/module.js?' + Date.now());`,
  // Fades in for 1 s, longer than settle's quiet of 400 ms, and begins a call answered after 200 ms once the fade has ended.
  fade: `const d = document.createElement('div'); d.className = 'fade'; d.textContent = 'fading';
    d.addEventListener('animationend', () => fetch('/api/slow').then((r) => r.text()).then((t) => (out.textContent = t)));
    document.body.append(d);`,
};

const loadPage = (script: string): string => `<!doctype html><title>load</title>
<style>.fade { animation: fade 1s linear; } @keyframes fade { from { opacity: 0; } to { opacity: 1; } }</style>
<link rel="icon" href="data:,"><body><p id="out"></p><script>${script}</script></body>`;

function serve(req: IncomingMessage, res: ServerResponse): void {
  const path = new URL(req.url ?? '/', base).pathname;
  if (path === '/api/hold') return; // never answered
  if (path === '/api/fast') return void res.writeHead(200, { 'content-type': 'text/plain' }).end('call-answer');
  if (path === '/api/slow') return void setTimeout(() => res.writeHead(200, { 'content-type': 'text/plain' }).end('call-answer'), 200);
  if (path === '/api/late') return void late.push(res); // answered by answerLate
  const html = (body: string): void => {
    res.writeHead(200, { 'content-type': 'text/html' });
    res.end(body);
  };
  if (path === '/one') return html(sending);
  // The next document answers late: the one before it sends meanwhile, after this navigation has begun.
  if (path === '/two') return void setTimeout(() => html('<!doctype html><title>two</title>'), 300);
  if (path === '/routed') return html(routed);
  if (path === '/boot') return html(booting);
  if (path === '/resizing') return html(resizing);
  if (path === '/fitting') return html(fitting);
  if (path === '/fading') return html(fading);
  if (path === '/quiet') return html('<!doctype html><title>quiet</title>');
  const act = path.startsWith('/act/') ? acts[path.slice(5)] : undefined;
  if (act) return html(actPage(act));
  const load = path.startsWith('/load/') ? loads[path.slice(6)] : undefined;
  if (load) return html(loadPage(load));
  if (path === '/module.js') {
    // The call of the act's module is `/api/late`, a load's is `/api/fast`.
    const call = new URL(req.url ?? '/', base).searchParams.get('call') === 'late' ? '/api/late' : '/api/fast';
    const module = `fetch('${call}').then((r) => r.text()).then((t) => (document.querySelector('#out').textContent = t));`;
    return void setTimeout(() => res.writeHead(200, { 'content-type': 'text/javascript' }).end(module), 300);
  }
  res.writeHead(404).end();
}

test.beforeAll(async () => {
  server = createServer(serve);
  server.on('connection', (s) => {
    sockets.add(s);
    s.on('close', () => sockets.delete(s));
  });
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
  for (const s of sockets) s.destroy();
  await new Promise((done) => server.close(done));
});

test('a new document drops the calls its predecessor left open, also those sent after its navigation began', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await page.goto(`${base}/one`);
  await expect.poll(() => openCalls(page).size).toBeGreaterThan(0);
  // The old document sends on while the new one is on its way (Chromium and Firefox do; WebKit stops its timers when the
  // navigation begins): the calls a tracker that dropped them when the navigation began kept open.
  await page.goto(`${base}/two`);
  expect([...openCalls(page)].map((r) => r.url())).toEqual([]);
});

// The render run watches its pages' calls, and a call carries its document: Firefox reported the new document's first call before the
// document's commit, and a tracker that dropped every open call at the commit dropped it (about one run in 300 under load).
test('a navigation inside the document keeps the calls open: they are its view', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.goto(`${base}/routed`);
  await expect(page).toHaveURL(`${base}/routed/view`);
  await expect.poll(() => [...openCalls(page)].map((r) => new URL(r.url()).search)).toEqual(['?routed']);
});

test("settle waits until the first paint is gone: the screen's code loads without a call of the API", async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await page.goto(`${base}/boot`);
  await settle(page);
  expect(await page.locator('.quader-boot').count()).toBe(0);
});

// A resize waits as settle does when it began a call, even one answered before its frames ended: the answer may begin the next call
// later (the render run grows the window to the page's length, resizeAndSettle).
test('a resize that begins a call waits for it and for the calls its answer begins', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.goto(`${base}/resizing`);
  await settle(page);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('calls');
  expect(await page.evaluate(() => (window as unknown as { answered?: boolean }).answered)).toBe(true);
  expect(openCalls(page).size).toBe(0);
});

// The resize's event reaches the page by the browser's own time, not within a count of frames: on a loaded machine three still frames are
// over before it comes. Here it comes 300 ms late.
test('a resize whose event comes late waits for the event and the call it begins', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.addInitScript(() =>
    addEventListener('resize', (e) => {
      if (!e.isTrusted) return;
      e.stopImmediatePropagation();
      setTimeout(() => dispatchEvent(new Event('resize')), 300);
    }),
  );
  await page.goto(`${base}/resizing`);
  await settle(page);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('calls');
  expect(await page.evaluate(() => (window as unknown as { answered?: boolean }).answered)).toBe(true);
  expect(openCalls(page).size).toBe(0);
});

// A resize that begins no call waits for the frames in which the document changes, and not for 400 ms of quiet.
test('a resize that begins no call waits until the document stands still', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.goto(`${base}/fitting`);
  await settle(page);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('frames');
  expect(await page.locator('.step').count()).toBe(8);
});

// A fade the resize starts ends before the still frames begin, so the call its end begins is waited for.
test('a resize waits for the fade it starts and for the call its end begins', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.goto(`${base}/fading`);
  await settle(page);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('calls');
  expect(await page.evaluate(() => (window as unknown as { answered?: boolean }).answered)).toBe(true);
});

// A resize waits as settle does while a call it did not begin is open.
test('a resize waits for a call that was open before it', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.goto(`${base}/quiet`);
  await settle(page);
  answerLate(page);
  await page.evaluate(() => {
    void fetch('/api/late')
      .then((r) => r.text())
      .then(() => ((window as unknown as { answered?: boolean }).answered = true));
  });
  await expect.poll(() => openCalls(page).size).toBe(1);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('calls');
  expect(await page.evaluate(() => (window as unknown as { answered?: boolean }).answered)).toBe(true);
});

/** A page of a browser that reports what the case says in the order the case says (the order Firefox's events may take). */
class EventPage extends EventEmitter {
  origin = 1;
  readonly frame = { evaluate: async (): Promise<number> => this.origin };
  mainFrame(): unknown {
    return this.frame;
  }
  /** A request of the app's API, of the document with the time origin `doc` (none: a page that does not watch its calls). */
  call(name: string, doc?: number, navigation = false): void {
    this.emit('request', {
      url: () => `http://quader.test${navigation ? '' : '/api'}/${name}`,
      method: () => 'GET',
      headers: () => (doc === undefined ? {} : { [DOCUMENT_HEADER]: String(doc) }),
      isNavigationRequest: () => navigation,
      frame: () => this.frame,
    });
  }
}

// The order of Firefox's events, held without a browser: the next document's first call before its commit, the old document's last
// one after it.
test("a call is the document's that began it, whichever the order of the browser's events", async () => {
  const fake = new EventPage();
  const page = fake as unknown as Page;
  trackRequests(page);
  fake.call('old', 1);
  fake.call('untagged');
  fake.call('two', undefined, true);
  fake.origin = 2;
  fake.call('new', 2);
  fake.emit('framenavigated', fake.frame);
  const open = (): string[] => [...openCalls(page)].map((r) => new URL(r.url()).pathname);
  await expect.poll(open).toEqual(['/api/new']);
  fake.call('old-late', 1);
  expect(open()).toEqual(['/api/new']);
});

/** A page of its own on the act page `name`, tracked and watched as the render run does, and standing still: its load begins no call. */
async function actOn(context: BrowserContext, name: string): Promise<Page> {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  await page.goto(`${base}/act/${name}`);
  await settleAct(page);
  answerLate(page);
  return page;
}

// An act that begins no call waits for the frames in which the document changes, and not for 400 ms of quiet.
test('an act that begins no call waits until the document stands still', async ({ context }) => {
  const page = await actOn(context, 'none');
  const before = await page.evaluate(callsBegun);
  await page.click('#act');
  expect(await settleAct(page)).toBe('frames');
  expect(await page.locator('.step').count()).toBe(8);
  expect(await page.evaluate(callsBegun)).toBe(before);
});

// An act whose calls have all answered, which the walk awaited, waits for the frames: nothing is left that begins a call.
test('an act whose calls have all answered waits until the document stands still', async ({ context }) => {
  const page = await actOn(context, 'answered');
  await page.click('#act');
  await expect(page.locator('#out')).toHaveText('call-answer');
  await expect.poll(() => openCalls(page).size).toBe(0);
  expect(await settleAct(page)).toBe('frames');
});

test('an act whose call is still open waits for its answer', async ({ context }) => {
  const page = await actOn(context, 'open');
  await page.click('#act');
  expect(await settleAct(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

// A timer due within the quiet settle waits for may begin a call: it is run out, and its call waited for.
test('a search that asks after a pause waits for the call the pause ends in', async ({ context }) => {
  const page = await actOn(context, 'search');
  await page.fill('#q', 'quader');
  expect(await settleAct(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

test('an act that reads in an idle moment waits for the call it begins', async ({ context }) => {
  const page = await actOn(context, 'idle');
  await page.click('#act');
  expect(await settleAct(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

// A poll due later than the quiet settle waits for is not waited for, as settle does not wait for it.
test('an act that starts a poll does not wait for its first read seconds away', async ({ context }) => {
  const page = await actOn(context, 'poll');
  const before = await page.evaluate(callsBegun);
  await page.click('#act');
  expect(await settleAct(page)).toBe('frames');
  await expect(page.locator('#out')).toHaveText('shown', { timeout: 1 });
  expect(await page.evaluate(callsBegun)).toBe(before);
});

// What the end of an animation begins is the act's: the document stands still while a dialog fades in, and loads once it stands.
test('a dialog that loads once its animation has ended is waited for', async ({ context }) => {
  const page = await actOn(context, 'dialog');
  await page.click('#act');
  expect(await settleAct(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

// A view the router loads lazily begins its calls once its module has arrived, and the document stands still meanwhile.
test('an act that loads a module waits for it and for the call it begins', async ({ context }) => {
  const page = await actOn(context, 'module');
  await page.click('#act');
  expect(await settleAct(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

/** A page of its own, tracked and watched as the render run does. */
async function watchedPage(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  trackRequests(page);
  await watchCalls(page);
  return page;
}

// A load waits for its calls, as settle does, and then for the frames, not for 400 ms of quiet.
test('a load waits for its calls and then until the document stands still', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/slow`);
  expect(await settleLoad(page)).toBe('frames');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

// A call that begins while the load waits for the frames is waited for, as settle waits for one that begins in its quiet.
test('a load waits for the call its answer begins after a pause', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/chained`);
  expect(await settleLoad(page)).toBe('frames');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

test("a load waits for its view's module and the call the module begins", async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/module`);
  expect(await settleLoad(page)).toBe('frames');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

test('a load waits until the first paint is gone', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/boot`);
  expect(await settleLoad(page)).toBe('frames');
  expect(await page.locator('.quader-boot').count()).toBe(0);
});

// Five rounds at most: a load whose calls keep coming waits as settle does. A round ends when the next call begins, after the
// answer before it is shown; on a busy runner a call begins and is answered while the load is between two rounds, and the round
// after it spans two calls. A chain of eight ended within five rounds then, and the load stood still for its frames (3 of 90 runs
// beside other tests): twenty end within five only when a round spans four on average.
test('a load whose calls keep coming waits as settle does', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/twenty`);
  expect(await settleLoad(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('20', { timeout: 1 });
});

// settle looks every 100 ms, and a call answered at once is open at neither of two looks: it counts the calls the page began as well,
// so a chain of calls 100 ms apart is waited for to its end (a chain of eight stood still for settle after the sixth).
test('settle waits for every call of a chain, also one answered between two of its looks', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/twenty`);
  await settle(page);
  await expect(page.locator('#out')).toHaveText('20', { timeout: 1 });
});

// A timer a chain sets between two calls is due within settle's quiet, but a starved page runs it late: the look that waited for the
// page found no call begun and none open, and the quiet had passed by the test's clock. A timer due within SOON_MS holds the quiet's
// end (CI run 50170593259 in Firefox: 15 of 20 calls of the chain above had run).
test('settle waits for a timer of a chain that a starved page runs late', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/starved`);
  await settle(page);
  await expect(page.locator('#out')).toHaveText('5', { timeout: 1 });
});

// A fade of 1 s outlasts settle's quiet of 400 ms: it ends before the quiet begins, so the call its end begins falls into the quiet
// and is waited for. Asked for only after the quiet, the fade's end came after it and the call was still open.
test('settle waits for a running animation before its quiet, and for the call its end begins', async ({ context }) => {
  const page = await watchedPage(context);
  await page.goto(`${base}/load/fade`);
  await settle(page);
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

// A call a walk holds open to picture a load is not waited for (holdCalls of routes.ts): the load waits as settle does, which leaves
// it out, and not the 15 s a call may take.
test('a load does not wait for a call the walk holds', async ({ context }) => {
  const page = await watchedPage(context);
  const release = await holdCalls(page, '**/api/slow');
  await page.goto(`${base}/load/slow`);
  const t0 = Date.now();
  expect(await settleLoad(page)).toBe('calls');
  expect(Date.now() - t0).toBeLessThan(5_000);
  expect([...openCalls(page)].some((r) => isHeld(r))).toBe(true);
  await release();
});

// A picture below the window's first screen that loads lazily was missing in a pass's picture of a documentation page: the window grew to
// the page's length and the screenshot was taken before the picture had come.
test.describe('the pictures of a page', () => {
  const PICTURE = '<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>';
  /** A page with a lazy picture far below the window, one of the other scheme that is not shown, and the pictures of `more`. */
  async function pictured(context: BrowserContext, more: string, low: (route: Route) => Promise<void>): Promise<{ page: Page; asked: string[] }> {
    const page = await context.newPage();
    const asked: string[] = [];
    await page.route('http://pictures.test/**', (route) => {
      const { pathname } = new URL(route.request().url());
      if (pathname !== '/') asked.push(pathname);
      if (pathname === '/low.svg') return low(route);
      if (pathname === '/gone.svg') return route.fulfill({ status: 404 });
      // answer-untyped: the test's own page of HTML, no call of the API.
      return route.fulfill({
        contentType: 'text/html',
        body: `<!doctype html><title>pictures</title><div style="block-size: 20000px"></div>
          <img id="low" src="/low.svg" alt="" width="8" height="8" loading="lazy" decoding="async"><img src="/dark.svg" alt="" loading="lazy" hidden>${more}`,
      });
    });
    await page.goto('http://pictures.test/');
    return { page, asked };
  }

  test('the pictures stand only once a lazy one below the window has come, and one that is not shown is not asked for', async ({ context }) => {
    let release = (): void => undefined;
    const held = new Promise<void>((done) => (release = done));
    // answer-untyped: a picture, no call of the API.
    const { page, asked } = await pictured(context, '', (route) => held.then(() => route.fulfill({ contentType: 'image/svg+xml', body: PICTURE })));
    let ended = false;
    const wait = settlePictures(page).then((missing) => ((ended = true), missing));
    await expect.poll(() => asked).toEqual(['/low.svg']);
    // A round trip to the page, whose wait began before it.
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(done)));
    expect(ended, 'the wait ended while the picture was held').toBe(false);
    release();
    expect(await wait).toEqual([]);
    expect(await page.locator('#low').evaluate((e) => (e as HTMLImageElement).naturalWidth)).toBe(8);
    expect(await page.evaluate(() => scrollY)).toBe(0);
    expect(asked).toEqual(['/low.svg']);
    await page.close();
  });

  test('a picture that fails, and one that does not come in time, are named by their address', async ({ context }) => {
    let release = (): void => undefined;
    const held = new Promise<void>((done) => (release = done));
    const { page } = await pictured(context, '<img src="/gone.svg?v=1" alt="">', (route) => held.then(() => route.abort()));
    expect(await settlePictures(page, 200)).toEqual(['the picture /low.svg had not come after 0.2 s', 'the picture /gone.svg?v=1 did not load']);
    release();
    await page.close();
  });
});

test('a load on a page that does not watch its calls waits as settle does', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await page.goto(`${base}/load/slow`);
  expect(await settleLoad(page)).toBe('calls');
  await expect(page.locator('#out')).toHaveText('call-answer', { timeout: 1 });
});

// A walk that changes its answers in the browser puts the new ones in place of the old ones with no moment between (replaceRoutes of
// routes.ts, Q-UI-2176): a read of the npm remote's tab inside such a moment went on to the server, which asked registry.npmjs.org
// (the nightly's part 1 of 6, run 49678236850). Here the context's route stands for the server, and the page reads while the walk adds
// its routes: the read the view's refresh would send in that moment.
test('R-UI-213 answers replaced in the browser leave no moment in which a read of the page goes on to the server', async ({ context }) => {
  const page = await context.newPage();
  awaitAnswersOnUnroute(page);
  const url = 'http://poll.test/api/poll';
  // answer-untyped: plain text of the test's own, no call of the API.
  const text = (r: Route, body: string): Promise<void> => r.fulfill({ body });
  // The document and the server are the context's: nothing leaves the browser.
  // answer-untyped: the test's own page of HTML, no call of the API.
  await context.route('http://poll.test/', (r) => r.fulfill({ contentType: 'text/html', body: '<!doctype html><title>poll</title>' }));
  await context.route(url, (r) => text(r, 'server'));
  await page.goto('http://poll.test/');
  const read = (): Promise<string> => page.evaluate((u) => fetch(u).then((r) => r.text()), url);
  const seen: string[] = [];
  const walk = (n: number) => async (): Promise<void> => {
    seen.push(await read());
    await page.route(url, (r) => text(r, `walk-${n}`));
    seen.push(await read());
  };
  await page.route(url, (r) => text(r, 'walk-0'));
  await replaceRoutes(page, walk(1));
  seen.push(await read());
  expect(seen).toEqual(['walk-0', 'walk-1', 'walk-1']);
  // The way the walks took before: every route removed, then the new ones added. The read in between reaches the server.
  seen.length = 0;
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await walk(2)();
  expect(seen).toEqual(['server', 'walk-2']);
  await page.close();
});

// The end of a screen (endScreen of routes.ts) whose view polls what a walk made up, as a running job's progress does: no read of it may
// reach the server, which answers it 404, while the screen is judged, or after it from a screen that is left. The handler of the last case
// is still at work when its screen ends.
for (const [name, failures, delay] of [
  ['a screen without a failure is left', [], 0],
  ['a failed screen stays as it stood', ['a failure'], 0],
  ['a handler still at work is dropped', [], 300],
] as const) {
  test(`R-UI-213 a view that polls a walk's answer asks the server nothing while its screen is judged: ${name}`, async ({ context }) => {
    const page = await context.newPage();
    awaitAnswersOnUnroute(page);
    let read = 0;
    let reached = 0;
    const count = (req: IncomingMessage): void => void (req.url === '/api/job' && reached++);
    server.on('request', count);
    await page.route(`${base}/api/job`, async (r) => {
      read++;
      await new Promise((resolve) => setTimeout(resolve, delay));
      // answer-untyped: plain text of the test's own, no call of the API.
      await r.fulfill({ body: 'running' });
    });
    await page.goto(`${base}/quiet`);
    await page.evaluate(() => void setInterval(() => void fetch('/api/job').catch(() => undefined), 20));
    await expect.poll(() => read).toBeGreaterThan(2);
    const judged = await endScreen(page, async () => {
      const before = read + reached;
      await expect.poll(() => read + reached).toBeGreaterThan(before + 2);
      return [...failures, ...(reached > 0 ? ['a read reached the server'] : [])];
    });
    expect(judged).toEqual(failures);
    expect(page.url()).toBe(failures.length > 0 ? `${base}/quiet` : 'about:blank');
    if (failures.length === 0) {
      expect(reached).toBe(0);
      // The page's next load and its calls reach the server again.
      await page.goto(`${base}/quiet`);
      expect(await page.evaluate(() => fetch('/api/fast').then((r) => r.ok))).toBe(true);
    }
    server.off('request', count);
    await page.close();
  });
}

test('a call the server passed on to a host outside this machine fails its screen, though the screen expects a 502 of it', async ({ context }) => {
  const page = await context.newPage();
  // The server's 502 as quader words it: the code says why.
  const refuse = (r: Route, code: string, detail: string) => problem(r, { type: `/api/v1/problems/${code}`, title: 'Upstream failed', status: 502, code, detail });
  // The document and the server are the context's: nothing leaves the browser.
  // answer-untyped: the test's own page of HTML, no call of the API.
  await context.route('http://egress.test/', (r) => r.fulfill({ contentType: 'text/html', body: '<!doctype html><title>egress</title>' }));
  await context.route('http://egress.test/api/v1/package?name=lodash', (r) =>
    refuse(r, 'egress_denied', 'The address of registry.npmjs.org is refused by the egress address policy.'),
  );
  await context.route('http://egress.test/api/v1/package?name=react', (r) => refuse(r, 'upstream_error', 'The upstream answered Internal Server Error (500).'));
  await page.goto('http://egress.test/');
  const answer = async (name: string) => {
    const [response] = await Promise.all([
      page.waitForResponse((r) => r.url().endsWith(`name=${name}`)),
      page.evaluate((n) => fetch(`/api/v1/package?name=${n}`).then((r) => r.text()), name),
    ]);
    return egressDenied(response);
  };
  expect(await answer('lodash')).toBe(
    'GET /api/v1/package?name=lodash answered 502 egress_denied (The address of registry.npmjs.org is refused by the egress address policy.): ' +
      'no walk answered it in the browser, and the server asked a host outside this machine',
  );
  // Another 502 is the screen's to expect, as an upstream's failure the walk answers to render its state.
  expect(await answer('react')).toBeNull();
  await page.close();
});
