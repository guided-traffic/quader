import { PictureTools } from './picture-file';

/** What the fake encoder makes of a picture: the bytes of its file by its type, its pixels and its quality. */
export type FakeBytes = (type: string, pixels: number, quality?: number) => number;

/** The tools of a browser without one: a file is a picture of `size`, and an encoded one has as many bytes as `bytes` says. */
export function fakeTools(
  size: { readonly width: number; readonly height: number } | null,
  options: { readonly opaque?: boolean; readonly bytes?: FakeBytes } = {},
): PictureTools {
  return {
    decode: async () => (size ? ({ ...size, close: () => undefined } as ImageBitmap) : null),
    draw: (_image, { width, height }) => Object.assign(document.createElement('canvas'), { width, height }),
    opaque: () => options.opaque ?? true,
    encode: async (canvas, type, quality) => new Blob([new Uint8Array(options.bytes?.(type, canvas.width * canvas.height, quality) ?? 8)], { type }),
  };
}

/** A chosen file of the given type; `size` stands for bytes the test does not make. */
export function pictureFile(type = 'image/png', size = 8): File {
  const file = new File([new Uint8Array(8)], 'picture', { type });
  Object.defineProperty(file, 'size', { value: size });
  return file;
}
