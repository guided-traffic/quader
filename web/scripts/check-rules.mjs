// Repository rules that are plain text searches over web/. They run as part of `npm run lint`.
//  - R-ARCH-004: no NgModule(, provideZoneChangeDetection or zone.js in src or angular.json.
//  - R-UI-001: no bypassSecurityTrust or addSvgIcon in src.
//  - R-UI-001: no style attribute in a template or in code (style="…", [attr.style], setAttribute('style', …)): the pages' policy refuses
//    one. A class or a [style.x] binding, which Angular sets through the object model, is no attribute.
//  - R-ARCH-007: no string literal that starts with /files/ or /api/<format>/ in src, except the
//    files client in src/app/api/ and generated code.
//  - Q-UI-335: every number field of a template names its width (field-width-rule.mjs).
//  - R-UI-126, R-UI-158: no link to the removed routes /setup, /browse and /admin/security (removed-routes-rule.mjs).
//  - Q-UI-552: no bare <details> in a template: every fold is <quader-disclosure>, with the app's one chevron.
//  - Q-UI-560: no icon stands directly in a table cell: it is one element with its word (status-rule.mjs).
//  - Q-UI-2587: no badge stands directly in a row's head against the name: the two share the row's .name-line (name-mark-rule.mjs).
//  - R-UI-300: no pill or figure prints a bare number: a count beside a title is <quader-count> with its sentence, a number no label
//    explains <quader-figure> (bare-number-rule.mjs).
//  - R-UI-152: no hint and no placeholder asks for a principal's syntax (`user:`, `group:`, `sa:`): a person is chosen in the
//    principal field (principal-syntax-rule.mjs).
//  - R-UI-163: no row shows two word actions at once: several actions are the row's menu (row-actions-rule.mjs).
//  - Q-UI-1006: no template interpolates a principal's reference (`…By`, `by`, `lastDownloader`) as it is; it goes through personName.
//  - Q-UI-564: the word of a badge or a status starts with a capital (**Disabled**, not "disabled"), as the manual writes it.
//  - R-UI-217: a loading sentence is <quader-loading>, a list that loads says what (loadingText), a button held while its act runs
//    carries [quaderBusy], and no stylesheet spins something of its own (busy-rule.mjs).
//  - Q-UI-1211: no stylesheet names a monospace face of its own: the face is the token --quader-font-mono's (mono-rule.mjs).
//  - R-UI-044: the focus ring stands only as `outline: var(--quader-focus-ring)`, the whole outline it is (focus-ring-rule.mjs).
//  - R-UI-175: no `vertical-align: middle` and no `align-items: last baseline` in a style: a box beside a text stands on the
//    line's middle by the line rule of _controls.scss (line-rule.mjs).
//  - Q-UI-1046: every text a journey names by its message ID (`ui('…')` of e2e/texts.ts) is a plain unit of the translation files,
//    and the code's words for it are messages.xlf's (journey-texts-rule.mjs).
//  - R-UI-047: a journey is traced by e2e/trail.ts alone, its reports pass e2e/redact.ts, and one that shows a token takes no picture
//    (journey-artifacts-rule.mjs).
//  - Q-UI-1074: a tab strip (class tab-nav) carries quaderTabStrip and its component imports TabStrip, which scrolls it
//    (tab-strip-rule.mjs).
//  - R-UI-171: a separator drawn by CSS (a middle dot, a slash, a chevron) only by the app's separator rules, which the render check
//    separator-start measures (separator-rule.mjs).
//  - R-UI-214: no template interpolates a server's English sentence (`{{ x.detail }}`, `{{ x.basis }}`, …): the screen says a
//    code in its own words, a raw text goes through <quader-technical-details> (server-text-rule.mjs).
//  - R-UI-216: a failed read's notice stays in place while the read is tried again: a resource's failure is failureOf, never made
//    by hand, and a read of its own clears its notice's failure after the answer, not before (read-failure-rule.mjs).
//  - R-UI-223: a file below src/app/views/ imports no SessionStore, no ApiClient, no QuaderDialog, no API service class and no act: the
//    views are what a second application composes without a session (views-rule.mjs).
//  - R-UI-250: no time is formatted beside the one formatter: no DatePipe, | date, formatDate, Intl.DateTimeFormat or
//    toLocale(Date|Time)String outside src/app/shared/time-format.ts (time-format-rule.mjs).
//  - R-UI-045: "last" stands in no sentence before a relative time, which can begin with it ("last week") (last-time-rule.mjs).
//  - R-UI-171: a marked value before a full stop, a comma, a colon, a semicolon or a closing parenthesis stands with its mark in
//    <span class="with-stop">, in a template and in a German target, and the wrapper does not start with a space (with-stop-rule.mjs).
//  - R-UI-047: a count before a plural noun is said in the singular for one: an ICU plural in a template, a choice by the count in
//    the code, or a reviewed exception of the rule (plural-rule.mjs).
//  - R-UI-045: a count and its noun or unit stand together: a no-break space between them in the translation source, the German
//    targets and the code's values with a unit; and a value a template names after a colon stays with its label
//    (count-space-rule.mjs).
//  - a test's name carries a requirement ID, never a decision's number: no `describe`, `it` or `test` title of a spec, a journey or
//    a script's test names a `Q-…` or an `ADR-…` (test-names-rule.mjs).
//  - Q-ARCH-1108: a render answers a call with a body only through the typed helpers of e2e/renders/answer.ts, whose bodies
//    `npm run lint` type-checks against the API's schemas; a body no schema describes carries `answer-untyped: <why>`
//    (render-answers-rule.mjs).
//  - Q-ARCH-1109: a walk of the renders locates and asserts no English words of the pages: a control by its place or by
//    `ui(id, locale)`, so that the German pass can walk it; a literal whose English is the point carries `walk-words: <why>`
//    (walk-words-rule.mjs).
//  - R-UI-042, Q-UI-2559: a dialog that can show a failure (its template holds <quader-error-notice> or a component that does) is opened
//    at least as wide as the shared dialog, in a screen and in its dialog state, so a failure's request ID keeps its line
//    (dialog-width-rule.mjs).
//  - R-UI-024: the sort of a list's filters is SortOf<'<path>'>, the values the API description names, and an address's text becomes a
//    sort through knownSort, so a list that offers an order the server refuses does not compile; the columns of a table are typed by the
//    keys of those sorts and sortValue puts the value together (Q-UI-2611, sort-rule.mjs).
//  - R-UI-174: a rule of the shared style sheets that asks what an element holds (`:has()`) names the element, never the page's root
//    (Q-UI-125575, open-has-rule.mjs).
//  - R-UI-14180: a text written past Angular's renderer (`textContent`, a text node, the tab's title, a hidden message of the CDK) goes
//    through shownText or says why it needs no sign (shown-text-rule.mjs).
//  - R-REPO-048: the upload dialog of every format holds <quader-uploads-in-front />, which says when the package stands in front of a
//    remote repository's (upload-notice-rule.mjs).
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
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
import { journeyTextFindings } from './journey-texts-rule.mjs';
import { journeyArtifactFindings } from './journey-artifacts-rule.mjs';
import { decisionNumbersInTestNames } from './test-names-rule.mjs';
import { tabStripFindings } from './tab-strip-rule.mjs';
import { serverTextFindings } from './server-text-rule.mjs';
import { clearedBeforeAnswer, handMadeFailures } from './read-failure-rule.mjs';
import { busyFindings } from './busy-rule.mjs';
import { viewFindings } from './views-rule.mjs';
import { directTimeFormatting } from './time-format-rule.mjs';
import { lastBeforeRelativeTime } from './last-time-rule.mjs';
import { spacedWrappers, spacedWrappersInTargets, unwrappedStops, unwrappedStopsInTargets } from './with-stop-rule.mjs';
import { countsWithoutOne } from './plural-rule.mjs';
import { brokenCounts, brokenCountsInTargets, brokenTemplateLabels, brokenUnitsInCode } from './count-space-rule.mjs';
import { looseSorts } from './sort-rule.mjs';
import { untypedAnswers } from './render-answers-rule.mjs';
import { englishLocators, pageWords } from './walk-words-rule.mjs';
import { openHas } from './open-has-rule.mjs';
import { unsignedTexts } from './shown-text-rule.mjs';
import { uploadWithoutNotice } from './upload-notice-rule.mjs';
import { componentsOf, failureComponents, narrowFailureDialogs, sharedWidth } from './dialog-width-rule.mjs';

