/**
 * A zip of the given entries for the tests of what the screen reads of an archive (formats/composer.md R-COMPOSER-009): each entry stored,
 * or deflated with the browser's own `CompressionStream`, its CRC left 0, which no reader of the screen checks. Bytes, not a file of disk.
 */
export async function zipOf(entries: readonly { readonly name: string; readonly text: string; readonly deflate?: boolean }[]): Promise<Blob> {
  const parts: Uint8Array[] = [];
  const central: Uint8Array[] = [];
  let offset = 0;
  for (const e of entries) {
    const name = new TextEncoder().encode(e.name);
    const plain = new TextEncoder().encode(e.text);
    const data = e.deflate ? await deflate(plain) : plain;
    const method = e.deflate ? 8 : 0;
    const local = header(30, [
      [0, 0x04034b50, 4], [4, 20, 2], [8, method, 2], [18, data.length, 4], [22, plain.length, 4], [26, name.length, 2],
    ]);
    central.push(concat(header(46, [
      [0, 0x02014b50, 4], [4, 20, 2], [6, 20, 2], [10, method, 2], [20, data.length, 4], [24, plain.length, 4], [28, name.length, 2], [42, offset, 4],
    ]), name));
    parts.push(local, name, data);
    offset += local.length + name.length + data.length;
  }
  const dir = concat(...central);
  const end = header(22, [[0, 0x06054b50, 4], [8, entries.length, 2], [10, entries.length, 2], [12, dir.length, 4], [16, offset, 4]]);
  return new Blob([...parts, dir, end].map((p) => p.slice().buffer));
}

function header(size: number, fields: readonly (readonly [number, number, 2 | 4])[]): Uint8Array {
  const b = new Uint8Array(size);
  const v = new DataView(b.buffer);
  for (const [at, value, width] of fields) {
    if (width === 2) v.setUint16(at, value, true);
    else v.setUint32(at, value, true);
  }
  return b;
}

function concat(...parts: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

async function deflate(plain: Uint8Array): Promise<Uint8Array> {
  const stream = new Response(plain.slice().buffer).body!.pipeThrough(new CompressionStream('deflate-raw'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}
