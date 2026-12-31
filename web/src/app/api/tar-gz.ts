/*
 * The one file of a package archive the screen reads before it sends the archive: a tar archive, compressed by gzip or as it is
 * (formats/npm.md Q-NPM-7690), whose entries share one first path component (npm's `package/`, a Helm chart's `<name>/`), and the regular
 * file `<first>/<inside>` of it. The screen reads it only to address the upload (formats/npm.md R-NPM-036, formats/helm.md R-HELM-011);
 * the server reads the archive again and checks everything, so nothing here refuses a file.
 */

const BLOCK = 512;
/** The bytes of the file read at a time. */
const SLICE = 64 * 1024;

/**
 * The bytes of `<first>/<inside>` of a `.tgz`, read as the archive's bytes arrive and never past them; `null` when the file is no tar
 * archive, holds no such regular file, or the file is larger than `max` bytes. What starts with gzip's magic is gzip, anything else a tar
 * where its first header has the tar magic, as the server reads it.
 */
export async function readTopEntry(file: Blob, inside: string, max: number): Promise<Uint8Array | null> {
  const walk = new TarWalk(inside, max);
  const head = await slice(file, 0, BLOCK).catch(() => new Uint8Array(0));
  if (head[0] !== 0x1f || head[1] !== 0x8b) {
    if (field(head, 257, 5) !== 'ustar') return null;
    try {
      for (let at = 0; at < file.size; at += SLICE) {
        const out = walk.push(await slice(file, at, SLICE));
        if (out) return out === 'end' ? null : out;
      }
    } catch {
      // A file that can no longer be read: the upload says so.
    }
    return null;
  }
  if (typeof DecompressionStream === 'undefined') return null;
  const gunzip = new DecompressionStream('gzip');
  const writer = gunzip.writable.getWriter();
  const reader = gunzip.readable.getReader();
  // The file goes in by slices as the reader takes the bytes out: the rest of the archive is never read once the entry is.
  void (async () => {
    for (let at = 0; at < file.size; at += SLICE) {
      await writer.write(await slice(file, at, SLICE));
    }
    await writer.close();
  })().catch(() => undefined);
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return null;
      const out = walk.push(value);
      if (out === 'end') return null;
      if (out) return out;
    }
  } catch {
    return null;
  } finally {
    reader.cancel().catch(() => undefined);
  }
}

async function slice(file: Blob, at: number, length: number): Promise<Uint8Array<ArrayBuffer>> {
  return new Uint8Array(await file.slice(at, at + length).arrayBuffer());
}

/**
 * A tar archive read as its bytes arrive: each header, the entries it skips, and the bytes of the regular file `<first>/<inside>`.
 * `push` answers those bytes once they are whole, `end` at the archive's end or past `max`, and `undefined` while it needs more.
 */
class TarWalk {
  private pending: Uint8Array = new Uint8Array(0);
  private skip = 0;
  private collect = -1;

  constructor(
    private readonly inside: string,
    private readonly max: number,
  ) {}

  push(chunk: Uint8Array): Uint8Array | 'end' | undefined {
    this.pending = concat(this.pending, chunk);
    for (;;) {
      if (this.skip > 0) {
        const n = Math.min(this.skip, this.pending.length);
        this.pending = this.pending.subarray(n);
        this.skip -= n;
        if (this.skip > 0) return undefined;
      }
      if (this.collect >= 0) {
        return this.pending.length >= this.collect ? this.pending.slice(0, this.collect) : undefined;
      }
      if (this.pending.length < BLOCK) return undefined;
      const header = this.pending.subarray(0, BLOCK);
      this.pending = this.pending.subarray(BLOCK);
      if (header.every((b) => b === 0)) return 'end';
      const size = parseInt(field(header, 124, 12).trim() || '0', 8);
      if (!Number.isFinite(size) || size < 0) return 'end';
      const type = header[156];
      const name = field(header, 0, 100);
      const prefix = field(header, 257, 6).startsWith('ustar') ? field(header, 345, 155) : '';
      const path = prefix ? `${prefix}/${name}` : name;
      const inside = path.slice(path.indexOf('/') + 1);
      if ((type === 0x30 || type === 0) && path.includes('/') && inside === this.inside) {
        if (size > this.max) return 'end';
        this.collect = size;
        continue;
      }
      this.skip = Math.ceil(size / BLOCK) * BLOCK;
    }
  }
}

function field(header: Uint8Array, at: number, length: number): string {
  const bytes = header.subarray(at, at + length);
  const end = bytes.indexOf(0);
  return new TextDecoder().decode(end < 0 ? bytes : bytes.subarray(0, end));
}

function concat(a: Uint8Array, b: Uint8Array): Uint8Array {
  if (a.length === 0) return b;
  const out = new Uint8Array(a.length + b.length);
  out.set(a);
  out.set(b, a.length);
  return out;
}
