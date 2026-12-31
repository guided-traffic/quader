/*
 * The bidirectional controls: twelve characters that are drawn as nothing and change the order in which the text around them is shown
 * (architecture.md R-ARCH-005; internal/bidi on the server, whose controls.json direction-marks.spec.ts holds this list to). A name is
 * refused with one. A free text keeps it, and where such a text is shown as it is stored, each stands as a mark with its short name
 * (`<quader-literal-text>`, storage.md Q-STOR-80000).
 */

/** Each control with the short name the Unicode standard gives it. */
export const DIRECTION_MARKS: ReadonlyMap<string, string> = new Map([
  ['\u061c', 'ALM'],
  ['\u200e', 'LRM'],
  ['\u200f', 'RLM'],
  ['\u202a', 'LRE'],
  ['\u202b', 'RLE'],
  ['\u202c', 'PDF'],
  ['\u202d', 'LRO'],
  ['\u202e', 'RLO'],
  ['\u2066', 'LRI'],
  ['\u2067', 'RLI'],
  ['\u2068', 'FSI'],
  ['\u2069', 'PDI'],
]);

/** A control's code point as it is written: `U+202E`. */
export function codePointOf(control: string): string {
  return `U+${control.codePointAt(0)!.toString(16).toUpperCase().padStart(4, '0')}`;
}

/** A part of a text: a run without a control, or one control. */
export interface TextPart {
  readonly text: string;
  /** The control's short name; null for a run. */
  readonly mark: string | null;
}

/** The text cut at its controls, in its stored order; a text without one is one run. */
export function partsOf(text: string): readonly TextPart[] {
  const out: TextPart[] = [];
  let run = '';
  for (const c of text) {
    const mark = DIRECTION_MARKS.get(c);
    if (mark === undefined) {
      run += c;
      continue;
    }
    if (run !== '') out.push({ text: run, mark: null });
    out.push({ text: c, mark });
    run = '';
  }
  if (run !== '' || out.length === 0) out.push({ text: run, mark: null });
  return out;
}

/** The parts with the first max marks kept: from the next control on they are one run, with each control written as `[RLO]`. */
export function withFewMarks(parts: readonly TextPart[], max: number): readonly TextPart[] {
  let marks = 0;
  const cut = parts.findIndex((p) => p.mark !== null && ++marks > max);
  if (cut < 0) return parts;
  return [...parts.slice(0, cut), { text: named(parts.slice(cut)), mark: null }];
}

/** The controls a text holds, each once, in the order they stand in it. */
export function controlsIn(text: string): readonly string[] {
  return [...new Set(partsOf(text).flatMap((p) => (p.mark === null ? [] : [p.text])))];
}

/** The text with each control written as `[RLO]`, where only plain text can stand (a choice of a list, a box's words). */
export function markedText(text: string): string {
  return named(partsOf(text));
}

function named(parts: readonly TextPart[]): string {
  return parts.map((p) => (p.mark === null ? p.text : `[${p.mark}]`)).join('');
}

/** The text without its controls. */
export function withoutDirectionMarks(text: string): string {
  return partsOf(text)
    .map((p) => (p.mark === null ? p.text : ''))
    .join('');
}
