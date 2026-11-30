// R-UI-152: wherever a template names a user, a group or a service account, the person is chosen in the shared principal field
// (R-UI-150), never typed in a principal's syntax. A hint or a placeholder that asks for `user:…`, `group:…` or `sa:…` is the sign of a
// field that still wants the syntax, so the rule refuses one. Run by check-rules.mjs over src/app, tested by lint-rules.test.mjs.

/**
 * The hints and placeholders of a template text that ask for a principal's syntax, each as its 1-based line and its attribute.
 * @param {string} text
 * @returns {{ line: number, attribute: string }[]}
 */
export function principalSyntaxHints(text) {
  const found = [];
  const attributes = /\b(placeholder|hint)\s*=\s*("[^"]*"|'[^']*')/g;
  for (const m of text.matchAll(attributes)) {
    if (/(^|[^\w-])(user|group|sa):/.test(m[2])) {
      found.push({ line: text.slice(0, m.index).split('\n').length, attribute: m[0] });
    }
  }
  return found;
}
