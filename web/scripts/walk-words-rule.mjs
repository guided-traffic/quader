// Q-ARCH-1109: a walk of the renders finds a control by its place (a selector, a test id) or by `ui(id, locale)`, never by an English
// word of the pages, so that the German pass (UI_RENDERS_LOCALE=de, Q-UI-1048) can walk it. A literal where a walk locates or asserts
// words is reported when it holds words of messages.xlf whose German in messages.de.xlf differs: the name or text of `getByRole`,
// `getByText`, `getByLabel`, `getByPlaceholder`, `getByTitle`, `getByAltText`, the `hasText` of `locator` and `filter`, the expected
// words of `toHaveText`, `toContainText` and `toHaveAccessibleName`, the words a selector of `locator` reads (an `aria-label`, `title`,
// `placeholder` or `alt` value, `:has-text()`, `:text()`, `:text-is()`, `text=`), and the argument of a helper of the same file that
// passes its parameter on to one of those (`sectionHeaded`, `openHeaded`, a walk's own `heading`).
//
// A string is English when it is the whole of such a source (a placeholder of the source stands for any words); with two words or
// more also when it stands in a source whose German does not hold it, or holds a phrase of two words or more of a source that its
// German does not hold ("Save changes (download links)"). A regex or a template is English when it matches a source and not its
// German, unless one of its alternatives matches German words only (`/^(Retry|Erneut versuchen)$/`). Words built at run time (a
// `new RegExp` of a variable) or passed through a helper of another file are not seen.
//
// A literal whose English is the point (a text the page writes in English in either language, a walk of a screen the German pass
// never renders) is marked on its line or in the comment lines above with `walk-words: <why>`. Run by check-rules.mjs, tested by
// lint-rules.test.mjs.

import ts from 'typescript';

