// The derivation of the screens a landing renders (scripts/render-selection.mjs), against a small app held in memory: two route
// tables, a shell, a shared component, a global stylesheet, a translation file and a render harness. Each test names a change and the
// screens, the languages and the docs shots it must select, and none it must not.
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { change, codeLines, grepOf, memoryTree, parseDiff, reasons, report, select, shotsGrepOf, writeSelection } from './render-selection.mjs';

const app = {
  'web/src/main.ts': "import { App } from './app/app';\nimport { appConfig } from './app/app.config';\nbootstrapApplication(App, appConfig);\n",
  'web/src/app/app.config.ts': "import { routes } from './app.routes';\nexport const appConfig = { providers: [provideRouter(routes)] };\n",
  'web/src/app/app.ts': [
    "import { Banner } from './shared/banner';",
    '',
    "@Component({ selector: 'quader-root', imports: [Banner], templateUrl: './app.html' })",
    'export class App {}',
    '',
  ].join('\n'),
  'web/src/app/app.html': '<quader-banner></quader-banner>\n<router-outlet />\n',
  'web/src/app/shared/banner.ts': [
    "@Component({ selector: 'quader-banner', template: '<p class=\"with-stop banner\">{{ text }}</p>' })",
    'export class Banner {',
    '  text = $localize`:@@banner.text:Welcome`;',
    '}',
    '',
  ].join('\n'),
  'web/src/app/app.routes.ts': [
    "import { adminGuard } from './core/guard';",
    '',
    'export const routes = [',
    '  {',
    "    path: 'login',",
    '    title: $localize`:@@route.login:Sign in`,',
    "    loadComponent: () => import('./features/login/login').then((m) => m.Login),",
    '  },',
    '  {',
    "    path: 'admin',",
    '    canActivate: [adminGuard],',
    '    children: [',
    "      { path: 'users', title: $localize`:@@route.users:Users`, loadComponent: () => import('./features/users/user-list').then((m) => m.UserList) },",
    "      { path: 'audit', loadChildren: () => import('./features/audit/audit.routes').then((m) => m.AUDIT_ROUTES) },",
    '    ],',
    '  },',
    "  { path: '', pathMatch: 'full', redirectTo: 'admin/users' },",
    "  { path: '**', loadComponent: () => import('./features/not-found').then((m) => m.NotFound) },",
    '];',
    '',
  ].join('\n'),
  'web/src/app/core/guard.ts': 'export const adminGuard = () => true;\n',
  'web/src/app/features/login/login.ts': "@Component({ selector: 'quader-login', template: '<form class=\"login-form\"></form>' })\nexport class Login {}\n",
  'web/src/app/features/users/user-list.ts': [
    "import { ValueList } from '../../shared/value-list';",
    '',
    "@Component({ selector: 'quader-user-list', imports: [ValueList], templateUrl: './user-list.html' })",
    'export class UserList {}',
    '',
  ].join('\n'),
  'web/src/app/features/users/user-list.html': '<h1 class="users-title">Users</h1>\n<quader-value-list></quader-value-list>\n',
  'web/src/app/features/audit/audit.routes.ts': "export const AUDIT_ROUTES = [{ path: '', loadComponent: () => import('./audit-log').then((m) => m.AuditLog) }];\n",
  'web/src/app/features/audit/audit-log.ts': [
    "import { ValueList } from '../../shared/value-list';",
    '',
    "@Component({ selector: 'quader-audit-log', imports: [ValueList], template: '<table class=\"audit\"><quader-value-list /></table>' })",
    'export class AuditLog {}',
    '',
  ].join('\n'),
  'web/src/app/features/not-found.ts': "@Component({ selector: 'quader-not-found', template: '<p>Not found</p>' })\nexport class NotFound {}\n",
  'web/src/app/shared/value-list.ts': [
    "import { word } from './words';",
    '',
    "@Component({ selector: 'quader-value-list', template: '<ul class=\"value-list\"><li class=\"with-stop\">{{ w }}</li></ul>' })",
    'export class ValueList {',
    "  w = word('a');",
    '}',
    '',
  ].join('\n'),
  'web/src/app/shared/words.ts': [
    '/** The words of a code. */',
    'export function word(code: string): string {',
    '  // One word per code.',
    "  return code === 'a' ? $localize`:@@word.a:Apple` : $localize`:@@word.other:Other`;",
    '}',
    '',
  ].join('\n'),
  'web/src/styles/main.scss': [
    "@use 'tokens';",
    '',
    'body {',
    '  margin: 0;',
    '}',
    '',
    '.audit .with-stop {',
    '  white-space: nowrap;',
    '}',
    '',
    '.users-title {',
    '  // The title of the user list.',
    '  font-size: 2rem;',
    '}',
    '',
  ].join('\n'),
  'web/src/styles/_tokens.scss': '$space: 4px;\n',
  'web/src/bastion/main.ts': "import { BASTION_ROUTES } from './app.routes';\nbootstrapApplication(BASTION_ROUTES);\n",
  'web/src/bastion/app.routes.ts': 'export const BASTION_ROUTES = [];\n',
  'web/src/docs/main.ts': 'start();\n',
  'web/src/docs/docs.scss': 'main { margin: 0; }\n',
};

