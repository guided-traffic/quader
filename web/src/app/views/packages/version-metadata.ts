import { PackageVersion } from '../../api/packages-api';
import { formatSize } from '../../features/packages/format-size';
import { safeHttpUrl } from '../../features/packages/package-links';
import { FormatName, perFormat } from '../../shared/per-format';
import { formatCount } from '../../shared/format-count';
import { formatTime } from '../../shared/time-format';
import { VulnerabilityRuntime, runtimeVerdict } from '../../shared/vulnerability/runtime-words';
import { linkScript } from './conda-facts';

/** The words of a NuGet reason of a deprecation, as Visual Studio says them (R-API-085). */
export function deprecationReasonText(reason: string): string {
  switch (reason) {
    case 'Legacy':
      return $localize`:@@pkg.deprecate.reason.legacy:Legacy, no longer maintained`;
    case 'CriticalBugs':
      return $localize`:@@pkg.deprecate.reason.critical:Critical bugs`;
    default:
      return $localize`:@@pkg.deprecate.reason.other:Other`;
  }
}

/*
 * What the tab **Details** of a version's page reads from the format's metadata (R-UI-007, R-UI-111): the members each format's view
 * adapter sends, as lists of facts. A member of the wrong type is skipped, never an error: a publisher wrote it.
 */

/** A link of the metadata: a URL when its scheme is http or https, else the text alone (R-UI-007). */
export interface MetadataLink {
  readonly label: string;
  readonly text: string;
  readonly href: string | null;
}

/**
 * One alternative of a dependency (R-UI-221): the package it names, the name as written (Debian's `python3:any`), and what follows the
 * name as text (a range, a constraint, an architecture restriction).
 */
export interface DependencyAlternative {
  readonly name: string;
  readonly written: string;
  readonly qualifiers: string;
}

/** A status after a dependency, a badge with its icon and its tone (a VS Code extension's delivery decision, R-VSX-021). */
export interface DependencyStatus {
  readonly text: string;
  readonly look: 'badge' | 'warn';
  readonly icon: string;
}

/**
 * One dependency: its alternatives (Debian's `a | b`; one for every other format), a word after it (npm's optional peer), and a status
 * where the format decides one per dependency.
 */
export interface DependencyEntry {
  readonly alternatives: readonly DependencyAlternative[];
  readonly mark: string | null;
  readonly status?: DependencyStatus | null;
}

/**
 * One group of a version's dependencies, the same block in every format (R-UI-221, Q-UI-1311): named by the format's own word (npm's
 * field, NuGet's target framework, Debian's relation field), or null for a format whose dependencies are one list (an Ansible
 * collection, a Helm chart); its entries, or its text where the server could not parse it (Debian).
 */
export interface DependencyGroup {
  readonly label: string | null;
  readonly entries: readonly DependencyEntry[];
  readonly text: string | null;
  /** Of a group the server cut (RPM, Q-RPM-60600): a line for what it left out of each kind, and the sentence with the whole length. */
  readonly cut?: { readonly kinds: readonly string[]; readonly sentence: string };
}

/** One platform of an OCI image index (R-OCI-031): the child manifest it names, with its digest, media type and size. */
export interface ImagePlatform {
  /** The platform as the server sends it, or the words for none (a child without a platform). */
  readonly platform: string;
  readonly digest: string;
  readonly mediaType: string;
  readonly size: number | null;
  /** The repository holds the platform's manifest: a remote one once a client fetched it (Q-OCI-221). */
  readonly stored: boolean;
  /**
   * The row's place among the children of the same platform ("2 of 3"), read by assistive technology only, when the platform alone does
   * not tell the row from another: another child has the same one (a Windows image's `windows/amd64` once per OS release, two children
   * without one); empty else. Never the digest, which is a detail (R-UI-283).
   */
  readonly hint: string;
  /** The name of the copy button of the row. */
  readonly copyLabel: string;
}

/** The facts of an OCI tag the view API sends as the version's metadata (R-OCI-031). */
export interface ImageFacts {
  readonly digest: string;
  readonly mediaType: string;
  readonly artifactType: string;
  /** The image's size; null when it is not known (no platform of an index held, R-API-080). */
  readonly size: number | null;
  /** The size counts only the platforms the repository holds (Q-OCI-221). */
  readonly sizePartial: boolean;
  /** The platforms the server lists, at most its bound of one page (Q-OCI-86080). */
  readonly platforms: readonly ImagePlatform[];
  /** How many platforms the index names, and how many of them the repository holds: of all of them, the listed ones and the others. */
  readonly platformCount: { readonly stored: number; readonly total: number };
}

export function stringRecord(value: unknown): [string, string][] {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return [];
  return Object.entries(value).flatMap(([k, v]): [string, string][] => (typeof v === 'string' ? [[k, v]] : []));
}

export function strings(value: unknown): string[] {
  if (typeof value === 'string') return value.trim() === '' ? [] : [value];
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : [];
}

const text = (v: unknown): string => (typeof v === 'string' ? v.trim() : '');

/**
 * Reads the metadata of an OCI tag; `null` when it carries no digest (any other format's version). Members of the wrong type are
 * skipped: a child without a string digest is not listed, a size that is no number is shown as a dash.
 */
