import { createHash } from 'node:crypto';
import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { NpmSeed, ansiblePackage, archive, expectStatus, mainProject, npmPublishBody, nugetPackage, otherProject, patient } from './seed';

/**
 * "Used by" of a version's page (R-API-086, W-30 G5): the packages that depend on a package. @acme/ui-kit is used by four packages, the
 * portal's shell (facts.ts, a dependency) and the admin console (a development dependency), whose ranges hold 1.1.0, a legacy portal whose
 * range asks for ^1.9.0 ("other version", Q-UI-1708) and an edge widget that asks for the dist-tag latest ("range not read");
 * @acme/icons by eighty widgets, more than the section lists (50), so it says how many more and leads to the package list filtered by the
 * dependency; the admin console by none. The NuGet, Debian and Ansible Galaxy pages are those of facts.ts and debdocs.ts with the dependents
 * added here: Acme.Logging.Abstractions 1.1.0 is used by Acme.Platform.Http with two ranges that hold and by Acme.Logging.Json, whose
 * range asks for 2.0.0-preview.1 on; acme-observability-agent by acme-log-forwarder under its own name and two names it provides, one at a
 * version its Suggests asks more of; acme.platform 1.2.0 by acme.network (holds), acme.edge (asks for <1.2.0) and acme.legacy, whose
 * requirement ansible-galaxy does not read (a space after the operator). A few hundred bytes each; a run again answers conflicts.
 */
export const usedByTwo = { format: 'npm', name: '@acme/ui-kit', version: '1.1.0' } as const;
export const usedByMany = { format: 'npm', name: '@acme/icons', version: '2.0.0' } as const;
export const usedByNone = { format: 'npm', name: '@acme/admin-console', version: '0.4.0' } as const;
export const widgetCount = 80;

export const usedByPackages: readonly NpmSeed[] = [
  {
    repo: 'npm-internal',
    name: usedByNone.name,
    version: usedByNone.version,
    dependencies: { '@acme/icons': '^2.0.0', react: '^19.0.0' },
    devDependencies: { '@acme/ui-kit': '^1.0.0', typescript: '~5.7.2' },
  },
  { repo: 'npm-internal', name: '@acme/legacy-portal', version: '3.0.0', dependencies: { '@acme/ui-kit': '^1.9.0' } },
  { repo: 'npm-internal', name: '@acme/edge-widget', version: '0.2.0', dependencies: { '@acme/ui-kit': 'latest' } },
  { repo: 'npm-internal', name: usedByMany.name, version: usedByMany.version },
  ...Array.from({ length: widgetCount }, (_, i) => ({
    repo: 'npm-internal',
    name: `@acme/widget-${String(i + 1).padStart(2, '0')}`,
    version: `1.${i % 4}.0`,
    dependencies: { '@acme/icons': i % 3 === 0 ? '^2.0.0' : '>=1.8.0 <3' },
  })),
];

/** A NuGet package that asks for the pre-release line of Acme.Logging.Abstractions: its range does not hold 1.1.0. */
function jsonLogging(): Buffer {
  const id = 'Acme.Logging.Json';
  const nuspec = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>${id}</id><version>2.0.0-preview.1</version><authors>Platform engineering</authors><description>JSON output of the platform's logging.</description><dependencies><group targetFramework="net9.0"><dependency id="${nugetPackage.name}" version="[2.0.0-preview.1, )" /></group></dependencies></metadata></package>`;
  return zipArchive([
    { name: `${id}.nuspec`, data: Buffer.from(nuspec) },
    { name: `lib/net9.0/${id}.dll`, data: Buffer.from(`MZ ${id}`) },
  ]);
}

/** Two collections that depend on acme.platform: one asks for a version below 1.2.0, one writes a space ansible-galaxy does not read. */
const collections = [
  { name: 'edge', version: '1.0.0', requirement: '<1.2.0' },
  { name: 'legacy', version: '0.9.0', requirement: '>= 1.0' },
] as const;

export async function seedUsedBy(ctx: APIRequestContext, edge: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const p of usedByPackages) {
    const url = `/api/npm/${mainProject}/${p.repo}/${p.name.replace('/', '%2f')}`;
    const res = await patient(() => ctx.put(url, { data: npmPublishBody(edge, mainProject, p), headers: auth }));
    await expectStatus(res, [200, 201, 409], `npm publish ${p.name}@${p.version}`);
  }
  const push = await patient(() =>
    ctx.put(`/api/nuget/${otherProject}/${nugetPackage.repo}/v3/package`, {
      data: jsonLogging(),
      headers: { ...auth, 'Content-Type': 'application/octet-stream' },
    }),
  );
  await expectStatus(push, [200, 201, 202, 409], 'nuget push Acme.Logging.Json');
  for (const c of collections) {
    const { namespace } = ansiblePackage;
    const readme: [string, Buffer] = ['README.md', Buffer.from(`# ${namespace}.${c.name}\n\nUses acme.platform.\n`)];
    const tgz = archive(namespace, c.name, c.version, [readme], [], { [`${namespace}.${ansiblePackage.name}`]: c.requirement });
    const res = await patient(() =>
      ctx.post(`/api/ansible/${otherProject}/${ansiblePackage.repo}/v3/artifacts/collections/`, {
        headers: auth,
        multipart: {
          sha256: createHash('sha256').update(tgz).digest('hex'),
          file: { name: `${namespace}-${c.name}-${c.version}.tar.gz`, mimeType: 'application/gzip', buffer: tgz },
        },
      }),
    );
    await expectStatus(res, [200, 201, 202, 409], `ansible publish ${namespace}.${c.name} ${c.version}`);
  }
}
