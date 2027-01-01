import { APIRequestContext, Page, expect } from '@playwright/test';
import { createHash } from 'node:crypto';
import { gzipSync } from 'node:zlib';
import { answer, read, Schema } from './answer';
import { openScripts } from './debdocs';
import { locale } from './paths';
import { expectStatus, patient, tarEntry } from './seed';
import { ui } from '../texts';
import { settleAct } from './settle';
import { TestResult, exchange, failedTest, passedTest, stage, testStream } from './upstream-test';

/*
 * The apk packages of the renders (formats/alpine.md R-APK-013, R-APK-022). The seed uploads each package with one PUT to its directory
 * of the repository's apk address, as the setup's curl does, with the token as the password of Basic. A package is a v2 .apk of two gzip
 * members, its control part (`.PKGINFO`, the tar without its end, as abuild writes it) and its data part, unsigned, a few hundred bytes;
 * the same bytes again answer 200 and change nothing.
 *
 *   acme-agent 1.4.2-r0  in v3.25/main/x86_64 and v3.25/main/aarch64: ten dependencies (shared objects, commands, a versioned name, a
 *                        conflict), what it provides and replaces, the facts of the version page, its size and build time per file, and
 *                        the scripts apk runs as root with a trigger on two folders (R-APK-11560)
 *   acme-agent 1.4.1-r0  the version before it, in x86_64
 *   acme-config 2.1.0-r0 a noarch package in x86_64 without a script, the name acme-agent depends on
 */

/**
 * The repositories, in the other project: the local one the seed uploads to, a remote of Alpine's mirror (the preset, offline in the
 * profile), a remote of OpenWrt's downloads that fetches nothing, and the virtual over the local one and Alpine's, the local one its
 * deploy target (R-APK-018).
 */
export const apkRepos = { local: 'alpine-local', alpine: 'alpine-cdn', openwrt: 'openwrt-downloads', virtual: 'alpine-all' } as const;

/** The version the screens open. */
export const apkPackage = { format: 'apk', name: 'acme-agent', repo: apkRepos.local, version: '1.4.2-r0' } as const;

const DIR = 'v3.25/main';

interface ApkSeed {
  readonly name: string;
  readonly version: string;
  readonly arch: string;
  readonly dir: string;
  readonly desc: string;
  readonly depends?: readonly string[];
  readonly provides?: readonly string[];
  readonly replaces?: readonly string[];
  /** The control member's entries beside .PKGINFO, and the folders the trigger watches. */
  readonly scripts?: readonly (readonly [string, string])[];
  readonly triggers?: string;
  readonly days: number;
}

const AGENT_DEPENDS = (arch: string): readonly string[] => [
  `so:libc.musl-${arch}.so.1`,
  'so:libcrypto.so.3',
  'so:libssl.so.3',
  'so:libcurl.so.4',
  'so:libz.so.1',
  'ca-certificates-bundle',
  'busybox>=1.37',
  'acme-config=2.1.0-r0',
  'cmd:jq',
  '!acme-agent-legacy',
];

const AGENT_SCRIPTS: readonly (readonly [string, string])[] = [
  ['.pre-install', '#!/bin/sh\n\naddgroup -S acme 2>/dev/null\nadduser -S -D -H -h /var/lib/acme-agent -s /sbin/nologin -G acme -g acme-agent acme 2>/dev/null\n\nexit 0\n'],
  ['.post-install', '#!/bin/sh\n\ninstall -d -o acme -g acme -m 0750 /var/lib/acme-agent /var/log/acme-agent\nrc-update -q add acme-agent default || true\n\nexit 0\n'],
  ['.pre-deinstall', '#!/bin/sh\n\nrc-service --ifstarted acme-agent stop\nrc-update -q del acme-agent default || true\n\nexit 0\n'],
  ['.trigger', '#!/bin/sh\n\nfor folder in "$@"; do\n  /usr/bin/acme-agent plugins --index "$folder"\ndone\n'],
];

