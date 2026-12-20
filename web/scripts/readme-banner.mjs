// Draws the README's two banners (run: make readme-banner, or node scripts/readme-banner.mjs in web/ before the optimiser):
//   docs/images/banner-{light,dark}.svg           Quader's, at the top, one per colour scheme, every letter an outline
//   docs/images/banner-bastion-{light,dark}.svg   the Bastion's, at the head of its section
//   docs/images/banner-*.png                      the same, 2560 x 640, rendered by Playwright's Chromium
// The README shows the one of the reader's scheme with a <picture>. `make readme-banner` then runs oxipng over the PNGs
// (lossless), so the committed PNGs are this script's pixels in fewer bytes. `--svg-only` writes the SVGs alone, without a
// browser: `make generate` runs it so, and `make generate-check` holds the SVGs to their sources (a PNG is the platform's pixels).
//
// The marks are read from public/brand/quader-mark.svg and quader-bastion-mark.svg, which scripts/brand-logo.mjs writes from the
// owner's coordinates, so each banner shows the mark its web application shows: Quader's wall, the Bastion's tower. The Bastion's
// name carries the maker's line of its top bar beneath it ("BY QUADER", Semibold capitals, the muted text colour). The words are
// outlined from Inter of @fontsource/inter (the pinned package of web/package-lock.json, the font brand-logo.mjs outlines the
// wordmarks from): the SVGs hold no <text>, so they render the same everywhere and need no font at render time.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import opentype from 'opentype.js';

const webDir = join(fileURLToPath(new URL('.', import.meta.url)), '..');
const outDir = join(webDir, '..', 'docs', 'images');

/** The banners: the file's stem, the mark's brand file, the name, the maker's line beneath it, and the slogan. */
const BANNERS = [
  { stem: 'banner', mark: 'quader-mark.svg', name: 'Quader', slogan: 'Keep and fetch every artifact, on your own cluster.' },
  {
    stem: 'banner-bastion',
    mark: 'quader-bastion-mark.svg',
    name: 'Bastion',
    maker: 'by Quader',
    slogan: 'Your packages online, your installation behind it.',
  },
];

const WIDTH = 2560;
const HEIGHT = 640;

/** The colours per scheme: the app's surfaces and text (web/src/styles/_tokens.scss) and the mark's own two fills. */
const SCHEMES = {
  light: { page: '#f6f6f8', heading: '#18171d', text: '#3a383f', muted: '#626168', iconEdge: '#18171d' },
  dark: { page: '#18171d', heading: '#ffffff', text: '#ececef', muted: '#bfbfc3', iconEdge: '#4c4b51' },
};
/** The app icon is the dark square of public/brand/quader-square.svg in both schemes, as on a home screen. */
const ICON = { fill: '#18171d', stone: '#ececef', coloured: '#e9a13b' };

const r = (n) => Math.round(n * 100) / 100;

// ---- The mark ----------------------------------------------------------------------------------

