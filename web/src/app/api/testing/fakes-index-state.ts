import { Injectable, Provider } from '@angular/core';
import { IndexState, IndexStateApi } from '../index-state-api';
import { Job, JobReference } from '../jobs-api';
import { ApiError } from '../problem';
import { PRIMARY_KEY } from './fakes-signing-keys';

/*
 * The in-memory fake of the index of a repository (R-UI-047 component tier): the state of its units, the reindex and its newest job. Its
 * units are a Debian repository's suites.
 */

function problem(status: number, code: string, detail: string, job: Job | null = null): ApiError {
  return new ApiError(status, { code, detail, ...(job ? { job: { id: job.id, kind: job.kind, state: job.state, href: job.href } } : {}) }, null);
}

/** A job as `GET …/reindex` answers it, from the reference a reindex answered with. */
export function jobOf(ref: JobReference, over: Partial<Job> = {}): Job {
  return {
    id: ref.id,
    kind: ref.kind,
    state: ref.state,
    replica: null,
    enqueuedAt: '2026-12-19T10:00:00Z',
    startedAt: null,
    finishedAt: null,
    attempt: 1,
    maxAttempts: 3,
    progress: null,
    result: null,
    error: null,
    triggeredBy: null,
    target: null,
    href: ref.href,
    ...over,
  };
}

@Injectable()
export class FakeIndexStateApi extends IndexStateApi {
  index: IndexState = {
    units: [
      {
        unit: 'stable',
        changeSeq: 42,
        publishedSeq: 42,
        generation: 17,
        publishedAt: '2026-11-08T10:00:00Z',
        state: 'current',
        signedBy: [PRIMARY_KEY.fingerprint],
        deb: { components: ['contrib', 'main'] },
      },
      {
        unit: 'testing',
        changeSeq: 9,
        publishedSeq: 8,
        generation: 5,
        publishedAt: '2026-11-08T09:58:12Z',
        state: 'pending',
        deb: { components: ['main'] },
      },
    ],
  };
  /** The refusal the next call of any operation throws once (for the failure paths). */
  failure: ApiError | null = null;
  calls: string[] = [];
  /** The job a reindex queues; a failure to set instead answers 409 `reindex_running`. */
  reindexJob: JobReference | null = null;
  /** What `GET …/reindex` throws for a repository without an index of its own to rebuild (422 `not_applicable`); null answers `latest`. */
  reindexRefusal: ApiError | null = null;
  /** The newest job of the reindex kind `GET …/reindex` answers; a reindex the fake queues becomes it. */
  latest: Job | null = null;
  /** What `GET …/index` throws, every time, for a repository that keeps no index of its own (422 `not_applicable`). */
  stateRefusal: ApiError | null = null;

  private enter(call: string): void {
    this.calls.push(call);
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override async state(): Promise<IndexState> {
    this.enter('state');
    if (this.stateRefusal) throw this.stateRefusal;
    return this.index;
  }

  /** Kept apart from `failure`, which the state read it runs beside would otherwise take. */
  override async latestReindex(): Promise<Job | null> {
    this.calls.push('latestReindex');
    if (this.reindexRefusal) throw this.reindexRefusal;
    return this.latest;
  }

  override async reindex(): Promise<JobReference> {
    this.enter('reindex');
    if (!this.reindexJob) throw problem(409, 'reindex_running', 'a reindex is queued or running', this.latest);
    const job = this.reindexJob;
    this.latest = { ...jobOf(job), enqueuedAt: '2026-12-19T10:00:00Z' };
    return job;
  }
}

export function provideIndexStateFakes(): Provider[] {
  return [{ provide: IndexStateApi, useClass: FakeIndexStateApi }];
}
