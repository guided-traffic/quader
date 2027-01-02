import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Page } from '@playwright/test';
import { compile, compileString } from 'sass';
import { lowContrast } from './contrast';
import { expect, test } from './fixture-page';
import {
  CODE_BLOCK_SCROLL,
  directionControl,
  hashPrimary,
  headerWords,
  LayoutFinding,
  innerScroll,
  judge,
  layoutFindings,
  loadingPlace,
  panelOverflow,
  panelSideways,
  sidebarScroll,
  stackedFits,
} from './layout';
import { root } from './paths';

/**
 * The layout checks of the renders tested on pages of their own (R-UI-176, Q-UI-723): each fixture is a few elements in a page
 * of Chromium with the app's fonts, and says which finding the checks must name, or that they must name none. A check that
 * passes the owner's row of 2026-11-19 is broken, so that row is the first fixture. `make ui-layout-test`; no stack, no seed.
 * Each case writes its own document into the worker's page (fixture-page.ts).
 *
 * The second group renders the shared patterns of the style guide with the app's own global stylesheet (web/src/styles,
 * compiled here): the shared rule of R-UI-175 holds without a running UI (R-UI-176).
 */

const web = join(root, 'web');
const dataUrl = (file: string): string =>
  `data:font/woff2;base64,${readFileSync(join(web, 'node_modules', file)).toString('base64')}`;
const fonts = `
  @font-face { font-family: 'Inter Variable'; font-weight: 100 900; src: url(${dataUrl('@fontsource-variable/inter/files/inter-latin-wght-normal.woff2')}) format('woff2'); }
  @font-face { font-family: 'Material Icons'; font-weight: 400; src: url(${dataUrl('material-icons/iconfont/material-icons-outlined.woff2')}) format('woff2'); }
`;

/** The few rules of the app the plain fixtures need, as the app has them (_tokens.scss, _controls.scss, _icons.scss, _icon-box.scss). */
const base = `
  body { margin: 0; padding: 16px; font: 400 14px / 1.5 'Inter Variable', sans-serif; font-feature-settings: 'cv05' 1; }
  .material-icons { font-family: 'Material Icons'; font-size: 24px; line-height: 1; display: inline-block; flex-shrink: 0; inline-size: 1em; overflow: hidden; white-space: nowrap; font-feature-settings: 'liga'; }
  .btn { box-sizing: border-box; display: inline-flex; align-items: center; justify-content: center; gap: 4px; min-block-size: 32px;
    padding: 0 12px; border: 1px solid #888; font: inherit; font-size: 14px; line-height: 1rem; white-space: nowrap; background: none; }
  .btn-icon { inline-size: 32px; padding: 0; }
  .btn .material-icons { font-size: 1rem; }
  .badge { box-sizing: border-box; display: inline-flex; align-items: center; gap: 4px; min-block-size: 20px; padding: 2px 6px;
    border-radius: 999px; font-size: 12px; line-height: 1rem; white-space: nowrap; vertical-align: middle; background: #ddd; }
  input[type='checkbox'] { inline-size: 1rem; block-size: 1rem; margin: 0.125rem 0 0; }
  table.data { border-collapse: separate; border-spacing: 0; inline-size: 900px; }
  table.data th, table.data td { padding: 16px; text-align: start; vertical-align: top; line-height: 1rem; border-block-end: 1px solid #ccc; }
  table.data tbody th[scope='row'] { font-weight: 600; }
  quader-avatar { display: inline-block; inline-size: 32px; block-size: 32px; border-radius: 50%; background: #888; flex: none; }
  .visually-hidden { position: absolute; inline-size: 1px; block-size: 1px; overflow: hidden; clip-path: inset(50%); }
`;

let sharedCss: string | null = null;
/** The app's global stylesheet, compiled as the build compiles it; the fonts above replace its file URLs. */
function shared(): string {
  // Its own font faces name files relative to the build, which a page of its own cannot load: the fonts above take their place.
  sharedCss ??= compile(join(web, 'src', 'styles', 'main.scss'), {
    loadPaths: [join(web, 'node_modules'), join(web, 'src', 'styles')],
  }).css.replace(/@font-face\s*\{[^}]*\}/g, '');
  return sharedCss;
}

async function check(
  page: Page,
  body: string,
  css = '',
  withShared = false,
  lang = 'en',
): Promise<LayoutFinding[]> {
  await page.setContent(
    `<!doctype html><html lang="${lang}"><head><style>${withShared ? shared() : base}</style><style>${fonts}${css}</style></head>` +
      `<body><main class="content">${body}</main></body></html>`,
  );
  await page.evaluate(async () => {
    await document.fonts.load('16px "Material Icons"', 'expand_more');
    await document.fonts.load('600 14px "Inter Variable"', 'a');
    // A fixture's face of its own (the monospace face of the explanation's fixture); nothing where no fixture declares it.
    await document.fonts.load('14px "Fixture Mono"', 'a');
    await document.fonts.ready;
  });
  return page.evaluate(layoutFindings);
}

const only = (found: readonly LayoutFinding[], check: string): LayoutFinding[] =>
  found.filter((f) => f.check === check);
const describe = (found: readonly LayoutFinding[]): string =>
  found.map((f) => `${f.check} ${f.what}: ${f.detail}`).join('\n');

/** The middle of an element's box and of the first line of a text, relative to a row's top (run in the page). */
async function middles(
  page: Page,
  box: string,
  text: string,
  row: string,
): Promise<{ box: number; text: number; row: number }> {
  return page.evaluate(
    ([b, t, r]) => {
      const top = document.querySelector(r!)!.getBoundingClientRect().top;
      const bb = document.querySelector(b!)!.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(document.querySelector(t!)!.firstChild!);
      const tb = range.getClientRects()[0]!;
      return {
        box: (bb.top + bb.bottom) / 2 - top,
        text: (tb.top + tb.bottom) / 2 - top,
        row: document.querySelector(r!)!.getBoundingClientRect().height,
      };
    },
    [box, text, row],
  );
}

// ---- The owner's row (2026-11-19, the images of a public remote) -------------------------------------------------------------

/** A repository's item: the button that opens the row, the name beside it, the other cells; as the screen built it. */
const ownerRow = (nameCellCss: string): [string, string] => [
  `<table class="data"><tbody><tr id="row">
     <th scope="row" class="wrap-name"><div class="name-cell">
       <button type="button" class="btn btn-tertiary btn-icon" aria-expanded="false" aria-label="Show the versions of guidedtraffic/kubectl"><span class="material-icons expand-chevron" aria-hidden="true">expand_more</span></button>
       <span><a class="item-name" id="name" href="#">guidedtraffic/kubectl</a></span>
     </div></th>
     <td translate="no">latest</td><td class="num">1</td><td>4 minutes ago</td><td class="num">3</td>
   </tr></tbody></table>`,
  `.name-cell { display: flex; align-items: flex-start; gap: 4px; } .name-cell > .btn { flex: none; } ${nameCellCss}`,
];

/** A one-line command with its joined copy button, as the address field builds it; the button's margins are the case's. */
const joinedField = (buttonCss: string): [string, string] => [
  `<quader-address-field><input class="address-field-input" readonly value="docker pull localhost:4200/web-frontend/images/portal/api:1.4.0">
     <quader-copy-button><button type="button" class="btn btn-icon" aria-label="Copy the command"><span class="material-icons" aria-hidden="true">content_copy</span></button></quader-copy-button>
   </quader-address-field>`,
  `quader-address-field { display: flex; align-items: stretch; inline-size: 600px; line-height: 1rem; }
   .address-field-input { box-sizing: border-box; flex: 1 1 auto; min-block-size: 32px; padding: 4px 12px; border: 1px solid #888; font: inherit; }
   quader-copy-button { display: flex; flex: none; margin-inline-start: -1px; ${buttonCss} }`,
];

// The cases share the worker's page (fixture-page.ts): what one leaves behind, the next does not see.
test.describe("a case starts on a blank document of its own in the project's window", () => {
  test.describe.configure({ mode: 'serial' });
  test('a case leaves a global and another window size behind', async ({ page }) => {
    await page.setContent('<script>window.leftover = 1;</script><p>left</p>');
    await page.setViewportSize({ width: 500, height: 400 });
    expect(await page.evaluate(() => (window as unknown as { leftover?: number }).leftover)).toBe(1);
  });
  test('the next case sees neither', async ({ page, viewport }) => {
    expect(await page.evaluate(() => [(window as unknown as { leftover?: number }).leftover, document.body?.textContent ?? ''])).toEqual([undefined, '']);
    expect(await page.evaluate(() => [innerWidth, innerHeight])).toEqual([viewport?.width, viewport?.height]);
  });
});

test.describe('a label kept on one line (R-UI-171)', () => {
  const narrow =
    'div.box { inline-size: 220px; } h2 { margin: 0; font-size: 16px; } .toggle { all: unset; display: inline; cursor: pointer; }';

  test('R-UI-171 a button whose label breaks into two lines is found', async ({ page }) => {
    const found = await check(
      page,
      '<div class="box"><button type="button" class="btn" style="white-space: normal">Remove a version, import tasks and tombstones</button></div>',
      narrow,
    );
    expect(only(found, 'broken'), describe(found)).toHaveLength(1);
  });

  test("R-UI-171 the toggle of a section's heading wraps as a heading does and passes", async ({
    page,
  }) => {
    const found = await check(
      page,
      '<div class="box"><h2 class="heading"><button type="button" class="toggle" aria-expanded="false">Remove a version, import tasks and tombstones</button></h2></div>',
      narrow,
    );
    expect(only(found, 'broken'), describe(found)).toHaveLength(0);
  });

  test("R-UI-171 an inline fold's toggle is a button: its broken label is found, named by its label and not by the anchor Angular leaves", async ({
    page,
  }) => {
    // As the shared disclosure builds it: the chevron, the label, and the comment of its `@if (note())` block.
    const fold =
      '<div class="box"><div class="disclosure"><button type="button" class="inline-toggle" aria-expanded="false">' +
      '<span class="material-icons" aria-hidden="true">chevron_right</span><span>For a remote repository without upstream keys</span><!--container-->' +
      '</button></div></div>';
    const found = await check(
      page,
      fold,
      `${narrow} .inline-toggle { all: unset; display: inline-flex; align-items: center; gap: 4px; font-weight: 600; }`,
    );
    const broken = only(found, 'broken');
    expect(broken, describe(found)).toHaveLength(1);
    expect(broken[0]!.text).toBe('For a remote repository without upstream keys');
  });
});

test.describe("a fact's value broken inside a word (G4-10, R-UI-171)", () => {
  // The System page's card Installation at 390 px (2026-11-23): the term's column as wide as its longest term, the value squeezed.
  const facts = (css: string): string =>
    `<style>dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 16px; inline-size: 300px; margin: 0; } dd { margin: 0; overflow-wrap: anywhere; } ${css}</style>` +
    '<dl><dt>Answered by</dt><dd>quader-all-7c9d</dd><dt>Licences of the bundled software</dt><dd><a href="x">3rdpartylicenses.txt</a></dd></dl>';

  test('G4-10 a value broken inside its word beside a term that took the room is found, a long token too', async ({
    page,
  }) => {
    expect(only(await check(page, facts('')), 'broken').length).toBeGreaterThan(0);
  });

  test('G4-10 the same facts with each term above its value pass', async ({ page }) => {
    expect(
      only(await check(page, facts('dl { grid-template-columns: minmax(0, 1fr); }')), 'broken'),
    ).toEqual([]);
  });
});

test.describe('a term and its value side by side start on one line (R-UI-175)', () => {
  // The mirror status at 390 px in German (2026-12-03): the app's facts in the content panel narrower than 36 rem, a panel that keeps
  // two columns there, and a term that wraps.
  const mirrorFacts = (css: string): string =>
    `<style>.panel { container: content / inline-size; inline-size: 340px; } .panel .facts { grid-template-columns: fit-content(40%) minmax(0, 1fr); } ${css}</style>` +
    '<div class="panel"><dl class="facts"><dt>Ergebnis</dt><dd>Vollständig</dd><dt>Gespeicherte Einträge</dt><dd>318</dd>' +
    '<dt>Letzter vollständiger Durchlauf</dt><dd>30.11.2026 02:00:00 (Mo.)</dd></dl></div>';

  test('R-UI-175 two columns kept under the narrow lists\' rule put each value above its term, and are found', async ({ page }) => {
    const found = await check(page, mirrorFacts(''), '', true);
    expect(only(found, 'facts-apart'), describe(found)).toHaveLength(1);
    expect(only(found, 'facts-apart')[0]!.count).toBe(2);
  });

  test('R-UI-175 the same columns without the space above a term, and the stacked facts, pass', async ({ page }) => {
    const fixed = await check(page, mirrorFacts('.panel .facts { row-gap: 4px; } .panel .facts dd + dt { margin-block-start: 0; }'), '', true);
    expect(only(fixed, 'facts-apart'), describe(fixed)).toEqual([]);
    const stacked = await check(page, mirrorFacts('.panel .facts { grid-template-columns: minmax(0, 1fr); }'), '', true);
    expect(only(stacked, 'facts-apart'), describe(stacked)).toEqual([]);
  });
});

test.describe('an icon before its font has arrived (R-UI-175)', () => {
  const ORIGIN = 'https://icons.example';
  /** Where every text of the page starts, how high every row is, and how wide each icon's box is beside its font size. */
  interface Places {
    readonly font: boolean;
    readonly texts: readonly string[];
    readonly icons: readonly string[];
  }
  const places = (page: Page): Promise<Places> =>
    page.evaluate(() => {
      const px = (n: number): string => (Math.round(n * 4) / 4).toFixed(2);
      const icons = [...document.querySelectorAll<HTMLElement>('[data-icon]')].map((e) => {
        const drawn = getComputedStyle(e, e.dataset['icon'] === 'before' ? '::before' : null);
        return `${e.closest('[data-row]')!.getAttribute('data-row')}: ${px(parseFloat(drawn.width) / parseFloat(drawn.fontSize))} em`;
      });
      const texts = [...document.querySelectorAll<HTMLElement>('[data-row]')].map((row) => {
        const range = document.createRange();
        range.selectNodeContents(row.querySelector('[data-text]')!);
        const box = range.getClientRects()[0]!;
        return `${row.dataset['row']}: text at ${px(box.left)}/${px(box.top)}, row ${px(row.getBoundingClientRect().height)}`;
      });
      return { font: document.fonts.check('24px "Material Icons"', 'expand_more'), texts, icons };
    });

  /** The page read twice: with the icon font's request held open, and once the font has arrived. */
  async function heldAndArrived(page: Page, css: string, body: string): Promise<[Places, Places]> {
    let release = (): void => undefined;
    const held = new Promise<void>((done) => (release = done));
    const face = `@font-face { font-family: 'Material Icons'; font-weight: 400; font-display: block; src: url('${ORIGIN}/icons.woff2') format('woff2'); }`;
    await page.route(`${ORIGIN}/**`, async (route) => {
      if (!route.request().url().endsWith('.woff2')) {
        // answer-untyped: the test's own page of HTML, no call of the API.
        return route.fulfill({ contentType: 'text/html', body: `<!doctype html><html lang="en"><head><style>${face}${css}</style></head><body>${body}</body></html>` });
      }
      await held;
      // answer-untyped: the icon font's file, no call of the API.
      return route.fulfill({ contentType: 'font/woff2', body: readFileSync(join(web, 'node_modules/material-icons/iconfont/material-icons-outlined.woff2')) });
    });
    const asked = page.waitForRequest(`${ORIGIN}/icons.woff2`);
    await page.goto(`${ORIGIN}/`, { waitUntil: 'domcontentloaded' });
    await asked;
    const before = await places(page);
    release();
    await page.evaluate(() => document.fonts.load('24px "Material Icons"', 'expand_more'));
    return [before, await places(page)];
  }

  const expectStill = ([before, after]: [Places, Places]): void => {
    expect([before.font, after.font], 'the font is held at the first reading and there at the second').toEqual([false, true]);
    expect(before.texts).toEqual(after.texts);
    for (const icon of [...before.icons, ...after.icons]) expect(icon).toMatch(/: 1\.00 em$/);
  };

  test('R-UI-175 an icon takes its room before its font has arrived', async ({ context }) => {
    const page = await context.newPage();
    const icon = (name: string): string => `<span class="material-icons" data-icon aria-hidden="true">${name}</span>`;
    expectStill(
      await heldAndArrived(
        page,
        shared(),
        `<p data-row="text">${icon('expand_more')} <span data-text>after the icon</span></p>
         <p data-row="button"><button type="button" class="btn">${icon('content_copy')}<span data-text>Copy</span></button></p>
         <div data-row="flex" style="display: flex; inline-size: 8rem">${icon('unfold_more')}<span data-text>a text that takes the row</span></div>
         <p data-row="project"><span class="quader-project-mark upstream" data-icon="before"></span> <span data-text>upstream</span></p>
         <div data-row="strip" style="display: flex"><button type="button" class="tab-strip-fade start" data-icon="before" style="inline-size: auto; margin: 0"></button><span data-text>Versions</span></div>`,
      ),
    );
    await page.close();
  });

  test('R-UI-175 an icon of the documentation takes its room before its font has arrived', async ({ context }) => {
    const page = await context.newPage();
    const css = compile(join(web, 'src', 'docs', 'docs.scss'), { loadPaths: [join(web, 'node_modules'), join(web, 'src', 'styles')] }).css.replace(/@font-face\s*\{[^}]*\}/g, '');
    expectStill(
      await heldAndArrived(
        page,
        css,
        `<p data-row="text"><span class="icon" data-icon aria-hidden="true">expand_more</span> <span data-text>after the icon</span></p>
         <div class="alert alert-note" role="note" data-row="note"><p class="alert-title" data-icon="before"><span data-text>Note</span></p><p>A token is shown once.</p></div>`,
      ),
    );
    await page.close();
  });
});

test.describe('the copy buttons of a column of fields and windows stand on one line (R-UI-175)', () => {
  // The ClamAV setup of 2026-12-03: one line's field and a file's window in one section, both the section's width, each with its own
  // stylesheet: the window's compiled from its file, the field's read from its component.
  const windowCss = (): string =>
    compile(join(web, 'src', 'app', 'shared', 'code', 'code-window.scss'), { loadPaths: [join(web, 'src', 'styles')] }).css;
  // The field as a command in a column has it (`:host(.column) .command-field` of client-command.scss): the column's width.
  const fieldCss = (): string =>
    /styles: `([\s\S]*?)`,/.exec(readFileSync(join(web, 'src', 'app', 'shared', 'address-field.ts'), 'utf8'))![1]! +
    ' quader-address-field { inline-size: 100%; max-inline-size: 100%; }';
  const column =
    '<section style="inline-size: 700px">' +
    '<quader-address-field><input class="address-field-input" readonly value="PrivateMirror https://quader.example.com/api/clamav/upstream/clamav" />' +
    '<quader-copy-button><button class="btn btn-icon" type="button" aria-label="Copy the line"><span class="material-icons" aria-hidden="true">content_copy</span></button></quader-copy-button></quader-address-field>' +
    '<p>With a client certificate:</p>' +
    '<quader-code-window><figure class="window"><div class="bar"><span class="tab"><span class="tab-title">quader.conf</span></span><span class="actions">' +
    '<quader-copy-button><button class="btn btn-icon btn-tertiary" type="button" aria-label="Copy the setup"><span class="material-icons" aria-hidden="true">content_copy</span></button></quader-copy-button>' +
    '</span></div><pre class="code">[Service]</pre></figure></quader-code-window></section>';

  test('R-UI-175 a window whose copy button stands inside its padding is found beside a field\'s joined button', async ({ page }) => {
    const old = windowCss() + ' quader-code-window .actions { padding-inline-end: 4px; } quader-code-window .actions > quader-copy-button .btn { inline-size: 32px; }';
    const found = await check(page, column, fieldCss() + old, true);
    expect(only(found, 'copy-apart'), describe(found)).toHaveLength(1);
  });

  test('R-UI-175 the window and the field as the app styles them share the centre of their copy buttons', async ({ page }) => {
    const found = await check(page, column, fieldCss() + windowCss(), true);
    expect(only(found, 'copy-apart'), describe(found)).toEqual([]);
  });
});

test.describe('a word a snippet holds together stays inside the window (R-UI-121)', () => {
  // The job of a provisioning choice at 390 px: `uses: hashicorp/setup-terraform@v3   # example`, as code-window.ts draws it, in the
  // width the project's card leaves the window, and in wider ones where the word fits a line. A narrow width is a count of characters:
  // the monospace face is the system's, and one of half an em fits a word on a line where Menlo's 0.6 em breaks it.
  const windowCss = (): string =>
    compile(join(web, 'src', 'app', 'shared', 'code', 'code-window.scss'), { loadPaths: [join(web, 'src', 'styles')] }).css;
  const words = ['hashicorp/setup-terraform@v3', '--no-provenance-verification'];
  const body = (width: number): string =>
    `<section style="inline-size: ${width}px"><quader-code-window class="editor" style="--code-gutter: 6.5ch; --code-number: 4.5ch"><figure class="window"><pre class="code">` +
    words
      .map((w) => `<span class="line"><span class="k-plain">      </span><span class="k-punct">- </span><span class="k-key keep">uses</span><span class="k-punct">: </span><span class="k-plain keep long">${w}</span><span class="k-plain">   </span><span class="k-comment"># example</span></span>`)
      .join('\n') +
    '</pre></figure></quader-code-window></section>';
  /** How many lines each word stands on. */
  const rows = (page: Page): Promise<number[]> =>
    page.locator('.long').evaluateAll((words) => words.map((w) => {
      const range = document.createRange();
      range.selectNodeContents(w);
      return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
    }));

  test('R-UI-121 a held word longer than the line breaks in a narrow window instead of ending past its edge, and stays whole where it fits', async ({ page }) => {
    await check(page, body(700), windowCss(), true);
    const character = await page.locator('.long').first().evaluate((w) => w.getBoundingClientRect().width / w.textContent!.length);
    /** The window whose lines have room for `n` characters: beside them the number, the indent, the padding and the frame. */
    const withRoom = (n: number): number => Math.round((6.5 + 2 + n) * character + 12 + 2);
    for (const width of [13, 20, 24].map(withRoom)) {
      const found = await check(page, body(width), windowCss(), true);
      expect(describe(found.filter((f) => ['card-overflow', 'cut'].includes(f.check))), `${width} px`).toEqual(describe([]));
      expect(await rows(page), `${width} px`).not.toContain(1);
      // What a reader selects and copies by hand is the snippet's text still.
      const copied = await page.evaluate(() => {
        getSelection()!.selectAllChildren(document.querySelector('.line')!);
        return getSelection()!.toString();
      });
      expect(copied.trim(), `${width} px`).toBe(`- uses: ${words[0]}   # example`);
    }
    for (const width of [withRoom(33), 347, 349, 700]) {
      const found = await check(page, body(width), windowCss(), true);
      expect(describe(found.filter((f) => ['card-overflow', 'cut'].includes(f.check))), `${width} px`).toEqual(describe([]));
      expect(await rows(page), `${width} px`).toEqual([1, 1]);
    }
  });

  test('R-UI-121 a marked value of a narrow window stands in a line as high as the others', async ({ page }) => {
    const chip = '<span class="line"><span class="k-command">conan upload </span><span class="k-value keep long">acme-hello/1.0.0</span></span>';
    await check(page, body(340).replace('</pre>', `\n${chip}<span class="line">x</span></pre>`), windowCss(), true);
    const heights = await page.locator('.line').evaluateAll((lines) => lines.slice(-2).map((l) => Math.round(l.getBoundingClientRect().height)));
    expect(heights[0]).toBe(heights[1]);
  });
});

test.describe('the stacked lists of facts of one panel share their value column (the owner, 2026-11-29)', () => {
  // The mirror status at 390 px in German (2026-12-03): groups under their headings, each list as wide as its own longest term.
  const groups = (css: string): string =>
    `<style>.groups { inline-size: 340px; } .groups dl { display: grid; grid-template-columns: fit-content(40%) minmax(0, 1fr); gap: 4px 16px; margin: 0; } .groups dd { margin: 0; } ${css}</style>` +
    '<div class="groups"><h3>Rate-Limit-Wartezeiten</h3><dl><dt>Wartezeiten</dt><dd>3</dd><dt>Gewartete Sekunden</dt><dd>95</dd></dl>' +
    '<h3>Grenze</h3><dl><dt>Speichergrenze</dt><dd>10,0 GiB</dd><dt>Erreicht</dt><dd>Nein</dd></dl></div>';

  test('the owner, 2026-11-29: two groups each as wide as its own terms are found', async ({ page }) => {
    const found = await check(page, groups(''));
    expect(only(found, 'facts-lines'), describe(found)).toHaveLength(1);
  });

  test('the owner, 2026-11-29: the groups on one grid, each list a subgrid, pass; lists side by side are not compared', async ({ page }) => {
    const shared = await check(
      page,
      groups('.groups { display: grid; grid-template-columns: fit-content(40%) minmax(0, 1fr); column-gap: 16px; } .groups > * { grid-column: 1 / -1; } .groups > dl { grid-template-columns: subgrid; }'),
    );
    expect(only(shared, 'facts-lines'), describe(shared)).toEqual([]);
    const row = await check(page, groups('.groups { display: flex; inline-size: 700px; } .groups > h3 { display: none; } .groups > dl { flex: 1; }'));
    expect(only(row, 'facts-lines'), describe(row)).toEqual([]);
  });

  test("the owner, 2026-11-29: the app's fact-groups share the term column of its facts, wide and in the narrow content panel", async ({ page }) => {
    const body = (width: number): string =>
      `<div style="container: content / inline-size; inline-size: ${width}px"><div class="fact-groups">` +
      '<h3>Scanning</h3><dl class="facts"><dt>Waiting</dt><dd>77</dd><dt>Being scanned</dt><dd>2</dd></dl>' +
      '<h3>Last failure</h3><dl class="facts"><dt>Image</dt><dd>platform/observability</dd><dt>Why</dt><dd>Too large</dd></dl></div></div>';
    for (const width of [900, 340]) {
      const found = await check(page, body(width), '', true);
      expect(only(found, 'facts-lines'), describe(found)).toEqual([]);
      expect(only(found, 'facts-apart'), describe(found)).toEqual([]);
    }
    const apart = await check(page, body(900).replace('class="fact-groups"', 'class="other"'), '', true);
    expect(only(apart, 'facts-lines'), describe(apart)).toHaveLength(1);
  });

  // A signature report (2026-12-04): the origin's facts, then each signature in a block of its own with its facts and a fold of
  // technical details. "Origin" put its value at 131 px, the signature's facts theirs at 185 px. A version's tab Details (2026-12-04)
  // adds a list in a row of a table, an image's platform opened in its row, which no grid of the group reaches.
  const report = (blockCss: string): string =>
    `<style>.blk { border-block-start: 1px solid; } ${blockCss}</style><div style="container: content / inline-size; inline-size: 900px"><div class="fact-groups">` +
    '<p>Verified · internal</p><dl class="facts"><dt>Herkunft</dt><dd>Hochgeladen</dd></dl>' +
    '<article class="blk"><p>Herausgebersignatur</p><dl class="facts"><dt>Identität</dt><dd>https://gitlab.example.com</dd><dt>Vertrauensanker</dt><dd>Company Sigstore</dd></dl>' +
    '<quader-disclosure><dl class="facts"><dt>Vom Unterzeichner angegebene Zeit</dt><dd>03.12.2026</dd></dl></quader-disclosure></article>' +
    '<table><tbody><tr><td><dl class="facts"><dt>Einstiegspunkt des Abbilds</dt><dd>/usr/bin/tini</dd></dl></td></tr></tbody></table></div></div>';

  test("the owner, 2026-11-29: a list in a block of one fact-groups whose values start apart from the group's is found; a fold's list and a table row's are their own", async ({ page }) => {
    const found = await check(page, report(''), '', true);
    expect(only(found, 'facts-lines'), describe(found)).toHaveLength(1);
  });

  test('the owner, 2026-11-29: the block a subgrid with its facts shares the group\'s value column and passes', async ({ page }) => {
    const shared = await check(page, report('.blk { display: grid; grid-template-columns: subgrid; } .blk > * { grid-column: 1 / -1; } .blk > dl.facts { grid-template-columns: subgrid; }'), '', true);
    expect(only(shared, 'facts-lines'), describe(shared)).toEqual([]);
  });
});

test.describe("a cell's content running into the next cell (R-UI-173)", () => {
  // The System page's replicas at 1,280 px (2026-11-23): the checks' grid column had a least width of 0, the table made the State
  // column narrower than "malwareUpdaterFreshclam" beside its icon, and the words ran under the heartbeat.
  const replica = (columns: string, word = ''): string =>
    `<table class="data" style="inline-size: 470px"><tbody><tr><td><div style="display: grid; grid-template-columns: ${columns}; column-gap: 12px">` +
    '<span class="badge">Ready</span><div style="display: flex; gap: 4px"><span class="material-icons">warning</span>' +
    `<span style="min-inline-size: 0; ${word}">malwareUpdaterFreshclam</span></div></div></td>` +
    '<td style="inline-size: 300px">1:43:55 PM</td></tr></tbody></table>';

  test('R-UI-173 a check whose column claims no least width runs into the next cell and is found', async ({
    page,
  }) => {
    const found = only(await check(page, replica('auto minmax(0, 1fr)')), 'cell-overflow');
    expect(found, describe(found)).toHaveLength(1);
    expect(found[0]!.text).toBe('malwareUpdaterFreshclam');
  });

  test('R-UI-173 the column at least as wide as its longest word passes', async ({ page }) => {
    expect(
      only(await check(page, replica('auto minmax(min-content, 1fr)')), 'cell-overflow'),
    ).toEqual([]);
  });

  test('R-UI-173 a text its own box cuts with an ellipsis is not counted here (the check clipped is its)', async ({
    page,
  }) => {
    const cut = 'display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;';
    expect(only(await check(page, replica('auto minmax(0, 1fr)', cut)), 'cell-overflow')).toEqual(
      [],
    );
  });
});

test.describe('a text cut with room beside it (R-UI-173)', () => {
  // An image's platform digest in a stacked block at 1,024 px: cut where its copy button starts, which holds the room to its right.
  const digest = (button: string): string =>
    '<table class="data"><tbody><tr><td style="inline-size: 400px">' +
    '<code style="display: inline-block; max-inline-size: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; vertical-align: top">' +
    'sha256:b2b6838dabe5159c6022b1f94626ab13d2615ce27c554a7b94b7cc3d4b20cf0a</code>' +
    `${button}</td></tr></tbody></table>`;

  test('R-UI-173 a digest cut beside the room of its copy button passes; cut with the room free beside it is found', async ({
    page,
  }) => {
    const beside = await check(
      page,
      digest(
        ' <button type="button" class="btn btn-icon" style="inline-size: 90px" aria-label="Copy"><span class="material-icons">content_copy</span></button>',
      ),
    );
    expect(only(beside, 'clipped'), describe(beside)).toEqual([]);
    const free = await check(page, digest(''));
    expect(only(free, 'clipped'), describe(free)).toHaveLength(1);
  });

  // An npm tag in the version's cell of an upstream's versions at 1,024 px: its badge as wide as its box, the name cut by fewer px
  // than the badge's padding (6 px of it cut, 6 px of padding counted as free, 2026-12-02); here a padding of 30 px.
  const tag = (cell: number, badge: string): string =>
    `<div style="inline-size: ${cell}px">` +
    `<span style="display: inline-grid; grid-template-columns: minmax(0, max-content); padding: 0 30px; ${badge}">` +
    '<span style="overflow: hidden; text-overflow: ellipsis; white-space: nowrap">canary-x</span></span></div>';

  test("R-UI-173 a name cut by its badge at its box's edge passes: the badge's padding is no room beside it; a badge narrower than its box is found", async ({
    page,
  }) => {
    const edge = await check(page, tag(100, 'max-inline-size: 100%; box-sizing: border-box'));
    expect(only(edge, 'clipped'), describe(edge)).toEqual([]);
    const narrow = await check(page, tag(400, 'max-inline-size: 80px; box-sizing: border-box'));
    expect(only(narrow, 'clipped'), describe(narrow)).toHaveLength(1);
  });

  // A squeezed filter chip at 390 px: its text cut by 10 px beside the 40 px gap before its remove button; with 50 px more in the row
  // than the gap, the room beside it is real.
  const chip = (extra: number): string =>
    `<div style="inline-size: ${170 + extra}px"><span style="display: flex; gap: 40px; justify-content: space-between">` +
    '<span style="flex: none; inline-size: 90px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap">' +
    '<span style="display: inline-block; inline-size: 100px">Format: npm</span></span>' +
    '<button type="button" style="flex: none; inline-size: 40px" aria-label="Remove">x</button></span></div>';

  test('R-UI-173 a text cut beside the gap before its button passes: the gap is no room beside it; free room past the gap is found', async ({
    page,
  }) => {
    const gap = await check(page, chip(0));
    expect(only(gap, 'clipped'), describe(gap)).toEqual([]);
    const free = await check(page, chip(50));
    expect(only(free, 'clipped'), describe(free)).toHaveLength(1);
  });

  // A package's suggestion at 390 px: its name cut by 20 px before the deprecation mark, whose host is `display: contents` and so has no
  // box of its own; the row has 160 px past the name, which the mark holds while it shows a badge.
  const suggestion = (mark: string): string =>
    '<div style="display: flex; gap: 8px; inline-size: 300px">' +
    '<span style="flex: none; inline-size: 140px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap">' +
    '<span style="display: inline-block; inline-size: 160px">acme/http-client</span></span>' +
    `<span style="display: contents">${mark}</span></div>`;

  test('R-UI-173 a name cut before a mark whose host has no box passes: the badge holds the room; with no badge the room is found', async ({
    page,
  }) => {
    const marked = await check(page, suggestion('<span style="flex: none; inline-size: 152px">Abandoned</span>'));
    expect(only(marked, 'clipped'), describe(marked)).toEqual([]);
    const empty = await check(page, suggestion(''));
    expect(only(empty, 'clipped'), describe(empty)).toHaveLength(1);
  });
});

