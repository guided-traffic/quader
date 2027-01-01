import { createHash } from 'node:crypto';
import { zstdCompressSync } from 'node:zlib';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { zipArchive } from './advisories';
import { amend, Schema } from './answer';
import { openScripts } from './debdocs';
import { expectStatus, patient, tarEntry } from './seed';

/*
 * The conda packages of the renders (formats/conda.md R-CONDA-008, R-CONDA-022). The seed uploads each file with one PUT to its subdir, as
 * the setup's curl does. A .conda is a zip of metadata.json, pkg-<stem>.tar.zst and info-<stem>.tar.zst, as conda-package-handling writes
 * one; info/ holds index.json, about.json and paths.json, the list of the package's files. Each file is a few kilobytes at most, and its bytes are the same on every run. A file stored
 * already answers 200 to the same bytes, which is kept.
 *
 *   acme-geo 2.4.1   three files of two subdirs (linux-64 for Python 3.11 and 3.12, osx-arm64 for 3.12), each with twelve depends (one
 *                    of this repository, so its name links; a virtual package, which never links), two constrains, a long summary, the
 *                    home, documentation and source of about.json and a description, which is the README, and the scripts conda runs
 *                    when it links or removes the package (R-CONDA-11570)
 *   acme-geo 2.3.0   one noarch file: an older version
 *   acme-proj 9.5.0  the dependency acme-geo names in this repository, without a link script
 */

/**
 * The repositories, in the other project: the local one the seed publishes to, a remote of conda-forge, which fetches nothing in the
 * profile, and the virtual over both, the local one its deploy target (R-CONDA-019); the local and the remote read at Public, the virtual
 * at Internal.
 */
export const condaRepos = {
  local: 'conda-local',
  remote: 'conda-forge',
  virtual: 'conda',
} as const;

/** The package as the screens open it, and the file of a remote that no upstream record names, which a walk marks (R-CONDA-014). */
export const condaPackage = {
  format: 'conda',
  name: 'acme-geo',
  repo: condaRepos.local,
  version: '2.4.1',
  older: '2.3.0',
  unverified: 'osx-arm64/acme-geo-2.4.1-py312_0.conda',
} as const;

interface CondaSpec {
  readonly name: string;
  readonly version: string;
  readonly build: string;
  readonly subdir: string;
  readonly noarch?: string;
  readonly depends: readonly string[];
  readonly constrains?: readonly string[];
  readonly about: Readonly<Record<string, string>>;
  /** The link scripts, by their path in the package. */
  readonly scripts?: readonly (readonly [string, string])[];
}

const SUMMARY =
  'Geodesy for the platform team: coordinate reference systems, datum shifts and distances on the ellipsoid, exact to the millimetre, with the grids of the national surveys read once and kept.';

const DESCRIPTION = [
  'acme-geo converts coordinates between the reference systems the platform team uses and measures distances on the ellipsoid.',
  '',
  'It reads the datum grids of the national surveys once and keeps them; a transformation without a grid says so instead of guessing.',
].join('\n');

const ABOUT = {
  summary: SUMMARY,
  description: DESCRIPTION,
  license: 'BSD-3-Clause',
  home: 'https://geo.example-company.com/',
  doc_url: 'https://docs.example-company.com/acme-geo/',
  dev_url: 'https://git.example-company.com/platform/acme-geo',
};

/** The twelve depends of a build of acme-geo for one Python: acme-proj is this repository's, `__glibc` a virtual package. */
function geoDepends(minor: number, subdir: string): string[] {
  return [
    `python >=3.${minor},<3.${minor + 1}.0a0`,
    `python_abi 3.${minor}.* *_cp3${minor}`,
    'acme-proj >=9.4,<10',
    'numpy >=1.26,<3',
    'pyproj >=3.6',
    'shapely >=2.0',
    'libgdal-core >=3.10.1,<3.11.0a0',
    'geos >=3.13.0,<3.13.1.0a0',
    'libsqlite >=3.48.0,<4.0a0',
    'libcurl >=8.11.1,<9.0a0',
    'zstd >=1.5.6,<1.6.0a0',
    subdir === 'osx-arm64' ? '__osx >=11.0' : '__glibc >=2.17,<3.0.a0',
  ];
}

