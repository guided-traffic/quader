import type { Route } from '@playwright/test';
import type { Schema } from './answer';

/*
 * The upstream test of a remote repository in stages (api-and-ui.md R-UI-288, R-REPO-024) as the renders answer it in the browser, so
 * no registry is contacted: a stream of `start`, each decided stage and `done`, the same as the server's.
 */

export type TestResult = Schema<'ConnectionTestResult'>;
type Stage = Schema<'ConnectionTestStage'>;

/** A stage that passed with its facts, by name and value. */
export function stage(name: string, durationMs: number, facts: Record<string, string>, over: Partial<Stage> = {}): Stage {
  return {
    name,
    state: 'passed',
    reason: null,
    detail: null,
    facts: Object.entries(facts).map(([n, value]) => ({ name: n, value })),
    durationMs,
    exchange: null,
    ...over,
  };
}

/** What a passed test of `url` learned beside its address; each stage's facts replace the default ones where named. */
export interface Upstream {
  /** The address the probe asked. */
  readonly asked: string;
  /** The answer's status line. */
  readonly status?: string;
  /** `none`, `basic` or `bearer`. */
  readonly credential?: string;
  /** The facts of the stage Credential beside `credential`: the token service and its answer to the login. */
  readonly login?: Record<string, string>;
  /** The facts of the stage Format. */
  readonly format?: Record<string, string>;
}

/** A test whose every stage passed. */
export function passedTest(u: Upstream): TestResult {
  const url = new URL(u.asked);
  return {
    passed: true,
    durationMs: 212,
    stages: [
      stage('address', 0, { url: u.asked, policy: 'none', proxy: 'none' }),
      stage('dns', 11, { name: url.hostname, addresses: '203.0.113.24, 2001:db8::24' }),
      stage('tcp', 17, { address: '203.0.113.24:443' }),
      stage('tls', 26, { version: 'TLS 1.3', alpn: 'h2', names: url.hostname, issuer: 'R11', notAfter: '2027-03-01', verifiedBy: 'system' }),
      stage('http', 64, { request: `GET ${u.asked}`, status: u.status ?? '200 OK', protocol: 'HTTP/2.0' }),
      stage('credential', u.login?.['login'] ? 92 : 0, { credential: u.credential ?? 'none', ...u.login }),
      stage('format', 0, u.format ?? { probePath: 'none' }),
    ],
  };
}

/** The test of `passed` failed at `name` with `reason` and the server's sentence; the stages after it not reached. */
export function failedTest(passed: TestResult, name: string, reason: string, detail: string, over: Partial<Stage> = {}): TestResult {
  const at = passed.stages.findIndex((s) => s.name === name);
  return {
    passed: false,
    durationMs: passed.durationMs,
    stages: passed.stages.map((s, i) =>
      i < at ? s : i === at ? { ...s, state: 'failed', reason, detail, ...over } : stage(s.name, 0, {}, { state: 'not_reached' }),
    ),
  };
}

/** The last request and answer of a failed stage, its body as the server cut it. */
export function exchange(url: string, status: number, header: Record<string, string>, body = ''): Schema<'ConnectionTestExchange'> {
  return { method: 'GET', url, status, header: Object.entries(header).map(([name, value]) => ({ name, value })), body, bodyCut: false, bodyBinary: false };
}

/** The test's stream: its start, each decided stage, then the whole result. */
export function testStream(route: Route, result: TestResult): Promise<void> {
  const start: Schema<'ConnectionTestStart'> = { stages: result.stages.map((s) => s.name) };
  const events: [string, unknown][] = [
    ['start', start],
    ...result.stages.filter((s) => s.state !== 'not_reached').map((s): [string, unknown] => ['stage', s]),
    ['done', result],
  ];
  const body = events.map(([name, data]) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`).join('');
  // answer-untyped: a text/event-stream, whose events' data are the API's ConnectionTestStart, ConnectionTestStage and ConnectionTestResult.
  return route.fulfill({ status: 200, contentType: 'text/event-stream', body });
}
