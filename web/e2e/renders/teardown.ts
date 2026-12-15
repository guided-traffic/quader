import { existsSync } from 'node:fs';
import { request } from '@playwright/test';
import { authFile, edge } from './paths';
import { Api } from './seed';
import sheet from './sheet';

/**
 * The global teardown of `make ui-renders`: the contact sheet (sheet.ts), then the instance's vulnerability database back. The seed's
 * `resetImageScans` (scanners.ts) removes the database in use, so that the image pages read **No database** whichever backend ran before;
 * without it the instance stayed without a database until the next six-hourly run of `vuln-sync-grype-db`, and every image it scanned
 * waited (the owner's instance 1 twice on 2026-11-27, R-VULN-053). The run asks the task once through the API as the administrator,
 * as **Import now** does; it does not wait for it. The task reads Grype's listing again and records the archive `upstream/scanner-grype` still
 * holds, so it fetches the archive only when the repository lost it or a newer one is published (R-VULN-057). A job of CI (`CI` set) renders against a profile of its
 * own that ends with the job, and asks nothing of the publisher. Nor does a run that started its backend (`UI_RENDERS_OWN_BACKEND`, renders.sh):
 * that backend ends with the run, the next one with scanners fetches the database at its start (scanners.sh), and the request to Grype's
 * publisher would fail the run's check that no render reaches the internet (Q-UI-2149).
 */
export default async function teardown(): Promise<void> {
  // `make docs-shots` renders no screen: the contact sheet of the last pass of the renders stays.
  if (process.env['UI_DOCS_SHOTS'] !== '1') sheet();
  if (process.env['CI'] || process.env['UI_RENDERS_OWN_BACKEND'] === '1' || !existsSync(authFile('admin'))) return;
  const ctx = await request.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile('admin') });
  try {
    const api = await Api.of(ctx, edge);
    const res = await api.post('/api/v1/system/tasks/vuln-sync-grype-db/run', undefined);
    // 409: a run of the task is queued or running already, which records the database as well.
    if (![202, 409].includes(res.status())) {
      console.warn(`ui-renders: the run of vuln-sync-grype-db that gives the instance its database back: ${res.status()} ${(await res.text()).slice(0, 300)}`);
    }
  } catch (e) {
    console.warn(`ui-renders: the run of vuln-sync-grype-db that gives the instance its database back failed: ${String(e)}`);
  } finally {
    await ctx.dispose();
  }
}
