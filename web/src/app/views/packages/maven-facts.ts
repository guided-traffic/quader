import { PackageFile } from '../../api/packages-api';
import { formatTime } from '../../shared/time-format';
import { safeHttpUrl } from '../../features/packages/package-links';
import { DependencyEntry, DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A Maven version's facts as its page shows them (formats/maven.md R-MVN-021, Q-MVN-46): the server's metadata of `kind: maven-artifact`
 * (view.go of the format) read into the section **Package details**, the version's links, the dependencies grouped by scope, the files by
 * what they are and the earlier builds of a snapshot version. A file is named by its coordinates' name (`http-client-4.3-SNAPSHOT.jar`,
 * the name Maven resolves a snapshot by), a build by its number and time: a build's stamp and a file's checksum are details (R-UI-283).
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** Whether the metadata is a Maven version's details. */
export function isMavenArtifact(m: Record<string, unknown>): boolean {
  return m['kind'] === 'maven-artifact';
}

/** A build's stamp `<yyyyMMdd.HHmmss>-<n>` read: its number and its time in UTC; null for no stamp. */
export function buildOf(stamp: string): { readonly number: number; readonly at: string } | null {
  const m = /^(\d{4})(\d{2})(\d{2})\.(\d{2})(\d{2})(\d{2})-(\d+)$/.exec(stamp);
  return m ? { number: Number(m[7]), at: `${m[1]}-${m[2]}-${m[3]}T${m[4]}:${m[5]}:${m[6]}Z` } : null;
}

/** The version a POM names to pin one build of a snapshot version: `4.3-20261213.101500-7` of `4.3-SNAPSHOT`. */
export function pinnedVersion(version: string, stamp: string): string {
  return version.replace(/-SNAPSHOT$/, '') + '-' + stamp;
}

/** Where the POM says the artifact moved (`distributionManagement/relocation`, formats/maven.md Q-MVN-13650). */
export interface MavenRelocation {
  /** The package's name `groupId:artifactId` the relocation leads to; null where it is the artifact's own, a move of the version alone. */
  readonly name: string | null;
  /** `groupId:artifactId:version`, '' where the relocation carries a message alone. */
  readonly coordinates: string;
  /** The publisher's message, '' for none. */
  readonly message: string;
}

/** The relocation of the version `name` at `version`: a part the POM leaves out is the artifact's own; null where nothing moved. */
export function mavenRelocation(m: Record<string, unknown>, name: string, version: string): MavenRelocation | null {
  if (!isMavenArtifact(m)) return null;
  const r = rec(rec(m['pom'])['relocation']);
  const message = str(r['message']);
  if (coordinates(r) === '') return message === '' ? null : { name: null, coordinates: '', message };
  const [group = '', artifact = ''] = name.split(':');
  const target = `${str(r['groupId']) || group}:${str(r['artifactId']) || artifact}`;
  return { name: target === name ? null : target, coordinates: `${target}:${str(r['version']) || version}`, message };
}

/** `groupId:artifactId:version` of a coordinates object, its parts that are there. */
function coordinates(v: unknown): string {
  const c = rec(v);
  return [str(c['groupId']), str(c['artifactId']), str(c['version'])].filter((p) => p !== '').join(':');
}

/**
 * The facts of the section **Package details** (R-UI-221): the POM's name and packaging, its parent, the SCM's tag, the
 * Java the main JAR's classes need, a plugin's goal prefix, and a snapshot version's newest build by its number and time.
 */
