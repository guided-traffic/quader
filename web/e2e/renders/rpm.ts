import { createHash } from 'node:crypto';
import { APIRequestContext, Locator, Page, expect } from '@playwright/test';
import { amend, answer, answerAs, read, Schema } from './answer';
import { TestResult, exchange, failedTest, passedTest, stage, testStream } from './upstream-test';
import { locale } from './paths';
import { expectStatus, otherProject, patient } from './seed';
import { openScripts } from './debdocs';
import { changeReal } from './deb-member-dates';
import { answerUploadToken } from './upload-token';
import { ui } from '../texts';
import { upstreamKeysEnding } from './upstream-keys-end';
import { settleAct } from './settle';

/*
 * The RPM repositories of the renders (formats/rpm.md R-RPM-026): a local repository of folder depth 2, a remote of Rocky Linux that is
 * never fetched, and a virtual repository over both. The seed uploads one package of the platform team through the protocol's route, as
 * dnf's users publish with curl: each file a few hundred bytes, a header with the tags the version page shows and a payload of a few
 * bytes (rpm reads its header and would refuse to install it, as internal/formats/rpm/rpmtest writes them).
 *
 *   el9/x86_64            acme-collector 1.2.0-1.el9 and 1.3.0-1.el9
 *   el10/x86_64           acme-collector 1.3.0-1.el10
 *   el10/x86_64/debug     acme-collector-debuginfo 1.3.0-1.el10, below the depth: the root el10/x86_64 lists it
 *   el10/aarch64          acme-collector 1.3.0-1.el10
 *   el10/src              acme-collector 1.3.0-1.el10, the source package
 *
 * The binary packages of acme-collector run scriptlets and triggers as root (R-RPM-8530, collectorScripts); its debuginfo and its source
 * package run none.
 *
 * The virtual repository serves no root of the remote (`rpm.paths` empty): a root of the remote would make its index job ask Rocky
 * Linux's mirror, and a pass of the renders asks no host outside the machine (Q-UI-2149).
 */

/** The repositories of the platform team. */
export const rpmRepos = { local: 'rpm-internal', remote: 'rocky', virtual: 'el' } as const;

/** The package as the screens open it. */
export const rpmPackage = {
  format: 'rpm',
  name: 'acme-collector',
  repo: rpmRepos.local,
  versions: ['1.2.0-1.el9', '1.3.0-1.el10'],
} as const;

/** The folder the upload walk names, and the file it chooses: the seed's own. */
export const rpmUploadFile = {
  folder: 'el10/x86_64',
  name: 'acme-collector-1.3.0-1.el10.x86_64.rpm',
} as const;

interface Entry {
  readonly tag: number;
  readonly type: number;
  readonly data: Buffer;
  readonly count: number;
}

const INT16 = 3;
const INT32 = 4;
const STRING = 6;
const BIN = 7;
const STRING_ARRAY = 8;

const str = (tag: number, s: string): Entry => ({
  tag,
  type: STRING,
  data: Buffer.from(`${s}\0`),
  count: 1,
});
const strs = (tag: number, ss: readonly string[]): Entry => ({
  tag,
  type: STRING_ARRAY,
  data: Buffer.from(ss.map((s) => `${s}\0`).join('')),
  count: ss.length,
});
function int32(tag: number, vs: readonly number[]): Entry {
  const data = Buffer.alloc(4 * vs.length);
  vs.forEach((v, i) => data.writeUInt32BE(v >>> 0, 4 * i));
  return { tag, type: INT32, data, count: vs.length };
}
function int16(tag: number, vs: readonly number[]): Entry {
  const data = Buffer.alloc(2 * vs.length);
  vs.forEach((v, i) => data.writeUInt16BE(v, 2 * i));
  return { tag, type: INT16, data, count: vs.length };
}
const align = (type: number): number => (type === INT16 ? 2 : type === INT32 ? 4 : 1);

/** A header structure of the entries, sorted by tag, with its immutable region (62 a signature header, 63 a header), as rpm writes it. */
function header(region: number, entries: readonly Entry[]): Buffer {
  const sorted = [...entries].sort((a, b) => a.tag - b.tag);
  const n = sorted.length + 1;
  const index: Buffer[] = [];
  const store: Buffer[] = [];
  let size = 0;
  const indexEntry = (tag: number, type: number, offset: number, count: number): Buffer => {
    const b = Buffer.alloc(16);
    b.writeUInt32BE(tag, 0);
    b.writeUInt32BE(type, 4);
    b.writeUInt32BE(offset >>> 0, 8);
    b.writeUInt32BE(count, 12);
    return b;
  };
  for (const e of sorted) {
    const pad = (align(e.type) - (size % align(e.type))) % align(e.type);
    store.push(Buffer.alloc(pad));
    size += pad;
    index.push(indexEntry(e.tag, e.type, size, e.count));
    store.push(e.data);
    size += e.data.length;
  }
  const trailer = indexEntry(region, BIN, -16 * n, 16);
  index.unshift(indexEntry(region, BIN, size, 16));
  store.push(trailer);
  size += 16;
  const intro = Buffer.from([0x8e, 0xad, 0xe8, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]);
  intro.writeUInt32BE(n, 8);
  intro.writeUInt32BE(size, 12);
  return Buffer.concat([intro, ...index, ...store]);
}

/** The 96 bytes of a lead. */
function lead(name: string, source: boolean): Buffer {
  const b = Buffer.alloc(96);
  Buffer.from([0xed, 0xab, 0xee, 0xdb, 3, 0]).copy(b);
  if (source) b[7] = 1;
  b[9] = 1;
  Buffer.from(name).subarray(0, 65).copy(b, 10);
  b[77] = 1;
  b[79] = 5;
  return b;
}

const LESS = 2;
const GREATER = 4;
const EQUAL = 8;

/** A package of the seed: its name, its EVR's parts and its architecture. */
interface RpmSpec {
  readonly name: string;
  readonly version: string;
  readonly release: string;
  readonly arch: string;
}

/** The moments of a trigger as the header keeps them (rpmds.h). */
const TRIGGER_IN = 1 << 16;
const TRIGGER_UN = 1 << 17;

/**
 * The scripts of the collector (R-RPM-8530), as a service's package has them: a Lua script before the transaction, the user and the unit in
 * shell, a program that runs alone, a trigger on two other packages and one on the files below two folders, in which rpm expands a macro
 * before it runs it (RPMSCRIPT_FLAG_EXPAND).
 */
