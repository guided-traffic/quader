import {
  HttpClient,
  HttpContext,
  HttpDownloadProgressEvent,
  HttpEventType,
} from '@angular/common/http';
import { fromEvent, lastValueFrom, takeUntil, tap } from 'rxjs';
import { NO_AUTO_RETRY } from './client';

/* An answer of server-sent events read as it arrives: a turn of the assistant (agent.md R-AGENT-002) and a connection test
 * (api-and-ui.md R-UI-288). */

/** One server-sent event: its name and its data. */
export interface StreamEvent {
  readonly name: string;
  readonly data: string;
}

/**
 * Reads server-sent events from a text that grows: `push` takes the whole text received so far and returns the events that are
 * complete in it, each once; `end` returns the last one, which may lack its empty line. An event is the lines up to an empty line;
 * `event:` names it, `data:` lines are its data; a comment line (`: keep-alive`) is no event.
 */
export class EventReader {
  private consumed = 0;
  private received = '';

  push(received: string): StreamEvent[] {
    this.received = received;
    const out: StreamEvent[] = [];
    for (;;) {
      const rest = received.slice(this.consumed);
      const end = /\r?\n\r?\n/.exec(rest);
      if (!end) return out;
      this.consumed += end.index + end[0].length;
      const event = parseEvent(rest.slice(0, end.index));
      if (event) out.push(event);
    }
  }

  end(): StreamEvent[] {
    const event = parseEvent(this.received.slice(this.consumed));
    this.consumed = this.received.length;
    return event ? [event] : [];
  }
}

function parseEvent(block: string): StreamEvent | null {
  let name = 'message';
  const data: string[] = [];
  for (const line of block.split(/\r?\n/)) {
    if (line.startsWith('event:')) name = line.slice(6).trim();
    else if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''));
  }
  return data.length > 0 ? { name, data: data.join('\n') } : null;
}

/**
 * A `POST` whose answer is a `text/event-stream` (R-API-051), each event handed to `onEvent` as it arrives. The fetch backend reports
 * the text received so far in each progress event, so the interceptors apply as to every call; the request is never sent again by
 * the client. Settles when the answer has ended, rejects with an `ApiError` for a refusal before the stream and with an `AbortError`
 * when `signal` aborts, which cancels the request.
 */
export async function postEventStream(
  http: HttpClient,
  url: string,
  body: unknown,
  onEvent: (event: StreamEvent) => void,
  signal: AbortSignal,
): Promise<void> {
  if (signal.aborted) throw aborted();
  const reader = new EventReader();
  const emit = (events: readonly StreamEvent[]): void => events.forEach(onEvent);
  const events$ = http
    .post(url, body, {
      observe: 'events',
      reportProgress: true,
      responseType: 'text',
      headers: { Accept: 'text/event-stream, application/problem+json' },
      context: new HttpContext().set(NO_AUTO_RETRY, true),
    })
    .pipe(
      tap((event) => {
        if (event.type === HttpEventType.DownloadProgress)
          emit(reader.push((event as HttpDownloadProgressEvent).partialText ?? ''));
        else if (event.type === HttpEventType.Response) emit(reader.push(event.body ?? ''));
      }),
      takeUntil(fromEvent(signal, 'abort')),
    );
  await lastValueFrom(events$, { defaultValue: null });
  if (signal.aborted) throw aborted();
  emit(reader.end());
}

/** The rejection of a stream its signal cancelled. */
function aborted(): DOMException {
  return new DOMException('The request was cancelled.', 'AbortError');
}
