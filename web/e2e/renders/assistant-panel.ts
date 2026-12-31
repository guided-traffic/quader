import { Page, Route, expect } from '@playwright/test';
import { Problem, Schema, answer, problem } from './answer';
import { locale } from './paths';
import { holdCalls } from './routes';

/*
 * The assistant's panel (agent.md R-AGENT-013 to R-AGENT-015) on the form of a new npm repository, as the plain path of a power user:
 * the panel empty, a question waiting for its answer, an answer in Markdown, a fill of the form with its marks, the day's budget spent,
 * a failure of the model endpoint, and the assistant off. No model runs: the seed sets the setting (assistant.ts), and the walk answers each turn in the browser with the
 * events the server would stream. The form's fill is the browser's own: the walk answers the turn that asks for it and the one after.
 */

export const TURNS = '**/api/v1/agent/turns';

type Message = Schema<'AgentMessage'>;

/** A turn's answer as the server streams it: each event its name and its data, a value of the API's types. */
type Event =
  | { readonly name: 'text'; readonly data: { readonly text: string } }
  | { readonly name: 'action'; readonly data: { readonly id: string; readonly tool: string; readonly arguments: Record<string, unknown> } }
  | { readonly name: 'usage'; readonly data: { readonly promptTokens: number; readonly completionTokens: number; readonly estimated: boolean } }
  | { readonly name: 'done'; readonly data: { readonly awaiting?: 'actions'; readonly messages: readonly Message[] } }
  | { readonly name: 'error'; readonly data: Problem };

export function stream(route: Route, events: readonly Event[]): Promise<void> {
  const body = events.map((e) => `event: ${e.name}\ndata: ${JSON.stringify(e.data)}\n\n`).join('');
  // answer-untyped: a text/event-stream, whose events' data are typed above (Event, the API's AgentMessage).
  return route.fulfill({ status: 200, contentType: 'text/event-stream', body });
}

export const usage: Event = { name: 'usage', data: { promptTokens: 1_812, completionTokens: 96, estimated: false } };

/** An answer in text alone, in two pieces as it streams. */
export function textTurn(route: Route, text: string): Promise<void> {
  const half = text.indexOf(' ', Math.floor(text.length / 2));
  return stream(route, [
    { name: 'text', data: { text: text.slice(0, half) } },
    { name: 'text', data: { text: text.slice(half) } },
    usage,
    { name: 'done', data: { messages: [{ role: 'assistant', content: text }] } },
  ]);
}

