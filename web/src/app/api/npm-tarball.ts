/*
 * What the screen reads of an npm package tarball before it sends it (formats/npm.md R-NPM-036, api-and-ui.md Q-UI-1879): the name and
 * the version its package.json declares, only to address the upload at the tarball's path, `<name>/-/<basename>-<version>.tgz`. The
 * server reads the tarball again and checks everything; nothing here refuses a file.
 */

/** The name and the version a tarball's package.json declares, cleaned as npm cleans them. */
export interface NpmTarballManifest {
  readonly name: string;
  readonly version: string;
}

/** The largest package.json the screen reads: the server's own limit refuses a larger one with its reason. */
const MAX_MANIFEST_BYTES = 1 << 20;
const BLOCK = 512;
/** The bytes of the file read at a time. */
const SLICE = 64 * 1024;

/**
 * Reads the package.json of a `.tgz` as npm pack writes one: a gzip stream of a tar archive whose entries share one first path
 * component, `package/` by custom. `null` when the file is no such archive, has no package.json at the top of that component, or its
 * name or version is no string: the upload then goes to a path the server corrects or refuses with the reason.
 */
export async function readNpmManifest(file: Blob): Promise<NpmTarballManifest | null> {
  if (typeof DecompressionStream === 'undefined') return null;
  const gunzip = new DecompressionStream('gzip');
  const writer = gunzip.writable.getWriter();
  const reader = gunzip.readable.getReader();
  // The file goes in by slices as the reader takes the bytes out: the rest of the archive is never read once package.json is.
  void (async () => {
    for (let at = 0; at < file.size; at += SLICE) {
      await writer.write(new Uint8Array(await file.slice(at, at + SLICE).arrayBuffer()));
    }
    await writer.close();
  })().catch(() => undefined);
  const walk = new TarWalk();
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return null;
      const out = walk.push(value);
      if (out === 'end') return null;
      if (out) return manifestOf(out);
    }
  } catch {
    return null;
  } finally {
    reader.cancel().catch(() => undefined);
  }
}

/** The path of a version's tarball in an npm repository (PKG-NPM-018): `@acme/ui` 1.3.0 is `@acme/ui/-/ui-1.3.0.tgz`. */
export function npmTarballPath(name: string, version: string): string {
  return `${name}/-/${name.split('/').pop()}-${version}.tgz`;
}

/** The name and the version of a tarball's path, `null` for a path of another shape. */
export function npmTarballOf(path: string): NpmTarballManifest | null {
  const at = path.indexOf('/-/');
  if (at <= 0 || !path.endsWith('.tgz')) return null;
  const name = path.slice(0, at);
  const prefix = `${name.split('/').pop()}-`;
  const file = path.slice(at + 3, -'.tgz'.length);
  if (!file.startsWith(prefix) || file.length === prefix.length) return null;
  return { name, version: file.slice(prefix.length) };
}

function manifestOf(bytes: Uint8Array): NpmTarballManifest | null {
  let doc: unknown;
  try {
    doc = JSON.parse(new TextDecoder().decode(bytes));
  } catch {
    return null;
  }
  if (!doc || typeof doc !== 'object') return null;
  const { name, version } = doc as { name?: unknown; version?: unknown };
  if (typeof name !== 'string' || typeof version !== 'string') return null;
  // npm's own cleaning (normalize-package-data, semver's clean): the name trimmed, the version without spaces and a leading `v` or `=`.
  return { name: name.trim(), version: version.trim().replace(/^[=v\s]+/, '') };
}

/**
 * A tar archive read as its bytes arrive: each header, the entries it skips, and the bytes of the regular file `<first>/package.json`.
 * `push` answers those bytes once they are whole, `end` at the archive's end, and `undefined` while it needs more.
 */
class TarWalk {
  private pending: Uint8Array = new Uint8Array(0);
  private skip = 0;
  private collect = -1;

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
      if ((type === 0x30 || type === 0) && path.includes('/') && inside === 'package.json') {
        if (size > MAX_MANIFEST_BYTES) return 'end';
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
