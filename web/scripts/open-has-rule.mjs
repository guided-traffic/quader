// R-UI-174, Q-UI-125575: a rule of the shared style sheets that asks what an element holds (`:has()`) names the element, and names a part
// of the page. Without a name the browser asks every element of the page again each time a list measures itself, and a rule about the
// page's root asks the whole page. The rule refuses `:has(` in a compound without a type, a class, an id or an attribute, and one at the page's root. Bounded forms pass: a name given by `:is()` or
// `:where()` whose every choice has one (`:where(quader-checkbox, fieldset):where(:has(…))`), and the direct child or the sibling of a
// named element (`main.content > :has(…)`). Run by check-rules.mjs over src/styles, tested by lint-rules.test.mjs.

const ROOT = /^(html|body|quader-root)(?![\w-])/;

/** The parts of `text` between the characters `cut` accepts outside every bracket; with `keep`, each with the character before it. */
function parts(text, cut) {
  const out = [];
  let depth = 0;
  let from = 0;
  let before = '';
  for (let i = 0; i <= text.length; i++) {
    const c = text[i];
    if (c === '(' || c === '[') depth++;
    else if (c === ')' || c === ']') depth--;
    else if (i === text.length || (depth === 0 && cut(c))) {
      out.push({ before, text: text.slice(from, i) });
      before = c ?? '';
      from = i + 1;
    }
  }
  return out;
}

/** The compounds of a complex selector, each with the combinator before it. */
function compounds(complex) {
  const spaced = complex.trim().replace(/\s+/g, ' ');
  const out = [];
  let combinator = '';
  for (const p of parts(spaced, (c) => ' >+~'.includes(c))) {
    if (p.before.trim() !== '') combinator = p.before;
    if (p.text === '') continue;
    out.push({ combinator: out.length === 0 && combinator === '' ? '' : combinator || ' ', text: p.text });
    combinator = '';
  }
  return out;
}

/** The functional pseudo-classes of a compound with their arguments, and the compound without them. */
function functions(compound) {
  const calls = [];
  let rest = '';
  for (let i = 0; i < compound.length; ) {
    const m = /^:([\w-]+)\(/.exec(compound.slice(i));
    if (!m) {
      rest += compound[i++];
      continue;
    }
    let depth = 1;
    let j = i + m[0].length;
    for (; j < compound.length && depth > 0; j++) depth += compound[j] === '(' ? 1 : compound[j] === ')' ? -1 : 0;
    calls.push({ name: m[1], args: compound.slice(i + m[0].length, j - 1) });
    i = j;
  }
  return { calls, rest };
}

const choices = (list) => parts(list, (c) => c === ',').map((p) => p.text);

function named(compound) {
  const { calls, rest } = functions(compound);
  if (/^[\w%&]|[.#[]/.test(rest.replace(/::?[\w-]+/g, ' ').trim())) return true;
  return calls.some((c) => /^(is|where)$/.test(c.name) && choices(c.args).every((s) => named(compounds(s).at(-1)?.text ?? '')));
}

/** True where a selector of the list asks an element without a name, or the page's root, what it holds. */
function asksThePage(list, around, parent) {
  return choices(list).some((complex) => {
    let before = false;
    const all = compounds(complex);
    return all.some(({ combinator, text }, i) => {
      const inherits = (i === all.length - 1 && around) || (/[>+~]/.test(combinator) && before);
      const has = named(text) || inherits;
      before = has;
      const root = ROOT.test(text) || (text.startsWith('&') && ROOT.test(parent) && !/[\s>+~]/.test(parent.trim()));
      return functions(text).calls.some((c) =>
        c.name === 'has' ? !has || root : /^(is|where|not)$/.test(c.name) && asksThePage(c.args, has && !root, parent),
      );
    });
  });
}

/**
 * The rules of a style sheet whose `:has()` asks the page, each as its 1-based line and its selector.
 * @param {string} text
 * @returns {{ line: number, text: string }[]}
 */
export function openHas(text) {
  const blank = (m) => m.replace(/[^\n]/g, ' ');
  // An interpolation is a name the rule cannot read, and its brace opens no block.
  const css = text
    .replace(/\/\*[\s\S]*?\*\//g, blank)
    .replace(/(^|\s)\/\/.*$/gm, blank)
    .replace(/#\{[^}]*\}/g, (m) => 'x'.repeat(m.length));
  const found = [];
  const around = [];
  let from = 0;
  for (let i = 0; i < css.length; i++) {
    if (!'{};'.includes(css[i])) continue;
    if (css[i] === '}') around.pop();
    else if (css[i] === '{') {
      const raw = css.slice(from, i);
      const selector = raw.trim();
      const parent = around.findLast((s) => !s.startsWith('@')) ?? '';
      if (selector.includes(':has(') && !selector.startsWith('@') && asksThePage(selector, false, parent)) {
        found.push({ line: css.slice(0, from + raw.length - raw.trimStart().length).split('\n').length, text: selector.replace(/\s+/g, ' ') });
      }
      around.push(selector);
    }
    from = i + 1;
  }
  return found;
}
