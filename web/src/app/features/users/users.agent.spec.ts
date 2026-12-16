import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { AgentForms } from '../../shared/agent-fill';
import { buttonByText, renderScreen, settle } from '../../testing/screen';
import { RoleBindings } from '../roles/role-bindings';
import { UserDetail } from './user-detail';

describe("The user's page takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 a group to add is named by its name, one at a time, and waits for Add; a removal is a row of its own', async () => {
    const { fixture, root } = await renderScreen(UserDetail, { inputs: { username: 'alice' } });
    const target = TestBed.inject(AgentForms).target('patchUserGroups')!;
    const outcome = target.fill({ add: ['web-team'], remove: ['ops'] });
    await settle(fixture);
    expect(outcome.set).toEqual(['add']);
    expect(outcome.refused).toEqual([{ member: 'remove', reason: 'Each manual membership has its own Remove button in its row: tell the user which one to press.' }]);
    expect(target.values()).toEqual({ add: ['web-team'] });
    expect((buttonByText(root, 'Add') as HTMLButtonElement).disabled).toBe(false);
    expect(target.fill({ add: ['a', 'b'] }).refused[0]!.reason).toContain('the name of one group');
  });

  it('R-AGENT-011 Bind to takes no member: the role and the principal are the path, and the note says what the user chooses', async () => {
    await renderScreen(RoleBindings);
    const outcome = TestBed.inject(AgentForms).target('bindRole')!.fill({ principal: 'group:web' });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused.map((r) => r.member)).toEqual(['principal']);
    expect(outcome.note).toContain('Bind to');
  });
});
