import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { expectStatus, otherProject, patient } from './seed';

/*
 * A NuGet package whose icon, licence file and README are outside R-NUGET-024's limits (R-NUGET-038, Q-NUGET-194, Q-NUGET-195,
 * Q-UI-2156): a GIF icon, and a licence and a README in Windows-1252, no UTF-8 text. The push keeps the verdict, so the version's page
 * offers neither file and names the licence file in Details; the README it names is none, so the page opens on Files and its README tab
 * says so. Some hundred bytes; a run again pushes the same bytes, which answer a conflict.
 */
export const nugetOutsideLimits = { format: 'nuget', name: 'Acme.Platform.Legacy', version: '1.0.0' } as const;

/** The README the version names is none: its one question answers 404, the state the page renders (Q-UI-2156). */
export const nugetReadmeNone = [
  { match: /^GET \/api\/v1\/packages\/[^/]+\/versions\/1\.0\.0\/readme answered 404$/, why: 'the README the version names is no UTF-8 text, so it is none' },
];

/*
 * A package packed with a licence (Q-NUGET-196): 1.0.0 with a licence file within its limits, 2.0.0 with the expression MIT, each with the
 * licenseUrl a pack writes beside it (NuGet's deprecation notice, the licence service's page of the expression). The page links the file
 * and the expression's page, never the notice. Some hundred bytes each.
 */
export const nugetPackedLicence = { format: 'nuget', name: 'Acme.Platform.Options', versions: ['1.0.0', '2.0.0'] } as const;

/** The licenseUrl a pack writes beside a licence of the type file (LicenseFileDeprecationUrl of NuGet.Packaging). */
const deprecationNotice = 'https://aka.ms/deprecateLicenseUrl';

function packedLicence(version: string): Buffer {
  const id = nugetPackedLicence.name;
  const licence =
    version === '1.0.0'
      ? `<license type="file">LICENSE.txt</license><licenseUrl>${deprecationNotice}</licenseUrl>`
      : '<license type="expression">MIT</license><licenseUrl>https://licenses.nuget.org/MIT</licenseUrl>';
  const nuspec = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>${id}</id><version>${version}</version><authors>Platform engineering</authors><description>Options binding of the platform's services, validated at start.</description>${licence}</metadata></package>`;
  return zipArchive([
    { name: `${id}.nuspec`, data: Buffer.from(nuspec) },
    ...(version === '1.0.0' ? [{ name: 'LICENSE.txt', data: Buffer.from('MIT License\n\nCopyright 2026 Acme platform engineering\n') }] : []),
    { name: `lib/net8.0/${id}.dll`, data: Buffer.from(`MZ ${id}`) },
  ]);
}

function nupkg(): Buffer {
  const { name: id, version } = nugetOutsideLimits;
  const nuspec = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>${id}</id><version>${version}</version><authors>Platform engineering</authors><description>The platform's settings readers of before .NET 6, kept for the older services.</description><icon>images/icon.gif</icon><readme>docs/README.md</readme><license type="file">LICENSE.txt</license><licenseUrl>${deprecationNotice}</licenseUrl></metadata></package>`;
  // "Lizenz für den Gebrauch" in Windows-1252: the ü is the byte 0xFC, no UTF-8.
  const license = Buffer.concat([Buffer.from('Lizenz f'), Buffer.from([0xfc]), Buffer.from('r den Gebrauch innerhalb der Acme platform engineering.\n')]);
  return zipArchive([
    { name: `${id}.nuspec`, data: Buffer.from(nuspec) },
    { name: 'images/icon.gif', data: Buffer.concat([Buffer.from('GIF89a'), Buffer.alloc(32)]) },
    { name: 'LICENSE.txt', data: license },
    // "Einführung" in Windows-1252: the ü is the byte 0xFC, no UTF-8, so the README the .nuspec names is none.
    { name: 'docs/README.md', data: Buffer.concat([Buffer.from('# Einf'), Buffer.from([0xfc]), Buffer.from('hrung\n')]) },
    { name: `lib/net472/${id}.dll`, data: Buffer.from(`MZ ${id}`) },
  ]);
}

export async function seedNugetOutsideLimits(ctx: APIRequestContext, token: string): Promise<void> {
  const res = await patient(() =>
    ctx.put(`/api/nuget/${otherProject}/nuget-internal/v3/package`, {
      data: nupkg(),
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' },
    }),
  );
  await expectStatus(res, [200, 201, 202, 409], `nuget push ${nugetOutsideLimits.name}`);
  for (const version of nugetPackedLicence.versions) {
    const packed = await patient(() =>
      ctx.put(`/api/nuget/${otherProject}/nuget-internal/v3/package`, {
        data: packedLicence(version),
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' },
      }),
    );
    await expectStatus(packed, [200, 201, 202, 409], `nuget push ${nugetPackedLicence.name} ${version}`);
  }
}