function collectorScripts(): Entry[] {
  return [
    str(1151, 'if posix.stat("/etc/acme-collector.conf") then\n  os.rename("/etc/acme-collector.conf", "/etc/acme-collector.conf.rpmsave")\nend'),
    str(1153, '<lua>'),
    str(
      1023,
      'getent group acme-collector >/dev/null || groupadd -r acme-collector\ngetent passwd acme-collector >/dev/null || \\\n    useradd -r -g acme-collector -d /var/lib/acme-collector -s /sbin/nologin \\\n    -c "Acme Collector" acme-collector\nexit 0',
    ),
    str(1085, '/bin/sh'),
    str(1024, 'if [ $1 -eq 1 ] && [ -x /usr/lib/systemd/systemd-update-helper ]; then\n    # Initial installation\n    /usr/lib/systemd/systemd-update-helper install-system-units acme-collector.service || :\nfi'),
    str(1086, '/bin/sh'),
    str(1025, 'if [ $1 -eq 0 ]; then\n    systemctl --no-reload disable --now acme-collector.service || :\nfi'),
    str(1087, '/bin/sh'),
    str(1088, '/sbin/ldconfig'),
    strs(1065, ['systemctl try-restart acme-collector.service || :', 'rm -f /var/lib/acme-collector/openssl.cache']),
    strs(1092, ['/bin/sh', '/bin/sh']),
    strs(1066, ['systemd', 'openssl-libs', 'openssl-libs']),
    strs(1067, ['250', '', '']),
    int32(1068, [TRIGGER_IN | GREATER | EQUAL, TRIGGER_IN, TRIGGER_UN]),
    int32(1069, [0, 0, 1]),
    strs(5076, ['%{_bindir}/acme-collector plugins --refresh']),
    strs(5077, ['/bin/sh']),
    int32(5078, [1]),
    strs(5079, ['/usr/share/acme-collector/plugins', '/usr/local/share/acme-collector/plugins']),
    strs(5081, ['', '']),
    int32(5082, [TRIGGER_IN, TRIGGER_IN]),
    int32(5080, [0, 0]),
  ];
}

const DAY = 86_400;
/** The dates of the changelog's entries and of the builds, fixed so that a second seed writes the same bytes. */
const T = { v120: 1_780_000_000, v130: 1_786_000_000 } as const;

/** The changelog of a version, newest first, as rpmbuild writes it from the spec's %changelog. */
function changelog(version: string): { time: number; name: string; text: string }[] {
  const entries = [
    {
      time: T.v130,
      name: `Platform Team <platform@example.invalid> - 1.3.0-1`,
      text: '- Collect the open ports of every network namespace\n- Send the facts every five minutes instead of every ten\n- Read the proxy from /etc/sysconfig/acme-collector',
    },
    {
      time: T.v120,
      name: `Platform Team <platform@example.invalid> - 1.2.0-1`,
      text: '- Report the installed kernel modules\n- Drop the support for Enterprise Linux 8',
    },
    {
      time: T.v120 - 40 * DAY,
      name: `Ada Lovelace <ada@example.invalid> - 1.1.0-1`,
      text: '- First package for Enterprise Linux 9',
    },
  ];
  return entries.filter((e) => version !== '1.2.0' || e.time <= T.v120);
}

/** The bytes of a package: a lead, a signature header with the header's SHA-256 and the sizes, a header and a payload of a few bytes. */
export function rpm(spec: RpmSpec): Buffer {
  const { name, version, release, arch } = spec;
  const source = arch === 'src';
  const debug = name.endsWith('-debuginfo');
  const evr = `${version}-${release}`;
  const log = changelog(version);
  const entries: Entry[] = [
    str(1000, name),
    str(1001, version),
    str(1002, release),
    str(1022, source ? 'x86_64' : arch),
    str(
      1004,
      debug
        ? 'Debug information for package acme-collector'
        : 'Collects the host facts of the platform dashboards',
    ),
    str(
      1005,
      debug
        ? 'This package provides debug information for package acme-collector.'
        : 'The collector of the platform team reads the host facts, the installed packages and the open ports of a machine and sends them ' +
            'to the platform dashboards.\n\nIt runs as a systemd service under its own user and needs no privileges beyond reading /proc and /etc.',
    ),
    str(1014, 'Apache-2.0'),
    str(1020, 'https://git.example.invalid/platform/acme-collector'),
    str(1007, 'build-03.example.invalid'),
    str(1011, 'Example Company'),
    str(1015, 'Platform Team <platform@example.invalid>'),
    str(1016, debug ? 'Development/Debug' : 'System Environment/Daemons'),
    int32(1006, [version === '1.2.0' ? T.v120 : T.v130]),
    int32(1009, [debug ? 1_843_200 : 4_718_592]),
    int32(
      1080,
      log.map((e) => e.time),
    ),
    strs(
      1081,
      log.map((e) => e.name),
    ),
    strs(
      1082,
      log.map((e) => e.text),
    ),
  ];
  if (source) entries.push(int32(1106, [1]));
  else entries.push(str(1044, `acme-collector-${evr}.src.rpm`));
  if (!source && !debug) entries.push(...collectorScripts());
  const requires: [string, number, string][] = source
    ? [
        ['golang', GREATER | EQUAL, '1.24'],
        ['systemd-rpm-macros', 0, ''],
      ]
    : debug
      ? []
      : [
          ['/bin/sh', 0, ''],
          ['glibc', GREATER | EQUAL, '2.34'],
          ['systemd', 0, ''],
          ['openssl-libs', LESS, '4'],
          [`config(acme-collector)`, EQUAL, evr],
        ];
  const provides: [string, number, string][] = source
    ? []
    : debug
      ? [[`acme-collector-debuginfo(${arch === 'aarch64' ? 'aarch-64' : 'x86-64'})`, EQUAL, evr]]
      : [
          ['acme-collector', EQUAL, evr],
          [`acme-collector(${arch === 'aarch64' ? 'aarch-64' : 'x86-64'})`, EQUAL, evr],
          ['config(acme-collector)', EQUAL, evr],
        ];
  if (requires.length > 0)
    entries.push(
      strs(
        1049,
        requires.map((r) => r[0]),
      ),
      int32(
        1048,
        requires.map((r) => r[1]),
      ),
      strs(
        1050,
        requires.map((r) => r[2]),
      ),
    );
  if (provides.length > 0)
    entries.push(
      strs(
        1047,
        provides.map((r) => r[0]),
      ),
      int32(
        1112,
        provides.map((r) => r[1]),
      ),
      strs(
        1113,
        provides.map((r) => r[2]),
      ),
    );
  const files: [string, string, number, number][] = source
    ? [
        ['', `acme-collector-${version}.tar.gz`, 0o100644, 0],
        ['', 'acme-collector.spec', 0o100644, 0],
      ]
    : debug
      ? [['/usr/lib/debug/usr/bin/', 'acme-collector.debug', 0o100644, 0]]
      : [
          ['/etc/acme-collector/', 'collector.conf', 0o100644, 1],
          ['/usr/bin/', 'acme-collector', 0o100755, 0],
          ['/usr/lib/systemd/system/', 'acme-collector.service', 0o100644, 0],
        ];
  const dirs = [...new Set(files.map((f) => f[0]))];
  entries.push(
    strs(
      1117,
      files.map((f) => f[1]),
    ),
    strs(1118, dirs),
    int32(
      1116,
      files.map((f) => dirs.indexOf(f[0])),
    ),
    int16(
      1030,
      files.map((f) => f[2]),
    ),
    int32(
      1037,
      files.map((f) => f[3]),
    ),
  );
  const hdr = header(63, entries);
  const payload = Buffer.from(`${name}-${evr}.${arch}`);
  const sig = header(62, [
    str(273, createHash('sha256').update(hdr).digest('hex')),
    int32(1000, [hdr.length + payload.length]),
  ]);
  return Buffer.concat([
    lead(`${name}-${evr}`, source),
    sig,
    Buffer.alloc((8 - (sig.length % 8)) % 8),
    hdr,
    payload,
  ]);
}

