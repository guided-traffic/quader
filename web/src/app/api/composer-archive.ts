/*
 * What the screen reads of a Composer archive before it sends it (formats/composer.md R-COMPOSER-009, R-COMPOSER-025): the name and the
 * version its composer.json declares, only to address the upload at `<name>/<version>.zip` and to ask for the version where the archive
 * names none. The server reads the archive again and checks everything; nothing here refuses a file.
 */

/** The name and the version a Composer archive's composer.json declares; `version` is null where it names none. */
export interface ComposerManifest {
  readonly name: string;
  readonly version: string | null;
}

/** The largest composer.json the screen reads: the server's own bound refuses a larger one with its reason. */
const MAX_MANIFEST_BYTES = 1 << 20;
/** The end of central directory record: its fixed part, and the comment after it that may push it back from the file's end. */
const EOCD = 22;
const MAX_COMMENT = 0xffff;
const CENTRAL = 46;
const LOCAL = 30;

/**
 * Reads the composer.json of a zip as Composer finds it (R-COMPOSER-010): the one at the archive's root, else the one in its only
 * top-level folder, the folders macOS adds left out. `null` when the file is no zip the screen reads (ZIP64, an entry compressed other
 * than stored or deflated, a browser without `DecompressionStream`), has no such composer.json, or its `name` is no string.
 */
export async function readComposerManifest(file: Blob): Promise<ComposerManifest | null> {
  try {
    const entry = await locate(file);
    if (!entry) return null;
    const bytes = await entryBytes(file, entry);
    return bytes ? manifestOf(bytes) : null;
  } catch {
    return null;
  }
}

/** An entry of the central directory: its name, how it is stored and where its local header is. */
interface Entry {
  readonly name: string;
  readonly method: number;
  readonly compressed: number;
  readonly size: number;
  readonly offset: number;
}

const u16 = (b: Uint8Array, at: number): number => (b[at] ?? 0) | ((b[at + 1] ?? 0) << 8);
const u32 = (b: Uint8Array, at: number): number => (u16(b, at) | (u16(b, at + 2) << 16)) >>> 0;

async function slice(file: Blob, from: number, to: number): Promise<Uint8Array> {
  return new Uint8Array(await file.slice(from, to).arrayBuffer());
}

/** The central directory's entry of the composer.json Composer reads, or null. */
async function locate(file: Blob): Promise<Entry | null> {
  const from = Math.max(0, file.size - EOCD - MAX_COMMENT);
  const tail = await slice(file, from, file.size);
  let end = -1;
  for (let i = tail.length - EOCD; i >= 0; i--) {
    if (u32(tail, i) === 0x06054b50) {
      end = i;
      break;
    }
  }
  if (end < 0) return null;
  const count = u16(tail, end + 10);
  const length = u32(tail, end + 12);
  const start = u32(tail, end + 16);
  if (start === 0xffffffff || length === 0xffffffff || start + length > file.size) return null;
  const dir = await slice(file, start, start + length);
  const entries: Entry[] = [];
  for (let at = 0, n = 0; n < count && at + CENTRAL <= dir.length; n++) {
    if (u32(dir, at) !== 0x02014b50) return null;
    const nameLength = u16(dir, at + 28);
    const name = new TextDecoder().decode(dir.subarray(at + CENTRAL, at + CENTRAL + nameLength));
    entries.push({ name, method: u16(dir, at + 10), compressed: u32(dir, at + 20), size: u32(dir, at + 24), offset: u32(dir, at + 42) });
    at += CENTRAL + nameLength + u16(dir, at + 30) + u16(dir, at + 32);
  }
  return pick(entries);
}

/** Composer's choice: composer.json at the root, else in the only top-level folder, `__MACOSX` and dot files left out. */
export function pick<T extends { readonly name: string }>(entries: readonly T[]): T | null {
  const root = entries.find((e) => e.name === 'composer.json');
  if (root) return root;
  const tops = new Set(
    entries.map((e) => e.name.split('/')[0] ?? '').filter((top) => top !== '' && top !== '__MACOSX' && !top.startsWith('.')),
  );
  if (tops.size !== 1) return null;
  const [top] = tops;
  return entries.find((e) => e.name === `${top}/composer.json`) ?? null;
}

/** The entry's bytes, stored or deflated, at most MAX_MANIFEST_BYTES. */
async function entryBytes(file: Blob, e: Entry): Promise<Uint8Array | null> {
  if (e.size > MAX_MANIFEST_BYTES || e.compressed > MAX_MANIFEST_BYTES) return null;
  const head = await slice(file, e.offset, e.offset + LOCAL);
  if (u32(head, 0) !== 0x04034b50) return null;
  const data = e.offset + LOCAL + u16(head, 26) + u16(head, 28);
  const raw = await slice(file, data, data + e.compressed);
  if (e.method === 0) return raw;
  if (e.method !== 8 || typeof DecompressionStream === 'undefined') return null;
  const out = new Response(raw.slice().buffer).body!.pipeThrough(new DecompressionStream('deflate-raw'));
  const bytes = new Uint8Array(await new Response(out).arrayBuffer());
  return bytes.length > MAX_MANIFEST_BYTES ? null : bytes;
}

function manifestOf(bytes: Uint8Array): ComposerManifest | null {
  let doc: unknown;
  try {
    doc = JSON.parse(new TextDecoder().decode(bytes));
  } catch {
    return null;
  }
  if (!doc || typeof doc !== 'object') return null;
  const { name, version } = doc as { name?: unknown; version?: unknown };
  if (typeof name !== 'string' || name.trim() === '') return null;
  const v = typeof version === 'string' ? version.trim() : '';
  // Composer reads a package's name in lower case (R-COMPOSER-003); the path's version is the one as written, which the server normalizes.
  return { name: name.trim().toLowerCase(), version: v === '' ? null : v };
}

/** The path of a version's archive in a Composer repository (R-COMPOSER-009): `acme/billing` 1.3.0 is `acme/billing/1.3.0.zip`. */
export function composerArchivePath(name: string, version: string): string {
  return `${name}/${version}.zip`;
}

/** The name and the version of an archive's path, `null` for a path of another shape. */
export function composerArchiveOf(path: string): { readonly name: string; readonly version: string } | null {
  const m = /^([^/]+\/[^/]+)\/([^/]+)\.zip$/.exec(path);
  return m ? { name: m[1]!, version: m[2]! } : null;
}
