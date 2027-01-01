import controls from '../../../../internal/bidi/controls.json';
import { DIRECTION_MARKS, codePointOf, controlsIn, markedText, partsOf, shownText, withoutDirectionMarks } from './direction-marks';

/** The marks of a text shown as it is stored (storage.md R-STOR-020): the list, the cut and the words. */
describe('R-STOR-020 the bidirectional controls of a text', () => {
  it("are the server's (controls.json of internal/bidi), each with its short name", () => {
    expect([...DIRECTION_MARKS].map(([c, short]) => [codePointOf(c), short])).toEqual(controls.map((c) => [`U+${c.code}`, c.short]));
  });

  it('cut a text into runs and controls in the stored order; a text without one is one run', () => {
    expect(partsOf('abc \u05d0')).toEqual([{ text: 'abc \u05d0', mark: null }]);
    expect(partsOf('')).toEqual([{ text: '', mark: null }]);
    expect(partsOf('a\u202eb\u202c').map((p) => p.mark ?? p.text)).toEqual(['a', 'RLO', 'b', 'PDF']);
    // Joiners reorder nothing and stay in their run.
    expect(partsOf('\u06cc\u200c\u0627')).toHaveLength(1);
    expect(controlsIn('\u0661\u200f/\u0662\u200f/\u200e3')).toEqual(['\u200f', '\u200e']);
    expect(markedText('a\u202eb')).toBe('a[RLO]b');
    expect(withoutDirectionMarks('a\u202eb')).toBe('ab');
  });
});

describe('R-UI-14180 a text as a page shows it', () => {
  it.each(controls.filter((c) => !['ALM', 'LRM', 'RLM'].includes(c.short)).map((c) => [c.short, String.fromCodePoint(parseInt(c.code, 16))]))(
    '%s stands as its sign, also in a text of a right-to-left script',
    (short, control) => {
      expect(shownText(`a${control}b`)).toBe(`a[${short}]b`);
      expect(shownText(`\u05d0${control}\u05d1`)).toBe(`\u05d0[${short}]\u05d1`);
    },
  );

  it.each([
    ['ALM', '\u061c'],
    ['LRM', '\u200e'],
    ['RLM', '\u200f'],
  ])('%s stands as its sign where no letter or digit of a right-to-left script is', (short, mark) => {
    expect(shownText(`12${mark}34${mark}56`)).toBe(`12[${short}]34[${short}]56`);
    // Hebrew, Arabic, a presentation form, Adlam.
    for (const letter of ['\u05d0', '\u0627', '\ufefb', '\u{1e900}']) expect(shownText(`${letter} 12${mark}!`)).toBe(`${letter} 12${mark}!`);
  });

  it('a date in Arabic-Indic or Persian digits keeps its marks', () => {
    for (const date of ['\u0663\u0661\u200f/\u0661\u0662\u200f/\u0662\u0660\u0662\u0666', '\u200e\u2212\u06f1\u06f2']) expect(shownText(date)).toBe(date);
  });

  it('a separator of lines or paragraphs stands as its sign', () => {
    expect(shownText('a\u2028b\u2029c')).toBe('a[LSEP]b[PSEP]c');
  });

  it('what reorders nothing stays: joiners, a zero-width space in a path, an emoji, line ends, plain text', () => {
    for (const s of ['\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645', 'lib/a\u200bb.so', '\u{1f469}\u200d\u{1f4bb}', 'a\n\tb\u00a0c', '\u00e9t\u00e9 <b>', '']) {
      expect(shownText(s)).toBe(s);
    }
  });
});
