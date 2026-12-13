import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of a Go module version (formats/go.md R-GO-006): the module zip's deploy through /files/ at its canonical path,
 * `<module>/@v/<version>.zip` with the module path and the version case-encoded, which the zip's own prefix `<module>@<version>/` names.
 */

/** A module version: the module path as written, and the version. */
export interface ModuleVersion {
  readonly module: string;
  readonly version: string;
}

/** A path for a zip the screen could not read: the server reads its prefix and answers the path it belongs at, or why it is no module zip. */
const UNREAD_PATH = 'module.zip';
/** The local file header of a zip entry, its fixed part, and the longest name the screen reads (a module path is at most 512 bytes). */
const LOCAL_HEADER = 30;
const MAX_NAME = 1024;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpGoApi) })
export abstract class GoApi {
  /**
   * The screens' upload of a module zip (R-GO-006): the module and the version its first entry's prefix names address it at its canonical
   * path; `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and the zip goes with it as the raw body to
   * that path under the repository's `/files/` address, where the server runs every check of a publish. When the server answers
   * `invalid_module` with the path the zip belongs at (a prefix the screen could not read), the zip goes once more to that path. The token
   * is revoked once the upload answered, and is never shown, logged, stored or put into an address. A refusal rejects with the `ApiError`
   * of the files API's problem.
   */
  abstract publish(ref: string, zip: Blob, options?: TransferOptions): Promise<ModuleVersion>;
}

@Injectable()
export class HttpGoApi extends GoApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, zip: Blob, options: TransferOptions = {}): Promise<ModuleVersion> {
    const read = await readModuleVersion(zip);
    const first = read ? moduleZipPath(read.module, read.version) : UNREAD_PATH;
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
      return moduleZipOf(path) ?? read ?? { module: '', version: '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/**
 * Reads the module and the version of a module zip's first entry, `<module>@<version>/…`, as `git archive --prefix` writes it: the name
 * of the local file header at the zip's start. `null` for a file that is no zip or a name without that prefix.
 */
export async function readModuleVersion(file: Blob): Promise<ModuleVersion | null> {
  const head = new Uint8Array(await file.slice(0, LOCAL_HEADER + MAX_NAME).arrayBuffer());
  if (head.length < LOCAL_HEADER || head[0] !== 0x50 || head[1] !== 0x4b || head[2] !== 0x03 || head[3] !== 0x04) return null;
  const length = (head[26] ?? 0) | ((head[27] ?? 0) << 8);
  if (length === 0 || LOCAL_HEADER + length > head.length) return null;
  return splitPrefix(new TextDecoder().decode(head.subarray(LOCAL_HEADER, LOCAL_HEADER + length)));
}

/** Splits `<module>@<version>/…`: a module path holds no `@`, a version no `/`. */
function splitPrefix(name: string): ModuleVersion | null {
  const m = /^([^@]+)@([^/@]+)\//.exec(name);
  if (!m) return null;
  const [, module, version] = m as unknown as [string, string, string];
  return { module, version };
}

/** The case encoding of the module proxy protocol: each capital letter is `!` and the letter in lower case (`github.com/!azure/sdk`). */
export function caseEncode(s: string): string {
  return s.replace(/[A-Z]/g, (c) => `!${c.toLowerCase()}`);
}

/** The reverse of `caseEncode`; `null` for an encoding the protocol does not write (a capital letter, a `!` before no letter). */
export function caseDecode(s: string): string | null {
  if (/[A-Z]/.test(s) || /![^a-z]|!$/.test(s)) return null;
  return s.replace(/!([a-z])/g, (_, c: string) => c.toUpperCase());
}

/** The canonical path of a module version's zip in a Go repository: `<emodule>/@v/<eversion>.zip`. */
export function moduleZipPath(module: string, version: string): string {
  return `${caseEncode(module)}/@v/${caseEncode(version)}.zip`;
}

/** The module and the version of a zip's canonical path, `null` for a path of another shape. */
export function moduleZipOf(path: string): ModuleVersion | null {
  const m = /^(.+)\/@v\/([^/]+)\.zip$/.exec(path);
  if (!m) return null;
  const module = caseDecode(m[1] ?? '');
  const version = caseDecode(m[2] ?? '');
  return module && version ? { module, version } : null;
}

/** The path a zip belongs at, as the server's `invalid_module` names it; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'invalid_module') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