const root = join(fileURLToPath(new URL('.', import.meta.url)), '..');

function* walk(dir) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) yield* walk(path);
    else yield path;
  }
}

const sources = [...walk(join(root, 'src'))].filter((p) => /\.(ts|html|scss|css)$/.test(p));
const rules = [
  { id: 'R-ARCH-004', re: /NgModule\(|provideZoneChangeDetection|zone\.js/, files: [...sources, join(root, 'angular.json')] },
  { id: 'R-UI-001', re: /bypassSecurityTrust|addSvgIcon/, files: sources },
  {
    id: 'R-UI-001',
    re: /(^|[\s'"`])style="|\[attr\.style\]|setAttribute\(\s*['"`]style['"`]/,
    files: sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts')),
  },
  {
    id: 'Q-UI-552',
    re: /<details[\s>]/,
    files: sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts')),
  },
  {
    id: 'Q-UI-564',
    re: /class="(badge|ok|warn|bad)( [^"]*)?"[^>]*>(<ng-container[^>]*>)?[a-z]/,
    files: sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts')),
  },
  {
    // Q-UI-1006: a principal's reference (`releasedBy`, `grantedBy`, `lastDownloader`, a stamp's `by`) goes through `personName`
    // (`person(…)`, `principal(…)`): a template that interpolates it as it is prints `user:priya` to a person.
    id: 'Q-UI-1006',
    re: /\{\{\s*[\w.?!]*\.(releasedBy|createdBy|updatedBy|grantedBy|deletedBy|liftedBy|modifiedBy|blockedBy|withdrawnBy|lastDownloader|by)\s*(\?\?[^}]*)?\}\}/,
    files: sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts')),
  },
  {
    id: 'R-ARCH-007',
    re: /['"`]\/(files\/|api\/(?!v[0-9]+\/)[a-z][a-z0-9-]*\/)/,
    files: sources.filter((p) => {
      const rel = relative(root, p).split(sep).join('/');
      return !rel.startsWith('src/app/api/');
    }),
  },
];

let failed = false;
for (const rule of rules) {
  for (const file of rule.files) {
    readFileSync(file, 'utf8')
      .split('\n')
      .forEach((line, i) => {
        if (rule.re.test(line)) {
          failed = true;
          console.error(`${rule.id}: ${relative(root, file)}:${i + 1}: ${line.trim()}`);
        }
      });
  }
}
// An upload dialog says when its package stands in front of a remote repository's (R-REPO-048).
for (const file of sources.filter((p) => uploadWithoutNotice(p, readFileSync(p, 'utf8')))) {
  failed = true;
  console.error(`R-REPO-048: ${relative(root, file)}: an upload dialog without <quader-uploads-in-front />`);
}

// A number field is as wide as its number, never the column (Q-UI-335).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, tag } of numberFieldsWithoutWidth(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`Q-UI-335: ${relative(root, file)}:${line}: a number field without the width number, duration or bytes: ${tag.split('\n')[0].trim()}`);
  }
}

