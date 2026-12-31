import { createServer, IncomingMessage, Server, ServerResponse } from 'node:http';
import { AddressInfo } from 'node:net';
import { amendAs, answerAs } from './answer';
import { expect, test } from './fixture-page';
import { awaitAnswersOnUnroute, holdCalls } from './routes';
import { watchWrites } from './writes';

/*
 * The check of writes.ts on its own fixture (`make ui-layout-test`, no stack): which writes of a page and of its walk count as carried out
 * by the server, the renders' rule that the seed is their one writer (docs/developer/web-ui.md#renders-of-every-screen).
 */

let server: Server;
let base = '';

/** Every write is stored (201) but `/api/v1/refused` (409); `/` is an empty page to send from. */
function serve(req: IncomingMessage, res: ServerResponse): void {
  if (req.url === '/') {
    res.writeHead(200, { 'Content-Type': 'text/html' }).end('<!doctype html><title>writes</title>');
    return;
  }
  res.writeHead(req.url === '/api/v1/refused' ? 409 : req.method === 'GET' ? 200 : 201, { 'Content-Type': 'application/json' }).end('{}');
}

test.beforeAll(async () => {
  server = createServer(serve);
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
  await new Promise<void>((done) => server.close(() => done()));
});

const linesOf = (reached: readonly string[]): string[] => reached.map((line) => line.slice(0, line.indexOf(' reached'))).sort();

test('R-UI-047 a write the server carries out fails the screen; one answered in the browser, a refusal, a read, a check and a dry run do not', async ({ context }) => {
  const page = await context.newPage();
  awaitAnswersOnUnroute(page);
  const writes = watchWrites(page, [base]);
  await page.goto(`${base}/`);
  await page.route(`${base}/api/v1/answered`, (route) => answerAs<object>(route, {}, { status: 201 }));
  await page.route(`${base}/api/v1/amended`, (route) => amendAs<object>(route, {}));
  await page.route(`${base}/api/v1/answered-from-a-read`, async (route) => route.fulfill({ response: await route.fetch({ method: 'GET', postData: undefined }) }));
  await page.evaluate(async () => {
    const send = (path: string, method: string, body?: object): Promise<string> => fetch(path, { method, body: body && JSON.stringify(body) }).then((r) => r.text());
    await send('/api/v1/answered', 'POST');
    await send('/api/v1/answered-from-a-read', 'PUT');
    await send('/api/v1/stored', 'POST');
    await send('/api/v1/refused', 'PATCH');
    await send('/api/v1/authz/check', 'POST');
    await send('/api/v1/content/copy', 'POST', { dryRun: true });
    await send('/api/v1/amended', 'PUT');
    await send('/api/v1/read', 'GET');
  });
  expect(linesOf(await writes())).toEqual(['POST /api/v1/stored', 'PUT /api/v1/amended']);
  await page.evaluate(() => fetch('/api/v1/content/copy', { method: 'POST', body: '{"dryRun":false}' }));
  await context.request.delete(`${base}/api/v1/by-the-walk`);
  await context.request.get(`${base}/api/v1/by-the-walk`);
  expect(linesOf(await writes())).toEqual(['DELETE /api/v1/by-the-walk', 'POST /api/v1/content/copy', 'POST /api/v1/stored', 'PUT /api/v1/amended']);
  await page.close();
});

test('R-UI-047 a write open at the end of the screen counts by its answer, and one a walk held goes to the server once its routes are removed', async ({ context }) => {
  const page = await context.newPage();
  awaitAnswersOnUnroute(page);
  const writes = watchWrites(page, [base]);
  await page.goto(`${base}/`);
  await page.route(`${base}/api/v1/answered-late`, async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 50));
    await answerAs<object>(route, {}, { status: 201 });
  });
  await holdCalls(page, `${base}/api/v1/held`, 'POST');
  const send = async (...paths: string[]): Promise<void> => {
    const sent = Promise.all(paths.map((path) => page.waitForRequest(`${base}/api/v1/${path}`)));
    await page.evaluate((all) => all.forEach((path) => void fetch(`/api/v1/${path}`, { method: 'POST' })), paths);
    await sent;
  };
  await send('answered-late', 'last');
  expect(linesOf(await writes())).toEqual(['POST /api/v1/last']);
  await send('held');
  // As a walk that removes its routes itself; the render run judges a screen before it does (endScreen of routes.ts).
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  expect(linesOf(await writes())).toEqual(['POST /api/v1/held', 'POST /api/v1/last']);
  await page.close();
});
