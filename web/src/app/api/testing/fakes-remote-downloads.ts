import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import {
  RemoteDownload,
  RemoteDownloadBulk,
  RemoteDownloadBulkPage,
  RemoteDownloadCounts,
  RemoteDownloadFailure,
  RemoteDownloadFailureClass,
  RemoteDownloadFilters,
  RemoteDownloadLimit,
  RemoteDownloadPage,
  RemoteDownloadPreview,
  RemoteDownloadRequest,
  RemoteDownloadStarted,
  RemoteDownloadSync,
  RemoteDownloadSyncPage,
  RemoteDownloadSyncRun,
  RemoteDownloadSyncUpdate,
  RemoteDownloadSyncUpdated,
  RemoteDownloadsApi,
} from '../remote-downloads-api';

/** A row of the queue: a waiting download of one version that a person started; `over` sets what a case needs. */
export function downloadRow(over: Partial<RemoteDownload> = {}): RemoteDownload {
  return {
    id: '01900000-0000-7000-8000-000000000001',
    name: 'left-pad',
    version: '1.3.0',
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
    createdAt: '2026-11-24T08:00:00Z',
    startedAt: null,
    finishedAt: null,
    delivery: 'delivered',
    index: false,
    progress: null,
    mayAct: false,
    ...over,
  };
}

/** A failure of an attempt: the upstream answered 503 with an HTML page. */
export function downloadFailure(over: Partial<RemoteDownloadFailure> = {}): RemoteDownloadFailure {
  return {
    class: 'upstream_error',
    side: 'upstream',
    step: 'status',
    code: 'upstream_error',
    retry: null,
    bound: null,
    received: null,
    expected: null,
    trace: null,
    job: null,
    file: 'left-pad/-/left-pad-1.3.0.tgz',
    address: 'https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz',
    target: null,
    status: 503,
    excerpt: '<html><body>Service Unavailable</body></html>',
    retryAfter: null,
    upstreamWithheld: false,
    addressWithheld: false,
    upstreamName: null,
    detail: 'The upstream registry.npmjs.org answered 503 Service Unavailable for left-pad-1.3.0.tgz.',
    attempt: 5,
    at: '2026-11-24T08:05:00Z',
    continuedFrom: null,
    restarted: null,
    ...over,
  };
}

/**
 * The rate limit of Docker Hub without an account as it held the owner's queue on 2026-11-25: a 429 without a time of its own, the
 * third wait in a row, an account would lift it (Q-UI-1160); `over` sets what a case needs.
 */
export function downloadLimit(over: Partial<RemoteDownloadLimit> = {}): RemoteDownloadLimit {
  return {
    since: '2026-11-25T05:30:51Z',
    until: '2026-11-25T06:12:00Z',
    holds: true,
    hinted: false,
    waits: 3,
    upstream: 'Docker Hub',
    accountRaisesLimit: true,
    failure: downloadFailure({
      class: 'upstream_rate_limited',
      code: 'upstream_rate_limited',
      file: null,
      address: 'https://registry-1.docker.io/v2/guidedtraffic/s3-encryption-proxy/manifests/3.8.50',
      status: 429,
      excerpt: '{"errors":[{"code":"TOOMANYREQUESTS","message":"You have reached your unauthenticated pull rate limit."}]}',
      headers: { 'RateLimit-Limit': '100;w=3600', 'RateLimit-Remaining': '0;w=3600' },
      detail:
        'registry-1.docker.io is rate limiting Quader (status 429); Quader asks again after the wait, and the wait is no failed attempt of the file.',
      attempt: 1,
      at: '2026-11-25T05:41:00Z',
    }),
    ...over,
  };
}

/** A bulk of every version of a package that expands. */
export function downloadBulk(over: Partial<RemoteDownloadBulk> = {}): RemoteDownloadBulk {
  return {
    id: '01900000-0000-7000-8000-0000000000b1',
    level: 'package',
    subject: 'lodash',
    origin: 'person',
    state: 'queued',
    bounds: { maxVersions: 100, maxBytes: 107374182400, includePrereleases: false, fromVersion: null, toVersion: null, toInclusive: true },
    sync: null,
    versionsFound: 3,
    versionsQueued: 3,
    versionsRefused: 0,
    failure: null,
    startedBy: null,
    createdAt: '2026-11-24T07:59:00Z',
    finishedAt: null,
    rows: { running: 1, waiting: 2 },
    ...over,
  };
}

