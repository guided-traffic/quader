import { Page, Route, expect } from '@playwright/test';
import { Schema, amend, answer } from './answer';
import { Api, expectStatus, lit, psql } from './seed';

/*
 * The assistant's setting (agent.md R-AGENT-001), through the API as the break-glass account: an endpoint, a model and a sealed key, so
 * that the page shows the assistant on and the key stored. Nothing of the profile asks the endpoint: the test's answer comes from the
 * walk, in the browser. A run of the seed that finds the setting writes it again. The usage of the last days (R-AGENT-009) is written
 * into agent_usage through the database, as no turn of the profile reaches a model: three users and the visitors who are not signed
 * in, today and the days before.
 */

const setting = {
  endpointUrl: 'https://models.example.com/v1',
  model: 'qwen3-coder-30b',
  apiKey: { value: 'model-' + 'render' },
};

export async function seedAssistant(admin: Api): Promise<void> {
  await expectStatus(await admin.patch('/api/v1/settings/agent', setting, { 'If-Match': '*' }), [200], 'the assistant setting');
  const rows: [string | null, number, number, number, number, number][] = [
    // who (null: the visitors), days ago, questions, tokens in, tokens out, tool calls
    ['priya', 0, 14, 61_480, 4_212, 23],
    ['priya', 3, 9, 38_900, 2_870, 15],
    ['sam', 0, 3, 9_870, 1_104, 4],
    ['sam', 12, 5, 17_220, 1_930, 8],
    ['ada', 1, 21, 104_330, 7_615, 41],
    [null, 0, 6, 12_640, 1_380, 7],
    [null, 2, 11, 25_010, 2_470, 12],
  ];
  const values = rows
    .map(([who, ago, turns, prompt, completion, tools]) => {
      const id = who === null ? `'00000000-0000-0000-0000-000000000001'::uuid` : `(SELECT id FROM principal WHERE kind = 'user' AND name = ${lit(who)})`;
      const day = `((now() AT TIME ZONE 'UTC')::date - ${ago})`;
      return `(${id}, ${day}, ${turns}, ${prompt}, ${completion}, ${tools}, now() - interval '${ago} days' - interval '${turns * 7} minutes')`;
    })
    .join(',\n');
  psql(`INSERT INTO agent_usage (principal_id, day, turns, prompt_tokens, completion_tokens, tool_calls, last_used_at) VALUES
${values}
ON CONFLICT (principal_id, day) DO UPDATE SET turns = EXCLUDED.turns, prompt_tokens = EXCLUDED.prompt_tokens,
  completion_tokens = EXCLUDED.completion_tokens, tool_calls = EXCLUDED.tool_calls, last_used_at = EXCLUDED.last_used_at`);
}

/**
 * The form as stored, then Advanced open with the limits, then the test's stages (all passed; then TLS failed on a CA the installation
 * does not trust, its technical details open), then who may use it with the switch of the signed-in users off and both lists filled
 * (answered in the browser: the seed keeps every user in, as the assistant's panel of the other screens needs) and the visitors' box on; with the docs address the Helm configuration declares
 * (QUADER_AGENT_DOCS_SEARCH_URL on the instance), that field focused with its reason.
 */
export async function* assistantSettings(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main form.agent-settings')).toBeVisible();
  yield '';
  await page.locator('main quader-disclosure.agent-advanced button').first().click();
  await expect(page.locator('main input[name="tokensPerDay"]')).toBeVisible();
  yield 'advanced';
  const docs = page.locator('main input[name="docsSearchUrl"]');
  if (await docs.evaluate((el) => (el as HTMLInputElement).readOnly)) {
    await docs.focus();
    yield 'docs-declared';
    await docs.blur();
  }
  // The endpoint test (R-UI-288) answered in the browser: a model endpoint the profile could reach would have to be run beside it.
  const test = '**/api/v1/settings/agent/test';
  await page.route(test, (r) => testStream(r, passedTest()));
  await page.locator('main [data-testid="agent-test"]').click();
  await expect(page.locator('main [data-testid="connection-test-copy"]')).toBeVisible();
  yield 'tested';
  await page.unroute(test);
  await page.route(test, (r) => testStream(r, failedTest()));
  await page.locator('main [data-testid="agent-test"]').click();
  await expect(page.locator('main .conntest.failed')).toBeVisible();
  await page.locator('main [data-stage="tls"] quader-technical-details button').first().click();
  yield 'test-failed';
  await page.unroute(test);
  await page.route(test, (r) => testStream(r, toolCallFailedTest()));
  await page.locator('main [data-testid="agent-test"]').click();
  await expect(page.locator('main [data-stage="tool_call"] quader-technical-details')).toBeVisible();
  yield 'tool-call-failed';
  await page.unroute(test);

  const read = '**/api/v1/settings/agent';
  await page.route(read, (r) =>
    r.request().method() !== 'GET'
      ? r.continue()
      : amend<'AgentSettings'>(r, (s) => ({
          ...s,
          access: {
            ...s.access,
            signedIn: false,
            anonymous: true,
            allow: [
              { ref: 'group:web-team', kind: 'group', name: 'web-team', displayName: null },
              { ref: 'user:priya', kind: 'user', name: 'priya', displayName: 'Priya Raman' },
            ],
            deny: [{ ref: 'user:sam', kind: 'user', name: 'sam', displayName: null }],
          },
        })),
  );
  await page.reload();
  await expect(page.locator('main #agent-allow')).toBeVisible();
  await page.locator('main #agent-access').scrollIntoViewIfNeeded();
  yield 'access';
  await page.unroute(read);
}

