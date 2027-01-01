import { spawn } from 'node:child_process';
import { readFileSync, readdirSync } from 'node:fs';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { join } from 'node:path';
import { inflateRawSync } from 'node:zlib';
import { expect, test } from './fixture-page';

/**
 * What a run of the browser journeys leaves for the job's upload (trail.ts, redact.ts): the fixture journeys of ../artifacts run with
 * the journeys' own configuration against a small server, fail where a password, a token or a session is near, and every byte of what
 * they left is searched for them. Once, in Chromium: the journeys run in no other engine.
 */

const made = (label: string): string => `${label}${Date.now().toString(36)}X7`;
const MAC = `h8-I9_${'j0K-'.repeat(8)}${Date.now()}`;
/** Assembled here, so that no file of the repository holds the form of a token. */
const SECRETS = {
  password: made('pw-Breakglass-'),
  alice: made('pw-Alice-'),
  bob: made('pw-Bob-'),
  adminToken: ['qdr', 'sat', `${'a1B2'.repeat(10)}${Date.now()}`].join('_'),
  shownToken: ['qdr', 'pat', `${'c3D4'.repeat(10)}${Date.now()}`].join('_'),
  /** The Hub's spelling of a token, and a registry token, whose last part signs the first. */
  hubToken: `${['hf', 'qdr'].join('_')}pat${'e5F6'.repeat(10)}${Date.now()}`,
  registryToken: ['qdr', 'rgt', `${'Mz-o_g7'.repeat(8)}.${MAC}`].join('_'),
  registryTokenSignature: MAC,
  session: made('session-value-'),
  logoutHint: ['eyJhbGciOiJub25lIn0', Buffer.from(JSON.stringify({ sid: made('sid') })).toString('base64url'), 'c2ln'].join('.'),
};

const LOGIN = `<!doctype html><title>Sign in</title><form class="local"><label>Username <input name="u"></label><label>Password <input name="p" type="password"></label>
<button type="submit">Sign in</button></form><script>document.querySelector('form').addEventListener('submit', async (e) => { e.preventDefault();
const r = await fetch('/auth/local/login', { method: 'POST', body: document.querySelector('[name=p]').value }); if (r.ok) location.href = '/ui/en/home?state=kept-out'; });</script>`;
const HOME = `<!doctype html><title>Home</title><h1>Home</h1><span class="user-name">admin</span><button id="list">Load the list</button>
<button id="token">Create token</button><button id="menu">User menu</button><div id="out"></div><script>
list.onclick = () => fetch('/api/v1/list?filter=kept-out'); menu.onclick = () => { out.innerHTML = '<a role="menuitem" href="/auth/logout">Sign out</a>'; };
token.onclick = async () => { out.innerHTML = '<input id="secret-value" readonly>'; document.querySelector('#secret-value').value = await (await fetch('/api/v1/tokens')).text(); };</script>`;

/** The app, as far as the sign-ins of support.ts need it. */
const app = createServer((req, res) => {
  const path = new URL(req.url!, 'http://x').pathname;
  const html = { 'content-type': 'text/html', 'x-quader-replica': 'web-7' };
  if (path === '/auth/local/login') res.writeHead(200, { 'set-cookie': `quader_session=${SECRETS.session}; HttpOnly; Path=/`, 'x-quader-replica': 'web-7' }).end('{}');
  else if (path === '/auth/logout') res.writeHead(302, { location: `/idp/logout?id_token_hint=${SECRETS.logoutHint}` }).end();
  else if (path === '/api/v1/tokens') res.end([SECRETS.shownToken, SECRETS.hubToken, SECRETS.registryToken].join(' '));
  else if (path.startsWith('/api/')) res.writeHead(200, { 'x-quader-replica': 'web-9' }).end('{}');
  else if (path === '/ui/en/login') res.writeHead(200, html).end(LOGIN);
  else res.writeHead(200, html).end(path === '/ui/en/home' ? HOME : '<!doctype html><title>Signed out</title><h1>Signed out</h1>');
});

/** The files of a ZIP by their name (the traces and the HTML report's data). */
function unzip(zip: Buffer): Map<string, Buffer> {
  const files = new Map<string, Buffer>();
  const end = zip.lastIndexOf(Buffer.from('PK\x05\x06', 'latin1'));
  let at = zip.readUInt32LE(end + 16);
  for (let n = zip.readUInt16LE(end + 10); n > 0; n--) {
    const [method, size, name, extra, comment, local] = [zip.readUInt16LE(at + 10), zip.readUInt32LE(at + 20), zip.readUInt16LE(at + 28), zip.readUInt16LE(at + 30), zip.readUInt16LE(at + 32), zip.readUInt32LE(at + 42)];
    const data = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
    const packed = zip.subarray(data, data + size);
    files.set(zip.toString('utf8', at + 46, at + 46 + name), method === 0 ? packed : inflateRawSync(packed));
    at += 46 + name + extra + comment;
  }
  return files;
}

/** A file of journeys in the JSON report, with the time each of them began. */
interface RanFile {
  file: string;
  specs: { tests: { results: { startTime: string }[] }[] }[];
}

/** Every file below `dir`, and every file in a ZIP or in the report's page, by a name that says where it is. */
function everything(dir: string): Map<string, Buffer> {
  const found = new Map<string, Buffer>();
  const add = (name: string, body: Buffer): void => {
    found.set(name, body);
    if (name.endsWith('.zip')) for (const [inner, b] of unzip(body)) add(`${name}!${inner}`, b);
    const data = name.endsWith('index.html') ? /data:application\/zip;base64,([A-Za-z0-9+/=]+)/.exec(body.toString())?.[1] : undefined;
    if (data) add(`${name}!data.zip`, Buffer.from(data, 'base64'));
  };
  for (const e of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (e.isFile()) add(join(e.parentPath, e.name).slice(dir.length + 1), readFileSync(join(e.parentPath, e.name)));
  }
  return found;
}

