import { Injectable, Provider } from '@angular/core';
import { HelmApi, HelmPublished } from '../helm-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/** The screens' upload of a Helm chart (R-HELM-011): `published` is what the next upload answers; `calls` records each upload. */
@Injectable()
export class FakeHelmApi extends HelmApi {
  published: HelmPublished | ApiError = { name: 'gateway', version: '1.4.0', provenance: false };
  readonly calls: { readonly ref: string; readonly archive: number; readonly provenance: number | null }[] = [];

  override async publish(ref: string, archive: Blob, provenance: Blob | null, options: TransferOptions = {}): Promise<HelmPublished> {
    this.calls.push({ ref, archive: archive.size, provenance: provenance?.size ?? null });
    options.onProgress?.(archive.size, archive.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    return { ...answer, provenance: provenance !== null };
  }
}

export function provideHelmFakes(): Provider[] {
  return [{ provide: HelmApi, useClass: FakeHelmApi }];
}
