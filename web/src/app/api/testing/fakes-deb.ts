import { Injectable, Provider } from '@angular/core';
import { DebApi, DebCoordinate, DebPublished } from '../deb-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/*
 * The in-memory fake of the Debian operations (R-UI-047 component tier): the upload. The signing keys are the shared fake of
 * fakes-signing-keys.ts, the index state and the reindex that of fakes-index-state.ts.
 */

export const DEB_REPOSITORY = 'web/deb-local';

@Injectable()
export class FakeDebApi extends DebApi {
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

  override async publish(ref: string, file: File, at: DebCoordinate, options: TransferOptions = {}): Promise<DebPublished> {
    this.uploads.push({ ref, file: file.name, at });
    options.onProgress?.(file.size, file.size);
    if (this.published instanceof ApiError) throw this.published;
    return this.published;
  }
}

export function provideDebFakes(): Provider[] {
  return [{ provide: DebApi, useClass: FakeDebApi }];
}
