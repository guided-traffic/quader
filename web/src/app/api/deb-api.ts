import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { JobReference } from './jobs-api';
import { repositoryUrl } from './repositories-api';
import { Schema } from './types';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The Debian (APT) operations of a repository: the index state (R-DEB-014) and the screens' upload of a package (R-DEB-006). Its
 * signing keys are the shared ones of signing-keys-api.ts (R-API-089).
 */

export type DebIndexState = Schema<'DebIndexState'>;
export type DebSuiteState = DebIndexState['suites'][number];
/** The answer of an upload: the stored file, its package, version and architecture, and the coordinates it is listed in. */
export type DebPublished = Schema<'DebPackageAnswer'>;
/** Where an upload lists its file: one suite and one component. */
export type DebCoordinate = Schema<'DebCoordinate'>;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpDebApi) })
export abstract class DebApi {
  /** `GET …/deb/index`: each suite's state. */
  abstract indexState(ref: string): Promise<DebIndexState>;
  /** `POST …/reindex`: a full build of every suite; the job that was queued. */
  abstract reindex(ref: string, idempotencyKey: string): Promise<JobReference>;
  /**
   * The screens' upload of a `.deb` (R-DEB-006, Q-DEB-152): `POST …/upload-tokens` issues the caller's token of five minutes for this
   * repository; the file goes with it as the raw body to the upload route (`publishPath`, served by the role packages with every check of
   * the route) with its name and the coordinates appended. The token is revoked once the upload answered, and is never shown, logged,
   * stored or put into an address. A refusal rejects with the `ApiError` of the route's problem document.
   */
  abstract publish(ref: string, file: File, at: DebCoordinate, options?: TransferOptions): Promise<DebPublished>;
}

@Injectable()
export class HttpDebApi extends DebApi {
  private readonly client = inject(ApiClient);
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async indexState(ref: string): Promise<DebIndexState> {
    return (await this.client.getJson<DebIndexState>(`${repositoryUrl(ref)}/deb/index`)).body;
  }

  override async publish(ref: string, file: File, at: DebCoordinate, options: TransferOptions = {}): Promise<DebPublished> {
    const issued = await this.tokens.issue(ref);
    try {
      const query = new URLSearchParams({ distribution: at.distribution, component: at.component });
      const url = `${issued.publishPath}${encodeURIComponent(file.name)}?${query.toString()}`;
      const headers = { 'Content-Type': 'application/vnd.debian.binary-package', Authorization: `Bearer ${issued.token}` };
      return await this.transfer.send<DebPublished>('PUT', url, file, headers, options);
    } finally {
      // The token served one upload: it is revoked once the upload answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }

  override async reindex(ref: string, idempotencyKey: string): Promise<JobReference> {
    const r = await this.client.post<{ job: JobReference }>(`${repositoryUrl(ref)}/reindex`, undefined, {
      idempotencyKey,
    });
    return r.body.job;
  }
}
