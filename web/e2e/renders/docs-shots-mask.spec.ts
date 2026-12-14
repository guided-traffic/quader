import { expect, test } from './fixture-page';
import { maskAria } from './docs-shots';

/**
 * The masks of a docs shot's fingerprint (docs-shots.ts maskAria, R-UI-276) on snapshot texts: no stack, no browser page, milliseconds.
 * Run once, in Chromium: the masks are no engine's.
 */

test.beforeEach(({ browserName }) => {
  test.skip(browserName !== 'chromium', 'the masks are the same in every engine');
});

test('R-UI-276 a bare digest is masked, a number of twelve digits or more is not', () => {
  const snapshot = [
    '- textbox "Largest file in bytes": "161061273600"',
    '- code: 3f6a1c9e0b2d4e5f8a7c6b5d',
    '- /url: /api/v1/signatures/objects/0123456789ab',
    '- code: 0123456789AB',
    '- text: 1234567890123456',
  ].join('\n');
  expect(maskAria(snapshot)).toBe(
    [
      '- textbox "Largest file in bytes": "161061273600"',
      '- code: <digest>',
      '- /url: /api/v1/signatures/objects/<digest>',
      '- code: <digest>',
      '- text: 1234567890123456',
      '',
    ].join('\n'),
  );
});

test('R-UI-276 a hex word shorter than twelve and a word with a letter beyond f stay', () => {
  expect(maskAria('- text: abcdef01234 abcdef0123456g')).toBe('- text: abcdef01234 abcdef0123456g\n');
});

test('R-UI-276 with numbers masked, every size unit is one unit, the SI kilobyte included', () => {
  expect(maskAria('- row "From the cache per hour 12.4 kB of 3 MB 980 B of 2 GiB"', { maskNumbers: true })).toBe(
    '- row "From the cache per hour <n> <unit> of <n> <unit> <n> <unit> of <n> <unit>"\n',
  );
});
