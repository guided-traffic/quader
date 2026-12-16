import { Page, Route, expect } from '@playwright/test';
import { Schema } from './answer';
import { edge, locale } from './paths';
import { Api, expectStatus } from './seed';

/*
 * The assistant's fill of a form the page opens through its opener, and of a hook by hand, live on the stack (agent.md R-AGENT-011,
 * R-AGENT-014): the walk answers the turns in the browser as the stub of assistant-panel.ts does, the browser fills the form, the walk
 * saves it with the form's own button and reads the stored object back through the API. What it created it deletes again, so every
 * width starts from the seed.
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
  await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(2);
  await page.unroute(TURNS, turns);
}

const account = { name: 'live-fill-bot', description: words.accountDescription };

/** A new service account: the page's opener opens the dialog, the helper's map fills it, Create service account stores it. */
export async function* assistantSavesServiceAccount(page: Page): AsyncGenerator<string> {
  const api = await Api.of(page.context().request, edge);
  await expectStatus(await api.delete(`/api/v1/service-accounts/${account.name}`), [204, 404], 'the account of an earlier width');
  await expect(page.locator('main table')).toBeVisible();
  await fillThroughPanel(page, 'createServiceAccount', account);
  const dialog = page.locator('quader-service-account-create-dialog');
  await expect(dialog.locator('quader-agent-mark.on')).toHaveCount(2);
  yield 'filled';
  await dialog.locator('button[type="submit"]').click();
  await expect(page.locator('quader-agent-mark.on')).toHaveCount(0);
  const stored = await api.get(`/api/v1/service-accounts/${account.name}`);
  await expectStatus(stored, [200], 'the account the fill created');
  expect(await stored.json()).toMatchObject(account);
  yield 'saved';
  await expectStatus(await api.delete(`/api/v1/service-accounts/${account.name}`), [204], 'the account the fill created');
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

/** A new CI issuer: the hook by hand fills the form, opens More settings for the clock skew, Create issuer stores it. */
export async function* assistantSavesIssuer(page: Page): AsyncGenerator<string> {
  const api = await Api.of(page.context().request, edge);
  await expectStatus(await api.delete(`/api/v1/ci/issuers/${issuer.name}`), [204, 404], 'the issuer of an earlier width');
  await expect(page.locator('main form[data-agent-form~="createCiIssuer"]')).toBeVisible();
  await fillThroughPanel(page, 'createCiIssuer', { kind: 'gitlab', ...issuer });
  // kind, name, issuer, description, enabled, validate, and the one line of More settings.
  await expect(page.locator('main quader-agent-mark.on')).toHaveCount(7);
  // At a narrow width the panel stands over the whole page: the person closes it to check the marked fields, and the picture shows them.
  if (await page.locator('quader-agent-panel').evaluate((p) => p.getBoundingClientRect().width >= window.innerWidth - 1)) {
    await page.locator('[data-testid="agent-close"]').click();
  }
  yield 'filled';
  // The person saves with the panel closed.
  if (await page.locator('[data-testid="agent-close"]').isVisible()) await page.locator('[data-testid="agent-close"]').click();
  await page.locator('main form[data-agent-form~="createCiIssuer"] button[type="submit"]').click();
  await page.waitForURL(/\/ui\/admin\/ci\/live-fill-gitlab/);
  const stored = await api.get(`/api/v1/ci/issuers/${issuer.name}`);
  await expectStatus(stored, [200], 'the issuer the fill created');
  const { validate: _validate, ...kept } = issuer;
  expect(await stored.json()).toMatchObject({ kind: 'gitlab', ...kept });
  yield 'saved';
  await expectStatus(await api.delete(`/api/v1/ci/issuers/${issuer.name}`), [204], 'the issuer the fill created');
}
