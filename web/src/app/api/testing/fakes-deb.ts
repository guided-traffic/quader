import { Injectable, Provider } from '@angular/core';
import { DebApi, DebCoordinate, DebIndexState, DebPublished } from '../deb-api';
import { JobReference } from '../jobs-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';
import { PRIMARY_KEY } from './fakes-signing-keys';

/*
 * The in-memory fake of the Debian operations (R-UI-047 component tier): the index state, the reindex and the upload. The signing keys
 * are the shared fake of fakes-signing-keys.ts.
 */

export const DEB_REPOSITORY = 'web/deb-local';

function problem(status: number, code: string, detail: string): ApiError {
  return new ApiError(status, { code, detail }, null);
}

@Injectable()
export class FakeDebApi extends DebApi {
  index: DebIndexState = {
    suites: [
      {
        distribution: 'stable',
        changeSeq: 42,
        publishedSeq: 42,
        generation: 17,
        releaseDate: '2026-11-08T10:00:00Z',
        state: 'current',
        signedBy: [PRIMARY_KEY.fingerprint],
        components: ['contrib', 'main'],
      },
      {
        distribution: 'testing',
        changeSeq: 9,
        publishedSeq: 8,
        generation: 5,
        releaseDate: '2026-11-08T09:58:12Z',
        state: 'pending',
        components: ['main'],
      },
    ],
  };
  /** The refusal the next call of any operation throws once (for the failure paths). */
  failure: ApiError | null = null;
  calls: string[] = [];
  /** The job a reindex queues; a failure to set instead answers 409 `reindex_running`. */
  reindexJob: JobReference | null = null;
  /** What the next upload answers: the stored file, or a refusal. `uploads` records each upload's repository, file and coordinates. */
  published: DebPublished | ApiError = {
    path: 'pool/h/hello/hello_2.10-3_amd64.deb',
    package: 'hello',
    version: '2.10-3',
    architecture: 'amd64',
    sha256: '5f1c'.padEnd(64, '0'),
    coordinates: [{ distribution: 'stable', component: 'main' }],
    index: [{ distribution: 'stable', changeSeq: 43, publishedSeq: 42 }],
  };
  readonly uploads: { readonly ref: string; readonly file: string; readonly at: DebCoordinate }[] = [];

  private enter(call: string): void {
    this.calls.push(call);
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override async indexState(): Promise<DebIndexState> {
    this.enter('indexState');
    return this.index;
  }

  override async publish(ref: string, file: File, at: DebCoordinate, options: TransferOptions = {}): Promise<DebPublished> {
    this.uploads.push({ ref, file: file.name, at });
    options.onProgress?.(file.size, file.size);
    if (this.published instanceof ApiError) throw this.published;
    return this.published;
  }

  override async reindex(): Promise<JobReference> {
    this.enter('reindex');
    if (!this.reindexJob) throw problem(409, 'reindex_running', 'a reindex is queued or running');
    return this.reindexJob;
  }
}

export function provideDebFakes(): Provider[] {
  return [{ provide: DebApi, useClass: FakeDebApi }];
}
