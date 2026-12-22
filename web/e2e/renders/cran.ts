import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { edge } from './paths';
import { Api, cachedSources, expectStatus, patient, tarEntry, tarGz } from './seed';
import { cranCloudRepos } from './upstream';

/*
 * The R packages of the renders (formats/cran.md R-CRAN-013, R-CRAN-024, R-CRAN-025). The seed uploads each file with one PUT to its
 * directory, as the manual's curl -T does; the walk of Upload R package chooses a source package, a macOS binary and an R 4.6 binary of
 * Linux, read in the browser. Each file is an archive of a few hundred bytes, the same on every run; a file stored already answers 200 to
 * the same bytes.
 *
 *   acmegeo 2.1.0, 2.2.0, 2.3.0   source packages of the platform team, archived: the package page's three Archived
 *   acmegeo 2.4.1                 the same, Current
 *   acmestats 1.2.0               a long Description, twelve dependencies of four kinds (acmegeo held here and linked, three of R's base
 *                                 packages), SystemRequirements; its source package and three binaries: Windows, macOS arm64, Linux
 *   readxl 1.0.0, 1.4.3           vendored public versions; 1.0.0 is affected by two advisories of OSV's CRAN archive (RSEC-2023-0, -1)
 *   acmeplot 1.3.0, 1.2.0         the platform team's 1.3.0 here and a vendored 1.2.0: two versions Current, each mark naming its
 *                                 repository (Q-UI-2576)
 *   ggplot2 3.5.2                 the one version the remote of CRAN's cloud mirror holds; the index it stores lists 4.0.5, as CRAN's does
 *                                 (seedCranCloud): the package page gives it no mark, since R installs another (Q-CRAN-120)
 */

/** The local repositories and the virtual over them and the remote of the CRAN cloud mirror, in the other project. */
export const cranRepos = {
  local: 'cran-local',
  vendor: 'cran-vendor',
  virtual: 'cran-all',
} as const;

/** The package of four versions (R-CRAN-024): the package page's Current and Archived. */
export const cranVersionsPackage = { format: 'cran', name: 'acmegeo', version: '2.4.1' } as const;
/** The package whose local and vendored copies are current in different versions: each Current mark names its repository (Q-UI-2576). */
export const cranCurrentInPackage = { format: 'cran', name: 'acmeplot', version: '1.3.0' } as const;
/** The version of a long Description, twelve dependencies and three binaries (R-CRAN-024). */
export const cranStatsPackage = { format: 'cran', name: 'acmestats', version: '1.2.0' } as const;
/** A vendored version with advisories of OSV's CRAN archive (R-CRAN-025). */
export const cranAdvisoryPackage = { format: 'cran', name: 'readxl', version: '1.0.0' } as const;

/** The one version the remote of the CRAN cloud mirror holds (R-CRAN-024): a remote's version without a mark on the package page. */
export const cranCloudPackage = { format: 'cran', name: 'ggplot2', version: '3.5.2' } as const;
/** The version of it the index that remote stores lists: what install.packages installs through the remote. */
const cranCloudCurrent = '4.0.5';

/** The package the walk uploads, a version the seed does not hold. */
export const cranUpload = { name: 'acmegeo', version: '2.5.0' } as const;

/** A package's DESCRIPTION as R CMD build writes it; Built, which R CMD INSTALL --build adds, makes it a binary's. */
function description(name: string, version: string, built?: string, title = 'Geodesy for the Platform Team'): Buffer {
  const fields = [
    `Package: ${name}`,
    'Type: Package',
    `Title: ${title}`,
    `Version: ${version}`,
    'Authors@R: person("Platform", "Team", email = "platform@example-company.com", role = c("aut", "cre"))',
    'Description: Converts coordinates between the reference systems the platform team uses',
    '    and measures distances on the ellipsoid, with the grids of the national surveys read once.',
    'License: MIT + file LICENSE',
    'Depends: R (>= 4.1.0)',
    'Imports: sf (>= 1.0), units',
    'Encoding: UTF-8',
    'NeedsCompilation: no',
    ...(built ? [`Built: ${built}`] : []),
  ];
  return Buffer.from(fields.join('\n') + '\n');
}

