import { Page, expect } from '@playwright/test';
import { answer } from './answer';
import { Api, expectStatus } from './seed';

/*
 * The assistant's setting (agent.md R-AGENT-001), through the API as the break-glass account: an endpoint, a model and a sealed key, so
 * that the page shows the assistant on and the key stored. Nothing of the profile asks the endpoint: the test's answer comes from the
 * walk, in the browser. A run of the seed that finds the setting writes it again.
 */

const setting = {
  endpointUrl: 'https://models.example.com/v1',
  model: 'qwen3-coder-30b',
  apiKey: { value: 'model-' + 'render' },
};

export async function seedAssistant(admin: Api): Promise<void> {
  await expectStatus(await admin.patch('/api/v1/settings/agent', setting, { 'If-Match': '*' }), [200], 'the assistant setting');
}

/** The form as stored, then Advanced open with the limits, then the test's answer with the endpoint's models. */
export async function* assistantSettings(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main form.agent-settings')).toBeVisible();
  yield '';
  await page.locator('main quader-disclosure.agent-advanced button').first().click();
  await expect(page.locator('main input[name="tokensPerDay"]')).toBeVisible();
  yield 'advanced';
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
}
