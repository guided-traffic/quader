import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { Page, expect, test } from '@playwright/test';
import { LayoutFinding, directionControl, emptyScroll, findingLine, hashPrimary, headerWords, innerScroll, judge, layoutFindings, loadingPlace, panelOverflow, panelSideways, sidebarScroll, stackedFits } from './layout';
import { bastionEdge, edge, engine, inShard, locale, manifestDir, outDir, passId } from './paths';
import { getsOf, trackRequests, watchCalls } from './requests';
import { awaitAnswersOnUnroute, endScreen } from './routes';
import { watchWrites } from './writes';
import { holdFolds, watchPresses } from './presses';
import { egressDenied } from './egress';
import { debug, resizeAndSettle, settleAct, settleLoad, settlePictures } from './settle';
import { staleDocsShots, uncomparedDocsShots } from './docs-shots';
import { TALL_PAGE_MARGIN, tallPage } from './tall-page';
import { lowContrast } from './contrast';
import { Kind } from './seed';
import { KEEP_OPEN, Screen, screens } from './screens';
import { budgetProblems, rendered, selection } from './selection';
import { shotName } from './shot-name';

/**
 * The renders of `make ui-renders` (hard rule 11 of docs/projektplan/rules.md; docs/developer/web-ui.md#renders-of-every-screen):
 * every screen, as each kind of user that reaches it, in both schemes and at three widths, every tab of the screen, the
 * whole length of the content. A screen fails when it shows an error notice, when a call of the app's own API answers 4xx
 * or 5xx, or when the console reports an error or a warning of Angular's or `@angular/aria`'s development checks; the pictures are
 * taken first, so a failure has its picture.
 */

/** The widths: wide, the narrowest window with the pinned sidebar, a phone. UI_RENDERS_WIDTHS=1440,1280,1024,390 adds one. */
export const widths: readonly number[] = (process.env['UI_RENDERS_WIDTHS'] ?? '1440,1024,390').split(',').map(Number);
export const schemes = ['light', 'dark'] as const;
/** UI_RENDERS_HOLD_FOLDS=1: every fold stands still for the first half of its motion, and a toggle its own fold moves is named (presses.ts). */
const foldsHeld = process.env['UI_RENDERS_HOLD_FOLDS'] === '1';
const heightOf = (width: number): number => (width < 600 ? 844 : width < 1200 ? 768 : 900);

/** What one picture shows, beside the picture: the contact sheet and the audit read it. */
export interface Shot {
  readonly kind: Kind;
  readonly screen: string;
  readonly tab: string | null;
  readonly scheme: (typeof schemes)[number];
  readonly width: number;
  readonly file: string;
  readonly url: string;
  /** How far the content panel (or the page) scrolls sideways, in CSS px. */
  readonly overflowX: number;
  /**
   * The regions inside it that scroll sideways (a code block, a document's table), with how far: in the grown window of the
   * picture, and in the window's first height, where a boxed list taller than its box has a scrollbar beside its rows that takes
   * its width (the scrollbars are shown, as on a desktop with a mouse).
   */
  readonly regions: readonly { readonly what: string; readonly overflowX: number }[];
  /** When the panel scrolls sideways: the element that pushes it past its right edge, and by how far (panelOverflow of layout.ts). */
  readonly offender: { readonly what: string; readonly overflowX: number } | null;
  /** The layout checks' defects in this picture (layout.ts, R-UI-170 to R-UI-174); measured in the light scheme only. */
  readonly findings: readonly LayoutFinding[];
  /** The findings that `allowed` of layout.ts names, with its reason. */
  readonly allowedFindings: readonly (LayoutFinding & { readonly why: string })[];
}

// The budgets of the formats' screens hold before anything is declared (selection.ts, Q-ARCH-1096): a run, a part or a list fails at once.
const problems = budgetProblems(screens);
if (problems.length > 0) throw new Error(`the screens' budgets (renders/selection.ts):\n${problems.join('\n')}`);