export function imageFacts(m: Record<string, unknown>): ImageFacts | null {
  const num = (v: unknown): number | null => (typeof v === 'number' ? v : null);
  const raw = (v: unknown): string => (typeof v === 'string' ? v : '');
  const digest = raw(m['digest']);
  if (digest === '') return null;
  const children = (Array.isArray(m['platforms']) ? m['platforms'] : []).flatMap((p): Record<string, unknown>[] => {
    if (typeof p !== 'object' || p === null) return [];
    const c = p as Record<string, unknown>;
    return typeof c['digest'] === 'string' && c['digest'] !== '' ? [c] : [];
  });
  const count = new Map<string, number>();
  for (const c of children) count.set(raw(c['platform']), (count.get(raw(c['platform'])) ?? 0) + 1);
  const seen = new Map<string, number>();
  const platforms = children.map((c): ImagePlatform => {
    const given = raw(c['platform']);
    const platform = given === '' ? $localize`:@@pkg.image.no-platform:No platform` : given;
    // A repeated platform is told apart by its place among its equals, never by its digest (R-UI-283).
    const total = count.get(given) ?? 1;
    const nth = (seen.get(given) ?? 0) + 1;
    seen.set(given, nth);
    const hint = total > 1 ? $localize`:@@pkg.image.position:${nth}:position: of ${total}:total:` : '';
    return {
      platform,
      digest: raw(c['digest']),
      mediaType: raw(c['mediaType']),
      size: num(c['size']),
      stored: c['stored'] !== false,
      hint,
      copyLabel:
        given === ''
          ? hint === ''
            ? $localize`:@@pkg.image.copy-no-platform-digest:Copy digest of the child without a platform`
            : $localize`:@@pkg.image.copy-no-platform-digest-nth:Copy digest of the child without a platform (${hint}:position:)`
          : hint === ''
            ? $localize`:@@pkg.image.copy-platform-digest:Copy digest of ${platform}:platform:`
            : $localize`:@@pkg.image.copy-platform-digest-nth:Copy digest of ${platform}:platform: (${hint}:position:)`,
    };
  });
  return {
    digest,
    mediaType: raw(m['mediaType']),
    artifactType: raw(m['artifactType']),
    size: num(m['size']),
    sizePartial: m['sizePartial'] === true,
    platforms,
    platformCount: {
      stored: num(m['platformsStored']) ?? platforms.filter((p) => p.stored).length,
      total: platforms.length + (num(m['platformsMore']) ?? 0),
    },
  };
}

const single = (name: string, qualifiers: string, mark: string | null = null): DependencyEntry => ({
  alternatives: [{ name, written: name, qualifiers }],
  mark,
});

/**
 * The `dependencyGroups` member of NuGet metadata (formats/nuget.md R-NUGET-007): a group per target framework with `dependencies` of
 * `id` and `range`, a group without a framework named for all of them. A group without dependencies stays, and says so. Anything else is
 * skipped.
 */
export function nugetDependencies(value: unknown): DependencyGroup[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((g): DependencyGroup[] => {
    if (typeof g !== 'object' || g === null) return [];
    const group = g as Record<string, unknown>;
    const deps = Array.isArray(group['dependencies']) ? group['dependencies'] : [];
    const entries = deps.flatMap((d): DependencyEntry[] => {
      if (typeof d !== 'object' || d === null) return [];
      const dep = d as Record<string, unknown>;
      const id = dep['id'];
      const range = dep['range'] ?? dep['version'];
      return typeof id === 'string' && id !== '' ? [single(id, typeof range === 'string' && range !== '' ? range : '*')] : [];
    });
    const fw = group['targetFramework'];
    return [{ label: typeof fw === 'string' && fw !== '' ? fw : $localize`:@@pkg.meta.all-frameworks:All frameworks`, entries, text: null }];
  });
}

/**
 * The dependencies of an npm version, a group per field of its manifest in the order npm installs them: `dependencies`,
 * `peerDependencies` (a peer `peerDependenciesMeta` marks optional says so), `optionalDependencies`, `bundleDependencies` (with the
 * range `dependencies` gives the name) and `devDependencies`, which an install of the package does not fetch. A field is named as the
 * manifest names it (Q-UI-1311).
 */
export function npmDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const optionalPeers = new Set(strings(m['optionalPeers']));
  const optional = $localize`:@@pkg.meta.optional-peer:optional`;
  const required = stringRecord(m['dependencies']);
  const ranges = new Map(required);
  const group = (label: string, entries: DependencyEntry[]): DependencyGroup => ({ label, entries, text: null });
  return [
    group('dependencies', required.map(([n, r]) => single(n, r))),
    group('peerDependencies', stringRecord(m['peerDependencies']).map(([n, r]) => single(n, r, optionalPeers.has(n) ? optional : null))),
    group('optionalDependencies', stringRecord(m['optionalDependencies']).map(([n, r]) => single(n, r))),
    group('bundleDependencies', strings(m['bundleDependencies']).map((n) => single(n, ranges.get(n) ?? ''))),
    group('devDependencies', stringRecord(m['devDependencies']).map(([n, r]) => single(n, r))),
  ].filter((g) => g.entries.length > 0);
}

/** The dependencies of an Ansible collection version (R-ANS-026): one list of collections and their ranges. */
export function ansibleDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const entries = stringRecord(m['dependencies']).map(([n, r]) => single(n, r));
  return entries.length > 0 ? [{ label: null, entries, text: null }] : [];
}

/**
 * The dependencies of a PyPI version (formats/pypi.md R-PYPI-021): its `Requires-Dist` as written, the name before its extras, version
 * specifiers and markers, which follow it as text; the name links by PEP 503's normal form, the package's key.
 */
export function pypiDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const entries = strings(m['dependencies']).flatMap((req): DependencyEntry[] => {
    const name = /^\s*([A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?)/.exec(req)?.[1];
    if (name === undefined) return [];
    const key = name.toLowerCase().replace(/[-_.]+/g, '-');
    return [{ alternatives: [{ name: key, written: name, qualifiers: req.trim().slice(name.length).trim() }], mark: null }];
  });
  return entries.length > 0 ? [{ label: null, entries, text: null }] : [];
}

