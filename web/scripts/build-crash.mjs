// What a build of the web that a signal ended ran on (Q-ARCH-5540): the bundler's native modules die without a word of their own, so
// build-embed.mjs prints these lines after the signal. They tell a build that ran out of memory from one that crashed, and name the
// C library and the bounds it ran with. A crash has one cause to find: nothing here repeats the build.
import { readFileSync } from 'node:fs';
import { availableParallelism, totalmem } from 'node:os';
import { join } from 'node:path';

const GIB = 1024 ** 3;
const UNREAD = 'not readable';

const thisMachine = {
  read: (path) => readFileSync(path, 'utf8'),
  header: () => {
    process.report.excludeNetwork = true;
    return process.report.getReport().header;
  },
  node: () => process.version,
  platform: () => `${process.platform}/${process.arch}`,
  cores: () => availableParallelism(),
  memory: () => totalmem(),
  env: process.env,
};

/** What `f` answers, or that it cannot be read: the report never throws. */
function said(f) {
  try {
    return f() ?? UNREAD;
  } catch {
    return UNREAD;
  }
}

const gib = (bytes) => `${(bytes / GIB).toFixed(1)} GiB`;
/** A size of a cgroup file: bytes, or `max` where no limit is set. */
const size = (text) => (/^\d+$/.test(text) ? gib(Number(text)) : text);

/** The numbers of the build's cgroup (v2). A container that does not see its own path below /sys/fs/cgroup finds its files at the root. */
function cgroup(read) {
  const root = '/sys/fs/cgroup';
  const file = (dir, name) => said(() => read(join(root, dir, name)).trim());
  const own = said(() => /^0::(\/.*)$/m.exec(read('/proc/self/cgroup'))?.[1]);
  const dir = [own, '/'].find((d) => d !== UNREAD && file(d, 'memory.max') !== UNREAD);
  const at = dir ?? '/';
  const values = [
    `memory.max ${size(file(at, 'memory.max'))}`,
    `memory.peak ${size(file(at, 'memory.peak'))}`,
    `oom_kill ${said(() => /^oom_kill (\d+)$/m.exec(file(at, 'memory.events'))?.[1])}`,
    `pids.max ${file(at, 'pids.max')}`,
    `pids.peak ${file(at, 'pids.peak')}`,
  ];
  return `cgroup${dir === undefined ? '' : ` ${dir}`}: ${values.join(', ')}`;
}

/** The lines for a build a signal ended after `seconds`; none for one that ended with an exit code. */
export function crashReport({ signal, seconds }, { read, header, node, platform, cores, memory, env } = thisMachine) {
  if (!signal) return [];
  const libc = said(() => {
    const version = header().glibcVersionRuntime;
    return version ? `glibc ${version}` : 'no glibc';
  });
  return [
    `signal: ${signal} after ${Math.round(seconds)} s`,
    `Node.js: ${said(node)} on ${said(platform)}, ${libc === UNREAD ? `C library ${UNREAD}` : libc}`,
    `processors: ${said(cores)}, NG_BUILD_MAX_WORKERS ${env['NG_BUILD_MAX_WORKERS'] ?? 'not set'}, CI ${env['CI'] ?? 'not set'}`,
    `memory of the machine: ${said(() => gib(memory()))}`,
    cgroup(read),
  ];
}