// Set up client and the files are pages of their repository; the old routes answer "Page not found" (R-UI-126, ADR-203).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, text } of linksToRemovedRoutes(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-126: ${relative(root, file)}:${line}: a link to a removed route (/setup, /browse, /admin/security): ${text}`);
  }
}

// A status in a cell is one element, so its icon never stands on another line than its word (Q-UI-560).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, tag } of bareIconsInCells(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`Q-UI-560: ${relative(root, file)}:${line}: an icon directly in a table cell; put it and its word into the badge or .icon-name: ${tag.split('\n')[0].trim()}`);
  }
}

// A mark beside a row's name has the shared gap to it (Q-UI-2587): the name and its marks stand in the row's .name-line.
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, tag } of marksAgainstNames(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`Q-UI-2587: ${relative(root, file)}:${line}: a badge directly in a row's head; put the name and its marks into <span class="name-line">: ${tag.split('\n')[0].trim()}`);
  }
}

// Every number says what it is (R-UI-300): a pill or a figure with a bare number is <quader-count> or <quader-figure> with its sentence.
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, tag } of bareNumbers(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-300: ${relative(root, file)}:${line}: a number that does not say what it is; give it its sentence with <quader-count> or <quader-figure>: ${tag.split('\n')[0].trim()}`);
  }
}

// A person is chosen in the principal field, never typed in a principal's syntax (R-UI-152).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, attribute } of principalSyntaxHints(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-152: ${relative(root, file)}:${line}: a hint or a placeholder asks for a principal's syntax; choose the person in quader-principal-field: ${attribute}`);
  }
}