/** The facts of a PyPI version (R-PYPI-021): the Python it requires, its author and maintainer, the extras it provides. */
export function pypiFacts(m: Record<string, unknown>): [string, string][] {
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.pypi-requires-python:Requires Python`, text(m['requiresPython'])],
    [$localize`:@@pkg.meta.pypi-author:Author`, text(m['author'])],
    [$localize`:@@pkg.meta.deb-maintainer:Maintainer`, text(m['maintainer'])],
    [$localize`:@@pkg.meta.pypi-extras:Extras`, strings(m['extras']).join(', ')],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The project links of a PyPI version (R-PYPI-021): `Home-page` and each `Project-URL` by its label; a URL not http or https stays text. */
export function pypiLinks(m: Record<string, unknown>): MetadataLink[] {
  const list = Array.isArray(m['projectUrls']) ? (m['projectUrls'] as unknown[]) : [];
  return list.flatMap((l): MetadataLink[] => {
    if (typeof l !== 'object' || l === null) return [];
    const r = l as Record<string, unknown>;
    const url = text(r['url']);
    return url === '' ? [] : [{ label: text(r['label']) || url, text: url, href: safeHttpUrl(url) }];
  });
}

/** The plain members of a NuGet version (Q-NUGET-48): text, a name list or a version, shown as given. */
export function nugetFacts(m: Record<string, unknown>): [string, string][] {
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.title:Title`, text(m['title'])],
    [$localize`:@@pkg.meta.min-client:Minimum client version`, text(m['minClientVersion'])],
    [$localize`:@@pkg.meta.package-types:Package types`, strings(m['packageTypes']).join(', ')],
    [$localize`:@@pkg.meta.language:Language`, text(m['language'])],
    [$localize`:@@pkg.meta.copyright:Copyright`, text(m['copyright'])],
    [
      $localize`:@@pkg.meta.license-acceptance:Licence acceptance`,
      m['requireLicenseAcceptance'] === true ? $localize`:@@pkg.meta.license-acceptance-yes:required before it is installed` : '',
    ],
    [
      $localize`:@@pkg.meta.development-dependency:Development dependency`,
      m['developmentDependency'] === true ? $localize`:@@pkg.meta.development-dependency-yes:yes, a project that uses it does not pass it on` : '',
    ],
    // The source's commit, whole (R-UI-283): Details is the place of a hash; the row of links names it by its word.
    [$localize`:@@pkg.meta.commit:Commit`, text(m['repositoryCommit'])],
    // A licence file the reading of the package found outside its limits (R-NUGET-038, Q-NUGET-195): named here, never linked.
    [$localize`:@@pkg.meta.license-file-label:License file`, licenseFileNotServed(text(m['licenseFileNotServed']))],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** The sentence of a NuGet licence file this installation does not serve; '' for none. */
function licenseFileNotServed(file: string): string {
  return file === '' ? '' : $localize`:@@pkg.meta.license-file-not-served:Not shown: the package holds no UTF-8 text of at most 1\u00a0MiB named ${file}:file:.`;
}

/**
 * The target frameworks of a NuGet version (formats/nuget.md R-NUGET-038): those its package's folders name, and the frameworks of its
 * dependency groups that no folder names (a meta-package has no folders), as the server read them; both empty for a version whose file
 * list was not read.
 */
export function nugetFrameworks(m: Record<string, unknown>): { readonly folders: readonly string[]; readonly dependencies: readonly string[] } {
  return { folders: strings(m['frameworks']), dependencies: strings(m['dependencyFrameworks']) };
}

/**
 * What became of a NuGet version's symbol package (`symbols`, formats/nuget.md R-NUGET-038): its state, `served` also where the server
 * names none, why it is refused, the number of its symbol files and of those an earlier symbol package of its package answers for.
 */
export function nugetSymbols(m: Record<string, unknown>): { readonly state: string; readonly reason: string; readonly files: number; readonly hidden: number } {
  const s = (m['symbols'] ?? {}) as Record<string, unknown>;
  return { state: text(s['state']) || 'served', reason: text(s['reason']), files: Number(s['files'] ?? 0), hidden: Number(s['hidden'] ?? 0) };
}

/**
 * The five addresses of a Chocolatey package's `.nuspec` (formats/nuget.md R-NUGET-049) as entries of the version's row of links: the
 * package's source, the software's source, its documentation, its issue tracker and its mailing list; a value that is no http or https
 * address stays text.
 */
export function chocolateyLinks(m: Record<string, unknown>): MetadataLink[] {
  const entries: [string, unknown][] = [
    [$localize`:@@pkg.meta.package-source:Package source`, m['packageSourceUrl']],
    [$localize`:@@pkg.meta.software-source:Software source`, m['projectSourceUrl']],
    [$localize`:@@pkg.meta.documentation:Documentation`, m['docsUrl']],
    [$localize`:@@pkg.meta.bugs:Issue tracker`, m['bugTrackerUrl']],
    [$localize`:@@pkg.meta.mailing-list:Mailing list`, m['mailingListUrl']],
  ];
  return entries.flatMap(([label, value]): MetadataLink[] =>
    typeof value === 'string' && value.trim() !== '' ? [{ label, text: value, href: safeHttpUrl(value) }] : [],
  );
}

/** A fact that may be a link: its text, its address where the page can build one, and a longer text for its title. */
export interface LinkedFact {
  readonly text: string;
  readonly href: string | null;
  readonly title: string;
}

/**
 * The repository's branch and commit of a NuGet version (R-NUGET-038), each a link where the repository's address is an https address of
 * a host whose addresses of a branch and a commit the page knows (GitHub, GitLab, Bitbucket, Azure DevOps); the text alone elsewhere. A
 * branch written as a ref (`refs/heads/main`) is named by the branch; a commit by the word Commit, its hash the link's title and a fact
 * of Details (R-UI-283).
 */
