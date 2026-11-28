#!/usr/bin/env node
// make docs-diagrams (R-UI-276, Q-UI-1673): every Mermaid block of the documentation (docs/manual/<section>/<page>.md) drawn to
// SVG, once, when it is written; the site inlines the SVG and needs no script to read it.
//
// A block is drawn in Playwright's pinned Chromium with the pinned `mermaid` (web/package.json) and Inter, as the site sets its text.
// Every colour Mermaid uses is a sentinel of its own (a theme variable set to a colour nothing else has); the SVG's colours are then
// rewritten to the site's diagram tokens (`var(--docs-diagram-…, <light fallback>)` in docs.scss), so one SVG follows both schemes.
// A colour that is neither a sentinel nor a known constant fails the run. The rest is made to fit the site's CSP and to be
// deterministic: style attributes and presentation colours become rules of the SVG's one <style>, rules that match nothing are
// dropped, every id carries the diagram's own prefix, and the title and description come from the block's accTitle and accDescr
// (a `%% accTitle:` comment where the kind of diagram has no such statement, as `block-beta`).
//
// Written: docs/manual/_diagrams/<first 12 hex of the block's sha256>.svg and manifest.json (Mermaid's version and the blocks);
// SVGs no block names any more are removed. internal/manual names the same file by the same hash and fails its test on a block
// without its SVG or a manifest of another Mermaid version.
//
// Usage: node scripts/docs-diagrams.mjs (from web/; make docs-diagrams).
import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync, existsSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';

const web = join(dirname(fileURLToPath(import.meta.url)), '..');
const manual = join(web, '..', 'docs', 'manual');
const outDir = join(manual, '_diagrams');
const mermaidVersion = JSON.parse(readFileSync(join(web, 'node_modules', 'mermaid', 'package.json'), 'utf8')).version;
const pinned = JSON.parse(readFileSync(join(web, 'package.json'), 'utf8')).devDependencies.mermaid;
if (pinned !== mermaidVersion) {
  throw new Error(`docs-diagrams: web/package.json pins mermaid ${pinned}, node_modules holds ${mermaidVersion}: run npm ci`);
}

/** The site's diagram tokens (docs.scss) with the light colour each falls back to where no stylesheet defines it. */
const TOKENS = {
  surface: '#ffffff',
  text: '#3a383f',
  line: '#89888d',
  node: '#e9f3fc',
  'node-border': '#2f68b4',
  'node-text': '#18171d',
  group: '#fbfafd',
  'group-border': '#dcdcde',
  note: '#f1e7de',
  'note-border': '#995715',
};

/** Mermaid's theme variables, each mapped to the token its colour becomes. */
const THEME = {
  background: 'surface',
  primaryColor: 'node',
  mainBkg: 'node',
  secondaryColor: 'group',
  actorBkg: 'node',
  primaryTextColor: 'node-text',
  nodeTextColor: 'node-text',
  actorTextColor: 'node-text',
  secondaryTextColor: 'node-text',
  primaryBorderColor: 'node-border',
  nodeBorder: 'node-border',
  border1: 'node-border',
  actorBorder: 'node-border',
  secondaryBorderColor: 'node-border',
  tertiaryColor: 'group',
  clusterBkg: 'group',
  secondBkg: 'group',
  labelBoxBkgColor: 'group',
  activationBkgColor: 'group',
  tertiaryBorderColor: 'group-border',
  clusterBorder: 'group-border',
  border2: 'group-border',
  labelBoxBorderColor: 'group-border',
  tertiaryTextColor: 'text',
  textColor: 'text',
  titleColor: 'text',
  signalTextColor: 'text',
  labelTextColor: 'text',
  loopTextColor: 'text',
  noteTextColor: 'text',
  lineColor: 'line',
  arrowheadColor: 'line',
  defaultLinkColor: 'line',
  actorLineColor: 'line',
  signalColor: 'line',
  activationBorderColor: 'line',
  edgeLabelBackground: 'surface',
  sequenceNumberColor: 'surface',
  noteBkgColor: 'note',
  noteBorderColor: 'note-border',
};

/**
 * Colours Mermaid writes itself, whatever the theme: black and white for text and markers, the fills of icons a theme does not
 * reach (overridden by the rules where they show), and the grey of a shadow, which the site draws none of (null). Any other
 * colour that is not opaque is a shadow too.
 */
