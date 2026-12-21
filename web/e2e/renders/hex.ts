import { createHash } from 'node:crypto';
import { APIRequestContext } from '@playwright/test';
import { expectStatus, patient, tarEntry, tarGz } from './seed';

/*
 * The Hex packages of the renders (formats/hex.md R-HEX-010, R-HEX-011). The seed puts each tarball at its path under `/files/`, which is
 * the publish of `mix hex.publish` with every check of it. A tarball is laid out as `mix hex.build` writes it: VERSION, CHECKSUM,
 * metadata.config and contents.tar.gz, the module, mix.exs and a README, about 5 KB, the same bytes on every run; the same tarball again is
 * no change.
 *
 *   acme_billing 1.0.0, 1.1.0, 1.2.0   the platform team's billing client: three releases, four requirements, one optional; 1.1.0 is
 *                                      retired with Hex's reason security and has documentation (R-HEX-013, R-HEX-014)
 *   acme_core 0.9.0, 1.0.0-rc.1        the shared helpers: a release and a pre-release
 */

/** The repositories, in the other project: the local one the seed publishes to, an empty local one, and a remote for the virtual's form. */
export const hexRepos = { local: 'hex-local', empty: 'hex-trials', remote: 'hex-pm' } as const;

/** A package as the screens open it. */
export const hexPackage = { format: 'hex', name: 'acme_billing', repo: hexRepos.local, version: '1.2.0', retired: '1.1.0' } as const;

/** The reason of the retirement as the screen holds it: Hex's reason and its message, long enough to wrap the banner at 390 px. */
const RETIREMENT = 'security: Payment references were written to the log with the customer’s IBAN; 1.2.0 has the fix.';

interface HexRelease {
  readonly name: string;
  readonly version: string;
  readonly description: string;
  /** Each "<name> <requirement>", optional ones ending in " optional". */
  readonly requirements: readonly string[];
}

const RELEASES: readonly HexRelease[] = [
  ...['1.0.0', '1.1.0', hexPackage.version].map((version) => ({
    name: hexPackage.name,
    version,
    description: 'Invoices, payment runs and the ledger export of the platform team.',
    requirements: ['acme_core ~> 0.9', 'jason ~> 1.4', 'decimal ~> 2.1', 'telemetry ~> 1.2 optional'],
  })),
  { name: 'acme_core', version: '0.9.0', description: 'Helpers every service of the platform team shares.', requirements: ['jason ~> 1.4'] },
  { name: 'acme_core', version: '1.0.0-rc.1', description: 'Helpers every service of the platform team shares.', requirements: ['jason ~> 1.4'] },
];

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
    ['README.md', Buffer.from(`# ${r.name}\n\n${r.description}\n\n## Installation\n\n    {:${r.name}, "~> ${r.version}"}\n`)],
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