test.describe("a chip's or a button's words cut by an ellipsis (R-UI-171)", () => {
  // The audit log's one filter chip squeezed into the 96 px its row kept beside the search at 1,440 px, with the app's stylesheet: the
  // rule of a squeezed chip as it was before 2026-12-19 put the ellipsis on the chip's whole text, so its name stood as "Outco…", its
  // whole text the tooltip (here its title) and no room beside it, which `clipped` passes.
  const chipRow = (room: number): string =>
    `.list-filters > .chip-row { flex: none; inline-size: ${room}px; }`;
  const whole = '.list-filters .chip-item.chip-squeezed .chip-text { display: block; overflow: hidden; text-overflow: ellipsis; }';
  const filterChip = (title: string): string =>
    '<div class="list-filters" style="inline-size: 600px"><button type="button" class="btn btn-default">Filters</button>' +
    '<ul class="chip-row"><li class="chip-item chip-squeezed"><span class="chip">' +
    `<span class="chip-text"${title}><span class="chip-label">Outcome: </span><span class="chip-value">maybe-or-maybe-not</span></span>` +
    '<button type="button" aria-label="Remove the filter Outcome: maybe-or-maybe-not"><span class="material-icons">close</span></button>' +
    '</span></li></ul></div>';
  const tooltip = ' title="Outcome: maybe-or-maybe-not"';

  test("R-UI-171 a filter chip's name cut by an ellipsis is found though its whole text is the tooltip; squeezed to its value it passes", async ({
    page,
  }) => {
    const name = await check(page, filterChip(tooltip), chipRow(96) + whole, true);
    expect(only(name, 'label-cut').map((f) => f.text), describe(name)).toEqual(['Outcome: maybe-or-maybe-not']);
    expect(only(name, 'clipped'), describe(name)).toEqual([]);
    // The stylesheet's squeezed chip: its name whole, its value cut, and nothing found.
    const value = await check(page, filterChip(tooltip), chipRow(150), true);
    expect(value, describe(value)).toEqual([]);
    const cuts = await page.evaluate(() =>
      ['.chip-label', '.chip-value'].map((s) => {
        const el = document.querySelector(s)!;
        return el.scrollWidth - el.clientWidth;
      }),
    );
    expect(cuts[0]).toBeLessThanOrEqual(0);
    expect(cuts[1]).toBeGreaterThan(1);
    // Where the row holds less than the name and the button, the name gives up room and is found; the button stays whole.
    const narrow = await check(page, filterChip(tooltip), chipRow(80), true);
    expect(only(narrow, 'label-cut').map((f) => f.what), describe(narrow)).toEqual([
      'li.chip-item.chip-squeezed > span.chip > span.chip-text > span.chip-label',
    ]);
  });

  // A button whose name is a value longer than its room: a version in its switch, cut at the button's end.
  const versionButton = (title: string): string =>
    '<button type="button" class="btn btn-default" style="inline-size: 120px">' +
    `<span style="min-inline-size: 0; overflow: hidden; text-overflow: ellipsis"${title}>2.0.0-rc.1+build.20261219</span>` +
    '<span class="material-icons">expand_more</span></button>';

  test("R-UI-171 a button's words cut by an ellipsis are found where no title and no tooltip offers their whole text", async ({ page }) => {
    const bare = await check(page, versionButton(''));
    expect(only(bare, 'label-cut').map((f) => f.detail), describe(bare)).toEqual([
      expect.stringMatching(/^the words of a button cut by an ellipsis \(\d+ px of them\), its whole text in no title and no tooltip$/),
    ]);
    const titled = await check(page, versionButton(' title="2.0.0-rc.1+build.20261219"'));
    expect(only(titled, 'label-cut'), describe(titled)).toEqual([]);
    // A tooltip offers it as the element's description (`quaderTooltip`, the CDK's hidden message).
    const described = await check(
      page,
      versionButton(' aria-describedby="tip"') + '<div class="visually-hidden" id="tip">2.0.0-rc.1+build.20261219</div>',
    );
    expect(only(described, 'label-cut'), describe(described)).toEqual([]);
  });

  // The shell around the page, with the app's stylesheet: the project switcher on top of the sidebar (outside its navigation, the
  // sidebar's `aside`) with a project's name longer than the sidebar's 15 rem and its panel open, a link whose name is longer than the
  // panel; in the top bar (`header`) a button whose label is cut and an option of the search's suggestions. Until 2026-12-19 the check
  // measured only `main` and the dialogs and took no link and no option for a control: the switcher's names stood cut, whole nowhere.
  const shell = (titled: boolean): string => {
    const title = (words: string): string => (titled ? ` title="${words}"` : '');
    const suggestion = 'release-candidates-for-the-customer-portal-frontend · web-frontend';
    const panelName = 'Customer portal release engineering and delivery operations';
    return (
      '<quader-root><header class="topbar"><div class="topbar-start"><div role="listbox" aria-label="Suggestions">' +
      '<div role="option" aria-selected="false" class="search-option"><span class="search-option-text" style="display: block; ' +
      `inline-size: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap"${title(suggestion)}>${suggestion}</span>` +
      '</div></div></div><span></span><div class="topbar-actions">' +
      '<button type="button" class="btn btn-default" style="inline-size: 64px"><span style="min-inline-size: 0; overflow: hidden; ' +
      'text-overflow: ellipsis">Documentation</span></button></div></header>' +
      '<div class="frame"><aside class="sidebar"><quader-project-switcher class="project-switcher">' +
      '<button type="button" class="switcher-button" aria-expanded="true">' +
      '<quader-project-mark style="display: inline-block; flex: none; inline-size: 32px; block-size: 32px"></quader-project-mark>' +
      '<span class="switcher-text"><span class="switcher-name" translate="no"' +
      `${title('Platform engineering and release tooling')}>Platform engineering and release tooling</span>` +
      '<span class="visually-hidden"> Switch project</span></span>' +
      '<span class="material-icons switcher-chevron" aria-hidden="true">unfold_more</span></button>' +
      '<div class="switcher-panel" id="project-switcher-panel"><ul class="switcher-list"><li><a class="switcher-item" href="#p">' +
      '<quader-project-mark style="display: inline-block; inline-size: 32px; block-size: 32px; grid-row: 1 / span 2"></quader-project-mark>' +
      `<span class="switcher-name" translate="no"${title(panelName)}>${panelName}</span>` +
      '<span class="switcher-key" translate="no">customer-portal</span></a></li></ul></div></quader-project-switcher>' +
      '<nav aria-label="Main navigation"><ul class="nav-list"><li><a class="nav-link" href="#r">' +
      '<span class="material-icons nav-icon" aria-hidden="true">inventory_2</span><span class="nav-label">Repositories</span></a></li></ul></nav>' +
      '</aside><div class="panel"><main class="content"><p>The page</p></main></div></div></quader-root>'
    );
  };
  const inShell = async (page: Page, titled: boolean): Promise<LayoutFinding[]> => {
    await page.setContent(
      `<!doctype html><html lang="en"><head><style>${shared()}</style><style>${fonts}</style></head><body>${shell(titled)}</body></html>`,
    );
    await page.evaluate(async () => {
      await document.fonts.load('16px "Material Icons"', 'unfold_more');
      await document.fonts.load('600 14px "Inter Variable"', 'a');
      await document.fonts.ready;
    });
    return page.evaluate(layoutFindings);
  };

  test("R-UI-171 a project's name cut in the sidebar's switcher and its panel, a label cut in the top bar and a cut suggestion are found outside the page's content", async ({
    page,
  }) => {
    const bare = await inShell(page, false);
    expect(
      only(bare, 'label-cut').map((f) => [f.what, f.text]),
      describe(bare),
    ).toEqual([
      ['div.topbar-start > div > div.search-option > span.search-option-text', 'release-candidates-for-the-customer-portal-frontend · web-frontend'],
      ['header.topbar > div.topbar-actions > button.btn.btn-default > span', 'Documentation'],
      [
        'quader-project-switcher.project-switcher > button.switcher-button > span.switcher-text > span.switcher-name',
        'Platform engineering and release tooling',
      ],
      ['ul.switcher-list > li > a.switcher-item > span.switcher-name', 'Customer portal release engineering and delivery operations'],
    ]);
    // The names as the shell and the search draw them: each one's whole text its title.
    const titled = await inShell(page, true);
    expect(only(titled, 'label-cut').map((f) => f.text), describe(titled)).toEqual(['Documentation']);
  });
});

test.describe("a technical token's name fits its column (R-UI-171)", () => {
  // A token's name of 63 characters in the first column of a list, with the app's stylesheet: the column declares its least width
  // (9.5 rem, as the token lists do) and the list is as wide as its room. The header of the actions is for assistive technology only, as
  // the data table builds it (`hideLabel`).
  const name = 'release-pipeline-production-eu-central-1-artifact-publisher-ci1';
  const list = (width: number, cls: 'fit-name' | 'ellipsis'): string => {
    const cell =
      cls === 'fit-name'
        ? `<span id="name" class="fit-name" translate="no" title="${name}">${name}</span>`
        : `<span id="name" class="ellipsis" translate="no" title="${name}">${name}</span>`;
    return (
      `<div class="quader-data-table" style="inline-size: ${width}px"><div class="table-frame"><div class="table-scroll">` +
      '<table class="data" style="inline-size: 100%"><thead><tr><th scope="col" style="min-inline-size: 9.5rem">Token</th>' +
      '<th scope="col">Last used</th><th scope="col"><span class="visually-hidden">Actions</span></th></tr></thead><tbody><tr>' +
      `<th scope="row">${cell}<code class="secondary" translate="no">qdr_tt_k3…</code></th>` +
      '<td>4 minutes ago</td><td class="actions"><button type="button" class="btn btn-tertiary">Rotate</button></td>' +
      '</tr></tbody></table></div></div></div>'
    );
  };
  const cut = (page: Page): Promise<number> =>
    page.evaluate(() => {
      const el = document.getElementById('name')!;
      return el.scrollWidth - el.clientWidth;
    });

  test('R-UI-171 a name of 63 characters stands whole where the column has the room; cut at 24 characters beside it, the check clipped finds it', async ({
    page,
  }) => {
    const whole = await check(page, list(1200, 'fit-name'), '', true);
    expect(whole, describe(whole)).toEqual([]);
    expect(await cut(page)).toBeLessThanOrEqual(1);
    const capped = await check(page, list(1200, 'ellipsis'), '', true);
    expect(only(capped, 'clipped'), describe(capped)).toHaveLength(1);
  });

  test('R-UI-171 where the column has no room the name is cut with an ellipsis at its edge and asks no more of the column than its declared width', async ({
    page,
  }) => {
    const narrow = await check(page, list(400, 'fit-name'), '', true);
    expect(narrow, describe(narrow)).toEqual([]);
    expect(await cut(page)).toBeGreaterThan(1);
    // The list is no wider than its room: the name did not widen the column past it.
    const over = await page.evaluate(() => {
      const region = document.querySelector('.table-scroll')!;
      return region.scrollWidth - region.clientWidth;
    });
    expect(over).toBeLessThanOrEqual(0);
  });

  // A token's row stacked at 390 px with the app's stylesheet: the name and the hint with the token's three actions, as the token lists put
  // them in German. Beside the actions the room was narrower than the hint (2026-12-10, "qdr_sat_" / "BfSE", in English too); since the
  // name keeps 10 rem of the head's line (Q-UI-2377) the actions stand under it, and that room is made here by taking the rule off.
  const squeezed = '.quader-data-table.stacked table.data tbody tr > th[scope="row"] { min-inline-size: 0 !important; }';
  const hintRow = (cls: string): string =>
    `<div class="quader-data-table stacked" style="inline-size: 390px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody><tr>
       <th scope="row" class="wrap-name"><span translate="no">laptop npm</span><code id="hint" translate="no" class="secondary ${cls}" title="qdr_sat_BfSE">qdr_sat_BfSE</code></th>
       <td class="actions"><button type="button" class="btn btn-tertiary">Zugriff prüfen</button><button type="button" class="btn btn-tertiary">Rotieren</button><button type="button" class="btn btn-tertiary">Widerrufen</button></td>
       <td data-label="Läuft ab">in 2 Monaten</td>
     </tr></tbody></table></div></div></div>`;
  const hintLines = (page: Page): Promise<number> =>
    page.evaluate(() => {
      const r = document.createRange();
      r.selectNodeContents(document.getElementById('hint')!);
      return new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size;
    });

  test("R-UI-171 a token's hint stands whole on its card's head; in a room narrower than it, it stays one line, cut with an ellipsis at its edge; as a value of running text it breaks", async ({
    page,
  }) => {
    const cutBy = (): Promise<number> =>
      page.evaluate(() => {
        const el = document.getElementById('hint')!;
        return el.scrollWidth - el.clientWidth;
      });
    const whole = await check(page, hintRow('token-hint'), '', true);
    expect(whole, describe(whole)).toEqual([]);
    expect(await hintLines(page)).toBe(1);
    expect(await cutBy()).toBeLessThanOrEqual(0);
    const found = await check(page, hintRow('token-hint'), squeezed, true);
    expect(found, describe(found)).toEqual([]);
    expect(await hintLines(page)).toBe(1);
    expect(await cutBy()).toBeGreaterThan(1);
    await check(page, hintRow(''), squeezed, true);
    expect(await hintLines(page)).toBeGreaterThan(1);
  });
});

test.describe('a hovered row is one unit (R-UI-174)', () => {
  // A list's row with the app's stylesheet, stacked at 390 px and as a table at 900 px; the pointer on its first field's value.
  const hoverRow = (stacked: boolean): string =>
    `<div class="quader-data-table${stacked ? ' stacked' : ''}" style="inline-size: ${stacked ? 390 : 900}px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody><tr id="row">
       <th scope="row"><a href="#">Docker Hub</a></th>
       <td id="field" data-label="Visibility">Internal</td>
       <td data-label="Size">8.6 MiB</td>
       <td class="actions"><a class="btn btn-tertiary" href="#">Details</a></td>
     </tr></tbody></table></div></div></div>`;
  const fills = (page: Page): Promise<{ row: string; cells: string[] }> =>
    page.evaluate(() => {
      const row = document.getElementById('row')!;
      return { row: getComputedStyle(row).backgroundColor, cells: [...row.children].map((c) => getComputedStyle(c).backgroundColor) };
    });

  test('R-UI-174 a hovered stacked row is filled as one block and its cells are clear; a hovered row of a table fills each cell', async ({ page }) => {
    await check(page, hoverRow(true), '', true);
    await page.hover('#field');
    const stacked = await fills(page);
    expect(stacked.row).not.toBe('rgba(0, 0, 0, 0)');
    expect(new Set(stacked.cells)).toEqual(new Set(['rgba(0, 0, 0, 0)']));
    await check(page, hoverRow(false), '', true);
    await page.hover('#field');
    const wide = await fills(page);
    expect(wide.row).toBe('rgba(0, 0, 0, 0)');
    expect(new Set(wide.cells)).toEqual(new Set([stacked.row]));
  });
});

test.describe('a stacked list stands as cards side by side (R-UI-174)', () => {
  // Four repositories of a project with the app's stylesheet, as the data table labels them, each followed by the row that opens under
  // it (closed, or the first one open); the second has a field more, so its card is the highest of its line.
  const cards = (width: number, open = false): string =>
    `<div class="quader-data-table stacked" style="inline-size: ${width}px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
     ${[1, 2, 3, 4]
       .map(
         (i) => `<tr class="card">
       <th scope="row"><a href="#" id="name-${i}">repository-${i}</a><span class="secondary">The packages of the web frontend</span></th>
       <td data-label="Format">npm</td>
       <td data-label="Size">8.6 MiB</td>
       ${i === 2 ? '<td data-label="Last published">3 days ago</td>' : ''}
       <td class="actions"><button type="button" class="btn btn-icon" aria-label="Actions"><span class="material-icons" aria-hidden="true">more_vert</span></button></td>
     </tr>
     <tr class="expansion"><td colspan="5"><div class="collapse-region${open && i === 1 ? ' open' : ''}"><div>The versions of repository-${i}</div></div></td></tr>`,
       )
       .join('')}
     </tbody></table></div></div></div>`;
  type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number };
  const boxes = (page: Page): Promise<{ cards: Box[]; expansions: (Box | null)[] }> =>
    page.evaluate(() => {
      const box = (e: Element): Box => {
        const r = e.getBoundingClientRect();
        return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height };
      };
      return {
        cards: [...document.querySelectorAll('tr.card')].map(box),
        expansions: [...document.querySelectorAll('tr.expansion')].map((e) => (getComputedStyle(e).display === 'none' ? null : box(e))),
      };
    });

  test('R-UI-174 a stacked list stands as cards side by side where two fit, in one column at 390 px; a closed expansion takes no place, an open one the line after its card', async ({
    page,
  }) => {
    const wide = await check(page, cards(800), '', true);
    expect(wide, describe(wide)).toEqual([]);
    const side = await boxes(page);
    // Two cards of 394 px to a line, 12 px apart, as high as the highest of their line.
    expect(side.cards.map((c) => Math.round(c.width))).toEqual([394, 394, 394, 394]);
    expect(side.cards[1]!.top).toBe(side.cards[0]!.top);
    expect(side.cards[1]!.left - side.cards[0]!.right).toBe(12);
    expect(side.cards[0]!.height).toBe(side.cards[1]!.height);
    expect(side.cards[2]!.top).toBeGreaterThanOrEqual(side.cards[0]!.bottom);
    expect(side.expansions).toEqual([null, null, null, null]);

    const narrow = await check(page, cards(358), '', true);
    expect(narrow, describe(narrow)).toEqual([]);
    const column = await boxes(page);
    expect(new Set(column.cards.map((c) => c.left))).toEqual(new Set([column.cards[0]!.left]));
    expect(column.cards.map((c) => Math.round(c.width))).toEqual([358, 358, 358, 358]);
    column.cards.slice(1).forEach((c, i) => expect(c.top).toBeGreaterThan(column.cards[i]!.bottom));

    const opened = await check(page, cards(800, true), '', true);
    expect(opened, describe(opened)).toEqual([]);
    const after = await boxes(page);
    const first = after.cards[0]!;
    const expansion = after.expansions[0]!;
    // The opened card ends its line; what it opened takes the whole line under it, and the next card follows that.
    expect(Math.round(expansion.width)).toBe(800);
    expect(expansion.top).toBeGreaterThanOrEqual(first.bottom);
    expect(after.cards[1]!.left).toBe(first.left);
    expect(after.cards[1]!.top).toBeGreaterThanOrEqual(expansion.bottom);
  });

  // A refused download of Signatures in German, as signature-refusals.ts builds it: a package's name and path that break only between
  // their letters, or a file's name of one line, and the row's one action a word button that keeps its line.
  const refusal = (width: number, action = 'Für dieses Repository freigeben', file = false): string =>
    `<div class="quader-data-table stacked" style="inline-size: ${width}px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
     <tr class="card">
       <th scope="row" class="wrap-name"><span class="icon-name-text">${
         file
           ? '<span id="refused-name" translate="no">tools/cli-1.2.0.tar.gz</span>'
           : '<span id="refused-name" translate="no">Acme.Logging.Abstractions 3.2.1</span><span class="secondary" translate="no">releases/customer-portal/Acme.Logging.Abstractions.3.2.1.nupkg</span>'
       }</span></th>
       <td data-label="Repository"><a href="#" translate="no">nuget-internal</a></td>
       <td data-label="Zuletzt">vor 3 Stunden</td>
       <td class="actions"><button type="button" class="btn btn-tertiary" id="refused-act">${action}</button></td>
     </tr>
     </tbody></table></div></div></div>`;
  // The name's cell, the button and its label's line (a 32 px control stands centred on a line of 16 px, so its box reaches 8 px past
  // the line on each side, in a card's head as beside a name: R-UI-175), and the head's line inside the card's padding.
  const head = (page: Page): Promise<{ name: Box; action: Box; label: Box; line: number }> =>
    page.evaluate(() => {
      const box = (r: DOMRect): Box => ({ left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height });
      const card = document.querySelector('tr.card')!;
      const s = getComputedStyle(card);
      const button = document.querySelector('#refused-act')!;
      const range = document.createRange();
      range.selectNodeContents(button);
      return {
        name: box(document.querySelector('tr.card > th')!.getBoundingClientRect()),
        action: box(button.getBoundingClientRect()),
        label: box(range.getBoundingClientRect()),
        line: card.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight),
      };
    });

  test("R-UI-174 a card's name keeps 10 rem of its head's line: an action that leaves it less stands on a line of its own under it; a shorter one and a menu beside it", async ({
    page,
  }) => {
    for (const width of [358, 800]) {
      for (const file of [false, true]) {
        const found = await check(page, refusal(width, undefined, file), '', true, 'de');
        expect(found, `${width} ${file}: ${describe(found)}`).toEqual([]);
        const at = await head(page);
        expect(at.name.width, `${width} ${file}`).toBeGreaterThanOrEqual(at.line - 1);
        // The button's whole box under the name, not only its label: beside the gap of 4 px its box reached 4 px into a file's name of
        // one line, and `row-offset` measured it as a control of the name's line 20 px under its middle.
        expect(at.action.top, `${width} ${file}`).toBeGreaterThanOrEqual(at.name.bottom);
        expect(at.action.right, `${width} ${file}`).toBeGreaterThan(at.name.left + at.line / 2);
      }
    }
    // Without the room under the name the file's button stands in its line, and `row-offset` finds it.
    const into = await check(page, refusal(358, undefined, true), '.quader-data-table.stacked table.data tbody tr > th[scope="row"] { margin-block-end: 0 !important; }', true, 'de');
    expect(only(into, 'row-offset').map((f) => f.detail)).toEqual([expect.stringMatching(/ px below that of "tools\/cli-1\.2\.0\.tar\.gz" of its row$/)]);
    // A shorter action (**Entfernen**, a member's) leaves the name more than 10 rem: it stays at the end of the name's first line.
    const short = await check(page, refusal(358, 'Entfernen'), '', true, 'de');
    expect(short, describe(short)).toEqual([]);
    const beside = await head(page);
    expect(beside.name.width).toBeGreaterThanOrEqual(160 - 1);
    expect(beside.label.bottom).toBeLessThanOrEqual(beside.name.top + 24);
    expect(beside.action.left).toBeGreaterThanOrEqual(beside.name.right);
    // A menu of one button keeps its place at the name's line's end.
    await check(page, cards(358), '', true);
    const menu = await page.evaluate(() => {
      const name = document.querySelector('#name-1')!.getBoundingClientRect();
      const button = document.querySelector('tr.card > td.actions > .btn')!.getBoundingClientRect();
      return { name: (name.top + name.bottom) / 2, button: (button.top + button.bottom) / 2 };
    });
    expect(Math.abs(menu.name - menu.button)).toBeLessThanOrEqual(1);
    // The guard can fail: with the name left only its own room, as before Q-UI-2377, the button takes the line beside a name of a
    // few letters.
    await check(page, refusal(358), '.quader-data-table.stacked table.data tbody tr > th[scope="row"] { min-inline-size: 0 !important; }', true, 'de');
    const squeezed = await head(page);
    expect(squeezed.label.top).toBeLessThan(squeezed.name.bottom);
    expect(squeezed.name.width).toBeLessThan(160);
  });

  // Two tokens of a list with a selection column, as the token list builds it: the box a native input or the shared component.
  const selectable = (box: 'input' | 'component'): string =>
    `<div class="quader-data-table stacked" style="inline-size: 358px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
     ${[1, 2]
       .map(
         (i) => `<tr class="card">
       <td class="sel">${
         box === 'input'
           ? `<input type="checkbox" id="box-${i}" aria-label="Select token-${i}">`
           : `<quader-checkbox style="display: block"><label class="check-row"><input type="checkbox" id="box-${i}" aria-label="Select token-${i}"><span></span></label></quader-checkbox>`
       }</td>
       <th scope="row" class="wrap-name"><span id="name-${i}">token-${i}</span><code translate="no" class="secondary token-hint">qdr_pat_Bf${i}</code></th>
       <td data-label="Scope">All repository permissions of the owner</td>
       <td data-label="Expires">in 4 weeks</td>
     </tr>`,
       )
       .join('')}
     </tbody></table></div></div></div>`;

  test("R-UI-174 a card's check box stands before its name on the card's head, a native box and the shared component alike; one on a line under the name is found", async ({
    page,
  }) => {
    for (const box of ['input', 'component'] as const) {
      const found = await check(page, selectable(box), '', true);
      expect(found, `${box}: ${describe(found)}`).toEqual([]);
      const at = await middles(page, '#box-1', '#name-1', 'tr.card');
      expect(Math.abs(at.box - at.text), box).toBeLessThanOrEqual(1);
      const apart = await page.evaluate(
        () => document.querySelector('#name-1')!.getBoundingClientRect().left - document.querySelector('#box-1')!.getBoundingClientRect().right,
      );
      expect(apart, box).toBeGreaterThan(0);
    }
    // The cell as a field of its own, as the rule left the shared component before 2026-12-17.
    const under = await check(page, selectable('component'), '.quader-data-table.stacked table.data tbody tr > td.sel { order: 2 !important; flex: 1 1 100% !important; }', true);
    expect(only(under, 'stacked-place').map((f) => f.detail)).toEqual([expect.stringMatching(/^the row's check box stands \d+ px below/)]);
  });

  test('R-UI-174 a card is one unit for the pointer and for the keyboard: its fill and frame, its cells clear', async ({ page, browserName }) => {
    await check(page, cards(800), '', true);
    const look = (): Promise<{ fill: string; frame: string; cells: string[]; plain: string }> =>
      page.evaluate(() => {
        const [card, other] = document.querySelectorAll('tr.card');
        const style = getComputedStyle(card!);
        return {
          fill: style.backgroundColor,
          frame: style.borderTopColor,
          cells: [...card!.children].map((c) => getComputedStyle(c).backgroundColor),
          plain: getComputedStyle(other!).borderTopColor,
        };
      });
    await page.hover('tr.card td[data-label="Size"]');
    const hovered = await look();
    expect(hovered.fill).not.toBe('rgba(0, 0, 0, 0)');
    expect(hovered.frame).not.toBe(hovered.plain);
    expect(new Set(hovered.cells)).toEqual(new Set(['rgba(0, 0, 0, 0)']));
    await page.mouse.move(0, 0);
    // Into the first card by the keyboard, so the focus is visible: WebKit on macOS moves to a link or a button by Option-Tab.
    await page.keyboard.press(browserName === 'webkit' ? 'Alt+Tab' : 'Tab');
    expect(await page.evaluate(() => document.activeElement?.closest('tr') === document.querySelector('tr.card'))).toBe(true);
    const focused = await look();
    expect(focused).toEqual(hovered);
  });
});

test.describe('a compact card: the facts on one line, the actions in its corner (R-UI-292)', () => {
  // Three repositories of a project as the data table labels a list whose visibility, class and size are facts: the format's icon, the
  // key, a description (the second card none, the third a long one), the three facts, and Set up client and the menu as icon buttons.
  const description = ['The packages of the web frontend.', '', 'Release candidates of the customer portal before they are promoted; the release pipeline removes candidates older than four weeks.'];
  const cards = (width: number): string =>
    `<div class="quader-data-table stacked fact-cards" style="inline-size: ${width}px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
     ${[0, 1, 2]
       .map(
         (i) => `<tr class="card">
       <th scope="row"><span class="icon-name"><quader-format-mark style="display: block; inline-size: 32px; block-size: 32px"></quader-format-mark><span class="icon-name-text"><a href="#" class="key">repository-${i}</a>${
         description[i] ? `<quader-row-description class="secondary"><span class="text">${description[i]}</span></quader-row-description>` : ''
       }</span></span></th>
       <td class="level" data-fact>Private</td>
       <td class="class-cell" data-fact><span class="class-name"><span class="material-icons" aria-hidden="true">dns</span>Local</span></td>
       <td class="num" data-fact>384.5 MiB</td>
       <td class="actions"><a href="#" class="btn btn-tertiary btn-icon" aria-label="Set up client for repository-${i}"><span class="material-icons" aria-hidden="true">terminal</span></a><button type="button" class="btn btn-tertiary btn-icon" aria-label="Actions for repository-${i}"><span class="material-icons" aria-hidden="true">more_vert</span></button></td>
     </tr>`,
       )
       .join('')}
     </tbody></table></div></div></div>`;
  type Box = { left: number; right: number; top: number; bottom: number; height: number };
  type Card = { card: Box; key: Box; mark: Box; text: Box | null; facts: Box[]; labels: string[]; actions: Box; buttons: Box[] };
  const measure = (page: Page): Promise<Card[]> =>
    page.evaluate(() => {
      const box = (e: Element): Box => {
        const r = e.getBoundingClientRect();
        return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, height: r.height };
      };
      return [...document.querySelectorAll('tr.card')].map((tr) => {
        const text = tr.querySelector('quader-row-description');
        return {
          card: box(tr),
          key: box(tr.querySelector('a.key')!),
          mark: box(tr.querySelector('quader-format-mark')!),
          text: text ? box(text) : null,
          facts: [...tr.querySelectorAll('td[data-fact]')].map(box),
          labels: [...tr.querySelectorAll('td[data-fact]')].map((c) => getComputedStyle(c, '::before').content),
          actions: box(tr.querySelector('td.actions')!),
          buttons: [...tr.querySelectorAll('td.actions .btn')].map(box),
        };
      });
    });

  test('R-UI-292 a compact card holds its facts on one line without their names under the name, and its buttons in its top end corner, the description under them across the card', async ({
    page,
  }) => {
    const wide = await check(page, cards(800), '', true);
    expect(wide, describe(wide)).toEqual([]);
    const [first, bare, long] = await measure(page);
    for (const c of [first!, bare!, long!]) {
      // The facts: one line, side by side, no column's name before them, starting where the key starts.
      const middles = c.facts.map((f) => (f.top + f.bottom) / 2);
      expect(Math.max(...middles) - Math.min(...middles)).toBeLessThanOrEqual(1);
      c.facts.slice(1).forEach((f, i) => expect(f.left).toBeGreaterThan(c.facts[i]!.right));
      expect(new Set(c.labels)).toEqual(new Set(['none']));
      expect(Math.abs(c.facts[0]!.left - c.key.left)).toBeLessThanOrEqual(1);
      // The buttons: 32 px, in the card's corner, 4 px inside its frame, on the middle of the key's line; the key ends before them.
      expect(c.buttons.map((b) => Math.round(b.height))).toEqual([32, 32]);
      expect(Math.round(c.card.right - c.actions.right)).toBe(5);
      expect(Math.round(c.actions.top - c.card.top)).toBe(5);
      expect(Math.abs((c.buttons[0]!.top + c.buttons[0]!.bottom) / 2 - (c.key.top + c.key.bottom) / 2)).toBeLessThanOrEqual(1);
      expect(c.key.right).toBeLessThanOrEqual(c.actions.left);
    }
    // The description starts under the buttons; a long one reaches under them to the card's end, less its 12 px.
    for (const c of [first!, long!]) expect(c.text!.top).toBeGreaterThanOrEqual(c.actions.bottom - 1);
    expect(Math.round(long!.card.right - long!.text!.right)).toBe(13);
    // One card a line (a list of 645 px, buttons of 32 px), each as high as its own content: a description of one line 94 px (its line
    // under the buttons, the icon, the line of facts of 24 px, the card's room), a name and its facts alone 86 px, the long description
    // cut at two lines 110 px: the draft's 72 to 113 px, against 165 px of the card with fields of 2026-12-17.
    await check(page, cards(645), '', true);
    expect((await measure(page)).map((c) => Math.round(c.card.height))).toEqual([94, 86, 110]);

    // On a phone's card the buttons are 40 px, still on the key's middle and in the corner.
    const narrow = await check(page, cards(358), '', true);
    expect(narrow, describe(narrow)).toEqual([]);
    const [phone] = await measure(page);
    expect(phone!.buttons.map((b) => Math.round(b.height))).toEqual([40, 40]);
    expect(Math.abs((phone!.buttons[0]!.top + phone!.buttons[0]!.bottom) / 2 - (phone!.key.top + phone!.key.bottom) / 2)).toBeLessThanOrEqual(1);
    expect(phone!.text!.top).toBeGreaterThanOrEqual(phone!.actions.bottom - 1);
  });

  test('R-UI-292 a compact card without an action gives its name the whole line, and puts its facts on one line before its named fields wherever their columns stand', async ({
    page,
  }) => {
    // A project of the projects list: its mark and name, its description a line without a name, its level, two named counts, and its
    // size, the last column, a fact again; no action cell. A second card offers one action that its row may lack (a search hit).
    const card = (actions: string) => `<tr class="card">
       <th scope="row"><span class="icon-name"><span class="mark" style="display: block; inline-size: 32px; block-size: 32px"></span><span class="icon-name-text"><a href="#" class="name">Customer portal release engineering and delivery</a></span></span></th>
       <td>Release pipelines, signing keys and the delivery automation.</td>
       <td class="level" data-fact>Internal</td>
       <td class="num" data-label="Repositories">2</td>
       <td class="num" data-label="Members">0</td>
       <td class="num" data-fact>62.4 GiB</td>${actions}
     </tr>`;
    const found = await check(
      page,
      `<div class="quader-data-table stacked fact-cards" style="inline-size: 358px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
       ${card('')}${card('<td class="actions"></td>')}
       </tbody></table></div></div></div>`,
      '',
      true,
    );
    expect(found, describe(found)).toEqual([]);
    const cards = await page.evaluate(() =>
      [...document.querySelectorAll('tr.card')].map((tr) => {
        const box = (e: Element) => e.getBoundingClientRect();
        const facts = [...tr.querySelectorAll('td[data-fact]')].map(box);
        const named = [...tr.querySelectorAll('td[data-label]')].map(box);
        const th = tr.querySelector('th')!;
        return {
          pad: parseFloat(getComputedStyle(th).paddingInlineEnd),
          factsTop: facts.map((f) => Math.round(f.top)),
          factsBottom: Math.max(...facts.map((f) => f.bottom)),
          namedTop: Math.min(...named.map((n) => n.top)),
          description: box(tr.querySelector('td:not([data-fact]):not([data-label]):not(.actions)')!).bottom,
        };
      }),
    );
    for (const c of cards) {
      // No room kept for buttons the card has none of: the cells' 8 px alone.
      expect(c.pad).toBe(8);
      // The level and the size on one line, under the description and above the counts.
      expect(new Set(c.factsTop).size).toBe(1);
      expect(c.factsTop[0]!).toBeGreaterThanOrEqual(Math.floor(c.description));
      expect(c.namedTop).toBeGreaterThanOrEqual(Math.floor(c.factsBottom));
    }
  });
});