const PACKAGES: readonly ApkSeed[] = [
  { name: 'acme-config', version: '2.1.0-r0', arch: 'noarch', dir: 'x86_64', desc: 'Shared configuration of the platform agents', days: 9 },
  { name: 'acme-agent', version: '1.4.1-r0', arch: 'x86_64', dir: 'x86_64', desc: 'Metrics and log shipping agent of the platform team', depends: AGENT_DEPENDS('x86_64'), days: 6 },
  ...['x86_64', 'aarch64'].map((arch) => ({
    name: 'acme-agent',
    version: apkPackage.version,
    arch,
    dir: arch,
    desc: 'Metrics and log shipping agent of the platform team',
    depends: AGENT_DEPENDS(arch),
    provides: [`cmd:acme-agent=${apkPackage.version}`, `so:libacme.so.1=1.4.2`],
    replaces: ['acme-agent-legacy'],
    scripts: AGENT_SCRIPTS,
    triggers: '/usr/lib/acme-agent/plugins /usr/share/acme-agent/dashboards/*',
    days: 2,
  })),
];

/** A gzip member of tar entries; the control member has no end blocks, the data member has them (apk-v2(5)). */
function member(entries: readonly (readonly [string, Buffer])[], end: boolean): Buffer {
  return gzipSync(Buffer.concat([...entries.map(([name, body]) => tarEntry(name, body)), ...(end ? [Buffer.alloc(1024)] : [])]));
}

/** The v2 package of the seed; deterministic, so a second run sends the same bytes. */
function apkFile(p: ApkSeed): Buffer {
  const readme = Buffer.from(`${p.name} ${p.version} for ${p.arch}\n`);
  const data = member(
    [
      ['usr/', Buffer.alloc(0)],
      ['usr/share/', Buffer.alloc(0)],
      [`usr/share/${p.name}/`, Buffer.alloc(0)],
      [`usr/share/${p.name}/README`, readme],
    ],
    true,
  );
  // The build for aarch64 is a job of its own: later and smaller, so the version page names both files' facts (Q-APK-37451).
  const arm = p.arch === 'aarch64';
  const built = Math.floor(Date.UTC(2026, 11, 17) / 1000) - p.days * 86_400 + (arm ? 420 : 0);
  const lines = [
    '# Generated by abuild 3.15.0',
    `pkgname = ${p.name}`,
    `pkgver = ${p.version}`,
    `pkgdesc = ${p.desc}`,
    `url = https://git.example-company.com/platform/${p.name}`,
    `builddate = ${built}`,
    'packager = Platform Builder <builder@example-company.com>',
    `size = ${p.name !== 'acme-agent' ? 20_480 : arm ? 4_608_000 : 4_812_800}`,
    `arch = ${p.arch}`,
    `origin = ${p.name}`,
    `commit = ${createHash('sha1').update(`${p.name}-${p.version}`).digest('hex')}`,
    'maintainer = Platform Team <platform@example-company.com>',
    'license = Apache-2.0',
    ...(p.depends ?? []).map((d) => `depend = ${d}`),
    ...(p.provides ?? []).map((d) => `provides = ${d}`),
    ...(p.replaces ?? []).map((d) => `replaces = ${d}`),
    ...(p.triggers === undefined ? [] : [`triggers = ${p.triggers}`]),
    `datahash = ${createHash('sha256').update(data).digest('hex')}`,
    '',
  ];
  const scripts = (p.scripts ?? []).map(([name, body]) => [name, Buffer.from(body)] as const);
  return Buffer.concat([member([['.PKGINFO', Buffer.from(lines.join('\n'))], ...scripts], false), data]);
}

/**
 * The package Upload package chooses (formats/alpine.md R-APK-022): the next release of acme-agent for x86_64, which the seed never
 * uploads; the walk answers the deploy, so the repository stays as it is.
 */
export const apkUpload = { name: 'acme-agent', version: '1.4.3-r0', directory: DIR, arch: 'x86_64' } as const;

/** The bytes of the package Upload package chooses. */
export function apkUploadBytes(): Buffer {
  return apkFile({ ...PACKAGES[2]!, version: apkUpload.version, days: 0 });
}

