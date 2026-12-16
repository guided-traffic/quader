import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { PropertiesApi } from '../../api/properties-api';
import { FakePropertiesApi } from '../../api/testing/fakes-properties';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { ItemPropertiesBlock } from './item-properties';

const FILE = { repository: 'web-frontend/assets', path: 'fonts/inter-4.1.zip' };
const dialog = (): HTMLElement => document.querySelector('.cdk-overlay-container quader-properties-dialog') as HTMLElement;

afterEach(() => {
  for (const d of document.querySelectorAll('.cdk-overlay-container > *')) d.remove();
});

describe("The editor of an item's properties takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-014 the block opens the editor for the assistant; a fill sets a key, adds one, removes one with null and refuses a reserved key', async () => {
    const { fixture, get } = await renderScreen(ItemPropertiesBlock, {
      inputs: FILE,
      setup: (g) => (g(PropertiesApi) as FakePropertiesApi).items.set(`${FILE.repository}\n${FILE.path}`, { 'build.number': ['17'], targets: ['darwin'] }),
    });
    const forms = TestBed.inject(AgentForms);
    expect(forms.open('patchItemProperties')).toBe(true);
    await settle(fixture);
    const outcome = forms.target('patchItemProperties')!.fill({
      'build.number': ['18'],
      'qa.status': 'passed',
      targets: null,
      'npm.shasum': ['ab12'],
    });
    await settle(fixture);
    expect(outcome.set).toEqual(['build.number', 'qa.status', 'targets']);
    expect(outcome.refused.map((r) => r.member)).toEqual(['npm.shasum']);
    expect(forms.target('patchItemProperties')!.values()).toEqual({ 'build.number': ['18'], 'qa.status': ['passed'], targets: null });
    expect(dialog().querySelectorAll('quader-agent-mark.on')).toHaveLength(2);
    // Nothing was saved by the fill.
    expect((get(PropertiesApi) as FakePropertiesApi).items.get(`${FILE.repository}\n${FILE.path}`)).toEqual({ 'build.number': ['17'], targets: ['darwin'] });
  });
});
