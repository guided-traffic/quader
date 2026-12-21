/*
 * One entry of a zip the screen reads before it sends the zip (formats/composer.md R-COMPOSER-025, formats/cran.md R-CRAN-013): the
 * central directory read from the file's end, the entry the caller chooses, its bytes stored or deflated. The server reads the archive
 * again and checks everything; nothing here refuses a file.
 */

/** An entry of the central directory: its name, how it is stored and where its local header is. */
export interface ZipEntry {
  readonly name: string;
  readonly method: number;
  readonly compressed: number;
  readonly size: number;
  readonly offset: number;
}

/** The end of central directory record: its fixed part, and the comment after it that may push it back from the file's end. */
const EOCD = 22;
const MAX_COMMENT = 0xffff;
const CENTRAL = 46;
const LOCAL = 30;

/**
 * The bytes of the entry `choose` picks of a zip's entries, at most `max` bytes. `null` when the file is no zip the screen reads (ZIP64,
 * an entry compressed other than stored or deflated, a browser without `DecompressionStream`), `choose` picks none, or the entry is larger.
 */
export async function readZipEntry(file: Blob, choose: (entries: readonly ZipEntry[]) => ZipEntry | null, max: number): Promise<Uint8Array | null> {
  try {
    const entries = await centralDirectory(file);
    const entry = entries ? choose(entries) : null;
    return entry ? await entryBytes(file, entry, max) : null;
  } catch {
    return null;
  }
}

const u16 = (b: Uint8Array, at: number): number => (b[at] ?? 0) | ((b[at + 1] ?? 0) << 8);
const u32 = (b: Uint8Array, at: number): number => (u16(b, at) | (u16(b, at + 2) << 16)) >>> 0;

async function slice(file: Blob, from: number, to: number): Promise<Uint8Array> {
  return new Uint8Array(await file.slice(from, to).arrayBuffer());
}

/** The entries of the central directory, or null for a file that is no zip the screen reads. */
async function centralDirectory(file: Blob): Promise<ZipEntry[] | null> {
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
  const entries: ZipEntry[] = [];
  for (let at = 0, n = 0; n < count && at + CENTRAL <= dir.length; n++) {
    if (u32(dir, at) !== 0x02014b50) return null;
    const nameLength = u16(dir, at + 28);
    const name = new TextDecoder().decode(dir.subarray(at + CENTRAL, at + CENTRAL + nameLength));
    entries.push({ name, method: u16(dir, at + 10), compressed: u32(dir, at + 20), size: u32(dir, at + 24), offset: u32(dir, at + 42) });
    at += CENTRAL + nameLength + u16(dir, at + 30) + u16(dir, at + 32);
  }
  return entries;
}

/** The entry's bytes, stored or deflated, at most max. */
async function entryBytes(file: Blob, e: ZipEntry, max: number): Promise<Uint8Array | null> {
  if (e.size > max || e.compressed > max) return null;
  const head = await slice(file, e.offset, e.offset + LOCAL);
  if (u32(head, 0) !== 0x04034b50) return null;
  const data = e.offset + LOCAL + u16(head, 26) + u16(head, 28);
  const raw = await slice(file, data, data + e.compressed);
  if (e.method === 0) return raw;
  if (e.method !== 8 || typeof DecompressionStream === 'undefined') return null;
  const out = new Response(raw.slice().buffer).body!.pipeThrough(new DecompressionStream('deflate-raw'));
  const bytes = new Uint8Array(await new Response(out).arrayBuffer());
  return bytes.length > max ? null : bytes;
}