test('R-UI-047 a failed journey leaves its trace, its picture and its requests, and nothing it leaves holds a password, a token or a session', async ({ browserName }) => {
  test.skip(browserName !== 'chromium', 'the journeys run in Chromium');
  await new Promise<void>((done) => app.listen(0, '127.0.0.1', done));
  const dir = test.info().outputPath('run');
  const port = (app.address() as AddressInfo).port;
  // The run is one of its own: what this test's runner set for its workers is not handed on.
  const env = Object.fromEntries(Object.entries(process.env).filter(([name]) => !/^(TEST_|PLAYWRIGHT_|PW_|PWTEST|QUADER_|JEST_|FORCE_COLOR|NODE_OPTIONS)/.test(name) || name === 'PLAYWRIGHT_BROWSERS_PATH'));
  let said = '';
  const code = await new Promise<number | null>((done, fail) => {
    const run = spawn(process.execPath, [join('node_modules', '@playwright', 'test', 'cli.js'), 'test', '-c', join('e2e', 'playwright.artifacts.config.ts')], {
      cwd: join(__dirname, '..', '..'),
      env: {
        ...env,
        QUADER_ARTIFACTS_DIR: dir,
        QUADER_ARTIFACTS_NO_ANSWER: 'http://127.0.0.1:1/api/v1/projects',
        QUADER_E2E_EDGE_URL: `http://127.0.0.1:${port}`,
        QUADER_E2E_ALICE_PASSWORD: SECRETS.alice,
        QUADER_E2E_BOB_PASSWORD: SECRETS.bob,
        QUADER_E2E_BREAKGLASS_PASSWORD: SECRETS.password,
        QUADER_E2E_ADMIN_TOKEN: SECRETS.adminToken,
        PLAYWRIGHT_JSON_OUTPUT_NAME: join(dir, 'report.json'),
      },
    });
    run.stdout.on('data', (d) => (said += d));
    run.stderr.on('data', (d) => (said += d));
    run.on('error', fail);
    run.on('close', done);
  });
  app.close();
  app.closeAllConnections();
  expect(code, said).toBe(1);
  expect(said).toContain('1 passed');
  expect(said).toContain('7 failed');

  const left = everything(dir);
  left.set('what the run printed', Buffer.from(said));
  const holds = Object.entries(SECRETS).flatMap(([secret, value]) => [...left].filter(([, body]) => body.includes(value)).map(([file]) => `${secret}: ${file}`));
  expect(holds).toEqual([]);

  // What a cause is found by is there: of a journey that failed, and only of one.
  const results = (journey: string) => [...left.keys()].filter((f) => f.startsWith(`results/`) && f.split('/')[1]!.includes(journey) && !f.includes('!'));
  const names = (journey: string) => results(journey).map((f) => f.split('/').slice(2).join('/')).sort();
  expect(names('signed-in')).toEqual(['error-context.md', 'requests.txt', 'test-failed-1.png', 'trace-1.zip']);
  expect(names('api')).toEqual(['error-context.md', 'requests.txt', 'test-failed-1.png', 'trace-1.zip']);
  expect(names('signed-out')).toEqual(['error-context.md', 'requests.txt', 'test-failed-1.png', 'trace-1.zip']);
  expect(names('refused')).toEqual(['error-context.md', 'requests.txt', 'test-failed-1.png']);
  expect(names('typed')).toEqual(['error-context.md', 'requests.txt', 'test-failed-1.png']);
  expect(names('two-people')).toEqual(['error-context.md', 'requests.txt', 'test-failed-1.png', 'test-failed-2.png', 'trace-1.zip', 'trace-2.zip']);
  expect(names('token')).toEqual(['error-context.md', 'requests.txt', 'trace-1.zip']);
  expect(names('passes')).toEqual([]);

  // The journeys run file by file in the order of the files' names, the one with the token in its place: a later one reads what the earlier did.
  const report = JSON.parse(left.get('report.json')!.toString()) as { suites: RanFile[] };
  const order = report.suites.map((f) => ({ file: f.file, at: Math.min(...f.specs.flatMap((s) => s.tests.flatMap((t) => t.results.map((r) => Date.parse(r.startTime))))) }));
  expect(order.sort((a, b) => a.at - b.at).map((f) => f.file)).toEqual(['01-journeys.spec.ts', '02-token.spec.ts', '03-passes.spec.ts']);

  const trace = [...left].filter(([f]) => f.includes('signed-in') && f.includes('trace-1.zip!'));
  expect(trace.filter(([f]) => /\.(jpeg|png|webp)$/.test(f)).length, 'pictures in the trace').toBeGreaterThan(0);
  expect(trace.some(([, body]) => body.includes('Load the list')), 'the page’s outline and the actions in the trace').toBe(true);
  const requests = left.get(results('signed-in').find((f) => f.endsWith('requests.txt'))!)!.toString();
  expect(requests).toMatch(/Z {2}POST {2}\/auth\/local\/login {2}200 {2}\d+ ms {2}web-7\n/);
  expect(requests).toMatch(/Z {2}GET {2}\/api\/v1\/list {2}200 {2}\d+ ms {2}web-9\n/);
  expect(requests).not.toContain('kept-out');
});