const harness = {
  'web/e2e/renders/screens.ts': [
    "import { auditRows } from './audit-rows';",
    '',
    'export const screens = [',
    "  { id: 'login', path: '/ui/login', kinds: ['anonymous'], de: true },",
    "  { id: 'users', path: '/ui/admin/users', kinds: ['admin', 'power'] },",
    "  { id: 'users-open', path: '/ui/admin/users', kinds: ['admin'], walk: async (page) => page.locator('quader-value-list li').click() },",
    "  { id: 'audit', path: '/ui/admin/audit', kinds: ['admin'], de: ['admin'], walk: async (page) => auditRows(page) },",
    "  { id: 'home', path: '/ui/', kinds: ['admin'] },",
    "  { id: 'missing', path: '/ui/nothing/here', kinds: ['plain'] },",
    '];',
    '',
  ].join('\n'),
  'web/e2e/renders/audit-rows.ts': "export async function auditRows(page) {\n  await page.route('**/api/audit', (r) => r.fulfill({ json: [] }));\n}\n",
  'web/e2e/renders/docs-shots.ts': [
    'export const docsShots = [',
    "  { id: 'users-list', screen: 'users', kind: 'admin', state: '', region: 'main quader-value-list' },",
    "  { id: 'sign-in', screen: 'login', kind: 'anonymous', state: '', region: 'body' },",
    '];',
    'export function ariaOf(text) {',
    '  return text;',
    '}',
    'export function staleDocsShots() {',
    "  return ariaOf('');",
    '}',
    '',
  ].join('\n'),
  'web/e2e/renders/seed.ts': 'export async function seedUsers() {\n  return 1;\n}\n',
  'web/e2e/renders/setup.ts': "import { seedUsers } from './seed';\nexport default async function setup() {\n  await seedUsers();\n}\n",
  'web/e2e/renders/render.spec.ts': "import { screens } from './screens';\nimport { staleDocsShots } from './docs-shots';\nfor (const s of screens) staleDocsShots(s);\n",
};

/** The screens and shots as they load, the same as the harness's text. */
const screens = [
  { id: 'login', path: '/ui/login', kinds: ['anonymous'], de: true },
  { id: 'users', path: '/ui/admin/users', kinds: ['admin', 'power'] },
  { id: 'users-open', path: '/ui/admin/users', kinds: ['admin'], walk: () => undefined },
  { id: 'audit', path: '/ui/admin/audit', kinds: ['admin'], de: ['admin'], walk: () => undefined },
  { id: 'home', path: '/ui/', kinds: ['admin'] },
  { id: 'missing', path: '/ui/nothing/here', kinds: ['plain'] },
];
const shots = [
  { id: 'users-list', screen: 'users', kind: 'admin', state: '', region: 'main quader-value-list' },
  { id: 'sign-in', screen: 'login', kind: 'anonymous', state: '', region: 'body' },
];

