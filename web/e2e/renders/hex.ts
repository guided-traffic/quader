import { createHash } from 'node:crypto';
import { APIRequestContext } from '@playwright/test';
import { edge } from './paths';
import { Api, cachedSources, expectStatus, patient, tarEntry, tarGz } from './seed';

/*
 * The Hex packages of the renders (formats/hex.md R-HEX-010, R-HEX-011). The seed puts each tarball at its path under `/files/`, which is
 * the publish of `mix hex.publish` with every check of it. A tarball is laid out as `mix hex.build` writes it: VERSION, CHECKSUM,
 * metadata.config and contents.tar.gz, the module, mix.exs and a README, about 5 KB, the same bytes on every run; the same tarball again is
 * no change.
 *
 *   acme_billing 1.0.0, 1.1.0, 1.2.0   the platform team's billing client: three releases, four requirements, one optional; 1.1.0 is
 *                                      retired with Hex's reason security and has documentation (R-HEX-013, R-HEX-014); 1.2.0 has
 *                                      twelve requirements, four optional, and a README of several sections (R-HEX-023)
 *   acme_core 0.9.0, 1.0.0-rc.1        the shared helpers: a release and a pre-release
 *
 *   acme_ledger 1.4.0                  the release the remote hex-cache holds alone, retired upstream (seedHexCache)
 *
 * hex-all is the virtual over hex-local and the remote of hex.pm, hex-local its deployment target.
 */

/**
 * The repositories, in the other project: the local one the seed publishes to, an empty local one, the remote of hex.pm the creation
 * form's walk names and the virtual over it and the local one; in the main project the remote that holds acme_ledger.
 */
export const hexRepos = { local: 'hex-local', empty: 'hex-trials', remote: 'hex-pm', cache: 'hex-cache', virtual: 'hex-all' } as const;

/** A package as the screens open it. */
export const hexPackage = { format: 'hex', name: 'acme_billing', repo: hexRepos.local, version: '1.2.0', retired: '1.1.0' } as const;

/** The release hex-cache holds alone, retired upstream (R-HEX-016, R-HEX-023). */
export const hexCached = { format: 'hex', name: 'acme_ledger', version: '1.4.0' } as const;
const CACHED_RETIREMENT = 'deprecated: The ledger export moved into acme_billing 1.2.0.';

/** The reason of the retirement as the screen holds it: Hex's reason and its message, long enough to wrap the banner at 390 px. */
const RETIREMENT = 'security: Payment references were written to the log with the customer’s IBAN; 1.2.0 has the fix.';

interface HexRelease {
  readonly name: string;
  readonly version: string;
  readonly description: string;
  /** Each "<name> <requirement>", optional ones ending in " optional". */
  readonly requirements: readonly string[];
  /** The README of contents.tar.gz; absent writes a short one. */
  readonly readme?: string;
}

const BILLING_DESCRIPTION = 'Invoices, payment runs and the ledger export of the platform team.';
const BILLING_REQUIREMENTS = ['acme_core ~> 0.9', 'jason ~> 1.4', 'decimal ~> 2.1', 'telemetry ~> 1.2 optional'];

/** The README of the release with twelve requirements: sections, a list and code, as a package's README on hex.pm has them. */
const BILLING_README = [
  '# acme_billing',
  '',
  `${BILLING_DESCRIPTION} It creates invoices from the usage records of every service, collects them in payment runs and writes the`,
  'ledger export the finance team imports at the end of each month.',
  '',
  '## Installation',
  '',
  'Add `acme_billing` to the dependencies in `mix.exs`:',
  '',
  '```elixir',
  'def deps do',
  `  [{:acme_billing, "~> ${hexPackage.version}"}]`,
  'end',
  '```',
  '',
  '## Configuration',
  '',
  '- `:ledger_path`: where the monthly export is written.',
  '- `:currency`: the currency of new invoices, `:eur` unless set.',
  '- `:telemetry`: emits an event for every payment run when `telemetry` is present.',
  '',
  '## Changes in 1.2.0',
  '',
  'Payment references no longer reach the log. 1.1.0 is retired for that reason; upgrade from it.',
  '',
].join('\n');