/** The files of the seed: each folder with the package it holds. */
function packages(): { folder: string; spec: RpmSpec }[] {
  const p = (
    folder: string,
    version: string,
    release: string,
    arch: string,
    name: string = rpmPackage.name,
  ): { folder: string; spec: RpmSpec } => ({
    folder,
    spec: { name, version, release, arch },
  });
  return [
    p('el9/x86_64', '1.2.0', '1.el9', 'x86_64'),
    p('el9/x86_64', '1.3.0', '1.el9', 'x86_64'),
    p('el10/x86_64', '1.3.0', '1.el10', 'x86_64'),
    p('el10/x86_64/debug', '1.3.0', '1.el10', 'x86_64', `${rpmPackage.name}-debuginfo`),
    p('el10/aarch64', '1.3.0', '1.el10', 'aarch64'),
    p('el10/src', '1.3.0', '1.el10', 'src'),
  ];
}

const fileName = (s: RpmSpec): string => `${s.name}-${s.version}-${s.release}.${s.arch}.rpm`;

/** The bytes of the upload walk's file: the seed's own. */
export function rpmUploadBytes(): Buffer {
  const found = packages().find(
    (x) => x.folder === rpmUploadFile.folder && fileName(x.spec) === rpmUploadFile.name,
  );
  if (!found) throw new Error(`the seed holds no ${rpmUploadFile.name}`);
  return rpm(found.spec);
}

/** Uploads the packages; a file stored already with the same bytes answers 200. */
export async function seedRpm(
  ctx: APIRequestContext,
  project: string,
  token: string,
): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const { folder, spec } of packages()) {
    const url = `/api/rpm/${project}/${rpmRepos.local}/${folder}/${fileName(spec)}`;
    const res = await patient(() =>
      ctx.put(url, { data: rpm(spec), headers: { ...auth, 'Content-Type': 'application/x-rpm' } }),
    );
    await expectStatus(res, [200, 201], `rpm upload ${folder}/${fileName(spec)}`);
  }
}

// ---- Walks ----

/** Details with its scriptlets closed, then every one open (R-RPM-8530). */
export async function* rpmScripts(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-package-scripts quader-disclosure').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await openScripts(page);
  yield 'scripts';
}

/**
 * The states of the scriptlets that no seeded file stays in (R-RPM-8530), answered in the browser: a cached package whose header is not
 * read yet, which has no description either, and one whose scripts could not be read.
 */
export async function* rpmScriptStates(page: Page): AsyncGenerator<string> {
  const states = [
    { state: 'pending', shown: 'quader-loading' },
    { state: 'unread', shown: 'p.note.warn' },
  ] as const;
  let now: (typeof states)[number] = states[0];
  await page.route('**/api/v1/packages/*/versions/*/scripts', (route) => amend<'PackageVersionScripts'>(route, (file) => ({ ...file, state: now.state, items: [] })));
  await page.route(/\/api\/v1\/packages\/[^/]+\/versions\/[^/?]+$/, (route) =>
    amend<'PackageVersion'>(route, ({ runs: _, ...version }) => (now.state === 'pending' ? { ...version, metadata: { architectures: ['x86_64'] } } : version)),
  );
  for (now of states) {
    await page.reload();
    await expect(page.locator(`main quader-package-scripts ${now.shown}`).first()).toBeVisible();
    yield now.state;
  }
}

/**
 * A version whose package provides thousands of names, as a kernel package does (Q-RPM-60600), answered in the browser as the server
 * describes it: the package's own names, some of each kind and how many the kinds have.
 */
export async function* rpmLongList(page: Page): AsyncGenerator<string> {
  const row = (name: string, version = '') => ({ name, op: version === '' ? '' : '=', version });
  const own = rpmPackage.name;
  const provides = [
    row(own, rpmPackage.versions[1]),
    row(`${own}(x86-64)`, rpmPackage.versions[1]),
    ...Array.from({ length: 10 }, (_, i) => row(`kernel(acme_ring_${i})`, `0x${(0x9e3779b9 * (i + 1)).toString(16).slice(-8)}`)),
    ...Array.from({ length: 10 }, (_, i) => row(`kmod(acme-net-${i}.ko)`)),
    row('acme-drm', '2.1'),
  ];
  const cut = {
    provides,
    providesTotal: 16515,
    providesKinds: [
      { name: 'kernel', count: 16177, shown: 10 },
      { name: 'kmod', count: 335, shown: 10 },
    ],
  };
  await page.route(/\/api\/v1\/packages\/[^/]+\/versions\/[^/?]+$/, (route) =>
    amend<'PackageVersion'>(route, (version) => ({ ...version, metadata: { ...version.metadata, ...cut } })),
  );
  await page.reload();
  await expect(page.locator('main quader-dependency-list .dependency-kinds li')).toHaveCount(2);
  yield '';
}

/**
 * The setup page of the local repository (R-RPM-025): as it opens, with the folder published last in the field, then with another folder
 * of the repository chosen, and with a folder of the wrong shape typed, whose error stands under the field. Found by ID, for the German
 * pass.
 */
