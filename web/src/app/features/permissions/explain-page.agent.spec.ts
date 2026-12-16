import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { ExplainApi } from '../../api/explain-api';
import { FakeExplainApi } from '../../api/testing/fakes-explain';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { ExplainPage } from './explain-page';

describe("The explainer of access takes the assistant's fill (R-AGENT-005, R-AGENT-011)", () => {
  it("R-AGENT-005 a token's ID is no secret: the question takes it, shows it in the token's field and asks nothing", async () => {
    const r = await renderScreen(ExplainPage);
    const id = '0193f5a2-7c4e-7b1a-9d2e-3f4a5b6c7d8e';
    const outcome = TestBed.inject(AgentForms).target('explainPermissions')!.fill({ token: id, actions: ['deploy'], repository: 'web/npm-internal' });
    await settle(r.fixture);
    expect(outcome).toEqual({ set: ['token', 'actions', 'repository'], refused: [] });
    expect(r.root.querySelector<HTMLInputElement>('input[name="token"]')!.value).toBe(id);
    expect(r.root.querySelectorAll('quader-agent-mark.on')).toHaveLength(3);
    expect((r.get(ExplainApi) as FakeExplainApi).asked).toEqual([]);
  });

  it('R-AGENT-011 a token named by its value instead of its ID is refused with what the field takes', async () => {
    await renderScreen(ExplainPage);
    const outcome = TestBed.inject(AgentForms).target('explainPermissions')!.fill({ token: 'qdr_pat_abc' });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused).toEqual([{ member: 'token', reason: "token takes a token's ID, a UUID as a list of tokens shows it." }]);
  });
});
