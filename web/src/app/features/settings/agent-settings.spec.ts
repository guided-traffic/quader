import { describe, expect, it } from 'vitest';
import { AgentSettingsApi } from '../../api/agent-settings-api';
import { FakeAgentSettingsApi, agentSettings } from '../../api/testing/fakes-agent-settings';
import { button, renderScreen, settle, text } from '../../testing/screen';
import { AgentSettingsPage } from './agent-settings';
import { draftOf, draftProblems, endpointAllowed, keyAskedAgain, patchOf, testOf } from './agent-settings-model';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeAgentSettingsApi => get(AgentSettingsApi) as FakeAgentSettingsApi;

function input(root: ParentNode, selector: string, value: string): void {
  const el = root.querySelector<HTMLInputElement>(selector)!;
  el.value = value;
  el.dispatchEvent(new Event('input'));
}

const stored = agentSettings({
  endpointUrl: 'https://models.example.com/v1',
  model: 'qwen3-coder',
  apiKey: { set: true },
  available: true,
});

describe("The assistant's setting of the admin area (R-AGENT-001)", () => {
  it('R-AGENT-001 the draft patches what changed, keeps the stored key, tests with it, and asks for it again on another host', () => {
    const base = draftOf(stored);
    expect(base.turns).toBe('200');
    expect(base.tokens).toBe('2000000');
    expect(patchOf(base, base, false)).toEqual({});
    expect(patchOf(base, { ...base, model: ' llama-4 ' }, false)).toEqual({ model: 'llama-4' });
    expect(patchOf(base, { ...base, clearKey: true }, false)).toEqual({ apiKey: null });
    expect(patchOf(base, { ...base, key: 'k' }, false)).toEqual({ apiKey: { value: 'k' } });
    expect(patchOf(base, { ...base, turns: '50' }, false)).toEqual({ limits: { turnsPerDay: 50 } });
    expect(patchOf(base, { ...base, docs: 'https://docs.example' }, true)).toEqual({});
    expect(testOf(base, base)).toEqual({ endpointUrl: 'https://models.example.com/v1', model: 'qwen3-coder', apiKey: { set: true } });
    expect(testOf(base, { ...base, clearKey: true })).toEqual({ endpointUrl: 'https://models.example.com/v1', model: 'qwen3-coder' });
    expect(keyAskedAgain(base, { ...base, endpoint: 'https://models.example.com/v2' })).toBe(false);
    expect(keyAskedAgain(base, { ...base, endpoint: 'https://other.example/v1' })).toBe(true);
    expect(keyAskedAgain(base, { ...base, endpoint: 'https://other.example/v1', key: 'k' })).toBe(false);
  });

  it('R-AGENT-001 an endpoint is https, or plain http to the machine itself; the limits are whole numbers in their bounds', () => {
    expect(endpointAllowed('https://models.example.com/v1')).toBe(true);
    expect(endpointAllowed('http://127.0.0.1:11434/v1')).toBe(true);
    expect(endpointAllowed('http://localhost:8080/v1')).toBe(true);
    expect(endpointAllowed('http://models.example.com/v1')).toBe(false);
    expect(endpointAllowed('https://user:pw@models.example.com/v1')).toBe(false);
    expect(endpointAllowed('https://models.example.com/v1?x=1')).toBe(false);
    const d = draftOf(stored);
    expect(draftProblems({ ...d, endpoint: 'http://models.example.com', turns: '0', tokens: '1.5' }, false).map((p) => p.kind)).toEqual([
      'endpoint',
      'turns',
      'tokens',
    ]);
    expect(draftProblems({ ...d, docs: 'ftp://docs' }, true)).toEqual([]);
  });

  it('R-AGENT-001 says the assistant is off without an endpoint, shows the default limits as values, and saves an endpoint that switches it on', async () => {
    const { root, fixture, get } = await renderScreen(AgentSettingsPage, { capabilities: ['settings:read', 'settings:write'] });
    expect(text(root.querySelector('[data-testid="agent-state"]')!)).toContain('The assistant is off: it needs an endpoint and a model.');
    expect(root.querySelector<HTMLInputElement>('input[name="turnsPerDay"]')!.value).toBe('200');
    expect(root.querySelector<HTMLInputElement>('input[name="tokensPerDay"]')!.value).toBe('2000000');
    input(root, 'input[name="endpointUrl"]', 'http://models.example.com/v1');
    await settle(fixture);
    button(root, 'Save changes').click();
    await settle(fixture);
    expect(text(root.querySelector('quader-error-summary')!)).toContain('Enter an https:// address, or http:// to the machine itself');
    expect(fake(get).calls).toEqual([]);
    input(root, 'input[name="endpointUrl"]', 'https://models.example.com/v1');
    input(root, 'input[name="model"]', 'qwen3-coder');
    input(root, 'input[name="apiKey"]', 'secret-key');
    await settle(fixture);
    button(root, 'Save changes').click();
    await settle(fixture);
    expect(fake(get).calls.at(-1)!.body).toEqual({
      endpointUrl: 'https://models.example.com/v1',
      model: 'qwen3-coder',
      apiKey: { value: 'secret-key' },
    });
    expect(text(root.querySelector('[data-testid="agent-state"]')!)).toContain('The assistant is on for every signed-in user.');
    expect(text(root)).toContain('A key is stored. Type a new one to replace it.');
    expect(root.querySelector<HTMLInputElement>('input[name="apiKey"]')!.value).toBe('');
  });

  it('R-AGENT-001 the test lists the models with the stored key and says when the model is not among them', async () => {
    const { root, fixture, get } = await renderScreen(AgentSettingsPage, {
      capabilities: ['settings:read', 'settings:write'],
      setup: (get) => (fake(get).settings = stored),
    });
    button(root, 'Test connection').click();
    await settle(fixture);
    expect(fake(get).calls.at(-1)).toEqual({
      op: 'test',
      body: { endpointUrl: 'https://models.example.com/v1', model: 'qwen3-coder', apiKey: { set: true } },
    });
    expect(text(root.querySelector('[data-testid="agent-test-result"]')!)).toContain('The endpoint answered and lists 2 models.');
    input(root, 'input[name="model"]', 'gpt-oss');
    await settle(fixture);
    button(root, 'Test connection').click();
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="agent-test-result"]')!)).toContain('The model is not among them.');
  });

  it('R-AGENT-001 a reader without settings:write sees the setting read only, and a docs address the configuration declares is fixed', async () => {
    const { root } = await renderScreen(AgentSettingsPage, {
      capabilities: ['settings:read'],
      setup: (get) => (fake(get).settings = { ...stored, docsSearchUrl: 'https://docs.example', docsSearchDeclared: true }),
    });
    expect(text(root)).not.toContain('Save changes');
    expect(text(root)).not.toContain('Test connection');
    expect(root.querySelector('fieldset.plain')!.hasAttribute('disabled')).toBe(true);
    expect(root.querySelector<HTMLInputElement>('input[name="docsSearchUrl"]')!.readOnly).toBe(true);
    expect(text(root)).toContain('A key is stored.');
    expect(text(root)).not.toContain('Type a new one');
    expect(text(root)).not.toContain('Remove the stored key');
  });
});
