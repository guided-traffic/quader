// Checks the pins of the Ollama client image (formats/ollama.md R-OLL-021, Q-OLL-16) for `make versions-check`:
//   node test/e2e/ollamaclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. The base image is docker.io/library/debian:13-slim@sha256:<digest>, moved by its digest only.
// 2. E2E_OLLAMACLIENTS_VERSION is v<major>.<minor>.<patch> and has a SHA-256 of 64 hex digits for each linux architecture, two different ones.
// 3. The Dockerfile takes its base, the version and both digests as build arguments without a default and has no literal pin of its own,
//    and build.sh passes every pin.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = dirname(fileURLToPath(import.meta.url));
const pins = Object.fromEntries(
  readFileSync(join(dir, '..', '..', '..', 'tools', 'versions.env'), 'utf8')
    .split('\n')
    .filter((l) => /^[A-Za-z_][A-Za-z0-9_]*=/.test(l))
    .map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
);
const problems = [];

const base = 'E2E_OLLAMACLIENTS_BASE_IMAGE';
if (!/^docker\.io\/library\/debian:13-slim@sha256:[0-9a-f]{64}$/.test(pins[base] ?? '')) {
  problems.push(`${base} '${pins[base]}' is not docker.io/library/debian:13-slim@sha256:<digest>`);
}
const version = 'E2E_OLLAMACLIENTS_VERSION';
if (!/^v[0-9]+\.[0-9]+\.[0-9]+$/.test(pins[version] ?? '')) problems.push(`${version} '${pins[version]}' is not v<major>.<minor>.<patch>`);
const sums = ['E2E_OLLAMACLIENTS_SHA256_LINUX_AMD64', 'E2E_OLLAMACLIENTS_SHA256_LINUX_ARM64'];
for (const key of sums) {
  if (!/^[0-9a-f]{64}$/.test(pins[key] ?? '')) problems.push(`${key} '${pins[key]}' is not a SHA-256`);
}
if (pins[sums[0]] === pins[sums[1]]) problems.push('both archives are pinned with the same SHA-256');

const text = readFileSync(join(dir, 'Dockerfile'), 'utf8');
for (const arg of ['BASE_IMAGE', 'VERSION', 'SHA256_LINUX_AMD64', 'SHA256_LINUX_ARM64']) {
  if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(text)) problems.push(`Dockerfile: ARG ${arg} is missing or has a default`);
}
for (const m of text.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const key of [base, version, ...sums]) {
  if (!build.includes(`$${key}`)) problems.push(`build.sh does not pass ${key}`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
