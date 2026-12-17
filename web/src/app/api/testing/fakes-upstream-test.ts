import { ConnectionTestResult, ConnectionTestRun, ConnectionTestStage } from '../connection-test';
import { testStage } from './fakes-agent-settings';

// The staged results of an upstream's connection test (R-UI-288), apart from the fake upstream API so that the fake catalog's
// remotes use them without an import cycle between the two.

/** The test of an upstream that answered at `url` and let the credential in: every stage passed (R-UI-288). */
export function upstreamTestPassed(url = 'https://registry-1.docker.io/v2/', credential = 'basic'): ConnectionTestResult {
  const u = new URL(url);
  return {
    passed: true,
    durationMs: 184,
    stages: [
      testStage('address', { facts: [{ name: 'url', value: url }, { name: 'policy', value: 'none' }, { name: 'proxy', value: 'none' }] }),
      testStage('dns', { facts: [{ name: 'name', value: u.hostname }, { name: 'addresses', value: '203.0.113.7' }] }),
      testStage('tcp', { facts: [{ name: 'address', value: '203.0.113.7:443' }] }),
      testStage('tls', {
        durationMs: 41,
        facts: [
          { name: 'version', value: 'TLS 1.3' },
          { name: 'names', value: u.hostname },
          { name: 'notAfter', value: '2027-05-01' },
          { name: 'verifiedBy', value: 'system' },
        ],
      }),
      testStage('http', {
        durationMs: 84,
        facts: [
          { name: 'request', value: `GET ${url}` },
          { name: 'status', value: '200 OK' },
          { name: 'protocol', value: 'HTTP/2.0' },
        ],
      }),
      testStage('credential', { durationMs: 0, facts: [{ name: 'credential', value: credential }] }),
      testStage('format', { durationMs: 0, facts: [{ name: 'probePath', value: u.pathname.replace(/^\//, '') || 'none' }] }),
    ],
  };
}

/** A test that reached the upstream and was let in. */
export const REACHED: ConnectionTestResult = upstreamTestPassed();

/**
 * The test of `passed` failed at `stage` with `reason`, the stage changed by `over`; the stages after it not reached, as the server
 * answers a failure.
 */
export function upstreamTestFailed(
  passed: ConnectionTestResult,
  stage: string,
  reason: string,
  over: Partial<ConnectionTestStage> = {},
): ConnectionTestResult {
  const at = passed.stages.findIndex((s) => s.name === stage);
  return {
    ...passed,
    passed: false,
    stages: passed.stages.map((s, i) =>
      i < at
        ? s
        : i === at
          ? { ...s, state: 'failed', reason, ...over }
          : { ...s, state: 'not_reached', facts: [], durationMs: 0 },
    ),
  };
}

/** Hands a result's stages to `progress` one by one, as the stream does, and answers the result. */
export function streamed(result: ConnectionTestResult, progress: (run: ConnectionTestRun) => void): ConnectionTestResult {
  const planned = result.stages.map((s) => s.name);
  let run: ConnectionTestRun = { planned, stages: [], result: null };
  progress(run);
  for (const stage of result.stages.filter((s) => s.state !== 'not_reached')) {
    run = { ...run, stages: [...run.stages, stage] };
    progress(run);
  }
  return structuredClone(result);
}