/** What the person asks and the model answers, in the pass's language: a model answers in the language it is asked in. */
const words = {
  en: {
    howQuestion: 'How do I cache the packages of npmjs.com for my project?',
    howTo:
      'A remote repository for npm caches the packages of **registry.npmjs.org** for your project:\n\n' +
      '1. Choose the class **Remote** on this form.\n' +
      '2. Keep the upstream at npmjs.com, or enter your own registry.\n' +
      '3. Point npm at it:\n\n' +
      '```\nnpm config set registry https://quader.example/api/npm/web-frontend/npm-registry/\n```\n\n' +
      'The npm documentation explains the setting: [npm config](https://docs.npmjs.com/cli/v11/using-npm/config)',
    fillQuestion: 'Fill it in for me, with the key npm-registry.',
    filling: 'I fill in the form of a new remote npm repository for you.',
    filled: 'The form is filled in. Check the fields with the mark, then click **Create repository**.',
    description: 'The packages of registry.npmjs.org, cached for the web team.',
    another: 'And a virtual repository beside it?',
    again: 'Can the virtual repository come first for my clients?',
    reviewQuestion: 'Which versions in my projects are deprecated?',
    review: 'I read the packages of your 14 projects. Three versions are deprecated, all in **web-frontend**: `left-pad` 1.3.0, `request` 2.88.2 and `har-validator` 5.1.5.',
    nextQuestion: 'And which of them did somebody download this month?',
    next: 'Only `request` 2.88.2, 41 times, last by the service account **ci-web**.',
    everything: 'List every version of every package in all projects with its size.',
    there: 'Are you there?',
  },
  de: {
    howQuestion: 'Wie speichere ich die Pakete von npmjs.com für mein Projekt zwischen?',
    howTo:
      'Ein Remote-Repository für npm speichert die Pakete von **registry.npmjs.org** für Ihr Projekt zwischen:\n\n' +
      '1. Wählen Sie in diesem Formular die Klasse **Remote**.\n' +
      '2. Behalten Sie den Upstream bei npmjs.com, oder geben Sie Ihre eigene Registry ein.\n' +
      '3. Richten Sie npm darauf aus:\n\n' +
      '```\nnpm config set registry https://quader.example/api/npm/web-frontend/npm-registry/\n```\n\n' +
      'Die Dokumentation von npm erklärt die Einstellung: [npm config](https://docs.npmjs.com/cli/v11/using-npm/config)',
    fillQuestion: 'Füllen Sie es für mich aus, mit dem Schlüssel npm-registry.',
    filling: 'Ich fülle das Formular eines neuen Remote-Repositorys für npm für Sie aus.',
    filled: 'Das Formular ist ausgefüllt. Prüfen Sie die markierten Felder und klicken Sie dann auf **Repository anlegen**.',
    description: 'Die Pakete von registry.npmjs.org, zwischengespeichert für das Web-Team.',
    another: 'Und ein virtuelles Repository daneben?',
    again: 'Kann das virtuelle Repository für meine Clients das erste sein?',
    reviewQuestion: 'Welche Versionen in meinen Projekten sind veraltet?',
    review: 'Ich habe die Pakete Ihrer 14 Projekte gelesen. Drei Versionen sind veraltet, alle in **web-frontend**: `left-pad` 1.3.0, `request` 2.88.2 und `har-validator` 5.1.5.',
    nextQuestion: 'Und welche davon hat diesen Monat jemand heruntergeladen?',
    next: 'Nur `request` 2.88.2, 41 Mal, zuletzt vom Dienstkonto **ci-web**.',
    everything: 'Nennen Sie jede Version jedes Pakets in allen Projekten mit ihrer Größe.',
    there: 'Sind Sie da?',
  },
}[locale];

const fill = {
  form: 'createProjectRepository',
  values: {
    class: 'remote',
    key: 'npm-registry',
    description: words.description,
    remote: { url: 'https://registry.npmjs.org/' },
  },
};

/** The turn that fills the form: a sentence, then the action, and done awaiting its result. */
function fillTurn(route: Route): Promise<void> {
  return formFillTurn(route, words.filling, fill);
}

/** A turn that fills `fill.form` with `fill.values`: the sentence, the action, and done awaiting the action's result. */
export function formFillTurn(route: Route, text: string, call: { readonly form: string; readonly values: Record<string, unknown> }): Promise<void> {
  return stream(route, [
    { name: 'text', data: { text } },
    { name: 'action', data: { id: 'call-fill', tool: 'form_fill', arguments: call } },
    usage,
    {
      name: 'done',
      data: {
        awaiting: 'actions',
        messages: [
          {
            role: 'assistant',
            content: text,
            tool_calls: [{ id: 'call-fill', type: 'function', function: { name: 'form_fill', arguments: JSON.stringify(call) } }],
          },
        ],
      },
    },
  ]);
}

export async function ask(page: Page, question: string): Promise<void> {
  await page.locator('#agent-field').fill(question);
  await page.locator('[data-testid="agent-send"]').click();
}

const limit: Problem = {
  type: 'https://quader.dev/problems/agent_limit_reached',
  title: 'Too many requests',
  status: 429,
  code: 'agent_limit_reached',
  detail: "The day's turns or tokens of the assistant are spent.",
};

