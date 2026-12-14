import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/* The screens' upload of a Maven file (formats/maven.md R-MVN-006, Q-MVN-50): one file's deploy through /files/ at its path of the layout. */

/** What a deploy did: stored the file (`201`), or found it stored with the same bytes and changed nothing (`200`, Q-MVN-6). */
export interface MavenDeployed {
  readonly created: boolean;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpMavenApi) })
export abstract class MavenApi {
  /**
   * The deploy of one file of a version (R-MVN-006): `POST …/upload-tokens` issues the caller's token of five minutes for this repository,
   * and the file goes with it as the raw body to its path of the Maven 2 layout under the repository's `/files/` address (`publishPath`),
   * where the server runs every check of a deploy. Each file gets a token of its own, so that a slow version of several large files never
   * outlives one. An upload that got no answer stored nothing (R-API-051) and is sent once more: a release file's same bytes answer `200`.
   * The token is revoked once the upload answered, and is never shown, logged, stored or put into an address. A refusal rejects with the
   * `ApiError` of the files API's problem.
   */
  abstract deploy(ref: string, path: string, file: Blob, options?: TransferOptions): Promise<MavenDeployed>;
}

@Injectable()
export class HttpMavenApi extends MavenApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async deploy(ref: string, path: string, file: Blob, options: TransferOptions = {}): Promise<MavenDeployed> {
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    const send = () => this.transfer.sendForAnswer<unknown>('PUT', `${issued.publishPath}${encodePath(path)}`, file, headers, options);
    try {
      let answer;
      try {
        answer = await send();
      } catch (e) {
        if (!(e instanceof ApiError) || e.status !== 0 || options.signal?.aborted) throw e;
        answer = await send();
      }
      return { created: answer.status === 201 };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}
