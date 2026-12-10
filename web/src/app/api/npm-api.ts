import { Injectable, forwardRef, inject } from '@angular/core';
import { readNpmManifest, npmTarballOf, npmTarballPath } from './npm-tarball';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/* The screens' upload of an npm package (formats/npm.md R-NPM-036, api-and-ui.md Q-UI-1879): the tarball's deploy through /files/. */

/** What an upload from the screen stored: the package's name and version as the server stored them. */
export interface NpmPublished {
  readonly name: string;
  readonly version: string;
}

/** A path for a tarball the screen could not read: the server reads it and answers the path it belongs at, or why it is no package. */
const UNREAD_PATH = 'package.tgz';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpNpmApi) })
export abstract class NpmApi {
  /**
   * The screens' upload of a `.tgz` (R-NPM-036, Q-UI-1879): the name and the version of its package.json address it at its path,
   * `<name>/-/<basename>-<version>.tgz`; `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and the
   * tarball goes with it as the raw body to that path under the repository's `/files/` address (`publishPath`, served by the role
   * packages with every check of `npm publish`). The server reads the tarball again; when it answers `npm_deploy_path` with the path the
   * tarball belongs at (a package.json the screen read otherwise, or could not read), the tarball goes once more to that path. The token
   * is revoked once the upload answered, and is never shown, logged, stored or put into an address. A refusal rejects with the
   * `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, tarball: Blob, options?: TransferOptions): Promise<NpmPublished>;
}

@Injectable()
export class HttpNpmApi extends NpmApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, tarball: Blob, options: TransferOptions = {}): Promise<NpmPublished> {
    const read = await readNpmManifest(tarball);
    const first = read ? npmTarballPath(read.name, read.version) : UNREAD_PATH;
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    const send = (path: string): Promise<{ path?: string }> =>
      this.transfer.send<{ path?: string }>('PUT', `${issued.publishPath}${encodePath(path)}`, tarball, headers, options);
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
      return npmTarballOf(path) ?? { name: read?.name ?? '', version: read?.version ?? '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The path a tarball belongs at, as the server's `npm_deploy_path` names it; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'npm_deploy_path') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
