import { HttpClient, HttpContext, HttpDownloadProgressEvent, HttpEventType } from '@angular/common/http';
import { Injectable, forwardRef, inject } from '@angular/core';
import { fromEvent, lastValueFrom, takeUntil, tap } from 'rxjs';
import { NO_AUTO_RETRY } from './client';
import { ApiError, Problem, isProblem } from './problem';
import { Schema } from './types';

/* The assistant's turns (tag `agent`, agent.md R-AGENT-002): one turn of the conversation the browser keeps. Loaded with the panel;
 * whether the assistant is on is `AgentStatusApi`'s. */

/** A message of the conversation in the chat completion form; the browser keeps them (R-AGENT-008) and sends them with every turn. */
export type AgentMessage = Schema<'AgentMessage'>;
/**
 * What the browser shows (Q-AGENT-20, R-AGENT-011): the registry's route with its parameters, the query, the open dialog, the
 * registry's forms on the page, and the open form with its values without secret fields (R-AGENT-005). `ui_state` answers from it.
 */
/** A view the user opened since the previous turn (R-AGENT-002): the registry's route with its parameters, and the page's title. */
export interface AgentTrailView {
  readonly title: string;
  readonly route: string;
  readonly params: Readonly<Record<string, string>>;
}

export interface AgentView {
  /** The page's title as its route names it, without the product's name. */
  readonly title: string;
  readonly route: string;
  readonly params: Readonly<Record<string, string>>;
  readonly query: Readonly<Record<string, string>>;
  readonly dialog?: string;
  readonly forms: readonly string[];
  readonly form?: { readonly id: string; readonly values: Readonly<Record<string, unknown>> };
  /** The views opened since the previous turn, oldest first, the current one not among them; at most `MAX_TRAIL`. */
  readonly trail: readonly AgentTrailView[];
}

/** A UI action the server sends for the browser to carry out (R-AGENT-011): its result goes back as the tool message of `id`. */
export interface AgentAction {
  readonly id: string;
  readonly tool: string;
  readonly arguments: Readonly<Record<string, unknown>>;
}

/** The events of a turn (R-AGENT-002), in the order the server sends them; `done` or `error` ends it. */
export type AgentEvent =
  | { readonly kind: 'text'; readonly text: string }
  | { readonly kind: 'tool'; readonly name: string; readonly outcome: string }
  | { readonly kind: 'action'; readonly action: AgentAction }
  | { readonly kind: 'done'; readonly awaiting: boolean; readonly messages: readonly AgentMessage[] }
  | { readonly kind: 'error'; readonly error: ApiError };

/**
 * The assistant of the signed-in user. `turn` sends the history and the view and hands each event to `onEvent` as it arrives; it
 * settles when the stream ends, and rejects with an `ApiError` for a refusal before the stream (`409 agent_off`, `409
 * agent_turn_running`, `429 agent_limit_reached` with its `Retry-After`) and with an `AbortError` when `signal` aborts.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAgentApi) })
export abstract class AgentApi {
  abstract turn(
    body: { readonly messages: readonly AgentMessage[]; readonly view: AgentView },
    onEvent: (event: AgentEvent) => void,
    signal: AbortSignal,
  ): Promise<void>;
}

/**
 * Reads server-sent events from a text that grows: `push` takes the whole text received so far and returns the events that are
 * complete in it, each once; `end` returns the last one, which may lack its empty line. An event is the lines up to an empty line;
 * `event:` names it, `data:` lines are its data.
 */
export class EventReader {
  private consumed = 0;
  private received = '';

  push(received: string): { readonly name: string; readonly data: string }[] {
    this.received = received;
    const out: { name: string; data: string }[] = [];
    for (;;) {
      const rest = received.slice(this.consumed);
      const end = /\r?\n\r?\n/.exec(rest);
      if (!end) return out;
      this.consumed += end.index + end[0].length;
      const event = parseEvent(rest.slice(0, end.index));
      if (event) out.push(event);
    }
  }

  end(): { readonly name: string; readonly data: string }[] {
    const event = parseEvent(this.received.slice(this.consumed));
    this.consumed = this.received.length;
    return event ? [event] : [];
  }
}

