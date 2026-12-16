import { Injectable, Provider } from '@angular/core';
import { Job, JobReference } from '../jobs-api';
import { NpmApi, NpmPublished } from '../npm-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The job id the fake's reindex answers with. */
export const NPM_REINDEX_JOB = '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d41';

/** An npm reindex job as `GET …/reindex` answers it. */
export function npmReindexJob(id: string, state: Job['state'], done = 0, result: Job['result'] = null): Job {
  return {
    id,
    kind: 'npm-reindex',
    state,
    replica: null,
    attempt: 1,
    maxAttempts: 5,
    enqueuedAt: '2026-12-14T08:00:00Z',
    startedAt: state === 'queued' ? null : '2026-12-14T08:00:01Z',
    finishedAt: state === 'succeeded' || state === 'failed' || state === 'cancelled' ? '2026-12-14T08:00:41Z' : null,
    progress: state === 'queued' ? null : { done, total: 12, unit: 'packages' },
    result,
    error: null,
    triggeredBy: null,
    target: { kind: 'repository', key: '7' },
    href: `/api/v1/system/jobs/${id}`,
  };
}

/**
 * The screens' upload of an npm package (R-NPM-036): `published` is what the next upload answers; `calls` records each upload. The
 * reindex (R-NPM-035): `reindexJob` is what the next request answers, `latest` what `GET …/reindex` answers.
 */
@Injectable()
export class FakeNpmApi extends NpmApi {
  published: NpmPublished | ApiError = { name: '@acme/ui-kit', version: '4.3.0', notice: null };
  readonly calls: { readonly ref: string; readonly tarball: number }[] = [];

  override async publish(ref: string, tarball: Blob, options: TransferOptions = {}): Promise<NpmPublished> {
    this.calls.push({ ref, tarball: tarball.size });
    options.onProgress?.(tarball.size, tarball.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }

  /** The job the next reindex queues; null answers `409 reindex_running` naming `runningJob`, an `ApiError` is thrown as it is. */
  reindexJob: JobReference | ApiError | null = { id: NPM_REINDEX_JOB, kind: 'npm-reindex', state: 'queued', href: `/api/v1/system/jobs/${NPM_REINDEX_JOB}` };
  runningJob: JobReference = { id: 'job-of-another', kind: 'npm-reindex', state: 'running', href: '/api/v1/system/jobs/job-of-another' };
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
    this.latest = npmReindexJob(answer.id, 'queued');
    return answer;
  }

  override async latestReindex(): Promise<Job | null> {
    this.latestReads++;
    const answer = this.latest;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideNpmFakes(): Provider[] {
  return [{ provide: NpmApi, useClass: FakeNpmApi }];
}
