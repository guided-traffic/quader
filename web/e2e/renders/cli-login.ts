import { APIRequestContext, Page, Route, expect, request } from '@playwright/test';
import { Schema, amend, answer, problem } from './answer';
import { cachedSources, mainProject } from './seed';

/**
 * The approval pages of the command-line login (R-UI-004, R-AUTH-034, R-AUTH-036): every state of `/cli-login/{publicId}` and `/device`.
 * The logins are started at the server, without the browser's session, as npm and a script start them: npm's start on the seed's
 * `npm-internal` and the device grant's authorization. The pending pages are the server's; the warnings, the decided states, the answers
 * that need a recent sign-in, a wrong code and the limit of wrong codes are answered in the browser, so the walk decides nothing at the
 * server and spends none of the person's five wrong codes, and it runs the same at every width. Controls are found by their place, never
 * by their words: the German pass walks it.
 */

const REQUEST_ID = '4b1e7c9a2f6d40e8b3a5c7d9e1f20a64';
const isRecord = (url: URL): boolean => /^\/api\/v1\/auth\/cli-logins\/[^/]+$/.test(url.pathname);
const isApprove = (url: URL): boolean => /^\/api\/v1\/auth\/cli-logins\/[^/]+\/approve$/.test(url.pathname);
const isDeny = (url: URL): boolean => /^\/api\/v1\/auth\/cli-logins\/[^/]+\/deny$/.test(url.pathname);
const isVerify = (url: URL): boolean => url.pathname === '/api/v1/auth/device/verify';
const isWhoami = (url: URL): boolean => url.pathname === '/api/v1/auth/whoami';

/** The answers of the app's API that the walks give or meet on purpose, for `expected` of the screens. */
export const cliLoginExpected = [
  { match: /^GET \/api\/v1\/auth\/cli-logins\/expired-or-never-started answered 404$/, why: 'the login of an address that never started one' },
  { match: /^POST \/api\/v1\/auth\/cli-logins\/[^/]+\/approve answered 401$/, why: 'the recent sign-in the walk answers in the browser' },
  { match: /^POST \/api\/v1\/auth\/device\/verify answered (404|429)$/, why: 'a wrong code and the limit of wrong codes, answered in the browser' },
];

/** Answers the call with a problem document as the server writes one. */
function refuse(route: Route, status: number, title: string, code: string, detail: string, headers: Record<string, string> = {}): Promise<void> {
  return problem(route, { type: 'about:blank', title, status, code, detail, requestId: REQUEST_ID }, { headers: { 'X-Request-Id': REQUEST_ID, ...headers } });
}

/** A request context without the browser's session, as a terminal has none: npm's start and the device grant's authorization. */
async function terminal(page: Page, userAgent: string): Promise<APIRequestContext> {
  // No cookie of the browser's session: the configuration's `storageState` would otherwise go with it, and a POST with a session cookie
  // and no CSRF header is refused.
  return request.newContext({
    baseURL: new URL(page.url()).origin,
    ignoreHTTPSErrors: true,
    storageState: { cookies: [], origins: [] },
    extraHTTPHeaders: { 'User-Agent': userAgent },
  });
}

/** Starts npm's web login on the seed's npm repository, or at another name, and answers the public ID of its `loginUrl`. */
async function startNpmLogin(page: Page, key = 'npm-internal'): Promise<string> {
  const npm = await terminal(page, 'npm/10.9.2 node/v22.12.0 darwin arm64 workspaces/false');
  const res = await npm.post(`/api/npm/${mainProject}/${key}/-/v1/login`);
  expect(res.status(), await res.text()).toBe(200);
  const { loginUrl } = (await res.json()) as { loginUrl: string };
  await npm.dispose();
  return loginUrl.slice(loginUrl.lastIndexOf('/') + 1);
}

/** Starts a device grant of a release script that asks for a self-rotating token, and answers its user code. */
async function startDeviceLogin(page: Page): Promise<string> {
  const tool = await terminal(page, 'curl/8.11.1');
  const res = await tool.post('/api/v1/auth/device/authorize', { form: { client_id: 'release-script', self_rotatable: 'true' } });
  expect(res.status(), await res.text()).toBe(200);
  const { user_code } = (await res.json()) as { user_code: string };
  await tool.dispose();
  return user_code;
}

/**
 * Starts `terraform login` as the client opens it, with an S256 challenge and its loopback redirect, and answers the public ID of the
 * approval page the server sends the browser to (R-AUTH-036, Terraform's login).
 */
