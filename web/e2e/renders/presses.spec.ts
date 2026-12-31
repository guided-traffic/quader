import { BrowserContext, Page } from '@playwright/test';
import { expect, test } from './fixture-page';
import { holdFolds, watchPresses } from './presses';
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

// The check `load-moved` (Q-UI-8321): what a page animates before the first act in it. Each animation runs for a minute, so no timing of the
// machine decides whether it still runs when it is looked at; one of a millisecond is over by then and is found all the same.
const page2 = (body: string): string => `<!doctype html><html><head><style>
  @keyframes grow { from { inline-size: 0 } }
  @keyframes fade { from { opacity: 0 } }
  @keyframes slide { from { transform: translateX(100px) } }
  @keyframes settle { to { block-size: 40px } }
  @keyframes turn { to { inline-size: 40px } }
  aside, p { inline-size: 200px; block-size: 32px; margin: 0; overflow: hidden }
</style></head><body style="margin:0;display:flex">${body}<button id="next">Next</button></body></html>`;
const SIDE = '<aside class="side" style="animation: grow 60s steps(1, end)">Side</aside>';

/** The page once the animations of its load have named their start: its frames after the load, two for an engine that names them a frame late. */
async function openLoad(context: BrowserContext, body: string): Promise<{ page: Page; presses: Awaited<ReturnType<typeof watchPresses>> }> {
  const page = await context.newPage();
  const presses = await watchPresses(page, () => 1024);
  // answer-untyped: the fixture's page, no answer of the API
  await page.route('https://fixture.test/', (route) => route.fulfill({ contentType: 'text/html', body: page2(body) }));
  await page.goto('https://fixture.test/');
  await started(page);
  return { page, presses };
}
/** A marker's own animation, begun now, has named its start: so have those that began before it. */
const started = (page: Page): Promise<void> =>
  page.evaluate(
    () =>
      new Promise<void>((done) => {
        const marker = document.createElement('i');
        marker.addEventListener('animationstart', () => done());
        marker.style.animation = 'fade 60s';
        document.body.append(marker);
      }),
  );

test('a side bar that grows when the page loads is found, also where its animation was over before it was looked at', async ({ context }) => {
  const { presses } = await openLoad(context, `${SIDE}<aside class="short" style="animation: grow 1ms">Short</aside>`);
  const found = await presses();
  expect(found.map((f) => `${f.check} ${f.what} ${f.text} ${f.width}`)).toEqual(['load-moved aside.side Side 1024', 'load-moved aside.short Short 1024']);
  for (const f of found) expect(f.detail).toMatch(/^animates (inline-size|width) when the page loads, before any act: what stands beside it moves under a press$/);
});

test('a section that an answer opens after its first render is found; one drawn open at once passes', async ({ context }) => {
  const section = (name: string, transition: string): string =>
    `<section class="${name}" style="display:grid;grid-template-rows:0fr;transition:${transition}"><div style="min-block-size:0;overflow:clip">Room</div></section>`;
  const { page, presses } = await openLoad(context, section('slides', 'grid-template-rows 60s') + section('stands', 'none'));
  await page.evaluate(() => {
    for (const s of Array.from(document.querySelectorAll('section'))) s.style.gridTemplateRows = '1fr';
  });
  // A transition names its start a frame after the style changed.
  const found = async (): Promise<string[]> => (await presses()).map((f) => `${f.check} ${f.what} ${f.detail.split(' when ')[0]}`);
  await expect.poll(found).toEqual(['load-moved section.slides animates grid-template-rows']);
});

test('a side bar that grows when it is opened by a press passes', async ({ context }) => {
  const { page, presses } = await openLoad(context, '');
  await page.evaluate((side) => document.getElementById('next')!.addEventListener('click', (e) => (e.target as Element).insertAdjacentHTML('beforebegin', side)), SIDE);
  await page.mouse.click(5, 5);
  await expect(page.locator('aside')).toBeAttached();
  await started(page);
  expect(await presses()).toEqual([]);
});