const GEO_SCRIPTS: readonly (readonly [string, string])[] = [
  [
    'bin/.acme-geo-post-link.sh',
    '#!/bin/bash\n\nif [ -z "${ACME_GEO_GRIDS:-}" ]; then\n  "${PREFIX}/bin/acme-geo" grids --index "${PREFIX}/share/acme-geo/grids" >> "${PREFIX}/.messages.txt" 2>&1\nfi\n',
  ],
  ['bin/.acme-geo-pre-unlink.sh', '#!/bin/bash\n\nrm -f "${PREFIX}/share/acme-geo/grids/index.bin"\n'],
  // One a client runs when acme-proj leaves an environment that holds this package.
  ['bin/.acme-proj-pre-unlink.sh', '#!/bin/bash\n\nrm -rf "${PREFIX}/share/acme-geo/grids/proj"\n'],
];

const SPECS: readonly CondaSpec[] = [
  {
    name: 'acme-proj',
    version: '9.5.0',
    build: 'h1234567_0',
    subdir: 'linux-64',
    depends: ['libsqlite >=3.48.0,<4.0a0'],
    about: {
      summary: 'Cartographic projections and datum grids of the platform team.',
      license: 'MIT',
    },
  },
  {
    name: condaPackage.name,
    version: condaPackage.older,
    build: 'pyhd8ed1ab_0',
    subdir: 'noarch',
    noarch: 'python',
    depends: ['python >=3.10', 'acme-proj >=9.4'],
    about: { ...ABOUT },
  },
  ...[11, 12].map((minor) => ({
    name: condaPackage.name,
    version: condaPackage.version,
    build: `py3${minor}_0`,
    subdir: 'linux-64',
    depends: geoDepends(minor, 'linux-64'),
    constrains: ['gdal >=3.10', 'acme-geo-data >=2024.1'],
    about: ABOUT,
    scripts: GEO_SCRIPTS,
  })),
  {
    name: condaPackage.name,
    version: condaPackage.version,
    build: 'py312_0',
    subdir: 'osx-arm64',
    depends: geoDepends(12, 'osx-arm64'),
    constrains: ['gdal >=3.10', 'acme-geo-data >=2024.1'],
    about: ABOUT,
    scripts: GEO_SCRIPTS,
  },
];

/** A tar.zst of the entries, as conda-package-handling writes info/ and pkg/. */
function tarZst(entries: readonly (readonly [string, Buffer])[]): Buffer {
  return zstdCompressSync(
    Buffer.concat([...entries.map(([name, data]) => tarEntry(name, data)), Buffer.alloc(1024)]),
  );
}

/** The file name of a spec's .conda. */
export function condaFileName(s: Pick<CondaSpec, 'name' | 'version' | 'build'>): string {
  return `${s.name}-${s.version}-${s.build}.conda`;
}

/** The .conda of a spec. */
function condaFile(s: CondaSpec): Buffer {
  const stem = `${s.name}-${s.version}-${s.build}`;
  const index = {
    name: s.name,
    version: s.version,
    build: s.build,
    build_number: 0,
    subdir: s.subdir,
    depends: s.depends,
    constrains: s.constrains ?? [],
    license: s.about['license'] ?? 'MIT',
    timestamp: 1765900800000,
    ...(s.noarch ? { noarch: s.noarch } : {}),
  };
  const files: readonly (readonly [string, Buffer])[] = [
    [`share/${s.name}/README.txt`, Buffer.from(`${s.name} ${s.version} ${s.build}\n`)],
    ...(s.scripts ?? []).map(([path, body]) => [path, Buffer.from(body)] as const),
  ];
  const paths = files.map(([path, data]) => ({ _path: path, path_type: 'hardlink', sha256: createHash('sha256').update(data).digest('hex'), size_in_bytes: data.length }));
  const info = tarZst([
    ['info/index.json', Buffer.from(JSON.stringify(index))],
    ['info/about.json', Buffer.from(JSON.stringify(s.about))],
    ['info/paths.json', Buffer.from(JSON.stringify({ paths, paths_version: 1 }))],
  ]);
  const pkg = tarZst(files);
  return zipArchive(
    [
      { name: 'metadata.json', data: Buffer.from('{"conda_pkg_format_version": 2}') },
      { name: `pkg-${stem}.tar.zst`, data: pkg },
      { name: `info-${stem}.tar.zst`, data: info },
    ],
    true,
  );
}

