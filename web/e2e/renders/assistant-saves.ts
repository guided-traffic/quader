import { Page, Request, Route, expect } from '@playwright/test';
import { Schema, answer, read } from './answer';
import { afterFill } from './assistant-panel';
import { edge, locale } from './paths';
import { Api, ciIssuer, serviceAccount } from './seed';

/*
 * The assistant's fill of a form the page opens through its opener, and of a hook by hand, on the stack (agent.md R-AGENT-011,
 * R-AGENT-014): the walk answers the turns in the browser as the stub of assistant-panel.ts does, the browser fills the form, the walk
 * saves it with the form's own button and checks that the save sends the filled values. The save and the new object's reads are answered
 * in the browser, so nothing is stored: the list of service accounts, the list of issuers and their documentation shots, rendered by
 * other workers at the same moment, show the seed alone (writes.ts). The server's create is the integration tests' (`ci`, `serviceaccounts`).
 */

const TURNS = '**/api/v1/agent/turns';

/** What the person asks and the model answers, in the pass's language: a model answers in the language it is asked in. */
const words = {
  en: {
    ask: 'Fill it in for me.',
    filling: 'I fill it in for you.',
    filled: 'Filled. Check the marked fields, then save.',
    accountDescription: 'Publishes the nightly builds of the release pipeline.',
    issuerDescription: 'The self-managed GitLab of the platform team.',
  },
  de: {
    ask: 'Füllen Sie es für mich aus.',
    filling: 'Ich fülle es für Sie aus.',
    filled: 'Ausgefüllt. Prüfen Sie die markierten Felder und speichern Sie dann.',
    accountDescription: 'Veröffentlicht die nächtlichen Builds der Release-Pipeline.',
    issuerDescription: 'Das selbst betriebene GitLab des Plattform-Teams.',
  },
}[locale];

type Message = Schema<'AgentMessage'>;

function events(route: Route, list: readonly { name: string; data: unknown }[]): Promise<void> {
  // answer-untyped: a text/event-stream, whose events' data are the API's AgentMessage and the stream's own fields.
  return route.fulfill({ status: 200, contentType: 'text/event-stream', body: list.map((e) => `event: ${e.name}\ndata: ${JSON.stringify(e.data)}\n\n`).join('') });
}

/** The first turn fills `form` with `values`; the one after answers a sentence. */
async function fillThroughPanel(page: Page, form: string, values: Record<string, unknown>): Promise<void> {
  const call = { form, values };
  const usage = { name: 'usage', data: { promptTokens: 1_200, completionTokens: 80, estimated: false } };
  let turn = 0;
  const turns = (route: Route): Promise<void> => {
    if (turn++ > 0) {
      const done: Message = { role: 'assistant', content: words.filled };
      return events(route, [{ name: 'text', data: { text: done.content } }, usage, { name: 'done', data: { messages: [done] } }]);
    }
    const asked: Message = {
      role: 'assistant',
      content: words.filling,
      tool_calls: [{ id: 'call-fill', type: 'function', function: { name: 'form_fill', arguments: JSON.stringify(call) } }],
    };
    return events(route, [
      { name: 'text', data: { text: asked.content } },
      { name: 'action', data: { id: 'call-fill', tool: 'form_fill', arguments: call } },
      usage,
      { name: 'done', data: { awaiting: 'actions', messages: [asked] } },
    ]);
  };
  await page.evaluate(() => {
    for (const key of Object.keys(localStorage)) if (key.startsWith('quader.agent.')) localStorage.removeItem(key);
  });
  await page.route(TURNS, turns);
  await page.locator('.assistant-toggle').click();
  await page.locator('#agent-field').fill(words.ask);
  await page.locator('[data-testid="agent-send"]').click();
  // Beside the page the panel shows the answers; where it takes the whole width it closes after the fill (Q-AGENT-65).
  await afterFill(page);
  await page.unroute(TURNS, turns);
}

const account = { name: 'live-fill-bot', description: words.accountDescription };

/** The body of the create the save sent. */
async function sentBody(saved: Promise<Request>): Promise<unknown> {
  return (await saved).postDataJSON() as unknown;
}

/**
 * A new service account: the page's opener opens the dialog, the helper's map fills it, Create service account sends it. The create is
 * answered with the account as the server stores one, made of the seed's instance account, and so are the reads of its page.
 */
