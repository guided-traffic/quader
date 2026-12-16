import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { AgentAction, AgentApi, AgentEvent, AgentMessage } from '../../api/agent-api';
import { ApiError } from '../../api/problem';
import { agentHistoryKey } from '../../core/agent-history-key';
import { AgentStatus, VISITOR } from '../../core/agent-status';
import { BrowserStorage } from '../../core/storage';
import { asApiError } from '../../shared/paged-resource';
import { AgentViewer } from './agent-view';

/**
 * How many rounds of actions one question may take: each round is a turn of its own on the user's daily budget (R-AGENT-009), so a
 * model that keeps asking for actions stops here and the user asks again.
 */
export const MAX_ACTION_ROUNDS = 8;

/** The window on which the panel takes the whole width (agent-panel.scss): it covers the view it fills. */
const COVERING = '(max-width: 35.99rem)';

/** What the panel waits for (R-UI-217): the answer, a read of the server's tools, the browser's own steps. */
export type AgentWait = 'answer' | 'reading' | 'acting';

/** A line of the conversation as the panel shows it. */
export type AgentEntry =
  | { readonly kind: 'user'; readonly text: string }
  | { readonly kind: 'assistant'; readonly text: string }
  /** An action the browser carried out: what it did, and whether it did it. */
  | { readonly kind: 'action'; readonly tool: string; readonly done: boolean; readonly detail: string };

/** Whether a stored value is a history: an array of messages with a known role. */
function isHistory(value: unknown): value is AgentMessage[] {
  return (
    Array.isArray(value) &&
    value.every(
      (m) => typeof m === 'object' && m !== null && ['user', 'assistant', 'tool'].includes(String((m as { role?: unknown }).role)),
    )
  );
}

/** The lines the panel shows of a history: the questions, the answers' text and the actions; the server's tool results stay unseen. */
export function entriesOf(history: readonly AgentMessage[]): AgentEntry[] {
  const results = new Map<string, string>();
  for (const m of history) if (m.role === 'tool' && m.tool_call_id) results.set(m.tool_call_id, m.content ?? '');
  const out: AgentEntry[] = [];
  for (const m of history) {
    if (m.role === 'user') out.push({ kind: 'user', text: m.content ?? '' });
    if (m.role !== 'assistant') continue;
    if (m.content) out.push({ kind: 'assistant', text: m.content });
    for (const call of m.tool_calls ?? []) {
      const name = call.function.name;
      if (name !== 'ui_navigate' && name !== 'form_fill') continue;
      const result = results.get(call.id);
      if (result === undefined) continue;
      out.push(actionEntry(name, call.function.arguments ?? '', result));
    }
  }
  return out;
}

function actionEntry(tool: string, args: string, result: string): AgentEntry {
  const a = parse(args);
  const r = parse(result);
  const done = r['done'] === true;
  if (tool === 'ui_navigate') {
    const path = typeof r['path'] === 'string' ? r['path'] : String(a['route'] ?? '');
    return { kind: 'action', tool, done, detail: path };
  }
  const set = Array.isArray(r['set']) ? (r['set'] as unknown[]).map(String) : [];
  return { kind: 'action', tool, done, detail: set.join(', ') };
}

