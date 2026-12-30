// Whether an install brought every package the lock file names for this machine (scripts/installed-packages.mjs), on lock files and
// folders of the test's own.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { check, fits } from './installed-packages.mjs';

const linux = { os: 'linux', cpu: 'x64', libc: 'glibc' };
const mac = { os: 'darwin', cpu: 'arm64', libc: undefined };

const lock = {
  packages: {
    '': { name: 'web' },
    'node_modules/rolldown': { version: '1.2.15' },
    'node_modules/rolldown/node_modules/tslib': { version: '2.8.1' },
    'node_modules/@rolldown/binding-linux-x64-gnu': { version: '1.2.15', optional: true, os: ['linux'], cpu: ['x64'], libc: ['glibc'] },
    'node_modules/@rolldown/binding-linux-x64-musl': { version: '1.2.15', optional: true, os: ['linux'], cpu: ['x64'], libc: ['musl'] },
    'node_modules/@rolldown/binding-darwin-arm64': { version: '1.2.15', optional: true, os: ['darwin'], cpu: ['arm64'] },
    'node_modules/local': { link: true, resolved: 'local' },
  },
};

/** What the check says of an install with the packages `there`. */
function checked(there, machine = linux, file = lock) {
  const present = new Set(there.map((path) => `${path}/package.json`));
  return check(file, machine, (path) => present.has(path));
}

const all = ['node_modules/rolldown', 'node_modules/rolldown/node_modules/tslib', 'node_modules/@rolldown/binding-linux-x64-gnu'];

test('the native module of this platform was left out: it is named, with its version', () => {
  assert.equal(
    checked(all.slice(0, 2)),
    'npm ci left out 1 of the 3 packages the lock file names for linux/x64 (glibc): @rolldown/binding-linux-x64-gnu@1.2.15',
  );
});

test('only the modules of other platforms, the root and a link are missing: nothing to say', () => {
  assert.equal(checked(all), '');
  assert.equal(checked([...all.slice(0, 2), 'node_modules/@rolldown/binding-darwin-arm64'], mac), '');
});

test('a package without a platform was left out: it is named, a nested one by its own name', () => {
  assert.equal(
    checked(['node_modules/@rolldown/binding-darwin-arm64'], mac),
    'npm ci left out 2 of the 3 packages the lock file names for darwin/arm64: rolldown@1.2.15, tslib@2.8.1',
  );
});

test('what only a module of another platform needs is not missing, also through a second package; what this platform shares with it is', () => {
  const wasm = {
    packages: {
      '': { dependencies: { rolldown: '1' }, devDependencies: { lint: '1' } },
      'node_modules/rolldown': { version: '1.0.0', optionalDependencies: { '@rolldown/wasm': '1', '@rolldown/linux': '1' } },
      'node_modules/@rolldown/linux': { version: '1.0.0', optional: true, os: ['linux'] },
      'node_modules/@rolldown/wasm': { version: '1.0.0', optional: true, cpu: ['wasm32'], dependencies: { runtime: '1', shared: '1' } },
      'node_modules/@rolldown/wasm/node_modules/runtime': { version: '1.0.0', optional: true, dependencies: { util: '1' } },
      'node_modules/util': { version: '1.0.0', optional: true },
      'node_modules/shared': { version: '1.0.0', optional: true },
      'node_modules/runtime': { version: '2.0.0', optional: true },
      'node_modules/lint': { version: '1.0.0', optionalDependencies: { shared: '1', runtime: '2' } },
    },
  };
  const brought = ['rolldown', '@rolldown/linux', 'shared', 'runtime', 'lint'].map((name) => `node_modules/${name}`);
  assert.equal(checked(brought, linux, wasm), '');
  assert.equal(
    checked(['node_modules/rolldown', 'node_modules/lint'], linux, wasm),
    'npm ci left out 3 of the 5 packages the lock file names for linux/x64 (glibc): @rolldown/linux@1.0.0, shared@1.0.0, runtime@2.0.0',
  );
});

test('a lock file without packages is no answer', () => {
  assert.equal(checked([], linux, { dependencies: {} }), 'package-lock.json names no packages');
});

test('a platform fits as npm decides it', () => {
  const musl = { ...linux, libc: 'musl' };
  for (const [entry, machine, want] of [
    [{}, linux, true],
    [{ libc: 'glibc' }, linux, true],
    [{ libc: ['glibc'] }, linux, true],
    [{ libc: 'glibc' }, musl, false],
    [{ libc: ['musl'] }, musl, true],
    [{ libc: 'glibc' }, mac, false],
    [{ libc: ['!musl'] }, mac, false],
    [{ os: ['!win32'] }, linux, true],
    [{ os: '!linux' }, linux, false],
    [{ os: ['!win32', 'darwin'] }, linux, false],
    [{ os: ['any'] }, linux, true],
    [{ os: ['linux', 'darwin'], cpu: ['arm64'] }, linux, false],
    [{ cpu: ['!arm', '!arm64'] }, linux, true],
  ]) {
    assert.equal(fits(entry, machine), want, `${JSON.stringify(entry)} on ${JSON.stringify(machine)}`);
  }
});