// A row with one action names it, a row with several has a menu (R-UI-163). The token rows keep Rotate and Revoke as words: a
// credential's Revoke is never in a menu (Q-UI-641); so do the rows of a service account's technical tokens (R-UI-181).
const twoWordsAllowed = new Set(['src/app/shared/access/token-table.ts', 'src/app/features/service-accounts/technical-token-table.ts']);
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  if (twoWordsAllowed.has(rel)) continue;
  for (const { line, tag } of wordActionsSideBySide(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-163: ${rel}:${line}: two word actions in one row; put the row's actions into its menu: ${tag.split('\n')[0].trim()}`);
  }
}

// A control or an icon beside a text stands on the middle of its line, not on the lower-case letters' (R-UI-175, Q-UI-725).
for (const file of sources.filter((p) => /\.(ts|scss|css)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, text } of offTheLine(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-175: ${relative(root, file)}:${line}: a box placed off the line of its text; use the line rule of _controls.scss (vertical-align: top and margins from --quader-line): ${text}`);
  }
}

// A separator drawn by CSS is one the render check separator-start knows, so none starts a line unseen (R-UI-171).
for (const file of sources.filter((p) => /\.(ts|scss|css)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, text } of separatorsOutsideTheRules(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-171: ${relative(root, file)}:${line}: a separator drawn by CSS outside the separator rules; use .dot-before, .dot-separated or a breadcrumb's li + li::before: ${text}`);
  }
}

// A shared rule asks a named part of the page what it holds, never every element and never the root (R-UI-174, Q-UI-125575).
for (const file of sources.filter((p) => p.endsWith('.scss') && relative(root, p).split(sep).join('/').startsWith('src/styles/'))) {
  for (const { line, text } of openHas(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-174: ${relative(root, file)}:${line}: a :has() without a named element, or at the page's root, asks the whole page each time a list measures itself; name the element, or set a class: ${text}`);
  }
}

// Every monospace text takes the token's face, never a stack of its own (Q-UI-1211).
for (const file of sources.filter((p) => /\.(ts|scss|css)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, text } of ownMonospace(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`Q-UI-1211: ${relative(root, file)}:${line}: a monospace face of its own; use var(--quader-font-mono), which main.scss gives code, kbd, pre and samp: ${text}`);
  }
}

// The focus ring is a whole outline: it stands only as `outline: var(--quader-focus-ring)` (R-UI-044).
for (const file of sources.filter((p) => /\.(ts|scss|css)$/.test(p) && !p.endsWith('.spec.ts'))) {
  for (const { line, text } of focusRingMisuse(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-044: ${relative(root, file)}:${line}: the focus ring is a whole outline; write outline: var(--quader-focus-ring): ${text}`);
  }
}

// A list offers only the orders its server takes: every sort has the API description's type (R-UI-024, Q-UI-2607).
for (const file of sources.filter((p) => p.endsWith('.ts') && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  if (rel.startsWith('src/app/api/generated/') || rel.startsWith('src/app/api/testing/')) continue;
  for (const { line, text } of looseSorts(readFileSync(file, 'utf8'), rel.startsWith('src/app/api/'), rel === 'src/app/shared/ui/data-table.ts')) {
    failed = true;
    console.error(`R-UI-024: ${rel}:${line}: a sort the API description does not check; type it SortOf<'<path>'>, read a text with knownSort, type a table's columns SortableColumn<SortKey<…>> and send sortValue(sort): ${text}`);
  }
}

// Every tab strip scrolls the same way where its tabs do not fit: its component imports the directive that does it (Q-UI-1074).
for (const file of sources.filter((p) => p.endsWith('.ts') && !p.endsWith('.spec.ts'))) {
  const source = readFileSync(file, 'utf8');
  const url = /templateUrl:\s*'([^']+)'/.exec(source);
  const template = url ? readFileSync(join(file, '..', url[1]), 'utf8') : '';
  const { unmarked, unimported } = tabStripFindings(source, template);
  for (const tag of unmarked) {
    failed = true;
    console.error(`Q-UI-1074: ${relative(root, file)}: a tab strip (class tab-nav) without quaderTabStrip: ${tag}`);
  }
  if (unimported) {
    failed = true;
    console.error(`Q-UI-1074: ${relative(root, file)}: a tab strip (class tab-nav) in a component that does not import TabStrip (src/app/shared/ui/tab-strip.ts)`);
  }
}

