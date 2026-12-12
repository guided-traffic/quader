import { PackageFile } from '../../api/packages-api';

/*
 * The files of a PyPI version in words (formats/pypi.md R-PYPI-021, api-and-ui.md Q-UI-2017): a person asks "is there one for my machine",
 * so each wheel says the Python and the platform its tags name (PEP 425, the platform tags of PEP 600 and PEP 656), and an sdist says it
 * is built where it is installed. A tag this table does not know is shown as written: the installer reads tags, not these words.
 */

/** What a file of a PyPI version is: a built wheel, a source distribution, or a name neither form has (shown as written). */
export type PypiFileKind = 'wheel' | 'source' | 'other';

/** One row of the table **Files**. */
export interface PypiFileRow {
  readonly file: PackageFile;
  /** The file's name, the last segment of its path. */
  readonly name: string;
  readonly kind: PypiFileKind;
  /** The Python the wheel is for, in words; null for an sdist and a name that is no wheel's. */
  readonly python: string | null;
  /** The platform the wheel is for, in words; null for an sdist and a name that is no wheel's. */
  readonly platform: string | null;
  /** The wheel's three tags as its name writes them (`cp312-cp312-manylinux_2_17_x86_64`), for the row's details; null for no wheel. */
  readonly tags: string | null;
}

/** The implementations of PEP 425's Python tag. */
const IMPLEMENTATIONS: Readonly<Record<string, string>> = {
  py: 'Python',
  cp: 'CPython',
  pp: 'PyPy',
  gp: 'GraalPy',
  ip: 'IronPython',
  jy: 'Jython',
};

/** The legacy manylinux tags and the glibc each stands for (PEP 513, PEP 571, PEP 599). */
const LEGACY_MANYLINUX: Readonly<Record<string, string>> = { manylinux1: '2.5', manylinux2010: '2.12', manylinux2014: '2.17' };

/** The architectures by the word each system's own documentation uses (Windows says x64 for amd64). */
const ARCHITECTURES: Readonly<Record<string, string>> = {
  x86_64: 'x86-64',
  amd64: 'x86-64',
  aarch64: 'arm64',
  arm64: 'arm64',
  i686: 'x86',
  i386: 'x86',
  armv7l: 'ARMv7',
  universal2: 'universal',
};

const WINDOWS: Readonly<Record<string, string>> = { win_amd64: 'x64', win32: 'x86', win_arm64: 'arm64' };

/** The rows of a version's files, in the server's order. */
export function pypiFiles(files: readonly PackageFile[]): PypiFileRow[] {
  return files.map((file) => pypiFile(file));
}

/** One file of a PyPI version, read from its name. */
export function pypiFile(file: PackageFile): PypiFileRow {
  const name = file.path.slice(file.path.lastIndexOf('/') + 1);
  if (/\.tar\.gz$|\.zip$/i.test(name)) return { file, name, kind: 'source', python: null, platform: null, tags: null };
  const parts = /\.whl$/i.test(name) ? name.slice(0, -4).split('-') : [];
  // name-version(-build)-python-abi-platform (PEP 427).
  if (parts.length < 5) return { file, name, kind: 'other', python: null, platform: null, tags: null };
  const [python, abi, platform] = parts.slice(-3) as [string, string, string];
  return { file, name, kind: 'wheel', python: pythonWords(python, abi), platform: platformWords(platform), tags: `${python}-${abi}-${platform}` };
}

/**
 * The Python of a wheel in words: each tag of a compressed set (`py2.py3`) said, `abi3` as the version or later (the stable ABI), a
 * free-threaded ABI (`cp313t`) said as such; an unknown tag as written.
 */
export function pythonWords(python: string, abi = 'none'): string {
  const stable = abi.split('.').includes('abi3');
  const freeThreaded = abi.split('.').some((a) => /^cp\d+t$/.test(a));
  return unique(
    python.split('.').map((tag) => {
      const m = /^([a-z]{2})(\d)(\d*)$/.exec(tag);
      const impl = m ? IMPLEMENTATIONS[m[1]!] : undefined;
      if (!m || !impl) return tag;
      const version = m[3] === '' ? m[2]! : `${m[2]}.${m[3]}`;
      if (stable && m[3] !== '') return $localize`:@@pypi.file.python-or-later:${impl}:impl: ${version}:version: or later`;
      if (freeThreaded) return $localize`:@@pypi.file.python-free-threaded:${impl}:impl: ${version}:version:, free-threaded`;
      return `${impl} ${version}`;
    }),
  );
}

/** The platform of a wheel in words; each tag of a compressed set said, the same words once; an unknown tag as written. */
export function platformWords(platform: string): string {
  return unique(platform.split('.').map(onePlatform));
}

function onePlatform(tag: string): string {
  if (tag === 'any') return $localize`:@@pypi.file.platform-any:Any platform`;
  const windows = WINDOWS[tag];
  if (windows) return $localize`:@@pypi.file.platform-windows:Windows ${windows}:arch:`;
  let m = /^manylinux_(\d+)_(\d+)_(.+)$/.exec(tag);
  if (m) return linux(glibc(`${m[1]}.${m[2]}`), m[3]!);
  m = /^(manylinux1|manylinux2010|manylinux2014)_(.+)$/.exec(tag);
  if (m) return linux(glibc(LEGACY_MANYLINUX[m[1]!]!), m[2]!);
  m = /^musllinux_(\d+)_(\d+)_(.+)$/.exec(tag);
  if (m) {
    const version = `${m[1]}.${m[2]}`;
    return linux($localize`:@@pypi.file.musl:musl ${version}:version: or later`, m[3]!);
  }
  m = /^macosx_(\d+)_(\d+)_(.+)$/.exec(tag);
  if (m) {
    const version = m[2] === '0' && Number(m[1]) >= 11 ? m[1]! : `${m[1]}.${m[2]}`;
    return `macOS ${version} ${arch(m[3]!)}`;
  }
  m = /^linux_(.+)$/.exec(tag);
  if (m) return `Linux ${arch(m[1]!)}`;
  return tag;
}

function glibc(version: string): string {
  return $localize`:@@pypi.file.glibc:glibc ${version}:version: or later`;
}

function linux(library: string, architecture: string): string {
  return `Linux (${library}) ${arch(architecture)}`;
}

function arch(a: string): string {
  return ARCHITECTURES[a] ?? a;
}

function unique(words: string[]): string {
  return [...new Set(words)].join(', ');
}
