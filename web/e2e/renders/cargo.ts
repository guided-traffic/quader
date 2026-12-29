import { gzipSync } from 'node:zlib';
import { APIRequestContext } from '@playwright/test';
import { expectStatus, patient, tarEntry } from './seed';

/*
 * The crates of the renders (formats/cargo.md R-CARGO-010, R-CARGO-012, R-CARGO-023). The seed publishes each version with one PUT of
 * `api/v1/crates/new`, as `cargo publish` frames it: a 32-bit little-endian length, the JSON, a 32-bit little-endian length, the .crate.
 * Each .crate is a stored (not compressed) tar of its Cargo.toml and src/lib.rs, a few kilobytes at most, so its bytes and its checksum
 * are the same on every machine. A version stored already answers 200 with the warning of a repeat, which is kept.
 *
 *   acme-ledger 1.4.0  a README, every fact of the block Crate, twelve dependencies of Cargo's three tables (one of this repository, so
 *                      its name links; a renamed one, one for a target, two optional, one of another registry), five features and the build
 *                      script a crate with `links` has
 *   acme-ledger 1.3.0  yanked (R-CARGO-012)
 *   ledger-core 0.9.0  the dependency acme-ledger names in this repository
 *   ledger-derive 0.4.0  a procedural macro, whose page says that it runs in the compiler (R-UI-221)
 */

/**
 * The repositories, in the other project: the local one the seed publishes to, a remote of crates.io, which fetches nothing in the profile,
 * and the virtual over both, the local one its deploy target (R-CARGO-020); the local and the remote read at Public, the virtual at
 * Internal.
 */
export const cargoRepos = { local: 'crates-local', remote: 'crates-io', virtual: 'crates' } as const;

/** The crate as the screens open it: the package's key is the canonical name (R-CARGO-004). */
export const cargoCrate = { format: 'cargo', name: 'acme_ledger', crate: 'acme-ledger', repo: cargoRepos.local, version: '1.4.0', yanked: '1.3.0' } as const;
/** The procedural macro, whose version says what it runs (R-UI-221). */
export const cargoMacro = { format: 'cargo', name: 'ledger_derive', crate: 'ledger-derive', repo: cargoRepos.local, version: '0.4.0' } as const;

const CRATES_IO = 'https://github.com/rust-lang/crates.io-index';
/** The repository as a publisher's configuration may name it, at a proxy's address that Quader does not know (Q-CARGO-5751). */
const OWN_REGISTRY = 'sparse+https://crates.example-company.com/';
const OTHER_REGISTRY = 'sparse+https://crates.example-company.com/api/cargo/platform/shared/';

interface Dep {
  readonly name: string;
  readonly req: string;
  readonly kind?: 'normal' | 'build' | 'dev';
  readonly registry?: string;
  readonly rename?: string;
  readonly target?: string;
  readonly optional?: boolean;
  readonly features?: readonly string[];
}

interface CrateSpec {
  readonly name: string;
  readonly version: string;
  readonly description: string;
  readonly readme?: string;
  readonly deps?: readonly Dep[];
  readonly features?: Readonly<Record<string, readonly string[]>>;
  readonly full?: boolean;
  readonly procMacro?: boolean;
}

const LEDGER_DEPS: readonly Dep[] = [
  { name: 'ledger-core', req: '^0.9' },
  { name: 'serde', req: '^1.0.215', registry: CRATES_IO, features: ['derive'] },
  { name: 'rust_decimal', req: '^1.36', registry: CRATES_IO },
  { name: 'chrono', req: '^0.4.39', registry: CRATES_IO },
  { name: 'thiserror', req: '^2.0', registry: CRATES_IO },
  { name: 'tokio', req: '^1.42', registry: CRATES_IO, optional: true },
  { name: 'tokio-postgres', req: '^0.7.12', registry: CRATES_IO, rename: 'pg', optional: true },
  { name: 'windows-sys', req: '^0.59', registry: CRATES_IO, target: 'cfg(windows)' },
  { name: 'acme-audit-log', req: '^2.3', registry: OTHER_REGISTRY },
  { name: 'pkg-config', req: '^0.3.31', kind: 'build', registry: CRATES_IO },
  { name: 'proptest', req: '^1.5', kind: 'dev', registry: CRATES_IO },
  { name: 'tokio', req: '^1.42', kind: 'dev', registry: CRATES_IO, features: ['macros', 'rt'] },
];

const LEDGER_FEATURES: Readonly<Record<string, readonly string[]>> = {
  default: ['std'],
  std: [],
  async: ['dep:tokio'],
  postgres: ['async', 'dep:pg'],
  serde: ['rust_decimal/serde', 'chrono/serde'],
};

const README = [
  '# acme-ledger',
  '',
  'The double-entry ledger of the platform team: accounts, postings and balances in exact decimal amounts, stored in PostgreSQL.',
  '',
  '## Use',
  '',
  '```rust',
  'use acme_ledger::{Book, Transfer};',
  '',
  'let book = Book::open(&db)?;',
  'book.post(Transfer::new("cash", "revenue", dec!(12.50)))?;',
  '```',
  '',
  'Every posting is balanced; a transfer between two currencies needs a rate. The feature `postgres` stores the book through',
  '`tokio-postgres`.',
  '',
].join('\n');