// A screen says a server's code in its own words and folds a raw text under Technical detail; it never binds the server's English
// sentence as its own (R-UI-214).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  for (const { line, expression } of serverTextFindings(rel, readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(
      `R-UI-214: ${rel}:${line}: {{ ${expression} }} shows a server's English sentence; say its code with $localize, or pass a raw text to <quader-technical-details [text]>`,
    );
  }
}

// No text changes the order in which a page shows it (R-UI-14180): what the renderer does not write calls shownText or says why not.
for (const file of sources.filter((p) => p.endsWith('.ts') && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  if (!/^src\/(app|bastion)\//.test(rel) || rel.startsWith('src/app/testing/') || rel === 'src/app/core/shown-text.ts') continue;
  for (const { line, text } of unsignedTexts(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-14180: ${rel}:${line}: a text written past the renderer; pass it through shownText, or say why it needs no sign in a comment "shown-text: <why>": ${text}`);
  }
}

// A failed read's notice stays in place while the read is tried again (R-UI-216, Q-UI-1195): the failure is cleared by the answer.
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  if (rel === 'src/app/shared/paged-resource.ts') continue;
  const text = readFileSync(file, 'utf8');
  const ts = file.endsWith('.html') ? (existsSync(file.replace(/\.html$/, '.ts')) ? readFileSync(file.replace(/\.html$/, '.ts'), 'utf8') : '') : text;
  for (const { line, problem } of [...handMadeFailures(text), ...clearedBeforeAnswer(text, ts)]) {
    failed = true;
    console.error(`R-UI-216: ${rel}:${line}: ${problem}`);
  }
}

// Every load shows the spinner of the mark: a loading sentence is <quader-loading>, a list says what it loads, a button held while its
// act runs carries [quaderBusy], and nothing spins in a way of its own (R-UI-217, Q-UI-1239).
for (const file of sources.filter((p) => /\.(ts|html|scss|css)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  if (rel === 'src/styles/_spinner.scss') continue;
  for (const { line, tag, problem } of busyFindings(rel, readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-217: ${rel}:${line}: ${problem}: ${tag}`);
  }
}

// Every time is written by the one formatter in the reader's form (R-UI-250, Q-UI-1562).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  for (const { line, what, text } of directTimeFormatting(rel, readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-250: ${rel}:${line}: ${what} formats a time beside the formatter; use the pipe time (shared/time-pipe.ts) or formatTime (shared/time-format.ts): ${text}`);
  }
}

