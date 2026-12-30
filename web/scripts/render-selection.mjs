#!/usr/bin/env node
// Which screens of `make ui-renders` a change shows, derived from the change (docs/developer/web-ui.md#which-screens-a-landing-renders,
// hack/lander/README.md): the lander's gate renders those, in English and German, instead of a grep chosen by hand, which missed
// screens twice (CI runs 48408451589 and 48451818771). Static, from the sources of the tree: nothing is rendered and nothing is read
// from an earlier run, so the derivation is the same on every machine and takes seconds.
//
//   node scripts/render-selection.mjs [--base <rev>] [--head <rev>] [--tree <dir>] [--budget <minutes>] [--out <dir>] [--json]
//
//   --base    the landing's base, default origin/main (the merge base of it and the head is taken)
//   --head    the landing's tip, default the working tree with its untracked files (what the renders render)
//   --tree    the checkout whose web/ sources are read, default this repository; a replay of an old range names a tree unpacked
//             from its tip (`git archive -o tip.tar <tip> web/src web/e2e internal docs/manual tools`, then tar -x)
//   --budget  the local minutes both languages' renders may take besides the docs shots, default 20; past it the selection is cut
//   --out     writes grep-en.txt, grep-de.txt, grep-shots.txt (the docs shots alone, for a grep chosen by hand) and selection.txt
//             there for the gate and renders.sh, and near-left.txt when the budget leaves near screens out, an ID a line; the report goes
//             to stdout as well
//   --json    the selection as JSON on stdout
//
// The unit is a declaration: a top-level function, class, variable or statement of a module, a template, a component's stylesheet. A
// screen shows the declarations its page reaches (the components of the routes its path matches, and everything they name, through
// every module) and those of its app's shell (the entry, the configuration, the root component and what they name). A change reaches:
//   - in web/src, the screens whose page reaches a declaration it touched; a declaration of the shell reaches the screens whose walks
//     name the shell's components that use it (their custom elements, classes or test IDs) and the docs shots that show the shell
//     (regions `body` and `main`, which holds the legal footer);
//   - in a global stylesheet (web/src/styles), the screens that reach a template or a declaration carrying every class and custom
//     element of each touched rule; a touched line outside such a rule (an element's rule, a variable, a mixin) every screen;
//   - in messages.xlf (a source) or messages.de.xlf (a target), the screens that reach the declaration of each changed unit's location
//     notes, and the walks that find a control by the message (`ui('<id>')`); the German file's in German only;
//   - in the render harness (web/e2e/renders), the screens whose entry in screens.ts uses a touched declaration, through others; one the
//     seed (setup.ts) or the run (render.spec.ts, the layout checks) uses reaches every screen, the docs shots' comparison every shot;
//   - an entry of docs-shots.ts and a committed shot (docs/manual/shots/<id>.*) that shot's screen as its kind of user;
//   - the manual's pages and its Go renderer (docs/manual, internal/manual) the screens of the documentation site;
//   - the apps' build (web/package.json but its scripts, its lock, angular.json, the apps' tsconfig, index.html, web/public, the
//     Bastion's build-embed.mjs) and the render run (deploy/ui-dev, the renders' Playwright configuration) every screen.
// Every docs shot whose screen a change reaches is checked, outside the budget: a stale shot fails CI's layout legs. Within the budget
// every reached screen renders as every kind of user. Past it, in this order while they fit:
//   1. the screens whose entries in screens.ts changed;
//   2. the near screens of each reason of web/src, one of each reason in turn: those whose walk names a mark (a custom element, a class
//      or a test ID that at most three files carry) on a changed line, then of a changed declaration, then those whose ID holds two
//      neighbouring words of the changed file's name. They were made to show what changed; a component that most pages carry reaches
//      hundreds of screens beside them;
//   3. the reasons, smallest first;
//   4. the cheapest screen of each reason that has none, whose minutes the steps 2 and 3 leave free;
//   5. a spread of the screens that were cut.
// Other Go code reaches no screen: a changed answer of the API shows in CI's legs after the push.
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, posix, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import ts from 'typescript';

/**
 * What a render costs locally (docs/developer/web-ui.md#which-screens-a-landing-renders): a pair of screen and kind of user, and a
 * pass's start (the layout checks' fixtures, the instance's services, quader, the dev server's build in the pass's language, the
 * seed). Measured on 2026-12-10 with three workers: 131 pairs at 7.2 s of wall time each, passes that started in 258 s (the instance
 * claimed and set up) and 127 s.
 */
export const COST = { secondsPerPair: 7, secondsPerPass: 190 };

/** A mark that at most this many files carry links a walk to a component (a class every list has links nothing). */
export const DISTINCT = 3;

// ---------------------------------------------------------------------------------------------------------------------------------
// Trees: the sources the derivation reads, from a directory or from memory (the tests').

/** @typedef {{ read(path: string): string | null, list(dir: string): string[] }} Tree */

/** @returns {Tree} */
export function dirTree(root) {
  return {
    read(path) {
      try {
        return readFileSync(join(root, path), 'utf8');
      } catch {
        return null;
      }
    },
    list(dir) {
      const out = [];
      const walk = (rel) => {
        let entries;
        try {
          entries = readdirSync(join(root, rel), { withFileTypes: true });
        } catch {
          return;
        }
        for (const e of entries) {
          if (e.name === 'node_modules' || e.name.startsWith('.')) continue;
          if (e.isDirectory()) walk(`${rel}/${e.name}`);
          else out.push(`${rel}/${e.name}`);
        }
      };
      walk(dir);
      return out.sort();
    },
  };
}

/** @returns {Tree} */
export function memoryTree(files) {
  return {
    read: (path) => (Object.hasOwn(files, path) ? files[path] : null),
    list: (dir) => Object.keys(files).filter((p) => p.startsWith(`${dir}/`)).sort(),
  };
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Changes: what a range changed, file by file, with the lines on each side.

/**
 * @typedef {{ path: string, added: number[], removed: number[], before: () => string | null, after: () => string | null }} Change
 * `added` are lines of the new text, `removed` lines of the old one; a hunk that only removes marks the lines around its place in `added`.
 */

/** The changed lines of each file of `git diff -U0`. */
export function parseDiff(text) {
  /** @type {Map<string, { added: number[], removed: number[] }>} */
  const files = new Map();
  let current = null;
  for (const line of text.split('\n')) {
    const head = /^diff --git a\/(.+) b\/(.+)$/.exec(line);
    if (head) {
      current = { added: [], removed: [] };
      files.set(head[2], current);
      continue;
    }
    const hunk = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/.exec(line);
    if (hunk && current) {
      const [a, b, c, d] = [1, 2, 3, 4].map((i) => (hunk[i] === undefined ? 1 : Number(hunk[i])));
      for (let i = 0; i < b; i++) current.removed.push(a + i);
      for (let i = 0; i < d; i++) current.added.push(c + i);
      if (d === 0) current.added.push(c, c + 1);
    }
  }
  return files;
}

function git(repo, args) {
  return execFileSync('git', ['-C', repo, ...args], { encoding: 'utf8', maxBuffer: 1 << 30, stdio: ['ignore', 'pipe', 'pipe'] });
}

function lazy(f) {
  let done = false;
  let value;
  return () => {
    if (!done) (value = f()), (done = true);
    return value;
  };
}

/** A change from two texts: every line of a new or a deleted file, or the lines a line-by-line comparison finds changed. */
export function change(path, before, after) {
  const a = before === null ? [] : before.split('\n');
  const b = after === null ? [] : after.split('\n');
  const added = [];
  const removed = [];
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    if (a[i] === b[i]) continue;
    if (i < b.length) added.push(i + 1);
    if (i < a.length) removed.push(i + 1);
  }
  return { path, added, removed, before: () => before, after: () => after };
}