function parseEvent(block: string): { name: string; data: string } | null {
  let name = 'message';
  const data: string[] = [];
  for (const line of block.split(/\r?\n/)) {
    if (line.startsWith('event:')) name = line.slice(6).trim();
    else if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''));
  }
  return data.length > 0 ? { name, data: data.join('\n') } : null;
}

/** The event of a server-sent event's name and data; null for one the browser does not know or cannot read. */
export function eventOf(name: string, data: string): AgentEvent | null {
  let value: unknown;
  try {
    value = JSON.parse(data);
  } catch {
    return null;
  }
  if (typeof value !== 'object' || value === null) return null;
  const v = value as Record<string, unknown>;
  switch (name) {
    case 'text':
      return typeof v['text'] === 'string' ? { kind: 'text', text: v['text'] } : null;
    case 'tool':
      return { kind: 'tool', name: String(v['name'] ?? ''), outcome: String(v['outcome'] ?? '') };
    case 'action': {
      const args = v['arguments'];
      if (typeof v['id'] !== 'string' || typeof v['tool'] !== 'string') return null;
      return {
        kind: 'action',
        action: { id: v['id'], tool: v['tool'], arguments: typeof args === 'object' && args !== null ? (args as Record<string, unknown>) : {} },
      };
    }
    case 'done':
      return {
        kind: 'done',
        awaiting: v['awaiting'] === 'actions',
        messages: Array.isArray(v['messages']) ? (v['messages'] as AgentMessage[]) : [],
      };
    case 'error': {
      const problem: Problem | null = isProblem(v) ? v : null;
      return { kind: 'error', error: new ApiError(problem?.status ?? 500, problem, problem?.requestId ?? null) };
    }
    default:
      return null;
  }
}

const TURNS = '/api/v1/agent/turns';

@Injectable()
export class HttpAgentApi extends AgentApi {
  private readonly http = inject(HttpClient);

  /** One `POST`, read as it arrives; a cut turn is the person's to send again (Q-AGENT-27). */
  async turn(
    body: { readonly messages: readonly AgentMessage[]; readonly view: AgentView },
    onEvent: (event: AgentEvent) => void,
    signal: AbortSignal,
  ): Promise<void> {
    const reader = new EventReader();
    const emit = (events: readonly { readonly name: string; readonly data: string }[]): void => {
      for (const e of events) {
        const event = eventOf(e.name, e.data);
        if (event) onEvent(event);
      }
    };
    await this.postStream(body, (received) => emit(reader.push(received)), signal);
    emit(reader.end());
  }

  /**
   * The turn's `POST`, its answer read as it arrives (a `text/event-stream`, R-API-051): `onText` takes the whole text received so far,
   * each time more has come. The fetch backend reports it in each progress event, so the interceptors apply as to every call; the
   * request is never sent again by the client. Settles when the answer has ended, rejects with an `ApiError` for a refusal and with an
   * `AbortError` when `signal` aborts, which cancels the request. It loads with the panel, not with the first page.
   */
  private async postStream(body: unknown, onText: (received: string) => void, signal: AbortSignal): Promise<void> {
    if (signal.aborted) throw aborted();
    const events$ = this.http
      .post(TURNS, body, {
        observe: 'events',
        reportProgress: true,
        responseType: 'text',
        headers: { Accept: 'text/event-stream, application/problem+json' },
        context: new HttpContext().set(NO_AUTO_RETRY, true),
      })
      .pipe(
        tap((event) => {
          if (event.type === HttpEventType.DownloadProgress) onText((event as HttpDownloadProgressEvent).partialText ?? '');
          else if (event.type === HttpEventType.Response) onText(event.body ?? '');
        }),
        takeUntil(fromEvent(signal, 'abort')),
      );
    await lastValueFrom(events$, { defaultValue: null });
    if (signal.aborted) throw aborted();
  }
}

/** The rejection of a turn its signal cancelled. */
function aborted(): DOMException {
  return new DOMException('The request was cancelled.', 'AbortError');
}
