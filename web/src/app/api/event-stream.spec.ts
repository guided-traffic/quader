import { HttpClient, HttpEventType, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { ConnectionTestRun, runConnectionTest } from './connection-test';
import { EventReader, StreamEvent, postEventStream } from './event-stream';
import { agentTestPassed } from './testing/fakes-agent-settings';

const KEEP_ALIVE = ': keep-alive\n\n';

/** A stream as the server writes it while it waits: keep-alives before, between and after its events. */
const STREAM =
  KEEP_ALIVE +
  KEEP_ALIVE +
  'event: text\ndata: {"text":"Hello"}\n\n' +
  KEEP_ALIVE +
  'event: text\ndata: {"text":" world"}\n\n' +
  KEEP_ALIVE +
  'event: done\ndata: {"messages":[]}\n\n' +
  KEEP_ALIVE;

const EVENTS: StreamEvent[] = [
  { name: 'text', data: '{"text":"Hello"}' },
  { name: 'text', data: '{"text":" world"}' },
  { name: 'done', data: '{"messages":[]}' },
];

function setup(): { http: HttpClient; ctl: HttpTestingController } {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
  return { http: TestBed.inject(HttpClient), ctl: TestBed.inject(HttpTestingController) };
}

describe('An answer of server-sent events (R-AGENT-002, R-UI-288)', () => {
  it('R-AGENT-002 R-UI-288 keep-alive comments before, between and after the events yield exactly the events, however the text arrives', () => {
    // The whole text at once, and the text grown a few bytes at a time (a comment cut in the middle of its line included).
    const whole = new EventReader();
    expect([...whole.push(STREAM), ...whole.end()]).toEqual(EVENTS);
    for (const step of [1, 3, 7]) {
      const reader = new EventReader();
      const seen: StreamEvent[] = [];
      for (let n = step; n < STREAM.length + step; n += step) seen.push(...reader.push(STREAM.slice(0, n)));
      seen.push(...reader.end());
      expect(seen, `${step} bytes at a time`).toEqual(EVENTS);
    }
    // A stream whose last event lacks its empty line and is followed by nothing, and one that ends on a comment without its empty line.
    const last = new EventReader();
    expect([...last.push(KEEP_ALIVE + 'event: done\ndata: {}'), ...last.end()]).toEqual([{ name: 'done', data: '{}' }]);
    const comment = new EventReader();
    expect([...comment.push('event: done\ndata: {}\n\n: keep-alive'), ...comment.end()]).toEqual([{ name: 'done', data: '{}' }]);
  });

  it('R-AGENT-002 the turn\'s request hands on exactly the events of a stream with keep-alives and settles without an error', async () => {
    const { http, ctl } = setup();
    const seen: StreamEvent[] = [];
    const done = postEventStream(http, '/api/v1/agent/turns', {}, (e) => seen.push(e), new AbortController().signal);
    const req = ctl.expectOne('/api/v1/agent/turns');
    const cut = STREAM.indexOf('data: {"text":" world"}') + 4;
    req.event({ type: HttpEventType.DownloadProgress, loaded: 0, partialText: KEEP_ALIVE + KEEP_ALIVE });
    req.event({ type: HttpEventType.DownloadProgress, loaded: 0, partialText: STREAM.slice(0, cut) });
    req.flush(STREAM, { headers: { 'Content-Type': 'text/event-stream' } });
    await expect(done).resolves.toBeUndefined();
    expect(seen).toEqual(EVENTS);
    ctl.verify();
  });

  it('R-UI-288 a connection test whose stages wait behind keep-alives shows each stage once and its result', async () => {
    const { http, ctl } = setup();
    const result = agentTestPassed();
    const runs: ConnectionTestRun[] = [];
    const done = runConnectionTest(http, '/api/v1/settings/agent/test', {}, (r) => runs.push(r), new AbortController().signal);
    const body =
      KEEP_ALIVE +
      `event: start\ndata: ${JSON.stringify({ stages: result.stages.map((s) => s.name) })}\n\n` +
      result.stages.map((s) => `${KEEP_ALIVE}event: stage\ndata: ${JSON.stringify(s)}\n\n`).join('') +
      KEEP_ALIVE +
      `event: done\ndata: ${JSON.stringify(result)}\n\n` +
      KEEP_ALIVE;
    ctl.expectOne('/api/v1/settings/agent/test').flush(body, { headers: { 'Content-Type': 'text/event-stream' } });
    await expect(done).resolves.toEqual(result);
    const last = runs.at(-1)!;
    expect(last.planned).toEqual(result.stages.map((s) => s.name));
    expect(last.stages).toEqual(result.stages);
    ctl.verify();
  });
});