const CONSTANTS = {
  '#000000': 'text',
  '#ffffff': 'surface',
  '#eaeaea': 'group',
  '#666666': 'line',
  '#999999': 'line',
  '#edf2ae': 'note',
  '#b9b9b9': null,
};

// Sentinels: #10a001, #10a002, … in the order of THEME; nothing Mermaid derives on its own can hit one by chance.
const sentinel = {};
const bySentinel = {};
Object.keys(THEME).forEach((name, i) => {
  const hex = '#' + (0x10a001 + i).toString(16).padStart(6, '0');
  sentinel[name] = hex;
  bySentinel[hex] = THEME[name];
});

const token = (name) => `var(--docs-diagram-${name}, ${TOKENS[name]})`;

/** The colour a literal of the SVG becomes, or throws for one that is neither a sentinel nor a known constant. */
function rewriteColour(literal, where) {
  const { hex, alpha } = parseColour(literal, where);
  if (hex in bySentinel) {
    const t = token(bySentinel[hex]);
    return alpha >= 1 ? t : `color-mix(in srgb, ${t} ${Math.round(alpha * 100)}%, transparent)`;
  }
  if (alpha < 1 || CONSTANTS[hex] === null) return 'transparent';
  if (hex in CONSTANTS) return token(CONSTANTS[hex]);
  throw new Error(`docs-diagrams: ${where}: the colour ${literal} is neither one of the theme's nor a known constant of Mermaid's`);
}

/** A colour literal as six hex digits and its opacity; the browser writes the rules' colours as rgb() and rgba(). */
function parseColour(literal, where) {
  const s = literal.toLowerCase().trim();
  const named = { black: '#000000', white: '#ffffff' }[s];
  if (named) return { hex: named, alpha: 1 };
  let m = /^#([0-9a-f]{3,8})$/.exec(s);
  if (m) {
    let h = m[1];
    if (h.length === 3 || h.length === 4) h = [...h].map((c) => c + c).join('');
    const alpha = h.length === 8 ? parseInt(h.slice(6), 16) / 255 : 1;
    return { hex: '#' + h.slice(0, 6), alpha };
  }
  m = /^rgba?\(\s*(\d+)[,\s]\s*(\d+)[,\s]\s*(\d+)\s*(?:[,/]\s*([\d.]+%?))?\s*\)$/.exec(s);
  if (m) {
    const hex = '#' + m.slice(1, 4).map((n) => Number(n).toString(16).padStart(2, '0')).join('');
    const a = m[4] === undefined ? 1 : m[4].endsWith('%') ? Number(m[4].slice(0, -1)) / 100 : Number(m[4]);
    return { hex, alpha: a };
  }
  throw new Error(`docs-diagrams: ${where}: the colour ${literal} cannot be read`);
}

const COLOUR = /#[0-9a-fA-F]{3,8}\b|rgba?\([^)]*\)|hsla?\([^)]*\)|(?<=[:\s,(])(?:black|white)(?![-\w])/g;

/** The Mermaid blocks of a page: a fence ```mermaid at the start of a line to the next ``` at the start of a line. */
function blocks(text) {
  const out = [];
  const re = /^```mermaid\n([\s\S]*?)^```$/gm;
  for (let m; (m = re.exec(text)); ) out.push(m[1]);
  return out;
}

/** The title and description of a block: its accTitle and accDescr statements, or the same as `%%` comments. */
function labels(code, where) {
  const pick = (key) => {
    const m = new RegExp(`^\\s*(?:%%\\s*)?${key}\\s*:\\s*(.+?)\\s*$`, 'm').exec(code);
    return m?.[1];
  };
  const title = pick('accTitle');
  const desc = pick('accDescr');
  if (!title || !desc) throw new Error(`docs-diagrams: ${where}: a diagram needs accTitle and accDescr (one line each)`);
  return { title, desc };
}

function pages(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory() && !entry.name.startsWith('_') && entry.name !== 'shots') {
      for (const f of readdirSync(join(dir, entry.name))) if (f.endsWith('.md')) out.push(join(dir, entry.name, f));
    }
  }
  return out.sort();
}

const found = new Map();
for (const file of pages(manual)) {
  const page = relative(manual, file);
  for (const code of blocks(readFileSync(file, 'utf8'))) {
    const hash = createHash('sha256').update(code).digest('hex').slice(0, 12);
    if (!found.has(hash)) found.set(hash, { code, page, ...labels(code, page) });
  }
}

