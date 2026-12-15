import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { manifestDir, outDir, passId } from './paths';
import type { Shot } from './render.spec';
import { screens } from './screens';

interface Entry {
  /** The pass that wrote the manifest (passId of paths.ts). */
  readonly pass: string;
  readonly kind: string;
  readonly screen: string;
  readonly path: string;
  readonly shots: readonly Shot[];
  readonly failures: readonly string[];
}

const kindOrder = ['anonymous', 'plain', 'power', 'admin', 'auditor'];

/**
 * The global teardown of `make ui-renders`: the contact sheet `.out/ui-renders/index.html`, grouped by screen, and
 * `report.json` with what each picture measured. At the top: the failures and the screens that scroll sideways at 1024 px and
 * wider. It runs after failed renders too.
 */
export default function sheet(): void {
  writeSheet(manifestDir, outDir, passId());
}

/**
 * The contact sheet, `report.json` and `failures.txt` in `out` of the manifests in `manifests` that the pass `pass` wrote (Q-UI-2157): a
 * pass of some screens (a grep, a part) keeps the pictures and manifests of the others in the folder, and the sheet neither counts nor
 * lists them, so a failure on it is this pass's. It names how many it left out. Returns what it counted.
 */
export function writeSheet(manifests: string, out: string, pass: string): { readonly entries: number; readonly failed: number; readonly earlier: number } {
  const all: Entry[] = existsSync(manifests)
    ? readdirSync(manifests)
        .filter((f) => f.endsWith('.json'))
        .map((f) => JSON.parse(readFileSync(join(manifests, f), 'utf8')) as Entry)
    : [];
  const entries = all.filter((e) => e.pass === pass);
  const earlier = all.length - entries.length;
  mkdirSync(out, { recursive: true });
  const order = new Map(screens.map((s, i) => [s.id, i]));
  entries.sort((a, b) => (order.get(a.screen) ?? 0) - (order.get(b.screen) ?? 0) || kindOrder.indexOf(a.kind) - kindOrder.indexOf(b.kind));

  const failed = entries.filter((e) => e.failures.length > 0);
  // Sideways: the panel at any width (a phone included), and from 1024 px also a region that scrolls inside the page.
  const sideways = entries.flatMap((e) =>
    e.shots.filter((s) => s.scheme === 'light' && (s.overflowX > 1 || (s.width >= 1024 && s.regions.length > 0))),
  );
  // The layout checks' defects and the allowed findings with their reasons (layout.ts), one line per picture and element.
  const layout = entries.flatMap((e) => e.shots.flatMap((s) => (s.findings ?? []).map((f) => ({ s, f }))));
  const allowedFindings = entries.flatMap((e) => e.shots.flatMap((s) => (s.allowedFindings ?? []).map((f) => ({ s, f }))));
  writeFileSync(
    join(out, 'report.json'),
    JSON.stringify({ pass, earlier, entries, failed: failed.length, sideways: sideways.length, layout: layout.length, allowed: allowedFindings.length }, null, 1),
  );
  writeFileSync(join(out, 'failures.txt'), failed.map((e) => `${e.kind} ${e.screen} ${e.path}\n${e.failures.map((f) => `  ${f}`).join('\n')}\n`).join(''));

  const esc = (s: string): string => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  const shotLine = (s: Shot): string =>
    `<li><a href="${esc(s.file)}">${esc(s.file)}</a>${s.overflowX > 1 ? ` content ${s.overflowX} px wider` : ''}${
      s.offender ? ` (widest: ${esc(s.offender.what)}, ${s.offender.overflowX} px)` : ''
    }${s.regions
      .map((r) => ` ${esc(r.what)} ${r.overflowX} px`)
      .join(';')}</li>`;
  const groups = new Map<string, Entry[]>();
  for (const e of entries) groups.set(e.screen, [...(groups.get(e.screen) ?? []), e]);

  const sections = [...groups.entries()].map(([screen, list]) => {
    const rows = list.flatMap((e) => {
      const tabs = [...new Set(e.shots.map((s) => s.tab))];
      return tabs.map((tab) => {
        const shots = e.shots.filter((s) => s.tab === tab).sort((a, b) => a.scheme.localeCompare(b.scheme) * -1 || b.width - a.width);
        const figures = shots
          .map((s) => `<figure><a href="${esc(s.file)}"><img loading="lazy" src="${esc(s.file)}" alt="${esc(`${s.screen} ${s.scheme} ${s.width}`)}"></a><figcaption>${s.scheme} ${s.width}</figcaption></figure>`)
          .join('');
        const bad = e.failures.length ? ` class="failed" title="${esc(e.failures.join('\n'))}"` : '';
        return `<div class="row"${bad}><h3>${esc(e.kind)}${tab ? ` · ${esc(tab)}` : ''}</h3><div class="shots">${figures}</div></div>`;
      });
    });
    return `<section id="${esc(screen)}"><h2>${esc(screen)} <code>${esc(list[0]?.path ?? '')}</code></h2>${rows.join('')}</section>`;
  });

  const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Quader UI renders</title>
<style>
body { font: 14px/1.5 system-ui, sans-serif; margin: 1.5rem; color: #222; }
nav { columns: 4 14rem; margin-block-end: 1.5rem; }
nav a { display: block; }
section { border-block-start: 1px solid #ccc; padding-block: .5rem 1rem; }
h2 { font-size: 1.1rem; margin: .5rem 0; } h2 code { font-weight: 400; color: #555; }
h3 { font-size: .9rem; margin: .25rem 0; }
.row.failed h3 { color: #b00; } .row.failed h3::after { content: " (failed: hover for why)"; }
.shots { display: flex; gap: .5rem; align-items: flex-start; overflow-x: auto; }
figure { margin: 0; } figure img { width: 220px; border: 1px solid #ccc; display: block; } figcaption { font-size: 12px; color: #555; }
.findings li { margin-block-end: .25rem; }
</style></head><body>
<h1>Quader UI renders</h1>
<p>${entries.reduce((n, e) => n + e.shots.length, 0)} pictures of ${groups.size} screens, rendered by the pass that started ${esc(pass)} (<code>make ui-renders</code>)${
    earlier > 0 ? `; the renders of ${earlier} ${earlier === 1 ? 'pair' : 'pairs'} of screen and kind of user from earlier passes stay in the folder and are not counted here` : ''
  }. Each row: light, then dark, at 1440, 1024 and 390 px. Judge them against the <a href="../../docs/developer/ui-style-guide.md#checklist">checklist</a>.</p>
<h2>Failures (${failed.length})</h2>
<ul class="findings">${failed.map((e) => `<li><a href="#${esc(e.screen)}">${esc(e.screen)}</a> as ${esc(e.kind)}: ${e.failures.map(esc).join('; ')}</li>`).join('') || '<li>None.</li>'}</ul>
<h2>Layout findings (${layout.length})</h2>
<ul class="findings">${layout.map(({ s, f }) => `<li><a href="${esc(s.file)}">${esc(s.file)}</a> <b>${esc(f.check)}</b> ${esc(f.what)}${f.text ? ` "${esc(f.text)}"` : ''}: ${esc(f.detail)}${f.count > 1 ? ` (${f.count}×)` : ''}</li>`).join('') || '<li>None.</li>'}</ul>
<h2>Allowed layout findings (${allowedFindings.length})</h2>
<ul class="findings">${allowedFindings.map(({ s, f }) => `<li><a href="${esc(s.file)}">${esc(s.file)}</a> <b>${esc(f.check)}</b> ${esc(f.what)}: ${esc(f.why)}</li>`).join('') || '<li>None.</li>'}</ul>
<h2>Sideways scroll at 1024 px and wider (${sideways.length})</h2>
<ul class="findings">${sideways.map(shotLine).join('') || '<li>None.</li>'}</ul>
<h2>Screens</h2>
<nav>${[...groups.keys()].map((s) => `<a href="#${esc(s)}">${esc(s)}</a>`).join('')}</nav>
${sections.join('\n')}
</body></html>
`;
  writeFileSync(join(out, 'index.html'), html);
  console.log(
    `ui-renders: ${join(out, 'index.html')}; this pass: ${entries.length} rendered, ${failed.length} failed, ${sideways.length} sideways, ${layout.length} layout findings${
      earlier > 0 ? `; ${earlier} of earlier passes in the folder not counted` : ''
    }`,
  );
  return { entries: entries.length, failed: failed.length, earlier };
}
