import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { expectStatus, patient, tarGz } from './seed';

/*
 * The PyPI project of the renders (formats/pypi.md R-PYPI-011, R-PYPI-021). The seed uploads through the repository's /files/ address,
 * as the screen's Upload does: each file a few hundred bytes, a wheel a zip with its METADATA, an sdist a tar.gz with its PKG-INFO; the
 * description is reStructuredText, which the README shows as written. A remote of the local repository fetches the sdist of 2.1.3 alone,
 * so its version's page, in the other project, reads the README from the PKG-INFO it stored (R-PYPI-013), and the wheel of 2.0.4, which
 * its upstream's page lists yanked: the remote's screens mark it (Q-PYPI-63).
 *
 *   acme-client 2.1.3   seven wheels for CPython, PyPy and the stable ABI on Linux, macOS and Windows, and the sdist; the CPython 3.13
 *                       wheel has bytes of its own (its WHEEL names its tag), so the attestations of signatures.ts cover it alone
 *   acme-client 2.0.4   one pure wheel, yanked with its reason (R-PYPI-012)
 *   acme-client 1.9.1   one pure wheel whose summary, keyword, maintainer and dependency each hold a direction control, which its page
 *                       shows as its sign (R-UI-14180)
 */

/** The repositories of the platform team: the local one the seed uploads to, and a remote of it that fetched the sdist and the yanked wheel. */
export const pypiRepos = { local: 'pypi-local', cache: 'pypi-docs-cache' } as const;

/** The project as the screens open it. */
export const pypiProject = { format: 'pypi', name: 'acme-client', repo: pypiRepos.local, version: '2.1.3', yanked: '2.0.4', turned: '1.9.1' } as const;

/** The reason of the yank: long enough to wrap the banner at 390 px. */
export const pypiYankReason = 'The wheel of 2.0.4 imports the orders module of the 2025 schema and fails on every call; install 2.1.3 or later.';

const WHEELS_213 = [
  'cp312-cp312-manylinux_2_17_x86_64.manylinux2014_x86_64',
  'cp312-cp312-musllinux_1_2_aarch64',
  'cp312-cp312-macosx_11_0_arm64',
  'cp312-cp312-win_amd64',
  'cp39-abi3-macosx_10_9_x86_64',
  'pp310-pypy310_pp73-manylinux_2_17_x86_64',
];

/** The core metadata of a version, as `python -m build` writes it, with a description of reStructuredText. */
function metadata(version: string): Buffer {
  const turned = version === pypiProject.turned ? '\u202e' : '';
  return Buffer.from(
    [
      'Metadata-Version: 2.4',
      'Name: acme-client',
      `Version: ${version}`,
      `Summary: A client of the Acme ${turned}orders API.`,
      ...(turned ? [`Keywords: client,acme ${turned}orders`] : []),
      'Author: Platform Team',
      `Maintainer: Ada ${turned}Lovelace`,
      'License-Expression: MIT',
      'Requires-Python: >=3.9',
      `Requires-Dist: requests>=2.31${turned ? `; platform_system != "${turned}Windows"` : ''}`,
      'Requires-Dist: PyYAML>=6.0; extra == "yaml"',
      'Provides-Extra: yaml',
      'Project-URL: Source, https://git.example.invalid/platform/acme-client',
      'Project-URL: Documentation, https://docs.example.invalid/acme-client/',
      'Description-Content-Type: text/x-rst',
      '',
      'acme-client',
      '===========',
      '',
      'A client of the Acme orders API. Install it with ``pip install acme-client``; the extra ``yaml`` reads the',
      'configuration from a YAML file.',
      '',
      'Usage',
      '-----',
      '',
      '.. code-block:: python',
      '',
      '   from acme_client import Client',
      '   orders = Client("https://orders.example.invalid").orders()',
      '',
    ].join('\n'),
  );
}

const wheel = (version: string): Buffer => zipArchive([{ name: `acme_client-${version}.dist-info/METADATA`, data: metadata(version) }]);
/** The wheel the render's attestations cover (signatures.ts): one of its own bytes, which no other file of the version shares. */
export const attestedWheel = 'cp313-cp313-manylinux_2_17_x86_64.manylinux2014_x86_64';
const taggedWheel = (version: string, tags: string): Buffer =>
  zipArchive([
    { name: `acme_client-${version}.dist-info/METADATA`, data: metadata(version) },
    { name: `acme_client-${version}.dist-info/WHEEL`, data: Buffer.from(`Wheel-Version: 1.0\nRoot-Is-Purelib: false\nTag: ${tags.split('.')[0]}\n`) },
  ]);
const sdist = (version: string): Buffer => tarGz([[`acme_client-${version}/PKG-INFO`, metadata(version)]]);

/** The files of the project, by name. */
function files(): [string, Buffer][] {
  return [
    ...WHEELS_213.map((tags): [string, Buffer] => [`acme_client-2.1.3-${tags}.whl`, wheel('2.1.3')]),
    [`acme_client-2.1.3-${attestedWheel}.whl`, taggedWheel('2.1.3', attestedWheel)],
    ['acme_client-2.1.3.tar.gz', sdist('2.1.3')],
    ['acme_client-2.0.4-py3-none-any.whl', wheel('2.0.4')],
    [`acme_client-${pypiProject.turned}-py3-none-any.whl`, wheel(pypiProject.turned)],
  ];
}

/** Uploads the project, yanks 2.0.4, and fetches the sdist of 2.1.3 and the wheel of 2.0.4 through the remote. A file stored already answers 200. */
export async function seedPypi(ctx: APIRequestContext, project: string, cacheProject: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const [name, data] of files()) {
    const res = await patient(() => ctx.put(`/files/${project}/${pypiRepos.local}/${name}`, { data, headers: { ...auth, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200, 201], `upload ${name}`);
  }
  const yank = `/api/v1/projects/${project}/repositories/${pypiRepos.local}/packages/${pypiProject.name}/yank`;
  await expectStatus(await ctx.put(yank, { data: { version: pypiProject.yanked, reason: pypiYankReason }, headers: auth }), [200], 'yank acme-client 2.0.4');
  // The remote reads the project's page, then fetches the sdist of 2.1.3 alone: its version has no wheel, so no .metadata beside one.
  // The wheel of 2.0.4 the page lists yanked: its version in the remote takes the upstream's yank.
  const base = `/api/pypi/${cacheProject}/${pypiRepos.cache}/simple/${pypiProject.name}/`;
  const page = await patient(() => ctx.get(base, { headers: auth }));
  await expectStatus(page, [200], 'the remote project page of acme-client');
  const body = await page.text();
  for (const [name, what] of [
    [/href="([^"#]*acme_client-2\.1\.3\.tar\.gz)[#"]/, 'the sdist of 2.1.3'],
    [/href="([^"#]*acme_client-2\.0\.4-py3-none-any\.whl)[#"]/, 'the yanked wheel of 2.0.4'],
  ] as const) {
    const href = name.exec(body)?.[1];
    if (!href) throw new Error(`the remote project page names no ${what}`);
    const file = new URL(href, `http://x${base}`).pathname;
    await expectStatus(await patient(() => ctx.get(file, { headers: auth })), [200], `${what} through the remote`);
  }
}
