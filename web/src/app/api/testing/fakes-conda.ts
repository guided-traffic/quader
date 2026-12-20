import { Injectable, Provider } from '@angular/core';
import { CondaApi, CondaPublished } from '../conda-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a conda package file (R-CONDA-008): `published` is what the next upload answers; `uploads` records each upload. */
@Injectable()
export class FakeCondaApi extends CondaApi {
  published: CondaPublished | ApiError = {
    path: 'linux-64/acme-lib-1.2.0-py312_0.conda',
    subdir: 'linux-64',
    name: 'acme-lib',
    version: '1.2.0',
    build: 'py312_0',
  };
  readonly uploads: { readonly ref: string; readonly file: string; readonly subdir: string }[] = [];

  override async publish(ref: string, file: File, subdir: string, options: TransferOptions = {}): Promise<CondaPublished> {
    this.uploads.push({ ref, file: file.name, subdir });
    options.onProgress?.(file.size, file.size);
    if (this.published instanceof ApiError) throw this.published;
    return this.published;
  }
}

export function provideCondaFakes(): Provider[] {
  return [{ provide: CondaApi, useClass: FakeCondaApi }];
}
