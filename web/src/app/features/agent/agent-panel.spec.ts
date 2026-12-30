import { Component, DestroyRef, inject, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { AgentApi, AgentMessage, AgentView, eventOf } from '../../api/agent-api';
import { EventReader } from '../../api/event-stream';
import { ApiError } from '../../api/problem';
import { FakeAgentApi, actionTurn, answerTurn } from '../../api/testing/fakes-agent';
import { FakeSessionApi } from '../../api/testing/fakes';
import { SessionApi } from '../../api/session-api';
import { agentHistoryKey } from '../../core/agent-history-key';
import { LIVE_IDLE_MS } from '../../core/live-refresh';
import { AgentStatus } from '../../core/agent-status';
import { SessionStore } from '../../core/session-store';
import { BrowserStorage } from '../../core/storage';
import { AgentForms, AgentMark, AgentMarks, withoutSecrets } from '../../shared/agent-fill';
import { button, renderScreen, settle, text } from '../../testing/screen';
import { AgentChat, LEFT_OUT, MAX_TURN_BYTES, MAX_TURN_MESSAGES, completed, entriesOf, sendable } from './agent-chat';
import { blocks } from './agent-markdown';
import { AgentPanel } from './agent-panel';
import { AgentViewer } from './agent-view';

const ALICE = '00000000-0000-0000-0000-000000000001';
const BOB = '00000000-0000-0000-0000-000000000002';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeAgentApi => get(AgentApi) as FakeAgentApi;

async function panel(setup?: (agent: FakeAgentApi, get: Get) => void) {
  new BrowserStorage().clear('local');
  const r = await renderScreen(AgentPanel, {
    setup: (get) => {
      fake(get).isAvailable = true;
      setup?.(fake(get), get);
    },
  });
  await TestBed.inject(AgentStatus).refresh();
  await settle(r.fixture);
  return r;
}

/** The panel of a user whose browser keeps a conversation. */
async function panelKeeping() {
  const r = await renderScreen(AgentPanel, { setup: (get) => (fake(get).isAvailable = true) });
  await TestBed.inject(AgentStatus).refresh();
  await settle(r.fixture);
  return r;
}

async function ask(r: Awaited<ReturnType<typeof panel>>, question: string): Promise<void> {
  const field = r.root.querySelector<HTMLTextAreaElement>('#agent-field')!;
  field.value = question;
  field.dispatchEvent(new Event('input'));
  button(r.root, 'Send').click();
  await settle(r.fixture);
}

describe('The assistant panel (R-AGENT-013)', () => {
  it('R-AGENT-013 starts empty with what the assistant does, names no service, has no settings, and keeps the keys\' hint on Send\'s line', async () => {
    const r = await panel();
    const intro = text(r.root.querySelector('[data-testid="agent-intro"]')!);
    expect(intro).toContain('It never saves: you check a form and save it yourself.');
    expect(intro).not.toContain('service');
    const hint = r.root.querySelector('#agent-field-hint')!;
    expect(text(hint)).toBe('Enter sends, Shift+Enter starts a new line.');
    expect(hint.parentElement).toBe(button(r.root, 'Send').parentElement);
    expect(r.root.querySelector('#agent-field')!.getAttribute('aria-describedby')).toBe('agent-field-hint');
    expect(r.root.querySelector('[data-testid="agent-visitor"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="agent-new"]')).toBeNull();
    expect(r.root.querySelectorAll('select, input[type="checkbox"], quader-disclosure')).toHaveLength(0);
  });

  it('R-AGENT-013 the answer streams in with the spinner, then stands as the assistant\'s message', async () => {
    const r = await panel((agent) => (agent.turns = [{ ...answerTurn('Your project **web** holds `npm-local`.'), hold: 1 }]));
    await ask(r, 'Which repositories does web hold?');
    expect(text(r.root.querySelector('[data-testid="agent-question"]')!)).toBe('Which repositories does web hold?');
    expect(r.root.querySelector('[data-testid="agent-streaming"]')).not.toBeNull();
    expect(text(r.root.querySelector('quader-loading[data-testid="agent-wait"]')!)).toBe('Waiting for the answer.');
    expect(r.root.querySelector<HTMLButtonElement>('[data-testid="agent-send"]')!.disabled).toBe(true);
    fake(r.get).release();
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="agent-wait"]')).toBeNull();
    const answer = r.root.querySelector('[data-testid="agent-answer"]')!;
    expect(text(answer)).toBe('Your project web holds npm-local.');
    expect(answer.querySelector('strong')?.textContent).toBe('web');
    expect(fake(r.get).sent[0]?.messages).toEqual([{ role: 'user', content: 'Which repositories does web hold?' }]);
  });

  it('R-AGENT-009 R-AGENT-013 a spent budget says when it returns; a running turn and the assistant off say so', async () => {
    const limit = new ApiError(429, { code: 'agent_limit_reached', status: 429 }, null, 5 * 3600 + 120);
    const r = await panel((agent) => {
      agent.turns = [{ refusal: limit }, { refusal: new ApiError(409, { code: 'agent_turn_running' }, null) }, { refusal: new ApiError(409, { code: 'agent_off' }, null) }];
    });
    await ask(r, 'Hello');
    expect(text(r.root.querySelector('[data-testid="agent-refusal"]')!).replace(/\s/g, ' ')).toMatch(
      /^You have used the assistant.s budget for today\. It returns at midnight UTC, in 5 h 2 min\.$/,
    );
    await ask(r, 'Hello again');
    expect(text(r.root.querySelector('[data-testid="agent-refusal"]')!)).toContain('Your previous question is still being answered');
    await ask(r, 'Still there?');
    expect(text(r.root.querySelector('[data-testid="agent-off"]')!)).toContain('The assistant is off');
    expect(TestBed.inject(AgentStatus).available()).toBe(false);
    expect(r.root.querySelector<HTMLTextAreaElement>('#agent-field')!.disabled).toBe(true);
  });

  it('R-AGENT-008 New conversation clears the conversation and its key', async () => {
    const r = await panel();
    await ask(r, 'Hello');
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toContain('Hello');
    button(r.root, 'New conversation').click();
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="agent-question"]')).toBeNull();
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toBeNull();
  });

  it('R-UI-213 R-AGENT-013 the button goes and comes without a reload when an administrator turns the assistant off and on', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await panel();
      const status = TestBed.inject(AgentStatus);
      expect(status.available()).toBe(true);
      fake(r.get).isAvailable = false;
      vi.advanceTimersByTime(LIVE_IDLE_MS);
      await settle(r.fixture);
      expect(status.available()).toBe(false);
      fake(r.get).isAvailable = true;
      vi.advanceTimersByTime(LIVE_IDLE_MS);
      await settle(r.fixture);
      expect(status.available()).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('The button and the panel for every caller the setting lets in (R-AGENT-001, R-AGENT-013)', () => {
  it('R-AGENT-013 the button shows only while the assistant is on and for this user; the deny list takes it away', async () => {
    const r = await panel();
    const status = TestBed.inject(AgentStatus);
    expect([status.available(), status.usable()]).toEqual([true, true]);
    fake(r.get).isAllowed = false;
    await status.refresh();
    expect([status.available(), status.usable()]).toEqual([true, false]);
    await settle(r.fixture);
    expect(text(r.root.querySelector('[data-testid="agent-not-allowed"]')!)).toContain('The assistant is not available to you');
    expect(r.root.querySelector<HTMLTextAreaElement>('#agent-field')!.disabled).toBe(true);
  });

  it('R-AGENT-013 a turn refused 403 agent_not_allowed takes the button away at once', async () => {
    const r = await panel((agent) => (agent.turns = [{ refusal: new ApiError(403, { code: 'agent_not_allowed' }, null) }]));
    await ask(r, 'Hello');
    expect(TestBed.inject(AgentStatus).usable()).toBe(false);
    expect(r.root.querySelector('[data-testid="agent-not-allowed"]')).not.toBeNull();
  });

  it('R-AGENT-002 R-AGENT-013 a visitor sees the button while the setting lets visitors in, is told what needs a sign-in, and keeps nothing in the browser', async () => {
    new BrowserStorage().clear('local');
    new BrowserStorage().clear('session');
    const r = await renderScreen(AgentPanel, {
      setup: (get) => {
        (get(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, { code: 'unauthenticated', status: 401 }, null);
        fake(get).isAvailable = true;
        fake(get).isAllowed = false;
      },
    });
    const status = TestBed.inject(AgentStatus);
    await TestBed.inject(SessionStore).load();
    await status.refresh();
    expect([status.visitor(), status.usable()]).toEqual([true, false]);
    fake(r.get).isAllowed = true;
    await status.refresh();
    await settle(r.fixture);
    expect(status.usable()).toBe(true);
    expect(text(r.root.querySelector('[data-testid="agent-visitor"]')!)).toBe(
      'You are not signed in: the assistant prepares nothing that needs a sign-in, such as a new repository. The conversation stays on this page only, until you reload or close it.',
    );
    await ask(r, 'Which public npm repositories are there?');
    expect(TestBed.inject(AgentChat).entries().map((e) => e.kind)).toEqual(['user', 'assistant']);
    expect(fake(r.get).sent).toHaveLength(1);
    const storage = TestBed.inject(BrowserStorage);
    const kept = [...storage.entries('local'), ...storage.entries('session')].map(([k]) => k).filter((k) => k.startsWith('quader.agent'));
    expect(kept).toEqual([]);
  });

  it('R-AGENT-002 each turn carries the page and the views opened since the previous turn, by the registry\'s routes, once', async () => {
    const r = await panel();
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/projects');
    await router.navigateByUrl('/projects/web/repositories?tab=x');
    await router.navigateByUrl('/projects/web/repositories/npm-local/settings');
    await ask(r, 'What is this?');
    await ask(r, 'And now?');
    const [first, second] = fake(r.get).sent;
    expect(first?.view).toMatchObject({
      route: '/projects/{project}/repositories/{key}/settings',
      params: { project: 'web', key: 'npm-local' },
      trail: [
        { title: '', route: '/projects', params: {} },
        { title: '', route: '/projects/{project}/repositories', params: { project: 'web' } },
      ],
    });
    expect(typeof first?.view.title).toBe('string');
    expect(second?.view.trail).toEqual([]);
    // The question the browser keeps is the user's text alone: the view is the server's to word (R-AGENT-007).
    expect(second?.messages[0]).toEqual({ role: 'user', content: 'What is this?' });
  });
});

describe('The conversation in the browser (R-AGENT-008)', () => {
  it('R-AGENT-008 is kept per user, gone after sign-out, and a second user starts empty', async () => {
    const r = await panel();
    await ask(r, 'What is a virtual repository?');
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toContain('virtual repository');
    await TestBed.inject(SessionStore).signOut();
    await settle(r.fixture);
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toBeNull();
    expect(TestBed.inject(AgentChat).history()).toEqual([]);
    const session = TestBed.inject(SessionApi) as FakeSessionApi;
    session.whoamiResult = { ...session.whoamiResult, principal: { kind: 'user', name: 'bob', id: BOB } } as typeof session.whoamiResult;
    await TestBed.inject(SessionStore).load();
    await settle(r.fixture);
    expect(TestBed.inject(AgentChat).entries()).toEqual([]);
  });

  it('R-AGENT-008 a session the server ends during use (401 session_expired) removes the conversation as a sign-out does', async () => {
    const r = await panel();
    await ask(r, 'Hello');
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toContain('Hello');
    const session = TestBed.inject(SessionApi) as FakeSessionApi;
    session.whoamiResult = new ApiError(401, { code: 'session_expired', status: 401 }, null);
    await TestBed.inject(SessionStore).refreshWhoami();
    await settle(r.fixture);
    expect(TestBed.inject(SessionStore).ended()).toBe(true);
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toBeNull();
    expect(TestBed.inject(AgentChat).history()).toEqual([]);
  });

  it('R-AGENT-008 a load that finds the session ended, or none, removes every conversation a closed tab left', async () => {
    const storage = new BrowserStorage();
    for (const code of ['session_expired', 'unauthenticated']) {
      storage.set('local', agentHistoryKey(ALICE), '[{"role":"user","content":"Hello"}]');
      storage.set('local', 'quader.other', 'kept');
      TestBed.resetTestingModule();
      await renderScreen(AgentPanel, {
        setup: (get) => ((get(SessionApi) as FakeSessionApi).whoamiResult = new ApiError(401, { code, status: 401 }, null)),
      });
      await TestBed.inject(SessionStore).load();
      expect(storage.get('local', agentHistoryKey(ALICE))).toBeNull();
      expect(storage.get('local', 'quader.other')).toBe('kept');
    }
    storage.clear('local');
  });

  it('R-AGENT-008 a load signed in as another user removes the conversation the last one left without signing out', async () => {
    const storage = new BrowserStorage();
    storage.clear('local');
    storage.set('local', agentHistoryKey(BOB), '[{"role":"user","content":"Hello"}]');
    const r = await renderScreen(AgentPanel);
    await TestBed.inject(SessionStore).load();
    await settle(r.fixture);
    expect(storage.get('local', agentHistoryKey(BOB))).toBeNull();
  });

  it('R-AGENT-008 a sign-out in another tab removes the key here too', async () => {
    const r = await panel();
    await ask(r, 'Hello');
    const other = new BroadcastChannel('quader-session');
    other.postMessage('signed-out');
    other.close();
    await new Promise((resolve) => setTimeout(resolve, 50));
    await settle(r.fixture);
    expect(new BrowserStorage().get('local', agentHistoryKey(ALICE))).toBeNull();
  });

  it('R-AGENT-008 a stored conversation comes back for its user, and an unreadable one is none', async () => {
    new BrowserStorage().clear('local');
    new BrowserStorage().set('local', agentHistoryKey(ALICE), JSON.stringify([{ role: 'user', content: 'Kept' }]));
    await renderScreen(AgentPanel);
    expect(TestBed.inject(AgentChat).entries()).toEqual([{ kind: 'user', text: 'Kept' }]);
    new BrowserStorage().set('local', agentHistoryKey(ALICE), '{not json');
    expect(entriesOf([])).toEqual([]);
  });

  it('R-AGENT-002 a call the browser did not answer gets a tool message before the next question', () => {
    const history = [
      { role: 'user' as const, content: 'Fill it' },
      { role: 'assistant' as const, content: '', tool_calls: [{ id: 'c1', type: 'function' as const, function: { name: 'form_fill', arguments: '{}' } }] },
    ];
    const out = completed(history);
    expect(out).toHaveLength(3);
    expect(out[2]).toMatchObject({ role: 'tool', tool_call_id: 'c1' });
    expect(completed(out)).toEqual(out);
  });
});

const bytes = (value: unknown): number => new TextEncoder().encode(JSON.stringify(value)).length;
const question = (content: string): AgentMessage => ({ role: 'user', content });
const answered = (content: string): AgentMessage => ({ role: 'assistant', content });
/** A message that calls the tool `name` once for each result, and the results. */
const called = (id: string, name: string, ...results: string[]): AgentMessage[] => [
  {
    role: 'assistant',
    content: '',
    tool_calls: results.map((_, i) => ({ id: `${id}${i}`, type: 'function' as const, function: { name, arguments: '{}' } })),
  },
  ...results.map((content, i): AgentMessage => ({ role: 'tool', tool_call_id: `${id}${i}`, content })),
];

describe('What a turn takes of a long conversation (R-AGENT-008)', () => {
  const view = { title: 'Projects', route: '/projects', params: {}, query: {}, forms: [], trail: [] } satisfies AgentView;
  const kib = (n: number): string => 'x'.repeat(n * 1024);
  const sent = (history: readonly AgentMessage[]) => {
    const out = sendable(history, view);
    expect(out.messages.at(-1)).toEqual(history.at(-1));
    return { ...out, size: bytes({ messages: out.messages, view }) };
  };

  it('R-AGENT-008 the turn after an action with many results is one the server takes', async () => {
    const results = Array.from({ length: 31 }, () => '"'.repeat(32 * 1024));
    const [calls, ...answers] = called('r', 'api_read', ...results);
    const action = { id: 'go', type: 'function' as const, function: { name: 'ui_navigate', arguments: '{"route":"/projects"}' } };
    const messages = [{ ...calls!, tool_calls: [...calls!.tool_calls!, action] }, ...answers];
    const r = await panel((agent) => {
      agent.turns = [
        {
          events: [
            { kind: 'action', action: { id: 'go', tool: 'ui_navigate', arguments: { route: '/projects' } } },
            { kind: 'done', awaiting: true, messages },
          ],
        },
        answerTurn('Here they are.'),
      ];
    });
    await ask(r, 'Which packages are the largest?');
    const second = fake(r.get).sent[1]!;
    expect(bytes(second)).toBeLessThanOrEqual(MAX_TURN_BYTES);
    expect(second.messages.at(-1)).toMatchObject({ role: 'tool', tool_call_id: 'go' });
    const asked = second.messages.flatMap((m) => m.tool_calls ?? []).map((c) => c.id);
    expect(second.messages.filter((m) => m.role === 'tool').map((m) => m.tool_call_id)).toEqual(asked);
    // The conversation the browser keeps and shows is whole.
    expect(TestBed.inject(AgentChat).history()[2]).toEqual(answers[0]);
    expect(r.root.querySelector('[data-testid="agent-left-out"]')).toBeNull();
  });

  it('R-AGENT-008 a conversation a turn takes is sent as it is', () => {
    const history = [question('a'), ...called('r', 'api_read', kib(32)), answered('b'), question('c')];
    expect(sent(history)).toMatchObject({ messages: history, leftOut: 0 });
  });

  it('R-AGENT-008 the oldest tool results go first, as many as needed, and an action keeps its own', () => {
    const history = [
      question('a'),
      ...called('go', 'ui_navigate', JSON.stringify({ done: true, path: `/${kib(1)}` })),
      ...called('r', 'api_read', kib(500), kib(500)),
      ...called('s', 'api_read', kib(500)),
      question('b'),
    ];
    const out = sent(history);
    expect(out.size).toBeLessThanOrEqual(MAX_TURN_BYTES);
    expect(out.leftOut).toBe(0);
    const tools = out.messages.filter((m) => m.role === 'tool').map((m) => m.content);
    expect(tools).toEqual([history[2]!.content, LEFT_OUT, kib(500), kib(500)]);
  });

  it('R-AGENT-008 then the oldest questions go with their answers', () => {
    const history = [question('a'), answered(kib(600)), question('b'), ...called('r', 'api_read', kib(32)), answered(kib(600)), question('c')];
    const out = sent(history);
    expect(out.size).toBeLessThanOrEqual(MAX_TURN_BYTES);
    expect(out).toMatchObject({ leftOut: 1, messages: [question('b'), {}, { content: LEFT_OUT }, {}, question('c')] });
  });

  it('R-AGENT-008 more messages than a turn takes leave out the oldest questions and no result', () => {
    const rounds = Array.from({ length: 167 }, (_, i) => [question(`${i}`), ...called(`r${i}-`, 'api_read', kib(1))]).flat();
    const history = rounds.slice(0, MAX_TURN_MESSAGES + 1);
    const out = sent(history);
    expect(out).toMatchObject({ leftOut: 1, messages: history.slice(3) });
  });

  it('R-AGENT-008 one question alone stays, also where its own answers are more than a turn takes', () => {
    const history = [question('a'), answered(kib(1100)), ...called('r', 'api_read', kib(32))];
    expect(sendable(history, view)).toMatchObject({ leftOut: 0, messages: [question('a'), {}, {}, { content: LEFT_OUT }] });
  });

  it('R-AGENT-008 the panel marks the first question the assistant reads, also after a reload, and a new conversation has no mark', async () => {
    const r = await panel((agent) => (agent.turns = [answerTurn(kib(600)), answerTurn(kib(600)), answerTurn('Three.')]));
    const mark = (): Element | null => r.root.querySelector('[data-testid="agent-left-out"]');
    await ask(r, 'First?');
    await ask(r, 'Second?');
    expect(mark()).toBeNull();
    await ask(r, 'Third?');
    expect(text(mark()!)).toBe('The assistant no longer reads the questions above this line: the conversation is longer than it can take.');
    expect(text(mark()!.nextElementSibling!)).toBe('Second?');
    expect(r.root.querySelectorAll('[data-testid="agent-question"]')).toHaveLength(3);
    const kept = new BrowserStorage().get('local', agentHistoryKey(ALICE))!;

    button(r.root, 'New conversation').click();
    await settle(r.fixture);
    expect(mark()).toBeNull();

    new BrowserStorage().set('local', agentHistoryKey(ALICE), kept);
    TestBed.resetTestingModule();
    const again = await renderScreen(AgentPanel);
    expect(text(again.root.querySelector('[data-testid="agent-left-out"]')!.nextElementSibling!)).toBe('Second?');
  });

  it('R-AGENT-008 a question that gathered more than a turn takes says what helps', async () => {
    const large = new ApiError(413, { code: 'payload_too_large', status: 413 }, null);
    const many = new ApiError(422, { code: 'validation_failed', status: 422, errors: [{ pointer: '/messages', code: 'invalid_value' }] }, null);
    const r = await panel((agent) => (agent.turns = [{ refusal: large }, { refusal: many }]));
    for (const q of ['Everything?', 'All of it?']) {
      await ask(r, q);
      expect(text(r.root.querySelector('[data-testid="agent-refusal"]')!)).toBe(
        'This question has gathered more than the assistant can take. Start a new conversation and ask more narrowly.',
      );
    }
  });

  it('R-AGENT-008 local storage that takes no more keeps the conversation with its oldest results replaced', async () => {
    const storage = new BrowserStorage();
    storage.clear('local');
    const history = [question('a'), ...called('r', 'api_read', kib(900), kib(900)), answered('b')];
    storage.set('local', agentHistoryKey(ALICE), JSON.stringify(history));
    const r = await panelKeeping();
    const set = vi.spyOn(TestBed.inject(BrowserStorage), 'set').mockReturnValueOnce(false);
    await ask(r, 'c');
    expect(set).toHaveBeenCalledTimes(3); // the question whole, then shortened; the answer
    const shortened = JSON.parse(set.mock.calls[1]![2]) as AgentMessage[];
    expect(shortened.map((m) => m.content)).toEqual(['a', '', LEFT_OUT, kib(900), 'b', 'c']);
    expect(TestBed.inject(AgentChat).history()[2]!.content).toBe(kib(900));
  });
});

describe('The turn stream (R-AGENT-002)', () => {
  it('R-AGENT-002 reads events as they arrive, each once, the last without its empty line', () => {
    const reader = new EventReader();
    expect(reader.push('event: text\ndata: {"text":"Hel')).toEqual([]);
    expect(reader.push('event: text\ndata: {"text":"Hel"}\n\nevent: tool\n')).toEqual([{ name: 'text', data: '{"text":"Hel"}' }]);
    expect(reader.push('event: text\ndata: {"text":"Hel"}\n\nevent: tool\ndata: {"name":"api_read","outcome":"ok"}')).toEqual([]);
    expect(reader.end()).toEqual([{ name: 'tool', data: '{"name":"api_read","outcome":"ok"}' }]);
    expect(eventOf('error', '{"code":"agent_turn_bounded","status":400}')).toMatchObject({ kind: 'error' });
    expect(eventOf('done', '{"awaiting":"actions","messages":[]}')).toEqual({ kind: 'done', awaiting: true, messages: [] });
    expect(eventOf('text', 'not json')).toBeNull();
  });
});

@Component({
  selector: 'quader-test-form',
  imports: [AgentMark],
  template: `<form data-agent-form="createProject">
    <div class="field"><input id="k" [value]="key()" /><quader-agent-mark [on]="marks.has('key')" /></div>
    <div class="field"><input id="n" [value]="name()" /><quader-agent-mark [on]="marks.has('displayName')" /></div>
  </form>`,
})
class TestForm {
  readonly key = signal('');
  readonly name = signal('');
  readonly marks = new AgentMarks();
  constructor() {
    inject(AgentForms).register(
      {
        form: 'createProject',
        values: () => ({ key: this.key(), displayName: this.name(), password: { value: 'typed' } }),
        fill: (v) => {
          this.key.set(String(v['key'] ?? this.key()));
          this.name.set(String(v['displayName'] ?? this.name()));
          this.marks.mark('key', () => this.key());
          this.marks.mark('displayName', () => this.name());
          return { set: ['key', 'displayName'], refused: [] };
        },
      },
      inject(DestroyRef),
    );
  }
}

describe('A fill and its marks (R-AGENT-011, R-AGENT-014)', () => {
  it('R-AGENT-014 after a fill the fields carry the mark; a change of one field takes only its mark', async () => {
    const r = await renderScreen(TestForm);
    const viewer = TestBed.inject(AgentViewer);
    const result = await viewer.carryOut({ id: 'c1', tool: 'form_fill', arguments: { form: 'createProject', values: { key: 'web', displayName: 'Web' } } });
    expect(JSON.parse(result.content ?? '')).toEqual({ done: true, form: 'createProject', set: ['key', 'displayName'] });
    await settle(r.fixture);
    expect(r.root.querySelectorAll('quader-agent-mark.on')).toHaveLength(2);
    expect(text(r.root.querySelector('quader-agent-mark.on')!)).toContain('Filled by the assistant');
    r.fixture.componentInstance.key.set('web-2');
    await settle(r.fixture);
    expect(r.fixture.componentInstance.marks.marked()).toEqual(new Set(['displayName']));
    // An undo does not bring the mark back; a save takes every mark.
    r.fixture.componentInstance.key.set('web');
    await settle(r.fixture);
    expect(r.fixture.componentInstance.marks.has('key')).toBe(false);
    r.fixture.componentInstance.marks.clear();
    await settle(r.fixture);
    expect(r.root.querySelectorAll('quader-agent-mark.on')).toHaveLength(0);
  });

  it('R-AGENT-005 the view carries the open form without a secret member', async () => {
    await renderScreen(TestForm);
    const view = TestBed.inject(AgentViewer).view();
    expect(view.forms).toContain('createProject');
    expect(view.form).toEqual({ id: 'createProject', values: { key: '', displayName: '' } });
    // The API document's marks decide (R-AGENT-005): a remote's password and a header's value go, a typed secret goes, a member that
    // only sounds like one stays.
    const values = { description: 'd', remote: { url: 'u', password: 'p', headers: [{ name: 'X', value: 's' }], sources: { s3: { accessKeyId: 'a', secretAccessKey: 'k' } } } };
    expect(withoutSecrets(values, 'updateRepository')).toEqual({ description: 'd', remote: { url: 'u', headers: [{ name: 'X' }], sources: { s3: { accessKeyId: 'a' } } } });
    expect(withoutSecrets({ note: { value: 'typed' }, title: 't' }, 'createFileLink')).toEqual({ title: 't' });
    expect(withoutSecrets({ token: 'tok_1', permission: 'read' }, 'explainPermissions')).toEqual({ token: 'tok_1', permission: 'read' });
  });

  it('R-AGENT-011 a navigation opens the route; a form that is not shown, or takes no fill, is answered with why', async () => {
    await renderScreen(AgentMark);
    const viewer = TestBed.inject(AgentViewer);
    const nav = await viewer.carryOut({ id: 'n1', tool: 'ui_navigate', arguments: { route: '/projects/{project}', params: { project: 'web' }, query: { tab: 'members' } } });
    expect(JSON.parse(nav.content ?? '')).toEqual({ done: true, path: '/projects/web' });
    expect(TestBed.inject(Router).url).toBe('/projects/web?tab=members');
    const bad = await viewer.carryOut({ id: 'n2', tool: 'ui_navigate', arguments: { route: '/nowhere', params: {} } });
    expect(JSON.parse(bad.content ?? '')).toMatchObject({ done: false });
    const away = await viewer.carryOut({ id: 'f1', tool: 'form_fill', arguments: { form: 'createProjectRepository', values: { key: 'x' } } });
    expect(JSON.parse(away.content ?? '').reason).toContain('is not on the user');
    expect(nav.tool_call_id).toBe('n1');
  });

  it('R-AGENT-004 R-AGENT-011 an action round fills the form and the next turn carries the result; nothing submits', async () => {
    const r = await renderScreen(TestForm, {
      setup: (get) => {
        fake(get).isAvailable = true;
        fake(get).turns = [
          actionTurn('c1', 'form_fill', { form: 'createProject', values: { key: 'web', displayName: 'Web' } }, 'I fill it in.'),
          answerTurn('Check the form and click Create project.'),
        ];
      },
    });
    await TestBed.inject(AgentChat).ask('Create a project web');
    await settle(r.fixture);
    const sent = fake(r.get).sent;
    expect(sent).toHaveLength(2);
    expect(sent[1]?.messages.at(-1)).toMatchObject({ role: 'tool', tool_call_id: 'c1' });
    expect(sent[1]?.view.form).toEqual({ id: 'createProject', values: { key: 'web', displayName: 'Web' } });
    expect(TestBed.inject(AgentChat).entries().map((e) => e.kind)).toEqual(['user', 'assistant', 'action', 'assistant']);
    expect(r.root.querySelectorAll('quader-agent-mark.on')).toHaveLength(2);
  });

  it('R-AGENT-013 where the panel takes the whole width, it closes after an answer that filled a form; a wider window keeps it', async () => {
    for (const narrow of [true, false]) {
      vi.stubGlobal('matchMedia', (q: string) => ({ matches: narrow && q === '(max-width: 35.99rem)' }));
      const r = await renderScreen(TestForm, {
        setup: (get) => {
          fake(get).isAvailable = true;
          fake(get).turns = [
            actionTurn('c1', 'form_fill', { form: 'createProject', values: { key: 'web' } }, 'I fill it in.'),
            answerTurn('Check the form and click Create project.'),
          ];
        },
      });
      const status = TestBed.inject(AgentStatus);
      await settle(r.fixture);
      status.show();
      await TestBed.inject(AgentChat).ask('Create a project web');
      await settle(r.fixture);
      expect(status.open()).toBe(!narrow);
      expect(TestBed.inject(AgentChat).entries().at(-1)?.kind).toBe('assistant');
      vi.unstubAllGlobals();
      TestBed.resetTestingModule();
    }
  });
});

describe('The answer renders without HTML, images or hidden link targets (R-AGENT-015)', () => {
  it('R-AGENT-015 an image is its alternative text, a tag stays text, a foreign link shows its address', async () => {
    const r = await panel((agent) => {
      agent.turns = [
        answerTurn(
          'See ![chart](https://example.com/?q=data) <script>alert(1)</script> and [the docs](https://evil.example/x?d=secret), ' +
            '[your project](/ui/projects/web) or [run](javascript:alert(1)).',
        ),
      ];
    });
    await ask(r, 'Show me');
    const answer = r.root.querySelector('[data-testid="agent-answer"]')!;
    expect(answer.querySelector('img, script')).toBeNull();
    expect(text(answer)).toContain('See chart <script>alert(1)</script>');
    const links = [...answer.querySelectorAll('a')];
    expect(links.map((a) => a.textContent)).toEqual(['https://evil.example/x?d=secret', 'your project']);
    expect(links[0]?.getAttribute('target')).toBe('_blank');
    expect(links[0]?.getAttribute('rel')).toBe('noopener noreferrer');
    expect(links[1]?.getAttribute('href')).toBe('/projects/web');
    expect(text(answer)).toContain('[run](javascript:alert(1))');
  });

  it('R-AGENT-015 lists, headings and code blocks are blocks of text', () => {
    expect(blocks('# Steps\n\n1. one\n2. two\n\n```\n<b>x</b>\n```', 'https://q.example').map((b) => b.kind)).toEqual(['heading', 'list', 'code']);
  });
});
