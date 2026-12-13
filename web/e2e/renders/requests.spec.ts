import { createServer, IncomingMessage, Server, ServerResponse } from 'node:http';
import { AddressInfo, Socket } from 'node:net';
import { expect, test } from './fixture-page';
import { countCalls, openCalls, trackRequests } from './requests';
import { resizeAndSettle, settle } from './settle';

/**
 * The calls `settle` of the render run waits for (requests.ts), and what a resize waits for (`resizeAndSettle`), on pages of a server
 * of this file: no stack, no seed, a second. The server never answers a call of `/api/hold`, as a server still at work on a call does
 * when its document goes, answers `/api/fast` at once and `/api/slow` after 200 ms. Each case follows
 * the requests and navigations of a page of its own (`context.newPage()`), not the worker's page of the checks (fixture-page.ts).
 */

let server: Server;
let base = '';
const sockets = new Set<Socket>();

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

function serve(req: IncomingMessage, res: ServerResponse): void {
  const path = new URL(req.url ?? '/', base).pathname;
  if (path === '/api/hold') return; // never answered
  if (path === '/api/fast') return void res.writeHead(200, { 'content-type': 'text/plain' }).end('done');
  if (path === '/api/slow') return void setTimeout(() => res.writeHead(200, { 'content-type': 'text/plain' }).end('done'), 200);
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
  if (path === '/quiet') return html('<!doctype html><title>quiet</title>');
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

test('a navigation inside the document keeps the calls open: they are its view', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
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
  await countCalls(page);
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
  await countCalls(page);
  await page.goto(`${base}/fitting`);
  await settle(page);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('frames');
  expect(await page.locator('.step').count()).toBe(8);
});

// A resize waits as settle does while a call it did not begin is open.
test('a resize waits for a call that was open before it', async ({ context }) => {
  const page = await context.newPage();
  trackRequests(page);
  await countCalls(page);
  await page.goto(`${base}/quiet`);
  await settle(page);
  await page.evaluate(() => {
    void fetch('/api/slow')
      .then((r) => r.text())
      .then(() => ((window as unknown as { answered?: boolean }).answered = true));
  });
  await expect.poll(() => openCalls(page).size).toBe(1);
  const { width, height } = page.viewportSize() ?? { width: 1280, height: 720 };
  expect(await resizeAndSettle(page, { width, height: height + 200 })).toBe('calls');
  expect(await page.evaluate(() => (window as unknown as { answered?: boolean }).answered)).toBe(true);
});
