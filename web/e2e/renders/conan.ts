import { createHash } from 'node:crypto';
import { APIRequestContext } from '@playwright/test';
import { expectStatus, patient, tarGz } from './seed';

/*
 * The Conan repositories and packages of the renders (formats/conan.md R-CONAN-021, R-CONAN-022), in the other project: a local repository
 * the seed uploads to as `conan upload` does, file by file and the manifest last; a public local repository that stands for ConanCenter, the
 * upstream of a remote, since the profile reaches no registry; and the virtual over the local and the remote, the local one its deploy
 * target. The seed reads one recipe through the virtual, so that the remote holds it on the pictures. Each revision is a header-only recipe
 * of two files and a binary of two, under a kilobyte, with a fixed manifest time, so its revision is the same on every machine. The same
 * file again is no change (R-CONAN-013).
 *
 *   acme-net 2.1.0    the platform team's own library, in the local member
 *   zlib 1.3.1        the remote member's, read through the virtual
 */

/** The repositories: the local one the seed uploads to, the upstream of the remote, the remote and the virtual over the local and the remote. */
export const conanRepos = { local: 'cpp-libs', upstream: 'cpp-upstream', remote: 'cpp-center', virtual: 'cpp' } as const;

/** The package of the local member and the one the remote member holds, as the screens open them. */
export const conanLocalPackage = { format: 'conan', name: 'acme-net', repo: conanRepos.local, version: '2.1.0' } as const;
export const conanCachedPackage = { format: 'conan', name: 'zlib', repo: conanRepos.remote, version: '1.3.1' } as const;

interface Revision {
  readonly dir: string;
  readonly files: readonly { readonly name: string; readonly data: Buffer }[];
}

const md5 = (s: string): string => createHash('md5').update(s).digest('hex');
const sha1 = (s: string | Buffer): string => createHash('sha1').update(s).digest('hex');

/** The manifest of the contents and the revision that is its hash, as Conan writes them. */
function sealed(contents: Readonly<Record<string, string>>): { manifest: string; revision: string } {
  const lines = Object.entries(contents)
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map(([p, body]) => `${p}: ${md5(body)}\n`)
    .join('');
  return { manifest: `1766142000\n${lines}`, revision: md5(lines) };
}

/** A recipe and its one binary for Linux, a static library of one line in its archive. */
function recipe(name: string, version: string, description: string): readonly Revision[] {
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
  const r = sealed({ 'conanfile.py': conanfile });
  const ref = `${name}/${version}/_/_/revisions/${r.revision}`;
  const info = '[settings]\narch=x86_64\nos=Linux\n';
  const library = `lib/lib${name}.a`;
  const body = `${name} ${version} for Linux\n`;
  const p = sealed({ 'conaninfo.txt': info, [library]: body });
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

async function upload(ctx: APIRequestContext, project: string, repo: string, token: string, revisions: readonly Revision[]): Promise<void> {
  for (const r of revisions) {
    for (const f of r.files) {
      const path = `/api/conan/${project}/${repo}/v2/conans/${r.dir}/files/${f.name}`;
      const headers = { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream', 'X-Checksum-Sha1': sha1(f.data) };
      const res = await patient(() => ctx.put(path, { data: f.data, headers }));
      await expectStatus(res, [200, 201], `upload ${repo} ${r.dir}/${f.name}`);
    }
  }
}

/** Uploads acme-net into the local member and zlib into the upstream, then reads zlib through the virtual as an install does. */
export async function seedConan(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  await upload(ctx, project, conanRepos.local, token, recipe(conanLocalPackage.name, conanLocalPackage.version, 'The network layer of the platform services.'));
  const zlib = recipe(conanCachedPackage.name, conanCachedPackage.version, 'A massively spiffy yet delicately unobtrusive compression library.');
  await upload(ctx, project, conanRepos.upstream, token, zlib);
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
