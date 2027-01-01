// The four lint rules of R-UI-046, run against the repository's own ESLint configuration: each rule fires on a snippet that breaks
// it, and the storage wrapper may use browser storage. `npm run test:lint` writes a JUnit report that the coverage generator reads.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { ESLint } from 'eslint';
import { numberFieldsWithoutWidth } from './field-width-rule.mjs';
import { linksToRemovedRoutes } from './removed-routes-rule.mjs';
import { bareIconsInCells } from './status-rule.mjs';
import { marksAgainstNames } from './name-mark-rule.mjs';
import { bareNumbers } from './bare-number-rule.mjs';
import { principalSyntaxHints } from './principal-syntax-rule.mjs';
import { wordActionsSideBySide } from './row-actions-rule.mjs';
import { offTheLine } from './line-rule.mjs';
import { separatorsOutsideTheRules } from './separator-rule.mjs';
import { ownMonospace } from './mono-rule.mjs';
import { focusRingMisuse } from './focus-ring-rule.mjs';
import { LONG_WORD, compare, glossary, longWords, rewrite, shapes } from './i18n-check.mjs';
import { countsWithoutOne } from './plural-rule.mjs';
import { codeText, journeyTextFindings } from './journey-texts-rule.mjs';
import { NBSP, brokenCounts, brokenCountsInTargets, brokenTemplateLabels, brokenUnitsInCode } from './count-space-rule.mjs';
import { decisionNumbersInTestNames } from './test-names-rule.mjs';
import { looseSorts } from './sort-rule.mjs';
import { tabStripFindings } from './tab-strip-rule.mjs';
import { serverTextBindings, serverTextFindings } from './server-text-rule.mjs';
import { clearedBeforeAnswer, handMadeFailures } from './read-failure-rule.mjs';
import { busyFindings } from './busy-rule.mjs';
import { viewFindings } from './views-rule.mjs';
import { bastionBundleFindings } from './bastion-bundle-rule.mjs';
import { TIME_FORMATTER, directTimeFormatting } from './time-format-rule.mjs';
import { lastBeforeRelativeTime } from './last-time-rule.mjs';
import { spacedWrappers, spacedWrappersInTargets, unwrappedStops, unwrappedStopsInTargets } from './with-stop-rule.mjs';
import { untypedAnswers } from './render-answers-rule.mjs';
import { englishLocators, pageWords } from './walk-words-rule.mjs';
import { openHas } from './open-has-rule.mjs';
import { uploadWithoutNotice } from './upload-notice-rule.mjs';
import { journeyArtifactFindings } from './journey-artifacts-rule.mjs';
import { unsignedTexts } from './shown-text-rule.mjs';
import { componentsOf, failureComponents, narrowFailureDialogs, remOf, sharedWidth } from './dialog-width-rule.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
const eslint = new ESLint({ cwd: root });

async function messages(code, filePath) {
  const [result] = await eslint.lintText(code, { filePath: `${root}${filePath}` });
  return result.messages.filter((m) => m.severity === 2).map((m) => m.message);
}

const component = 'src/app/features/probe/probe.ts';

test('R-UI-046 a subscribe( call in a component fails the lint', async () => {
  const got = await messages('export function f(source: { subscribe(fn: () => void): void }): void {\n  source.subscribe(() => undefined);\n}\n', component);
  assert.ok(got.some((m) => m.includes('R-UI-046: no subscribe()')), `messages: ${got.join(' | ')}`);
});

test('R-UI-046 importing NgZone fails the lint', async () => {
  const got = await messages("import { NgZone } from '@angular/core';\nexport const zone: NgZone | null = null;\n", component);
  assert.ok(got.some((m) => m.includes('R-UI-046: the app is zoneless')), `messages: ${got.join(' | ')}`);
});

test('R-UI-046 a bypassSecurityTrust call fails the lint', async () => {
  const got = await messages('export function f(s: { bypassSecurityTrustHtml(v: string): unknown }): unknown {\n  return s.bypassSecurityTrustHtml("x");\n}\n', component);
  assert.ok(got.some((m) => m.includes('bypassSecurityTrust* is banned')), `messages: ${got.join(' | ')}`);
});

test('R-UI-046 direct localStorage access outside the storage wrapper fails the lint, inside the wrapper it passes', async () => {
  const code = "export const v = localStorage.getItem('a');\n";
  const outside = await messages(code, component);
  assert.ok(outside.some((m) => m.includes('browser storage only through the storage wrapper')), `messages: ${outside.join(' | ')}`);
  const inside = await messages(code, 'src/app/core/storage.ts');
  assert.ok(!inside.some((m) => m.includes('storage wrapper')), `the wrapper itself is linted: ${inside.join(' | ')}`);
});

test('R-UI-046 a component that follows the rules passes them', async () => {
  const got = await messages("export const answer = 42;\n", component);
  assert.ok(!got.some((m) => m.includes('R-UI-046')), `messages: ${got.join(' | ')}`);
});

test('a number field without a number width fails the check, one with its width passes', () => {
  const bad = [
    '<quader-text-field label="Priority" name="priority" type="number" [(value)]="p" />',
    '<quader-text-field width="full" label="Days" type="number" />',
    '<input class="text-input" type="number" [value]="n()" />',
    '<input\n  class="text-input field-w-name"\n  inputmode="numeric"\n/>',
    '<input class="text-input" pattern="[0-9]*" />',
  ];
  for (const t of bad) assert.equal(numberFieldsWithoutWidth(t).length, 1, t);
  const good = [
    '<quader-text-field width="number" label="Priority" type="number" />',
    '<quader-text-field\n  width="duration"\n  label="Lifetime (seconds)"\n  type="number"\n/>',
    '<input class="text-input field-w-bytes" inputmode="numeric" />',
    `<input class="text-input" [class]="'field-w-' + n.width" inputmode="numeric" />`,
    '<quader-text-field width="name" label="Name" />',
    '<input class="text-input field-w-name" />',
  ];
  for (const t of good) assert.deepEqual(numberFieldsWithoutWidth(t), [], t);
  assert.equal(numberFieldsWithoutWidth('<p>x</p>\n<input type="number" />')[0].line, 2);
});

test('R-UI-126 a link to the removed routes /setup and /browse fails the check, a repository\'s own setup and files pass', () => {
  const bad = [
    '<a class="btn btn-default" routerLink="/setup" [queryParams]="{ repository: ref() }">Set up client</a>',
    "void this.router.navigate(['/setup'], { queryParams: { repository } });",
    'const url = `/setup?repository=${ref}`;',
    "<a routerLink=\"/browse\">Browse</a>",
    "return ['/browse', project, key];",
    '<a class="btn btn-default btn-sm" routerLink="/admin/system/storage">Storage</a>',
  ];
  for (const t of bad) assert.equal(linksToRemovedRoutes(t).length, 1, t);
  const good = [
    '<a class="btn btn-default" [routerLink]="setupLink()">Set up client</a>',
    "return [...repositoryCommands(ref), 'setup'];",
    "path: 'setup',",
    "loadComponent: () => import('../setup/client-setup').then((m) => m.ClientSetupPage),",
    "const path = setup ? '/project/setup' : raw;",
    "['/projects', project, 'repositories', key, 'files']",
    '<a class="btn btn-default btn-sm" routerLink="/admin/settings/storage">Storage</a>',
    "<a routerLink=\"/admin/system/backups\">Backups</a>",
  ];
  for (const t of good) assert.deepEqual(linksToRemovedRoutes(t), [], t);
  assert.equal(linksToRemovedRoutes('x\n<a routerLink="/setup">')[0].line, 2);
});

test('R-UI-158 a link to the removed route /admin/security fails the check, the dashboard at /security and the advisory sources pass', () => {
  const bad = [
    '<a routerLink="/admin/security">Security</a>',
    "return ctx.instanceWide ? ['/admin/security', ...rest] : [];",
    "return router.createUrlTree(['/admin', 'security']);",
    "const url = `/admin/security?project=${key}`;",
  ];
  for (const t of bad) assert.equal(linksToRemovedRoutes(t).length, 1, t);
  const good = [
    "return ctx.instanceWide ? ['/security', ...rest] : [];",
    '<a routerLink="/admin/advisory-sources">Advisory sources</a>',
    "route: '/admin/settings/auth',",
    "['/admin', 'upstream', key]",
    "path: 'security',",
  ];
  for (const t of good) assert.deepEqual(linksToRemovedRoutes(t), [], t);
});

test('a link to the removed routes /admin/projects and /admin/repositories fails the check, /projects and /repositories pass', () => {
  const bad = [
    '<a routerLink="/admin/repositories">View repositories</a>',
    '<a routerLink="/admin/repositories/new">New repository</a>',
    "return router.createUrlTree(['/admin', 'projects']);",
    "return router.createUrlTree(['/admin', 'repositories']);",
    "const url = `/admin/projects?q=${q}`;",
    "['/admin/repositories/new', format]",
  ];
  for (const t of bad) assert.equal(linksToRemovedRoutes(t).length, 1, t);
  const good = [
    '<a routerLink="/repositories">View repositories</a>',
    "['/projects', project, 'repositories', 'new']",
    "route: '/repositories',",
    "path: 'repositories',",
    "['/admin', 'upstream', key]",
  ];
  for (const t of good) assert.deepEqual(linksToRemovedRoutes(t), [], t);
});

test('R-UI-145 an icon directly in a table cell fails the check, an icon inside its badge or its .icon-name passes', () => {
  const bad = [
    '<td>\n  @if (ok) {\n    <span class="material-icons inline ok" aria-hidden="true">check_circle</span>\n  }\n  {{ word }}\n</td>',
    '<td><span class="material-icons bad" aria-hidden="true">error</span><span>lost</span></td>',
    '<th scope="row"><span class="material-icons" aria-hidden="true">schedule</span> Waiting</th>',
  ];
  for (const t of bad) assert.equal(bareIconsInCells(t).length, 1, t);
  const good = [
    '<td><span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span>Succeeded</span></td>',
    '<td><span class="badge"><span class="material-icons" aria-hidden="true">cancel</span>Cancelled</span></td>',
    '<td><span class="icon-name"><span class="material-icons inline ok" aria-hidden="true">check_circle</span><span class="icon-name-text">{{ reason }}</span></span></td>',
    '<td><span class="material-icons warn" role="img" aria-label="Not served">warning</span></td>',
    '<p><span class="material-icons ok" aria-hidden="true">check_circle</span> Ready</p>',
    '<td>\n  <quader-format-icon [format]="f" />\n  <br />\n  <span class="class-name"><span class="material-icons" aria-hidden="true">cloud</span>Remote</span>\n</td>',
  ];
  for (const t of good) assert.deepEqual(bareIconsInCells(t), [], t);
  assert.equal(bareIconsInCells('<table>\n<tr>\n<td><span class="material-icons">x</span></td>')[0].line, 3);
});

