import { safeHttpUrl } from '../../features/packages/package-links';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A pub version's facts as its page shows them (formats/pub.md R-PUB-026): the server's metadata of `kind: pub-package` (view.go of the
 * format) read into **Requires** (the Dart SDK and Flutter), the pubspec's two lists as the one block of dependencies, the links of the
 * pubspec, and the CHANGELOG and the license file kept of the archive. The archive's SHA-256 is a detail with its copy action (R-UI-283).
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** A text file kept of an archive: its name, the text as kept, and whether Quader kept the start alone (Q-PUB-34). */
export interface KeptText {
  readonly file: string;
  readonly text: string;
  readonly cut: boolean;
  /** The marks a Bastion's catalogue put in the text ({@link MaskedNote}); 0 at the main installation. */
  readonly masked: number;
}

/** Whether a version's metadata is a pub package's. */
export function isPubPackage(m: Record<string, unknown>): boolean {
  return m['kind'] === 'pub-package';
}

/** What the package needs of the SDKs, as its pubspec's `environment` writes it; Flutter only where it is named. */
export function pubRequires(m: Record<string, unknown>): [string, string][] {
  if (!isPubPackage(m)) return [];
  const p = rec(m['package']);
  const entries: [string, string][] = [
    ['Dart SDK', str(p['sdk'])],
    ['Flutter', str(p['flutter'])],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The pubspec's lists of dependencies, in its order: the group's label, as the pubspec writes it. */
const LISTS: readonly string[] = ['dependencies', 'dev_dependencies'];

/**
 * The version's dependencies as the one block of dependencies (R-UI-221): a group per list of the pubspec; each dependency by its name,
 * its constraint (`any` where the pubspec names none) and where it comes from when that is not the repository the client resolves against:
 * another hosted URL, a Git repository with its reference and path, a folder, an SDK. Only a package of the default host links.
 */
export function pubDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isPubPackage(m)) return [];
  const all = list(m['dependencies']).map(rec);
  return LISTS.flatMap((label): DependencyGroup[] => {
    const entries = all
      .filter((d) => str(d['kind']) === label)
      .flatMap((d): DependencyEntry[] => {
        const written = str(d['name']);
        if (written === '') return [];
        const here = str(d['source']) === 'hosted' && str(d['hosted']) === '';
        const qualifiers = sourceOf(d).filter((q) => q !== '');
        return [{ alternatives: [{ name: here ? written : '', written, qualifiers: qualifiers.join(' · ') }], mark: null }];
      });
    return entries.length > 0 ? [{ label, entries, text: null }] : [];
  });
}

/** What follows a dependency's name: its constraint, then its source. */
function sourceOf(d: Record<string, unknown>): string[] {
  const constraint = str(d['constraint']);
  switch (str(d['source'])) {
    case 'hosted':
      return [constraint || 'any', str(d['hosted'])];
    case 'git':
      return ['Git', str(d['url']), str(d['ref']), str(d['path'])];
    case 'path':
      return [$localize`:@@pkg.pub.path:folder ${str(d['path'])}:path:`];
    case 'sdk':
      return [constraint, $localize`:@@pkg.pub.sdk:of the SDK ${str(d['sdk'])}:sdk:`];
    default:
      return [constraint];
  }
}

/** The facts of **Package details**: the SHA-256 of the archive, which a `pubspec.lock` records; the page gives a hash its copy action. */
export function pubFacts(m: Record<string, unknown>): [string, string][] {
  const sum = isPubPackage(m) ? str(m['sha256']) : '';
  return sum === '' ? [] : [[$localize`:@@pkg.pub.checksum:Checksum (SHA-256)`, sum]];
}

/** The version's links (R-UI-221) as the pubspec names them, an address once; one that is no http or https address stays text. */
export function pubLinks(m: Record<string, unknown>): MetadataLink[] {
  if (!isPubPackage(m)) return [];
  const p = rec(m['package']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, str(p['homepage']).trim()],
    [$localize`:@@pkg.meta.source:Source repository`, str(p['repository']).trim()],
    [$localize`:@@pkg.meta.documentation:Documentation`, str(p['documentation']).trim()],
    [$localize`:@@pkg.meta.bugs:Issue tracker`, str(p['issueTracker']).trim()],
  ];
  return entries
    .filter(([, url], i) => url !== '' && entries.findIndex((e) => e[1] === url) === i)
    .map(([label, url]) => ({ label, text: url, href: safeHttpUrl(url) }));
}

/** The CHANGELOG or the license file kept of the version's archive; null for a version without one. */
export function pubText(m: Record<string, unknown>, member: 'changelog' | 'license'): KeptText | null {
  const t = isPubPackage(m) ? rec(m[member]) : {};
  const text = str(t['text']);
  return text.trim() === '' ? null : { file: str(t['file']), text, cut: t['cut'] === true, masked: typeof t['masked'] === 'number' ? t['masked'] : 0 };
}
