import { expect, signInLocal, signOut, test } from '../support';

// The journey that TestUpgrade_R_HA_020_RollingFromThePreviousRelease and TestUpgrade_R_HA_020_AcrossTwoBundles run in a loop
// while the release is upgraded under it (R-HA-020). Every iteration is one fresh browser: the break-glass sign-in (a session
// created by one release must be understood by the other, R-HA-020), the screens that read through both families (the
// repository list is the management API, the status screen is the replica registry), a reload, and the sign-out. It uses
// only what the UI of the release the upgrade starts from offers too: the sign-in form, the user name and the two screens.

/** Where a request went, without its query: the lines below stand in the job log and in the uploaded files as they are printed. */
const address = (r: { url(): string }): string => r.url().split(/[?#]/)[0]!;

test('R-HA-020 R-UI-047 the UI signs in, lists the repositories and the replicas, and signs out during an upgrade', async ({ page }) => {
  // A page load that spans the window of an upgrade can meet a 404 for `main-<hash>.js` of the other release and stay blank,
  // which the shared asset store prevents (Q-HA-120). The journey names such an answer on its standard output, so that the
  // job log tells that failure from any other. It names every answer of 500 or above the same way
  // (SERVER-ERROR, with the replica when Quader answered and none when the edge did): such an iteration fails whatever else
  // it met, and the line keeps the cause in the job log when the trace is not at hand (F-64).
  // PAGE-LOAD and REQUEST-FAILED name each document the page asks for and each request that ended without a whole answer, with the
  // browser's network error: the loop tells a network of the runner that changed under the browser from a failure of the upgrade by
  // them (test/e2e/journeylog).
  page.on('request', (r) => {
    if (r.isNavigationRequest() && r.frame() === page.mainFrame()) {
      console.log(`PAGE-LOAD ${address(r)}`);
    }
  });
  page.on('requestfailed', (r) => {
    console.log(`REQUEST-FAILED ${r.failure()?.errorText ?? 'unknown'} ${r.method()} ${address(r)}`);
  });
  page.on('response', (r) => {
    if (r.status() >= 500) {
      console.log(`SERVER-ERROR ${r.status()} ${r.request().method()} ${address(r)} ${r.headers()['x-quader-replica'] ?? ''}`);
    } else if (r.status() === 404 && /\/ui\/[a-z]{2}(-[A-Z]{2})?\/[^?]*-[A-Za-z0-9_-]{8}\.(js|css)$/.test(r.url())) {
      console.log(`ASSET-SKEW ${address(r)} ${r.headers()['x-quader-replica'] ?? ''}`);
    }
  });
  await signInLocal(page);

  await page.goto('/ui/en/repositories');
  await expect(page.getByRole('heading', { name: 'Repositories', level: 1 })).toBeVisible();
  await expect(page.getByText('npm-local').first()).toBeVisible();

  await page.goto('/ui/en/admin/system');
  await expect(page.getByRole('heading', { name: 'System status', level: 1 })).toBeVisible();

  // a reload is another request, on another replica, and the session holds
  await page.reload();
  await expect(page.locator('.user-name')).toHaveText('admin');

  await signOut(page);
  await expect(page).toHaveURL(/\/ui\/en\/logged-out/);
});
