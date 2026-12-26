import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of a gem (formats/rubygems.md R-GEMS-011, R-GEMS-024): the .gem's deploy through /files/ at its canonical path,
 * `gems/<full>.gem`, which the specification in its metadata.gz names. The screen reads the name, the version and the platform only to
 * address the upload; the server reads the .gem again and runs every check of `gem push`, so nothing here refuses a file.
 */

/** A gem's file as the upload stored it: its name as written, its version and its platform (`ruby` for the pure gem). */
export interface GemPublished {
  readonly name: string;
  readonly version: string;
  readonly platform: string;
}

/** The path of a .gem the screen could not read: the server reads it and answers the path it belongs at, or why it is no gem. */
const UNREAD_PATH = 'gems/upload.gem';
/** A tar header, the entries of a .gem the screen walks at most, and the largest metadata.gz it reads (the server's own bound). */
const BLOCK = 512;
const MAX_ENTRIES = 16;
const MAX_METADATA = 1 << 20;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpRubygemsApi) })
export abstract class RubygemsApi {
  /**
   * The screens' upload of a `.gem` (R-GEMS-011): `POST …/upload-tokens` issues the caller's token of five minutes for this repository,
   * and the .gem goes with it as the raw body to its canonical path under the repository's `/files/` address, where the server runs every
   * check of a push. When the server answers `rubygems_deploy_path` with the path the gem belongs at (a .gem the screen could not read),
   * the .gem goes once more to that path. The token is revoked once the upload answered, and is never shown, logged, stored or put into an
   * address. A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, gem: File, options?: TransferOptions): Promise<GemPublished>;
}

@Injectable()
export class HttpRubygemsApi extends RubygemsApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, gem: File, options: TransferOptions = {}): Promise<GemPublished> {
    const read = await readGemSpec(gem);
    const first = read ? gemPath(read) : /^[^/]+\.gem$/.test(gem.name) ? `gems/${gem.name}` : UNREAD_PATH;
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    const send = (path: string): Promise<unknown> => this.transfer.sendForAnswer('PUT', `${issued.publishPath}${encodePath(path)}`, gem, headers, options);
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
      return storedAt(path, read);
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/** The canonical path of a gem's file: `gems/<name>-<version>.gem`, with `-<platform>` before `.gem` for a platform other than `ruby`. */
export function gemPath(g: GemPublished): string {
  return `gems/${g.name}-${g.version}${g.platform === 'ruby' ? '' : `-${g.platform}`}.gem`;
}

/**
 * The gem of a canonical path, read as RubyGems names a file: the version is the first segment after the name that starts with a digit,
 * the platform what follows it. `null` for a path of another shape. A name with a segment that starts with a digit is read short; the
 * upload then reads the gem's own name from its specification first.
 */
export function gemOf(path: string): GemPublished | null {
  const m = /^gems\/([^/]+)\.gem$/.exec(path);
  if (!m) return null;
  const parts = m[1]!.split('-');
  const at = parts.findIndex((p, i) => i > 0 && /^\d/.test(p));
  if (at < 0) return null;
  const platform = parts.slice(at + 1).join('-');
  return { name: parts.slice(0, at).join('-'), version: parts[at]!, platform: platform || 'ruby' };
}

/** A file name's last part that is the file's content address (R-GEMS-003): the server names a build for one Ruby alone by it. */
const ADDRESS = /^[0-9a-f]{8,64}$/;

/**
 * The gem an upload stored at a path. A content address is a hash and no platform (R-UI-283): the platform is then the one read from the
 * .gem, and none is named where the screen could not read it.
 */
function storedAt(path: string, read: GemPublished | null): GemPublished {
  const at = gemOf(path) ?? { name: '', version: '', platform: 'ruby' };
  const address = ADDRESS.test(at.platform);
  if (read && (address || gemPath(read) === path)) return read;
  return address ? { ...at, platform: 'ruby' } : at;
}

/**
 * Reads the name, the version and the platform of a `.gem`: a plain tar whose entry `metadata.gz` is the gzipped YAML of its
 * specification, as `gem build` writes it. `null` when the file is no such tar, has no readable metadata.gz among its first entries, or
 * the YAML names no name or version.
 */
export async function readGemSpec(file: Blob): Promise<GemPublished | null> {
  if (typeof DecompressionStream === 'undefined') return null;
  let at = 0;
  for (let i = 0; i < MAX_ENTRIES && at + BLOCK <= file.size; i++) {
    const header = new Uint8Array(await file.slice(at, at + BLOCK).arrayBuffer());
    if (header.every((b) => b === 0)) return null;
    const size = parseInt(field(header, 124, 12).trim() || '0', 8);
    if (!Number.isFinite(size) || size < 0) return null;
    if (field(header, 0, 100) === 'metadata.gz') {
      return size > MAX_METADATA ? null : specOf(await gunzip(file.slice(at + BLOCK, at + BLOCK + size)));
    }
    at += BLOCK + Math.ceil(size / BLOCK) * BLOCK;
  }
  return null;
}

/** The text of a gzip stream, at most MAX_METADATA × 4 bytes of it (the server's bound of an unpacked metadata.gz); null for no gzip. */
async function gunzip(b: Blob): Promise<string | null> {
  const gz = new DecompressionStream('gzip');
  const writer = gz.writable.getWriter();
  const reader = gz.readable.getReader();
  void (async () => {
    await writer.write(new Uint8Array(await b.arrayBuffer()));
    await writer.close();
  })().catch(() => undefined);
  const chunks: Uint8Array[] = [];
  let length = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      length += value.length;
      if (length > MAX_METADATA * 4) return null;
      chunks.push(value);
    }
  } catch {
    return null;
  } finally {
    reader.cancel().catch(() => undefined);
  }
  const out = new Uint8Array(length);
  let at = 0;
  for (const c of chunks) {
    out.set(c, at);
    at += c.length;
  }
  return new TextDecoder().decode(out);
}

/** The top-level name, the version of the Gem::Version under `version:` and the platform of a specification's YAML. */
function specOf(yaml: string | null): GemPublished | null {
  if (yaml === null) return null;
  const name = scalar(/^name: (.+)$/m.exec(yaml)?.[1]);
  const version = scalar(/^version: !ruby\/object:Gem::Version\n\s+version: (.+)$/m.exec(yaml)?.[1]);
  const platform = scalar(/^platform: (.+)$/m.exec(yaml)?.[1]) || 'ruby';
  return name && version ? { name, version, platform } : null;
}

/** A YAML scalar as Psych writes a name, a version or a platform: plain, or in single or double quotes. */
function scalar(raw: string | undefined): string {
  const v = (raw ?? '').trim();
  const quoted = /^'(.*)'$/.exec(v) ?? /^"(.*)"$/.exec(v);
  return quoted ? quoted[1]!.replace(/''/g, "'") : v;
}

function field(header: Uint8Array, at: number, length: number): string {
  const bytes = header.subarray(at, at + length);
  const end = bytes.indexOf(0);
  return new TextDecoder().decode(end < 0 ? bytes : bytes.subarray(0, end));
}

/** The path a gem belongs at, as the server's `rubygems_deploy_path` names it; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'rubygems_deploy_path') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
