import { Injectable, Provider } from '@angular/core';
import { Job, JobReference } from '../jobs-api';
import { NuGetApi, NuGetPublished, NuGetPublishOptions, SymbolsRefused } from '../nuget-api';
import { ApiError } from '../problem';

/** The job id the fake's reindex answers with. */
export const NUGET_REINDEX_JOB = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d40';

/** A NuGet reindex job as `GET …/reindex` answers it. */
export function nugetReindexJob(id: string, state: Job['state'], done = 0, result: Job['result'] = null): Job {
  return {
    id,
    kind: 'nuget-reindex',
    state,
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: '2026-12-10T08:00:00Z',
    startedAt: state === 'queued' ? null : '2026-12-10T08:00:01Z',
    finishedAt: state === 'succeeded' || state === 'failed' || state === 'cancelled' ? '2026-12-10T08:00:41Z' : null,
    progress: state === 'queued' ? null : { done, total: 12, unit: 'packages' },
    result,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: '7' },
    href: `/api/v1/system/jobs/${id}`,
  };
}

/**
 * The screens' push of a NuGet package (R-NUGET-006): `published` is what the next push answers, a stored version or a refusal;
 * `symbolsRefusal` refuses the symbol package after the package was stored. `calls` records each push's repository and files.
 */
@Injectable()
export class FakeNuGetApi extends NuGetApi {
  published: NuGetPublished | ApiError = { id: 'Contoso.Logging', version: '2.4.0', symbols: 'none' };
  symbolsRefusal: ApiError | null = null;
  readonly calls: { readonly ref: string; readonly pkg: number; readonly symbols: number | null }[] = [];

  override async publish(ref: string, pkg: Blob, symbols: Blob | null, options: NuGetPublishOptions = {}): Promise<NuGetPublished> {
    this.calls.push({ ref, pkg: pkg.size, symbols: symbols?.size ?? null });
    options.onProgress?.(pkg.size, pkg.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    if (!symbols) return { ...answer, symbols: 'none' };
    options.onSymbols?.();
    if (this.symbolsRefusal) throw new SymbolsRefused({ ...answer, symbols: 'none' }, this.symbolsRefusal);
    return { ...answer, symbols: 'stored' };
  }

  /** The job the next reindex queues; null answers `409 reindex_running` naming `runningJob`, an `ApiError` is thrown as it is. */
  reindexJob: JobReference | ApiError | null = { id: NUGET_REINDEX_JOB, kind: 'nuget-reindex', state: 'queued', href: `/api/v1/system/jobs/${NUGET_REINDEX_JOB}` };
  runningJob: JobReference = { id: 'job-of-another', kind: 'nuget-reindex', state: 'running', href: '/api/v1/system/jobs/job-of-another' };
  readonly reindexed: { readonly ref: string; readonly key: string }[] = [];
  /** What `GET …/reindex` answers: the newest reindex job, null, or an `ApiError` thrown as it is. A reindex that queues sets it. */
  latest: Job | ApiError | null = null;
  /** How often `GET …/reindex` was read. */
  latestReads = 0;

  override async reindex(ref: string, key: string): Promise<JobReference> {
    this.reindexed.push({ ref, key });
    const answer = this.reindexJob;
    if (answer instanceof ApiError) throw answer;
    if (!answer) {
      throw new ApiError(409, { code: 'reindex_running', detail: `A reindex of ${ref} is queued or running.`, job: this.runningJob }, 'req-1');
    }
    this.latest = nugetReindexJob(answer.id, 'queued');
    return answer;
  }

  override async latestReindex(): Promise<Job | null> {
    this.latestReads++;
    const answer = this.latest;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideNuGetFakes(): Provider[] {
  return [{ provide: NuGetApi, useClass: FakeNuGetApi }];
}