const CRATES: readonly CrateSpec[] = [
  { name: 'ledger-core', version: '0.9.0', description: 'Accounts, postings and exact decimal amounts.' },
  { name: cargoMacro.crate, version: cargoMacro.version, description: 'Derives the ledger entry of a struct.', procMacro: true },
  { name: cargoCrate.crate, version: cargoCrate.yanked, description: 'The double-entry ledger of the platform team.', features: { default: [] } },
  { name: cargoCrate.crate, version: cargoCrate.version, description: 'The double-entry ledger of the platform team.', readme: README, deps: LEDGER_DEPS, features: LEDGER_FEATURES, full: true },
];

/** The table of one dependency as `cargo package` writes it: crates.io by no registry, this repository by an address of its own. */
function dependency(d: Dep): string[] {
  const table = `${d.kind && d.kind !== 'normal' ? `${d.kind}-` : ''}dependencies`;
  const lines = ['', `[${d.target ? `target.'${d.target}'.` : ''}${table}.${d.rename ?? d.name}]`, `version = "${d.req.replace('^', '')}"`];
  if (d.registry !== CRATES_IO) lines.push(`registry-index = "${d.registry ?? OWN_REGISTRY}"`);
  if (d.features) lines.push(`features = ${JSON.stringify(d.features)}`);
  if (d.rename) lines.push(`package = "${d.name}"`);
  if (d.optional) lines.push('optional = true');
  return lines;
}

/**
 * The Cargo.toml `cargo package` writes of a version, with the facts the block Crate shows of acme-ledger and the dependencies and
 * features of the publish, which Quader compares (Q-CARGO-5750).
 */
function manifest(c: CrateSpec): string {
  const lines = ['[package]', `name = "${c.name}"`, `version = "${c.version}"`, 'edition = "2021"', `build = ${c.full ? '"build.rs"' : 'false'}`];
  if (c.full) lines.push('rust-version = "1.74"', 'links = "pq"');
  if (c.features) {
    lines.push('', '[features]', ...Object.entries(c.features).map(([name, enables]) => `${name} = ${JSON.stringify(enables)}`));
  }
  if (c.procMacro) lines.push('', '[lib]', 'path = "src/lib.rs"', 'proc-macro = true');
  lines.push(...(c.deps ?? []).flatMap(dependency));
  return lines.join('\n') + '\n';
}

/** The .crate of a version: `<name>-<version>/Cargo.toml`, `src/lib.rs` and the build script of one that has it, a stored tar.gz. */
function crateFile(c: CrateSpec): Buffer {
  const root = `${c.name}-${c.version}/`;
  const entries = [
    tarEntry(`${root}Cargo.toml`, Buffer.from(manifest(c))),
    tarEntry(`${root}src/lib.rs`, Buffer.from(`//! ${c.description}\n`)),
    ...(c.full ? [tarEntry(`${root}build.rs`, Buffer.from('fn main() {\n    println!("cargo:rustc-link-lib=pq");\n}\n'))] : []),
  ];
  return gzipSync(Buffer.concat([...entries, Buffer.alloc(1024)]), { level: 0 });
}

/** The publish's JSON as Cargo writes it (NewCrate of crates/crates-io/lib.rs). */
function publishJSON(c: CrateSpec): Buffer {
  const full = c.full === true;
  return Buffer.from(
    JSON.stringify({
      name: c.name,
      vers: c.version,
      deps: (c.deps ?? []).map((d) => ({
        optional: d.optional === true,
        default_features: true,
        name: d.name,
        features: d.features ?? [],
        version_req: d.req,
        target: d.target ?? null,
        kind: d.kind ?? 'normal',
        registry: d.registry ?? null,
        ...(d.rename ? { explicit_name_in_toml: d.rename } : {}),
      })),
      features: c.features ?? {},
      authors: full ? ['Platform Team <platform@example-company.com>', 'Ada Lovelace <ada@example-company.com>'] : [],
      description: c.description,
      documentation: full ? 'https://docs.example-company.com/acme-ledger/' : null,
      homepage: full ? 'https://git.example-company.com/platform/acme-ledger' : null,
      readme: c.readme ?? null,
      readme_file: c.readme ? 'README.md' : null,
      keywords: full ? ['ledger', 'accounting', 'decimal'] : [],
      categories: full ? ['finance', 'database'] : [],
      license: 'MIT OR Apache-2.0',
      license_file: null,
      repository: full ? 'https://git.example-company.com/platform/acme-ledger.git' : null,
      badges: {},
      links: full ? 'pq' : null,
      rust_version: full ? '1.74' : null,
    }),
  );
}

function frame(json: Buffer, crate: Buffer): Buffer {
  const len = (n: number): Buffer => {
    const b = Buffer.alloc(4);
    b.writeUInt32LE(n);
    return b;
  };
  return Buffer.concat([len(json.length), json, len(crate.length), crate]);
}

/** Publishes the crates, then yanks acme-ledger 1.3.0; a second run's publish is a repeat and its yank changes nothing. */
export async function seedCargo(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const base = `/api/cargo/${project}/${cargoRepos.local}/api/v1/crates`;
  for (const c of CRATES) {
    const res = await patient(() => ctx.put(`${base}/new`, { data: frame(publishJSON(c), crateFile(c)), headers: { ...auth, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200], `publish ${c.name}@${c.version}`);
  }
  const yank = await patient(() => ctx.delete(`${base}/${cargoCrate.crate}/${cargoCrate.yanked}/yank`, { headers: auth }));
  await expectStatus(yank, [200], `yank ${cargoCrate.crate}@${cargoCrate.yanked}`);
}