/** The usage of the seed's last seven days, then the last 90 days sorted by questions, then a period nobody used it in. */
export async function* assistantUsage(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-data-table.agent-usage tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main [data-period="90d"]').click();
  await page.locator('main quader-data-table.agent-usage th button', { hasText: /Questions|Fragen/ }).click();
  await expect(page.locator('main quader-data-table.agent-usage tbody tr').first()).toBeVisible();
  yield 'sorted';
  const usage = '**/api/v1/agent/usage**';
  await page.route(usage, (r) =>
    answer<'AgentUsageList'>(r, {
      from: '2026-12-16',
      to: '2026-12-16',
      sums: { turns: 0, promptTokens: 0, completionTokens: 0, toolCalls: 0 },
      items: [],
      nextCursor: null,
    }),
  );
  await page.locator('main [data-period="today"]').click();
  await expect(page.locator('main quader-empty-state')).toBeVisible();
  yield 'empty';
  await page.unroute(usage);
}

type Stage = Schema<'ConnectionTestStage'>;

export const stage = (
  name: string,
  durationMs: number,
  facts: Record<string, string>,
  over: Partial<Stage> = {},
): Stage => ({
  name,
  state: 'passed',
  reason: null,
  detail: null,
  facts: Object.entries(facts).map(([n, value]) => ({ name: n, value })),
  durationMs,
  exchange: null,
  ...over,
});

/** The stages up to TLS of the seed's endpoint over https, reached directly. */
function connection(): Stage[] {
  return [
    stage('address', 0, {
      url: 'https://models.example.com/v1/models',
      scheme: 'https',
      allowed: '203.0.113.7, 2001:db8::7',
      proxy: 'none',
    }),
    stage('dns', 12, { name: 'models.example.com', addresses: '203.0.113.7, 2001:db8::7' }),
    stage('tcp', 18, { address: '203.0.113.7:443' }),
  ];
}

/** Every stage passed: the endpoint wants a key and takes the stored one, lists the model, and the model calls the tool. */
function passedTest(): Schema<'ConnectionTestResult'> {
  return {
    passed: true,
    durationMs: 2391,
    stages: [
      ...connection(),
      stage('tls', 24, {
        version: 'TLS 1.3',
        alpn: 'h2',
        names: 'models.example.com',
        issuer: 'R11',
        notAfter: '2027-02-28',
        verifiedBy: 'system',
      }),
      stage('http', 41, {
        request: 'GET https://models.example.com/v1/models',
        status: '401 Unauthorized',
        protocol: 'HTTP/2.0',
        server: 'nginx',
      }),
      stage('authentication', 38, {
        keyRequired: 'yes',
        withoutKey: 'HTTP 401',
        withKey: 'HTTP 200',
      }),
      stage('models', 0, {
        count: '3',
        models: 'qwen3-coder-30b, llama-4-scout, gpt-oss-20b',
        model: 'qwen3-coder-30b',
        listed: 'yes',
      }),
      stage('tool_call', 2258, {
        model: 'qwen3-coder-30b',
        tool: 'current_time',
        called: 'current_time',
      }),
    ],
  };
}

/** The certificate of a CA the installation does not trust: TLS failed with the certificate's facts, the rest not reached. */
function failedTest(): Schema<'ConnectionTestResult'> {
  const notReached = (name: string): Stage => stage(name, 0, {}, { state: 'not_reached' });
  return {
    passed: false,
    durationMs: 61,
    stages: [
      ...connection(),
      stage(
        'tls',
        9,
        {
          names: 'models.example.com',
          issuer: 'Example Corp Internal CA',
          notAfter: '2027-06-30',
          trustStore: 'system',
        },
        {
          state: 'failed',
          reason: 'certificate_unknown_authority',
          detail:
            'tls: failed to verify certificate: x509: certificate signed by unknown authority',
        },
      ),
      notReached('http'),
      notReached('authentication'),
      notReached('models'),
      notReached('tool_call'),
    ],
  };
}

/** A list longer than Quader reads, and an endpoint that reports an error in the middle of the tool call's answer. */
function toolCallFailedTest(): Schema<'ConnectionTestResult'> {
  const passed = passedTest();
  return {
    ...passed,
    passed: false,
    stages: [
      ...passed.stages.slice(0, -2),
      stage('models', 0, {
        count: '3950',
        countCut: 'too_long',
        models: 'qwen3-coder-30b, llama-4-scout, gpt-oss-20b, …',
        model: 'qwen3-coder-30b',
        listed: 'yes',
      }),
      stage('tool_call', 1412, { model: 'qwen3-coder-30b', tool: 'current_time' }, {
        state: 'failed',
        reason: 'endpoint_error',
        detail: 'the endpoint failed: it reported an error in its stream (type server_error): the model runner has stopped',
      }),
    ],
  };
}

/** The test's stream: its start, each decided stage, then the whole result. */
export function testStream(route: Route, result: Schema<'ConnectionTestResult'>): Promise<void> {
  const start: Schema<'ConnectionTestStart'> = { stages: result.stages.map((s) => s.name) };
  const events: [string, unknown][] = [
    ['start', start],
    ...result.stages
      .filter((s) => s.state !== 'not_reached')
      .map((s): [string, unknown] => ['stage', s]),
    ['done', result],
  ];
  const body = events
    .map(([name, data]) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`)
    .join('');
  // answer-untyped: a text/event-stream, whose events' data are the API's ConnectionTestStart, ConnectionTestStage and ConnectionTestResult.
  return route.fulfill({ status: 200, contentType: 'text/event-stream', body });
}
