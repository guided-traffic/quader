import { Injectable, forwardRef, inject } from '@angular/core';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/* The screens' upload of a PyPI distribution (formats/pypi.md R-PYPI-011, Q-PYPI-25): the wheel's or the sdist's deploy through /files/. */

/** What an upload from the screen stored: the project's name, normalized as its path holds it, and the file's name. */
export interface PypiPublished {
  readonly project: string;
  readonly file: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpPypiApi) })
export abstract class PypiApi {
  /**
   * The screens' upload of a `.whl`, `.tar.gz` or `.zip` (R-PYPI-011): `POST …/upload-tokens` issues the caller's token of five minutes for
   * this repository, and the file goes with it as the raw body to its name under the repository's `/files/` address (`publishPath`). The
   * server reads the distribution's name and core metadata, runs every check of the upload and stores the file at its canonical path,
   * `packages/<project>/<file>`, whatever path the `PUT` named; the answer's item names that path. The token is revoked once the upload
   * answered, and is never shown, logged, stored or put into an address. A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, file: File, options?: TransferOptions): Promise<PypiPublished>;
}

@Injectable()
export class HttpPypiApi extends PypiApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, file: File, options: TransferOptions = {}): Promise<PypiPublished> {
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    try {
      const answer = await this.transfer.sendForAnswer<{ path?: string }>('PUT', `${issued.publishPath}${encodePath(file.name)}`, file, headers, options);
      return pypiStored(answer.body?.path ?? '') ?? { project: '', file: file.name };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The project and the file of a distribution's canonical path, `packages/<project>/<file>`; null for any other path. */
export function pypiStored(path: string): PypiPublished | null {
  const m = /^packages\/([^/]+)\/([^/]+)$/.exec(path);
  return m ? { project: m[1]!, file: m[2]! } : null;
}