/** A translation file whose units stand where the app's messages stand. */
function xlf(units, target = false) {
  const at = (needle) => {
    for (const [file, text] of Object.entries(app)) {
      const i = text.split('\n').findIndex((l) => l.includes(needle));
      if (i >= 0) return `${file.replace(/^web\//, '')}:${i + 1}`;
    }
    throw new Error(`no message ${needle}`);
  };
  const body = Object.entries(units)
    .map(([id, words]) => `    <unit id="${id}">\n      <notes>\n        <note category="location">${at(`@@${id}:`)}</note>\n      </notes>\n      <segment>\n        <source>${target ? 'x' : words}</source>${target ? `\n        <target>${words}</target>` : ''}\n      </segment>\n    </unit>`)
    .join('\n');
  return `<?xml version="1.0" encoding="UTF-8"?>\n<xliff version="2.0" srcLang="en">\n  <file id="ngi18n" original="ng.template">\n${body}\n  </file>\n</xliff>\n`;
}
const words = { 'banner.text': 'Welcome', 'route.login': 'Sign in', 'route.users': 'Users', 'word.a': 'Apple', 'word.other': 'Other' };
const german = { 'banner.text': 'Willkommen', 'route.login': 'Anmelden', 'route.users': 'Benutzer', 'word.a': 'Apfel', 'word.other': 'Anderes' };

const base = {
  ...app,
  ...harness,
  'web/src/locale/messages.xlf': xlf(words),
  'web/src/locale/messages.de.xlf': xlf(german, true),
};

/** The reasons of a set of edits of a tree, the base one if none is named: per file, a replacement of one exact text. */
function derive(edits, on = { files: base, screens }) {
  const files = { ...on.files };
  const changes = [];
  for (const [path, [from, to]] of Object.entries(edits)) {
    const before = on.files[path] ?? null;
    const after = to === null ? null : from === null ? to : before.replace(from, to);
    assert.ok(from === null || before.includes(from), `${path} holds ${from}`);
    if (after === null) delete files[path];
    else files[path] = after;
    changes.push(change(path, before, after));
  }
  return reasons({ tree: memoryTree(files), changes, screens: on.screens, shots });
}

/**
 * The base tree with more screens, each an admin's: `walks` names each one's ID and the selector its walk names (none for a screen
 * without a walk), and `more` files the tree gets besides. The screens stand on the user list, one marked `audit` on the audit log.
 */
function withScreens(walks, more = {}) {
  const added = walks.map(({ id, walk, audit, de }) => ({ id, path: audit ? '/ui/admin/audit' : '/ui/admin/users', kinds: ['admin'], ...(de ? { de } : {}), ...(walk ? { walk } : {}) }));
  const entry = (s) => `  { id: '${s.id}', path: '${s.path}', kinds: ['admin'],${s.de ? ' de: true,' : ''}${s.walk ? ` walk: async (page) => page.locator('${s.walk}').click()` : ''} },\n`;
  const file = 'web/e2e/renders/screens.ts';
  return { files: { ...base, ...more, [file]: base[file].replace('];\n', `${added.map(entry).join('')}];\n`) }, screens: [...screens, ...added] };
}

/** A budget of so many pairs of screen and kind of user, a pair a minute. */
const pairsBudget = (n) => ({ budgetMinutes: n, cost: { secondsPerPair: 60, secondsPerPass: 0 } });

/** The screens of a language's pairs besides the docs shots' own (users, login), sorted. */
const beside = (pairs) => [...new Set([...pairs].map((x) => x.split(' as ')[0]))].filter((id) => !shots.some((s) => s.screen === id)).sort();

/** The screens of every reason of a language (`both` or `de`), sorted; `all` when a reason reaches every screen. */
function reached(r, lang = 'both') {
  const of = r.reasons.filter((x) => x.lang === lang);
  if (of.some((x) => x.screens === 'all')) return 'all';
  return [...new Set(of.flatMap((x) => [...x.screens]))].sort();
}

const shotsOf = (r) => [...new Set(r.reasons.flatMap((x) => [...x.shots]))].sort();

test('the fixture loads without problems, every screen matches a route, and an unchanged tree selects nothing', () => {
  const r = derive({});
  assert.deepEqual(r.reasons, []);
  assert.deepEqual(r.problems, []);
});

test("a component's template reaches the screens whose path matches its route, a redirect's target included", () => {
  const r = derive({ 'web/src/app/features/users/user-list.html': ['Users</h1>', 'All users</h1>'] });
  assert.deepEqual(reached(r), ['home', 'users', 'users-open']);
});

test("a lazily loaded table's component reaches only the screens of its route", () => {
  const r = derive({ 'web/src/app/features/audit/audit-log.ts': ['class="audit"', 'class="audit wide"'] });
  assert.deepEqual(reached(r), ['audit']);
});

test('a shared component reaches every page that names it, through the components that import it', () => {
  const r = derive({ 'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'] });
  assert.deepEqual(reached(r), ['audit', 'home', 'users', 'users-open']);
});

