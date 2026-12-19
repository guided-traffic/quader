import { safeHttpUrl } from '../../features/packages/package-links';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A Composer version's facts as its page shows them (formats/composer.md R-COMPOSER-025): the server's metadata of
 * `kind: composer-package` (view.go of the format) read into the block **Package**, the dependencies as the one block of dependencies
 * grouped by composer.json's own lists with the platform packages (php, ext-…) apart, what the version provides, replaces and conflicts
 * with, and what it suggests. The archive's reference and SHA-1 are details (R-UI-283): they stand in the block with a copy action, never
 * as a title or a column.
 */

/** The block **Package** of a version. */
export interface ComposerPackage {
  /** The package's name in lower case. */
  readonly name: string;
  /** composer.json's type: library, project, metapackage, a plugin's own; "" for none. */
  readonly type: string;
  /** The constraint of require.php, the PHP the version runs on; "" for none. */
  readonly php: string;
  /** The branch of a dev version (dev-main, 2.x-dev); "" for a tagged one. */
  readonly branch: string;
  /** composer.json's time, the release date the publisher wrote; "" for none. */
  readonly released: string;
  readonly authors: readonly string[];
  /** The dist's reference: an upstream's commit, a local's the archive's SHA-1; "" where the server sent none. */
  readonly reference: string;
  /** The archive's SHA-1, which composer checks the download against. */
  readonly shasum: string;
}

/** One link of provide, replace or conflict: a package's name and its constraint. */
export interface ComposerLink {
  readonly name: string;
  readonly constraint: string;
}

/** One package a version suggests and why. */
export interface ComposerSuggest {
  readonly name: string;
  readonly reason: string;
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** Whether a version's metadata is a Composer package's. */
export function isComposerPackage(m: Record<string, unknown>): boolean {
  return m['kind'] === 'composer-package';
}

/** An author as one line: the name, the role in brackets, else the e-mail address. */
function author(a: Record<string, unknown>): string {
  const name = str(a['name']) || str(a['email']);
  const role = str(a['role']);
  return name !== '' && role !== '' ? `${name} (${role})` : name;
}

/** The block **Package** of a version's metadata; null for metadata that is no Composer package's. */
export function composerPackage(m: Record<string, unknown>): ComposerPackage | null {
  if (!isComposerPackage(m)) return null;
  const p = rec(m['package']);
  return {
    name: str(p['name']),
    type: str(p['type']),
    php: str(p['php']),
    branch: str(p['branch']),
    released: str(p['released']),
    authors: list(p['authors'])
      .map((a) => author(rec(a)))
      .filter((a) => a !== ''),
    reference: str(m['reference']),
    shasum: str(m['shasum']),
  };
}

/** composer.json's lists of dependencies, in its order: the group's label, as composer.json writes it. */
const KINDS: readonly string[] = ['require', 'require-dev'];

/**
 * The version's dependencies as the one block of dependencies (R-UI-221): a group per list of composer.json, each package by its name with
 * its constraint, linked where the repositories hold it; then the platform packages (PHP, its extensions, a library of the system) apart,
 * which no repository holds, as text with their constraints and require-dev's marked.
 */
export function composerDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isComposerPackage(m)) return [];
  const all = list(m['dependencies']).map(rec);
  const entry = (d: Record<string, unknown>, linked: boolean, mark: string | null): DependencyEntry => {
    const name = str(d['name']);
    return { alternatives: [{ name: linked ? name.toLowerCase() : '', written: name, qualifiers: str(d['constraint']) }], mark };
  };
  const groups = KINDS.flatMap((kind): DependencyGroup[] => {
    const entries = all.filter((d) => str(d['kind']) === kind && d['platform'] !== true && str(d['name']) !== '').map((d) => entry(d, true, null));
    return entries.length > 0 ? [{ label: kind, entries, text: null }] : [];
  });
  const dev = $localize`:@@pkg.composer.dev-only:require-dev`;
  const platform = all
    .filter((d) => d['platform'] === true && str(d['name']) !== '')
    .map((d) => entry(d, false, str(d['kind']) === 'require-dev' ? dev : null));
  if (platform.length > 0) groups.push({ label: $localize`:@@pkg.composer.platform:Platform`, entries: platform, text: null });
  return groups;
}

/** The links of one of provide, replace and conflict, in the server's order. */
export function composerLinks(m: Record<string, unknown>, member: 'provides' | 'replaces' | 'conflicts'): ComposerLink[] {
  if (!isComposerPackage(m)) return [];
  return list(m[member]).flatMap((l): ComposerLink[] => {
    const r = rec(l);
    const name = str(r['name']);
    return name === '' ? [] : [{ name, constraint: str(r['constraint']) }];
  });
}

/** The packages a version suggests, each with why, in the server's order. */
export function composerSuggests(m: Record<string, unknown>): ComposerSuggest[] {
  if (!isComposerPackage(m)) return [];
  return list(m['suggests']).flatMap((s): ComposerSuggest[] => {
    const r = rec(s);
    const name = str(r['name']);
    return name === '' ? [] : [{ name, reason: str(r['reason']) }];
  });
}

/** The label of a support channel of composer.json, the channel's own name for one Composer does not know. */
function channelLabel(channel: string): string {
  switch (channel) {
    case 'issues':
      return $localize`:@@pkg.composer.support.issues:Issues`;
    case 'source':
      return $localize`:@@pkg.meta.source:Source repository`;
    case 'docs':
      return $localize`:@@pkg.meta.documentation:Documentation`;
    case 'forum':
      return $localize`:@@pkg.composer.support.forum:Forum`;
    case 'wiki':
      return $localize`:@@pkg.composer.support.wiki:Wiki`;
    case 'chat':
      return $localize`:@@pkg.composer.support.chat:Chat`;
    case 'security':
      return $localize`:@@pkg.composer.support.security:Security policy`;
    case 'email':
      return $localize`:@@pkg.composer.support.email:Support e-mail`;
    default:
      return channel;
  }
}

/** The version's links (R-UI-221): the homepage and the support channels its composer.json names; one that is no web address is text. */
export function composerMetadataLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isComposerPackage(m)) return [];
  const p = rec(m['package']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, str(p['homepage'])],
    ...list(p['support']).map((s): [string, string] => {
      const r = rec(s);
      return [channelLabel(str(r['channel'])), str(r['url'])];
    }),
  ];
  return entries.flatMap(([label, url]): MetadataLink[] => (url.trim() === '' ? [] : [{ label, text: url, href: safeHttpUrl(url) }]));
}
