// What a build that a signal ended says about where it ran (scripts/build-crash.mjs), from injected readers.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { crashReport } from './build-crash.mjs';

const files = {
  '/proc/self/cgroup': '0::/\n',
  '/sys/fs/cgroup/memory.max': '10737418240\n',
  '/sys/fs/cgroup/memory.peak': '3221225472\n',
  '/sys/fs/cgroup/memory.events': 'low 0\nhigh 0\nmax 3\noom 1\noom_kill 1\noom_group_kill 0\n',
  '/sys/fs/cgroup/pids.max': 'max\n',
  '/sys/fs/cgroup/pids.peak': '212\n',
};

function read(path) {
  if (!(path in files)) throw new Error(`ENOENT ${path}`);
  return files[path];
}

const machine = {
  read,
  header: () => ({ glibcVersionRuntime: '2.41' }),
  node: () => 'v26.14.0',
  platform: () => 'linux/x64',
  cores: () => 32,
  memory: () => 64 * 1024 ** 3,
  env: { NG_BUILD_MAX_WORKERS: '8', CI: 'true' },
};

test('a signal: the block names it, the seconds, the C library, the workers and what the cgroup counted', () => {
  assert.deepEqual(crashReport({ signal: 'SIGSEGV', seconds: 52.4 }, machine), [
    'signal: SIGSEGV after 52 s',
    'Node.js: v26.14.0 on linux/x64, glibc 2.41',
    'processors: 32, NG_BUILD_MAX_WORKERS 8, CI true',
    'memory of the machine: 64.0 GiB',
    'cgroup /: memory.max 10.0 GiB, memory.peak 3.0 GiB, oom_kill 1, pids.max max, pids.peak 212',
  ]);
});

test('a cgroup below the root is read where the process runs, or at the root when that path is not in the container', () => {
  const at = (extra) =>
    crashReport({ signal: 'SIGKILL', seconds: 1 }, {
      ...machine,
      read: (path) => ({ '/proc/self/cgroup': '0::/pod/build\n', ...extra })[path] ?? (path === '/proc/self/cgroup' ? '' : read(path)),
    }).at(-1);
  assert.match(at({ '/sys/fs/cgroup/pod/build/memory.max': 'max\n', '/sys/fs/cgroup/pod/build/pids.peak': '7\n' }), /^cgroup \/pod\/build: memory\.max max, memory\.peak not readable, .*pids\.peak 7$/);
  assert.match(at({}), /^cgroup \/: memory\.max 10\.0 GiB/);
});

test('what cannot be read is said as such, and nothing throws', () => {
  const no = () => {
    throw new Error('no');
  };
  assert.deepEqual(crashReport({ signal: 'SIGSEGV', seconds: 0.2 }, { read: no, header: no, node: no, platform: no, cores: no, memory: no, env: {} }), [
    'signal: SIGSEGV after 0 s',
    'Node.js: not readable on not readable, C library not readable',
    'processors: not readable, NG_BUILD_MAX_WORKERS not set, CI not set',
    'memory of the machine: not readable',
    'cgroup: memory.max not readable, memory.peak not readable, oom_kill not readable, pids.max not readable, pids.peak not readable',
  ]);
  assert.match(crashReport({ signal: 'SIGSEGV', seconds: 1 }, { ...machine, header: () => ({}) })[1], /, no glibc$/);
});

test('a build that ended with an exit code gets no block', () => {
  assert.deepEqual(crashReport({ signal: null, seconds: 3 }, machine), []);
});

test('the real readers answer on this machine', () => {
  const lines = crashReport({ signal: 'SIGSEGV', seconds: 1 });
  assert.equal(lines.length, 5);
  assert.ok(lines[1].startsWith(`Node.js: ${process.version} on ${process.platform}/${process.arch}, `), lines[1]);
});