// The German pass renders the screens marked `de` (Q-UI-1048): their walks find no control by an English word. A run declares the
// screens its selection renders (UI_RENDERS_FORMATS, selection.ts), and a run of one part (UI_RENDERS_SHARD) the pairs of screen and
// kind of user at its places of that order, and no other.
let place = 0;
for (const screen of (locale === 'de' ? screens.filter((s) => s.de) : screens).filter((s) => rendered(s.id, selection))) {
  for (const kind of locale === 'de' && Array.isArray(screen.de) ? screen.de : screen.kinds) {
    if (!inShard(place++)) continue;
    test(`${screen.id} as ${kind}`, { tag: `@${kind}` }, async ({ page }) => {
      forget(kind, screen);
      const failures = watch(page, screen);
      trackRequests(page);
      // The calls and timers of the page's documents, watched in the page: a load once its calls have answered, and a resize or an act
      // that begins no call, wait for the screen's frames, not 400 ms of quiet (settle.ts).
      await watchCalls(page);
      // A walk's answers changed in the browser end with their own calls: a view's read of itself in flight when the walk unroutes
      // is answered before the handler goes (routes.ts).
      awaitAnswersOnUnroute(page);
      // The seed is the renders' one writer: a write the screen's load or walk let reach the server fails the screen (writes.ts).
      const writes = watchWrites(page, [new URL(edge).origin, new URL(bastionEdge).origin]);
      // Every width shows the screen as a first visit: the Details a walk opened at the width before are not reopened from the
      // browser's memory (Q-UI-967), unless the walk asks to keep them for its next load (KEEP_OPEN).
      await page.addInitScript((keep) => {
        // The blank page a walk leaves to (leaveRoutes of routes.ts) has no storage to read.
        if (location.protocol === 'about:') return;
        if (sessionStorage.getItem(keep) === null) {
          for (const key of Object.keys(localStorage)) if (key.startsWith('quader.open.')) localStorage.removeItem(key);
        }
        sessionStorage.removeItem(keep);
      }, KEEP_OPEN);
      // A phone's scrollbars lie over the content and take no room: so they do in the phone's pictures, on every load of the page, a
      // walk's own loads too (a style added after the screen's load went with the walk's next one, 2026-11-25), and so do the documentation
      // site's pages, which name their nonce in a meta element. A page that is neither (the dev server's own answer) keeps its scrollbars.
      await page.addInitScript(() => {
        if (window.innerWidth >= 600) return;
        document.addEventListener('DOMContentLoaded', () => {
          if (!document.querySelector('quader-root, meta[name="csp-nonce"]')) return;
          const style = document.createElement('style');
          // The page's nonce, which a page served with its content security policy (the Bastion's) requires of a style (Q-UI-1447).
          const nonce = document.querySelector('quader-root')?.getAttribute('ngcspnonce') ?? document.querySelector('meta[name="csp-nonce"]')?.getAttribute('content');
          if (nonce) style.nonce = nonce;
          style.textContent = '* { scrollbar-width: none; }';
          document.head.append(style);
        });
      });
      const shots: Shot[] = [];
      // The states whose docs shots this screen compared at 1,024 px: a shot it never compares is a failure of its own.
      const compared = new Set<string>();
      // A walk or a tab that throws stops the screen: what it took so far is recorded with the reason, so failures.txt names it.
      let width = 0;
      // A walk's click whose target moved between its press and its release (presses.ts, Q-UI-2584); by a call's answer
      // too with UI_RENDERS_PRESS_CALLS=1 (Q-UI-2612, H-4701). And a load that animates a size or a place in the flow (Q-UI-8321).
      const presses = await watchPresses(page, () => width, process.env['UI_RENDERS_PRESS_CALLS'] === '1', foldsHeld);
      if (foldsHeld) await holdFolds(page);
      try {
        for (width of [...widths.filter((w) => !screen.only || screen.only.includes(w)), ...(screen.widths ?? [])]) {
          await page.setViewportSize({ width, height: heightOf(width) });
          await page.emulateMedia({ colorScheme: 'light' });
          if (screen.answers) await screen.answers(page);
          const t0 = Date.now();
          await page.goto(screen.path);
          debug(`goto: ${Date.now() - t0} ms`);
          const loaded = Date.now();
          const load = await settleLoad(page);
          debug(`load at ${width} px: ${load}, ${Date.now() - loaded} ms`);
          // A measurement, not a check (UI_RENDERS_COUNT=1): the calls of the app's API a screen's load sends, the first width's
          // being a cold load of a new browser context, set against the read class of R-API-016 (50 a second, burst 200).
          if (process.env['UI_RENDERS_COUNT'] && width === widths[0]) {
            console.log(`cold load: ${screen.id} as ${kind}: ${getsOf(page)} GETs of the API`);
          }
          if (screen.walk) {
            // A flow: one picture of each state it names; an empty name is the screen as it opens.
            // The time of the walk's acts to each state (UI_RENDERS_DEBUG), apart from the pictures' and the checks'.
            let walked = Date.now();
            for await (const state of screen.walk(page)) {
              debug(`walk to ${JSON.stringify(state)} at ${width} px: ${Date.now() - walked} ms`);
              // A state the screen takes at some widths only, or in dark at some widths only (`states` of the screen).
              const take = screen.states?.[state];
              if (take?.widths && !take.widths.includes(width)) continue;
              const t1 = Date.now();
              const waited = await settleAct(page);
              debug(`state ${JSON.stringify(state)} at ${width} px: ${waited}, ${Date.now() - t1} ms`);
              failures.notices.push(...(await staleDocsShots(page, screen.id, kind, state, width, compared)));
              shots.push(...(await shootSchemes(page, kind, screen, state || null, width, !take?.dark || take.dark.includes(width))));
              failures.notices.push(...(await errorNotices(page, screen, width, state || null)));
              walked = Date.now();
            }
            continue;
          }
          // The screen as it opens is the picture without a tab in its name; then every other tab.
          // allTextContents does not wait: most screens have no tab.
          const opened = (await page.locator('main [role=tab][aria-selected=true]').allTextContents())[0]?.replace(/\s+/g, ' ').trim();
          const tabs = (await tabNames(page)).filter((t) => t !== opened);
          for (const tab of [null, ...tabs]) {
            if (tab !== null) {
              await page.locator('main [role=tab]').filter({ hasText: tab }).first().click();
              const t1 = Date.now();
              const waited = await settleAct(page);
              debug(`tab ${JSON.stringify(tab)} at ${width} px: ${waited}, ${Date.now() - t1} ms`);
            } else {
              failures.notices.push(...(await staleDocsShots(page, screen.id, kind, '', width, compared)));
            }
            shots.push(...(await shootSchemes(page, kind, screen, tab, width, true)));
            failures.notices.push(...(await errorNotices(page, screen, width, tab)));
          }
        }
        failures.notices.push(...uncomparedDocsShots(screen.id, kind, compared));
      } catch (e) {
        // The first line names the call; the lines after it say what it waited for (the element, what covered it, that it kept
        // moving). Without them a click that timed out on a runner cannot be explained from its report.
        const told = String(e instanceof Error ? e.message : e).split('\n').map((l) => l.trim()).filter((l) => l !== '');
        failures.notices.push(`stopped at ${width} px: ${told.slice(0, 12).join(' | ').slice(0, 1200)}`);
      }
      const failed = await endScreen(page, async () => {
        for (const shot of shots) {
          const where = `${shot.width} px, ${shot.scheme}${shot.tab ? `, ${shot.tab}` : ''}`;
          failures.notices.push(...shot.findings.map((f) => findingLine(f, where)));
        }
        const moved = await presses();
        const defects = judge(screen.id, moved).defects;
        failures.notices.push(...moved.filter((f) => defects.includes(f)).map((f) => findingLine(f, `${f.width} px, ${f.check === 'load-moved' ? 'a load' : "a walk's click"}`)));
        failures.notices.push(...(await writes()));
        const found = await failures.list();
        record(kind, screen, shots, found);
        return found;
      });
      expect(failed, `${screen.id} as ${kind}: ${screen.path}`).toEqual([]);
    });
  }
}