test.describe("a page header's actions stand on the middle of the heading's first line (R-UI-175)", () => {
  // The page header as page-header.ts renders it, with its own styles read from the component: the heading, its sentence and the page's
  // one action, as the projects list has them. Below about 880 px of window the heading's line (its size at a line of 1.25) is lower
  // than a button of 32 px; at 600 px the heading is 24 px on a line of 30 px.
  const headerCss = (): string =>
    /styles: `([\s\S]*?)`,/.exec(readFileSync(join(web, 'src', 'app', 'shared', 'ui', 'page-header.ts'), 'utf8'))![1]!;
  const header =
    '<quader-page-header><header class="page-header-row"><div class="page-header-main"><div class="page-header-title"><h1>Projects</h1></div>' +
    '<p class="page-header-description">Find a project and explore the repositories and packages it holds.</p></div>' +
    '<div class="page-header-actions"><button type="button" class="btn btn-confirm">New project</button></div></header></quader-page-header>';

  test('R-UI-175 a box that grew from the line\'s top to the button puts the button below the line\'s middle at 600 px, and is found', async ({ page, browserName }) => {
    // 1.5 px in Chromium, the renders' engine; Firefox and WebKit measure the same box within the check's 1 px.
    test.skip(browserName !== 'chromium', 'the defect measures within the tolerance in this engine');
    await page.setViewportSize({ width: 600, height: 800 });
    const grown = headerCss() + ' quader-page-header .page-header-actions { min-block-size: calc(var(--quader-heading-1) * 1.25); margin-block-start: 0; }';
    const found = await check(page, header, grown, true);
    expect(only(found, 'off-line'), describe(found)).toHaveLength(1);
  });

  test('R-UI-175 the header as the app styles it keeps the button on the middle of the heading\'s line, where the line is lower than the button and where it is higher', async ({
    page,
  }) => {
    for (const width of [600, 800, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      const found = await check(page, header, headerCss(), true);
      expect(found, `${width} px: ${describe(found)}`).toEqual([]);
    }
  });
});

test("R-UI-173 a stage's reason that names a key by a long address without a break ends inside its box", async ({ page }) => {
  // The reason of the stage Signature for an upstream key that has expired (stages.ts), its user ID 60 characters without a break.
  const css = /styles: `([\s\S]*?)`,/.exec(readFileSync(join(web, 'src', 'app', 'shared', 'ui', 'stages.ts'), 'utf8'))![1]!;
  const user = `${'releng'.repeat(6)}@packages.example.com`.padStart(60, 'x');
  const stage = `<div style="inline-size: 320px"><quader-stages><ol class="stages"><li class="stage state-failed"><span class="material-icons icon">cancel</span><div class="body">
      <p class="line"><span class="title">Signature</span></p><p class="reason">This key has expired: <span>${user}</span>.</p></div></li></ol></quader-stages></div>`;
  await check(page, stage, css.replace(':host', 'quader-stages'), true);
  const past = await page.evaluate(() => {
    const words = document.createRange();
    words.selectNodeContents(document.querySelector('.reason')!);
    return Math.max(...Array.from(words.getClientRects()).map((r) => r.right)) - document.querySelector('quader-stages')!.getBoundingClientRect().right;
  });
  expect(past).toBeLessThanOrEqual(0.5);
});

test.describe("a Bastion card's acts stay inside the card (R-UI-240)", () => {
  // The head as bastion-card.ts renders it while a soft disable drains, its widest: three acts, in German. The component's own styles.
  const cardCss = (): string =>
    /styles: `([\s\S]*?)`,/.exec(readFileSync(join(web, 'src', 'app', 'features', 'bastions', 'bastion-card.ts'), 'utf8'))![1]!;
  const head = `<div style="container: content / inline-size"><section class="card"><div class="head"><div class="title">
      <h2><button class="fold" type="button"><span class="material-icons chevron" aria-hidden="true">chevron_right</span><span>dmz-leipzig</span></button></h2></div>
      <div class="row-actions"><button class="btn btn-confirm" type="button">Aktivieren</button><button class="btn btn-default" type="button">Hart deaktivieren …</button><button
        class="btn btn-tertiary" type="button">Löschen</button></div></div></section></div>`;
  /** How far the acts reach past the head's end, and on how many lines they stand. */
  const acts = (page: Page): Promise<{ past: number; lines: number }> =>
    page.evaluate(() => {
      const end = document.querySelector('.head')!.getBoundingClientRect().right;
      const boxes = Array.from(document.querySelectorAll('.row-actions .btn')).map((b) => b.getBoundingClientRect());
      return { past: Math.ceil(Math.max(...boxes.map((b) => b.right)) - end - 0.5) || 0, lines: new Set(boxes.map((b) => Math.round(b.top))).size };
    });

  test('R-UI-240 three acts wrap inside the card at 390 px and stand on one line on a wide one; at their content\'s width they reach past it', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await check(page, head, cardCss(), true, 'de');
    const narrow = await acts(page);
    expect(narrow.past).toBeLessThanOrEqual(0);
    expect(narrow.lines).toBe(2);
    await check(page, head, `${cardCss()} @container content (max-width: 40rem) { .head .row-actions { flex: none; } }`, true, 'de');
    expect((await acts(page)).past).toBeGreaterThan(0);
    await page.setViewportSize({ width: 1024, height: 800 });
    await check(page, head, cardCss(), true, 'de');
    expect(await acts(page)).toEqual({ past: 0, lines: 1 });
  });
});

test.describe('a button joined to a field (R-UI-175)', () => {
  test('R-UI-175 a joined button that the line rule gave margins of -8 px is 48 px beside a field of 32 and is found', async ({
    page,
  }) => {
    const [html, css] = joinedField('margin-block: -8px;');
    const found = await check(page, html, css);
    const joined = only(found, 'joined');
    expect(joined, describe(found)).toHaveLength(1);
    expect(joined[0]!.detail).toContain('48 px high');
    expect(joined[0]!.detail).toContain('its field 32 px');
  });

  test('R-UI-175 a joined button without margins is as high as its field and passes', async ({
    page,
  }) => {
    const [html, css] = joinedField('margin-block: 0;');
    expect(only(await check(page, html, css), 'joined')).toHaveLength(0);
  });
});

test.describe("the owner's row: a control beside a name in a table (R-UI-175)", () => {
  test('R-UI-175 the button 8 px below the line of the name is found, as the owner measured it', async ({
    page,
  }) => {
    const [html, css] = ownerRow('');
    const found = await check(page, html, css);
    const m = await middles(page, '.name-cell > button', '#name', '#row');
    // As measured in the running UI: the row 65 px high, the button's middle at 32 px, the name's at 24 px.
    expect(Math.round(m.row)).toBe(65);
    expect(Math.round(m.box)).toBe(32);
    expect(Math.round(m.text)).toBe(24);
    const off = only(found, 'off-line');
    expect(off, describe(found)).toHaveLength(1);
    expect(off[0]!.what).toContain('button.btn.btn-tertiary');
    // The name's glyphs stand half a pixel above its line's middle (the font's ascent and descent rounded to whole pixels).
    expect(off[0]!.detail).toMatch(/ 8\.[05] px below/);
  });

  test("R-UI-175 the button centred on the name's line by its margins passes, and the row is as high as its text", async ({
    page,
  }) => {
    const [html, css] = ownerRow('.name-cell > .btn { margin-block: calc((1lh - 32px) / 2); }');
    const found = await check(page, html, css);
    expect(found, describe(found)).toEqual([]);
    const m = await middles(page, '.name-cell > button', '#name', '#row');
    expect(Math.round(m.row)).toBe(49);
  });
});

// ---- Tables ---------------------------------------------------------------------------------------------------------------------

test.describe("a table's row (R-UI-176)", () => {
  const row = (actionCss: string): [string, string] => [
    `<table class="data"><tbody><tr>
       <th scope="row"><a href="#">acme-agent</a></th><td>Debian</td>
       <td class="actions"><button type="button" class="btn btn-icon" aria-haspopup="menu" aria-label="Actions for acme-agent"><span class="material-icons">more_vert</span></button></td>
     </tr></tbody></table>`,
    actionCss,
  ];

  test("R-UI-176 a menu in an action cell at the cell's top is 8 px below the row's line", async ({
    page,
  }) => {
    const found = await check(page, ...row(''));
    const off = only(found, 'row-offset');
    expect(off, describe(found)).toHaveLength(1);
    expect(off[0]!.detail).toMatch(/Actions for acme-agent.* 8\.[05] px below/);
  });

  test('R-UI-176 the menu centred on the line by its margins passes', async ({ page }) => {
    const found = await check(
      page,
      ...row('td.actions > .btn { margin-block: calc((1rem - 32px) / 2); vertical-align: top; }'),
    );
    expect(found, describe(found)).toEqual([]);
  });

  test('R-UI-176 a cell whose text stands 2 px lower than the name is found', async ({ page }) => {
    const found = await check(
      page,
      `<table class="data"><tbody><tr><th scope="row">acme-agent</th><td class="low">Debian</td></tr></tbody></table>`,
      'table.data td.low { padding-block-start: 18px; }',
    );
    expect(only(found, 'row-offset'), describe(found)).toHaveLength(1);
  });

  test("R-UI-176 a badge on the line's top with margins passes beside texts of another size; on vertical-align: middle it is 1.7 px low", async ({
    page,
  }) => {
    const badge = (align: string): [string, string] => [
      `<table class="data"><tbody><tr><th scope="row">acme-agent</th><td><span class="badge">disabled</span></td><td><small>12 px</small></td></tr></tbody></table>`,
      `tbody td .badge { margin-block: calc((1rem - 20px) / 2); vertical-align: ${align}; } small { font-size: 12px; }`,
    ];
    const ok = await check(page, ...badge('top'));
    expect(ok, describe(ok)).toEqual([]);
    // The middle of `vertical-align: middle` is the middle of the lower-case letters, not of the line (Q-UI-720).
    const low = only(await check(page, ...badge('middle')), 'row-offset');
    expect(low).toHaveLength(1);
    expect(low[0]!.detail).toMatch(/1\.\d px below/);
  });

  // A version's delivery and cache on the tab Upstream (Q-CUR-157): the state's badge, and the rule that decided it (a secondary line)
  // or the link to the version's page (a line of the cell's own text) under it. The badge is the cell's first line; the check had
  // measured the line under it and found the cell 16 px low.
  for (const under of [
    '<span class="secondary">Rule: this version</span>',
    '<a href="#" class="line">Open the version</a>',
  ]) {
    test(`R-UI-172 a badge with ${under.startsWith('<a') ? 'a link' : 'a secondary line'} under it is the cell's first line: on the row's line it passes, 4 px low it is found`, async ({
      page,
    }) => {
      const cell = (badgeCss: string): [string, string] => [
        `<table class="data"><tbody><tr><th scope="row">4.98.1<span class="secondary">5 days ago</span></th>
           <td><span class="badge">Allowed</span>${under}</td><td>Not stored</td></tr></tbody></table>`,
        `tbody td .badge { margin-block: calc((1rem - 20px) / 2); vertical-align: top; ${badgeCss} } .secondary { display: block; font-size: 12px; } .line { display: block; }`,
      ];
      const ok = await check(page, ...cell(''));
      expect(ok, describe(ok)).toEqual([]);
      const low = only(await check(page, ...cell('margin-block-start: 2px;')), 'row-offset');
      expect(low, describe(low)).toHaveLength(1);
      expect(low[0]!.detail).toMatch(/the middle of ".*Allowed.*" is 4\.\d px below/);
    });
  }

  // A version's delivery on the tab Upstream (Q-CUR-201): the switch beside the state's badge on one line, the rule under them. The
  // switch (24 px) stands on the middle of the line by its margins, as quader-switch places itself.
  test('R-UI-163 R-UI-172 a switch beside its badge on one line passes', async ({ page }) => {
    const cell = (switchCss: string): [string, string] => [
      `<table class="data"><tbody><tr><th scope="row">4.98.1<span class="secondary">5 days ago</span></th>
         <td><span class="state-line"><button type="button" role="switch" aria-checked="true" aria-label="Deliver acme 4.98.1" class="switch"></button><span class="badge">Allowed</span></span><span class="secondary">Rule: this version</span></td>
         <td><span class="state-line"><span class="muted">Not stored</span><button type="button" class="btn btn-tertiary on-line">Download</button></span></td></tr></tbody></table>`,
      `.state-line { display: inline-flex; align-items: flex-start; gap: 8px; }
       .switch { inline-size: 2.5rem; block-size: 1.5rem; padding: 0; border: 0; border-radius: 12px; ${switchCss} }
       tbody td .badge { margin-block: calc((1rem - 20px) / 2); } .secondary { display: block; font-size: 12px; }
       .on-line { margin-block: calc((1rem - 32px) / 2); }`,
    ];
    const ok = await check(page, ...cell('margin-block: calc((1rem - 1.5rem) / 2);'));
    expect(ok, describe(ok)).toEqual([]);
  });

  test("R-UI-176 a stacked row: the menu on the name's line passes, the menu at the block's top is found", async ({
    page,
  }) => {
    const stacked = (menuCss: string): [string, string] => [
      `<table class="data" style="display:block"><tbody style="display:block"><tr style="display:flex;flex-wrap:wrap;align-items:center">
         <th scope="row" style="flex:1 1 0;align-self:flex-start;display:block"><a href="#">acme-agent</a></th>
         <td class="actions" style="display:block;align-self:flex-start"><button type="button" class="btn btn-icon" aria-haspopup="menu" aria-label="Actions"><span class="material-icons">more_vert</span></button></td>
         <td style="display:block;flex-basis:100%">Format Debian</td>
       </tr></tbody></table>`,
      menuCss,
    ];
    expect(only(await check(page, ...stacked('')), 'row-offset')).toHaveLength(1);
    const ok = await check(
      page,
      ...stacked(
        'td.actions > .btn { margin-block: calc((1rem - 32px) / 2); vertical-align: top; }',
      ),
    );
    expect(ok, describe(ok)).toEqual([]);
  });

  // An ended token's row at 1440 px before Q-UI-762: "Ended" with its time and "Expired" under it, centred against "Limit" and
  // "Last used", stood a line above them.
  const facts = (
    align: string,
    ended = '<quader-time-ago>3 days ago</quader-time-ago><br /><span class="warn">Expired</span>',
  ): [string, string] => [
    `<div class="quader-data-table stacked" style="inline-size:420px"><table class="data" style="display:block;inline-size:auto"><tbody style="display:block">
       <tr style="display:flex;flex-wrap:wrap;align-items:${align};gap:4px 20px">
         <th scope="row" style="flex:1 1 0;align-self:flex-start;display:block">nightly-mirror</th>
         <td data-label="Limit" style="display:block;order:2">Default (Technical)</td>
         <td data-label="Ended" style="display:block;order:2">${ended}</td>
         <td data-label="Last used" style="display:block;order:2">4 days ago</td>
       </tr></tbody></table></div>`,
    `table.data tbody td[data-label]::before { content: attr(data-label) ' '; color: #666; }
     table.data tbody tr::before { content: ''; order: 1; flex-basis: 100%; block-size: 0; }`,
  ];

  // These blocks put their fields side by side, the form of Q-UI-681 before Q-UI-1050: `stacked-place` names that form (its own
  // fixtures below), and the checks of a field's name and value are measured here apart from it.
  const sideBySide = (f: LayoutFinding): boolean => f.check !== 'stacked-place';

  test('R-UI-174 a stacked row: names of one line on one line pass, a value of two lines centred against its neighbours is found', async ({
    page,
  }) => {
    const centred = await check(page, ...facts('center'));
    expect(only(centred, 'stacked-offset'), describe(centred)).toHaveLength(1);
    const ok = (await check(page, ...facts('baseline'))).filter(sideBySide);
    expect(ok, describe(ok)).toEqual([]);
  });

  // T-25's repositories at 390 px (2026-11-23), side by side as Q-UI-681 had them: "Format" beside "Project" in the first block and
  // beside "Class" in the second, as the values' widths fell.
  const twoBlocks = (fieldCss: string): [string, string] => [
    `<div class="quader-data-table stacked" style="inline-size:358px"><table class="data" style="display:block;inline-size:auto"><tbody style="display:block">
       <tr style="display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 20px">
         <th scope="row" style="flex:1 1 0;display:block">assets</th>
         <td data-label="Project" style="display:block;order:2">Web frontend</td>
         <td data-label="Format" style="display:block;order:2">Generic</td>
         <td data-label="Class" style="display:block;order:2">Local</td>
       </tr>
       <tr style="display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 20px">
         <th scope="row" style="flex:1 1 0;display:block">images</th>
         <td data-label="Project" style="display:block;order:2">Customer portal release engineering</td>
         <td data-label="Format" style="display:block;order:2">OCI (Docker)</td>
         <td data-label="Class" style="display:block;order:2">Local</td>
       </tr></tbody></table></div>`,
    `table.data tbody td[data-label]::before { content: attr(data-label) ' '; color: #666; }
     table.data tbody tr::before { content: ''; order: 1; flex-basis: 100%; block-size: 0; }
     ${fieldCss}`,
  ];

  test('R-UI-174 a stacked list whose fields stand side by side, each at another place in each block, is found', async ({
    page,
  }) => {
    const found = await check(page, ...twoBlocks(''));
    expect(only(found, 'stacked-place').length, describe(found)).toBeGreaterThan(0);
  });

  test('R-UI-174 the same blocks with a field a line, names in one column and values in the next, pass', async ({
    page,
  }) => {
    const grid = `table.data tbody tr > td { flex: 1 1 100% !important; display: table !important; table-layout: fixed; inline-size: 100%; }
      table.data tbody td[data-label]::before { content: attr(data-label); display: table-cell; box-sizing: border-box; inline-size: 80px; padding-inline-end: 16px; }`;
    const found = await check(page, ...twoBlocks(grid));
    expect(found, describe(found)).toEqual([]);
  });

  test("R-UI-174 a stacked row: a value under its column's name is found", async ({ page }) => {
    const meter =
      '<div style="display:flex;flex-direction:column"><span><span style="display:inline-block;inline-size:64px;block-size:6px;background:#888"></span> 22%</span><span class="badge">Close to the limit</span></div>';
    const apart = await check(page, ...facts('baseline', meter));
    expect(only(apart, 'label-apart'), describe(apart)).toHaveLength(1);
    // The admin area's CI issuers at 1024 px: one audience of six letters in a block of its own under "Audiences".
    const audience = await check(page, ...facts('baseline', '<div>quader</div>'));
    expect(only(audience, 'label-apart'), describe(audience)).toHaveLength(1);
  });

  test('R-UI-174 a stacked row: a value whose first piece is wider than the room beside its name may start under it', async ({
    page,
  }) => {
    // A media type that does not break, and a link that is a box of its own (a repository's long key in the search results).
    const word = (
      await check(
        page,
        ...facts('baseline', '<span>application/vnd.oci.image.manifest.v1+json</span>'),
      )
    ).filter((f) => f.check === 'label-apart');
    expect(word, describe(word)).toEqual([]);
    const link = (
      await check(
        page,
        ...facts(
          'baseline',
          '<a href="#" style="display:inline-block">release-candidates-for-the-customer-portal-frontend</a>',
        ),
      )
    ).filter((f) => f.check === 'label-apart');
    expect(link, describe(link)).toEqual([]);
  });

  test("R-UI-176 a document's table is not measured", async ({ page }) => {
    const found = await check(
      page,
      `<div class="readme"><table class="data"><tbody><tr><th>a</th><td class="low">b</td></tr></tbody></table></div>`,
      'table.data td.low { padding-block-start: 30px; }',
    );
    expect(found, describe(found)).toEqual([]);
  });
});

// ---- Rows of boxes and running text ------------------------------------------------------------------------------------------

test.describe('a control or an icon beside its text (R-UI-170, R-UI-175)', () => {
  test('R-UI-175 a control whose text is the sibling of its parent is paired with it (two levels away)', async ({
    page,
  }) => {
    const found = await check(
      page,
      `<div class="row"><span class="wrap"><button type="button" class="btn">Copy</button></span><span class="text">The address of the repository</span></div>`,
      '.row { display: flex; align-items: flex-start; gap: 8px; }',
    );
    expect(only(found, 'off-line'), describe(found)).toHaveLength(1);
  });

  test('R-UI-175 a control at the end of a grid row is not paired with a text a cell away (a top bar), but with one next to it', async ({
    page,
  }) => {
    const bar = (middle: string): [string, string] => [
      `<header class="bar"><a href="#" class="name"><span>Bastion</span><span>by Quader</span></a>${middle}<div><button type="button" class="btn">Theme</button></div></header>`,
      '.bar { display: grid; grid-template-columns: max-content 1fr max-content; align-items: center; block-size: 48px; } .name { display: flex; flex-direction: column; line-height: 20px; }',
    ];
    const apart = await check(page, ...bar('<span></span>'));
    expect(
      apart.filter((f) => /^(off-line|icon-apart)$/.test(f.check)),
      describe(apart),
    ).toEqual([]);
    const next = await check(
      page,
      `<div class="r"><span class="name"><span>Bastion</span><span>by Quader</span></span><button type="button" class="btn">Theme</button></div>`,
      '.r { display: grid; grid-template-columns: max-content max-content; align-items: center; } .name { display: flex; flex-direction: column; line-height: 20px; }',
    );
    expect(only(next, 'off-line'), describe(next)).toHaveLength(1);
  });

  test('R-UI-175 a check box beside a label of two lines: on the first line passes, centred on both is found', async ({
    page,
  }) => {
    const box = (align: string): [string, string] => [
      `<label class="check-row" style="inline-size:200px"><input type="checkbox" /><span>Public issuer: any workload may ask for a token</span></label>`,
      `.check-row { display: flex; align-items: ${align}; gap: 8px; } .check-row > input { flex: none; }`,
    ];
    const ok = await check(page, ...box('flex-start'));
    expect(ok, describe(ok)).toEqual([]);
    // Centred on a label of three lines it shares no height with the first line: icon-apart rather than off-line.
    const centred = await check(page, ...box('center'));
    expect(
      centred.filter((f) => /^(off-line|icon-apart)$/.test(f.check)),
      describe(centred),
    ).toHaveLength(1);
  });

  test('R-UI-175 a button wrapped under a name cut to its first lines is not paired with the lines nobody sees; beside them it is', async ({
    page,
  }) => {
    const row = (wrap: string): [string, string] => [
      `<div class="r"><div class="name">${'ledger'.repeat(60)}</div><button type="button" class="btn">Set up client</button></div>`,
      `.r { display: flex; flex-wrap: ${wrap}; align-items: center; inline-size: 300px; gap: 8px; line-height: 20px; }
       .name { display: -webkit-box; flex: 1 1 ${wrap === 'wrap' ? '300px' : '0'}; min-inline-size: 0; overflow: hidden; overflow-wrap: anywhere; -webkit-box-orient: vertical; -webkit-line-clamp: 3; }`,
    ];
    const under = await check(page, ...row('wrap'));
    expect(
      under.filter((f) => /^(off-line|icon-apart)$/.test(f.check)),
      describe(under),
    ).toEqual([]);
    // Centred on the three lines beside it, the button stands on neither their first nor their last.
    const beside = await check(page, ...row('nowrap'));
    expect(
      beside.filter((f) => /^(off-line|icon-apart)$/.test(f.check)),
      describe(beside),
    ).toHaveLength(1);
  });

  test('R-UI-170 an icon on its own line above its key is icon-apart (W-3)', async ({ page }) => {
    const found = await check(
      page,
      `<div style="inline-size:120px"><span class="material-icons" style="font-size:20px">lock</span> customerportalreleasedelivery</div>`,
    );
    expect(only(found, 'icon-apart'), describe(found)).toHaveLength(1);
  });

  test("R-UI-175 an icon in running text: on vertical-align: middle it is 1.7 px low, on the line's top with margins it passes", async ({
    page,
  }) => {
    const icon = (style: string): string =>
      `<p>Signed in as <span class="material-icons" style="font-size:18px;${style}">person</span> priya</p>`;
    const low = only(await check(page, icon('vertical-align:middle')), 'off-line');
    expect(low).toHaveLength(1);
    expect(low[0]!.detail).toMatch(/1\.\d px below/);
    const ok = await check(page, icon('vertical-align:top;margin-block:calc((21px - 18px) / 2)'));
    expect(ok, describe(ok)).toEqual([]);
  });

  test("R-UI-175 a line that starts with a value in the monospace face is measured on its own face's text, whatever the system's monospace face measures", async ({
    page,
  }) => {
    // The monospace face is the system's (Q-UI-1211): Menlo on macOS, another on the Linux runners of CI. Their glyphs sit on the
    // line's baseline as Inter's do, but their content areas stand differently around it, by each face's ascent and descent: the
    // explanation's row stood within the tolerance on macOS and 1.5 px off in CI (Q-UI-722). The face below is Inter with about Liberation
    // Mono's ascent and descent (0.8335 and 0.3003 of the em), so the fixture measures the same on every system: 2 px off on the
    // value's box. The row is the explanation's step (web/src/app/features/permissions/explanation.ts).
    const mono = `@font-face { font-family: 'Fixture Mono'; src: url(${dataUrl('@fontsource-variable/inter/files/inter-latin-wght-normal.woff2')}) format('woff2');
      ascent-override: 83.35%; descent-override: 30.03%; line-gap-override: 0%; }`;
    const step = (icon: string, line: string): [string, string] => [
      `<div class="row"><span class="material-icons step-icon"${icon}>check</span><div class="step-text"><p class="line">${line}</p></div></div>`,
      `${mono} .row { display: flex; align-items: flex-start; gap: 8px; } .step-icon { flex: none; font-size: 20px; } p { margin: 0; }
       code { font-family: 'Fixture Mono'; } code[translate='no'] { display: inline-block; }`,
    ];
    const value = '<code translate="no">deploy</code> is granted by one source:';
    const ok = await check(page, ...step('', value));
    expect(ok, describe(ok)).toEqual([]);
    // The same row with the icon 4 px low is found: the line is still measured, on the text in the row's face.
    const low = await check(page, ...step(' style="margin-block-start:4px"', value));
    expect(only(low, 'off-line'), describe(low)).toHaveLength(1);
    // A line in the monospace face alone has no other text to stand on: its own box is the line, and the icon off it is found.
    const alone = await check(page, ...step(' style="margin-block-start:4px"', '<code translate="no">deploy</code>'));
    expect(only(alone, 'off-line'), describe(alone)).toHaveLength(1);
  });

  test('R-UI-175 a picture of two lines (a 32 px avatar beside a name and its user name) is centred on both lines', async ({
    page,
  }) => {
    const person = (align: string): [string, string] => [
      `<div class="person"><quader-avatar></quader-avatar><span><strong>Priya Patel</strong><span style="display:block">@priya</span></span></div>`,
      `.person { display: flex; align-items: ${align}; gap: 8px; line-height: 1.25rem; }`,
    ];
    const ok = await check(page, ...person('center'));
    expect(ok, describe(ok)).toEqual([]);
    const top = await check(page, ...person('flex-start'));
    expect(only(top, 'off-line'), describe(top)).toHaveLength(1);
    // Beside a name of one line the avatar is no picture of two lines: centred on that line or found.
    const one = await check(
      page,
      `<div class="person"><quader-avatar></quader-avatar><strong>Priya Patel</strong></div>`,
      '.person { display: flex; align-items: flex-start; gap: 8px; }',
    );
    expect(only(one, 'off-line'), describe(one)).toHaveLength(1);
  });

  test('R-UI-175 a button is never a picture: a 32 px button centred on a name and its description is found', async ({
    page,
  }) => {
    const found = await check(
      page,
      `<div class="r"><button type="button" class="btn btn-icon" aria-label="Open"><span class="material-icons">expand_more</span></button><span><a href="#">portal/web</a><span style="display:block">The web image</span></span></div>`,
      '.r { display: flex; align-items: center; gap: 4px; line-height: 1rem; }',
    );
    expect(only(found, 'off-line'), describe(found)).toHaveLength(1);
  });

  test('R-UI-175 the mark after a link of two lines may stand on its last line, centred on it', async ({
    page,
  }) => {
    const link = (css: string): [string, string] => [
      `<span class="external-link" style="inline-size:150px"><a href="#">https://github.com/guided-traffic/quader-images</a><span class="material-icons" style="font-size:18px">open_in_new</span></span>`,
      `.external-link { display: inline-flex; gap: 4px; } .external-link > a { min-inline-size: 0; overflow-wrap: anywhere; } ${css}`,
    ];
    const ok = await check(
      page,
      ...link(
        '.external-link { align-items: flex-end; } .external-link > .material-icons { margin-block-end: calc((21px - 18px) / 2); }',
      ),
    );
    expect(ok, describe(ok)).toEqual([]);
    // On the last baseline the glyph's box stands on the baseline: 3.5 px above the line's middle.
    const high = await check(page, ...link('.external-link { align-items: last baseline; }'));
    expect(only(high, 'off-line'), describe(high)).toHaveLength(1);
  });

  test('R-UI-175 the exceptions: a control above its text, a field under its label, a multi-line control beside a label', async ({
    page,
  }) => {
    const found = await check(
      page,
      `<div class="empty"><span class="material-icons" style="font-size:48px">inventory_2</span><p>There is no package yet.</p></div>
       <div class="field"><label for="k">Key</label><input id="k" class="text-input" /></div>
       <div class="tile"><span class="material-icons">deployed_code</span><div>npm</div></div>
       <div class="side"><label for="d">Description</label><textarea id="d" rows="4"></textarea></div>`,
      `.empty { display: flex; flex-direction: column; align-items: center; }
       .field label { display: block; } .text-input { display: block; min-block-size: 32px; box-sizing: border-box; }
       .tile .material-icons { display: block; }
       .side { display: flex; align-items: flex-start; gap: 8px; }`,
    );
    expect(found, describe(found)).toEqual([]);
  });

  test('R-UI-175 a wrapping toolbar moves a control to its next line without a finding; an icon moved away from its text is found', async ({
    page,
  }) => {
    const toolbar = await check(
      page,
      `<div class="bar"><span>Showing 20 of 40 packages in this repository</span><button type="button" class="btn">Load more</button></div>`,
      '.bar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; inline-size: 300px; }',
    );
    expect(toolbar, describe(toolbar)).toEqual([]);
    const status = await check(
      page,
      `<div class="bar"><span class="material-icons" style="font-size:16px">check_circle</span><span>Succeeded after a very long run of the job</span></div>`,
      '.bar { display: flex; flex-wrap: wrap; gap: 8px; inline-size: 200px; } .bar > span:last-child { flex: 0 0 200px; }',
    );
    expect(only(status, 'icon-apart'), describe(status)).toHaveLength(1);
  });

  test('R-UI-175 a badge with its own word may wrap to a line of its own; an icon may not', async ({
    page,
  }) => {
    const badge = await check(
      page,
      `<p style="inline-size:120px;line-height:1rem">in 2 hours <span class="badge">Expires soon</span></p>`,
    );
    expect(badge, describe(badge)).toEqual([]);
    const icon = await check(
      page,
      `<p style="inline-size:72px">in 2 hours <span class="material-icons" style="font-size:18px">schedule</span></p>`,
    );
    expect(only(icon, 'icon-apart'), describe(icon)).toHaveLength(1);
  });

  test('R-UI-175 a control beside a framed box (a code block) stands on the box and is not measured against its text', async ({
    page,
  }) => {
    const found = await check(
      page,
      `<div class="command"><pre class="code-block">npm config set registry https://localhost:4200/api/npm/web-frontend/npm/</pre><quader-copy-button><button type="button" class="btn btn-icon" aria-label="Copy"><span class="material-icons">content_copy</span></button></quader-copy-button></div>`,
      '.command { display: flex; align-items: flex-start; gap: 8px; } .code-block { margin: 0; padding: 12px; border: 1px solid #ccc; }',
    );
    expect(found, describe(found)).toEqual([]);
  });

  test("R-UI-175 a card's figure (a 32 px shield beside a text of four lines) is centred on the whole text", async ({
    page,
  }) => {
    const card = (align: string): [string, string] => [
      `<div class="card"><quader-grade-shield></quader-grade-shield><div class="body"><p>Grade E · 13 Critical</p><p>More than 5 Critical</p><p>13 · 16 · 0</p><p>Checked 2 hours ago</p></div></div>`,
      `.card { display: grid; grid-template-columns: auto minmax(0, 1fr); column-gap: 12px; align-items: ${align}; } quader-grade-shield { display: block; inline-size: 32px; block-size: 32px; background: #888; } p { margin: 0; }`,
    ];
    const ok = await check(page, ...card('center'));
    expect(ok, describe(ok)).toEqual([]);
    const off = await check(page, ...card('end'));
    expect(
      off.filter((f) => /^(off-line|icon-apart)$/.test(f.check)),
      describe(off),
    ).toHaveLength(1);
  });

  test('R-UI-175 a column of controls between two lists is a toolbar of its own, not paired with a text further away', async ({
    page,
  }) => {
    const found = await check(
      page,
      `<div class="lists"><section><h3>Available repositories</h3><ul class="box"><li>npm-vendor</li></ul></section>
       <div class="buttons"><button type="button" class="btn">Add</button><button type="button" class="btn">Remove</button><button type="button" class="btn">Move up</button><button type="button" class="btn">Move down</button><button type="button" class="btn">Move to top</button></div>
       <section><h3>Members in resolution order</h3><ul class="box"><li>npm-internal</li></ul><p>Alt with the arrow keys moves the selected member.</p></section></div>`,
      '.lists { display: grid; grid-template-columns: 1fr auto 1fr; gap: 16px; } .buttons { display: flex; flex-direction: column; gap: 8px; } .box { border: 1px solid #ccc; min-block-size: 100px; margin: 0; } h3 { margin: 0; }',
    );
    expect(found, describe(found)).toEqual([]);
  });

  test('R-UI-175 hidden and collapsed content is not measured', async ({ page }) => {
    const found = await check(
      page,
      `<div style="visibility:hidden"><div class="r"><button type="button" class="btn">Open</button><span>name</span></div></div>
       <div style="display:none"><div class="r"><button type="button" class="btn">Open</button><span>name</span></div></div>
       <div class="r"><span class="visually-hidden">Grade E</span><button type="button" class="btn" style="margin-block:calc((21px - 32px) / 2)">Open</button></div>`,
      '.r { display: flex; align-items: flex-start; }',
    );
    expect(found, describe(found)).toEqual([]);
  });
});

