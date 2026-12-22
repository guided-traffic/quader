// Q-UI-2587: a mark beside a row's name stands in the row's `.name-line` (_list-screens.scss), which gives the two one gap and lets the
// mark go below the name, flush with it, where the column is narrow. Angular drops the white space between an element and the block
// after it, so a badge that stands directly in a row's head has no gap to the name at any width ("gitlab-old" with **Disabled** against
// it). The rule refuses an element of the class `badge` that is a direct child of a `<th scope="row">`, unless a kept space stands before
// it (`&ngsp;`, a mark in the running text of its name) or it has a line of its own: after a `.secondary` line, or by its class
// (profile-sessions.ts `this-session`). Run by check-rules.mjs over src, tested by lint-rules.test.mjs.

const voidTags = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'source', 'track', 'wbr']);
const has = (attrs, name) => new RegExp(`\\bclass="(?:[^"]*\\s)?${name}(?:\\s[^"]*)?"`).test(attrs);

/**
 * The badges of a template text that stand against the name in a row's head, each as its 1-based line and its tag.
 * @param {string} text
 * @returns {{ line: number, tag: string }[]}
 */
export function marksAgainstNames(text) {
  const found = [];
  const tags = /<(\/?)([a-zA-Z][\w-]*)\b((?:[^>"']|"[^"]*"|'[^']*')*?)(\/?)>/g;
  // The open elements; `before` is the attributes of the last element a row's head held.
  const stack = [];
  let before = '';
  for (const m of text.matchAll(tags)) {
    const [whole, closing, rawName, attrs, selfClosing] = m;
    const name = rawName.toLowerCase();
    if (closing) {
      const at = stack.findLastIndex((open) => open.name === name);
      if (at >= 0) stack.length = at;
      continue;
    }
    if (stack.at(-1)?.head) {
      const spaced = /&ngsp;\s*$/.test(text.slice(0, m.index));
      if (has(attrs, 'badge') && !has(attrs, 'this-session') && !has(before, 'secondary') && !spaced) {
        found.push({ line: text.slice(0, m.index).split('\n').length, tag: whole });
      }
      before = attrs;
    }
    if (!selfClosing && !voidTags.has(name)) {
      const head = name === 'th' && /\bscope="row"/.test(attrs);
      if (head) before = '';
      stack.push({ name, head });
    }
  }
  return found;
}
