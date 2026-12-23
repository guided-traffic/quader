import { InjectionToken } from '@angular/core';
import { MIN_SIDE, Size } from './crop';

/** What a person may choose (R-UI-051): the three formats the server decodes, in a file of a photo's size. */
export const PICTURE_TYPES: readonly string[] = ['image/png', 'image/jpeg', 'image/webp'];
export const PICTURE_MAX_FILE_BYTES = 20 * 1_048_576;
/** What the server takes (R-API-055); the browser reduces a chosen picture to it. */
export const PICTURE_MAX_BYTES = 1_048_576;
export const PICTURE_MAX_PIXELS = 1_048_576;

/** Why a chosen file is no picture for Quader; found in the browser, before anything is sent. */
export type FileRefusal = 'empty' | 'type' | 'too-large' | 'too-small' | 'unreadable';

/** A chosen picture, reduced: what the editor shows, and the same pixels as the file that is sent. */
export interface ChosenPicture {
  readonly canvas: HTMLCanvasElement;
  readonly file: Blob;
}

/** What only a browser can do with a picture, apart from the decisions of `choosePicture` (jsdom has neither a decoder nor a canvas). */
export interface PictureTools {
  /** The decoded picture, turned as its EXIF orientation says; null when the browser cannot read it. */
  decode(file: Blob): Promise<ImageBitmap | null>;
  draw(image: ImageBitmap, size: Size): HTMLCanvasElement;
  opaque(canvas: HTMLCanvasElement): boolean;
  encode(canvas: HTMLCanvasElement, type: string, quality?: number): Promise<Blob | null>;
}

const JPEG_QUALITIES = [0.9, 0.8, 0.7] as const;
/** The area of each further try, as a share of the one before. */
const NEXT_AREA = 0.7;

/** The largest size of at most `pixels` pixels with the picture's proportions. */
export function reducedSize(size: Size, pixels: number): Size {
  const scale = Math.min(1, Math.sqrt(pixels / (size.width * size.height)));
  return { width: Math.floor(size.width * scale), height: Math.floor(size.height * scale) };
}

function isTooSmall(size: Size): boolean {
  return Math.min(size.width, size.height) < MIN_SIDE;
}

/**
 * Checks a chosen file and reduces it to what the server takes (R-UI-051, R-API-055). A PNG or a WebP stays a PNG while that fits; an
 * opaque picture becomes a JPEG otherwise; what is transparent, or too large even so, loses area until it fits. The picture is encoded
 * from the canvas, so nothing else the file held (a place, a camera, a comment) leaves the browser.
 */
export async function choosePicture(chosen: File, tools: PictureTools): Promise<ChosenPicture | FileRefusal> {
  if (chosen.size === 0) return 'empty';
  if (!PICTURE_TYPES.includes(chosen.type)) return 'type';
  if (chosen.size > PICTURE_MAX_FILE_BYTES) return 'too-large';
  const image = await tools.decode(chosen);
  if (image === null) return 'unreadable';
  try {
    let size = reducedSize(image, PICTURE_MAX_PIXELS);
    // Asked of the reduced size: a strip so long that its short side is lost has no square to show either.
    if (isTooSmall(size)) return 'too-small';
    let canvas = tools.draw(image, size);
    const photo = chosen.type === 'image/jpeg';
    const opaque = photo || tools.opaque(canvas);
    const tries: readonly (readonly [string, number?])[] = [
      ...(photo ? [] : [['image/png'] as const]),
      ...(opaque ? JPEG_QUALITIES.map((q) => ['image/jpeg', q] as const) : []),
    ];
    for (const [type, quality] of tries) {
      const file = await tools.encode(canvas, type, quality);
      if (file === null) return 'unreadable';
      if (file.size <= PICTURE_MAX_BYTES) return { canvas, file };
    }
    const [type, quality] = opaque ? (['image/jpeg', JPEG_QUALITIES[2]] as const) : (['image/png'] as const);
    for (;;) {
      size = reducedSize(image, size.width * size.height * NEXT_AREA);
      if (isTooSmall(size)) return 'too-small';
      canvas = tools.draw(image, size);
      const file = await tools.encode(canvas, type, quality);
      if (file === null) return 'unreadable';
      if (file.size <= PICTURE_MAX_BYTES) return { canvas, file };
    }
  } finally {
    image.close();
  }
}

/** The whole picture the server keeps, as the editor shows it; null when the browser cannot read it. */
export async function openPicture(stored: Blob, tools: PictureTools): Promise<HTMLCanvasElement | null> {
  const image = await tools.decode(stored);
  if (image === null) return null;
  try {
    return tools.draw(image, { width: image.width, height: image.height });
  } finally {
    image.close();
  }
}

function drawn(image: CanvasImageSource, { width, height }: Size): HTMLCanvasElement {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (ctx) {
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(image, 0, 0, width, height);
  }
  return canvas;
}

const browserTools: PictureTools = {
  decode: (file) => createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => null),
  draw(image, size) {
    // A photo is reduced over twice the size: in one step a browser that looks at few neighbours of a pixel makes fine lines flicker.
    const twice = { width: size.width * 2, height: size.height * 2 };
    return drawn(image.width > twice.width ? drawn(image, twice) : image, size);
  },
  opaque(canvas) {
    const data = canvas.getContext('2d')?.getImageData(0, 0, canvas.width, canvas.height).data;
    if (!data) return false;
    for (let i = 3; i < data.length; i += 4) if (data[i] !== 255) return false;
    return true;
  },
  encode: (canvas, type, quality) => new Promise((resolve) => canvas.toBlob(resolve, type, quality)),
};

export const PICTURE_TOOLS = new InjectionToken<PictureTools>('PICTURE_TOOLS', { providedIn: 'root', factory: () => browserTools });