/** A package file: DESCRIPTION, NAMESPACE and one R file below a directory of the package's name, gzip-compressed. */
function packageFile(name: string, version: string, built?: string, title?: string): Buffer {
  return tarGz([
    [`${name}/`, Buffer.alloc(0)],
    [`${name}/DESCRIPTION`, description(name, version, built, title)],
    [`${name}/NAMESPACE`, Buffer.from('export(distance)\n')],
    [`${name}/R/distance.R`, Buffer.from('distance <- function(a, b) sqrt(sum((a - b)^2))\n')],
  ]);
}

/** The source package of the walk's first file. */
export function cranSourceBytes(): Buffer {
  return packageFile(cranUpload.name, cranUpload.version);
}

/** A macOS binary built by R 4.6 on Apple silicon, the walk's second file. */
export function cranMacBytes(): Buffer {
  return packageFile(cranUpload.name, cranUpload.version, 'R 4.6.1; aarch64-apple-darwin23.6.0; 2026-12-18 09:41:07 UTC; unix');
}

/** An R 4.6 binary of Linux in xz, which the screen names by its file name: its bytes are an empty tar, as the screen never reads them. */
export function cranLinuxBytes(): Buffer {
  return Buffer.concat([tarEntry(`${cranUpload.name}/`, Buffer.alloc(0)), Buffer.alloc(1024)]);
}

/** The DESCRIPTION of acmestats: every field the version's page shows, as R CMD build writes them; Built makes it a binary's. */
function statsDescription(built?: string): Buffer {
  const fields = [
    'Package: acmestats',
    'Type: Package',
    'Title: Spatial Statistics for the Platform Team',
    `Version: ${cranStatsPackage.version}`,
    'Author: Platform Team [aut, cre], Analytics Guild [ctb]',
    'Maintainer: Platform Team <platform@example-company.com>',
    'Description: Estimates spatial models on the grids the platform team keeps: kriging with the',
    '    variograms of the national surveys, point processes on networks and the regression of areal',
    '    counts, each fitted in C++ through Rcpp and RcppArmadillo.',
    '    .',
    '    The package reads the surveys through acmegeo, writes its results as JSON for the dashboards and',
    '    keeps every fitted model with the version of the grid it was fitted on, so that a report names',
    '    the data it rests on.',
    'License: MIT + file LICENSE',
    'URL: https://git.example-company.com/platform/acmestats, https://docs.example-company.com/acmestats',
    'BugReports: https://git.example-company.com/platform/acmestats/issues',
    'Depends: R (>= 4.1.0), methods, stats',
    'Imports: acmegeo (>= 2.3.0), data.table (>= 1.14.0), jsonlite, Rcpp (>= 1.0.10), sf (>= 1.0), utils',
    'LinkingTo: Rcpp, RcppArmadillo',
    'Suggests: testthat (>= 3.0.0), knitr',
    'SystemRequirements: GDAL (>= 3.4), PROJ (>= 8.0), GEOS (>= 3.10)',
    'Encoding: UTF-8',
    'NeedsCompilation: yes',
    ...(built ? [`Built: ${built}`] : []),
  ];
  return Buffer.from(fields.join('\n') + '\n');
}

/** The members of an acmestats file below a directory of its name. */
function statsMembers(built?: string): [string, Buffer][] {
  return [
    ['acmestats/DESCRIPTION', statsDescription(built)],
    ['acmestats/NAMESPACE', Buffer.from('useDynLib(acmestats)\nexport(krige)\n')],
    ['acmestats/R/krige.R', Buffer.from('krige <- function(grid, model) .Call("krige", grid, model)\n')],
  ];
}