test('R-UI-171 a badge directly in a row\'s head fails the check, one in the name\'s line, after a kept space or on a line of its own passes', () => {
  const bad = [
    '<th scope="row">\n<a routerLink="/x">{{ i.name }}</a>\n@if (!i.enabled) {\n<span class="badge">Disabled</span>\n}\n</th>',
    '<th scope="row" class="wrap"><code>{{ v.name }}</code> <span class="badge warn">Sensitive</span></th>',
    '<th scope="row"><span class="secondary">a</span></th></tr><tr><th scope="row"><a>b</a><span class="badge">c</span></th>',
  ];
  for (const t of bad) assert.equal(marksAgainstNames(t).length, 1, t);
  const good = [
    '<th scope="row">\n<span class="name-line">\n<a>{{ i.name }}</a>\n@if (!i.enabled) {\n<span class="badge">Disabled</span>\n}\n</span>\n</th>',
    '<th scope="row"><a>{{ r.key }}</a>\n@if (!r.enabled) {\n&ngsp;<span class="badge">Disabled</span>\n}</th>',
    '<th scope="row"><span>{{ t.name }}</span><span class="secondary">{{ s.hint }}</span><span class="badge warn">Expires soon</span></th>',
    '<th scope="row"><time>{{ s.createdAt | time }}</time><span class="badge this-session">This session</span></th>',
    '<th scope="col"><span class="badge">3 rows</span></th>',
    '<td><span class="badge">Cancelled</span></td>',
  ];
  for (const t of good) assert.deepEqual(marksAgainstNames(t), [], t);
  assert.equal(marksAgainstNames(bad[0])[0].line, 4);
});

test('R-UI-300 a pill or a figure that prints a bare number fails the check, one with its sentence or its word passes', () => {
  const bad = [
    '<h2>Members <span class="badge">{{ members().length }}</span></h2>',
    '<span class="heading-count">{{ count() }}</span>',
    '<button>Queued <span class="badge">{{ count(n) }}</span></button>',
    '<span class="card-size">{{ size(r.storedBytes) }}</span>',
    '<span class="count">{{ o.counts.packages | number }}</span>',
    '<span class="muted time">{{ c.maxMs }}&nbsp;ms</span>',
    '<span class="filter-count">{{ activeCount() }}</span>',
    '<span class="badge">+{{ moreCount }}</span>\n</li>',
  ];
  for (const t of bad) assert.equal(bareNumbers(t).length, 1, t);
  const good = [
    '<quader-count [count]="membersCount()" />',
    '<quader-figure class="card-size" [figure]="cacheSize(r)" />',
    '<span class="badge" tabindex="0" [quaderTooltip]="tip">{{ count() }}</span>',
    '<span class="vuln-count">{{ n }}</span> findings',
    '<span class="count">{{ n }}</span>&ngsp;<ng-container i18n="@@x">open</ng-container>',
    '<span class="badge">{{ stateText(s) }}</span>',
    '<span class="badge">Beta</span>',
    '<!-- bare-number: the button names it -->\n<span class="downloads-count" aria-hidden="true">{{ countText(count()) }}</span>',
  ];
  for (const t of good) assert.deepEqual(bareNumbers(t), [], t);
  assert.equal(bareNumbers('<ul>\n<li>\n<span class="badge">{{ items.length }}</span></li>')[0].line, 3);
});

test('R-UI-152 a hint or a placeholder that asks for user:, group: or sa: fails the check, one that says to type a name passes', () => {
  const bad = [
    '<quader-text-field label="Principal" placeholder="user:alice or group:web" />',
    '<quader-text-field\n  label="Owner"\n  hint="A username, or sa:<name> for a service account"\n/>',
    "<input placeholder='group:leads' />",
  ];
  for (const t of bad) assert.equal(principalSyntaxHints(t).length, 1, t);
  const good = [
    '<quader-principal-field label="Principal" hint="A user, a group or a service account: type its name." />',
    '<quader-text-field label="Repository" placeholder="web/npm-local" />',
    '<quader-text-field label="Hint" hint="The repository\'s key, as in npm-local" />',
    '<p>user: {{ name }}</p>',
  ];
  for (const t of good) assert.deepEqual(principalSyntaxHints(t), [], t);
  assert.equal(principalSyntaxHints('<form>\n<input\n placeholder="sa:deployer" />')[0].line, 3);
});

test('R-UI-163 two word actions in one row fail the check, one word, a menu with the copy beside it and words of other branches pass', () => {
  const bad = [
    '<td class="actions">\n  <a class="btn btn-tertiary" routerLink="x">Edit</a>\n  <a class="btn btn-tertiary" routerLink="y">Test</a>\n</td>',
    '<td>\n  @switch (k.state) {\n    @case (\'next\') {\n      <button class="btn btn-default btn-sm">Promote</button>\n      <button class="btn btn-tertiary btn-sm">Remove</button>\n    }\n  }\n</td>',
    '<li><a href="v">View</a><button class="btn btn-tertiary">Rename</button>@if (d) {<button class="btn btn-tertiary">Delete</button>}</li>',
  ];
  for (const t of bad) assert.equal(wordActionsSideBySide(t).length, 1, t);
  const good = [
    '<td class="actions"><button class="btn btn-tertiary" type="button">Revoke<span class="visually-hidden"> ci</span></button></td>',
    '<td class="actions"><quader-copy-button [value]="a" /><button class="btn btn-tertiary btn-icon" [cdkMenuTriggerFor]="m"><span class="material-icons">more_vert</span></button>'
      + '<ng-template #m><div class="menu" cdkMenu><button class="menu-item" cdkMenuItem>Edit</button><button class="menu-item" cdkMenuItem>Delete</button></div></ng-template></td>',
    '<td class="actions with-setup"><a class="btn btn-tertiary row-setup">Set up client</a><button class="btn btn-tertiary btn-icon" aria-label="Actions for x">…</button></td>',
    '<td>@if (a) {<button class="btn btn-tertiary">Reinstate</button>} @else {<button class="btn btn-tertiary">Clear</button>}</td>',
    '<div class="toolbar"><a class="btn btn-confirm">New mapping</a><a class="btn btn-default">Test with claims</a></div>',
    // A state's cell with its switch, its one word and a link under it (Q-CUR-201): the switch is no word.
    '<td class="cache-cell"><span class="state-line"><quader-switch [checked]="on" [label]="l" /><span class="muted">Not stored</span>'
      + '<button class="btn btn-tertiary on-line" type="button">Download</button></span><div class="verdict-line"><a routerLink="v">Open the version</a></div></td>',
  ];
  for (const t of good) assert.deepEqual(wordActionsSideBySide(t), [], t);
  assert.equal(wordActionsSideBySide('<table>\n<tr><td>\n<a class="btn">A</a>\n<a class="btn">B</a></td>')[0].line, 4);
});

function xliff(lang, units) {
  const head = `<?xml version="1.0" encoding="UTF-8" ?>\n<xliff version="2.0" xmlns="urn:oasis:names:tc:xliff:document:2.0" srcLang="en"${lang ? ` trgLang="${lang}"` : ''}>\n  <file id="ngi18n" original="ng.template">\n    `;
  const body = units
    .map(
      ([id, where, source, target]) =>
        `<unit id="${id}">\n      <notes>\n        <note category="location">${where}</note>\n      </notes>\n      <segment>\n        <source>${source}</source>\n` +
        (target === undefined ? '' : `        <target>${target}</target>\n`) +
        '      </segment>\n    </unit>',
    )
    .join('\n    ');
  return `${head}${body}\n  </file>\n</xliff>\n`;
}

test('R-UI-047 the German file is held to the extraction: a missing, a removed and a moved unit and a changed source are named', () => {
  const extracted = xliff('', [
    ['a', 'src/a.ts:10', 'Save'],
    ['b', 'src/b.html:4,5', 'Delete'],
    ['c', 'src/c.ts:7', 'New text'],
    ['d', 'src/d.ts:1', 'Open'],
  ]);
  const german = xliff('de', [
    ['b', 'src/b.html:2,3', 'Delete', 'Löschen'],
    ['a', 'src/a.ts:10', 'Save', 'Speichern'],
    ['d', 'src/d.ts:1', 'Opened', 'Geöffnet'],
    ['gone', 'src/gone.ts:3', 'Old', 'Alt'],
  ]);
  assert.deepEqual(compare(extracted, german), { missing: ['c'], stale: ['gone'], notes: ['b'], source: ['d'] });
  const de = xliff('de', [
    ['a', 'src/a.ts:10', 'Save', 'Speichern'],
    ['b', 'src/b.html:4,5', 'Delete', 'Löschen'],
    ['c', 'src/c.ts:7', 'New text', 'Neuer Text'],
    ['d', 'src/d.ts:1', 'Open', 'Öffnen'],
  ]);
  assert.deepEqual(compare(extracted, de), { missing: [], stale: [], notes: [], source: [] });
});