/** The labels of the tabs of the screen (`role=tab` inside `main`), the selected one first left out by the caller. */
async function tabNames(page: Page): Promise<string[]> {
  const names = await page.locator('main [role=tab]').allTextContents();
  return names.map((n) => n.replace(/\s+/g, ' ').trim()).filter((n, i, a) => n !== '' && a.indexOf(n) === i);
}

/**
 * The pictures of one state: light, then dark in the window light grew to, then the window back to its height. The two schemes have
 * one layout, so dark is not grown again: grown from the window's first height it took two more waits for the page to settle a state,
 * a third of the time of a screen with many states (the downloads of a remote, 2026-12-12). The shrink waits for nothing: every picture
 * follows a `settleAct` or a `settleLoad`, which waits for what the shrink began, and a walk's act waits for its element as Playwright's
 * acts do (docs/developer/build-and-test.md#the-shrinks-wait).
 */
async function shootSchemes(page: Page, kind: Kind, screen: Screen, tab: string | null, width: number, dark: boolean): Promise<Shot[]> {
  const view = page.viewportSize() ?? { width, height: 900 };
  await page.emulateMedia({ colorScheme: 'light' });
  const light = await shoot(page, kind, screen, tab, 'light', width, null);
  const shots = [light.shot];
  if (dark) {
    await page.emulateMedia({ colorScheme: 'dark' });
    shots.push((await shoot(page, kind, screen, tab, 'dark', width, light.first)).shot);
  }
  if (page.viewportSize()?.height !== view.height) {
    const t0 = Date.now();
    await page.setViewportSize(view);
    debug(`shrink: ${Date.now() - t0} ms`);
  }
  await page.emulateMedia({ colorScheme: 'light' });
  return shots;
}

