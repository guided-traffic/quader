import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { GemPublished, RubygemsApi } from '../rubygems-api';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a gem (R-GEMS-011): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakeRubygemsApi extends RubygemsApi {
  published: GemPublished | ApiError = { name: 'acme-billing', version: '2.4.0', platform: 'ruby' };
  readonly calls: { readonly ref: string; readonly gem: string }[] = [];

  override async publish(ref: string, gem: File, options: TransferOptions = {}): Promise<GemPublished> {
    this.calls.push({ ref, gem: gem.name });
    options.onProgress?.(gem.size, gem.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return answer;
  }
}

export function provideRubygemsFakes(): Provider[] {
  return [{ provide: RubygemsApi, useClass: FakeRubygemsApi }];
}
