import { Page, expect } from '@playwright/test';
import { Schema, amend, answer, problem } from './answer';
import { Api, expectStatus } from './seed';
import { holdCalls } from './routes';
import { packageUrl, previewUrl } from './upstream';

/**
 * The tab Downloads of a remote repository (remote-curation.md R-CUR-018) with a queue of every state. The seed's server has a queue
 * only where a probe or a client fetched (no upstream of the internet is reachable for certain), so the walk answers the list in the
 * browser with the rows a cache that is being built shows: a running and a waiting row, a bulk's rows, a client's failure repeated
 * fourteen times, a failure with a long sentence and the 512 bytes of an upstream's error page, a row stopped at a bound and a
 * cancelled one; above them the repository's bulks (Q-CUR-168): one that finds versions, one whose rows run, and one whose expansion
 * failed before it queued a row, with the engine's long sentence; and the queue an upstream's rate limit holds (R-CUR-011, Q-UI-1100):
 * the sentence above the list, the line of its waiting rows and of its bulk, and the upstream's answer folded under the sentence.
 * What the upstream wrote is answered as the API answers it to the session's reader (Q-CUR-268): a reader without manage who did not
 * start the row reads one line in its place. Nothing is changed on the server.
 */

type Row = Schema<'RemoteDownload'>;
type Failure = Schema<'RemoteDownloadFailure'>;
type Bulk = Schema<'RemoteDownloadBulk'>;
type Sync = Schema<'RemoteDownloadSync'>;

const BULK = '0193a1b2-0000-7000-8000-0000000000b1';
const BULK_FAILED = '0193a1b2-0000-7000-8000-0000000000b2';
const BULK_EXPANDING = '0193a1b2-0000-7000-8000-0000000000b3';

