import { Page, Route, expect } from '@playwright/test';
import { Schema, answer as respond, problem } from './answer';

/**
 * The top bar's button **Downloads** and its panel (api-and-ui.md R-UI-210 to R-UI-212), answered in the browser: the render profile
 * fetches nothing from the internet, so the downloads from upstreams that the panel lists are the walk's. Every row is one download, the
 * unit a person asked for (operations-and-observability.md R-OPS-049): an image with its platforms' manifests, configs and layers is
 * one row with the number of its files in `parts`. The walk finds every control by its place, so the German pass walks it too. Nothing
 * is changed on the server.
 */

type Running = Schema<'UpstreamDownloadRunning'>;
type Finished = Schema<'UpstreamDownloadFinished'>;
type Waiting = Schema<'UpstreamDownloadWaiting'>;
type Failure = Schema<'RemoteDownloadFailure'>;

/** The time `seconds` before now, RFC 3339: the rows' times stay relative to the run. */
const ago = (seconds: number): string => new Date(Date.now() - seconds * 1000).toISOString();

const MiB = 1_048_576;
const DIGEST = 'sha256:7a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9';
/** The owner's image of 2026-11-26: its tag downloaded ahead fetched 31 files of every platform, 67 bytes to 12 MiB each. */
const OWNERS_IMAGE = 'guidedtraffic/stackit-s3-provisioner';
/** A scoped npm name of 120 characters: the longest a row must wrap inside itself. */
const LONG_NAME = '@acme-platform-engineering/shared-frontend-infrastructure-design-system-tokens-and-theming-utilities-for-web-apps-nextv2';

function running(over: Partial<Running>): Running {
  return {
    id: '',
    repository: { project: 'web-frontend', key: 'npmjs', format: 'npm' },
    name: '',
    version: '',
    path: '',
    parts: 1,
    bytes: 0,
    total: null,
    resumedBytes: 0,
    restarted: null,
    waitsForTurnUntil: null,
    bytesPerSecond: null,
    startedAt: ago(10),
    elapsedSeconds: 10,
    origin: 'client',
    queueOrigin: null,
    queueRow: null,
    by: null,
    replica: 'quader-packages-7d9f6c5b8-x2v4q',
    ...over,
  };
}

function finished(over: Partial<Finished>): Finished {
  return {
    id: '',
    repository: { project: 'web-frontend', key: 'npmjs', format: 'npm' },
    name: '',
    version: '',
    path: '',
    parts: 1,
    bytes: 0,
    total: null,
    resumedBytes: 0,
    bytesPerSecond: null,
    startedAt: ago(120),
    finishedAt: ago(60),
    durationSeconds: 1,
    outcome: 'completed',
    failure: null,
    origin: 'client',
    queueOrigin: null,
    queueRow: null,
    by: null,
    replica: 'quader-packages-7d9f6c5b8-x2v4q',
    ...over,
  };
}

/**
 * Six running downloads: an npm tarball with its total, halfway; a Debian package of a mirror's pass without a total; the owner's image
 * that a person downloads ahead, every platform's 31 files as one row with the total its run named, taken up again where a rollout cut it; a client's pull of an image by its
 * digest, whose files nobody names in advance, without a total, named "by digest" (R-UI-283); a 120-character scoped npm name of a bulk; the vulnerability database in its first
 * second. 140 more run than the replicas listed.
 */