/** The files of acmestats: its source package and three binaries of R 4.6, each at the directory R reads it from. */
function statsFiles(): [string, Buffer][] {
  const v = cranStatsPackage.version;
  const tgz = (built?: string): Buffer => tarGz([['acmestats/', Buffer.alloc(0)], ...statsMembers(built)]);
  return [
    [`src/contrib/acmestats_${v}.tar.gz`, tgz()],
    [
      `bin/windows/contrib/4.6/acmestats_${v}.zip`,
      zipArchive(statsMembers('R 4.6.2; x86_64-w64-mingw32; 2026-12-18 10:02:44 UTC; windows').map(([name, data]) => ({ name, data }))),
    ],
    [`bin/macosx/sonoma-arm64/contrib/4.6/acmestats_${v}.tgz`, tgz('R 4.6.2; aarch64-apple-darwin23.6.0; 2026-12-18 10:05:12 UTC; unix')],
    [`bin/linux/noble-x86_64/contrib/4.6/acmestats_${v}_R_x86_64-pc-linux-gnu.tar.gz`, tgz('R 4.6.2; x86_64-pc-linux-gnu; 2026-12-18 10:07:31 UTC; unix')],
  ];
}

/** A vendored public package: the DESCRIPTION of readxl's own fields, enough for the screens. */
function vendored(version: string): Buffer {
  const d = [
    'Package: readxl',
    'Title: Read Excel Files',
    `Version: ${version}`,
    'Description: Import Excel files into R.',
    'License: MIT + file LICENSE',
    'Imports: cellranger, tibble (>= 1.3.1), utils',
    'NeedsCompilation: yes',
  ].join('\n');
  return tarGz([
    ['readxl/', Buffer.alloc(0)],
    ['readxl/DESCRIPTION', Buffer.from(d + '\n')],
    ['readxl/NAMESPACE', Buffer.from('export(read_excel)\n')],
  ]);
}

/** Uploads one file with curl's PUT to its path; a second run's same bytes answer 200. */
async function put(ctx: APIRequestContext, project: string, repo: string, path: string, data: Buffer, token: string): Promise<void> {
  const res = await patient(() =>
    ctx.put(`/api/cran/${project}/${repo}/${path}`, {
      data,
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' },
    }),
  );
  await expectStatus(res, [200, 201], `publish ${repo}/${path}`);
}

/** Uploads the platform team's packages and the vendored ones, each file once. */
export async function seedCran(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  for (const version of ['2.1.0', '2.2.0', '2.3.0', cranVersionsPackage.version]) {
    await put(ctx, project, cranRepos.local, `src/contrib/acmegeo_${version}.tar.gz`, packageFile('acmegeo', version), token);
  }
  for (const [path, data] of statsFiles()) await put(ctx, project, cranRepos.local, path, data, token);
  const plot = (version: string): Buffer => packageFile(cranCurrentInPackage.name, version, undefined, 'Maps of the Platform Team');
  await put(ctx, project, cranRepos.local, `src/contrib/acmeplot_${cranCurrentInPackage.version}.tar.gz`, plot(cranCurrentInPackage.version), token);
  await put(ctx, project, cranRepos.vendor, 'src/contrib/acmeplot_1.2.0.tar.gz', plot('1.2.0'), token);
  for (const version of [cranAdvisoryPackage.version, '1.4.3']) {
    await put(ctx, project, cranRepos.vendor, `src/contrib/readxl_${version}.tar.gz`, vendored(version), token);
  }
}

/** ggplot2's source package as the remote of the CRAN cloud mirror stores it: the DESCRIPTION's own fields, a few hundred bytes. */
function ggplot2File(version: string): Buffer {
  const d = [
    'Package: ggplot2',
    'Title: Create Elegant Data Visualisations Using the Grammar of Graphics',
    `Version: ${version}`,
    'Description: A system for \'declaratively\' creating graphics, based on "The Grammar of',
    '    Graphics". You provide the data, tell \'ggplot2\' how to map variables to aesthetics,',
    '    what graphical primitives to use, and it takes care of the details.',
    'License: MIT + file LICENSE',
    'URL: https://ggplot2.tidyverse.org, https://github.com/tidyverse/ggplot2',
    'Depends: R (>= 3.5)',
    'Imports: cli, glue, grDevices, grid, gtable (>= 0.1.1), isoband, lifecycle (> 1.0.1), MASS, mgcv, rlang (>= 1.1.0), scales (>= 1.3.0), stats, tibble, vctrs (>= 0.6.0), withr (>= 2.5.0)',
    'NeedsCompilation: no',
  ].join('\n');
  return tarGz([
    ['ggplot2/', Buffer.alloc(0)],
    ['ggplot2/DESCRIPTION', Buffer.from(d + '\n')],
    ['ggplot2/NAMESPACE', Buffer.from('export(ggplot)\n')],
  ]);
}