test('a function a component calls reaches the same pages as the component', () => {
  const r = derive({ 'web/src/app/shared/words.ts': ["code === 'a'", "code === 'b'"] });
  assert.deepEqual(reached(r), ['audit', 'home', 'users', 'users-open']);
});

test("a route's guard reaches the screens of the route and of its children, and no other", () => {
  const r = derive({ 'web/src/app/core/guard.ts': ['=> true', '=> false'] });
  assert.deepEqual(reached(r), ['audit', 'home', 'users', 'users-open']);
});

test("a line of a route table reaches the screens of the innermost route that holds it", () => {
  const r = derive({ 'web/src/app/app.routes.ts': ["path: 'users', title", "path: 'users', data: {}, title"] });
  assert.deepEqual(reached(r), ['home', 'users', 'users-open']);
});

test('a line that holds only a comment reaches nothing, in code and in a stylesheet', () => {
  const r = derive({
    'web/src/app/shared/words.ts': ['// One word per code.', '// One word for each code.'],
    'web/src/styles/main.scss': ['// The title of the user list.', '// The heading of the user list.'],
  });
  assert.deepEqual(r.reasons, []);
});

test('a rule of the global stylesheet reaches the screens that carry all of its classes, not those that carry one', () => {
  const r = derive({ 'web/src/styles/main.scss': ['white-space: nowrap;', 'white-space: normal;'] });
  assert.deepEqual(reached(r), ['audit']);
  const title = derive({ 'web/src/styles/main.scss': ['font-size: 2rem;', 'font-size: 3rem;'] });
  assert.deepEqual(reached(title), ['home', 'users', 'users-open']);
});

test("a rule of the global stylesheet that names no class reaches every screen", () => {
  const r = derive({ 'web/src/styles/main.scss': ['margin: 0;', 'margin: 1px;'] });
  assert.equal(reached(r), 'all');
});

test("a component of the shell reaches the docs shots that show the shell, and a screen as a sample", () => {
  const r = derive({ 'web/src/app/shared/banner.ts': ['class="with-stop banner"', 'class="with-stop banner wide"'] });
  assert.deepEqual(shotsOf(r), ['sign-in']);
  assert.ok(r.reasons.every((x) => x.sample));
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 60 });
  assert.ok(sel.en.has('login as anonymous'), [...sel.en].join(', '));
});

test("a walk that names a shell component's custom element brings its screen", () => {
  const r = derive({
    'web/src/app/shared/banner.ts': ['class="with-stop banner"', 'class="with-stop banner wide"'],
    'web/e2e/renders/screens.ts': ["locator('quader-value-list li')", "locator('quader-banner p')"],
  });
  assert.ok(r.reasons.find((x) => x.what.startsWith('web/src/app/shared/banner.ts')).screens.has('users-open'));
});

test("changed English words reach the screens of their message's declaration, in both languages", () => {
  const r = derive({ 'web/src/locale/messages.xlf': ['<source>Apple</source>', '<source>Pear</source>'] });
  assert.deepEqual(reached(r), ['audit', 'home', 'users', 'users-open']);
  assert.deepEqual(reached(r, 'de'), []);
});

test("changed German words of a route's title reach the screens of that route, in German only", () => {
  const r = derive({ 'web/src/locale/messages.de.xlf': ['<target>Anmelden</target>', '<target>Einloggen</target>'] });
  assert.deepEqual(reached(r), []);
  assert.deepEqual(reached(r, 'de'), ['login']);
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 60 });
  assert.deepEqual([...sel.de], ['login as anonymous']);
  assert.deepEqual([...sel.en], []);
});

test('a location note that names the first and the last line of a use is read as both', () => {
  const note = (lines) => `src/app/shared/words.ts:${lines}</note>\n      </notes>\n      <segment>\n        <source>`;
  const r = derive({ 'web/src/locale/messages.xlf': [`${note(4)}Apple`, `${note('99,4')}Pear`] });
  assert.deepEqual(reached(r), ['audit', 'home', 'users', 'users-open']);
});

test("a walk's helper reaches the screens whose entries use it, and no other", () => {
  const r = derive({ 'web/e2e/renders/audit-rows.ts': ['json: []', 'json: [{}]'] });
  assert.deepEqual(reached(r), ['audit']);
});

