import { Page, Route, expect } from '@playwright/test';
import { ui } from '../texts';
import { Schema, answer } from './answer';
import { locale } from './paths';
import { otherProject } from './seed';

/** The reindex the walk requests, as `POST …/reindex` and `GET …/reindex` answer it in the browser. */
const JOB_ID = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d40';
/** The reindex another administrator starts while the page is open. */
const OTHER_JOB_ID = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d41';
const REF: Schema<'JobReference'> = { id: JOB_ID, kind: 'nuget-reindex', state: 'queued', href: `/api/v1/system/jobs/${JOB_ID}` };

function job(id: string, state: 'running' | 'succeeded', done: number, result: Record<string, number> | null): Schema<'Job'> {
  return {
    id,
    kind: 'nuget-reindex',
    state,
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: '2026-12-10T08:00:00Z',
    startedAt: '2026-12-10T08:00:01Z',
    finishedAt: state === 'succeeded' ? '2026-12-10T08:00:41Z' : null,
    progress: { done, total: 120, unit: 'packages' },
    result,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: '42' },
    href: `/api/v1/system/jobs/${id}`,
  };
}

/**
 * The section **Package metadata** of the local NuGet repository nuget-internal (R-NUGET-025, Q-NUGET-182, Q-NUGET-183): closed as the
 * page opens, open with no reindex, the question of **Read all packages again**, the job's progress in place (37 of 120 packages) and
 * its outcome (120 read, 4 rewritten, 1 left as stored), then a reindex another administrator started (12 of 120): first the closed
 * section, whose heading says that it runs (Q-NUGET-184), then the section opened, as it shows it by its own read. The request and
 * `GET …/reindex` are answered in the browser, so no job runs on the profile's worker.
 */
export async function* nugetReindex(page: Page): AsyncGenerator<string> {
  const reindex = (url: URL): boolean => url.pathname === `/api/v1/projects/${otherProject}/repositories/nuget-internal/reindex`;
  let latest: Schema<'Job'> | null = null;
  await page.route(reindex, (route: Route) => {
    if (route.request().method() === 'POST') {
      latest = job(JOB_ID, 'running', 37, null);
      return answer<'JobReferenceEnvelope'>(route, { job: REF }, { status: 202 });
    }
    return answer<'RepositoryReindex'>(route, { job: latest });
  });
  yield '';

  const section = page.locator('main quader-disclosure').filter({ hasText: ui('repo.settings.nuget-reindex', locale) });
  const open = async (): Promise<void> => {
    await section.locator('.toggle').first().click();
    await expect(page.locator('[data-testid="nuget-reindex"]')).toBeVisible();
    await expect(page.locator('main quader-nuget-reindex quader-loading')).toHaveCount(0);
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  };
  await open();
  yield 'open';

  await page.locator('[data-testid="nuget-reindex"]').click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  yield 'confirm';
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(page.locator('[data-testid="nuget-reindex-notice"] progress')).toBeVisible();
  yield 'running';

  latest = job(JOB_ID, 'succeeded', 120, { read: 120, rewritten: 4, refused: 1, cleared: 0, queued: 0 });
  await expect(page.locator('[data-testid="nuget-reindex-outcome"]')).toBeVisible({ timeout: 10_000 });
  yield 'done';

  // Another administrator starts a reindex. The section reads it by itself while it is seen (every half minute while none runs and
  // it is open); the walk opens the page again rather than wait for that read, and the state is the same. Closed, the section's
  // heading says that it runs.
  latest = job(OTHER_JOB_ID, 'running', 12, null);
  await page.reload();
  await expect(section.locator('.toggle .note')).toBeVisible();
  yield 'elsewhere-closed';
  await open();
  await expect(page.locator('[data-testid="nuget-reindex-notice"] progress')).toBeVisible();
  yield 'elsewhere';
  await page.unroute(reindex);
}