const font = readFileSync(join(web, 'node_modules', '@fontsource-variable', 'inter', 'files', 'inter-latin-wght-normal.woff2')).toString('base64');
const mermaidScript = join(web, 'node_modules', 'mermaid', 'dist', 'mermaid.min.js');

const browser = await chromium.launch({ args: ['--font-render-hinting=none'] });
mkdirSync(outDir, { recursive: true });
try {
  for (const [hash, d] of found) {
    // A page of its own per diagram: Mermaid's counters start afresh, so the same block draws the same SVG every time.
    const page = await browser.newPage();
    await page.setContent(
      `<!doctype html><style>@font-face{font-family:'Inter Variable';src:url(data:font/woff2;base64,${font}) format('woff2');` +
        `font-weight:100 900}body{font-family:'Inter Variable';font-feature-settings:'cv05' 1}</style><div id="host"></div>`,
    );
    await page.addScriptTag({ path: mermaidScript });
    await page.evaluate(() => document.fonts.load("16px 'Inter Variable'"));
    const svg = await page.evaluate(
      async ({ code, id, sentinel, title, desc }) => {
        /* global mermaid, document, CSSStyleRule, CSSKeyframesRule, XMLSerializer -- this function runs in the page */
        mermaid.initialize({
          startOnLoad: false,
          theme: 'base',
          themeVariables: { ...sentinel, fontFamily: "'Inter Variable'" },
          htmlLabels: false,
          flowchart: { htmlLabels: false },
          securityLevel: 'strict',
          deterministicIds: true,
          deterministicIDSeed: id,
        });
        const { svg } = await mermaid.render(id, code);
        const host = document.getElementById('host');
        host.innerHTML = svg;
        const root = host.querySelector('svg');
        const style = root.querySelector('style');
        // The rules that style nothing of this diagram go (Mermaid writes those of every shape); a selector the browser cannot test
        // stays.
        const sheet = style.sheet;
        const kept = [];
        for (const rule of Array.from(sheet.cssRules)) {
          if (rule instanceof CSSStyleRule) {
            let used;
            try {
              const sel = rule.selectorText.replace(/:(hover|focus|active)\b/g, '');
              used = root.matches(sel) || root.querySelector(sel) !== null;
            } catch {
              used = true;
            }
            if (used) kept.push(rule.cssText);
          } else if (!(rule instanceof CSSKeyframesRule)) {
            kept.push(rule.cssText);
          }
        }
        // Inline styles and presentation colours become classes (the site's CSP admits a style element with its nonce, never a
        // style attribute): a style attribute's declarations keep their precedence with !important, a presentation attribute's stay
        // below every rule with :where().
        const classes = new Map();
        const classFor = (decl, strong) => {
          const key = (strong ? '!' : '') + decl;
          if (!classes.has(key)) classes.set(key, { name: `${strong ? 's' : 'p'}${classes.size}`, decl, strong });
          return classes.get(key).name;
        };
        const COLOUR_ATTRS = ['fill', 'stroke', 'color', 'stop-color', 'flood-color', 'lighting-color'];
        for (const el of [root, ...Array.from(root.querySelectorAll('*'))]) {
          const presentation = [];
          for (const a of COLOUR_ATTRS) {
            const v = el.getAttribute(a);
            if (v !== null && !/^(none|transparent|currentcolor|inherit)$/i.test(v) && !v.startsWith('url(')) {
              presentation.push(`${a}:${v}`);
              el.removeAttribute(a);
            }
          }
          if (presentation.length) el.classList.add(classFor(presentation.join(';'), false));
          const inline = el.getAttribute('style');
          el.removeAttribute('style');
          if (el === root || !inline || !inline.trim()) continue;
          el.classList.add(classFor(inline.trim().replace(/;\s*$/, ''), true));
        }
        for (const { name, decl, strong } of classes.values()) {
          const body = decl
            .split(';')
            .map((d) => d.trim())
            .filter(Boolean)
            .map((d) => (strong ? `${d} !important` : d))
            .join(';');
          kept.push(strong ? `#${id} .${name}{${body}}` : `:where(#${id} .${name}){${body}}`);
        }
        style.textContent = kept.join('');
        // Every id carries the diagram's prefix, so two diagrams of one page never share one, and every reference follows.
        const renamed = new Map();
        for (const el of Array.from(root.querySelectorAll('[id]'))) {
          if (!el.id.startsWith(id)) {
            const next = `${id}-${el.id}`;
            renamed.set(el.id, next);
            el.id = next;
          }
        }
        const fix = (v) => v.replace(/url\(#([^)]+)\)/g, (m, ref) => (renamed.has(ref) ? `url(#${renamed.get(ref)})` : m));
        for (const el of Array.from(root.querySelectorAll('*'))) {
          for (const a of Array.from(el.attributes)) {
            if (a.value.includes('url(#')) el.setAttribute(a.name, fix(a.value));
            if ((a.name === 'href' || a.name === 'xlink:href') && a.value.startsWith('#') && renamed.has(a.value.slice(1))) {
              el.setAttribute(a.name, '#' + renamed.get(a.value.slice(1)));
            }
          }
        }
        style.textContent = fix(style.textContent);
        // The accessible name and description, from accTitle and accDescr; Mermaid's own go.
        for (const el of Array.from(root.querySelectorAll(':scope > title, :scope > desc'))) el.remove();
        for (const a of ['aria-labelledby', 'aria-describedby', 'aria-roledescription', 'role', 'width', 'height']) root.removeAttribute(a);
        const ns = 'http://www.w3.org/2000/svg';
        const t = document.createElementNS(ns, 'title');
        t.id = `${id}-title`;
        t.textContent = title;
        const ds = document.createElementNS(ns, 'desc');
        ds.id = `${id}-desc`;
        ds.textContent = desc;
        root.prepend(t, ds);
        const [, , w, h] = root.getAttribute('viewBox').split(/\s+/).map(Number);
        root.setAttribute('width', String(Math.ceil(w)));
        root.setAttribute('height', String(Math.ceil(h)));
        root.setAttribute('role', 'img');
        root.setAttribute('aria-labelledby', `${id}-title`);
        root.setAttribute('aria-describedby', `${id}-desc`);
        return new XMLSerializer().serializeToString(root);
      },
      { code: d.code, id: `d-${hash}`, sentinel, title: d.title, desc: d.desc },
    );
    await page.close();
    let out = svg.replace(/<style>([\s\S]*?)<\/style>/, (_, css) => {
      const rewritten = css
        .replace(COLOUR, (c) => rewriteColour(c, d.page))
        .replace(/font-family:\s*["']Inter Variable["']/g, "font-family: 'Inter Variable', sans-serif; font-feature-settings: 'cv05' 1");
      return `<style>${rewritten}</style>`;
    });
    // What the site's CSP and its renderer admit: one style element, no style attribute, no script, no foreign object, no
    // colour outside the style element.
    const outside = out.replace(/<style>[\s\S]*?<\/style>/, '');
    const problems = [
      [/ style="/.test(out), 'a style attribute'],
      [/<script|<foreignObject| on[a-z]+="/i.test(out), 'a script, a handler or a foreign object'],
      [(out.match(/<style>/g) ?? []).length !== 1, 'not exactly one style element'],
      [/#[0-9a-fA-F]{3,8}\b|rgba?\(/.test(outside.replace(/(href|url\()="?#[^")]*/g, '')), 'a colour outside the style element'],
    ].filter(([bad]) => bad);
    if (problems.length) throw new Error(`docs-diagrams: ${d.page}, d-${hash}: ${problems.map(([, w]) => w).join(', ')}`);
    out = out.replace(/^<svg /, '<svg ');
    writeFileSync(join(outDir, `${hash}.svg`), out + '\n');
    console.log(`docs-diagrams: ${d.page}: ${hash}.svg (${out.length} bytes)`);
  }
} finally {
  await browser.close();
}

for (const f of existsSync(outDir) ? readdirSync(outDir) : []) {
  if (f.endsWith('.svg') && !found.has(f.slice(0, -4))) {
    rmSync(join(outDir, f));
    console.log(`docs-diagrams: removed ${f}, which no block names`);
  }
}
const manifest = {
  mermaid: mermaidVersion,
  diagrams: Object.fromEntries([...found].sort(([a], [b]) => a.localeCompare(b)).map(([hash, d]) => [hash, d.page])),
};
writeFileSync(join(outDir, 'manifest.json'), JSON.stringify(manifest, null, 2) + '\n');
console.log(`docs-diagrams: ${found.size} diagram(s), mermaid ${mermaidVersion}`);
