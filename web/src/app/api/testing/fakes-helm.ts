import { Injectable, Provider } from '@angular/core';
import { ChartIdentity, HelmApi, HelmPublished } from '../helm-api';
import { ApiError } from '../problem';
import { TransferOptions } from '../upload-transfer';

/**
 * The screens' upload of a Helm chart (R-HELM-011): `published` is what the next upload answers, `provenanceRefused` what refuses a
 * provenance file, with the archive or alone; `calls` records each upload of an archive, `provenanceCalls` each of a provenance file alone.
 */
@Injectable()
export class FakeHelmApi extends HelmApi {
  published: ChartIdentity | ApiError = { name: 'gateway', version: '1.4.0' };
  provenanceRefused: ApiError | null = null;
  readonly calls: { readonly ref: string; readonly archive: number; readonly provenance: number | null }[] = [];
  readonly provenanceCalls: { readonly ref: string; readonly chart: string; readonly file: number }[] = [];

  override async publish(ref: string, archive: Blob, provenance: Blob | null, options: TransferOptions = {}): Promise<HelmPublished> {
    this.calls.push({ ref, archive: archive.size, provenance: provenance?.size ?? null });
    options.onProgress?.(archive.size, archive.size);
    const answer = this.published;
    if (answer instanceof ApiError) throw answer;
    const refused = provenance ? this.provenanceRefused : null;
    return { ...answer, provenance: provenance !== null && !refused, provenanceFailure: refused };
  }

  override async publishProvenance(ref: string, chart: ChartIdentity, file: Blob, options: TransferOptions = {}): Promise<void> {
    this.provenanceCalls.push({ ref, chart: `${chart.name} ${chart.version}`, file: file.size });
    options.onProgress?.(file.size, file.size);
    if (this.provenanceRefused) throw this.provenanceRefused;
  }
}

export function provideHelmFakes(): Provider[] {
  return [{ provide: HelmApi, useClass: FakeHelmApi }];
}
