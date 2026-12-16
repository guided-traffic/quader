/*
 * The SHA-256 of a file of any size, read in slices (FIPS 180-4). WebCrypto's digest takes the whole input at once, so a model file of
 * many gigabytes would have to be held in memory; this one holds a slice of 64 MiB at a time and yields to the browser every few MiB,
 * so a dialog's progress and its Cancel stay live while it runs. Its digest equals `crypto.subtle.digest('SHA-256', …)` (the unit test).
 */

/** The bytes read from the file at a time. */
export const SLICE_BYTES = 64 * 1024 * 1024;
/** The bytes hashed between two yields to the browser: about 17 ms of work at the 250 MB/s measured in Node 26 on an M-series laptop. */
const STEP_BYTES = 4 * 1024 * 1024;

export interface HashOptions {
  /** The slice read at a time; a test sets a few bytes. */
  readonly sliceBytes?: number;
  /** Stops the hash between two steps with the signal's reason, an `AbortError` by default. */
  readonly signal?: AbortSignal;
  /** The bytes hashed so far, after each step. */
  readonly onProgress?: (hashed: number) => void;
}

/** The SHA-256 of the blob, 32 bytes. */
export async function sha256Of(blob: Blob, options: HashOptions = {}): Promise<Uint8Array> {
  const slice = Math.max(options.sliceBytes ?? SLICE_BYTES, 1);
  const hash = new Sha256();
  for (let at = 0; at < blob.size; at += slice) {
    options.signal?.throwIfAborted();
    const bytes = new Uint8Array(await bytesOf(blob.slice(at, at + slice)));
    for (let i = 0; i < bytes.length; i += STEP_BYTES) {
      hash.update(bytes.subarray(i, i + STEP_BYTES));
      options.onProgress?.(at + Math.min(i + STEP_BYTES, bytes.length));
      await yieldToBrowser();
      options.signal?.throwIfAborted();
    }
  }
  return hash.digest();
}

/** The bytes of a blob, by `FileReader` where a browser's `Blob` has no `arrayBuffer`. */
export function bytesOf(blob: Blob): Promise<ArrayBuffer> {
  if (typeof blob.arrayBuffer === 'function') return blob.arrayBuffer();
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as ArrayBuffer);
    reader.onerror = () => reject(reader.error);
    reader.readAsArrayBuffer(blob);
  });
}

/** Lets the browser paint and handle input: a message posts a task without the 4 ms a nested timeout is held to. */
function yieldToBrowser(): Promise<void> {
  if (typeof MessageChannel !== 'function') return new Promise((resolve) => setTimeout(resolve, 0));
  return new Promise((resolve) => {
    const channel = new MessageChannel();
    channel.port1.onmessage = () => {
      channel.port1.close();
      resolve();
    };
    channel.port2.postMessage(null);
  });
}

// prettier-ignore
const K = new Int32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
]);

/**
 * SHA-256 over bytes given in any number of pieces (FIPS 180-4 section 6.2). The words are held as signed 32-bit integers, which the engine
 * keeps unboxed (a third faster than unsigned ones above 2^31), and the rotations are written out in the rounds.
 */
export class Sha256 {
  private readonly state = new Int32Array([0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19]);
  private readonly w = new Int32Array(64);
  private readonly block = new Uint8Array(64);
  private filled = 0;
  private length = 0;

  update(data: Uint8Array): void {
    this.length += data.length;
    let i = 0;
    if (this.filled > 0) {
      i = Math.min(64 - this.filled, data.length);
      this.block.set(data.subarray(0, i), this.filled);
      this.filled += i;
      if (this.filled < 64) return;
      this.compress(this.block, 0);
      this.filled = 0;
    }
    for (; i + 64 <= data.length; i += 64) this.compress(data, i);
    if (i < data.length) {
      this.block.set(data.subarray(i));
      this.filled = data.length - i;
    }
  }

  /** The digest; the hash takes no more bytes after it. */
  digest(): Uint8Array {
    // The padding: 0x80, zeros to 56 bytes of a block, the length in bits as 64 bits big-endian.
    const length = this.length;
    const pad = new Uint8Array((this.filled < 56 ? 64 : 128) - this.filled);
    pad[0] = 0x80;
    const view = new DataView(pad.buffer);
    view.setUint32(pad.length - 8, Math.floor(length / 0x20000000));
    view.setUint32(pad.length - 4, (length % 0x20000000) * 8);
    this.update(pad);
    const out = new Uint8Array(32);
    const result = new DataView(out.buffer);
    for (let i = 0; i < 8; i++) result.setUint32(i * 4, this.state[i]!);
    return out;
  }

  private compress(p: Uint8Array, off: number): void {
    const w = this.w;
    const s = this.state;
    let a = s[0]!;
    let b = s[1]!;
    let c = s[2]!;
    let d = s[3]!;
    let e = s[4]!;
    let f = s[5]!;
    let g = s[6]!;
    let h = s[7]!;
    for (let t = 0; t < 64; t++) {
      let wt: number;
      if (t < 16) {
        const j = off + t * 4;
        wt = (p[j]! << 24) | (p[j + 1]! << 16) | (p[j + 2]! << 8) | p[j + 3]!;
      } else {
        const x = w[t - 15]!;
        const y = w[t - 2]!;
        wt = (w[t - 16]! + (((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3)) + w[t - 7]! + (((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10))) | 0;
      }
      w[t] = wt;
      const t1 = (h + (((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7))) + ((e & f) ^ (~e & g)) + K[t]! + wt) | 0;
      const t2 = ((((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10))) + ((a & b) ^ (a & c) ^ (b & c))) | 0;
      h = g;
      g = f;
      f = e;
      e = (d + t1) | 0;
      d = c;
      c = b;
      b = a;
      a = (t1 + t2) | 0;
    }
    s[0] = s[0]! + a;
    s[1] = s[1]! + b;
    s[2] = s[2]! + c;
    s[3] = s[3]! + d;
    s[4] = s[4]! + e;
    s[5] = s[5]! + f;
    s[6] = s[6]! + g;
    s[7] = s[7]! + h;
  }
}