/** Uploads the packages. A package stored already answers 200 for the same bytes, which is kept. */
export async function seedApk(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Basic ${Buffer.from(`quader:${token}`).toString('base64')}` };
  for (const p of PACKAGES) {
    const path = `/api/apk/${project}/${apkRepos.local}/${DIR}/${p.dir}/${p.name}-${p.version}.apk`;
    const res = await patient(() => ctx.put(path, { data: apkFile(p), headers: auth }));
    await expectStatus(res, [200, 201], `upload ${path}`);
  }
}

/** Waits until every finite animation of the page has run. */
async function still(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** Opens the section of the repository's settings named by the unit of its heading, and answers it. */
async function openSection(page: Page, unit: string) {
  const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui(unit, locale) });
  await toggle.click();
  return toggle.locator('xpath=ancestor::quader-disclosure[1]');
}

/**
 * A new apk remote (formats/alpine.md R-APK-017, R-APK-022): Alpine Linux pressed with its mirror in the field; Advanced settings open with
 * the preset's upstream keys in their field; then OpenWrt pressed, its downloads in the field. Nothing is created.
 */
export async function* apkRemoteForm(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://cdn.alpinelinux.org/');
  yield 'presets';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-apk-upstreamKeys')).not.toHaveValue('');
  yield 'advanced';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  // The closing section moves the presets above it in a narrow window: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await page.locator('quader-upstream-settings button.preset', { hasText: 'OpenWrt' }).click();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://downloads.openwrt.org/');
  yield 'openwrt';
}

/** A mirror's address that ends at a release, whose indexes stand in main and community; made up, answered in the browser. */
const RELEASE = 'https://mirror.example.org/alpine/v3.25/';

/** The connection test of an Alpine remote at `RELEASE` in one of its outcomes (formats/alpine.md R-APK-017, Q-APK-108080). */
function apkTest(state: 'offer' | 'named' | 'absent' | 'signed'): TestResult {
  const index = 'main/x86_64/APKINDEX.tar.gz';
  const passed = passedTest({ asked: `${RELEASE}${index}`, format: { probePath: index, contentType: 'application/octet-stream' } });
  const found = ['main/x86_64', 'community/x86_64'];
  if (state === 'signed') {
    // The key's ID is a detail of the row that names the key (R-UI-283): the render check hash-primary reads this picture.
    const signed = { signedBy: 'alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub (RSA 4096)', keyId: '6165ee59a1c07d4b9a2f3e58d05c41b7', packages: '5412' };
    return { ...passed, stages: [...passed.stages, stage('signature', 31, { ...signed, leftOut: '3', firstLeftOut: 'entry 7: no version' })] };
  }
  const facts = (name: string, dirs: readonly string[]) => dirs.map((value) => ({ name, value }));
  if (state === 'named') return { ...passed, stages: [...passed.stages, stage('directories', 48, {}, { facts: facts('directoryFound', found) })] };
  const missing = stage(
    'directories',
    22,
    {},
    {
      facts: facts('directoryMissing', ['latest-stable/main/x86_64', 'latest-stable/community/x86_64']),
      offer: { setting: '/apk/directories', value: '', values: found, facts: [] },
    },
  );
  const result = { ...passed, stages: [...passed.stages, missing] };
  if (state === 'offer') return result;
  const last = `${RELEASE}community/x86_64/APKINDEX.tar.gz`;
  return failedTest(result, 'format', 'apk_directory_missing', `No package index was found below this address: ${last} answered 404.`, {
    exchange: exchange(last, 404, { 'Content-Type': 'text/html' }, '<html><head><title>404 Not Found</title></head></html>'),
  });
}

/**
 * The connection test of a new Alpine remote that names no directory (formats/alpine.md R-APK-017, Q-APK-108080), answered in the browser so
 * no upstream is asked: a mirror's test that finds the indexes in other directories than the default ones shows both and offers what it
 * found; a holder of `repositories:write-config` puts them in the field with one press, anyone else reads the list with its reason
 * (Q-APK-108070); a test that finds no index names the setting; a verified index names its key and keeps the key's ID as a detail. Nothing is created.
 */
export async function* apkRemoteTest(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  // The opening section moves the mode: the press waits for it, and the address for the mirror's fields (Q-UI-2584).
  await settleAct(page);
  const mirror = page.locator('input[name="remote-mode"][value="mirror"]');
  if (await mirror.isEnabled()) {
    await mirror.check();
    await expect(page.locator('#f-apk-mirror-directories')).toBeVisible();
  } else {
    await expect(page.locator('#f-apk-directories')).toHaveJSProperty('readOnly', true);
  }
  await page.locator('#f-remote-url').fill(RELEASE);
  await page.locator('#f-remote-url').press('Tab');
  const upstream = page.locator('quader-upstream-settings');
  const test = async (state: Parameters<typeof apkTest>[0]) => {
    await page.unroute('**/upstream-tests');
    await page.route('**/upstream-tests', (route) => testStream(route, apkTest(state)));
  };
  await test('offer');
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-testid="upstream-directories-offer"]')).toBeVisible();
  await settleAct(page);
  yield 'found-elsewhere';
  const use = upstream.locator('[data-testid="upstream-use-offer"]');
  if (await use.count()) {
    await test('named');
    await use.click();
    await expect(page.locator('#f-apk-directories')).toHaveValue('main/x86_64\ncommunity/x86_64');
    await settleAct(page);
    yield 'named';
  }
  await test('absent');
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-testid="connection-test-reason"]')).toBeVisible();
  await settleAct(page);
  yield 'missing';
  await test('signed');
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="signature"].state-passed')).toBeVisible();
  await settleAct(page);
  yield 'signed';
  await page.unroute('**/upstream-tests');
}

/**
 * An apk repository's signing keys (R-UI-290, R-APK-011): its generated primary key and a next key, answered in the browser beside it,
 * each with its key file's address; then the primary key's details with its key id (R-APK-010). Nothing is changed on the server.
 */
export async function* apkKeys(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/projects/*/repositories/*/signing-keys', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const real = await route.fetch();
    const body = await read<'SigningKeyList'>(real);
    const primary = body.keys[0];
    if (!primary) return route.fulfill({ response: real });
    const at = new Date(Date.now() - 86_400_000).toISOString();
    const next: Schema<'SigningKey'> = {
      ...primary,
      state: 'next',
      fingerprint: '5be0c1d27a3f48e69b0d2c4e6f8a1b3c5d7e9f0a2b4c6d8e0f1a3b5c7d9e1f20',
      keyId: '7c41e09ab3d25f86e1c07d4b9a2f3e58',
      keyName: `${apkRepos.local}-7c41e09a.rsa.pub`,
      promotedAt: null,
      // A generated key is dated an hour before it was made, as the server dates it (`keyLead` of internal/repokeys/custody.go, Q-DEB-30).
      keyCreatedAt: new Date(Date.parse(at) - 3_600_000).toISOString(),
      createdAt: at,
    };
    return answer<'SigningKeyList'>(route, { ...body, keys: [next, ...body.keys] }, { response: real });
  });
  await page.reload();
  const section = await openSection(page, 'ci.issuer.keys');
  await expect(section.locator('[data-testid="signing-key-table"] tbody tr')).toHaveCount(2);
  await expect(section.locator('[data-testid="signing-key-file"]')).toHaveCount(2);
  await still(page);
  yield 'keys';
  await section.locator('tr[data-state="primary"] quader-hash-details button').click();
  await expect(page.locator('quader-detail-popover-panel')).toBeVisible();
  yield 'key-id';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** An apk repository's index (R-UI-291, R-APK-022): its two architecture directories with their package counts, as the seed left them. */
export async function* apkIndex(page: Page): AsyncGenerator<string> {
  const section = await openSection(page, 'repo.settings.index-state');
  await expect(section.locator('[data-testid="index-state-table"] tbody tr')).toHaveCount(2);
  await still(page);
  yield 'index';
}

/** Details with its install scripts closed, then every one open (R-APK-11560). */
export async function* apkScripts(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-package-scripts quader-disclosure').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await openScripts(page);
  yield 'scripts';
}