async function startTerraformLogin(page: Page): Promise<string> {
  const tf = await terminal(page, 'Terraform/1.14.2 (+https://www.terraform.io)');
  const res = await tf.get('/api/v1/auth/code/authorize', {
    maxRedirects: 0,
    params: {
      response_type: 'code',
      client_id: 'terraform-cli',
      redirect_uri: 'http://localhost:10003/login',
      state: '0b9e1c5a-6f2d-4e8b-9a31-7c5d2e8f4a10',
      code_challenge: '1d-dUh0DM2TrW3Inj-roPfEuhEzmPIPJzCYMIeQDL5Q',
      code_challenge_method: 'S256',
    },
  });
  expect(res.status(), await res.text()).toBe(302);
  const location = res.headers()['location'] ?? '';
  await tf.dispose();
  return location.slice(location.lastIndexOf('/') + 1);
}

/** Answers every read of the login's record with the server's, changed by `change`, from now on. */
async function recordAs(page: Page, change: (login: Schema<'CliLogin'>) => Schema<'CliLogin'>): Promise<void> {
  await page.unroute(isRecord);
  await page.route(isRecord, (route: Route) => amend<'CliLogin'>(route, change));
}

/** Waits for the page of the login to stand: its heading and its facts. */
async function opened(page: Page): Promise<void> {
  await expect(page.locator('main h1')).toBeVisible();
  await expect(page.locator('main [data-testid="cli-login-facts"]')).toBeVisible();
}

/**
 * `/cli-login/{publicId}`: a login that is gone (404, every fact of the answer); npm's login at a mistyped registry address, which is only
 * cancelled; npm's login as it waits for the decision; with the warning
 * of another address and the refused polls of R-AUTH-034; the note of a login started over the other address family; **Approve** that needs a recent sign-in (the session's dialog over the page
 * and the answer under the buttons); approved and waiting for npm; npm has its token; another login denied; as the local
 * administrator, who sees the login and the reason; and `terraform login` as it waits for the decision, approved and denied. Approving
 * a terraform login sends the browser to the client's loopback, which no client listens on here: its decided states are the record's.
 */
export async function* cliLoginWalk(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-error-notice')).toBeVisible();
  yield 'gone';

  await page.goto(`/ui/cli-login/${await startNpmLogin(page, 'npm-internl')}`);
  await opened(page);
  await expect(page.locator('main [data-testid="cli-login-no-registry"]')).toBeVisible();
  await expect(page.locator('main form.decision')).toHaveCount(0);
  yield 'no-registry';

  await page.goto(`/ui/cli-login/${await startNpmLogin(page)}`);
  await opened(page);
  await expect(page.locator('main form.decision button.btn-confirm')).toBeEnabled();
  yield 'pending';

  await recordAs(page, (l) => ({
    ...l,
    requestedAddress: '203.0.113.7',
    addressDiffers: true,
    viewerAddress: '198.51.100.10',
    refusedPolls: { count: 2, lastAddress: '203.0.113.7', lastAt: new Date().toISOString() },
  }));
  await expect(page.locator('main [data-testid="cli-login-refused"]')).toBeVisible();
  await expect(page.locator('main [data-testid="cli-login-address"]')).toBeVisible();
  yield 'warnings';
  await page.unroute(isRecord);

  // npm started over IPv4, the browser reads over IPv6 (Q-UI-2188): the page says the pair of families, without the warning.
  await recordAs(page, (l) => ({ ...l, requestedAddress: '198.51.100.10', viewerAddress: '2001:db8:4f2a:1c00::17', addressFamilyDiffers: true }));
  await expect(page.locator('main [data-testid="cli-login-family"]')).toBeVisible();
  yield 'other-family';
  await page.unroute(isRecord);

  await page.route(isApprove, (route: Route) =>
    refuse(route, 401, 'Unauthorized', 'reauthentication_required', 'This action needs an interactive sign-in within the last 1h0m0s.'),
  );
  await page.locator('main form.decision button.btn-confirm').click();
  await expect(page.locator('quader-session-dialog')).toBeVisible();
  await expect(page.locator('main quader-error-notice')).toBeVisible();
  yield 'reauth';
  await page.locator('quader-session-dialog button[quaderdialogclose]').click();
  await expect(page.locator('quader-session-dialog')).toHaveCount(0);
  await page.unroute(isApprove);

  const viewer = (await (await page.request.get('/api/v1/auth/whoami')).json()) as { principal: { name: string } };
  // The record turns decided only once the decision is sent: the page reads its pending login every 2 seconds, and a record changed
  // before the click took the form away under it (CI, 2026-12-11).
  await page.route(isApprove, async (route: Route) => {
    await recordAs(page, (l) => ({ ...l, status: 'approved', decidedBy: viewer.principal.name }));
    await answer<'CliLoginApproved'>(route, {});
  });
  await page.locator('main form.decision button.btn-confirm').click();
  await expect(page.locator('main [data-testid="cli-login-state"]')).toBeVisible();
  yield 'approved';
  await page.unroute(isApprove);

  await recordAs(page, (l) => ({ ...l, status: 'consumed', decidedBy: viewer.principal.name }));
  await expect(page.locator('main [data-testid="cli-login-state"] a')).toBeVisible();
  yield 'consumed';
  await page.unroute(isRecord);

  await page.goto(`/ui/cli-login/${await startNpmLogin(page)}`);
  await opened(page);
  await page.route(isDeny, async (route: Route) => {
    await recordAs(page, (l) => ({ ...l, status: 'denied', decidedBy: viewer.principal.name }));
    await route.fulfill({ status: 204 });
  });
  await page.locator('main form.decision button.btn-default').click();
  await expect(page.locator('main [data-testid="cli-login-state"]')).toBeVisible();
  yield 'denied';
  await page.unroute(isDeny);
  await page.unroute(isRecord);

  await page.route(isWhoami, (route: Route) =>
    amend<'Whoami'>(route, (who) => ({ ...who, principal: { ...who.principal, kind: 'break_glass', name: 'admin' } })),
  );
  await page.goto(`/ui/cli-login/${await startNpmLogin(page)}`);
  await opened(page);
  await expect(page.locator('main [data-testid="cli-login-break-glass"]')).toBeVisible();
  yield 'break-glass';
  await page.unroute(isWhoami);

  // The host a terraform login names is the one the client asked: a registry's own host, not the profile's address.
  await recordAs(page, (l) => ({ ...l, host: 'tf.example.com' }));
  await page.goto(`/ui/cli-login/${await startTerraformLogin(page)}`);
  await opened(page);
  await expect(page.locator('main form.decision button.btn-confirm')).toBeEnabled();
  yield 'terraform-pending';

  await recordAs(page, (l) => ({ ...l, host: 'tf.example.com', status: 'approved', decidedBy: viewer.principal.name }));
  await expect(page.locator('main [data-testid="cli-login-state"]')).toBeVisible();
  yield 'terraform-approved';

  // The state's line stands already, so the denial is a page opened anew rather than the next read of the approved one.
  await recordAs(page, (l) => ({ ...l, host: 'tf.example.com', status: 'denied', decidedBy: viewer.principal.name }));
  await page.reload();
  await expect(page.locator('main [data-testid="cli-login-state"]')).toBeVisible();
  yield 'terraform-denied';
  await page.unroute(isRecord);
}

