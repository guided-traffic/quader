import { describe, expect, it } from 'vitest';
import { AgentSettingsApi } from '../../api/agent-settings-api';
import { FakeAgentSettingsApi, agentUsageRow } from '../../api/testing/fakes-agent-settings';
import { button, renderScreen, settle, text } from '../../testing/screen';
import { AgentUsagePage } from './agent-usage-page';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeAgentSettingsApi => get(AgentSettingsApi) as FakeAgentSettingsApi;

describe("The assistant's usage per user (R-AGENT-009)", () => {
  it('R-AGENT-009 shows each user and the visitors as one row with tokens in and out, the sums of the period, and asks again sorted', async () => {
    const { root, fixture, get } = await renderScreen(AgentUsagePage, {
      capabilities: ['usage:read'],
      setup: (get) =>
        (fake(get).usageRows = [
          agentUsageRow(),
          agentUsageRow({ kind: 'anonymous', ref: null, name: null, displayName: null, turns: 3, promptTokens: 900, completionTokens: 80, toolCalls: 2 }),
        ]),
    });
    const rows = [...root.querySelectorAll('tbody tr')].map((r) => text(r));
    expect(rows).toHaveLength(2);
    expect(rows[0]).toContain('Priya Raman');
    expect(rows[0]).toContain('48,200');
    expect(rows[0]).toContain('3,100');
    expect(rows[1]).toContain('Visitors who are not signed in');
    expect(text(root.querySelector('[data-testid="agent-usage-sums"]')!)).toContain('49,100');
    expect(fake(get).calls.at(-1)!.body).toEqual({ period: '7d', sort: '-promptTokens' });
    const questions = [...root.querySelectorAll<HTMLButtonElement>('th button.th-sort')].find((b) => text(b).includes('Questions'))!;
    questions.click();
    await settle(fixture);
    expect((fake(get).calls.at(-1)!.body as { sort: string }).sort).toMatch(/^-?turns$/);
  });

  it('R-AGENT-009 asks again for another period and a range of days, and says when nobody used it', async () => {
    const { root, fixture, get } = await renderScreen(AgentUsagePage, { capabilities: ['usage:read'] });
    expect(text(root)).toContain('Nobody used the assistant in this period.');
    button(root, 'Today').click();
    await settle(fixture);
    expect(fake(get).calls.at(-1)!.body).toEqual({ period: 'today', sort: '-promptTokens' });
    button(root, 'From – to').click();
    await settle(fixture);
    expect(root.querySelector('input[name="from"]')).not.toBeNull();
    button(root, 'Show').click();
    await settle(fixture);
    expect(fake(get).calls.at(-1)!.body).toMatchObject({ sort: '-promptTokens' });
    expect(Object.keys(fake(get).calls.at(-1)!.body as object)).toContain('from');
  });
});
