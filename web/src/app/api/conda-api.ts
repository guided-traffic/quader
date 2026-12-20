import { Injectable, forwardRef, inject } from '@angular/core';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of a conda package file (formats/conda.md R-CONDA-008, R-CONDA-022): the file's deploy through /files/ at
 * `<subdir>/<file>`. The server reads the file and holds its info/index.json to that path, so nothing here reads or refuses the file.
 */

/** A file as the upload stored it: its path, its subdir, and the name, version and build its file name gives. */
export interface CondaPublished {
  readonly path: string;
  readonly subdir: string;
  readonly name: string;
  readonly version: string;
  readonly build: string;
}

/** The media type a conda package file is stored with (internal/formats/conda, `MediaType`): CEP-26 names none. */
export const CONDA_MEDIA_TYPE = 'application/octet-stream';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCondaApi) })
export abstract class CondaApi {
  /**
   * The screens' upload of a `.conda` or `.tar.bz2` file into a subdir (R-CONDA-008): `POST …/upload-tokens` issues the caller's token of
   * five minutes for this repository, and the file goes with it as the raw body to `<subdir>/<file name>` under the repository's `/files/`
   * address, where the server runs every check of the publish. The token is revoked once the upload answered, and is never shown, logged,
   * stored or put into an address. A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, file: File, subdir: string, options?: TransferOptions): Promise<CondaPublished>;
}

@Injectable()
export class HttpCondaApi extends CondaApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, file: File, subdir: string, options: TransferOptions = {}): Promise<CondaPublished> {
    const path = `${subdir}/${file.name}`;
    const issued = await this.tokens.issue(ref);
    try {
      await this.transfer.sendForAnswer(
        'PUT',
        `${issued.publishPath}${encodePath(path)}`,
        file,
        { 'Content-Type': CONDA_MEDIA_TYPE, Authorization: `Bearer ${issued.token}` },
        options,
      );
      const named = condaFileName(file.name);
      return { path, subdir, name: named?.name ?? file.name, version: named?.version ?? '', build: named?.build ?? '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/**
 * The name, version and build of a file name `<name>-<version>-<build>.conda` or `.tar.bz2` (R-CONDA-003): a version and a build hold no
 * dash, so the name is what stands before the last two (`r-base-4.5.2-h0_0.conda` is r-base); null for another name. The server's cut is
 * the same (`condapkg.ParseFileName`), and it refuses a name, version or build that CEP-26 does not allow.
 */
export function condaFileName(file: string): { readonly name: string; readonly version: string; readonly build: string } | null {
  const m = /^(.+)-([^-]+)-([^-]+)\.(?:conda|tar\.bz2)$/.exec(file);
  return m ? { name: m[1]!, version: m[2]!, build: m[3]! } : null;
}

/**
 * Whether a subdir is one CEP-26 allows (R-CONDA-003): `noarch`, or a platform and an architecture of lower-case letters and digits joined
 * by one dash (`linux-64`, `osx-arm64`), at most 32 characters. The server holds the same rule (`condapkg.ValidSubdir`).
 */
export function validSubdir(s: string): boolean {
  return s === 'noarch' || (s.length <= 32 && /^[a-z0-9]+-[a-z0-9]+$/.test(s));
}

/** The subdirs conda knows best, offered by the upload: a channel takes any other that CEP-26 allows. */
export const CONDA_SUBDIRS: readonly string[] = ['noarch', 'linux-64', 'linux-aarch64', 'linux-ppc64le', 'osx-64', 'osx-arm64', 'win-64', 'win-arm64'];
