import { join } from 'node:path';
import { Page } from '@playwright/test';
import { compile } from 'sass';
import { expect, test } from './fixture-page';
import { root } from './paths';
import { TALL_PAGE_MARGIN, tallPage } from './tall-page';

/**
 * The fixtures of the render check `tall-page` (tall-page.ts, R-UI-215), in the run of `make ui-layout-test` (playwright.layout.config.ts),
 * in its own file beside layout-checks.spec.ts. Each case is a shell's panel (`main.content`) of a window's height with the app's global
 * stylesheet compiled as the build compiles it, and a text area of 40,000 px in a fold: the page needs the window, no more.
 */

const web = join(root, 'web');
let sharedCss: string | null = null;
function shared(): string {
  // Its own font faces name files relative to the build; the cases measure boxes, not text, so they are left out.
  sharedCss ??= compile(join(web, 'src', 'styles', 'main.scss'), {
    loadPaths: [join(web, 'node_modules'), join(web, 'src', 'styles')],
  }).css.replace(/@font-face\s*\{[^}]*\}/g, '');
  return sharedCss;
}

/** A panel of the window's height that scrolls, as the shell's, with `body` in it after a first visible section. */
async function findings(page: Page, body: string, css = ''): Promise<string[]> {
  await page.setContent(
    `<!doctype html><html lang="en"><head><style>${shared()}</style><style>` +
      `html, body, quader-root { display: block; margin: 0; block-size: 100%; overflow: hidden; }` +
      `main.content { box-sizing: border-box; block-size: 100%; overflow-y: auto; padding: 16px; }` +
      // The fold's own host rule (disclosure.ts); an inline element around blocks measures as the blocks' union in WebKit.
      `quader-disclosure { display: block; }${css}</style></head>` +
      `<body><quader-root><main class="content"><section><h1>Settings</h1><p>A first section a person sees.</p></section>${body}</main></quader-root></body></html>`,
  );
  const found = await page.evaluate(tallPage, TALL_PAGE_MARGIN);
  return found.map((f) => `${f.check} ${f.what}: ${f.detail}`);
}

/** A closed fold of the style guide (_controls.scss) holding a text area that grows with 1,170 lines of a keyring. */
const closedFold = `
  <quader-disclosure class="inline"><div class="disclosure">
    <button class="inline-toggle" aria-expanded="false" aria-controls="keys">Show the whole text</button>
    <div id="keys" class="collapse-region"><div><div class="body">
      <textarea class="area-input field-w-full" rows="8" style="block-size: 40000px">keys</textarea>
    </div></div></div>
  </div></quader-disclosure>`;

test.describe('R-UI-215 tall-page: the page scrolls no further than its visible content needs', () => {
  test('R-UI-215 a closed fold holding a text area of 40,000 px leaves the page as long as its visible content', async ({ page }) => {
    expect(await findings(page, closedFold)).toEqual([]);
  });

  test('R-UI-215 a closed fold that neither clips nor contains its content is found: the hidden text area lengthens the page', async ({ page }) => {
    // The region's paint containment and its clip taken away. Taking the containment alone away lengthened no panel here, in none of
    // the three engines, with a text area sized by style or grown to 1,170 lines of text, closed from the start or closed after it was
    // open (measured 2026-12-13): what the renders saw in Chromium on the Debian remote's page is not reproduced by the stylesheet
    // alone. The case holds the check to what it is for, a page longer than what a person sees, in every engine.
    const found = await findings(page, closedFold, '.collapse-region:not(.open) { overflow: visible; } .collapse-region:not(.open) > * { contain: none; }');
    expect(found).toHaveLength(1);
    expect(found[0]).toMatch(
      /^tall-page main\.content: the page scrolls [\d,]+ px further than its visible content needs; the lowest visible box is .* > button\.inline-toggle at /,
    );
  });

  test("R-UI-215 an open fold whose text area is seen is the page's content, and a long page of visible sections is no finding", async ({ page }) => {
    const open = closedFold.replace('class="collapse-region"', 'class="collapse-region open"');
    expect(await findings(page, open, '.collapse-region.open { animation: none; overflow: visible; }')).toEqual([]);
    const long = Array.from({ length: 60 }, (_, i) => `<section><h2>Section ${i + 1}</h2><p>Visible text.</p></section>`).join('');
    expect(await findings(page, long)).toEqual([]);
  });

  test('R-UI-215 empty room under the content within the margin is no finding, beyond it a finding', async ({ page }) => {
    const spacer = (px: number): string =>
      `<div style="block-size: 2000px">last</div><div style="visibility: hidden; block-size: ${px}px"></div>`;
    expect(await findings(page, spacer(TALL_PAGE_MARGIN - 8))).toEqual([]);
    expect(await findings(page, spacer(TALL_PAGE_MARGIN + 40))).toHaveLength(1);
  });
});
