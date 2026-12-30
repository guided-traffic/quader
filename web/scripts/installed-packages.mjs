// Whether npm ci brought every package package-lock.json names for this machine: node scripts/installed-packages.mjs, run in web/.
//
// npm skips an optional package whose download breaks off, says nothing and exits 0; the bundler's native module is one, and the build
// failed over a minute later with "Cannot find native binding". So an install counts only when this script exits 0: the stage web of the
// Containerfile and deploy/ui-dev/web-packages.sh run it inside each attempt (Q-ARCH-639). It fetches nothing and needs no package.
import { existsSync, readFileSync, realpathSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

/** Whether npm installs an entry of the lock file on this machine: the rule of npm's own npm-install-checks. */
export function fits(entry, machine) {
  if (entry.libc && !machine.libc) return false;
  return ['os', 'cpu', 'libc'].every((key) => !entry[key] || allows([entry[key]].flat(), machine[key]));
}

function allows(list, value) {
  if (list.length === 1 && list[0] === 'any') return true;
  if (list.includes(`!${value}`)) return false;
  return list.includes(value) || list.every((name) => name.startsWith('!'));
}

/** The sentence that names what the install left out, or nothing. */
export function check(lock, machine, exists) {
  if (!lock.packages) return 'package-lock.json names no packages';
  const wanted = Object.entries(lock.packages).filter(([path, entry]) => path !== '' && !entry.link && fits(entry, machine));
  const missing = wanted.filter(([path]) => !exists(`${path}/package.json`));
  if (missing.length === 0) return '';
  const names = missing.map(([path, entry]) => `${entry.name ?? path.split('node_modules/').at(-1)}@${entry.version}`);
  const platform = `${machine.os}/${machine.cpu}${machine.libc ? ` (${machine.libc})` : ''}`;
  return `npm ci left out ${missing.length} of the ${wanted.length} packages the lock file names for ${platform}: ${names.join(', ')}`;
}

/** The C library as npm names it; only Linux has one. */
function libc() {
  if (process.platform !== 'linux') return undefined;
  process.report.excludeNetwork = true;
  return process.report.getReport().header.glibcVersionRuntime ? 'glibc' : 'musl';
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const machine = { os: process.platform, cpu: process.arch, libc: libc() };
  const said = check(JSON.parse(readFileSync('package-lock.json', 'utf8')), machine, existsSync);
  if (said) {
    console.error(`installed-packages: ${said}`);
    process.exit(1);
  }
}
