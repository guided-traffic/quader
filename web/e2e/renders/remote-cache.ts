import { Page, Route, expect } from '@playwright/test';
import { amend, answer, Schema } from './answer';
import { mainProject } from './seed';
import { settleAct } from './settle';

/** The deletion the walk requests, as `DELETE …/cache` and the job's read answer it in the browser. */
const JOB_ID = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d50';

function job(done: number, repository: string): Schema<'Job'> {
  return {
    id: JOB_ID,
    kind: 'remote-cache-delete',
    state: 'running',
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: '2026-12-10T08:00:00Z',
    startedAt: '2026-12-10T08:00:01Z',
    finishedAt: null,
    progress: { done, total: 1240, unit: 'items' },
    result: null,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: repository },
    href: `/api/v1/system/jobs/${JOB_ID}`,
  };
}

/** The figures, the deletion and the job of a repository, answered in the browser, so the seed's repository keeps its cache. */
async function answerCache(page: Page, base: string, repository = `${mainProject}/npmjs`): Promise<void> {
  await page.route(
    (url: URL) => url.pathname === `${base}/storage-quota`,
    (route: Route) => answer<'RepositoryStorageQuota'>(route, { repository, quotaBytes: null, usedBytes: 1_610_612_736, scheduledBytes: 0, reached: false }),
  );
  await page.route(
    (url: URL) => url.pathname === `${base}/cache`,
    (route: Route) =>
      answer<'JobReferenceEnvelope'>(
        route,
        { job: { id: JOB_ID, kind: 'remote-cache-delete', state: 'queued', href: `/api/v1/system/jobs/${JOB_ID}` } },
        { status: 202 },
      ),
  );
  await page.route((url: URL) => url.pathname === `/api/v1/system/jobs/${JOB_ID}`, (route: Route) => answer<'Job'>(route, job(310, repository)));
}

/** Opens Advanced and waits for the line of Delete cache, scrolled into view. */
async function openAdvanced(page: Page) {
  const advanced = page.locator('main quader-disclosure.advanced');
  // The settings above load as the page opens and move this section (Q-UI-2612).
  await expect(advanced.locator('.toggle').first()).toBeVisible();
  await settleAct(page);
  await advanced.locator('.toggle').first().click();
  const line = page.locator('main #cache');
  await expect(line.locator('.btn-danger')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await line.scrollIntoViewIfNeeded();
  return line;
}

/**
 * **Delete cache** of the project's remote npmjs while it is disabled (repositories-and-proxy.md Q-REPO-505, R-UI-087): the section
 * **Advanced** open with the line and its figure (1.5 GiB), the question, then the job in the button's place (310 of 1,240 files).
 * The repository's read says `disabled`, and its figures, the deletion and the job are answered in the browser, so the seed's
 * repository serves on and keeps its cache.
 */
export async function* deleteRemoteCache(page: Page): AsyncGenerator<string> {
  const base = `/api/v1/projects/${mainProject}/repositories/npmjs`;
  await page.route(
    (url: URL) => url.pathname === base,
    (route: Route) => (route.request().method() === 'GET' ? amend<'Repository'>(route, { disabled: true }) : route.fallback()),
  );
  await answerCache(page, base);
  await page.reload();
  const line = await openAdvanced(page);
  yield 'advanced';

  await line.locator('.btn-danger').click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  yield 'confirm';
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(line.locator('quader-job-progress progress')).toBeVisible();
  yield 'running';
}

/**
 * The same act for a member who may use npmjs but not read its settings, and whom a policy gives `delete` on it (Q-REPO-505): the
 * consumer view with **Advanced** holding **Delete cache** alone. The repository's read says `disabled`, and the permission check
 * answers `delete` on npmjs as such a policy would; every other check is the server's.
 */
export async function* deleteRemoteCacheAlone(page: Page): AsyncGenerator<string> {
  const base = `/api/v1/projects/${mainProject}/repositories/npmjs`;
  await page.route(
    (url: URL) => url.pathname === base,
    (route: Route) => (route.request().method() === 'GET' ? amend<'RepositoryConsumerView'>(route, { disabled: true }) : route.fallback()),
  );
  await page.route('**/api/v1/authz/check', (route: Route) => {
    const { checks } = route.request().postDataJSON() as { checks: { repository: string; action: string }[] };
    return amend<'PermissionCheckResponse'>(route, (body) => ({
      ...body,
      results: body.results.map((r, n) => (checks[n]?.repository === `${mainProject}/npmjs` && checks[n]?.action === 'delete' ? { ...r, allowed: true } : r)),
    }));
  });
  await answerCache(page, base);
  await page.reload();
  await openAdvanced(page);
  yield 'alone';
}

/**
 * The same act on a well-known registry that is switched off, upstream/npmjs, for an administrator on its settings (Q-REPO-505, amended
 * 2026-12-10): no Advanced of a project's acts, **Advanced** with **Delete cache** alone. The repository's read says `disabled`, as the
 * registry's state does; its figures, the deletion and the job are answered in the browser.
 */
export async function* deleteRemoteCacheWellKnown(page: Page): AsyncGenerator<string> {
  const base = '/api/v1/projects/upstream/repositories/npmjs';
  await page.route(
    (url: URL) => url.pathname === base,
    (route: Route) => (route.request().method() === 'GET' ? amend<'Repository'>(route, { disabled: true }) : route.fallback()),
  );
  await answerCache(page, base, 'upstream/npmjs');
  await page.reload();
  await openAdvanced(page);
  yield 'alone';
}
