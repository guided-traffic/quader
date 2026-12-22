// R-UI-042, Q-UI-2559: a dialog that can show a failure is never narrower than the shared dialog's width. A failure's notice shows its
// request ID with its copy button beside the widest of its terms; at 36 rem the German "Meldung des Servers" left the ID one letter too
// little, and its last letter stood on a line of its own (New user, New group, the service accounts, the Bastions and about fifteen more).
//
// The rule refuses a call that opens such a dialog (`QuaderDialog.open(…)` of a screen, `openDialog(…)` of a dialog state) with a literal
// `width` or `maxWidth` in rem or px below the default `maxWidth` of src/app/shared/ui/dialog.ts. A dialog can show a failure where its
// component's template holds `<quader-error-notice>`, or the element of another component that can (a data table, a nested form). It reads
// text, not types: options passed as a variable, a width in vw and a template built at run time are not seen. Run by check-rules.mjs
// over src/app, tested by lint-rules.test.mjs.

/** The 1-based line of an offset. */
function lineOf(text, offset) {
  return text.slice(0, offset).split('\n').length;
}

/** The index of the partner of the bracket at `open`, or -1 when it is not closed. */
function closing(text, open, left, right) {
  let depth = 0;
  for (let i = open; i < text.length; i++) {
    if (text[i] === left) depth++;
    else if (text[i] === right) {
      depth--;
      if (depth === 0) return i;
    }
  }
  return -1;
}

/** A CSS length in rem (a px length at 16 px to the rem); null for a length the rule cannot compare (vw, %, a calculation). */
export function remOf(length) {
  const m = /^\s*(\d+(?:\.\d+)?)(rem|px)\s*$/.exec(length);
  if (!m) return null;
  return m[2] === 'rem' ? Number(m[1]) : Number(m[1]) / 16;
}

/**
 * The shared dialog's width in rem: the default `maxWidth` of QuaderDialog.open.
 * @param {string} dialogSource the text of src/app/shared/ui/dialog.ts
 */
export function sharedWidth(dialogSource) {
  const m = /options\.maxWidth\s*\?\?\s*'([^']+)'/.exec(dialogSource);
  const rem = m ? remOf(m[1]) : null;
  if (rem === null) throw new Error("dialog-width-rule: the default maxWidth of QuaderDialog.open was not found in dialog.ts");
  return rem;
}

/**
 * The components of a source file: each class with its element selector and the text its template is read from (the decorator, which
 * holds an inline template, and the file of its `templateUrl`).
 * @param {string} text a TypeScript file
 * @param {(url: string) => string} readTemplate the text of a `templateUrl`, relative to the file
 * @returns {{ name: string, selector: string | null, template: string }[]}
 */
export function componentsOf(text, readTemplate) {
  const found = [];
  for (const m of text.matchAll(/@Component\(/g)) {
    // The decorator ends where its class starts, at the start of a line: a template's text may hold a bracket of its own ("[3.0.0, )").
    const cls = /\n(?:export\s+)?(?:abstract\s+)?class\s+(\w+)/.exec(text.slice(m.index));
    if (!cls) continue;
    const decorator = text.slice(m.index, m.index + cls.index);
    const selector = /selector:\s*'([a-z][\w-]*)'/.exec(decorator)?.[1] ?? null;
    const url = /templateUrl:\s*'([^']+)'/.exec(decorator)?.[1];
    found.push({ name: cls[1], selector, template: url ? `${decorator}\n${readTemplate(url)}` : decorator });
  }
  return found;
}

/**
 * The names of the components that can show a failure's notice: their template holds `<quader-error-notice>` or the element of another
 * such component, followed through every level.
 * @param {{ name: string, selector: string | null, template: string }[]} components
 * @returns {Set<string>}
 */
export function failureComponents(components) {
  const shows = new Set();
  const elements = new Set(['quader-error-notice']);
  for (let grew = true; grew; ) {
    grew = false;
    for (const c of components) {
      if (shows.has(c.name)) continue;
      const holds = [...elements].some((el) => new RegExp(`<${el}[\\s/>]`).test(c.template));
      if (!holds) continue;
      shows.add(c.name);
      if (c.selector && !elements.has(c.selector)) elements.add(c.selector);
      grew = true;
    }
  }
  return shows;
}

/** The members of an object literal's own level: its nested objects and arrays left out. */
function ownLevel(literal) {
  let depth = 0;
  let own = '';
  for (const c of literal.slice(1, -1)) {
    if (c === '{' || c === '[') depth++;
    if (depth === 0) own += c;
    if (c === '}' || c === ']') depth--;
  }
  return own;
}

/**
 * The calls of a file that open a dialog that can show a failure narrower than the shared width, each as its 1-based line, the dialog
 * and the width it was given.
 * @param {string} text a TypeScript file
 * @param {Set<string>} showsFailure the components that can show a failure (`failureComponents`)
 * @param {number} shared the shared width in rem (`sharedWidth`)
 * @returns {{ line: number, component: string, width: string }[]}
 */
export function narrowFailureDialogs(text, showsFailure, shared) {
  const found = [];
  for (const m of text.matchAll(/(?:\.open|\bopenDialog)\s*(?:<[^()]*?>)?\(\s*(\w+)\s*,\s*\{/g)) {
    if (!showsFailure.has(m[1])) continue;
    const open = m.index + m[0].length - 1;
    const end = closing(text, open, '{', '}');
    if (end < 0) continue;
    const own = ownLevel(text.slice(open, end + 1));
    for (const w of own.matchAll(/\b(maxWidth|width):\s*'([^']+)'/g)) {
      const rem = remOf(w[2]);
      if (rem !== null && rem < shared) {
        found.push({ line: lineOf(text, m.index), component: m[1], width: `${w[1]}: '${w[2]}'` });
        break;
      }
    }
  }
  return found;
}
