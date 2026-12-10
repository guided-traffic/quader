// Checks the pins of the Terraform clients images (formats/terraform.md R-TF-014, Q-TF-4) for `make versions-check`:
//   node test/e2e/terraformclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. The base image is docker.io/library/debian:13-slim@sha256:<digest>: one Debian release for the three clients, moved by its digest only.
// 2. E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION is a 1.5 release, the oldest Terraform the format supports; TERRAFORM_VERSION is a newer
//    Terraform; TOFU_VERSION an OpenTofu release; every version is v<major>.<minor>.<patch> and has a SHA-256 of 64 hex digits for each
//    linux architecture, and no two of the six digests are the same.
// 3. The Dockerfile takes its base, the client, the version and both digests as build arguments without a default and has no literal pin of
//    its own, and build.sh passes every pin.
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

const base = 'E2E_TERRAFORMCLIENTS_BASE_IMAGE';
if (!/^docker\.io\/library\/debian:13-slim@sha256:[0-9a-f]{64}$/.test(pins[base] ?? '')) {
  problems.push(`${base} '${pins[base]}' is not docker.io/library/debian:13-slim@sha256:<digest>`);
}

const clients = [
  { name: 'terraform15', version: 'E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION', sums: 'E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_', series: /^v1\.5\.[0-9]+$/ },
  { name: 'terraform', version: 'TERRAFORM_VERSION', sums: 'TERRAFORM_SHA256_LINUX_', series: /^v[0-9]+\.[0-9]+\.[0-9]+$/ },
  { name: 'tofu', version: 'TOFU_VERSION', sums: 'TOFU_SHA256_LINUX_', series: /^v[0-9]+\.[0-9]+\.[0-9]+$/ },
];
const digests = [];
for (const c of clients) {
  const v = pins[c.version] ?? '';
  if (!c.series.test(v)) problems.push(`${c.version} '${v}' is not a release the ${c.name} client stands for`);
  for (const arch of ['AMD64', 'ARM64']) {
    const key = c.sums + arch;
    if (!/^[0-9a-f]{64}$/.test(pins[key] ?? '')) problems.push(`${key} '${pins[key]}' is not a SHA-256`);
    digests.push(pins[key]);
  }
}
if (new Set(digests).size !== digests.length) problems.push('two of the clients archives are pinned with the same SHA-256');
const minor = (v) => Number((v ?? '').split('.')[1]);
if (!(minor(pins.TERRAFORM_VERSION) > 5)) problems.push(`TERRAFORM_VERSION '${pins.TERRAFORM_VERSION}' is not newer than the oldest supported Terraform`);

const text = readFileSync(join(dir, 'Dockerfile'), 'utf8');
for (const arg of ['BASE_IMAGE', 'CLIENT', 'VERSION', 'SHA256_LINUX_AMD64', 'SHA256_LINUX_ARM64']) {
  if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(text)) problems.push(`Dockerfile: ARG ${arg} is missing or has a default`);
}
for (const m of text.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`Dockerfile: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const key of [base, ...clients.flatMap((c) => [c.version, c.sums + 'AMD64', c.sums + 'ARM64'])]) {
  if (!build.includes(`$${key}`)) problems.push(`build.sh does not pass ${key}`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