export async function* rpmSetupFolder(page: Page): AsyncGenerator<string> {
  const field = page.locator('main #setup-folder');
  await expect(field).toBeVisible();
  await expect(page.locator('main quader-code-window').first()).toBeVisible();
  yield '';
  await field.fill('el9/x86_64');
  await field.press('Tab');
  await expect(page).toHaveURL(/folder=el9%2Fx86_64|folder=el9\/x86_64/);
  await expect(page.locator('main quader-code-window').first()).toContainText('el9/x86_64');
  yield 'folder';
  await field.fill('el10/../x86_64');
  await field.press('Tab');
  await expect(page.locator('main #setup-folder-error')).toBeVisible();
  yield 'folder-invalid';
}

/**
 * The creation form of an RPM remote repository (R-RPM-017, R-RPM-018): the class chosen with the default preset's address, then the
 * advanced settings opened, where Upstream keys holds the preset's keys and says what they check (signatures.md Q-SIG-515). Nothing is
 * created.
 */
export async function* rpmRemoteForm(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  await expect(page.locator('#f-remote-url')).toHaveValue('https://dl.rockylinux.org/pub/rocky/');
  yield 'presets';
  await page.getByRole('button', { name: ui('repo.create.advanced', locale) }).click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-rpm-upstreamKeys')).not.toHaveValue('');
  yield 'advanced';
}

/** The key a vendor's upstream of the renders publishes beside its signature; made up, never fetched (formats/rpm.md Q-RPM-95). */
const vendorKey = {
  value: '-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmDMEZ9Q2ABYJKwYBBAHaRw8BAQdAExampleVendorReleaseKey\n=Ab12\n-----END PGP PUBLIC KEY BLOCK-----\n',
  userId: 'Acme Vendor Release Key <release@packages.vendor.example.com>',
  fingerprint: '6A3F0C1E9B2D4F8A7C5E1D3B9F0A2C4E6B8D0F12',
  created: '2025-03-14',
} as const;

/** The openSUSE Project Signing Key as Quader ships it with the preset openSUSE (formats/rpm.md Q-RPM-100); its value is a stand-in. */
const openSUSEKey = {
  userId: 'openSUSE Project Signing Key <opensuse@opensuse.org>',
  fingerprint: 'AD485664E901B867051AB15F35A2F86E29B700A4',
  created: '2022-06-20',
  value: '-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmQINBGKwfiIBEADe9bKROWax5CI83KUly\n=oSUS\n-----END PGP PUBLIC KEY BLOCK-----\n',
};

/**
 * The test of an RPM remote of url as the server answers it: the stage Signature in one of its outcomes, then the stage
 * Package list, not reached where that failed (Q-RPM-99680); `elsewhere` is a verified signature over a list that names another server.
 */
function rpmTest(url: string, state: 'missing' | 'shipped' | 'verified' | 'unsigned' | 'expired' | 'accepted' | 'elsewhere'): TestResult {
  const repomd = `${url}repodata/repomd.xml`;
  const passed = passedTest({ asked: repomd, format: { probePath: 'repodata/repomd.xml', contentType: 'text/xml' } });
  const asc = { request: `GET ${repomd}.asc`, status: state === 'unsigned' ? '404 Not Found' : '200 OK' };
  const list = `${url}repodata/5d0c8f2e71a94b36c2e8d7f0a1b9436e-primary.xml.gz`;
  const listed = stage('packageList', 88, { request: `GET ${list}`, status: '200 OK', size: '48213' });
  const unread = stage('packageList', 0, {}, { state: 'not_reached' });
  if (state === 'unsigned') {
    return { ...passed, stages: [...passed.stages, stage('signature', 31, { ...asc, dataFiles: '6', upstreamKeys: 'none' }), listed] };
  }
  if (state === 'verified' || state === 'elsewhere') {
    const signed = { ...asc, dataFiles: '6', upstreamKeys: '1', signedBy: vendorKey.userId };
    const whole = { ...passed, stages: [...passed.stages, stage('signature', 34, signed), listed] };
    if (state === 'verified') return whole;
    return failedTest(
      whole,
      'packageList',
      'rpm_package_list_elsewhere',
      `${list} sends its clients to "https://dl.vendor.example.net/el10/x86_64/" for its files, where Quader checks nothing; a remote passes ` +
        'on only metadata whose files lie below its own URL.',
      {
        facts: [
          { name: 'request', value: `GET ${list}` },
          { name: 'status', value: '200 OK' },
        ],
        exchange: { ...exchange(list, 200, { 'Content-Type': 'application/x-gzip', 'Content-Length': '48213' }), bodyBinary: true },
      },
    );
  }
  // A key file whose one key has expired: refused by its name, and with Accept signatures of expired keys (Q-RPM-14500) named with its day.
  const old = 'Acme Vendor Release Key 2019 <release@packages.vendor.example.com>';
  if (state === 'accepted') {
    const accepted = { ...asc, dataFiles: '6', upstreamKeys: '1', signedBy: old, signerExpired: '2024-03-14' };
    return { ...passed, stages: [...passed.stages, stage('signature', 33, accepted), listed] };
  }
  if (state === 'expired') {
    const expired = stage(
      'signature',
      33,
      { ...asc, dataFiles: '6', upstreamKeys: '1', expiredKey: old },
      { state: 'failed', reason: 'upstream_keys_expired', detail: `the key "${old}" has expired.` },
    );
    return { ...passed, passed: false, stages: [...passed.stages, expired, unread] };
  }
  if (state === 'shipped') {
    const shipped = stage(
      'signature',
      61,
      {},
      {
        state: 'failed',
        reason: 'rpm_upstream_keys_missing',
        detail:
          `GET ${repomd}.asc answered 200: the upstream signs its repomd.xml, and rpm.upstreamKeys holds no key to verify it with, so ` +
          `Quader and its clients check the metadata by TLS alone; the signature names the key ID 35A2F86E29B700A4. Quader ships the key ` +
          `that verifies it with its preset openSUSE, ${openSUSEKey.userId} with the fingerprint ${openSUSEKey.fingerprint}, which is offered.`,
        facts: [
          { name: 'request', value: asc.request },
          { name: 'status', value: asc.status },
          { name: 'dataFiles', value: '13' },
          { name: 'upstreamKeys', value: 'none' },
        ],
        exchange: exchange(`${repomd}.asc`, 200, { 'Content-Type': 'text/plain' }, '-----BEGIN PGP SIGNATURE-----'),
        offer: {
          setting: '/rpm/upstreamKeys',
          value: openSUSEKey.value,
          facts: [
            { name: 'offeredKey', value: openSUSEKey.userId },
            { name: 'fingerprint', value: openSUSEKey.fingerprint },
            { name: 'created', value: openSUSEKey.created },
            { name: 'shippedWith', value: 'openSUSE' },
          ],
        },
      },
    );
    return { ...passed, passed: false, stages: [...passed.stages, shipped, unread] };
  }
  const missing = stage(
    'signature',
    58,
    {},
    {
      state: 'failed',
      reason: 'rpm_upstream_keys_missing',
      detail:
        `GET ${repomd}.asc answered 200: the upstream signs its repomd.xml, and rpm.upstreamKeys holds no key to verify it with, so ` +
        `Quader and its clients check the metadata by TLS alone; the signature names the key ${vendorKey.fingerprint}. ` +
        `GET ${repomd}.key answered 200: the key ${vendorKey.fingerprint} verifies the signature, which is offered.`,
      facts: [
        { name: 'request', value: asc.request },
        { name: 'status', value: asc.status },
        { name: 'request', value: `GET ${repomd}.key` },
        { name: 'status', value: '200 OK' },
        { name: 'dataFiles', value: '6' },
        { name: 'upstreamKeys', value: 'none' },
      ],
      exchange: exchange(`${repomd}.key`, 200, { 'Content-Type': 'application/pgp-keys' }, vendorKey.value),
      offer: {
        setting: '/rpm/upstreamKeys',
        value: vendorKey.value,
        facts: [
          { name: 'offeredKey', value: vendorKey.userId },
          { name: 'fingerprint', value: vendorKey.fingerprint },
          { name: 'created', value: vendorKey.created },
        ],
      },
    },
  );
  return { ...passed, passed: false, stages: [...passed.stages, missing, unread] };
}

