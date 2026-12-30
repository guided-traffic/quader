#!/usr/bin/env node
// What the npm registry's advisories say of the packages of web/package-lock.json, read from `npm audit --json` on standard input
// (make web-audit, docs/developer/build-and-test.md, Q-ARCH-140650). A table in three groups, first what a person's browser gets, goes to
// standard output and into the job's summary, and one warning for each package of the first two groups with an advisory of high or critical
// weight that a version ends:
//
//   in the browser          the notices of the embedded build name the package (3rdpartylicenses.txt, web/scripts/build-embed.mjs)
//   in the build            the workspace's dependencies or Angular's build need it: it runs where the release is built
//   in the tests and tools  the rest: the linters, the unit tests, the renders, the generators
//
// It reports and fails nothing: an advisory comes without a change of ours, and an update ends it. An answer that is none is one line.
import { appendFileSync, readFileSync, readdirSync, realpathSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { found } from './installed-packages.mjs';

const GROUPS = ['in the browser', 'in the build', 'in the tests and tools'];
const WEIGHTS = ['critical', 'high', 'moderate', 'low', 'info'];
/** The packages of devDependencies the applications are built with; every one of dependencies counts to the build too. */
const BUILDERS = ['@angular/build', '@angular/cli', '@angular/compiler-cli', 'typescript'];

/** The packages the notices of the embedded build name. */
export function noticed(texts) {
  return new Set(texts.flatMap((t) => [...t.matchAll(/^Package: (\S+)$/gm)].map((m) => m[1])));
}

/** The paths of the lock file the build needs, through others, each name found as Node.js finds it: the nearest node_modules above. */
function neededByBuild(packages) {
  const root = packages[''] ?? {};
  const out = new Set();
  const stack = [...Object.keys(root.dependencies ?? {}), ...BUILDERS].map((name) => found(packages, '', name));
  while (stack.length) {
    const path = stack.pop();
    if (path === undefined || out.has(path)) continue;
    out.add(path);
    const p = packages[path];
    const peers = Object.keys(p.peerDependencies ?? {}).filter((name) => !p.peerDependenciesMeta?.[name]?.optional);
    for (const name of [...Object.keys(p.dependencies ?? {}), ...Object.keys(p.optionalDependencies ?? {}), ...peers]) stack.push(found(packages, path, name));
  }
  return out;
}

/** A text of the registry as one line of a Markdown table's cell. */
const words = (text) => String(text).replace(/\s+/g, ' ').trim().replace(/[\\|`[\]]/g, '\\$&').replace(/</g, '&lt;');

/** The advisories of an answer of `npm audit --json`: its packages with one of their own, or null for an answer that is none. */
function answered(answer) {
  try {
    const { vulnerabilities, metadata } = JSON.parse(answer);
    if (vulnerabilities === null || typeof vulnerabilities !== 'object') return null;
    const of = Object.values(vulnerabilities).map((v) => ({ ...v, own: v.via.filter((x) => typeof x === 'object') }));
    return { found: of.filter((v) => v.own.length > 0), total: metadata.dependencies.total };
  } catch {
    return null;
  }
}

/**
 * The report of an answer.
 * @param {{ answer: string, lock: { packages: Record<string, any> }, browser: Set<string> }} input `browser` are the packages of the notices
 * @returns {{ text: string, warnings: string[] }}
 */
export function report({ answer, lock, browser }) {
  const read = answered(answer);
  if (!read) return { text: 'The registry did not answer the audit.', warnings: [] };
  const { found, total } = read;
  if (found.length === 0) return { text: `No package of web/package-lock.json has an advisory (${total} packages).`, warnings: [] };
  const build = neededByBuild(lock.packages);
  const rows = found.map((v) => {
    const weight = WEIGHTS.find((w) => v.own.some((x) => x.severity === w)) ?? v.severity;
    const versions = [...new Set(v.nodes.map((n) => lock.packages[n]?.version).filter(Boolean))];
    const fix = v.fixAvailable;
    const ended = !fix ? null : typeof fix === 'object' ? `${words(fix.name)} ${words(fix.version)}${fix.isSemVerMajor ? ' (a major version)' : ''}` : `an update of ${words(v.name)} in the lock file`;
    return { name: words([v.name, versions.join(', ')].join(' ')), group: browser.has(v.name) ? 0 : v.nodes.some((n) => build.has(n)) ? 1 : 2, weight, ended, own: v.own };
  });
  rows.sort((a, b) => a.group - b.group || WEIGHTS.indexOf(a.weight) - WEIGHTS.indexOf(b.weight) || a.name.localeCompare(b.name));
  const link = (x) => (/^https:\/\/github\.com\/advisories\/GHSA(-\w{4}){3}$/.test(x.url) ? `[${words(x.title)}](${x.url})` : words(x.title));
  const counts = GROUPS.map((g, i) => `${rows.filter((r) => r.group === i).length} ${g}`).join(', ');
  return {
    text: [
      `${rows.length} of ${total} packages have an advisory: ${counts}.`,
      '',
      '| Where | Package | Weight | Advisories | Ended by |',
      '|---|---|---|---|---|',
      ...rows.map((r) => `| ${GROUPS[r.group]} | ${r.name} | ${words(r.weight)} | ${r.own.map(link).join('; ')} | ${r.ended ?? 'no version yet'} |`),
    ].join('\n'),
    warnings: rows
      .filter((r) => r.group < 2 && ['critical', 'high'].includes(r.weight) && r.ended)
      .map((r) => `${r.name}, ${GROUPS[r.group]}, has an advisory of the weight ${r.weight}; ${r.ended} ends it`),
  };
}

/** The notices of the embedded build: of both applications, one per language, and of the documentation. */
function builtNotices(root) {
  const at = ['internal/webui/dist', 'internal/bastion/gui/dist', 'internal/manual/dist'].map((d) => join(root, d));
  const files = at.flatMap((d) => readdirSync(d, { recursive: true }).map(String).filter((p) => /(^|[\\/])3rdpartylicenses\.txt$/.test(p)).map((p) => join(d, p)));
  return files.map((f) => readFileSync(f, 'utf8'));
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const web = join(dirname(fileURLToPath(import.meta.url)), '..');
  const notices = builtNotices(join(web, '..'));
  if (notices.length === 0) {
    console.error('audit-report: the notices of the embedded build name what a browser gets, and there are none: run make web-embed first');
    process.exit(1);
  }
  const { text, warnings } = report({ answer: readFileSync(0, 'utf8'), lock: JSON.parse(readFileSync(join(web, 'package-lock.json'), 'utf8')), browser: noticed(notices) });
  console.log(text);
  for (const w of warnings) console.log(`::warning title=make web-audit::${w}`);
  if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `### Advisories of the web workspace's packages\n\n${text}\n\n`);
}
