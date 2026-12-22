import { BrowserContext, Page } from '@playwright/test';
import { expect, test } from './fixture-page';
import { watchPresses } from './presses';

// The check `press-moved` (presses.ts, Q-UI-2584) on a page of its own: **Fold** opens a room of 200 px at the end of a transition of
// 1 s, which moves **Next** down: until then a release lands where its press did, however late a loaded machine sends it. The colour of
// **Next** fades on hover, which moves nothing. A press is made by the mouse at a point, as Playwright makes a click's.
const page0 = `<!doctype html><html><body style="margin:0;font:16px sans-serif">
  <button id="fold" style="display:block;block-size:32px">Fold</button>
  <div id="room" style="block-size:0;transition:block-size 1s steps(1, end)"></div>
  <button id="next" style="display:block;block-size:32px;inline-size:120px;transition:background-color 300ms linear">Next</button>
  <script>
    document.getElementById('fold').addEventListener('click', () => { document.getElementById('room').style.blockSize = '200px'; });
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
  // The fold begins in the page, so the press comes within its second on a loaded machine too.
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
