import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiError } from './problem';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The RPM operations of a repository: the screens' upload of a package (formats/rpm.md R-RPM-009, R-RPM-026). Its signing keys are the
 * shared ones of signing-keys-api.ts (R-API-089), its index state and rebuild the shared ones of index-state-api.ts (R-API-090).
 */

/** The answer of an upload, as the publish route writes it (R-RPM-009): the stored file, its root and its package. */
export interface RpmPublished {
  readonly path: string;
  /** The folder whose index lists the package, "" for a repository of folder depth 0. */
  readonly root: string;
  readonly nevra: string;
  readonly name: string;
  readonly evr: string;
  readonly arch: string;
  readonly sha256: string;
  readonly size: number;
}

/** The media type an RPM package is sent with (internal/formats/rpm, `MediaType`). */
export const RPM_MEDIA_TYPE = 'application/x-rpm';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpRpmApi) })
export abstract class RpmApi {
  /**
   * The screens' upload of a `.rpm` into a folder (R-RPM-009, R-RPM-026): `POST …/upload-tokens` issues the caller's token of five minutes
   * for this repository; the file goes with it as the raw body to the client's publish route, the folder and the file's name appended to
   * the repository's address (`publishPath`), where the server runs every check of the route. The token is revoked once the upload
   * answered, and is never shown, logged, stored or put into an address. The route answers a refusal as one line `<code>: <message>`
   * (R-RPM-014): it rejects with an `ApiError` whose problem carries that code and message.
   */
  abstract publish(
    ref: string,
    file: File,
    folder: string,
    options?: TransferOptions,
  ): Promise<RpmPublished>;
}

/** The refusal of the publish route as a problem: its one line `<code>: <message>` (R-RPM-014) read into the code and the detail. */
export function rpmRefusal(e: unknown): unknown {
  if (!(e instanceof ApiError) || e.problem !== null) return e;
  const line = /^([a-z][a-z0-9_]*): (.*)$/s.exec(e.answer.body?.trim() ?? '');
  if (!line) return e;
  return new ApiError(
    e.status,
    { code: line[1]!, status: e.status, detail: line[2]! },
    e.requestId,
    e.retryAfterSeconds,
    { ...e.answer, body: null },
  );
}

@Injectable()
export class HttpRpmApi extends RpmApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(
    ref: string,
    file: File,
    folder: string,
    options: TransferOptions = {},
  ): Promise<RpmPublished> {
    const issued = await this.tokens.issue(ref);
    try {
      const dir = folder
        .split('/')
        .filter((s) => s !== '')
        .map((s) => `${encodeURIComponent(s)}/`)
        .join('');
      const url = `${issued.publishPath}${dir}${encodeURIComponent(file.name)}`;
      return await this.transfer.send<RpmPublished>(
        'PUT',
        url,
        file,
        { 'Content-Type': RPM_MEDIA_TYPE, Authorization: `Bearer ${issued.token}` },
        options,
      );
    } catch (e) {
      throw rpmRefusal(e);
    } finally {
      // The token served one upload: it is revoked once the upload answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}
