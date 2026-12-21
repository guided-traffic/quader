import { APIRequestContext } from '@playwright/test';
import { expectStatus, patient, tarEntry, tarGz } from './seed';

/*
 * The R packages of the renders (formats/cran.md R-CRAN-013). The seed uploads two source packages with one PUT each to src/contrib, as
 * the manual's curl -T does; the walk of Upload R package chooses a source package, a macOS binary and an R 4.6 binary of Linux, read in the
 * browser. Each file is a gzip of a few hundred bytes, the same on every run; a file stored already answers 200 to the same bytes.
 *
 *   acmegeo 2.3.0    a source package of the platform team, an older version
 *   acmegeo 2.4.1    the same, the newest
 */

/** The local repository, in the other project, at Public. */
export const cranRepos = {
  local: 'cran-local',
} as const;

/** The package the walk uploads, a version the seed does not hold. */
export const cranUpload = { name: 'acmegeo', version: '2.5.0' } as const;

/** A package's DESCRIPTION as R CMD build writes it; Built, which R CMD INSTALL --build adds, makes it a binary's. */
function description(name: string, version: string, built?: string): Buffer {
  const fields = [
    `Package: ${name}`,
    'Type: Package',
    'Title: Geodesy for the Platform Team',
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
function packageFile(name: string, version: string, built?: string): Buffer {
  return tarGz([
    [`${name}/`, Buffer.alloc(0)],
    [`${name}/DESCRIPTION`, description(name, version, built)],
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

/** Uploads the two source packages with curl's PUT to src/contrib; a second run's same bytes answer 200. */
export async function seedCran(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  for (const version of ['2.3.0', '2.4.1']) {
    const file = `acmegeo_${version}.tar.gz`;
    const res = await patient(() =>
      ctx.put(`/api/cran/${project}/${cranRepos.local}/src/contrib/${file}`, {
        data: packageFile('acmegeo', version),
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' },
      }),
    );
    await expectStatus(res, [200, 201], `publish ${file}`);
  }
}