/**
 * The whole content: the panel `main` scrolls inside the shell, the one thing of a page that does (R-UI-215), with a height that
 * follows the window, so the window grows by what it hides and by what a box or a navigation column that keeps a scroll of its own
 * hides (a few rounds, at most 16,000 px); shootSchemes shrinks it back. Not while an overlay holds content (a dialog, a drawer, a
 * menu, a tooltip): such a state is pictured and measured in the window a person has, where a dialog's body scrolls and a drawer is
 * the window's height, and the checks of the overlays (`overlay-out`) measure it against that window. `grown` is what the light
 * picture measured in the window's first height, for the dark one taken in the window light grew to.
 */
async function shoot(
  page: Page,
  kind: Kind,
  screen: Screen,
  tab: string | null,
  scheme: Shot['scheme'],
  width: number,
  grown: Shot['regions'] | null,
): Promise<{ shot: Shot; first: Shot['regions'] }> {
  const view = page.viewportSize() ?? { width, height: 900 };
  // The scheme's own pictures, and those below the window, before anything is measured.
  const missing = await settlePictures(page);
  // Before the window grows to the page's length: a box that scrolls by itself has its scrollbar now.
  const first = grown ?? (view.height <= heightOf(width) ? await page.evaluate(sidewaysRegions) : []);
  let height = view.height;
  // In the app's shell the panel scrolls and the window does not; neither scrolls past the content (R-UI-173). Measured in the
  // window's first height, as the user has it.
  const empty = view.height <= heightOf(width) ? await page.evaluate(emptyScroll) : { window: 0, panel: 0 };
  // One scrollbar per page (R-UI-215), measured where a region whose height follows the window still scrolls; one layout for both schemes.
  const scrolls = view.height <= heightOf(width) && scheme === 'light' ? await page.evaluate(innerScroll) : [];
  // The side bar's navigation does not scroll by itself at 1,440 × 900 (R-UI-215, Q-UI-2229); a shorter window may scroll it.
  const side = width >= 1200 && view.height === heightOf(width) && scheme === 'light' ? await page.evaluate(sidebarScroll) : [];
  // A page's load in the middle of what the page has left, and no scroll while it loads (R-UI-252), in the window a person has.
  const loads = view.height <= heightOf(width) && scheme === 'light' ? await page.evaluate(loadingPlace) : [];
  // A list stacked although its columns fit (R-UI-174), in the window a person has, where the table decides with the panel's scrollbar.
  const fits = view.height <= heightOf(width) && scheme === 'light' ? await page.evaluate(stackedFits) : [];
  // A list that stands as cards because a header's word is wider than its values (R-UI-174, Q-UI-2583), measured as `stacked-fits`.
  const words = view.height <= heightOf(width) && scheme === 'light' ? await page.evaluate(headerWords) : [];
  // A page longer than its visible content (R-UI-215, tall-page.ts), in the window a person has, before it grows to the page.
  const tall = view.height <= heightOf(width) && scheme === 'light' ? await page.evaluate(tallPage, TALL_PAGE_MARGIN) : [];
  const overlaid = await page.evaluate(() =>
    Array.from(document.querySelectorAll('.cdk-overlay-pane')).some((p) => {
      const r = p.getBoundingClientRect();
      return r.width > 1 && r.height > 1 && /\S/.test(p.textContent ?? '');
    }),
  );
  for (let round = 0; !overlaid && !grown && round < 4; round++) {
    const { hidden, by } = await page.evaluate(() => {
      const vertical = (el: Element | null): number => (el ? Math.max(0, el.scrollHeight - el.clientHeight) : 0);
      const main = document.querySelector('main');
      let inner = 0;
      let by = '';
      // A text area keeps its height whatever the window's (R-UI-085: a typed field scrolls a longer value): the Debian remote's
      // upstream keys, 75,000 characters, grew the window of every Debian settings picture to the cap of 16,000 px (G5-65).
      // A boxed list that `inner-scroll` allows (framed, at most 24 rem high) keeps its height whatever the window's, so the window is
      // not grown for it: the profile's usage table grew every round by the same hidden rows to the cap of 16,000 px (2026-11-25).
      const box = 24 * parseFloat(getComputedStyle(document.documentElement).fontSize);
      for (const el of Array.from(document.querySelectorAll<HTMLElement>('main *'))) {
        if (el instanceof HTMLTextAreaElement || !['auto', 'scroll'].includes(getComputedStyle(el).overflowY)) continue;
        const style = getComputedStyle(el);
        if (parseFloat(style.borderTopWidth) >= 1 && parseFloat(style.borderBottomWidth) >= 1 && el.clientHeight <= box) continue;
        const v = vertical(el);
        if (v > inner) {
          inner = v;
          by = `${el.tagName.toLowerCase()}.${Array.from(el.classList).join('.')} ${v}`;
        }
      }
      // The shell's panel holds the content; the window's own overflow is a defect, reported, and not a part of the picture.
      const outer = main?.classList.contains('content') ? vertical(main) : Math.max(vertical(main), vertical(document.scrollingElement));
      return { hidden: outer + inner, by: `main ${vertical(main)}, inner ${by}` };
    });
    debug(`grow: ${hidden} px (${by})`);
    if (hidden <= 1 || height >= 16_000) break;
    height = Math.min(height + hidden, 16_000);
    await resizeAndSettle(page, { width: view.width, height });
  }
  const measured = await page.evaluate(panelOverflow);
  const regions = await page.evaluate(sidewaysRegions);
  for (const r of first) {
    const same = regions.find((g) => g.what === r.what);
    if (!same) regions.push({ ...r, what: `${r.what} (window's first height)` });
    else if (r.overflowX > same.overflowX) regions.splice(regions.indexOf(same), 1, r);
  }
  // The layout checks, in the window the picture shows: grown, or the first one while an overlay is open. The two schemes have one
  // layout, so the light one is measured.
  let findings: LayoutFinding[] = [];
  if (scheme === 'light') {
    const t0 = Date.now();
    findings = await page.evaluate(layoutFindings);
    // A hash is a detail (R-UI-283): once per picture, over the whole page the window grew to.
    findings.push(...(await page.evaluate(hashPrimary)));
    // No text turns the order in which the page shows it (R-UI-14180): once per picture, over the whole page.
    findings.push(...(await page.evaluate(directionControl)));
    debug(`checks: ${Date.now() - t0} ms`);
    // The page scrolls sideways at any width; a region inside it from 1024 px (at a phone's width a code block or a table that
    // cannot stack scrolls in its region by design).
    const panel = panelSideways(measured);
    if (panel) findings.push(panel);
    if (empty.window > 1) {
      findings.push({ check: 'empty-scroll', what: 'html', text: '', detail: `the window scrolls ${empty.window} px past the app, into an empty page`, count: 1 });
    }
    if (empty.panel > 24) {
      findings.push({ check: 'empty-scroll', what: 'main.content', text: '', detail: `the panel scrolls ${empty.panel} px past its last content`, count: 1 });
    }
    findings.push(...scrolls);
    findings.push(...side);
    findings.push(...loads);
    findings.push(...fits);
    // A list that stands as cards for a word of a header its translation does not mark (R-UI-174, Q-UI-2583).
    findings.push(...words);
    findings.push(...tall);
    if (width >= 1024) {
      for (const r of regions) findings.push({ check: 'sideways', what: r.what, text: '', detail: `the region scrolls ${r.overflowX} px sideways`, count: 1 });
    }
    // The lists the screen holds to the form of a table at 1,024 px and wider (Q-UI-969).
    if (width >= 1024 && screen.tables) {
      const stacked = await page.locator(`main :is(${screen.tables}).stacked`).count();
      if (stacked > 0) {
        findings.push({ check: 'stacked', what: screen.tables, text: '', detail: `${stacked} list(s) stand as blocks at ${width} px`, count: stacked });
      }
    }
    // The lists whose pair of columns stands apart at 1,440 px and joined at 1,024 px (Q-UI-1708); each has the pair there.
    if ((width === 1440 || width === 1024) && screen.pairs) {
      const all = await page.locator(`main :is(${screen.pairs})`).count();
      const paired = await page.locator(`main :is(${screen.pairs}):has(> .table-frame th[data-pair])`).count();
      const wrong = await page.locator(`main :is(${screen.pairs})${width === 1440 ? '.pair-joined' : ':not(.pair-joined)'}`).count();
      if (all === 0 || paired < all || wrong > 0) {
        const form = width === 1440 ? 'apart' : 'joined';
        findings.push({ check: 'pair', what: screen.pairs, text: '', detail: `${all} list(s), ${paired} with the pair, ${wrong} not ${form} at ${width} px`, count: Math.max(1, wrong) });
      }
    }
  }
  findings.push(...missing.map((detail) => ({ check: 'picture', what: 'img', text: '', detail, count: 1 })));
  // Every text and icon against what it is painted on (R-UI-044, Q-UI-2147), in each scheme: the colours are the scheme's.
  findings.push(...(await page.evaluate(lowContrast)));
  const judged = judge(screen.id, findings);
  const file = join(kind, shotName({ screen: screen.id, tab, scheme, width }));
  mkdirSync(join(outDir, kind), { recursive: true });
  const t0 = Date.now();
  await page.screenshot({ path: join(outDir, file), animations: 'disabled', caret: 'hide' });
  debug(`shoot: ${Date.now() - t0} ms`);
  const shot: Shot = {
    kind,
    screen: screen.id,
    tab,
    scheme,
    width,
    file,
    url: new URL(page.url()).pathname + new URL(page.url()).search,
    regions,
    ...measured,
    findings: judged.defects,
    allowedFindings: judged.allowed,
  };
  return { shot, first };
}