// ---- The tolerance (Q-UI-722) ----------------------------------------------------------------------------------------------------

test("R-UI-175 a unit centred by the line rule is within 1 px of its text's middle at every text size and line the app uses", async ({
  page,
}) => {
  // Every text size and line height of the tokens, every unit height; the unit centred as R-UI-175 asks (margins of half the
  // difference). What remains is the rounding of the font's ascent and descent to whole pixels and of the boxes to 1/64 px.
  const sizes = [12, 13, 14, 16];
  const lineHeights = ['1rem', '1.25rem', '1.5'];
  const heights = [16, 20, 24, 28, 32];
  let html = '';
  for (const s of sizes) {
    for (const l of lineHeights) {
      for (const h of heights) {
        html += `<div class="r" style="font-size:${s}px;line-height:${l}"><span class="u" style="block-size:${h}px;margin-block:calc((1lh - ${h}px) / 2)"></span><span class="t">Repository ${s} ${l} ${h}</span></div>`;
      }
    }
  }
  await check(
    page,
    html,
    '.r { display: flex; align-items: flex-start; gap: 8px; margin-block: 8px; } .u { flex: none; inline-size: 16px; background: #888; }',
  );
  const offs = await page.evaluate(() =>
    Array.from(document.querySelectorAll('.r')).map((r) => {
      const u = r.querySelector('.u')!.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(r.querySelector('.t')!.firstChild!);
      const t = range.getClientRects()[0]!;
      return Math.abs((u.top + u.bottom) / 2 - (t.top + t.bottom) / 2);
    }),
  );
  const worst = Math.max(...offs);
  console.log(
    `Q-UI-722: ${offs.length} centred units, the largest distance of middles ${worst.toFixed(3)} px`,
  );
  expect(worst).toBeLessThanOrEqual(1);
});

test('R-UI-175 an offset of 1.5 px is found, one of 0.5 px is not', async ({ page }) => {
  const at = (shift: number): string =>
    `<div class="r"><span class="material-icons" style="font-size:16px;margin-block:calc((1lh - 16px) / 2);position:relative;top:${shift}px">lock</span><span>platform</span></div>`;
  const css =
    '.r { display: flex; align-items: flex-start; gap: 8px; line-height: 1rem; } .r .material-icons { line-height: 1rem; }';
  expect(only(await check(page, at(1.5), css), 'off-line')).toHaveLength(1);
  const ok = await check(page, at(0.5), css);
  expect(ok, describe(ok)).toEqual([]);
});

// ---- The shared patterns with the app's own stylesheet (R-UI-176, Q-UI-725) -------------------------------------------------------

/**
 * The patterns of the style guide that put a control or an icon beside a text, built from the global classes only and rendered with
 * web/src/styles compiled: each must stand on its line. A change of a shared rule that breaks the line fails here, without the stack
 * and before a render run. A component's own styles are not in the global stylesheet; its rows are the renders' to measure.
 */
const patterns: readonly { readonly name: string; readonly html: string }[] = [
  {
    name: "a list's row: the button that opens it beside the name, a badge, a status, a copy button after a hash, the row's menu",
    html: `<div class="quader-data-table"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody><tr>
      <th scope="row"><div style="display:flex;align-items:flex-start;gap:4px"><button type="button" class="btn btn-tertiary btn-icon on-line" aria-label="Show the versions of guidedtraffic/kubectl"><span class="material-icons">expand_more</span></button><span><a href="#">guidedtraffic/kubectl</a></span></div></th>
      <td><span class="badge">disabled</span></td>
      <td><span class="ok"><span class="material-icons">check_circle</span>Active</span></td>
      <td><code class="ellipsis">sha256:25e8c833</code><quader-copy-button><button type="button" class="btn btn-icon" aria-label="Copy the digest"><span class="material-icons">content_copy</span></button></quader-copy-button></td>
      <td class="actions"><button type="button" class="btn btn-icon btn-tertiary" aria-haspopup="menu" aria-label="Actions for guidedtraffic/kubectl"><span class="material-icons">more_vert</span></button></td>
    </tr></tbody></table></div></div></div>`,
  },
  {
    name: 'a table of a settings page (a raw `table.data`): a status and a Remove button beside a name',
    html: `<table class="data"><tbody><tr><th scope="row">acme.platform</th><td><span class="ok"><span class="material-icons">check_circle</span> Completed</span></td><td><button type="button" class="btn btn-tertiary">Remove</button></td></tr></tbody></table>`,
  },
  {
    name: "an icon of a line of text: in a paragraph, in a notice, before a visibility level's name",
    html: `<p><span class="material-icons inline">lock</span>Only an administrator of the installation can switch the mirror on.</p>
      <p class="banner-warning"><span class="material-icons inline" aria-hidden="true">info</span><span>You may use this repository but not read or change its settings.</span></p>
      <p class="subject"><quader-visibility-icon><span class="material-icons inline" role="img" aria-label="Private">lock</span></quader-visibility-icon> web-frontend/npm</p>`,
  },
  {
    name: 'a badge in a heading and in running text',
    html: `<h1>Members <span class="badge heading-count">2</span></h1><p>Expires <span class="badge warn">in 2 hours</span> unless rotated.</p>`,
  },
  {
    name: 'a check box beside its label of two lines',
    html: `<label class="check-row" style="inline-size:220px"><input type="checkbox" /><span>Public issuer: any workload may ask for a token</span></label>`,
  },
  {
    name: "a link to another site with its mark on the link's last line",
    html: `<span class="external-link" style="inline-size:180px"><a href="#">https://github.com/guided-traffic/quader-images</a><span class="material-icons" aria-hidden="true">open_in_new</span></span>`,
  },
  {
    name: "a project's mark beside a name of one line, and the medium mark beside a name and its key",
    html: `<p><quader-project-mark class="quader-project-mark" data-letter="P"></quader-project-mark> Platform engineering</p>
      <div style="display:grid;grid-template-columns:auto minmax(0,1fr);column-gap:12px"><quader-project-mark class="quader-project-mark medium" data-letter="P" style="grid-row:1 / span 2;align-self:center"></quader-project-mark><span>Platform engineering</span><span style="grid-column:2;font-size:0.75rem;line-height:1rem">platform</span></div>`,
  },
  {
    // The built-in project's mark holds the icon font's arrow where another holds its letter (Q-UI-837): the same box on the line.
    name: "the built-in project upstream's mark, its arrow, beside a name of one line and beside a name and its key",
    html: `<p><quader-project-mark class="quader-project-mark upstream"></quader-project-mark> Upstream</p>
      <div style="display:grid;grid-template-columns:auto minmax(0,1fr);column-gap:12px"><quader-project-mark class="quader-project-mark medium upstream" style="grid-row:1 / span 2;align-self:center"></quader-project-mark><span>Upstream <span class="badge">Built-in</span></span><span style="grid-column:2;font-size:0.75rem;line-height:1rem">upstream</span></div>`,
  },
];

/** A row's leading mark in the name cell of a list (R-UI-020): a 32 px box as the format's icon draws it, `style` on the mark. */
const leadingMark = (style: string, description: boolean): string =>
  `<span class="icon-name"><quader-format-mark class="quader-format-mark" style="display:inline-flex;${style}"><span role="img" aria-label="npm" style="display:block;inline-size:32px;block-size:32px;background:#888"></span></quader-format-mark><span class="icon-name-text"><a href="#">npm-internal</a>${description ? '<span class="secondary">Packages built by the web team.</span>' : ''}</span></span>`;

test.describe('the mark that leads a row (R-UI-020, R-UI-102)', () => {
  test('R-UI-020 the format icon and the project mark stand flush with the top of the name, beside one line and beside two', async ({
    page,
  }) => {
    for (const description of [false, true]) {
      const found = await check(page, leadingMark('', description), '', true);
      expect(found, describe(found)).toEqual([]);
    }
    const project = await check(
      page,
      `<span class="icon-name"><quader-project-mark class="quader-project-mark medium" data-letter="P"></quader-project-mark><span class="icon-name-text"><a href="#">Platform engineering</a><span class="secondary">platform</span></span></span>`,
      '',
      true,
    );
    expect(project, describe(project)).toEqual([]);
  });

  test('R-UI-020 a leading mark below the top of its name is found, beside one line and beside two', async ({ page }) => {
    for (const description of [false, true]) {
      const found = await check(page, leadingMark('margin-block-start:6px', description), '', true);
      expect(only(found, 'off-line'), describe(found)).toHaveLength(1);
    }
  });
});

