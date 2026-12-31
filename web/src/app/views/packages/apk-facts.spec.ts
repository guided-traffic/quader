import { PackageVersion } from '../../api/packages-api';
import { formatSize } from '../../features/packages/format-size';
import { formatTime } from '../../shared/time-format';
import { apkDependencies, apkFacts, apkFileHashes } from './apk-facts';

/*
 * What an apk version's metadata (internal/formats/apk/view.go) feeds the blocks of its page (formats/alpine.md R-APK-022): a fact at the
 * top of the metadata is every file's, one that stands in files is named with them (Q-APK-37451). Objects of two files, milliseconds.
 */

const file = (directory: string, extra: Record<string, unknown> = {}) => ({ directory, path: `${directory}/acme-agent-1.4.2-r0.apk`, identity: 'Q1aaa=', ...extra });
const shared = { origin: 'acme-agent', installedSize: 4812800, buildTime: '2026-12-15T00:00:00Z', commit: 'c0ffee', depends: ['busybox>=1.37', '!acme-agent-legacy'] };
const lines = (m: Record<string, unknown>) =>
  apkDependencies(m).map((g) => [g.label, ...g.entries.map((e) => `${e.alternatives[0]!.name || '-'}:${e.alternatives[0]!.written} ${e.alternatives[0]!.qualifiers}`)]);

describe('The facts of an apk version (R-APK-022)', () => {
  it('R-APK-022 names a fact once where every file declares it alike', () => {
    const m = { ...shared, files: [file('v3.25/main/aarch64'), file('v3.25/main/x86_64')] };
    expect(apkFacts(m)).toEqual([
      ['Origin', 'acme-agent'],
      ['Architecture directories', 'v3.25/main/aarch64, v3.25/main/x86_64'],
      ['Installed size', formatSize(4812800)],
      ['Built', formatTime('2026-12-15T00:00:00Z')],
      ['Commit', 'c0ffee'],
    ]);
    expect(lines(m)).toEqual([['depends', 'busybox:busybox >= 1.37', 'acme-agent-legacy:acme-agent-legacy ']]);
    expect(apkFileHashes(m, 'v3.25/main/x86_64/acme-agent-1.4.2-r0.apk').map((h) => h.label)).toEqual(['Index checksum']);
  });

  it('R-APK-022 names each value of a fact that differs with the files that declare it, by architecture', () => {
    const m = {
      origin: 'acme-agent',
      depends: ['busybox>=1.37'],
      files: [
        file('v3.25/main/aarch64', { installedSize: 4194304, license: 'MIT', homepage: 'https://a.example', description: 'One', commit: 'c0ffee', depends: ['so:libc.musl-aarch64.so.1'] }),
        file('v3.25/main/armv7', { installedSize: 4812800, license: 'MIT', provides: ['cmd:agent=1'], commit: 'decade' }),
        file('v3.25/main/x86_64', { installedSize: 4812800, license: 'ISC', depends: ['so:libc.musl-x86_64.so.1'] }),
      ],
    };
    expect(apkFacts(m)).toEqual([
      ['Description', 'aarch64: One'],
      ['Homepage', 'aarch64: https://a.example'],
      ['License', 'aarch64, armv7: MIT · x86_64: ISC'],
      ['Origin', 'acme-agent'],
      ['Architecture directories', 'v3.25/main/aarch64, v3.25/main/armv7, v3.25/main/x86_64'],
      ['Installed size', `aarch64: ${formatSize(4194304)} · armv7, x86_64: ${formatSize(4812800)}`],
    ]);
    expect(lines(m)).toEqual([
      ['depends · every file', 'busybox:busybox >= 1.37'],
      ['depends · aarch64', '-:so:libc.musl-aarch64.so.1 '],
      ['depends · x86_64', '-:so:libc.musl-x86_64.so.1 '],
      ['provides · armv7', '-:cmd:agent = 1'],
    ]);
    const hashes = apkFileHashes(m, 'v3.25/main/armv7/acme-agent-1.4.2-r0.apk');
    expect(hashes.map((h) => [h.label, h.value])).toEqual([
      ['Index checksum', 'Q1aaa='],
      ['Commit', 'decade'],
    ]);
  });

  it('R-APK-11560 says that there is no script only once every file is read', () => {
    const scripts = (runs?: PackageVersion['runs']) => Object.fromEntries(apkFacts({}, runs))['Install scripts'];
    expect([scripts([]), scripts(), scripts([{ kind: 'install-scripts', names: ['trigger'] }])]).toEqual(['none', undefined, undefined]);
  });

  it('R-APK-022 names files of several branches by their whole directory', () => {
    const m = { files: [file('v3.24/main/x86_64', { origin: 'agent' }), file('v3.25/main/x86_64', { origin: 'agent-ng' })] };
    expect(apkFacts(m)[0]).toEqual(['Origin', 'v3.24/main/x86_64: agent · v3.25/main/x86_64: agent-ng']);
  });
});