/** Calls whose first argument is the words they look for. */
const WORDS_FIRST = new Set(['getByText', 'getByLabel', 'getByPlaceholder', 'getByTitle', 'getByAltText', 'toHaveText', 'toContainText', 'toHaveAccessibleName']);
/** Calls whose options name a control or the text of an element. */
const OPTIONS_OF = new Set(['getByRole', 'locator', 'filter']);
/** The members of those options that hold words. */
const WORD_OPTIONS = new Set(['name', 'hasText', 'hasNotText']);
/** The mark of a literal whose English is the point, with its reason. */
const MARK = /walk-words:\s*\S/;
/** The words a selector reads: the value of an attribute a person reads or hears, and Playwright's text selectors. */
const SELECTOR_WORDS = /\[(?:aria-label|title|placeholder|alt)[*^$|~]?=\s*(["'])(.*?)\1\s*i?\]|:(?:has-text|text|text-is)\(\s*(["'])(.*?)\3\s*\)|^text=(.+)$/g;

const ENTITIES = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': "'" };
const HOLE = '\u0000';
const squeeze = (s) => s.replace(/\s+/g, ' ').trim();
const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

// The words of a source or target: entities decoded, a placeholder as HOLE, paired tags dropped with their content kept.
function words(part) {
  return squeeze(
    part
      .replace(/<ph\b[^>]*\/>/g, HOLE)
      .replace(/<\/?pc\b[^>]*>/g, '')
      .replace(/<[^>]+>/g, '')
      .replace(/&(amp|lt|gt|quot|apos);/g, (e) => ENTITIES[e]),
  );
}

// A form as a whole-string pattern: each placeholder any words, case ignored (Playwright's matching).
const pattern = (form) => new RegExp(`^${form.split(HOLE).map((p) => escape(p)).join('.+')}$`, 'i');

/**
 * The words of the pages whose German differs, from the two translation files' text.
 * @param {string} enXlf messages.xlf
 * @param {string} deXlf messages.de.xlf
 */
export function pageWords(enXlf, deXlf) {
  const targets = new Map();
  for (const m of deXlf.matchAll(/<unit id="([^"]+)">([\s\S]*?)<\/unit>/g)) {
    const t = /<target>([\s\S]*?)<\/target>/.exec(m[2]);
    if (t) targets.set(m[1], words(t[1]));
  }
  const exact = new Map();
  const holed = [];
  const all = [];
  const german = [];
  for (const m of enXlf.matchAll(/<unit id="([^"]+)">([\s\S]*?)<\/unit>/g)) {
    const s = /<source>([\s\S]*?)<\/source>/.exec(m[2]);
    const de = targets.get(m[1]);
    if (!s || de === undefined) continue;
    const en = words(s[1]);
    if (en.replaceAll(HOLE, '').trim() === '' || en.toLowerCase() === de.toLowerCase()) continue;
    const form = { id: m[1], en, de, sample: en.replaceAll(HOLE, 'x'), deSample: de.replaceAll(HOLE, 'x') };
    all.push(form);
    german.push(form.deSample);
    if (en.includes(HOLE)) {
      // A source that is placeholders around a few letters (", ", " of ") says nothing about a literal.
      const longest = en.split(HOLE).reduce((a, b) => (b.trim().length > a.length ? b.trim() : a), '');
      if (longest.length >= 4) holed.push({ ...form, longest: longest.toLowerCase(), enRe: pattern(en), deRe: pattern(de) });
    } else {
      const key = en.toLowerCase();
      if (!exact.has(key)) exact.set(key, form);
    }
  }
  const english = new Set(all.map((f) => f.sample));
  // The phrases of two words or more that a source writes between its placeholders, where its German does not hold them.
  const phrases = [];
  for (const f of all) {
    for (const p of f.en.split(HOLE).map((s) => s.trim().replace(/[.:,;!?]+$/, ''))) {
      if (p.includes(' ') && p.length >= 8 && !f.de.toLowerCase().includes(p.toLowerCase())) phrases.push({ phrase: p.toLowerCase(), form: f });
    }
  }
  return { exact, holed, all, phrases, germanOnly: german.filter((g) => !english.has(g)), english: [...english] };
}

// The top-level alternatives of a regex's source, inside one group that holds the whole of it (`^(a|b)$`), each with the anchors.
function alternatives(source) {
  const split = (s) => {
    const out = [];
    let depth = 0;
    let cls = false;
    let from = 0;
    for (let i = 0; i < s.length; i += 1) {
      const c = s[i];
      if (c === '\\') i += 1;
      else if (cls) cls = c !== ']';
      else if (c === '[') cls = true;
      else if (c === '(') depth += 1;
      else if (c === ')') depth -= 1;
      else if (c === '|' && depth === 0) {
        out.push(s.slice(from, i));
        from = i + 1;
      }
    }
    out.push(s.slice(from));
    return out;
  };
  const top = split(source);
  if (top.length > 1) return top;
  const m = /^(\^?)\((?:\?:)?(.*)\)(\$?)$/s.exec(source);
  if (!m || split(`(${m[2]})`).length !== 1) return top;
  const inner = split(m[2]);
  return inner.length > 1 ? inner.map((a) => `${m[1]}(?:${a})${m[3]}`) : top;
}

// Whether a regex writes words of the German pages that no English source holds: an alternative for the German pass.
function bilingual(re, w) {
  return alternatives(re.source).some((a) => {
    let part;
    try {
      part = new RegExp(a, re.flags);
    } catch {
      return false;
    }
    return w.germanOnly.some((g) => part.test(g)) && !w.english.some((e) => part.test(e));
  });
}

// The form of the pages a string holds in English, or null.
function englishText(raw, w) {
  const text = squeeze(raw);
  if (text === '') return null;
  const lower = text.toLowerCase();
  const hit = w.exact.get(lower) ?? w.holed.find((f) => lower.includes(f.longest) && f.enRe.test(text) && !f.deRe.test(text));
  if (hit) return hit;
  if (!text.includes(' ') || text.length < 8) return null;
  // Words of a sentence of the pages, which Playwright finds as a part of the element's text.
  const inWords = new RegExp(`(^|\\W)${escape(text)}($|\\W)`, 'i');
  const part = w.all.find((f) => f.en.toLowerCase().includes(lower) && inWords.test(f.sample) && !inWords.test(f.deSample));
  if (part) return part;
  // A phrase of the pages within the words: a name put together from a unit and a value ("Save changes (download links)", "The
  // filter searches the 200 entries").
  return w.phrases.find((p) => lower.includes(p.phrase) && new RegExp(`(^|\\W)${escape(p.phrase)}($|\\W)`, 'i').test(text))?.form ?? null;
}

// The form of the pages a selector reads in English, or null: `select[aria-label="Kind"]`, `button:has-text("Save")`.
function englishSelector(node, w) {
  if (!ts.isStringLiteral(node) && !ts.isNoSubstitutionTemplateLiteral(node)) return null;
  for (const m of node.text.trim().matchAll(SELECTOR_WORDS)) {
    const hit = englishText(m[2] ?? m[4] ?? m[5] ?? '', w);
    if (hit) return hit;
  }
  return null;
}

// The form of the pages a literal holds in English, or null.
function englishOf(node, w) {
  if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) return englishText(node.text, w);
  if (ts.isRegularExpressionLiteral(node)) {
    const m = /^\/(.*)\/([a-z]*)$/s.exec(node.text);
    let re;
    try {
      re = new RegExp(m[1], m[2].replace(/[gy]/g, ''));
    } catch {
      return null;
    }
    const hit = w.all.find((f) => re.test(f.sample) && !re.test(f.deSample));
    return hit && !bilingual(re, w) ? hit : null;
  }
  if (ts.isTemplateExpression(node)) {
    const parts = [node.head.text, ...node.templateSpans.map((s) => s.literal.text)];
    if (parts.join('').trim().length < 4) return null;
    const re = new RegExp(`^${parts.map((p) => escape(squeeze(p))).join('.+')}$`, 'i');
    return w.all.find((f) => re.test(f.sample) && !re.test(f.deSample)) ?? null;
  }
  if (ts.isConditionalExpression(node)) return englishOf(node.whenTrue, w) ?? englishOf(node.whenFalse, w);
  if (ts.isParenthesizedExpression(node)) return englishOf(node.expression, w);
  if (ts.isArrayLiteralExpression(node)) {
    for (const e of node.elements) {
      const hit = englishOf(e, w);
      if (hit) return hit;
    }
  }
  return null;
}

