import { safeHttpUrl } from '../../features/packages/package-links';
import { HashFact } from '../../shared/ui/hash-details';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A Hex release's facts as its page shows them (formats/hex.md R-HEX-023, R-HEX-024): the server's metadata of `kind: hex-package`
 * (view.go of the format) read into **Requires** (Elixir's requirement when the release declares one), **Package details** (the build
 * tools and the OTP application where it is not the package's name), the links the publisher wrote, and the requirements in the
 * tarball's order, an optional one marked. The inner checksum stands beside the tarball's SHA-256, which is the outer checksum, behind
 * the file's checksums button (R-UI-283): never a title or a column.
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** Whether a version's metadata is a Hex release's. */
export function isHexPackage(m: Record<string, unknown>): boolean {
  return m['kind'] === 'hex-package';
}

/** **Requires**: the Elixir requirement of `mix.exs` (`~> 1.18`); none for a release that declares none, as an Erlang package. */
export function hexRequires(m: Record<string, unknown>): [string, string][] {
  if (!isHexPackage(m)) return [];
  const elixir = str(rec(m['package'])['elixir']);
  return elixir === '' ? [] : [['Elixir', elixir]];
}

/** **Package details**: the build tools the release names (`mix`, `rebar3`) and its OTP application where it differs from its name. */
export function hexFacts(m: Record<string, unknown>): [string, string][] {
  if (!isHexPackage(m)) return [];
  const p = rec(m['package']);
  const tools = list(p['buildTools']).map(str).filter((t) => t !== '');
  const app = str(p['app']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.hex.build-tools:Build tools`, tools.join(', ')],
    [$localize`:@@pkg.hex.application:Application`, app !== str(p['name']) ? app : ''],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The release's links as `mix.exs` names them (`Source`, `Changelog`): an address that is no http or https one is shown, not linked. */
export function hexLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isHexPackage(m)) return [];
  return list(rec(m['package'])['links'])
    .map(rec)
    .map((l): MetadataLink => ({ label: str(l['name']), text: str(l['url']), href: safeHttpUrl(str(l['url'])) }))
    .filter((l) => l.label !== '' && l.text !== '');
}

/**
 * The release's requirements as the one block of dependencies (R-UI-221): one list in the tarball's order, each package by its name
 * with its requirement, linked where a repository that holds the version holds it; an optional one marked, and the OTP application
 * named where it differs from the package (`app`).
 */
export function hexDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isHexPackage(m)) return [];
  const optional = $localize`:@@pkg.hex.optional:optional`;
  const entries = list(m['dependencies'])
    .map(rec)
    .flatMap((d): DependencyEntry[] => {
      const name = str(d['name']);
      if (name === '') return [];
      const app = str(d['app']);
      const qualifiers = app === '' ? str(d['requirement']) : `${str(d['requirement'])} · ${$localize`:@@pkg.hex.as-app:as ${app}:app:`}`;
      return [{ alternatives: [{ name, written: name, qualifiers }], mark: d['optional'] === true ? optional : null }];
    });
  return entries.length > 0 ? [{ label: null, entries, text: null }] : [];
}

/** The path of a release's documentation tarball, `docs/<name>-<version>.tar.gz` (formats/hex.md R-HEX-013); null where none is stored. */
export function hexDocsPath(m: Record<string, unknown>): string | null {
  if (!isHexPackage(m) || m['documentation'] !== true) return null;
  const p = rec(m['package']);
  return `docs/${str(p['name'])}-${str(p['version'])}.tar.gz`;
}

/**
 * The inner checksum beside the tarball's SHA-256, which is Hex's outer checksum (R-HEX-005, R-UI-283): the SHA-256 of the tarball's
 * contents that `mix.lock` and `rebar.lock` hold beside the outer one; none for another file.
 */
export function hexFileHashes(m: Record<string, unknown>, path: string): HashFact[] {
  if (!isHexPackage(m) || !path.startsWith('tarballs/')) return [];
  const inner = str(m['innerChecksum']);
  return inner === ''
    ? []
    : [{ label: $localize`:@@hash.hex-inner:Inner checksum`, value: inner, copyLabel: $localize`:@@hash.copy-hex-inner:Copy the inner checksum` }];
}
