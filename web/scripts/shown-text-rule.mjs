// R-UI-14180: every text the application writes into a page goes through Angular's renderer, where src/app/core/shown-text.ts shows a
// character that changes the reading order as its sign. A text written past the renderer has no such place: the DOM's own members
// (`textContent`, `innerText`, `nodeValue`, a text node, a shown attribute), the tab's title, and the CDK's hidden messages
// (AriaDescriber, LiveAnnouncer). Such a line calls `shownText(…)`, or says in a comment `shown-text: <why>` on it or on the line before
// why its text needs none. Run by check-rules.mjs over src/app and src/bastion, tested by lint-rules.test.mjs.

const direct = [
  /\.(textContent|innerText|nodeValue)\s*=(?!=)/,
  /\b(createTextNode|insertAdjacentText)\(/,
  /\bdocument\.title\s*=(?!=)/,
  /\btitle\)?\.setTitle\(/i,
  /(\binject\(|:\s*)(AriaDescriber|LiveAnnouncer)\b/,
  /\bsetAttribute\(\s*['"`](title|alt|placeholder|label|aria-label|aria-description|aria-valuetext)['"`]/,
];

/** The reason a line may give: a sentence, not the bare word. */
const reason = /shown-text: \S+ \S+/;

/**
 * The lines of a source that write a shown text past the renderer without the sign's function and without a reason.
 * @param {string} source
 * @returns {{ line: number, text: string }[]}
 */
export function unsignedTexts(source) {
  const lines = source.split('\n');
  return lines.flatMap((text, i) => {
    if (!direct.some((re) => re.test(text)) || /\bshownText\(/.test(text)) return [];
    return reason.test(text) || reason.test(lines[i - 1] ?? '') ? [] : [{ line: i + 1, text: text.trim() }];
  });
}