function sixRunning(): Running[] {
  return [
    running({
      id: '0193d1a0-0000-7000-8000-000000000001',
      name: 'typescript',
      version: '5.9.3',
      path: 'typescript/-/typescript-5.9.3.tgz',
      bytes: 11_534_336,
      total: 23_068_672,
      bytesPerSecond: 12_897_484,
      elapsedSeconds: 42.3,
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11', name: 'sam' },
    }),
    running({
      id: '0193d1a0-0000-7000-8000-000000000002',
      repository: { project: 'platform', key: 'debian', format: 'deb' },
      name: 'linux-image-6.12.9-amd64',
      version: '6.12.9-1',
      path: 'pool/main/l/linux-signed-amd64/linux-image-6.12.9-amd64_6.12.9-1_amd64.deb',
      bytes: 41_943_040,
      bytesPerSecond: 3_250_585,
      elapsedSeconds: 13,
      origin: 'mirror',
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
    running({
      id: '0193d1a0-0000-7000-8000-000000000003',
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: OWNERS_IMAGE,
      version: '1.20.14',
      path: `${OWNERS_IMAGE}/_manifests/${DIGEST}`,
      parts: 19,
      bytes: 22_020_096,
      resumedBytes: 14_680_064,
      total: 30_408_704,
      bytesPerSecond: 5_452_595,
      elapsedSeconds: 4.1,
      origin: 'queue',
      queueOrigin: 'person',
      queueRow: '0193d19f-0000-7000-8000-000000000001',
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10', name: 'ada' },
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
    running({
      id: '0193d1a0-0000-7000-8000-000000000006',
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: 'library/ubuntu',
      version: DIGEST.replace('7a1b', '5d6e'),
      path: `library/ubuntu/_manifests/${DIGEST.replace('7a1b', '5d6e')}`,
      parts: 3,
      bytes: 13_212_058,
      total: null,
      bytesPerSecond: 8_912_896,
      elapsedSeconds: 2.2,
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11', name: 'sam' },
    }),
    running({
      id: '0193d1a0-0000-7000-8000-000000000004',
      name: LONG_NAME,
      version: '14.2.0-rc.3',
      path: `${LONG_NAME}/-/${LONG_NAME.split('/')[1]}-14.2.0-rc.3.tgz`,
      bytes: 734_003,
      total: 2_936_012,
      bytesPerSecond: 489_335,
      elapsedSeconds: 1.5,
      origin: 'queue',
      queueOrigin: 'bulk',
      queueRow: '0193d19f-0000-7000-8000-000000000002',
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
    running({
      id: '0193d1a0-0000-7000-8000-000000000005',
      repository: { project: 'upstream', key: 'scanner-trivy', format: 'oci' },
      name: 'aquasecurity/trivy-db',
      version: '2',
      path: `aquasecurity/trivy-db/_blobs/${DIGEST.replace('7a1b', '9c8d')}`,
      bytes: 262_144,
      total: 83_886_080,
      bytesPerSecond: null,
      elapsedSeconds: 0.6,
      origin: 'scanner_database',
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
  ];
}

const NAMES: readonly (readonly [format: string, project: string, key: string, name: string, version: string, file: string])[] = [
  ['npm', 'web-frontend', 'npmjs', 'react', '19.2.0', 'react/-/react-19.2.0.tgz'],
  ['npm', 'web-frontend', 'npmjs', '@angular/core', '22.0.1', '@angular/core/-/core-22.0.1.tgz'],
  ['nuget', 'dotnet', 'nuget-org', 'Newtonsoft.Json', '13.0.3', 'v3-flatcontainer/newtonsoft.json/13.0.3/newtonsoft.json.13.0.3.nupkg'],
  ['oci', 'upstream', 'docker-hub', 'library/postgres', '18.1', `library/postgres/_manifests/${DIGEST.replace('7a1b', '1f2e')}`],
  ['deb', 'platform', 'debian', 'openssl', '3.5.4-1', 'pool/main/o/openssl/openssl_3.5.4-1_amd64.deb'],
  ['ansible', 'automation', 'galaxy', 'community.general', '11.4.0', 'download/community-general-11.4.0.tar.gz'],
];

/**
 * The last 100 finished downloads: each outcome (completed; the owner's image downloaded ahead, failed with the class network at one of
 * its 23 files; a NuGet package failed with integrity; cancelled; interrupted), durations of 72 s, 0.4 s and 1 h 5 min, a client's pull
 * of an image, a file of no package named by its digest, a model's commit named by its refs, then completed downloads of every format, older and older.
 */
function hundredFinished(): Finished[] {
  const first: Finished[] = [
    finished({
      id: '0193d1b0-0000-7000-8000-000000000001',
      name: 'lodash',
      version: '4.17.21',
      path: 'lodash/-/lodash-4.17.21.tgz',
      bytes: 300_847_104,
      total: 300_847_104,
      durationSeconds: 72,
      bytesPerSecond: 4_178_432,
      finishedAt: ago(30),
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11', name: 'sam' },
    }),
    finished({
      id: '0193d1b0-0000-7000-8000-000000000002',
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: OWNERS_IMAGE,
      version: '1.20.13',
      path: `${OWNERS_IMAGE}/_manifests/${DIGEST.replace('7a1b', '3e4f')}`,
      parts: 23,
      bytes: 9_437_184,
      total: 31_457_280,
      durationSeconds: 18.2,
      bytesPerSecond: 518_532,
      finishedAt: ago(95),
      outcome: 'failed',
      failure: listFailure('network', 'connection_reset', `${OWNERS_IMAGE}/_blobs/${DIGEST.replace('7a1b', '4a5b')}`),
      origin: 'queue',
      queueOrigin: 'person',
      queueRow: '0193d19f-0000-7000-8000-000000000003',
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10', name: 'ada' },
    }),
    finished({
      id: '0193d1b0-0000-7000-8000-000000000006',
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: 'library/nginx',
      version: '1.29.3',
      path: `library/nginx/_manifests/${DIGEST.replace('7a1b', '6c7d')}`,
      parts: 9,
      bytes: 72_351_744,
      durationSeconds: 11.6,
      bytesPerSecond: 6_237_219,
      finishedAt: ago(110),
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11', name: 'sam' },
    }),
    // A file a client fetched by its digest alone, of no package: named by the image it is part of, its digest behind the button (R-UI-283).
    finished({
      id: '0193d1b0-0000-7000-8000-000000000007',
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      path: `library/redis/_blobs/${DIGEST.replace('7a1b', '8e9f')}`,
      bytes: 3_145_728,
      total: 3_145_728,
      durationSeconds: 0.9,
      bytesPerSecond: null,
      finishedAt: ago(120),
    }),
    finished({
      id: '0193d1b0-0000-7000-8000-000000000003',
      repository: { project: 'dotnet', key: 'nuget-org', format: 'nuget' },
      name: 'Microsoft.Extensions.DependencyInjection',
      version: '10.0.0',
      path: 'v3-flatcontainer/microsoft.extensions.dependencyinjection/10.0.0/microsoft.extensions.dependencyinjection.10.0.0.nupkg',
      bytes: 104_857,
      total: 104_857,
      durationSeconds: 0.4,
      bytesPerSecond: 262_142,
      finishedAt: ago(140),
      outcome: 'failed',
      failure: listFailure('integrity', 'digest_mismatch', 'v3-flatcontainer/microsoft.extensions.dependencyinjection/10.0.0/microsoft.extensions.dependencyinjection.10.0.0.nupkg'),
    }),
    finished({
      id: '0193d1b0-0000-7000-8000-000000000004',
      name: 'esbuild',
      version: '0.27.0',
      path: 'esbuild/-/esbuild-0.27.0.tgz',
      bytes: 1_048_576,
      total: 4_194_304,
      durationSeconds: 2.3,
      bytesPerSecond: 455_902,
      finishedAt: ago(200),
      outcome: 'cancelled',
      origin: 'queue',
      queueOrigin: 'probe',
      queueRow: '0193d19f-0000-7000-8000-000000000004',
    }),
    finished({
      id: '0193d1b0-0000-7000-8000-000000000005',
      repository: { project: 'platform', key: 'debian', format: 'deb' },
      name: 'firmware-nonfree',
      version: '20250808-1',
      path: 'pool/non-free-firmware/f/firmware-nonfree/firmware-misc-nonfree_20250808-1_all.deb',
      bytes: 1_717_986_918,
      total: null,
      durationSeconds: 3900,
      bytesPerSecond: 440_509,
      finishedAt: ago(320),
      outcome: 'interrupted',
      origin: 'mirror',
    }),
  ];
  // A model's commit, named by the branch and the tag that name it, its hash behind the button (R-UI-283).
  first.push(
    finished({
      id: '0193d1b0-0000-7000-8000-000000000008',
      repository: { project: 'platform', key: 'huggingface-hub', format: 'huggingface' },
      name: 'acme/support-chat-small',
      version: '1b2c'.repeat(10),
      refs: [{ name: 'main', kind: 'branch' }, { name: 'v1.2', kind: 'tag' }],
      committedAt: ago(86_400),
      path: `acme/support-chat-small/resolve/${'1b2c'.repeat(10)}/model.safetensors`,
      parts: 6,
      bytes: 438_304_768,
      total: 438_304_768,
      durationSeconds: 41,
      bytesPerSecond: 10_690_360,
      finishedAt: ago(360),
      by: { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11', name: 'sam' },
    }),
  );
  const rest = Array.from({ length: 92 }, (_, i): Finished => {
    const [format, project, key, name, version, path] = NAMES[i % NAMES.length]!;
    const bytes = 40_960 + ((i * 7_919_113) % 48_000_000);
    const duration = 0.6 + (i % 9) * 3.7;
    return finished({
      id: `0193d1b0-0000-7000-8000-${String(100 + i).padStart(12, '0')}`,
      repository: { project, key, format },
      name,
      version,
      path,
      parts: format === 'oci' ? 6 + (i % 11) : 1,
      bytes,
      total: format === 'oci' && i % 4 !== 0 ? null : bytes,
      durationSeconds: duration,
      bytesPerSecond: Math.round(bytes / duration),
      finishedAt: ago(400 + i * 97),
      origin: i % 4 === 0 ? 'mirror' : 'client',
      by: i % 4 === 0 ? null : { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11', name: 'sam' },
    });
  });
  return [...first, ...rest];
}

/**
 * The download queues an upstream's rate limit holds (remote-curation.md R-CUR-011, Q-UI-1101): the owner's Docker Hub queue of
 * 2026-11-25 with 206 rows and no time of the upstream's own, and one row of a long project's npm remote whose upstream named its time.
 */
function heldQueues(): Waiting[] {
  return [
    {
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      waiting: 206,
      upstream: 'Docker Hub',
      since: ago(3600),
      until: new Date(Date.now() + 17 * 60_000).toISOString(),
      hinted: false,
      status: 429,
    },
    {
      repository: { project: 'customer-portal-release-delivery', key: 'npm-registry-of-the-release-candidates', format: 'npm' },
      waiting: 1,
      upstream: 'registry.npmjs.org',
      since: ago(300),
      until: new Date(Date.now() + 2 * 3600_000).toISOString(),
      hinted: true,
      status: 429,
    },
  ];
}

/** What the two endpoints answer now; the walk changes it between its states. */
interface Answers {
  running: Running[];
  runningCount: number;
  finished: Finished[];
  listStatus: number;
  waiting?: Waiting[];
}

const listUrl = '**/api/v1/system/upstream-downloads';
const summaryUrl = '**/api/v1/system/upstream-downloads/summary';
const HIDDEN_KEY = 'quader.upstream-downloads.hidden-before';

async function answer(page: Page, a: Answers): Promise<void> {
  await page.unroute(listUrl);
  await page.unroute(summaryUrl);
  await page.route(listUrl, (route: Route) =>
    a.listStatus === 200
      ? respond<'UpstreamDownloadList'>(
          route,
          {
            asOf: new Date().toISOString(),
            pollSeconds: 2,
            runningCount: a.runningCount,
            running: a.running,
            finished: a.finished,
            waiting: a.waiting ?? [],
          },
          { headers: { 'Cache-Control': 'no-store' } },
        )
      : problem(route, { type: 'about:blank', title: 'Service Unavailable', status: a.listStatus, code: 'unavailable' }),
  );
  await page.route(summaryUrl, (route: Route) => respond<'UpstreamDownloadSummary'>(route, { running: a.runningCount, pollSeconds: 2 }));
}

const button = (page: Page) => page.locator('header.topbar button.downloads-button');
const drawer = (page: Page) => page.locator('.quader-drawer');

/** Loads the page again with the answers in place, so the button shows the count. */
async function reload(page: Page): Promise<void> {
  const counted = page.waitForResponse((r) => r.url().endsWith('/api/v1/system/upstream-downloads/summary'));
  await page.reload();
  await counted;
}

async function openPanel(page: Page): Promise<void> {
  await button(page).click();
  await expect(drawer(page).locator('[data-testid="upstream-downloads-running"], [data-testid="upstream-downloads-finished"]').first()).toBeVisible();
}

async function closePanel(page: Page): Promise<void> {
  await drawer(page).locator('.drawer-close').click();
  await expect(drawer(page)).toHaveCount(0);
}

/**
 * The top bar's button with nothing running, with 3 and with 140 (`99+`): the main area and the admin area show the same bar, so the
 * screen's path decides which.
 */
export async function* downloadsButtonWalk(page: Page): AsyncGenerator<string> {
  await expect(button(page)).toBeVisible();
  const a: Answers = { running: [], runningCount: 0, finished: [], listStatus: 200 };
  await answer(page, a);
  await reload(page);
  await expect(button(page).locator('.downloads-count')).toHaveCount(0);
  yield 'none';
  a.running = sixRunning().slice(0, 3);
  a.runningCount = 3;
  await reload(page);
  await expect(button(page).locator('.downloads-count')).toHaveText('3');
  yield 'three';
  a.running = sixRunning();
  a.runningCount = 140;
  await reload(page);
  await expect(button(page).locator('.downloads-count')).toHaveText('99+');
  yield 'many';
  await page.unroute(listUrl);
  await page.unroute(summaryUrl);
}

/** Grows the window to the drawer's whole content, so one picture holds every row; the next width sets the window again. */
async function wholeDrawer(page: Page): Promise<void> {
  const body = drawer(page).locator('.dl-body');
  const hidden = await body.evaluate((el) => el.scrollHeight - el.clientHeight);
  const view = page.viewportSize();
  if (view && hidden > 0) await page.setViewportSize({ width: view.width, height: Math.min(view.height + hidden, 16_000) });
}

/**
 * The panel: six running downloads and 140 more with the last 100 finished, as it opens and then whole; the filter set; everything
 * finished hidden on this device; a refresh that failed over the last rows; and both sections empty.
 */
export async function* downloadsPanelWalk(page: Page): AsyncGenerator<string> {
  await expect(button(page)).toBeVisible();
  await page.evaluate((key) => localStorage.removeItem(key), HIDDEN_KEY);
  const a: Answers = { running: sixRunning(), runningCount: 146, finished: hundredFinished(), listStatus: 200 };
  await answer(page, a);
  await reload(page);
  await openPanel(page);
  await expect(drawer(page).locator('[data-testid="upstream-downloads-finished"] li.dl-row')).toHaveCount(100);
  yield 'panel';
  const first = page.viewportSize();
  await wholeDrawer(page);
  yield 'panel-whole';
  // The states after it as a window of the width's first height shows them.
  if (first) await page.setViewportSize(first);
  const field = drawer(page).locator('#upstream-downloads-filter');
  await field.fill('nginx');
  await expect(drawer(page).locator('[data-testid="upstream-downloads-finished"] li.dl-row')).toHaveCount(1);
  await field.fill('stackit');
  await expect(drawer(page).locator('[data-testid="upstream-downloads-running"] li.dl-row')).toHaveCount(1);
  await field.fill('ubuntu');
  await expect(drawer(page).locator('[data-testid="upstream-downloads-running"] li.dl-row')).toHaveCount(1);
  yield 'filtered';
  await field.fill('');
  await drawer(page).locator('[data-testid="upstream-downloads-finished"] .dl-section-head button').click();
  await expect(drawer(page).locator('.dl-hidden')).toBeVisible();
  // The section Finished in view: the running rows stand above it.
  await drawer(page).locator('[data-testid="upstream-downloads-finished"]').evaluate((el) => el.scrollIntoView({ block: 'start' }));
  yield 'hidden';
  await drawer(page).locator('.dl-hidden button').click();
  await expect(drawer(page).locator('.dl-hidden')).toHaveCount(0);
  await drawer(page).locator('.dl-body').evaluate((el) => el.scrollTo({ top: 0 }));
  a.listStatus = 503;
  await expect(drawer(page).locator('[data-testid="upstream-downloads-refresh-failed"]')).toBeVisible({ timeout: 10_000 });
  yield 'refresh-failed';
  a.listStatus = 200;
  a.running = [];
  a.runningCount = 0;
  a.finished = [];
  await closePanel(page);
  await openPanel(page);
  await expect(drawer(page).locator('.dl-empty')).toHaveCount(2);
  yield 'empty';
  // Nothing runs while two queues wait for their upstream's rate limit (R-CUR-011, Q-UI-1101): the panel says so above Running.
  a.waiting = heldQueues();
  a.finished = hundredFinished().slice(0, 3);
  await closePanel(page);
  await openPanel(page);
  await expect(drawer(page).locator('[data-testid="upstream-downloads-waiting"] li.dl-row')).toHaveCount(2);
  yield 'limited';
  await closePanel(page);
  await page.unroute(listUrl);
  await page.unroute(summaryUrl);
}

/** The panel for a caller who manages no repository (R-OPS-052): the rows stay, without the person who caused each. */
export async function* downloadsPanelUnnamedWalk(page: Page): AsyncGenerator<string> {
  const unnamed = <T extends { by: unknown }>(rows: readonly T[]): T[] => rows.map((d) => ({ ...d, by: null }));
  await answer(page, { running: unnamed(sixRunning()), runningCount: 146, finished: unnamed(hundredFinished()), listStatus: 200 });
  await reload(page);
  await openPanel(page);
  await expect(drawer(page).locator('[data-testid="upstream-downloads-finished"] li.dl-row')).toHaveCount(100);
  await expect(drawer(page)).not.toContainText('· sam');
  yield 'panel';
  await closePanel(page);
  await page.unroute(listUrl);
  await page.unroute(summaryUrl);
}

/**
 * A failure as the panel's list answers it (R-CUR-036, Q-CUR-331): the queue's reader line of an administrator, the facts the tab
 * Downloads' sentence is made of, so the panel says what the tab says; the address is the format's preset upstream's.
 */
function listFailure(cls: Failure['class'], code: string, file: string, bound: Failure['bound'] = { key: 'model_layers', limit: 10_000, value: 10_001, raisedBy: 'nobody' }): Failure {
  const host = file.startsWith('v3-flatcontainer/')
    ? 'https://api.nuget.org'
    : file.startsWith('org/')
      ? 'https://repo.maven.apache.org/maven2'
      : file.startsWith('library/muse')
        ? 'https://registry.ollama.ai/v2'
        : file.includes('/-/')
          ? 'https://registry.npmjs.org'
          : file.startsWith('releases/')
            ? 'https://downloads.contoso.example'
            : 'https://registry-1.docker.io/v2';
  const quader = cls === 'bound' || cls === 'integrity' || cls === 'content_refused';
  const connection = cls === 'network' || cls === 'tls';
  const status: Partial<Record<Failure['class'], number>> = { upstream_error: 503, upstream_not_found: 404, bound: 200, integrity: 200, content_refused: 200, upstream_unexpected: 200 };
  return {
    class: cls,
    side: quader ? 'quader' : connection ? 'connection' : 'upstream',
    step: cls === 'bound' || cls === 'content_refused' ? 'parse' : cls === 'integrity' ? 'verify' : connection ? 'connect' : 'status',
    code,
    retry: null,
    bound: cls === 'bound' ? bound : null,
    received: null,
    expected: null,
    trace: null,
    job: null,
    file,
    address: `${host}/${file}`,
    target: null,
    status: status[cls] ?? null,
    excerpt: null,
    retryAfter: null,
    upstreamWithheld: false,
    addressWithheld: false,
    continuedFrom: null,
    restarted: null,
    upstreamName: null,
    detail: '',
    attempt: 1,
    at: ago(30),
  };
}

/** The refresh of the open panel that the walk fails on purpose. */
export const downloadsExpected = [
  { match: /^GET \/api\/v1\/system\/upstream-downloads answered 503$/, why: 'the walk fails a refresh of the open panel to render its error line' },
];

/**
 * The last finished downloads, each failure of another kind as the panel's row carries it (the queue's list form, Q-CUR-331): the
 * owner's model above Quader's layer bound, a 503 of npm's registry, a certificate the installation does not trust, a file whose digest
 * did not match, a connection reset, a tag the upstream does not have, an archive past Quader's ratio, a layer above the repository's
 * limit, a package Quader's reader refuses, a path the upstream moved and a package that was not read in time; one download that completed beside them. The rows of the queue
 * lead to their row on the tab Downloads (`?row=`).
 */
function failedFinished(): Finished[] {
  const iconsPackage = 'v3-flatcontainer/contoso.assets.icons/3.2.0/contoso.assets.icons.3.2.0.nupkg';
  const toolsPackage = 'v3-flatcontainer/contoso.tools.installer/0.9.0/contoso.tools.installer.0.9.0.nupkg';
  const symbolsPackage = 'v3-flatcontainer/contoso.diagnostics.symbols/7.0.3/contoso.diagnostics.symbols.7.0.3.nupkg';
  const modelLayer = `${OWNERS_IMAGE}/_blobs/${DIGEST.replace('7a1b', '8c9d')}`;
  const failed = (n: number | string, over: Partial<Finished>): Finished =>
    finished({ id: `0193d1b0-0000-7000-8000-0000000000f${n}`, outcome: 'failed', durationSeconds: 1.2, finishedAt: ago(30 + parseInt(`${n}`, 16) * 40), ...over });
  return [
    failed(1, {
      repository: { project: 'platform', key: 'ollama-library', format: 'ollama' },
      name: 'library/muse-glimmer-1.5',
      version: '30b-mlx-bf16',
      path: 'library/muse-glimmer-1.5/manifests/30b-mlx-bf16',
      bytes: 316_007,
      origin: 'queue',
      queueOrigin: 'person',
      queueRow: '0193a1b2-0000-7000-8000-000000000f01',
      by: { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' },
      failure: listFailure('bound', 'upstream_failed', 'library/muse-glimmer-1.5/manifests/30b-mlx-bf16'),
    }),
    failed(2, {
      name: 'left-pad',
      version: '1.3.0',
      path: 'left-pad/-/left-pad-1.3.0.tgz',
      failure: listFailure('upstream_error', 'upstream_error', 'left-pad/-/left-pad-1.3.0.tgz'),
    }),
    failed(3, {
      repository: { project: 'platform', key: 'maven-central', format: 'maven' },
      name: 'org.apache.commons:commons-lang3',
      version: '3.18.0',
      path: 'org/apache/commons/commons-lang3/3.18.0/commons-lang3-3.18.0.jar',
      failure: listFailure('tls', 'tls_untrusted', 'org/apache/commons/commons-lang3/3.18.0/commons-lang3-3.18.0.jar'),
    }),
    failed(4, {
      repository: { project: 'dotnet', key: 'nuget-org', format: 'nuget' },
      name: 'Microsoft.Extensions.DependencyInjection',
      version: '10.0.0',
      path: 'v3-flatcontainer/microsoft.extensions.dependencyinjection/10.0.0/microsoft.extensions.dependencyinjection.10.0.0.nupkg',
      bytes: 104_857,
      total: 104_857,
      origin: 'queue',
      queueOrigin: 'bulk',
      queueRow: '0193d19f-0000-7000-8000-0000000000f4',
      failure: listFailure('integrity', 'upstream_integrity_mismatch', 'v3-flatcontainer/microsoft.extensions.dependencyinjection/10.0.0/microsoft.extensions.dependencyinjection.10.0.0.nupkg'),
    }),
    failed(5, {
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: OWNERS_IMAGE,
      version: '1.20.13',
      path: `${OWNERS_IMAGE}/_blobs/${DIGEST.replace('7a1b', '4a5b')}`,
      parts: 23,
      bytes: 9_437_184,
      total: 31_457_280,
      durationSeconds: 18.2,
      failure: listFailure('network', 'upstream_unreachable', `${OWNERS_IMAGE}/_blobs/${DIGEST.replace('7a1b', '4a5b')}`),
    }),
    failed(6, {
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: 'library/postgres',
      version: '19-alpine',
      path: 'library/postgres/_manifests/19-alpine',
      origin: 'client',
      failure: listFailure('upstream_not_found', 'not_found', 'library/postgres/_manifests/19-alpine'),
    }),
    failed(8, {
      repository: { project: 'dotnet', key: 'nuget-org', format: 'nuget' },
      name: 'Contoso.Assets.Icons',
      version: '3.2.0',
      path: iconsPackage,
      bytes: 1_310_720,
      total: 1_310_720,
      failure: listFailure('bound', 'upstream_package_mismatch', iconsPackage, { key: 'archive_ratio', limit: 100, value: 101, raisedBy: 'nobody', setting: null }),
    }),
    failed(9, {
      repository: { project: 'upstream', key: 'docker-hub', format: 'oci' },
      name: OWNERS_IMAGE,
      version: '1.20.12',
      path: modelLayer,
      origin: 'client',
      failure: listFailure('bound', 'upstream_item_too_large', modelLayer, {
        key: 'repository_artifact_bytes', limit: 5_368_709_120, value: 7_516_192_768, raisedBy: 'repository', setting: 'limits.maxArtifactBytes',
      }),
    }),
    failed('a', {
      repository: { project: 'dotnet', key: 'nuget-org', format: 'nuget' },
      name: 'Contoso.Tools.Installer',
      version: '0.9.0',
      path: toolsPackage,
      bytes: 2_097_152,
      total: 2_097_152,
      failure: listFailure('content_refused', 'content_refused', toolsPackage),
    }),
    failed('b', {
      repository: { project: 'platform', key: 'contoso-downloads', format: 'generic' },
      name: 'releases/latest/agent-linux-amd64.tar.gz',
      path: 'releases/latest/agent-linux-amd64.tar.gz',
      origin: 'queue',
      queueOrigin: 'person',
      queueRow: '0193a1b2-0000-7000-8000-000000000f0b',
      by: { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' },
      failure: listFailure('upstream_unexpected', 'upstream_moved', 'releases/latest/agent-linux-amd64.tar.gz'),
    }),
    failed('c', {
      repository: { project: 'dotnet', key: 'nuget-org', format: 'nuget' },
      name: 'Contoso.Diagnostics.Symbols',
      version: '7.0.3',
      path: symbolsPackage,
      bytes: 96_468_992,
      total: 96_468_992,
      durationSeconds: 41,
      failure: listFailure('bound', 'upstream_package_mismatch', symbolsPackage, { key: 'read_seconds', limit: 30, value: 30, raisedBy: 'nobody', setting: null }),
    }),
    finished({
      id: '0193d1b0-0000-7000-8000-0000000000f7',
      name: 'lodash',
      version: '4.17.21',
      path: 'lodash/-/lodash-4.17.21.tgz',
      bytes: 1_412_415,
      total: 1_412_415,
      durationSeconds: 0.6,
      bytesPerSecond: 2_354_025,
      finishedAt: ago(320),
    }),
  ];
}

/** The panel with nothing running and the last finished downloads, eleven of them failed, each saying why in a sentence (R-UI-299). */
export async function* downloadsPanelFailedWalk(page: Page): AsyncGenerator<string> {
  await expect(button(page)).toBeVisible();
  await page.evaluate((key) => localStorage.removeItem(key), HIDDEN_KEY);
  await answer(page, { running: [], runningCount: 0, finished: failedFinished(), listStatus: 200 });
  await reload(page);
  await openPanel(page);
  await expect(drawer(page).locator('[data-testid="upstream-downloads-why"]')).toHaveCount(11);
  yield '';
  const first = page.viewportSize();
  await wholeDrawer(page);
  yield 'whole';
  if (first) await page.setViewportSize(first);
  await closePanel(page);
  await page.unroute(listUrl);
  await page.unroute(summaryUrl);
}

/**
 * The owner's model running (their report of 2026-12-21): its second attempt at 12.5 of 30.1 GiB with a bar and the time left, and a
 * model whose whole size is not known yet with a bar that runs without one (Q-UI-2522), and one that waits for its turn (R-REPO-3270);
 * then the bar's tooltip and the bytes' tooltip opened by the keyboard's focus, each saying what its value is (R-UI-300).
 */
export async function* downloadsPanelRunningWalk(page: Page): AsyncGenerator<string> {
  await expect(button(page)).toBeVisible();
  await page.evaluate((key) => localStorage.removeItem(key), HIDDEN_KEY);
  const ollama = { project: 'models', key: 'ollama-remote', format: 'ollama' } as const;
  const rows = [
    running({
      id: '0193d1a0-0000-7000-8000-0000000000e1',
      repository: ollama,
      name: 'library/muse-glimmer-1.5',
      version: '30b-mlx-bf16',
      path: 'library/muse-glimmer-1.5/manifests/30b-mlx-bf16',
      parts: 9,
      bytes: 13_421_772_800,
      resumedBytes: 8_697_308_774,
      total: 32_319_628_902,
      bytesPerSecond: 23_592_960,
      elapsedSeconds: 547,
      origin: 'queue',
      queueOrigin: 'person',
      queueRow: '0193a1b2-0000-7000-8000-000000000e01',
      by: { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'priya' },
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
    running({
      id: '0193d1a0-0000-7000-8000-0000000000e2',
      repository: ollama,
      name: 'library/llava',
      version: '13b',
      path: 'library/llava/manifests/13b',
      parts: 4,
      restarted: 'range_ignored',
      bytes: 2_469_606_195,
      bytesPerSecond: 16_043_212,
      elapsedSeconds: 154,
      origin: 'queue',
      queueOrigin: 'probe',
      queueRow: '0193a1b2-0000-7000-8000-000000000e02',
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
    running({
      id: '0193d1a0-0000-7000-8000-0000000000e3',
      repository: ollama,
      name: 'library/gemma3',
      version: '27b',
      path: 'library/gemma3/manifests/27b',
      parts: 3,
      bytes: 1_288_490_189,
      total: 18_683_107_738,
      waitsForTurnUntil: ago(-240),
      elapsedSeconds: 181,
      origin: 'queue',
      queueOrigin: 'bulk',
      queueRow: '0193a1b2-0000-7000-8000-000000000e03',
      replica: 'quader-worker-6f9c7d4b5-2xk4p',
    }),
  ];
  await answer(page, { running: rows, runningCount: rows.length, finished: [], listStatus: 200 });
  await reload(page);
  await openPanel(page);
  const runningRows = drawer(page).locator('[data-testid="upstream-downloads-running"] li.dl-row');
  await expect(runningRows).toHaveCount(rows.length);
  yield '';
  await runningRows.first().locator('quader-progress-bar progress').focus();
  await expect(page.locator('quader-tooltip')).toBeVisible();
  yield 'bar-tip';
  await runningRows.first().locator('.dl-facts .figure').first().focus();
  await expect(page.locator('quader-tooltip')).toHaveCount(1);
  yield 'bytes-tip';
  await closePanel(page);
  await page.unroute(listUrl);
  await page.unroute(summaryUrl);
}
