import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { PubApi, PubPublished } from '../pub-api';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a Dart or Flutter archive (R-PUB-011): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakePubApi extends PubApi {
  published: PubPublished | ApiError = { name: 'acme_core', version: '1.4.0' };
  readonly calls: { readonly ref: string; readonly archive: string }[] = [];

  override async publish(ref: string, archive: File, options: TransferOptions = {}): Promise<PubPublished> {
    this.calls.push({ ref, archive: archive.name });
    options.onProgress?.(archive.size, archive.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function providePubFakes(): Provider[] {
  return [{ provide: PubApi, useClass: FakePubApi }];
}
