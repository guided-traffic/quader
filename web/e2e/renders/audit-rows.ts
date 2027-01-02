import { Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';
import { conanRecipe } from './conan';
import { deletedModel } from './models';
import { settleAct } from './settle';

/*
 * The audit log's rows of several events (operations-and-observability.md R-OPS-055, R-OPS-056, api-and-ui.md R-UI-037), answered in
 * the browser: the render profile does not record downloads (audit.record_downloads is off by default), and the walk needs a log that
 * holds every kind of row a reader meets. Each act is written as the server writes it, and grouped as GET /api/v1/audit/rows groups it.
 */

type Event = Schema<'AuditEvent'>;
type Actor = Schema<'AuditActor'>;
type Details = Event['details'];

/** A member of an event's details as the string it is, or null. */
const text = (v: unknown): string | null => (typeof v === 'string' ? v : null);
/** A member of an event's details as the number it is, or null. */
const count = (v: unknown): number | null => (typeof v === 'number' ? v : null);

const SEC = 1000;
const at = (secondsAgo: number): string => new Date(Date.now() - secondsAgo * SEC).toISOString();
/** A hex digest made of a seed, as long as a SHA-256 is. */
const sha = (seed: number): string => (seed * 2654435761).toString(16).padStart(8, '0').slice(0, 8).repeat(8);

const priya: Actor = { type: 'user', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a11', name: 'priya', tokenId: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a12', authMethod: 'bearer' };
const sam: Actor = { type: 'user', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a21', name: 'sam', tokenId: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a22', authMethod: 'bearer' };
const ci: Actor = { type: 'ci', id: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a31', name: 'ci:gitlab-internal/platform-release', tokenId: '0192f0b1-2c3d-7e4f-8a5b-6c7d8e9f0a32', authMethod: 'bearer' };
const anonymous: Actor = { type: 'anonymous', id: null, name: null, tokenId: null, authMethod: null };

let n = 0;
/** One event as its producer writes it: an item's path, digest and size, and the unit, package and version where the format names them. */
function event(
  action: string,
  secondsAgo: number,
  actor: Actor,
  ip: string,
  repository: string,
  path: string,
  size: number | null,
  unit: { package?: string; version?: string; unit: string } | null,
  extra: Details = {},
  replica = 'quader-packages-7f6d9c8b5-x2k4q',
): Event {
  n++;
  const digest = sha(n);
  // A blob's or a manifest's path names its own digest.
  path = path.replace('{sha}', digest);
  const file = ['artifact.downloaded', 'artifact.deployed', 'artifact.deleted'].includes(action);
  const details: Details = file ? { path, sha256: digest, ...(size === null ? {} : { size }) } : { ...extra };
  if (unit) Object.assign(details, unit.package ? { package: unit.package } : {}, unit.version ? { version: unit.version } : {}, { unit: unit.unit });
  if (file) Object.assign(details, extra);
  return {
    id: `01a21a${String(n).padStart(2, '0')}-0000-7000-8000-${digest.slice(0, 12)}`,
    occurredAt: at(secondsAgo),
    action,
    category: action.startsWith('authz.') ? 'authz' : 'content',
    outcome: 'success',
    actor,
    source: { ip, userAgent: action === 'artifact.downloaded' && unit?.version ? 'npm/11.6.0 node/v24.11.0 linux x64' : 'docker/27.3.1 go/go1.22.7 os/linux arch/amd64' },
    traceId: digest.slice(0, 32),
    replica,
    endpoint: 'default',
    resource: { type: action === 'package.published' ? 'package' : 'repository', id: null, name: null },
    repository,
    path,
    reason: null,
    details,
  };
}

/** One artifact.downloaded as items.Store.Served writes it. */
function item(secondsAgo: number, actor: Actor, ip: string, repository: string, path: string, size: number, unit: { package: string; version?: string; unit: string } | null, replica?: string): Event {
  return event('artifact.downloaded', secondsAgo, actor, ip, repository, path, unit ? size : null, unit, {}, replica);
}

/** The act of each action a row joins (`audit.ActOf`). */
const ACTS: Readonly<Record<string, Schema<'AuditGroup'>['act']>> = {
  'artifact.downloaded': 'download',
  'bastion.data_key.handed': 'datakeys',
  'artifact.deployed': 'upload',
  'package.published': 'upload',
  'npm.publish': 'upload',
  'artifact.deleted': 'delete',
  'oci.manifest.deleted': 'delete',
  'deb.package.deleted': 'delete',
  'npm.unpublish': 'delete',
  'package.deleted': 'delete',
  'ansible.version.deleted': 'delete',
  'authz.write.allowed': 'writes',
  'authz.read.allowed': 'reads',
};
const FILE_ACTIONS = ['artifact.downloaded', 'bastion.data_key.handed', 'artifact.deployed', 'artifact.deleted'];

/** The rows of a list of events, newest first by each row's first event, as the server forms them (one minute's pause at most). */
function rowsOf(events: Event[]): Schema<'AuditRow'>[] {
  const d = (e: Event): Details => e.details;
  const key = (e: Event): string | null => {
    const act = ACTS[e.action];
    if (!act || typeof d(e)['unit'] !== 'string') return null;
    const a = e.actor;
    // A run's removals join by its job (R-OPS-056), every other event by its unit.
    return [act, e.repository, d(e)['job'] ?? d(e)['unit'], a.type, a.id, a.name, a.tokenId, e.source.ip].join('|');
  };
  const oldest = [...events].sort((a, b) => a.occurredAt.localeCompare(b.occurredAt));
  const groups: Event[][] = [];
  const open = new Map<string, Event[]>();
  for (const e of oldest) {
    const k = key(e);
    const g = k === null ? undefined : open.get(k);
    const last = g?.at(-1);
    if (g && last && Date.parse(e.occurredAt) - Date.parse(last.occurredAt) <= 60 * SEC) {
      g.push(e);
      continue;
    }
    const fresh = [e];
    groups.push(fresh);
    if (k !== null) open.set(k, fresh);
  }
  return groups
    .map((g): Schema<'AuditRow'> => {
      const head = g[0]!;
      if (key(head) === null) return { event: head, group: null };
      const files = g.filter((e) => FILE_ACTIONS.includes(e.action));
      const versions = [...new Set(g.map((e) => text(d(e)['version'])).filter((v): v is string => v !== null))];
      const published = g.find((e) => e.action === 'package.published' || e.action === 'npm.publish');
      let act = ACTS[head.action]!;
      if (act === 'upload' && published) act = ['oci', 'nuget'].includes(String(d(published)['format'])) ? 'push' : 'publish';
      const listed = (e: Event): string | null => {
        const files = d(e)['files'];
        const first: unknown = Array.isArray(files) ? files[0] : undefined;
        return typeof first === 'object' && first !== null && 'sha256' in first ? text(first.sha256) : null;
      };
      const digest = (e: Event): string => text(d(e)['sha256']) ?? (text(d(e)['digest'])?.replace(/^sha256:/, '') || listed(e) || '');
      return {
        event: head,
        group: {
          act,
          unit: String(d(head)['unit']),
          package: text(d(head)['package']) ?? text(d(head)['name']),
          version: versions[0] ?? null,
          versions: versions.length,
          units: new Set(g.map((e) => d(e)['unit'])).size,
          job: text(d(head)['job']),
          items: g.length,
          more: false,
          size: files.length && files.every((e) => typeof d(e)['size'] === 'number') ? files.reduce((s, e) => s + Number(d(e)['size']), 0) : null,
          lastAt: g.at(-1)!.occurredAt,
          first: g.slice(0, 10).map((e) => ({
            id: e.id,
            occurredAt: e.occurredAt,
            action: e.action,
            path: e.path ?? '',
            sha256: digest(e),
            version: text(d(e)['version']),
            size: count(d(e)['size']),
            replica: e.replica,
            delivery: null,
          })),
        },
      };
    })
    .sort((a, b) => b.event.occurredAt.localeCompare(a.event.occurredAt));
}

/**
 * A morning of acts: priya's push of an image of 24 tiny layers with its allowed writes, a CI job's NuGet push, sam's delete of an npm
 * version, priya's delete of a NuGet package of three versions, three files uploaded into a folder; priya's pull of an image of 30 tiny
 * layers over two replicas, named by its tag, with its allowed reads beside it; the night's retention run that removed three npm packages,
 * one row; an anonymous pull by digest; sam's `npm install` of three packages; a CI job's pull that is
 * still going on; a refusal of the malware gate beside them; a file of a generic remote its upstream replaced; and two downloads written
 * before the events named their unit.
 */
function morning(): { events: Event[]; pull: Event[] } {
  n = 0;
  const images = 'web-frontend/images';
  const push: Event[] = [];
  const pushUnit = { package: 'platform/checkout-service', unit: 'platform/checkout-service' };
  for (let i = 0; i < 25; i++) {
    push.push(event('artifact.deployed', 7200 - i * 1.3, priya, '10.12.4.7', images, 'platform/checkout-service/_blobs/sha256:{sha}', 1_024 + i * 7_919, pushUnit, { overwritten: false }));
    push.push(event('authz.write.allowed', 7200 - i * 1.3 - 0.1, priya, '10.12.4.7', images, 'platform/checkout-service/_blobs/sha256:{sha}', null, pushUnit, { reason: 'allow_grant', actions: ['deploy'] }));
  }
  push.push(event('artifact.deployed', 7166, priya, '10.12.4.7', images, 'platform/checkout-service/_manifests/sha256:{sha}', 1_093, pushUnit, { overwritten: false }));
  push.push(event('artifact.deployed', 7165.9, priya, '10.12.4.7', images, 'platform/checkout-service/_tags/2.4.0', 1_093, { ...pushUnit, version: '2.4.0' }, { overwritten: false }));
  push.push(event('package.published', 7165.8, priya, '10.12.4.7', images, 'platform/checkout-service', null, { ...pushUnit, version: '2.4.0' },
    { format: 'oci', files: [{ path: 'platform/checkout-service/_tags/2.4.0', sha256: sha(999), size: 1_093 }] }));

  const nuget = 'web-frontend/nuget-local';
  const widget = { package: 'acme.widgets', version: '3.1.0', unit: 'acme.widgets@3.1.0' };
  const nugetPush = [
    event('artifact.deployed', 6600, ci, '10.40.0.12', nuget, 'acme.widgets/3.1.0/acme.widgets.3.1.0.nupkg', 184_311, widget, { overwritten: false }),
    event('artifact.deployed', 6599.9, ci, '10.40.0.12', nuget, 'acme.widgets/3.1.0/acme.widgets.nuspec', 1_204, widget, { overwritten: false }),
    event('package.published', 6599.8, ci, '10.40.0.12', nuget, 'acme.widgets', null, widget, { format: 'nuget', files: [{ path: 'acme.widgets/3.1.0/acme.widgets.3.1.0.nupkg', sha256: sha(998), size: 184_311 }] }),
  ];
  const npmLocal = 'web-frontend/npm-local';
  const leftPad = { package: 'left-pad', version: '1.3.0', unit: 'left-pad' };
  const versionDelete = [
    event('artifact.deleted', 5400, sam, '10.12.9.31', npmLocal, 'left-pad/-/left-pad-1.3.0.tgz', 2_181, leftPad),
    event('npm.unpublish', 5399.9, sam, '10.12.9.31', npmLocal, 'left-pad', null, leftPad, { integrity: 'sha512-x' }),
  ];
  const packageDelete = ['1.0.0', '1.1.0', '2.0.0'].flatMap((v, i) => {
    const legacy = { package: 'acme.legacy', version: v, unit: 'acme.legacy' };
    return [
      event('artifact.deleted', 5000 - i, priya, '10.12.4.7', nuget, `acme.legacy/${v}/acme.legacy.${v}.nupkg`, 96_000 + i * 1_000, legacy),
      event('artifact.deleted', 4999.9 - i, priya, '10.12.4.7', nuget, `acme.legacy/${v}/acme.legacy.nuspec`, 980, legacy),
      event('package.deleted', 4999.8 - i, priya, '10.12.4.7', nuget, 'acme.legacy', null, legacy),
    ];
  });
  const folder = { unit: 'releases/2026/11/' };
  const upload = ['checkout-service-2.4.0.tar.gz', 'checkout-service-2.4.0.tar.gz.sha256', 'NOTES.md'].map((f, i) =>
    event('artifact.deployed', 4200 - i * 3, sam, '10.12.9.31', 'web-frontend/generic-local', `releases/2026/11/${f}`, [48_213_377, 97, 2_311][i]!, folder, { overwritten: false }),
  );

  const image = { package: 'platform/checkout-service', unit: 'platform/checkout-service' };
  const pull: Event[] = [item(3600, priya, '10.12.4.7', images, 'platform/checkout-service/_tags/2.3.1', 1_574, { ...image, version: '2.3.1' })];
  pull.push(item(3599.6, priya, '10.12.4.7', images, 'platform/checkout-service/_manifests/sha256:{sha}', 1_093, image));
  for (let i = 0; i < 30; i++) {
    const replica = i % 2 ? 'quader-packages-7f6d9c8b5-m8v2j' : 'quader-packages-7f6d9c8b5-x2k4q';
    pull.push(item(3599 - i * 0.7, priya, '10.12.4.7', images, 'platform/checkout-service/_blobs/sha256:{sha}', 2_048 + i * 913, image, replica));
  }
  const byDigest = { package: 'library/redis', unit: 'library/redis' };
  const anon = [0, 1, 2, 3].map((i) =>
    item(2700 - i, anonymous, '2001:db8:85a3::8a2e:370:7334', 'upstream/docker-hub', i === 0 ? 'library/redis/_manifests/sha256:{sha}' : 'library/redis/_blobs/sha256:{sha}', 812 + i * 4_096, byDigest),
  );
  const npm = [
    item(1800, sam, '10.12.9.31', 'web-frontend/npm-all', '@acme/ui/-/ui-4.12.0.tgz', 48_213, { package: '@acme/ui', version: '4.12.0', unit: '@acme/ui@4.12.0' }),
    item(1799.8, sam, '10.12.9.31', 'web-frontend/npm-all', 'left-pad/-/left-pad-1.3.0.tgz', 2_181, { package: 'left-pad', version: '1.3.0', unit: 'left-pad@1.3.0' }),
    item(1799.5, sam, '10.12.9.31', 'web-frontend/npm-all', 'react-dom/-/react-dom-19.1.0.tgz', 1_212_455, { package: 'react-dom', version: '19.1.0', unit: 'react-dom@19.1.0' }),
  ];
  const blocked = item(1700, sam, '10.12.9.31', 'web-frontend/npm-all', 'evil-pkg/-/evil-pkg-1.0.0.tgz', 0, null);
  const refused: Event = { ...blocked, action: 'malware.download_blocked', outcome: 'denied', reason: 'infected', details: { ...blocked.details, reason: 'infected' } };
  const release = { package: 'platform/release-tools', unit: 'platform/release-tools' };
  const running = [0, 1, 2, 3, 4, 5].map((i) =>
    item(14 - i * 2, ci, '10.40.0.12', images, i === 0 ? 'platform/release-tools/_tags/2026.11.26' : 'platform/release-tools/_blobs/sha256:{sha}', 4_096 * (i + 1), i === 0 ? { ...release, version: '2026.11.26' } : release),
  );
  // The allowed reads of priya's pull, as authz.audit.reads: all records them: a row beside the download (R-OPS-056).
  const reads = pull.slice(0, 12).map((p, i) =>
    event('authz.read.allowed', 3600 - i * 0.7 - 0.05, priya, '10.12.4.7', images, p.path ?? '', null, image, { reason: 'allow_grant', actions: ['read'] }),
  );
  // The night's retention run of the npm repository: the removals of three packages by the system, one row by its job (R-OPS-056).
  const removal: Actor = { type: 'system', id: null, name: 'removal', tokenId: null, authMethod: null };
  const run = ['is-odd', 'is-even', 'left-pad'].flatMap((p, i) => {
    const old = { package: p, version: '0.9.0', unit: p };
    return [
      event('artifact.deleted', 30_000 - i * 0.4, removal, '', npmLocal, `${p}/-/${p}-0.9.0.tgz`, 1_811 + i * 211, old, { job: '0193c7e2-5a10-7c3b-9e0f-4b7a1d2c3e4f' }),
      event('npm.unpublish', 29_999.9 - i * 0.4, removal, '', npmLocal, p, null, old, { integrity: 'sha512-x', job: '0193c7e2-5a10-7c3b-9e0f-4b7a1d2c3e4f' }),
    ];
  });
  // A generic remote took the file its upstream put in the place of a stored one (R-GENERIC-021): the proxy's own event, a row by itself.
  const proxy: Actor = { type: 'system', id: null, name: 'proxy', tokenId: null, authMethod: null };
  const nightly = 'nightly/checkout-service-linux-amd64.tar.gz';
  const replaced = event('proxy.upstream_replaced', 2400, proxy, '10.12.9.31', 'web-frontend/build-server', nightly, null, null, {
    path: nightly, cachedSha256: sha(997), cachedSize: 48_190_112, cachedLastModified: at(90_000), upstreamSize: 48_213_377, upstreamLastModified: at(3_000),
  });
  const old = [
    item(86_000, priya, '10.12.4.7', 'web-frontend/generic-local', 'releases/2026/11/checkout-service-2.3.0.tar.gz', 0, null),
    event('artifact.deployed', 86_100, sam, '10.12.9.31', images, 'platform/checkout-service/_blobs/sha256:{sha}', 4_096, null, { overwritten: false }),
  ];
  return {
    events: [...push, ...nugetPush, ...versionDelete, ...packageDelete, ...upload, ...pull, ...reads, ...anon, ...npm, refused, ...running, ...run, replaced, ...old],
    pull,
  };
}

/**
 * **Admin area › Audit log** with the rows of several events (R-OPS-055, R-OPS-056): the log closed; priya's push opened in place, its
 * first ten items with **All 28 items**; her pull opened; then that link's log of the pull's 32 events, oldest first.
 */
export async function* auditRows(page: Page): AsyncGenerator<string> {
  const { events, pull } = morning();
  const rows = rowsOf(events);
  const isRows = (url: URL): boolean => url.pathname === '/api/v1/audit/rows';
  const isItems = (url: URL): boolean => /^\/api\/v1\/audit\/rows\/[^/]+\/events$/.test(url.pathname);
  await page.route(isRows, (route) => answer<'AuditRowList'>(route, { items: rows, nextCursor: null }));
  await page.route(isItems, (route) => answer<'AuditEventList'>(route, { items: pull, nextCursor: null }));
  await page.reload();
  await page.waitForLoadState('networkidle');
  // The controls by their place, not their words: the German pass walks the log too (UI_RENDERS_LOCALE=de).
  const pushToggle = page.locator('main th.target', { hasText: '2.4.0' }).filter({ hasText: 'checkout-service' }).first().locator('button[aria-expanded]');
  const pullToggle = page.locator('main th.target', { hasText: '2.3.1' }).locator('button[aria-expanded]');
  await expect(pullToggle).toBeVisible();
  yield 'rows';
  await pushToggle.click();
  await expect(page.locator('main .download-items a.all-items')).toBeVisible();
  yield 'pushed';
  await pushToggle.click();
  // The push's items fold for 200 ms after the close; pull is acted on once the list stands still (Q-UI-2519, Q-UI-2571). Clicked at
  // once, at 390 px a press landed on pull's chevron and its release beside it while the cards moved (CI run 50875856890, part 3).
  await expect(page.locator('main .download-items')).toHaveCount(0);
  await settleAct(page);
  await pullToggle.click();
  await expect(pullToggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main .download-items a.all-items')).toBeVisible();
  yield 'opened';
  await page.locator('main .download-items a.all-items').click();
  await expect(page.locator('main quader-audit-log table.data > tbody > tr:not(.expansion)')).toHaveCount(pull.length);
  await page.waitForLoadState('networkidle');
  yield 'download';
  await page.unroute(isRows);
  await page.unroute(isItems);
}

/** The log of a repository as the server wrote it: its rows, then the newest one that names `text`, opened with an item's hashes. */
async function* deletionOpened(page: Page, text: string): AsyncGenerator<string> {
  const toggle = page.locator('main th.target', { hasText: text }).first().locator('button[aria-expanded]');
  await expect(toggle).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await toggle.click();
  const hashes = page.locator('main .download-items quader-hash-details button').first();
  await expect(hashes).toBeVisible();
  await settleAct(page);
  await hashes.click();
  await expect(page.locator('.cdk-overlay-container .hash-facts code').first()).toBeVisible();
  yield 'opened';
}

/** A local Hugging Face repository's, with the deletion of a model of one commit. */
export const auditCommit = (page: Page): AsyncGenerator<string> => deletionOpened(page, deletedModel.sketch);

/**
 * A local Conan repository's deletions, the files of one by their names and the recipe (R-UI-283); then the search for the
 * recipes' files, whose folders are named by a revision.
 */
export async function* auditConan(page: Page): AsyncGenerator<string> {
  yield* deletionOpened(page, conanRecipe.name);
  await page.goto('/ui/search?q=conanfile&kind=file');
  await expect(page.locator('main .hit-folder').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'search';
}
