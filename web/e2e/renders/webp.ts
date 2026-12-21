import { createRequire } from 'node:module';

/**
 * The encoder of the documentation's pictures (Q-UI-2548): the pinned Chromium's lossless WebP barely compresses, so the capture's
 * pixels are encoded again, losslessly, by the libwebp that Playwright carries as WebAssembly. No tool to install, and the same pixels
 * give the same bytes on every platform. Playwright lists the function in no documentation; docs-shots-mask.spec.ts holds it.
 */
interface Pixels {
  readonly data: Buffer;
  readonly width: number;
  readonly height: number;
}
interface WebpCodec {
  decodeWebp(file: Buffer): Pixels;
  encodeWebp(image: Pixels, options: { lossless: true }): Buffer;
  isLosslessWebp(file: Buffer): boolean;
}

/** The codec of the pinned Playwright. */
export function webpCodec(): WebpCodec {
  // Required at run time, not imported: the bundle has no types, and the render selection, which bundles docs-shots.ts to read its
  // list (web/scripts/render-selection.mjs), must not follow it into Playwright's server.
  return (createRequire(__filename)('playwright-core/lib/coreBundle') as { utils: WebpCodec }).utils;
}

/** A lossless WebP capture (`page.screenshot({ type: 'webp' })`) with the same pixels in about half the bytes. */
export function recompress(capture: Buffer): Buffer {
  const codec = webpCodec();
  if (!codec.isLosslessWebp(capture)) throw new Error('the capture is no lossless WebP');
  return codec.encodeWebp(codec.decodeWebp(capture), { lossless: true });
}