test('the render seed reaches every screen, the comparison of the docs shots every shot', () => {
  assert.equal(reached(derive({ 'web/e2e/renders/seed.ts': ['return 1;', 'return 2;'] })), 'all');
  assert.deepEqual(shotsOf(derive({ 'web/e2e/renders/docs-shots.ts': ['return text;', 'return text.trim();'] })), ['sign-in', 'users-list']);
});

test('an entry of the screens reaches its own screen, not the others of the list', () => {
  const r = derive({ 'web/e2e/renders/screens.ts': ["{ id: 'home', path: '/ui/', kinds: ['admin'] }", "{ id: 'home', path: '/ui/', kinds: ['admin'], de: true }"] });
  assert.deepEqual(reached(r), ['home']);
});

test('a committed docs shot brings its screen as its kind of user', () => {
  const r = derive({ 'docs/manual/shots/users-list.aria': [null, '- main'] });
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 60 });
  assert.deepEqual([...sel.en], ['users as admin']);
  assert.deepEqual([...sel.shots], ['users-list']);
  assert.deepEqual(shotsOf(derive({ 'docs/manual/shots/users-list.dark.webp': [null, 'RIFF'] })), ['users-list']);
});

test("the apps' dependencies and the render run's scripts reach every screen", () => {
  assert.equal(reached(derive({ 'web/package-lock.json': [null, '{}\n'] })), 'all');
  assert.equal(reached(derive({ 'deploy/ui-dev/renders.sh': [null, 'exit 0\n'] })), 'all');
  assert.deepEqual(reached(derive({ 'web/tsconfig.spec.json': [null, '{}\n'] })), []);
  // A package's scripts are run by neither: only its other fields count.
  const pkg = (scripts, version) => `{ "scripts": { "test": "${scripts}" }, "dependencies": { "a": "${version}" } }\n`;
  const pkgChange = (before, after) => reasons({ tree: memoryTree({ ...base, 'web/package.json': after }), changes: [change('web/package.json', before, after)], screens, shots });
  assert.deepEqual(reached(pkgChange(pkg('x', '1'), pkg('y', '1'))), []);
  assert.equal(reached(pkgChange(pkg('x', '1'), pkg('x', '2'))), 'all');
});

test('changed Go code and scripts reach no screen and are named as such', () => {
  const r = derive({ 'internal/api/users.go': [null, 'package api\n'], 'web/scripts/x.mjs': [null, '1;\n'] });
  assert.deepEqual(r.reasons, []);
  assert.deepEqual(r.outside, ['internal/api/users.go', 'web/scripts/x.mjs']);
});

test('within the budget every reached screen renders as every kind of user, with the docs shots of the reached screens', () => {
  const r = derive({ 'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'] });
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 60 });
  assert.deepEqual([...sel.en].sort(), ['audit as admin', 'home as admin', 'users as admin', 'users as power', 'users-open as admin']);
  assert.deepEqual([...sel.de], ['audit as admin']);
  assert.deepEqual([...sel.shots], ['users-list']);
  assert.equal(sel.cut, false);
});

test('past the budget each reason renders one screen at least, and the docs shots of every reached screen stay', () => {
  const r = derive({
    'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'],
    'web/src/app/features/login/login.ts': ['login-form', 'login-form wide'],
    'web/src/app/features/audit/audit-log.ts': ['class="audit"', 'class="audit wide"'],
    'web/src/locale/messages.de.xlf': ['<target>Apfel</target>', '<target>Birne</target>'],
  });
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 0, cost: { secondsPerPair: 60, secondsPerPass: 60 } });
  assert.equal(sel.cut, true);
  assert.deepEqual([...sel.shots].sort(), ['sign-in', 'users-list']);
  // The shots' screens, and the one screen of the audit log's reason, which has no shot.
  assert.deepEqual([...sel.en].sort(), ['audit as admin', 'login as anonymous', 'users as admin']);
  // The German words' only screen that renders in German.
  assert.deepEqual([...sel.de], ['audit as admin']);
  assert.ok(sel.lines.every((l) => l.rendered >= 1), JSON.stringify(sel.lines));
});

