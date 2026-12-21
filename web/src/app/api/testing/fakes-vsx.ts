import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';
import { VsxApi, VsxPublished } from '../vsx-api';

/** The screens' upload of a VS Code extension (R-VSX-029): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakeVsxApi extends VsxApi {
  published: VsxPublished | ApiError = { id: 'Acme.deploy-hints', version: '1.3.0', platform: 'universal' };
  readonly calls: { readonly ref: string; readonly vsix: string }[] = [];

  override async publish(ref: string, vsix: File, options: TransferOptions = {}): Promise<VsxPublished> {
    this.calls.push({ ref, vsix: vsix.name });
    options.onProgress?.(vsix.size, vsix.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideVsxFakes(): Provider[] {
  return [{ provide: VsxApi, useClass: FakeVsxApi }];
}
