import { PackageVersion } from '../../api/packages-api';
import { safeHttpUrl } from '../../features/packages/package-links';
import { DependencyEntry, DependencyGroup, MetadataLink, runNames } from './version-metadata';

/*
 * A crate version's facts as its page shows them (formats/cargo.md R-CARGO-023): the server's metadata of `kind: cargo-crate` (view.go of
 * the format) read into the block **Crate**, the line's dependencies as the one block of dependencies grouped by Cargo's own tables, the
 * features with what each enables, and the `.crate`'s checksum, a detail (R-UI-283): it stands in the block with a copy action, never as
 * a title or a column.
 */

/** The block **Crate** of a version. */
export interface CargoCrate {
  /** The crate's name as its publish spelled it. */
  readonly name: string;
  readonly rustVersion: string;
  /** The native library the crate links (`links` of its Cargo.toml), "" for none. */
  readonly links: string;
  readonly licenseFile: string;
  readonly authors: readonly string[];
  readonly categories: readonly string[];
  /** The files of its build script, none for a crate without one, and whether it is a procedural macro (`runs`, R-UI-221). */
  readonly buildScripts: readonly string[];
  readonly procMacro: boolean;
  /** The SHA-256 of the `.crate` its index line names, "" where the server sent none. */
  readonly checksum: string;
}

/** One feature of a version and what it enables, as text: features and dependencies by name, "" for nothing. */
export interface CargoFeature {
  readonly name: string;
  readonly enables: string;
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const strs = (v: unknown): string[] => list(v).filter((s): s is string => typeof s === 'string' && s !== '');

/** Whether a version's metadata is a crate's. */
export function isCrate(m: Record<string, unknown>): boolean {
  return m['kind'] === 'cargo-crate';
}

/** The block **Crate** of a version's metadata and what it runs; null for metadata that is no crate's. */
export function cargoCrate(m: Record<string, unknown>, runs?: PackageVersion['runs']): CargoCrate | null {
  if (!isCrate(m)) return null;
  const c = rec(m['crate']);
  return {
    name: str(c['name']),
    rustVersion: str(c['rustVersion']),
    links: str(c['links']),
    licenseFile: str(c['licenseFile']),
    authors: strs(c['authors']),
    categories: strs(c['categories']),
    buildScripts: runNames(runs, 'build-script'),
    procMacro: (runs ?? []).some((r) => r.kind === 'proc-macro'),
    checksum: str(m['checksum']),
  };
}

/** A crate's canonical name (formats/cargo.md R-CARGO-004): lower case, every `-` read as `_`; the key its package has. */
export function crateKey(name: string): string {
  return name.toLowerCase().replace(/-/g, '_');
}

/** Cargo's tables of the kinds of a dependency, in Cargo's order: the group's label, as `Cargo.toml` writes it. */
const KINDS: readonly (readonly [string, string])[] = [
  ['normal', 'dependencies'],
  ['build', 'build-dependencies'],
  ['dev', 'dev-dependencies'],
];

/** crates.io's index, as a line's `registry` names it: its git URL, which Cargo sends, or its sparse one. */
const CRATES_IO = new Set(['https://github.com/rust-lang/crates.io-index', 'sparse+https://index.crates.io/']);

/**
 * The line's dependencies as the one block of dependencies (R-UI-221): a group per kind in Cargo's order, each named by its table of
 * `Cargo.toml`; each dependency by the name the crate's code uses, its requirement, the package of a renamed one, its target and another
 * registry's address, an optional one marked. The name links by the crate's canonical name where the repositories hold it; a dependency of
 * another registry than crates.io's index or this one stays text.
 */
export function cargoDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isCrate(m)) return [];
  const optional = $localize`:@@pkg.cargo.optional:optional`;
  const all = list(m['dependencies']).map(rec);
  return KINDS.flatMap(([kind, label]): DependencyGroup[] => {
    const entries = all
      .filter((d) => (str(d['kind']) || 'normal') === kind)
      .flatMap((d): DependencyEntry[] => {
        const name = str(d['name']);
        if (name === '') return [];
        const pkg = str(d['package']);
        const registry = str(d['registry']);
        const elsewhere = registry !== '' && !CRATES_IO.has(registry);
        const qualifiers = [
          str(d['req']),
          pkg !== '' && pkg !== name ? $localize`:@@pkg.cargo.package:package ${pkg}:package:` : '',
          str(d['target']),
          registry === '' ? '' : elsewhere ? registry : 'crates.io',
        ].filter((q) => q !== '');
        return [
          {
            alternatives: [{ name: elsewhere ? '' : crateKey(pkg || name), written: name, qualifiers: qualifiers.join(' · ') }],
            mark: d['optional'] === true ? optional : null,
          },
        ];
      });
    return entries.length > 0 ? [{ label, entries, text: null }] : [];
  });
}

/** The features of a version, each with what it enables, in the server's order (by name). */
export function cargoFeatures(m: Record<string, unknown>): CargoFeature[] {
  if (!isCrate(m)) return [];
  return list(m['features']).flatMap((f): CargoFeature[] => {
    const r = rec(f);
    const name = str(r['name']);
    return name === '' ? [] : [{ name, enables: strs(r['enables']).join(', ') }];
  });
}

/** The version's links (R-UI-221): the homepage, the documentation and the source repository its publish names. */
export function cargoLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isCrate(m)) return [];
  const c = rec(m['crate']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, str(c['homepage'])],
    [$localize`:@@pkg.meta.documentation:Documentation`, str(c['documentation'])],
    [$localize`:@@pkg.meta.source:Source repository`, str(c['repository'])],
  ];
  return entries.flatMap(([label, url]): MetadataLink[] => (url.trim() === '' ? [] : [{ label, text: url, href: safeHttpUrl(url) }]));
}
