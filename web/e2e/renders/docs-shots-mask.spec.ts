import { expect, test } from './fixture-page';
import { comparable, maskAria } from './docs-shots';
import { recompress, webpCodec } from './webp';

/**
 * The masks of a docs shot's fingerprint (docs-shots.ts maskAria, R-UI-276) on snapshot texts, and the encoder of its pictures
 * (webp.ts): no stack, milliseconds. Run once, in Chromium: the masks are no engine's, and the pictures are Chromium's.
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

test('R-UI-276 a time is one time in every form a reader can choose, on the day it was taken and on any other', () => {
  // The Bastion's "As of" (time-format.ts, part stamp): "today" and the time on the reader's today (lower case after words, "Heute" after
  // German "Stand:"), the date and the time on another day, so a shot of the same seed read two hours apart or after midnight writes the
  // same snapshot (bastion-package, 2026-12-15).
  const written = [
    'Today 08:49',
    'today 08:49',
    'today 8:49 AM',
    '06.12.2026 21:39',
    '06.12.2026 21:39:22 (Sun.)',
    '2026-12-06 21:39',
    '06/12/2026 21:39',
    '12/06/2026 9:39 PM',
    '12/06/2026 9:39:22 PM',
    'Dec 6, 2026, 9:39 PM',
    'Dec 6, 2026, 9:39:22 PM',
  ];
  for (const at of written) {
    expect(maskAria(`- paragraph:\n  - text: As of\n  - time: ${at}`, { maskNumbers: true }), at).toBe('- paragraph:\n  - text: As of\n  - time: <time>\n');
  }
});

test('R-UI-276 R-VULN-030 with numbers masked, a row with an exploit probability compares as one without', () => {
  const row = (score: string) => `- row "Select DEMO-2026-00091 in image-convert-tools@4.0.1 Critical Needs triage${score} DEMO-2026-00091"`;
  const committed = comparable(maskAria(row(' EPSS 12%'), { maskNumbers: true }), { maskNumbers: true });
  const now = comparable(maskAria(row(''), { maskNumbers: true }), { maskNumbers: true });
  expect(now).toBe(committed);
  expect(comparable(maskAria(row(' EPSS 12%')), {})).toContain('EPSS 12%');
});

test('R-UI-276 R-OPS-003 with numbers masked, a dependency without the time of its check compares as one with it', () => {
  const card = (text: string) => `- heading "Valkey" [level=3]\n- text: ${text}\n- term: Mode`;
  const shot = { maskNumbers: true };
  const committed = comparable(maskAria(card('Connected 0.6 ms'), shot), shot);
  expect(comparable(maskAria(card('Connected'), shot), shot)).toBe(committed);
  expect(comparable(maskAria(card('1 of 1 replica fails'), shot), shot)).not.toBe(committed);
});

test('R-UI-276 with numbers masked, a count compares as one of any length: the snapshot quotes 987 and not 1,013', () => {
  const shot = { maskNumbers: true };
  const row = (count: string) => comparable(maskAria(`- term: Not checked yet\n- definition: ${count}`, shot), shot);
  expect(row('1,013')).toBe(row('"987"'));
  expect(row('none')).not.toBe(row('"987"'));
});

test('R-UI-276 a docs picture is a lossless WebP with the pixels of its capture', async ({ page }) => {
  await page.setContent('<p style="font:16px sans-serif;color:#c2410c">A picture of <b>text</b></p>');
  const capture = await page.screenshot({ type: 'webp', clip: { x: 0, y: 0, width: 240, height: 60 } });
  const picture = recompress(capture);
  // The header internal/manual reads (webpSize): a lossless picture without an extended header.
  expect(picture.toString('latin1', 0, 4) + picture.toString('latin1', 8, 16)).toBe('RIFFWEBPVP8L');
  expect(webpCodec().decodeWebp(picture)).toEqual(webpCodec().decodeWebp(capture));
  expect(picture.length).toBeLessThan(capture.length);
  expect(() => recompress(Buffer.from('no picture'))).toThrow('no lossless WebP');
});
