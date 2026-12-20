// R-UI-044: the focus ring is the token `--quader-focus-ring` (_tokens.scss), a whole outline (`2px solid var(--quader-accent)`), so it
// stands only as the whole value of `outline`. Used as a colour (`outline: 2px solid var(--quader-focus-ring, currentColor)`) the
// declaration is invalid and the browser draws no ring at all: the member picker's active option had none. Run by check-rules.mjs over
// src, tested by lint-rules.test.mjs.

/**
 * The lines of a stylesheet or a component's source that use the focus ring other than as `outline: var(--quader-focus-ring)`, each as
 * its 1-based line and its text. The token's definition is no use of it.
 * @param {string} text
 * @returns {{ line: number, text: string }[]}
 */
export function focusRingMisuse(text) {
  const found = [];
  text.split('\n').forEach((raw, i) => {
    const line = raw.replace(/\/\/.*$/, '').replace(/\/\*.*?\*\//g, '');
    if (!line.includes('var(--quader-focus-ring')) return;
    if (/^\s*outline\s*:\s*var\(--quader-focus-ring\)\s*(!important\s*)?;?\s*$/.test(line)) return;
    found.push({ line: i + 1, text: raw.trim() });
  });
  return found;
}
