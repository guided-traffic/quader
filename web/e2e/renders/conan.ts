import { createHash } from 'node:crypto';
import { gzipSync } from 'node:zlib';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { amend } from './answer';
import { expectStatus, patient, tarEntry, tarGz } from './seed';
import { settleAct } from './settle';

/*
 * The Conan repositories and packages of the renders. Each revision is uploaded as `conan upload` does: file by file to
 * `v2/conans/<ref>/revisions/<rrev>/files/<file>`, the manifest last, with the revision the hash of the manifest and a binary's package ID
 * the hash of its conaninfo.txt (R-CONAN-012). A fixed manifest time and fixed archive headers keep the bytes the same on every machine;
 * the same file again is no change (R-CONAN-013).
 *
 * The virtual (formats/conan.md R-CONAN-021, R-CONAN-022), in the other project: a local repository, a public local repository that
 * stands for ConanCenter, the upstream of a remote, since the profile reaches no registry; and the virtual over the local and the remote,
 * the local one its deploy target. The seed reads one recipe through the virtual, so that the remote holds it on the pictures. Each
 * revision is a header-only recipe of two files and a binary of two, under a kilobyte.
 *
 *   acme-rpc 2.1.0    the platform team's own library, in the local member
 *   zlib 1.3.1        the remote member's, read through the virtual
 *
 * A version's page (R-CONAN-026, R-CONAN-027), in the main project: a local repository of recipes whose conanfile.py declares every fact,
 * and binaries of a gzipped tar of one library each.
 *
 *   acme-net 2.4.1   every fact a recipe declares, eight requirements of four kinds (acme-log of this repository, so its name links),
 *                    three recipe revisions, the newest with twelve binaries of ConanCenter's shape (options off their defaults among
 *                    them), and a binary whose upload stopped before its manifest (R-CONAN-014)
 *   acme-net 2.3.0   two recipe revisions; the older one is deleted, and one binary of the newer: the trash can names both by their time
 *   acme-log 1.2.0   the dependency acme-net names in this repository, with its user and channel (platform/stable)
 *   acme-tls 1.0.0   deprecated, replaced by acme-net
 */

const md5 = (data: string | Buffer): string => createHash('md5').update(data).digest('hex');
const sha1 = (data: string | Buffer): string => createHash('sha1').update(data).digest('hex');

/** The repositories: the local one the seed uploads to, the upstream of the remote, the remote and the virtual over the local and the remote. */
export const conanRepos = { local: 'cpp-libs', upstream: 'cpp-upstream', remote: 'cpp-center', virtual: 'cpp' } as const;

/** The package of the local member and the one the remote member holds, as the screens open them. */
export const conanLocalPackage = { format: 'conan', name: 'acme-rpc', repo: conanRepos.local, version: '2.1.0' } as const;
export const conanCachedPackage = { format: 'conan', name: 'zlib', repo: conanRepos.remote, version: '1.3.1' } as const;

interface HeldRevision {
  readonly dir: string;
  readonly files: readonly { readonly name: string; readonly data: Buffer }[];
}

/** The manifest of the contents and the revision that is its hash, as Conan writes them. */
function sealedRevision(contents: Readonly<Record<string, string>>): { manifest: string; revision: string } {
  const lines = Object.entries(contents)
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map(([p, body]) => `${p}: ${md5(body)}\n`)
    .join('');
  return { manifest: `1766142000\n${lines}`, revision: md5(lines) };
}

/** A recipe and its one binary for Linux, a static library of one line in its archive. */
function headerRecipe(name: string, version: string, description: string): readonly HeldRevision[] {
  const conanfile = [
    'from conan import ConanFile',
    '',
    '',
    'class Recipe(ConanFile):',
    `    name = "${name}"`,
    `    version = "${version}"`,
    `    description = "${description}"`,
    '    license = "MIT"',
    '    settings = "os", "arch"',
    '',
  ].join('\n');
  const r = sealedRevision({ 'conanfile.py': conanfile });
  const ref = `${name}/${version}/_/_/revisions/${r.revision}`;
  const info = '[settings]\narch=x86_64\nos=Linux\n';
  const library = `lib/lib${name}.a`;
  const body = `${name} ${version} for Linux\n`;
  const p = sealedRevision({ 'conaninfo.txt': info, [library]: body });
  const text = (data: string): Buffer => Buffer.from(data);
  // Conan sends a revision's files in the order of their names, the manifest last.
  return [
    { dir: ref, files: [{ name: 'conanfile.py', data: text(conanfile) }, { name: 'conanmanifest.txt', data: text(r.manifest) }] },
    {
      dir: `${ref}/packages/${sha1(info)}/revisions/${p.revision}`,
      files: [
        { name: 'conan_package.tgz', data: tarGz([[library, text(body)]]) },
        { name: 'conaninfo.txt', data: text(info) },
        { name: 'conanmanifest.txt', data: text(p.manifest) },
      ],
    },
  ];
}

