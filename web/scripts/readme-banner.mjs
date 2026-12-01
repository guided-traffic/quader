// Draws the README's banner (run: make readme-banner, or node scripts/readme-banner.mjs in web/ before the optimiser):
//   docs/images/banner-light.svg, banner-dark.svg   the banner, one per colour scheme, every letter an outline
//   docs/images/banner-light.png, banner-dark.png   the same, 2560 x 640, rendered by Playwright's Chromium
// The README shows the one of the reader's scheme with a <picture>. `make readme-banner` then runs oxipng over the PNGs
// (lossless), so the committed PNGs are this script's pixels in fewer bytes. `--svg-only` writes the SVGs alone, without a
// browser: `make generate` runs it so, and `make generate-check` holds the SVGs to their sources (a PNG is the platform's pixels).
//
// The mark is read from public/brand/quader-mark.svg, which scripts/brand-logo.mjs writes from the owner's coordinates, so the
// banner shows the mark the web application shows. The name and the slogan are outlined from Inter of @fontsource/inter (the
// pinned package of web/package-lock.json, the font brand-logo.mjs outlines the wordmark from): the SVGs hold no <text>, so they
// render the same everywhere and need no font at render time.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import opentype from 'opentype.js';

const webDir = join(fileURLToPath(new URL('.', import.meta.url)), '..');
const outDir = join(webDir, '..', 'docs', 'images');

/** The slogan beneath the name. */
const SLOGAN = 'Keep and fetch every artifact, on your own cluster.';

const WIDTH = 2560;
const HEIGHT = 640;

/** The colours per scheme: the app's surfaces and text (web/src/styles/_tokens.scss) and the mark's own two fills. */
const SCHEMES = {
  light: { page: '#f6f6f8', heading: '#18171d', text: '#3a383f', iconEdge: '#18171d' },
  dark: { page: '#18171d', heading: '#ffffff', text: '#ececef', iconEdge: '#4c4b51' },
};
/** The app icon is the dark square of public/brand/quader-square.svg in both schemes, as on a home screen. */
const ICON = { fill: '#18171d', stone: '#ececef', coloured: '#e9a13b' };

const r = (n) => Math.round(n * 100) / 100;

// ---- The mark ----------------------------------------------------------------------------------

/** The stones of the mark on its 64 grid, from the brand file: [x, y, width, height, coloured]. */
function readMark() {
  const svg = readFileSync(join(webDir, 'public', 'brand', 'quader-mark.svg'), 'utf8');
  const stones = [...svg.matchAll(/<rect class="([sc])" x="([\d.]+)" y="([\d.]+)" width="([\d.]+)" height="([\d.]+)" rx="([\d.]+)"\/>/g)].map(
    (m) => ({ coloured: m[1] === 'c', x: +m[2], y: +m[3], width: +m[4], height: +m[5], rx: +m[6] }),
  );
  if (stones.length !== 6 || stones.filter((s) => s.coloured).length !== 1) {
    throw new Error('public/brand/quader-mark.svg: expected five stones and one coloured stone');
  }
  return stones;
}

// ---- Text as outlines --------------------------------------------------------------------------

function loadInter(weight) {
  const file = join(
    dirname(createRequire(import.meta.url).resolve('@fontsource/inter/package.json')),
    'files',
    `inter-latin-${weight}-normal.woff`,
  );
  const buf = readFileSync(file);
  return opentype.parse(buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.length));
}
const bold = loadInter(700);
const regular = loadInter(400);

/** The text as one path, the ink of its first letter starting at x on the baseline y. */
function outline(font, text, x, y, fontSize) {
  const scale = fontSize / font.unitsPerEm;
  const glyphs = [...text].map((c) => font.charToGlyph(c));
  const first = glyphs[0].getBoundingBox();
  let pen = x - first.x1 * scale;
  let d = '';
  let right = x;
  glyphs.forEach((g, i) => {
    d += g.getPath(pen, y, fontSize).toPathData(2);
    const box = g.getBoundingBox();
    if (box.x2 > box.x1) right = Math.max(right, pen + box.x2 * scale);
    const kern = i + 1 < glyphs.length ? font.getKerningValue(g, glyphs[i + 1]) : 0;
    pen += (g.advanceWidth + kern) * scale;
  });
  return { d, right };
}

