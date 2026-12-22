import { BrowserContext, Page } from '@playwright/test';
import { expect, test } from './fixture-page';
import { watchPresses } from './presses';
import { watchCalls } from './requests';

// The check `press-moved` (presses.ts, Q-UI-2584) on a page of its own: **Fold** opens a room of 200 px, which moves **Next** down; its
// colour fades on hover, which moves nothing. The fold runs for a minute without a step and ends with the first release, so no timing of
// the machine decides whether a press came while it ran: a fold of 1 s was missed in 7 of 20 runs in Firefox. A press is made by the
// mouse at a point, as Playwright makes a click's.
const page0 = `<!doctype html><html><body style="margin:0;font:16px sans-serif">
  <button id="fold" style="display:block;block-size:32px">Fold</button>
  <div id="room" style="block-size:0;transition:block-size 60s steps(1, end)"></div>
  <button id="next" style="display:block;block-size:32px;inline-size:120px;transition:background-color 300ms linear">Next</button>
  <script>
    document.getElementById('fold').addEventListener('click', () => { document.getElementById('room').style.blockSize = '200px'; });
    addEventListener('pointerup', () => document.getElementById('room').getAnimations().forEach((a) => a.finish()));
    document.getElementById('next').addEventListener('pointerenter', (e) => { e.target.style.backgroundColor = 'gold'; });
  </script>
</body></html>`;

async function open(context: BrowserContext): Promise<{ page: Page; presses: Awaited<ReturnType<typeof watchPresses>> }> {
  const page = await context.newPage();
  const presses = await watchPresses(page, () => 1024);
  // answer-untyped: the fixture's page, no answer of the API
  await page.route('https://fixture.test/', (route) => route.fulfill({ contentType: 'text/html', body: page0 }));
  await page.goto('https://fixture.test/');
  return { page, presses };
}

test('a click pressed while a fold moves its target is found: once the fold ended, the point pressed lies outside it', async ({ context }) => {
  const { page, presses } = await open(context);
  const next = (await page.locator('#next').boundingBox())!;
  await page.evaluate(() => document.getElementById('fold')!.click());
  await page.mouse.click(next.x + 10, next.y + 10);
  const found = await presses();
  expect(found.map((f) => `${f.check} ${f.what} ${f.text} ${f.width}`)).toEqual(['press-moved button Next 1024']);
  expect(found[0]!.detail).toMatch(/^pressed while div \(height\) moved: once it ended, the point pressed lay \d+ px outside it, where a late release lands$/);
});

test('a release that lands beside its press is found', async ({ context }) => {
  const { page, presses } = await open(context);
  const next = (await page.locator('#next').boundingBox())!;
  await page.mouse.move(next.x + 10, next.y + 10);
  await page.mouse.down();
  await page.evaluate(() => {
    const room = document.getElementById('room')!;
    room.style.transition = 'none';
    room.style.blockSize = '200px';
  });
  await page.mouse.up();
  const found = await presses();
  expect(found.map((f) => f.detail)).toEqual([expect.stringMatching(/^released \d+ ms after its press \d+ px outside it, on div$/)]);
});

test('a click pressed while only its colour changes passes', async ({ context }) => {
  const { page, presses } = await open(context);
  const next = (await page.locator('#next').boundingBox())!;
  await page.mouse.move(next.x + 10, next.y + 10);
  await page.mouse.click(next.x + 10, next.y + 10);
  expect(await presses()).toEqual([]);
});

// The calls' half (Q-UI-2612): the page asks for `/rows` as it loads and puts what comes above **Next**; the test answers the call when
// it says so, after the press, so no timing of the machine decides what was open.
const page1 = `<!doctype html><html><body style="margin:0;font:16px sans-serif">
  <div id="rows"></div>
  <button id="next" style="display:block;block-size:32px;inline-size:120px">Next</button>
  <script>
    window.shown = fetch('/rows').then((r) => r.text()).then((t) => { document.getElementById('rows').innerHTML = t; });
  </script>
</body></html>`;

/** The page with its call open, and the function that answers it with `rows` and waits until the page shows them. */
async function openCall(context: BrowserContext, rows: string) {
  const page = await context.newPage();
  await watchCalls(page);
  const presses = await watchPresses(page, () => 1024);
  let release = (): void => undefined;
  const released = new Promise<void>((done) => (release = done));
  // answer-untyped: the fixture's page and its rows, no answers of the API
  await page.route('https://fixture.test/', (route) => route.fulfill({ contentType: 'text/html', body: page1 }));
  const asked = page.waitForRequest('https://fixture.test/rows');
  // answer-untyped: the fixture's rows, no answer of the API
  await page.route('https://fixture.test/rows', (route) => released.then(() => route.fulfill({ contentType: 'text/html', body: rows })));
  await page.goto('https://fixture.test/');
  await asked;
  const answer = async (): Promise<void> => {
    release();
    await page.evaluate(() => (window as unknown as { shown: Promise<void> }).shown);
  };
  return { page, presses, answer, release };
}
const ROWS = '<div style="block-size:200px">rows</div>';

test('a click pressed while a load is open that then moves its target is found, with the call that moved it', async ({ context }) => {
  const { page, presses, answer } = await openCall(context, ROWS);
  await page.mouse.click(10, 10);
  await answer();
  const found = await presses();
  expect(found.map((f) => `${f.check} ${f.what} ${f.text} ${f.detail}`)).toEqual([
    'press-moved button Next pressed while /rows was not answered: its answer moved it, and the point pressed lay 190 px outside it, where a late release lands',
  ]);
});

test('a click whose load moves nothing passes, also where the click moves its own control and the answer comes before its release', async ({ context }) => {
  const { page, presses, release } = await openCall(context, '');
  await page.evaluate(() => document.getElementById('next')!.addEventListener('click', (e) => { (e.target as HTMLElement).style.marginBlockStart = '200px'; }));
  const answered = page.waitForResponse('https://fixture.test/rows');
  await page.mouse.move(10, 10);
  await page.mouse.down();
  release();
  await answered;
  await page.mouse.up();
  await page.evaluate(() => (window as unknown as { shown: Promise<void> }).shown);
  expect(await presses()).toEqual([]);
});

test('the answer of a call the click itself began is not judged: Load more goes down with its rows', async ({ context }) => {
  const { page, presses, answer } = await openCall(context, '');
  await answer();
  await page.evaluate((rows) => {
    document.getElementById('next')!.addEventListener('click', () => {
      // The page shows a second answer of the same call, which the test has let through.
      (window as unknown as { shown: Promise<void> }).shown = fetch('/rows').then(() => { document.getElementById('rows')!.innerHTML = rows; });
    });
  }, ROWS);
  await page.mouse.click(10, 10);
  await page.evaluate(() => (window as unknown as { shown: Promise<void> }).shown);
  expect(await presses()).toEqual([]);
});