/**
 * The connection test of a new RPM remote of no preset (R-RPM-018, Q-RPM-94, Q-RPM-95, api-and-ui.md Q-UI-2378), answered in the browser
 * so no upstream is asked: an upstream that signs nothing passes with Upstream keys empty; openSUSE Leap without keys fails the stage
 * Signature and offers the key Quader ships for openSUSE (Q-RPM-100); another that signs fails the stage Signature and offers its key with
 * what to compare; Use this key opens Advanced settings with the key in Upstream keys and tests again, which
 * passes; keys that have expired fail the stage with the way for an archive, and Accept signatures of expired keys passes it (Q-RPM-14500);
 * a package list that names another server fails the stage after it (Q-RPM-99680).
 * The default preset's keyring stands in the field until the address changes, so the key put in after it stands open. Nothing is
 * created.
 */
export async function* rpmRemoteTest(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  const unsigned = 'https://mirror.example.org/tools/el10/x86_64/';
  await page.locator('#f-remote-url').fill(unsigned);
  await page.locator('#f-remote-url').press('Tab');
  await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(unsigned, 'unsigned')));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="signature"].state-passed')).toBeVisible();
  await expect(upstream.locator('[data-testid="upstream-asked-setting"]')).toHaveCount(0);
  yield 'unsigned';
  await page.unroute('**/upstream-tests');
  const leap = 'https://download.opensuse.org/distribution/leap/15.6/repo/oss/';
  await page.locator('#f-remote-url').fill(leap);
  await page.locator('#f-remote-url').press('Tab');
  await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(leap, 'shipped')));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-testid="upstream-key-shipped"]')).toBeVisible();
  yield 'keys-shipped';
  await page.unroute('**/upstream-tests');
  const url = 'https://packages.vendor.example.com/el10/x86_64/';
  await page.locator('#f-remote-url').fill(url);
  await page.locator('#f-remote-url').press('Tab');
  await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(url, 'missing')));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="signature"] [data-testid="upstream-use-offer"]')).toBeVisible();
  await expect(page.locator('#f-rpm-upstreamKeys')).toHaveValue('');
  yield 'keys-missing';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(url, 'verified')));
  await upstream.locator('[data-testid="upstream-use-offer"]').click();
  await expect(page.locator('.advanced-settings .collapse-region.open')).toHaveCount(1);
  await expect(page.locator('#f-rpm-upstreamKeys')).toHaveValue(vendorKey.value);
  await expect(page.locator('#f-rpm-upstreamKeys')).toBeVisible();
  await expect(upstream.locator('[data-stage="signature"].state-passed')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'keys-verified';
  // The keys have expired: the failed stage names the key and the way for an archive; with the setting on the stage passes.
  for (const state of ['expired', 'accepted'] as const) {
    await page.unroute('**/upstream-tests');
    await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(url, state)));
    if (state === 'accepted') await page.locator('#f-rpm-acceptExpiredKeys').check();
    await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
    await expect(upstream.locator(`[data-stage="signature"].state-${state === 'accepted' ? 'passed' : 'failed'}`)).toBeVisible();
    yield `keys-${state}`;
  }
  // The signature is right, and the package list sends clients to another server.
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(url, 'elsewhere')));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  const failed = upstream.locator('[data-stage="packageList"].state-failed');
  await failed.locator('quader-technical-details button').first().click();
  await expect(failed.locator('[data-testid="technical-details"]')).toBeVisible();
  await settleAct(page);
  yield 'list-elsewhere';
  await page.unroute('**/upstream-tests');
}

/**
 * The connection test of the top of a tree of no preset (R-RPM-018, Q-RPM-27630), answered in the browser: the address holds no
 * repodata/, so the failed stage offers a folder of the tree to test; the folder named passes, and another can be tried. Nothing is
 * created.
 */
export async function* rpmRemoteTree(page: Page): AsyncGenerator<string> {
  await page.locator('main input[name="class"][value="remote"]').check();
  const upstream = page.locator('quader-upstream-settings');
  const top = 'https://mirror.example.org/almalinux/';
  const folder = '10/BaseOS/x86_64/os';
  await page.locator('#f-remote-url').fill(top);
  await page.locator('#f-remote-url').press('Tab');
  const asked = `${top}repodata/repomd.xml`;
  const absent = failedTest(
    passedTest({ asked, status: '404 Not Found', format: { probePath: 'repodata/repomd.xml' } }),
    'format',
    'rpm_root_absent',
    `GET ${asked} answered 404: repodata/repomd.xml is not there, so its folder is no root, the folder that holds repodata/. The top of a tree is tested at one of its roots: name a folder of the tree to test.`,
    { exchange: exchange(asked, 404, { 'Content-Type': 'text/html' }, '<html><head><title>404 Not Found</title></head></html>') },
  );
  await page.route('**/upstream-tests', (route) => testStream(route, absent));
  await upstream.getByRole('button', { name: ui('upstream.test', locale) }).click();
  await expect(upstream.locator('[data-stage="format"] [data-testid="upstream-try-file"]')).toBeVisible();
  await page.locator('#f-remote-test-path').fill(folder);
  yield 'folder';
  await page.unroute('**/upstream-tests');
  await page.route('**/upstream-tests', (route) => testStream(route, rpmTest(`${top}${folder}/`, 'verified')));
  await page.locator('#f-remote-test-path').press('Enter');
  await expect(upstream.locator('[data-stage="signature"].state-passed')).toBeVisible();
  yield 'folder-passed';
  await page.unroute('**/upstream-tests');
}

