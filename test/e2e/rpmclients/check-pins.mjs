// Checks the pins of the RPM client images (formats/rpm.md R-RPM-023, R-RPM-032, Q-RPM-28) for `make versions-check`:
//   node test/e2e/rpmclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. Each pin is <image>:<tag>@sha256:<digest> of the image and release its name says (almalinux 10, fedora 45, opensuse/leap 16.0): the
//    three clients are three releases, so a pin never moves to another tag.
// 2. The Dockerfile takes its base as a build argument without a default, has no literal pin of its own and installs nothing (no RUN);
//    build.sh passes all three pins.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = dirname(fileURLToPath(import.meta.url));
const env = readFileSync(join(dir, '..', '..', '..', 'tools', 'versions.env'), 'utf8');
const pins = Object.fromEntries(
  env.split('\n').filter((l) => /^[A-Za-z_][A-Za-z0-9_]*=/.test(l)).map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
);
const want = [
  ['E2E_RPMCLIENTS_ALMALINUX10_IMAGE', 'docker.io/library/almalinux', '10'],
  ['E2E_RPMCLIENTS_FEDORA_IMAGE', 'docker.io/library/fedora', '45'],
  ['E2E_RPMCLIENTS_LEAP16_IMAGE', 'docker.io/opensuse/leap', '16.0'],
];
const problems = [];

for (const [name, image, tag] of want) {
  const pin = pins[name] ?? '';
  if (!new RegExp(`^${image.replaceAll('.', '\\.')}:${tag.replaceAll('.', '\\.')}@sha256:[0-9a-f]{64}$`).test(pin)) {
    problems.push(`${name} '${pin}' is not ${image}:${tag}@sha256:<digest>`);
  }
}

const text = readFileSync(join(dir, 'Dockerfile'), 'utf8');
if (!/^ARG BASE_IMAGE\s*$/m.test(text)) problems.push('Dockerfile: ARG BASE_IMAGE is missing or has a default');
for (const m of text.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);
if (/^RUN\b/m.test(text)) problems.push('Dockerfile: a RUN installs or changes something; the clients are the images as their digests say');

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const [name] of want) if (!build.includes(`$${name}`)) problems.push(`build.sh does not pass ${name}`);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