export function nugetRepository(m: Record<string, unknown>): { readonly branch: LinkedFact | null; readonly commit: LinkedFact | null } {
  const base = repositoryBase(text(m['repositoryUrl']));
  const branchText = text(m['repositoryBranch']).replace(/^refs\/heads\//, '');
  const commitText = text(m['repositoryCommit']);
  const link = (kind: 'tree' | 'commit', value: string): string | null => {
    if (!base || !/^[\w./-]{1,200}$/.test(value)) return null;
    const v = encodeURI(value);
    switch (base.host) {
      case 'gitlab':
        return `${base.url}/-/${kind}/${v}`;
      case 'bitbucket':
        return kind === 'commit' ? `${base.url}/commits/${v}` : `${base.url}/src/${v}`;
      case 'azure':
        return `${base.url}?version=${kind === 'commit' ? 'GC' : 'GB'}${encodeURIComponent(value)}`;
      default:
        return `${base.url}/${kind}/${v}`;
    }
  };
  return {
    branch: branchText === '' ? null : { text: branchText, href: link('tree', branchText), title: text(m['repositoryBranch']) },
    commit: commitText === '' ? null : { text: commitText, href: link('commit', commitText), title: commitText },
  };
}

/** The https address of a repository whose branch and commit addresses the page knows, without `.git` and a trailing slash. */
function repositoryBase(raw: string): { readonly url: string; readonly host: 'github' | 'gitlab' | 'bitbucket' | 'azure' } | null {
  const safe = safeHttpUrl(raw);
  if (!safe || !safe.startsWith('https://')) return null;
  let u: URL;
  try {
    u = new URL(safe);
  } catch {
    return null;
  }
  if (u.search !== '' || u.hash !== '' || u.username !== '' || u.password !== '') return null;
  const url = `${u.origin}${u.pathname.replace(/(?<!\/)\/+$/, '').replace(/\.git$/, '')}`;
  const host = u.hostname.toLowerCase();
  if (host === 'github.com') return { url, host: 'github' };
  if (host === 'bitbucket.org') return { url, host: 'bitbucket' };
  if (host === 'dev.azure.com' || host.endsWith('.visualstudio.com')) return u.pathname.includes('/_git/') ? { url, host: 'azure' } : null;
  if (host === 'gitlab.com' || host.startsWith('gitlab.')) return { url, host: 'gitlab' };
  return null;
}

/**
 * The branch and the commit as entries of a version's row of links (R-NUGET-038, Q-UI-1362): a link names its value ("Branch main",
 * "Commit 4b7e2a9c1d3f"); one the page cannot address is its label and its value as text.
 */
export function revisionLinks(r: { readonly branch: LinkedFact | null; readonly commit: LinkedFact | null }): MetadataLink[] {
  const out: MetadataLink[] = [];
  if (r.branch) {
    const label = $localize`:@@pkg.meta.branch:Branch`;
    out.push(r.branch.href ? { label: `${label} ${r.branch.text}`, text: r.branch.title, href: r.branch.href } : { label, text: r.branch.text, href: null });
  }
  // A commit is a link by its word alone, never by its hash (R-UI-283); one without an address is a fact of Details (nugetFacts).
  if (r.commit?.href) out.push({ label: $localize`:@@pkg.meta.commit:Commit`, text: r.commit.title, href: r.commit.href });
  return out;
}

/** The release notes of a NuGet version (R-NUGET-038), shown as text with their line breaks; '' for none. */
export function releaseNotes(m: Record<string, unknown>): string {
  return typeof m['releaseNotes'] === 'string' ? m['releaseNotes'].trim() : '';
}

/**
 * The facts of an npm version (R-UI-221): the runtimes it requires, the types it declares, what Quader read of its tarball (the unpacked
 * size, the file count, whether it runs an install script, R-NPM-007) and who published it.
 */
export function npmFacts(m: Record<string, unknown>): [string, string][] {
  const num = (v: unknown): number | null => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : null);
  const unpacked = num(m['unpackedSize']);
  const files = num(m['fileCount']);
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.engines:Required runtimes`, stringRecord(m['engines']).map(([k, v]) => `${k} ${v}`).join(', ')],
    [$localize`:@@pkg.meta.types:Types`, text(m['types'])],
    [$localize`:@@pkg.meta.unpacked-size:Unpacked size`, unpacked === null ? '' : formatSize(unpacked)],
    [$localize`:@@pkg.meta.file-count:Files`, files === null ? '' : new Intl.NumberFormat($localize.locale || 'en-US').format(files)],
    [$localize`:@@pkg.meta.install-script:Install script`, m['hasInstallScript'] === true ? installScriptText() : ''],
    [$localize`:@@pkg.meta.publisher:Publisher`, text(m['publisher'])],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** What an npm version's install script does, said where a person decides to install it (R-UI-221): it runs code of the package. */
export function installScriptText(): string {
  return $localize`:@@pkg.meta.install-script-yes:Runs a script of the package when it is installed`;
}

/**
 * The facts of a Debian version (R-DEB-030, R-DEB-038): the architectures of its files, its coordinates (suite and component, shown as
 * `stable/main`) and the control fields the view adapter sends; Installed-Size, which the field gives in KiB, in the unit a person reads. The relations
 * are lists of their own ({@link debRelations}); the source package is a link of its own (Q-UI-1271). `releases` are the releases of Debian
 * or Ubuntu its suites name, each with the server's verdict on its end of life (Q-VULN-16610): "Debian 11: end of life since 31.08.2026".
 */
export function debFacts(m: Record<string, unknown>, releases: readonly VulnerabilityRuntime[] = []): [string, string][] {
  const kib = Number(text(m['installedSize']));
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.deb-architectures:Architectures`, strings(m['architectures']).join(', ')],
    [$localize`:@@pkg.meta.deb-coordinates:Suites and components`, strings(m['coordinates']).join(', ')],
    [$localize`:@@pkg.meta.deb-releases:End of life of the suites`, releases.map((r) => `${r.name}: ${runtimeVerdict(r)}`).join(', ')],
    [$localize`:@@pkg.meta.deb-maintainer:Maintainer`, text(m['maintainer'])],
    [$localize`:@@pkg.meta.deb-section:Section`, text(m['section'])],
    [$localize`:@@pkg.meta.deb-priority:Priority`, text(m['priority'])],
    // Installed-Size is in KiB (Debian policy 5.6.20); the screen says it in the unit a person reads, as every size (Q-UI-1316).
    [
      $localize`:@@pkg.meta.deb-installed-size:Installed size`,
      text(m['installedSize']) !== '' && Number.isFinite(kib) && kib >= 0 ? formatSize(kib * 1024) : '',
    ],
    [$localize`:@@pkg.meta.deb-multi-arch:Multi-Arch`, text(m['multiArch'])],
    [$localize`:@@pkg.meta.deb-essential:Essential`, m['essential'] === true ? $localize`:@@pkg.meta.deb-essential-yes:yes, APT refuses to remove it` : ''],
    // Said only once every file's scripts are read (R-DEB-3980); the scripts a version has stand below the facts.
    [$localize`:@@pkg.meta.deb-scripts:Maintainer scripts`, debScripts(m)?.length === 0 ? $localize`:@@pkg.meta.deb-scripts-none:none` : ''],
  ];
  return entries.filter((e) => e[1] !== '');
}

/**
 * The facts of an RPM version (formats/rpm.md R-RPM-026): the architectures of its files, when it was built, its source package, the
 * installed size and who made it, from the package the server describes it by, and that it runs no script. Its requirements and provides are lists of their own
 * ({@link rpmDependencies}), its newest changelog entries a section ({@link rpmChangelog}); its files stand in the tab Files by their paths.
 */