const RELEASES: readonly HexRelease[] = [
  ...['1.0.0', hexPackage.retired].map((version) => ({ name: hexPackage.name, version, description: BILLING_DESCRIPTION, requirements: BILLING_REQUIREMENTS })),
  {
    name: hexPackage.name,
    version: hexPackage.version,
    description: BILLING_DESCRIPTION,
    requirements: [
      ...BILLING_REQUIREMENTS,
      'plug ~> 1.16',
      'finch ~> 0.19',
      'nimble_options ~> 1.1',
      'money ~> 1.12',
      'timex ~> 3.7',
      'ecto ~> 3.12 optional',
      'postgrex ~> 0.19 optional',
      'opentelemetry_api ~> 1.4 optional',
    ],
    readme: BILLING_README,
  },
  { name: 'acme_core', version: '0.9.0', description: 'Helpers every service of the platform team shares.', requirements: ['jason ~> 1.4'] },
  { name: 'acme_core', version: '1.0.0-rc.1', description: 'Helpers every service of the platform team shares.', requirements: ['jason ~> 1.4'] },
];

/** The release the walk of Upload package chooses, one the seed does not publish. */
export const hexUpload = { name: hexPackage.name, version: '1.3.0' } as const;

/** The tarball of that release, as `mix hex.build` writes it. */
export function hexUploadBytes(): Buffer {
  return hexTarball({ ...hexUpload, description: BILLING_DESCRIPTION, requirements: BILLING_REQUIREMENTS });
}

/** An Erlang binary as metadata.config writes it. */
const bin = (s: string): string => `<<"${s}">>`;

/** metadata.config as `mix hex.build` writes it, one term per line. */
function metadata(r: HexRelease): string {
  const reqs = r.requirements.map((line) => {
    const f = line.split(' ');
    const optional = f[f.length - 1] === 'optional';
    const parts = optional ? f.slice(0, -1) : f;
    const name = parts[0] ?? '';
    return `[{${bin('app')},${bin(name)}},{${bin('name')},${bin(name)}},{${bin('optional')},${optional}},{${bin('repository')},${bin('hexpm')}},{${bin('requirement')},${bin(parts.slice(1).join(' '))}}]`;
  });
  return [
    `{${bin('app')},${bin(r.name)}}.`,
    `{${bin('build_tools')},[${bin('mix')}]}.`,
    `{${bin('description')},${bin(r.description)}}.`,
    `{${bin('elixir')},${bin('~> 1.18')}}.`,
    `{${bin('files')},[${bin('lib')},${bin(`lib/${r.name}.ex`)},${bin('mix.exs')},${bin('README.md')}]}.`,
    `{${bin('licenses')},[${bin('Apache-2.0')}]}.`,
    `{${bin('links')},[{${bin('Source')},${bin(`https://git.example-company.com/platform/${r.name}`)}}]}.`,
    `{${bin('name')},${bin(r.name)}}.`,
    `{${bin('requirements')},[${reqs.join(',')}]}.`,
    `{${bin('version')},${bin(r.version)}}.`,
    '',
  ].join('\n');
}

/** The module name of a package name: acme_billing is AcmeBilling. */
const moduleOf = (name: string): string => name.split('_').map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join('');

/** A release's tarball: the four members in hex_core's order, CHECKSUM the upper-case SHA-256 of the other three. */
export function hexTarball(r: HexRelease): Buffer {
  const mod = moduleOf(r.name);
  const contents = tarGz([
    [`lib/${r.name}.ex`, Buffer.from(`defmodule ${mod} do\n  @moduledoc "${r.description}"\nend\n`)],
    ['mix.exs', Buffer.from(`defmodule ${mod}.MixProject do\n  use Mix.Project\nend\n`)],
    ['README.md', Buffer.from(r.readme ?? `# ${r.name}\n\n${r.description}\n\n## Installation\n\n    {:${r.name}, "~> ${r.version}"}\n`)],
  ]);
  const version = Buffer.from('3');
  const meta = Buffer.from(metadata(r));
  const checksum = Buffer.from(createHash('sha256').update(Buffer.concat([version, meta, contents])).digest('hex').toUpperCase());
  return Buffer.concat([
    tarEntry('VERSION', version),
    tarEntry('CHECKSUM', checksum),
    tarEntry('metadata.config', meta),
    tarEntry('contents.tar.gz', contents),
    Buffer.alloc(1024),
  ]);
}