test('past the budget the screens whose own entries changed come before a smaller reason', () => {
  const entries = [
    "  { id: 'users', path: '/ui/admin/users', kinds: ['admin', 'power'] },",
    "  { id: 'users-open', path: '/ui/admin/users', kinds: ['admin'], walk: async (page) => page.locator('quader-value-list li').click() },",
    "  { id: 'audit', path: '/ui/admin/audit', kinds: ['admin'], de: ['admin'], walk: async (page) => auditRows(page) },",
    "  { id: 'home', path: '/ui/', kinds: ['admin'] },",
  ].join('\n');
  const changed = entries.replaceAll("path: '/ui/admin/users',", "path: '/ui/admin/users', state: 'x',").replace("path: '/ui/',", "path: '/ui/', state: 'x',");
  const r = derive({
    'web/e2e/renders/screens.ts': [entries, changed],
    'web/src/app/features/login/login.ts': ['login-form', 'login-form wide'],
  });
  assert.deepEqual(reached(r), ['home', 'login', 'users', 'users-open']);
  // The three pairs of the changed entries besides the shots' (users as admin, login as anonymous) take the three minutes; the login's
  // German pair, which is smaller, would have taken one.
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 3, cost: { secondsPerPair: 60, secondsPerPass: 0 } });
  assert.equal(sel.cut, true);
  assert.deepEqual([...sel.en].sort(), ['home as admin', 'login as anonymous', 'users as admin', 'users as power', 'users-open as admin']);
  assert.deepEqual([...sel.de], []);
});

test("past the budget what is left is filled with a spread of the cut reason's screens", () => {
  // A guard has no mark and no component that uses it: none of its screens is near.
  const r = derive({ 'web/src/app/core/guard.ts': ['=> true', '=> false'] });
  assert.deepEqual(r.reasons[0].near, []);
  // The reason's five pairs besides the shot's (users as admin) do not fit in three minutes; two of its screens do, three pairs.
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 3, cost: { secondsPerPair: 60, secondsPerPass: 0 } });
  assert.equal(sel.cut, true);
  assert.deepEqual([...sel.en].sort(), ['audit as admin', 'home as admin', 'users as admin']);
  assert.deepEqual([...sel.de], ['audit as admin']);
  assert.equal(sel.minutes, 3);
});

test('past the budget a screen whose walk names a changed shared component comes before the spread', () => {
  const on = withScreens([...Array.from({ length: 12 }, (_, i) => ({ id: `list-${String(i).padStart(2, '0')}` })), { id: 'list-open', walk: '.value-list' }]);
  const r = derive({ 'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'] }, on);
  const one = select({ reasons: r.reasons, screens: on.screens, shots, ...pairsBudget(1) });
  assert.deepEqual(beside(one.en), ['list-open']);
  const two = select({ reasons: r.reasons, screens: on.screens, shots, ...pairsBudget(2) });
  assert.deepEqual(beside(two.en), ['list-open', 'users-open']);
  // Two walks name the component, by its class on the changed line and by its element.
  assert.deepEqual(r.reasons[0].near, ['list-open', 'users-open']);
});

/** A component with two lines, on the user list. */
const card = {
  'web/src/app/shared/card.ts': [
    "@Component({ selector: 'quader-card', template: `",
    '  <p class="card-head">Head</p>',
    '  <p class="card-foot">Foot</p>',
    '` })',
    'export class Card {}',
    '',
  ].join('\n'),
  'web/src/app/features/users/user-list.ts': "import { Card } from '../../shared/card';\n@Component({ selector: 'quader-user-list', imports: [Card], templateUrl: './user-list.html' })\nexport class UserList {}\n",
};

test('a mark on a changed line comes before a mark elsewhere in the same declaration, then the words of the file\'s name', () => {
  const on = withScreens([{ id: 'a-foot', walk: '.card-foot' }, { id: 'a-both', walk: '.card-foot, quader-card' }, { id: 'z-head', walk: '.card-head' }, { id: 'the-user-lists' }], card);
  assert.deepEqual(derive({ 'web/src/app/shared/card.ts': ['Head</p>', 'Top</p>'] }, on).reasons[0].near, ['z-head', 'a-both', 'a-foot']);
  assert.deepEqual(derive({ 'web/src/app/features/users/user-list.html': ['Users</h1>', 'All users</h1>'] }, on).reasons[0].near, ['users-open', 'the-user-lists']);
});

