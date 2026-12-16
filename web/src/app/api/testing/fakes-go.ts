import { Injectable, Provider } from '@angular/core';
import { GoApi, ModuleVersion } from '../go-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a Go module zip (R-GO-006): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakeGoApi extends GoApi {
  published: ModuleVersion | ApiError = { module: 'git.corp.example/payments/ledger', version: 'v1.4.0' };
  readonly calls: { readonly ref: string; readonly zip: number }[] = [];

  override async publish(ref: string, zip: Blob, options: TransferOptions = {}): Promise<ModuleVersion> {
    this.calls.push({ ref, zip: zip.size });
    options.onProgress?.(zip.size, zip.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideGoFakes(): Provider[] {
  return [{ provide: GoApi, useClass: FakeGoApi }];
}
