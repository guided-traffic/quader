// What `make web-audit` says of an answer of the npm registry (scripts/audit-report.mjs), on answers, a lock file and notices of the
// test's own.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { noticed, report } from './audit-report.mjs';

const lock = {
  packages: {
    '': { dependencies: { shown: '1.0.0' }, devDependencies: { '@angular/build': '2.0.0', checker: '3.0.0' } },
    'node_modules/shown': { version: '1.0.0' },
    'node_modules/@angular/build': { version: '2.0.0', dependencies: { bundler: '^4.0.0' }, peerDependencies: { checker: '*' }, peerDependenciesMeta: { checker: { optional: true } } },
    'node_modules/bundler': { version: '4.0.0', dependencies: { shared: '^5.0.0' } },
    'node_modules/checker': { version: '3.0.0', dependencies: { shared: '^4.0.0' } },
    'node_modules/checker/node_modules/shared': { version: '4.1.0' },
    'node_modules/shared': { version: '5.1.0' },
  },
};
const browser = noticed(['---\nPackage: shown\nLicense: "MIT"\n']);

/** An entry of the registry's answer: a package with an advisory of its own. */
const entry = (name, severity, node, fixAvailable, more = {}) => ({
  [name]: { name, severity, via: [{ title: `${name} is wrong`, url: 'https://github.com/advisories/GHSA-aaaa-bbbb-cccc', severity }], nodes: [node], fixAvailable, ...more },
});
const said = (vulnerabilities) => report({ answer: JSON.stringify({ vulnerabilities, metadata: { dependencies: { total: 6 } } }), lock, browser });
const rows = (r) => r.text.split('\n').filter((l) => l.startsWith('| ') && !l.startsWith('| Where')).map((l) => l.split(' | ').slice(0, 3).join(' ').slice(2));

test('the packages with an advisory stand in three groups, the browser first; one warning, of the heavy one a version ends', () => {
  const r = said({
    ...entry('shared', 'critical', 'node_modules/checker/node_modules/shared', true),
    ...entry('bundler', 'high', 'node_modules/bundler', { name: '@angular/build', version: '2.1.0', isSemVerMajor: false }),
    ...entry('shown', 'high', 'node_modules/shown', false),
    // The registry also names each package that needs one of them; it has no advisory of its own.
    '@angular/build': { name: '@angular/build', severity: 'high', via: ['bundler'], nodes: ['node_modules/@angular/build'], fixAvailable: true },
  });
  assert.deepEqual(rows(r), ['in the browser shown 1.0.0 high', 'in the build bundler 4.0.0 high', 'in the tests and tools shared 4.1.0 critical']);
  assert.match(r.text, /^3 of 6 packages have an advisory: 1 in the browser, 1 in the build, 1 in the tests and tools\.$/m);
  assert.match(r.text, /bundler.*\[bundler is wrong\]\(https:\/\/github\.com\/advisories\/GHSA-aaaa-bbbb-cccc\) \| @angular\/build 2\.1\.0 \|$/m);
  assert.match(r.text, /shown is wrong.*\| no version yet \|$/m);
  assert.deepEqual(r.warnings, ['bundler 4.0.0, in the build, has an advisory of the weight high; @angular/build 2.1.0 ends it']);
});

test('a package that two groups use counts to the first of them, and a moderate one warns of nothing', () => {
  const r = said(entry('shared', 'moderate', 'node_modules/checker/node_modules/shared', true, { nodes: ['node_modules/checker/node_modules/shared', 'node_modules/shared'] }));
  assert.deepEqual(rows(r), ['in the build shared 4.1.0, 5.1.0 moderate']);
  assert.deepEqual(r.warnings, []);
});

test("an advisory's words are text, and only an address of the advisories is a link", () => {
  const via = [{ title: 'a | b\n::error::<img> [c](d) `e`', url: 'https://example.com/', severity: 'low' }];
  const r = said(entry('bundler', 'low', 'node_modules/bundler', true, { via }));
  assert.match(r.text, /\| a \\\| b ::error::&lt;img> \\\[c\\\]\(d\) \\`e\\` \| an update of bundler in the lock file \|$/m);
});

test('no advisory is one line, and so is an answer that is none', () => {
  assert.deepEqual(said({}), { text: 'No package of web/package-lock.json has an advisory (6 packages).', warnings: [] });
  for (const answer of ['', '<html>', 'null', JSON.stringify({ message: 'request failed', error: { code: 'ENOTFOUND' } })]) {
    assert.deepEqual(report({ answer, lock, browser }), { text: 'The registry did not answer the audit.', warnings: [] });
  }
});