test('a mark that more than three files carry makes no screen near', () => {
  const row = (n) => ({ [`web/src/app/shared/row${n}.ts`]: `@Component({ selector: 'quader-row${n}', template: '<p class="shared-row"></p>' })\nexport class Row${n} {}\n` });
  const near = (files) => derive({ 'web/src/app/shared/card.ts': ['class="card-head"', 'class="card-head shared-row"'] }, withScreens([{ id: 'rows', walk: '.shared-row' }], { ...card, ...files })).reasons[0].near;
  assert.deepEqual(near({ ...row(1), ...row(2) }), ['rows']);
  assert.deepEqual(near({ ...row(1), ...row(2), ...row(3) }), []);
});

test('a changed function without marks takes those of the component that calls it, not those of the page above', () => {
  const calls = {
    'web/src/app/shared/total.ts': 'export const total = (n) => n + 1;\n',
    'web/src/app/shared/value-list.ts': `import { total } from './total';\n${app['web/src/app/shared/value-list.ts'].replace("word('a')", 'total(1)')}`,
  };
  const on = withScreens([{ id: 'open-title', walk: '.users-title' }, { id: 'open-values', walk: '.value-list' }], calls);
  const [r] = derive({ 'web/src/app/shared/total.ts': ['n + 1', 'n + 2'] }, on).reasons;
  assert.ok(r.screens.has('open-title'));
  assert.deepEqual(r.near, ['open-values', 'users-open']);
});

test("changed German words make the German screens near whose walks name a mark of the message's line", () => {
  const list = 'web/src/app/shared/value-list.ts';
  const file = 'web/src/locale/messages.de.xlf';
  const on = withScreens([{ id: 'open-head', walk: '.fold', de: true }, { id: 'open-english', walk: '.fold' }], { [list]: app[list].replace("word('a')", "{ class: 'fold', text: $localize`:@@fold:Fold` }") });
  const unit = '<unit id="fold"><note category="location">src/app/shared/value-list.ts:5</note><source>Fold</source><target>Falten</target></unit>';
  on.files[file] = on.files[file].replace('</file>', `${unit}</file>`);
  const [r] = derive({ [file]: ['Falten', 'Zuklappen'] }, on).reasons;
  assert.equal(r.lang, 'de');
  // Not the ones that render in English alone.
  assert.deepEqual(r.near, ['open-head']);
});

test("a rule of the global stylesheet makes the screens near whose walks name its class", () => {
  const on = withScreens([{ id: 'open-title', walk: '.users-title' }]);
  assert.deepEqual(derive({ 'web/src/styles/main.scss': ['font-size: 2rem;', 'font-size: 3rem;'] }, on).reasons[0].near, ['open-title']);
});

test('two reasons share the budget for their near screens in turn, and a near screen brings its German pair', () => {
  const on = withScreens([
    { id: 'a1', walk: '.value-list', de: true },
    { id: 'a2', walk: '.value-list' },
    { id: 'b1', walk: '.users-title' },
    { id: 'b2', walk: '.users-title' },
  ]);
  const r = derive({
    'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'],
    'web/src/app/features/users/user-list.html': ['class="users-title"', 'class="users-title wide"'],
  }, on);
  const sel = select({ reasons: r.reasons, screens: on.screens, shots, ...pairsBudget(3) });
  assert.deepEqual(beside(sel.en), ['a1', 'b1']);
  assert.deepEqual([...sel.de], ['a1 as admin']);
});

test('the near screens leave the budget what the one screen of every other reason takes', () => {
  const on = withScreens([{ id: 'b1', walk: '.users-title' }, { id: 'b2', walk: '.users-title' }, { id: 'log-1', audit: true }]);
  const r = derive({
    'web/src/app/features/users/user-list.html': ['class="users-title"', 'class="users-title wide"'],
    'web/src/app/features/audit/audit-log.ts': ['class="audit"', 'class="audit wide"'],
  }, on);
  const sel = select({ reasons: r.reasons, screens: on.screens, shots, ...pairsBudget(2) });
  assert.deepEqual(beside(sel.en), ['b1', 'log-1']);
  assert.equal(sel.minutes, 2);
});

