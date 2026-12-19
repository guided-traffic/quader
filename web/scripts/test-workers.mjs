// How many workers a Vitest run of the web workspace may start: the unit tests (`npm test`, `make web-test`, vitest.config.mts) and the
// dialog states (`make ui-states`, vitest.states.config.mts). As many as the memory the run may use holds, never more than the cores
// less one (Vitest's own default). Without a bound the unit tests start a worker per core, and with the pipeline's 8 a run reached the
// small runner pod's 10 GiB and lost the job's runner (run 50418944804, 2026-12-19; docs/developer/build-and-test.md#the-web-tests-memory).
import { existsSync, readFileSync } from 'node:fs';
import { availableParallelism, totalmem } from 'node:os';
import { dirname, join } from 'node:path';

export const GIB = 1024 ** 3;

/** A quarter of the memory stays free: for the runner's own processes beside the run, and as the margin of the measurement below. */
export const SHARE = 0.75;

/**
 * What a run of the unit tests holds, the resident anonymous memory a cgroup counts, measured on Linux (Node 26, Vitest 5.0.5,
 * 379 spec files, 2026-12-19): 5.0 GB at 2 workers, 7.8 GB at 4, and at 8 the pod's 10 GiB. The test process and esbuild hold the
 * build (2.4 and up to 1.4 GB); a worker grows with every spec file it runs, since the files of a worker share it (`isolate: false`),
 * so the fewer the workers, the more each holds. Rounded up from the two runs: base 2.25 GiB, 1.5 GiB a worker; 10 GiB give 3.
 */
export const UNIT_TESTS = { name: 'unit tests', base: 2.25 * GIB, perWorker: 1.5 * GIB };

/**
 * What a run of the dialog states holds, measured on the development machine (macOS, physical footprint, 35 spec files,
 * 2026-12-19): 3.3 GB at 3 pages of the one Chromium, 4.2 GB at 8 and 4.3 GB at 12, the test process and esbuild 2.2 GB of it.
 * Rounded up: base 3 GiB, 0.25 GiB a page. At most 8 pages: as fast as 12 (33 s against 35 s), and what the pipeline ran before;
 * Vitest's own default is the cores less one, at most 12.
 */
export const DIALOG_STATES = { name: 'dialog states', base: 3 * GIB, perWorker: 0.25 * GIB, most: 8 };

/** Bytes of a size as a pod's spec writes it (`10Gi`, `512Mi`, `10GiB`) or a number of bytes; null for anything else. */
export function bytesOf(text) {
  const m = /^\s*(\d+(?:\.\d+)?)\s*(Ki|Mi|Gi|Ti)?B?\s*$/.exec(text ?? '');
  if (!m) return null;
  const unit = { undefined: 1, Ki: 1024, Mi: 1024 ** 2, Gi: GIB, Ti: 1024 ** 4 }[m[2]];
  return Math.floor(Number(m[1]) * unit);
}

/**
 * The memory a run may use and where that figure came from: the least of `WEB_TEST_MEMORY`, every `memory.max` on the way from the
 * process's cgroup (v2) up to the root it sees, and the machine's memory. A container in a cgroup namespace of its own does not see
 * the limit of a cgroup above its own: the pipeline's runner pods set their 10 GiB on the pod, so the jobs state it as
 * `WEB_TEST_MEMORY`.
 */
export function memoryLimit({ env = process.env, cgroupRoot = '/sys/fs/cgroup', selfCgroup = '/proc/self/cgroup', machine = totalmem() } = {}) {
  let best = { bytes: machine, source: 'the machine' };
  const take = (bytes, source) => {
    if (bytes !== null && bytes > 0 && bytes < best.bytes) best = { bytes, source };
  };
  const stated = env['WEB_TEST_MEMORY'];
  if (stated) {
    const bytes = bytesOf(stated);
    if (bytes === null) throw new Error(`WEB_TEST_MEMORY=${stated} is not a size such as 10Gi`);
    take(bytes, 'WEB_TEST_MEMORY');
  }
  const own = existsSync(selfCgroup) ? /^0::(\/.*)$/m.exec(readFileSync(selfCgroup, 'utf8'))?.[1] : undefined;
  if (own !== undefined) {
    for (let dir = join(cgroupRoot, own); dir.startsWith(cgroupRoot); dir = dirname(dir)) {
      const file = join(dir, 'memory.max');
      if (existsSync(file)) take(bytesOf(readFileSync(file, 'utf8')), `the cgroup ${dir.slice(cgroupRoot.length) || '/'}`);
      if (dir === cgroupRoot) break;
    }
  }
  return best;
}

/** As many workers as `SHARE` of the memory holds after the run's base, at least one, at most the cores less one and the cost's `most`. */
export function workers(cost, { memory, cores }) {
  const fit = Math.floor((memory * SHARE - cost.base) / cost.perWorker);
  return Math.max(1, Math.min(fit, cores - 1, cost.most ?? Infinity));
}

/** The workers of a run on this machine, with one line in the run's log that says how they were counted. */
export function testWorkers(cost, { log = console.log } = {}) {
  const memory = memoryLimit();
  const cores = availableParallelism();
  const n = workers(cost, { memory: memory.bytes, cores });
  log(`Vitest ${cost.name}: ${n} workers, for ${(memory.bytes / GIB).toFixed(1)} GiB (${memory.source}) and ${cores} cores`);
  return n;
}