/** The changes from the merge base of base and head to head, or to the working tree with its untracked files. */
export function gitChanges(repo, base, head) {
  const mergeBase = git(repo, ['merge-base', base, head ?? 'HEAD']).trim();
  const files = parseDiff(git(repo, ['diff', '-U0', '--no-color', '--no-renames', '--no-ext-diff', mergeBase, ...(head ? [head] : []), '--', '.']));
  if (!head) {
    // A new file the derivation reads (a component, a page of the manual, a script of the render run) counts before it is committed.
    for (const p of git(repo, ['ls-files', '--others', '--exclude-standard', '--', 'web', 'docs', 'internal/manual', 'deploy/ui-dev']).split('\n').filter(Boolean)) {
      files.set(p, { added: readFileSync(join(repo, p), 'utf8').split('\n').map((_, i) => i + 1), removed: [] });
    }
  }
  const show = (rev, p) => {
    try {
      return git(repo, ['show', `${rev}:${p}`]);
    } catch {
      return null;
    }
  };
  const read = (p) => (existsSync(join(repo, p)) ? readFileSync(join(repo, p), 'utf8') : null);
  const changes = [...files].map(([path, lines]) => ({
    path,
    ...lines,
    before: lazy(() => show(mergeBase, path)),
    after: lazy(() => (head ? show(head, path) : read(path))),
  }));
  return { mergeBase, changes };
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Declarations: the units of the TypeScript of web/src and of the render harness, with what each names.

const parse = (path, text) => ts.createSourceFile(path, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);

/** A relative specifier from a file resolved to a file of the tree, or null. */
function resolveSpecifier(tree, from, spec, exts = ['.ts', '/index.ts']) {
  if (!spec.startsWith('.')) return null;
  const base = posix.normalize(posix.join(posix.dirname(from), spec));
  for (const c of [...(/\.[a-z]+$/.test(spec) ? [base] : []), ...exts.map((e) => `${base}${e}`)]) if (tree.read(c) !== null) return c;
  return null;
}

/** The name of the property a node stands in the value of, or null. */
function propertyOf(node) {
  for (let n = node.parent; n && !ts.isSourceFile(n); n = n.parent) if (ts.isPropertyAssignment(n) && n.name) return n.name.getText();
  return null;
}

/**
 * The marks a text may put on an element: custom elements (`<quader-x`), classes (in `class="…"`, `[class.x]`, and any quoted word,
 * which code may set) and test IDs (`data-testid="x"`).
 */
export function marksOf(text) {
  const marks = new Set();
  for (const m of text.matchAll(/<(quader-[\w-]+)/g)) marks.add(m[1]);
  for (const m of text.matchAll(/\bclass\s*=\s*"([^"]*)"/g)) for (const c of m[1].replace(/\{\{[^}]*\}\}/g, ' ').split(/\s+/)) if (c) marks.add(`.${c}`);
  for (const m of text.matchAll(/\[class\.([\w-]+)\]/g)) marks.add(`.${m[1]}`);
  for (const m of text.matchAll(/['"`]([a-zA-Z][\w-]*(?: [a-zA-Z][\w-]*)*)['"`]/g)) for (const c of m[1].split(' ')) marks.add(`.${c}`);
  for (const m of text.matchAll(/data-testid="([^"{}]+)"/g)) marks.add(`#${m[1]}`);
  return marks;
}

/**
 * The marks a walk's text names: custom elements, test IDs, and the classes of the selectors in its strings (outside them `.length` or
 * `.fallback` is a member of an object, which a quoted word of the app may equal).
 */
export function walkMarks(text, strings) {
  const marks = new Set();
  for (const m of text.matchAll(/\b(quader-[\w-]+)/g)) marks.add(m[1]);
  for (const s of strings) for (const m of s.matchAll(/(?:^|[\s>+~(,:*\])a-z])\.([a-zA-Z][\w-]*)/g)) marks.add(`.${m[1]}`);
  for (const m of text.matchAll(/data-testid="([^"]+)"|getByTestId\(\s*['"`]([^'"`]+)['"`]/g)) marks.add(`#${m[1] ?? m[2]}`);
  return marks;
}

/**
 * @typedef {{ key: string, file: string, start: number, end: number, uses: Set<string>, marks: Set<string>, messages: Set<string>,
 *   component?: boolean, selectors?: string[], id?: string, list?: string, object?: boolean, spread?: string,
 *   container?: 'screens' | 'shots' | 'data' }} Decl
 * `key` is `<file>#<name>`, `<file>#@<line>` for a statement that declares nothing, `<file>#file` for a template or a stylesheet, and
 * `<file>#<array>[<line>]` for an element of an array of objects with an `id` (the screens, the docs shots, seed data), whose array has
 * `container`. An element has `list` (the array's key), `object` (it is an object literal), `id` (a literal one) or `spread` (the
 * declaration it spreads). `uses` names declarations (`<file>#*` is every declaration of a file); a type names nothing.
 */

const SCREENS = 'web/e2e/renders/screens.ts#screens';
const SHOTS = 'web/e2e/renders/docs-shots.ts#docsShots';

/** The declarations of TypeScript files, and a `#file` declaration for every other file named (a template, a stylesheet). */
export function declGraph(tree, files) {
  /** @type {Map<string, Decl>} */
  const decls = new Map();
  const stars = new Map();
  const line = (sf, pos) => sf.getLineAndCharacterOfPosition(pos).line + 1;
  for (const file of files) {
    const text = tree.read(file) ?? '';
    if (!file.endsWith('.ts')) {
      decls.set(`${file}#file`, { key: `${file}#file`, file, start: 1, end: Infinity, uses: new Set(), marks: marksOf(text), messages: new Set() });
      continue;
    }
    const sf = parse(file, text);
    /** @type {Map<string, string>} the names of the file, to the declarations they stand for */
    const names = new Map();
    for (const st of sf.statements) {
      if (ts.isImportDeclaration(st) && st.importClause && ts.isStringLiteral(st.moduleSpecifier)) {
        const to = resolveSpecifier(tree, file, st.moduleSpecifier.text);
        const c = st.importClause;
        if (!to || c.isTypeOnly) continue;
        if (c.name) names.set(c.name.text, `${to}#default`);
        if (c.namedBindings && ts.isNamespaceImport(c.namedBindings)) names.set(c.namedBindings.name.text, `${to}#*`);
        if (c.namedBindings && ts.isNamedImports(c.namedBindings)) {
          for (const el of c.namedBindings.elements) if (!el.isTypeOnly) names.set(el.name.text, `${to}#${(el.propertyName ?? el.name).text}`);
        }
      }
      for (const n of declaredNames(st)) names.set(n, `${file}#${n}`);
      if (ts.isExportDeclaration(st) && st.moduleSpecifier && ts.isStringLiteral(st.moduleSpecifier) && !st.isTypeOnly) {
        const to = resolveSpecifier(tree, file, st.moduleSpecifier.text);
        if (!to) continue;
        if (!st.exportClause) stars.set(file, [...(stars.get(file) ?? []), to]);
        else if (ts.isNamedExports(st.exportClause)) {
          for (const el of st.exportClause.elements) {
            const key = `${file}#${el.name.text}`;
            decls.set(key, { key, file, start: line(sf, st.getStart()), end: line(sf, st.end), uses: new Set([`${to}#${(el.propertyName ?? el.name).text}`]), marks: new Set(), messages: new Set() });
          }
        }
      }
    }
    const scan = (node) => {
      const uses = new Set();
      const messages = new Set();
      let component = false;
      const selectors = [];
      const strings = [];
      const visit = (n) => {
        if (ts.isStringLiteralLike(n) || ts.isTemplateHead(n) || ts.isTemplateMiddleOrTemplateTail(n)) strings.push(n.text);
        // A type runs nothing; a class's `extends` does.
        if (ts.isTypeNode(n) && !(ts.isExpressionWithTypeArguments(n) && n.parent?.token === ts.SyntaxKind.ExtendsKeyword)) return;
        if (ts.isInterfaceDeclaration(n) || ts.isTypeAliasDeclaration(n)) return;
        if (ts.isIdentifier(n) && names.has(n.text)) {
          const p = n.parent;
          const member = p && ts.isPropertyAccessExpression(p) && p.name === n;
          const key = p && (ts.isPropertyAssignment(p) || ts.isPropertyDeclaration(p) || ts.isMethodDeclaration(p) || ts.isPropertySignature(p)) && p.name === n;
          if (!member && !key) uses.add(names.get(n.text));
        }
        if (ts.isCallExpression(n) && n.expression.kind === ts.SyntaxKind.ImportKeyword && n.arguments[0] && ts.isStringLiteral(n.arguments[0])) {
          // A route's lazy target belongs to the screens of the route; any other loaded module to the declaration that loads it.
          const to = resolveSpecifier(tree, file, n.arguments[0].text);
          if (to && !['loadComponent', 'loadChildren'].includes(propertyOf(n) ?? '')) uses.add(`${to}#*`);
        }
        if (ts.isPropertyAssignment(n) && n.name && ['templateUrl', 'styleUrl', 'styleUrls', 'selector'].includes(n.name.getText())) {
          for (const v of ts.isArrayLiteralExpression(n.initializer) ? n.initializer.elements : [n.initializer]) {
            if (!ts.isStringLiteralLike(v)) continue;
            if (n.name.getText() === 'selector') selectors.push(...v.text.split(',').map((s) => s.trim()));
            else {
              const to = resolveSpecifier(tree, file, v.text, []);
              if (to) uses.add(`${to}#file`);
            }
          }
        }
        if (ts.isDecorator(n) && ts.isCallExpression(n.expression) && ['Component', 'Directive'].includes(n.expression.expression.getText())) component = true;
        if (ts.isCallExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'ui' && n.arguments[0] && ts.isStringLiteralLike(n.arguments[0])) messages.add(n.arguments[0].text);
        ts.forEachChild(n, visit);
      };
      visit(node);
      const marks = file.startsWith('web/e2e/') ? walkMarks(node.getText(), strings) : marksOf(node.getText());
      for (const s of selectors) if (/^quader-[\w-]+$/.test(s)) marks.add(s);
      return { uses, messages, marks, ...(component ? { component, selectors } : {}) };
    };
    const own = [];
    for (const st of sf.statements) {
      if (ts.isImportDeclaration(st) || ts.isInterfaceDeclaration(st) || ts.isTypeAliasDeclaration(st) || ts.isExportDeclaration(st)) continue;
      if (ts.isModuleDeclaration(st) || (ts.isVariableStatement(st) && st.modifiers?.some((m) => m.kind === ts.SyntaxKind.DeclareKeyword))) continue;
      const span = { file, start: line(sf, st.getStart()), end: line(sf, st.end) };
      const list = idArray(st);
      if (list) {
        const listKey = `${file}#${list.name}`;
        const kind = listKey === SHOTS ? 'shots' : list.screens || listKey === SCREENS ? 'screens' : 'data';
        const members = [];
        for (const el of list.elements) {
          const key = `${listKey}[${line(sf, el.getStart())}]`;
          const spread = ts.isSpreadElement(el) && ts.isIdentifier(el.expression) ? names.get(el.expression.text) : undefined;
          const id = idOf(el);
          decls.set(key, { key, file, start: line(sf, el.getStart()), end: line(sf, el.end), ...scan(el), list: listKey, object: ts.isObjectLiteralExpression(el), ...(id !== undefined ? { id } : {}), ...(spread ? { spread } : {}) });
          members.push(key);
        }
        // An array of data is used through its elements; one of screens or shots stands for none of them (each is placed itself).
        decls.set(listKey, { key: listKey, ...span, uses: new Set(kind === 'data' ? members : []), marks: new Set(), messages: new Set(), container: kind });
        own.push(listKey);
        continue;
      }
      const s = scan(st);
      const declared = declaredNames(st);
      for (const n of declared.length ? declared : [`@${span.start}`]) {
        decls.set(`${file}#${n}`, { key: `${file}#${n}`, ...span, ...s });
        own.push(`${file}#${n}`);
      }
      if (st.modifiers?.some((m) => m.kind === ts.SyntaxKind.DefaultKeyword)) decls.set(`${file}#default`, { key: `${file}#default`, ...span, ...s });
    }
    // A statement that declares nothing runs when the module loads: every declaration of the module brings it.
    const effects = own.filter((k) => k.includes('#@'));
    for (const k of own) if (!k.includes('#@')) effects.forEach((e) => decls.get(k).uses.add(e));
  }
  // `<file>#*` is every declaration of the file; a name a file re-exports whole is its origin's.
  const byFile = new Map();
  for (const k of decls.keys()) {
    const f = k.slice(0, k.indexOf('#'));
    if (!k.includes('[')) byFile.set(f, [...(byFile.get(f) ?? []), k]);
  }
  const origin = (key, seen = new Set()) => {
    if (decls.has(key) || seen.has(key)) return decls.has(key) ? key : null;
    seen.add(key);
    const [f, n] = [key.slice(0, key.indexOf('#')), key.slice(key.indexOf('#') + 1)];
    for (const to of stars.get(f) ?? []) {
      const o = origin(`${to}#${n}`, seen);
      if (o) return o;
    }
    return null;
  };
  for (const d of decls.values()) {
    for (const u of [...d.uses]) {
      if (u.endsWith('#*')) {
        d.uses.delete(u);
        (byFile.get(u.slice(0, -2)) ?? []).forEach((k) => d.uses.add(k));
      } else if (!decls.has(u)) {
        const o = origin(u);
        d.uses.delete(u);
        if (o) d.uses.add(o);
      }
    }
  }
  return decls;
}

/** The names a top-level statement declares. */
function declaredNames(st) {
  if (ts.isVariableStatement(st)) {
    const out = [];
    const bind = (n) => {
      if (ts.isIdentifier(n)) out.push(n.text);
      else if (ts.isObjectBindingPattern(n) || ts.isArrayBindingPattern(n)) for (const e of n.elements) if (!ts.isOmittedExpression(e)) bind(e.name);
    };
    st.declarationList.declarations.forEach((d) => bind(d.name));
    return out;
  }
  if ((ts.isFunctionDeclaration(st) || ts.isClassDeclaration(st) || ts.isEnumDeclaration(st)) && st.name) return [st.name.text];
  return [];
}

/** A top-level array literal whose objects carry an `id`: its name, its elements, and whether they are screens (a `path`, `kinds`). */
function idArray(st) {
  if (!ts.isVariableStatement(st) || st.declarationList.declarations.length !== 1) return null;
  const d = st.declarationList.declarations[0];
  let init = d.initializer;
  while (init && (ts.isAsExpression(init) || ts.isSatisfiesExpression(init))) init = init.expression;
  if (!init || !ts.isArrayLiteralExpression(init) || !ts.isIdentifier(d.name)) return null;
  const objects = init.elements.filter(ts.isObjectLiteralExpression);
  const has = (o, k) => o.properties.some((p) => p.name?.getText() === k);
  if (objects.length === 0 || !objects.every((o) => has(o, 'id'))) return null;
  return { name: d.name.text, elements: init.elements, screens: objects.every((o) => has(o, 'path') && has(o, 'kinds')) };
}

function idOf(el) {
  if (!ts.isObjectLiteralExpression(el)) return undefined;
  for (const p of el.properties) if (ts.isPropertyAssignment(p) && p.name?.getText() === 'id' && ts.isStringLiteralLike(p.initializer)) return p.initializer.text;
  return undefined;
}

/** The declarations the given ones name, through others, the given ones included; `stop(key)` ones are taken but not followed. */
export function forward(decls, given, stop = () => false) {
  const out = new Set();
  const stack = [...given];
  while (stack.length) {
    const k = stack.pop();
    if (out.has(k) || !decls.has(k)) continue;
    out.add(k);
    if (stop(k) && !given.includes(k)) continue;
    for (const u of decls.get(k).uses) if (!out.has(u)) stack.push(u);
  }
  return out;
}

/** @type {WeakMap<Map<string, Decl>, Map<string, string[]>>} for each graph, the declarations that name each one directly */
const namedBy = new WeakMap();

/** The declarations that name any of the given ones, through others, the given ones included; `stop(key)` ones are not followed. */
export function users(decls, given, stop = () => false) {
  let reverse = namedBy.get(decls);
  if (!reverse) {
    namedBy.set(decls, (reverse = new Map()));
    for (const d of decls.values()) for (const u of d.uses) (reverse.get(u) ?? reverse.set(u, []).get(u)).push(d.key);
  }
  const out = new Set(given);
  const stack = [...given];
  while (stack.length) {
    const k = stack.pop();
    if (stop(k)) continue;
    for (const r of reverse.get(k) ?? []) if (!out.has(r)) out.add(r), stack.push(r);
  }
  return out;
}

/**
 * The declarations a change touched: those whose lines it added to or changed, the one of the same name (an element: of the same ID)
 * whose old lines it removed, and every one of a file it adds or deletes. A template or a stylesheet is its `#file`.
 */
export function touchedDecls(decls, c) {
  const here = [...decls.values()].filter((d) => d.file === c.path && !d.container);
  const [before, after] = [c.before(), c.after()];
  if (before === null || after === null) return new Set(here.map((d) => d.key));
  // A line that holds only a comment or nothing renders nothing.
  const added = c.added.filter(codeLines(c.path, after));
  const removed = c.removed.filter(codeLines(c.path, before));
  if (!c.path.endsWith('.ts')) return new Set(added.length || removed.length ? here.map((d) => d.key) : []);
  const out = new Set(here.filter((d) => added.some((l) => l >= d.start && l <= d.end)).map((d) => d.key));
  if (removed.length) {
    for (const d of declGraph(memoryTree({ [c.path]: before }), [c.path]).values()) {
      if (d.container || !removed.some((l) => l >= d.start && l <= d.end)) continue;
      here.filter((x) => (d.list ? x.list === d.list && d.id !== undefined && x.id === d.id : x.key === d.key)).forEach((x) => out.add(x.key));
    }
  }
  return out;
}

/**
 * Whether a line of a text holds code: a token of TypeScript (a template literal's lines included), or in a template or a stylesheet
 * anything but a comment and blanks.
 * @returns {(line: number) => boolean}
 */
export function codeLines(path, text) {
  const lines = new Set();
  if (path.endsWith('.ts')) {
    const starts = [0];
    for (let i = 0; i < text.length; i++) if (text[i] === '\n') starts.push(i + 1);
    const lineOf = (pos) => {
      let lo = 0;
      let hi = starts.length - 1;
      while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if (starts[mid] <= pos) lo = mid;
        else hi = mid - 1;
      }
      return lo + 1;
    };
    const mark = (from, to) => {
      for (let l = lineOf(from); l <= lineOf(Math.max(from, to - 1)); l++) lines.add(l);
    };
    // The tokens of the syntax tree: a scanner alone cannot tell a regular expression or a template's middle from a division or a brace.
    const visit = (n) => {
      // A doc comment is a child of what it documents; the end of the file is no token.
      if (n.kind >= ts.SyntaxKind.FirstJSDocNode && n.kind <= ts.SyntaxKind.LastJSDocNode) return;
      if (n.kind === ts.SyntaxKind.EndOfFileToken) return;
      if (n.getChildCount() === 0) mark(n.getStart(), n.end);
      else n.getChildren().forEach(visit);
    };
    parse(path, text).getChildren().forEach(visit);
    return (l) => lines.has(l);
  }
  const src = text.split('\n');
  let comment = false;
  src.forEach((raw, i) => {
    let rest = raw;
    let code = '';
    while (rest.length) {
      if (comment) {
        const end = rest.search(/\*\/|-->/);
        if (end < 0) break;
        comment = false;
        rest = rest.slice(end + (rest[end] === '*' ? 2 : 3));
        continue;
      }
      const open = rest.search(/\/\*|<!--|\/\/(?!\S*:)/);
      if (open < 0) {
        code += rest;
        break;
      }
      code += rest.slice(0, open);
      if (rest.startsWith('//', open)) break;
      comment = true;
      rest = rest.slice(open + (rest[open] === '<' ? 4 : 2));
    }
    if (code.trim()) lines.add(i + 1);
  });
  return (l) => lines.has(l);
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Routes: a screen's path, resolved through the app's route tables, to the route files and components that render it.

/**
 * @typedef {{ path: string | null, full: boolean, redirectTo: string | null, matcher: boolean, canMatch: boolean, file: string,
 *   start: number, end: number, roots: string[], children: (() => Route[]) | null }} Route
 * `roots` are the declarations the route renders: its component (a lazy one by its export, else its module whole) and what its object
 * names besides (guards, resolvers, its title's and its data's functions). `start` and `end` are the lines of its object.
 */

/** The declaration a name of a module stands for (a variable's initializer, a function, a class), through imports and re-exports. */
function lookup(tree, sources, file, name, seen = new Set()) {
  if (seen.has(`${file}#${name}`)) return null;
  seen.add(`${file}#${name}`);
  const sf = sources(file);
  if (!sf) return null;
  for (const st of sf.statements) {
    if (ts.isVariableStatement(st)) {
      for (const d of st.declarationList.declarations) if (ts.isIdentifier(d.name) && d.name.text === name && d.initializer) return { file, node: d.initializer };
    }
    if ((ts.isFunctionDeclaration(st) || ts.isClassDeclaration(st)) && st.name?.text === name) return { file, node: st };
    const clause = ts.isImportDeclaration(st) ? st.importClause?.namedBindings : ts.isExportDeclaration(st) ? st.exportClause : null;
    if (!clause || !(ts.isNamedImports(clause) || ts.isNamedExports(clause)) || !st.moduleSpecifier || !ts.isStringLiteral(st.moduleSpecifier)) continue;
    for (const el of clause.elements) {
      if (el.name.text !== name) continue;
      const to = resolveSpecifier(tree, file, st.moduleSpecifier.text);
      return to ? lookup(tree, sources, to, (el.propertyName ?? el.name).text, seen) : null;
    }
  }
  return null;
}

/** The module and the export that `() => import('x').then((m) => m.Y)` loads. */
function lazyTarget(tree, file, expr) {
  let call = null;
  const find = (n) => {
    if (!call && ts.isCallExpression(n) && n.expression.kind === ts.SyntaxKind.ImportKeyword) call = n;
    if (!call) ts.forEachChild(n, find);
  };
  find(expr);
  if (!call || !call.arguments[0] || !ts.isStringLiteral(call.arguments[0])) return null;
  const module = resolveSpecifier(tree, file, call.arguments[0].text);
  const name = /\.then\(\s*\(?\s*(\w+)\s*\)?\s*=>\s*\1\.(\w+)/.exec(expr.getText())?.[2] ?? null;
  return module ? { module, name } : null;
}

/** The routes of an array of a file: its object literals, and the arrays it spreads or names. */
function routesOf(tree, sources, file, expr, problems) {
  /** @type {Route[]} */
  const out = [];
  while (ts.isAsExpression(expr) || ts.isSatisfiesExpression(expr) || ts.isParenthesizedExpression(expr)) expr = expr.expression;
  if (ts.isIdentifier(expr)) {
    const found = lookup(tree, sources, file, expr.text);
    if (found) return routesOf(tree, sources, found.file, found.node, problems);
    problems.push(`${file}: the routes ${expr.text} are not found`);
    return out;
  }
  // A function of the routes (withServedBuild(routes)) keeps them.
  if (ts.isCallExpression(expr) && expr.arguments[0]) return routesOf(tree, sources, file, expr.arguments[0], problems);
  if (!ts.isArrayLiteralExpression(expr)) {
    problems.push(`${file}: routes that are no array (${expr.getText().slice(0, 40)})`);
    return out;
  }
  for (const el of expr.elements) {
    if (ts.isSpreadElement(el)) out.push(...routesOf(tree, sources, file, el.expression, problems));
    else if (ts.isObjectLiteralExpression(el)) out.push(routeOf(tree, sources, file, el, problems));
    else problems.push(`${file}: a route that is no object (${el.getText().slice(0, 40)})`);
  }
  return out;
}

function routeOf(tree, sources, file, obj, problems) {
  const sf = obj.getSourceFile();
  const line = (pos) => sf.getLineAndCharacterOfPosition(pos).line + 1;
  /** @type {Route} */
  const route = { path: '', full: false, redirectTo: null, matcher: false, canMatch: false, file, start: line(obj.getStart()), end: line(obj.end), roots: [], children: null };
  const named = (v) => {
    if (!ts.isIdentifier(v)) return null;
    const found = lookup(tree, sources, file, v.text);
    return found ? `${found.file}#${v.text}` : null;
  };
  /** The declarations of the file or its imports that a value names. */
  const names = (v) => {
    const out = [];
    const visit = (n) => {
      if (ts.isTypeNode(n)) return;
      const p = n.parent;
      const member = p && ((ts.isPropertyAccessExpression(p) && p.name === n) || (ts.isPropertyAssignment(p) && p.name === n));
      if (ts.isIdentifier(n) && !member) {
        const k = named(n);
        if (k) out.push(k);
      }
      ts.forEachChild(n, visit);
    };
    visit(v);
    return out;
  };
  for (const p of obj.properties) {
    if (!ts.isPropertyAssignment(p) || !p.name) continue;
    const v = p.initializer;
    switch (p.name.getText()) {
      case 'path':
        route.path = ts.isStringLiteralLike(v) ? v.text : null;
        break;
      case 'pathMatch':
        route.full = ts.isStringLiteralLike(v) && v.text === 'full';
        break;
      case 'redirectTo':
        route.redirectTo = ts.isStringLiteralLike(v) ? v.text : '';
        break;
      case 'matcher':
        route.matcher = true;
        route.roots.push(...names(v));
        break;
      case 'canMatch':
        route.canMatch = true;
        route.roots.push(...names(v));
        break;
      case 'component': {
        const k = named(v);
        if (k) route.roots.push(k);
        break;
      }
      case 'loadComponent': {
        const t = lazyTarget(tree, file, v);
        const k = t ? `${t.module}#${t.name ?? '*'}` : named(v);
        if (k) route.roots.push(k);
        else problems.push(`${file}: a loadComponent that names no module`);
        break;
      }
      case 'loadChildren': {
        const t = lazyTarget(tree, file, v);
        const found = t?.name ? lookup(tree, sources, t.module, t.name) : null;
        if (!found) problems.push(`${file}: a loadChildren whose routes are not found`);
        else route.roots.push(`${found.file}#${t.name}`);
        route.children = lazy(() => (found ? routesOf(tree, sources, found.file, found.node, problems) : []));
        break;
      }
      case 'children':
        route.children = lazy(() => routesOf(tree, sources, file, v, problems));
        break;
      default:
        route.roots.push(...names(v));
    }
  }
  return route;
}

/**
 * The chains of routes a path's segments match, as Angular's router matches them: prefix and full, parameters, `**`, relative and
 * absolute redirects, a parent whose children do not match is passed over. A custom matcher and a `canMatch` guard decide in the
 * browser: their route matches here and the routes after it are tried too, so the chains hold at least what the browser renders.
 * @returns {Route[][]}
 */
export function matchRoutes(routes, segments, rootRoutes = routes, depth = 0) {
  /** @type {Route[][]} */
  const chains = [];
  if (depth > 20) return chains;
  for (const r of routes) {
    if (r.matcher) {
      const sub = r.children === null ? [[]] : [...matchRoutes(r.children(), [], rootRoutes, depth + 1), ...matchRoutes(r.children(), segments, rootRoutes, depth + 1)];
      chains.push(...(sub.length ? sub : [[]]).map((c) => [r, ...c]));
      continue;
    }
    if (r.path === null) continue;
    if (r.path === '**') {
      if (r.redirectTo === null) chains.push([r]);
      return chains;
    }
    const parts = r.path === '' ? [] : r.path.split('/');
    if (parts.length > segments.length || !parts.every((p, i) => p.startsWith(':') || p === segments[i])) continue;
    const rest = segments.slice(parts.length);
    if (r.full && rest.length > 0) continue;
    if (r.redirectTo !== null) {
      if (r.redirectTo === '' && !r.full) continue;
      const to = r.redirectTo.split('/').filter(Boolean);
      const sub = r.redirectTo.startsWith('/') ? matchRoutes(rootRoutes, to, rootRoutes, depth + 1) : matchRoutes(routes, [...to, ...rest], rootRoutes, depth + 1);
      if (sub.length) return [...chains, ...sub];
      continue;
    }
    const sub = r.children === null ? (rest.length === 0 ? [[]] : []) : matchRoutes(r.children(), rest, rootRoutes, depth + 1);
    if (sub.length) {
      chains.push(...sub.map((c) => [r, ...c]));
      if (!r.canMatch) return chains;
    }
  }
  return chains;
}

/** The apps of web/src: their entries, global stylesheets and route tables. */
export const APPS = {
  main: { entry: 'web/src/main.ts', styles: ['web/src/styles/main.scss'], routes: ['web/src/app/app.routes.ts', 'routes'] },
  bastion: { entry: 'web/src/bastion/main.ts', styles: ['web/src/styles/main.scss'], routes: ['web/src/bastion/app.routes.ts', 'BASTION_ROUTES'] },
  docs: { entry: 'web/src/docs/main.ts', styles: ['web/src/docs/docs.scss'], routes: null },
};

/** A screen's app and route segments: `/ui/…` the main app's, `/docs/…` the manual's, another origin's `/ui/<lang>/…` the Bastion's. */
export function appOf(path) {
  const url = new URL(path, 'https://app.invalid');
  const segments = url.pathname.split('/').filter(Boolean);
  if (url.host !== 'app.invalid') return { app: 'bastion', segments: segments.slice(2) };
  if (segments[0] === 'docs') return { app: 'docs', segments: segments.slice(1) };
  return { app: 'main', segments: segments[0] === 'ui' ? segments.slice(1) : segments };
}

/** The stylesheets a stylesheet loads (`@use`, `@forward`, `@import`), itself included. */
function scssClosure(tree, roots) {
  const out = new Set();
  const stack = [...roots];
  while (stack.length) {
    const p = stack.pop();
    if (out.has(p)) continue;
    out.add(p);
    for (const m of (tree.read(p) ?? '').matchAll(/@(?:use|import|forward)\s+['"]([^'"]+)['"]/g)) {
      if (/^(sass:|@|~)/.test(m[1])) continue;
      const base = posix.normalize(posix.join(posix.dirname(p), m[1]));
      const [dir, name] = [posix.dirname(base), posix.basename(base).replace(/\.scss$/, '')];
      const to = [`${dir}/${name}.scss`, `${dir}/_${name}.scss`, `${base}/_index.scss`].find((c) => tree.read(c) !== null);
      if (to) stack.push(to);
    }
  }
  return out;
}

/**
 * The app model: the declarations of web/src, each app's shell (what its entry names, through every module, and its global
 * stylesheets) and each screen's page (what the components of the routes its path matches name, through every module).
 */
export function appModel(tree, screens) {
  const files = tree.list('web/src').filter((p) => /\.(ts|html|scss)$/.test(p) && !p.endsWith('.spec.ts') && !p.endsWith('.d.ts'));
  const decls = declGraph(tree, files);
  const problems = [];
  const parsed = new Map();
  const sources = (f) => parsed.get(f) ?? (tree.read(f) === null ? null : parsed.set(f, parse(f, tree.read(f))).get(f));
  const ofFile = (f) => [...decls.keys()].filter((k) => k.startsWith(`${f}#`) && !k.includes('['));
  /** @type {Map<string, Set<string>>} */
  const shell = new Map();
  const styles = new Map();
  const tables = new Map();
  // A route table is the pages', not the shell's: what a route names belongs to the screens its path matches.
  const routeTables = new Set(Object.values(APPS).filter((a) => a.routes).map((a) => `${a.routes[0]}#${a.routes[1]}`));
  for (const [name, app] of Object.entries(APPS)) {
    const css = scssClosure(tree, app.styles);
    styles.set(name, css);
    const reached = forward(decls, [...ofFile(app.entry), ...[...css].map((f) => `${f}#file`)], (k) => routeTables.has(k));
    routeTables.forEach((k) => reached.delete(k));
    shell.set(name, reached);
    if (!app.routes) continue;
    const found = lookup(tree, sources, app.routes[0], app.routes[1]);
    if (!found) problems.push(`${app.routes[0]}: no ${app.routes[1]}`);
    tables.set(name, found ? routesOf(tree, sources, found.file, found.node, problems) : []);
  }
  const memo = new Map();
  /** @type {Map<string, Set<string>>} */
  const page = new Map();
  /** @type {Map<string, string>} */
  const app = new Map();
  /** @type {Map<Route, Set<string>>} each matched route, with the screens whose path it matches */
  const routes = new Map();
  for (const s of screens) {
    const { app: a, segments } = appOf(s.path);
    app.set(s.id, a);
    const roots = new Set();
    if (tables.has(a)) {
      const chains = matchRoutes(tables.get(a), segments);
      if (chains.length === 0) problems.push(`the screen ${s.id}: no route matches ${s.path}`);
      for (const c of chains) {
        for (const r of c) {
          for (const k of r.roots) (k.endsWith('#*') ? ofFile(k.slice(0, -2)) : [k]).forEach((x) => roots.add(x));
          (routes.get(r) ?? routes.set(r, new Set()).get(r)).add(s.id);
        }
      }
    }
    const key = [...roots].sort().join('|');
    if (!memo.has(key)) memo.set(key, forward(decls, [...roots]));
    page.set(s.id, memo.get(key));
  }
  /** The screens of the innermost matched routes whose objects hold one of the lines of a file. */
  const routed = (file, lines) => {
    const out = new Set();
    for (const l of lines) {
      const holding = [...routes.keys()].filter((r) => r.file === file && l >= r.start && l <= r.end);
      const inner = holding.filter((r) => !holding.some((o) => o !== r && o.start >= r.start && o.end <= r.end));
      inner.forEach((r) => routes.get(r).forEach((id) => out.add(id)));
    }
    return out;
  };
  return { decls, shell, styles, page, app, routed, problems };
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Global stylesheets: the rules a change touched, and the marks they need.

/** For each line of a stylesheet, the headers of the blocks it stands in (a selector list or an at-rule), outermost first. */
export function scssBlocks(text) {
  const out = [];
  const stack = [];
  let pending = '';
  let comment = false;
  for (const raw of text.split('\n')) {
    let line = '';
    for (let i = 0; i < raw.length; i++) {
      if (comment) {
        if (raw.startsWith('*/', i)) (comment = false), i++;
        continue;
      }
      if (raw.startsWith('/*', i)) (comment = true), i++;
      else if (raw.startsWith('//', i) && raw[i - 1] !== ':') break;
      else line += raw[i];
    }
    const before = [...stack];
    for (const ch of line) {
      if (ch === '{') {
        stack.push(pending.trim());
        pending = '';
      } else if (ch === '}') {
        stack.pop();
        pending = '';
      } else if (ch === ';') pending = '';
      else pending += ch;
    }
    pending += ' ';
    // A line stands in the blocks open at its start and in those it opens: `.a {` is the rule `.a`, `}` the rule it closes.
    out.push(stack.length > before.length ? [...stack] : before);
  }
  return out;
}

/**
 * The selectors of a chain of block headers, nesting and `&` resolved, each with the classes and custom elements it names; null for
 * a chain that is not a rule of elements (outside every rule, in a mixin, a function or a font face).
 */
export function selectorMarks(chain) {
  let selectors = [''];
  for (const header of chain) {
    if (header.startsWith('@')) {
      if (/^@(media|supports|layer|container)\b/.test(header)) continue;
      return null;
    }
    const parts = header.split(',').map((p) => p.trim()).filter(Boolean);
    selectors = selectors.flatMap((s) => parts.map((p) => (p.includes('&') ? p.replaceAll('&', s) : `${s} ${p}`.trim())));
  }
  if (selectors.every((s) => s === '')) return null;
  return selectors.map((s) => {
    const bare = s.replace(/\[[^\]]*\]/g, ' ');
    return { selector: s, marks: [...[...bare.matchAll(/\.(-?[_a-zA-Z][\w-]*)/g)].map((m) => `.${m[1]}`), ...[...bare.matchAll(/(?:^|[\s>+~(])(quader-[\w-]+)/g)].map((m) => m[1])] };
  });
}

/**
 * The rules of a global stylesheet a change touched: for each changed line that is not blank or a comment, the selectors it stands
 * in, on both sides. A line outside every rule and a rule that names no class or custom element make the change `global`.
 */
export function touchedRules(c) {
  const rules = new Map();
  let global = null;
  const side = (text, lines) => {
    if (text === null) return;
    const blocks = scssBlocks(text);
    const src = text.split('\n');
    for (const l of new Set(lines)) {
      const line = src[l - 1];
      if (line === undefined || /^\s*(\/\/.*|\/\*.*|\*.*)?$/.test(line)) continue;
      const selectors = selectorMarks(blocks[l - 1] ?? []);
      if (!selectors) global ??= `line ${l}: ${line.trim().slice(0, 60)}`;
      else for (const s of selectors) (s.marks.length ? rules.set(s.selector, s) : (global ??= `the rule ${s.selector}`));
    }
  };
  side(c.before(), c.removed);
  side(c.after(), c.added);
  return { rules: [...rules.values()], global };
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Translations: the units whose words changed, and where they stand.

/** The units of a translation file: per ID its source, its target and its location notes (`web/<file>` and line). */
export function xlfUnits(text) {
  const units = new Map();
  for (const m of (text ?? '').matchAll(/<unit id="([^"]+)">([\s\S]*?)<\/unit>/g)) {
    units.set(m[1], {
      source: /<source>([\s\S]*?)<\/source>/.exec(m[2])?.[1] ?? '',
      target: /<target>([\s\S]*?)<\/target>/.exec(m[2])?.[1] ?? null,
      // A note names a file and the line of a use, or the lines where it starts and ends: `src/app/x.ts:12`, `src/app/x.ts:12,14`.
      at: [...m[2].matchAll(/<note category="location">([^:<]+):([\d,]+)<\/note>/g)].flatMap((n) => n[2].split(',').map((l) => ({ file: `web/${n[1]}`, line: Number(l) }))),
    });
  }
  return units;
}

/** The IDs whose words (`source` or `target`) differ between two versions of a translation file, each with its new locations. */
export function changedUnits(before, after, part) {
  const a = xlfUnits(before);
  const b = xlfUnits(after);
  const out = new Map();
  for (const id of new Set([...a.keys(), ...b.keys()])) {
    const [x, y] = [a.get(id), b.get(id)];
    if (x && y && x[part] === y[part]) continue;
    // A unit that is gone stood where its declaration stood: the old notes, matched by the declaration's name below.
    out.set(id, y ? y.at : x.at.map((l) => ({ ...l, old: true })));
  }
  return out;
}

// ---------------------------------------------------------------------------------------------------------------------------------
// The render harness: its declarations, and the screens and shots that use them.

export const HARNESS = 'web/e2e/renders';
/** The declarations whose users are not followed: the docs shots' comparison stands for every shot, not for the run that calls it. */
const COMPARISON = [`${HARNESS}/docs-shots.ts#staleDocsShots`, `${HARNESS}/docs-shots.ts#ariaOf`];
/** The harness files whose declarations are followed: its modules, render.spec.ts, the walks' texts; not the fixtures' specs. */
export const harnessFile = (p) => (p.startsWith(`${HARNESS}/`) && p.endsWith('.ts') && (!p.endsWith('.spec.ts') || p === `${HARNESS}/render.spec.ts`)) || p === 'web/e2e/texts.ts';

/** The declarations of the render harness. */
export const harnessDecls = (tree) => declGraph(tree, tree.list('web/e2e').filter(harnessFile));

/**
 * The screens of each element of screens.ts's `screens` (and of the arrays of screens it spreads), against the screens as they load:
 * an element with a literal ID is that screen, a spread of an array of such elements its elements, an object whose ID is built one
 * screen in order, and a spread of a generated list the screens that stand between the known ones around it.
 * @returns {Map<string, string[]>}
 */
export function alignScreens(decls, ids) {
  const result = new Map();
  const at = new Map(ids.map((id, i) => [id, i]));
  const elementsOf = (list) => [...decls.values()].filter((d) => d.list === list).sort((a, b) => a.start - b.start);
  /** The known screens of an element, in order: its ID, or the IDs of the screens of an array it spreads (each placed itself). */
  const known = (d) => {
    if (d.id !== undefined) return at.has(d.id) ? [d.id] : [];
    const inner = d.spread && decls.get(d.spread)?.container === 'screens' ? elementsOf(d.spread) : [];
    if (inner.length === 0 || inner.some((x) => x.id === undefined)) return [];
    inner.filter((x) => at.has(x.id)).forEach((x) => result.set(x.key, [x.id]));
    return inner.map((x) => x.id).filter((id) => at.has(id));
  };
  let pos = 0;
  /** @type {{ key: string, many: boolean }[]} the elements of unknown screens since the last known one */
  let gap = [];
  const close = (until) => {
    const span = ids.slice(pos, until);
    const many = gap.filter((g) => g.many);
    if (many.length > 1) gap.forEach((g) => result.set(g.key, span));
    else {
      const split = many.length ? gap.indexOf(many[0]) : gap.length;
      const after = gap.slice(split + 1);
      gap.slice(0, split).forEach((g, i) => result.set(g.key, span.slice(i, i + 1)));
      after.forEach((g, i) => result.set(g.key, span.slice(span.length - after.length + i, span.length - after.length + i + 1)));
      if (many.length) result.set(many[0].key, span.slice(split, span.length - after.length));
    }
    gap = [];
    pos = until;
  };
  for (const d of elementsOf(SCREENS)) {
    const k = known(d);
    if (k.length) {
      close(Math.min(...k.map((id) => at.get(id))));
      result.set(d.key, k);
      pos = Math.max(pos, ...k.map((id) => at.get(id) + 1));
    } else gap.push({ key: d.key, many: !d.object });
  }
  close(ids.length);
  return result;
}

/** The marks the walk of each screen names: of its element and of every declaration it uses, through others. */
export function screenMarks(decls, aligned) {
  /** @type {Map<string, Set<string>>} */
  const out = new Map();
  for (const [key, ids] of aligned) {
    // A generated list's element says nothing of one screen's walk.
    if (ids.length !== 1) continue;
    const marks = out.get(ids[0]) ?? new Set();
    for (const k of forward(decls, [key], (x) => decls.get(x)?.container !== undefined)) decls.get(k).marks.forEach((m) => marks.add(m));
    out.set(ids[0], marks);
  }
  return out;
}

// ---------------------------------------------------------------------------------------------------------------------------------
// The derivation.

/**
 * @typedef {{ id: string, path: string, kinds: readonly string[], de?: boolean | readonly string[], walk?: unknown }} Screen
 * @typedef {{ id: string, screen: string, kind: string, state: string, region: string }} Shot
 * @typedef {{ what: string, lang: 'both' | 'de', screens: Set<string> | 'all', shots: Set<string>, sample: boolean, first?: boolean, near: string[] }} Reason
 * `sample`: the reason reaches the shell, where its walks name not every screen that shows it; it renders one screen at least.
 * `first`: the screens whose own entries changed, taken before every other reason when the budget is short.
 * `near`: of its screens those made to show what changed, the nearest first.
 */

/** The files outside web/ that make the documentation site's pages. */
const DOCS_SITE = [/^docs\/manual\/(?!shots\/)/, /^internal\/manual\//];
/** The files that build every app (its dependencies, its configuration, its page, its static files) and that run every render. */
const BUILD = [/^web\/(package(-lock)?\.json|angular\.json|tsconfig(\.(app|bastion|docs))?\.json|proxy\.conf\.mjs|scripts\/build-embed\.mjs)$/, /^web\/src\/index\.html$/, /^web\/public\//];
const RUN = [/^deploy\/ui-dev\//, /^web\/e2e\/playwright\.renders\.config\.ts$/];

/** Whether a change of a package.json changes its scripts alone, which no build and no render runs. */
function onlyScripts(c) {
  const read = (text) => {
    try {
      const fields = JSON.parse(text ?? 'null') ?? {};
      delete fields.scripts;
      return JSON.stringify(fields);
    } catch {
      return null;
    }
  };
  const [a, b] = [read(c.before()), read(c.after())];
  return a !== null && a === b;
}

/** The docs shots whose region holds a part of the shell: the whole page, or `main` with the legal footer at its end. */
const shellShot = (s) => s.region === 'body' || s.region === 'main';

/** The neighbouring words of a file's name in pairs, as an ID holds them: `malware-mark.ts` gives `malware-mark`. */
const wordPairs = (file) => {
  const words = posix.basename(file).replace(/\.\w+$/, '').split(/[-._]+/).filter(Boolean);
  return words.slice(1).map((w, i) => `${words[i]}-${w}`);
};

/**
 * The reasons a range selects screens for, one per changed file (and per file of changed German words): what changed, in which
 * language, and which screens (or every screen) and docs shots it reaches.
 * @param {{ tree: Tree, changes: Change[], screens: Screen[], shots: Shot[] }} input
 */
export function reasons({ tree, changes, screens, shots }) {
  const model = appModel(tree, screens);
  const { decls, shell, styles, page, app: appOfScreen, routed, problems } = model;
  const routeTables = new Set(Object.values(APPS).filter((a) => a.routes).map((a) => `${a.routes[0]}#${a.routes[1]}`));
  /** A reach with the screens of the routes that hold the lines of a file added. */
  const withRoutes = (r, file, lines) => {
    const ids = routed(file, lines);
    return ids.size ? { ...r, screens: new Set([...r.screens, ...ids]) } : r;
  };
  const harness = harnessDecls(tree);
  const aligned = alignScreens(harness, screens.map((s) => s.id));
  const walks = screenMarks(harness, aligned);
  const component = (k) => decls.get(k)?.component === true;
  const carriers = new Map();
  /** The files whose declarations carry a mark. */
  const carrying = (m) => carriers.get(m) ?? carriers.set(m, new Set([...decls.values()].filter((d) => d.marks.has(m)).map((d) => d.file))).get(m);
  const globalStyles = new Set([...styles.get('main'), ...styles.get('bastion')]);
  /** The marks that tell a component from others: at most DISTINCT files carry them. */
  const telling = (marks) => [...marks].filter((m) => carrying(m).size <= DISTINCT);
  /** The marks of a component: its class's (an inline template and the selector among them), its template's and its stylesheet's. */
  const marksOfPart = (k) => [...decls.get(k).marks, ...[...decls.get(k).uses].filter((u) => u.endsWith('#file')).flatMap((u) => [...decls.get(u).marks])];
  /**
   * The near screens of a reason, of those it reaches, in groups: the walk names a telling mark on a changed line; the walk names one of a
   * touched declaration; the ID holds two neighbouring words of the file's name; and where no touched declaration has a telling mark (a
   * function, a table of words), the walk names one of the components that use them, the nearest ones. Within a group the screens that
   * name the most marks come first, then by ID.
   */
  const nearOf = (ids, file, lineMarks, keys) => {
    const own = keys.flatMap((k) => telling(decls.get(k).marks));
    const around = own.length ? [] : [...users(decls, keys, component)].filter(component);
    const words = wordPairs(file).map((w) => new RegExp(`(^|-)${w}`));
    const naming = (marks) => {
      const of = new Set(marks);
      return (id) => [...(walks.get(id) ?? [])].filter((m) => of.has(m)).length;
    };
    const groups = [naming(telling(lineMarks)), naming(own), (id) => (words.some((w) => w.test(id)) ? 1 : 0), naming(telling(around.flatMap(marksOfPart)))];
    const placed = [];
    for (const id of ids) {
      const counts = groups.map((count) => count(id));
      const group = counts.findIndex((n) => n > 0);
      if (group >= 0) placed.push({ id, group, n: counts[group] });
    }
    return placed.sort((a, b) => a.group - b.group || b.n - a.n || a.id.localeCompare(b.id)).map((x) => x.id);
  };
  /** The marks on the given lines of a text that hold code. */
  const marksOn = (path, text, lines) => {
    if (text === null) return [];
    const [src, code] = [text.split('\n'), codeLines(path, text)];
    return [...new Set(lines)].filter(code).flatMap((l) => [...marksOf(src[l - 1])]);
  };

  /**
   * The screens and shots a set of declarations reaches: the screens whose page reaches one; for one of a shell, the screens whose
   * walks name a component of the shell that uses it, and the shots that show the shell.
   */
  const reach = (keys) => {
    const out = { screens: new Set(), shots: new Set(), sample: false, parts: new Set() };
    for (const s of screens) if (keys.some((k) => page.get(s.id).has(k))) out.screens.add(s.id);
    for (const [a, reached] of shell) {
      const inShell = keys.filter((k) => reached.has(k));
      if (inShell.length === 0) continue;
      const onApp = screens.filter((s) => appOfScreen.get(s.id) === a);
      if (a === 'docs') {
        onApp.forEach((s) => out.screens.add(s.id));
        continue;
      }
      // The shell's components that use what changed, the nearest ones: a component stands for the components it holds.
      const parts = [...users(decls, inShell, (k) => component(k) && !inShell.includes(k))].filter((k) => component(k) && reached.has(k));
      parts.forEach((k) => out.parts.add(k));
      const marks = new Set(telling(parts.flatMap(marksOfPart)));
      for (const s of onApp) if ([...(walks.get(s.id) ?? [])].some((m) => marks.has(m))) out.screens.add(s.id);
      for (const s of shots) if (shellShot(s) && appOfScreen.get(s.screen) === a) out.shots.add(s.id);
      out.sample = true;
    }
    return out;
  };

  /** @type {Reason[]} */
  const out = [];
  const germanScreens = new Set(screens.filter((s) => s.de).map((s) => s.id));
  const push = (what, lang, r, near = () => []) => {
    const parts = r.parts ? [...r.parts].map((k) => k.slice(k.indexOf('#') + 1)) : [];
    const note = parts.length ? ` (in the shell: ${parts.slice(0, 3).join(', ')}${parts.length > 3 ? ', …' : ''})` : '';
    if (r.screens === 'all' || r.screens.size || r.shots.size || r.sample) out.push({ what: `${what}${note}`, lang, screens: r.screens, shots: r.shots, sample: r.sample, first: r.first === true, near: r.screens === 'all' ? [] : near(r.screens).filter((id) => lang !== 'de' || germanScreens.has(id)) });
  };
  const all = { screens: 'all', shots: new Set(), sample: false };
  /** The declaration of a file that holds a line, on the new side or (`old`) by its name on the old one. */
  const at = (c, file, line, old) => {
    if (!old) return [...decls.values()].filter((d) => d.file === file && !d.container && line >= d.start && line <= d.end).map((d) => d.key);
    const before = c?.before?.() ?? null;
    if (before === null) return [];
    return [...declGraph(memoryTree({ [file]: before }), [file]).values()].filter((d) => line >= d.start && line <= d.end && decls.has(d.key)).map((d) => d.key);
  };
  const byPath = new Map(changes.map((c) => [c.path, c]));
  const touchedApp = new Set();
  const harnessTouched = new Set();
  const messages = new Set();
  const outside = [];

  for (const c of changes) {
    const p = c.path;
    if (/^web\/src\/locale\/messages(\.de)?\.xlf$/.test(p)) continue;
    if (p.startsWith('web/src/') && globalStyles.has(p)) {
      const { rules, global } = touchedRules(c);
      if (global) push(`${p}, ${global}: a global style`, 'both', all);
      for (const r of global ? [] : rules) {
        // Every class and custom element of a selector is on the element or around it: the screens of each, intersected.
        const missing = r.marks.find((m) => carrying(m).size === 0);
        if (missing) {
          push(`${p}, the rule ${r.selector}: no template carries ${missing}`, 'both', all);
          continue;
        }
        const each = r.marks.map((m) => reach([...decls.values()].filter((d) => d.marks.has(m)).map((d) => d.key)));
        const both = each.reduce((x, y) => ({
          screens: new Set([...x.screens].filter((s) => y.screens.has(s))),
          shots: new Set([...x.shots].filter((s) => y.shots.has(s))),
          sample: x.sample && y.sample,
          parts: new Set([...x.parts, ...y.parts]),
        }));
        push(`${p}, the rule ${r.selector}`, 'both', both, (ids) => nearOf(ids, p, r.marks, []));
      }
    } else if (p.startsWith('web/src/') && [...decls.values()].some((d) => d.file === p)) {
      const keys = [...touchedDecls(decls, c)];
      keys.forEach((k) => touchedApp.add(k));
      const after = c.after();
      push(p, 'both', withRoutes(reach(keys), p, after === null ? [] : c.added.filter(codeLines(p, after))), (ids) =>
        nearOf(ids, p, [...marksOn(p, after, c.added), ...marksOn(p, c.before(), c.removed)], keys.filter((k) => !routeTables.has(k))),
      );
    } else if (BUILD.some((r) => r.test(p)) && !(p === 'web/package.json' && onlyScripts(c))) {
      push(`${p}, the build of the apps`, 'both', all);
    } else if (RUN.some((r) => r.test(p))) {
      push(`${p}, the render run`, 'both', all);
    } else if (DOCS_SITE.some((r) => r.test(p))) {
      push(`${p}, the manual's site`, 'both', { screens: new Set(screens.filter((s) => appOfScreen.get(s.id) === 'docs').map((s) => s.id)), shots: new Set(), sample: false });
    } else if (/^docs\/manual\/shots\//.test(p)) {
      const id = /^docs\/manual\/shots\/([^./]+)\./.exec(p)?.[1];
      if (id && shots.some((s) => s.id === id)) push(`the committed docs shot ${id}`, 'both', { screens: new Set(), shots: new Set([id]), sample: false });
    } else if (harnessFile(p)) {
      touchedDecls(harness, c).forEach((k) => harnessTouched.add(k));
    } else if (!p.startsWith('web/src/locale/')) {
      outside.push(p);
    }
  }

  // The words: a unit whose declaration a reason in both languages reaches already (a change of its file, its English words) is that
  // reason's; the others, per file.
  const covered = new Set(touchedApp);
  for (const [p, part, lang] of [['web/src/locale/messages.xlf', 'source', 'both'], ['web/src/locale/messages.de.xlf', 'target', 'de']]) {
    const c = byPath.get(p);
    if (!c) continue;
    const perFile = new Map();
    for (const [id, locations] of changedUnits(c.before(), c.after(), part)) {
      messages.add(id);
      const keys = locations.flatMap((l) => at(byPath.get(l.file), l.file, l.line, l.old));
      // A route table's message is its route's (below), which no change of another line of the table covers.
      if (keys.length && keys.every((k) => covered.has(k) && !routeTables.has(k))) continue;
      if (lang === 'both') keys.forEach((k) => covered.add(k));
      const file = locations[0]?.file ?? 'no file';
      const entry = perFile.get(file) ?? perFile.set(file, { ids: [], keys: new Set(), lines: [] }).get(file);
      entry.ids.push(id);
      keys.forEach((k) => entry.keys.add(k));
      for (const l of locations) if (!l.old && l.file === file) entry.lines.push(l.line);
    }
    for (const [file, { ids, keys, lines }] of perFile) {
      const what = `${lang === 'de' ? 'German' : 'English'} words of ${ids.length === 1 ? `the message ${ids[0]}` : `${ids.length} messages (${ids.slice(0, 2).join(', ')}, …)`} in ${file}`;
      push(what, lang, keys.size ? withRoutes(reach([...keys]), file, lines) : all, (ids) => nearOf(ids, file, marksOn(file, tree.read(file), lines), [...keys].filter((k) => !routeTables.has(k))));
    }
  }

  // The harness: what a change touched, the walks that find a control by a changed message, and every declaration that uses them; an
  // element of the screens or the shots is used by no declaration (it reaches its own screen or shot), the comparison's users are not
  // followed.
  for (const d of harness.values()) if ([...d.messages].some((m) => messages.has(m))) harnessTouched.add(d.key);
  const stop = (k) => COMPARISON.includes(k);
  // A declaration by its file and name; an element of the screens or the shots by its ID.
  const name = (k) => {
    const d = harness.get(k);
    const file = k.slice(0, k.indexOf('#')).replace(/^web\/e2e\/(renders\/)?/, '').replace(/\.ts$/, '');
    return d?.list && d.id !== undefined ? `${file}:${d.id}` : `${file}:${k.slice(k.indexOf('#') + 1)}`;
  };
  const groups = new Map();
  for (const k of harnessTouched) {
    const reached = users(harness, [k], stop);
    const kind = [...reached].some((x) => /\/(setup|teardown)\.ts#/.test(x))
      ? 'seed'
      : [...reached].some((x) => x.startsWith(`${HARNESS}/render.spec.ts#`))
        ? 'run'
        : 'screens';
    const g = groups.get(kind) ?? groups.set(kind, { names: [], reached: new Set() }).get(kind);
    g.names.push(name(k));
    reached.forEach((x) => g.reached.add(x));
  }
  const list = (names, n) => `${names.slice(0, n).join(', ')}${names.length > n ? `, and ${names.length - n} more` : ''}`;
  if (groups.has('seed')) push(`the render seed: ${list(groups.get('seed').names, 4)}`, 'both', all);
  if (groups.has('run')) push(`the render run: ${list(groups.get('run').names, 4)}`, 'both', all);
  const comparison = [...groups.values()].flatMap((g) => [...g.reached]).some((k) => COMPARISON.includes(k));
  if (comparison) push(`the docs shots' comparison`, 'both', { screens: new Set(), shots: new Set(shots.map((s) => s.id)), sample: false });
  if (groups.has('screens')) {
    const set = { screens: new Set(), shots: new Set(), sample: false };
    for (const k of groups.get('screens').reached) {
      for (const id of aligned.get(k) ?? []) set.screens.add(id);
      const d = harness.get(k);
      if (d?.list === SHOTS && d.id) set.shots.add(d.id);
    }
    push(`the render harness: ${list(groups.get('screens').names, 4)}`, 'both', { ...set, first: true });
  }
  return { reasons: out, problems, outside };
}

/** The pairs a language renders a screen as: every kind of user in English, the kinds of `de` in German. */
export function pairsOf(screen, lang) {
  if (lang === 'en') return screen.kinds.map((k) => `${screen.id} as ${k}`);
  if (!screen.de) return [];
  return (Array.isArray(screen.de) ? screen.de : screen.kinds).map((k) => `${screen.id} as ${k}`);
}

/**
 * The selection: the pairs of screen and kind of user each language renders and the docs shots the English pass checks, with a line
 * per reason. Every docs shot of a reached screen renders as its kind of user, outside the budget: a stale shot turns the push red,
 * whose run costs more than the shot's seconds. Within the budget every reached screen renders as each of its kinds. Past it, each step
 * while it fits: the reasons of the screens whose own entries changed, whole; the near screens, one of each reason in turn, as every
 * kind of user and in both languages; the other reasons, whole, the smallest first; the cheapest screen of every reason none of whose
 * screens renders yet (a reason of the shell renders one at least), which the two steps before it leave room for and which renders
 * even without; a spread of the screens that were cut.
 */
export function select({ reasons: rs, screens, shots, budgetMinutes = 20, cost = COST }) {
  const byId = new Map(screens.map((s) => [s.id, s]));
  const ids = (r) => (r.screens === 'all' ? screens.map((s) => s.id) : [...r.screens]);
  const reached = new Set(rs.filter((r) => r.lang !== 'de').flatMap(ids));
  const named = new Set(rs.flatMap((r) => [...r.shots]));
  const chosen = shots.filter((s) => reached.has(s.screen) || named.has(s.id));
  const shotPairs = new Set(chosen.map((s) => `${s.screen} as ${s.kind}`));
  /** The minutes of the budget: every pair but the docs shots', and the start of each pass that runs. */
  const minutes = (sel) => {
    const pairs = [...sel.en].filter((x) => !shotPairs.has(x)).length + sel.de.size;
    const passes = (sel.en.size ? 1 : 0) + (sel.de.size ? 1 : 0);
    return (pairs * cost.secondsPerPair + passes * cost.secondsPerPass) / 60;
  };
  /** The pairs of screens in the languages of a reason: both, or German for German words. */
  const pairs = (r, of) => ({ en: r.lang === 'de' ? [] : of.flatMap((id) => pairsOf(byId.get(id), 'en')), de: of.flatMap((id) => pairsOf(byId.get(id), 'de')) });
  const plus = (sel, p) => ({ en: new Set([...sel.en, ...p.en]), de: new Set([...sel.de, ...p.de]) });
  const rendered = (sel) => ({ en: new Set([...sel.en].map(screenOf)), de: new Set([...sel.de].map(screenOf)) });
  /** Whether a screen renders in the language of a reason: in English for one of both languages, in German for one of German words. */
  const renders = (done, id, r) => (r.lang === 'de' ? done.de : done.en).has(id);
  /** Whether a screen renders as all a reason asks for: every kind of user, in both languages or in German. */
  const whole = (sel, id, r) => {
    const p = pairs(r, [id]);
    return p.en.every((x) => sel.en.has(x)) && p.de.every((x) => sel.de.has(x));
  };
  const shotsOf = (r) => chosen.filter((s) => r.shots.has(s.id) || (r.lang !== 'de' && (r.screens === 'all' || r.screens.has(s.screen)))).map((s) => s.id);
  /** @type {{ en: Set<string>, de: Set<string> }} */
  let sel = { en: new Set(shotPairs), de: new Set() };
  const full = rs.reduce((x, r) => plus(x, pairs(r, ids(r))), sel);
  const fits = minutes(full) <= budgetMinutes;
  const order = rs
    .map((r, i) => ({ r, i, n: pairs(r, ids(r)).en.length + pairs(r, ids(r)).de.length }))
    .sort((a, b) => a.n - b.n || a.i - b.i)
    .map(({ r }) => r);
  // The one screen a reason renders at least, and the screens any of which stands for it. A reason of the shell whose walks name none of
  // its parts takes a screen of its docs shots, or any.
  const least = order.map((r) => {
    const of = ids(r).length ? ids(r) : r.sample ? shotsOf(r).map((id) => shots.find((s) => s.id === id).screen) : [];
    return { r, of, cheapest: cheapestOf(of.length || !r.sample ? of : screens.map((s) => s.id), byId, r) };
  });
  /** A selection with the one screen of every reason none of whose screens it renders. */
  const withLeast = (from) => {
    const next = { en: new Set(from.en), de: new Set(from.de) };
    const done = rendered(from);
    for (const { r, of, cheapest } of least) {
      if (!cheapest || of.some((id) => renders(done, id, r))) continue;
      const [lang, pair] = cheapest;
      next[lang].add(pair);
      done[lang].add(screenOf(pair));
    }
    return next;
  };
  if (fits) sel = withLeast(full);
  else {
    /** Takes screens of a reason whole when they fit, with room for `beside` what else has to render. */
    const take = (r, of, beside = withLeast) => {
      const trial = plus(sel, pairs(r, of));
      const ok = minutes(beside(trial)) <= budgetMinutes;
      if (ok) sel = trial;
      return ok;
    };
    /** Takes one screen of each queue in turn; one that does not fit ends its queue: the next would cost as much, as often as not. */
    const inTurn = (queues, done) => {
      for (let open = queues.filter((q) => q.todo.length); open.length; open = open.filter((q) => q.todo.length)) {
        for (const q of open) {
          while (q.todo.length && done(q.todo[0], q.r)) q.todo.shift();
          if (q.todo.length && !take(q.r, [q.todo.shift()])) q.todo = [];
        }
      }
    };
    for (const r of order) if (r.first) take(r, ids(r), (x) => x);
    inTurn(order.map((r) => ({ r, todo: [...r.near] })), (id, r) => whole(sel, id, r));
    for (const r of order) take(r, ids(r));
    sel = withLeast(sel);
    // What the budget leaves is filled with the other screens of the reasons that were cut, spread over each reason's screens in the
    // order of their IDs (which groups them by area and format): a representative set, not the first ones.
    const done = rendered(sel);
    inTurn(order.map((r) => ({ r, todo: spread(ids(r).filter((id) => !renders(done, id, r)).sort()) })), (id, r) => renders(rendered(sel), id, r));
  }
  const done = rendered(sel);
  return {
    en: sel.en,
    de: sel.de,
    shots: new Set(chosen.map((s) => s.id)),
    shotPairs: shotPairs.size,
    shotMinutes: (shotPairs.size * cost.secondsPerPair) / 60,
    minutes: minutes(sel),
    full: minutes(full),
    cut: !fits,
    lines: rs.map((r) => ({
      what: r.what,
      lang: r.lang,
      screens: ids(r).length,
      rendered: ids(r).filter((id) => renders(done, id, r)).length,
      near: r.near.length,
      nearLeft: r.near.filter((id) => !whole(sel, id, r)),
      shots: shotsOf(r),
    })),
  };
}

/** The screen of a pair `<screen> as <kind>`. */
const screenOf = (pair) => pair.slice(0, pair.indexOf(' as '));

/** A list in an order that spreads it: its first element, its middle one, its quarters, its eighths and so on, each element once. */
export function spread(list) {
  const out = [];
  const taken = new Set();
  for (let step = list.length; out.length < list.length; step = Math.max(1, step >> 1)) {
    for (let i = 0; i < list.length; i += step) if (!taken.has(i)) taken.add(i), out.push(list[i]);
  }
  return out;
}

/**
 * The cheapest of the screens, as the language and the pair to render: one without a walk, then the fewest kinds of user, as its first
 * kind (in German for a German reason); null for none.
 */
function cheapestOf(candidates, byId, r) {
  const cost = (s) => (s.walk ? 100 : 0) + s.kinds.length;
  const s = candidates.map((id) => byId.get(id)).filter((x) => r.lang !== 'de' || pairsOf(x, 'de').length).sort((a, b) => cost(a) - cost(b) || a.id.localeCompare(b.id))[0];
  if (!s) return null;
  return r.lang === 'de' ? ['de', pairsOf(s, 'de')[0]] : ['en', `${s.id} as ${s.kinds[0]}`];
}

/** The Playwright grep of a set of pairs: the tests of render.spec.ts titled `<screen> as <kind>`, exactly; null for none. */
export function grepOf(pairs) {
  if (pairs.size === 0) return null;
  const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  // Playwright tests a grep against the project, the file, the titles and the tags joined by spaces: the file before the title keeps
  // out the measurements of other files whose titles end the same (live-cost.spec.ts), the tag after it a longer screen ID.
  return `render\\.spec\\.ts (${[...pairs].sort().map(esc).join('|')}) @`;
}

/**
 * The grep of the docs shots' comparison alone (docs-shots.spec.ts with UI_DOCS_SHOTS=check), which `make ui-renders GREP=…` adds to a
 * grep chosen by hand: the shots a change reaches are compared even where the screens chosen leave their screens out.
 */
export function shotsGrepOf(ids) {
  if (ids.size === 0) return null;
  const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return `docs-shots\\.spec\\.ts docs shot (${[...ids].sort().map(esc).join('|')}) @`;
}

// ---------------------------------------------------------------------------------------------------------------------------------
// The screens and shots as they load: screens.ts and docs-shots.ts bundled by esbuild, with Playwright's test API stubbed.

/** The screens of screens.ts and the shots of docs-shots.ts in a checkout, as they load. */
export async function loadScreens(treeRoot) {
  const { build } = await import('esbuild');
  const outDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'node_modules', '.cache', 'render-selection');
  mkdirSync(outDir, { recursive: true });
  const outfile = join(outDir, `screens-${process.pid}.mjs`);
  await build({
    stdin: { contents: "export { screens } from './screens';\nexport { docsShots } from './docs-shots';\n", resolveDir: join(treeRoot, HARNESS), loader: 'ts' },
    bundle: true,
    platform: 'node',
    format: 'esm',
    outfile,
    logLevel: 'silent',
    plugins: [
      {
        name: 'stub-playwright',
        setup(b) {
          // Loading screens.ts calls nothing of Playwright's: the walks are functions that are never called here.
          b.onResolve({ filter: /^@playwright\/test$/ }, () => ({ path: 'playwright', namespace: 'stub' }));
          b.onLoad({ filter: /.*/, namespace: 'stub' }, () => ({
            contents: 'const f = () => { throw new Error("a render module called Playwright while it loaded"); }; export const test = Object.assign(f, { describe: f, step: f }); export const expect = f; export const chromium = {}; export const request = {};',
            loader: 'js',
          }));
          // Each module's __dirname is its own directory: paths.ts and texts.ts find the repository and the translations by it.
          b.onLoad({ filter: /\.ts$/ }, (args) => ({
            contents: `const __dirname = ${JSON.stringify(dirname(args.path))}, __filename = ${JSON.stringify(args.path)};\n${readFileSync(args.path, 'utf8')}`,
            loader: 'ts',
          }));
        },
      },
    ],
  });
  try {
    const mod = await import(pathToFileURL(outfile).href);
    return { screens: mod.screens, shots: mod.docsShots };
  } finally {
    rmSync(outfile, { force: true });
  }
}

// ---------------------------------------------------------------------------------------------------------------------------------
// The command.

/** The near screens a selection leaves out, of every reason, sorted. */
export const nearLeft = (sel) => [...new Set(sel.lines.flatMap((l) => l.nearLeft))].sort();

/**
 * The files of --out: the greps, the report, and near-left.txt with the near screens the budget left out, an ID a line; a selection that
 * leaves none out has no such file, also where an earlier one wrote it.
 */
export function writeSelection(dir, sel, text) {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, 'grep-en.txt'), grepOf(sel.en) ?? '');
  writeFileSync(join(dir, 'grep-de.txt'), grepOf(sel.de) ?? '');
  writeFileSync(join(dir, 'grep-shots.txt'), shotsGrepOf(sel.shots) ?? '');
  writeFileSync(join(dir, 'selection.txt'), `${text}\n`);
  const left = nearLeft(sel);
  if (left.length) writeFileSync(join(dir, 'near-left.txt'), `${left.join('\n')}\n`);
  else rmSync(join(dir, 'near-left.txt'), { force: true });
}

/** The report: what each language renders and what it costs within the budget, the docs shots' minutes outside it, a line per reason. */
export function report(sel, { range, problems = [], outside = [] }) {
  const out = [
    `render selection of ${range}: ${sel.en.size} pairs of screen and kind of user in English, ${sel.de.size} in German, about ${Math.round(sel.minutes)} min within the budget${sel.cut ? ` (cut from about ${Math.round(sel.full)} min)` : ''}`,
  ];
  const shotPairs = `${sel.shotPairs} pair${sel.shotPairs === 1 ? '' : 's'}`;
  if (sel.shots.size) out.push(`  the docs shots: ${sel.shots.size} checked as ${shotPairs}, about ${Math.round(sel.shotMinutes)} min outside the budget`);
  for (const l of sel.lines) {
    const n = l.screens === l.rendered ? `${l.screens} screens` : `${l.screens} screens, ${l.rendered} rendered`;
    const shots = l.shots.length ? `; docs shots ${l.shots.slice(0, 5).join(', ')}${l.shots.length > 5 ? ` and ${l.shots.length - 5} more` : ''}` : '';
    const left = l.nearLeft.length ? `${l.near - l.nearLeft.length} rendered; not rendered: ${l.nearLeft.slice(0, 8).join(', ')}${l.nearLeft.length > 8 ? `, and ${l.nearLeft.length - 8} more` : ''}` : 'all rendered';
    out.push(`  ${l.what}${l.lang === 'de' ? ' (German pass)' : ''}: ${n}${l.near ? `; near: ${l.near}, ${left}` : ''}${shots}`);
  }
  if (outside.length) out.push(`  ${outside.length} other changed files reach no screen (Go code, scripts, specs, docs): ${outside.slice(0, 3).join(', ')}${outside.length > 3 ? ', …' : ''}`);
  for (const p of problems) out.push(`  note: ${p}`);
  return out.join('\n');
}

async function main(argv) {
  const args = { base: 'origin/main', head: null, tree: null, budget: '20', out: null, json: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--json') args.json = true;
    else if (['--base', '--head', '--tree', '--budget', '--out'].includes(a) && argv[i + 1] !== undefined) args[a.slice(2)] = argv[++i];
    else throw new Error(`unknown argument ${a}; usage: render-selection.mjs [--base <rev>] [--head <rev>] [--tree <dir>] [--budget <minutes>] [--out <dir>] [--json]`);
  }
  const repo = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
  const treeRoot = args.tree ? resolve(args.tree) : repo;
  const t0 = Date.now();
  const { mergeBase, changes } = gitChanges(repo, args.base, args.head);
  const { screens, shots } = await loadScreens(treeRoot);
  const { reasons: rs, problems, outside } = reasons({ tree: dirTree(treeRoot), changes, screens, shots });
  const sel = select({ reasons: rs, screens, shots, budgetMinutes: Number(args.budget) });
  const range = `${args.base} (${mergeBase.slice(0, 9)})..${args.head ?? 'the working tree'}`;
  const text = `${report(sel, { range, problems, outside })}\n  derived in ${((Date.now() - t0) / 1000).toFixed(1)} s from ${changes.length} changed files`;
  if (args.json) {
    process.stdout.write(`${JSON.stringify({ range, en: [...sel.en].sort(), de: [...sel.de].sort(), shots: [...sel.shots].sort(), minutes: sel.minutes, shotMinutes: sel.shotMinutes, full: sel.full, cut: sel.cut, lines: sel.lines, problems }, null, 1)}\n`);
    return;
  }
  if (args.out) writeSelection(args.out, sel, text);
  process.stdout.write(`${text}\n`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2)).catch((e) => {
    process.stderr.write(`render-selection: ${e instanceof Error ? e.stack : e}\n`);
    process.exit(2);
  });
}
