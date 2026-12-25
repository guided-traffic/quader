import { describe, expect, it } from 'vitest';
import { AgentSettingsApi } from '../../api/agent-settings-api';
import { FakeAgentSettingsApi, agentSettings } from '../../api/testing/fakes-agent-settings';
import { SessionStore } from '../../core/session-store';
import { browserStorage, button, renderScreen, settle, text } from '../../testing/screen';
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
  it('R-AGENT-001 the draft patches what changed, keeps the stored key, tests with it, and asks for it again at another address', () => {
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
    expect(keyAskedAgain(base, { ...base, endpoint: 'https://models.example.com:443/v1' })).toBe(false);
    expect(keyAskedAgain(base, { ...base, endpoint: 'https://models.example.com:8443/v1' })).toBe(true);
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

  it('R-AGENT-001 R-UI-288 the test sends the stored key and shows its stages, the failed one with its reason', async () => {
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
    const result = (): Element => root.querySelector('[data-testid="agent-test-result"]')!;
    expect(text(result())).toContain('The connection works: 8 stages passed');
    expect(result().querySelectorAll('li.stage')).toHaveLength(8);
    const passed = fake(get).testResult;
    fake(get).testResult = {
      ...passed,
      passed: false,
      stages: passed.stages.map((s, i) =>
        i < 6
          ? s
          : i === 6
            ? { ...s, state: 'failed', reason: 'model_not_listed', detail: 'the endpoint lists 2 models' }
            : { ...s, state: 'not_reached', facts: [] },
      ),
    };
    input(root, 'input[name="model"]', 'gpt-oss');
    await settle(fixture);
    button(root, 'Test connection').click();
    await settle(fixture);
    expect(text(result())).toContain('Failed at stage 7 of 8: Models');
    expect(text(result())).toContain('The endpoint does not list the chosen model.');
    expect(result().querySelector('[data-stage="tool_call"]')!.classList).toContain('state-not_reached');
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

  it('R-AGENT-001 the hint of an empty docs address stands only under a field that can be emptied', async () => {
    const declared = await renderScreen(AgentSettingsPage, {
      capabilities: ['settings:read', 'settings:write'],
      setup: (get) => (fake(get).settings = { ...stored, docsSearchUrl: 'https://docs.example', docsSearchDeclared: true }),
    });
    expect(text(declared.root)).not.toContain('Empty: the assistant does not search the manual.');
    const free = await renderScreen(AgentSettingsPage, { capabilities: ['settings:read', 'settings:write'] });
    expect(text(free.root)).toContain('Empty: the assistant does not search the manual.');
  });
});

describe('Who may use the assistant (R-AGENT-001, R-AGENT-002)', () => {
  it('R-AGENT-001 the draft patches the switches and the lists apart, as references, and the limits of the visitors and the retention', () => {
    const base = draftOf(stored);
    expect(base.signedIn).toBe(true);
    expect(base.anonymous).toBe(false);
    expect(base.retention).toBe('90');
    expect(patchOf(base, { ...base, signedIn: false, allow: ['group:helpers'] }, false)).toEqual({
      access: { signedIn: false, allow: ['group:helpers'] },
    });
    expect(patchOf(base, { ...base, deny: ['user:bob'] }, false)).toEqual({ access: { deny: ['user:bob'] } });
    expect(patchOf(base, { ...base, anonymous: true, anonTurns: '5', retention: '30' }, false)).toEqual({
      access: { anonymous: true },
      limits: { usageRetentionDays: 30, anonymous: { turnsPerHour: 5 } },
    });
    const listed = draftOf({ ...stored, access: { ...stored.access, deny: [{ ref: 'user:bob', kind: 'user', name: 'bob', displayName: 'Bob' }] } });
    expect(patchOf(listed, { ...listed, deny: ['user:bob'] }, false)).toEqual({});
    expect(draftProblems({ ...base, retention: '731', anonTurns: '0', anonTokens: '999', anonAtOnce: '101' }, false).map((p) => p.field)).toEqual([
      'retention',
      'anonTurns',
      'anonTokens',
      'anonAtOnce',
    ]);
  });

  it('R-AGENT-001 the allow list shows only with the switch off; the deny list stays folded while empty and opens with its entries', async () => {
    const { root, fixture, get } = await renderScreen(AgentSettingsPage, {
      capabilities: ['settings:read', 'settings:write'],
      setup: (get) =>
        (fake(get).settings = { ...stored, access: { ...stored.access, deny: [{ ref: 'user:bob', kind: 'user', name: 'bob', displayName: 'Bob' }] } }),
    });
    expect(root.querySelector('#agent-allow')).toBeNull();
    expect(text(root.querySelector('.deny')!)).toContain('Kept out (1)');
    expect(text(root.querySelector('#agent-deny')!)).toContain('Bob');
    const box = root.querySelector<HTMLInputElement>('#agent-access quader-checkbox input')!;
    box.click();
    await settle(fixture);
    expect(root.querySelector('#agent-allow')).not.toBeNull();
    button(root, 'Save changes').click();
    await settle(fixture);
    expect(fake(get).calls.at(-1)!.body).toEqual({ access: { signedIn: false } });
    expect(text(root.querySelector('[data-testid="agent-state"]')!)).toContain('The assistant is on for the users and groups on its list.');
  });

  it("R-AGENT-002 the visitors' box says why it cannot be switched on while the default endpoint admits no anonymous request", async () => {
    const { root } = await renderScreen(AgentSettingsPage, {
      capabilities: ['settings:read', 'settings:write'],
      setup: (get) => (fake(get).settings = { ...stored, access: { ...stored.access, anonymousAvailable: false } }),
    });
    const boxes = root.querySelectorAll<HTMLInputElement>('#agent-access quader-checkbox input');
    const visitors = boxes[boxes.length - 1]!;
    expect(visitors.getAttribute('aria-disabled')).toBe('true');
    const reason = document.getElementById(visitors.getAttribute('aria-describedby') ?? '');
    expect(reason?.textContent).toContain('From the Helm configuration: endpoints.default.auth.anonymous is off');
  });

  it('R-AGENT-009 the link to what each user used shows for usage:read alone', async () => {
    const reader = await renderScreen(AgentSettingsPage, { capabilities: ['settings:read', 'usage:read'] });
    expect(reader.root.querySelector('[data-testid="agent-usage-link"]')).not.toBeNull();
    const other = await renderScreen(AgentSettingsPage, { capabilities: ['settings:read'] });
    expect(other.root.querySelector('[data-testid="agent-usage-link"]')).toBeNull();
  });
});

describe("The assistant's setting after a recent sign-in (R-API-007, R-UI-042)", () => {
  it('R-UI-042 R-UI-043 keeps what changed without the typed key, fills it in again, once, and says that the key is typed again', async () => {
    browserStorage.clear('session');
    const drafts = (): string[][] => browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'));
    const open = () =>
      renderScreen(AgentSettingsPage, { capabilities: ['settings:read', 'settings:write'], setup: (get) => (fake(get).settings = stored) });
    const first = await open();
    input(first.root, 'input[name="endpointUrl"]', 'https://ops:hunter2@other.example/v1');
    input(first.root, 'input[name="turnsPerDay"]', '50');
    input(first.root, 'input[name="apiKey"]', 'secret-key');
    await settle(first.fixture);
    first.get(SessionStore).markReauthRequired();
    await settle(first.fixture);
    expect(drafts().map(([k, v]) => [k, JSON.parse(v!)])).toEqual([
      ['quader.draft:/#assistant', { endpoint: 'https://other.example/v1', turns: '50', keyTyped: true }],
    ]);

    const { root } = await open();
    const value = (name: string): string => root.querySelector<HTMLInputElement>(`input[name="${name}"]`)!.value;
    expect(['endpointUrl', 'model', 'turnsPerDay', 'apiKey'].map(value)).toEqual(['https://other.example/v1', 'qwen3-coder', '50', '']);
    expect(text(root.querySelector('[data-testid="agent-key-lost"]')!)).toContain('type it again');
    expect(root.querySelector('.agent-advanced button')!.getAttribute('aria-expanded')).toBe('true');
    expect(drafts()).toEqual([]);
  });
});