/** The stones of a mark on its 64 grid, from its brand file: [x, y, width, height, coloured]. */
function readMark(file) {
  const svg = readFileSync(join(webDir, 'public', 'brand', file), 'utf8');
  const stones = [...svg.matchAll(/<rect class="([sc])" x="([\d.]+)" y="([\d.]+)" width="([\d.]+)" height="([\d.]+)" rx="([\d.]+)"\/>/g)].map(
    (m) => ({ coloured: m[1] === 'c', x: +m[2], y: +m[3], width: +m[4], height: +m[5], rx: +m[6] }),
  );
  if (stones.length < 6 || stones.filter((s) => s.coloured).length !== 1) {
    throw new Error(`public/brand/${file}: expected at least six stones, one of them coloured`);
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
const semibold = loadInter(600);
const regular = loadInter(400);

/** The text as one path, the ink of its first letter starting at x on the baseline y, tracking em after every letter. */
function outline(font, text, x, y, fontSize, tracking = 0) {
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
    pen += (g.advanceWidth + kern) * scale + tracking * fontSize;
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
// With a maker's line the three lines move up so the block stays where the two lines stand: the maker in capitals spaced 0.12 em
// as in the top bar, its caps 40 below the name's baseline, the slogan 100 below the maker's baseline.
const MAKER_SIZE = 56;
const MAKER_TRACKING = 0.12;
const MAKER_NAME_BASELINE = 296;
const MAKER_BASELINE = 377;
const MAKER_SLOGAN_BASELINE = 485;

/** The outlined words of a banner, held to the right limit. */
function words(b) {
  const nameBaseline = b.maker ? MAKER_NAME_BASELINE : NAME_BASELINE;
  const sloganBaseline = b.maker ? MAKER_SLOGAN_BASELINE : SLOGAN_BASELINE;
  const w = {
    name: outline(bold, b.name, TEXT_X, nameBaseline, NAME_SIZE),
    maker: b.maker ? outline(semibold, b.maker.toUpperCase(), TEXT_X + 4, MAKER_BASELINE, MAKER_SIZE, MAKER_TRACKING) : undefined,
    slogan: outline(regular, b.slogan, TEXT_X + 6, sloganBaseline, SLOGAN_SIZE),
  };
  const right = Math.max(w.name.right, w.slogan.right, w.maker?.right ?? 0);
  if (right > RIGHT_LIMIT) {
    throw new Error(`${b.stem}: the text ends at ${Math.ceil(right)}, past ${RIGHT_LIMIT}: shorten the slogan`);
  }
  return w;
}

function banner(scheme, b, stones, w) {
  const c = SCHEMES[scheme];
  const label = b.maker ? `${b.name} ${b.maker}: ${b.slogan}` : `${b.name}: ${b.slogan}`;
  const mark = stones
    .map(
      (s) =>
        `<rect x="${r(s.x)}" y="${r(s.y)}" width="${r(s.width)}" height="${r(s.height)}" rx="${r(s.rx)}" fill="${s.coloured ? ICON.coloured : ICON.stone}"/>`,
    )
    .join('');
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" width="${WIDTH}" height="${HEIGHT}" viewBox="0 0 ${WIDTH} ${HEIGHT}" role="img" aria-label="${label}">` +
    `<rect width="${WIDTH}" height="${HEIGHT}" fill="${c.page}"/>` +
    `<rect x="${ICON_X + 2}" y="${ICON_Y + 2}" width="${ICON_SIZE - 4}" height="${ICON_SIZE - 4}" rx="${r((ICON_SIZE * 96) / 512)}" fill="${ICON.fill}" stroke="${c.iconEdge}" stroke-width="4"/>` +
    `<g transform="translate(${r(ICON_X + MARK_OFFSET)} ${r(ICON_Y + MARK_OFFSET)}) scale(${r(MARK_SCALE)})">${mark}</g>` +
    `<path fill="${c.heading}" d="${w.name.d}"/>` +
    (w.maker ? `<path fill="${c.muted}" d="${w.maker.d}"/>` : '') +
    `<path fill="${c.text}" d="${w.slogan.d}"/>` +
    `</svg>\n`
  );
}

const drawn = BANNERS.map((b) => ({ b, stones: readMark(b.mark), w: words(b) }));

mkdirSync(outDir, { recursive: true });
if (process.argv.includes('--svg-only')) {
  for (const { b, stones, w } of drawn) {
    for (const scheme of Object.keys(SCHEMES)) writeFileSync(join(outDir, `${b.stem}-${scheme}.svg`), banner(scheme, b, stones, w));
  }
  process.exit(0);
}
const { chromium } = await import('@playwright/test');
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: WIDTH, height: HEIGHT }, deviceScaleFactor: 1 });
  for (const { b, stones, w } of drawn) {
    for (const scheme of Object.keys(SCHEMES)) {
      const svg = banner(scheme, b, stones, w);
      writeFileSync(join(outDir, `${b.stem}-${scheme}.svg`), svg);
      await page.setContent(`<!doctype html><html><body style="margin:0">${svg}</body></html>`);
      await page.locator('svg').screenshot({ path: join(outDir, `${b.stem}-${scheme}.png`), omitBackground: false });
    }
  }
} finally {
  await browser.close();
}
console.log(
  `readme-banner: docs/images/{${BANNERS.map((b) => b.stem).join(',')}}-{light,dark}.{svg,png}, the text ending at x ` +
    drawn.map(({ b, w }) => `${Math.ceil(Math.max(w.name.right, w.slogan.right, w.maker?.right ?? 0))} (${b.stem})`).join(', ') +
    ` of ${WIDTH}`,
);