async function uploadAll(ctx: APIRequestContext, project: string, repo: string, token: string, revisions: readonly HeldRevision[]): Promise<void> {
  for (const r of revisions) {
    for (const f of r.files) {
      const path = `/api/conan/${project}/${repo}/v2/conans/${r.dir}/files/${f.name}`;
      const headers = { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream', 'X-Checksum-Sha1': sha1(f.data) };
      const res = await patient(() => ctx.put(path, { data: f.data, headers }));
      await expectStatus(res, [200, 201], `upload ${repo} ${r.dir}/${f.name}`);
    }
  }
}

/** Uploads acme-rpc into the local member and zlib into the upstream, then reads zlib through the virtual as an install does. */
export async function seedConan(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  await uploadAll(ctx, project, conanRepos.local, token, headerRecipe(conanLocalPackage.name, conanLocalPackage.version, 'The RPC layer of the platform services.'));
  const zlib = headerRecipe(conanCachedPackage.name, conanCachedPackage.version, 'A massively spiffy yet delicately unobtrusive compression library.');
  await uploadAll(ctx, project, conanRepos.upstream, token, zlib);
  const headers = { Authorization: `Bearer ${token}` };
  const virtual = `/api/conan/${project}/${conanRepos.virtual}/v2/conans`;
  await expectStatus(await patient(() => ctx.get(`${virtual}/zlib/1.3.1/_/_/latest`, { headers })), [200], 'latest of zlib through the virtual');
  for (const r of zlib) {
    for (const f of r.files) {
      const res = await patient(() => ctx.get(`${virtual}/${r.dir}/files/${f.name}`, { headers }));
      await expectStatus(res, [200], `${r.dir}/${f.name} through the virtual`);
    }
  }
}

/** The repository, in the main project, where the power user may delete: a local one at Internal. */
export const conanNativeRepos = { local: 'native-libraries' } as const;

/** The recipes as the screens open them: a package is the recipe's name (R-CONAN-026). */
export const conanRecipe = { format: 'conan', name: 'acme-net', repo: conanNativeRepos.local, version: '2.4.1', older: '2.3.0' } as const;
export const conanDeprecated = { format: 'conan', name: 'acme-tls', repo: conanNativeRepos.local, version: '1.0.0' } as const;
/** A version with its user and channel, as its page's address writes it: the version, then `@user` and `/channel` (R-CONAN-003). */
export const conanChannel = { format: 'conan', name: 'acme-log', repo: conanNativeRepos.local, version: '1.2.0@platform', channel: 'stable' } as const;

interface File {
  readonly name: string;
  readonly data: Buffer;
}

interface Revision {
  readonly ref: string;
  readonly rrev: string;
  readonly pkgId?: string;
  readonly prev?: string;
  readonly files: readonly File[];
}

/** The manifest of the contents by their path, and the revision that is its hash (the lines without the time). */
function sealed(contents: Readonly<Record<string, string>>): { manifest: File; rev: string } {
  const lines = Object.keys(contents)
    .sort()
    .map((p) => `${p}: ${md5(contents[p] ?? '')}\n`)
    .join('');
  return { manifest: { name: 'conanmanifest.txt', data: Buffer.from(`1766142000\n${lines}`) }, rev: md5(lines) };
}

/** A recipe revision of the conanfile.py given. */
function recipe(ref: string, conanfile: string): Revision {
  const { manifest, rev } = sealed({ 'conanfile.py': conanfile });
  return { ref, rrev: rev, files: [{ name: 'conanfile.py', data: Buffer.from(conanfile) }, manifest] };
}

/** A gzipped tar with a fixed time and system in its header. */
function tgz(name: string, body: string): Buffer {
  const out = gzipSync(Buffer.concat([tarEntry(name, Buffer.from(body)), Buffer.alloc(1024)]), { level: 9 });
  out.writeUInt32LE(0, 4);
  out[9] = 0xff;
  return out;
}

/** A binary of the recipe revision: its configuration is conaninfo.txt, its one library's content its revision. */
function binary(r: Revision, settings: Readonly<Record<string, string>>, options: Readonly<Record<string, string>>, content: string): Revision {
  // Conan writes a section only where the binary has settings or options of it.
  const section = (name: string, kv: Readonly<Record<string, string>>): string =>
    Object.keys(kv).length === 0
      ? ''
      : `[${name}]\n${Object.keys(kv)
          .sort()
          .map((k) => `${k}=${kv[k]}\n`)
          .join('')}`;
  const info = section('settings', settings) + section('options', options);
  const lib = `lib/lib${r.ref.split('/')[0]?.replace(/-/g, '_')}.a`;
  const { manifest, rev } = sealed({ 'conaninfo.txt': info, [lib]: content });
  return {
    ref: r.ref,
    rrev: r.rrev,
    pkgId: sha1(info),
    prev: rev,
    files: [{ name: 'conan_package.tgz', data: tgz(lib, content) }, { name: 'conaninfo.txt', data: Buffer.from(info) }, manifest],
  };
}

/** The revision's path: `<name>/<version>/<user>/<channel>`, `_/_` for a reference without user and channel. */
const dir = (r: Revision): string => {
  const [nameVersion, userChannel] = r.ref.split('@');
  return `v2/conans/${nameVersion}/${userChannel ?? '_/_'}/revisions/${r.rrev}` + (r.pkgId ? `/packages/${r.pkgId}/revisions/${r.prev}` : '');
};

const NET = (note: string): string => `from conan import ConanFile
from conan.tools.cmake import CMake, cmake_layout

required_conan_version = ">=2.0"


class AcmeNetConan(ConanFile):
    name = "acme-net"
    description = ("The HTTP and WebSocket client of the platform team: connection pools, retries with backoff, "
                   "TLS through OpenSSL and a small event loop for embedded Linux.")
    license = "MIT"
    author = "Platform team <platform@example-company.com>"
    url = "https://git.example-company.com/platform/conan-recipes"
    homepage = "https://git.example-company.com/platform/acme-net"
    topics = ("http", "websocket", "networking", "tls")
    package_type = "library"
    settings = "os", "arch", "compiler", "build_type"
    options = {"shared": [True, False], "fPIC": [True, False], "with_brotli": [True, False]}
    default_options = {"shared": False, "fPIC": True, "with_brotli": False}
    requires = "zlib/[>=1.2.11 <2]", "openssl/[>=3.0 <4]"
    tool_requires = "cmake/[>=3.24]", "ninja/1.12.1"
    test_requires = "gtest/1.15.0"

    def requirements(self):
        self.requires("acme-log/[>=1.2 <2]")
        self.requires("fmt/11.0.2", transitive_headers=True)
        self.requires("brotli/1.1.0")

    def layout(self):
        cmake_layout(self)

    def build(self):
        # ${note}
        cmake = CMake(self)
        cmake.configure()
        cmake.build()
`;

const LOG = `from conan import ConanFile


class AcmeLogConan(ConanFile):
    name = "acme-log"
    description = "Structured logging of the platform team, to stderr and journald."
    license = "MIT"
    homepage = "https://git.example-company.com/platform/acme-log"
    topics = ("logging",)
    package_type = "header-library"
    exports_sources = "include/*"
`;

const TLS = `from conan import ConanFile


class AcmeTlsConan(ConanFile):
    name = "acme-tls"
    description = "The TLS wrapper of the first services."
    license = "MIT"
    package_type = "library"
    settings = "os", "arch", "compiler", "build_type"
    deprecated = "acme-net"
    requires = "openssl/1.1.1w"
`;

const linux = { os: 'Linux', arch: 'x86_64', compiler: 'gcc', 'compiler.version': '13', 'compiler.libcxx': 'libstdc++11', 'compiler.cppstd': '17', build_type: 'Release' };
const arm = { ...linux, arch: 'armv8' };
const windows = { os: 'Windows', arch: 'x86_64', compiler: 'msvc', 'compiler.version': '194', 'compiler.runtime': 'dynamic', 'compiler.cppstd': '17', build_type: 'Release' };
const mac = { os: 'Macos', arch: 'armv8', compiler: 'apple-clang', 'compiler.version': '16', 'compiler.libcxx': 'libc++', 'compiler.cppstd': '17', build_type: 'Debug' };
const clang = { ...linux, compiler: 'clang', 'compiler.version': '18', 'compiler.libcxx': 'libstdc++11' };
const defaults = { fPIC: 'True', shared: 'False', with_brotli: 'False' };
const shared = { ...defaults, shared: 'True' };
// A Windows binary has no fPIC: the recipe removes the option there, as ConanCenter's recipes do.
const windowsOptions = { shared: 'False', with_brotli: 'False' };

const net241first = recipe('acme-net/2.4.1', NET('first build'));
const net241old = recipe('acme-net/2.4.1', NET('builds with make'));
const net241 = recipe('acme-net/2.4.1', NET('builds with ninja'));
const net230old = recipe('acme-net/2.3.0', NET('first build of 2.3'));
const net230 = recipe('acme-net/2.3.0', NET('2.3 with ninja'));
const net230arm = binary(net230, arm, defaults, 'acme-net 2.3.0 armv8');
/** It goes to the trash can with its recipe revision. */
const net230oldLinux = binary(net230old, linux, defaults, 'acme-net 2.3.0 first linux');

/** The revisions in the order they are uploaded: the older revision of a version first, so the newer one is "latest". */
const UPLOADS: readonly Revision[] = [
  recipe('acme-log/1.2.0@platform/stable', LOG),
  binary(recipe('acme-log/1.2.0@platform/stable', LOG), {}, {}, 'acme-log 1.2.0'),
  net241first,
  binary(net241first, linux, defaults, 'acme-net 2.4.1 first linux'),
  net241old,
  binary(net241old, linux, defaults, 'acme-net 2.4.1 make linux'),
  binary(net241old, windows, defaults, 'acme-net 2.4.1 make windows'),
  net241,
  // ConanCenter's shape: each operating system's compilers, Release and Debug, static and shared.
  binary(net241, linux, defaults, 'acme-net 2.4.1 linux'),
  binary(net241, linux, shared, 'acme-net 2.4.1 linux shared'),
  binary(net241, { ...linux, build_type: 'Debug' }, defaults, 'acme-net 2.4.1 linux debug'),
  binary(net241, { ...linux, 'compiler.version': '11' }, defaults, 'acme-net 2.4.1 linux gcc 11'),
  binary(net241, clang, defaults, 'acme-net 2.4.1 linux clang'),
  binary(net241, arm, defaults, 'acme-net 2.4.1 armv8'),
  binary(net241, windows, windowsOptions, 'acme-net 2.4.1 windows'),
  binary(net241, windows, { ...windowsOptions, shared: 'True' }, 'acme-net 2.4.1 windows shared'),
  binary(net241, { ...windows, build_type: 'Debug' }, windowsOptions, 'acme-net 2.4.1 windows debug'),
  binary(net241, mac, { ...defaults, with_brotli: 'True' }, 'acme-net 2.4.1 macos'),
  binary(net241, { ...mac, build_type: 'Release' }, defaults, 'acme-net 2.4.1 macos release'),
  binary(net241, { ...mac, arch: 'x86_64', build_type: 'Release' }, defaults, 'acme-net 2.4.1 macos x86_64'),
  recipe('acme-tls/1.0.0', TLS),
];

/** A binary of the newest revision whose upload stopped before its manifest: the version's page names it as unfinished (R-CONAN-014). */
const UNFINISHED = binary(net241, { ...arm, build_type: 'Debug' }, defaults, 'acme-net 2.4.1 armv8 debug');

/**
 * A package signing plugin's file in the middle recipe revision of acme-net 2.4.1 (R-CONAN-029): the signature check reads its method and
 * provider, and the tab Revisions marks the revision with Scheme not supported and them. A metadata file may join a complete revision.
 */
const SIGNED: Revision = {
  ...net241old,
  files: [
    {
      name: 'metadata/sign/pkgsign-signatures.json',
      data: Buffer.from(
        JSON.stringify({ signatures: [{ method: 'openssl-dgst', provider: 'platform-team', sign_artifacts: { signature: 'pkgsign-manifest.json.sig' } }] }),
      ),
    },
  ],
};

/** The revisions the trash can names: uploaded, then deleted, while the trash can holds nothing of the repository. */
const DELETED: readonly Revision[] = [net230old, net230arm];

async function upload(ctx: APIRequestContext, base: string, headers: Record<string, string>, r: Revision): Promise<void> {
  for (const f of r.files) {
    const res = await patient(() =>
      ctx.put(`${base}/${dir(r)}/files/${f.name}`, { data: f.data, headers: { ...headers, 'Content-Type': 'application/octet-stream', 'X-Checksum-Sha1': sha1(f.data) } }),
    );
    await expectStatus(res, [200, 201], `upload ${dir(r)}/files/${f.name}`);
  }
}

/** Uploads the recipes and binaries; makes the two deletions when the trash can of the repository is empty. */
export async function seedConanRecipes(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const headers = { Authorization: `Bearer ${token}` };
  const base = `/api/conan/${project}/${conanNativeRepos.local}`;
  const q = new URLSearchParams({ repository: `${project}/${conanNativeRepos.local}` });
  const trash = await patient(() => ctx.get(`/api/v1/trash-can/operations?${q}`, { headers }));
  await expectStatus(trash, [200], `trash can of ${conanNativeRepos.local}`);
  const deleted = ((await trash.json()) as { items: unknown[] }).items.length > 0;
  for (const r of deleted ? UPLOADS : [net230old, net230oldLinux, net230, net230arm, binary(net230, linux, defaults, 'acme-net 2.3.0 linux'), ...UPLOADS]) {
    await upload(ctx, base, headers, r);
  }
  await upload(ctx, base, headers, SIGNED);
  // Every file but the manifest: the upload stays unfinished, and the same files again on the next seed are its retry.
  await upload(ctx, base, headers, { ...UNFINISHED, files: UNFINISHED.files.slice(0, -1) });
  if (deleted) return;
  for (const r of DELETED) {
    const res = await patient(() => ctx.delete(`${base}/${dir(r)}`, { headers }));
    await expectStatus(res, [200], `delete ${dir(r)}`);
  }
}

/**
 * The version's page with an archive a remote stored unchecked (Q-CONAN-66): the seed's local repository cannot store one, so the
 * version's answer is marked in the browser, and its first binary with it.
 */
export async function* conanUnchecked(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/packages/*/versions/*', (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    return amend<'PackageVersion'>(route, (body) => {
      const md: Record<string, unknown> = { ...(body.metadata ?? {}) };
      const revisions = Array.isArray(md['revisions']) ? (md['revisions'] as Record<string, unknown>[]) : [];
      const marked = revisions.map((r, i) => {
        const binaries = Array.isArray(r['binaries']) ? (r['binaries'] as Record<string, unknown>[]) : [];
        return i === 0 ? { ...r, binaries: binaries.map((b, j) => (j === 0 ? { ...b, unchecked: true } : b)) } : r;
      });
      return { ...body, metadata: { ...md, unchecked: true, revisions: marked } };
    });
  });
  await page.reload();
  await page.locator('[data-testid="conan-unchecked-note"]').waitFor();
  yield '';
}

/**
 * The tab Revisions of a remote's version whose upstream no longer lists its middle recipe revision and the newest revision's first binary
 * (R-REPO-079, Q-CONAN-79, Q-UI-2577): the seed's repository is a local one, so the version's answer is marked in the browser, as a
 * remote's, whose times are the upstream's.
 */
export async function* conanGone(page: Page): AsyncGenerator<string> {
  const at = '2026-12-21T10:00:00Z';
  await page.route('**/api/v1/packages/*/versions/*', (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    return amend<'PackageVersion'>(route, (body) => {
      const md: Record<string, unknown> = { ...(body.metadata ?? {}) };
      const revisions = Array.isArray(md['revisions']) ? (md['revisions'] as Record<string, unknown>[]) : [];
      const marked = revisions.map((r, i) => {
        const binaries = Array.isArray(r['binaries']) ? (r['binaries'] as Record<string, unknown>[]) : [];
        if (i === 1) return { ...r, upstreamGone: { at } };
        return i === 0 ? { ...r, binaries: binaries.map((b, j) => (j === 0 ? { ...b, upstreamGone: { at } } : b)) } : r;
      });
      return { ...body, metadata: { ...md, upstream: true, revisions: marked } };
    });
  });
  await page.reload();
  await page.locator('main [data-testid="conan-revisions"] [data-testid="upstream-gone-mark"]').waitFor();
  await page.locator('main [data-testid="conan-binaries"] [data-testid="upstream-gone-mark"]').waitFor();
  yield '';
}

/**
 * The version's tab Revisions (R-CONAN-026): the three recipe revisions by their time, the newest marked Latest and shown, with its recipe
 * files, its twelve binaries by configuration and the unfinished upload; one binary's details opened (R-UI-283); then the oldest revision
 * shown.
 */
export async function* conanRevisionsWalk(page: Page): AsyncGenerator<string> {
  const binaries = page.locator('main [data-testid="conan-binaries"]');
  await binaries.waitFor();
  await page.locator('main [data-testid="conan-pending"]').waitFor();
  yield '';
  await binaries.locator('quader-hash-details button').first().click();
  await page.locator('.cdk-overlay-container .hash-facts code').first().waitFor();
  yield 'binary';
  await page.keyboard.press('Escape');
  await page.locator('main [data-testid="conan-revisions"] tbody tr').last().locator('td.actions button').click();
  await binaries.locator('tbody tr').first().waitFor();
  yield 'oldest';
}

/** The folder of the version in the repository's files, whose folders are its recipe revisions (R-CONAN-005). */
export const conanFilesFolder = `${conanRecipe.name}/${conanRecipe.version}/_/_`;

/**
 * The files of a Conan repository (R-UI-283, Q-UI-143390): the version's recipe revisions by their time, the newest revision's packages by
 * their settings, one package's ID opened behind its button, the package's own page with its path, the question of its Delete and the title
 * of its copy, both left unanswered.
 */
export async function* conanFilesWalk(page: Page): AsyncGenerator<string> {
  const rows = page.locator('quader-folder-view tbody tr');
  const dialog = page.locator('.cdk-overlay-container .quader-dialog');
  await rows.first().waitFor();
  yield '';
  await page.goto(`${page.url()}/${net241.rrev}/package`);
  await rows.nth(3).waitFor();
  yield 'packages';
  await rows.first().locator('quader-hash-details button').click();
  await page.locator('.cdk-overlay-container .hash-facts code').first().waitFor();
  yield 'package-id';
  await page.keyboard.press('Escape');
  await rows.locator('a.entry', { hasText: 'Windows' }).first().click();
  await page.locator('.here-name', { hasText: 'Windows' }).waitFor();
  await rows.first().waitFor();
  yield 'package';
  const menu = page.locator('.cdk-overlay-container .menu');
  for (const [act, item] of [['delete', menu.locator('.menu-item').last()], ['copy', menu.locator('[data-testid="folder-copy"]')]] as const) {
    await page.locator('[data-testid="folder-acts"]').click();
    await item.click();
    await dialog.locator('h2').waitFor();
    yield act;
    await page.keyboard.press('Escape');
    await dialog.waitFor({ state: 'detached' });
  }
}

/**
 * The tab Revisions as a reader who may delete (R-CONAN-015, R-CONAN-029, Q-CONAN-76, Q-CONAN-77): Delete at the end of each revision's and
 * each binary's row, the middle revision marked by its signing plugin's file once the signature check ran; then the question of that
 * revision's Delete, which the walk leaves unanswered.
 */
export async function* conanDeleteWalk(page: Page): AsyncGenerator<string> {
  const revisions = page.locator('main [data-testid="conan-revisions"]');
  await page.locator('main [data-testid="conan-binaries"] [data-testid="conan-delete"]').first().waitFor();
  // The check runs after the seed's upload; the page reads the version again by itself until the mark stands (R-UI-213).
  await revisions.locator('[data-testid="conan-signature"][data-state="unsupported"]').waitFor({ timeout: 60_000 });
  await revisions.getByText('openssl-dgst (platform-team)').waitFor();
  yield '';
  await revisions.locator('tbody tr').nth(1).locator('[data-testid="conan-delete"]').click();
  await page.locator('.quader-dialog .dialog-actions').waitFor();
  yield 'question';
  await page.keyboard.press('Escape');
}

/**
 * The repository's trash can: the older recipe revision of acme-net 2.3.0 with its binary and one binary of the newer, each named by its
 * time; the revision's details, its files by their names and the package's time, the hashes with their copy actions (R-UI-283).
 */
export async function* conanTrash(page: Page): AsyncGenerator<string> {
  const rows = page.locator('main [data-testid="trash-row"]');
  await rows.nth(1).waitFor();
  await page.waitForLoadState('networkidle');
  yield '';
  await rows.nth(1).locator('[data-testid="trash-row-toggle"]').click();
  await expect(page.locator('main [data-testid="trash-details"] ul.files li').first()).toBeVisible();
  await settleAct(page);
  yield 'details';
}