/** The regions inside the content panel that scroll sideways, with how far (run in the page). */
function sidewaysRegions(): { what: string; overflowX: number }[] {
  const regions: { what: string; overflowX: number }[] = [];
  for (const el of Array.from(document.querySelectorAll<HTMLElement>('main *'))) {
    const style = getComputedStyle(el);
    if (!['auto', 'scroll'].includes(style.overflowX) || el.clientWidth === 0) continue;
    const over = el.scrollWidth - el.clientWidth;
    if (over > 1) {
      const label = el.getAttribute('aria-label') ?? el.getAttribute('aria-labelledby') ?? '';
      regions.push({ what: `${el.tagName.toLowerCase()}.${Array.from(el.classList).join('.')}${label ? ` [${label}]` : ''}`, overflowX: over });
    }
  }
  return regions;
}

/**
 * The answers of 4xx that are a page's normal state on every screen. A Debian version's tab Changelog looks up the package its
 * documentation directory names (`GET /api/v1/packages/lookup` with exactly the parameters `format=deb` and `name`, R-DEB-039), and a
 * name the reader may not read answers 404, which leaves it text. A version's dependencies are one read of the package list, which
 * answers 200 (R-UI-221). A repository's page asks `GET …/index` and `GET …/reindex` whether the repository keeps an index of its own,
 * and a refusal, `422 not_applicable`, is the answer that it does not (Q-REPO-682, Q-UI-2407). Nothing wider: another status of
 * those calls, another parameter, and a 4xx of any other call still fail the screen.
 */