export function rpmFacts(m: Record<string, unknown>, runs?: PackageVersion['runs']): [string, string][] {
  const installed =
    typeof m['installedSize'] === 'number' && m['installedSize'] > 0
      ? formatSize(m['installedSize'])
      : '';
  const entries: [string, string][] = [
    [
      $localize`:@@pkg.meta.rpm-architectures:Architectures`,
      strings(m['architectures']).join(', '),
    ],
    [$localize`:@@pkg.meta.rpm-build-time:Built`, formatTime(text(m['buildTime']))],
    [$localize`:@@pkg.meta.rpm-source:Source package`, text(m['sourceRpm'])],
    [$localize`:@@pkg.meta.rpm-installed-size:Installed size`, installed],
    [$localize`:@@pkg.meta.rpm-vendor:Vendor`, text(m['vendor'])],
    [$localize`:@@pkg.meta.rpm-packager:Packager`, text(m['packager'])],
    [$localize`:@@pkg.meta.rpm-group:Group`, text(m['group'])],
    // Said only once every file's header is read (R-RPM-8530); the scriptlets a version has stand below the facts.
    [$localize`:@@pkg.meta.rpm-scripts:Scriptlets`, runs?.length === 0 ? $localize`:@@pkg.meta.rpm-scripts-none:none` : ''],
  ];
  return entries.filter((e) => e[1] !== '');
}

/**
 * The requirements and provides of an RPM version (R-RPM-026), of the architecture the server describes it by: each a name with the
 * comparison and the version it compares with. A requirement names a capability (a file, a library, what a package provides), so the
 * block links none of them (`LINKED_DEPENDENCIES`).
 */
export function rpmDependencies(m: Record<string, unknown>): DependencyGroup[] {
  const arch = text(m['describedArch']);
  const lists: [string, string][] = [
    [
      'requires',
      arch === ''
        ? $localize`:@@pkg.meta.rpm-requires:Requires`
        : $localize`:@@pkg.meta.rpm-requires-of:Requires (${arch}:arch:)`,
    ],
    [
      'provides',
      arch === ''
        ? $localize`:@@pkg.meta.rpm-provides:Provides`
        : $localize`:@@pkg.meta.rpm-provides-of:Provides (${arch}:arch:)`,
    ],
  ];
  return lists.flatMap(([key, label]): DependencyGroup[] => {
    const entries = (Array.isArray(m[key]) ? (m[key] as unknown[]) : []).flatMap(
      (a): DependencyEntry[] => {
        const alt = alternative(a);
        return alt ? [{ alternatives: [alt], mark: null }] : [];
      },
    );
    if (entries.length === 0) return [];
    const cut = rpmCut(entries.length, m[`${key}Total`], m[`${key}Kinds`]);
    return [{ label, entries, text: null, ...(cut ? { cut } : {}) }];
  });
}

/** What the server left out of a long list (Q-RPM-60600): how many more of each kind, `kernel(…)`, and how long the list is. */
function rpmCut(shown: number, total: unknown, kinds: unknown): DependencyGroup['cut'] | null {
  if (typeof total !== 'number' || total <= shown) return null;
  const lines = (Array.isArray(kinds) ? (kinds as unknown[]) : []).flatMap((k): string[] => {
    const { name, count, shown } = (k ?? {}) as Record<string, unknown>;
    if (typeof count !== 'number' || typeof shown !== 'number' || count <= shown) return [];
    const more = formatCount(count - shown);
    const kind = text(name);
    return [
      kind === ''
        ? $localize`:@@pkg.meta.rpm-kinds-other:Other kinds:\u00a0${more}:count:\u00a0more`
        : $localize`:@@pkg.meta.rpm-kind-more:${`${kind}(…)`}:kind::\u00a0${more}:count:\u00a0more`,
    ];
  });
  return {
    kinds: lines,
    sentence: $localize`:@@pkg.meta.rpm-list-cut:${formatCount(shown)}:shown: of ${formatCount(total)}:total:\u00a0shown. The repository's index lists every one.`,
  };
}

/** One changelog entry of an RPM version (R-RPM-026), the newest first: when, who, and the text with its line breaks. */
export interface RpmChange {
  readonly date: string;
  readonly at: string;
  readonly author: string;
  readonly text: string;
  /** The marks a Bastion's catalogue put in the text; 0 at the main installation. */
  readonly masked: number;
}

export function rpmChangelog(m: Record<string, unknown>): RpmChange[] {
  return (Array.isArray(m['changelog']) ? (m['changelog'] as unknown[]) : []).flatMap(
    (c): RpmChange[] => {
      if (typeof c !== 'object' || c === null) return [];
      const r = c as Record<string, unknown>;
      const at = text(r['date']);
      return [
        {
          date: formatTime(at, { part: 'date' }),
          at,
          author: text(r['author']),
          text: text(r['text']).trim(),
          masked: typeof r['masked'] === 'number' ? r['masked'] : 0,
        },
      ];
    },
  );
}

/** The source package of a Debian version: its name without the version in parentheses, or null (R-DEB-038). */
export function debSource(m: Record<string, unknown>): { readonly name: string; readonly text: string } | null {
  const source = text(m['source']);
  if (source === '') return null;
  return { name: source.split(/\s/)[0] ?? source, text: source };
}

/** The maintainer scripts of a Debian version by name (formats/debian.md R-DEB-3980); null while Quader has not read those of every file. */
export function debScripts(m: Record<string, unknown>): string[] | null {
  return Array.isArray(m['maintainerScripts']) ? strings(m['maintainerScripts']) : null;
}

/** When a Debian version's scripts run as root (R-DEB-3980): by which it has, since those of a removal run at an upgrade as well. */
function debRunsText(scripts: readonly string[]): string {
  const removal = scripts.filter((s) => s === 'prerm' || s === 'postrm').length;
  if (removal === 0) return $localize`:@@pkg.runs.deb-install:Runs scripts of the package as root when it is installed or upgraded:`;
  if (removal === scripts.length) return $localize`:@@pkg.runs.deb-remove:Runs scripts of the package as root when it is removed or upgraded:`;
  return $localize`:@@pkg.runs.deb-both:Runs scripts of the package as root when it is installed, upgraded or removed:`;
}