export async function* assistantSavesServiceAccount(page: Page): AsyncGenerator<string> {
  const api = await Api.of(page.context().request, edge);
  const base = await read<'ServiceAccount'>(await api.get(`/api/v1/service-accounts/${serviceAccount}`));
  const stored: Schema<'ServiceAccount'> = {
    ...base,
    id: '0193f1a0-7c4e-7d21-9a3b-5e6f7a8b9c01',
    ...account,
    reference: `sa:${account.name}`,
    status: 'active',
    createdAt: new Date().toISOString(),
    technicalTokens: 0,
    version: 1,
  };
  const at = `/api/v1/service-accounts/${account.name}`;
  const saves = (route: Route): Promise<void> =>
    route.request().method() === 'POST' ? answer<'ServiceAccount'>(route, stored, { status: 201, headers: { Location: at } }) : route.fallback();
  const reads = (route: Route): Promise<void> => {
    if (route.request().method() !== 'GET') return route.fallback();
    if (new URL(route.request().url()).pathname === at) return answer<'ServiceAccount'>(route, stored);
    return answer<'TechnicalTokenList'>(route, { items: [], nextCursor: null });
  };
  await page.route('**/api/v1/service-accounts', saves);
  await page.route(`**${at}`, reads);
  await page.route(`**${at}/technical-tokens*`, reads);
  await expect(page.locator('main table')).toBeVisible();
  await fillThroughPanel(page, 'createServiceAccount', account);
  const dialog = page.locator('quader-service-account-create-dialog');
  await expect(dialog.locator('quader-agent-mark.on')).toHaveCount(2);
  yield 'filled';
  const saved = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/service-accounts');
  await dialog.locator('button[type="submit"]').click();
  expect(await sentBody(saved)).toEqual(account);
  await expect(page.locator('quader-agent-mark.on')).toHaveCount(0);
  await page.waitForURL(new RegExp(`/ui/admin/service-accounts/${account.name}`));
  yield 'saved';
  await page.unroute(`**${at}/technical-tokens*`, reads);
  await page.unroute(`**${at}`, reads);
  await page.unroute('**/api/v1/service-accounts', saves);
}

/** The issuer of the renders' kind: disabled and with an address that resolves nowhere, so that nothing fetches its keys. */
const issuer = {
  name: 'live-fill-gitlab',
  issuer: 'https://gitlab.live-fill.renders.invalid',
  description: words.issuerDescription,
  enabled: false,
  clockSkewSeconds: 45,
  validate: false,
};

/**
 * A new CI issuer: the hook by hand fills the form, opens More settings for the clock skew, Create issuer sends it. The create is answered
 * with the issuer as the server stores one, made of the seed's GitLab issuer with the filled values, and so are the reads of its page: a
 * disabled issuer whose keys were never fetched.
 */
export async function* assistantSavesIssuer(page: Page): AsyncGenerator<string> {
  const api = await Api.of(page.context().request, edge);
  const base = await read<'CiIssuer'>(await api.get(`/api/v1/ci/issuers/${ciIssuer}`));
  const { validate: _validate, ...kept } = issuer;
  const now = new Date().toISOString();
  const { keys: _keys, ...unread } = base;
  const stored: Schema<'CiIssuer'> = { ...unread, kind: 'gitlab', ...kept, source: 'api', removedFromConfiguration: false, mappingCount: 0, version: 1, createdAt: now, updatedAt: now };
  const at = `/api/v1/ci/issuers/${issuer.name}`;
  const saves = (route: Route): Promise<void> =>
    route.request().method() === 'POST' ? answer<'CiIssuer'>(route, stored, { status: 201, headers: { Location: at } }) : route.fallback();
  const reads = (route: Route): Promise<void> => {
    if (route.request().method() !== 'GET') return route.fallback();
    if (new URL(route.request().url()).pathname === at) return answer<'CiIssuer'>(route, stored);
    return answer<'CiKeyStatus'>(route, { issuer: issuer.issuer, jwksUri: null, keys: [], fetchedAt: null, nextRefreshAt: null, lastError: null, lastErrorAt: null });
  };
  await page.route('**/api/v1/ci/issuers?*', saves);
  await page.route('**/api/v1/ci/issuers', saves);
  await page.route(`**${at}`, reads);
  await page.route(`**${at}/keys`, reads);
  await expect(page.locator('main form[data-agent-form~="createCiIssuer"]')).toBeVisible();
  await fillThroughPanel(page, 'createCiIssuer', { kind: 'gitlab', ...issuer });
  // kind, name, issuer, description, enabled, validate, and the one line of More settings.
  await expect(page.locator('main quader-agent-mark.on')).toHaveCount(7);
  yield 'filled';
  // The person saves with the panel closed.
  if (await page.locator('[data-testid="agent-close"]').isVisible()) await page.locator('[data-testid="agent-close"]').click();
  const saved = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/ci/issuers');
  await page.locator('main form[data-agent-form~="createCiIssuer"] button[type="submit"]').click();
  expect(await sentBody(saved)).toMatchObject({ kind: 'gitlab', ...kept });
  await page.waitForURL(new RegExp(`/ui/admin/ci/${issuer.name}`));
  yield 'saved';
  await page.unroute(`**${at}/keys`, reads);
  await page.unroute(`**${at}`, reads);
  await page.unroute('**/api/v1/ci/issuers', saves);
  await page.unroute('**/api/v1/ci/issuers?*', saves);
}
