import { createServer, IncomingMessage, Server, ServerResponse } from 'node:http';
import { AddressInfo } from 'node:net';
import { amendAs } from './answer';
import { expect, test } from './fixture-page';
import { awaitAnswersOnUnroute } from './routes';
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

test('R-UI-047 a write the server carries out fails the screen; one answered in the browser, a refusal, a read and a check do not', async ({ context }) => {
  const page = await context.newPage();
  awaitAnswersOnUnroute(page);
  const writes = watchWrites(page, base);
  await page.goto(`${base}/`);
  await page.route(`${base}/api/v1/answered`, (route) => route.fulfill({ status: 201, contentType: 'application/json', body: '{}' }));
  await page.route(`${base}/api/v1/amended`, (route) => amendAs<object>(route, {}));
  await page.evaluate(async () => {
    const send = (path: string, method: string): Promise<string> => fetch(path, { method }).then((r) => r.text());
    await send('/api/v1/answered', 'POST');
    await send('/api/v1/stored', 'POST');
    await send('/api/v1/refused', 'PATCH');
    await send('/api/v1/authz/check', 'POST');
    await send('/api/v1/amended', 'PUT');
    await send('/api/v1/read', 'GET');
  });
  await context.request.delete(`${base}/api/v1/by-the-walk`);
  await context.request.get(`${base}/api/v1/by-the-walk`);
  expect(writes().map((line) => line.slice(0, line.indexOf(' reached'))).sort()).toEqual(['DELETE /api/v1/by-the-walk', 'POST /api/v1/stored', 'PUT /api/v1/amended']);
  await page.close();
});
