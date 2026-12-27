import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { expectStatus, patient } from './seed';

/*
 * The Go modules of the renders (formats/go.md R-GO-006, R-GO-009, R-GO-019). The seed uploads each module zip through the repository's
 * /files/ address at its canonical path, `<module>/@v/<version>.zip`, as the screen's Upload module does: each zip a few hundred bytes,
 * its go.mod with every directive the page shows. A remote of the local repository in the other project fetches one version, whose
 * module its private paths name, so it consults no checksum database; nothing is fetched from a public proxy.
 *
 *   ledger v1.4.0     go 1.22, toolchain go1.23.4, twelve requirements (two indirect, one of this repository, so its name links), a
 *                     README, and the retraction of v1.3.0 with its rationale
 *   ledger v1.3.0     retracted by v1.4.0's go.mod (R-GO-009)
 *   ledger/v2 v2.1.0  the module's second major version, which ledger's page names (R-GO-019)
 *   money v0.9.0      the requirement ledger names in this repository
 *   legacy-auth v0.4.0  a module whose go.mod deprecates it (R-GO-009)
 */

/**
 * The repositories: the local one the seed uploads to, in the other project, and a remote of it in the main project; beside the local one
 * a remote of Go's module mirror, which fetches nothing in the profile, and the virtual over both, the local one its deploy target
 * (R-GO-015, R-GO-016).
 */
export const goRepos = { local: 'go-modules', cache: 'go-cache', mirror: 'go-proxy', virtual: 'go' } as const;

/** The module paths' common prefix: the organisation's host and group, as GONOSUMDB names it. */
export const goPrefix = 'git.example-company.com/platform';

/** The module as the screens open it. */
export const goModule = { format: 'go', name: `${goPrefix}/ledger`, repo: goRepos.local, version: 'v1.4.0', retracted: 'v1.3.0' } as const;

/** The deprecated module. */
export const goDeprecated = { format: 'go', name: `${goPrefix}/legacy-auth`, repo: goRepos.local, version: 'v0.4.0' } as const;

/** The settings of the remote: the public checksum database, and the organisation's modules kept from it (R-GO-012, R-GO-014). */
export const goRemoteSettings = { checksumDatabase: 'sum.golang.org', privatePaths: goPrefix } as const;

const REQUIRES = [
  `${goPrefix}/money v0.9.0`,
  'github.com/google/uuid v1.6.0',
  'github.com/jackc/pgx/v5 v5.7.1',
  'github.com/prometheus/client_golang v1.20.5',
  'github.com/shopspring/decimal v1.4.0',
  'go.opentelemetry.io/otel v1.32.0',
  'go.opentelemetry.io/otel/trace v1.32.0',
  'golang.org/x/sync v0.10.0',
  'golang.org/x/text v0.21.0',
  'google.golang.org/grpc v1.68.0',
];
const INDIRECT = ['github.com/jackc/pgpassfile v1.0.0', 'golang.org/x/crypto v0.31.0'];

function goMod(path: string, version: string): string {
  if (path === goModule.name && version === goModule.version) {
    return [
      `module ${path}`,
      '',
      'go 1.22',
      '',
      'toolchain go1.23.4',
      '',
      'require (',
      ...REQUIRES.map((r) => `\t${r}`),
      ')',
      '',
      'require (',
      ...INDIRECT.map((r) => `\t${r} // indirect`),
      ')',
      '',
      `retract ${goModule.retracted} // The ledger of v1.3.0 rounds every sum down to whole cents; use v1.4.0 or later.`,
      '',
    ].join('\n');
  }
  if (path === goDeprecated.name) {
    return [`// Deprecated: use ${goPrefix}/auth/v2, which signs its tokens with Ed25519.`, `module ${path}`, '', 'go 1.21', ''].join('\n');
  }
  return [`module ${path}`, '', 'go 1.22', ''].join('\n');
}

const README = [
  '# ledger',
  '',
  'The double-entry ledger of the platform team: accounts, postings and balances in exact decimal amounts, stored in PostgreSQL.',
  '',
  '## Use',
  '',
  '```go',
  `import "${goModule.name}"`,
  '',
  'book := ledger.Open(db)',
  'err := book.Post(ctx, ledger.Transfer("cash", "revenue", money.EUR(1250)))',
  '```',
  '',
  'Every posting is balanced; a transfer between two currencies needs a rate.',
  '',
].join('\n');

/** The zip `git archive --prefix=<module>@<version>/` writes of a seeded version: its go.mod, a source file and the README of ledger. */
export function moduleZip(path: string, version: string, mod = goMod(path, version)): Buffer {
  const prefix = `${path}@${version}/`;
  const base = path.split('/').filter((s) => !/^v[0-9]+$/.test(s)).at(-1) ?? 'mod';
  const pkg = base.replace(/[^a-z0-9]/g, '');
  const entries = [
    { name: `${prefix}go.mod`, data: Buffer.from(mod) },
    { name: `${prefix}${pkg}.go`, data: Buffer.from(`// Package ${pkg} is a module of the platform team.\npackage ${pkg}\n`) },
  ];
  if (path === goModule.name) entries.push({ name: `${prefix}README.md`, data: Buffer.from(README) });
  return zipArchive(entries);
}

/**
 * Uploads the modules, then fetches ledger's newest version through the remote. A version stored already answers 409, which is kept: a
 * module version is published once.
 */
export async function seedGo(ctx: APIRequestContext, project: string, cacheProject: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const [path, version] of [
    [`${goPrefix}/money`, 'v0.9.0'],
    [goModule.name, goModule.retracted],
    [goModule.name, goModule.version],
    [`${goModule.name}/v2`, 'v2.1.0'],
    [goDeprecated.name, goDeprecated.version],
  ] as const) {
    const res = await patient(() =>
      ctx.put(`/files/${project}/${goRepos.local}/${path}/@v/${version}.zip`, {
        data: moduleZip(path, version),
        headers: { ...auth, 'Content-Type': 'application/zip' },
      }),
    );
    await expectStatus(res, [200, 201, 409], `upload ${path}@${version}`);
  }
  // The .mod before the zip, as the go command asks for them: a cached zip alone is copied nowhere.
  for (const file of ['mod', 'zip']) {
    const path = `/api/go/${cacheProject}/${goRepos.cache}/${goModule.name}/@v/${goModule.version}.${file}`;
    await expectStatus(await patient(() => ctx.get(path, { headers: auth })), [200], `${goModule.name}@${goModule.version}'s ${file} through the remote`);
  }
}