const NORMAL_ANSWERS: readonly RegExp[] = [
  /^GET \/api\/v1\/packages\/lookup\?format=deb&name=[^&\s]+ answered 404$/,
  /^GET \/api\/v1\/projects\/[^/\s?]+\/repositories\/[^/\s?]+\/index answered 422$/,
  /^GET \/api\/v1\/projects\/[^/\s?]+\/repositories\/[^/\s?]+\/reindex answered 422$/,
];

/**
 * The warnings of Angular's and `@angular/aria`'s own development checks: an `NG0…` code, and the line with which `@angular/aria`
 * reports what one of its patterns found wrong on an element (its violations follow as warnings of their own). Each names a template
 * mistake no unit test sees. Other warnings, a library's or the browser's, are not failures.
 */
const DEV_CHECK_WARNING = /\bNG0\d{3,4}\b/;
const ARIA_VIOLATIONS = /^Violations found on element/;

/**
 * WebKit's line for a style the page's policy refuses, on the pages served with one (the Bastion's, the documentation's). It writes it for
 * two styles that are no page's: one of its own inside every `<select>` it builds, and the browser driver's, which stops the animations and
 * hides the caret for a picture. The interface writes no style attribute (check-rules.mjs), and Chromium's run names a style it refuses.
 */
const WEBKIT_OWN_STYLE = /^Refused to apply a stylesheet because /;