function parse(text: string): Record<string, unknown> {
  try {
    const v: unknown = JSON.parse(text);
    return typeof v === 'object' && v !== null ? (v as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

/**
 * The conversation of the signed-in user, or of a visitor, with the assistant (R-AGENT-008, R-AGENT-013): a user's kept in local storage
 * under the user's key, in memory alone where storage is blocked, a visitor's in memory alone for the page's life; sent whole with each
 * turn. A turn streams its answer; the actions it ends with are carried
 * out in the browser (`AgentViewer`) and their results sent with the next turn, until the model answers without one.
 */
@Injectable({ providedIn: 'root' })
export class AgentChat {
  private readonly api = inject(AgentApi);
  private readonly status = inject(AgentStatus);
  private readonly storage = inject(BrowserStorage);
  private readonly viewer = inject(AgentViewer);

  /** The signed-in user's principal ID, or the visitor's mark: whose conversation this is. */
  private readonly principal = computed(() => this.status.caller());
  private readonly _history = signal<readonly AgentMessage[]>([]);
  private readonly _streaming = signal('');
  private readonly _wait = signal<AgentWait | null>(null);
  private readonly _failure = signal<ApiError | null>(null);
  private readonly _bounded = signal(false);
  private running: AbortController | null = null;

  /** The conversation's messages, as each turn sends them. */
  readonly history = this._history.asReadonly();
  /** The lines the panel shows. */
  readonly entries = computed(() => entriesOf(this._history()));
  /** The text of the answer that streams in. */
  readonly streaming = this._streaming.asReadonly();
  /** What the panel waits for; null while nothing runs. */
  readonly wait = this._wait.asReadonly();
  readonly busy = computed(() => this._wait() !== null);
  /** Why the last turn did not answer: a refusal before the stream or the stream's error. */
  readonly failure = this._failure.asReadonly();
  /** The last question took `MAX_ACTION_ROUNDS` rounds of actions and stopped. */
  readonly bounded = this._bounded.asReadonly();

  constructor() {
    // Each signed-in user reads their own conversation; signing out (or another user signing in) leaves nothing of the last in memory.
    effect(() => {
      const p = this.principal();
      untracked(() => {
        this.stop();
        this._failure.set(null);
        this._bounded.set(false);
        this._history.set(p === null ? [] : this.read(p));
      });
    });
  }

  /** Asks a question: the history with it is the next turn. */
  async ask(question: string): Promise<void> {
    const text = question.trim();
    if (text === '' || this.busy() || this.principal() === null) return;
    this._history.update(completed);
    this.append([{ role: 'user', content: text }]);
    await this.run();
  }

  /** **New conversation**: the history goes, from the panel and from storage. */
  newConversation(): void {
    this.stop();
    this._failure.set(null);
    this._bounded.set(false);
    this._history.set([]);
    const p = this.principal();
    if (p !== null && p !== VISITOR) this.storage.remove('local', agentHistoryKey(p));
  }

  /** Stops the turn that runs; what streamed of it is dropped, the question stays. */
  stop(): void {
    this.running?.abort();
    this.running = null;
    this._streaming.set('');
    this._wait.set(null);
  }

  private async run(): Promise<void> {
    const controller = new AbortController();
    this.running = controller;
    this._failure.set(null);
    this._bounded.set(false);
    let filled = false;
    try {
      for (let round = 0; ; round++) {
        const actions = await this.turn(controller.signal);
        if (controller.signal.aborted) return;
        if (actions.length === 0) {
          if (filled) this.yieldToForm();
          return;
        }
        if (round + 1 >= MAX_ACTION_ROUNDS) {
          // The actions are not carried out; the next question answers them as such (`completed`).
          this._bounded.set(true);
          return;
        }
        this._wait.set('acting');
        const results: AgentMessage[] = [];
        for (const action of actions) {
          const result = await this.viewer.carryOut(action);
          filled ||= action.tool === 'form_fill' && didFill(result);
          results.push(result);
        }
        if (controller.signal.aborted) return;
        this.append(results);
      }
    } catch (e) {
      if (controller.signal.aborted) return;
      const error = asApiError(e);
      if (error.code === 'agent_off' || error.code === 'agent_not_allowed') this.status.refused(error.code);
      this._failure.set(error);
    } finally {
      if (this.running === controller) {
        this.running = null;
        this._streaming.set('');
        this._wait.set(null);
      }
    }
  }

  /** One turn: its text streams in; `done` appends its messages; the actions it ends with are returned. */
  private async turn(signal: AbortSignal): Promise<AgentAction[]> {
    this._wait.set('answer');
    this._streaming.set('');
    const actions: AgentAction[] = [];
    let failure: ApiError | null = null;
    let done = false;
    await this.api.turn(
      { messages: this._history(), view: this.viewer.view() },
      (event: AgentEvent) => {
        if (signal.aborted) return;
        switch (event.kind) {
          case 'text':
            this._streaming.update((t) => t + event.text);
            break;
          case 'tool':
            this._wait.set('reading');
            break;
          case 'action':
            actions.push(event.action);
            break;
          case 'done':
            done = true;
            this._streaming.set('');
            this.append(event.messages);
            break;
          case 'error':
            failure = event.error;
            break;
        }
      },
      signal,
    );
    if (failure) throw failure;
    if (!done && !signal.aborted) throw new ApiError(0, null, null);
    return done ? actions : [];
  }

  /**
   * After a question whose answer filled a form, on a window where the panel takes the whole width and so covers the form and its
   * dialog: the panel closes, and the filled form, with its marks, is what the user sees (Q-AGENT-65). The conversation stays; the
   * top bar's button opens it again. A dialog that is open keeps the focus; otherwise it goes to that button, as a close does.
   */
  private yieldToForm(): void {
    if (typeof matchMedia !== 'function' || !matchMedia(COVERING).matches || !this.status.open()) return;
    this.status.close();
    if (!document.querySelector('.cdk-overlay-container .cdk-overlay-pane')) document.querySelector<HTMLElement>('.assistant-toggle')?.focus();
  }

  private append(messages: readonly AgentMessage[]): void {
    if (messages.length === 0) return;
    this._history.update((h) => [...h, ...messages]);
    this.save();
  }

  private read(principal: string): AgentMessage[] {
    if (principal === VISITOR) return [];
    const raw = this.storage.get('local', agentHistoryKey(principal));
    if (raw === null) return [];
    try {
      const value: unknown = JSON.parse(raw);
      return isHistory(value) ? value : [];
    } catch {
      return [];
    }
  }

  /**
   * Writes the history under the user's key; blocked storage keeps it in memory for the page's life, and so does a visitor's
   * conversation always (Q-AGENT-61): a visitor has no key of their own, and nothing of it stays in the browser.
   */
  private save(): void {
    const p = this.principal();
    if (p === null || p === VISITOR) return;
    const history = this._history();
    if (history.length === 0) this.storage.remove('local', agentHistoryKey(p));
    else this.storage.set('local', agentHistoryKey(p), JSON.stringify(history));
  }
}

/**
 * The history with an answer for every tool call: a call the browser did not carry out (the user stopped the turn, a question took
 * `MAX_ACTION_ROUNDS` rounds, the page closed between two turns) gets a tool message that says so, right after the calls' other
 * results, as the chat completion form needs it before the next question.
 */
export function completed(history: readonly AgentMessage[]): AgentMessage[] {
  const answered = new Set(history.filter((m) => m.role === 'tool').map((m) => m.tool_call_id));
  const out: AgentMessage[] = [];
  for (let i = 0; i < history.length; i++) {
    const m = history[i]!;
    out.push(m);
    if (m.role !== 'assistant' || !m.tool_calls?.length) continue;
    while (history[i + 1]?.role === 'tool') out.push(history[++i]!);
    for (const call of m.tool_calls) {
      if (!answered.has(call.id)) {
        out.push({ role: 'tool', tool_call_id: call.id, content: JSON.stringify({ done: false, reason: 'Not carried out: the user went on without it.' }) });
      }
    }
  }
  return out;
}

/** A tool message that answers a `form_fill` the form took. */
function didFill(result: AgentMessage): boolean {
  try {
    return (JSON.parse(result.content ?? '') as { done?: unknown }).done === true;
  } catch {
    return false;
  }
}
