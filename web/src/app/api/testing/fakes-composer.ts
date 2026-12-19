import { Injectable, Provider } from '@angular/core';
import { ComposerApi, ComposerPublished } from '../composer-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/**
 * The screens' upload of a Composer archive (R-COMPOSER-009): `published` is what the next upload answers, the target's own name and
 * version where it is null; `calls` records each upload with the target the dialog sent.
 */
@Injectable()
export class FakeComposerApi extends ComposerApi {
  published: ComposerPublished | ApiError | null = null;
  readonly calls: { readonly ref: string; readonly zip: number; readonly target: ComposerPublished | null }[] = [];

  override async publish(ref: string, zip: Blob, target: ComposerPublished | null, options: TransferOptions = {}): Promise<ComposerPublished> {
    this.calls.push({ ref, zip: zip.size, target });
    options.onProgress?.(zip.size, zip.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer ?? target ?? { name: 'acme/billing', version: '1.3.0' };
  }
}

export function provideComposerFakes(): Provider[] {
  return [{ provide: ComposerApi, useClass: FakeComposerApi }];
}
