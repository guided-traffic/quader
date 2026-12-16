import { Page, expect } from '@playwright/test';
import { amend, answer } from './answer';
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
 * The form as stored, then Advanced open with the limits, then the test's answer with the endpoint's models, then who may use it with
 * the switch of the signed-in users off and both lists filled (answered in the browser: the seed keeps every user in, as the assistant's
 * panel of the other screens needs) and the visitors' box on; with the docs address the Helm configuration declares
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
  const test = '**/api/v1/settings/agent/test';
  await page.route(test, (r) =>
    answer<'AgentEndpointTestResult'>(r, {
      verdict: 'accepted',
      httpStatus: 200,
      models: ['qwen3-coder-30b', 'llama-4-scout', 'gpt-oss-20b'],
      modelListed: true,
      durationMs: 184,
      error: null,
    }),
  );
  await page.locator('main [data-testid="agent-test"]').click();
  await expect(page.locator('main [data-testid="agent-test-result"]')).toBeVisible();
  yield 'tested';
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