// A relative time can begin with "last": the words before it do not (R-UI-045).
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  for (const { line, text } of lastBeforeRelativeTime(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-045: ${rel}:${line}: "last" before a relative time, which can read "last week": the word before it is the verb alone ("used last week"): ${text}`);
  }
}

// A value's mark never begins a line (R-UI-171, Q-UI-1615). The fakes of src/app/api/testing/ hold a server's HTML, no template.
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  if (rel.startsWith('src/app/api/testing/')) continue;
  for (const { line, text } of unwrappedStops(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-171: ${rel}:${line}: a marked value before a mark outside <span class="with-stop">: ${text}`);
  }
}
for (const id of unwrappedStopsInTargets(readFileSync(join(root, 'src/locale/messages.de.xlf'), 'utf8'))) {
  failed = true;
  console.error(`R-UI-171: src/locale/messages.de.xlf: unit ${id} puts a mark after a marked value outside <span class="with-stop">`);
}
// The wrapper is a box, which drops the space it starts with: the space stands before it.
for (const file of sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  for (const line of spacedWrappers(readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-171: ${rel}:${line}: <span class="with-stop"> starts with a space, which its box drops: put the space before it`);
  }
}
for (const id of spacedWrappersInTargets(readFileSync(join(root, 'src/locale/messages.de.xlf'), 'utf8'))) {
  failed = true;
  console.error(`R-UI-171: src/locale/messages.de.xlf: unit ${id} starts a with-stop wrapper with a space, which its box drops`);
}

// The views read through the abstract reads and act nowhere: a second application composes them without a session (R-UI-223).
for (const file of sources.filter((p) => p.endsWith('.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  const read = (module) => (existsSync(join(root, `${module}.ts`)) ? readFileSync(join(root, `${module}.ts`), 'utf8') : null);
  for (const { line, problem } of viewFindings(rel, readFileSync(file, 'utf8'), read)) {
    failed = true;
    console.error(`R-UI-223: ${rel}:${line}: ${problem}`);
  }
}

// A journey takes a page's text from the source the page takes it from, by its ID (Q-UI-1046).
{
  const en = readFileSync(join(root, 'src/locale/messages.xlf'), 'utf8');
  const de = readFileSync(join(root, 'src/locale/messages.de.xlf'), 'utf8');
  const code = sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts')).map((p) => readFileSync(p, 'utf8'));
  for (const file of [...walk(join(root, 'e2e'))].filter((p) => p.endsWith('.ts'))) {
    for (const { line, id, problem } of journeyTextFindings(readFileSync(file, 'utf8'), en, de, code)) {
      failed = true;
      console.error(`Q-UI-1046: ${relative(root, file)}:${line}: ui('${id}'): ${problem}`);
    }
  }
}

// What a job uploads of a failed journey holds no password, no token and no session (R-UI-047).
for (const file of [...walk(join(root, 'e2e'))].filter((p) => p.endsWith('.ts'))) {
  const rel = relative(root, file).split(sep).join('/');
  for (const { line, problem } of journeyArtifactFindings(rel, readFileSync(file, 'utf8'))) {
    failed = true;
    console.error(`R-UI-047: ${rel}:${line}: ${problem}`);
  }
}

// A count of one is said in the singular ("1 filter active"): every text of the source with a count before a plural noun.
{
  const source = readFileSync(join(root, 'src/locale/messages.xlf'), 'utf8');
  const lines = (file) => (existsSync(join(root, file)) ? readFileSync(join(root, file), 'utf8').split('\n') : null);
  for (const { id, words } of countsWithoutOne(source, lines)) {
    failed = true;
    console.error(`R-UI-047: ${id}: "${words}" says "1 …s" for one; use an ICU plural or choose a text for one by the count (plural-rule.mjs)`);
  }
}

// A count never breaks away from its noun or unit ("1 replica", "12 min"): a no-break space between them (R-UI-045).
{
  for (const { id, words } of brokenCounts(readFileSync(join(root, 'src/locale/messages.xlf'), 'utf8'))) {
    failed = true;
    console.error(`R-UI-045: ${id}: "${words}" can break between the count and its word; write &nbsp; in a template, \\u00a0 in $localize (count-space-rule.mjs)`);
  }
  for (const { id, words } of brokenCountsInTargets(readFileSync(join(root, 'src/locale/messages.de.xlf'), 'utf8'))) {
    failed = true;
    console.error(`R-UI-045: src/locale/messages.de.xlf: unit ${id}: "${words}" can break between the count and its word; put a no-break space (U+00A0) between them`);
  }
  for (const { id, words, stale } of brokenTemplateLabels(readFileSync(join(root, 'src/locale/messages.xlf'), 'utf8'))) {
    failed = true;
    console.error(
      stale
        ? `R-UI-045: ${id}: its entry in NAME_AFTER_LABEL excuses nothing any more; drop it (count-space-rule.mjs)`
        : `R-UI-045: ${id}: "${words}" can break between the label and its value; write &nbsp; after the colon, or give a name that may be long its reason in NAME_AFTER_LABEL (count-space-rule.mjs)`,
    );
  }
  const code = sources.filter((p) => /\.(ts|html)$/.test(p) && !p.endsWith('.spec.ts') && !relative(root, p).split(sep).join('/').startsWith('src/app/testing/'));
  for (const file of code) {
    for (const { line, text } of brokenUnitsInCode(readFileSync(file, 'utf8'))) {
      failed = true;
      console.error(`R-UI-045: ${relative(root, file)}:${line}: a value and its unit can break apart; write \\u00a0 (or &nbsp; in a template) between them: ${text}`);
    }
  }
}

// A test's name carries the requirement it holds, never a decision's number: the evidence record reads the IDs from the names.
{
  const tests = [
    ...[...walk(join(root, 'src'))].filter((p) => p.endsWith('.spec.ts')),
    ...[...walk(join(root, 'e2e'))].filter((p) => p.endsWith('.ts')),
    ...readdirSync(join(root, 'scripts')).filter((n) => n.endsWith('.test.mjs')).map((n) => join(root, 'scripts', n)),
  ];
  for (const file of tests) {
    for (const { line, title } of decisionNumbersInTestNames(readFileSync(file, 'utf8'))) {
      failed = true;
      console.error(`test names: ${relative(root, file)}:${line}: a test name with a decision's number; name the requirement it holds: ${title}`);
    }
  }
}