type PackageRun = NonNullable<PackageVersion['runs']>[number];

/** The words of one kind of code a version runs. */
interface RunWords {
  readonly icon: string;
  readonly text: string;
  /** The names are said in the sentence and not listed after it. */
  readonly named?: boolean;
  /** A sentence after the names. */
  readonly after?: string;
}

/** The note of one kind of code a version runs: its sentence, the names after it ("" for none) and what follows them. */
export interface RunNote {
  readonly kind: PackageRun['kind'];
  readonly icon: string;
  readonly text: string;
  readonly files: string;
  readonly after?: string;
}

/** When an RPM version's scripts run as root (R-RPM-8530): one with triggers alone runs them for other packages. */
function rpmRunsText(scripts: readonly string[]): string {
  return scripts.every((s) => /^%(trans)?(file)?trigger/.test(s))
    ? $localize`:@@pkg.runs.rpm-triggers:Runs scripts of the package as root when other packages are installed or removed:`
    : $localize`:@@pkg.runs.rpm:Runs scripts of the package as root when it is installed, upgraded or removed:`;
}

/** When an Alpine version's scripts run as root (R-APK-11560): one with a trigger alone runs it for other packages. */
function apkRunsText(scripts: readonly string[]): string {
  return scripts.every((s) => s === 'trigger')
    ? $localize`:@@pkg.runs.apk-trigger:Runs a script of the package as root when a package changes a folder it watches:`
    : $localize`:@@pkg.runs.apk:Runs scripts of the package as root when it is installed, upgraded or removed:`;
}

/** When a Conda version's link scripts run (R-CONDA-11570): one with those of other packages alone runs them for these. */
function condaRunsText(scripts: readonly string[], own: string): string {
  return scripts.every((s) => (linkScript(s)?.package ?? own).toLowerCase() !== own.toLowerCase())
    ? $localize`:@@pkg.runs.conda-other:Runs scripts when other packages are installed into or removed from an environment that holds it:`
    : $localize`:@@pkg.runs.conda:Runs scripts when it is installed into or removed from an environment:`;
}

/** The sentence of every kind of `runs` (R-UI-221, Q-UI-8410), by the names it comes with and the package's own. */
const RUNS: Readonly<Record<PackageRun['kind'], (names: readonly string[], own: string) => RunWords>> = {
  'install-script': () => ({ icon: 'terminal', text: installScriptText() }),
  'build-logic': () => ({ icon: 'build', text: $localize`:@@pkg.runs.build:Adds build logic that runs in every build of a project that references it:` }),
  analyzers: () => ({ icon: 'code', text: $localize`:@@pkg.runs.analyzers:Adds analyzers or source generators that run in the compiler:` }),
  'powershell-scripts': () => ({
    icon: 'terminal',
    text: $localize`:@@pkg.runs.scripts:Runs PowerShell scripts when Visual Studio installs it into a packages.config project:`,
  }),
  // The scripts may download past Quader (R-NUGET-049, Q-NUGET-226).
  'chocolatey-scripts': () => ({
    icon: 'terminal',
    text: $localize`:@@pkg.runs.chocolatey:Runs PowerShell scripts when Chocolatey installs, upgrades or uninstalls it:`,
    after: $localize`:@@pkg.runs.chocolatey-downloads:A script may download further files from addresses it names; those downloads do not pass through Quader.`,
  }),
  'maintainer-scripts': (names) => ({ icon: 'terminal', text: debRunsText(names) }),
  scriptlets: (names) => ({ icon: 'terminal', text: rpmRunsText(names) }),
  'install-scripts': (names) => ({ icon: 'terminal', text: apkRunsText(names) }),
  'link-scripts': (names, own) => ({ icon: 'terminal', text: condaRunsText(names, own) }),
  'source-only': () => ({
    icon: 'build',
    text: $localize`:@@pkg.runs.source-only:Has no wheel: installing it builds the source distribution, which runs the package's build code on the machine that installs it.`,
  }),
  'source-fallback': () => ({
    icon: 'build',
    text: $localize`:@@pkg.runs.source-fallback:Has a source distribution: where none of its wheels fits, installing builds it, which runs the package's build code.`,
  }),
  'source-install': (names) => ({
    icon: 'terminal',
    named: true,
    text: names.includes('compiled code')
      ? $localize`:@@pkg.runs.source-install-compiled:Has a source package: installing it runs R code of the package and compiles its sources.`
      : $localize`:@@pkg.runs.source-install:Has a source package: installing it runs R code of the package.`,
  }),
  plugin: () => ({ icon: 'code', text: $localize`:@@pkg.runs.plugin:A Composer plugin: its code runs inside Composer in every project that allows it.` }),
  'build-file': (names) => ({
    icon: 'build',
    text:
      names.length > 0
        ? $localize`:@@pkg.runs.build-file-tools:Compiled on the machine that uses it; the package's build file decides what runs:`
        : $localize`:@@pkg.runs.build-file:Compiled on the machine that uses it; the package's build file decides what runs.`,
  }),
  recipe: () => ({ icon: 'code', text: $localize`:@@pkg.runs.recipe:Its recipe is a Python file the Conan client runs when it installs the package.` }),
  extensions: () => ({ icon: 'build', text: $localize`:@@pkg.runs.extensions:Builds a native extension on the machine that installs it, which runs:` }),
  'extensions-fallback': () => ({
    icon: 'build',
    text: $localize`:@@pkg.runs.extensions-fallback:Where the version has no ready-built gem for the machine, installing it builds a native extension, which runs:`,
  }),
  'build-script': () => ({
    icon: 'build',
    text: $localize`:@@pkg.runs.build-script:Has a build script that is compiled and run at every build of a project that depends on it:`,
  }),
  'proc-macro': () => ({
    icon: 'code',
    text: $localize`:@@pkg.runs.proc-macro:A procedural macro: its code runs in the compiler of a project that depends on it.`,
  }),
  'annotation-processor': () => ({
    icon: 'code',
    text: $localize`:@@pkg.runs.annotation-processor:Has an annotation processor: its code can run in the compiler of a project that depends on it:`,
  }),
  provisioners: () => ({ icon: 'terminal', text: $localize`:@@pkg.runs.provisioners:Runs commands when it is applied, by its provisioners:` }),
  'build-hook': () => ({
    icon: 'build',
    text: $localize`:@@pkg.runs.build-hook:Has a build hook that runs when a project that depends on it is built:`,
  }),
};

