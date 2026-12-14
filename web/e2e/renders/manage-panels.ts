import { Page, Route, expect } from '@playwright/test';
import { Schema, amend, answer } from './answer';

/** A mirror's status as `GET …/mirror` answers it: scheduled after a complete pass, with a bound (R-REPO-056). */
const MIRROR_STATUS: Schema<'MirrorStatus'> = {
  mode: 'mirror',
  state: 'scheduled',
  pass: null,
  lastCompletePass: {
    kind: 'incremental',
    method: 'feed',
    startedAt: '2026-12-03T06:00:00Z',
    finishedAt: '2026-12-03T06:04:12Z',
    outcome: 'complete',
    packages: 42,
    packagesFailed: 0,
    itemsStored: 318,
    bytesStored: 48_234_496,
    discoveryComplete: true,
    discoveryNote: null,
  },
  nextPassAt: '2026-12-03T12:00:00Z',
  lastFullPassAt: '2026-11-30T02:00:00Z',
  errors: { consecutiveFailures: 0, lastAt: null, lastCode: null, lastMessage: null },
  rateLimit: { waits: 0, waitSeconds: 0, lastAt: null, lastStatus: null, until: null },
  bound: { reached: null, at: null, maxBytes: 10_737_418_240, usedBytes: 48_234_496 },
};

/**
 * The settings page of a repository as a caller who may not read its configuration (R-UI-087): the plain user, a reader of the project,
 * sees the consumer view and under its facts the panels the API lets it use. With `manage`, the permission check of the page answers
 * `manage` on the repository as a policy would grant it, in the browser, so the seed grants nothing it does not need; without it, the
 * reader's own answer stands (the import tasks of an Ansible repository). Reads that need `manage` are answered in the browser too: an
 * Ansible repository's tombstones (two deleted versions), a remote's mirror status and a NuGet or npm repository's newest reindex (none). The other
 * reads are the server's.
 */
export function managePanels(repository: string, manage = true): (page: Page) => AsyncGenerator<string> {
  return async function* (page) {
    const check = (url: URL): boolean => url.pathname === '/api/v1/authz/check';
    const [project, key] = repository.split('/');
    const base = `/api/v1/projects/${project}/repositories/${key}`;
    const tombstones = (url: URL): boolean => url.pathname === `${base}/ansible/tombstones`;
    const mirror = (url: URL): boolean => url.pathname === `${base}/mirror`;
    const reindex = (url: URL): boolean => url.pathname === `${base}/reindex`;
    if (manage) {
      await page.route(check, (route: Route) => {
        const asked = (route.request().postDataJSON() as Schema<'PermissionCheckRequest'>).checks;
        return amend<'PermissionCheckResponse'>(route, (body) => ({
          ...body,
          results: body.results.map((r, i) => (asked[i]?.repository === repository && asked[i]?.action === 'manage' ? { allowed: true } : r)),
        }));
      });
      await page.route(tombstones, (route) =>
        answer<'AnsibleTombstoneList'>(route, {
          items: [
            { name: 'acme.platform', version: '1.1.0', sha256: '9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08', deletedAt: '2026-11-30T09:12:00Z', deletedBy: 'user:priya' },
            { name: 'acme.platform', version: '0.9.0', sha256: '60303ae22b998861bce3b28f33eec1be758a213c86c93c076dbe9f558c11c752', deletedAt: '2026-11-02T16:40:00Z', deletedBy: 'user:priya' },
          ],
          nextCursor: null,
        }),
      );
      await page.route(mirror, (route) =>
        route.request().method() === 'GET'
          ? answer<'MirrorStatus'>(route, MIRROR_STATUS)
          : route.fallback(),
      );
      await page.route(reindex, (route) =>
        route.request().method() === 'GET'
          ? answer<'RepositoryReindex'>(route, { job: null })
          : route.fallback(),
      );
    }
    await page.reload();
    const sections = page.locator('main .consumer-panels quader-disclosure');
    await expect(sections.first()).toBeVisible();
    yield '';
    const toggles = page.locator('main .consumer-panels quader-disclosure .toggle[aria-expanded="false"]');
    while ((await toggles.count()) > 0) {
      const region = await toggles.first().getAttribute('aria-controls');
      const toggle = page.locator(`main quader-disclosure .toggle[aria-controls="${region}"]`);
      await toggle.click();
      await expect(toggle).toHaveAttribute('aria-expanded', 'true');
      await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
    }
    await expect(page.locator('main .consumer-panels table, main .consumer-panels quader-mirror-status [data-testid="mirror-state"], main .consumer-panels [data-testid="nuget-reindex"], main .consumer-panels [data-testid="npm-reindex"]').first()).toBeVisible();
    yield 'open';
    await page.unroute(check);
    await page.unroute(tombstones);
    await page.unroute(mirror);
    await page.unroute(reindex);
  };
}