/** The model endpoint failed: the turn's last event, in a stream that began with 200, and the longest sentence a bound of Quader gives it. */
const modelFailed: Problem = {
  type: '/api/v1/problems/agent_model_failed',
  title: 'Model endpoint failed',
  status: 502,
  code: 'agent_model_failed',
  detail: 'The model endpoint failed: it sent more than 2 MiB of text and tool calls in one turn, and Quader stopped reading.',
  instance: '/api/v1/agent/turns',
  requestId: '0197a3c2-5d1e-7b40-9c58-3f6e2a7d4b19',
};

const off: Problem = {
  type: 'https://quader.dev/problems/agent_off',
  title: 'Conflict',
  status: 409,
  code: 'agent_off',
  detail: 'The assistant is off: no model endpoint is set.',
};

/** The answers of the walk that are its states, not failures. */
export const assistantExpected = [
  { match: /^POST \/api\/v1\/agent\/turns answered 429$/, why: "the walk answers a turn with the day's limit (R-AGENT-009)" },
  { match: /^POST \/api\/v1\/agent\/turns answered 409$/, why: 'the walk answers a turn with the assistant off (R-AGENT-001)' },
  { match: /^GET \/api\/v1\/projects\/[^/]+\/repositories\/npm-registry answered 404$/, why: 'the key check of the filled key: 404 is a free key' },
];

/**
 * What follows the answer of a question that filled a form: where the panel takes the whole width (under 36 rem) it closes, so the
 * filled form is what shows (agent.md Q-AGENT-65); elsewhere it stays with the action and both answers. True where it closed.
 */
export async function afterFill(page: Page): Promise<boolean> {
  const narrow = (page.viewportSize()?.width ?? 1440) < 576;
  if (narrow) {
    await expect(page.locator('quader-agent-panel')).toHaveCount(0);
  } else {
    await expect(page.locator('quader-agent-panel [data-testid="agent-action"]')).toBeVisible();
    await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(2);
  }
  return narrow;
}

/** Opens the panel on no conversation: each width loads the screen again in the same browser, whose storage keeps the one before (R-AGENT-008). */
async function openPanel(page: Page): Promise<void> {
  await page.evaluate(() => {
    for (const key of Object.keys(localStorage)) if (key.startsWith('quader.agent.')) localStorage.removeItem(key);
  });
  await page.locator('.assistant-toggle').click();
  await expect(page.locator('quader-agent-panel #agent-field')).toBeFocused();
}

export async function* assistantPanel(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main form[data-agent-form="createProjectRepository"]')).toBeVisible();
  await openPanel(page);
  yield 'panel';

  const release = await holdCalls(page, TURNS, 'POST', (route) => textTurn(route, words.howTo));
  await ask(page, words.howQuestion);
  await expect(page.locator('quader-agent-panel [data-testid="agent-wait"]')).toBeVisible();
  yield 'streaming';
  await release();
  await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toBeVisible();
  await expect(page.locator('quader-agent-panel [data-testid="agent-wait"]')).toHaveCount(0);
  yield 'answer';

  // The fill starts a conversation of its own, so its state shows the form and the whole fill beside it.
  await page.locator('quader-agent-panel [data-testid="agent-new"]').click();
  await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(0);
  let turn = 0;
  const turns = (route: Route): Promise<void> =>
    turn++ === 0 ? fillTurn(route) : textTurn(route, words.filled);
  await page.route(TURNS, turns);
  await ask(page, words.fillQuestion);
  await expect(page.locator('main quader-agent-mark.on')).toHaveCount(4);
  const closed = await afterFill(page);
  yield 'filled';
  await page.unroute(TURNS, turns);
  if (closed) {
    // The conversation stays: the top bar's button opens it again with the fill and its answer.
    await page.locator('.assistant-toggle').click();
    await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(2);
  }

  const spent = (route: Route): Promise<void> => problem(route, limit, { headers: { 'Retry-After': '18720' } });
  await page.route(TURNS, spent);
  await ask(page, words.another);
  await expect(page.locator('quader-agent-panel [data-testid="agent-refusal"]')).toBeVisible();
  yield 'limit';
  await page.unroute(TURNS, spent);

  const failed = (route: Route): Promise<void> => stream(route, [{ name: 'error', data: modelFailed }]);
  await page.route(TURNS, failed);
  await ask(page, words.again);
  await expect(page.locator('quader-agent-panel [data-testid="error-notice"]')).toBeVisible();
  yield 'failed';
  await page.unroute(TURNS, failed);

  const isOff = (route: Route): Promise<void> => problem(route, off);
  await page.route(TURNS, isOff);
  await ask(page, words.there);
  await expect(page.locator('quader-agent-panel [data-testid="agent-off"]')).toBeVisible();
  yield 'off';
  await page.unroute(TURNS, isOff);
}

