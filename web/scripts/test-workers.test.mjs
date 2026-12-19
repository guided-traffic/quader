// The workers of a Vitest run (scripts/test-workers.mjs): the memory a run may use, read from a stated figure, the cgroups of a fake
// /sys/fs/cgroup and the machine, and the workers it holds, bounded by the cores.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { DIALOG_STATES, GIB, UNIT_TESTS, bytesOf, memoryLimit, workers } from './test-workers.mjs';

/** A cgroup tree with `memory.max` per path ('max' where a level sets none), and the process's own cgroup file. */
function cgroups(own, limits) {
  const dir = mkdtempSync(join(tmpdir(), 'test-workers-'));
  const root = join(dir, 'cgroup');
  for (const [path, max] of Object.entries(limits)) {
    mkdirSync(join(root, path), { recursive: true });
    writeFileSync(join(root, path, 'memory.max'), `${max}\n`);
  }
  writeFileSync(join(dir, 'self'), `0::${own}\n`);
  return { cgroupRoot: root, selfCgroup: join(dir, 'self'), done: () => rmSync(dir, { recursive: true }) };
}

test('a size is read as a pod spec and the kernel write it', () => {
  assert.equal(bytesOf('10Gi'), 10 * GIB);
  assert.equal(bytesOf('10GiB'), 10 * GIB);
  assert.equal(bytesOf('512Mi'), 512 * 1024 ** 2);
  assert.equal(bytesOf('10737418240\n'), 10 * GIB);
  assert.equal(bytesOf('max\n'), null);
  assert.equal(bytesOf('10G'), null);
});

test('the least limit counts: a pod above the container, the container itself, a stated figure, the machine', () => {
  const tree = cgroups('/kubepods/pod1/crio-1', { '/': 'max', '/kubepods': 'max', '/kubepods/pod1': 10 * GIB, '/kubepods/pod1/crio-1': 'max' });
  try {
    const at = (env, machine = 64 * GIB) => memoryLimit({ env, machine, cgroupRoot: tree.cgroupRoot, selfCgroup: tree.selfCgroup });
    assert.deepEqual(at({}), { bytes: 10 * GIB, source: 'the cgroup /kubepods/pod1' });
    assert.deepEqual(at({ WEB_TEST_MEMORY: '6Gi' }), { bytes: 6 * GIB, source: 'WEB_TEST_MEMORY' });
    assert.deepEqual(at({ WEB_TEST_MEMORY: '12Gi' }), { bytes: 10 * GIB, source: 'the cgroup /kubepods/pod1' });
    assert.deepEqual(at({}, 8 * GIB), { bytes: 8 * GIB, source: 'the machine' });
    assert.throws(() => at({ WEB_TEST_MEMORY: 'ten' }), /WEB_TEST_MEMORY=ten is not a size/);
  } finally {
    tree.done();
  }
});

test('a container in a cgroup namespace of its own sees no limit above it, and the stated figure stands for the pod', () => {
  const tree = cgroups('/', { '/': 'max' });
  try {
    const at = (env) => memoryLimit({ env, machine: 64 * GIB, cgroupRoot: tree.cgroupRoot, selfCgroup: tree.selfCgroup });
    assert.deepEqual(at({}), { bytes: 64 * GIB, source: 'the machine' });
    assert.deepEqual(at({ WEB_TEST_MEMORY: '10Gi' }), { bytes: 10 * GIB, source: 'WEB_TEST_MEMORY' });
  } finally {
    tree.done();
  }
});

test('the unit tests run 3 workers in a small runner pod, one where little is left, and the cores less one on a large machine', () => {
  assert.equal(workers(UNIT_TESTS, { memory: 10 * GIB, cores: 32 }), 3);
  assert.equal(workers(UNIT_TESTS, { memory: 4 * GIB, cores: 32 }), 1);
  assert.equal(workers(UNIT_TESTS, { memory: 128 * GIB, cores: 20 }), 19);
  assert.equal(workers(UNIT_TESTS, { memory: 128 * GIB, cores: 1 }), 1);
});

test('the dialog states open at most 8 pages, fewer where the memory is short', () => {
  assert.equal(workers(DIALOG_STATES, { memory: 10 * GIB, cores: 32 }), 8);
  assert.equal(workers(DIALOG_STATES, { memory: 128 * GIB, cores: 20 }), 8);
  assert.equal(workers(DIALOG_STATES, { memory: 6 * GIB, cores: 32 }), 6);
  assert.equal(workers(DIALOG_STATES, { memory: 10 * GIB, cores: 4 }), 3);
});
