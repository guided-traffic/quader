import { ApiError } from '../../api/problem';
import { FileRefusal } from './picture-file';

/** The sentence for a file the browser refuses before it sends anything (R-UI-051). */
export function fileRefusalText(refusal: FileRefusal): string {
  if (refusal === 'empty') return $localize`:@@picture.err.empty:The file is empty.`;
  if (refusal === 'type') return $localize`:@@picture.err.type:Only PNG, JPEG and WebP images are accepted.`;
  if (refusal === 'too-large') return $localize`:@@picture.err.file-size:The file is larger than 20\u00a0MiB.`;
  if (refusal === 'too-small') return $localize`:@@picture.err.too-small:The image must be at least 32 by 32\u00a0pixels.`;
  return $localize`:@@picture.err.undecodable:The file could not be read as an image. It may be damaged or cut off.`;
}

/**
 * The sentence for the server's refusal of a picture (R-UI-042, R-UI-051), or null for an answer without one. The server names the
 * reason of a refused image in `errors[0].reason`; the other refusals are told by the problem code.
 */
export function pictureErrorText(error: ApiError): string | null {
  const reason = error.status === 422 ? (error.problem?.errors?.[0]?.reason ?? null) : null;
  return sentence(reason) ?? sentence(error.code);
}

function sentence(code: string | null): string | null {
  switch (code) {
    case 'malformed_request':
      return fileRefusalText('empty');
    case 'unsupported_media_type':
      return fileRefusalText('type');
    case 'payload_too_large':
      return $localize`:@@picture.err.size:The image is larger than 1\u00a0MiB.`;
    case 'animated_image':
      return $localize`:@@picture.err.animated:Animated images are not accepted. Choose an image with a single frame.`;
    case 'image_dimensions':
      return $localize`:@@picture.err.dimensions:The image must be at least 32 by 32\u00a0pixels and at most 1,048,576\u00a0pixels in all.`;
    case 'image_damaged':
      return fileRefusalText('unreadable');
    case 'image_complex':
      return $localize`:@@picture.err.complex:The image takes too long to process. Choose a simpler or smaller image.`;
    case 'server_busy':
      return $localize`:@@picture.err.busy:The server is too busy to process the image right now. Try again in a moment.`;
    case 'precondition_failed':
      return $localize`:@@picture.err.changed:The picture has been changed meanwhile. Close the dialog and open it again.`;
    default:
      return null;
  }
}
