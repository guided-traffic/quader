// Checks the pins of the Hugging Face clients images (formats/huggingface.md R-HF-017, Q-HF-14) for `make versions-check`:
//   node test/e2e/huggingfaceclients/check-pins.mjs
// It reads tools/versions.env itself, the file the Makefile includes.
// 1. E2E_HUGGINGFACECLIENTS_HF_IMAGE is docker.io/library/python:3.15-<variant>@sha256:<digest>, the Python constraints-hf.txt was resolved
//    on, and E2E_HUGGINGFACECLIENTS_HF_VERSION a release <major>.<minor>.<patch>.
// 2. constraints-hf.txt names huggingface_hub at that version and hf-xet, and every line as name==version: no dependency floats.
// 3. E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE is ghcr.io/ggml-org/llama.cpp:light-b<build>@sha256:<digest>: the project's image without a
//    framework, of one build, which TestHuggingFaceClients compares with `llama-cli --version`.
// 4. Each Dockerfile takes its base as a build argument without a default and has no literal pin of its own; Dockerfile.hf takes the version
//    the same way; build.sh passes every pin.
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
const hfImage = 'E2E_HUGGINGFACECLIENTS_HF_IMAGE';
const hfVersion = 'E2E_HUGGINGFACECLIENTS_HF_VERSION';
const llamaImage = 'E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE';

if (!/^docker\.io\/library\/python:3\.15-[a-z0-9-]+@sha256:[0-9a-f]{64}$/.test(pins[hfImage] ?? '')) {
  problems.push(`${hfImage} '${pins[hfImage]}' is not docker.io/library/python:3.15-<variant>@sha256:<digest>`);
}
if (!/^[0-9]+\.[0-9]+\.[0-9]+$/.test(pins[hfVersion] ?? '')) problems.push(`${hfVersion} '${pins[hfVersion]}' is not a release <major>.<minor>.<patch>`);
if (!/^ghcr\.io\/ggml-org\/llama\.cpp:light-b[0-9]+@sha256:[0-9a-f]{64}$/.test(pins[llamaImage] ?? '')) {
  problems.push(`${llamaImage} '${pins[llamaImage]}' is not ghcr.io/ggml-org/llama.cpp:light-b<build>@sha256:<digest>`);
}

let constraints = '';
try {
  constraints = readFileSync(join(dir, 'constraints-hf.txt'), 'utf8');
} catch {
  problems.push('constraints-hf.txt is missing');
}
const lines = constraints.split('\n').filter((l) => l.trim() !== '' && !l.startsWith('#'));
for (const l of lines) if (!/^[A-Za-z0-9._-]+==[A-Za-z0-9._+!-]+$/.test(l)) problems.push(`constraints-hf.txt: '${l}' is not name==version`);
if (!lines.includes(`huggingface_hub==${pins[hfVersion]}`)) problems.push(`constraints-hf.txt does not pin huggingface_hub==${pins[hfVersion]}`);
if (!lines.some((l) => l.startsWith('hf-xet=='))) problems.push('constraints-hf.txt does not pin hf-xet');

for (const [file, args] of [['Dockerfile.hf', ['BASE_IMAGE', 'HF_VERSION']], ['Dockerfile.llamacpp', ['BASE_IMAGE']]]) {
  const text = readFileSync(join(dir, file), 'utf8');
  for (const arg of args) if (!new RegExp(`^ARG ${arg}\\s*$`, 'm').test(text)) problems.push(`${file}: ARG ${arg} is missing or has a default`);
  for (const m of text.matchAll(/^FROM\s+(\S+)/gm)) if (m[1] !== '${BASE_IMAGE}') problems.push(`${file}: FROM ${m[1]} is not the pinned \${BASE_IMAGE}`);
}

const build = readFileSync(join(dir, 'build.sh'), 'utf8');
for (const name of [hfImage, hfVersion, llamaImage]) if (!build.includes(`$${name}`)) problems.push(`build.sh does not pass ${name}`);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