/**
 * The setup of the remote of Rocky Linux (R-RPM-025): with the preset's keys as the server answers it, then as the server answers it for
 * a remote without keys whose upstream signs (Q-RPM-27620), changed in the browser, since the profile's remote holds keys and fetches
 * nothing: the comment before the commands, no key to fetch and none named.
 */
export async function* rpmRemoteSetup(page: Page): AsyncGenerator<string> {
  const code = page.locator('main quader-code-window').first();
  await expect(code).toBeVisible();
  yield '';
  const note =
    '# The upstream signs its metadata, but this repository holds no key to check it with: the metadata rests on TLS alone.\n' +
    "# The packages are still checked. An administrator can add the upstream's key to the repository's upstream keys.\n";
  const keyless = (content: string): string =>
    note +
    content
      .split('\n')
      .filter((line) => !line.includes('/signing-key.asc') && !line.startsWith('gpgkey='))
      .join('\n')
      .replace('repo_gpgcheck=1', 'repo_gpgcheck=0');
  const setup = '**/client-setup?**';
  await page.route(setup, (route) =>
    changeReal<'ClientSetup'>(route, (body) => ({ ...body, snippets: body.snippets.map((s, i) => (i === 0 ? { ...s, content: keyless(s.content) } : s)) })),
  );
  await page.reload();
  await expect(code).toContainText('on TLS alone');
  await expect(code).not.toContainText('signing-key.asc');
  yield 'unchecked';
  await page.unroute(setup);
}

/**
 * What an RPM remote holds of its upstream (R-UI-291, Q-RPM-27610), answered in the browser: a folder whose newer metadata another key
 * signed, two of a mirror's current state, one whose upstream went back to an older state, one whose revision is a name, and one that went
 * back and whose newer metadata cannot be used; then a remote that has fetched nothing yet.
 */
export async function* rpmRemoteIndex(page: Page): AsyncGenerator<string> {
  const index = `**/api/v1/projects/*/repositories/${rpmRepos.remote}/index`;
  const at = (days: number): string => new Date(Date.now() - days * 86_400_000).toISOString();
  const held = (unit: string, published: number, stored: number): Schema<'IndexUpstreamUnit'> => ({
    unit,
    publishedAt: at(published),
    storedAt: at(stored),
    rpm: { revision: String(Math.floor(Date.now() / 1000 - published * 86_400)) },
  });
  const older = (unit: Schema<'IndexUpstreamUnit'>, wentBack: Schema<'RpmUpstreamWentBack'>): Schema<'IndexUpstreamUnit'> => ({
    ...unit,
    rpm: { revision: '', ...unit.rpm, wentBack },
  });
  const state: Schema<'IndexState'> = {
    units: [],
    upstream: [
      {
        ...held('10/AppStream/x86_64/os', 9.2, 9),
        rpm: {
          revision: '1797000000',
          refusal: {
            since: at(1.1),
            code: 'rpm_upstream_signature_invalid',
            detail: `No key of rpm.upstreamKeys verifies the upstream's repomd.xml: a signature names no configured key; the signature names the key ${vendorKey.fingerprint}.`,
            keys: [vendorKey.fingerprint],
          },
        },
      },
      held('10/BaseOS/x86_64/os', 1.3, 1.1),
      held('10/extras/x86_64/os', 412, 38),
      older(held('10/updates/x86_64/os', 3.4, 0.6), { since: at(0.6), newest: at(1.2) }),
      { unit: '10-stream/CRB/x86_64/os', storedAt: at(12), rpm: { revision: '10-stream' } },
      older(
        {
          ...held('9/BaseOS/x86_64/os', 30, 4),
          rpm: { revision: '1795000000', refusal: { since: at(0.2), code: 'upstream_error', detail: 'The upstream\'s repomd.xml does not read: it names no primary.', keys: [] } },
        },
        { since: at(4), newest: at(16) },
      ),
    ],
  };
  const open = async (answered: Schema<'IndexState'>): Promise<Locator> => {
    await page.unrouteAll({ behavior: 'ignoreErrors' });
    await page.route(index, (route) => answer<'IndexState'>(route, answered));
    await page.reload();
    const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('repo.settings.index-state', locale) });
    await toggle.click();
    return toggle.locator('xpath=ancestor::quader-disclosure[1]').locator('[data-testid="upstream-index-table"]');
  };
  const table = await open(state);
  await expect(table.locator('tbody tr')).toHaveCount(6);
  await settled(page);
  // A badge keeps to its cell at every width, its words on two lines where one has no room.
  const past = await table.locator('td > .badge').evaluateAll((badges) =>
    badges.map((b) => {
      const cell = b.parentElement!;
      const end = cell.getBoundingClientRect().right - parseFloat(getComputedStyle(cell).paddingInlineEnd);
      return Math.max(0, Math.round(b.getBoundingClientRect().right - end));
    }),
  );
  expect(past.filter((px) => px > 0), 'px a badge reaches past its cell').toEqual([]);
  yield 'index';
  await table.locator('quader-hash-details button').first().click();
  await expect(page.locator('.hash-facts')).toContainText(vendorKey.fingerprint);
  await settled(page);
  yield 'index-key';
  await expect(await open({ units: [], upstream: [] })).toBeVisible();
  await settled(page);
  yield 'index-none';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The Indexes of a virtual RPM repository, answered in the browser: a folder a member's index stopped, with the member's name, and one whose
 * members are too large together (Q-RPM-114530), with the bound and what the largest add; each keeps its last generation.
 */