export function mavenFacts(m: Record<string, unknown>): [string, string][] {
  if (!isMavenArtifact(m)) return [];
  const pom = rec(m['pom']);
  const plugin = rec(m['plugin']);
  const java = str(m['java']);
  const newest = newestBuild(m);
  const entries: [string, string][] = [
    [$localize`:@@pkg.maven.name:Name`, str(pom['name'])],
    [$localize`:@@pkg.maven.packaging:Packaging`, str(pom['packaging'])],
    [$localize`:@@pkg.maven.parent:Parent`, coordinates(pom['parent'])],
    [$localize`:@@pkg.maven.java:Java`, java === '' ? '' : $localize`:@@pkg.maven.java-value:Java ${java}:line: or later`],
    [$localize`:@@pkg.maven.plugin:Plugin prefix`, str(plugin['goalPrefix'])],
    [$localize`:@@pkg.maven.scm-tag:Source tag`, str(rec(pom['scm'])['tag'])],
    [
      $localize`:@@pkg.maven.newest-build:Newest build`,
      newest === null ? '' : $localize`:@@pkg.maven.build-of:Build ${newest.number}:number:, built ${formatTime(newest.at)}:time:`,
    ],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The newest build of a snapshot version: the highest of its files' builds; null for a release. */
function newestBuild(m: Record<string, unknown>): { readonly number: number; readonly at: string } | null {
  let out: { readonly number: number; readonly at: string } | null = null;
  for (const f of list(m['files'])) {
    const b = buildOf(str(rec(f)['build']));
    if (b !== null && (out === null || b.number > out.number)) out = b;
  }
  return out;
}

/** The version's links (R-UI-221): the POM's `<url>` and its SCM's. */
export function mavenLinks(m: Record<string, unknown>): MetadataLink[] {
  const pom = rec(m['pom']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, str(pom['url'])],
    [$localize`:@@pkg.meta.source:Source repository`, str(rec(pom['scm'])['url'])],
  ];
  return entries.flatMap(([label, url]): MetadataLink[] => (url.trim() === '' ? [] : [{ label, text: url, href: safeHttpUrl(url) }]));
}

/** The address of the licence when the POM names one licence with a URL: the licence on the facts line links to it. */
export function mavenLicenseUrl(m: Record<string, unknown>): string | null {
  const licenses = list(m['licenses']);
  return licenses.length === 1 ? safeHttpUrl(str(rec(licenses[0])['url'])) : null;
}

/**
 * The POM's dependencies as the one block of dependencies (R-UI-221): a group per scope in Maven's order, as the server sends them; each
 * `groupId:artifactId` with its version, its type and classifier where they are not a JAR's, an optional one marked. The name links
 * where the repositories hold the artifact.
 */
export function mavenDependencies(m: Record<string, unknown>): DependencyGroup[] {
  if (!isMavenArtifact(m)) return [];
  const optional = $localize`:@@pkg.maven.optional:optional`;
  return list(m['dependencies']).flatMap((g): DependencyGroup[] => {
    const group = rec(g);
    const entries = list(group['dependencies']).flatMap((d): DependencyEntry[] => {
      const dep = rec(d);
      const name = [str(dep['groupId']), str(dep['artifactId'])].join(':');
      if (name === ':') return [];
      const type = str(dep['type']);
      const qualifiers = [str(dep['version']), type !== '' && type !== 'jar' ? type : '', str(dep['classifier'])].filter((q) => q !== '');
      return [{ alternatives: [{ name, written: name, qualifiers: qualifiers.join(' · ') }], mark: dep['optional'] === true ? optional : null }];
    });
    return entries.length > 0 ? [{ label: str(group['scope']) || 'compile', entries, text: null }] : [];
  });
}

/** One row of a Maven version's table **Files**. */
export interface MavenFileRow {
  /** The name Maven resolves the file by: `<artifactId>-<version>[-<classifier>].<extension>`. */
  readonly name: string;
  /** What the file is, in words: POM, JAR, Sources, Javadoc, Gradle module metadata, or its classifier as written. */
  readonly kind: string;
  readonly classifier: string;
  readonly extension: string;
  readonly size: number;
  /** The stamp of the build the file is of, "" for a release's file; a detail of the row. */
  readonly build: string;
  /** The stored file's own name, the stamped one of a snapshot build's; a detail where it differs from the name. */
  readonly storedName: string;
  /** The stored file, its download, hash and scan; null when the server's list does not carry it. */
  readonly file: PackageFile | null;
  /** The file's `.asc` signature, null for none. */
  readonly signature: PackageFile | null;
  readonly signed: boolean;
}

/** The words of a file's kind, from its classifier and extension. */
function kindOf(classifier: string, extension: string): string {
  if (classifier === '') {
    if (extension === 'pom') return 'POM';
    if (extension === 'module') return $localize`:@@pkg.maven.kind.module:Gradle module metadata`;
    return extension.toUpperCase();
  }
  if (classifier === 'sources') return $localize`:@@pkg.maven.kind.sources:Sources`;
  if (classifier === 'javadoc') return $localize`:@@pkg.maven.kind.javadoc:Javadoc`;
  if (classifier === 'tests') return $localize`:@@pkg.maven.kind.tests:Tests`;
  return classifier;
}

/**
 * The rows of the table **Files** (R-MVN-021): per classifier and extension the newest build's file, in the server's order (the POM, the
 * main artifact, the classified ones), joined with the stored files by path for the download, the hash and the scan. Null for metadata
 * that is no Maven version's.
 */
export function mavenFiles(m: Record<string, unknown>, artifactId: string, version: string, files: readonly PackageFile[]): MavenFileRow[] | null {
  if (!isMavenArtifact(m)) return null;
  const byPath = new Map(files.map((f) => [f.path, f]));
  return list(m['files']).flatMap((raw): MavenFileRow[] => {
    const r = rec(raw);
    const path = str(r['path']);
    const extension = str(r['extension']);
    if (path === '' || extension === '') return [];
    const classifier = str(r['classifier']);
    const signature = str(r['signature']);
    return [
      {
        name: `${artifactId}-${version}${classifier === '' ? '' : '-' + classifier}.${extension}`,
        kind: kindOf(classifier, extension),
        classifier,
        extension,
        size: typeof r['size'] === 'number' ? r['size'] : 0,
        build: str(r['build']),
        storedName: path.slice(path.lastIndexOf('/') + 1),
        file: byPath.get(path) ?? null,
        signature: signature === '' ? null : (byPath.get(signature) ?? null),
        signed: signature !== '',
      },
    ];
  });
}

/** An earlier build of a snapshot version (R-MVN-009), as `metadata.earlierBuilds` names it. */
export interface MavenBuild {
  readonly build: string;
  readonly number: number;
  readonly builtAt: string;
  readonly storedAt: string;
  /** Who deployed it; "" for nobody named. */
  readonly uploader: string;
  readonly size: number | null;
}

/** A snapshot version's earlier builds: at most the newest hundred, and how many there are; null for none (no block). */
export function mavenEarlierBuilds(m: Record<string, unknown>): { readonly builds: readonly MavenBuild[]; readonly count: number } | null {
  if (!isMavenArtifact(m)) return null;
  const builds = list(m['earlierBuilds']).flatMap((raw): MavenBuild[] => {
    const r = rec(raw);
    const build = str(r['build']);
    if (build === '' || typeof r['number'] !== 'number') return [];
    return [
      {
        build,
        number: r['number'],
        builtAt: str(r['builtAt']),
        storedAt: str(r['storedAt']),
        uploader: str(r['uploader']),
        size: typeof r['size'] === 'number' ? r['size'] : null,
      },
    ];
  });
  if (builds.length === 0) return null;
  const count = typeof m['earlierBuildCount'] === 'number' ? Math.max(m['earlierBuildCount'], builds.length) : builds.length;
  return { builds, count };
}