/** A sync of the newest two versions of a package, active, whose last run found one new version and stored it (R-CUR-027). */
export function downloadSync(over: Partial<RemoteDownloadSync> = {}): RemoteDownloadSync {
  return {
    id: '01900000-0000-7000-8000-0000000000c1',
    level: 'package',
    subject: 'lodash',
    bounds: { maxVersions: 2, maxBytes: 107374182400, includePrereleases: false, fromVersion: null, toVersion: null, toInclusive: true },
    state: 'active',
    nextRunAt: '2026-11-24T09:00:00Z',
    lastRunAt: '2026-11-24T08:00:00Z',
    lastOutcome: 'started',
    lastBulk: downloadBulk({
      id: '01900000-0000-7000-8000-0000000000b9', origin: 'sync', sync: '01900000-0000-7000-8000-0000000000c1', state: 'done',
      versionsFound: 2, versionsQueued: 1, rows: { done: 1 }, finishedAt: '2026-11-24T08:01:00Z',
    }),
    createdBy: null,
    createdAt: '2026-11-20T08:00:00Z',
    revision: 1,
    ...over,
  };
}

/** A row as the list answers it: its failure without the exchanges, the earlier attempts and the stages (R-CUR-036). */
function listed(r: RemoteDownload): RemoteDownload {
  if (!r.failure) return r;
  const failure = { ...r.failure };
  delete failure.exchanges;
  delete failure.earlier;
  delete failure.stages;
  return { ...r, failure };
}

/**
 * The queue in memory: the rows as given, filtered and paged as the API does, and every call recorded. The list answers a row's failure
 * without what only `GET downloads/{id}` answers; `row` answers it whole.
 */
@Injectable()
export class FakeRemoteDownloadsApi extends RemoteDownloadsApi {
  rows: RemoteDownload[] = [];
  bulks: RemoteDownloadBulk[] = [];
  /** The counts the list answers; computed from the rows when null. */
  counts: RemoteDownloadCounts | null = null;
  /** The upstream's rate limit the list answers; none when null. */
  limit: RemoteDownloadLimit | null = null;
  /** Answers every list with this error, where set. */
  listError: ApiError | null = null;
  /** Answers every retry or cancel with this error, where set. */
  actError: ApiError | null = null;
  readonly calls: string[] = [];
  /** The repository's syncs, newest first, with its interval and pause (R-CUR-027). */
  syncs: RemoteDownloadSync[] = [];
  syncInterval = 3600;
  syncsPaused = false;
  /** Answers every act on a sync with this error, where set. */
  syncError: ApiError | null = null;
  readonly listCalls: { repository: string; filters: RemoteDownloadFilters; cursor: string | null; limit: number }[] = [];

  override async list(repository: string, filters: RemoteDownloadFilters, cursor: string | null, limit: number): Promise<RemoteDownloadPage> {
    this.listCalls.push({ repository, filters, cursor, limit });
    if (this.listError) throw this.listError;
    const matching = this.rows.filter(
      (r) =>
        (!filters.state || r.state === filters.state) &&
        (!filters.class || r.failure?.class === filters.class) &&
        (!filters.origin || r.origin === filters.origin) &&
        (!filters.bulk || r.bulk === filters.bulk) &&
        (!filters.name || r.name === filters.name),
    );
    const start = cursor === null ? 0 : Number(cursor);
    const items = matching.slice(start, start + limit).map(listed);
    const next = start + limit < matching.length ? String(start + limit) : null;
    const count = (s: RemoteDownload['state']): number => this.rows.filter((r) => r.state === s).length;
    return {
      items,
      nextCursor: next,
      counts: this.counts ?? { waiting: count('waiting'), running: count('running'), failed: count('failed'), done: count('done') },
      limit: this.limit,
    };
  }

  override async retry(repository: string, id: string): Promise<RemoteDownload> {
    this.calls.push(`retry ${repository} ${id}`);
    if (this.actError) throw this.actError;
    return this.change(id, { state: 'waiting', attempts: 0, failure: null });
  }

  override async retryFailed(repository: string, filter: { readonly class?: RemoteDownloadFailureClass; readonly bulk?: string }): Promise<number> {
    this.calls.push(`retry-failed ${repository} ${filter.class ?? '-'} ${filter.bulk ?? '-'}`);
    const failed = this.rows.filter((r) => r.state === 'failed' && (!filter.class || r.failure?.class === filter.class));
    for (const r of failed) this.change(r.id, { state: 'waiting', attempts: 0 });
    return failed.length;
  }

  override async cancel(repository: string, id: string): Promise<RemoteDownload> {
    this.calls.push(`cancel ${repository} ${id}`);
    if (this.actError) throw this.actError;
    return this.change(id, { state: 'cancelled' });
  }