test.describe("the shared patterns with the app's stylesheet (R-UI-176)", () => {
  for (const p of patterns) {
    test(`R-UI-176 ${p.name}`, async ({ page }) => {
      const found = await check(page, p.html, '', true);
      expect(found, describe(found)).toEqual([]);
    });
  }

  // A stacked row with the app's stylesheet (Q-UI-762, Q-UI-763): an ended token's time of two lines beside its neighbours, and a
  // meter in `td.meter-cell` (the meter's own styles, usage-meter.ts, inline) with its state under the bar. The table is stacked by
  // hand, so the check that its columns would fit is left out.
  const stackedFacts = `<div class="quader-data-table stacked" style="inline-size:390px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>nightly-mirror</span></th>
        <td data-label="Limit"><button type="button" class="link">Default (Technical)</button><span class="secondary">Not used in 24 h</span></td>
        <td data-label="Ended">3 days ago<br /><span class="warn"><span class="material-icons" aria-hidden="true">history</span> Expired</span></td>
        <td data-label="Last used">4 days ago</td>
        <td class="meter-cell" data-label="Now"><span style="display:flex;flex-direction:column;gap:2px"><span style="display:flex;align-items:flex-start;gap:8px"><span style="flex:1 1 4rem;max-inline-size:8rem;block-size:6px;margin-block:calc((var(--quader-line) - 6px) / 2);background:#888"></span><span>22%</span></span><span class="badge warn" style="align-self:flex-start"><span class="material-icons" aria-hidden="true">warning</span>Close to the limit</span></span></td>
        <td class="actions"><button type="button" class="btn btn-tertiary">Issue new secret</button></td>
      </tr></tbody></table></div></div></div>`;
  // A Debian version's Details in German (2026-11-24): beside the term "Suites und Komponenten" the maintainer's address had 164 px at 390 px
  // and broke inside itself. With the app's stylesheet the terms stand above their values below 36 rem of content (Q-UI-1077) and
  // beside them above it.
  const debianFacts = (px: number): string =>
    `<div style="container: content / inline-size; inline-size: ${px}px"><dl class="facts">
       <dt>Suites und Komponenten</dt><dd>stable/main</dd>
       <dt>Maintainer</dt><dd>Platform engineering &lt;platform@example.invalid&gt;</dd>
     </dl></div>`;
  test('R-UI-171 a fact list below 36 rem of content puts each term above its value, and its long value does not break inside itself', async ({
    page,
  }) => {
    const narrow = await check(page, debianFacts(326), '', true);
    expect(only(narrow, 'broken'), describe(narrow)).toEqual([]);
    const tops = (): Promise<number[]> =>
      page.evaluate(() =>
        ['dt', 'dd'].map((t) =>
          Math.round(document.querySelector(`dl.facts > ${t}`)!.getBoundingClientRect().top),
        ),
      );
    const [dt, dd] = await tops();
    expect(dd).toBeGreaterThan(dt!);
    await check(page, debianFacts(700), '', true);
    const [wideDt, wideDd] = await tops();
    expect(wideDd).toBe(wideDt);
  });

  // A list's head as the data table builds it, at its least width (Q-UI-1666): a sortable header, a plain one, and **Malware-Scan** with
  // its help sign marked `wrap-label`, its last word and the sign joined (Q-UI-2583). The same header unmarked is a header in two lines.
  const help =
    '<quader-help class="quader-help"><button type="button" class="help-sign" aria-label="Über die Spalte Malware-Scan"><span class="material-icons" aria-hidden="true">info</span></button></quader-help>';
  const head = (wrap: boolean): string =>
    `<div class="quader-data-table"><div class="table-frame"><div class="table-scroll"><table class="data" style="inline-size:0"><thead><tr>
       <th scope="col" aria-sort="ascending"><span class="th-inner"><button type="button" class="th-sort"><span>Paket</span><span class="material-icons th-arrow sorted" aria-hidden="true">arrow_upward</span></button></span></th>
       <th scope="col"><span class="th-inner"><span>Neueste</span></span></th>
       ${
         wrap
           ? `<th scope="col" class="wrap-label"><span class="th-inner"><span class="th-label"><span>Malware-Scan</span><span class="th-join"><span class="th-wj" aria-hidden="true"></span>${help}</span></span></span></th>`
           : `<th scope="col" style="white-space:normal"><span class="th-inner"><span>Malware-Scan</span>${help}</span></th>`
       }
     </tr></thead><tbody><tr><th scope="row">acme</th><td>1.0</td><td>Geprüft</td></tr></tbody></table></div></div></div>`;
  test('R-UI-171 a header that may wrap breaks after its hyphen with the sign after its last word, its least width the longest word; one that may not is found', async ({
    page,
  }) => {
    const found = await check(page, head(true), '', true, 'de');
    expect(found, describe(found)).toEqual([]);
    const cell = await page.evaluate(() => {
      const th = document.querySelector('th.wrap-label')!;
      const text = th.querySelector('.th-label > span')!.firstChild!;
      const range = document.createRange();
      range.setStart(text, 0);
      range.setEnd(text, 'Malware-'.length);
      const first = range.getBoundingClientRect();
      range.setStart(text, 'Malware-'.length);
      range.setEnd(text, 'Malware-Scan'.length);
      const last = range.getBoundingClientRect();
      const sign = th.querySelector('.help-sign')!.getBoundingClientRect();
      return {
        width: th.getBoundingClientRect().width,
        word: first.width,
        sign: (sign.top + sign.bottom) / 2,
        last: (last.top + last.bottom) / 2,
        first: (first.top + first.bottom) / 2,
      };
    });
    // Two lines, the sign on the second beside "Scan", and the column as wide as "Malware-" with the cell's padding (32 px).
    expect(cell.last).toBeGreaterThan(cell.first + 8);
    expect(Math.abs(cell.sign - cell.last)).toBeLessThanOrEqual(1);
    expect(cell.width).toBeLessThanOrEqual(cell.word + 32 + 1);
    const unmarked = await check(page, head(false), '', true, 'de');
    expect(
      only(unmarked, 'broken').map((f) => f.detail),
      describe(unmarked),
    ).toEqual([expect.stringContaining('a header in 2 lines')]);
  });

  // A list's head as the data table builds it, at its least width (Q-UI-1666): sortable headers wrap inside their buttons, the last word
  // and the arrow joined (Q-UI-2583), the help sign beside the arrow; "Downloaded total" has a first line longer than its last. `marked` false is
  // the head before: the same buttons in two lines without `wrap-label`; `centred` puts the head on the middle of each cell.
  const sortHelp = (about: string): string =>
    `<quader-help class="quader-help"><button type="button" class="help-sign" aria-label="About the column ${about}"><span class="material-icons" aria-hidden="true">info</span></button></quader-help>`;
  const sortable = (lead: string, last: string, help: boolean, marked: boolean): string =>
    `<th scope="col" aria-sort="none"${marked ? ' class="wrap-label"' : ' style="white-space:normal"'}><span class="th-inner"><button type="button" class="th-sort">` +
    `<span class="th-text">${lead}${last}<span class="th-join"><span class="th-wj" aria-hidden="true"></span><span class="material-icons th-arrow" aria-hidden="true">unfold_more</span></span></span>` +
    `</button>${help ? sortHelp(`${lead}${last}`) : ''}</span></th>`;
  const sortHead = (marked: boolean): string =>
    `<div class="quader-data-table"><div class="table-frame"><div class="table-scroll"><table class="data" style="inline-size:0"><thead><tr>
       ${sortable('', 'Version', false, marked)}
       <th scope="col"><span class="th-inner"><span>Latest</span></span></th>
       ${sortable('Last ', 'download', true, marked)}
       ${sortable('Downloaded ', 'total', true, marked)}
     </tr></thead><tbody><tr><th scope="row">1.0.0</th><td>yes</td><td>now</td><td>3</td></tr></tbody></table></div></div></div>`;
  test('R-UI-171 R-UI-176 a sortable header wraps inside its button, the head on its first line and the sign beside the arrow; unmarked or centred it is found', async ({
    page,
  }) => {
    const found = await check(page, sortHead(true), '', true);
    expect(found, describe(found)).toEqual([]);
    const heads = await page.evaluate(() =>
      Array.from(document.querySelectorAll('th.wrap-label .th-inner:has(quader-help)'), (inner) => {
        const mid = (r: DOMRect): number => (r.top + r.bottom) / 2;
        const button = inner.querySelector('.th-sort')!.getBoundingClientRect();
        const arrow = inner.querySelector('.th-arrow')!.getBoundingClientRect();
        const sign = inner.querySelector('.help-sign')!.getBoundingClientRect();
        const cell = inner.closest('th')!;
        const style = getComputedStyle(cell);
        const range = document.createRange();
        // The text's first line.
        range.selectNodeContents(inner.querySelector('.th-text')!.firstChild!);
        const first = range.getClientRects()[0]!;
        return {
          lines: Math.round(button.height / 16),
          firstLonger: first.width > arrow.right - button.left,
          gap: sign.left - arrow.right,
          off: mid(sign) - mid(arrow),
          lastLine: mid(arrow) - mid(first),
          inside: sign.right <= cell.getBoundingClientRect().right - parseFloat(style.paddingRight) + 0.5,
        };
      }),
    );
    // Both in two lines; the sign 8 px after the arrow (the button's padding and the header's gap), on the arrow's middle, in the cell,
    // also where the first line is longer than the last.
    expect(heads.map((h) => h.lines)).toEqual([2, 2]);
    expect(heads.map((h) => h.firstLonger)).toEqual([false, true]);
    for (const h of heads) {
      expect(Math.abs(h.gap - 8), JSON.stringify(h)).toBeLessThanOrEqual(0.5);
      expect(Math.abs(h.off), JSON.stringify(h)).toBeLessThanOrEqual(0.5);
      expect(h.lastLine, JSON.stringify(h)).toBeGreaterThan(8);
      expect(h.inside, JSON.stringify(h)).toBe(true);
    }
    const unmarked = await check(page, sortHead(false), '', true);
    expect(
      only(unmarked, 'broken').map((f) => f.detail),
      describe(unmarked),
    ).toEqual(expect.arrayContaining([expect.stringContaining('a button in 2 lines'), expect.stringContaining('a header in 2 lines')]));
    const centred = await check(page, sortHead(true), '.quader-data-table table.data thead tr > th { vertical-align: middle !important; }', true);
    expect(only(centred, 'row-offset').length, describe(centred)).toBeGreaterThan(0);
  });

  // A column of figures with a sortable header, as the usage's lists build it (Q-UI-1666): "From the cache" wraps over its figures at the
  // table's least width. Its label is no number; the figure under it is, and stays on one line.
  const figuresHead = (marked: boolean, figure: string, value = '3.3 TB'): string =>
    `<div class="quader-data-table"><div class="table-frame"><div class="table-scroll"><table class="data" style="inline-size:0"><thead><tr>
       <th scope="col"><span class="th-inner"><span>Caller</span></span></th>
       <th scope="col" class="num${marked ? ' wrap-label' : ''}" aria-sort="none"${marked ? '' : ' style="white-space:normal"'}><span class="th-inner"><button type="button" class="th-sort"><span class="th-text">From the cache<span class="th-join"><span class="th-wj" aria-hidden="true"></span><span class="material-icons th-arrow" aria-hidden="true">unfold_more</span></span></span></button></span></th>
     </tr></thead><tbody><tr><th scope="row">release</th><td class="num"${figure}>${value}</td></tr></tbody></table></div></div></div>`;
  test('R-UI-171 a right-aligned sortable header wraps over its figures and passes; the same header unmarked and a figure in two lines are found', async ({
    page,
  }) => {
    const found = await check(page, figuresHead(true, ''), '', true);
    expect(found, describe(found)).toEqual([]);
    const lines = await page.evaluate(() => Math.round(document.querySelector('thead th.num .th-sort')!.getBoundingClientRect().height / 16));
    expect(lines).toBe(2);
    const unmarked = await check(page, figuresHead(false, ''), '', true);
    // A header that may not wrap is still found, once, as a header (a finding names an element once).
    expect(only(unmarked, 'broken').map((f) => f.detail), describe(unmarked)).toEqual(
      expect.arrayContaining([expect.stringMatching(/^a header in \d lines/)]),
    );
    const figure = await check(page, figuresHead(true, ' style="white-space:normal"', '1,967,211 requests'), '', true);
    expect(only(figure, 'broken').map((f) => f.detail), describe(figure)).toEqual([expect.stringContaining('a number in 2 lines')]);
  });

  test("R-UI-174 a stacked row's facts with the app's stylesheet: names on one line, the meter on its name's line", async ({
    page,
  }) => {
    const found = await check(page, stackedFacts, '', true);
    expect(found, describe(found)).toEqual([]);
  });

  // The package page's "who may publish" at 390 px (2026-12-10): a policy's name of two lines in **Through**. A list's link is a box of
  // its own (`listed-link`, inline-block), whose baseline is its last line's: "Through" stood beside the name's second line. With the
  // app's stylesheet the link stands on the line's top, so the name starts on its column's name's line.
  const throughPolicy = `<quader-root><div class="content"><div class="quader-data-table stacked" style="inline-size:390px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>Noor Haddad</span></th>
        <td class="sources" data-label="Through" style="overflow-wrap:break-word"><a href="#" translate="no">Policy release-pipeline-readers-of-the-customer-portal</a><br /><span>Role Developer</span></td>
        <td data-label="May publish">Yes</td>
      </tr></tbody></table></div></div></div></div></quader-root>`;
  test("R-UI-174 a stacked row's link of two lines starts on its column's name's line; on its last line's baseline it is found", async ({
    page,
  }) => {
    const found = await check(page, throughPolicy, '', true);
    expect(found, describe(found)).toEqual([]);
    const lastLine = await check(page, throughPolicy, 'td[data-label] a { vertical-align: baseline !important; }', true);
    expect(only(lastLine, 'label-apart'), describe(lastLine)).toHaveLength(1);
  });

  // A download's row of the audit log (R-OPS-055) at the table's least width: the unit's longest piece, "screenupload" of
  // acme.platform.screenupload, counts in its column's least width and stands whole, so the table keeps it or stacks (Q-UI-1655). With
  // the component's `anywhere` on every piece the column took 6 rem and the word stood as "screenuploa" / "d" (1,024 px, filters open).
  // The piece's style is break-parts.ts's and the cell's audit-log.scss's, inline; the rule under test is the shared stylesheet's.
  test("R-UI-171 a download's unit in the audit log's target counts its longest piece in the table's least width", async ({
    page,
  }) => {
    const piece = `.piece { display: inline-block; max-inline-size: 100%; overflow-wrap: anywhere; }
      th.target .name-cell { display: flex; align-items: flex-start; gap: 4px; } th.target .name-cell > span { min-inline-size: 0; }
      th.target .target-line { display: block; overflow-wrap: break-word; }`;
    const parts = (v: string): string =>
      v
        .split(/(?<=[./])/)
        .map((p) => `<span class="piece">${p}</span><wbr />`)
        .join('');
    await check(
      page,
      `<quader-audit-log><table class="data" style="inline-size:0"><tbody><tr><th scope="row" class="target"><div class="name-cell">
         <button type="button" class="btn btn-icon"><span class="material-icons" aria-hidden="true">expand_more</span></button>
         <span class="target-lines"><span class="target-line"><a href="#"><quader-parts-text>${parts('platform')}</quader-parts-text></a>/<a href="#"><quader-parts-text>${parts('nuget-internal')}</quader-parts-text></a></span>
           <span class="target-line subject"><a href="#"><quader-parts-text>${parts('acme.platform.screenupload')}</quader-parts-text></a></span></span>
       </div></th></tr></tbody></table></quader-audit-log>`,
      piece,
      true,
    );
    const word = page.locator('.target-line.subject .piece').last();
    const box = await word.boundingBox();
    const lines = await word.evaluate((el) => {
      const r = document.createRange();
      r.selectNodeContents(el);
      return new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size;
    });
    expect(await word.textContent()).toBe('screenupload');
    expect(lines).toBe(1);
    expect(box!.width).toBeGreaterThan(80);
  });

  // A group's count beside its name ("3 Versionen", R-OPS-056) at the table's least width: muted as a version is, but its words never
  // break inside themselves, so its longest word counts in the column's least width. As a version's `anywhere` it stood as "3 Version" /
  // "en" in a Target of 138 px (German, 1,024 px); the digest beside another name still breaks anywhere. The rule under test is the shared
  // stylesheet's.
  test("R-UI-171 a group's count in the audit log's target stands whole, a digest beside a name breaks anywhere", async ({ page }) => {
    const piece = `.piece { display: inline-block; max-inline-size: 100%; overflow-wrap: anywhere; }
      th.target .name-cell { display: flex; align-items: flex-start; gap: 4px; } th.target .name-cell > span { min-inline-size: 0; }
      th.target .target-line { display: block; overflow-wrap: break-word; }`;
    const row = (minor: string, cls: string): string =>
      `<tr><th scope="row" class="target"><div class="name-cell">
         <button type="button" class="btn btn-icon"><span class="material-icons" aria-hidden="true">expand_more</span></button>
         <span class="target-lines"><span class="target-line subject"><a href="#"><quader-parts-text><span class="piece">legacy</span><wbr /></quader-parts-text></a>
           <span class="${cls}"><quader-parts-text><span class="piece">${minor}</span><wbr /></quader-parts-text></span></span></span>
       </div></th></tr>`;
    await check(
      page,
      `<quader-audit-log><table class="data" style="inline-size:0"><tbody>${row('3\u00a0Versionen', 'minor count')}${row(
        'sha256:0123456789abcdef0123456789abcdef',
        'minor',
      )}</tbody></table></quader-audit-log>`,
      piece,
      true,
    );
    const linesOf = (el: Element): number => {
      const r = document.createRange();
      r.selectNodeContents(el);
      return new Set([...r.getClientRects()].map((x) => Math.round(x.top))).size;
    };
    const count = page.locator('tr').first().locator('.minor .piece');
    expect(await count.evaluate(linesOf)).toBe(1);
    const digest = page.locator('tr').nth(1).locator('.minor .piece');
    expect(await digest.evaluate(linesOf)).toBeGreaterThan(1);
  });

  // `stackedFits` runs in the window a person has, apart from the checks of the grown window (2026-11-27).
  test('R-UI-174 a list stacked although its columns fit its region is found; one whose columns need more room is not', async ({
    page,
  }) => {
    const list = (px: number): string =>
      `<div class="quader-data-table stacked" style="inline-size:${px}px"><div class="table-frame"><div class="table-scroll"><table class="data">
        <caption class="visually-hidden">Files</caption>
        <thead><tr><th scope="col">Name</th><th scope="col">Size</th></tr></thead>
        <tbody><tr><th scope="row">icon.svg</th><td data-label="Size">14 B</td></tr></tbody></table></div></div></div>`;
    await check(page, list(600), '', true);
    const fits = await page.evaluate(stackedFits);
    expect(
      fits.map((f) => `${f.check} ${f.text}`),
      describe(fits),
    ).toEqual(['stacked-fits Files']);
    // The page is as it was: the measurement put the blocks back in the same task.
    expect(await page.locator('.quader-data-table').getAttribute('class')).toContain('stacked');
    await check(page, list(80), '', true);
    const narrow = await page.evaluate(stackedFits);
    expect(narrow, describe(narrow)).toEqual([]);
  });

  // Q-UI-2271: a table whose stacked rows the screen shows elsewhere (the upstream registries' cards) has no frame while stacked.
  test('R-UI-174 a table whose stacked rows stand elsewhere, shown so although its columns fit, is found; one that needs more room is not', async ({
    page,
  }) => {
    const list = (px: number): string =>
      `<div class="quader-data-table stacked stacked-elsewhere" style="inline-size:${px}px"><div class="table-frame"><div class="table-scroll"><table class="data">
        <caption class="visually-hidden">Registries</caption>
        <thead><tr><th scope="col">Name</th><th scope="col">Size</th></tr></thead>
        <tbody><tr><th scope="row">Docker Hub</th><td data-label="Size">14 B</td></tr></tbody></table></div></div></div>`;
    await check(page, list(600), '', true);
    expect(await page.locator('.table-frame').isVisible()).toBe(false);
    const fits = await page.evaluate(stackedFits);
    expect(
      fits.map((f) => `${f.check} ${f.text}`),
      describe(fits),
    ).toEqual(['stacked-fits Registries']);
    await check(page, list(80), '', true);
    const narrow = await page.evaluate(stackedFits);
    expect(narrow, describe(narrow)).toEqual([]);
  });

  // R-UI-277: the tables of a group stack together, so a table stands as blocks with the one of its group that does not fit.
  test('R-UI-277 a table that stacks with a fellow of its group that does not fit is no finding; alone in its group it is', async ({
    page,
  }) => {
    const list = (px: number, caption: string, group: string): string =>
      `<div class="quader-data-table stacked" data-table-group="${group}" style="inline-size:${px}px"><div class="table-frame"><div class="table-scroll"><table class="data">
        <caption class="visually-hidden">${caption}</caption>
        <thead><tr><th scope="col">Name</th><th scope="col">Size</th></tr></thead>
        <tbody><tr><th scope="row">icon.svg</th><td data-label="Size">14 B</td></tr></tbody></table></div></div></div>`;
    await check(page, list(600, 'Fits', 'g') + list(80, 'Narrow', 'g'), '', true);
    const fellows = await page.evaluate(stackedFits);
    expect(fellows, describe(fellows)).toEqual([]);
    await check(page, list(600, 'Fits', 'g') + list(80, 'Narrow', 'h'), '', true);
    const apart = await page.evaluate(stackedFits);
    expect(
      apart.map((f) => `${f.check} ${f.text}`),
      describe(apart),
    ).toEqual(['stacked-fits Fits']);
  });

  // The owner's page (2026-11-29, System status › Replicas by role): a table per role, the same columns, other values.
  const roleTable = (role: string, node: string, widths: readonly string[] = [], heads = ['Name', 'Node', 'State']): string =>
    `<div class="quader-data-table" data-table-group="replicas"><div class="table-frame"><div class="table-scroll"><table class="data">
      <caption class="visually-hidden">Replicas of ${role}</caption>
      <thead><tr>${heads.map((h, i) => `<th scope="col" style="inline-size:${widths[i] ?? 'auto'}"><span class="th-inner"><span>${h}</span></span></th>`).join('')}</tr></thead>
      <tbody><tr><th scope="row" translate="no">quader-${role}-7f9c</th><td translate="no">${node}</td><td>Ready</td></tr></tbody>
    </table></div></div></div>`;

  test("R-UI-277 the owner's three tables of the same columns, each laid out by its own values, are found; with shared widths they pass", async ({
    page,
  }) => {
    const apart = await check(
      page,
      `<div style="inline-size:1000px">${roleTable('api', 'node-a')}${roleTable('packages', 'worker-node-with-a-long-name-03')}${roleTable('worker', 'n1')}</div>`,
      '',
      true,
    );
    expect(
      only(apart, 'column-lines').map((f) => `${f.text} ${f.count}`),
      describe(apart),
    ).toEqual(['Replicas of packages 2']);
    // The widths the group gives each of its tables: the same lines in all three.
    const shared = ['200px', '400px', '200px'];
    const together = await check(
      page,
      `<div style="inline-size:1000px">${roleTable('api', 'node-a', shared)}${roleTable('packages', 'worker-node-with-a-long-name-03', shared)}${roleTable('worker', 'n1', shared)}</div>`,
      '',
      true,
    );
    expect(only(together, 'column-lines'), describe(together)).toEqual([]);
    // A table of a section indented by 24 px (a disclosure's body) whose first column is narrower by the indent: its later columns
    // start where the others' do, and its first column starts where it stands.
    const indented = await check(
      page,
      `<div style="inline-size:1000px">${roleTable('api', 'node-a', ['200px', '400px', '304px'])}` +
        `<div style="padding-inline-start:24px">${roleTable('system', 'n1', ['176px', '400px', '304px'])}</div></div>`,
      '',
      true,
    );
    expect(only(indented, 'column-lines'), describe(indented)).toEqual([]);
  });

  test("R-UI-277 a role's table and a scanner kind's agree on their first four columns: found where those start apart, pass when shared", async ({
    page,
  }) => {
    const roleHeads = ['Name', 'Node', 'Version', 'State', 'Heartbeat', 'Valkey'];
    const scannerHeads = ['Name', 'Node', 'Version', 'State', 'State changed', 'Heartbeat', 'Tool'];
    const role = (widths: readonly string[] = []): string => roleTable('api', 'node-a', widths, roleHeads);
    const scanner = (widths: readonly string[] = []): string =>
      roleTable('clamav', 'worker-node-with-a-long-name-03', widths, scannerHeads);
    // The cells' widths and their padding of 16 px fill 1,400 px exactly, so the browser lays them out as given.
    const wide = (html: string): string => `<div style="inline-size:1400px">${html}</div>`;
    // Each laid out by its own values: the scanner's node pushes its version and state to the right.
    const apart = await check(page, wide(role() + scanner()), '', true);
    expect(
      only(apart, 'column-lines').map((f) => f.text),
      describe(apart),
    ).toEqual(['Replicas of clamav']);
    // The four shared widths in both, the rest of each its own.
    const shared = await check(
      page,
      wide(
        role(['200px', '260px', '90px', '150px', '254px', '254px']) + scanner(['200px', '260px', '90px', '150px', '160px', '158px', '158px']),
      ),
      '',
      true,
    );
    expect(only(shared, 'column-lines'), describe(shared)).toEqual([]);
    // The state wider in the scanner's table: its first four columns start together, the column after them does not.
    const wider = await check(
      page,
      wide(
        role(['200px', '260px', '90px', '150px', '254px', '254px']) + scanner(['200px', '260px', '90px', '170px', '140px', '158px', '158px']),
      ),
      '',
      true,
    );
    expect(
      only(wider, 'column-lines').map((f) => f.detail.slice(0, 22)),
      describe(wider),
    ).toEqual(['column 5 (State change']);
    // Tables whose group shares their lines only within their own columns (the shared ones did not fit) are compared only with tables
    // of the same columns.
    const own = await check(page, wide(role() + scanner().replace('data-table-group="replicas"', 'data-table-group="replicas" data-lines-columns')), '', true);
    expect(only(own, 'column-lines'), describe(own)).toEqual([]);
  });

  test('R-UI-277 tables of the same first columns that name no group, or two groups, are found though their lines meet', async ({ page }) => {
    // The same widths in both, as equally wide values give tables of no group: lines that meet by luck.
    const shared = ['200px', '400px', '200px'];
    const api = roleTable('api', 'node-a', shared);
    const worker = roleTable('worker', 'n1', shared);
    const ungrouped = (html: string): string => html.replace(' data-table-group="replicas"', '');
    const none = await check(page, `<div style="inline-size:1000px">${ungrouped(api)}${ungrouped(worker)}</div>`, '', true);
    expect(
      only(none, 'column-lines').map((f) => `${f.text}: ${f.detail}`),
      describe(none),
    ).toEqual(['Replicas of worker: its columns read the same as the table above\'s, but the two are in no group: name one group for both (R-UI-277)']);
    const two = await check(page, `<div style="inline-size:1000px">${api}${worker.replace('"replicas"', '"workers"')}</div>`, '', true);
    expect(
      only(two, 'column-lines').map((f) => f.detail),
      describe(two),
    ).toEqual([
      'its columns read the same as the table above\'s, but the two are in the group replicas and the group workers: name one group for both (R-UI-277)',
    ]);
    // One group: the lines meet and nothing is found.
    const one = await check(page, `<div style="inline-size:1000px">${api}${worker}</div>`, '', true);
    expect(only(one, 'column-lines'), describe(one)).toEqual([]);
  });

  test('R-UI-277 tables whose headers differ are not compared, and a sort arrow does not make a column another', async ({ page }) => {
    const found = await check(
      page,
      `<div style="inline-size:1000px">${roleTable('api', 'node-a')}${roleTable('keys', 'n1', [], ['Key ID', 'Sealed values', 'Status'])}</div>`,
      '',
      true,
    );
    expect(only(found, 'column-lines'), describe(found)).toEqual([]);
    const sorted = (arrow: string, node: string): string =>
      roleTable('api', node).replace('<span>Name</span>', `<button type="button" class="th-sort"><span>Name</span><span class="material-icons th-arrow">${arrow}</span></button>`);
    const arrows = await check(page, `<div style="inline-size:1000px">${sorted('arrow_upward', 'node-a')}${sorted('unfold_more', 'a-much-longer-node-name-of-the-cluster')}</div>`, '', true);
    expect(only(arrows, 'column-lines').length, describe(arrows)).toBe(1);
  });

  test("R-UI-174 the guard can fail: the stacked row's facts side by side and centred, and the meter as a box after its name", async ({
    page,
  }) => {
    // The form before Q-UI-1050 (Q-UI-681: as many fields to a line as fit, each its name before its value), then centred.
    const before = `.quader-data-table.stacked table.data tbody tr { align-items: center; }
      .quader-data-table.stacked table.data tbody tr > td:not(.actions) { display: block; flex: 0 1 auto; inline-size: auto; }
      .quader-data-table.stacked table.data td[data-label]::before { content: attr(data-label) ' '; display: inline; inline-size: auto; padding: 0; }
      .quader-data-table.stacked table.data td.meter-cell:not([data-empty]) { display: block; flex-basis: auto; }`;
    const found = await check(page, stackedFacts, before, true);
    expect(only(found, 'stacked-offset').length, describe(found)).toBeGreaterThan(0);
    expect(only(found, 'stacked-place').length, describe(found)).toBeGreaterThan(0);
    expect(only(found, 'label-apart'), describe(found)).toHaveLength(1);
  });

  // The admin area's repository list at 390 px (the full render run of 2026-11-19): a class and a visibility level, each
  // its icon and its word, on the lines of a block.
  const levelFacts = `<div class="quader-data-table stacked" style="inline-size:358px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>apt</span></th>
        <td class="class-cell" data-label="Class"><span class="class-name"><span class="material-icons" aria-hidden="true">layers</span>Virtual</span></td>
        <td class="level-cell" data-label="Visibility"><quader-visibility-icon><span class="material-icons inline" role="img" aria-label="Private">lock</span></quader-visibility-icon>Private</td>
        <td data-label="Last activity">1 hour ago</td>
      </tr></tbody></table></div></div></div>`;
  test("R-UI-174 a stacked row's class and visibility level with the app's stylesheet: the names on one line", async ({
    page,
  }) => {
    const found = await check(page, levelFacts, '', true);
    expect(found, describe(found)).toEqual([]);
  });

  // An image's platforms at 390 px: a media type of 45 characters is wider than its field's column of values and breaks there; a tag
  // of six letters that a box of its own breaks, beside the room it would need, is still found.
  const identifierFacts = (
    tag: string,
  ): string => `<div class="quader-data-table stacked" style="inline-size:358px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>linux/amd64</span></th>
        <td class="media-type" data-label="Media type" translate="no">application/vnd.oci.image.manifest.v1+json</td>
        <td data-label="Tag" translate="no">${tag}</td>
      </tr></tbody></table></div></div></div>`;
  test("R-UI-174 an identifier longer than its field's column of values breaks there; a short one broken with room is found", async ({
    page,
  }) => {
    const css =
      '.quader-data-table.stacked td.media-type { white-space: normal; overflow-wrap: anywhere; }';
    const ok = (await check(page, identifierFacts('latest'), css, true)).filter(
      (f) => f.check === 'broken',
    );
    expect(ok, describe(ok)).toEqual([]);
    const squeezed = await check(
      page,
      identifierFacts(
        '<span style="display:inline-block;inline-size:20px;white-space:normal;overflow-wrap:anywhere">latest</span>',
      ),
      css,
      true,
    );
    expect(
      only(squeezed, 'broken').map((f) => f.text),
      describe(squeezed),
    ).toEqual(['latest']);
  });

  // A signing key's "In diesem Zustand seit" at 390 px in German (Q-UI-2370): a time longer than its field's column of values breaks
  // between its pieces and stays in its card; a time broken beside the room it would need is still found.
  const timeFacts = (time: string): string => `<div class="quader-data-table stacked" style="inline-size:358px;--quader-stack-names:11rem"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>Primär</span></th>
        <td data-label="In diesem Zustand seit">${time}</td>
      </tr></tbody></table></div></div></div>`;
  test("R-UI-174 a time longer than its field's column of values breaks there and stays in its card; one broken with room is found", async ({
    page,
  }) => {
    const ok = await check(page, timeFacts('<time>14.12.2026 23:38:36 (Mo.)</time>'), '', true, 'de');
    expect(only(ok, 'broken'), describe(ok)).toEqual([]);
    const past = await page.$eval('time', (t) => t.getBoundingClientRect().right - t.closest('td')!.getBoundingClientRect().right);
    expect(past).toBeLessThanOrEqual(0);
    const squeezed = await check(page, timeFacts('<time style="inline-size:20px;max-inline-size:none">23:38 (Mo.)</time>'), '', true, 'de');
    expect(
      only(squeezed, 'broken').map((f) => f.text),
      describe(squeezed),
    ).toEqual(['23:38 (Mo.)']);
  });

  test("R-UI-174 a badge longer than its field's column of values wraps inside itself and stays in its card; one broken with room is found", async ({
    page,
  }) => {
    const badge = (style: string): string =>
      timeFacts(`<span class="badge bad" style="${style}"><span class="material-icons inline" aria-hidden="true">error</span> Aktualisierung abgewiesen</span><p>Seit gestern</p>`);
    const ok = await check(page, badge(''), '', true, 'de');
    expect([...only(ok, 'broken'), ...only(ok, 'label-apart'), ...only(ok, 'card-overflow')], describe(ok)).toEqual([]);
    const past = await page.$eval('.badge', (b) => b.getBoundingClientRect().right - b.closest('td')!.getBoundingClientRect().right);
    expect(past).toBeLessThanOrEqual(0);
    const squeezed = await check(page, badge('inline-size:110px;max-inline-size:none'), '', true, 'de');
    expect(only(squeezed, 'broken'), describe(squeezed)).toHaveLength(1);
  });

  // The same time on one line, as it stood before its rule (Q-UI-2370), ran past its card's frame, which no check saw: the card stands in
  // the panel with room, and cell-overflow leaves a stacked list out (Q-UI-2375). A value a box in the card cuts, and a row of one cell
  // across the list, which has no frame, are not the check's.
  const timeOnOneLine = '.quader-data-table.stacked table.data td[data-label] time { display: inline; max-inline-size: none; white-space: nowrap; }';
  test("R-UI-174 a value that runs past its card's frame is found; one its box cuts and a row without a frame are not; a cell kept on one line wraps in a card", async ({ page }) => {
    const time = '<time>14.12.2026 23:38:36 (Mo.)</time>';
    const past = await check(page, timeFacts(time), timeOnOneLine, true, 'de');
    expect(
      only(past, 'card-overflow').map((f) => `${f.what} "${f.text}": ${f.detail}`),
      describe(past),
    ).toEqual([expect.stringMatching(/^tbody > tr > td > time "14\.12\.2026 23:38:36 \(Mo\.\)": \d+ px past the right edge of its card's frame$/)]);
    const kept = await check(page, timeFacts(time), '', true, 'de');
    expect(only(kept, 'card-overflow'), describe(kept)).toEqual([]);
    const cut = await check(page, timeFacts(`<span style="display: block; overflow: hidden">${time}</span>`), timeOnOneLine, true, 'de');
    expect(only(cut, 'card-overflow'), describe(cut)).toEqual([]);
    const across = timeFacts(time).replace(/<tr>[\s\S]*<\/tr>/, `<tr><td colspan="2">${time}</td></tr>`);
    const row = await check(page, across, `${timeOnOneLine} td[colspan] time { padding-inline-start: 340px; }`, true, 'de');
    expect(only(row, 'card-overflow'), describe(row)).toEqual([]);
    // A download's progress in a cell its table keeps on one line (`td.keep`) wraps between its words in a card, its time whole; kept on
    // one line there too, it ran past the card (Q-UI-2375).
    const progress = timeFacts('Versuch 2 von 5 · nächster <time>in 3 Minuten</time>').replace('<td data-label', '<td class="keep" data-label');
    const wraps = await check(page, progress, 'td.keep { white-space: nowrap; }', true, 'de');
    expect(only(wraps, 'card-overflow'), describe(wraps)).toEqual([]);
    const onOneLine = await check(page, progress, '.quader-data-table.stacked table.data td.keep[data-label] { white-space: nowrap; }', true, 'de');
    expect(
      only(onOneLine, 'card-overflow').map((f) => f.text),
      describe(onOneLine),
    ).toEqual(['in 3 Minuten']);
  });

  // Any other card and panel (Q-UI-2594): the acts of a Bastion's card stood on one line, "Löschen" past the frame, with room in the page
  // beside the card. Acts that wrap, a code block that scrolls and a list its box cuts stay inside; a frame inside a frame counts as what
  // it holds does, and is named once.
  test("R-UI-174 a control or a panel that runs past an ordinary card's frame is found; one that wraps, scrolls or is cut inside it is not", async ({ page }) => {
    const card = (inner: string): string => `<div style="inline-size:700px"><section class="card">${inner}</section></div>`;
    const css = '.card { inline-size: 240px; padding: 8px; border: 1px solid #888; } .acts { display: flex; gap: 8px; } .acts > button { flex: none; } .inner { inline-size: 300px; border: 1px solid #888; } .scrolls { overflow-x: auto; } .scrolls > span { white-space: nowrap; }';
    const acts = '<div class="acts"><button>Bearbeiten</button><button>Schlüssel erneuern</button><button>Löschen</button></div>';
    const cases: readonly { body: string; css: string; found: readonly unknown[] }[] = [
      { body: card(acts), css, found: [expect.stringMatching(/^Löschen: \d+ px past the right edge of its card's frame$/)] },
      { body: card('<div class="inner">Panel</div>'), css, found: [expect.stringMatching(/^Panel: \d+ px past the right edge/)] },
      { body: card(acts), css: `${css} .acts { flex-wrap: wrap; }`, found: [] },
      { body: card('<div class="scrolls"><span>quader login https://quader.example.com --with-a-long-option</span></div>'), css, found: [] },
      { body: card('<div style="overflow: hidden"><div class="inner">Panel</div></div>'), css, found: [] },
      { body: card(acts), css: css.replace('border: 1px solid #888;', 'border: 1px solid transparent;'), found: [] },
    ];
    for (const c of cases) {
      const findings = await check(page, c.body, c.css, false, 'de');
      expect(
        only(findings, 'card-overflow').map((f) => `${f.text}: ${f.detail}`),
        describe(findings),
      ).toEqual(c.found);
    }
  });

  // An endpoint's surface and a policy's repositories (Q-UI-2348): a list of identifiers is one piece per item, each with its comma
  // (`<quader-id-list>`). On a card it wraps between its items; an item moves to the next line whole, breaks inside itself only where it is
  // longer than its field's column of values, and one broken with room is found. In a table's column that wraps, the column's least width
  // is its widest item.
  const idItems = (ids: readonly string[]): string =>
    `<quader-id-list>${ids.map((id, i) => `<span class="id-item">${id}${i < ids.length - 1 ? ',' : ''}</span>`).join(' ')}</quader-id-list>`;
  const idListCard = (ids: readonly string[]): string => `<div class="quader-data-table stacked" style="inline-size:358px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>default</span></th>
        <td data-label="Surface" translate="no">${idItems(ids)}</td>
        <td data-label="Rules (enabled)">1 (0)</td>
      </tr></tbody></table></div></div></div>`;
  const itemLines = (page: Page): Promise<string[]> =>
    page.$$eval('.id-item', (items) =>
      items.map((item) => {
        const tops = new Set<number>();
        const range = document.createRange();
        range.selectNodeContents(item);
        for (const r of Array.from(range.getClientRects())) if (r.width > 0.5) tops.add(Math.round(r.top));
        return `${item.textContent}${tops.size}`;
      }),
    );
  test("R-UI-171 a list of identifiers on a card wraps between its items; an item longer than its field breaks, one broken with room is found", async ({
    page,
  }) => {
    const surface = ['ui', 'api', 'ci_exchange', 'packages', 'files', 'web/generic-local', 'web/npm-internal'];
    const card = await check(page, idListCard(surface), '', true);
    expect(card.filter((f) => f.check === 'broken'), describe(card)).toEqual([]);
    // Every item on one line, the list on more than one.
    expect(await itemLines(page)).toEqual(surface.map((id, i) => `${id}${i < surface.length - 1 ? ',' : ''}1`));
    const listTops = await page.$$eval('.id-item', (items) => new Set(items.map((i) => Math.round(i.getBoundingClientRect().top))).size);
    expect(listTops).toBeGreaterThan(1);
    const long = 'customer-portal-release-engineering/npm-internal-mirror-of-the-registry';
    const longer = await check(page, idListCard(['ui', long]), '', true);
    expect(longer.filter((f) => f.check === 'broken'), describe(longer)).toEqual([]);
    const [short, wide] = await itemLines(page);
    expect(short).toBe('ui,1');
    expect(wide).toMatch(new RegExp(`^${long}[2-9]$`));
    const squeezed = await check(page, idListCard(surface), '.id-item:nth-child(3) { inline-size: 40px; }', true);
    expect(only(squeezed, 'broken').map((f) => f.text), describe(squeezed)).toEqual(['ci_exchange,']);
  });

  test("R-UI-171 a table's column of a list of identifiers that wraps is at least as wide as its widest item, which keeps its line", async ({
    page,
  }) => {
    const table = `<div class="quader-data-table" style="inline-size:min-content"><div class="table-frame"><div class="table-scroll"><table class="data" style="inline-size:min-content"><tbody>
      <tr>
        <th scope="row"><span>publishers</span></th>
        <td class="wrap" translate="no">${idItems(['web/generic-local', 'assets', 'npm-*'])}</td>
      </tr></tbody></table></div></div></div>`;
    const found = await check(page, table, '', true);
    expect(found.filter((f) => f.check === 'broken'), describe(found)).toEqual([]);
    expect(await itemLines(page)).toEqual(['web/generic-local,1', 'assets,1', 'npm-*1']);
  });

  // A Debian repository's versions opened in its packages at 390 px in German (2026-11-24): the column of names was the list's around
  // them, 82 px for "Aktualisiert", and "Veröffentlicht" broke inside itself there. A name of two words wraps between them.
  const namedFacts = (
    names: string,
  ): string => `<div class="quader-data-table stacked" style="inline-size:358px;--quader-stack-names:${names}"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>1.2.0-1</span></th>
        <td data-label="Größe">716 B</td>
        <td data-label="Veröffentlicht"><time>vor 59 Minuten</time></td>
        <td data-label="Zuletzt verwendet"><time>gestern</time></td>
      </tr></tbody></table></div></div></div>`;
  test("R-UI-174 a column's name broken inside its word is found; one that wraps between its words passes", async ({
    page,
  }) => {
    const narrow = await check(page, namedFacts('82px'), '', true);
    expect(
      only(narrow, 'broken').map((f) => f.text),
      describe(narrow),
    ).toEqual(['Veröffentlicht']);
    const wide = (await check(page, namedFacts('100px'), '', true)).filter(
      (f) => f.check === 'broken',
    );
    expect(wide, describe(wide)).toEqual([]);
  });

  // A place's usage at 390 px (2026-11-26, the caller's and the own usage page): a stacked row's name in a number's cell. `td.num` was
  // nowrap in a card too, the name inherited it and ran over its figure; it wraps in its column since then. The measurement copies the
  // name's white-space, so the defect is measured as it stood: the name kept on one line.
  const numberFacts = `<div class="quader-data-table stacked" style="inline-size:358px"><div class="table-frame"><div class="table-scroll"><table class="data"><tbody>
      <tr>
        <th scope="row"><span>Bastion edge-1</span></th>
        <td class="num" data-label="From the upstream in the last hour">1.2 GiB</td>
        <td class="num" data-label="Requests">1,204</td>
      </tr></tbody></table></div></div></div>`;
  test("R-UI-174 a stacked row's name in a number's cell wraps in its column; one that runs over its figure is found", async ({
    page,
  }) => {
    const ok = await check(page, numberFacts, '', true);
    expect(ok, describe(ok)).toEqual([]);
    const nowrap = await check(
      page,
      numberFacts,
      '.quader-data-table.stacked table.data td[data-label]::before { white-space: nowrap; }',
      true,
    );
    expect(
      only(nowrap, 'name-over').map((f) => f.text),
      describe(nowrap),
    ).toEqual(['From the upstream in the last hour']);
  });

  // The help sign after a setting's name (R-UI-267), with the app's `.help-anchor` and `.help-sign`, in a box as wide as the name's
  // text on one line, so the sign has no room on that line. The anchored name takes its last word to the next line with the sign,
  // which stands on that line's middle; without the anchor the sign alone takes the next line and is found.
  const helpAfter = (anchor: boolean): string =>
    `<div id="box" style="display:inline-block"><span class="setting-name${anchor ? ' help-anchor' : ''}" style="font-weight:600">Direct reads from the object store</span><quader-help><button type="button" class="help-sign" aria-label="About Direct reads from the object store"><span class="material-icons" aria-hidden="true">info</span></button></quader-help></div>`;
  async function narrowed(
    page: Page,
  ): Promise<{ found: LayoutFinding[]; lines: number; off: number }> {
    const { lines, off } = await page.evaluate(() => {
      const box = document.getElementById('box')!;
      const name = box.querySelector<HTMLElement>('.setting-name')!;
      const reserved = parseFloat(getComputedStyle(name).paddingInlineEnd);
      box.style.display = 'block';
      box.style.inlineSize = `${Math.ceil(name.getBoundingClientRect().width - reserved)}px`;
      const rects = Array.from(name.getClientRects());
      const last = rects[rects.length - 1]!;
      const sign = box.querySelector('button')!.getBoundingClientRect();
      return {
        lines: rects.length,
        off: Math.abs((sign.top + sign.bottom) / 2 - (last.top + last.bottom) / 2),
      };
    });
    return { found: await page.evaluate(layoutFindings), lines, off };
  }

  test('R-UI-175 R-UI-267 a help sign after a name of two lines stands on the last line, on its middle', async ({
    page,
  }) => {
    await check(page, helpAfter(true), '', true);
    const anchored = await narrowed(page);
    expect(anchored.found, describe(anchored.found)).toEqual([]);
    expect(anchored.lines).toBe(2);
    expect(anchored.off).toBeLessThan(1);
    await check(page, helpAfter(false), '', true);
    const apart = await narrowed(page);
    expect(apart.lines).toBe(1);
    expect(only(apart.found, 'icon-apart'), describe(apart.found)).toHaveLength(1);
  });

  test("R-UI-176 the guard can fail: the owner's row without the line rule is found with the app's stylesheet", async ({
    page,
  }) => {
    const html = patterns[0]!.html.replace(
      'btn btn-tertiary btn-icon on-line',
      'btn btn-tertiary btn-icon',
    );
    expect(only(await check(page, html, '', true), 'off-line')).toHaveLength(1);
  });
});

test.describe('a heading broken inside a word (R-UI-171)', () => {
  // The German heading of the authentication settings at 390 px (2026-11-24): "Authentifizierungseinstellung" / "en" in a heading of
  // 358 px at the first heading's size, as the page header sets it (`overflow-wrap: anywhere`, the last resort for a name).
  const css = `h1 { margin: 0; inline-size: 358px; font-size: 24px; font-weight: 600; line-height: 1.25; overflow-wrap: anywhere; }`;
  const lines = (page: Page): Promise<number> =>
    page.evaluate(() => {
      const range = document.createRange();
      range.selectNodeContents(document.querySelector('h1')!.firstChild!);
      return new Set(
        Array.from(range.getClientRects())
          .filter((r) => r.width > 0.5)
          .map((r) => Math.round(r.top)),
      ).size;
    });

  test('R-UI-171 a heading broken between two letters of its word is found', async ({ page }) => {
    const found = await check(page, '<h1>Authentifizierungseinstellungen</h1>', css);
    const broken = only(found, 'heading-broken');
    expect(broken, describe(found)).toHaveLength(1);
    expect(broken[0]!.detail).toMatch(
      /^the word "Authentifizierungseinstellungen" broken inside itself/,
    );
  });

  test('R-UI-171 the same word with a soft hyphen at the joint of its compound breaks there with a hyphen and passes', async ({
    page,
  }) => {
    const found = await check(page, '<h1>Authentifizierungs&#xAD;einstellungen</h1>', css);
    expect(await lines(page)).toBe(2);
    expect(only(found, 'heading-broken'), describe(found)).toEqual([]);
  });

  test('R-UI-171 a heading that wraps between its words, and a long name that breaks where it must, pass', async ({
    page,
  }) => {
    const words = await check(page, '<h1>Einstellungen zur Authentifizierung</h1>', css);
    expect(await lines(page)).toBe(2);
    expect(only(words, 'heading-broken'), describe(words)).toEqual([]);
    const name = await check(
      page,
      '<h1 translate="no">customerportalreleasedeliveryartifacts</h1>',
      css,
    );
    expect(await lines(page)).toBe(2);
    expect(only(name, 'heading-broken'), describe(name)).toEqual([]);
  });
});

test.describe('a short text cramped beside a column with room to spare (R-UI-173)', () => {
  // W-5's row (2026-11-20): a version's grade, "3 findings ·" over "0 fixable", beside a column whose width was set wider than any of
  // its values at 1,024 px. The grade as quader-grade builds it: the shield, then the parts, each on one line.
  const grade =
    '<span class="grade"><quader-grade-shield></quader-grade-shield><span class="grade-text"><span class="grade-part">3 findings ·</span> <span class="grade-part">0 fixable</span></span></span>';
  const versions = (published: string, table = 560): string =>
    `<table class="data" style="inline-size:${table}px"><thead><tr><th scope="col">Version</th><th scope="col" class="fixed">Published</th><th scope="col">Vulnerabilities</th></tr></thead>` +
    `<tbody><tr><th scope="row">4.0.1</th><td class="fixed">${published}</td><td>${grade}</td></tr>` +
    `<tr><th scope="row">4.0.0</th><td class="fixed">2 days ago</td><td>${grade}</td></tr></tbody></table>`;
  const css = (fixed: string): string => `
    .grade { display: flex; align-items: flex-start; gap: 8px; }
    quader-grade-shield { display: inline-block; flex: none; inline-size: 20px; block-size: 20px; background: #888; }
    .grade-text { min-inline-size: 0; }
    .grade-part { white-space: nowrap; }
    th.fixed, td.fixed { inline-size: ${fixed}; }`;

  test('R-UI-173 the grade in two lines beside a fixed column that no row fills is found', async ({
    page,
  }) => {
    const found = await check(page, versions('4 minutes ago'), css('300px'));
    const cramped = only(found, 'cramped');
    expect(cramped, describe(found)).toHaveLength(1);
    expect(cramped[0]!.text).toBe('3 findings · 0 fixable');
  });

  test('R-UI-173 the room a column of relative times keeps for the widest one of the language is not room to give', async ({
    page,
  }) => {
    // The signature releases at 1,440 px (2026-11-24): "Released" kept 14 px beside its "now" for "59 minutes ago" (Q-UI-1069).
    const timed = versions('4 minutes ago').replace(
      '<th scope="col" class="fixed">Published</th>',
      '<th scope="col" class="fixed time-column">Published</th>',
    );
    const found = await check(
      page,
      timed,
      `${css('auto')} th.time-column { min-inline-size: 300px; }`,
    );
    expect(only(found, 'cramped'), describe(found)).toEqual([]);
  });

  test('R-UI-173 the same grade passes where the column takes the width its values need, and stands on one line', async ({
    page,
  }) => {
    const found = await check(page, versions('4 minutes ago'), css('auto'));
    expect(only(found, 'cramped'), describe(found)).toEqual([]);
  });

  test("R-UI-277 room after the leading columns a group shares with tables of other columns is not room for a shared column", async ({
    page,
  }) => {
    // The System page at 1,440 px (2026-11-29): a role's node in two lines beside its Heartbeat and Valkey with room, while the scanner
    // tables' columns after the shared ones need that line where it is.
    const replicas = (group: string, heads: readonly string[], cells: readonly string[]): string =>
      `<div class="quader-data-table" data-table-group="${group}"><div class="table-frame"><div class="table-scroll">` +
      `<table class="data" style="inline-size:700px"><thead><tr>${heads.map((h, i) => `<th scope="col"${i === 1 ? ' class="n"' : ''}>${h}</th>`).join('')}</tr></thead>` +
      `<tbody><tr><th scope="row">quader-api-6d8b9c7f5</th>${cells.map((c, i) => `<td${i === 0 ? ' class="n"' : ''}>${c}</td>`).join('')}</tr></tbody></table></div></div></div>`;
    const css = 'th[scope="row"] { white-space: nowrap; } thead th:first-child { inline-size: 1px; } .n { inline-size: 80px; }';
    const role = replicas('replicas', ['Name', 'Node', 'Heartbeat'], ['worker node large 02', '12:00']);
    const scanner = (group: string): string => replicas(group, ['Name', 'Node', 'State changed', 'Tool'], ['n1', '3 hours ago', 'ClamAV 1.5.5']);
    const apart = await check(page, role + scanner('scanners'), css);
    expect(only(apart, 'cramped').map((f) => f.text), describe(apart)).toEqual(['worker node large 02']);
    const shared = await check(page, role + scanner('replicas'), css);
    expect(only(shared, 'cramped'), describe(shared)).toEqual([]);
  });

  test('R-UI-173 a wrapped grade beside a column whose own text wraps has no room to take, and passes', async ({
    page,
  }) => {
    const found = await check(
      page,
      versions('A description of the version that wraps as prose does in its column', 520),
      css('300px'),
    );
    expect(only(found, 'cramped'), describe(found)).toEqual([]);
  });

  test('R-UI-173 a mark laid out under its text (the session in use, a block under its time) is no wrap, and passes', async ({
    page,
  }) => {
    // The sessions at 1,440 px (2026-11-24): "This session" wrapped under the time in a column of 11 rem; laid out under it, it stays.
    const cell = (badge: string): string =>
      '<table class="data" style="inline-size:560px"><tbody><tr><th scope="row">Nov 24, 2026, 1:29:28 AM' +
      badge +
      '</th>' +
      '<td class="fixed">127.0.0.1</td></tr></tbody></table>';
    const inline = await check(
      page,
      cell(' <span class="badge">This session</span>'),
      `${css('300px')} th { inline-size: 11rem; }`,
    );
    expect(only(inline, 'cramped'), describe(inline)).toHaveLength(1);
    const block = await check(
      page,
      cell('<span class="badge" style="display:flex;inline-size:fit-content">This session</span>'),
      `${css('300px')} th { inline-size: 11rem; }`,
    );
    expect(only(block, 'cramped'), describe(block)).toEqual([]);
  });

  test("R-UI-173 a short value in a column of long values that wrap (an owner's path) wraps as they do, and passes", async ({
    page,
  }) => {
    const owners = (long: string): string =>
      '<table class="data" style="inline-size:560px"><tbody>' +
      '<tr><td class="owner">sa:web-frontend/release-pipeline</td><td class="fixed">in 4 weeks</td></tr>' +
      `<tr><td class="owner">${long}</td><td class="fixed">in 2 months</td></tr></tbody></table>`;
    const cssOwners = `${css('300px')} td.owner { inline-size: 9rem; }`;
    const shortOnly = await check(page, owners('sa:backup-reader'), cssOwners);
    expect(only(shortOnly, 'cramped'), describe(shortOnly)).toHaveLength(1);
    const withLong = await check(
      page,
      owners('sa:web-frontend/npm-internal/frontend-release-pipeline-of-the-customer-portal-team'),
      cssOwners,
    );
    expect(only(withLong, 'cramped'), describe(withLong)).toEqual([]);
  });

  test('R-UI-173 a text longer than a summary (a sentence) wrapped beside the same column is not cramped', async ({
    page,
  }) => {
    const long =
      '<table class="data" style="inline-size:560px"><tbody><tr><td class="fixed">2 days ago</td>' +
      '<td>A long description of the version that wraps as prose does</td></tr></tbody></table>';
    const found = await check(page, long, css('300px'));
    expect(only(found, 'cramped'), describe(found)).toEqual([]);
  });
});

test.describe("the trend's axis with the app's stylesheet (R-VULN-022)", () => {
  // The vulnerabilities' trend as report-trend.ts builds it: its axis's numbers inside the SVG scaled with the viewBox, to about 6 px at
  // 390 px in every engine (W15, 2026-11-24). As text of the page they keep the small text size at every width, each on its grid line.
  const figure = (width: number): string =>
    `<div style="inline-size:${width}px"><div class="trend-figure"><div class="trend-axis" aria-hidden="true"><span class="trend-axis-sizer">2,000</span>` +
    [8, 92, 176]
      .map(
        (y, i) =>
          `<span class="trend-tick" style="top:${(y / 200) * 100}%">${['2,000', '1,000', '0'][i]}</span>`,
      )
      .join('') +
    `</div><svg class="trend-chart" viewBox="40 0 596 200">` +
    [8, 92, 176]
      .map((y) => `<line class="trend-grid" x1="40" x2="636" y1="${y}" y2="${y}" />`)
      .join('') +
    `</svg></div></div>`;

  for (const width of [358, 1100]) {
    test(`R-VULN-022 the axis's numbers keep the small text size and stand on their grid lines in a chart ${width} px wide`, async ({
      page,
    }) => {
      await check(page, figure(width), '', true);
      const m = await page.evaluate(() => {
        const ticks = [...document.querySelectorAll<HTMLElement>('.trend-tick')];
        const lines = [...document.querySelectorAll('line.trend-grid')];
        const range = document.createRange();
        return ticks.map((t, i) => {
          range.selectNodeContents(t.firstChild!);
          const glyphs = range.getBoundingClientRect();
          const line = lines[i]!.getBoundingClientRect();
          return {
            size: parseFloat(getComputedStyle(t).fontSize),
            height: glyphs.height,
            off: (glyphs.top + glyphs.bottom) / 2 - (line.top + line.bottom) / 2,
            svgLeft: document.querySelector('svg')!.getBoundingClientRect().left,
            right: glyphs.right,
          };
        });
      });
      for (const t of m) {
        expect(t.size).toBe(12);
        expect(t.height).toBeGreaterThanOrEqual(12);
        expect(Math.abs(t.off)).toBeLessThanOrEqual(1);
        expect(t.right).toBeLessThan(t.svgLeft);
      }
    });
  }
});

test.describe('a tab strip wider than its place (R-UI-173)', () => {
  // A version's tabs in German at 390 px (2026-11-24, `package-version-oci-not-checked`): Dateien, Signaturen, Details,
  // Schwachstellen in a strip of 358 px.
  const strip = (cls: string): string =>
    `<div style="inline-size:358px"><nav class="${cls}" aria-label="Ansichten">` +
    ['Dateien', 'Signaturen', 'Details', 'Schwachstellen']
      .map(
        (t, i) => `<a class="tab-link" href="#"${i === 0 ? ' aria-current="page"' : ''}>${t}</a>`,
      )
      .join('') +
    '</nav></div>';
  // A scrollbar that takes room, where an engine draws a styled one (WebKit): the fixtures' Chromium hides its scrollbars (the
  // renders' does not) and Firefox overlays them, so there the guard has nothing to find.
  const classic =
    '::-webkit-scrollbar { height: 12px; background: #ccc; } ::-webkit-scrollbar-thumb { background: #888; }';

  test("R-UI-173 the app's strip scrolls its tabs without a scrollbar", async ({ page }) => {
    const found = await check(page, strip('tab-nav'), classic, true);
    expect(only(found, 'tab-scrollbar'), describe(found)).toEqual([]);
    expect(await page.locator('.tab-nav').evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(
      true,
    );
  });

  test('R-UI-173 the guard can fail: a strip that scrolls with the scrollbar of an engine that lays one out is found', async ({
    page,
  }) => {
    const css = `.bare-strip { display: flex; overflow-x: auto; } .bare-strip > a { flex: none; padding: 16px 12px; } ${classic}`;
    const found = await check(
      page,
      strip('bare-strip').replace('<nav ', '<nav role="tablist" '),
      css,
      true,
    );
    const laidOut = await page
      .locator('.bare-strip')
      .evaluate((el: HTMLElement) => el.offsetHeight - el.clientHeight);
    expect(only(found, 'tab-scrollbar'), describe(found)).toHaveLength(laidOut >= 1 ? 1 : 0);
  });
});

test.describe("a list's cell without a value (R-UI-146)", () => {
  // The start page's projects as an administrator who is a member of none (2026-11-23, `projects-details-details-dark-1440.png`):
  // **Your role** empty in every row, beside the dashes of the other columns.
  const projects = (role: string): string =>
    `<table class="data"><thead><tr>
       <th scope="col"><span class="th-inner"><span>Project</span></span></th>
       <th scope="col"><span class="th-inner"><span>Your role</span></span></th>
       <th scope="col"><span class="th-inner"><span>Owners</span></span></th>
       <th scope="col"><span class="th-inner"><span class="visually-hidden">Actions</span></span></th>
     </tr></thead><tbody><tr>
       <th scope="row"><a href="#">Web frontend</a></th>
       <td>${role}</td>
       <td><quader-no-value><span aria-hidden="true">–</span><span class="visually-hidden">None</span></quader-no-value></td>
       <td class="actions"></td>
     </tr></tbody></table>`;

  test('R-UI-146 an administrator without membership: an empty role cell is found, the dash passes, an empty action cell is no finding', async ({
    page,
  }) => {
    const empty = await check(page, projects(''));
    expect(only(empty, 'empty-cell'), describe(empty)).toHaveLength(1);
    expect(only(empty, 'empty-cell')[0]!.detail).toContain('Your role');
    const dash = await check(
      page,
      projects(
        '<quader-no-value><span aria-hidden="true">–</span><span class="visually-hidden">None</span></quader-no-value>',
      ),
    );
    expect(only(dash, 'empty-cell'), describe(dash)).toEqual([]);
  });
});

test.describe("a column's values on the side of its header (R-UI-172)", () => {
  // The trash can's deletions as they were before 2026-12-15 (SW-35): "Size" at the end of its column, each size under it carrying the
  // class `numeric`, which no stylesheet knows, so the sizes stood at its start. With the app's stylesheet, as the data table builds it.
  const trash = (sizeClass: string, sizeHead = 'num', stacked = false): string =>
    `<div class="quader-data-table${stacked ? ' stacked' : ''}" style="inline-size: ${stacked ? 390 : 900}px"><div class="table-frame"><div class="table-scroll">
     <table class="data"><caption class="visually-hidden">Deleted items of web-frontend/assets</caption><thead><tr>
       <th scope="col"><span class="th-inner"><span>Deleted item</span></span></th>
       <th scope="col"><span class="th-inner"><span>Deleted</span></span></th>
       <th scope="col" class="${sizeHead}"><span class="th-inner"><span>Size</span></span></th>
       <th scope="col" class="end"><span class="th-inner"><span class="visually-hidden">Actions</span></span></th>
     </tr></thead><tbody>
       <tr><th scope="row">docs/</th><td>2 days ago</td><td class="${sizeClass}" data-label="Size">18 B</td>
         <td class="actions end"><button type="button" class="btn btn-tertiary">Restore</button></td></tr>
       <tr><th scope="row">release-notes.txt</th><td>3 days ago</td><td class="${sizeClass}" data-label="Size">1.2 MB</td>
         <td class="actions end"><button type="button" class="btn btn-tertiary">Restore</button></td></tr>
     </tbody></table></div></div></div>`;

  test('R-UI-172 sizes at the start under a header at the end are found, named by the table and the column; at the end they pass', async ({
    page,
  }) => {
    const found = await check(page, trash('numeric'), '', true);
    const side = only(found, 'column-side');
    expect(side, describe(found)).toHaveLength(1);
    expect(side[0]!.text).toBe('Size');
    expect(side[0]!.detail).toBe(
      'the column "Size" of the table "Deleted items of web-frontend/assets" has its header at the end and 2 of its 2 values at the start',
    );
    const fixed = await check(page, trash('num'), '', true);
    expect(only(fixed, 'column-side'), describe(fixed)).toEqual([]);
  });

  test('R-UI-172 values at the end under a header at the start are found too', async ({ page }) => {
    const found = await check(page, trash('num', ''), '', true);
    const side = only(found, 'column-side');
    expect(side, describe(found)).toHaveLength(1);
    expect(side[0]!.detail).toContain('has its header at the start and 2 of its 2 values at the end');
  });

  test('R-UI-172 a value as wide as its column shows no side, and a table that stands as blocks is not measured', async ({
    page,
  }) => {
    // One row whose size is the column's widest content: it touches both sides, whatever its alignment.
    const widest = await check(
      page,
      `<table class="data" style="inline-size: auto"><thead><tr><th scope="col" style="text-align: end">Size</th></tr></thead>
       <tbody><tr><td>1,234,567 bytes</td></tr></tbody></table>`,
    );
    expect(only(widest, 'column-side'), describe(widest)).toEqual([]);
    // A usage meter at 0 % under "Now" at the start (2026-12-15): its bar is drawn from the start, its figure stands at the end.
    const meter = await check(
      page,
      `<table class="data" style="inline-size: 400px"><thead><tr><th scope="col">Caller</th><th scope="col" style="inline-size: 160px">Now</th></tr></thead>
       <tbody><tr><th scope="row">ci-runner</th><td><span style="display: flex; gap: 8px"><span style="flex: 1; block-size: 6px; background: #ddd"
         ><span style="display: block; block-size: 100%; inline-size: 0%; background: #36c"></span></span><span>0%</span></span></td></tr></tbody></table>`,
    );
    expect(only(meter, 'column-side'), describe(meter)).toEqual([]);
    // A switch under "On" at the end (the upstream registries, 2026-12-15): its word "On" keeps the room of "Off", so the switch ends
    // where the column ends whichever word it shows.
    const sw = (word: string): string =>
      `<tr><th scope="row">npm</th><td style="text-align: end"><span style="display: inline-flex; gap: 8px"><button type="button" role="switch"
        aria-checked="false" style="inline-size: 40px; block-size: 24px"></button><span style="display: inline-block; inline-size: 3em; text-align: start">${word}</span></span></td></tr>`;
    const switches = await check(
      page,
      `<table class="data" style="inline-size: auto"><thead><tr><th scope="col">Registry</th><th scope="col" style="text-align: end">On</th></tr></thead>
       <tbody>${sw('Off')}${sw('On')}</tbody></table>`,
    );
    expect(only(switches, 'column-side'), describe(switches)).toEqual([]);
    const stacked = await check(page, trash('numeric', 'num', true), '', true);
    expect(only(stacked, 'column-side'), describe(stacked)).toEqual([]);
  });
});

test.describe('the bound of an allowed finding', () => {
  const region = (px: string): LayoutFinding => ({
    check: 'sideways',
    what: 'pre.code-block',
    text: '',
    detail: `the region scrolls ${px} px sideways`,
    count: 1,
  });

  test('a code block that scrolls a long line is allowed, and one wider than a few screens fails its screen', () => {
    expect(judge('repository-settings-npm-local', [region('1240')]).defects).toEqual([]);
    expect(
      judge('repository-settings-npm-local', [region(String(CODE_BLOCK_SCROLL))]).defects,
    ).toEqual([]);
    // The Debian remote's stored document of 2026-11-20 to 2026-11-23: a keyring of 77,000 characters on one line.
    expect(judge('repository-settings-deb-remote', [region('602311')]).defects).toHaveLength(1);
    expect(judge('repository-settings-deb-remote', [region('4,001')]).defects).toHaveLength(1);
  });

  test('an allowed finding is matched by its place in every language, and the same words elsewhere stay a defect', () => {
    const key = 'release-candidates-for-the-customer-portal-delivery';
    const button = (what: string, text: string): LayoutFinding => ({
      check: 'broken',
      what,
      text,
      detail: 'a button in 2 lines, 326 px wide',
      count: 1,
    });
    const inGroup = 'section > div.selector-buttons > button.btn.btn-default';
    expect(judge('policy-new', [button(inGroup, `Add selector ${key}`)]).defects).toEqual([]);
    expect(judge('policy-new', [button(inGroup, `Selektor hinzufügen ${key}`)]).defects).toEqual(
      [],
    );
    expect(
      judge('policy-new', [button('div.save-bar > button.btn.btn-confirm', `Add selector ${key}`)])
        .defects,
    ).toHaveLength(1);
  });
});

test.describe('an English sentence in a German page (R-UI-214)', () => {
  // The trend's basis as it stood in the German dashboard on 2026-11-24, a server's sentence bound as it came.
  const basis =
    'A finding counts under its current severity, from the day it was detected until the day it resolved.';

  test('R-UI-214 the server sentence of the German dashboard is found', async ({ page }) => {
    const found = only(
      await check(page, `<p class="hint">${basis}</p>`, '', false, 'de'),
      'english',
    );
    expect(
      found.map((f) => f.what),
      describe(found),
    ).toEqual(['main.content > p.hint']);
  });

  test('R-UI-214 German text, code, a technical detail, a name and the same sentence in an English page pass', async ({
    page,
  }) => {
    const german =
      '<p>Ein Befund zählt unter seinem aktuellen Schweregrad, vom Tag seiner Erkennung bis zum Tag seiner Behebung.</p>' +
      `<pre><code>${basis}</code></pre>` +
      `<p lang="en" translate="no">${basis}</p>` +
      `<span translate="no">${basis}</span>` +
      '<p>Die Version 1.4.0 von left-pad liegt im Repository npm-remote.</p>';
    expect(describe(only(await check(page, german, '', false, 'de'), 'english'))).toBe('');
    expect(describe(only(await check(page, `<p class="hint">${basis}</p>`), 'english'))).toBe('');
  });
});

test.describe('an overlay inside the window, and its content inside the overlay (R-UI-173)', () => {
  /** The overlay container as the CDK writes it, with one pane placed by `paneCss`. */
  const overlay = (paneCss: string, content: string): string =>
    `<p>The page</p><div class="cdk-overlay-container" style="position: fixed; inset: 0; z-index: 1000">` +
    `<div class="cdk-overlay-pane" style="position: absolute; box-sizing: border-box; background: #fff; ${paneCss}">${content}</div></div>`;
  /**
   * W-12 (2026-11-18): the owner filter of the tokens, a drawer of 21 rem, its field's list of matches 24 rem wide in the top layer.
   * The list is placed under its field by the page, as the person-search field places it (`placeList`), at `width` or the field's.
   */
  const drawer = (width: string | null, right = 0): string =>
    overlay(
      `top: 0; right: ${right}px; inline-size: 21rem; block-size: 100%`,
      `<div role="dialog" aria-label="Filters" style="display: flex; flex-direction: column; block-size: 100%">
         <h2 style="margin: 0; padding: 12px 24px">Filters</h2>
         <div class="body" style="flex: 1; overflow: auto; padding: 8px 24px">
           <label for="owner">Owner</label>
           <input id="owner" class="text-input" style="box-sizing: border-box; display: block; inline-size: 100%" value="pri">
           <div class="popup" popover="manual" style="position: fixed; inset: auto; margin: 0; padding: 4px; border: 1px solid #888; box-sizing: border-box">
             <div role="listbox" aria-label="Matches"><div role="option">Priya Raman-Oberhauser</div><div role="option">platform-release-bot</div></div>
           </div>
         </div>
       </div>
       <script>{
         // A block: the page's global scope outlives setContent, and a second fixture would declare the names again.
         const field = document.getElementById('owner').getBoundingClientRect();
         const list = document.querySelector('.popup');
         list.style.left = field.left + 'px';
         list.style.top = field.bottom + 4 + 'px';
         list.style.inlineSize = ${width === null ? "field.width + 'px'" : `'${width}'`};
         list.showPopover();
       }</script>`,
    );

  test("R-UI-173 W-12: a person-search list 24 rem wide in a drawer of 21 rem is found past the drawer's edge", async ({
    page,
  }) => {
    // At the window's right edge, as the drawer stands, the list reaches past the window too; the finding names the first measured.
    const found = only(await check(page, drawer('24rem')), 'overlay-out');
    expect(
      found.map((f) => `${f.what}: ${f.detail}`),
      describe(found),
    ).toEqual([expect.stringMatching(/div\.popup: 72 px past the window's right edge/)]);
    // Away from the window's edge, the drawer's edge alone.
    const inside = only(await check(page, drawer('24rem', 200)), 'overlay-out');
    expect(
      inside.map((f) => `${f.what}: ${f.detail}`),
      describe(inside),
    ).toEqual([
      expect.stringMatching(
        /div\.popup: 72 px past the right edge of the div\.cdk-overlay-pane it stands in$/,
      ),
    ]);
  });

  test('R-UI-173 the same list as wide as its field stays inside the drawer and passes', async ({
    page,
  }) => {
    const found = await check(page, drawer(null));
    expect(only(found, 'overlay-out'), describe(found)).toEqual([]);
  });

  /** A row's menu of 160 px hung from its button at x `left` in a phone's window. */
  const menu = (left: number): string =>
    overlay(
      `top: 120px; left: ${left}px; inline-size: 160px; padding: 4px 0`,
      '<div role="menu" aria-label="Actions for npm-internal"><div role="menuitem">Settings</div><div role="menuitem">Move to another project</div></div>',
    );

  test("R-UI-173 a menu of 160 px at x 300 in a window of 390 px is found past the window's edge; flipped to its button's right end it passes", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const out = only(await check(page, menu(300)), 'overlay-out');
    expect(
      out.map((f) => f.detail),
      describe(out),
    ).toEqual([
      expect.stringMatching(/^70 px past the window's right edge \(the window 390 x 844 px\)$/),
    ]);
    const flipped = await check(page, menu(214));
    expect(only(flipped, 'overlay-out'), describe(flipped)).toEqual([]);
  });

  /** A detail card of 358 px at x `left` in a phone's window, as the CDK placed an earlier build's. */
  const card = (left: number): string =>
    overlay(
      `top: 200px; left: ${left}px; inline-size: 358px; padding: 12px 16px`,
      '<quader-detail-popover-panel style="display: block">Build stamp 20261121.093050-11</quader-detail-popover-panel>',
    );

  test("R-UI-173 a detail card of 358 px at 0 px in a window of 390 px is found inside the window's gutter; at 16 px it passes", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const flush = only(await check(page, card(0)), 'overlay-out');
    expect(
      flush.map((f) => f.detail),
      describe(flush),
    ).toEqual([expect.stringMatching(/^16 px into the window's left gutter of 16 px \(the window 390 x 844 px\)$/)]);
    const kept = await check(page, card(16));
    expect(only(kept, 'overlay-out'), describe(kept)).toEqual([]);
  });

  /** A mark of 120 x 24 px at x `mark`, and its open details card of 358 x 640 px at x `left`. */
  const markWithCard = (mark: number, left: number): string =>
    `<button type="button" aria-expanded="true" aria-controls="details-1" style="position: absolute; top: 420px; left: ${mark}px; inline-size: 120px; block-size: 24px; padding: 0; border: 0">Not checked</button>` +
    overlay(
      `top: 16px; left: ${left}px; inline-size: 358px; block-size: 640px; box-sizing: border-box; padding: 12px 16px`,
      '<quader-detail-popover-panel id="details-1" style="display: block">The scan stopped at its limit.</quader-detail-popover-panel>',
    );

  test('R-UI-256 a details card over its button is found where a side of the button has room for it, and passes beside it and on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 1024, height: 768 });
    const over = only(await check(page, markWithCard(300, 300)), 'card-over-mark');
    expect(
      over.map((f) => f.detail),
      describe(over),
    ).toEqual([expect.stringMatching(/^the card covers 120 x 24 px of its button, with room for its 358 px on the right \(the window 1024 x 768 px\)$/)]);
    const beside = await check(page, markWithCard(300, 424));
    expect(only(beside, 'card-over-mark'), describe(beside)).toEqual([]);
    await page.setViewportSize({ width: 390, height: 844 });
    const phone = await check(page, markWithCard(16, 16));
    expect(only(phone, 'card-over-mark'), describe(phone)).toEqual([]);
  });

  /** A dialog of 36 rem whose body scrolls and holds `body`. */
  const dialog = (body: string): string =>
    overlay(
      'top: 40px; left: 50%; transform: translateX(-50%); inline-size: min(36rem, calc(100vw - 2rem)); max-block-size: calc(100vh - 80px); display: flex',
      `<div role="dialog" aria-label="Rules" style="display: flex; flex-direction: column; min-inline-size: 0; inline-size: 100%">
         <h2 style="margin: 0; padding: 24px 24px 8px">Rules</h2><div class="dialog-body" style="overflow: auto; padding: 8px 24px">${body}</div></div>`,
    );
  const wideTable =
    '<table style="inline-size: 900px"><tbody><tr><th scope="row">release-candidates</th><td>Allow</td><td>web-frontend/npm-internal</td></tr></tbody></table>';

  test("R-UI-173 R-UI-174 a table of 900 px in a dialog's body scrolls sideways at 1,024 px and is found; at 390 px it is found as a data table that does not stack", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1024, height: 768 });
    const wide = only(await check(page, dialog(wideTable)), 'sideways');
    expect(
      wide.map((f) => `${f.what}: ${f.detail}`),
      describe(wide),
    ).toEqual([
      expect.stringMatching(/^div\.dialog-body: the region scrolls \d+ px sideways in an overlay$/),
    ]);
    await page.setViewportSize({ width: 390, height: 844 });
    const phone = await check(page, dialog(wideTable));
    expect(only(phone, 'overlay-out'), describe(phone)).toEqual([]);
    expect(
      only(phone, 'sideways').map((f) => `${f.what}: ${f.detail}`),
      describe(phone),
    ).toEqual([
      expect.stringMatching(/^div\.dialog-body: the data table scrolls \d+ px sideways at 390 px: it stacks where its columns do not fit$/),
    ]);
  });

  test('R-UI-173 a code block that scrolls a long command in a dialog is allowed as in a page', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1024, height: 768 });
    const command = `<pre class="code-block" style="overflow-x: auto">docker pull localhost:4200/web-frontend/images/${'portal-'.repeat(30)}api:1.4.0</pre>`;
    const found = only(await check(page, dialog(command)), 'sideways');
    expect(found, describe(found)).toHaveLength(1);
    expect(judge('repository-settings-oci-local', found).defects).toEqual([]);
  });
});

test.describe('the panel that scrolls sideways (R-UI-173)', () => {
  // A panel of a phone's width (390 px less its gutters), and the containing block of what it places.
  const panel = 'main.content { inline-size: 358px; overflow-x: auto; position: relative; }';
  /** A line kept on one line, wider than the panel: what pushes it (as a `nowrap` line with its help sign did on `admin-ci` at 390 px in German, Q-UI-2374). */
  const line = '<p class="note"><span class="nowrap" style="white-space: nowrap">Jedes Token Ihres eigenen CI liest ein Repository, das Sie hier bestimmen</span></p>';
  const tabs = ['Overview', 'Issuers', 'Mappings', 'Tokens', 'Delegations', 'Provisioning', 'Accounts', 'Audit']
    .map((t) => `<button class="tab" style="flex: none; inline-size: 120px">${t}</button>`)
    .join('');
  /** How far an element reaches past the panel's right edge (run in the page). */
  const past = (page: Page, selector: string): Promise<number> =>
    page.$eval(selector, (el) => {
      const main = document.querySelector('main')!;
      return el.getBoundingClientRect().right - (main.getBoundingClientRect().left + main.clientWidth);
    });

  test('R-UI-173 the panel that scrolls sideways names what pushes it, not an element a box between them scrolls or clips', async ({ page }) => {
    // The tab strip scrolls its last tab and a box cuts its value, both further past the edge than the line that pushes the panel.
    await check(page, `<nav class="tab-strip" style="display: flex; overflow-x: auto">${tabs}</nav>
      <div class="cut" style="overflow: hidden"><span style="display: inline-block; inline-size: 700px">A value its box cuts</span></div>${line}`, panel);
    const m = await page.evaluate(panelOverflow);
    expect(await past(page, '.tab:last-child')).toBeGreaterThan(m.offender?.overflowX ?? Infinity);
    expect(await past(page, '.cut > span')).toBeGreaterThan(m.offender?.overflowX ?? Infinity);
    expect(panelSideways(m)).toEqual({
      check: 'sideways',
      what: 'p.note > span.nowrap',
      text: '',
      detail: expect.stringMatching(/^the content is \d+ px wider than the panel; its widest element reaches \d+ px past the edge$/),
      count: 1,
    });
    // A box placed `absolute` escapes a box that clips below its containing block, and pushes the panel; one whose containing block
    // clips is held.
    const placed = (cut: string): string =>
      `<div class="cut" style="overflow: hidden${cut}"><span class="placed" style="position: absolute; left: 0; inline-size: 800px">placed</span></div>${line}`;
    await check(page, placed(''), panel);
    expect(panelSideways(await page.evaluate(panelOverflow))?.what).toBe('div.cut > span.placed');
    await check(page, placed('; position: relative'), panel);
    expect(panelSideways(await page.evaluate(panelOverflow))?.what).toBe('p.note > span.nowrap');
    // A panel that fits has no finding.
    await check(page, '<p>fits</p>', panel);
    expect(panelSideways(await page.evaluate(panelOverflow))).toBeNull();
  });
});

test.describe('a data table at a phone\'s width (R-UI-174)', () => {
  /** A region that scrolls sideways and holds `inner`. */
  const region = (inner: string, cls = 'scroll'): string => `<div class="${cls}" style="overflow-x: auto">${inner}</div>`;
  const table = (cls = 'data'): string =>
    `<table class="${cls}" style="inline-size: 600px"><caption>Members</caption><tbody><tr><th scope="row">priya</th><td>Manual</td></tr></tbody></table>`;

  test("R-UI-174 a data table that scrolls in its region at 390 px is found; a README's table, a code block and a table that fits are not", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const found = only(await check(page, region(table())), 'sideways');
    expect(
      found.map((f) => `${f.what} "${f.text}": ${f.detail}`),
      describe(found),
    ).toEqual([
      expect.stringMatching(/^div\.scroll "Members": the data table scrolls \d+ px sideways at 390 px: it stacks where its columns do not fit$/),
    ]);
    const readme = await check(page, `<div class="readme">${region(table(''), 'readme-table')}</div>`);
    expect(only(readme, 'sideways'), describe(readme)).toEqual([]);
    const docs = await check(page, region(table(''), 'table-wrap'));
    expect(only(docs, 'sideways'), describe(docs)).toEqual([]);
    const code = await check(page, `<pre class="code-block" style="overflow-x: auto">docker pull localhost:4200/${'portal-'.repeat(30)}api</pre>`);
    expect(only(code, 'sideways'), describe(code)).toEqual([]);
    const fits = await check(page, region(table().replace('600px', '300px')));
    expect(only(fits, 'sideways'), describe(fits)).toEqual([]);
  });
});

test.describe('a text cut by the box that holds it (R-UI-173)', () => {
  /**
   * A version's facts as one line of `.dot-separated` (_controls.scss) in a column of 220 px: the version, then when it was published,
   * a part that wraps inside itself. Before 3d3fd6618 (2026-11-19) a part had no `padding-inline-start` and no `text-indent`: its
   * second line started under the clip that hides each line's first dot, and lost its first letters ("ov 18, 2026").
   */
  const facts =
    '<div style="inline-size: 220px"><span class="dot-separated"><span translate="no">4.0.1</span><span>published 4 minutes ago (Nov 18, 2026, 1:29:28 PM)</span></span></div>';
  const before = '.dot-separated > * { padding-inline-start: 0; text-indent: 0; }';

  test("R-UI-173 a part's second line under the clip of its line of facts is found", async ({
    page,
  }) => {
    const found = only(await check(page, facts, before, true), 'cut');
    expect(
      found.map((f) => f.detail),
      describe(found),
    ).toEqual([
      expect.stringMatching(
        /^a line of its text starts \d+ px left of where span\.dot-separated shows it, and loses its first letters$/,
      ),
    ]);
  });

  test("R-UI-173 with the app's stylesheet the part's lines start where the clip shows them, and pass", async ({
    page,
  }) => {
    const found = await check(page, facts, '', true);
    expect(only(found, 'cut'), describe(found)).toEqual([]);
  });

  test('R-UI-173 a text cut with an ellipsis (clipped is its check) and a text in a region that scrolls are not cut', async ({
    page,
  }) => {
    const long = 'sha256:b2b6838dabe5159c6022b1f94626ab13d2615ce27c554a7b94b7cc3d4b20cf0a';
    const found = await check(
      page,
      `<div style="inline-size: 200px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap">${long}</div>` +
        `<div style="inline-size: 200px; overflow-x: auto; white-space: nowrap">${long}</div>`,
    );
    expect(only(found, 'cut'), describe(found)).toEqual([]);
    const bare = await check(
      page,
      `<div style="inline-size: 200px; overflow: hidden; white-space: nowrap">${long}</div>`,
    );
    expect(only(bare, 'cut'), describe(bare)).toHaveLength(1);
  });
});

test.describe('a separator drawn by CSS at the start of a line (R-UI-171)', () => {
  /**
   * A malware find's place and time as before 4c4486c62 (2026-11-23): the repositories, then "· found 1 hour ago" with the dot of
   * `.dot-before`, in a cell as wide as the repositories and a little more, so that the time wrapped and its dot started the line.
   */
  const find = (room: string): string =>
    `<div class="cell"><span class="find-where"><a href="#" translate="no" style="white-space: nowrap">web-frontend/assets-quarantine</a>` +
    ` <span class="dot-before">found <span>1 hour ago</span></span></span></div>` +
    `<script>{ const a = document.querySelector('.cell a').getBoundingClientRect(); document.querySelector('.cell').style.inlineSize = ${room}; }</script>`;

  test('R-UI-171 the dot before "found 1 hour ago" at the start of the wrapped line is found', async ({
    page,
  }) => {
    const found = only(await check(page, find("a.width + 30 + 'px'"), '', true), 'separator-start');
    expect(
      found.map((f) => f.detail),
      describe(found),
    ).toEqual([
      expect.stringMatching(
        /^the separator "·" starts a line at y \d+; what it follows \("web-frontend\/assets-quarantine"\) ends on the line at y \d+$/,
      ),
    ]);
  });

  test('R-UI-171 the same find on one line, the place and the time a line each, and a wrapped line of facts whose dots the clip hides pass', async ({
    page,
  }) => {
    const wide = await check(page, find("'600px'"), '', true);
    expect(only(wide, 'separator-start'), describe(wide)).toEqual([]);
    const lines = await check(
      page,
      '<div style="inline-size: 240px"><span style="display: block"><a href="#">web-frontend/assets-quarantine</a></span><span style="display: block">found 1 hour ago</span></div>',
      '',
      true,
    );
    expect(only(lines, 'separator-start'), describe(lines)).toEqual([]);
    const facts = await check(
      page,
      '<div style="inline-size: 160px"><span class="dot-separated"><span>4.0.1</span><span>web-frontend</span><span>npm-internal</span><span>4 minutes ago</span></span></div>',
      '',
      true,
    );
    expect(only(facts, 'separator-start'), describe(facts)).toEqual([]);
    // The fixture wraps: three lines of facts, so their first dots are those the clip hides.
    expect(
      await page.locator('.dot-separated').evaluate((el) => el.getBoundingClientRect().height),
    ).toBeGreaterThan(40);
  });
});

test.describe("the side bar's navigation does not scroll by itself (R-UI-215)", () => {
  /** The shell's side bar as `_shell.scss` lays it out: a column of the window's height whose navigation takes the room left. */
  const sidebar = (entries: number): string =>
    `<aside class="sidebar" style="position: fixed; inset: 0 auto 0 0; inline-size: 15rem; display: flex; flex-direction: column">
       <nav aria-label="Admin area" style="flex: 1 1 auto; min-block-size: 0; overflow-y: auto"><ul>${Array.from(
         { length: entries },
         (_, i) => `<li style="block-size: 32px"><a href="#">Entry ${i}</a></li>`,
       ).join('')}</ul></nav>
       <div class="sidebar-foot" style="block-size: 48px">Collapse sidebar</div>
     </aside>`;
  test("R-UI-215 a navigation taller than the side bar is found; one that fits, the page's own scroll and no side bar are not", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    const found = async (body: string): Promise<LayoutFinding[]> => {
      await page.setContent(`<!doctype html><html lang="en"><head><style>${base}</style></head><body>${body}</body></html>`);
      return page.evaluate(sidebarScroll);
    };
    const tall = await found(sidebar(40));
    expect(
      tall.map((f) => f.detail.replace(/\d[\d,]*/g, 'N')),
      describe(tall),
    ).toEqual(["the side bar's navigation scrolls N px of its own (N px high); only the group of the current page starts open"]);
    expect(await found(sidebar(12))).toEqual([]);
    expect(await found(`<main class="content" style="block-size: 600px; overflow: auto"><p style="block-size: 3000px">The page</p></main>`)).toEqual([]);
  });
});

test.describe('one scrollbar per page (R-UI-215)', () => {
  /** A page whose `main.content` is the shell's panel, the one thing that scrolls, 600 px high; measured by `innerScroll`. */
  async function scrolls(
    page: Page,
    body: string,
    css = '',
    withShared = false,
  ): Promise<LayoutFinding[]> {
    await page.setContent(
      `<!doctype html><html lang="en"><head><style>${withShared ? shared() : base}</style><style>${fonts}${css}</style>` +
        `<style>html, body { block-size: 100%; margin: 0; } main.content { position: relative; block-size: 600px; overflow: auto; padding: 24px; box-sizing: border-box; }</style></head>` +
        `<body><main class="content">${body}</main></body></html>`,
    );
    await page.evaluate(() => document.fonts.ready);
    return page.evaluate(innerScroll);
  }
  const rows = (
    n: number,
    cell = (i: number): string => `<th scope="row">image-${i}</th><td>${i} tags</td>`,
  ): string => Array.from({ length: n }, (_, i) => `<tr>${cell(i)}</tr>`).join('');
  /**
   * A list as `<quader-data-table>` writes it, with a row opened under the first that holds a second list of 30 tags; `capped`, each
   * list's room has the height cap and the scroll the data table had before R-UI-215.
   */
  const owners = (capped: boolean): string => {
    const room = capped ? ' style="max-block-size: 400px; overflow: auto"' : '';
    return `<div class="quader-data-table"><div class="table-frame"><div class="table-scroll"${room}><table class="data">
       <thead><tr><th scope="col">Image</th><th scope="col">Tags</th></tr></thead>
       <tbody><tr><th scope="row">chart-render-kit</th><td>103 tags</td></tr>
       <tr class="expansion"><td colspan="2"><div class="quader-data-table"><div class="table-frame"><div class="table-scroll"${room}><table class="data">
         <thead><tr><th scope="col">Tag</th><th scope="col">Size</th></tr></thead><tbody>${rows(30, (i) => `<th scope="row">1.${i}.0</th><td>8.7 MiB</td>`)}</tbody></table></div></div></div></td></tr>
       ${rows(30)}</tbody></table></div></div></div>`;
  };

  test("R-UI-215 the owner's picture: a list's own region and the opened image's region in it are found, two scrollbars beside the page's", async ({
    page,
  }) => {
    const found = await scrolls(page, owners(true));
    expect(
      found.map((f) => f.detail.replace(/\d[\d,]*/g, 'N')),
      describe(found),
    ).toEqual([
      'scrolls N px of its own in the page (N px high, no frame); the page scrolls instead',
      'scrolls N px inside div.table-scroll, which scrolls too',
    ]);
  });

  test("R-UI-215 the same lists with the app's stylesheet scroll with the page: nothing scrolls by itself", async ({
    page,
  }) => {
    const found = await scrolls(page, owners(false), '', true);
    expect(found, describe(found)).toEqual([]);
    // The page holds them and scrolls: the one scrollbar.
    expect(
      await page.evaluate(
        () =>
          document.querySelector('main')!.scrollHeight >
          document.querySelector('main')!.clientHeight,
      ),
    ).toBe(true);
  });

  const boxed = (style: string): string =>
    `<div class="box" tabindex="0" role="region" aria-label="Points" style="overflow-y: auto; ${style}"><table class="data"><tbody>${rows(40)}</tbody></table></div>`;
  test('R-UI-215 a framed box of 18 rem passes; at 30 rem, without its frame or inside another box that scrolls it is found', async ({
    page,
  }) => {
    expect(await scrolls(page, boxed('max-block-size: 18rem; border: 1px solid #ccc'))).toEqual([]);
    const tall = await scrolls(page, boxed('max-block-size: 30rem; border: 1px solid #ccc'));
    expect(
      tall.map((f) => f.detail),
      describe(tall),
    ).toEqual([expect.stringMatching(/framed, above the 384 px of a boxed list/)]);
    const bare = await scrolls(page, boxed('max-block-size: 18rem'));
    expect(
      bare.map((f) => f.detail),
      describe(bare),
    ).toEqual([expect.stringMatching(/no frame/)]);
    const nested = await scrolls(
      page,
      `<div class="outer" style="max-block-size: 20rem; overflow: auto; border: 1px solid #ccc">${boxed('max-block-size: 18rem; border: 1px solid #ccc')}<p style="block-size: 30rem">More</p></div>`,
    );
    expect(
      nested.map((f) => f.detail),
      describe(nested),
    ).toEqual([expect.stringMatching(/inside div\.outer, which scrolls too/)]);
  });

  const column = (inner: string): string =>
    `<div style="display: grid; grid-template-columns: 15rem 1fr; gap: 32px; align-items: start">
       <div class="side" style="position: sticky; top: 0; max-block-size: 30rem; overflow-y: auto">${inner}</div>
       <article style="block-size: 3000px">The page</article>
     </div>`;
  const entries = Array.from({ length: 60 }, (_, i) => `<li><a href="#">Entry ${i}</a></li>`).join(
    '',
  );
  test('R-UI-215 a navigation column that sticks beside the page keeps its scroll; a side column that is no navigation is found', async ({
    page,
  }) => {
    expect(
      await scrolls(page, column(`<nav aria-label="Contents"><ul>${entries}</ul></nav>`)),
    ).toEqual([]);
    expect(
      await scrolls(page, column(`<ul role="tree" aria-label="Documentation">${entries}</ul>`)),
    ).toEqual([]);
    const preview = await scrolls(page, column(`<h2>Preview</h2><ul>${entries}</ul>`));
    expect(
      preview.map((f) => f.what),
      describe(preview),
    ).toEqual([expect.stringMatching(/div\.side$/)]);
  });

  test('R-UI-215 an overlay keeps one scroll; a block that scrolls inside it is found', async ({
    page,
  }) => {
    const lines = Array.from({ length: 40 }, (_, i) => `line ${i}`).join('\n');
    const dialog = (pre: string): string =>
      `<p>The page</p><div class="cdk-overlay-container" style="position: fixed; inset: 0"><div class="cdk-overlay-pane" style="position: absolute; inset: 40px">
         <div class="dialog-body" style="max-block-size: 300px; overflow: auto"><pre style="overflow: auto; ${pre}">${lines}</pre><p style="block-size: 400px">More</p></div>
       </div></div>`;
    expect(await scrolls(page, dialog(''))).toEqual([]);
    const nested = await scrolls(page, dialog('max-block-size: 14rem'));
    expect(
      nested.map((f) => f.detail),
      describe(nested),
    ).toEqual([
      expect.stringMatching(/^scrolls \d+ px inside div\.dialog-body, which scrolls too$/),
    ]);
  });

  test('R-UI-215 a text area with a long value is a field and no finding', async ({ page }) => {
    const found = await scrolls(
      page,
      `<textarea rows="4" aria-label="Keys">${Array.from({ length: 80 }, (_, i) => `key ${i}`).join('\n')}</textarea>`,
    );
    expect(found, describe(found)).toEqual([]);
  });

  test("R-UI-215 a list of a format's settings that scrolls is found, framed and short as it is; one with a row per entry is not", async ({
    page,
  }) => {
    const entries = ['*.json', '*.safetensors', '*.txt', '*.model', '*.jinja'].join('\n');
    const found = await scrolls(page, `<textarea class="area-grow" rows="3" aria-label="Files to download ahead">${entries}</textarea>`);
    expect(
      found.map((f) => f.detail.replace(/\d[\d,]*/g, 'N')),
      describe(found),
    ).toEqual(['scrolls N px of its own although it grows with its lines (N px high)']);
    const grown = await scrolls(page, `<textarea class="area-grow" rows="5" aria-label="Files to download ahead">${entries}</textarea>`);
    expect(grown, describe(grown)).toEqual([]);
  });
});

test.describe('no text turns the order in which a page shows it (R-UI-14180)', () => {
  test('R-UI-14180 a control in a text, a title, a name and the tab is found; its sign, right-to-left prose with marks and a README pass', async ({ page }) => {
    const measure = async (title: string, body: string): Promise<string[]> => {
      await page.setContent(`<!doctype html><html lang="en"><head><title>${title}</title></head><body><main>${body}</main></body></html>`);
      const found = await page.evaluate(directionControl);
      return found.map((f) => `${f.what}: ${/U\+[0-9A-F]+/.exec(f.detail)?.[0]} x${f.count}`);
    };
    expect(
      await measure(
        'a\u2067b',
        '<p class="a">x\u202ey</p><p class="a">x\u202ey</p><p title="x\u2066y">z</p><button aria-label="12\u200f34">z</button><p class="b">\u05d0\u202e\u05d1</p><p class="c">a\u2028b</p>',
      ),
    ).toEqual(['main > p.a: U+202E x2', 'main > p.b: U+202E x1', 'main > p.c: U+2028 x1', 'main > p (title): U+2066 x1', 'main > button (aria-label): U+200F x1', "html (the tab's title): U+2067 x1"]);
    expect(await measure('a[RLI]b', '<p>x[RLO]y</p><p>\u0661\u200f/\u0662</p><p>\u05d0\u200f!</p><p>a\u200bb</p><div class="readme"><p>x\u202ey</p></div>')).toEqual([]);
  });
});

test.describe('a hash is a detail (R-UI-283)', () => {
  /** A page of the given body, measured by `hashPrimary`. */
  async function hashes(page: Page, body: string): Promise<LayoutFinding[]> {
    await page.setContent(
      `<!doctype html><html lang="en"><head><style>${base}</style><style>${fonts}</style></head><body><main class="content">${body}</main></body></html>`,
    );
    return page.evaluate(hashPrimary);
  }
  const commit = '4f2a9c1d3e5b7a90c2d4e6f8a1b3c5d7e9f0a2b4';

  test("R-UI-283 the owner's picture: a model's commits named by their short hash, in a row's name and in a heading, are found", async ({
    page,
  }) => {
    const found = await hashes(
      page,
      `<h1><code title="${commit}">${commit.slice(0, 12)}</code></h1>
       <table class="data"><tbody><tr><th scope="row"><a href="/c"><code>${commit.slice(0, 12)}</code></a> <span class="badge">main</span></th><td>4.2 GiB</td></tr></tbody></table>`,
    );
    expect(
      found.map((f) => [f.what, f.detail.replace(/ outside.*/, '')]),
      describe(found),
    ).toEqual([
      ['main.content > h1 > code', 'shows the hash "4f2a9c1d3e5b"'],
      ['tr > th > a > code', 'shows the hash "4f2a9c1d3e5b"'],
    ]);
  });

  test('R-UI-283 each shape of a hash is found: a digest with its algorithm, an SRI, hex in either case, a cut one, a key fingerprint, an image\'s commit tag', async ({
    page,
  }) => {
    const shapes = [
      `sha256:${commit.slice(0, 12)}`,
      'sha512-Zm9vYmFyYmF6cXV4',
      commit,
      '3AA5C34371567BD2',
      '4f2a9c1…',
      'ABCD 1234 EF56 7890 1A2B',
      'ab:cd:ef:01:23:45:67:89:ab',
      'SHA256:uNiVztksCsDhcc0u9e8BujQXVUpKZIDTMczCvj3tD2s',
      // An image's commit tag (formats/oci.md Q-OCI-356): the prefix says that seven digits are a hash, digits alone too.
      'sha-4f2a9c1',
      'sha-1234567',
      `sha-${commit}`,
    ];
    const found = await hashes(page, shapes.map((s, i) => `<p class="s${i}">Key <span>${s}</span></p>`).join(''));
    expect(
      found.map((f) => f.what),
      describe(found),
    ).toEqual(shapes.map((_, i) => `main.content > p.s${i} > span`));
  });

  test('R-UI-283 a digest shown in pieces is read whole: the downloads row named by a cut digest is found, a version and a path in pieces are not', async ({
    page,
  }) => {
    // The break helpers' markup (break-parts.ts): a span per piece and a <wbr> after each. A cut digest whose twelve hex digits hold no
    // letter is no hash in either piece.
    const pieces = (tag: string, parts: readonly string[]): string =>
      `<${tag}>${parts.map((p) => `<span class="piece">${p}</span><wbr>`).join('')}</${tag}>`;
    const found = await hashes(
      page,
      `<ul class="dl-rows">
         <li class="dl-row"><span class="dl-name">library/ubuntu</span> <span class="dl-detail">${pieces('quader-version-text', ['sha256:', '202612051230'])}</span></li>
         <li class="dl-row"><span class="dl-name">web/app</span> <span class="dl-detail">${pieces('quader-version-text', ['12.0.0-rc.', '3+build.', '20261124.1842'])}</span></li>
         <li class="dl-row"><span class="dl-name">${pieces('quader-parts-text', ['portal/', 'images/', 'checkout-service'])}</span></li>
       </ul>`,
    );
    expect(
      found.map((f) => [f.what, f.detail.replace(/ outside.*/, '')]),
      describe(found),
    ).toEqual([['ul.dl-rows > li.dl-row > span.dl-detail > quader-version-text', 'shows the hash "sha256:202612051230"']]);
  });

  test('R-UI-283 a hash in a detail place, in a URL, in a name the user gave or in the query echoed back is no finding, and neither is text that only looks like hex', async ({
    page,
  }) => {
    const found = await hashes(
      page,
      `<details open><summary>Technical details</summary><dl><dt>Commit</dt><dd><code>${commit}</code></dd></dl></details>
       <quader-disclosure><div class="collapse-region open"><div><div class="body"><code>sha256:${commit}</code></div></div></div></quader-disclosure>
       <section data-detail><dl><dt>Digest</dt><dd><code>${commit}</code></dd></dl></section>
       <dl><dt>Request ID</dt><dd><span data-not-hash><code>4b1e7c9a2f6d40e8b3a5c7d9e1f20a64</code></span></dd></dl>
       <div class="detail-popover"><code>${commit}</code></div>
       <quader-tooltip><span class="inner">${commit}</span></quader-tooltip>
       <pre class="code-block">huggingface-cli download acme/llama --revision ${commit}</pre>
       <p>Pull https://quader.example/v2/web/app/manifests/sha256:${commit} by its address</p>
       <p>What you may read that matches “sha256:${commit}”.</p><p>Was Sie lesen dürfen und zu „${commit}“ passt.</p>
       <p>The image's tags: <span>main-${commit.slice(0, 12)}</span>, <span>sha-4f2a9c1-amd64</span>, <span>SHA-4f2a9c1</span>, <span>sha-4f2a9c</span>, <span>v0.0.0-20261211-${commit.slice(0, 12)}</span>, <span>1.0.0+${commit.slice(0, 12)}</span></p>
       <p>Run <span>7c9e6679-7425-40de-944b-e07fc1f90ae7</span>, stored 2026-12-11, <span>123456789012345</span> bytes, <span>Deadbeefcafe12</span>, <span>a1b2c3</span></p>`,
    );
    expect(found, describe(found)).toEqual([]);
  });

  test("R-UI-283 a hash as a step of a path in a link's or a button's text or name is found; the same path as a value, or a file named after it, is not", async ({
    page,
  }) => {
    // Conan's tab Files until CONAN-10: every file a link whose text was its stored path, a recipe revision and a package ID among its
    // steps (Q-UI-2567). The check passed it, since a hex run joined to a word by `/` was read as a part of a name.
    const rrev = '8f3a1c9e0b2d4e6f8a7c6b5d4e3f2a1b';
    const pkg = 'c0ffee12ab34cd56ef78ab90cd12ef34ab56cd78';
    const found = await hashes(
      page,
      `<table class="data"><tbody>
         <tr class="link"><td><a href="/f">acme-net/2.4.1/_/_/${rrev}/export/conanfile.py</a></td><td>1.2 KiB</td></tr>
         <tr class="button"><td><button type="button" class="link-button">acme-net/2.4.1/_/_/${rrev}/package/${pkg}</button></td></tr>
         <tr class="named"><td><button type="button" aria-label="Download ${rrev}/conaninfo.txt">⤓</button></td></tr>
         <tr class="tag"><td><a href="/t">portal/web/sha-4f2a9c1</a></td></tr>
       </tbody></table>
       <p class="value">Stored at <code>acme-net/2.4.1/_/_/${rrev}/export/conanfile.py</code></p>
       <p class="url"><a href="/u">https://center2.conan.io/v2/conans/zlib/1.3.1/_/_/revisions/${rrev}/files</a></p>
       <p class="file"><a href="/b">builds/${rrev.slice(0, 12)}.tar.gz</a> <a href="/t">main-${rrev.slice(0, 12)}/app</a></p>`,
    );
    expect(
      found.map((f) => [f.what, f.detail.replace(/,? (for a screen reader, )?outside.*/, '')]),
      describe(found),
    ).toEqual([
      ['tbody > tr.link > td > a', `shows the hash "${rrev.slice(0, 24)}"`],
      ['tbody > tr.button > td > button.link-button', `shows the hash "${rrev.slice(0, 24)}"`],
      ['tbody > tr.tag > td > a', 'shows the hash "sha-4f2a9c1"'],
      ['tbody > tr.named > td > button (aria-label)', `is named by the hash "${rrev.slice(0, 24)}"`],
    ]);
  });

  test("R-UI-283 a gem's file whose name ends in a content address is found as a link, a text and a name; its label, its details, its address and a date as a version are not", async ({
    page,
  }) => {
    // The tab Files of prometheus-client-mmap 1.9.0 read six of its nine links so: the check left a hex run after a `-` alone, and
    // eight digits were too few for it.
    const file = 'prometheus-client-mmap-1.9.0-a6fa4896.gem';
    const found = await hashes(
      page,
      `<table class="data"><tbody>
         <tr class="link"><th scope="row"><a href="/c/gems/${file}">gems/${file}</a></th></tr>
         <tr class="text"><th scope="row"><span>acme-1.0.rc1-0123456789abcdef.gemspec.rz</span></th></tr>
         <tr class="named"><td><button type="button" aria-label="Checksums of gems/${file}">⤓</button></td></tr>
         <tr class="label"><th scope="row"><a href="/c/gems/${file}">arm64-darwin, Ruby 4.0</a><div class="detail-popover"><code>${file}</code></div></th></tr>
         <tr class="own"><th scope="row"><a href="/a">gems/acme-20251224.gem</a> <a href="/b">gems/acme-1.0-java.gem</a> <a href="/d">builds/acme-1.0-a6fa4896.zip</a></th></tr>
       </tbody></table>
       <p class="url">https://quader.example/files/platform/gems/gems/${file}</p>`,
    );
    expect(
      found.map((f) => [f.what, f.detail.replace(/,? (for a screen reader, )?outside.*/, '')]),
      describe(found),
    ).toEqual([
      ['tbody > tr.link > th > a', 'shows the hash "a6fa4896"'],
      ['tbody > tr.text > th > span', 'shows the hash "0123456789abcdef"'],
      ['tbody > tr.named > td > button (aria-label)', 'is named by the hash "a6fa4896"'],
    ]);
  });

  test('R-UI-283 a summary of a disclosure is not a detail: a hash in the line that opens it is found', async ({ page }) => {
    const found = await hashes(
      page,
      `<details><summary>Commit <code>${commit.slice(0, 12)}</code></summary><p>${commit}</p></details>`,
    );
    expect(
      found.map((f) => f.what),
      describe(found),
    ).toEqual(['main.content > details > summary > code']);
  });

  test('R-UI-283 a name a screen reader speaks is read: a hash in an aria-label, an alt or visually hidden text is found, in a detail, a title, a hidden tab or a tooltip\'s description it is not', async ({
    page,
  }) => {
    const short = commit.slice(0, 12);
    const found = await hashes(
      page,
      `<table class="data"><tbody><tr><th scope="row">main</th><td><button type="button" class="row-button" aria-label="${short}: Download">⌘</button></td></tr></tbody></table>
       <p class="pic"><img alt="Commit ${short}" width="8" height="8" src="data:image/gif;base64,R0lGODlhAQABAAAAACw="></p>
       <p class="sr"><a href="/c">Open<span class="visually-hidden"> ${short}</span></a></p>
       <section data-detail><button type="button" aria-label="Copy ${commit}">copy</button></section>
       <p class="tip"><code title="${commit}">main</code></p>
       <div class="tabs"><div role="tabpanel" inert style="visibility: hidden"><button type="button" aria-label="${short}: Pull">p</button></div></div>
       <div class="cdk-describedby-message-container cdk-visually-hidden"><div>Commit ${commit}</div></div>`,
    );
    expect(
      found.map((f) => [f.what, f.detail]),
      describe(found),
    ).toEqual([
      ['tbody > tr > td > button.row-button (aria-label)', `is named by the hash "${short}" for a screen reader, outside a detail`],
      ['main.content > p.pic > img (alt)', `is named by the hash "${short}" for a screen reader, outside a detail`],
      ['main.content > p.sr > a > span.visually-hidden (visually hidden text)', `is named by the hash "${short}" for a screen reader, outside a detail`],
    ]);
  });

  test("R-UI-283 a detail place's own list, heading and link are no detail: a key's fingerprint as a column of the tab Details is found", async ({
    page,
  }) => {
    // The Terraform repository's signing keys as the tab Details showed them (LO-142): the fingerprint the row's name, the key ID a
    // column; a Debian repository's keys in the body of their disclosure; a heading and a link of a Details tab.
    const fingerprint = 'ABCD 1234 EF56 7890 1A2B 3C4D 5E6F 7A8B 9C0D 1E2F';
    const found = await hashes(
      page,
      `<div class="repository-details" data-detail><table class="data"><tbody><tr><th scope="row"><code>${fingerprint}</code></th>` +
        `<td><code>3AA5C34371567BD2</code></td><td>Primary</td></tr></tbody></table>` +
        `<h2>Commit ${commit.slice(0, 12)}</h2><p><a href="/c">${commit}</a></p></div>` +
        `<quader-disclosure><div class="collapse-region open"><div><div class="body"><table class="data"><tbody><tr>` +
        `<td class="keys"><code>${fingerprint}</code></td></tr></tbody></table></div></div></div></quader-disclosure>`,
    );
    expect(
      found.map((f) => f.what),
      describe(found),
    ).toEqual([
      'tbody > tr > th > code',
      'tbody > tr > td > code',
      'main.content > div.repository-details > h2',
      'main.content > div.repository-details > p > a',
      'tbody > tr > td.keys > code',
    ]);
  });

  test("R-UI-283 a detail place inside a cell is the place, and an artifact's own text is quoted: a find's digest in the row it opens, a key's fingerprint in its card and an image's label are no finding", async ({
    page,
  }) => {
    const found = await hashes(
      page,
      `<table class="data"><tbody><tr><th scope="row">inventory-0.3.0.tgz</th><td>Malware found</td></tr>` +
        `<tr class="expansion"><td colspan="2"><div class="find-detail" data-detail><p>SHA-256 <code>${commit}${commit.slice(0, 24)}</code></p></div></td></tr>` +
        `</tbody></table>` +
        `<div data-detail><table class="data"><tbody><tr><th scope="row">Created 14.12.2026</th><td><div class="detail-popover">` +
        `<dl><dt>Fingerprint</dt><dd><code>${commit}</code></dd></dl></div></td></tr></tbody></table></div>` +
        // An image's label as its author wrote it: the screen quotes the value, it names nothing by it.
        `<div data-detail><table class="data"><tbody><tr><th scope="row"><code>org.opencontainers.image.revision</code></th>` +
        `<td data-quoted><span>${commit}</span></td></tr></tbody></table></div>`,
    );
    expect(found, describe(found)).toEqual([]);
  });
});

test.describe('a page that loads has its spinner in the middle and does not scroll (R-UI-252)', () => {
  /** The shell's panel, 600 px high, with the app's own stylesheet: the rule that sets a page's load into the panel is under test. */
  async function loads(page: Page, body: string): Promise<LayoutFinding[]> {
    await page.setViewportSize({ width: 1024, height: 700 });
    await page.setContent(
      `<!doctype html><html lang="en"><head><style>${shared()}</style><style>${fonts}</style>` +
        `<style>html, body { block-size: 100%; margin: 0; } main.content { position: relative; display: flex; flex-direction: column; ` +
        `block-size: 600px; overflow: auto; padding: 24px 32px; box-sizing: border-box; } .quader-loading { animation: none !important; }</style></head>` +
        `<body><main class="content">${body}</main></body></html>`,
    );
    await page.evaluate(() => document.fonts.ready);
    return page.evaluate(loadingPlace);
  }
  const load = (cls = 'quader-loading quader-loading-page'): string =>
    `<quader-loading class="${cls}" role="status"><span class="quader-spinner quader-spinner-page"><svg viewBox="0 0 64 64"></svg></span>` +
    `<span class="quader-loading-text">Loading your account.</span></quader-loading>`;
  const screen = (inner: string): string =>
    `<quader-profile><h1>Profile</h1><nav class="tab-nav" style="block-size: 40px">Tabs</nav>${inner}</quader-profile><quader-legal-footer>Imprint</quader-legal-footer>`;

  test('R-UI-252 a page whose whole content loads has its spinner in the middle of what stands below its tabs, and nothing scrolls', async ({
    page,
  }) => {
    const found = await loads(page, screen(load()));
    expect(found, describe(found)).toEqual([]);
    // An error that stays above while the page tries again moves the middle down with it.
    const failed = await loads(
      page,
      screen(
        `<div data-testid="error-notice" style="block-size: 120px">Unavailable</div>${load()}`,
      ),
    );
    expect(failed, describe(failed)).toEqual([]);
    // A view inside its page's host (a package's page), and a screen routed inside a frame, take the same place.
    const view = await loads(
      page,
      screen(`<quader-package-detail-view>${load()}</quader-package-detail-view>`),
    );
    expect(view, describe(view)).toEqual([]);
  });

  test("R-UI-252 a page's load at the top left, as before, is found; so is a page that scrolls while it loads", async ({
    page,
  }) => {
    const top = await loads(
      page,
      screen(
        load('quader-loading quader-loading-page" style="flex: none; align-items: flex-start'),
      ),
    );
    expect(
      top.map((f) => f.check),
      describe(top),
    ).toEqual(['loading-place']);
    // Set into the panel's end as one try did (2026-11-26): its own height, at the bottom over the legal line.
    const low = await loads(
      page,
      screen(
        load(
          'quader-loading quader-loading-page" style="position: absolute; inset-inline: 0; inset-block-end: 0',
        ),
      ),
    );
    expect(
      low.map((f) => f.check),
      describe(low),
    ).toEqual(['loading-place']);
    const tall = await loads(page, screen(`${load()}<div style="block-size: 2000px"></div>`));
    expect(
      tall.map((f) => f.check),
      describe(tall),
    ).toContain('loading-scroll');
    // An error above the load that is taller than the panel (a German notice at 390 px) scrolls for itself, not for the load.
    const long = await loads(
      page,
      screen(
        `<div data-testid="error-notice" style="block-size: 700px">Unavailable</div>${load()}`,
      ),
    );
    expect(
      long.map((f) => f.check),
      describe(long),
    ).not.toContain('loading-scroll');
  });

  test('R-UI-252 the first paint stands in the middle of the window, and a list that loads in its table is no page load', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1024, height: 700 });
    await page.setContent(
      `<!doctype html><html lang="en"><head><style>${shared()}</style><style>${fonts} .quader-loading { animation: none !important; }</style></head>` +
        `<body>${load('quader-boot quader-loading quader-loading-page')}</body></html>`,
    );
    const boot = await page.evaluate(loadingPlace);
    expect(boot, describe(boot)).toEqual([]);
    const table = await loads(
      page,
      screen(
        `<quader-data-table>${load('quader-loading quader-loading-page table-status')}</quader-data-table>`,
      ),
    );
    expect(table, describe(table)).toEqual([]);
  });
});

