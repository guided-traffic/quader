import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { RpmApi, RpmPublished } from '../rpm-api';
import { TransferOptions } from '../upload-transfer';

/*
 * The in-memory fake of the RPM operations (R-UI-047 component tier): the upload. The signing keys are the shared fake of
 * fakes-signing-keys.ts, the index state and the reindex that of fakes-index-state.ts.
 */

@Injectable()
export class FakeRpmApi extends RpmApi {
  /** What the next upload answers: the stored file, or a refusal. `uploads` records each upload's repository, file and folder. */
  published: RpmPublished | ApiError = {
    path: 'el10/x86_64/hello-1.0-1.el10.x86_64.rpm',
    root: 'el10/x86_64',
    nevra: 'hello-0:1.0-1.el10.x86_64',
    name: 'hello',
    evr: '1.0-1.el10',
    arch: 'x86_64',
    sha256: '5f1c'.padEnd(64, '0'),
    size: 1024,
  };
  readonly uploads: { readonly ref: string; readonly file: string; readonly folder: string }[] = [];

  override async publish(
    ref: string,
    file: File,
    folder: string,
    options: TransferOptions = {},
  ): Promise<RpmPublished> {
    this.uploads.push({ ref, file: file.name, folder });
    options.onProgress?.(file.size, file.size);
    if (this.published instanceof ApiError) throw this.published;
    return this.published;
  }
}

export function provideRpmFakes(): Provider[] {
  return [{ provide: RpmApi, useClass: FakeRpmApi }];
}