/**
 * The file Upload package chooses (formats/conda.md R-CONDA-022): a new build of acme-proj for linux-aarch64, which the seed never
 * publishes; the walk answers the deploy, so the repository stays as it is.
 */
export const condaUpload = { name: 'acme-proj', version: '9.5.1', build: 'h1234567_0', subdir: 'linux-aarch64' } as const;

/** The bytes of the file Upload package chooses. */
export function condaUploadBytes(): Buffer {
  return condaFile({ ...SPECS[0]!, ...condaUpload });
}

/** Publishes the files with curl's PUT to their subdirs; a second run's same bytes answer 200. */
export async function seedConda(
  ctx: APIRequestContext,
  project: string,
  token: string,
): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const s of SPECS) {
    const path = `/api/conda/${project}/${condaRepos.local}/${s.subdir}/${condaFileName(s)}`;
    const res = await patient(() =>
      ctx.put(path, {
        data: condaFile(s),
        headers: { ...auth, 'Content-Type': 'application/octet-stream' },
      }),
    );
    await expectStatus(res, [200, 201], `publish ${condaFileName(s)}`);
  }
}

/**
 * The version with a file that was copied from a remote whose upstream named no record of it (R-CONDA-014, R-CONDA-022, Q-CONDA-41): the
 * profile's remote fetches nothing, so the walk marks the osx-arm64 file of the local version in the browser, as a copy's answer marks it.
 * Nothing is changed on the server.
 */
export async function* condaUnverified(page: Page): AsyncGenerator<string> {
  await page.route(
    (url) => /^\/api\/v1\/packages\/[^/]+\/versions\/[^/]+$/.test(url.pathname),
    (route) =>
      amend<'PackageVersion'>(route, (body) => {
        const files = (body.metadata?.['files'] ?? []) as { path: string; unverified?: boolean }[];
        return {
          ...body,
          metadata: { ...body.metadata, files: files.map((f) => (f.path === condaPackage.unverified ? { ...f, unverified: true } : f)) },
        };
      }),
  );
  await page.reload();
  await expect(page.locator('[data-testid="conda-unverified"]')).toBeVisible();
  yield '';
}

/**
 * Details with its link scripts closed, then every one open (R-CONDA-11570), then the scripts no seeded file keeps, answered in the browser:
 * one whose text waits for the job, one whose text could not be read, and one the package names and does not hold.
 */
export async function* condaScripts(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-package-scripts quader-disclosure').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await openScripts(page);
  await expect(page.locator('main quader-package-scripts pre').first()).toBeVisible();
  yield 'scripts';
  const none = (name: string, kind: Schema<'PackageScript'>['kind']): Schema<'PackageScript'> => ({ name, interpreter: '', kind, size: 0, bidi: 0, controls: 0 });
  const texts = (url: URL): boolean => /^\/api\/v1\/packages\/[^/]+\/versions\/[^/]+\/scripts$/.test(url.pathname);
  await page.route(texts, (route) =>
    amend<'PackageVersionScripts'>(route, {
      items: [none('bin/.acme-geo-pre-link.sh', 'unread'), none('bin/.acme-geo-post-link.sh', 'pending'), none('bin/.acme-geo-pre-unlink.sh', 'missing')],
    }),
  );
  await page.reload();
  await expect(page.locator('main quader-package-scripts quader-disclosure')).toHaveCount(3);
  await openScripts(page);
  await expect(page.locator('main quader-package-scripts quader-disclosure quader-loading')).toBeVisible();
  yield 'without-text';
  // The next width begins with the scripts the seed stored.
  await page.unroute(texts);
}