test.describe('the legal bar keeps the imprint and the privacy notice on one line (R-UI-226)', () => {
  // The bar of the main application as its component draws it, from the mixins of _legal-bar.scss, with the German texts, the longest.
  let barCss: string | null = null;
  const css = (): string =>
    (barCss ??= compileString(
      `@use 'tokens'; @use 'legal-bar';
       quader-legal-bar { display: block; }
       .legal-bar { @include legal-bar.frame; }
       .legal-bar-line { @include legal-bar.line; }
       ul { @include legal-bar.items; }
       .support-note { @include legal-bar.note; }
       .support-note + .legal-links { @include legal-bar.after-note; }`,
      { loadPaths: [join(web, 'src', 'styles')] },
    ).css);
  const bar = (width: number): string =>
    `<div style="inline-size: ${width}px"><quader-legal-bar><div class="legal-bar"><div class="legal-bar-line">` +
    `<a class="support-note" href="#">Professioneller Support für Quader: guided-traffic.com</a>` +
    `<nav class="legal-links"><ul><li><a href="#">Impressum</a></li><li><a href="#">Datenschutzhinweise</a></li></ul></nav>` +
    `</div></div></quader-legal-bar></div>`;

  test('R-UI-226 the bar on one line passes, and wrapped between the note and the legal links it passes with the hairline clipped', async ({
    page,
  }) => {
    const wide = await check(page, bar(900), css());
    expect(only(wide, 'legal-apart'), describe(wide)).toEqual([]);
    const narrow = await check(page, bar(358), css());
    expect(only(narrow, 'legal-apart'), describe(narrow)).toEqual([]);
    const tops = await page.evaluate(() =>
      ['.support-note', '.legal-links'].map((s) => Math.round(document.querySelector(s)!.getBoundingClientRect().top)),
    );
    expect(tops[1]).toBeGreaterThan(tops[0]!);
  });

  test('R-UI-226 the two legal links on two lines are found, and so is the hairline at the start of the wrapped line', async ({
    page,
  }) => {
    const apart = await check(page, bar(150), `${css()} .legal-bar-line ul { flex-wrap: wrap; white-space: normal; }`);
    expect(
      only(apart, 'legal-apart').map((f) => f.detail),
      describe(apart),
    ).toContainEqual('the legal links stand on 2 lines');
    const hairline = await check(page, bar(358), `${css()} .legal-bar-line { overflow-x: visible; }`);
    expect(only(hairline, 'legal-apart'), describe(hairline)).toHaveLength(1);
  });
});