/**
 * What a version of the package `own` runs on the machine that installs it or builds with it, as the notes under its links (R-UI-221): one per kind, in the
 * server's order. None for a version that runs nothing and for one Quader does not know it of. A Bastion's page may read the document of a
 * newer main installation: a kind without a sentence here has no note.
 */
export function runNotes(runs: PackageVersion['runs'], own: string): RunNote[] {
  return (runs ?? [])
    .filter((r) => Object.hasOwn(RUNS, r.kind))
    .map((r) => {
      const { named, ...words } = RUNS[r.kind](r.names, own);
      return { kind: r.kind, ...words, files: named ? '' : r.names.join(', ') };
    });
}

/** The names one of the kinds has among what a version runs (R-UI-221), none where none of them does. */
export function runNames(runs: PackageVersion['runs'], ...kinds: PackageRun['kind'][]): string[] {
  return (runs ?? []).filter((r) => kinds.includes(r.kind)).flatMap((r) => r.names);
}

/** The relation fields in the order `apt show` lists them, with their labels. */
function relationLabels(): readonly (readonly [string, string])[] {
  return [
    ['preDepends', $localize`:@@pkg.meta.deb-pre-depends:Pre-Depends`],
    ['depends', $localize`:@@pkg.meta.deb-depends:Depends`],
    ['recommends', $localize`:@@pkg.meta.deb-recommends:Recommends`],
    ['suggests', $localize`:@@pkg.meta.deb-suggests:Suggests`],
    ['enhances', $localize`:@@pkg.meta.deb-enhances:Enhances`],
    ['breaks', $localize`:@@pkg.meta.deb-breaks:Breaks`],
    ['conflicts', $localize`:@@pkg.meta.deb-conflicts:Conflicts`],
    ['replaces', $localize`:@@pkg.meta.deb-replaces:Replaces`],
    ['provides', $localize`:@@pkg.meta.deb-provides:Provides`],
  ];
}

function alternative(v: unknown): DependencyAlternative | null {
  if (typeof v !== 'object' || v === null) return null;
  const r = v as Record<string, unknown>;
  const name = text(r['name']);
  if (name === '') return null;
  const parts: string[] = [];
  const arch = text(r['arch']);
  if (text(r['op']) !== '' && text(r['version']) !== '') parts.push(`${text(r['op'])} ${text(r['version'])}`);
  const archs = strings(r['architectures']);
  if (archs.length > 0) parts.push(`[${archs.join(' ')}]`);
  for (const p of Array.isArray(r['profiles']) ? r['profiles'] : []) {
    const terms = strings(p);
    if (terms.length > 0) parts.push(`<${terms.join(' ')}>`);
  }
  return { name, written: arch === '' ? name : `${name}:${arch}`, qualifiers: parts.join(' ') };
}

/** The relations of a Debian version that are present, each a list of groups of alternatives (R-DEB-038), in the block of R-UI-221. */
export function debRelations(m: Record<string, unknown>): DependencyGroup[] {
  const parsed = typeof m['relations'] === 'object' && m['relations'] !== null ? (m['relations'] as Record<string, unknown>) : {};
  const raw = typeof m['relationsText'] === 'object' && m['relationsText'] !== null ? (m['relationsText'] as Record<string, unknown>) : {};
  return relationLabels().flatMap(([key, label]): DependencyGroup[] => {
    const t = text(raw[key]);
    if (t !== '') return [{ label, entries: [], text: t }];
    const entries = (Array.isArray(parsed[key]) ? (parsed[key] as unknown[]) : []).flatMap((g): DependencyEntry[] => {
      const alternatives = (Array.isArray(g) ? g : []).flatMap((a) => alternative(a) ?? []);
      return alternatives.length > 0 ? [{ alternatives, mark: null }] : [];
    });
    return entries.length > 0 ? [{ label, entries, text: null }] : [];
  });
}

/** The names the dependencies of a version name, each once: the read of the packages the version's repositories hold (R-UI-221). */
export function dependencyNames(groups: readonly DependencyGroup[]): string[] {
  // An alternative without a name names no package of the format (a Helm chart's dependency at an oci:// address): it stays text.
  return [...new Set(groups.flatMap((g) => g.entries.flatMap((e) => e.alternatives.map((a) => a.name))))].filter((n) => n !== '');
}

/**
 * Whether a format's package names are the same in any case: NuGet's IDs, Ansible Galaxy's names and a Terraform module's namespace and
 * name, which the server folds.
 */
const CASE_FOLDED: Readonly<Record<FormatName, boolean>> = {
  // A model ID keeps its case: the Hub answers another spelling by a redirect, which Quader does not fold (formats/huggingface.md R-HF-002).
  huggingface: false,
  nuget: true,
  ansible: true,
  npm: false,
  deb: false,
  oci: false,
  generic: false,
  clamav: false,
  terraform: true,
  // A model's name is folded to lower case, as registry.ollama.ai answers every spelling (formats/ollama.md R-OLL-002).
  ollama: true,
  // A project's name is PEP 503's normal form, folded in case and separators (formats/pypi.md R-PYPI-003).
  pypi: true,
  // A chart's name is the identity as written, case and all (formats/helm.md R-HELM-003).
  helm: false,
  // A module path is the identity as written, case and all (formats/go.md R-GO-003).
  go: false,
  maven: false,
  // A package's name is compared as written; apk's names are case-sensitive (formats/alpine.md R-APK-005).
  apk: false,
  // A package's name is compared as written; CEP-26 allows no capital letter (formats/conda.md R-CONDA-003).
  conda: false,
  // A package's name is compared as written; RPM's names are case-sensitive (formats/rpm.md R-RPM-004).
  rpm: false,
  // A crate's dependencies name it by its canonical name already, the package's key (formats/cargo.md R-CARGO-004, cargo-facts.ts).
  cargo: false,
  // A package's dependencies name it in lower case already, the package's key, as Composer folds a name (formats/composer.md
  // R-COMPOSER-003, composer-facts.ts).
  composer: false,
  // A gem's name is the identity as written, case and all; a repository holds one spelling per name (formats/rubygems.md R-GEMS-003).
  rubygems: false,
  // A pub package's name is the identity as written; a repository holds one spelling per name ignoring case (formats/pub.md R-PUB-003).
  pub: false,
  // A recipe's name is in lower case by Conan's rule (formats/conan.md R-CONAN-003): nothing is folded.
  conan: false,
  // An R package's name is the identity as written; a repository holds one spelling per name ignoring case (formats/cran.md R-CRAN-003).
  cran: false,
  // An extension's ID is the same in any case: Open VSX compares IDs folded, and the server folds them (formats/vsx.md R-VSX-003).
  vsx: true,
  // A Hex name is in lower case by Hex's rule (formats/hex.md R-HEX-003): nothing is folded.
  hex: false,
};