/**
 * Publishes each release by its path under /files/, whose same bytes a second run answers 200, then retires acme_billing 1.1.0 and
 * publishes its documentation as `mix hex.publish docs` does; a second run changes nothing.
 */
export async function seedHex(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  for (const r of RELEASES) {
    const path = `/files/${project}/${hexRepos.local}/tarballs/${r.name}-${r.version}.tar`;
    const res = await patient(() => ctx.put(path, { data: hexTarball(r), headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200, 201], `publish ${r.name} ${r.version}`);
  }
  const headers = { Authorization: `Bearer ${token}` };
  const release = `${hexPackage.name} ${hexPackage.retired}`;
  const yank = `/api/v1/projects/${project}/repositories/${hexRepos.local}/packages/${hexPackage.name}/yank`;
  const retirement = { version: hexPackage.retired, reason: RETIREMENT };
  await expectStatus(await patient(() => ctx.put(yank, { data: retirement, headers })), [200], `retire ${release}`);
  const docs = `/api/hex/${project}/${hexRepos.local}/api/packages/${hexPackage.name}/releases/${hexPackage.retired}/docs`;
  const pages = tarGz([['index.html', Buffer.from('<!doctype html><title>acme_billing</title><h1>acme_billing</h1>')]]);
  const published = await patient(() => ctx.post(docs, { data: pages, headers: { ...headers, 'Content-Type': 'application/octet-stream' } }));
  await expectStatus(published, [201], `publish the documentation of ${release}`);
}

/**
 * The remote hex-cache in the main project and the one release it holds alone (R-HEX-016, R-HEX-017): acme_ledger 1.4.0 is published to
 * a public local of the other project and retired there; the remote, created with that local's public key as its upstream's, fetches the
 * package's document and the tarball as Mix does. The source is deleted after the seed (cached.ts removeCachedSources), so that the
 * release's page is the remote's alone. A run again creates the source with a new key, which the remote is set to before it reads.
 */
export async function seedHexCache(admin: Api, ctx: APIRequestContext, source: string, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const from = `${source}/${cachedSources.hex}`;
  const release: HexRelease = { name: hexCached.name, version: hexCached.version, description: 'The monthly ledger export of the platform team.', requirements: ['jason ~> 1.4'] };
  const put = await patient(() =>
    ctx.put(`/files/${from}/tarballs/${release.name}-${release.version}.tar`, { data: hexTarball(release), headers: { ...auth, 'Content-Type': 'application/octet-stream' } }),
  );
  await expectStatus(put, [200, 201], `publish ${release.name} ${release.version} to ${from}`);
  const yank = `/api/v1/projects/${source}/repositories/${cachedSources.hex}/packages/${release.name}/yank`;
  await expectStatus(await patient(() => ctx.put(yank, { data: { version: release.version, reason: CACHED_RETIREMENT }, headers: auth })), [200], `retire ${release.name}`);
  const key = await patient(() => ctx.get(`/api/hex/${from}/public_key`, { headers: auth }));
  await expectStatus(key, [200], `the public key of ${from}`);
  const settings = { upstreamPublicKey: await key.text() };
  const repos = `/api/v1/projects/${project}/repositories`;
  const remote = { key: hexRepos.cache, class: 'remote', format: 'hex', description: 'The releases of the platform team, cached.', remote: { url: `${edge}/api/hex/${from}/` }, hex: settings };
  const created = await admin.post(repos, remote);
  await expectStatus(created, [201, 409], `create ${project}/${hexRepos.cache}`);
  if (created.status() === 409) {
    const set = await admin.patch(`${repos}/${hexRepos.cache}`, { remote: remote.remote, hex: settings }, { 'If-Match': '*' });
    await expectStatus(set, [200], `the upstream key of ${project}/${hexRepos.cache}`);
  }
  const through = `/api/hex/${project}/${hexRepos.cache}`;
  for (const path of [`packages/${release.name}`, `tarballs/${release.name}-${release.version}.tar`]) {
    const res = await patient(() => ctx.get(`${through}/${path}`, { headers: auth }));
    await expectStatus(res, [200], `${path} through ${hexRepos.cache}`);
  }
}
