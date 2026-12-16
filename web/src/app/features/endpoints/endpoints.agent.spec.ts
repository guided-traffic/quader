import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { EndpointsApi } from '../../api/endpoints-api';
import { FakeEndpointsApi } from '../../api/testing/fakes-catalog';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { ExposureRuleEditor } from './exposure-rule-editor';

describe("The exposure rule editor takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 a new rule takes its name, a repository the select offers and its patterns; another repository is refused with the offer', async () => {
    const { fixture, root, get } = await renderScreen(ExposureRuleEditor, { inputs: { endpoint: 'customers' } });
    await settle(fixture);
    const target = TestBed.inject(AgentForms).target('createExposureRule')!;
    const outcome = target.fill({ name: 'acme-releases', repository: 'web/generic-local', paths: { include: ['releases/**'] } });
    await settle(fixture);
    expect(outcome.set).toEqual(['name', 'repository', 'paths.include']);
    expect(root.querySelector<HTMLSelectElement>('#f-repository')!.value).toBe('web/generic-local');
    expect(root.querySelector<HTMLTextAreaElement>('#f-paths-include')!.value).toBe('releases/**');
    const wrong = target.fill({ repository: 'web/nowhere' });
    expect(wrong.set).toEqual([]);
    expect(wrong.refused[0]!.reason).toContain('web/generic-local');
    expect((get(EndpointsApi) as FakeEndpointsApi).created).toEqual([]);
  });

  it("R-AGENT-011 a stored rule refuses its name and takes the rest", async () => {
    const { fixture } = await renderScreen(ExposureRuleEditor, { inputs: { endpoint: 'customers', name: 'releases' } });
    await settle(fixture);
    const outcome = TestBed.inject(AgentForms).target('replaceExposureRule')!.fill({ name: 'other', prereleases: true });
    expect(outcome.set).toEqual(['prereleases']);
    expect(outcome.refused).toEqual([{ member: 'name', reason: "A rule's name is fixed once it is created." }]);
  });
});