  /** The bulks newest first: the order of `bulks` reversed, as `start` appends. */
  override async listBulks(repository: string, cursor: string | null, limit: number): Promise<RemoteDownloadBulkPage> {
    this.calls.push(`bulks ${repository}`);
    const all = [...this.bulks].reverse();
    const start = cursor === null ? 0 : Number(cursor);
    const items = all.slice(start, start + limit);
    return { items, nextCursor: start + limit < all.length ? String(start + limit) : null };
  }

  override async bulk(repository: string, id: string): Promise<RemoteDownloadBulk> {
    this.calls.push(`bulk ${repository} ${id}`);
    const b = this.bulks.find((x) => x.id === id);
    if (!b) throw new ApiError(404, { code: 'not_found', detail: 'not found' }, 'rid-404');
    return b;
  }

  override async cancelBulk(repository: string, id: string): Promise<RemoteDownloadBulk> {
    this.calls.push(`cancel-bulk ${repository} ${id}`);
    const b = await this.bulk(repository, id);
    const next = { ...b, state: 'cancelled' as const };
    this.bulks = this.bulks.map((x) => (x.id === id ? next : x));
    return next;
  }

  /** The preview every call answers; `previews` records the requests. */
  previewAnswer: RemoteDownloadPreview = {
    versions: 3,
    packages: 1,
    bytes: null,
    sizeUnknown: 3,
    stored: 1,
    notDelivered: 0,
    notVersions: 0,
    prereleases: 0,
    bounds: { maxVersions: 10000, maxBytes: 107374182400, includePrereleases: false, fromVersion: null, toVersion: null, toInclusive: true },
    note: null,
    sync: { versions: 2, delivered: true, intervalSeconds: 3600, paused: false, existing: null, listedAtLookup: false },
  };
  readonly previews: RemoteDownloadRequest[] = [];
  readonly starts: RemoteDownloadRequest[] = [];
  /** Answers every start with this error, where set. */
  startError: ApiError | null = null;
  /** Answers a preview with the error this returns for its request, where set: a range the server refuses (Q-CUR-192). */
  previewError: ((request: RemoteDownloadRequest) => ApiError | null) | null = null;

  override async preview(repository: string, request: RemoteDownloadRequest): Promise<RemoteDownloadPreview> {
    this.previews.push(request);
    const refused = this.previewError?.(request);
    if (refused) throw refused;
    const b = this.previewAnswer.bounds;
    return {
      ...this.previewAnswer,
      bounds: {
        maxVersions: request.maxVersions ?? b.maxVersions,
        maxBytes: request.maxBytes ?? b.maxBytes,
        includePrereleases: request.includePrereleases ?? b.includePrereleases,
        fromVersion: request.fromVersion ?? b.fromVersion,
        toVersion: request.toVersion ?? b.toVersion,
        toInclusive: request.toInclusive ?? b.toInclusive,
      },
    };
  }

  override async start(repository: string, request: RemoteDownloadRequest): Promise<RemoteDownloadStarted> {
    this.starts.push(request);
    this.calls.push(`start ${repository} ${request.level} ${request.name ?? request.section ?? ''} ${request.version ?? ''}`.trim());
    if (this.startError) throw this.startError;
    if (request.level === 'version') {
      const row = downloadRow({ id: `row-${this.starts.length}`, name: request.name ?? '', version: request.version ?? '' });
      this.rows = [row, ...this.rows];
      return { download: row };
    }
    if (request.level === 'index') {
      const row = downloadRow({ id: `row-${this.starts.length}`, name: request.section ?? '', version: '', index: true });
      this.rows = [row, ...this.rows];
      return { download: row };
    }
    const bulk = downloadBulk({ id: `bulk-${this.starts.length}`, level: request.level === 'section' ? 'section' : 'package', subject: request.name ?? request.section ?? '', state: 'expanding' });
    this.bulks = [...this.bulks, bulk];
    return { bulk };
  }

  override async row(repository: string, id: string): Promise<RemoteDownload> {
    this.calls.push(`row ${repository} ${id}`);
    const r = this.rows.find((x) => x.id === id);
    if (!r) throw new ApiError(404, { code: 'not_found', detail: 'The download does not exist in this repository.' }, 'rid-404');
    return r;
  }

  override async listSyncs(repository: string, cursor: string | null, limit: number): Promise<RemoteDownloadSyncPage> {
    this.calls.push(`syncs ${repository}`);
    if (this.listError) throw this.listError;
    const start = cursor === null ? 0 : Number(cursor);
    return {
      items: this.syncs.slice(start, start + limit),
      nextCursor: start + limit < this.syncs.length ? String(start + limit) : null,
      intervalSeconds: this.syncInterval,
      paused: this.syncsPaused,
      maxSyncs: 100,
      limits: { maxVersions: 10000, maxBytes: 107374182400 },
    };
  }

