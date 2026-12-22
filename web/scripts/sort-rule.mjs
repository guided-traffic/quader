// R-UI-024, Q-UI-2607: no list offers an order the server refuses. The sort of a list's filters is `SortOf<'<path>'>`
// (src/app/api/types.ts), the values the API description names for that list, so the type check refuses a key or a direction the server
// does not take. The rule closes the two ways around it: a `sort` of an API module written as `string` or as literals of its own, and a
// text asserted to be a sort (`s as PackageSort`) instead of read by `knownSort` (src/app/api/query.ts).
// Run by check-rules.mjs over src, tested by lint-rules.test.mjs.

/**
 * The sort definitions of a source that the type check cannot hold against the API description.
 * @param {string} source
 * @param {boolean} api a module of src/app/api, whose filters are what a list sends
 * @returns {{ line: number, text: string }[]}
 */
export function looseSorts(source, api) {
  const found = [];
  source.split('\n').forEach((text, i) => {
    const type = /\bsort\??:\s*([^;=]+);/.exec(text) ?? /\btype \w*Sort\s*=(.*)/.exec(text);
    const own = type !== null && /\bstring\b|['"]|^\s*$/.test(type[1].replace(/SortOf<'[^']*'>/g, 'SortOf'));
    const asserted = /\bas (?!TableSort\b)[A-Z]\w*Sort\b/.test(text);
    if ((api && own) || asserted) found.push({ line: i + 1, text: text.trim() });
  });
  return found;
}
