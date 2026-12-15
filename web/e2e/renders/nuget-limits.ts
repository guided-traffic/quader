import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { expectStatus, otherProject, patient } from './seed';

/*
 * A NuGet package whose icon and licence file are outside R-NUGET-024's limits (R-NUGET-038, Q-NUGET-194, Q-NUGET-195): a GIF icon and a
 * licence in Windows-1252, no UTF-8 text. The push keeps the verdict, so the version's page offers neither file and names the licence
 * file in Details. Some hundred bytes; a run again pushes the same bytes, which answer a conflict.
 */
export const nugetOutsideLimits = { format: 'nuget', name: 'Acme.Platform.Legacy', version: '1.0.0' } as const;

function nupkg(): Buffer {
  const { name: id, version } = nugetOutsideLimits;
  const nuspec = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>${id}</id><version>${version}</version><authors>Platform engineering</authors><description>The platform's settings readers of before .NET 6, kept for the older services.</description><icon>images/icon.gif</icon><license type="file">LICENSE.txt</license></metadata></package>`;
  // "Lizenz für den Gebrauch" in Windows-1252: the ü is the byte 0xFC, no UTF-8.
  const license = Buffer.concat([Buffer.from('Lizenz f'), Buffer.from([0xfc]), Buffer.from('r den Gebrauch innerhalb der Acme platform engineering.\n')]);
  return zipArchive([
    { name: `${id}.nuspec`, data: Buffer.from(nuspec) },
    { name: 'images/icon.gif', data: Buffer.concat([Buffer.from('GIF89a'), Buffer.alloc(32)]) },
    { name: 'LICENSE.txt', data: license },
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
}
