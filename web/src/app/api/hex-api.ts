import { Injectable, forwardRef, inject } from '@angular/core';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of a Hex release (formats/hex.md R-HEX-011, R-HEX-023): the tarball `mix hex.build` writes, deployed through /files/
 * at its canonical path, `tarballs/<name>-<version>.tar`, which its metadata.config names. The screen reads the name and the version only
 * to address the upload; the server reads the tarball again and runs every check of `mix hex.publish`, so nothing here refuses a file.
 */

/** A release as the upload stored it: the package's name and the version. */
export interface HexPublished {
  readonly name: string;
  readonly version: string;
}

/** The path of a tarball the screen could not read: the server answers that it is no path of a release, with the one it belongs at. */
const UNREAD_PATH = 'tarballs/upload.tar';
/** A tar header, the entries of a tarball the screen walks at most, and the largest metadata.config it reads (the server's own bound). */
const BLOCK = 512;
const MAX_ENTRIES = 8;
const MAX_METADATA = 128 << 10;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpHexApi) })
export abstract class HexApi {
  /**
   * The screens' upload of a `.tar` (R-HEX-011): `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and
   * the tarball goes with it as the raw body to its canonical path under the repository's `/files/` address, where the server runs every
   * check of a publish. The token is revoked once the upload answered, and is never shown, logged, stored or put into an address. A
   * refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, tarball: File, options?: TransferOptions): Promise<HexPublished>;
}

@Injectable()
export class HttpHexApi extends HexApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, tarball: File, options: TransferOptions = {}): Promise<HexPublished> {
    const read = (await readHexMetadata(tarball)) ?? releaseOf(`tarballs/${tarball.name}`);
    const path = read ? hexTarballPath(read) : UNREAD_PATH;
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    try {
      await this.transfer.sendForAnswer('PUT', `${issued.publishPath}${encodePath(path)}`, tarball, headers, options);
      return read ?? { name: '', version: '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The canonical path of a release's tarball: `tarballs/<name>-<version>.tar`. */
export function hexTarballPath(r: HexPublished): string {
  return `tarballs/${r.name}-${r.version}.tar`;
}

/**
 * The release of a tarball's path, read as Hex names one: a package's name holds no `-`, so the version is all after the first one.
 * `null` for a path of another shape.
 */
export function releaseOf(path: string): HexPublished | null {
  const m = /^tarballs\/([a-z][a-z0-9_]*)-([0-9][^/]*)\.tar$/.exec(path);
  return m ? { name: m[1]!, version: m[2]! } : null;
}

/**
 * Reads the name and the version of a Hex tarball: a plain tar whose entry `metadata.config` holds Erlang terms, `{<<"name">>,<<"…">>}.`
 * and `{<<"version">>,<<"…">>}.` among them, as `mix hex.build` writes it. `null` when the file is no such tar, has no readable
 * metadata.config among its first entries, or the terms name no name or version.
 */
export async function readHexMetadata(file: Blob): Promise<HexPublished | null> {
  let at = 0;
  for (let i = 0; i < MAX_ENTRIES && at + BLOCK <= file.size; i++) {
    const header = new Uint8Array(await file.slice(at, at + BLOCK).arrayBuffer());
    if (header.every((b) => b === 0)) return null;
    const size = parseInt(field(header, 124, 12).trim() || '0', 8);
    if (!Number.isFinite(size) || size < 0) return null;
    if (field(header, 0, 100) === 'metadata.config') {
      if (size > MAX_METADATA) return null;
      return metadataOf(await file.slice(at + BLOCK, at + BLOCK + size).text());
    }
    at += BLOCK + Math.ceil(size / BLOCK) * BLOCK;
  }
  return null;
}

/** The name and the version of metadata.config's terms; a binary may carry `/utf8`, as `:io_lib.format("~tp")` writes one. */
function metadataOf(terms: string): HexPublished | null {
  const term = (key: string) => new RegExp(`\\{\\s*<<"${key}"(?:/utf8)?>>\\s*,\\s*<<"([^"]+)"(?:/utf8)?>>\\s*\\}`).exec(terms)?.[1];
  const name = term('name');
  const version = term('version');
  return name && version ? { name, version } : null;
}

function field(header: Uint8Array, at: number, length: number): string {
  const bytes = header.subarray(at, at + length);
  const end = bytes.indexOf(0);
  return new TextDecoder().decode(end < 0 ? bytes : bytes.subarray(0, end));
}