export async function* rpmVirtualIndex(page: Page): AsyncGenerator<string> {
  const unit = (folder: string, more: Partial<Schema<'IndexUnit'>>): Schema<'IndexUnit'> => ({
    unit: folder,
    changeSeq: 42,
    publishedSeq: 42,
    generation: 17,
    publishedAt: new Date(Date.now() - 2 * 3_600_000).toISOString(),
    state: 'current',
    reason: null,
    signedBy: [vendorKey.fingerprint],
    ...more,
  });
  await page.route(`**/api/v1/projects/*/repositories/${rpmRepos.virtual}/index`, (route) =>
    answer<'IndexState'>(route, {
      units: [
        unit('10/AppStream/x86_64/os', {}),
        unit('10/BaseOS/x86_64/os', { state: 'failed', changeSeq: 43, reason: `member_invalid: ${rpmRepos.remote}` }),
        unit('el10/x86_64', {
          changeSeq: 43,
          state: 'failed',
          reason: 'members_too_large: rows 268435456, rpm-nightly-builds 127926272, rpm-debuginfo 96468992, platform/rpm-archive 58720256, +2',
        }),
      ],
    }),
  );
  await page.reload();
  const toggle = page.locator('main quader-disclosure button.toggle').filter({ hasText: ui('repo.settings.index-state', locale) });
  await toggle.click();
  const reasons = page.locator('[data-testid="index-state-reason"]');
  await expect(reasons).toHaveCount(2);
  await expect(reasons.last()).toContainText('rpm-nightly-builds 122');
  await settled(page);
  yield 'index';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** The page's animations have ended. */
async function settled(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/**
 * The settings of the remote of Rocky Linux (R-RPM-018, api-and-ui.md Q-UI-2379): with the preset's keys it says nothing of the upstream's
 * signatures; then its read answered in the browser without the keys, as after an administrator removed them, and the stored signature
 * of a root answered unchecked, since the profile's remote fetches nothing: the notice under Upstream with Test the connection and Enter
 * the keys yourself; last the keys with one near its end and one past it. Nothing is changed on the server.
 */
export async function* rpmRemoteUnchecked(page: Page): AsyncGenerator<string> {
  const upstream = page.locator('quader-upstream-settings');
  const notice = upstream.locator('[data-testid="upstream-unchecked-signature"]');
  await expect(upstream.locator('#f-remote-url')).toBeVisible();
  await page.waitForResponse((r) => r.url().endsWith('/upstream-signatures')).catch(() => undefined);
  await expect(notice).toHaveCount(0);
  yield 'checked';
  const repo = `**/api/v1/projects/${otherProject}/repositories/${rpmRepos.remote}`;
  await page.route(repo, (route) => changeReal<'Repository'>(route, (body) => ({ ...body, rpm: { depth: 0, distribution: null, paths: [], acceptExpiredKeys: false, ...body.rpm, upstreamKeys: null, upstreamKeyList: [] } })));
  await page.route('**/upstream-signatures', (route) =>
    answer<'UpstreamSignatures'>(route, { setting: '/rpm/upstreamKeys', uncheckedRoots: ['9/BaseOS/x86_64/os'] }),
  );
  await page.reload();
  await expect(notice).toBeVisible();
  yield 'unchecked';
  await page.unroute(repo);
  await page.unroute('**/upstream-signatures');
  // The read answered with Accept signatures of expired keys on: the banner that stands as long as the setting (Q-RPM-14500).
  await page.route(repo, (route) => changeReal<'Repository'>(route, (body) => ({ ...body, rpm: { depth: 0, distribution: null, paths: [], upstreamKeys: null, ...body.rpm, acceptExpiredKeys: true } })));
  await page.reload();
  await expect(page.locator('main .banner-warning').first()).toBeVisible();
  await page.locator('main quader-disclosure').filter({ has: page.locator('#f-rpm-acceptExpiredKeys') }).locator('button').first().click();
  await expect(page.locator('#f-rpm-acceptExpiredKeys')).toBeChecked();
  await expect(page.locator('#f-rpm-acceptExpiredKeys')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'expired-accepted';
  await page.unroute(repo);
  yield* upstreamKeysEnding(page, 'rpm', repo);
}

/**
 * The creation form of an RPM virtual repository (R-RPM-019, R-RPM-026): the class chosen, then the remote of Rocky Linux and the local
 * repository added as members, under which the folders of the remote members to serve are asked. Nothing is created.
 */
export async function* rpmVirtualForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main h1')).toBeVisible();
  await page.locator('main #class-virtual').check();
  await expect(page.locator('#f-key')).not.toHaveValue('');
  const available = page.locator('[data-testid="vm-available"] [role="option"]');
  const members = page.locator('[data-testid="vm-members"] [role="option"]');
  // Add is the first button of the picker's group; the walk finds it by place, for the German pass.
  const add = page.locator('quader-member-picker .buttons button').first();
  for (const [i, key] of [rpmRepos.local, rpmRepos.remote].entries()) {
    await available.filter({ hasText: key }).first().click();
    await add.click();
    await expect(members).toHaveCount(i + 1);
  }
  await expect(page.locator('main #f-rpm-paths')).toBeVisible();
  yield 'members';
}

/** The answer of the publish route (R-RPM-009), which the API's document does not describe: `RpmPublished` of rpm-api.ts. */
interface RpmPublished {
  readonly path: string;
  readonly root: string;
  readonly nevra: string;
  readonly name: string;
  readonly evr: string;
  readonly arch: string;
  readonly sha256: string;
  readonly size: number;
}

/**
 * Upload package on the local repository (R-RPM-026, Q-RPM-73): the dialog as it opens, with the folder published last in its field and
 * the repository's folders offered, then the seed's own file chosen, and the result of the upload, which the walk answers as the server
 * answers a replay of the seed's bytes. Found by place, for the German pass.
 */
export async function* rpmUpload(page: Page): AsyncGenerator<string> {
  const act = page.locator('quader-repository-items .files-actions button');
  await expect(act).toBeVisible();
  yield '';
  await act.click();
  const dialog = page.locator('quader-rpm-upload-dialog');
  await expect(dialog.locator('#rpm-upload-folder')).toBeVisible();
  await expect(dialog.locator('#rpm-upload-folder')).not.toHaveValue('');
  yield 'open';
  await dialog.locator('#rpm-upload-folder').fill(rpmUploadFile.folder);
  await dialog
    .locator('input[type=file]')
    .setInputFiles({
      name: rpmUploadFile.name,
      mimeType: 'application/x-rpm',
      buffer: rpmUploadBytes(),
    });
  yield 'upload';
  const publishPath = `/api/rpm/${otherProject}/${rpmRepos.local}/`;
  const tokenEnds = await answerUploadToken(page, publishPath);
  const path = `${rpmUploadFile.folder}/${rpmUploadFile.name}`;
  const upload = `**${publishPath}${path}`;
  const bytes = rpmUploadBytes();
  const evr = rpmPackage.versions[1];
  await page.route(upload, (r) =>
    r.request().method() === 'PUT'
      ? answerAs<RpmPublished>(r, {
          path,
          root: rpmUploadFile.folder,
          nevra: `${rpmPackage.name}-0:${evr}.x86_64`,
          name: rpmPackage.name,
          evr,
          arch: 'x86_64',
          sha256: createHash('sha256').update(bytes).digest('hex'),
          size: bytes.length,
        })
      : r.fallback(),
  );
  await dialog.locator('.dialog-actions .btn-confirm').click();
  await expect(dialog.locator('[data-testid="rpm-upload-outcome"]')).toBeVisible();
  yield 'completed';
  await page.keyboard.press('Escape');
  await page.unroute(upload);
  await tokenEnds();
}

/** Waits until every finite animation of the page has run: a section that opens animates. */
async function still(page: Page): Promise<void> {
  await page.evaluate(() =>
    Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))),
  );
}

