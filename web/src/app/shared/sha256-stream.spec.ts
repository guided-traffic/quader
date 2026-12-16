import { describe, expect, it } from 'vitest';
import { Sha256, sha256Of } from './sha256-stream';

/** WebCrypto's digest of the same bytes, the reference. */
async function reference(bytes: Uint8Array<ArrayBuffer>): Promise<Uint8Array> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
}

/** Bytes that are not periodic in 64, so a block boundary in the wrong place changes the digest. */
function bytes(n: number): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(n);
  for (let i = 0; i < n; i++) out[i] = (i * 31 + (i >> 8)) & 0xff;
  return out;
}

describe('A file is hashed in slices, whatever its size (R-HF-037, R-UI-012)', () => {
  it.each([
    ['0 bytes', 0],
    ['1 byte', 1],
    ['55 bytes, the most one block pads', 55],
    ['56 bytes, the padding takes a second block', 56],
    ['64 KiB', 64 * 1024],
  ])('R-HF-037 the digest of %s equals WebCrypto', async (_, n) => {
    const data = bytes(n);
    expect(await sha256Of(new Blob([data]))).toEqual(await reference(data));
  });

  it('R-HF-037 a blob read in three slices, none at a block boundary, has the digest of the whole', async () => {
    const data = bytes(250);
    const seen: number[] = [];
    const digest = await sha256Of(new Blob([data]), { sliceBytes: 100, onProgress: (n) => seen.push(n) });
    expect(digest).toEqual(await reference(data));
    expect(seen).toEqual([100, 200, 250]);
  });

  it('R-HF-037 pieces of any length give the digest of the whole', async () => {
    const data = bytes(1000);
    const hash = new Sha256();
    for (const [from, to] of [[0, 1], [1, 63], [63, 64], [64, 200], [200, 1000]] as const) hash.update(data.subarray(from, to));
    expect(hash.digest()).toEqual(await reference(data));
  });

  it('R-HF-037 a cancelled hash stops with an AbortError', async () => {
    const abort = new AbortController();
    abort.abort();
    await expect(sha256Of(new Blob([bytes(10)]), { signal: abort.signal })).rejects.toMatchObject({ name: 'AbortError' });
  });
});
