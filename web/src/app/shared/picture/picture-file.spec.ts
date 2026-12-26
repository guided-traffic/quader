import { ApiError } from '../../api/problem';
import { problem } from '../../api/testing/access-fakes';
import { ChosenPicture, PICTURE_MAX_BYTES, PICTURE_MAX_FILE_BYTES, PICTURE_MAX_PIXELS, choosePicture, reducedSize } from './picture-file';
import { fileRefusalText, pictureErrorText } from './picture-messages';
import { fakeTools, pictureFile } from './testing';

const PHOTO = { width: 4000, height: 3000 };
const MIB = 1_048_576;

describe('A chosen picture', () => {
  it.each([
    ['an empty file', pictureFile('image/png', 0), PHOTO, 'The file is empty.'],
    ['a type the server does not take', pictureFile('image/gif'), PHOTO, 'Only PNG, JPEG and WebP images are accepted.'],
    ['a file over 20 MiB', pictureFile('image/jpeg', PICTURE_MAX_FILE_BYTES + 1), PHOTO, 'The file is larger than 20\u00a0MiB.'],
    ['a side under 32 pixels', pictureFile(), { width: 31, height: 400 }, 'The image must be at least 32 by 32\u00a0pixels.'],
    ['a strip whose short side is lost when it is reduced', pictureFile(), { width: 40_000, height: 33 }, 'at least 32 by 32\u00a0pixels.'],
    ['a file the browser cannot read', pictureFile(), null, 'The file could not be read as an image.'],
  ])('R-UI-051 %s is refused in the browser', async (_name, file, size, sentence) => {
    const made = await choosePicture(file, fakeTools(size));
    expect(typeof made === 'string' ? fileRefusalText(made) : made).toContain(sentence);
  });

  it('R-UI-051 the limits themselves are accepted', async () => {
    const made = (await choosePicture(pictureFile('image/webp', PICTURE_MAX_FILE_BYTES), fakeTools({ width: 32, height: 32 }))) as ChosenPicture;
    expect([made.canvas.width, made.canvas.height]).toEqual([32, 32]);
  });

  it('R-UI-051 a picture is reduced by its area, so a panorama keeps its detail', () => {
    expect(reducedSize(PHOTO, PICTURE_MAX_PIXELS)).toEqual({ width: 1182, height: 886 });
    expect(reducedSize({ width: 8000, height: 1000 }, PICTURE_MAX_PIXELS)).toEqual({ width: 2896, height: 362 });
    expect(reducedSize({ width: 640, height: 480 }, PICTURE_MAX_PIXELS)).toEqual({ width: 640, height: 480 });
  });

  // The bytes a picture's file would have, by type, pixels and quality; what is sent: its type, its quality's place and its area.
  it.each([
    ['a PNG that fits stays a PNG', 'image/png', true, () => MIB, ['image/png', 1]],
    ['a JPEG is sent as a JPEG', 'image/jpeg', true, () => 8, ['image/jpeg', 1]],
    ['an opaque PNG too large as one becomes a JPEG', 'image/png', true, (t: string) => (t === 'image/png' ? 2 * MIB : 8), ['image/jpeg', 1]],
    ['a JPEG steps down to quality 0.7', 'image/jpeg', true, (_: string, __: number, q = 1) => (q > 0.7 ? 2 * MIB : 8), ['image/jpeg', 1]],
    ['then it loses area', 'image/jpeg', true, (_: string, px: number) => (px > 0.6 * MIB ? 2 * MIB : 8), ['image/jpeg', 0.49]],
    ['a transparent picture stays a PNG and loses area', 'image/webp', false, (_: string, px: number) => (px > 0.8 * MIB ? 2 * MIB : 8), ['image/png', 0.7]],
  ] as const)('R-UI-051 %s', async (_name, type, opaque, bytes, [sentType, area]) => {
    const made = (await choosePicture(pictureFile(type), fakeTools(PHOTO, { opaque, bytes }))) as ChosenPicture;
    expect(made.file.type).toBe(sentType);
    expect(made.file.size).toBeLessThanOrEqual(PICTURE_MAX_BYTES);
    expect((made.canvas.width * made.canvas.height) / PICTURE_MAX_PIXELS).toBeCloseTo(area, 2);
  });

  it.each([
    [problem(415, 'unsupported_media_type'), 'Only PNG, JPEG and WebP images are accepted.'],
    [problem(413, 'payload_too_large'), 'The image is larger than 1\u00a0MiB.'],
    [problem(400, 'malformed_request'), 'The file is empty.'],
    [refusedImage('animated_image'), 'Animated images are not accepted.'],
    [refusedImage('image_dimensions'), 'at most 1,048,576\u00a0pixels in all'],
    [refusedImage('image_damaged'), 'could not be read as an image'],
    [refusedImage('image_complex'), 'takes too long to process'],
    [problem(503, 'server_busy'), 'The server is too busy to process the image right now.'],
    [problem(412, 'precondition_failed'), 'The picture has been changed meanwhile.'],
  ])('R-UI-051 the server\'s refusal %# has a sentence', (error, sentence) => {
    expect(pictureErrorText(error)).toContain(sentence);
  });

  it('R-UI-051 every other answer keeps the general notice', () => {
    expect(pictureErrorText(problem(403, 'forbidden'))).toBeNull();
    expect(pictureErrorText(problem(422, 'validation_failed'))).toBeNull();
  });
});

function refusedImage(reason: string): ApiError {
  return problem(422, 'validation_failed', { errors: [{ pointer: '', code: 'invalid_value', reason }] });
}