test('R-UI-171 a German word longer than the narrowest heading\'s line carries a soft hyphen at a joint of its compound', () => {
  assert.equal(LONG_WORD, 20);
  const german = xliff('de', [
    ['a', 'src/a.ts:1', 'Authentication settings', 'Authentifizierungseinstellungen'],
    ['b', 'src/b.ts:1', 'Authentication settings', 'Authentifizierungs&#xAD;einstellungen'],
    ['c', 'src/c.ts:1', 'Group sync', 'Gruppen-Synchronisierungseinstellung'],
    ['d', 'src/d.ts:1', 'Policies of {$PH}', 'Richtlinien von <ph id="0" equiv="PH" disp="{{ averyveryverylongidentifiername }}"/>'],
    ['e', 'src/e.ts:1', 'Unit', 'Organisationseinheit'],
  ]);
  assert.deepEqual(longWords(german), [
    { id: 'a', word: 'Authentifizierungseinstellungen' },
    { id: 'c', word: 'Synchronisierungseinstellung' },
  ]);
});

test('R-UI-045 a German target that gives a glossary term a second word is named; a compound, a soft hyphen, a key, a verb and an exception pass', () => {
  const terms = [
    { en: ['service account', 'service accounts'], de: ['Servicekonto', 'Servicekonten'], not: ['Dienstkonto', 'Dienstkonten'] },
    { en: ['owner'], de: ['Eigentümer'], except: { excused: 'GitHub\'s word', gone: 'a unit since removed' } },
    { en: ['claim', 'claims'], not: ['Anspruch'] },
  ];
  const german = xliff('de', [
    ['other', 'src/a.ts:1', 'Service accounts', 'Dienstkonten'],
    ['beside', 'src/b.ts:1', 'Delete the service account', 'Das Servicekonto und das Dienstkonto löschen'],
    ['unnamed', 'src/c.ts:1', 'Open it', 'Dienstkonto öffnen'],
    ['compound', 'src/d.ts:1', 'Tokens of a Service Account', 'Servicekonto-Tokens'],
    ['soft', 'src/e.ts:1', 'Service accounts', 'Service&#xAD;konten'],
    ['key', 'src/f.ts:1', 'Set in <ph id="0" equiv="k" disp="k"/>config.owner.service_accounts', 'In config.owner.service_accounts gesetzt'],
    ['distinct', 'src/g.ts:1', 'The owner\'s rights', 'Die Rechte des Eigentümers'],
    ['missed', 'src/h.ts:1', 'Owner', 'Besitzer'],
    ['excused', 'src/i.ts:1', 'Owner IDs', 'Owner-IDs'],
    ['verb', 'src/j.ts:1', 'Another repository claims this name', 'Ein anderes Repository beansprucht diesen Namen'],
    ['noun', 'src/k.ts:1', 'The name matches the claim', 'Der Name passt auf den Anspruch'],
  ]);
  assert.deepEqual(glossary(german, terms), [
    { id: 'other', term: 'service account', found: '"Dienstkonten", none of "Servicekonto", "Servicekonten"' },
    { id: 'beside', term: 'service account', found: '"Dienstkonto"' },
    { id: 'unnamed', term: 'service account', found: '"Dienstkonto"' },
    { id: 'missed', term: 'owner', found: 'none of "Eigentümer"' },
    { id: 'gone', term: 'owner', found: 'an exception for a unit the term finds nothing in: drop it' },
    { id: 'noun', term: 'claim', found: '"Anspruch"' },
  ]);
});

test('R-UI-047 a German target keeps its source\'s placeholders and elements, each in the same element, in an order of its own', () => {
  const span = (id, inner) =>
    `<pc id="${id}" equivStart="START_TAG_SPAN" equivEnd="CLOSE_TAG_SPAN" type="other" dispStart="&lt;span class=&quot;with-stop&quot;&gt;" dispEnd="&lt;/span&gt;">${inner}</pc>`;
  const code = (id, inner) =>
    `<pc id="${id}" equivStart="START_TAG_CODE" equivEnd="CLOSE_TAG_CODE" type="other" dispStart="&lt;code&gt;" dispEnd="&lt;/code&gt;">${inner}</pc>`;
  const ph = (id) => `<ph id="${id}" equiv="PH_${id}" disp="{{ v${id} }}"/>`;
  const german = xliff('de', [
    ['dropped', 'src/a.ts:1', `Convert it with ${span('0', code('1', 'openssl'))}.`, `Wandeln Sie es mit ${code('1', 'openssl')} um.`],
    ['kept', 'src/b.ts:1', `Convert it with ${span('0', code('1', 'openssl'))}.`, `Wandeln Sie es mit ${span('0', `${code('1', 'openssl')} um.`)}`],
    ['moved', 'src/c.ts:1', `${ph('0')} as ${code('1', ph('2'))}`, `${ph('2')} als ${code('1', ph('0'))}`],
    ['reordered', 'src/d.ts:1', `${ph('0')} of ${ph('1')}`, `${ph('1')} von ${ph('0')}`],
  ]);
  assert.deepEqual(
    shapes(german).map((u) => u.id),
    ['dropped', 'moved'],
  );
});

test('R-UI-047 a count before a plural noun without a choice for one is named; an ICU plural, a choice in the code and a name pass', () => {
  const ph = (id, name) => `<ph id="${id}" equiv="${name}" disp="{{ ${name} }}"/>`;
  const source = xliff('', [
    ['bare', 'src/a.ts:3', `${ph('0', 'count')} filters active`],
    ['chosen', 'src/b.ts:3', `${ph('0', 'count')} filters active`],
    ['icu', 'src/c.html:1', `{VAR_PLURAL, plural, =1 {1 member} other {${ph('0', 'INTERPOLATION')} members}}`],
    ['name', 'src/d.ts:1', `${ph('0', 'name')} is released.`],
    ['of', 'src/e.html:1', `${ph('0', 'shown')} of ${ph('1', 'total')} entries`],
  ]);
  const files = {
    'src/a.ts': ['', '', '  return $localize`…`;'],
    'src/b.ts': ['', '  return count === 1', '    ? $localize`…` : $localize`…`;'],
  };
  assert.deepEqual(
    countsWithoutOne(source, (f) => files[f] ?? []).map((f) => f.id),
    ['bare', 'of'],
  );
});

test('R-UI-045 a count and its noun or unit with a plain space between them are named; a no-break space, a name and a preposition pass', () => {
  const ph = (id, name) => `<ph id="${id}" equiv="${name}" disp="${name}"/>`;
  const source = xliff('', [
    ['noun', 'src/a.ts:1', `on ${ph('0', 'count')} replicas`],
    ['kept', 'src/b.ts:1', `on ${ph('0', 'count')}${NBSP}replicas`],
    ['icu', 'src/c.html:1', `{VAR_PLURAL, plural, =1 {on 1 replica} other {on ${ph('0', 'INTERPOLATION')}${NBSP}replicas}}`],
    ['unit', 'src/d.ts:1', `${ph('0', 'minutes')} min`],
    ['severity', 'src/e.ts:1', `${ph('0', 'count')} Critical`],
    ['between', 'src/f.ts:1', `${ph('0', 'count')} new files`],
    ['name', 'src/g.ts:1', `${ph('0', 'name')} is released beside its files.`],
    ['of', 'src/h.ts:1', `1 of ${ph('0', 'total')}${NBSP}files`],
    ['number', 'src/i.html:1', 'Last 30 days'],
    ['repo.list.ask', 'src/j.ts:1', `Ask ${ph('0', 'owners')} owners`],
  ]);
  assert.deepEqual(
    brokenCounts(source).map((f) => `${f.id}: ${f.words}`),
    ['noun: {count} replicas', 'icu: 1 replica', 'unit: {minutes} min', 'severity: {count} Critical', 'between: {count} new', 'number: 30 days'],
  );
});

test('R-UI-045 a German target keeps a count with its noun: a capitalised noun, a unit and a word its source keeps are named', () => {
  const ph = (id, name) => `<ph id="${id}" equiv="${name}" disp="${name}"/>`;
  const german = xliff('de', [
    ['noun', 'src/a.ts:1', `on ${ph('0', 'count')}${NBSP}replicas`, `auf ${ph('0', 'count')} Replikaten`],
    ['one', 'src/b.ts:1', `on 1${NBSP}replica`, `auf 1 Replikat`],
    ['kept', 'src/c.ts:1', `${ph('0', 'count')}${NBSP}more hits`, `${ph('0', 'count')} weitere Treffer`],
    ['unit', 'src/d.ts:1', `${ph('0', 'h')}${NBSP}h`, `${ph('0', 'h')} Std`],
    ['fine', 'src/e.ts:1', `1 of ${ph('0', 'n')}${NBSP}files`, `1 von ${ph('0', 'n')}${NBSP}Dateien`],
    ['name', 'src/f.ts:1', `${ph('0', 'name')} is released.`, `${ph('0', 'name')} ist freigegeben.`],
    ['storage.tile.problems.worst-uploads', 'src/g.ts:1', `Worst: ${ph('0', 'id')}, uploads refused`, `Schwerstes: ${ph('0', 'id')} Uploads abgelehnt`],
  ]);
  assert.deepEqual(
    brokenCountsInTargets(german).map((f) => `${f.id}: ${f.words}`),
    ['noun: {count} Replikaten', 'one: 1 Replikat', 'kept: {count} weitere', 'unit: {h} Std'],
  );
});

test('R-UI-045 a label and the count after its colon with a plain space between them are named, in the source and in a German target that its source keeps', () => {
  const ph = (id, name) => `<ph id="${id}" equiv="${name}" disp="${name}"/>`;
  const source = xliff('', [
    ['parted', 'src/a.ts:1', `Service accounts: ${ph('0', 'count')}`],
    ['kept', 'src/b.ts:1', `Service accounts:${NBSP}${ph('0', 'count')}`],
    ['name', 'src/c.ts:1', `Rule: ${ph('0', 'subject')}`],
  ]);
  assert.deepEqual(
    brokenCounts(source).map((f) => `${f.id}: ${f.words}`),
    ['parted: accounts: {count}'],
  );
  const german = xliff('de', [
    ['parted', 'src/a.ts:1', `Service accounts:${NBSP}${ph('0', 'count')}`, `Servicekonten: ${ph('0', 'count')}`],
    ['kept', 'src/b.ts:1', `Service accounts:${NBSP}${ph('0', 'count')}`, `Servicekonten:${NBSP}${ph('0', 'count')}`],
    ['name', 'src/c.ts:1', `Rule: ${ph('0', 'subject')}`, `Regel: ${ph('0', 'subject')}`],
  ]);
  assert.deepEqual(
    brokenCountsInTargets(german).map((f) => `${f.id}: ${f.words}`),
    ['parted: Servicekonten: {count}'],
  );
});

