// R-UI-171, Q-UI-1615: a marked value (`<code>`) that a full stop, a comma, a colon, a semicolon or a closing parenthesis follows
// stands with its mark in `<span class="with-stop">`; otherwise a line may break after the value's box and start with the mark. The
// rule finds such a value whose code element is not opened right inside the wrapper (an opening parenthesis may stand between them),
// in the templates and in the German targets, whose sentence may put a mark where the English one has none. Run by check-rules.mjs,
// tested by lint-rules.test.mjs.

const STOP = '[.,:;)]';
const TEMPLATE_VALUE = new RegExp(`</code\\s*>${STOP}`, 'g');
const WRAPPED_TEMPLATE = /<span class="with-stop">\s*\(?\s*$/;

/**
 * The lines of a template or a component whose marked value stands before a mark outside the wrapper.
 * @param {string} text
 * @returns {{ line: number, text: string }[]}
 */
export function unwrappedStops(text) {
  const found = [];
  for (const m of text.matchAll(TEMPLATE_VALUE)) {
    const open = text.lastIndexOf('<code', m.index);
    if (open < 0 || WRAPPED_TEMPLATE.test(text.slice(0, open))) continue;
    found.push({ line: text.slice(0, m.index).split('\n').length, text: text.slice(open, m.index + m[0].length).replace(/\s+/g, ' ') });
  }
  return found;
}

const TARGET = /<unit id="([^"]+)">(?:(?!<\/unit>)[\s\S])*?<target>([\s\S]*?)<\/target>/g;
const UNIT_VALUE = new RegExp(`<pc id="\\d+" equivStart="START_TAG_CODE"[^>]*>(?:[^<]|<ph [^>]*/>)*</pc>${STOP}`, 'g');
const WRAPPED_UNIT = /<pc id="\d+" equivStart="START_TAG_SPAN"[^>]*dispStart="&lt;span class=&quot;with-stop&quot;&gt;"[^>]*>\s*\(?\s*$/;

/**
 * The units of a translation file whose target puts a mark after a marked value outside the wrapper.
 * @param {string} xlf
 * @returns {string[]} the units' IDs
 */
export function unwrappedStopsInTargets(xlf) {
  const found = [];
  for (const [, id, target] of xlf.matchAll(TARGET)) {
    for (const m of target.matchAll(UNIT_VALUE)) {
      if (!WRAPPED_UNIT.test(target.slice(0, m.index))) {
        found.push(id);
        break;
      }
    }
  }
  return found;
}
