import { Injectable, Provider } from '@angular/core';
import { IndexState, IndexStateApi } from '../index-state-api';
import { JobReference } from '../jobs-api';
import { ApiError } from '../problem';
import { PRIMARY_KEY } from './fakes-signing-keys';

/*
 * The in-memory fake of the index of a repository (R-UI-047 component tier): the state of its units and the reindex. Its units are a
 * Debian repository's suites, the one format that builds its index today.
 */

function problem(status: number, code: string, detail: string): ApiError {
  return new ApiError(status, { code, detail }, null);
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
    return this.index;
  }

  override async reindex(): Promise<JobReference> {
    this.enter('reindex');
    if (!this.reindexJob) throw problem(409, 'reindex_running', 'a reindex is queued or running');
    return this.reindexJob;
  }
}

export function provideIndexStateFakes(): Provider[] {
  return [{ provide: IndexStateApi, useClass: FakeIndexStateApi }];
}
