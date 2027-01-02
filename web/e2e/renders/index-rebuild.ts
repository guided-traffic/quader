import { Page, Route, expect } from '@playwright/test';
import { ui } from '../texts';
import { Schema, answer } from './answer';
import { locale } from './paths';
import { otherProject } from './seed';
import { settleAct } from './settle';

/** The build the walk requests, as `POST …/reindex` and `GET …/reindex` answer it in the browser. */
const JOB_ID = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d50';
/** The automatic build that ran before the page opened. */
const EARLIER_ID = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d51';

function job(id: string, kind: string, state: 'running' | 'succeeded', done: number): Schema<'Job'> {
  const at = (minutes: number): string => new Date(Date.now() - minutes * 60_000).toISOString();
  return {
    id,
    kind,
    state,
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: at(state === 'running' ? 0 : 95),
    startedAt: at(state === 'running' ? 0 : 95),
    finishedAt: state === 'succeeded' ? at(94) : null,
    progress: { done, total: 4, unit: 'steps' },
    result: null,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: '42' },
    href: `/api/v1/system/jobs/${id}`,
  };
}

/**
 * The section **Indexes** of a repository whose format keeps a built index without an index state (R-UI-291, Q-UI-2407: a Conda or
 * RubyGems virtual repository, R-CONDA-018, R-GEMS-020): the rebuild alone with the last build, which succeeded, the question of
 * **Rebuild all indexes**, the build in place (1 of 4 steps), then the same build waiting for a full object store. `GET …/reindex` and the
 * request are answered in the browser, so no job runs on the profile's worker.
 */
export function indexRebuild(repoKey: string, kind: string): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    const reindex = (url: URL): boolean => url.pathname === `/api/v1/projects/${otherProject}/repositories/${repoKey}/reindex`;
    let latest: Schema<'Job'> = job(EARLIER_ID, kind, 'succeeded', 4);
    await page.route(reindex, (route: Route) => {
      if (route.request().method() === 'POST') {
        latest = job(JOB_ID, kind, 'running', 1);
        return answer<'JobReferenceEnvelope'>(route, { job: { id: JOB_ID, kind, state: 'queued', href: latest.href } }, { status: 202 });
      }
      return answer<'RepositoryReindex'>(route, { job: latest });
    });
    await page.reload();
    const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('repo.settings.index-state', locale) });
    // The sections above load as the page opens and move this one (Q-UI-2612).
    await expect(toggle).toBeVisible();
    await settleAct(page);
    await toggle.click();
    const section = toggle.locator('xpath=ancestor::quader-disclosure[1]');
    await expect(section.locator('[data-testid="index-rebuild-state"]')).toBeVisible();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    yield 'indexes';

    await section.locator('[data-testid="index-state-reindex"]').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible();
    yield 'confirm';
    await dialog.locator('.dialog-actions .btn-confirm').click();
    await expect(section.locator('[data-testid="index-rebuild-state"] progress')).toBeVisible();
    yield 'started';
    latest = {
      ...job(JOB_ID, kind, 'running', 0),
      state: 'queued',
      attempt: 0,
      progress: null,
      error: {
        code: 'waiting_for_store',
        reason: 'store_full',
        detail:
          'quota_exceeded: The object store of connection "default" refuses the write because it is full or over its quota (XMinioStorageFull); nothing was stored. An administrator of the installation has to free space in the store or raise its quota.',
        since: new Date(Date.now() - 42 * 60_000).toISOString(),
        tries: 6,
      },
    };
    await expect(section.locator('[data-testid="index-rebuild-error"]')).toBeVisible();
    yield 'waiting';
    await page.unroute(reindex);
  };
}