// ---- The owner's column of switches (2026-12-03, Upstream registries, the column On) -----------------------------------------------

test.describe('the switches of one column stand on one line (switch-apart)', () => {
  /** The spinner of a line: a square of 16 px. */
  const spinner = `<span class="spin" style="display:inline-block;inline-size:16px;block-size:16px;background:#888"></span>`;
  /**
   * A column aligned to its end with a switch in each row, as `quader-switch` builds it: the track of 40 by 24 px in its box, then
   * `after(word, row)` after the track inside the box: nothing, as the switch is since Q-UI-2267, a word of its own width as the owner
   * saw it on 2026-12-03, or a spinner after the track. The row `knob` saves with its spinner inside the track, the knob's place.
   */
  const column = (words: readonly string[], after: (w: string, i: number) => string, knob = -1): string =>
    `<table class="data"><tbody>${words
      .map(
        (w, i) =>
          `<tr><th scope="row">Registry</th><td style="text-align:end;white-space:nowrap"><span style="display:inline-flex;gap:8px;vertical-align:top">` +
          `<button type="button" role="switch" aria-checked="false" aria-label="Switch on" style="position:relative;inline-size:40px;block-size:24px;padding:0;border:0">` +
          `${i === knob ? spinner.replace('display:inline-block', 'position:absolute;inset:4px;display:block') : ''}</button>${after(w, i)}</span></td></tr>`,
      )
      .join('')}</tbody></table>`;
  const findings = async (page: Page, words: readonly string[], after: (w: string, i: number) => string, knob = -1): Promise<LayoutFinding[]> =>
    only(await check(page, column(words, after, knob), '', false, 'de'), 'switch-apart');

  test("R-UI-187 the owner's column is found: each switch before a word of its own width", async ({ page }) => {
    const own = await findings(page, ['An', 'Aus', 'An'], (w) => `<span>${w}</span>`);
    expect(own.map((f) => f.detail), describe(own)).toEqual([expect.stringMatching(/the switches start \d+ px apart, the switches' boxes differ/)]);
  });

  test('R-UI-187 R-UI-217 switches without a word pass, one saving with the spinner in its knob included; a spinner after the track is found', async ({
    page,
  }) => {
    const bare = await findings(page, ['An', 'Aus', 'An'], () => '');
    expect(bare, describe(bare)).toEqual([]);
    const saving = await findings(page, ['An', 'Aus', 'An'], () => '', 1);
    expect(saving, describe(saving)).toEqual([]);
    // The spinner after the track, in the flow: the saving row's box is wider and its track moves in the column aligned to its end.
    const after = await findings(page, ['An', 'Aus', 'An'], (_, i) => (i === 1 ? spinner : ''));
    expect(after.map((f) => f.detail), describe(after)).toEqual([
      expect.stringMatching(/the switches start \d+ px apart, the switches' boxes differ in width by \d+ px/),
    ]);
  });
});

// The audit log's action column is 7.5 rem (120 px) in both languages (Q-UI-1490): a German action's name with a run of letters wider than
// that counted in the log's least width and stood the German log as blocks at 1,024 px ("Auslieferungsregel", 124 px: 698 px of 697).
// Every run between spaces, hyphens and soft hyphens of every German action and act fits the column, in Inter at the row's 14 px; a long
// compound carries a soft hyphen at its joint (Q-UI-1091). Milliseconds: one page, a few hundred words measured.
test("R-UI-037 every word of a German audit action's name fits the action column's 7.5 rem", async ({ page }) => {
  const xlf = readFileSync(join(web, 'src', 'locale', 'messages.de.xlf'), 'utf8');
  const words = new Set<string>();
  for (const m of xlf.matchAll(/<unit id="audit\.(?:action|act)\.[^"]+">[\s\S]*?<target>([\s\S]*?)<\/target>/g)) {
    const text = m[1]!.replace(/<[^>]+>/g, ' ').replace(/&#xAD;/gi, '­');
    for (const run of text.split(/[\s\-/­]+/)) if (run !== '') words.add(run);
  }
  expect(words.size).toBeGreaterThan(100);
  await page.setContent(
    `<!doctype html><html lang="de"><head><style>${fonts}${base}</style></head><body><main class="content"></main></body></html>`,
  );
  await page.evaluate(async () => {
    await document.fonts.load('400 14px "Inter Variable"', 'a');
    await document.fonts.ready;
  });
  const wide = await page.evaluate((all) => {
    const main = document.querySelector('main')!;
    return all
      .map((w) => {
        const s = document.createElement('span');
        s.style.whiteSpace = 'nowrap';
        s.textContent = w;
        main.appendChild(s);
        return { w, px: Math.round(s.getBoundingClientRect().width * 10) / 10 };
      })
      .filter((x) => x.px > 120);
  }, [...words]);
  expect(wide).toEqual([]);
});

// ---- Contrast (R-UI-044, Q-UI-2147) ---------------------------------------------------------------------------------------------

test.describe('contrast: a text and an icon keep their contrast on what they stand on, in both schemes (R-UI-044)', () => {
  /** A page of the app's global stylesheet in the scheme, with `body` and the case's rules, measured by `lowContrast`. */
  async function contrast(page: Page, scheme: 'light' | 'dark', body: string, css = '', before?: (page: Page) => Promise<void>): Promise<string[]> {
    await page.emulateMedia({ colorScheme: scheme });
    await page.setContent(
      `<!doctype html><html lang="en"><head><style>${shared()}</style><style>${fonts}${css}</style></head>` +
        `<body><main class="content">${body}</main></body></html>`,
    );
    await before?.(page);
    const found = await page.evaluate(lowContrast);
    return found.map((f) => `${f.what}: ${f.detail}`);
  }
  test.afterEach(async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' });
  });

  /** A principal's chip as the field draws it (principal-field.ts): the kind's icon in `mark`, on the neutral badge's fill. */
  const chip = `<ul class="chips"><li class="chip"><span class="mark"><span class="material-icons">groups</span></span><span class="chip-name">web-team</span></li></ul>`;
  const chipCss = (mark: string): string =>
    `.chip { display: inline-flex; gap: 4px; padding-inline: 4px; border-radius: 999px; background: var(--quader-badge-neutral-bg); color: var(--quader-badge-neutral-fg); }
     .chip .material-icons { font-size: 1rem; } .mark { color: var(${mark}); }`;

  test("R-UI-044 the principal chip's icon in the muted text tone, 1.37:1 on the dark scheme's grey chip, is found; in the badge's icon tone it is none", async ({
    page,
  }) => {
    expect(await contrast(page, 'dark', chip, chipCss('--quader-text-muted'))).toEqual([
      'ul.chips > li.chip > span.mark > span.material-icons: an icon of 1.37:1 (#bfbfc3 on #a4a3a8), below 3:1',
    ]);
    expect(await contrast(page, 'light', chip, chipCss('--quader-text-muted'))).toEqual([]);
    expect(await contrast(page, 'dark', chip, chipCss('--quader-badge-neutral-icon'))).toEqual([]);
    expect(await contrast(page, 'light', chip, chipCss('--quader-badge-neutral-icon'))).toEqual([]);
  });

  test('R-UI-044 a neutral badge that also takes the muted text tone is found in both schemes; the badge alone is none', async ({ page }) => {
    const muted = `<p><span class="badge muted">Pre-release</span></p>`;
    expect(await contrast(page, 'dark', muted)).toEqual(['main.content > p > span.badge.muted: a text of 1.37:1 (#bfbfc3 on #a4a3a8), below 4.5:1']);
    expect(await contrast(page, 'light', muted)).toEqual(['main.content > p > span.badge.muted: a text of 4.47:1 (#626168 on #dcdcde), below 4.5:1']);
    for (const scheme of ['light', 'dark'] as const) {
      expect(await contrast(page, scheme, `<p><span class="badge">Pre-release</span> <span class="muted">3 more</span></p>`)).toEqual([]);
    }
  });

  test('R-UI-044 a large text needs 3:1, a smaller one 4.5:1, and a faded one is measured as painted', async ({ page }) => {
    const css = `.grey { color: #8a8a8a; } .ink { color: #000000; }`;
    const body = `<h1 class="grey" style="font-size: 24px">Settings</h1><p class="grey">A sentence.</p><p class="ink" style="opacity: 0.5">Faded.</p>`;
    expect(await contrast(page, 'light', body, css)).toEqual([
      'main.content > p.grey: a text of 3.45:1 (#8a8a8a on #ffffff), below 4.5:1',
      'main.content > p.ink: a text of 3.98:1 (#808080 on #ffffff), below 4.5:1',
    ]);
  });

  test('R-UI-044 an inactive control, a text on a picture, a text for assistive technology only, a text at opacity 0 and a colour in its transition are no finding', async ({
    page,
  }) => {
    const css = `.faint { color: #eeeeee; } .striped { background: linear-gradient(#fff, #eee); } .moving { color: #eeeeee; transition: color 10s linear; }
                 .moving.done { color: #18171d; }`;
    const body = `<button class="btn faint" disabled>Save</button>
      <button class="btn faint" aria-disabled="true">Delete</button>
      <label class="check-row"><input type="checkbox" aria-disabled="true"><span class="faint">read</span></label>
      <label for="box" class="faint">write</label><input id="box" type="checkbox" disabled>
      <p class="striped"><span class="faint">On a gradient</span></p>
      <span class="visually-hidden faint">Group:</span>
      <span style="opacity: 0"><span class="material-icons">link</span></span>
      <p class="moving">Changes its colour</p>`;
    const found = await contrast(page, 'light', body, css, async (p) => {
      await p.evaluate(() => {
        void document.body.offsetWidth;
        document.querySelector('.moving')!.classList.add('done');
      });
    });
    expect(found).toEqual([]);
  });
});

// ---- A field for a key: each line of an armored or PEM block is one line, in the monospace face --------------------------------------

test('R-UI-176 a field for a key shows two lines of 64 characters as two lines in the monospace face, and wraps them on a narrow screen without scrolling', async ({
  page,
}) => {
  // The widest capital in every place: in a proportional face its line is longer than the field, in the monospace face as long as any other.
  const key = `${'W'.repeat(64)}\n${'i'.repeat(64)}`;
  await check(page, `<textarea class="area-input key-input" rows="1">${key}</textarea>`, '', true);
  const measured = (): Promise<{ lines: number; face: string; token: string; width: number; sideways: boolean }> =>
    page.evaluate(() => {
      const field = document.querySelector('textarea')!;
      const style = getComputedStyle(field);
      const pad = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
      const code = document.body.appendChild(document.createElement('code'));
      const token = getComputedStyle(code).fontFamily;
      code.remove();
      return {
        lines: Math.round((field.scrollHeight - pad) / parseFloat(style.lineHeight)),
        face: style.fontFamily,
        token,
        width: field.getBoundingClientRect().width,
        sideways: field.scrollWidth > field.clientWidth || document.documentElement.scrollWidth > innerWidth,
      };
    });
  const wide = await measured();
  expect(wide.face).toBe(wide.token);
  expect(wide).toMatchObject({ lines: 2, width: 640, sideways: false });
  await page.setViewportSize({ width: 390, height: 800 });
  const narrow = await measured();
  expect(narrow.lines).toBeGreaterThan(2);
  expect(narrow.sideways).toBe(false);
});

// ---- The owner's New user (2026-12-20): the select "Link to the identity provider" against the box "External user" ------------------

test.describe('the controls of a form stand a field\'s room apart (field-apart)', () => {
  /** A field as quader-text-field and quader-select-field build it: the label above the input, 12 px below the field. */
  const field = (label: string): string =>
    `<quader-select-field style="display:block"><div class="field" style="display:flex;flex-direction:column;gap:4px;margin-block-end:12px">` +
    `<label class="field-label">${label}</label><select class="select-input"><option>Dex</option></select></div></quader-select-field>`;
  const box = (label: string): string =>
    `<quader-checkbox style="display:block"><label class="check-row"><input type="checkbox" /><span>${label}</span></label></quader-checkbox>`;
  const mark = '<quader-agent-mark></quader-agent-mark>';
  const form = (body: string): string => `<form style="inline-size:480px">${body}</form>`;

  test("R-UI-176 the owner's dialog is found without the form's rhythm, and passes with it", async ({ page }) => {
    const body = form(field('Email') + box('External user') + mark + field('Link to the identity provider'));
    const bare = only(await check(page, body), 'field-apart');
    expect(bare.map((f) => f.detail), describe(bare)).toEqual([expect.stringMatching(/the field starts [0-7] px below the check box before it/)]);
    const ruled = only(await check(page, body, '', true), 'field-apart');
    expect(ruled, describe(ruled)).toEqual([]);
  });

  test('R-UI-176 a field before a group of boxes, the group and controls side by side pass; a group of radio buttons against a field is found', async ({ page }) => {
    const group = form(field('Name') + box('Read') + box('Write') + `<div style="display:flex;gap:16px">${box('One')}${field('Two')}</div>`);
    const fine = only(await check(page, group), 'field-apart');
    expect(fine, describe(fine)).toEqual([]);
    const radios = form(`<fieldset style="padding:0;border:0"><legend>Kind</legend><label><input type="radio" /> A</label></fieldset>${field('Name')}`);
    const found = only(await check(page, radios), 'field-apart');
    expect(found.map((f) => f.detail), describe(found)).toEqual([expect.stringMatching(/the field starts [0-7] px below the group before it/)]);
    const ruled = only(await check(page, radios, '', true), 'field-apart');
    expect(ruled, describe(ruled)).toEqual([]);
  });

  test('R-UI-176 two fields 8 px apart are found, 12 px apart pass: the check holds the form\'s rhythm, not a floor below it', async ({ page }) => {
    // A screen that spaced its fields by hand at 8 px passed the check while it asked for 8 (Q-UI-2566).
    const spaced = (px: number): string => form(field('Name') + field('Description')).replaceAll('margin-block-end:12px', `margin-block-end:${px}px`);
    const found = only(await check(page, spaced(8)), 'field-apart');
    expect(found.map((f) => f.detail), describe(found)).toEqual([expect.stringMatching(/^the field starts 8 px below the field before it: .* 12 px apart/)]);
    const fine = only(await check(page, spaced(12)), 'field-apart');
    expect(fine, describe(fine)).toEqual([]);
    // A box's help sign is a target of 24 px on its line of 21 and reaches below the box's row: what it holds, the icon, is the box's
    // last pixel, not the target (New user's External user, 11 px measured to the target).
    const help =
      `<quader-checkbox style="display:block;margin-block-end:12px"><label class="check-row" style="line-height:21px"><input type="checkbox" /><span>External user</span>` +
      `<button type="button" style="display:inline-flex;align-items:center;justify-content:center;inline-size:24px;block-size:24px;margin-block:-1.5px;padding:0;border:0;background:none;vertical-align:top">` +
      `<span style="display:block;inline-size:16px;block-size:16px;background:#666"></span></button></label></quader-checkbox>`;
    const helped = only(await check(page, form(help + field('Link to the identity provider'))), 'field-apart');
    expect(helped, describe(helped)).toEqual([]);
  });

  test('R-UI-176 an open list of suggestions over the field below takes no room: absolute or fixed, it is no finding', async ({ page }) => {
    // The owner filter of Tokens (`owner-search`): quader-principal-field's list hangs under its field, absolute or in the top layer.
    const suggest = (position: string): string =>
      `<quader-principal-field style="display:block;position:relative"><div class="field" style="display:flex;flex-direction:column;gap:4px;margin-block-end:12px">` +
      `<label class="field-label">Owner</label><input role="combobox" value="re" /></div>` +
      `<ul role="listbox" style="position:${position};top:60px;left:8px;inline-size:400px;margin:0;padding:0;background:#fff">` +
      `<li role="option">backup-reader</li><li role="option">web-frontend/release-pipeline</li>` +
      `<li role="option">web-frontend/npm-internal</li><li role="option">web-frontend/mirror</li></ul></quader-principal-field>`;
    for (const position of ['absolute', 'fixed']) {
      const found = only(await check(page, form(suggest(position) + field('Type'))), 'field-apart');
      expect(found, `${position}: ${describe(found)}`).toEqual([]);
    }
  });
});

// ---- Re-encrypt now under the list of key IDs (2026-12-17, Q-UI-59600): an action against the box above it --------------------------

test.describe('an action or a box after a list or a card stands apart from it (box-apart)', () => {
  /** A list as quader-data-table builds it, as a table or as cards, with **Load more** where there is more. */
  const list = (form: 'as-table' | 'stacked', more = false): string =>
    `<quader-data-table class="quader-data-table ${form}" style="display:block"><div class="table-frame"><div class="table-scroll"><table class="data"><thead><tr><th>Replica</th><th>Key IDs</th></tr></thead>` +
    `<tbody><tr><th scope="row">quader-0</th><td data-label="Key IDs">dev</td></tr><tr><th scope="row">quader-1</th><td data-label="Key IDs">dev</td></tr></tbody></table></div></div>` +
    `${more ? '<p class="table-more"><button class="btn btn-default" type="button">Load more</button></p>' : ''}</quader-data-table>`;
  const button = '<button class="btn btn-confirm" type="button">Re-encrypt now</button>';
  const card = (body: string): string => `<section class="card"><h2>Encryption keys</h2>${body}</section>`;
  const apart = async (page: Page, body: string): Promise<string[]> => only(await check(page, body, '', true), 'box-apart').map((f) => `${f.text}: ${f.detail}`);

  test('R-UI-176 the button against its list is found, as a table and as cards; in a paragraph it passes', async ({ page }) => {
    for (const form of ['as-table', 'stacked'] as const) {
      expect(await apart(page, card(list(form) + button)), form).toEqual([expect.stringMatching(/^Re-encrypt now: the action starts [0-5] px below the list before it/)]);
      expect(await apart(page, card(`${list(form)}<p>${button}</p>`)), form).toEqual([]);
    }
    expect(await apart(page, card(list('as-table', true) + button)), 'under Load more').toHaveLength(1);
  });

  test('R-UI-176 a box without margins against a list or a card is found, in a component of its own too; the shared card keeps its room', async ({ page }) => {
    const progress = '<div><span>12 of 40 values</span></div>';
    expect(await apart(page, card(list('as-table') + progress))).toEqual([expect.stringMatching(/^12 of 40 values: the text starts [0-3] px below the list/)]);
    // The list ends the component before it, and the action opens the one after it.
    const parts = `<div><quader-token-table style="display:block">${list('as-table')}</quader-token-table></div><quader-disclosure style="display:block"><div>${button}</div></quader-disclosure>`;
    expect(await apart(page, parts)).toEqual([expect.stringMatching(/^Re-encrypt now: the action starts [0-5] px below the list/)]);
    const bare = (px: number): string => `<div style="border:1px solid #888;padding:8px;margin-block-end:${px}px">One</div><div style="border:1px solid #888;padding:8px">Two</div>`;
    expect(await apart(page, bare(8))).toEqual([expect.stringMatching(/^Two: the box starts 8 px below the framed box/)]);
    expect(await apart(page, bare(12))).toEqual([]);
    // The members of a list of boxes set their own gap: 8 px pass, 4 are found.
    const members = (px: number): string => bare(px).replaceAll('<div ', '<div class="leaf" ');
    expect(await apart(page, members(8))).toEqual([]);
    expect(await apart(page, members(4))).toEqual([expect.stringMatching(/^Two: the box starts 4 px below the framed box .* boxes of one kind stand 8 px apart/)]);
    expect(await apart(page, card('One') + card('Two') + `<p>${button}</p>`)).toEqual([]);
    // A form under its table: the label of its field is the control's.
    const form = `<form class="toolbar"><div class="field"><label class="field-label" for="m">Add a member</label><input id="m" class="text-input" /></div></form>`;
    expect(await apart(page, card(list('as-table') + form))).toEqual([expect.stringMatching(/^Add a member: the action starts [0-3] px below the list/)]);
  });

  test("R-UI-176 a section's rule is one line with the last line of a table, and stands apart from the last of a list's cards", async ({ page }) => {
    const section = `<div style="border-top:1px solid #888;padding-block:12px"><button type="button" style="display:block;border:0;padding:0;background:none">Advanced</button></div>`;
    expect(await apart(page, list('as-table') + section)).toEqual([]);
    expect(await apart(page, list('stacked') + section)).toEqual([expect.stringMatching(/^Advanced: the action starts 0 px below the list/)]);
    expect(await apart(page, list('as-table') + section.replace('12px', '4px'))).toEqual([expect.stringMatching(/^Advanced: the action starts 5 px below the list/)]);
  });

  test('R-UI-176 what stands close to a box on purpose is no finding: a note, the head of a list, a joined button, the options of a group, a row, a list of suggestions, the actions under a region that scrolls and a control on a line of text', async ({ page }) => {
    const option = (name: string): string => `<label style="display:flex;border:1px solid #888;padding:8px"><input type="radio" name="mode" /> ${name}</label>`;
    const fine = {
      note: `${list('as-table')}<p class="hint" style="margin-block:4px">Counts reach the database within a minute.</p>`,
      head: `<div class="list-toolbar" style="margin:0">${button}</div>${list('as-table')}`,
      joined: `<quader-address-field style="display:flex"><input class="address-field-input" readonly value="docker pull" /><button class="btn btn-icon" type="button" aria-label="Copy">c</button></quader-address-field>`,
      options: `<fieldset style="display:flex;flex-direction:column;gap:8px;border:0;padding:0">${option('Any')}${option('All')}</fieldset>`,
      row: `<div style="display:flex;flex-wrap:wrap;gap:8px;inline-size:200px"><div style="border:1px solid #888;inline-size:200px;box-sizing:border-box">Name</div>${button}</div>`,
      floating: `<div style="position:relative">${list('as-table')}<ul style="position:absolute;margin:0;background:#fff"><li>backup-reader</li></ul></div>`,
      scrolled: `<div style="block-size:80px;overflow-y:auto">${card('One<br>Two<br>Three<br>Four<br>Five')}</div><div>${button}</div>`,
      inside: `<div style="border:1px solid #888">${list('as-table')}</div><p>${button}</p>`,
      line: `${list('as-table')}<nav style="display:flex;margin-block-start:12px"><quader-copy-button style="display:flex;margin-block:-6px"><button type="button" style="block-size:32px">Copy</button></quader-copy-button><span>Files</span></nav>`,
    };
    for (const [name, body] of Object.entries(fine)) expect(await apart(page, body), name).toEqual([]);
  });
});

test.describe('a list that stands as cards for a word of a header its translation does not mark (R-UI-174)', () => {
  // The German vulnerability report before Q-UI-2569: "Schweregrad" with its sort arrow over values of 101 px kept the list's columns 13 px
  // wider than its room at 1,024 px. As the data table builds a header (data-table.ts): a sortable one wraps inside its button.
  const list = (label: string, o: { px: number; sortable?: boolean; stacked?: boolean; values?: [string, string] }): string => {
    const head = o.sortable
      ? `<button type="button" class="th-sort"><span class="th-text">${label}<span class="th-join"><span class="th-wj" aria-hidden="true"></span><span class="material-icons th-arrow" aria-hidden="true">arrow_downward</span></span></span></button>`
      : `<span>${label}</span>`;
    const [a, b] = o.values ?? ['Triage nötig', 'EPSS 0,012 %'];
    return `<div class="quader-data-table${o.stacked ? ' stacked' : ''}" style="inline-size: ${o.px}px"><div class="table-frame"><div class="table-scroll">
      <table class="data"><caption class="visually-hidden">Findings</caption><thead><tr>
        <th scope="col"><span class="th-inner"><span>Package</span></span></th>
        <th scope="col"${o.sortable ? ' class="wrap-label"' : ''}><span class="th-inner">${head}</span></th>
        <th scope="col"><span class="th-inner"><span>ID</span></span></th>
      </tr></thead><tbody>
        <tr><th scope="row">image-convert-tools</th><td data-label="${label}">${a}</td><td data-label="ID">CVE-2026-1234</td></tr>
        <tr><th scope="row">left-pad</th><td data-label="${label}">${b}</td><td data-label="ID">GHSA-abcd-efgh-ijkl</td></tr>
      </tbody></table></div></div></div>`;
  };
  type Options = Parameters<typeof list>[1];
  /** The list's columns at their least widths, and what its frame takes of its width, measured as a table of 900 px. */
  const least = async (page: Page, label: string, o: Omit<Options, 'px'>): Promise<{ need: number; frame: number }> => {
    await check(page, list(label, { ...o, px: 900, stacked: false }), '', true, 'de');
    return page.evaluate(() => {
      const table = document.querySelector<HTMLElement>('table.data')!;
      table.style.inlineSize = '0px';
      return { need: table.getBoundingClientRect().width, frame: 900 - document.querySelector('.table-scroll')!.clientWidth };
    });
  };
  const words = async (page: Page, label: string, o: Options, lang = 'de'): Promise<LayoutFinding[]> => {
    await check(page, list(label, o), '', true, lang);
    return page.evaluate(headerWords);
  };

  test('R-UI-174 a list stacked for a compound of a sortable header is found and names the word; marked at its joint the list fits', async ({
    page,
  }) => {
    const whole = await least(page, 'Schweregrad', { sortable: true });
    const marked = await least(page, 'Schwere\u00ADgrad', { sortable: true });
    expect(marked.need, 'the mark narrows the column').toBeLessThan(whole.need - 8);
    // A room between the two: the word whole does not fit it, marked it does.
    const px = Math.round(whole.frame + (whole.need + marked.need) / 2);
    const found = await words(page, 'Schweregrad', { sortable: true, stacked: true, px });
    expect(found.map((f) => `${f.check} ${f.text}`), describe(found)).toEqual(['header-word Findings']);
    expect(found[0]!.detail).toMatch(/^stands as cards: its columns need \d+ px and have \d+, \d+ with one mark in its header word "Schweregrad" \(\d+ px\): mark the word at a joint/);
    // The page is as it was: the measurement set the cards and the header's text back in the same task.
    expect(await page.locator('.quader-data-table').getAttribute('class')).toBe('quader-data-table stacked');
    expect(await page.locator('.th-text').evaluate((e) => e.firstChild!.nodeValue)).toBe('Schweregrad');
    const fits = await words(page, 'Schwere\u00ADgrad', { sortable: true, stacked: true, px });
    expect(fits, describe(fits)).toEqual([]);
    // The table it then is breaks the word at its mark, which no check takes for a word broken inside itself.
    const table = await check(page, list('Schwere\u00ADgrad', { sortable: true, px }), '', true, 'de');
    expect(table, describe(table)).toEqual([]);
    const lines = await page.locator('.th-text').evaluate((e) => {
      const range = document.createRange();
      range.selectNodeContents(e.firstChild!);
      return new Set(Array.from(range.getClientRects()).map((r) => Math.round(r.top))).size;
    });
    expect(lines, 'the lines of the header').toBe(2);
  });

  test('R-UI-174 a list too narrow without the word, a list that stands as a table and an English page are no finding', async ({ page }) => {
    const whole = await least(page, 'Schweregrad', { sortable: true });
    const marked = await least(page, 'Schwere\u00ADgrad', { sortable: true });
    const narrow = await words(page, 'Schweregrad', { sortable: true, stacked: true, px: Math.round(marked.frame + marked.need - 40) });
    expect(narrow, describe(narrow)).toEqual([]);
    const table = await words(page, 'Schweregrad', { sortable: true, px: 900 });
    expect(table, describe(table)).toEqual([]);
    // English marks no joints (Q-UI-1091 is German's): the list the German page is found for is not judged.
    const english = await words(page, 'Schweregrad', { sortable: true, stacked: true, px: Math.round(whole.frame + (whole.need + marked.need) / 2) }, 'en');
    expect(english, describe(english)).toEqual([]);
  });

  test('R-UI-174 a word of eight letters is judged and one of seven is not', async ({ page }) => {
    // "Neueste" is one word; "Laufzeit" is about the shortest compound with a joint. Either, marked, would let its list fit.
    const judged = async (whole: string, marked: string): Promise<LayoutFinding[]> => {
      const values: [string, string] = ['ja', 'nein'];
      const wide = await least(page, whole, { sortable: true, values });
      const thin = await least(page, marked, { sortable: true, values });
      expect(thin.need, `a mark narrows the column of ${whole}`).toBeLessThan(wide.need - 8);
      return words(page, whole, { sortable: true, stacked: true, values, px: Math.round(wide.frame + (wide.need + thin.need) / 2) });
    };
    const eight = await judged('Laufzeit', 'Lauf\u00ADzeit');
    expect(eight.map((f) => f.detail), describe(eight)).toEqual([expect.stringContaining('header word "Laufzeit"')]);
    const seven = await judged('Neueste', 'Neu\u00ADeste');
    expect(seven, describe(seven)).toEqual([]);
  });

  test('R-UI-174 a word without a joint is no finding', async ({ page }) => {
    // "Repositories" is no compound: the list stands as cards for it, and no mark belongs in it.
    const wide = await least(page, 'Repositories', { sortable: true });
    const found = await words(page, 'Repositories', { sortable: true, stacked: true, px: Math.round(wide.frame + wide.need - 6) });
    expect(found, describe(found)).toEqual([]);
  });

  test('R-UI-174 a header that does not wrap names its word and that its column must wrap first', async ({ page }) => {
    const values: [string, string] = ['Hoch', 'Mittel'];
    const whole = await least(page, 'Schweregrad', { values });
    // "Schweregrad" is about 45 px wider than "Mittel": 20 px less room than the list needs.
    const px = Math.round(whole.frame + whole.need - 20);
    const found = await words(page, 'Schweregrad', { stacked: true, values, px });
    expect(found.map((f) => f.detail), describe(found)).toEqual([expect.stringMatching(/"Schweregrad" \(\d+ px, a header that does not wrap: declare its column `wrap`\)/)]);
  });
});
