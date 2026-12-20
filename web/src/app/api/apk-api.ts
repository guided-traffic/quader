import { Injectable, forwardRef, inject } from '@angular/core';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of an apk package (formats/alpine.md R-APK-013, R-APK-022): the file's deploy through /files/ at
 * `<directory>/<architecture>/<file>`. The server reads the package and holds its name, version and architecture to that path, so nothing
 * here reads or refuses the file.
 */

/** A package as the upload stored it: its path, the architecture directory it stands in, and the name and version its file name gives. */
export interface ApkPublished {
  readonly path: string;
  readonly directory: string;
  readonly name: string;
  readonly version: string;
}

/** The media type an apk package is stored with (internal/formats/apk, `MediaType`). */
export const APK_MEDIA_TYPE = 'application/vnd.apk';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpApkApi) })
export abstract class ApkApi {
  /**
   * The screens' upload of a `.apk` into an architecture directory (R-APK-013): `POST …/upload-tokens` issues the caller's token of five
   * minutes for this repository, and the file goes with it as the raw body to `<directory>/<arch>/<file name>` under the repository's
   * `/files/` address, where the server runs every check of the publish. `directory` is the path above the architecture directory, ""
   * for the repository's top. The token is revoked once the upload answered, and is never shown, logged, stored or put into an address.
   * A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, file: File, directory: string, arch: string, options?: TransferOptions): Promise<ApkPublished>;
}

@Injectable()
export class HttpApkApi extends ApkApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, file: File, directory: string, arch: string, options: TransferOptions = {}): Promise<ApkPublished> {
    const dir = [...directoriesOf(directory), arch].join('/');
    const path = `${dir}/${file.name}`;
    const issued = await this.tokens.issue(ref);
    try {
      await this.transfer.sendForAnswer(
        'PUT',
        `${issued.publishPath}${encodePath(path)}`,
        file,
        { 'Content-Type': APK_MEDIA_TYPE, Authorization: `Bearer ${issued.token}` },
        options,
      );
      const named = apkFileName(file.name);
      return { path, directory: dir, name: named?.name ?? file.name, version: named?.version ?? '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The directories of a path, trimmed of the slashes around and between them: `/v3.25//main/` is `v3.25`, `main`. */
export function directoriesOf(path: string): string[] {
  return path.split('/').filter((s) => s !== '');
}

/**
 * The name and the version of a file name `<name>-<version>.apk` (R-APK-005): the version starts at the first dash followed by a digit
 * after which the rest is one version, its digits and suffixes and at most one dash before `r` and its digits; null for another name.
 * The server's cut is the same (`splitFile`); a version it does not read is refused there.
 */
export function apkFileName(file: string): { readonly name: string; readonly version: string } | null {
  const m = /^(.+?)-(\d[^-/]*(?:-r\d+)?)\.apk$/.exec(file);
  return m ? { name: m[1]!, version: m[2]! } : null;
}
