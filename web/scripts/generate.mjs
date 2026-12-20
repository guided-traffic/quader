// make web-generate (run by make generate when web/node_modules is installed): every generator of the web workspace whose output
// is committed, in the order their inputs need. None needs the network or a browser; together about two seconds.
//   npm run generate:api                  src/app/api/generated/schema.d.ts from ../api/openapi.yaml (openapi-typescript)
//   scripts/brand-logo.mjs                public/brand, the two favicons, src/app/shared/brand/mark-geometry.ts
//   scripts/status-badge-drawing.mjs      ../internal/statusbadge/drawing.json (reads mark-geometry.ts)
//   scripts/readme-banner.mjs --svg-only  ../docs/images/banner-{light,dark}.svg, banner-bastion-{light,dark}.svg (reads the marks of public/brand)
// First it checks that node_modules holds the packages these generators load at the versions of package-lock.json, so a stale
// install (a lock file pulled after `npm ci`) fails with the command to run instead of writing another version's output.
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const web = join(fileURLToPath(new URL('.', import.meta.url)), '..');

/** The packages the generators load, each at exactly one version: the lock file's. */
const GENERATOR_PACKAGES = [
  'openapi-typescript',
  '@redocly/openapi-core',
  'typescript',
  'opentype.js',
  'prettier',
  '@fontsource/inter',
  'material-icons',
];

const lock = JSON.parse(readFileSync(join(web, 'package-lock.json'), 'utf8')).packages;
const stale = [];
for (const name of GENERATOR_PACKAGES) {
  const want = lock[`node_modules/${name}`]?.version ?? 'none';
  let got = 'none';
  try {
    got = JSON.parse(readFileSync(join(web, 'node_modules', name, 'package.json'), 'utf8')).version;
  } catch {
    // not installed: reported below
  }
  if (got !== want) stale.push(`${name} ${got} (the lock file: ${want})`);
}
if (stale.length > 0) {
  console.error(`web-generate: web/node_modules is not the lock file's: ${stale.join(', ')}. Run make web-ci.`);
  process.exit(1);
}

const steps = [
  ['npm', ['run', '--silent', 'generate:api']],
  [process.execPath, ['scripts/brand-logo.mjs']],
  [process.execPath, ['scripts/status-badge-drawing.mjs']],
  [process.execPath, ['scripts/readme-banner.mjs', '--svg-only']],
];
for (const [cmd, args] of steps) {
  const r = spawnSync(cmd, args, { cwd: web, stdio: 'inherit' });
  if (r.status !== 0) {
    console.error(`web-generate: ${[cmd === process.execPath ? 'node' : cmd, ...args].join(' ')} failed`);
    process.exit(r.status ?? 1);
  }
}