test('R-UI-045 a template label whose interpolation follows its colon and a plain space is named, unless the markup or the list of names says it is no count', () => {
  const ph = (id, name, disp) => `<ph id="${id}" equiv="${name}"${disp ? ` disp="{{ ${disp} }}"` : ''}/>`;
  const pc = (tag, start, inner) => `<pc id="9" equivStart="START_TAG_${tag}" equivEnd="CLOSE_TAG_${tag}" type="other" dispStart="&lt;${start}&gt;" dispEnd="&lt;/x&gt;">${inner}</pc>`;
  const source = xliff('', [
    ['parted', 'src/a.html:1', `Refused polls: ${ph('0', 'INTERPOLATION', 'l.refused')}`],
    ['kept', 'src/b.html:1', `Refused polls:${NBSP}${ph('0', 'INTERPOLATION', 'l.refused')}`],
    ['second', 'src/c.html:1', `Of ${ph('0', 'INTERPOLATION', 'name')} (all): ${ph('1', 'INTERPOLATION_1', 'n')}`],
    ['icu', 'src/d.html:1', `{VAR_PLURAL, plural, =1 {Gone: 1${NBSP}rule.} other {Gone: ${ph('0', 'INTERPOLATION')}${NBSP}rules.}}`],
    ['bold', 'src/e.html:1', `${pc('STRONG', 'strong', 'Polls:')} ${pc('SPAN', 'span class=&quot;num&quot;', ph('1', 'INTERPOLATION', 'n'))}`],
    // An identifier and a time say so in the template.
    ['identifier', 'src/f.html:1', `Detached: ${pc('SPAN', 'span translate=&quot;no&quot;', ph('1', 'INTERPOLATION', 'ids'))}`],
    ['nested', 'src/g.html:1', `Held: ${pc('CODE', 'code translate=&quot;no&quot;', pc('SPAN', 'span', ph('1', 'INTERPOLATION', 'file')))}.`],
    ['time', 'src/h.html:1', `Last checked: ${pc('TIME', 'time', ph('1', 'INTERPOLATION', 'at | time'))}`],
    ['name', 'src/i.html:1', `Given by: ${ph('0', 'INTERPOLATION', 'name')}`],
    // A text of the code names its placeholders: brokenCounts judges it by the name.
    ['code', 'src/j.ts:1', `Rule: ${ph('0', 'subject')}`],
  ]);
  const names = new Map([['name', "a person's name"]]);
  assert.deepEqual(
    brokenTemplateLabels(source, names).map((f) => `${f.id}: ${f.words}`),
    ['parted: polls: {{{ l.refused }}}', 'second: (all): {{{ n }}}', 'icu: Gone: {INTERPOLATION}', 'bold: Polls: {{{ n }}}'],
  );
  // An exception that excuses nothing any more is named, so the list does not outlive its reason.
  assert.deepEqual(
    brokenTemplateLabels(source, new Map([...names, ['kept', 'a name'], ['gone', 'a name']])).filter((f) => f.stale).map((f) => f.id),
    ['kept', 'gone'],
  );
  // The German target keeps the space its source keeps, whatever the placeholder is called.
  const german = xliff('de', [
    ['parted', 'src/a.html:1', `Refused polls:${NBSP}${ph('0', 'INTERPOLATION', 'l.refused')}`, `Abgelehnte Abfragen: ${ph('0', 'INTERPOLATION', 'l.refused')}`],
    ['name', 'src/i.html:1', `Given by: ${ph('0', 'INTERPOLATION', 'name')}`, `Gegeben von: ${ph('0', 'INTERPOLATION', 'name')}`],
  ]);
  assert.deepEqual(brokenCountsInTargets(german).map((f) => f.id), ['parted']);
});

test('R-UI-045 a value and its unit in code with a plain space between them are named; a no-break space and a comment pass', () => {
  const code = [
    'return `${formatNumber(bytes, locale)} B`;',
    'return `${n}\\u00a0KiB`;',
    '<span class="muted">{{ c.maxMs | number }} ms</span>',
    '<span class="muted">{{ c.maxMs | number }}&nbsp;ms</span>',
    'return `${number} ${UNITS[unit]}`;',
    '// a value such as `${n} KiB` in a comment',
    'return `${name} is ready`;',
  ].join('\n');
  assert.deepEqual(
    brokenUnitsInCode(code).map((f) => f.line),
    [1, 3, 5],
  );
});

test("R-UI-045 a journey reads a text with a no-break space as the code writes it: `\\u00a0` in $localize, `&nbsp;` in a template", () => {
  const code = ['x = $localize`:@@a.one:1\\u00a0token revoked.`;', '<p i18n="@@a.many">{{ n }}&nbsp;tokens revoked.</p>'];
  assert.equal(codeText(code, 'a.one'), `1${NBSP}token revoked.`);
  assert.equal(codeText(code, 'a.many'), null);
  assert.equal(codeText(['<p i18n="@@a.text">Last 30&nbsp;days</p>'], 'a.text'), `Last 30${NBSP}days`);
});

test('R-UI-047 the rewrite takes the extraction\'s order and notes and keeps every target and a changed source', () => {
  const extracted = xliff('', [
    ['a', 'src/a.ts:10', 'Save'],
    ['b', 'src/b.html:4,5', 'Delete'],
    ['c', 'src/c.ts:7', 'New text'],
    ['d', 'src/d.ts:1', 'Open'],
  ]);
  const german = xliff('de', [
    ['b', 'src/b.html:2,3', 'Delete', 'Löschen'],
    ['a', 'src/a.ts:10', 'Save', 'Speichern'],
    ['d', 'src/d.ts:1', 'Opened', 'Geöffnet'],
    ['gone', 'src/gone.ts:3', 'Old', 'Alt'],
  ]);
  const out = rewrite(extracted, german);
  assert.equal(
    out,
    xliff('de', [
      ['a', 'src/a.ts:10', 'Save', 'Speichern'],
      ['b', 'src/b.html:4,5', 'Delete', 'Löschen'],
      ['d', 'src/d.ts:1', 'Opened', 'Geöffnet'],
    ]),
  );
  assert.deepEqual(compare(extracted, out), { missing: ['c'], stale: [], notes: [], source: ['d'] });
  assert.equal(rewrite(extracted, out), out, 'a second rewrite changes nothing');
});

test('R-UI-175 R-UI-176 vertical-align: middle and align-items: last baseline fail the check, the line rule and a table cell\'s alignment pass', () => {
  const bad = [
    '.material-icons.inline {\n  font-size: 1.125rem;\n  vertical-align: middle;\n}',
    ':host {\n  display: inline-block;\n  vertical-align: middle;\n}',
    '.external-link {\n  display: inline-flex;\n  align-items: last baseline;\n}',
    '.table td .chip {\n  vertical-align: middle;\n}',
  ];
  for (const css of bad) assert.equal(offTheLine(css).length, 1, css);
  const good = [
    '.material-icons.inline {\n  vertical-align: top;\n  margin-block: calc((var(--quader-line) - 1em) / 2);\n}',
    'table.data {\n  thead th {\n    vertical-align: middle;\n  }\n}',
    'td.num,\nth.num {\n  vertical-align: middle;\n}',
    '// at `vertical-align: middle` they stood 1.5 px under it.\n.x { vertical-align: top; }',
  ];
  for (const css of good) assert.deepEqual(offTheLine(css), [], css);
});

test("R-UI-171 a separator drawn by CSS outside the app's separator rules fails the check; a measured dot and a separator that ends its item pass", () => {
  const bad = [
    ".find-where > span::before {\n  content: '·';\n  margin-inline: 8px;\n}",
    '.trail a + a::before {\n  content: "/";\n}',
    ".crumbs {\n  span + span::before {\n    content: '›';\n  }\n}",
    ".meta::after {\n  content: '\\00b7';\n}",
    ".dot-before::before,\n.facts > *::before {\n  content: '·';\n}",
    "nav ol {\n  li + li::before {\n    content: '/';\n  }\n}",
  ];
  for (const css of bad) assert.equal(separatorsOutsideTheRules(css).length, 1, css);
  const good = [
    ".dot-before::before {\n  content: '·';\n  color: var(--quader-text-muted);\n}",
    ".dot-separated {\n  display: inline-flex;\n\n  > *::before {\n    content: '·';\n  }\n}",
    ".level-trail {\n  display: flex;\n\n  li:not(:last-child)::after {\n    content: '›';\n  }\n}",
    ".path {\n  .seg:not(:last-child)::after {\n    content: '/';\n  }\n}",
    ".sort::after {\n  content: 'arrow_upward';\n}",
    "// a line that starts with content: '·' in a comment\n.x { content: ''; }",
  ];
  for (const css of good) assert.deepEqual(separatorsOutsideTheRules(css), [], css);
});

test('R-UI-044 the focus ring stands only as the whole outline: used as a colour it fails the lint', () => {
  const bad = ['.option[data-active] {\n  outline: 2px solid var(--quader-focus-ring, currentColor);\n}', '.x { box-shadow: 0 0 0 2px var(--quader-focus-ring); }'];
  for (const css of bad) assert.equal(focusRingMisuse(css).length, 1, css);
  const good = [
    '.option:focus-visible {\n  outline: var(--quader-focus-ring);\n  outline-offset: -2px;\n}',
    ':root {\n  --quader-focus-ring: 2px solid var(--quader-accent);\n}',
  ];
  for (const css of good) assert.deepEqual(focusRingMisuse(css), [], css);
});

test('R-UI-046 a monospace face is the token\'s: a stylesheet that names one of its own fails the lint', () => {
  const bad = [
    '.raw {\n  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;\n}',
    'input { font-family: monospace; }',
    '.x {\n  font: 400 0.8rem / 1.5 Menlo, Consolas, monospace;\n}',
  ];
  for (const css of bad) assert.equal(ownMonospace(css).length, 1, css);
  const good = [
    '.raw {\n  font-family: var(--quader-font-mono);\n}',
    ':root {\n  --quader-font-mono: ui-monospace, SFMono-Regular, Menlo, monospace;\n}',
    '// the browser default monospace stood here\n.x { font: var(--quader-type-label-large); }',
  ];
  for (const css of good) assert.deepEqual(ownMonospace(css), [], css);
});

