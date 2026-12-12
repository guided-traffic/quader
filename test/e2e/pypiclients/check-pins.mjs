// Checks the pins of the PyPI client image (formats/pypi.md R-PYPI-019, Q-PYPI-21) for `make versions-check`:
//   node test/e2e/pypiclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. E2E_PYPICLIENTS_IMAGE is docker.io/library/python:3.15-<variant>@sha256:<digest>, the Python constraints.txt was resolved on, and each
//    E2E_PYPICLIENTS_<CLIENT>_VERSION a release of PEP 440's form <n>.<n>[.<n>] with a `# renovate: datasource=pypi depName=<client>` line
//    above it.
// 2. constraints.txt names every line as name==version (no dependency floats) and none of the four clients, whose pins are the four above.
// 3. The Dockerfile takes its base and the four versions as build arguments without a default and has no literal pin of its own; build.sh
//    passes every pin.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = dirname(fileURLToPath(import.meta.url));
const env = readFileSync(join(dir, '..', '..', '..', 'tools', 'versions.env'), 'utf8');
const envLines = env.split('\n');
const pins = Object.fromEntries(
  envLines.filter((l) => /^[A-Za-z_][A-Za-z0-9_]*=/.test(l)).map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
);
const problems = [];
const image = 'E2E_PYPICLIENTS_IMAGE';
const clients = { pip: 'PIP', uv: 'UV', poetry: 'POETRY', twine: 'TWINE' };

if (!/^docker\.io\/library\/python:3\.15-[a-z0-9-]+@sha256:[0-9a-f]{64}$/.test(pins[image] ?? '')) {
  problems.push(`${image} '${pins[image]}' is not docker.io/library/python:3.15-<variant>@sha256:<digest>`);
}
for (const [client, upper] of Object.entries(clients)) {
  const name = `E2E_PYPICLIENTS_${upper}_VERSION`;
  if (!/^[0-9]+\.[0-9]+(\.[0-9]+)?$/.test(pins[name] ?? '')) problems.push(`${name} '${pins[name]}' is not a release <n>.<n>[.<n>]`);
  const at = envLines.findIndex((l) => l.startsWith(`${name}=`));
  if (at < 1 || envLines[at - 1] !== `# renovate: datasource=pypi depName=${client}`) {
    problems.push(`${name} has no '# renovate: datasource=pypi depName=${client}' line directly above it`);
  }
}

let constraints = '';
try {
  constraints = readFileSync(join(dir, 'constraints.txt'), 'utf8');
} catch {
  problems.push('constraints.txt is missing');
}
const lines = constraints.split('\n').filter((l) => l.trim() !== '' && !l.startsWith('#'));
for (const l of lines) {
  if (!/^[A-Za-z0-9._-]+==[A-Za-z0-9._+!-]+$/.test(l)) problems.push(`constraints.txt: '${l}' is not name==version`);
  const name = l.split('==')[0].toLowerCase();
  if (name in clients) problems.push(`constraints.txt pins the client ${name}, whose pin is E2E_PYPICLIENTS_${clients[name]}_VERSION`);
}
if (lines.length === 0) problems.push('constraints.txt pins nothing');

const dockerfile = readFileSync(join(dir, 'Dockerfile'), 'utf8');
for (const arg of ['BASE_IMAGE', ...Object.values(clients).map((u) => `${u}_VERSION`)]) {
  if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(dockerfile)) problems.push(`Dockerfile: ARG ${arg} is missing or has a default`);
}
for (const m of dockerfile.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const name of [image, ...Object.values(clients).map((u) => `E2E_PYPICLIENTS_${u}_VERSION`)]) {
  if (!build.includes(`$${name}`)) problems.push(`build.sh does not pass ${name}`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