  override async createSync(repository: string, request: RemoteDownloadRequest): Promise<RemoteDownloadSyncRun> {
    this.starts.push(request);
    this.calls.push(`sync ${repository} ${request.level} ${request.name ?? request.section ?? ''}`);
    if (this.startError) throw this.startError;
    const id = `sync-${this.starts.length}`;
    const bulk = downloadBulk({ id: `bulk-${this.starts.length}`, origin: 'sync', sync: id, subject: request.name ?? request.section ?? '', state: 'expanding' });
    const sync = downloadSync({ id, subject: bulk.subject, lastBulk: bulk });
    this.syncs = [sync, ...this.syncs];
    this.bulks = [...this.bulks, bulk];
    return { sync, bulk };
  }

  /** The bounds each edit of a sync sent, with the revision it named. */
  readonly updates: { readonly id: string; readonly bounds: RemoteDownloadSyncUpdate; readonly revision: number }[] = [];

  /** As the server: a stale revision is refused, and a run starts unless the sync is paused or its last run is in progress. */
  override async updateSync(repository: string, id: string, bounds: RemoteDownloadSyncUpdate, revision: number): Promise<RemoteDownloadSyncUpdated> {
    this.calls.push(`update-sync ${repository} ${id}`);
    this.updates.push({ id, bounds, revision });
    if (this.syncError) throw this.syncError;
    const was = this.syncOf(id);
    if (was.revision !== revision) throw new ApiError(412, { code: 'precondition_failed', detail: 'The sync changed since you loaded it; reload it and try again.' }, 'rid-412');
    const next = { ...was.bounds, ...bounds, fromVersion: bounds.fromVersion ?? null, toVersion: bounds.toVersion ?? null, toInclusive: bounds.toInclusive ?? true };
    const busy = was.state === 'paused' || was.lastBulk?.state === 'queued' || was.lastBulk?.state === 'expanding';
    const bulk = busy ? null : downloadBulk({ id: `bulk-edit-${this.updates.length}`, origin: 'sync', sync: id, subject: was.subject, state: 'expanding', bounds: next });
    return { sync: this.changeSync(id, { bounds: next, revision: revision + 1, ...(bulk ? { lastBulk: bulk, lastOutcome: 'started' as const } : {}) }), bulk };
  }

  override async runSync(repository: string, id: string): Promise<RemoteDownloadSyncRun> {
    this.calls.push(`run-sync ${repository} ${id}`);
    if (this.syncError) throw this.syncError;
    const sync = this.syncOf(id);
    const bulk = downloadBulk({ id: `bulk-run-${this.calls.length}`, origin: 'sync', sync: id, subject: sync.subject, state: 'expanding' });
    return { sync: this.changeSync(id, { lastBulk: bulk, lastOutcome: 'started' }), bulk };
  }

  override async pauseSync(repository: string, id: string, paused: boolean): Promise<RemoteDownloadSync> {
    this.calls.push(`${paused ? 'pause' : 'resume'}-sync ${repository} ${id}`);
    if (this.syncError) throw this.syncError;
    return this.changeSync(id, { state: paused ? 'paused' : 'active', nextRunAt: paused ? null : '2026-11-24T09:00:00Z' });
  }

  override async removeSync(repository: string, id: string): Promise<void> {
    this.calls.push(`remove-sync ${repository} ${id}`);
    if (this.syncError) throw this.syncError;
    this.syncOf(id);
    this.syncs = this.syncs.filter((x) => x.id !== id);
  }

  private syncOf(id: string): RemoteDownloadSync {
    const s = this.syncs.find((x) => x.id === id);
    if (!s) throw new ApiError(404, { code: 'not_found', detail: 'The sync does not exist in this repository.' }, 'rid-404');
    return s;
  }

  private changeSync(id: string, over: Partial<RemoteDownloadSync>): RemoteDownloadSync {
    const next = { ...this.syncOf(id), ...over };
    this.syncs = this.syncs.map((x) => (x.id === id ? next : x));
    return next;
  }

  private change(id: string, over: Partial<RemoteDownload>): RemoteDownload {
    const r = this.rows.find((x) => x.id === id);
    if (!r) throw new ApiError(404, { code: 'not_found', detail: 'not found' }, 'rid-404');
    const next = { ...r, ...over };
    this.rows = this.rows.map((x) => (x.id === id ? next : x));
    return next;
  }
}

export function provideRemoteDownloadsFakes(): Provider[] {
  return [{ provide: RemoteDownloadsApi, useClass: FakeRemoteDownloadsApi }];
}
