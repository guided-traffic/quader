import { Page, Route, expect } from '@playwright/test';

/**
 * The System page as the owner sees it (R-UI-277, 2026-11-29): the replicas of the three roles `api`, `packages` and `worker`, several each,
 * with names and nodes of different lengths, one table per role under the tables of the scanner kinds' replicas. The render profile runs
 * one replica of the role `all`, so the replicas and the role counts of the system facts are answered in the browser from the real
 * answers: each replica a copy of the profile's own with its name, instance, role, node and state, the counts those of the rows.
 */
const replicas: readonly { role: 'api' | 'packages' | 'worker'; name: string; node: string; state: 'ready' | 'starting' }[] = [
  { role: 'api', name: 'quader-api-6d8b9c7f5-k3m8n', node: 'wds18-k8s-w1', state: 'ready' },
  { role: 'api', name: 'quader-api-6d8b9c7f5-p9x2r', node: 'wds18-k8s-worker-large-02', state: 'ready' },
  { role: 'api', name: 'quader-api-6d8b9c7f5-z7t4h', node: 'n3', state: 'ready' },
  { role: 'packages', name: 'quader-packages-5f7d8c9b6-q2w8e', node: 'wds18-k8s-w2', state: 'ready' },
  { role: 'packages', name: 'quader-packages-5f7d8c9b6-m4n6b', node: 'wds18-k8s-w3', state: 'ready' },
  { role: 'worker', name: 'quader-worker-7f9c6d5b8-x2v4q', node: 'wds18-k8s-w1', state: 'ready' },
  { role: 'worker', name: 'quader-worker-7f9c6d5b8-h5j7k', node: 'wds18-k8s-storage-node-07', state: 'ready' },
  { role: 'worker', name: 'quader-worker-7f9c6d5b8-c3d9f', node: 'wds18-k8s-w2', state: 'starting' },
  { role: 'worker', name: 'quader-w-7f9c-a1', node: 'w4', state: 'ready' },
];

/** The real answer of a GET changed in the browser; anything else goes on. */
async function changed(page: Page, url: string, change: (body: Record<string, unknown>) => Record<string, unknown>): Promise<void> {
  await page.route(url, async (route: Route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    await route.fulfill({ response: res, body: JSON.stringify(change((await res.json()) as Record<string, unknown>)) });
  });
}

/** The page with the three roles' replicas: their tables and the scanner kinds' line up their name, node, version and state. */
export async function* threeRoles(page: Page): AsyncGenerator<string> {
  const replicasUrl = '**/api/v1/system/replicas';
  const infoUrl = '**/api/v1/system/info';
  await changed(page, replicasUrl, (b) => {
    const first = ((b['items'] as Record<string, unknown>[]) ?? [])[0] ?? {};
    return {
      ...b,
      items: replicas.map((r, i) => ({
        ...first,
        name: r.name,
        instanceUid: `5c1d9e0a-7b3f-4a2e-9d81-${String(i).padStart(12, '0')}`,
        roles: [r.role],
        pool: null,
        node: r.node,
        state: r.state,
        lost: false,
        // Every check passes: the profile's replica runs no scanner, which its checks report as degraded.
        checks: Object.fromEntries(
          Object.entries((first['checks'] as Record<string, Record<string, unknown>>) ?? {}).map(([name, c]) => [name, { ...c, status: 'pass' }]),
        ),
        degraded: [],
      })),
    };
  });
  await changed(page, infoUrl, (b) => {
    const summary = (b['replicas'] as Record<string, unknown>) ?? {};
    const roles: Record<string, { live: number; ready: number; degraded: number; nodes: number }> = {};
    for (const r of replicas) {
      const c = (roles[r.role] ??= { live: 0, ready: 0, degraded: 0, nodes: 0 });
      c.live++;
      if (r.state === 'ready') c.ready++;
      c.nodes = new Set(replicas.filter((x) => x.role === r.role).map((x) => x.node)).size;
    }
    return {
      ...b,
      replicas: { ...summary, live: replicas.length, ready: replicas.filter((r) => r.state === 'ready').length, roles },
    };
  });
  const answered = page.waitForResponse(replicasUrl);
  await page.reload();
  await answered;
  await page.waitForLoadState('networkidle');
  // A table for each role and for each of the seed's three scanner kinds, all of one group.
  await expect(page.locator('main quader-data-table[data-table-group="replicas"] table.data')).toHaveCount(3 + 3);
  yield '';
  await page.unroute(replicasUrl);
  await page.unroute(infoUrl);
}
