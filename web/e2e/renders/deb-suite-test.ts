import { Page, expect } from '@playwright/test';
import { ui } from '../texts';
import { locale } from './paths';
import { TestResult, exchange, passedTest, stage, testStream } from './upstream-test';

const url = 'https://packages.vendor.example.com/debian/';
const release = `${url}dists/bookworm/Release`;

/** The address answers a listing: nothing signed was asked, so the stage Signature is skipped (formats/debian.md Q-DEB-1321). */
function listing(): TestResult {
  const passed = passedTest({ asked: url, format: { probePath: 'none', contentType: 'text/html' } });
  const skipped = stage('signature', 0, { upstreamKeys: '1' }, {
    state: 'skipped',
    reason: 'nothing_signed_asked',
    detail: `GET ${url} asks the upstream's address and no file it signs, so there is no signature to verify`,
  });
  return { ...passed, stages: [...passed.stages, skipped] };
}

/** The release of the suite named, which no key entered verifies (Q-DEB-76160). */
function otherKey(): TestResult {
  const passed = passedTest({ asked: release, format: { file: 'dists/bookworm/Release' } });
  const failed = stage('signature', 41, { request: `GET ${release}.gpg`, status: '200 OK', upstreamKeys: '1' }, {
    state: 'failed',
    reason: 'deb_upstream_signature_invalid',
    detail: "No key of deb.upstreamKeys verifies the upstream's release document (unknown_key); the signature names the key ID 52EC00DCFEEB4CE1.",
    exchange: exchange(`${release}.gpg`, 200, { 'Content-Type': 'application/pgp-signature' }, '-----BEGIN PGP SIGNATURE-----'),
  });
  return { ...passed, passed: false, stages: [...passed.stages, failed] };
}

/** What the test offers of the keyring Quader ships for Debian: the key that verifies the release stands for the nine (Q-DEB-76170). */
const debianKeys = {
  setting: '/deb/upstreamKeys',
  value: '-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmDMEZ9Q2ABYJKwYBBAHaRw8BAQdA0Ok3\n=Ab12\n-----END PGP PUBLIC KEY BLOCK-----\n',
  facts: Object.entries({
    offeredKey: 'Debian Stable Release Key (13/trixie) <debian-release@lists.debian.org>',
    fingerprint: '41587F7DB8C774BCCF131416762F67A0B2C39DE4',
    created: '2025-04-20',
    offeredKeys: '9',
    shippedWith: 'Debian',
  }).map(([name, value]) => ({ name, value })),
};

/** The release of the suite named with the keys Quader ships offered: the one key entered has expired, or none is entered. */
function offered(expired: boolean): TestResult {
  const passed = passedTest({ asked: release, format: { file: 'dists/bookworm/Release' } });
  const old = 'Vendor Mirror Key 2022 <mirror@vendor.example.com>';
  const asked = { request: `GET ${release}.gpg`, status: '200 OK' };
  const signature = expired
    ? stage('signature', 41, { ...asked, upstreamKeys: '1', expiredKey: old }, {
        state: 'failed',
        reason: 'upstream_keys_expired',
        detail: `the key "${old}" has expired.`,
        offer: debianKeys,
      })
    : stage('signature', 41, { ...asked, upstreamKeys: 'none' }, { offer: debianKeys });
  return { ...passed, passed: !expired, stages: [...passed.stages, signature] };
}

/**
 * The connection test of a new Debian remote of no preset (R-DEB-020, R-UI-288), answered in the browser: the address holds nothing signed,
 * so the result offers a suite to try, whose release the entered key does not verify. Where the key has expired, and where none is entered,
 * the keys Quader ships that verify the release are offered (Q-DEB-76170). Nothing is created.
 */
export async function* debSuiteTest(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  await page.locator('#f-remote-url').fill(url);
  await page.locator('#f-remote-url').press('Tab');
  await page.route('**/upstream-tests', (route) => testStream(route, listing()));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="signature"].state-skipped')).toBeVisible();
  yield 'suite';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, otherKey()));
  await page.locator('#f-remote-test-path').fill('bookworm');
  await page.locator('#f-remote-test-path').press('Enter');
  await expect(upstream.locator('[data-stage="signature"].state-failed')).toBeVisible();
  yield 'suite-other-key';
  for (const [state, expired] of [['suite-keys-expired', true], ['suite-without-keys', false]] as const) {
    await page.unroute('**/upstream-tests');
    await page.route('**/upstream-tests', (route) => testStream(route, offered(expired)));
    await page.locator('#f-remote-test-path').press('Enter');
    await expect(upstream.getByRole('button', { name: ui('upstream.test.use-keys', locale) })).toBeVisible();
    yield state;
  }
  await page.unroute('**/upstream-tests');
}