/**
 * The failures of a screen: the console's errors, the development checks' warnings (DEV_CHECK_WARNING, ARIA_VIOLATIONS), uncaught
 * errors, the app's API calls answered 4xx or 5xx that the screen does not expect, and every call the server refused to pass on to a host
 * outside this machine (`egress_denied`), expected or not.
 */
function watch(page: Page, screen: Screen): { notices: string[]; list(): Promise<string[]> } {
  const seen: string[] = [];
  const notices: string[] = [];
  // The index in seen of the last aria line whose violations, the warnings right after it, are still being written to it.
  let violations = -1;
  page.on('console', (m) => {
    const text = m.text();
    if (m.type() === 'warning') {
      if (ARIA_VIOLATIONS.test(text)) {
        violations = seen.push(`console warning: ${text.slice(0, 200)}`) - 1;
      } else if (violations >= 0) {
        seen[violations] = `${seen[violations]} ${text}`.slice(0, 500);
      } else if (DEV_CHECK_WARNING.test(text)) {
        seen.push(`console warning: ${text.slice(0, 300)}`);
      }
      return;
    }
    violations = -1;
    if (m.type() !== 'error') return;
    // The browser's own line for a failed fetch repeats the response below.
    if (/^Failed to load resource: the server responded with a status of/.test(text)) return;
    if (engine === 'webkit' && WEBKIT_OWN_STYLE.test(text)) return;
    seen.push(`console error: ${text.slice(0, 300)}`);
  });
  page.on('pageerror', (e) => seen.push(`uncaught: ${e.message.slice(0, 300)}`));
  // The bodies of the 502s still being read: a call the server passed on to a host outside this machine fails the screen whatever it
  // expects (egress.ts, Q-UI-2381).
  const reading: Promise<void>[] = [];
  page.on('response', (r) => {
    const url = new URL(r.url());
    if (!/^\/(api|auth|ui\/data)\//.test(url.pathname) || r.status() < 400) return;
    const line = `${r.request().method()} ${url.pathname}${url.search} answered ${r.status()}`;
    const expected = screen.expected?.some((e) => e.match.test(line)) || NORMAL_ANSWERS.some((e) => e.test(line));
    if (r.status() === 502) {
      reading.push(
        egressDenied(r).then((denied) => {
          if (denied) seen.push(denied);
          else if (!expected) seen.push(line);
        }),
      );
      return;
    }
    if (!expected) seen.push(line);
  });
  return {
    notices,
    list: async () => {
      await Promise.all(reading);
      return [...new Set([...seen, ...notices])];
    },
  };
}

/**
 * An error notice on the screen is a failure, whatever caused it, unless the screen's walk answered the failure in the browser to
 * render the error state and names the notice in `notices`.
 */
async function errorNotices(page: Page, screen: Screen, width: number, tab: string | null): Promise<string[]> {
  const texts = await page.locator('main quader-error-notice').allTextContents();
  const where = `${tab ? `tab ${tab}, ` : ''}${width} px`;
  return texts
    .map((t) => t.replace(/\s+/g, ' ').trim())
    .filter((t) => !screen.notices?.some((n) => n.match.test(t)))
    .map((t) => `error notice (${where}): ${t.slice(0, 200)}`);
}

function record(kind: Kind, screen: Screen, shots: readonly Shot[], failures: readonly string[]): void {
  mkdirSync(manifestDir, { recursive: true });
  writeFileSync(join(manifestDir, `${kind}--${screen.id}.json`), JSON.stringify({ pass: passId(), kind, screen: screen.id, path: screen.path, shots, failures }, null, 1));
}

/** Removes the pictures of the screen's last run as this kind of user: its tabs may have changed since. */
function forget(kind: Kind, screen: Screen): void {
  const manifest = join(manifestDir, `${kind}--${screen.id}.json`);
  if (!existsSync(manifest)) return;
  const last = JSON.parse(readFileSync(manifest, 'utf8')) as { shots: readonly Shot[] };
  for (const shot of last.shots) rmSync(join(outDir, shot.file), { force: true });
  rmSync(manifest, { force: true });
}
