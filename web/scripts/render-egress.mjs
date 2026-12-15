// The guard of a render pass against the internet (Q-UI-2149): `deploy/ui-dev/renders.sh` runs it over the logs of the quader and the
// Bastion it started, once the screens are rendered, and the pass fails when either asked a host other than this machine's. Every
// screen answers what an upstream would tell in the browser (web/e2e/renders/upstream.ts); a call the walk forgot reached the public
// registry and failed only when that registry was slow (repository-ansible-upstream-readme, 504 after 36 s, 2026-12-15). Here it fails
// on every run, at once, with the call of the screen that asked.
//
//   node scripts/render-egress.mjs <log> [<log> ...]
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

/** The hosts of this machine: the instance's own services, its sign-in provider, its object store and the stubs of the seed. */
export function ownHost(host) {
  const h = host.toLowerCase().replace(/^\[|\]$/g, '');
  return h === 'localhost' || h.endsWith('.localhost') || h === '::1' || /^127\.\d+\.\d+\.\d+$/.test(h);
}

function records(text) {
  const out = [];
  for (const line of text.split('\n')) {
    const i = line.indexOf('{');
    if (i < 0) continue;
    try {
      out.push(JSON.parse(line.slice(i)));
    } catch {
      // A line of another program in the log (the sign-in provider, a build's output).
    }
  }
  return out;
}

/**
 * The upstream requests of the log (the records `upstream request completed` of R-OPS-011) to a host that is not this machine's, each
 * with the call of the API whose trace asked it, where the log has one.
 */
export function publicRequests(text) {
  const all = records(text);
  const calls = new Map();
  for (const r of all) {
    if (r.msg === 'request completed' && r.trace_id) calls.set(r.trace_id, `${r.method} ${r.path} answered ${r.status}`);
  }
  const out = [];
  for (const r of all) {
    if (r.msg !== 'upstream request completed' || typeof r.url !== 'string') continue;
    let host;
    try {
      host = new URL(r.url).hostname;
    } catch {
      continue;
    }
    if (ownHost(host)) continue;
    out.push({
      time: r.time,
      purpose: r.purpose ?? null,
      repo: r.repo ?? null,
      request: `${r.method} ${r.url}`,
      outcome: r.error ? r.error : String(r.status),
      call: (r.trace_id && calls.get(r.trace_id)) || null,
    });
  }
  return out;
}

/** One line of the report for a request. */
export function line(p) {
  const by = p.call ? `, asked by ${p.call}` : '';
  return `  ${p.time} ${p.purpose}${p.repo ? ` of ${p.repo}` : ''}: ${p.request} (${p.outcome})${by}`;
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  const logs = process.argv.slice(2);
  if (logs.length === 0) {
    console.error('usage: node scripts/render-egress.mjs <log> [<log> ...]');
    process.exit(2);
  }
  let found = 0;
  for (const log of logs) {
    const hits = publicRequests(readFileSync(log, 'utf8'));
    if (hits.length === 0) continue;
    found += hits.length;
    console.error(`ui-renders: ${log} asked ${hits.length} time(s) a host outside this machine; a walk answers it in the browser (Q-UI-2149):`);
    for (const p of hits) console.error(line(p));
  }
  process.exit(found > 0 ? 1 : 0);
}
