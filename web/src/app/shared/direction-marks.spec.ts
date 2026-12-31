import controls from '../../../../internal/bidi/controls.json';
import { DIRECTION_MARKS, codePointOf, controlsIn, markedText, partsOf, withoutDirectionMarks } from './direction-marks';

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