const calleeName = (call) =>
  ts.isPropertyAccessExpression(call.expression) ? call.expression.name.text : ts.isIdentifier(call.expression) ? call.expression.text : '';

// The expressions of a call that hold words: by the call's own name, or by what a helper of the file passes its parameters on to.
function wordArguments(call, helpers) {
  const name = calleeName(call);
  const out = [];
  if (WORDS_FIRST.has(name) && call.arguments[0]) out.push(call.arguments[0]);
  if (OPTIONS_OF.has(name)) {
    for (const a of call.arguments) {
      if (!ts.isObjectLiteralExpression(a)) continue;
      for (const p of a.properties) {
        if (ts.isPropertyAssignment(p) && WORD_OPTIONS.has(p.name.getText())) out.push(p.initializer);
        if (ts.isShorthandPropertyAssignment(p) && WORD_OPTIONS.has(p.name.text)) out.push(p.name);
      }
    }
  }
  if (ts.isIdentifier(call.expression)) {
    for (const i of helpers.get(call.expression.text) ?? []) if (call.arguments[i]) out.push(call.arguments[i]);
  }
  return out;
}

// The helpers of a file (a function or a const arrow function) with the indexes of their parameters that end as words of a locator,
// to a fixed point: a helper that passes its parameter on to such a helper takes words there too.
function wordHelpers(file) {
  const fns = [];
  const collect = (node) => {
    if (ts.isFunctionDeclaration(node) && node.name && node.body) fns.push({ name: node.name.text, fn: node });
    if (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.initializer && (ts.isArrowFunction(node.initializer) || ts.isFunctionExpression(node.initializer))) {
      fns.push({ name: node.name.text, fn: node.initializer });
    }
    ts.forEachChild(node, collect);
  };
  collect(file);
  const helpers = new Map();
  for (let changed = true; changed; ) {
    changed = false;
    for (const { name, fn } of fns) {
      const params = fn.parameters.map((p) => (ts.isIdentifier(p.name) ? p.name.text : null));
      const found = new Set(helpers.get(name) ?? []);
      const visit = (node) => {
        if (ts.isCallExpression(node)) {
          for (const e of wordArguments(node, helpers)) {
            const i = ts.isIdentifier(e) ? params.indexOf(e.text) : -1;
            if (i >= 0) found.add(i);
          }
        }
        ts.forEachChild(node, visit);
      };
      visit(fn.body);
      if (found.size > (helpers.get(name)?.size ?? 0)) {
        helpers.set(name, found);
        changed = true;
      }
    }
  }
  return helpers;
}

/**
 * The literals of a render's source that locate or assert English words of the pages, each with its 1-based line.
 * @param {string} text the source
 * @param {ReturnType<typeof pageWords>} w
 * @returns {{ line: number, literal: string, id: string, german: string }[]}
 */
export function englishLocators(text, w) {
  const file = ts.createSourceFile('walk.ts', text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const lines = text.split('\n');
  const helpers = wordHelpers(file);
  const found = [];
  const visit = (node) => {
    if (ts.isCallExpression(node)) {
      const report = (e, hit) => {
        const line = file.getLineAndCharacterOfPosition(e.getStart(file)).line + 1;
        if (!marked(lines, line)) found.push({ line, literal: e.getText(file), id: hit.id, german: hit.de.replaceAll(HOLE, '…') });
      };
      for (const e of wordArguments(node, helpers)) {
        const hit = englishOf(e, w);
        if (hit) report(e, hit);
      }
      const selector = calleeName(node) === 'locator' ? node.arguments[0] : undefined;
      const hit = selector && englishSelector(selector, w);
      if (hit) report(selector, hit);
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return found;
}

// Whether the literal's line, or the comment lines directly above it, carry the mark.
function marked(lines, line) {
  if (MARK.test(lines[line - 1] ?? '')) return true;
  for (let i = line - 2; i >= 0; i -= 1) {
    const l = (lines[i] ?? '').trim();
    if (!l.startsWith('//') && !l.startsWith('*') && !l.startsWith('/*')) return false;
    if (MARK.test(l)) return true;
  }
  return false;
}