// ---- The banner --------------------------------------------------------------------------------

// Cogpit's layout: the icon a square of 400 centred in the height, the name's ink one icon-margin after it, the slogan beneath.
const ICON_SIZE = 400;
const ICON_X = 288;
const ICON_Y = (HEIGHT - ICON_SIZE) / 2;
/** The mark's 64 grid inside the icon: its stones (4 to 60) take 70 % of the icon, centred. */
const MARK_SCALE = (ICON_SIZE * 0.7) / 56;
const MARK_OFFSET = ICON_SIZE / 2 - 32 * MARK_SCALE;
const TEXT_X = ICON_X + ICON_SIZE + 96;
const NAME_SIZE = 216;
const NAME_BASELINE = 340;
const SLOGAN_SIZE = 64;
const SLOGAN_BASELINE = 470;
const RIGHT_LIMIT = WIDTH - 160;

function banner(scheme, stones, name, slogan) {
  const c = SCHEMES[scheme];
  const mark = stones
    .map(
      (s) =>
        `<rect x="${r(s.x)}" y="${r(s.y)}" width="${r(s.width)}" height="${r(s.height)}" rx="${r(s.rx)}" fill="${s.coloured ? ICON.coloured : ICON.stone}"/>`,
    )
    .join('');
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" width="${WIDTH}" height="${HEIGHT}" viewBox="0 0 ${WIDTH} ${HEIGHT}" role="img" aria-label="Quader: ${SLOGAN}">` +
    `<rect width="${WIDTH}" height="${HEIGHT}" fill="${c.page}"/>` +
    `<rect x="${ICON_X + 2}" y="${ICON_Y + 2}" width="${ICON_SIZE - 4}" height="${ICON_SIZE - 4}" rx="${r((ICON_SIZE * 96) / 512)}" fill="${ICON.fill}" stroke="${c.iconEdge}" stroke-width="4"/>` +
    `<g transform="translate(${r(ICON_X + MARK_OFFSET)} ${r(ICON_Y + MARK_OFFSET)}) scale(${r(MARK_SCALE)})">${mark}</g>` +
    `<path fill="${c.heading}" d="${name.d}"/>` +
    `<path fill="${c.text}" d="${slogan.d}"/>` +
    `</svg>\n`
  );
}

const stones = readMark();
const name = outline(bold, 'Quader', TEXT_X, NAME_BASELINE, NAME_SIZE);
const slogan = outline(regular, SLOGAN, TEXT_X + 6, SLOGAN_BASELINE, SLOGAN_SIZE);
if (slogan.right > RIGHT_LIMIT || name.right > RIGHT_LIMIT) {
  throw new Error(`the text ends at ${Math.ceil(Math.max(slogan.right, name.right))}, past ${RIGHT_LIMIT}: shorten the slogan`);
}

mkdirSync(outDir, { recursive: true });
if (process.argv.includes('--svg-only')) {
  for (const scheme of Object.keys(SCHEMES)) writeFileSync(join(outDir, `banner-${scheme}.svg`), banner(scheme, stones, name, slogan));
  process.exit(0);
}
const { chromium } = await import('@playwright/test');
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: WIDTH, height: HEIGHT }, deviceScaleFactor: 1 });
  for (const scheme of Object.keys(SCHEMES)) {
    const svg = banner(scheme, stones, name, slogan);
    writeFileSync(join(outDir, `banner-${scheme}.svg`), svg);
    await page.setContent(`<!doctype html><html><body style="margin:0">${svg}</body></html>`);
    await page.locator('svg').screenshot({ path: join(outDir, `banner-${scheme}.png`), omitBackground: false });
  }
} finally {
  await browser.close();
}
console.log(`readme-banner: docs/images/banner-{light,dark}.{svg,png}, slogan ending at x ${Math.ceil(slogan.right)} of ${WIDTH}`);