/** Opens a section of the settings by its heading's message and returns it. */
async function section(page: Page, id: string): Promise<ReturnType<Page['locator']>> {
  const toggle = page
    .locator('main quader-disclosure button.toggle')
    .filter({ hasText: ui(id, locale) });
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  return toggle.locator('xpath=ancestor::quader-disclosure[1]');
}

/**
 * The signing keys and the index of the local repository (R-UI-290, R-UI-291, R-RPM-021), answered in the browser: a next key announced
 * three days ago, with the command each client fetches the key file again with (Q-RPM-75), and the promotion's confirmation that counts
 * those days (R-RPM-008), cancelled; then the index with a folder in each state,
 * the failed one for a primary key younger than the server's clock. Nothing is changed on the server.
 */
export async function* rpmKeysAndIndex(page: Page): AsyncGenerator<string> {
  const days = (n: number): string => new Date(Date.now() - n * 86_400_000).toISOString();
  await page.route('**/api/v1/projects/*/repositories/*/signing-keys', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const real = await route.fetch();
    const body = await read<'SigningKeyList'>(real);
    const primary = body.keys[0];
    if (!primary) return route.fulfill({ response: real });
    const next: Schema<'SigningKey'> = {
      ...primary,
      fingerprint: '5B1E9C3A7D2F4E6A8C0B2D4F6E8A0C2B4D6F8E0A',
      state: 'next',
      origin: 'generated',
      promotedAt: null,
      // Dated an hour before it was made, as the server dates a key it generates (`keyLead` of internal/repokeys/custody.go, Q-DEB-30):
      // its Key created stands an hour before its In this state since, as the column's help says.
      keyCreatedAt: new Date(Date.parse(days(3)) - 3_600_000).toISOString(),
      createdAt: days(3),
    };
    return answer<'SigningKeyList'>(
      route,
      { ...body, keys: [...body.keys, next] },
      { response: real },
    );
  });
  const fingerprint = '3F2A0000000000000000000000000000000090C0';
  const state: Schema<'IndexState'> = {
    units: [
      {
        unit: 'el10/x86_64',
        changeSeq: 12,
        publishedSeq: 12,
        generation: 7,
        publishedAt: days(0.2),
        state: 'current',
        signedBy: [fingerprint],
      },
      {
        unit: 'el9/x86_64',
        changeSeq: 9,
        publishedSeq: 7,
        generation: 5,
        publishedAt: days(2),
        state: 'pending',
        signedBy: [fingerprint],
      },
      {
        unit: 'el10/aarch64',
        changeSeq: 4,
        publishedSeq: 3,
        generation: 2,
        publishedAt: days(6),
        state: 'failed',
        reason: 'key_too_young',
      },
    ],
  };
  await page.route('**/api/v1/projects/*/repositories/*/index', (route) =>
    route.request().method() === 'GET' ? answer<'IndexState'>(route, state) : route.fallback(),
  );
  await page.reload();
  const keys = await section(page, 'ci.issuer.keys');
  await expect(keys.locator('[data-testid="signing-refetch"]')).toBeVisible();
  await still(page);
  yield 'keys';
  // The promotion's confirmation names how many days the key file has announced the next key (R-RPM-008); cancelled, nothing changes.
  await keys.locator('tr[data-state="next"] td.actions button').click();
  await page.locator('.cdk-overlay-container [role="menu"] [role=menuitem]').first().click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await still(page);
  yield 'promote';
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await keys.locator('button.toggle').first().click();
  // The closing section moves the next one's toggle: the press waits for it (Q-UI-2584).
  await settleAct(page);
  const index = await section(page, 'repo.settings.index-state');
  await expect(index.locator('[data-testid="index-state-table"] tbody tr')).toHaveCount(3);
  await still(page);
  yield 'index';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * A finding of the remote of Rocky Linux (R-VULN-022, Q-VULN-391), answered in the browser: the profile imports no advisory of Rocky
 * Linux, so the first finding of the report is shown as one of RLSA-2026:96067 as osv.dev published it on 2026-11-10. Its CVEs stand in
 * `upstream`, none as an alias, and one of them is on the CISA list: the page lists them under CVEs and marks the finding exploited.
 */
export async function* rpmFinding(page: Page): AsyncGenerator<string> {
  const id = 'RLSA-2026:96067';
  const summary = 'Moderate: ruby security update';
  const fixed = '0:3.0.7-170.el9_8';
  const events: Record<string, string>[] = [{ introduced: '0' }, { fixed }];
  await page.route('**/api/v1/vulnerabilities/findings/*', (route) =>
    route.request().method() !== 'GET'
      ? route.fallback()
      : amend<'VulnerabilityFindingDetail'>(route, (d) => ({
          ...d,
          finding: {
            ...d.finding,
            project: otherProject,
            repository: `${otherProject}/${rpmRepos.remote}`,
            format: 'rpm',
            ecosystem: 'Rocky Linux',
            package: 'ruby',
            version: '0:3.0.7-169.el9',
            advisory: id,
            aliases: [],
            summary,
            knownExploited: true,
            knownExploitedAddedAt: '2026-10-29',
            fixAvailable: true,
            fixedVersions: [fixed],
          },
          advisory: {
            ...d.advisory,
            ecosystem: 'Rocky Linux',
            id,
            aliases: [],
            upstream: ['CVE-2026-110264', 'CVE-2026-89078', 'CVE-2026-93577', 'CVE-2026-97229'],
            summary,
            knownExploited: true,
            knownExploitedAddedAt: '2026-10-29',
            cwe: [],
            affected: [{ name: '9/ruby', ranges: [{ type: 'ECOSYSTEM', events }], versions: [], fixed: [fixed] }],
            fixedVersions: [fixed],
            references: [
              { type: 'ADVISORY', url: `https://errata.rockylinux.org/${id}` },
              { type: 'REPORT', url: 'https://bugzilla.redhat.com/show_bug.cgi?id=2539836' },
            ],
            source: { name: 'Rocky Linux errata via osv.dev', license: 'CC-BY 4.0', url: `https://errata.rockylinux.org/${id}` },
          },
        })),
  );
  await page.locator('main quader-vulnerability-report tbody a[href*="/findings/"]').first().click();
  await expect(page.locator('main quader-advisory dl.facts')).toContainText('CVE-2026-97229');
  yield '';
  await page.unroute('**/api/v1/vulnerabilities/findings/*');
}
