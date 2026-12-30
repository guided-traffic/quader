import { Page, expect } from '@playwright/test';
import { answer } from './answer';
import { otherProject } from './seed';
import { settleAct } from './settle';

/**
 * **Explain a path** of the virtual OCI repository containers (R-UI-022, R-OCI-027): an official image under its long name while the local
 * member claims the short one, which decides the Docker Hub member alone. The answer is given in the browser, since the seed holds no
 * image and no claim of one name.
 */
export async function* explainOfficialImage(page: Page): AsyncGenerator<string> {
  const resolution = (url: URL): boolean => url.pathname === `/api/v1/projects/${otherProject}/repositories/containers/resolution`;
  await page.route(resolution, (route) =>
    answer<'RepositoryResolution'>(route, {
      repository: `${otherProject}/containers`,
      descriptor: { path: 'library/nginx/_tags/1.27', kind: 'metadata', package: 'library/nginx', version: '1.27' },
      members: [
        { key: 'base-images', class: 'local', decision: 'miss' },
        { key: 'docker-hub-remote', class: 'remote', decision: 'claimed-elsewhere', decidedBy: { claim: 'nginx', claimedBy: [`${otherProject}/base-images`] } },
        { key: 'upstream/docker-hub', class: 'remote', decision: 'disabled', upstreamState: 'switched-off' },
      ],
      unreadableMembers: 0,
    }),
  );
  const form = page.locator('main quader-virtual-members form.explain');
  await form.locator('input[name="samplePath"]').fill('library/nginx/manifests/1.27');
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main [data-testid="vm-own-rule"]')).toHaveCount(1);
  await settleAct(page);
  yield 'explained';
  await page.unroute(resolution);
}