async function until(seconds: number, what: string, ok: () => Promise<boolean>): Promise<void> {
  const deadline = Date.now() + seconds * 1000;
  while (!(await ok())) {
    if (Date.now() > deadline) throw new Error(`${what}: not within ${seconds} s`);
    await new Promise((r) => setTimeout(r, 1000));
  }
}

/**
 * Gives the remote of the CRAN cloud mirror the one version it holds on the pictures (R-CRAN-024), and the virtual its three members. The
 * profile reaches no mirror and the remote is offline through the seed (seed.ts publicRemotes), so the seed points it for one fetch at a
 * local of this installation that holds the file and a newer version (cachedSources.cran, deleted after the seed as the other sources
 * are), online, fetches the index and the older file through it as R does, and points it back at its upstream, offline. A change of the
 * upstream makes the index stale and keeps it (R-REPO-011), and an offline remote goes on serving it, so what R installs through the
 * remote is the newer version. A run on a database of an earlier run finds the file stored, reads the index again and sets the virtual's
 * members the seed names.
 */
export async function seedCranCloud(admin: Api, ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const { name, version } = cranCloudPackage;
  const file = `src/contrib/${name}_${version}.tar.gz`;
  await put(ctx, project, cachedSources.cran, file, ggplot2File(version), token);
  await put(ctx, project, cachedSources.cran, `src/contrib/${name}_${cranCloudCurrent}.tar.gz`, ggplot2File(cranCloudCurrent), token);
  const remote = `/api/v1/projects/${project}/repositories/${cranCloudRepos.remote}`;
  const got = await admin.get(remote);
  await expectStatus(got, [200], `read ${project}/${cranCloudRepos.remote}`);
  const upstream = ((await got.json()) as { remote: { url: string } }).remote.url;
  const point = async (url: string, mode: 'online' | 'offline'): Promise<void> => {
    const res = await admin.patch(remote, { remote: { url, availability: { mode } } }, { 'If-Match': '*' });
    await expectStatus(res, [200], `${project}/${cranCloudRepos.remote} at ${url}, ${mode}`);
  };
  await point(`${edge}/api/cran/${project}/${cachedSources.cran}/`, 'online');
  try {
    for (const path of ['src/contrib/PACKAGES.gz', file]) {
      const res = await patient(() => ctx.get(`/api/cran/${project}/${cranCloudRepos.remote}/${path}`, { headers: auth }));
      await expectStatus(res, [200], `${path} through ${cranCloudRepos.remote}`);
    }
  } finally {
    await point(upstream, 'offline');
  }
  const repo = `${project}/${cranCloudRepos.remote}`;
  await until(60, `${name} in ${repo}`, async () => {
    const res = await ctx.get(`/api/v1/packages?format=cran&repository=${encodeURIComponent(repo)}`, { headers: auth });
    return res.ok() && ((await res.json()) as { items: { name: string }[] }).items.some((p) => p.name === name);
  });
  const virtual = `/api/v1/projects/${project}/repositories/${cranRepos.virtual}`;
  const v = await admin.get(virtual);
  await expectStatus(v, [200], `read ${project}/${cranRepos.virtual}`);
  const members = ((await v.json()) as { virtual: { members: string[] } }).virtual.members;
  if (members.join() !== cranVirtualMembers.join()) {
    const res = await admin.patch(virtual, { virtual: { members: cranVirtualMembers } }, { 'If-Match': '*' });
    await expectStatus(res, [200], `the members of ${project}/${cranRepos.virtual}`);
  }
}

/** The virtual's members: the platform team's packages, the vendored ones, then the CRAN cloud mirror. */
export const cranVirtualMembers: readonly string[] = [cranRepos.local, cranRepos.vendor, cranCloudRepos.remote];
