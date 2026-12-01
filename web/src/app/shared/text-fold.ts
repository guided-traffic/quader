/*
 * The one case fold of Quader in the browser (ha-and-helm.md R-HA-013, Q-HA-511): what `textfold.Fold` does on the server, so that a
 * search the browser answers itself (a Bastion's documentation search, R-BAS-124) matches what the main installation's would.
 *
 * NFC, then every code point replaced by the member that stands for its simple case folding class, then NFC again. JavaScript has no
 * simple case folding; the member is the lower case of the code point's upper case, each taken only where it is one code point (the
 * full mappings of `toUpperCase` and `toLowerCase` turn `ß` into `SS` and `İ` into `i` and a dot, which simple folding never does).
 * That rule meets Go's for every code point of the Unicode version both know but two, which `EXCEPTIONS` holds. The shared case table
 * internal/textfold/fold.cases.json holds this function and the Go one to the same answers (text-fold.spec.ts, textfold_test.go).
 * A character newer than the Unicode version of the browser or of the server's Go may fold on one side only.
 */

/** The code points whose class the rule above misses: `ı` is a class of its own though its capital is `I`; `ﬆ` folds to `ﬅ`. */
const EXCEPTIONS: Readonly<Record<string, string>> = { 'ı': 'ı', 'ﬆ': 'ﬅ' };

/** One code point, a surrogate pair counted as one. */
function onePoint(s: string): boolean {
  return s.length === 1 || (s.length === 2 && s.codePointAt(0)! > 0xffff);
}

function foldPoint(ch: string): string {
  const exception = EXCEPTIONS[ch];
  if (exception !== undefined) return exception;
  const upper = ch.toUpperCase();
  const lower = (onePoint(upper) ? upper : ch).toLowerCase();
  return onePoint(lower) ? lower : ch;
}

/** The folded form of a text: two texts are equal under it exactly when the server's fold makes them equal. */
export function textFold(s: string): string {
  // eslint-disable-next-line no-control-regex -- ASCII is the whole range from U+0000
  if (/^[\u0000-\u007f]*$/.test(s)) return s.toLowerCase();
  let out = '';
  for (const ch of s.normalize('NFC')) out += foldPoint(ch);
  return out.normalize('NFC');
}
