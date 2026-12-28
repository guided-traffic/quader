import { Page, expect } from '@playwright/test';
import { ui } from '../texts';
import { changeReal } from './deb-member-dates';
import { locale } from './paths';
import { otherProject } from './seed';
import { settleAct } from './settle';
import { TestResult, exchange, passedTest, stage, testStream } from './upstream-test';

/** The fields and banners a walk waits for stand still. */
async function settled(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** The test of Ubuntu's archive, whose preset asks a suite's Release, with a Valid-Until that has passed (formats/debian.md Q-DEB-23062). */
function expiredTest(accepted: boolean): TestResult {
  const asked = 'https://archive.ubuntu.com/ubuntu/dists/noble/Release';
  const passed = passedTest({ asked, format: { probePath: 'dists/noble/Release' } });
  const facts = {
    request: `GET ${asked}.gpg`,
    status: '200 OK',
    upstreamKeys: '2',
    signedBy: 'Ubuntu Archive Automatic Signing Key (2018) <ftpmaster@ubuntu.com>',
    validUntil: accepted ? '2026-06-14, date_passed, accepted_by_setting' : '2026-06-14, date_passed',
  };
  if (accepted) return { ...passed, stages: [...passed.stages, stage('signature', 38, facts)] };
  const failed = stage('signature', 38, facts, {
    state: 'failed',
    reason: 'valid_until_passed',
    detail:
      'The release of noble was valid until 2026-06-14. If this upstream is an archive that no longer changes, switch on ' +
      "'Accept releases past their Valid-Until' (deb.acceptExpiredReleases) in the repository's settings.",
    exchange: exchange(`${asked}.gpg`, 200, { 'Content-Type': 'application/pgp-signature' }, '-----BEGIN PGP SIGNATURE-----'),
  });
  return { ...passed, passed: false, stages: [...passed.stages, failed] };
}

/**
 * The connection test of a new Debian remote whose release is past its Valid-Until (R-DEB-020, R-UI-288), answered in the browser: the
 * stage Signature fails with the setting for an archive, Show the setting opens Advanced settings at it, and with it on the test passes.
 * Nothing is created.
 */
export async function* debExpiredReleaseTest(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await upstream.getByRole('button', { name: 'Ubuntu', exact: true }).click();
  await page.route('**/upstream-tests', (route) => testStream(route, expiredTest(false)));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="signature"].state-failed')).toBeVisible();
  yield 'expired';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, expiredTest(true)));
  await upstream.locator('[data-testid="upstream-open-setting"]').click();
  // The opening section moves the page and the setting in it: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await page.locator('#f-deb-acceptExpiredReleases').check();
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="signature"].state-passed')).toBeVisible();
  await settled(page);
  yield 'accepted';
  await page.unroute('**/upstream-tests');
}

/** A Debian remote's settings read with Accept releases past their Valid-Until on: the banner that stands as long as the setting (Q-DEB-23060). */
export async function* debExpiredReleasesAccepted(page: Page): AsyncGenerator<string> {
  const repo = `**/api/v1/projects/${otherProject}/repositories/debian`;
  await page.route(repo, (route) => changeReal<'Repository'>(route, (body) => ({ ...body, deb: { ...body.deb!, acceptExpiredReleases: true } })));
  await page.reload();
  await expect(page.locator('main .banner-warning').first()).toBeVisible();
  const box = page.locator('#f-deb-acceptExpiredReleases');
  await page.locator('main quader-disclosure').filter({ has: box }).locator('button').first().click();
  await expect(box).toBeChecked();
  await expect(box).toBeVisible();
  await settled(page);
  yield 'expired-releases';
  await page.unroute(repo);
}
