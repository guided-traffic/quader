import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { IdentityApi } from '../../api/identity-api';
import { FakeIdentityApi, sampleAccount } from '../../api/testing/access-fakes';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle, text } from '../../testing/screen';
import { ServiceAccountDetail } from './service-account-detail';

type Get = <A>(t: abstract new (...a: never[]) => A) => A;
const identities = (get: Get): FakeIdentityApi => get(IdentityApi) as FakeIdentityApi;

describe("The page of a service account takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it("R-AGENT-014 a repository's account takes its description and its rights, by the form its place names, and saves nothing", async () => {
    const r = await renderScreen(ServiceAccountDetail, {
      inputs: { name: 'ci', project: 'web', key: 'npm-local' },
      capabilities: ['identities:write', 'identities:read'],
      setup: (get) => void (identities(get).accounts = [sampleAccount({ id: 'sa-r', name: 'ci', project: 'web', repository: 'npm-local', actions: ['read', 'deploy'] })]),
    });
    const forms = TestBed.inject(AgentForms);
    expect(forms.target('updateServiceAccount')).toBeNull();
    const target = forms.target('updateRepositoryServiceAccount')!;
    const outcome = target.fill({ description: 'Release jobs', actions: ['overwrite', 'read', 'deploy'], name: 'other' });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['description', 'actions']);
    expect(outcome.refused).toEqual([{ member: 'name', reason: 'The account has no field for name.' }]);
    const boxes = [...r.root.querySelectorAll<HTMLInputElement>('.rights input[type="checkbox"]')];
    expect(boxes.map((b) => b.checked)).toEqual([true, false, true, true, false, false]);
    expect(target.values()).toEqual({ description: 'Release jobs', actions: ['read', 'deploy', 'overwrite'] });
    expect([...r.root.querySelectorAll('quader-agent-mark.on')].map((m) => text(m))).toHaveLength(2);
    expect(identities(r.get).calls.some((c) => c.startsWith('updateServiceAccount'))).toBe(false);
  });

  it('R-AGENT-011 a reader of the account gets every member refused with what the change needs', async () => {
    await renderScreen(ServiceAccountDetail, { inputs: { name: 'ci-bot' }, capabilities: ['identities:read'] });
    const outcome = TestBed.inject(AgentForms).target('updateServiceAccount')!.fill({ description: 'x', actions: ['read'] });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused.map((x) => x.reason)).toEqual([
      expect.stringContaining('changing it needs identities:write'),
      expect.stringContaining('changing it needs identities:write'),
    ]);
  });
});