/**
 * `/device`: the empty field; a code no login waits for (the sentence under the field and the answer); the limit of wrong codes (the
 * 429 with its Retry-After); the address of `verification_uri_complete` with the code filled in; after **Continue** the approval page
 * of the device's login, with the tool, its code and the self-rotation it asked for; and the warning of a scope it asks for that reads
 * a Debian repository by package.
 */
export async function* deviceWalk(page: Page): AsyncGenerator<string> {
  const field = page.locator('main form.code-form input');
  const go = page.locator('main form.code-form button.btn-confirm');
  await expect(field).toBeVisible();
  yield '';

  await page.route(isVerify, (route: Route) =>
    refuse(route, 404, 'Not Found', 'not_found', 'No command-line login waits for this code: check it against the terminal, or start the login again if it expired.'),
  );
  await field.fill('BKDF-HJTW');
  await go.click();
  await expect(page.locator('main quader-error-notice')).toBeVisible();
  await expect(page.locator('main .field-error')).toBeVisible();
  yield 'wrong-code';
  await page.unroute(isVerify);

  await page.route(isVerify, (route: Route) =>
    refuse(route, 429, 'Too Many Requests', 'rate_limited', 'Too many wrong user codes: wait until the window of 10m0s has passed, then type the code again.', {
      'Retry-After': '540',
    }),
  );
  await field.fill('BKDF-HJTX');
  await go.click();
  await expect(page.locator('main .field-error')).toHaveCount(0);
  await expect(page.locator('main quader-error-notice')).toBeVisible();
  yield 'too-many';
  await page.unroute(isVerify);

  await page.goto(`/ui/device?code=${await startDeviceLogin(page)}`);
  await expect(field).not.toHaveValue('');
  yield 'prefilled';

  await go.click();
  await expect(page).toHaveURL(/\/cli-login\/[^/]+$/);
  await opened(page);
  await expect(page.locator('main quader-checkbox')).toBeVisible();
  yield 'device-pending';

  // A device that asks to read the seed's Debian remote by package: the page asks the server what a token with that scope would be
  // warned of and says that APT gets no index (R-AUTHZ-045). The scope is the record's; the warning is the server's answer.
  await recordAs(page, (l) => ({
    ...l,
    token: {
      ...l.token,
      scope: { repositories: [{ repositories: [`${mainProject}/${cachedSources.debCache}`], packages: { include: ['acme-*'] }, actions: ['read'] }] },
    },
  }));
  await expect(page.locator('main .scope-note')).toBeVisible();
  yield 'device-index-warning';
  await page.unroute(isRecord);
}
