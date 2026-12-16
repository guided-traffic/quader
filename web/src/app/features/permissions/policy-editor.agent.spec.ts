import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { PolicyApi } from '../../api/authz-api';
import { FakePolicyApi } from '../../api/testing/access-fakes';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle, text } from '../../testing/screen';
import { PolicyEditor } from './policy-editor';

describe("The policy editor takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-014 a new policy takes its name, resources and entries by reference, and nothing is saved', async () => {
    const r = await renderScreen(PolicyEditor);
    const target = TestBed.inject(AgentForms).target('createPermissionPolicy')!;
    const outcome = target.fill({
      name: 'web-publish',
      resources: { repositories: ['web/*'], packages: { include: ['@web/*'] } },
      entries: [
        { principal: 'group:web', actions: ['deploy', 'read'] },
      ],
      resourceType: 'repository',
    });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['name', 'resources', 'entries']);
    expect(outcome.refused).toEqual([{ member: 'resourceType', reason: 'A policy is on repositories; there is no other resource type.' }]);
    expect(target.values()).toMatchObject({
      name: 'web-publish',
      resources: { repositories: ['web/*'], packages: { include: ['@web/*'] } },
      entries: [{ principal: 'group:web', actions: ['read', 'deploy'] }],
    });
    expect([...r.root.querySelectorAll('quader-agent-mark.on')].map((m) => text(m)).length).toBeGreaterThanOrEqual(3);
    expect((r.get(PolicyApi) as FakePolicyApi).policies.some((p) => p.name === 'web-publish')).toBe(false);
  });

  it('R-AGENT-011 an entry of an unknown principal kind or action is refused with the form it takes', async () => {
    await renderScreen(PolicyEditor);
    const outcome = TestBed.inject(AgentForms).target('createPermissionPolicy')!.fill({ entries: [{ principal: 'web', actions: ['publish'] }] });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused[0]!.reason).toContain('user:<name>, group:<name>, sa:<name>');
  });
});