test("a journey's text named by its ID must be a plain unit of the translation files and the code's words", () => {
  const en =
    '<unit id="nav.a">\n<segment>\n<source>Security dashboard</source>\n</segment>\n</unit>\n' +
    '<unit id="nav.b">\n<segment>\n<source>Malware</source>\n</segment>\n</unit>\n' +
    '<unit id="nav.c">\n<segment>\n<source>Found <ph id="0"/> items</source>\n</segment>\n</unit>\n' +
    '<unit id="nav.d">\n<segment>\n<source>Signatures &amp; keys</source>\n</segment>\n</unit>\n';
  const de = '<unit id="nav.a">\n<segment>\n<source>Security dashboard</source>\n<target>Sicherheits-Dashboard</target>\n</segment>\n</unit>\n';
  const code = ["label: $localize`:@@nav.a:Security dashboard`,", "label: $localize`:@@nav.b:Malware scan`,", '<h2 i18n="@@nav.d">Signatures &amp; keys</h2>'];
  const journey = [
    "await nav.getByRole('link', { name: ui('nav.a') }).click();",
    "await expect(x).toHaveAccessibleName(ui('nav.a', 'de'));",
    "await nav.getByRole('link', { name: ui('nav.b') }).click();",
    "await nav.getByRole('link', { name: ui('nav.c') }).click();",
    "await nav.getByRole('link', { name: ui('nav.gone') }).click();",
    "await nav.getByRole('link', { name: ui('nav.b', 'de') }).click();",
  ].join('\n');
  const found = journeyTextFindings(journey, en, de, code);
  assert.deepEqual(
    found.map((f) => [f.line, f.id]),
    [
      [3, 'nav.b'],
      [4, 'nav.c'],
      [5, 'nav.gone'],
      [6, 'nav.b'],
    ],
  );
  assert.match(found[0].problem, /the code says "Malware scan" and messages.xlf "Malware"/);
  assert.match(found[1].problem, /no plain source/);
  assert.match(found[3].problem, /no plain German target/);
  // A walk of the renders names the run's language: its ID is held to both files.
  const walk = ["await page.getByRole('button', { name: ui('nav.a', locale) }).click();", "await page.getByRole('button', { name: ui('nav.e', locale) }).click();"].join('\n');
  const withKeys = `${en}<unit id="nav.e">\n<segment>\n<source>Keys</source>\n</segment>\n</unit>\n`;
  assert.deepEqual(
    journeyTextFindings(walk, withKeys, de, code).map((f) => [f.line, f.id, f.problem]),
    [[2, 'nav.e', 'no plain German target of the ID in the translation file']],
  );
  // A template's text keeps the white space around it in the source; the code's words are the same words.
  const spaced = '<unit id="nav.f">\n<segment>\n<source> (signatures)</source>\n</segment>\n</unit>\n';
  assert.deepEqual(journeyTextFindings("await page.getByRole('button', { name: ui('nav.f') });", spaced, de, ['<span i18n="@@nav.f"> (signatures)</span>']), []);
});

test("a test name that carries a decision's number fails the check, one that carries a requirement ID passes", () => {
  const spec = [
    "describe('The list (Q-UI-420, R-UI-100)', () => {",
    "  it('R-UI-100 a chip removes only its filter', () => {});",
    "  it('ADR-203 the old route answers Page not found', () => {});",
    '  it(',
    "    'a title on its own line ' +",
    "      'that goes on with Q-AUTH-6',",
    '    () => {},',
    '  );',
    '  test.describe(`a template ${kind} with Q-CI-26`, () => {});',
    "  it.each([['a'], ['b']])('a row %s of Q-UI-700', () => {});",
    "  test.step('Q-UI-1046 a step of a journey', async () => {});",
    "  it('names the decision only in its comment', () => {}); // Q-UI-422",
    "  it('reads a word like Q-X or QUI-1 as no number', () => {});",
    "  test.beforeAll('Q-UI-1 a hook has no title to check', () => {});",
    "  expect(/Q-UI-1/.test('Q-UI-1')).toBe(true);",
    "  expect(/it\\('Q-UI-2/.test(source)).toBe(true);",
    `  const fixture = "it('Q-UI-3 the source of another test is no test of this file')";`,
    '});',
  ].join('\n');
  const found = decisionNumbersInTestNames(spec);
  assert.deepEqual(
    found.map((f) => f.line),
    [1, 3, 5, 9, 10, 11],
  );
  assert.equal(found[2].title, 'a title on its own line that goes on with Q-AUTH-6');
});

test('R-UI-024 a sort of an API module that is not the API description\'s fails the rule, and a text asserted to be a sort', () => {
  const bad = ["  readonly sort?: 'name' | '-name';", '  readonly sort?: string;', "export type ThingSort = 'name' | '-name';", 'export type ThingSort ='];
  for (const line of bad) assert.deepEqual(looseSorts(line, true), [{ line: 1, text: line.trim() }]);
  assert.deepEqual(looseSorts(bad.join('\n'), false), []);
  assert.equal(looseSorts('const s = this.sort() as PackageSort;', false).length, 1);
  const good = ["  readonly sort?: SortOf<'/api/v1/users'>;", "export type S = 1;\nexport type UsageSort = SortOf<'/a'> & SortOf<'/b'>;", '  readonly sort?: PackageSort;'];
  for (const text of good) assert.deepEqual(looseSorts(text, true), []);
});

test('R-UI-024 a table whose columns or sort are of any text, an asserted key and a sort put together by hand fail the rule; the table itself may', () => {
  const bad = [
    '  protected readonly columns: readonly SortableColumn<string>[] = [',
    '  protected readonly sort = signal<TableSort<string>>(first);',
    '    const key = sort.column as SortKey<UserSort>;',
    "    this.api.users({ sort: sort.direction === 'desc' ? '-name' : 'name' });",
    "    this.navigate({ sort: `${s.direction === 'desc' ? '-' : ''}${s.column}` });",
    '    const t = x as TableSort<UserSort>;',
  ];
  for (const line of bad) assert.deepEqual(looseSorts(line, false), [{ line: 1, text: line.trim() }], line);
  assert.deepEqual(looseSorts(bad.slice(0, 5).join('\n'), false, true), []);
  const good = ['  readonly columns: readonly SortableColumn<SortKey<UserSort>>[] = [', '    this.api.users({ sort: sortValue(this.sort()) });', "{ column: 'name', direction: 'desc' }"];
  for (const text of good) assert.deepEqual(looseSorts(text, false), [], text);
});

test('R-UI-173 a tab strip without quaderTabStrip or without the import of TabStrip fails the check; a marked, imported one passes', () => {
  const marked = '<nav quaderTabStrip class="tab-nav profile-nav" aria-label="Profile pages"><a class="tab-link">Profile</a></nav>';
  const bare = marked.replace('quaderTabStrip ', '');
  const ok = { unmarked: [], unimported: false };
  assert.deepEqual(tabStripFindings(`@Component({ imports: [RouterLink, TabStrip], template: \`${marked}\` })`), ok);
  assert.deepEqual(tabStripFindings("@Component({ imports: [TabStrip], templateUrl: './list.html' })", marked), ok);
  // The tablist of the tab group: the attributes on lines of their own.
  assert.deepEqual(tabStripFindings('@Component({ imports: [TabList, TabStrip], template: `<div\n  ngTabList\n  quaderTabStrip\n  class="tab-nav"\n>` })'), ok);
  assert.deepEqual(tabStripFindings(`@Component({ imports: [RouterLink, TabStrip], template: \`${bare}\` })`).unmarked, [bare.slice(0, bare.indexOf('>') + 1)]);
  assert.equal(tabStripFindings(`@Component({ imports: [RouterLink], template: \`${marked}\` })`).unimported, true);
  assert.equal(tabStripFindings("@Component({ imports: [RouterLink], templateUrl: './list.html' })", marked).unimported, true);
  assert.equal(tabStripFindings('@Component({ template: `<div quaderTabStrip class="view-tabs tab-nav"></div>` })').unimported, true);
  assert.deepEqual(tabStripFindings('@Component({ imports: [RouterLink], template: `<nav class="tab-navigation"></nav>` })'), ok);
  assert.deepEqual(tabStripFindings('/** The links of `<nav class="tab-nav">`. */ @Directive({ selector: \'[quaderTabStrip]\' })'), ok);
});

test('R-UI-214 a template that binds a server sentence fails the rule, technical details and a code in words pass', () => {
  const bad = [
    '<p class="hint">{{ basis }}</p>\n<p>{{ trend().basis }}</p>',
    '<span translate="no">{{ err.detail }}</span>',
    '<dd>{{ s.errors.lastMessage ?? \'–\' }}</dd>',
    '<p class="hint" translate="no">{{ p?.note }}</p><span>{{ w.detail }}</span>',
    ': {{ l.discoveryNote }}',
    '<span>{{ i.keys!.lastError }}</span>',
  ];
  assert.deepEqual(
    bad.flatMap((t) => serverTextBindings(t).map((b) => b.expression)),
    ['trend().basis', 'err.detail', 's.errors.lastMessage', 'w.detail', 'l.discoveryNote', 'i.keys.lastError'],
  );
  const good = [
    '<quader-technical-details [text]="err.detail" />',
    '<p class="hint">{{ noteText(code) }}</p>',
    '<span>{{ errorText(err.code) }}</span>',
    '<span>{{ detailOf(err) }}</span>',
    '<span>{{ r.description }}</span>',
  ];
  assert.deepEqual(good.flatMap((t) => serverTextBindings(t)), []);
});

test('R-UI-214 an allowed binding passes in its own file only', () => {
  const log = '<li><span class="level" translate="no">{{ m.level }}</span>&ngsp;<span lang="en" translate="no">{{ m.message }}</span></li>';
  assert.deepEqual(serverTextFindings('src/app/features/packages/ansible-import-task.ts', log), []);
  assert.deepEqual(serverTextFindings('src/app/features/packages/other.ts', log), [{ line: 1, expression: 'm.message' }]);
});

