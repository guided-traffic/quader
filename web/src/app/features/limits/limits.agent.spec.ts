import { Component, inject } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { LimitsApi } from '../../api/limits-api';
import { FakeLimitsApi } from '../../api/testing/fakes-limits';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle, type } from '../../testing/screen';
import { LimitModeLine } from './limit-mode';
import { LimitsProjectsTab } from './limits-projects-tab';
import { LimitsRulesTab } from './limits-rules-tab';
import { LimitsSettingsState } from './limits-state';
import { LimitProfileEditor } from './profile-editor';
import { RepositoryLimitsSection } from './repository-limits-section';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const WRITER = ['limits:read', 'usage:read', 'settings:read', 'limits:write'];
const marked = (root: ParentNode): number => root.querySelectorAll('quader-agent-mark.on').length;

/** The tab Rules with the frame's shared settings, as the frame provides them. */
@Component({
  selector: 'quader-test-rules',
  imports: [LimitModeLine, LimitsRulesTab],
  providers: [LimitsSettingsState],
  template: `<quader-limit-mode [canWrite]="true" (loaded)="state.settings.set($event)" /><quader-limits-rules-tab />`,
})
class RulesWithMode {
  readonly state = inject(LimitsSettingsState);
}

describe("The forms of the download limits take the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 the rule dialog opens for the assistant and takes whom, the profile first, a figure in bytes and the note; nothing is saved', async () => {
    const { fixture, get } = await renderScreen(RulesWithMode, { capabilities: WRITER });
    const forms = TestBed.inject(AgentForms);
    expect(forms.open('createInstanceLimitAssignment')).toBe(true);
    await settle(fixture);
    const outcome = forms.target('createInstanceLimitAssignment')!.fill({
      overrides: { uncachedBytesPerHour: 40_000_000_000 },
      note: 'Night jobs.',
      who: { kind: 'group', group: 'web' },
      profile: 'restricted',
      bogus: 1,
    });
    await settle(fixture);
    // Whom and the profile first, whatever order the model gave: the profile's figures would otherwise replace the override.
    expect(outcome.set).toEqual(['who', 'profile', 'note', 'overrides.uncachedBytesPerHour']);
    expect(outcome.refused.map((r) => r.member)).toEqual(['bogus']);
    const dialog = overlay().querySelector('quader-limit-rule-dialog') as HTMLElement;
    expect(dialog.querySelectorAll<HTMLInputElement>('input[name="uncachedBytesPerHour"]')[0]!.value).toBe('40');
    expect(marked(dialog)).toBe(4);
    expect((get(LimitsApi) as FakeLimitsApi).calls.filter((c) => c.startsWith('createRule'))).toEqual([]);
  });

  it('R-AGENT-011 a new profile takes its name, its key follows it, and a figure in requests; Unlimited takes no figure', async () => {
    const created = await renderScreen(LimitProfileEditor, { capabilities: WRITER });
    const forms = TestBed.inject(AgentForms);
    const outcome = forms.target('createLimitProfile')!.fill({ figures: { requestsPerSecond: 10 }, name: 'Nightly mirrors' });
    await settle(created.fixture);
    expect(outcome.set).toEqual(['name', 'figures.requestsPerSecond']);
    expect(created.root.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('nightly-mirrors');
    expect(created.root.querySelector<HTMLInputElement>('input[name="requestsPerSecond"]')!.value).toBe('10');
    expect(marked(created.root)).toBe(2);
    expect((created.get(LimitsApi) as FakeLimitsApi).calls.filter((c) => c.startsWith('createProfile'))).toEqual([]);

    await renderScreen(LimitProfileEditor, { capabilities: WRITER, inputs: { key: 'unlimited' } });
    const unlimited = TestBed.inject(AgentForms).target('replaceLimitProfile')!.fill({ figures: { requestsPerSecond: 10 } });
    expect(unlimited.set).toEqual([]);
    expect(unlimited.refused[0]?.reason).toContain('Unlimited is always unlimited');
  });

  it("R-AGENT-011 Add maximum opens for the assistant; the dialog takes the profile and says the project is the dialog's", async () => {
    const { fixture } = await renderScreen(LimitsProjectsTab, { capabilities: WRITER });
    const forms = TestBed.inject(AgentForms);
    expect(forms.open('setLimitProjectMaximum')).toBe(true);
    await settle(fixture);
    const outcome = forms.target('setLimitProjectMaximum')!.fill({ project: 'web', profile: 'standard' });
    await settle(fixture);
    expect(outcome.set).toEqual(['profile']);
    expect(outcome.refused).toEqual([{ member: 'project', reason: expect.stringContaining('The maximum is set for the project') }]);
    expect(forms.open('deleteLimitProjectMaximum')).toContain('own button in its row');
  });

  it('R-AGENT-014 a ceiling is filled in bytes and shown in GB, marked until its class is saved', async () => {
    const { fixture, root } = await renderScreen(RepositoryLimitsSection, {
      capabilities: ['limits:write', 'limits:read'],
      inputs: { project: 'platform', repository: 'dockerhub', remote: true },
    });
    const outcome = TestBed.inject(AgentForms).target('replaceLimitCeilings')!.fill({ anonymous: { uncachedBytesPerHour: 5_000_000_000 } });
    await settle(fixture);
    expect(outcome.set).toEqual(['anonymous.uncachedBytesPerHour']);
    const gb = root.querySelector<HTMLInputElement>('#ceiling-anonymous-gb')!;
    expect(gb.value).toBe('5');
    expect(marked(root)).toBe(1);
    type(gb, '6');
    await settle(fixture);
    expect(marked(root)).toBe(0);
  });
});
