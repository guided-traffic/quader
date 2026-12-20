import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of a Dart or Flutter package (formats/pub.md R-PUB-011, R-PUB-025): the archive's deploy through /files/ at
 * `packages/<name>/versions/<version>.tar.gz`, which the pubspec.yaml in it names. The screen reads the name and the version only to
 * address the upload; the server reads the archive again and runs every check of `dart pub publish`, so nothing here refuses a file.
 */

/** A version as the upload stored it: the package's name and the version as the server writes them. */
export interface PubPublished {
  readonly name: string;
  readonly version: string;
}

/** The path of an archive the screen could not read: the server reads it and answers the path it belongs at, or why it is none. */
const UNREAD_PATH = 'packages/upload.tar.gz';
/** A tar block, the largest pubspec the screen reads, and how much of an unpacked archive it walks to find it. */
const BLOCK = 512;
const MAX_PUBSPEC = 1 << 20;
const MAX_WALKED = 64 << 20;
/** How much of the file is read at a time. */
const PART = 256 << 10;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpPubApi) })
export abstract class PubApi {
  /**
   * The screens' upload of an archive (R-PUB-011): `POST …/upload-tokens` issues the caller's token of five minutes for this repository,
   * and the archive goes with it as the raw body to its path under the repository's `/files/` address, where the server runs every check
   * of a publish. When the server answers `content_refused` with the path the archive belongs at (`canonicalPath`: an archive the screen
   * could not read, or a version written another way), the archive goes once more to that path. The token is revoked once the upload
   * answered, and is never shown, logged, stored or put into an address. A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, archive: File, options?: TransferOptions): Promise<PubPublished>;
}

@Injectable()
export class HttpPubApi extends PubApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, archive: File, options: TransferOptions = {}): Promise<PubPublished> {
    const read = await readPubspec(archive);
    const first = read ? archivePath(read) : UNREAD_PATH;
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    const send = (path: string): Promise<unknown> => this.transfer.sendForAnswer('PUT', `${issued.publishPath}${encodePath(path)}`, archive, headers, options);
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
      return archiveOf(path) ?? read ?? { name: '', version: '' };
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The path of a version's archive in the repository. */
export function archivePath(p: PubPublished): string {
  return `packages/${p.name}/versions/${p.version}.tar.gz`;
}

/** The package and the version of an archive's path; `null` for a path of another shape. */
export function archiveOf(path: string): PubPublished | null {
  const m = /^packages\/([^/]+)\/versions\/([^/]+)\.tar\.gz$/.exec(path);
  return m ? { name: m[1]!, version: m[2]! } : null;
}

/**
 * The name and the version of the `pubspec.yaml` at the root of a gzipped tar, as `dart pub publish --to-archive` writes one. The archive
 * is unpacked as a stream up to its pubspec and no further. `null` when the file is no such archive, or its pubspec names no name or no
 * version in plain lines.
 */
export async function readPubspec(file: Blob): Promise<PubPublished | null> {
  if (typeof DecompressionStream === 'undefined') return null;
  const gz = new DecompressionStream('gzip');
  // The reader ends once the pubspec is read; the rest of the copy then fails, which is no error.
  void copy(file, gz.writable.getWriter()).catch(() => undefined);
  const source = new Unpacked(gz.readable.getReader());
  try {
    for (;;) {
      const header = await source.take(BLOCK);
      if (header === null || header.every((b) => b === 0)) return null;
      const size = parseInt(field(header, 124, 12).trim() || '0', 8);
      if (!Number.isFinite(size) || size < 0) return null;
      const padded = Math.ceil(size / BLOCK) * BLOCK;
      if (field(header, 0, 100) === 'pubspec.yaml') {
        const body = size > MAX_PUBSPEC ? null : await source.take(padded);
        return body === null ? null : pubspecOf(new TextDecoder().decode(body.subarray(0, size)));
      }
      if (!(await source.skip(padded))) return null;
    }
  } catch {
    return null;
  } finally {
    source.end();
  }
}

/** Writes a file into a stream, a part at a time, as fast as the stream takes it. */
async function copy(file: Blob, to: WritableStreamDefaultWriter<BufferSource>): Promise<void> {
  for (let at = 0; at < file.size; at += PART) await to.write(await file.slice(at, at + PART).arrayBuffer());
  await to.close();
}

/** The unpacked bytes of an archive, read in order and at most `MAX_WALKED` of them. */
class Unpacked {
  private held = new Uint8Array(0);
  private walked = 0;

  constructor(private readonly reader: ReadableStreamDefaultReader<Uint8Array>) {}

  /** The next `n` bytes; null where the archive ends before them. */
  async take(n: number): Promise<Uint8Array | null> {
    while (this.held.length < n) {
      const chunk = await this.next();
      if (chunk === null) return null;
      const grown = new Uint8Array(this.held.length + chunk.length);
      grown.set(this.held);
      grown.set(chunk, this.held.length);
      this.held = grown;
    }
    const out = this.held.slice(0, n);
    this.held = this.held.slice(n);
    return out;
  }

  /** Passes the next `n` bytes without keeping them; false where the archive ends before them. */
  async skip(n: number): Promise<boolean> {
    let left = n;
    while (left > this.held.length) {
      left -= this.held.length;
      const chunk = await this.next();
      if (chunk === null) return false;
      this.held = chunk;
    }
    this.held = this.held.slice(left);
    return true;
  }

  end(): void {
    this.reader.cancel().catch(() => undefined);
  }

  private async next(): Promise<Uint8Array<ArrayBuffer> | null> {
    const { done, value } = await this.reader.read();
    if (done || (this.walked += value.length) > MAX_WALKED) return null;
    return new Uint8Array(value);
  }
}

/** The top-level `name` and `version` of a pubspec; null where one of them is not a plain or a quoted scalar on its own line. */
function pubspecOf(yaml: string): PubPublished | null {
  const name = scalar(/^name:[ \t]+(.+)$/m.exec(yaml)?.[1]);
  const version = scalar(/^version:[ \t]+(.+)$/m.exec(yaml)?.[1]);
  return /^\w+$/.test(name) && /^[0-9A-Za-z.+-]+$/.test(version) ? { name, version } : null;
}

/** A YAML scalar without its quotes and without a comment after it. */
function scalar(raw: string | undefined): string {
  const v = (raw ?? '').trim();
  const quoted = /^'([^']*)'|^"([^"\\]*)"/.exec(v);
  return quoted ? (quoted[1] ?? quoted[2] ?? '') : v.replace(/\s+#.*$/, '');
}

function field(header: Uint8Array, at: number, length: number): string {
  const bytes = header.subarray(at, at + length);
  const end = bytes.indexOf(0);
  return new TextDecoder().decode(end < 0 ? bytes : bytes.subarray(0, end));
}

/** The path an archive belongs at, as the server's `content_refused` names it in `canonicalPath`; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'content_refused') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
