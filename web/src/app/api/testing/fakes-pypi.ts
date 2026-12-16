import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { PypiApi, PypiPublished } from '../pypi-api';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a PyPI distribution (R-PYPI-011): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakePypiApi extends PypiApi {
  published: PypiPublished | ApiError = { project: 'acme-client', file: 'acme_client-2.1.0-py3-none-any.whl' };
  readonly calls: { readonly ref: string; readonly file: string; readonly size: number }[] = [];

  override async publish(ref: string, file: File, options: TransferOptions = {}): Promise<PypiPublished> {
    this.calls.push({ ref, file: file.name, size: file.size });
    options.onProgress?.(file.size, file.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function providePypiFakes(): Provider[] {
  return [{ provide: PypiApi, useClass: FakePypiApi }];
}