test('R-UI-14180 a text written past the renderer fails the rule; shownText, a reason and what shows nothing pass', () => {
  const bad = [
    'span.textContent = name;',
    "el.innerText = alt ?? '';",
    'node.nodeValue = name;',
    'doc.createTextNode(name)',
    'p.insertAdjacentText("beforeend", name)',
    'document.title = name;',
    'this.title.setTitle(name);',
    'inject(Title).setTitle(name);',
    'private readonly describer = inject(AriaDescriber);',
    'constructor(private readonly live: LiveAnnouncer) {}',
    "a.setAttribute('aria-label', name);",
    'span.textContent = name; // shown-text: own',
  ];
  for (const line of bad) assert.deepEqual(unsignedTexts(`const a = 1;\n${line}`), [{ line: 2, text: line }], line);
  const good = [
    'span.textContent = shownText(name);',
    "span.textContent = 'x'; // shown-text: an icon's name",
    "// shown-text: an icon's name\nspan.textContent = 'x';",
    "if (span.textContent === name) return;",
    "const text = cell.textContent?.trim() ?? '';",
    'this.setTitle(v);',
    "import { LiveAnnouncer } from '@angular/cdk/a11y';",
    "a.setAttribute('data-name', name);",
  ];
  for (const source of good) assert.deepEqual(unsignedTexts(source), [], source);
});

test("R-UI-216 a resource's failure made by hand and a read that clears its notice's failure before the answer fail the rule", () => {
  const made = [
    'readonly failure = computed(() => {\n  const e = this.loaded.error();\n  return e ? asApiError(e) : null;\n});',
    'readonly failure = computed(() => toApiError(this.rows.error()));',
    '@if (contents.error(); as e) {\n  <quader-error-notice [error]="error(e)" (retry)="contents.reload()" />\n}',
  ];
  assert.deepEqual(made.map((t) => handMadeFailures(t).length), [1, 1, 1]);
  assert.deepEqual(handMadeFailures('readonly failure = failureOf(this.loaded, { also: [this.formats] });'), []);

  const notice = '@if (loadError(); as e) {\n  <quader-error-notice [error]="e" (retry)="load()" />\n}';
  const table = '<quader-data-table\n  [loaded]="loaded()"\n  [hasMore]="rows().length > 0"\n  [error]="error()"\n  (retry)="load()"\n>';
  const clearing =
    'class A {\n  async load(): Promise<void> {\n    this.loadError.set(null);\n    this.error.set(null);\n    try {\n      this.v.set(await this.api.get());\n    } catch (e) {\n      this.loadError.set(asApiError(e));\n    }\n  }\n}';
  const keeping =
    'class A {\n  async load(): Promise<void> {\n    try {\n      this.v.set(await this.api.get());\n      this.loadError.set(null);\n      this.error.set(null);\n    } catch (e) {\n      this.loadError.set(asApiError(e));\n    }\n  }\n}';
  assert.deepEqual(clearedBeforeAnswer(notice, clearing).map((f) => f.line), [1]);
  assert.deepEqual(clearedBeforeAnswer(table, clearing).map((f) => f.line), [1]);
  assert.deepEqual(clearedBeforeAnswer(notice, keeping), []);
  assert.deepEqual(clearedBeforeAnswer(table, keeping), []);
  // A method the retry calls before it waits counts as its own.
  const delegating = 'class A {\n  load(): void {\n    this.reset();\n    void this.fetch();\n  }\n  private reset(): void {\n    this.loadError.set(null);\n  }\n}';
  assert.deepEqual(clearedBeforeAnswer(notice, delegating).map((f) => f.line), [1]);
});

test('R-UI-217 a loading sentence without the spinner, a list without its sentence, a held act without it and a spin of its own fail the rule', () => {
  const file = 'src/app/features/probe/probe.ts';
  const bad = [
    '<p role="status" i18n="@@probe.loading">Loading the members.</p>',
    '<span i18n="@@probe.reading">Reading the package from the upstream.</span>',
    '<quader-data-table [caption]="c" [columns]="cols" [loading]="list.loading()" />',
    '<button class="btn btn-confirm" type="submit" [disabled]="saving() || !dirty()" i18n="@@probe.save">Save changes</button>',
    '@keyframes turn {\n  to {\n    transform: rotate(360deg);\n  }\n}',
  ];
  assert.deepEqual(
    bad.map((t) => busyFindings(file, t).length),
    [1, 1, 1, 1, 1],
  );
  const good = [
    '<quader-loading i18n="@@probe.loading">Loading the members.</quader-loading>',
    '<option value="" selected i18n="@@probe.options">Loading repositories…</option>',
    '<quader-data-table [caption]="c" [columns]="cols" [loading]="list.loading()" loadingText="Loading the members." i18n-loadingText="@@probe.l" />',
    '<button class="btn btn-confirm" type="submit" [disabled]="saving() || !dirty()" [quaderBusy]="saving()" i18n="@@probe.save">Save changes</button>',
    '<button class="btn btn-tertiary" type="button" [disabled]="saving()" quaderDialogClose i18n="@@probe.cancel">Cancel</button>',
    '<button class="btn" type="button" [disabled]="!dirty()" (click)="save()">Save</button>',
    '@keyframes quader-appear {\n  from {\n    visibility: hidden;\n  }\n}',
  ];
  assert.deepEqual(good.flatMap((t) => busyFindings(file, t)), []);
});

test("R-UI-217 a skeleton with its sentence passes in a popover of SKELETON_PLACES and fails anywhere else", () => {
  const bar = '<quader-skeleton i18n="@@probe.loading">Loading the command.</quader-skeleton>';
  assert.deepEqual(busyFindings('src/app/views/packages/client-command.ts', bar), []);
  assert.equal(busyFindings('src/app/features/probe/probe.ts', bar).length, 1);
});

test('R-UI-217 a held button that is no act passes in its own file only', () => {
  const add = '<button class="btn btn-default" type="button" [disabled]="loading() !== null" (click)="add(field)">Add</button>';
  assert.deepEqual(busyFindings('src/app/features/ci/name-picker.ts', add), []);
  assert.equal(busyFindings('src/app/features/ci/other.ts', add).length, 1);
});

test('R-UI-223 a view that imports the session, the API client, a dialog, an API class or an act behind a helper fails the rule', () => {
  const view = 'src/app/views/packages/probe.ts';
  const modules = {
    'src/app/shared/signatures/gate-releases': "import { SessionStore } from '../../core/session-store';\nimport { QuaderDialog } from '../ui/dialog';\n",
    'src/app/shared/format-size': 'export function formatSize(n: number): string {\n  return `${n}`;\n}\n',
    'src/app/core/format-names': "import { RepositoriesApi } from '../api/repositories-api';\n",
  };
  const read = (m) => modules[m] ?? null;
  const bad = [
    "import { SessionStore } from '../../core/session-store';",
    "import { ApiClient } from '../../api/client';",
    "import { QuaderDialog } from '../../shared/ui/dialog';",
    "import { PackageVersion, PackagesApi } from '../../api/packages-api';",
    "import {\n  DeprecationDialogData,\n  reasonText,\n} from '../../features/packages/deprecation-dialog';",
    "import { GateActions } from '../../shared/signatures/gate-releases';",
  ];
  assert.deepEqual(
    bad.map((t) => viewFindings(view, t, read).length),
    [1, 1, 1, 1, 1, 1],
  );
  const good = [
    "import { PackageVersion } from '../../api/packages-api';",
    "import { PackageReads } from '../../api/package-reads';",
    "import type { SessionStore } from '../../core/session-store';",
    "import { formatSize } from '../../shared/format-size';",
    "import { FormatCatalog } from '../../core/format-names';",
    "import { Component, inject } from '@angular/core';",
  ];
  assert.deepEqual(good.flatMap((t) => viewFindings(view, t, read)), []);
});

test('R-UI-223 the rule holds the files below src/app/views/ only, and not their specs', () => {
  const t = "import { SessionStore } from '../../core/session-store';";
  assert.equal(viewFindings('src/app/views/vulnerabilities/probe.ts', t, () => null).length, 1);
  assert.deepEqual(viewFindings('src/app/features/packages/package-version.ts', t, () => null), []);
  assert.deepEqual(viewFindings('src/app/views/packages/probe.spec.ts', t, () => null), []);
});

test('R-UI-228 R-BAS-119 the Bastion bundle check names the client, the session, a screen and a dialog that put bytes into the build', () => {
  const output = (inputs) => ({ outputs: { 'chunk-A.js': { inputs } } });
  const used = (...paths) => Object.fromEntries(paths.map((p) => [p, { bytesInOutput: 10 }]));
  const meta = output({
    ...used(
      'src/app/api/client.ts',
      'src/app/api/packages-api.ts',
      'src/app/api/legal-api-http.ts',
      'src/app/core/session-store.ts',
      'src/app/features/login/login.ts',
      'src/app/features/admin/thing.ts',
      'src/app/features/packages/deprecation-dialog.ts',
      'src/app/shared/ui/dialog.ts',
    ),
    // Tree-shaken: in the graph without a byte, so it passes.
    'src/app/api/repositories-api.ts': { bytesInOutput: 0 },
  });
  const found = bastionBundleFindings(meta).map((f) => f.path);
  assert.deepEqual(found, [
    'src/app/api/client.ts',
    'src/app/api/legal-api-http.ts',
    'src/app/api/packages-api.ts',
    'src/app/core/session-store.ts',
    'src/app/features/admin/thing.ts',
    'src/app/features/login/login.ts',
    'src/app/features/packages/deprecation-dialog.ts',
    'src/app/shared/ui/dialog.ts',
  ]);
  const clean = output(
    used(
      'src/app/api/package-reads.ts',
      'src/app/api/legal-api.ts',
      'src/app/api/refs.ts',
      'src/app/views/packages/package-version-view.ts',
      'src/app/features/packages/package-links.ts',
      'src/app/features/limits/figures.ts',
      'src/app/features/limits/limit-text.ts',
      'src/bastion/data/reads.ts',
      'node_modules/@angular/core/fesm2022/core.mjs',
    ),
  );
  assert.deepEqual(bastionBundleFindings(clean), []);
});

