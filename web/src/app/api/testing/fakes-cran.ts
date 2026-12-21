import { Injectable, Provider } from '@angular/core';
import { CranApi } from '../cran-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of an R package file (R-CRAN-013): `refusal`, when set, is what the next upload answers; `uploads` records each. */
@Injectable()
export class FakeCranApi extends CranApi {
  refusal: ApiError | null = null;
  readonly uploads: { readonly ref: string; readonly file: string; readonly path: string }[] = [];

  override async publish(ref: string, file: File, path: string, options: TransferOptions = {}): Promise<string> {
    this.uploads.push({ ref, file: file.name, path });
    options.onProgress?.(file.size, file.size);
    if (this.refusal) throw this.refusal;
    return path;
  }
}

export function provideCranFakes(): Provider[] {
  return [{ provide: CranApi, useClass: FakeCranApi }];
}