/**
 * The dependency names, as the version writes them, of the packages a read answered (R-UI-221): a name matches a package by its name or
 * by its key, the name folded where the format folds it.
 */
export function heldNames(
  format: string,
  asked: readonly string[],
  answered: readonly { readonly name: string; readonly key?: string }[],
): ReadonlySet<string> {
  const known = new Set(answered.flatMap((p) => (p.key === undefined ? [p.name] : [p.name, p.key])));
  const fold = perFormat(CASE_FOLDED, format, false);
  return new Set(asked.filter((n) => known.has(n) || (fold && known.has(n.toLowerCase()))));
}

/** A paragraph of the extended description of a Debian version (R-DEB-038): text the screen wraps, or lines shown as written. */
export interface DescriptionBlock {
  readonly text: string;
  readonly verbatim: boolean;
}

export function debLongDescription(m: Record<string, unknown>): DescriptionBlock[] {
  const blocks = Array.isArray(m['longDescription']) ? m['longDescription'] : [];
  return blocks.flatMap((b): DescriptionBlock[] => {
    if (typeof b !== 'object' || b === null) return [];
    const r = b as Record<string, unknown>;
    return typeof r['text'] === 'string' && r['text'] !== '' ? [{ text: r['text'], verbatim: r['verbatim'] === true }] : [];
  });
}

/**
 * The facts of an Ansible collection version (R-ANS-026): the Ansible versions it needs, of a role's the minimum its archive names
 * (R-ANS-056). Its tags are the version's keywords, its
 * dependencies, authors and links are shown as for the other formats (R-UI-221).
 */
export function ansibleFacts(d: PackageVersion): [string, string][] {
  if (d.format !== 'ansible') return [];
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.ansible-requires:Requires Ansible`, text(d.metadata['requiresAnsible'])],
    [$localize`:@@pkg.role.min-ansible:Minimum Ansible version`, text(d.metadata['minAnsibleVersion'])],
  ];
  return entries.filter((e) => e[1] !== '');
}

/**
 * The facts of a Terraform provider version (formats/terraform.md R-TF-013): the plugin protocols its manifest declares and the key ID
 * of Quader's signature over its SHA256SUMS, the ID Terraform and OpenTofu name when they verified it. A module has none beyond its files.
 */
export function terraformFacts(m: Record<string, unknown>): [string, string][] {
  if (m['kind'] !== 'provider') return [];
  const entries: [string, string][] = [
    [$localize`:@@pkg.meta.terraform-protocols:Plugin protocols`, strings(m['protocols']).join(', ')],
    [$localize`:@@pkg.meta.terraform-signed:Signed by key ID`, text(m['keyId'])],
  ];
  return entries.filter((e) => e[1] !== '');
}

/** One platform of a Terraform provider version: `<os>_<arch>`, its zip and the two hashes a lock file records of it. */
export interface TerraformPlatform {
  readonly platform: string;
  readonly file: string;
  readonly zh: string;
  readonly h1: string;
}

/**
 * The platforms of a Terraform provider version (formats/terraform.md R-TF-013), in the server's order: the zip of each, its `zh:` hash
 * (the SHA-256 that SHA256SUMS names) and its `h1:` hash, which `.terraform.lock.hcl` records. An entry without its platform is skipped.
 */
export function terraformPlatforms(m: Record<string, unknown>): TerraformPlatform[] {
  const list = m['kind'] === 'provider' && Array.isArray(m['platforms']) ? (m['platforms'] as unknown[]) : [];
  return list.flatMap((p): TerraformPlatform[] => {
    if (typeof p !== 'object' || p === null) return [];
    const r = p as Record<string, unknown>;
    const os = text(r['os']);
    const arch = text(r['arch']);
    return os === '' || arch === '' ? [] : [{ platform: `${os}_${arch}`, file: text(r['file']), zh: text(r['zh']), h1: text(r['h1']) }];
  });
}

/**
 * The links of a version: homepage, documentation, source and issue tracker, those it declares; one row under the facts line (R-UI-221).
 * The address of the licence stands beside the licence ({@link licenseLink}).
 */
export function metadataLinks(d: PackageVersion): MetadataLink[] {
  const m = d.metadata;
  const entries: [string, unknown][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, m['homepage']],
    // The Documentation tab of an Ansible collection holds its documentation; the link out is the collection's own site (Q-UI-245).
    [d.format === 'ansible' ? $localize`:@@pkg.meta.docs-site:Docs site` : $localize`:@@pkg.meta.documentation:Documentation`, m['documentationUrl']],
    [$localize`:@@pkg.meta.source:Source repository`, m['repositoryUrl']],
    [$localize`:@@pkg.meta.bugs:Issue tracker`, m['bugsUrl']],
  ];
  return entries.flatMap(([label, value]): MetadataLink[] =>
    typeof value === 'string' && value.trim() !== '' ? [{ label, text: value, href: safeHttpUrl(value) }] : [],
  );
}

/** The address of a version's licence (NuGet's `licenseUrl`), when it is http or https; the licence on the facts line links to it. */
export function licenseLink(m: Record<string, unknown>): string | null {
  const u = m['licenseUrl'];
  return typeof u === 'string' ? safeHttpUrl(u) : null;
}

/** A deprecation message of the version, or null. */
export function deprecationOf(m: Record<string, unknown>): string | null {
  const d = m['deprecated'];
  return typeof d === 'string' && d !== '' ? d : null;
}