const tooLarge: Problem = {
  type: 'https://quader.dev/problems/payload_too_large',
  title: 'Content too large',
  status: 413,
  code: 'payload_too_large',
  detail: 'The request body is too large.',
};

export const assistantLongExpected = [
  { match: /^POST \/api\/v1\/agent\/turns answered 413$/, why: 'the walk answers a question that gathered more than a turn takes (R-AGENT-008)' },
];

/** The messages of a turn that read much before it answered: 250 reads with their results, which the panel does not show. */
function readsBefore(text: string): Message[] {
  const reads = Array.from({ length: 250 }, (_, i): Message[] => [
    {
      role: 'assistant',
      content: '',
      tool_calls: [{ id: `read-${i}`, type: 'function', function: { name: 'api_read', arguments: '{"operation":"listVersions"}' } }],
    },
    { role: 'tool', tool_call_id: `read-${i}`, content: '{"items":[]}' },
  ]);
  return [...reads.flat(), { role: 'assistant', content: text }];
}

/**
 * A conversation longer than one turn takes (R-AGENT-008): the line above the first question the assistant still reads, then a question
 * whose own answers are more than a turn takes.
 */
export async function* assistantLong(page: Page): AsyncGenerator<string> {
  await openPanel(page);
  let turn = 0;
  const turns = (route: Route): Promise<void> =>
    turn++ === 0
      ? stream(route, [{ name: 'text', data: { text: words.review } }, usage, { name: 'done', data: { messages: readsBefore(words.review) } }])
      : textTurn(route, words.next);
  await page.route(TURNS, turns);
  await ask(page, words.reviewQuestion);
  await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(1);
  await ask(page, words.nextQuestion);
  await expect(page.locator('quader-agent-panel [data-testid="agent-answer"]')).toHaveCount(2);
  await expect(page.locator('quader-agent-panel [data-testid="agent-left-out"]')).toBeVisible();
  yield 'line';
  await page.unroute(TURNS, turns);

  const refused = (route: Route): Promise<void> => problem(route, tooLarge);
  await page.route(TURNS, refused);
  await ask(page, words.everything);
  await expect(page.locator('quader-agent-panel [data-testid="agent-refusal"]')).toBeVisible();
  yield 'too-large';
  await page.unroute(TURNS, refused);
}

/**
 * The panel of a visitor who is not signed in (agent.md R-AGENT-013): the visitors' switch on, so the top bar shows the button; the panel
 * empty, saying what a visitor's assistant does not prepare, naming no service. The seed leaves the visitors' switch off, so the
 * walk answers the status read as the server answers it with the switch on, and loads the page again.
 */
export async function* assistantVisitor(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/agent', (route) =>
    route.request().method() === 'GET'
      ? answer<'AgentStatus'>(route, { available: true, allowed: true })
      : route.fallback(),
  );
  await page.reload();
  await page.locator('.assistant-toggle').click();
  await expect(page.locator('quader-agent-panel #agent-field')).toBeFocused();
  await expect(page.locator('quader-agent-panel [data-testid="agent-visitor"]')).toBeVisible();
  yield 'panel';
}
