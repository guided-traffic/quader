// Checks the pins of the Conan client image (formats/conan.md R-CONAN-030, Q-CONAN-37) for `make versions-check`:
//   node test/e2e/conanclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. E2E_CONANCLIENTS_CONAN_VERSION is a release <n>.<n>.<n> with a `# renovate: datasource=pypi depName=conan` line above it.
// 2. constraints.txt names every package as name==version with a --hash=sha256:<64 hex> for each of its files, and Conan at the pin: a pin
//    that moved alone would fail the image build on the constraints.
// 3. The Dockerfile takes its base and the version as build arguments without a default, installs with --require-hashes and has no
//    literal pin of its own; build.sh passes the PyPI set's Python image and the pin.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = dirname(fileURLToPath(import.meta.url));
const envLines = readFileSync(join(dir, '..', '..', '..', 'tools', 'versions.env'), 'utf8').split('\n');
const pins = Object.fromEntries(
  envLines.filter((l) => /^[A-Za-z_][A-Za-z0-9_]*=/.test(l)).map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
);
const problems = [];
const pin = 'E2E_CONANCLIENTS_CONAN_VERSION';

if (!/^[0-9]+\.[0-9]+\.[0-9]+$/.test(pins[pin] ?? '')) problems.push(`${pin} '${pins[pin]}' is not a release <n>.<n>.<n>`);
const at = envLines.findIndex((l) => l.startsWith(`${pin}=`));
if (at < 1 || envLines[at - 1] !== '# renovate: datasource=pypi depName=conan') {
  problems.push(`${pin} has no '# renovate: datasource=pypi depName=conan' line directly above it`);
}

// One entry per package: its line and the --hash lines continued below it.
const entries = readFileSync(join(dir, 'constraints.txt'), 'utf8')
  .split('\n')
  .filter((l) => l.trim() !== '' && !l.startsWith('#'))
  .join('\n')
  .split(/\n(?=[A-Za-z0-9])/);
let conan = '';
for (const e of entries) {
  const words = e.replace(/\\\n/g, ' ').trim().split(/\s+/);
  const [name, version] = words[0].split('==');
  if (!/^[A-Za-z0-9._-]+$/.test(name ?? '') || !/^[A-Za-z0-9._+!-]+$/.test(version ?? '')) {
    problems.push(`constraints.txt: '${words[0]}' is not name==version`);
  }
  const hashes = words.slice(1);
  if (hashes.length === 0 || hashes.some((h) => !/^--hash=sha256:[0-9a-f]{64}$/.test(h))) {
    problems.push(`constraints.txt: ${words[0]} has no --hash=sha256:<digest> for each of its files`);
  }
  if ((name ?? '').toLowerCase() === 'conan') conan = version;
}
if (conan !== pins[pin]) problems.push(`constraints.txt pins conan ${conan || 'not at all'}, ${pin} is ${pins[pin]}`);

const dockerfile = readFileSync(join(dir, 'Dockerfile'), 'utf8');
for (const arg of ['BASE_IMAGE', 'CONAN_VERSION']) {
  if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(dockerfile)) problems.push(`Dockerfile: ARG ${arg} is missing or has a default`);
}
for (const m of dockerfile.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);
if (!dockerfile.includes('--require-hashes')) problems.push('Dockerfile: the pip install does not check every download (--require-hashes)');

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const name of ['E2E_PYPICLIENTS_IMAGE', pin]) if (!build.includes(`$${name}`)) problems.push(`build.sh does not pass ${name}`);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