/** The time `minutes` from now, RFC 3339: the rows' times stay relative to the run. */
export function at(minutes: number): string {
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

const errorPage =
  '<!DOCTYPE html><html><head><title>503 Service Unavailable</title></head><body><h1>Service Unavailable</h1><p>The server is ' +
  'temporarily unable to service your request due to maintenance downtime or capacity problems. Please try again later.</p><hr>' +
  '<address>nginx/1.27.3 at registry-cache-eu-west-1b.internal.example.com Port 443, request id 7f3c9a2e-41d8-4b61-9c0e-' +
  'a5d2f1e8b7c4, upstream mirror-pool-3 (10.42.17.9:8080) answered after 30.001 s</address></body></html>';

export function row(over: Partial<Row>): Row {
  return {
    id: '',
    name: '',
    version: '',
    index: false,
    origin: 'person',
    state: 'waiting',
    outcome: null,
    attempts: 0,
    maxAttempts: 5,
    nextAttemptAt: null,
    startedBy: null,
    bulk: null,
    request: null,
    files: 0,
    stored: 0,
    present: 0,
    refused: 0,
    bytes: 0,
    occurrences: 1,
    failure: null,
    createdAt: at(-12),
    startedAt: null,
    finishedAt: null,
    delivery: 'delivered',
    progress: null,
    mayAct: true,
    ...over,
  };
}

/** Whose a failure of the class is, as the server writes it (R-CUR-034, `FailureClass.Side`). */
function sideOf(c: Failure['class']): Failure['side'] {
  if (c === 'network' || c === 'tls') return 'connection';
  const upstream: readonly Failure['class'][] = [
    'upstream_not_found', 'upstream_auth', 'upstream_rate_limited', 'upstream_error', 'upstream_unexpected', 'upstream_invalid', 'integrity',
  ];
  return upstream.includes(c) ? 'upstream' : 'quader';
}

export function failure(over: Partial<Failure>): Failure {
  return {
    class: 'upstream_error',
    side: sideOf(over.class ?? 'upstream_error'),
    step: 'status',
    code: 'upstream_error',
    retry: null,
    bound: null,
    received: null,
    expected: null,
    trace: null,
    job: null,
    file: null,
    address: null,
    target: null,
    status: null,
    excerpt: null,
    retryAfter: null,
    upstreamWithheld: false,
    addressWithheld: false,
    continuedFrom: null,
    restarted: null,
    upstreamName: null,
    detail: '',
    attempt: 1,
    at: at(-3),
    ...over,
  };
}

/**
 * A failure as the API answers it to a reader (R-CUR-012, Q-CUR-268): the upstream's excerpt, headers and target only where `upstream`
 * holds (a holder of manage, the row's starter); otherwise null, and upstreamWithheld where one was there. The addresses asked only
 * where `addresses` holds (such a reader, or one who reads the configuration); otherwise null, addressWithheld where one was there, the
 * preset's `name` in their place and a sentence that names no host of them, as `failureView` answers it (Q-CUR-325).
 */
export function asRead(f: Failure, upstream: boolean, addresses: boolean = upstream, name: string | null = null): Failure {
  let out = f;
  if (!upstream) {
    // R-CUR-036: an exchange's answeredHost goes the same way as the excerpt.
    const hosted = (f.exchanges ?? []).some((x) => x.answeredHost != null);
    const withheld = f.excerpt != null || f.headers != null || f.target != null || hosted;
    const exchanges = f.exchanges?.map((x) => ({ ...x, answeredHost: null }));
    const stages = f.stages?.map((st) => ({ ...st, exchange: st.exchange && { ...st.exchange, answeredHost: null } }));
    out = { ...f, excerpt: null, headers: null, target: null, upstreamWithheld: withheld, exchanges, stages };
  }
  if (addresses) return out;
  const asked = [f.address, ...(f.exchanges ?? []).map((x) => x.address)].filter((a): a is string => !!a);
  const hosts = [...new Set(asked.flatMap((a) => [a, new URL(a).host]))].sort((a, b) => b.length - a.length);
  // The server composes the sentence again where it names a host (`withheldDetail`); the walk puts the name in the host's place.
  const detail = hosts.reduce((d, h) => d.split(h).join(name ?? 'the upstream'), out.detail).replace(/^the upstream/, 'The upstream');
  const exchanges = out.exchanges?.map((x) => ({ ...x, address: null }));
  const stages = out.stages?.map((st) => ({ ...st, exchange: st.exchange && { ...st.exchange, address: null } }));
  return { ...out, address: null, addressWithheld: asked.length > 0, upstreamName: name, detail, exchanges, stages };
}

/**
 * Who reads the tab (R-CUR-036): the session's principal, whether it manages the repository (or is an administrator), whether it reads
 * the repository's configuration, and the name of the remote's preset the API says in place of the addresses it withholds (Q-CUR-325).
 */
export interface Reader {
  readonly me: { readonly id: string; readonly name?: string };
  readonly manager: boolean;
  readonly config: boolean;
  readonly name: string | null;
}

/**
 * A row or a bulk for a reader: the starter reads its failure whole, as a holder of manage does. A row says whether the reader may retry
 * or cancel it (R-CUR-012): those two, and of a delivered version a probe or a client asked for whoever may download it, which the
 * fixture's own `mayAct` says.
 */
export function readBy<T extends Row | Bulk>(item: T, who: Reader): T {
  const by = item.startedBy?.id;
  const upstream = who.manager || (!!by && by === who.me.id);
  const read = { ...item, failure: item.failure && asRead(item.failure, upstream, upstream || who.config, who.name) };
  if (!('mayAct' in item)) return read;
  const caused = (item.origin === 'probe' || item.origin === 'client') && item.delivery === 'delivered' && item.mayAct;
  return { ...read, mayAct: item.state !== 'done' && (upstream || caused) };
}

type Stage = Schema<'RemoteDownloadStage'>;

/**
 * The stages of a failed row as `GET downloads/{id}` composes them from its failure and its counters (R-CUR-035,
 * `internal/api/v1/downloadstages.go`): passed before the failed one with what each learned, the failed one with its code, its facts
 * and its exchange, not reached after it; a client's fetch skips the plan.
 */
function stagesOf(r: Row): Stage[] {
  const f = r.failure;
  if (!f) return [];
  const client = r.origin === 'client';
  const failed: Stage['stage'] =
    !f.file && !client && (f.code !== 'download_timeout' || r.files === 0)
      ? 'plan'
      : f.step === 'gate'
        ? 'gate'
        : f.step === 'verify' || f.step === 'parse'
          ? 'verify'
          : f.step === 'store'
            ? 'store'
            : 'transfer';
  const counted = (name: Stage['stage']): Stage['facts'] => {
    if (client) return [];
    const fact = (n: string, v: number) => ({ name: n, value: String(v) });
    switch (name) {
      case 'plan':
        return [fact('files', r.files)];
      case 'gate':
        return [fact('admitted', r.files - r.refused), fact('refused', r.refused)];
      case 'transfer':
        return [fact('bytes', r.bytes)];
      case 'store':
        return [fact('stored', r.stored), fact('present', r.present)];
      default:
        return [];
    }
  };
  const ofFailure = (): Stage['facts'] => [
    ...(f.file ? [{ name: 'file', value: f.file }] : []),
    ...(f.received ? [{ name: 'received', value: String(f.received) }] : []),
    ...(f.expected ? [{ name: 'expected', value: String(f.expected) }] : []),
    ...(f.bound
      ? [{ name: 'bound', value: f.bound.key }, { name: 'limit', value: String(f.bound.limit) }, { name: 'value', value: String(f.bound.value) }]
      : []),
  ];
  const role = failed === 'plan' ? 'plan' : 'file';
  const exchange = [...(f.exchanges ?? [])].reverse().find((x) => x.role === role) ?? null;
  let reached = true;
  return (['plan', 'gate', 'transfer', 'verify', 'store'] as const).map((name): Stage => {
    if (name === 'plan' && client) return { stage: name, state: 'skipped', reason: 'client_fetch', facts: [], exchange: null };
    if (!reached) return { stage: name, state: 'not_reached', reason: null, facts: [], exchange: null };
    if (name === failed) {
      reached = false;
      return { stage: name, state: 'failed', reason: f.code, facts: [...counted(name), ...ofFailure()], exchange };
    }
    return { stage: name, state: 'passed', reason: null, facts: counted(name), exchange: null };
  });
}

/** A row as `GET downloads/{id}` answers it: its failure whole, with the stages composed from it (R-CUR-036). */
export function whole(r: Row): Row {
  if (!r.failure) return r;
  return { ...r, failure: { exchanges: [], earlier: [], ...r.failure, stages: stagesOf(r) } };
}

/** A row's failure as the list answers it: without its exchanges, its earlier attempts and its stages (R-CUR-036). */
export function listed(r: Row): Row {
  if (!r.failure) return r;
  const f = { ...r.failure };
  delete f.exchanges;
  delete f.earlier;
  delete f.stages;
  return { ...r, failure: f };
}

/** The rows of a queue while a cache is built: newest first within running and waiting first, as the API orders them. */
export function queueRows(): Row[] {
  return [
    row({
      id: '0193a1b2-0000-7000-8000-000000000001', name: '@acme/design-tokens', version: '5.4.2', origin: 'bulk', bulk: BULK, state: 'running', attempts: 1,
      files: 1, stored: 0, startedAt: at(-1), progress: { bytes: 1_153_434, resumedBytes: 0, restarted: null, waitsForTurnUntil: null, total: 2_936_012, bytesPerSecond: 524_288, elapsedSeconds: 2.2 },
    }),
    row({
      id: '0193a1b2-0000-7000-8000-000000000002',
      name: '@customer-portal/release-candidates-for-the-frontend-design-system-components',
      version: '12.0.0-rc.3+build.20261124.1842',
      origin: 'bulk',
      bulk: BULK,
      state: 'running',
      attempts: 2,
      files: 3,
      stored: 2,
      present: 0,
      bytes: 48_211_456,
      startedAt: at(-2),
      // The retry of a tarball whose registry announces no length: its bar runs without a whole.
      progress: { bytes: 7_340_032, resumedBytes: 0, restarted: null, waitsForTurnUntil: null, total: null, bytesPerSecond: 1_887_436, elapsedSeconds: 4.1 },
    }),
    row({
      id: '0193a1b2-0000-7000-8000-000000000003',
      name: 'lodash',
      version: '4.17.21',
      origin: 'request',
      state: 'waiting',
      attempts: 2,
      nextAttemptAt: at(4),
      failure: failure({
        class: 'upstream_rate_limited',
        step: 'status',
        code: 'upstream_rate_limited',
        file: 'lodash/-/lodash-4.17.21.tgz',
        address: 'https://registry.npmjs.org/lodash/-/lodash-4.17.21.tgz',
        status: 429,
        retryAfter: 240,
        detail: 'The upstream registry.npmjs.org limited the rate of this installation (429 Too Many Requests); Quader tries again after its Retry-After of 240 s.',
        attempt: 2,
      }),
    }),
    row({ id: '0193a1b2-0000-7000-8000-000000000004', name: 'react', version: '19.0.0', origin: 'person', startedBy: { id: null, name: null }, state: 'waiting' }),
    row({
      id: '0193a1b2-0000-7000-8000-000000000005',
      name: 'left-pad',
      version: '1.3.0',
      origin: 'client',
      occurrences: 14,
      state: 'failed',
      attempts: 1,
      maxAttempts: 1,
      finishedAt: at(-4),
      failure: failure({
        class: 'upstream_error',
        step: 'status',
        code: 'upstream_error',
        file: 'left-pad/-/left-pad-1.3.0.tgz',
        address: 'https://registry-cache-eu-west-1b.internal.example.com/npm/left-pad/-/left-pad-1.3.0.tgz',
        status: 503,
        excerpt: errorPage.slice(0, 512),
        detail:
          'The upstream registry-cache-eu-west-1b.internal.example.com answered 503 Service Unavailable for left-pad-1.3.0.tgz after 30 s; the next client fetch or a retry asks it again.',
        attempt: 1,
      }),
    }),
    row({
      id: '0193a1b2-0000-7000-8000-000000000006',
      name: '@internal/build-tooling-and-release-automation-scripts',
      version: '2.0.0',
      origin: 'probe',
      // A reader who may not download this package is offered no Retry beside a row that has one.
      mayAct: false,
      state: 'failed',
      attempts: 5,
      finishedAt: at(-6),
      failure: failure({
        class: 'tls',
        step: 'tls',
        code: 'tls_untrusted',
        file: '@internal/build-tooling-and-release-automation-scripts/-/build-tooling-and-release-automation-scripts-2.0.0.tgz',
        address: 'https://registry.example.com:8443/@internal/build-tooling-and-release-automation-scripts/-/build-tooling-and-release-automation-scripts-2.0.0.tgz',
        detail: 'The TLS certificate of registry.example.com:8443 is not trusted by this installation; add its CA to outbound.tls.ca_file.',
        attempt: 5,
      }),
    }),
    // R-CUR-034: a success whose document the format refused is the upstream's (upstream_invalid at parse); a secret the remote names
    // and cannot read is the repository's own settings (configuration).
    row({
      id: '0193a1b2-0000-7000-8000-00000000000a',
      name: 'chalk',
      version: '5.4.1',
      origin: 'person',
      startedBy: { id: null, name: null },
      state: 'failed',
      attempts: 1,
      finishedAt: at(-5),
      failure: failure({
        class: 'upstream_invalid',
        step: 'parse',
        code: 'npm_invalid_upstream_document',
        address: 'https://registry.npmjs.org/chalk',
        status: 200,
        excerpt: '<!DOCTYPE html><html><head><title>Sign in</title></head><body>Please sign in to continue.</body></html>',
        detail: 'The upstream answered 200, but what it sent is not what the protocol says. Another attempt ends the same.',
      }),
    }),
    row({
      id: '0193a1b2-0000-7000-8000-00000000000b',
      name: '@acme/private-sdk',
      version: '3.1.0',
      origin: 'bulk',
      bulk: BULK,
      state: 'failed',
      attempts: 1,
      finishedAt: at(-7),
      failure: failure({
        class: 'configuration',
        step: 'request',
        code: 'upstream_secret_unavailable',
        address: 'https://npm.pkg.example.com/@acme/private-sdk',
        detail: "Quader did not ask the upstream: the remote's own configuration stops the request. Another attempt ends the same.",
      }),
    }),
    row({ id: '0193a1b2-0000-7000-8000-000000000007', name: 'typescript', version: '5.9.3', origin: 'bulk', bulk: BULK, state: 'done', outcome: 'completed', attempts: 1, files: 1, stored: 1, bytes: 23_068_672, finishedAt: at(-8) }),
    row({ id: '0193a1b2-0000-7000-8000-000000000008', name: 'webpack', version: '5.98.0', origin: 'person', startedBy: { id: null, name: null }, state: 'done', outcome: 'bounded', attempts: 1, files: 1000, stored: 1000, bytes: 1_073_741_824, finishedAt: at(-9) }),
    row({ id: '0193a1b2-0000-7000-8000-000000000009', name: 'moment', version: '2.30.1', origin: 'allow', state: 'cancelled', finishedAt: at(-10) }),
  ];
}

function page(items: Row[], more: boolean): Schema<'RemoteDownloadPage'> {
  const count = (s: Row['state']): number => items.filter((r) => r.state === s).length;
  // The repository's whole queue is larger than its first page: ten more waiting rows and the rows done before.
  return { items, nextCursor: more ? 'more' : null, counts: { waiting: count('waiting') + 10, running: count('running'), failed: count('failed'), done: count('done') + 228 }, limit: null };
}

/** The bounds of a bulk without a range of versions. */
export const noRange: Schema<'RemoteDownloadBounds'> = { maxVersions: 100, maxBytes: 107374182400, includePrereleases: true, fromVersion: null, toVersion: null, toInclusive: true };

/** A bulk of a package asked for a range of versions (Q-CUR-193): its line says "From 5.0.0 up to 5.4.7". */
export const bulk: Bulk = {
  id: BULK,
  level: 'package',
  subject: '@acme/design-tokens',
  origin: 'person',
  state: 'queued',
  bounds: { ...noRange, fromVersion: '5.0.0', toVersion: '5.4.7' },
  versionsFound: 38,
  versionsQueued: 38,
  versionsRefused: 0,
  sync: null,
  failure: null,
  startedBy: { id: null, name: null },
  createdAt: at(-15),
  finishedAt: null,
  rows: { running: 2, waiting: 10, done: 26 },
};

/** The bulk of the owner's report of 2026-11-24: its expansion failed before its first row, at a host the repository may not reach. */
const failedBulk: Bulk = {
  ...bulk,
  id: BULK_FAILED,
  subject: '@customer-portal/release-candidates-for-the-frontend-design-system-components',
  // The versions below one: its line says "Below 3.0.0".
  bounds: { ...noRange, toVersion: '3.0.0', toInclusive: false },
  state: 'failed',
  versionsFound: 0,
  versionsQueued: 0,
  rows: {},
  createdAt: at(-5),
  finishedAt: at(-5),
  failure: failure({
    class: 'upstream_unexpected',
    step: 'status',
    code: 'foreign_host_denied',
    target: 'https://replicate.registry.example.com/@customer-portal/release-candidates-for-the-frontend-design-system-components',
    attempt: 0,
    at: at(-5),
    detail:
      'The download failed at the step status. The upstream document points to the host replicate.registry.example.com, which is neither the upstream of the repository web/npmjs nor one of its extraHosts.',
  }),
};

/** A sub-section's bulk that is still finding versions: nothing queued yet. */
const expandingBulk: Bulk = {
  ...bulk,
  id: BULK_EXPANDING,
  level: 'section',
  subject: '@acme',
  bounds: noRange,
  state: 'expanding',
  versionsFound: 0,
  versionsQueued: 0,
  rows: {},
  createdAt: at(-1),
  // Another person started it: its head says "Started by Priya Raman".
  startedBy: { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' },
};

const bulks = [expandingBulk, failedBulk, bulk];

/** The bulk of a queue an upstream's rate limit holds, as the owner's of 2026-11-25: 315 versions found, 105 done, 206 wait. */
const heldBulk: Bulk = {
  ...bulk,
  id: BULK,
  subject: '@types/node',
  bounds: noRange,
  versionsFound: 315,
  versionsQueued: 315,
  rows: { waiting: 206, done: 105 },
  createdAt: at(-64),
};

/** The upstream's limit of that queue: a 429 without a time of its own, the third wait in a row; Quader asks again in 17 minutes. */
const heldLimit: Schema<'RemoteDownloadLimit'> = {
  since: at(-61),
  until: at(17),
  holds: true,
  hinted: false,
  waits: 3,
  upstream: 'registry.npmjs.org',
  // npm's preset documents no higher limit with an account, so no account is offered (Q-UI-1160).
  accountRaisesLimit: false,
  failure: failure({
    class: 'upstream_rate_limited',
    step: 'status',
    code: 'upstream_rate_limited',
    address: 'https://registry.npmjs.org/@types%2fnode',
    status: 429,
    excerpt: '{"error":"Too Many Requests","reason":"You have exceeded the rate limit for anonymous requests; sign in or wait before you retry."}',
    headers: { 'RateLimit-Limit': '100;w=3600', 'RateLimit-Remaining': '0;w=3600', 'X-RateLimit-Reset': String(Math.floor(Date.now() / 1000) + 21_000) },
    detail: 'registry.npmjs.org is rate limiting Quader (status 429); Quader asks again after the wait, and the wait is no failed attempt of the file.',
    attempt: 1,
    at: at(-4),
  }),
};

/** The rows of the held queue: the newest waiting rows of the bulk, one that met the limit, and the done ones under them. */
function heldRows(): Row[] {
  const waiting = ['24.10.1', '24.10.0', '24.9.2', '24.9.1', '24.9.0'].map((v, i) =>
    row({ id: `0193a1b2-0000-7000-8000-0000000001${i}0`, name: '@types/node', version: v, origin: 'bulk', bulk: BULK, createdAt: at(-64) }),
  );
  waiting[0] = { ...waiting[0]!, failure: heldLimit.failure };
  const done = ['22.19.0', '22.18.13'].map((v, i) =>
    row({ id: `0193a1b2-0000-7000-8000-0000000002${i}0`, name: '@types/node', version: v, origin: 'bulk', bulk: BULK, state: 'done', outcome: 'completed', attempts: 1, files: 1, stored: 1, bytes: 2_412_544, finishedAt: at(-62) }),
  );
  return [...waiting, ...done];
}

/** A run of a sync: a bulk of the origin sync (R-CUR-027). */
function syncRun(id: string, sync: string, over: Partial<Bulk>): Bulk {
  return { ...bulk, id, origin: 'sync', sync, bounds: { ...noRange, maxVersions: 3, includePrereleases: false }, versionsRefused: 0, startedBy: null, ...over };
}

function sync(id: string, over: Partial<Sync>): Sync {
  return {
    id,
    level: 'package',
    subject: '',
    bounds: { ...noRange, maxVersions: 3, includePrereleases: false },
    state: 'active',
    nextRunAt: at(42),
    lastRunAt: at(-18),
    lastOutcome: 'started',
    lastBulk: null,
    createdBy: { id: null, name: null },
    createdAt: at(-60 * 24 * 9),
    revision: 1,
    ...over,
  };
}

/** The syncs' page of the walks: every six hours, the installation's limits of a run as the ceiling of a sync's bounds. */
function syncPage(items: Sync[]): Schema<'RemoteDownloadSyncPage'> {
  return { items, nextCursor: null, intervalSeconds: 21_600, paused: false, maxSyncs: 100, limits: { maxVersions: 10_000, maxBytes: 107_374_182_400 } };
}

/**
 * The syncs of a repository that keeps five subjects current (R-CUR-027, the states of W-28's sketch): a run in progress, a run that
 * found nothing new and left out a version the rules do not deliver, one that waits for its previous run, one an upstream's limit
 * holds, and a paused one of a range with a long name.
 */
function syncs(me: Schema<'RemoteDownloadStarter'>): Sync[] {
  const S = (n: number) => `0193a1b2-0000-7000-8000-0000000000c${n}`;
  return [
    sync(S(1), {
      subject: '@acme/design-tokens', createdBy: me, lastRunAt: at(-2),
      lastBulk: syncRun('0193a1b2-0000-7000-8000-0000000000d1', S(1), { state: 'queued', versionsFound: 3, versionsQueued: 2, rows: { running: 1, waiting: 1 }, createdAt: at(-2) }),
    }),
    sync(S(2), {
      subject: 'typescript', createdBy: { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' },
      bounds: { ...noRange, maxVersions: 5, fromVersion: '5.0.0', includePrereleases: false },
      lastBulk: syncRun('0193a1b2-0000-7000-8000-0000000000d2', S(2), { state: 'done', versionsFound: 5, versionsQueued: 0, versionsRefused: 1, rows: {}, createdAt: at(-18), finishedAt: at(-18) }),
    }),
    sync(S(3), { subject: 'react', lastOutcome: 'overlapped', nextRunAt: at(1), lastRunAt: at(-1) }),
    sync(S(4), { level: 'section', subject: '@customer-portal', lastOutcome: 'limited', nextRunAt: at(17) }),
    sync(S(5), {
      subject: '@customer-portal/release-candidates-for-the-frontend-design-system-components', state: 'paused', nextRunAt: null,
      bounds: { ...noRange, maxVersions: 10, fromVersion: '2.0.0', toVersion: '3.0.0', toInclusive: false, includePrereleases: true },
      lastBulk: syncRun('0193a1b2-0000-7000-8000-0000000000d5', S(5), { state: 'done', versionsFound: 10, versionsQueued: 1, rows: { done: 1 }, createdAt: at(-300), finishedAt: at(-298) }),
    }),
  ];
}

export const listUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/downloads$/.test(url.pathname);
/** One row of the queue, `GET downloads/{id}`. */
export const rowUrl = (url: URL): boolean =>
  /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/downloads\/[0-9a-f-]{36}$/.test(url.pathname);
export const bulkUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/download-bulks\/[^/]+$/.test(url.pathname);
export const bulksUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/download-bulks$/.test(url.pathname);
const syncsUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/download-syncs$/.test(url.pathname);
const syncUrl = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+\/download-syncs\/[^/]+$/.test(url.pathname);
export const rowsOfTab = 'main quader-remote-downloads [data-testid="download-rows"] tbody tr:not(.expansion)';

/**
 * The session's principal on the tab of `p`, and whether it holds manage on the repository or the system role admin, as the tab and
 * the API ask it (R-CUR-005): who reads what the upstream wrote (R-CUR-036).
 */
export async function whoReads(p: Page, name: string | null = null): Promise<Reader> {
  const who = await p.request.get('/api/v1/auth/whoami');
  expect(who.ok()).toBe(true);
  const me = ((await who.json()) as { principal: { id: string; name?: string } }).principal;
  const tab = new URL(p.url());
  const [, project, key] = /\/projects\/([^/]+)\/repositories\/([^/]+)\//.exec(tab.pathname) ?? [];
  const api = await Api.of(p.context().request, tab.origin);
  const check = await api.post('/api/v1/authz/check', { checks: [{ repository: `${project}/${key}`, action: 'manage' }] });
  await expectStatus(check, [200], 'authz/check');
  const authzMe = await api.get('/api/v1/authz/me');
  await expectStatus(authzMe, [200], 'authz/me');
  const manager =
    ((await check.json()) as { results: { allowed: boolean }[] }).results[0]?.allowed === true ||
    ((await authzMe.json()) as { roles: string[] }).roles.includes('admin');
  // The full document goes to who reads the configuration; any other reader gets the consumer view (R-REPO-010).
  const repo = await api.get(`/api/v1/projects/${project}/repositories/${key}`);
  await expectStatus(repo, [200], 'repository');
  const config = !('signatureGate' in ((await repo.json()) as object));
  return { me, manager, config, name };
}

/**
 * The tab as it opens (the seed's own queue: in a fresh database the empty state), then with the bulks and the queue of a cache
 * that is being built, a failed row opened to its whole failure, a bulk's rows under its line, the bulk that failed before its first
 * row, and the rows of one package (`?name=`).
 */
export async function* downloadsWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator('main quader-remote-downloads [data-testid="download-rows"]')).toBeVisible();
  yield '';
  // The bulk whose rows run was started by the reader: its head says so in a sentence of its own, "Started by you", in German
  // "Gestartet von Ihnen" (Q-UI-1219).
  const who = await whoReads(p, 'npm public registry');
  const { me, manager } = who;
  const mine: Bulk = { ...bulk, startedBy: { id: me.id, name: me.name ?? null } };
  const answered = (b: Bulk): Bulk => readBy(b.id === bulk.id ? mine : b, who);
  const rowsRead = (rows: Row[]): Row[] => rows.map((r) => readBy(r, who));
  // A limit has no starter: only manage reads its answer; the preset's name stands for its host where the addresses are withheld.
  const limitAddresses = manager || who.config;
  const limitRead = {
    ...heldLimit,
    upstream: limitAddresses ? heldLimit.upstream : who.name,
    failure: asRead(heldLimit.failure, manager, limitAddresses, who.name),
  };
  // The queue an upstream's limit holds is answered once the walk reaches it. The rows are made once: an opened row's whole failure
  // is the listed one's only where its time is the same.
  let held = false;
  const queue = queueRows();
  const heldQueue = heldRows();
  await p.route(listUrl, (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const params = new URL(route.request().url()).searchParams;
    const bulkOnly = params.get('bulk');
    const nameOnly = params.get('name');
    if (held) {
      const counts = { waiting: 206, running: 0, failed: 0, done: 105 };
      return answer<'RemoteDownloadPage'>(route, { items: rowsRead(heldQueue), nextCursor: 'more', counts, limit: limitRead });
    }
    const items = rowsRead(queue.map(listed)).filter((r) => (!bulkOnly || r.bulk === bulkOnly) && (!nameOnly || r.name === nameOnly));
    return answer<'RemoteDownloadPage'>(route, page(items, !bulkOnly && !nameOnly));
  });
  // An opened row's whole failure (R-CUR-036): its stages, its exchanges, its earlier attempts.
  await p.route(rowUrl, (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const id = new URL(route.request().url()).pathname.split('/').at(-1);
    const r = (held ? heldQueue : queue).find((x) => x.id === id);
    return r ? answer<'RemoteDownload'>(route, readBy(whole(r), who)) : route.fallback();
  });
  await p.route(bulkUrl, (route) => {
    const id = new URL(route.request().url()).pathname.split('/').at(-1);
    const shown = held ? readBy(heldBulk, who) : answered(bulks.find((b) => b.id === id) ?? bulk);
    return answer<'RemoteDownloadBulk'>(route, shown);
  });
  await p.route(bulksUrl, (route) =>
    answer<'RemoteDownloadBulkPage'>(route, { items: held ? [readBy(heldBulk, who)] : bulks.map(answered), nextCursor: null }),
  );
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(11);
  await expect(p.locator('main [data-testid="download-bulks"] tbody tr')).toHaveCount(3);
  yield 'queue';
  // The downloads it keeps in sync above its bulks (R-CUR-027), each row's menu for who may change it.
  await p.route(syncsUrl, (route) =>
    answer<'RemoteDownloadSyncPage'>(route, syncPage(syncs({ id: me.id, name: me.name ?? null }))),
  );
  await p.reload();
  await expect(p.locator('main [data-testid="download-syncs"] tbody tr')).toHaveCount(5);
  yield 'syncs';
  await p.unroute(syncsUrl);
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(11);
  // The controls by their place, not their words: the German pass walks the tab too (UI_RENDERS_LOCALE=de).
  await p.locator('main quader-remote-downloads button[aria-controls="dl-0193a1b2-0000-7000-8000-000000000005"]').click();
  // The run's stages, read for the opened row (R-UI-299); the upstream's answer is folded in the failed stage.
  await expect(p.locator('main quader-remote-downloads .collapse-region.open [data-testid="download-stages"]')).toBeVisible();
  yield 'failure';
  await p.locator('main quader-remote-downloads [data-testid="download-rows"] td a[href*="bulk="]').first().click();
  await expect(p.locator('main [data-testid="download-bulk"] h2')).toBeVisible();
  await expect(p.locator(rowsOfTab)).toHaveCount(4);
  yield 'bulk';
  // The bulk whose expansion failed before its first row, as the notice of its start leads to it: its cause and Start again.
  await p.goto(`${new URL(p.url()).pathname}?bulk=${BULK_FAILED}`);
  await expect(p.locator('main [data-testid="download-bulk"] .bulk-failure')).toBeVisible();
  yield 'bulk-failed';
  // The server's English sentence and its code, folded under the screen's sentence (Q-CUR-169).
  await p.locator('main [data-testid="download-bulk"] quader-technical-details button').first().click();
  await expect(p.locator('main [data-testid="download-bulk"] quader-technical-details .collapse-region.open')).toBeVisible();
  yield 'bulk-failed-technical';
  // The rows of one package, as the link Show in queue of the top bar's downloads panel opens the tab (R-UI-211).
  await p.goto(`${new URL(p.url()).pathname}?name=${encodeURIComponent('typescript')}`);
  await expect(p.locator('main [data-testid="download-name-filter"]')).toBeVisible();
  await expect(p.locator(rowsOfTab)).toHaveCount(1);
  yield 'name';
  // The queue an upstream's rate limit holds (R-CUR-011, Q-UI-1100): the sentence above the list, the waiting rows' and the bulk's line,
  // then the upstream's answer folded under the sentence, and the bulk's own line.
  held = true;
  const tab = new URL(p.url()).pathname;
  await p.goto(tab);
  await expect(p.locator('main [data-testid="download-limit"]')).toBeVisible();
  await expect(p.locator(rowsOfTab)).toHaveCount(7);
  yield 'limited';
  await p.locator('main [data-testid="download-limit"] quader-technical-details button').click();
  await expect(p.locator('main [data-testid="download-limit"] quader-technical-details .collapse-region.open')).toBeVisible();
  yield 'limited-technical';
  await p.goto(`${tab}?bulk=${BULK}`);
  await expect(p.locator('main [data-testid="download-bulk"] .limit-line')).toBeVisible();
  yield 'limited-bulk';
  await p.unroute(listUrl);
  await p.unroute(rowUrl);
  await p.unroute(bulkUrl);
  await p.unroute(bulksUrl);
}

/** What an edit's preview counts (Q-CUR-303): the versions of the sync's range, or of a narrower one; a sub-section is not counted. */
function editPreview(body: Schema<'RemoteDownloadRequest'>): Schema<'RemoteDownloadPreview'> {
  const bounds = {
    maxVersions: body.maxVersions ?? 1, maxBytes: body.maxBytes ?? 1, includePrereleases: body.includePrereleases ?? false,
    fromVersion: body.fromVersion ?? null, toVersion: body.toVersion ?? null, toInclusive: body.toInclusive !== false,
  };
  const of = { sizeUnknown: 0, notVersions: 0, note: null, bounds };
  const kept = { delivered: true, intervalSeconds: 21_600, paused: false, existing: null, listedAtLookup: false };
  if (body.level === 'section') {
    return { ...of, versions: null, packages: null, bytes: null, stored: 0, notDelivered: 0, prereleases: 0, note: 'section_uncounted', sync: { ...kept, versions: null } };
  }
  const versions = Math.min(bounds.maxVersions, 14);
  const stored = Math.min(versions - 1, 4);
  return { ...of, versions, packages: 1, bytes: versions * 23_068_672, stored, notDelivered: 1, prereleases: bounds.includePrereleases ? 0 : 9, sync: { ...kept, versions: versions - 1 - stored } };
}

/**
 * The edit of a download kept in sync (R-CUR-027, Q-CUR-303), for who manages the repository: the row's menu, the dialog filled with the
 * sync's bounds and its preview, narrower bounds, a version the format does not order at its field, the dialog of a sync with a run in
 * progress, of a paused one and of a sub-section's, the load of a changed bound's preview, and a saved change in the row with its notice.
 * Every call of the syncs, the preview, the package's versions and the save is answered in the browser: nothing is changed on the server.
 */
export async function* syncEditWalk(p: Page): AsyncGenerator<string> {
  const items = syncs({ id: null, name: null });
  const rows = p.locator('main [data-testid="download-syncs"] tbody tr');
  const dialog = p.locator('quader-download-preview-dialog');
  await p.route(syncsUrl, (route) => answer<'RemoteDownloadSyncPage'>(route, syncPage(items)));
  await p.route(listUrl, (route) =>
    answer<'RemoteDownloadPage'>(route, { items: [], nextCursor: null, counts: { waiting: 0, running: 0, failed: 0, done: 0 }, limit: null }),
  );
  await p.route(bulksUrl, (route) => answer<'RemoteDownloadBulkPage'>(route, { items: [], nextCursor: null }));
  await p.route(packageUrl, (route) => problem(route, { type: '/api/v1/problems/catalogue_unavailable', title: 'Unavailable', status: 503, code: 'catalogue_unavailable' }));
  await p.route(previewUrl, (route) => {
    const body = route.request().postDataJSON() as Schema<'RemoteDownloadRequest'>;
    if (body.fromVersion !== 'latest') return answer<'RemoteDownloadPreview'>(route, editPreview(body));
    const detail = 'fromVersion "latest" is no version the format npm orders: a range is bounded by versions, not by a tag such as latest or by a range expression.';
    const errors = [{ pointer: '/fromVersion', code: 'invalid_value' as const, reason: 'version' as const, detail }];
    return problem(route, { type: '/api/v1/problems/invalid_version', title: 'Invalid version', status: 422, code: 'invalid_version', detail, requestId: '7f3c9a2e41d84b619c0ea5d2f1e8b7c4', errors });
  });
  await p.route(syncUrl, (route) => {
    const bounds = route.request().postDataJSON() as Schema<'RemoteDownloadBounds'>;
    const was = items[1]!;
    const run = syncRun('0193a1b2-0000-7000-8000-0000000000d9', was.id, { state: 'expanding', bounds, versionsFound: 0, versionsQueued: 0, rows: {}, createdAt: at(0) });
    items[1] = { ...was, bounds, revision: was.revision + 1, lastOutcome: 'started', lastRunAt: at(0), nextRunAt: at(360), lastBulk: run };
    return answer<'RemoteDownloadSyncUpdated'>(route, { sync: items[1], bulk: run });
  });
  await p.reload();
  await expect(rows).toHaveCount(5);
  // The entry of the menu by its place: Run now, Edit…, Pause or Resume, Remove….
  const menu = async (n: number): Promise<void> => {
    await rows.nth(n).locator('td.actions button').click();
    await expect(p.locator('.cdk-overlay-container .menu')).toBeVisible();
  };
  const edit = async (n: number): Promise<void> => {
    await menu(n);
    await p.locator('.cdk-overlay-container .menu .menu-item').nth(1).click();
    await expect(dialog.locator('[data-testid="download-preview"]')).toBeVisible();
  };
  const close = async (): Promise<void> => {
    await p.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
  };
  const type = async (field: string, value: string): Promise<void> => {
    await p.locator(field).fill(value);
    await p.locator(field).press('Tab');
  };
  await menu(1);
  yield 'menu';
  await p.keyboard.press('Escape');
  await edit(1);
  yield 'filled';
  await type('#preview-from-version', '5.4.0');
  await type('#preview-to-version', '6.0.0');
  await dialog.locator('select.to-inclusive').selectOption('below');
  await type('#preview-max-versions', '10');
  await expect(dialog.locator('[data-testid="sync-edit-narrower"]')).toBeVisible();
  await expect(dialog.locator('[data-testid="download-preview"] dd').nth(1)).toHaveText('10');
  yield 'changed';
  await type('#preview-from-version', 'latest');
  await expect(dialog.locator('#preview-from-version-error')).toBeVisible();
  yield 'refused';
  await close();
  await edit(0);
  yield 'running';
  await close();
  await edit(4);
  yield 'paused';
  await close();
  await edit(3);
  yield 'section';
  await close();
  await edit(1);
  await type('#preview-from-version', '5.4.0');
  await type('#preview-to-version', '6.0.0');
  await dialog.locator('select.to-inclusive').selectOption('below');
  // The changed number is previewed: its load in the place of the counts, held as long as the picture takes.
  const release = await holdCalls(p, previewUrl, 'POST');
  await type('#preview-max-versions', '10');
  await expect(dialog.locator('quader-loading')).toBeVisible();
  yield 'loading';
  await release();
  await expect(dialog.locator('[data-testid="download-preview"] dd').nth(1)).toHaveText('10');
  await dialog.locator('button[type="submit"]').click();
  await expect(dialog).toBeHidden();
  yield 'saved';
}

/**
 * The tab Downloads of a Debian remote with the reads of its index (Read the index, formats/debian.md R-DEB-036, Q-CUR-270): a read of
 * a suite that runs, one of a component that ended, and the download of a version, answered in the browser.
 */
export async function* debDownloadsWalk(p: Page): AsyncGenerator<string> {
  const rows = [
    row({ id: '0193a1b2-0000-7000-8000-0000000000e1', name: 'bookworm', index: true, state: 'running', attempts: 1, files: 1, startedAt: at(-1) }),
    row({
      id: '0193a1b2-0000-7000-8000-0000000000e2', name: 'trixie/main', index: true, state: 'done', outcome: 'completed', attempts: 1, files: 3, stored: 3,
      bytes: 20_699_584, startedAt: at(-9), finishedAt: at(-8),
    }),
    row({
      id: '0193a1b2-0000-7000-8000-0000000000e3', name: 'libssl3t64', version: '3.5.1-1+deb13u1', index: false, state: 'done', outcome: 'completed', attempts: 1,
      files: 1, stored: 1, bytes: 2_412_448, startedAt: at(-12), finishedAt: at(-12),
    }),
  ];
  await p.route(listUrl, (route) =>
    route.request().method() === 'GET'
      ? answer<'RemoteDownloadPage'>(route, { items: rows, nextCursor: null, counts: { waiting: 0, running: 1, failed: 0, done: 2 }, limit: null })
      : route.fallback(),
  );
  await p.route(bulksUrl, (route) => answer<'RemoteDownloadBulkPage'>(route, { items: [], nextCursor: null }));
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(3);
  yield 'index';
  await p.unroute(listUrl);
  await p.unroute(bulksUrl);
}

/**
 * The tab Downloads of a generic remote (api-and-ui.md Q-UI-2021): the queue alone under **File**, no bulk and no sync, with a file a
 * client's `HEAD` fetched in the background, a client's fetch the upstream answered 404 fourteen times and one whose long path wraps.
 * The list is answered in the browser; nothing is changed on the server.
 */
export async function* genericDownloadsWalk(p: Page): AsyncGenerator<string> {
  const rows = [
    row({
      id: '0193a1b2-0000-7000-8000-0000000000f1', name: 'agent/1.9.0/agent-linux-amd64.tar.gz', origin: 'probe', state: 'done', outcome: 'completed',
      attempts: 1, files: 1, stored: 1, bytes: 18_874_368, startedAt: at(-9), finishedAt: at(-9),
    }),
    row({
      id: '0193a1b2-0000-7000-8000-0000000000f2', name: 'agent/1.9.1/agent-linux-arm64.tar.gz', origin: 'client', occurrences: 14, state: 'failed', attempts: 5,
      failure: failure({
        class: 'upstream_not_found', status: 404, address: 'https://downloads.example.com/agent/1.9.1/agent-linux-arm64.tar.gz',
        detail: 'The upstream answered 404 Not Found.', attempt: 5,
      }),
    }),
    row({
      id: '0193a1b2-0000-7000-8000-0000000000f3',
      name: 'release-candidates/customer-portal/2026-12-11/portal-cli-4.2.0-rc.3-windows-amd64-signed-installer.msi',
      origin: 'client', state: 'failed', attempts: 1,
      failure: failure({
        class: 'bound', step: 'body', code: 'upstream_item_too_large',
        bound: { key: 'repository_artifact_bytes', limit: 1_073_741_824, value: 1_610_612_736, raisedBy: 'repository', setting: 'limits.maxArtifactBytes' },
        detail:
          'Quader does not take this: a file the repository limits is 1.5 GiB, more than the 1 GiB it reads. ' +
          "A Maintainer or Owner can raise the limit in the repository's settings (limits.maxArtifactBytes).",
      }),
    }),
  ];
  await p.route(listUrl, (route) =>
    route.request().method() === 'GET'
      ? answer<'RemoteDownloadPage'>(route, { items: rows, nextCursor: null, counts: { waiting: 0, running: 0, failed: 2, done: 1 }, limit: null })
      : route.fallback(),
  );
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(3);
  yield '';
  await p.unroute(listUrl);
}

/**
 * A remote of files as who reads it by its level sees it while it is unlisted (formats/generic.md R-GENERIC-018): the repository says
 * `unlisted`, and the lists of its files and of its queue answer `404`, as the server answers such a reader. The seed's remote is listed.
 */
export async function answerUnlistedRemote(p: Page): Promise<void> {
  const repository = '**/api/v1/projects/*/repositories/*';
  await p.unroute(repository);
  await p.route(repository, (route) => (route.request().method() === 'GET' ? amend<'Repository'>(route, { unlisted: true }) : route.fallback()));
  for (const list of [listUrl, `${repository}/children?*`]) {
    await p.unroute(list);
    await p.route(list, (route) =>
      problem(route, { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'The path does not exist or you may not read it.', requestId: 'render' }),
    );
  }
}