test('R-UI-250 a time formatted beside the one formatter fails the lint, in the code and in a template', () => {
  const bad = [
    "<td>{{ at | date: 'medium' }}</td>",
    "<time>{{ at|date }}</time>",
    "import { DatePipe } from '@angular/common';",
    "const t = formatDate(at, 'shortTime', locale);",
    "const f = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' });",
    'const d = at.toLocaleDateString();',
    'const d = new Date(at).toLocaleString();',
  ];
  for (const line of bad) assert.equal(directTimeFormatting('src/app/features/probe/probe.ts', line).length, 1, line);
  const good = [
    "<td>{{ at | time }}</td>",
    "const t = formatTime(at, { part: 'time' });",
    'const n = count.toLocaleString();',
    '// no DatePipe here, nor | date',
    ' * Intl.DateTimeFormat is the formatter\'s own.',
  ];
  for (const line of good) assert.deepEqual(directTimeFormatting('src/app/features/probe/probe.ts', line), [], line);
  assert.deepEqual(directTimeFormatting(TIME_FORMATTER, "const f = new Intl.DateTimeFormat('en-US');"), []);
});

test('R-UI-045 "last" in the sentence before a relative time fails the lint, which can begin with it itself ("last week")', () => {
  const time = '<quader-time-ago [at]="at" absolute="title" />';
  const bad = [
    `<span><ng-container i18n="@@probe.used">last used</ng-container>&ngsp;${time}</span>`,
    `<span i18n="@@probe.built"\n  >Last built ${time}</span>`,
    `<p>{{ n }} times since {{ since }}, last ${time}</p>`,
    `<ng-container i18n="@@probe.last">last</ng-container\n>&ngsp;${time}`,
    `<span>last</span> <span>${time}</span>`,
  ];
  for (const text of bad) assert.equal(lastBeforeRelativeTime(text).length, 1, text);
  assert.equal(lastBeforeRelativeTime(`<p>\n  <b>x</b>\n  last used ${time}</p>`)[0].line, 3);
  const good = [
    `<span><ng-container i18n="@@probe.last">used</ng-container>&ngsp;${time}</span>`,
    `<p>{{ n }} times since {{ since }}, most recently ${time}</p>`,
    `<dt>Last used</dt><dd>${time}</dd>`,
    `<p>Kept at last. Built ${time}</p>`,
    '<p>last used {{ at | time }}</p>',
  ];
  for (const text of good) assert.deepEqual(lastBeforeRelativeTime(text), [], text);
});

test('R-UI-171 a marked value before a mark outside the with-stop wrapper fails the lint, in a template and in a German target', () => {
  const bad = [
    'older than <code translate="no">vulnerabilities.stale_after</code>. Scanning goes on',
    'its container\n  <code translate="no">database</code>.</span',
    '<code translate="no"> {{ parentLabel }}</code\n  >.',
    '<span class="with-stop"><code translate="no">a</code></span> and <code translate="no">b</code>)',
  ];
  for (const text of bad) assert.equal(unwrappedStops(text).length, 1, text);
  assert.deepEqual(
    unwrappedStops('held in <code translate="no">{{ key }}</code>,\n<code translate="no">{{ other }}</code>:').map((f) => f.line),
    [1, 2],
  );
  const good = [
    'from <span class="with-stop"><code translate="no">QUADER_TOKEN</code>.</span>',
    '&ngsp;<span class="with-stop">(<code translate="no">{{ p.id }}</code>)</span>:',
    ' (<span class="with-stop"><code translate="no">{{ f.malware.signature }}</code>).</span>',
    'the key <code translate="no">{{ key }}</code> stays',
  ];
  for (const text of good) assert.deepEqual(unwrappedStops(text), [], text);
  const span = (id) =>
    `<pc id="${id}" equivStart="START_TAG_SPAN" equivEnd="CLOSE_TAG_SPAN" type="other" dispStart="&lt;span class=&quot;with-stop&quot;&gt;" dispEnd="&lt;/span&gt;">`;
  const code = (id) =>
    `<pc id="${id}" equivStart="START_TAG_CODE" equivEnd="CLOSE_TAG_CODE" type="other" dispStart="&lt;code translate=&quot;no&quot;&gt;" dispEnd="&lt;/code&gt;">`;
  const unit = (id, target) => `<unit id="${id}"><segment><source>x</source><target>${target}</target></segment></unit>`;
  const xlf = [
    unit('bare', `im Log ${code(0)}database</pc>, warum.`),
    unit('placeholder', `Schlüssel ${code(0)}<ph id="0" equiv="INTERPOLATION" disp="{{ key }}"/></pc>.`),
    unit('wrapped', `aus ${span(0)}${code(1)}QUADER_TOKEN</pc>.</pc>`),
    unit('paren', `${span(0)}(${code(1)}<ph id="0" equiv="INTERPOLATION" disp="{{ id }}"/></pc>)</pc>`),
    unit('no-mark', `der Schlüssel ${code(0)}k</pc> bleibt`),
  ].join('\n');
  assert.deepEqual(unwrappedStopsInTargets(xlf), ['bare', 'placeholder']);
});

test('R-UI-171 a with-stop wrapper that starts with a space fails the lint, in a template and in a German target', () => {
  assert.deepEqual(spacedWrappers('in <code translate="no">f</code><span class="with-stop"> (<code translate="no">s</code>).</span>'), [1]);
  assert.deepEqual(spacedWrappers('x\n<span class="with-stop">\n  (<code translate="no">s</code>)</span>'), [2]);
  const good = [
    'in <code translate="no">f</code> (<span class="with-stop"><code translate="no">s</code>).</span>',
    '<span class="with-stop">\n  <code translate="no">{{ key }}</code>.</span>',
    '&ngsp;<span class="with-stop">(<code translate="no">{{ p.id }}</code>)</span>:',
  ];
  for (const text of good) assert.deepEqual(spacedWrappers(text), [], text);
  const span = `<pc id="2" equivStart="START_TAG_SPAN" equivEnd="CLOSE_TAG_SPAN" type="other" dispStart="&lt;span class=&quot;with-stop&quot;&gt;" dispEnd="&lt;/span&gt;">`;
  const unit = (id, target) => `<unit id="${id}"><segment><source>x</source><target>${target}</target></segment></unit>`;
  const xlf = [unit('spaced', `in f${span} (s).</pc>`), unit('outside', `in f (${span}s).</pc>`)].join('\n');
  assert.deepEqual(spacedWrappersInTargets(xlf), ['spaced']);
});

test("a render's answer with a body past the typed helpers fails the rule; the helpers, a passed-on answer and a marked body pass", () => {
  const bad = [
    "await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ items: [] }) });",
    'await route.fulfill({ response: res, json: { ...body, internal: false } });',
    'await route.fulfill({ ...answerOf(body) });',
    'await route.fulfill(problem(404, "Not Found"));',
    "await route.fulfill({ path: 'fixtures/list.json' });",
    'route.fulfill({\n  status: 200,\n  // the list\n  body: JSON.stringify(list),\n});',
  ];
  for (const text of bad) assert.equal(untypedAnswers(text).length, 1, text);
  assert.match(untypedAnswers(bad[0])[0].problem, /a body past the typed helpers/);
  assert.deepEqual(untypedAnswers('const a = 1;\n\nawait route.fulfill({ json: x });').map((f) => f.line), [3]);
  const good = [
    "await answer<'CiEvaluateResult'>(route, { matched: [], claimGroups: [] });",
    "await amend<'AuthzMe'>(route, { internal: false });",
    'await route.fulfill({ response });',
    "await route.fulfill({ status: 204, headers: { 'Cache-Control': 'no-store' } });",
    '// answer-untyped: a page of HTML, which no schema of the API describes.\nawait route.fulfill({ status: 502, body: page });',
    "await route.fulfill({ status: 502, body: page }); // answer-untyped: a page of HTML",
    '/* route.fulfill({ body: x }) in a comment */',
    "const text = 'route.fulfill({ body: x })';",
  ];
  for (const text of good) assert.deepEqual(untypedAnswers(text), [], text);
  // The mark without its reason is no mark.
  assert.equal(untypedAnswers('// answer-untyped:\nawait route.fulfill({ body: x });').length, 1);
});