// A render's answer is written against the API's schema, so a member the API made required fails the type check, not a layout leg.
{
  const renders = join(root, 'e2e/renders');
  for (const file of [...walk(renders)].filter((p) => p.endsWith('.ts') && p !== join(renders, 'answer.ts'))) {
    for (const { line, problem } of untypedAnswers(readFileSync(file, 'utf8'))) {
      failed = true;
      console.error(`Q-ARCH-1108: ${relative(root, file)}:${line}: ${problem}`);
    }
  }
}

// A walk finds its controls by their place or by their ID, so that the German pass (UI_RENDERS_LOCALE=de) walks the same screens.
{
  const locales = join(root, 'src/locale');
  const words = pageWords(readFileSync(join(locales, 'messages.xlf'), 'utf8'), readFileSync(join(locales, 'messages.de.xlf'), 'utf8'));
  for (const file of [...walk(join(root, 'e2e/renders'))].filter((p) => p.endsWith('.ts'))) {
    for (const { line, literal, id, german } of englishLocators(readFileSync(file, 'utf8'), words)) {
      failed = true;
      console.error(
        `Q-ARCH-1109: ${relative(root, file)}:${line}: ${literal} holds English words of the pages (${id}, German "${german}"); find the control by its place or by ui(<the ID its component gives the words>, locale), or mark the literal with walk-words: <why>`,
      );
    }
  }
}

// A dialog that can show a failure is at least as wide as the shared dialog: a narrower one broke the request ID's last letter onto a line
// of its own in German (R-UI-042, Q-UI-2559). The dialog states open their dialogs as the screens do and are held to it too.
{
  const ts = sources.filter((p) => p.endsWith('.ts'));
  const components = ts
    .filter((p) => !p.endsWith('.spec.ts'))
    .flatMap((p) => componentsOf(readFileSync(p, 'utf8'), (url) => readFileSync(join(p, '..', url), 'utf8')));
  const showsFailure = failureComponents(components);
  const shared = sharedWidth(readFileSync(join(root, 'src/app/shared/ui/dialog.ts'), 'utf8'));
  for (const file of ts) {
    for (const { line, component, width } of narrowFailureDialogs(readFileSync(file, 'utf8'), showsFailure, shared)) {
      failed = true;
      console.error(
        `R-UI-042: ${relative(root, file)}:${line}: ${component} can show a failure and is opened narrower than the shared dialog (${width}); leave the width out or give it ${shared} rem or more`,
      );
    }
  }
}

if (failed) process.exit(1);
console.log('check-rules: ok');
