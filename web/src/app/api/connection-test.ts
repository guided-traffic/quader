import { HttpClient } from '@angular/common/http';
import { ApiError } from './problem';
import { postEventStream } from './event-stream';
import { Schema } from './types';

/* A connection test in stages (api-and-ui.md R-UI-288), as every test an administrator starts answers it: a stream of `start` (the
 * stages it will show), `stage` (each as it is decided) and `done` (the whole result). */

export type ConnectionTestResult = Schema<'ConnectionTestResult'>;
export type ConnectionTestStage = Schema<'ConnectionTestStage'>;
export type ConnectionTestFact = Schema<'ConnectionTestFact'>;
export type ConnectionTestExchange = Schema<'ConnectionTestExchange'>;
export type ConnectionTestOffer = Schema<'ConnectionTestOffer'>;

/** A test as it runs: the names of its stages, the stages decided so far, and the result once it has ended. */
export interface ConnectionTestRun {
  readonly planned: readonly string[];
  readonly stages: readonly ConnectionTestStage[];
  readonly result: ConnectionTestResult | null;
}

/** A test that has not started. */
export const NO_RUN: ConnectionTestRun = { planned: [], stages: [], result: null };

/** The run of a whole result, as a test answers when it has ended. */
export function finishedRun(result: ConnectionTestResult): ConnectionTestRun {
  return { planned: result.stages.map((s) => s.name), stages: result.stages, result };
}

/**
 * Sends a connection test and hands its run to `progress` after each event. Resolves with the result; rejects with an `ApiError` for a
 * refusal before the stream, with a status-0 `ApiError` for a stream that ended without its result (the connection to Quader was cut),
 * and with an `AbortError` when `signal` aborts.
 */
export async function runConnectionTest(
  http: HttpClient,
  url: string,
  body: unknown,
  progress: (run: ConnectionTestRun) => void,
  signal: AbortSignal,
): Promise<ConnectionTestResult> {
  let run: ConnectionTestRun = NO_RUN;
  await postEventStream(
    http,
    url,
    body,
    (e) => {
      let data: unknown;
      try {
        data = JSON.parse(e.data);
      } catch {
        return;
      }
      if (typeof data !== 'object' || data === null) return;
      if (e.name === 'start')
        run = { ...run, planned: (data as { stages?: string[] }).stages ?? [] };
      else if (e.name === 'stage')
        run = { ...run, stages: [...run.stages, data as ConnectionTestStage] };
      else if (e.name === 'done') run = { ...run, result: data as ConnectionTestResult };
      else return;
      progress(run);
    },
    signal,
  );
  if (run.result === null) throw new ApiError(0, null, null);
  return run.result;
}