test("a walk that locates or asserts English words of the pages fails the rule; a place, an ID, a value and a marked literal pass", () => {
  const unit = (id, en, de) => [`<unit id="${id}">\n<segment>\n<source>${en}</source>\n</segment>\n</unit>`, `<unit id="${id}">\n<segment>\n<source>${en}</source>\n<target>${de}</target>\n</segment>\n</unit>`];
  const units = [
    unit('a.delete', 'Delete', 'Löschen'),
    unit('a.private', 'Private', 'Privat'),
    unit('a.retry', 'Retry', 'Erneut versuchen'),
    unit('a.details', 'Details', 'Details'),
    unit('a.actions', 'Actions for <ph id="0" equiv="name"/>', 'Aktionen für <ph id="0" equiv="name"/>'),
    unit('a.limited', 'Too many searches. Suggestions return in <ph id="0" equiv="seconds"/> s.', 'Zu viele Suchen. Vorschläge kommen in <ph id="0" equiv="seconds"/> s wieder.'),
    unit('a.save', 'Save changes', 'Änderungen speichern'),
    unit('a.main', 'Main', 'Haupt'),
  ];
  const words = pageWords(units.map((u) => u[0]).join('\n'), units.map((u) => u[1]).join('\n'));
  const bad = [
    "await page.getByRole('button', { name: 'Delete' }).click();",
    "await page.getByRole('radio', { name: /^Private/ }).check();",
    "await page.getByRole('button', { name: 'Actions for scanner-trivy' }).click();",
    'await page.getByRole(\'button\', { name: `Actions for ${name}` }).click();',
    "await expect(page.locator('.status')).toContainText('Too many searches');",
    "await page.getByRole('button', { name: 'Save changes (signatures)' }).click();",
    "await expect(page.locator('main notice button', { hasText: 'Retry' })).toBeVisible();",
    "await expect(page.getByText(narrow ? 'Private' : 'Details')).toBeVisible();",
    // The words a selector reads: an attribute a person hears, and Playwright's text selectors.
    "await drawer.locator('select[aria-label=\"Private\"]').selectOption('x');",
    "await page.locator('main button:has-text(\"Save changes\")').click();",
    // A helper of the file that passes its parameter on as a name takes words there.
    "const heading = (name: string) => list.getByRole('group', { name, exact: true });\nawait expect(heading('Private')).toBeVisible();",
  ];
  for (const text of bad) assert.equal(englishLocators(text, words).length, 1, text);
  assert.deepEqual(
    englishLocators("const a = 1;\nawait page.getByLabel('Delete').click();", words).map((f) => [f.line, f.literal, f.id, f.german]),
    [[2, "'Delete'", 'a.delete', 'Löschen']],
  );
  const good = [
    "await page.getByRole('button', { name: ui('a.delete', locale) }).click();",
    "await page.locator('main #class-private').check();",
    "await page.locator('main [data-testid=\"delete\"]').click();",
    "await page.locator('main button[aria-label=\"scanner-trivy\"]').click();",
    "await page.getByRole('button', { name: 'Details' }).click();",
    "await expect(page.locator('main quader-error-notice button', { hasText: /^(Retry|Erneut versuchen)$/ })).toBeVisible();",
    "await page.getByRole('button', { name: 'scanner-trivy' }).click();",
    "await answer<'Item'>(route, { name: 'Delete', state: 'Private' });",
    "await takeOption(page, 'main'); // walk-words: the branch's name",
    "// walk-words: the server's word, shown as it is\nawait expect(page.getByText('Main', { exact: true })).toBeVisible();",
  ];
  for (const text of good) assert.deepEqual(englishLocators(text, words), [], text);
  // The mark without its reason is no mark.
  assert.equal(englishLocators("// walk-words:\nawait page.getByText('Delete').click();", words).length, 1);
});

test('R-UI-042 a dialog that can show a failure opened narrower than the shared width fails the rule; the shared width, a wider one and a dialog without a failure pass', () => {
  assert.equal(sharedWidth("config.maxWidth = `min(${options.maxWidth ?? '40rem'}, calc(100vw - 2rem))`;"), 40);
  assert.deepEqual([remOf('36rem'), remOf('560px'), remOf('95vw')], [36, 35, null]);
  // A dialog with the notice in its template, one that shows it through a nested component, one whose template holds a bracket of
  // its own text, and one without a failure.
  const files = {
    'a.ts': "@Component({\n  selector: 'quader-a',\n  template: `<quader-error-notice [error]=\"e\" />`,\n})\nexport class ADialog {}\n",
    'b.ts': "@Component({\n  selector: 'quader-b',\n  template: `<quader-a-form></quader-a-form>`,\n})\nexport class BDialog {}\n" +
      "@Component({\n  selector: 'quader-a-form',\n  templateUrl: './form.html',\n})\nexport class AForm {}\n",
    'c.ts': "@Component({\n  selector: 'quader-c',\n  template: `<p>A range such as [3.0.0, )</p><quader-error-notice />`,\n})\nexport class CDialog {}\n",
    'd.ts': "@Component({\n  selector: 'quader-d',\n  template: `<p>Rotate?</p>`,\n})\nexport class DDialog {}\n",
  };
  const components = Object.values(files).flatMap((t) => componentsOf(t, () => '<form><quader-error-notice [error]="f" /></form>'));
  const shows = failureComponents(components);
  assert.deepEqual([...shows].sort(), ['ADialog', 'AForm', 'BDialog', 'CDialog']);

  const calls = [
    "this.dialog.open<ADialog, undefined, A>(ADialog, { maxWidth: '36rem' });",
    "this.dialog.open(BDialog, {\n  data: { width: '10rem' },\n  width: '34rem',\n});",
    "await openDialog(CDialog, { width: '32rem', maxWidth: '95vw' });",
    "this.dialog.open(ADialog);",
    "this.dialog.open(ADialog, { data });",
    "this.dialog.open(BDialog, { width: '40rem' });",
    "this.dialog.open(CDialog, { maxWidth: '44rem' });",
    "this.dialog.open(DDialog, { maxWidth: '32rem' });",
    "this.dialog.open(ADialog, { data: { maxWidth: '20rem' } });",
  ].join('\n');
  assert.deepEqual(narrowFailureDialogs(calls, shows, 40), [
    { line: 1, component: 'ADialog', width: "maxWidth: '36rem'" },
    { line: 2, component: 'BDialog', width: "width: '34rem'" },
    { line: 6, component: 'CDialog', width: "width: '32rem'" },
  ]);
});

test('R-UI-174 a shared rule that asks an element without a name, or the root of the page, what it holds fails the rule; a named part of the page passes', () => {
  const bad = [
    ':has(> .last) { margin: 0; }',
    '.a :has(.b) { margin: 0; }',
    '* > :has(.b) { margin: 0; }',
    ':where(.list:is(.stacked, :has(.more)), :has(> .list:last-child)) + :where(quader-disclosure) { margin: 0; }',
    ':not(.field, :has(> .label)) > p { margin: 0; }',
    'quader-root:has(.button) .name { margin: 0; }',
    'quader-root {\n  @media (max-width: 27rem) {\n    &:has(.button) { margin: 0; }\n  }\n}',
  ];
  for (const css of bad) assert.equal(openHas(css).length, 1, css);
  const good = [
    '.list:is(.stacked, :has(.more)) + p { margin: 0; }',
    'tr:not(:has(> td.actions)) { margin: 0; }',
    ':where(quader-checkbox, fieldset):where(:has(+ .field)) { margin: 0; }',
    "$load: 'quader-loading';\nmain.content > :has(> #{$load}),\nmain.content > * > :has(> #{$load}) { margin: 0; }",
    'quader-root {\n  .topbar:has(.button) { margin: 0; }\n}',
    '.head {\n  &:has(h2) { margin: 0; }\n}',
    "[role='group']:has(.on) { margin: 0; }",
    '// a rule such as :has(.b) { is a comment\np { margin: 0; }',
  ];
  for (const css of good) assert.deepEqual(openHas(css), [], css);
  assert.deepEqual(openHas('p { margin: 0; }\n\n:has(.b) { margin: 0; }'), [{ line: 3, text: ':has(.b)' }]);
});

test("R-REPO-048 an upload dialog of a format without the notice of a package in front of a remote repository's fails the check", () => {
  const dialog = 'src/app/features/repositories/content/hex-upload-dialog.ts';
  assert.equal(uploadWithoutNotice(dialog, 'template: `<div class="dialog-body"></div>`'), true);
  assert.equal(uploadWithoutNotice(dialog, 'template: `<quader-uploads-in-front />`'), false);
  assert.equal(uploadWithoutNotice('src/app/features/repositories/content/upload-dialog.ts', ''), false);
});

test('R-UI-047 a configuration that records a journey from its sign-in on or reports it unredacted fails the rule, and so does a journey that traces by itself, shows a token in a picture or prints an address with its query', () => {
  const found = (file, code) => journeyArtifactFindings(file, code).map((f) => f.line);
  const config = "export default defineConfig({\n  reporter: [['./redact.ts'], ['list']],\n  use: { trace: 'off' },\n});";
  assert.deepEqual(found('e2e/playwright.config.ts', config), []);
  assert.deepEqual(found('e2e/playwright.config.ts', config.replace("'off'", "'retain-on-failure'")), [3]);
  assert.deepEqual(found('e2e/playwright.config.ts', config.replace("'off'", "{ mode: 'on' }")), [3]);
  assert.deepEqual(found('e2e/playwright.config.ts', config.replace("['./redact.ts'], ", '')), [2]);
  assert.deepEqual(found('e2e/playwright.config.ts', "export default defineConfig({\n  reporter: [\n    // first\n    ['./redact.ts'],\n    ['list'],\n  ],\n});"), []);
  // A configuration that takes over the base's reporters and settings names neither.
  assert.deepEqual(found('e2e/playwright.vuln.config.ts', "export default defineConfig({\n  ...base,\n  testDir: './vuln',\n});"), []);
  // The fixtures' and the renders' configurations run no journey: their reports are their own, a trace is not.
  assert.deepEqual(found('e2e/playwright.layout.config.ts', "export default defineConfig({\n  reporter: [['list']],\n  use: { trace: 'off' },\n});"), []);
  assert.deepEqual(found('e2e/playwright.layout.config.ts', "export default defineConfig({\n  use: { trace: 'on' },\n});"), [2]);

  assert.deepEqual(found('e2e/tests/30-a.spec.ts', 'await page.context().tracing.start({ screenshots: true });'), [1]);
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', "page.on('request', (r) => {\n  console.log(`PAGE-LOAD ${r.url()}`);\n});"), [2]);
  assert.deepEqual(found('e2e/support.ts', 'console.log(page.url());'), [1]);
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', 'console.log(`PAGE-LOAD ${address(r)}`);'), []);
  assert.deepEqual(found('e2e/trail.ts', 'await context.tracing.start({ screenshots: true });'), []);
  assert.deepEqual(found('e2e/playwright.config.ts', "export default defineConfig({\n  use: { trace: 'off', screenshot: 'off' },\n});"), []);
  assert.deepEqual(found('e2e/playwright.config.ts', "export default defineConfig({\n  use: { trace: 'off', screenshot: 'only-on-failure' },\n});"), [2]);
  // An option of the worker moves the file behind the others; an option of the test does not.
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', "\ntest.use({ screenshot: 'off' });"), [2]);
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', "test.use({ viewport: { width: 1, height: 1 }, launchOptions: {} });"), [1]);
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', "test.use({ colorScheme: 'dark', locale: 'de-DE' });\nconst trace = { video: 1 };"), []);
  const token = "await noPictures();\nawait page.locator('#secret-value').inputValue();";
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', token), []);
  assert.deepEqual(found('e2e/tests/30-a.spec.ts', token.replace('await noPictures();', '')), [2]);
});