test('a load that fades, moves an element alone, settles in no time or turns without an end passes', async ({ context }) => {
  const { presses } = await openLoad(
    context,
    '<p style="animation: fade 60s">fades</p><p style="animation: slide 60s">slides</p><p style="animation: settle 0s 1ms forwards">settles</p><p style="animation: turn 60s infinite">turns</p>',
  );
  expect(await presses()).toEqual([]);
});

test('a side bar that folds because the window was made narrower passes: a resize is an act', async ({ context }) => {
  const { page, presses } = await openLoad(
    context,
    '<style>#fold { transition: inline-size 60s steps(1, end) } @media (max-width: 800px) { #fold { inline-size: 0 } }</style><aside id="fold">Side</aside>',
  );
  await page.setViewportSize({ width: 600, height: 700 });
  await expect.poll(() => page.evaluate(() => document.getElementById('fold')!.getAnimations().length)).toBe(1);
  await started(page);
  expect(await presses()).toEqual([]);
});

// The held folds and the check `toggle-moved` (`make ui-renders` with UI_RENDERS_HOLD_FOLDS=1), pressed as Playwright presses: **Fold** opens a
// room of 200 px above **Next** with the app's tokens. Held, the room stands still for the first second of two, so a loaded machine presses
// inside it too.
const page3 = (row: string): string => `<!doctype html><html><head><style>
  :root { --quader-motion-duration: 200ms; --quader-motion-easing: linear }
  body { margin: 0; font: 16px sans-serif }
  button { block-size: 32px; inline-size: 120px }
  .room { block-size: 0; overflow: clip; transition: block-size var(--quader-motion-duration) var(--quader-motion-easing) }
  div:has(> [aria-expanded='true']) > .room { block-size: 200px }
</style></head><body><div style="${row}">
  <button id="fold" style="display:block" aria-expanded="false" aria-controls="room">Fold</button><div id="room" class="room">Room</div>
</div><button id="next">Next</button>
<script>document.getElementById('fold').addEventListener('click', (e) => e.target.setAttribute('aria-expanded', String(e.target.getAttribute('aria-expanded') !== 'true')));</script>
</body></html>`;

/** The page with its row laid out as `row` says, its folds held for the first half of `motion` and its toggles judged. */
async function openFold(context: BrowserContext, row: string, motion?: string): Promise<{ page: Page; presses: Awaited<ReturnType<typeof watchPresses>> }> {
  const page = await context.newPage();
  await holdFolds(page, motion);
  const presses = await watchPresses(page, () => 1024, false, true);
  // answer-untyped: the fixture's page, no answer of the API
  await page.route('https://fixture.test/', (route) => route.fulfill({ contentType: 'text/html', body: page3(row) }));
  await page.goto('https://fixture.test/');
  return { page, presses };
}

test('a fold that is held stands still for the first half of its motion, and a click below it then is found', async ({ context }) => {
  const { page, presses } = await openFold(context, '', '2s');
  await page.locator('#fold').click();
  const heights = await page.evaluate(() => {
    const room = document.getElementById('room')!;
    const motion = room.getAnimations()[0]!;
    return [0, 500, 1000, 1500, 0].map((ms) => {
      motion.currentTime = ms;
      return Math.round(room.getBoundingClientRect().height);
    });
  });
  expect(heights).toEqual([0, 0, 0, 100, 0]);
  await page.locator('#next').click();
  expect((await presses()).map((f) => `${f.check} ${f.what}`)).toEqual(['press-moved button']);
});

test('a toggle its own region pushes down is found, one that stands still or that follows its region passes', async ({ context }) => {
  for (const [row, found] of [['display:flex;align-items:center', ['toggle-moved div > button Fold']], ['display:flex;align-items:start', []]] as const) {
    const { page, presses } = await openFold(context, row);
    await page.locator('#fold').click();
    expect((await presses()).map((f) => `${f.check} ${f.what} ${f.text}`), row).toEqual(found);
  }
  // **Show less** under the text it opened (R-UI-275) follows the text by design.
  const { page, presses } = await openFold(context, '');
  await page.evaluate(() => document.getElementById('room')!.after(document.getElementById('fold')!));
  await page.locator('#fold').click();
  expect(await presses(), 'a toggle after its region').toEqual([]);
});
