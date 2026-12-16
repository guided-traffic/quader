import { Injectable, Provider } from '@angular/core';
import { AgentApi, AgentEvent, AgentMessage, AgentView } from '../agent-api';
import { AgentStatusApi, AgentStatusOf } from '../agent-status-api';
import { ApiError } from '../problem';

/** A turn of the fake: its events in order, or the refusal before the stream; `hold` stops it after so many events until `release`. */
export interface FakeTurn {
  readonly events?: readonly AgentEvent[];
  readonly refusal?: ApiError;
  readonly hold?: number;
}

/** A turn that answers `text` in two pieces and ends with it as the assistant's message. */
export function answerTurn(text: string): FakeTurn {
  const half = Math.ceil(text.length / 2);
  return {
    events: [
      { kind: 'text', text: text.slice(0, half) },
      { kind: 'text', text: text.slice(half) },
      { kind: 'done', awaiting: false, messages: [{ role: 'assistant', content: text }] },
    ],
  };
}

/** A turn that ends with one UI action and awaits its result (R-AGENT-011). */
export function actionTurn(id: string, tool: 'ui_navigate' | 'form_fill', args: Record<string, unknown>, text = ''): FakeTurn {
  return {
    events: [
      ...(text ? [{ kind: 'text', text } as const] : []),
      { kind: 'action', action: { id, tool, arguments: args } },
      {
        kind: 'done',
        awaiting: true,
        messages: [
          {
            role: 'assistant',
            content: text,
            tool_calls: [{ id, type: 'function', function: { name: tool, arguments: JSON.stringify(args) } }],
          },
        ],
      },
    ],
  };
}

/**
 * The assistant in memory: `isAvailable` answers whether it is on, `isAllowed` whether for the caller; each turn takes the next of `turns` (an empty list answers "Done.")
 * and records what was sent. A turn with `hold` stops after so many events until `release` is called, the state of an answer that
 * streams.
 */
@Injectable()
export class FakeAgentApi extends AgentApi {
  isAvailable = false;
  /** Whether the setting lets the caller in, while the assistant is available. */
  isAllowed = true;
  /** Where the questions go, as the status names it to a caller who is allowed. */
  service = 'models.example.com';
  turns: FakeTurn[] = [];
  readonly sent: { readonly messages: AgentMessage[]; readonly view: AgentView }[] = [];
  private releaseHeld: (() => void) | null = null;

  async status(): Promise<AgentStatusOf> {
    const allowed = this.isAvailable && this.isAllowed;
    return { available: this.isAvailable, allowed, ...(allowed ? { service: this.service } : {}) };
  }

  release(): void {
    this.releaseHeld?.();
    this.releaseHeld = null;
  }

  async turn(
    body: { readonly messages: readonly AgentMessage[]; readonly view: AgentView },
    onEvent: (event: AgentEvent) => void,
    signal: AbortSignal,
  ): Promise<void> {
    this.sent.push(structuredClone({ messages: [...body.messages], view: body.view }));
    const turn = this.turns.shift() ?? answerTurn('Done.');
    if (turn.refusal) throw turn.refusal;
    const events = turn.events ?? [];
    for (let i = 0; i < events.length; i++) {
      if (i === turn.hold) await new Promise<void>((resolve) => (this.releaseHeld = resolve));
      if (signal.aborted) throw new DOMException('The turn was cancelled.', 'AbortError');
      onEvent(events[i]!);
    }
  }
}

export function provideAgentFakes(): Provider[] {
  // One fake answers both: a test sets `isAvailable` on the instance it gets as AgentApi.
  return [
    { provide: AgentApi, useClass: FakeAgentApi },
    { provide: AgentStatusApi, useExisting: AgentApi },
  ];
}
