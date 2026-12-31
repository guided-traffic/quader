import { Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';

type Job = Schema<'Job'>;
type JobReference = Schema<'JobReference'>;

/** The time `minutes` from now, RFC 3339. */
function at(minutes: number): string {
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

/**
 * A running job's progress in the reader's words (R-API-015, R-UI-042, Q-UI-1885): **Run now** of the first maintenance task on System
 * status starts a run whose job the browser answers as running, 1,240 of 3,000 items, so the progress line under the task shows its bar,
 * its state and its count with the unit's word; nothing runs on the server. The task is found by its place, so the German pass walks it
 * too.
 */
export async function* runningJob(page: Page): AsyncGenerator<string> {
  const run = page.locator('quader-tasks-card tbody tr').first().locator('button.btn-tertiary');
  if ((await run.count()) === 0) return;
  const id = '0193f2a4-7c1e-7d40-9a51-3c2b1e0f9a77';
  const job: Job = {
    id,
    kind: 'repository-deletion',
    state: 'running',
    replica: 'quader-worker-7c9f8d6b5-x2kqp',
    enqueuedAt: at(-3),
    startedAt: at(-2),
    finishedAt: null,
    attempt: 1,
    maxAttempts: 10,
    progress: { done: 1240, total: 3000, unit: 'items' },
    result: null,
    error: null,
    triggeredBy: null,
    target: null,
    href: `/api/v1/system/jobs/${id}`,
  };
  const reference: JobReference = { id, kind: job.kind, state: 'queued', href: job.href };
  const started = '**/api/v1/system/tasks/*/run';
  const read = `**/api/v1/system/jobs/${id}`;
  await page.route(started, (r) => answer<'JobReferenceEnvelope'>(r, { job: reference }, { status: 202, headers: { Location: job.href } }));
  await page.route(read, (r) => answer<'Job'>(r, job));
  await run.click();
  const progress = page.locator('quader-tasks-card quader-job-progress .counts');
  await expect(progress).toBeVisible();
  await progress.scrollIntoViewIfNeeded();
  yield 'running';
  // The job's read stays answered while the screen is open: quader-job-progress polls a running job, and a poll after an unroute
  // reached the server, which knows no such job and answered 404 (a failed render in CI on 2026-12-11). The run removes it once the
  // screen is judged (endScreen of routes.ts).
  await page.unroute(started);
}
