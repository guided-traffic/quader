import { Injectable, Provider } from '@angular/core';
import { HexApi, HexPublished } from '../hex-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a Hex release (R-HEX-011): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakeHexApi extends HexApi {
  published: HexPublished | ApiError = { name: 'acme_hello', version: '1.2.0' };
  readonly calls: { readonly ref: string; readonly tarball: string }[] = [];

  override async publish(ref: string, tarball: File, options: TransferOptions = {}): Promise<HexPublished> {
    this.calls.push({ ref, tarball: tarball.name });
    options.onProgress?.(tarball.size, tarball.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideHexFakes(): Provider[] {
  return [{ provide: HexApi, useClass: FakeHexApi }];
}
