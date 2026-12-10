import { Provider } from '@angular/core';
import { NpmApi, NpmPublished } from '../npm-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of an npm package (R-NPM-036): `published` is what the next upload answers; `calls` records each upload. */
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
}

export function provideNpmFakes(): Provider[] {
  return [{ provide: NpmApi, useClass: FakeNpmApi }];
}
