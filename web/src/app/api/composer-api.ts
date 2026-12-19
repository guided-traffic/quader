import { Injectable, forwardRef, inject } from '@angular/core';
import { composerArchiveOf, composerArchivePath } from './composer-archive';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/* The screens' upload of a Composer version (formats/composer.md R-COMPOSER-009, R-COMPOSER-025): the archive's deploy through /files/. */

/** A version as the upload stored it: the package's name and the version as its path names it. */
export interface ComposerPublished {
  readonly name: string;
  readonly version: string;
}

/** A path for an archive the screen could not read: the server reads it and answers the path it belongs at, or why it is no archive. */
const UNREAD_PATH = 'package.zip';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpComposerApi) })
export abstract class ComposerApi {
  /**
   * The screens' upload of an archive (R-COMPOSER-009): `name` and `version` address it at `<name>/<version>.zip`, the name the archive's
   * composer.json declares and its version or, where it names none, the one the dialog asked for; null for an archive the screen could
   * not read. `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and the archive goes with it as the
   * raw body to that path under the repository's `/files/` address, where the server runs every check of an upload. When the server
   * answers `content_refused` with the path the archive belongs at (an archive the screen could not read), the archive goes once more to
   * that path. The token is revoked once the upload answered, and is never shown, logged, stored or put into an address. A refusal
   * rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, zip: Blob, target: ComposerPublished | null, options?: TransferOptions): Promise<ComposerPublished>;
}

@Injectable()
export class HttpComposerApi extends ComposerApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, zip: Blob, target: ComposerPublished | null, options: TransferOptions = {}): Promise<ComposerPublished> {
    const first = target ? composerArchivePath(target.name, target.version) : UNREAD_PATH;
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/zip', Authorization: `Bearer ${issued.token}` };
    const send = (path: string): Promise<unknown> => this.transfer.sendForAnswer('PUT', `${issued.publishPath}${encodePath(path)}`, zip, headers, options);
    try {
      let path = first;
      try {
        await send(path);
      } catch (e) {
        const canonical = canonicalOf(e);
        if (canonical === null || canonical === path) throw e;
        path = canonical;
        await send(path);
      }
      return composerArchiveOf(path) ?? target ?? { name: '', version: '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The path an archive belongs at, as the server's `content_refused` names it in `canonicalPath`; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'content_refused') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
