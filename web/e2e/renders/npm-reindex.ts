import { Page, Route, expect } from '@playwright/test';
import { ui } from '../texts';
import { Schema, answer } from './answer';
import { locale } from './paths';
import { mainProject } from './seed';

/** The reindex the walk requests, as `POST …/reindex` and `GET …/reindex` answer it in the browser. */
const JOB_ID = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d42';
const REF: Schema<'JobReference'> = { id: JOB_ID, kind: 'npm-reindex', state: 'queued', href: `/api/v1/system/jobs/${JOB_ID}` };

function job(state: 'running' | 'succeeded', done: number, result: Record<string, unknown> | null): Schema<'Job'> {
  return {
    id: JOB_ID,
    kind: 'npm-reindex',
    state,
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: '2026-12-14T08:00:00Z',
    startedAt: '2026-12-14T08:00:01Z',
    finishedAt: state === 'succeeded' ? '2026-12-14T08:00:41Z' : null,
    progress: { done, total: 64, unit: 'packages' },
    result,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: '42' },
    href: `/api/v1/system/jobs/${JOB_ID}`,
  };
}

/**
 * The section **Package metadata** of the local npm repository npm-internal (R-NPM-035), built as NuGet's (nuget-reindex.ts): open with
 * no reindex, the question of **Read all packages again**, the job's progress in place (21 of 64 packages) and its outcome (64 packages
 * and 212 versions read, 5 packages rewritten, one damaged and two refused versions named). The request and `GET …/reindex` are
 * answered in the browser, so no job runs on the profile's worker.
 */
export async function* npmReindex(page: Page): AsyncGenerator<string> {
  const reindex = (url: URL): boolean => url.pathname === `/api/v1/projects/${mainProject}/repositories/npm-internal/reindex`;
  let latest: Schema<'Job'> | null = null;
  await page.route(reindex, (route: Route) => {
    if (route.request().method() === 'POST') {
      latest = job('running', 21, null);
      return answer<'JobReferenceEnvelope'>(route, { job: REF }, { status: 202 });
    }
    return answer<'RepositoryReindex'>(route, { job: latest });
  });
  yield '';

  const section = page.locator('main quader-disclosure').filter({ hasText: ui('repo.settings.npm-reindex', locale) });
  await section.locator('.toggle').first().click();
  await expect(page.locator('[data-testid="npm-reindex"]')).toBeVisible();
  await expect(page.locator('main quader-npm-reindex quader-loading')).toHaveCount(0);
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'open';

  await page.locator('[data-testid="npm-reindex"]').click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  yield 'confirm';
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(page.locator('[data-testid="npm-reindex-notice"] progress')).toBeVisible();
  yield 'running';

  latest = job('succeeded', 64, {
    packages: 64,
    versions: 212,
    rewritten: 5,
    damaged: 1,
    refused: 2,
    damagedVersions: ['@acme/ui-kit@4.1.0'],
    refusedVersions: ['@acme/legacy-grid@0.3.0', '@acme/legacy-grid@0.3.1'],
  });
  await expect(page.locator('[data-testid="npm-reindex-outcome"]')).toBeVisible({ timeout: 10_000 });
  yield 'done';
  await page.unroute(reindex);
}