test('the report names the near screens the budget left out, and near-left.txt holds them; no file when none is left', () => {
  const on = withScreens(Array.from({ length: 12 }, (_, i) => ({ id: `open-${String(i).padStart(2, '0')}`, walk: '.value-list' })));
  const r = derive({ 'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'] }, on);
  const out = mkdtempSync(join(tmpdir(), 'render-selection-'));
  try {
    const cut = select({ reasons: r.reasons, screens: on.screens, shots, ...pairsBudget(3) });
    assert.match(report(cut, { range: 'a..b' }), /: 16 screens, 4 rendered; near: 13, 3 rendered; not rendered: open-03, open-04, open-05, open-06, open-07, open-08, open-09, open-10, and 2 more; docs shots users-list$/m);
    writeSelection(out, cut, 'the report');
    assert.equal(readFileSync(join(out, 'near-left.txt'), 'utf8'), ['open-03', 'open-04', 'open-05', 'open-06', 'open-07', 'open-08', 'open-09', 'open-10', 'open-11', 'users-open', ''].join('\n'));
    assert.equal(readFileSync(join(out, 'selection.txt'), 'utf8'), 'the report\n');
    const whole = select({ reasons: r.reasons, screens: on.screens, shots, ...pairsBudget(60) });
    assert.match(report(whole, { range: 'a..b' }), /: 16 screens; near: 13, all rendered; docs shots users-list$/m);
    writeSelection(out, whole, 'the report');
    assert.ok(!existsSync(join(out, 'near-left.txt')));
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
});

test('the docs shots render outside the budget, and the report gives their minutes a line of their own', () => {
  const r = derive({ 'web/src/app/shared/value-list.ts': ['class="value-list"', 'class="value-list tight"'] });
  // Five pairs besides the shot's fill the five minutes exactly; the shot's pair is its own minute.
  const sel = select({ reasons: r.reasons, screens, shots, budgetMinutes: 5, cost: { secondsPerPair: 60, secondsPerPass: 0 } });
  assert.equal(sel.cut, false);
  assert.equal(sel.en.size + sel.de.size, 6);
  assert.equal(sel.minutes, 5);
  assert.equal(sel.shotMinutes, 1);
  const text = report(sel, { range: 'a..b' });
  assert.match(text, /^render selection of a\.\.b: 5 pairs of screen and kind of user in English, 1 in German, about 5 min within the budget$/m);
  assert.match(text, /^ {2}the docs shots: 1 checked as 1 pair, about 1 min outside the budget$/m);
});

test("the grep matches a pair's whole title in render.spec.ts, no screen whose ID only ends the same and no other file's test", () => {
  const g = new RegExp(grepOf(new Set(['users as admin'])));
  assert.ok(g.test('admin e2e/renders/render.spec.ts users as admin @admin'));
  assert.ok(!g.test('admin e2e/renders/render.spec.ts users-open as admin @admin'));
  assert.ok(!g.test('admin e2e/renders/render.spec.ts all-users as admin @admin'));
  assert.ok(!g.test('admin e2e/renders/live-cost.spec.ts live cost live cost of users as admin @admin'));
  assert.equal(grepOf(new Set()), null);
});

test("the docs shots' grep matches the comparison of each shot a change reaches, no shot whose ID only begins the same and no render", () => {
  const g = new RegExp(shotsGrepOf(new Set(['setup-oci', 'repository-images'])));
  assert.ok(g.test('power e2e/renders/docs-shots.spec.ts docs shot setup-oci @power'));
  assert.ok(g.test('plain e2e/renders/docs-shots.spec.ts docs shot repository-images @plain'));
  assert.ok(!g.test('power e2e/renders/docs-shots.spec.ts docs shot setup-oci-helm @power'));
  assert.ok(!g.test('power e2e/renders/render.spec.ts setup-oci as power @power'));
  assert.equal(shotsGrepOf(new Set()), null);
});

test("a diff's hunks give the added and the removed lines, and a pure removal the lines around its place", () => {
  const files = parseDiff('diff --git a/x.ts b/x.ts\n@@ -3,2 +3 @@\n-a\n-b\n+c\n@@ -10 +9,0 @@\n-d\n');
  assert.deepEqual(files.get('x.ts'), { added: [3, 9, 10], removed: [3, 4, 10] });
});

test('a code line is one with a token: comments, doc comments and blank lines are none, a template literal line is one', () => {
  const ts = codeLines('x.ts', '/** a */\nconst a = `\n// b\n`; // c\n// d\n\n');
  assert.deepEqual([1, 2, 3, 4, 5, 6].filter(ts), [2, 3, 4]);
  const scss = codeLines('x.scss', '.a { // b\n  // c\n  /* d\n  e */ color: red;\n}\n');
  assert.deepEqual([1, 2, 3, 4, 5].filter(scss), [1, 4, 5]);
});
