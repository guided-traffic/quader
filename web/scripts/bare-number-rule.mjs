// R-UI-300: every number the app shows says what it is. A count beside a title, a section's heading or a tab's label is
// <quader-count>, which takes the number and its sentence together (Q-UI-2550), and a number that no label beside it explains is
// <quader-figure> with its sentence; a pill or a figure that prints a bare number is refused. The rule finds an element whose classes
// mark a number on its own (badge, count, counts, heading-count, …-count, …-number, …size, time) and whose whole content is one
// interpolation that reads as a number (`.length`, `| number`, a count, a size, a total, formatCount, formatSize), with at most a
// sign before it and a unit after it. It passes where the element carries `quaderTooltip`, where a word follows it in its parent
// ("3 findings"), and where a comment `bare-number: <why>` stands within the three lines above it (a reviewed exception).
//
// What it does not see: a number that its parent's text explains in a way the rule cannot read, a number printed without one of
// those classes (a table's cell, which its column's header explains, or a bare `<span>`), a number built by a method whose name says
// nothing of a number, and a number a component draws from TypeScript. Those are held by the shared components' types: a count of
// <quader-page-header>, <quader-disclosure> and <quader-tabs> is a `Count`, a number and its sentence, and cannot be given without the
// sentence. Run by check-rules.mjs over src/app, tested by lint-rules.test.mjs.

const voidTags = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'source', 'track', 'wbr']);

/** The classes that mark a number standing on its own. */
const NUMBER_CLASS = /^(badge|count|counts|heading-count|filter-count|[\w-]+-count|[\w-]+-number|[\w-]*size|time)$/;

/** An expression that reads as a number. */
const NUMERIC =
  /\.length\b|\|\s*number\b|\b(formatCount|formatSize|size|count|countOf|total|[a-z]\w*(Count|Size|Total))\s*\(|\b(count|total|n|size|bytes|[a-z]\w*(Count|Total|Bytes|Size|Ms))\b(?!\s*\()/;

/** The content of a bare number: an optional sign, one interpolation, an optional unit. */
const BARE = /^\s*[+≥]?\s*\{\{([^}]*)\}\}\s*(?:(?:&nbsp;|\u00a0|\s)?(?:ms|s|%|B|KiB|MiB|GiB))?\s*$/;

/**
 * The bare numbers of a template text, each as its 1-based line and its tag.
 * @param {string} text
 * @returns {{ line: number, tag: string }[]}
 */
export function bareNumbers(text) {
  const found = [];
  const tags = /<(\/?)([a-zA-Z][\w-]*)\b((?:[^>"']|"[^"]*"|'[^']*')*?)(\/?)>/g;
  for (const m of text.matchAll(tags)) {
    const [whole, closing, rawName, attrs, selfClosing] = m;
    if (closing || selfClosing || voidTags.has(rawName.toLowerCase())) continue;
    const cls = /\bclass="([^"]*)"/.exec(attrs);
    if (!cls || !cls[1].split(/\s+/).some((c) => NUMBER_CLASS.test(c))) continue;
    if (/\[?quaderTooltip\]?=/.test(attrs)) continue;
    const start = m.index + whole.length;
    const end = text.indexOf(`</${rawName}>`, start);
    if (end < 0) continue;
    const bare = BARE.exec(text.slice(start, end));
    if (!bare || !NUMERIC.test(bare[1])) continue;
    // A word after it in its parent names it ("3 findings").
    const after = text.slice(end + rawName.length + 3).replace(/^(\s|&nbsp;|&ngsp;)+/, '');
    if (/^[\p{L}]/u.test(after) || /^\{\{/.test(after) || /^<ng-container i18n/.test(after)) continue;
    const line = text.slice(0, m.index).split('\n').length;
    const above = text.split('\n').slice(Math.max(0, line - 4), line).join('\n');
    if (/bare-number:\s*\S/.test(above)) continue;
    found.push({ line, tag: whole });
  }
  return found;
}
