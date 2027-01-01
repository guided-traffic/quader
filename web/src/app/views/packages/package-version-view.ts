import { CleanupBadge } from './cleanup-badge';
import { DownloadLink } from '../../shared/download-link';
import { NamespaceOf } from './namespace-of';
import { DOCUMENT, DecimalPipe, NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import { ValueList, ValueTextView, aroundValue } from '../../shared/value-list';
import { Component, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { PackageDeliveryDecision, PackageDeprecation, PackageDocTree, PackageFile, PackageReadme, PackageSummary, PackageVersion, PackageVersionDocs, PackageYank } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { VulnerabilityVersionReport } from '../../api/vulnerabilities-api';
import { VulnerabilityReads } from '../../api/vulnerability-reads';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { FormatIconView } from '../../shared/format-icon';
import { FormatCatalog, formatName } from '../../core/format-names';
import { classLabel, isSystemOnly } from '../../features/repositories/repository-class';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { failureMayPass, noneOnRefusal } from '../../shared/none-on-refusal';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { PageHeader } from '../../shared/ui/page-header';
import { DeprecationMark, upstreamGoneTitle } from '../../shared/ui/deprecation-mark';
import { TabGroup, TabPage } from '../../shared/ui/tabs';
import { checkWaits, worstGrade } from '../../shared/vulnerability/grade-words';
import { barSeverityOf, blockedRepositories, PackageVulnerabilities } from '../vulnerabilities/package-vulnerabilities';
import { AnsibleContents } from './ansible-contents';
import { AnsibleDocs } from './ansible-docs';
import { TerraformDocs } from './terraform-docs';
import { TerraformInterface } from './terraform-interface';
import { TerraformModuleViews } from './terraform-module-views';
import { DebChangelog, DebCopyright, DebFiles } from './deb-contents';
import { PackageScripts } from './package-scripts';
import { scriptWords } from './script-words';
import { AnsibleRoleFacts, AnsibleRoleReadmeNote, platformReleases, roleFacts, rolePlatforms, roleRemote } from './ansible-role';
import { DeliveryNote } from './delivery-note';
import { vsxDependencies, vsxExtension, vsxLinks, vsxNamed } from './vsx-facts';
import { VsxExtensionView } from './vsx-extension';
import { formatSize } from '../../features/packages/format-size';
import { TimeAgo } from '../../shared/ui/time-ago';
import { ClientCommandMenu } from './client-command-menu';
import { StatusBadgeMenu } from './status-badge-menu';
import { BadgeHolder } from './status-badges';
import { VersionSwitch } from './version-switch';
import { clamavInstallNote, versionCommandFacts, withoutBlocked } from './version-command';
import { arrivalColumn, arrivalWord, contentShapeOf, leadsWithDocumentation } from '../repositories/content-shape';
import { EXTERNAL_REL, packageCommands, versionCommands } from '../../features/packages/package-links';
import { ImageDetails } from './image-details';
import { checksumStateHint, checksumStateText, goModule, goRequires } from './go-facts';
import { cargoCrate, cargoDependencies, cargoFeatures, cargoLinks } from './cargo-facts';
import { composerDependencies, composerLinks, composerMetadataLinks, composerPackage, composerSuggests } from './composer-facts';
import { MavenFileRow, mavenDependencies, mavenEarlierBuilds, mavenFacts, mavenFiles, mavenLicenseUrl, mavenLinks, mavenRelocation } from './maven-facts';
import { MavenBuildsBlock } from './maven-builds';
import { PackageMoved } from './package-moved';
import { ChartDependency, ImagePart, chartImages, chartOf, chartProvenanceStored, chartValues, heldReason, imageFact, imageFactList, imageLinks, imageParts, kindWord } from './image-facts';
import { CodeWindow } from '../../shared/code/code-window';
import { PackageReadmeView } from './package-readme';
import { distTagsOf } from './package-versions-model';
import { DistTags } from './dist-tags';
import { GradeLabel } from '../../shared/vulnerability/grade';
import {
  DependencyGroup,
  ansibleDependencies,
  ansibleFacts,
  debFacts,
  debLongDescription,
  rpmChangelog,
  rpmDependencies,
  rpmFacts,
  debRelations,
  debSource,
  deprecationReasonText,
  dependencyNames,
  heldNames,
  imageFacts,
  licenseLink,
  chocolateyLinks,
  metadataLinks,
  pypiDependencies,
  pypiFacts,
  pypiLinks,
  npmDependencies,
  npmFacts,
  nugetDependencies,
  nugetFacts,
  nugetFrameworks,
  nugetRepository,
  nugetSymbols,
  revisionLinks,
  runNotes,
  releaseNotes,
  strings,
  terraformFacts,
  terraformPlatforms,
  type ImagePlatform,
} from './version-metadata';
import { TerraformPlatforms } from './terraform-platforms';
import { DependencyList, VersionLinks } from './version-facts';
import { NoAccess, isNoAccess } from '../../shared/no-access';
import { ChartImagesBlock } from './chart-images';
import { LayerFiles, listsFiles } from './layer-files';
import { UsedBy } from './used-by';
import { PackageTags } from './package-tags';
import { VersionSize } from './version-size';
import { VersionUnread } from './version-unread';
import { NoValue } from '../../shared/ui/no-value';
import { MalwareMark, malwareColumn } from '../../shared/malware/malware-mark';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { REPOSITORIES_SHOWN } from '../../core/repositories-shown';
import { malwareReasonText } from '../../shared/malware/malware-words';
import { MalwareStatus, MalwareSummary } from '../../api/malware-api';
import { SignatureGateRefusedReason, SignatureGateReason, SignatureStatus } from '../../api/signatures-api';
import { contentPath, repositoryOfContent, splitRef } from '../../api/refs';
import { SignatureReads } from '../../api/signature-reads';
import {
  CONAN_DELETE_ACT,
  ConanDeleteActInputs,
  FILE_LINK_ACT,
  FileLinkActInputs,
  GATE_ACT,
  GateActInputs,
  SIGNATURE_ADD_ACT,
  SignatureAddActInputs,
  MODEL_DOWNLOADING,
  VERSION_IMPORT_LOG,
  VERSION_PROPERTIES,
  VersionPropertiesInputs,
} from '../acts';
import { MODEL_FORMAT, isDataset, modelMove, rowsText } from './model-commit';
import { commitName, refsOf, summaryOf } from './commit-name';
import { formatTime } from '../../shared/time-format';
import { filesCommands } from '../../core/project-links';
import { HashDetails, HashFact, checksumsOf, digestFact, gitBlobFact, sha1Fact, sha256Fact, fileNameFact, realNameOf } from '../../shared/ui/hash-details';
import { commitTagFact, commitTagName, commitTagsOf, isCommitTag, splitCommitTags } from '../../shared/commit-tag';
import { apkDependencies, apkFacts, apkFileHashes } from './apk-facts';
import { condaDependencies, condaFacts, condaFileHashes, condaFileRows, condaFilesCut, condaLinks } from './conda-facts';
import { rubygemsDependencies, rubygemsDescription, rubygemsFacts, rubygemsLinks, rubygemsYankedFiles } from './rubygems-facts';
import { KeptText, pubDependencies, pubFacts, pubLinks, pubRequires, pubText } from './pub-facts';
import { hexDependencies, hexDocsPath, hexFacts, hexFileHashes, hexLinks, hexRequires } from './hex-facts';
import { KeptTextBlock } from './kept-text';
import { MaskedNote } from './masked-note';
import { CondaUnverifiedMark } from './conda-unverified-mark';
import { cranDependencies, cranDescription, cranFacts, cranFileHashes, cranFileRows, cranLinks, cranPlatformName, cranRequires } from './cran-facts';
import {
  ConanBinaryRow,
  ConanPending,
  ConanRevision,
  conanDependencies,
  conanFacts,
  conanLinks,
  conanBinaryManifest,
  conanPartPath,
  conanPendingPath,
  conanRecipeManifest,
  conanRevisionFiles,
  conanRevisions,
  conanSigned,
  conanUnchecked,
  conanVersionPath,
  configurationName,
} from './conan-facts';
import { ConanSignatureMark } from './conan-signature-mark';
import { ConanUncheckedMark } from './conan-unchecked-mark';
import { ModelFileRow, modelFiles } from './model-files';
import { modelFactsOf } from './model-facts';
import { wasmOf, wasmWord } from './wasm-facts';
import { EarlierImagesBlock, earlierImagesOf } from './earlier-images';
import { PypiFileKind, PypiFileRow, pypiFiles } from '../../features/packages/pypi-files';
import { OllamaModelSections, cloudText, ollamaModelOf, ollamaPart } from './ollama-model';
import { gateReasonWord } from '../signatures/gate-words';
import { SignatureBadge } from '../signatures/signature-badge';
import { hasSignatureBadge, schemeWords } from '../signatures/signature-words';
import { VersionSignatures } from './version-signatures';
import { isSystemRepositoryName, systemRepositoryNames, upstreamName, CLAMAV_KEY } from '../../core/upstream-project';
import { systemClosed } from '../../core/system-clients';
import { live, refreshResource, renewing, slowingWhile } from '../../core/live-refresh';
import { Disclosure } from '../../shared/ui/disclosure';
import {
  ClamavState,
  ageDays,
  ageOldText,
  clamavFacts,
  isOutdated,
  outdatedBadge,
  outdatedNote,
  stateText,
  verificationText,
} from './clamav-definitions';
import { Loading } from '../../shared/ui/loading';
import { Help } from '../../shared/ui/help';
import { Count } from '../../shared/ui/figure';
import { formatCount } from '../../shared/format-count';
import { FormatName, perFormat, unnamedFormat } from '../../shared/per-format';
import { fileSizeHelp } from '../../shared/file-size';
import { fileTitle } from '../../shared/blob-name';

/** Two answers name the same version. */
function sameVersion(a: { id: string; version: string } | undefined, b: { id: string; version: string } | undefined): boolean {
  return a === b || (!!a && !!b && a.id === b.id && a.version === b.version);
}

export type VersionTab =
  | 'vulnerabilities'
  | 'documentation'
  | 'contents'
  | 'readme'
  | 'values'
  | 'inputs'
  | 'submodules'
  | 'examples'
  | 'files'
  | 'signatures'
  | 'details'
  | 'changelog'
  | 'import-log'
  | 'model';

/**
 * What a version's README tab is, for every format by one rule (R-UI-218, Q-UI-1245, Q-UI-2156): `none` where the page offers no tab
 * (the application shows no documentation; an Ansible collection, whose README is its documentation's first page; a format that does
 * not lead with its documentation and a version without a README), `empty` where the tab stands and says only that there is no README,
 * which the page does not open on, and `content` where it shows a README, or a role's note why it has none yet (R-ANS-056). A README
 * the version names but the server answers none for (`readme` null: a file the package does not hold, one beyond its limits, one of
 * nothing but white space) is `empty`, as a version that names none; while the README is read, or after its read failed, the tab is
 * `content`.
 */
export function readmeTabOf(
  v: { readonly format: string; readonly hasReadme: boolean } | null | undefined,
  o: { readonly documentation: boolean; readonly leads: boolean; readonly role: boolean; readonly readme: PackageReadme | null | undefined },
): 'none' | 'empty' | 'content' {
  if (!v || !o.documentation) return 'none';
  if (o.role) return 'content';
  if (v.format === 'ansible' || (!v.hasReadme && !o.leads)) return 'none';
  return v.hasReadme && o.readme !== null ? 'content' : 'empty';
}

/** The content routes of the system repositories, `/api/v1/projects/upstream/repositories/<key>/content/` (R-API-025, Q-UI-898). */
const SYSTEM_CONTENT = systemRepositoryNames().map((name) => contentPath(name, ''));
/**
 * Whether a format's dependencies name packages of the same format, which the block links where a repository that holds the version
 * holds them.
 */
const LINKED_DEPENDENCIES: Readonly<Record<FormatName, boolean>> = {
  npm: true,
  nuget: true,
  ansible: true,
  deb: true,
  // An image names no other image, and a chart's dependency names an address, of this installation or not: the names are shown, not linked.
  // A chart has the section **Used by** all the same (`usedBy`, formats/oci.md Q-OCI-13060).
  oci: false,
  generic: false,
  clamav: false,
  terraform: false,
  huggingface: false,
  ollama: false,
  pypi: true,
  // A chart's dependency names a chart of a chart repository, unless it is at an oci:// address or in a folder (formats/helm.md R-HELM-022).
  helm: true,
  // A require line names a module, which a Go repository holds by its path (formats/go.md R-GO-020).
  go: true,
  // A dependency names groupId:artifactId, which a Maven repository holds by that name (formats/maven.md R-MVN-023).
  maven: true,
  // A relation names a package as often as a shared library or a command (`so:`, `cmd:`), and no index of who uses whom is kept
  // (formats/alpine.md R-APK-022): the names are shown, not linked.
  apk: false,
  // A depends or constrains entry names a package of the channels, which a Conda repository holds by that name; a virtual package
  // (`__glibc`) is held nowhere and stays text (formats/conda.md R-CONDA-022, R-CONDA-023).
  conda: true,
  // A requirement names a capability (a file, a library, what a package provides), not a package of the format (formats/rpm.md R-RPM-026).
  rpm: false,
  // A dependency names a crate, which a Cargo repository holds by its canonical name (formats/cargo.md R-CARGO-023).
  cargo: true,
  // A require names a package, which a Composer repository holds by its name in lower case; a platform package (php, ext-…) is held
  // nowhere and stays text (formats/composer.md R-COMPOSER-025, R-COMPOSER-026).
  composer: true,
  // A dependency names a gem, which a RubyGems repository holds by its name as written (formats/rubygems.md R-GEMS-003).
  rubygems: true,
  // A dependency names a package, which a pub repository holds by its name as written (formats/pub.md R-PUB-003).
  pub: true,
  // A requirement names a recipe, which a Conan repository holds by its name (formats/conan.md R-CONAN-003, R-CONAN-027).
  conan: true,
  // A dependency names an R package, which a CRAN repository holds by its name as written; one of R's base packages is held nowhere and
  // stays text (formats/cran.md R-CRAN-024, R-CRAN-025).
  cran: true,
  // An extension's dependencies and pack stand in the extension's block of its page (formats/vsx.md R-VSX-025); nothing reads the other
  // direction yet, so **Used by** would say that nothing uses it.
  vsx: false,
  // A requirement names a package, which a Hex repository holds by its name as written (formats/hex.md R-HEX-003, R-HEX-023).
  hex: true,
};
/** The formats whose versions may be Helm charts, which show the same chart blocks (Q-UI-2030). */
const CHART_FORMATS: ReadonlySet<string> = new Set(['oci', 'helm']);

/**
 * A chart's dependency in the one block of dependencies (R-UI-221): its name, a link where it names a chart of a chart repository that a
 * repository holding the version holds, then its range, its repository, the alias its templates use and the value that switches it on.
 */
function chartDependency(d: ChartDependency): { name: string; written: string; qualifiers: string } {
  const qualifiers = [
    d.range,
    d.repository,
    d.alias !== '' ? $localize`:@@pkg.chart.dep.alias:as ${d.alias}:alias:` : '',
    d.condition !== '' ? $localize`:@@pkg.chart.dep.condition:when ${d.condition}:condition:` : '',
  ].filter((q) => q !== '');
  return { name: d.chartRepository ? d.name : '', written: d.name, qualifiers: qualifiers.join(' · ') };
}

/** How many dependencies of a version the read asks about; a name past the bound stays text. */
const MAX_DEPENDENCY_LOOKUPS = 60;

/** The number on the tab **Contents**: what the collection's version contains (R-UI-062, R-UI-300). */
function contentsCount(n: number): Count {
  return { value: n, tip: n === 1 ? $localize`:@@pkg.tab.contents-count-one:1\u00a0entry in this version` : $localize`:@@pkg.tab.contents-count:${formatCount(n)}:count:\u00a0entries in this version` };
}

/** How many of the newest versions the switch in the head lists before its link to all of them (Q-UI-1243). */
export const SWITCH_VERSIONS = 10;
/** The content route of `upstream/clamav`, whose files are downloaded while ClamAV definition updates is on (R-UI-194). */
const CLAMAV_CONTENT = contentPath(upstreamName(CLAMAV_KEY), '');

interface TabEntry {
  readonly id: VersionTab;
  readonly label: string;
  /** Shown in the strip as a neutral badge after the label (the Contents tab, R-UI-062). */
  readonly count?: Count;
}

/**
 * The view of one version (R-UI-111, R-UI-223, the owner's walk of 2026-11-18): `/packages/{format}/{name…}@{version}`, an address of its
 * own that can be linked and sent; for a format whose packages lead with their documentation (R-UI-218: Ansible Galaxy, npm, NuGet) the
 * package's own address `/packages/{format}/{name…}` is this page of its newest version (`version` absent: the package's
 * `latestVersion`, the highest that is no pre-release, Q-UI-1242). The header names the package and the version with its tags and its
 * facts (published, size or that it is not known, the last download by a client, the downloads, licences; R-API-079, R-API-080) and its
 * vulnerabilities in one statement (R-UI-112); at its right the switch between the versions where the format leads with its
 * documentation (Q-UI-1243) and the button with the format's client verb that opens the clients' commands (Q-UI-1241), or the note
 * why no client can install the version. The tabs: **Vulnerabilities** (a grade card per repository and the open findings at the page's
 * width, R-VULN-023), the documentation of an Ansible collection (R-UI-060), **README**, **Files**, **Details** (the format's
 * metadata and the repositories that hold the version) and an Ansible collection's **Import log**. The open tab is the `tab`
 * parameter; a format that leads with its documentation shows it first and opens on it where the version carries one (Q-UI-1245),
 * else the first tab is Vulnerabilities where the version is graded, else its documentation (Q-UI-456).
 *
 * A view (R-UI-223): it reads through `PackageReads` and `VulnerabilityReads`, takes `signedIn` as an input and acts nowhere. The page
 * that composes it projects the acts of the head (`[versionActs]`, the menu of the deprecation and the yank) and their refusals above the tabs
 * (`[versionNotices]`), and provides the places of views/acts.ts: the signature gate's release in a refused artifact's banner and the
 * tab Import log. It tells the page the package it opened (`packageOpened`) and the version it shows (`versionShown`).
 */
@Component({
  selector: 'quader-package-version-view',
  imports: [
    CleanupBadge,
    CondaUnverifiedMark,
    ConanSignatureMark,
    ConanUncheckedMark,
    DeprecationMark,
    EarlierImagesBlock,
    MavenBuildsBlock,
    PackageMoved,
    HashDetails,
    Help,
    Loading,
    StatusBadgeMenu,
    ValueTextView,
    ValueList,
    NamespaceOf,
    TimeAgo,
    DecimalPipe,
    RouterLink,
    TabGroup,
    TabPage,
    PageHeader,
    CopyButton,
    ImageDetails,
    CodeWindow,
    DataTable,
    ErrorNotice,
    NoAccess,
    FormatIconView,
    ClientCommandMenu,
    VersionSwitch,
    PackageReadmeView,
    KeptTextBlock,
    MaskedNote,
    AnsibleRoleFacts,
    TerraformPlatforms,
    AnsibleRoleReadmeNote,
    DeliveryNote,
    VersionUnread,
    VsxExtensionView,
    AnsibleContents,
    AnsibleDocs,
    TerraformDocs,
    TerraformInterface,
    TerraformModuleViews,
    NgComponentOutlet,
    DebChangelog,
    DebCopyright,
    PackageScripts,
    DebFiles,
    PackageVulnerabilities,
    GradeLabel,
    VersionSize,
    NoValue,
    DownloadLink,
    MalwareMark,
    NgTemplateOutlet,
    SignatureBadge,
    VersionSignatures,
    Disclosure,
    TimePipe,
    DistTags,
    DependencyList,
    ChartImagesBlock,
    LayerFiles,
    UsedBy,
    PackageTags,
    VersionLinks,
    OllamaModelSections,
  ],
  templateUrl: './package-version-view.html',
  styleUrl: './package-version-view.scss',
})
export class PackageVersionView {
  private readonly api = inject(PackageReads);
  private readonly signatureReads = inject(SignatureReads);
  private readonly vulnerabilityApi = inject(VulnerabilityReads);
  private readonly router = inject(Router);

  /** Route parameters: the project, then the matcher's format, name and version. */
  readonly project = input.required<string>();
  readonly format = input.required<string>();
  /** Whether the name's namespace links to its page; false where the application has none (the Bastion's, Q-UI-1443). */
  readonly namespaceLinks = input(true);
  /**
   * Whether the section Used by is offered; false where the application reads no package's dependents (the Bastion's catalogue holds
   * no such document, Q-UI-1446), which would stand as a failure in place of the section.
   */
  readonly dependents = input(true);
  /**
   * Whether the application has download figures; false where it has none (the Bastion's catalogue carries no download count and no
   * time of a last download, Q-BAS-358): no column Last download, no count, no "never" (Q-UI-1449).
   */
  readonly downloads = input(true);
  /** Whether a finding's identifier links to its advisory's page; false where the application has none (the Bastion's, Q-UI-1450). */
  readonly advisoryLinks = input(true);
  /**
   * Whether the application shows the documentation a version carries: its README, an Ansible collection's documentation and contents,
   * a Debian package's changelog and copyright. False at a Bastion whose documentation is switched off (bastion.md R-BAS-126, R-UI-232):
   * those tabs are gone at once, before the catalogue drops their documents, and the version opens on its first other tab.
   */
  readonly documentation = input(true);
  /** The format's name in the header, never its key (R-UI-006): **OCI (Docker)**, not `oci`. */
  protected readonly formatName = formatName(() => this.format());
  readonly name = input.required<string>();
  /** The version of the address; absent on a package's own address, which shows its newest version (R-UI-218, Q-UI-1242). */
  readonly version = input<string | undefined>();
  /** Query parameters: the open tab, the open page of the Documentation tab and its search text (R-UI-060), the severity filter. */
  readonly tab = input<string | undefined>();
  readonly doc = input<string | undefined>();
  readonly q = input<string | undefined>();
  readonly severity = input<string | undefined>();
  /**
   * The reader has a session: a visitor without one reads the tab Vulnerabilities from the report's own findings, each linking to its
   * advisory, and is offered no link into a screen that needs a session (R-UI-224).
   */
  readonly signedIn = input.required<boolean>();
  /** A refused read of the version (404, 403) shows a signed-in reader the no-access state (R-UI-003, Q-UI-1812). */
  protected readonly noAccess = (f: Parameters<typeof isNoAccess>[0]): boolean => this.signedIn() && isNoAccess(f);
  /** The package the view opened, once it has answered and whenever it answers anew: the page records it (R-UI-007). */
  readonly packageOpened = output<PackageSummary>();
  /** The version the view shows, null until it has answered: the page's acts are about it. */
  readonly versionShown = output<PackageVersion | null>();

  protected readonly summary = resource({
    params: () => ({ format: this.format(), name: this.name() }),
    loader: ({ params }) => this.api.lookup(params.format, params.name),
  });
  protected readonly pkg = computed(() => valueOf(this.summary));
  /** The version shown: the address's, or the package's newest (Q-UI-1242); null until the package has answered. */
  protected readonly shown = computed(() => this.version() ?? this.pkg()?.latestVersion ?? null);
  /** The format's packages lead with their documentation (R-UI-218): it comes first, and the head switches between the versions. */
  protected readonly leads = computed(() => leadsWithDocumentation(this.format()));
  /** The documentation comes first (R-UI-218): where the format leads with it and the application shows it. */
  private readonly docsFirst = computed(() => this.leads() && this.documentation());
  protected readonly details = resource({
    params: () => {
      const id = valueOf(this.summary)?.id;
      const version = this.shown();
      return id && version ? { id, version } : undefined;
    },
    loader: ({ params }) => this.api.version(params.id, params.version),
  });
  protected readonly detail = computed(() => valueOf(this.details));
  /** A remote renews the upstream's page of the version, or did at the read before (`renewing`, Q-UI-2206). */
  private readonly renewal = renewing(() => this.detail(), (d) => d.refreshing);
  /**
   * The README's version, equal by value: the page reads the version again while it is open (R-UI-213), and a new answer of the same
   * version must not ask for its README again.
   */
  private readonly readmeKey = computed(
    () => {
      const d = this.detail();
      // The README of an Ansible collection is the first page of its Documentation tab (R-UI-060), not a tab of its own; a role's is
      // its own tab, the first of its page (R-ANS-056).
      return d?.hasReadme && this.documentation() && (d.format !== 'ansible' || roleFacts(d) !== null)
        ? { id: d.packageId, version: d.version }
        : undefined;
    },
    { equal: sameVersion },
  );
  protected readonly readme = resource({
    params: () => this.readmeKey(),
    loader: ({ params }) => this.api.readme(params.id, params.version),
  });

  /**
   * What the scanning says of the version in every readable repository (R-VULN-023). The page works without it: a refusal (no
   * scanning on this replica, a reader who may not ask) leaves no tab, no grade and no banner, and no error. A failure that may pass is
   * shown and read again (R-UI-216): swallowed, the page hid the tab, the grade and the banner "Blocked in" until a reload.
   */
  protected readonly vulnerabilities = resource({
    params: () => {
      const id = valueOf(this.summary)?.id;
      const version = this.shown();
      return id && version ? { id, version } : undefined;
    },
    loader: ({ params }): Promise<VulnerabilityVersionReport | null> =>
      noneOnRefusal(this.vulnerabilityApi.versionReport(params.id, params.version)),
  });
  protected readonly vulnerabilityReport = computed(() => valueOf(this.vulnerabilities) ?? null);
  /** The version's grade, the worst of its repositories (R-VULN-038, Q-UI-375): the same grade the row of the versions table shows. */
  protected readonly grade = computed(() => worstGrade((this.vulnerabilityReport()?.repositories ?? []).map((r) => r.grade)));
  /** The link the grade's details end with: the tab of the version's findings, on this page (Q-UI-1538). */
  protected readonly findingsTab = { commands: [], query: { tab: 'vulnerabilities' } } as const;
  protected readonly blockedIn = computed(() => blockedRepositories(this.vulnerabilityReport()));
  protected readonly severityFilter = computed(() => barSeverityOf(this.severity()));

  /**
   * What `metadata.docs` of the version announces (R-UI-060): absent for a format without documentation and for a caller who may not
   * read the wiki of the repository (R-ANS-037, Q-UI-244), and then there is no Documentation tab and no request.
   */
  protected readonly docsAnnouncement = computed<PackageVersionDocs | null>(() => {
    const d = this.detail();
    return d?.format === 'ansible' ? (d.metadata.docs ?? null) : null;
  });
  /**
   * The Documentation tab is there when the state is not none, or the version has a README or a changelog: in the state none the tab
   * shows the README and the changelog without a tree (R-UI-060).
   */
  private readonly docsAnnounced = computed(() => {
    if (!this.documentation()) return false;
    const a = this.docsAnnouncement();
    return a !== null && (a.state !== 'none' || this.detail()?.hasReadme === true || a.changelog);
  });
  protected readonly docsNone = computed(() => this.docsAnnounced() && this.docsAnnouncement()?.state === 'none');
  /**
   * What `metadata.providerDocs` of a Terraform provider version announces (R-TF-023): absent without documentation and for a caller who
   * may not read the wiki of the repository, and then there is no Documentation tab and no request.
   */
  protected readonly providerDocs = computed(() => {
    const d = this.detail();
    return d?.format === 'terraform' && this.documentation() ? (d.metadata.providerDocs ?? null) : null;
  });
  /**
   * The views of a Terraform module version's submodules and examples that `metadata.moduleDocs` names (R-TF-022): wiki content, absent
   * without documentation and for a caller who may not read the wiki of the repository, and then there is no tab for them.
   */
  protected readonly moduleViews = computed(() => {
    const d = this.detail();
    return d?.format === 'terraform' && this.documentation() ? (d.metadata.moduleDocs?.views ?? []) : [];
  });
  private readonly moduleViewCount = (kind: 'module' | 'example') => this.moduleViews().filter((v) => v.kind === kind).length;
  /** What a Terraform module version's root declares in its .tf files (R-TF-022, Q-TF-90): wiki content as its views are. */
  protected readonly moduleInterface = computed(() => {
    const d = this.detail();
    return d?.format === 'terraform' && this.documentation() ? (d.metadata.moduleDocs?.interface ?? null) : null;
  });
  /** The tab Import log the page provides (R-UI-063, views/acts.ts); none in an application without the main installation's acts. */
  protected readonly importLog = inject(VERSION_IMPORT_LOG, { optional: true });
  /** The local repository that holds the version: the Import log tab reads its tasks (R-UI-063). */
  protected readonly localRepository = computed(() => {
    const d = this.detail();
    return d?.format === 'ansible' && this.importLog?.offered() ? (d.repositories.find((r) => r.class === 'local')?.key ?? null) : null;
  });

  /** What the README tab is (Q-UI-2156): offered or not, and whether the page may open on it. */
  private readonly readmeTab = computed(() =>
    readmeTabOf(this.detail(), {
      documentation: this.documentation(),
      leads: this.leads(),
      role: roleFacts(this.detail()) !== null,
      readme: this.readme.hasValue() ? this.readme.value() : undefined,
    }),
  );

  /** Every tab the version could show, in their order (Q-UI-456). */
  private readonly announcedTabs = computed<readonly TabEntry[]>(() => {
    const d = this.detail();
    const announcement = this.docsAnnouncement();
    const vulnerabilities: TabEntry[] =
      this.vulnerabilityReport() !== null ? [{ id: 'vulnerabilities', label: $localize`:@@pkg.tab.vulnerabilities:Vulnerabilities` }] : [];
    // A graded version opens on its vulnerabilities; one that is not scanned opens on what it is, and the tab says why it is not. A
    // format that leads with its documentation shows it first (R-UI-218): its README tab stands even where the version has none, and
    // says so (Q-UI-1245).
    const gradedFirst = this.grade() !== null && this.grade()?.grade !== 'N/A';
    // A role's README tab is there before its README is: it says why there is none yet (R-ANS-056). A model's README is its model card,
    // a dataset's its dataset card, and its tab says so (formats/huggingface.md R-HF-018, R-HF-049).
    const readmeLabel =
      d?.format !== MODEL_FORMAT
        ? $localize`:@@pkg.tab.readme:README`
        : isDataset(d.format, d.name)
          ? $localize`:@@pkg.tab.dataset-card:Dataset card`
          : $localize`:@@pkg.tab.model-card:Model card`;
    const readme: TabEntry[] = this.readmeTab() !== 'none' ? [{ id: 'readme', label: readmeLabel }] : [];
    // A role opens on its README; its documentation is the one page of its entry points, so there is no list of contents (R-ANS-056).
    const role = this.role() !== null;
    const readmeFirst = this.docsFirst() || role;
    // An Ollama tag opens on what a person reads of its model, or on the models of its list (formats/ollama.md R-OLL-018).
    const ollama = this.ollama();
    const model: TabEntry[] =
      ollama === null
        ? []
        : [{ id: 'model', label: ollama.kind === 'list' ? $localize`:@@pkg.tab.ollama-models:Models` : $localize`:@@pkg.tab.ollama-model:Model` }];
    return [
      ...model,
      ...(readmeFirst ? readme : []),
      ...(gradedFirst ? vulnerabilities : []),
      ...(this.docsAnnounced() || this.providerDocs() !== null
        ? [{ id: 'documentation' as const, label: $localize`:@@pkg.tab.documentation:Documentation` }]
        : []),
      ...(this.docsAnnounced() && announcement?.state !== 'none' && !role
        ? [
            {
              id: 'contents' as const,
              label: $localize`:@@pkg.tab.contents:Contents`,
              ...(announcement?.entries !== undefined ? { count: contentsCount(announcement.entries) } : {}),
            },
          ]
        : []),
      ...(readmeFirst ? [] : readme),
      // A Terraform module's inputs and outputs, then its submodules and examples, each with its README (R-TF-022). The two lists
      // carry no count in the strip: the list shows it, and eight tabs of a module version in German fit at 1,024 px only without.
      ...(this.moduleInterface() !== null ? [{ id: 'inputs' as const, label: $localize`:@@pkg.tab.inputs:Inputs` }] : []),
      ...(this.moduleViewCount('module') > 0 ? [{ id: 'submodules' as const, label: $localize`:@@pkg.tab.submodules:Submodules` }] : []),
      ...(this.moduleViewCount('example') > 0 ? [{ id: 'examples' as const, label: $localize`:@@pkg.tab.examples:Examples` }] : []),
      // A Helm chart's values.yaml, its documentation beside the README (R-OCI-042).
      ...(this.chartValues() ? [{ id: 'values' as const, label: $localize`:@@pkg.tab.values:Values` }] : []),
      // A Conan version's files are its recipe revisions' (formats/conan.md R-CONAN-026): the tab names what it lists.
      {
        id: 'files',
        label: this.conanRevisions() !== null ? $localize`:@@pkg.tab.revisions:Revisions` : $localize`:@@pkg.tab.files:Files`,
      },
      // The details of the signatures while the installation checks them (R-SIG-035): the member is absent while they are off.
      ...(d?.signatures !== undefined ? [{ id: 'signatures' as const, label: $localize`:@@pkg.tab.signatures:Signatures` }] : []),
      { id: 'details', label: $localize`:@@pkg.tab.details:Details` },
      // The changelog of a Debian package file (R-DEB-039, Q-UI-1272): a detail, after the facts.
      // The CHANGELOG kept of a pub package's archive stands in the same tab (formats/pub.md R-PUB-026, Q-PUB-56).
      ...((d?.format === 'deb' && this.documentation()) || this.pubChangelog() ? [{ id: 'changelog' as const, label: $localize`:@@pkg.tab.changelog:Changelog` }] : []),
      ...(gradedFirst ? [] : vulnerabilities),
      ...(this.localRepository() !== null ? [{ id: 'import-log' as const, label: $localize`:@@pkg.tab.import-log:Import log` }] : []),
    ];
  });
  /** Whether the tab that is open needs the tree: asked of the announced tabs, so the tree is requested only when its tab is shown. */
  private readonly wantsDocs = computed(() => {
    // A Terraform provider's documentation is no tree: its tab reads its own index (R-TF-023).
    if (!this.docsAnnounced()) return false;
    const tabs = this.announcedTabs();
    const first = tabs.find((t) => t.id !== 'readme' || this.readmeTab() === 'content')?.id;
    const open = tabs.find((t) => t.id === this.tab())?.id ?? first;
    // In the state none the tree is read only for the changelog it names with its source (R-UI-060).
    return (open === 'documentation' || open === 'contents') && (!this.docsNone() || this.docsAnnouncement()?.changelog === true);
  });
  private readonly docsKey = computed(() => {
    const d = this.detail();
    return d ? `${d.packageId}@${d.version}` : null;
  });
  /** The version whose tree was asked for: the tree is read once per version and kept while the user looks at another tab. */
  private readonly docsAsked = signal<string | null>(null);
  private readonly docsVersion = computed(
    () => {
      const d = this.detail();
      return d && this.docsAsked() === this.docsKey() ? { id: d.packageId, version: d.version } : undefined;
    },
    { equal: sameVersion },
  );
  protected readonly docs = resource({
    params: () => this.docsVersion(),
    loader: ({ params }) => this.api.docs(params.id, params.version),
  });
  /** The whole tree; null while it loads, and after a refusal (then the tabs are gone). */
  protected readonly docsTree = computed<PackageDocTree | null>(() => valueOf(this.docs) ?? null);
  private readonly docsGone = computed(() => this.docs.hasValue() && this.docs.value() === null);
  /** The tree's failure, kept while its tab reads it again (R-UI-216). */
  protected readonly docsFailure = failureOf(this.docs);

  /**
   * What Quader read from a Debian package file of the version (R-DEB-039): the changelog, the copyright and the first page of the
   * files. Read once per version and again with the page while the reader has not run yet (R-UI-213).
   */
  private readonly debKey = computed(
    () => {
      const d = this.detail();
      return d?.format === 'deb' ? { id: d.packageId, version: d.version } : undefined;
    },
    { equal: sameVersion },
  );
  protected readonly debContents = resource({
    params: () => this.debKey(),
    loader: ({ params }) => this.api.contents(params.id, params.version, { limit: 100 }),
  });
  protected readonly debContentsValue = computed(() => valueOf(this.debContents) ?? null);
  protected readonly debContentsFailure = failureOf(this.debContents);
  /** What the format says of the scripts of its package files (R-UI-221), null for one whose scripts Quader does not keep. */
  protected readonly scriptWords = computed(() => scriptWords(this.format(), this.detail()?.name ?? this.name()));
  /** The names of the version's scripts, null while they are not known. */
  protected readonly scriptNames = computed(() => {
    const runs = this.detail()?.runs;
    return runs ? (runs.find((r) => r.kind === this.scriptWords()?.run)?.names ?? []) : null;
  });
  /** The version that was read again after its contents were there. */
  private readonly debRead = signal('');
  /**
   * The reader of a Debian package file has not run yet, or the version was read before it ran: the note under the links and the facts
   * name its scripts from the version's own answer, which is read once more. Names still missing then are of a file it could not read.
   */
  private readonly debReading = computed(() => {
    const c = this.debContentsValue();
    return !!c && (c.state === 'pending' || (this.scriptNames() === null && this.debRead() !== this.shownVersion()));
  });

  protected readonly tabs = computed<readonly TabEntry[]>(() =>
    this.docsGone() ? this.announcedTabs().filter((t) => t.id !== 'documentation' && t.id !== 'contents') : this.announcedTabs(),
  );
  /** The version the page shows, by value. */
  private readonly shownVersion = computed(() => `${this.format()}\n${this.name()}\n${this.shown() ?? ''}`);
  /**
   * The tab the page opens on: the first, but a README tab that says only that there is none (Q-UI-1245, Q-UI-2156): a version without
   * a README, or one whose README the server answers none for, opens on its first tab with content. A role opens on its README tab all
   * the same, whose note says why it has none yet and how a role is published (R-ANS-056, Q-ANS-111).
   */
  private readonly firstTab = computed(() => this.tabs().find((t) => t.id !== 'readme' || this.readmeTab() === 'content')?.id);
  /**
   * The tab the page opened on without a tab in its address, fixed once the version and its scanning have answered: the page reads
   * the version again while it is open (R-UI-213), and a scan that finishes meanwhile adds the tab Vulnerabilities in front, which
   * must not switch the tab the person reads.
   */
  private readonly landingTab = signal<{ readonly key: string; readonly id: VersionTab } | null>(null);
  protected readonly activeIndex = computed(() => {
    const landing = this.landingTab();
    const wanted = this.tab() ?? (landing?.key === this.shownVersion() ? landing.id : this.firstTab());
    const i = this.tabs().findIndex((t) => t.id === wanted);
    return i < 0 ? 0 : i;
  });
  /**
   * The tab that is open. The strip creates the content of every tab with the screen and shows one of them, so a tab that reads
   * from the server on its own (the documentation tabs, the import log, the findings) is drawn only while it is the open one.
   */
  protected readonly activeTab = computed(() => this.tabs()[this.activeIndex()]?.id);


  /**
   * The page's title: the package and the version, as a reader names it; a model's commit by its branches and tags, never by its hash,
   * which is a fact of the Details tab (R-UI-283, formats/huggingface.md R-HF-014).
   */
  protected readonly heading = computed(() => `${this.pkg()?.name ?? this.name()} ${this.versionName() ?? ''}`.trimEnd());
  /**
   * The version as a reader names it: a model's commit by commitName once its details are read, an image's tag that is a hash by the
   * time it was pushed or fetched (Q-OCI-356), every other version as it is written.
   */
  readonly versionName = computed(() => {
    const shown = this.shown();
    if (this.format() === 'oci' && shown && isCommitTag(shown)) return commitTagName(this.detail()?.publishedAt);
    if (this.format() !== MODEL_FORMAT) return shown;
    const d = this.detail();
    return d ? commitName(refsOf(d.metadata), this.committedAt(), d.publishedAt, summaryOf(d.metadata)) : null;
  });
  /**
   * What the README tab says where it shows none: a model's tab is its model card, a dataset's its dataset card, so the sentence names the
   * card and the commit (formats/huggingface.md R-HF-018, R-HF-049, Q-HF-125).
   */
  protected readonly noReadme = computed(() =>
    this.format() !== MODEL_FORMAT
      ? $localize`:@@pkg.readme.none:This version has no README to show.`
      : isDataset(this.format(), this.detail()?.name ?? this.name())
        ? $localize`:@@pkg.readme.no-dataset-card:This commit has no dataset card to show.`
        : $localize`:@@pkg.readme.no-model-card:This commit has no model card to show.`,
  );
  /** The whole hash of the model's commit the page shows, a fact of its Details with its copy action; null for another format. */
  protected readonly commit = computed(() => (this.format() === MODEL_FORMAT ? this.shown() : null));
  protected readonly copyCommit = $localize`:@@pkg.ver.copy-commit:Copy commit hash`;
  /** The branches and tags that name the commit now ("main, v1.0"), else the ref it was stored through ("formerly main"); null for none. */
  protected readonly commitRefsText = computed(() => {
    const refs = refsOf(this.detail()?.metadata);
    return refs.length === 0 ? null : commitName(refs, null, null);
  });
  /** The upstream's date of a model's commit (formats/huggingface.md R-HF-014, Q-HF-42); null where none is recorded. */
  protected readonly committedAt = computed(() => {
    const at = this.detail()?.metadata?.['committedAt'];
    return typeof at === 'string' && at !== '' ? at : null;
  });
  /** The facts of a role an Ansible Galaxy remote read (R-ANS-056); null for every other version. */
  protected readonly role = computed(() => roleFacts(this.detail()));
  /** The remote that holds the role, whose tab Upstream decides it. */
  protected readonly roleRemote = computed(() => {
    const d = this.detail();
    return d && this.role() ? roleRemote(d) : null;
  });
  /** The distribution tags that point at this version (npm `latest`, Q-UI-453). */
  protected readonly tags = computed(() =>
    distTagsOf(this.detail()?.metadata)
      .filter(([, v]) => v === this.shown())
      .map(([t]) => t),
  );
  protected readonly metadata = computed(() => this.detail()?.metadata ?? {});
  /** The SHA-256 of the files that are yanked beside files that are not (a gem's platform, Q-GEMS-38900), which **Files** marks. */
  protected readonly yankedFiles = computed(() => rubygemsYankedFiles(this.metadata()));
  /**
   * The version's dependencies in the one block of every format (R-UI-221): npm's fields, NuGet's target frameworks, an Ansible
   * collection's list, Debian's relations, a Helm chart's dependencies, a Go module's `require` lines.
   */
  protected readonly dependencies = computed<readonly DependencyGroup[]>(() => {
    const m = this.metadata();
    const f = this.detail()?.format as FormatName;
    switch (f) {
      case 'npm':
        return npmDependencies(m);
      case 'nuget':
        return nugetDependencies(m['dependencyGroups']);
      case 'ansible':
        return ansibleDependencies(m);
      case 'deb':
        return debRelations(m);
      case 'pypi':
        return pypiDependencies(m);
      case 'oci':
      case 'helm': {
        const entries = (this.chart()?.dependencies ?? []).map((d) => ({ alternatives: [chartDependency(d)], mark: null }));
        return entries.length > 0 ? [{ label: null, entries, text: null }] : [];
      }
      case 'generic':
      case 'clamav':
      case 'terraform':
      case 'huggingface':
      case 'ollama':
        return [];
      case 'composer':
        return composerDependencies(m);
      case 'rpm':
        return rpmDependencies(m);
      case 'conda':
        return condaDependencies(m);
      case 'cargo':
        return cargoDependencies(m);
      case 'rubygems':
        return rubygemsDependencies(m);
      case 'pub':
        return pubDependencies(m);
      case 'conan':
        return conanDependencies(m);
      case 'cran':
        return cranDependencies(m);
      case 'vsx':
        return vsxDependencies(m, this.vsxDecisions());
      case 'hex':
        return hexDependencies(m);
      case 'apk':
        return apkDependencies(m);
      case 'go':
        return goRequires(m);
      case 'maven':
        return mavenDependencies(m);
      default:
        unnamedFormat(f);
        return [];
    }
  });
  /**
   * The section **Used by** (R-API-086): in every format whose versions name dependencies of its own packages, on a version's page; in an
   * OCI repository on a Helm chart's, the one artifact there that another names (R-OCI-042); a
   * remote's tab Upstream has none (an upstream's dependents are not this installation's to know), and an Ansible role none (a collection
   * depends on collections).
   */
  /** The help of the heading **Used by** (Q-UI-1709): what a line names, and that a mark stands only where a range does not hold. */
  protected readonly usedByName = $localize`:@@pkg.used-by.heading:Used by`;
  protected readonly usedByHelp = $localize`:@@pkg.used-by.help:Each package by its newest version that uses this version. A mark shows where its range asks for another version or cannot be read.`;
  protected readonly usedBy = computed(() => {
    const format = this.detail()?.format;
    const named = perFormat(LINKED_DEPENDENCIES, format, false) || (format === 'oci' && this.metadata()['kind'] === 'helm-chart');
    return this.dependents() && named && this.role() === null;
  });
  /** The package's normalized name, which the filter of the package list takes; the address's name until the package has answered. */
  protected readonly packageKey = computed(() => this.pkg()?.key ?? this.name());
  /** The keywords or tags the version declares (R-UI-221): chips to the packages that share one. */
  protected readonly keywords = computed(() => this.detail()?.keywords ?? []);
  /** A NuGet version the publisher unlisted (R-NUGET-006): it restores when pinned and is hidden from search. */
  protected readonly unlisted = computed(() => this.detail()?.unlisted === true);
  /** The sentence of a version the upstream of every remote that holds it no longer offers (R-REPO-079), null while one offers it. */
  protected readonly upstreamGone = computed(() => {
    const gone = this.detail()?.upstreamGone;
    return gone ? { gone, text: upstreamGoneTitle(gone.at) } : null;
  });
  protected readonly authors = computed(() => strings(this.metadata()['authors']));
  /**
   * The facts of the format that only it has, in its section **Package details** (R-UI-221): npm's runtimes, types, the tarball's facts and
   * its publisher; NuGet's; Debian's control fields; an Ansible collection's Ansible versions; an image's annotations and labels.
   */
  protected readonly packageFacts = computed<readonly [string, string][]>(() => {
    const d = this.detail();
    if (!d) return [];
    const f = d.format as FormatName;
    switch (f) {
      case 'npm':
        return npmFacts(d.metadata);
      case 'nuget':
        return nugetFacts(d.metadata);
      case 'deb':
        return debFacts(d.metadata, d.distributionReleases);
      case 'ansible':
        return ansibleFacts(d);
      case 'oci':
        return imageFactList(d.metadata);
      case 'terraform':
        return terraformFacts(d.metadata);
      case 'pypi':
        return pypiFacts(d.metadata);
      case 'conan':
        return conanFacts(d.metadata);
      case 'cran':
        return cranFacts(d.metadata);
      case 'hex':
        return hexFacts(d.metadata);
      // An extension's facts stand in its own block, with the verified mark and the platforms (vsx-extension.ts, formats/vsx.md R-VSX-025).
      case 'vsx':
      case 'generic':
      case 'clamav':
      case 'huggingface':
      case 'ollama':
      case 'helm':
      case 'go':
      case 'cargo':
      case 'composer':
        return [];
      case 'rubygems':
        return rubygemsFacts(d.metadata, d.runs);
      case 'pub':
        return pubFacts(d.metadata);
      case 'conda':
        return condaFacts(d.metadata, d.runs);
      case 'apk':
        return apkFacts(d.metadata, d.runs);
      case 'rpm':
        return rpmFacts(d.metadata, d.runs);
      case 'maven':
        return mavenFacts(d.metadata);
      default:
        unnamedFormat(f);
        return [];
    }
  });
  /** Where the POM says the artifact moved (formats/maven.md R-MVN-021, Q-MVN-13650); null for every other version. */
  protected readonly mavenMoved = computed(() => {
    const d = this.detail();
    return d?.format === 'maven' ? mavenRelocation(d.metadata, d.name, d.version) : null;
  });
  /** The current name of a model or dataset its upstream renamed (formats/huggingface.md R-HF-014); null for every other version. */
  protected readonly modelMoved = computed(() => {
    const d = this.detail();
    return d ? modelMove(d.metadata, d.format, d.name) : null;
  });
  /** The remotes that hold the version: a rename and an unchecked file are theirs to tell, and the package under the current name is the one they hold. */
  protected readonly remotes = computed(() => (this.detail()?.repositories ?? []).filter((r) => r.class === 'remote').map((r) => r.key), {
    equal: (a, b) => a.join('\n') === b.join('\n'),
  });
  /** What a rename means for who still uses the former name. */
  protected readonly modelMovedNote = computed(() =>
    isDataset(this.format(), this.detail()?.name)
      ? $localize`:@@pkg.dataset.moved:The upstream has this dataset under another name now. A download by the former name is redirected.`
      : $localize`:@@pkg.model.moved:The upstream has this model under another name now. A download by the former name is redirected.`,
  );
  /** The platforms a role's archive names, with their releases (R-ANS-056). */
  protected readonly rolePlatforms = computed(() => rolePlatforms(this.detail()));
  protected readonly platformReleases = platformReleases;
  /** The platforms of a Terraform provider version with the hashes a lock file records (formats/terraform.md R-TF-013). */
  protected readonly terraformPlatforms = computed(() => {
    const d = this.detail();
    return d?.format === 'terraform' ? terraformPlatforms(d.metadata) : [];
  });
  /** The test id of the section, by the format (an image's facts are its annotations' and labels'). */
  /** A value of a hash's shape: a commit or a digest, with or without its algorithm, of hex with letters and digits. */
  protected isHash(value: string): boolean {
    return /^(?:[a-z0-9]+:)?(?=[0-9a-f]*\d)(?=[0-9a-f]*[a-f])[0-9a-f]{12,}$/.test(value);
  }
  /** The name of the copy button of a fact: "Copy Revision". */
  protected copyFact(label: string): string {
    return $localize`:@@pkg.meta.copy-fact:Copy ${label}:fact:`;
  }
  protected readonly packageFactsId = computed(() => (this.format() === 'oci' ? 'image-facts' : `${this.format()}-facts`));
  /**
   * A copy of the version a remote fetched from its source over HTTP without TLS (formats/terraform.md R-TF-017, Q-TF-109, Q-UI-2184):
   * said under the facts with a warning pill and the repositories whose copy it is, where a person decides whether to trust the version.
   * The mark is each repository's own, so the page shows it whichever repository's row its details describe.
   */
  /**
   * A Conan version's recipe revisions (formats/conan.md R-CONAN-026), the newest first, each named by its time, with its unfinished
   * uploads; null for every other format. The tab **Revisions** shows the chosen one's recipe files and binaries, the newest at first.
   */
  protected readonly conanRevisions = computed(() => (this.format() === 'conan' ? conanRevisions(this.metadata()) : null));
  /** The scheduled deletions of the version's recipe revisions (storage.md R-STOR-041), by the revision's hash. */
  protected readonly conanCleanup = computed(() => new Map((this.detail()?.revisionCleanup ?? []).map((r) => [r.revision, r.cleanup])));
  private readonly conanChosen = signal<string | null>(null);
  /** The revision whose files the tab shows: the one chosen while the version holds it, else the newest. */
  protected readonly conanShown = computed(() => {
    const r = this.conanRevisions()?.revisions ?? [];
    return r.find((x) => x.revision === this.conanChosen()) ?? r[0] ?? null;
  });
  /** The shown revision's recipe files and binaries, each file by its name within the revision (R-UI-283). */
  protected readonly conanFiles = computed(() => {
    const r = this.conanShown();
    const d = this.detail();
    return r && d ? conanRevisionFiles(r, d.files) : null;
  });
  protected conanChoose(revision: string): void {
    this.conanChosen.set(revision);
  }
  /** A revision's name, its time: uploaded to a local repository, published by a remote's upstream. */
  protected conanRevisionName(r: ConanRevision | ConanPending): string {
    const at = formatTime(r.time);
    return this.conanRevisions()?.upstream ? $localize`:@@pkg.conan.revision.published:Published ${at}:time:` : $localize`:@@pkg.conan.revision.uploaded:Uploaded ${at}:time:`;
  }
  protected readonly conanRevisionColumns = computed<readonly TableColumn[]>(() => [
    { id: 'revision', label: $localize`:@@pkg.conan.revision:Recipe revision`, prefer: true },
    { id: 'binaries', label: $localize`:@@pkg.conan.binaries:Binaries`, numeric: true, width: '6rem' },
    ...(this.conanRevisionsSigned() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature`, width: '12rem' }] : []),
    // Show, and Delete after it for a reader who may delete (Q-CONAN-76): the icon's room beside the word.
    { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true, width: this.conanDeletable() ? '9rem' : '6rem' },
  ]);
  protected readonly conanRecipeColumns = computed<readonly TableColumn[]>(() => [
    { id: 'path', label: $localize`:@@pkg.file.path:File`, width: '12rem', help: fileSizeHelp() },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    ...(this.signatureShown() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature`, width: '9rem' }] : []),
  ]);
  protected readonly conanBinaryColumns = computed<readonly TableColumn[]>(() => [
    { id: 'configuration', label: $localize`:@@pkg.conan.binaries.configuration:Configuration`, prefer: true },
    { id: 'published', label: $localize`:@@pkg.conan.binaries.published:Published`, width: '7rem' },
    { id: 'size', label: $localize`:@@pkg.conan.binaries.size:Size`, numeric: true, width: '5rem' },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    ...(this.signatureShown() || this.conanBinariesSigned() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature`, width: this.conanBinariesSigned() ? '12rem' : '9rem' }] : []),
    ...(this.conanDeletable() ? [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true, width: '3rem' }] : []),
  ]);
  protected readonly conanName = configurationName;

  // ---- The signatures of a revision (R-CONAN-029, Q-CONAN-77) ----

  /** A recipe revision's manifest, which a package signing plugin signs: its member `signatures` is the revision's. */
  protected conanManifest(r: ConanRevision): PackageFile | null {
    return conanRecipeManifest(r, this.detail()?.files ?? []);
  }
  protected readonly conanBinaryManifest = conanBinaryManifest;
  protected readonly conanSigned = conanSigned;
  /** The column Signature of the recipe revisions: while one of them carries a signature of any state. */
  protected readonly conanRevisionsSigned = computed(() => (this.conanRevisions()?.revisions ?? []).some((r) => conanSigned(this.conanManifest(r))));
  /** The binaries' column Signature: while one of the binaries shown carries one. */
  protected readonly conanBinariesSigned = computed(() => (this.conanFiles()?.binaries ?? []).some((b) => conanSigned(conanBinaryManifest(b))));
  /**
   * The schemes a plugin's signatures name, by the manifest they sign: the version's signatures (R-SIG-034), read while the tab Revisions
   * shows a manifest whose scheme Quader does not read, and again when a manifest's state changes (R-UI-213).
   */
  private readonly conanSchemesRead = resource({
    params: () => {
      const d = this.detail();
      if (!d || this.conanRevisions() === null || this.activeTab() !== 'files') return undefined;
      const states = d.files.filter((f) => f.path.endsWith('/conanmanifest.txt') && f.signatures?.state === 'unsupported').map((f) => f.path);
      return states.length > 0 ? { id: d.packageId, version: d.version, states: states.join(' ') } : undefined;
    },
    loader: ({ params }) => this.signatureReads.version(params.id, params.version),
  });
  private readonly conanSchemes = computed(() => {
    const byPath = new Map<string, string[]>();
    for (const rep of valueOf(this.conanSchemesRead)?.repositories ?? []) {
      for (const e of rep.signatures) {
        if (!e.path || e.state !== 'unsupported') continue;
        const words = schemeWords(e);
        const known = byPath.get(e.path) ?? [];
        if (!known.includes(words)) byPath.set(e.path, [...known, words]);
      }
    }
    return byPath;
  });
  /** The schemes the signatures of a manifest name, "openssl-dgst (acme)": a plugin's method and provider. */
  protected conanSchemesOf(f: PackageFile | null): readonly string[] {
    return f ? (this.conanSchemes().get(f.path) ?? []) : [];
  }

  // ---- Delete of a recipe revision or a binary (R-CONAN-015, Q-CONAN-76) ----

  /** Delete where the page provides it: the Bastion's page provides none. */
  protected readonly conanDeleteAct = inject(CONAN_DELETE_ACT, { optional: true });
  /** The one local repository that holds the version, where a part is deleted; null where none or several do, or the version is a remote's. */
  private readonly conanLocal = computed(() => {
    const locals = (this.detail()?.repositories ?? []).filter((r) => r.class === 'local' && r.available);
    return this.conanRevisions()?.upstream === false && locals.length === 1 ? locals[0]!.key : null;
  });
  /** Whether the reader may delete in the version's folder there: one question to the server per version. */
  private readonly conanDeleteAllowed = resource({
    params: () => {
      const repository = this.conanLocal();
      return repository && this.conanDeleteAct?.offered() ? { repository, path: conanVersionPath(this.metadata()).join('/') } : undefined;
    },
    loader: ({ params }) => this.conanDeleteAct!.allowed(params.repository, params.path),
  });
  protected readonly conanDeletable = computed(() => this.conanLocal() !== null && valueOf(this.conanDeleteAllowed) === true);
  /** Where the page goes once the version went with its only recipe revision: the package, or the repository without another version. */
  private readonly conanGone = computed<readonly string[]>(() => {
    const repository = this.conanLocal() ?? '';
    if ((this.pkg()?.versionCount ?? 0) > 1) return packageCommands(this.project(), this.format(), this.pkg()?.name ?? this.name());
    const { project, key } = splitRef(repository);
    return ['/projects', project, 'repositories', key];
  });
  /** The inputs of Delete of a recipe revision, null for a reader who may not delete it. */
  protected conanRevisionDelete(r: ConanRevision, latest: boolean): ConanDeleteActInputs | null {
    const repository = this.conanLocal();
    const all = this.conanRevisions()?.revisions ?? [];
    if (!this.conanDeletable() || repository === null) return null;
    return {
      repository,
      path: conanPartPath(this.metadata(), r),
      part: 'recipe',
      version: this.heading(),
      time: r.time,
      configuration: '',
      with: r.binariesTotal,
      latest,
      only: all.length === 1,
      gone: this.conanGone(),
      changed: this.reloadDetails,
    };
  }
  /** The inputs of Delete of a binary of the revision shown, with its package revisions. */
  protected conanBinaryDelete(row: ConanBinaryRow): ConanDeleteActInputs | null {
    const repository = this.conanLocal();
    const shown = this.conanShown();
    if (!this.conanDeletable() || repository === null || shown === null) return null;
    return {
      repository,
      path: conanPartPath(this.metadata(), shown, row.binary),
      part: 'binary',
      version: this.heading(),
      time: shown.time,
      configuration: configurationName(row.binary),
      with: row.binary.revisions,
      latest: false,
      only: false,
      gone: this.conanGone(),
      changed: this.reloadDetails,
    };
  }
  protected readonly conanRevisionsCaption = $localize`:@@pkg.conan.revisions.caption:Recipe revisions of the version, the newest first`;
  protected readonly conanRecipeCaption = $localize`:@@pkg.conan.recipe-files.caption:Files of the recipe revision shown`;
  protected readonly conanBinariesCaption = $localize`:@@pkg.conan.binaries.caption:Binaries of the recipe revision shown`;
  protected readonly conanNoBinary = $localize`:@@pkg.conan.binaries.none:No binary of this recipe revision is in the repository: a client builds it from source.`;
  protected readonly conanPendingDetails = $localize`:@@pkg.conan.pending.details:Details of the unfinished upload`;
  /**
   * The folder of an unfinished upload among the files of the one local repository that holds the version, where its files are deleted
   * (R-CONAN-014); null where no single local repository holds it.
   */
  protected conanPendingFolder(p: ConanPending): string[] | null {
    const locals = (this.detail()?.repositories ?? []).filter((r) => r.class === 'local' && r.available);
    return locals.length === 1 ? filesCommands(locals[0]!.key, conanPendingPath(this.metadata(), p)) : null;
  }
  protected conanTime(at: string): string {
    return formatTime(at);
  }
  /** The details of a recipe revision: its hash, with its copy action (R-UI-283). */
  protected conanRevisionHashes(r: ConanRevision | ConanPending): HashFact[] {
    const out: HashFact[] = [
      {
        label: $localize`:@@pkg.conan.recipe-revision-hash:Recipe revision`,
        value: r.revision,
        copyLabel: $localize`:@@pkg.conan.copy-recipe-revision:Copy the recipe revision`,
      },
    ];
    if ('packageId' in r && r.packageId !== '') {
      out.push({ label: $localize`:@@pkg.conan.package-id:Package ID`, value: r.packageId, copyLabel: $localize`:@@pkg.conan.copy-package-id:Copy the package ID` });
    }
    return out;
  }
  protected conanRevisionDetails(r: ConanRevision | ConanPending): string {
    return $localize`:@@pkg.conan.revision.details:Details of the recipe revision ${this.conanRevisionName(r)}:name:`;
  }
  /** A binary's details: its package ID, its newest package revision, its settings and options and its archive's checksums. */
  protected conanBinaryHashes(row: ConanBinaryRow): HashFact[] {
    const b = row.binary;
    const out: HashFact[] = [
      { label: $localize`:@@pkg.conan.package-id:Package ID`, value: b.packageId, copyLabel: $localize`:@@pkg.conan.copy-package-id:Copy the package ID` },
      {
        label: $localize`:@@pkg.conan.package-revision:Package revision`,
        value: b.revision,
        copyLabel: $localize`:@@pkg.conan.copy-package-revision:Copy the package revision`,
      },
    ];
    if (b.settings.length > 0) {
      out.push({
        label: $localize`:@@pkg.conan.binary-settings:Settings and options`,
        value: b.settings.join(' '),
        copyLabel: $localize`:@@pkg.conan.copy-settings:Copy the settings and options`,
      });
    }
    const archive = row.files[0];
    return archive?.name === 'conan_package.tgz' ? [...out, ...this.fileHashes(archive.file)] : out;
  }
  protected conanBinaryDetails(row: ConanBinaryRow): string {
    return $localize`:@@pkg.conan.binary-details:Details of the binary ${configurationName(row.binary)}:configuration:`;
  }
  /** The archive of a binary, whose malware verdict and signature its row shows; null where the repository holds none of its files. */
  protected conanArchive(row: ConanBinaryRow): PackageFile | null {
    return row.files.find((f) => f.name === 'conan_package.tgz')?.file ?? null;
  }
  /** A live archive of the Conan version a remote stored past the bounds of its check (Q-CONAN-49, H-4391): the note under the head says so. */
  protected readonly conanUnchecked = computed(() => this.format() === 'conan' && conanUnchecked(this.metadata()));
  protected readonly unencryptedSource = computed(() => {
    const repos = (this.detail()?.repositories ?? []).filter((r) => r.marks?.includes('unencryptedSource')).map((r) => r.key);
    if (repos.length === 0) return null;
    return {
      repos,
      ...aroundValue(
        (list) =>
          $localize`:@@pkg.unencrypted-source.detail:In ${list}:repositories: this version was fetched over HTTP without TLS. Without a checksum in the address of its source, it could have been changed on the way.`,
      ),
    };
  });
  /** The address of the licence, beside the licence on the facts line (R-UI-221). */
  protected readonly licenseHref = computed(() => (this.format() === 'maven' ? mavenLicenseUrl(this.metadata()) : licenseLink(this.metadata())));
  /**
   * The licence file a NuGet version's package embeds (R-NUGET-038): this installation's address of its text, the licence's link on the
   * facts line; null for a licence expression or none.
   */
  protected readonly licenseFile = computed(() => {
    const d = this.detail();
    const file = this.metadata()['licenseFile'];
    return d && typeof file === 'string' && file !== '' ? { href: this.api.licenseUrl(d.packageId, d.version), name: file } : null;
  });
  /**
   * The picture the version's package embeds (NuGet's icon, R-NUGET-038), in the page's head: read through this installation's API, which
   * serves a PNG or a JPEG only; nothing where the version has none or the image does not load.
   */
  protected readonly icon = computed(() => {
    const d = this.detail();
    return d && this.metadata()['hasIcon'] === true && this.iconFailed() !== `${d.packageId}@${d.version}` ? this.api.iconUrl(d.packageId, d.version) : null;
  });
  /** The version whose icon did not load: the head shows none for it. */
  protected readonly iconFailed = signal<string | null>(null);
  protected iconError(): void {
    const d = this.detail();
    if (d) this.iconFailed.set(`${d.packageId}@${d.version}`);
  }
  /** NuGet's target frameworks, the folders' and the dependency groups' beside them where they differ (R-NUGET-038). */
  protected readonly frameworks = computed(() => (this.format() === 'nuget' ? nugetFrameworks(this.metadata()) : { folders: [], dependencies: [] }));
  /**
   * The symbol package the version holds (NuGet's `.snupkg`, R-NUGET-020, R-NUGET-038): its file's name, the symbol server of the
   * repository that holds it, the address a debugger is given as a symbol location (R-NUGET-021), and whether its files are served, for
   * the fact **Symbols**; null for none. No server is named for one that is not served.
   */
  protected readonly symbols = computed(() => {
    const f = this.format() === 'nuget' ? this.detail()?.files.find((x) => x.path.toLowerCase().endsWith('.snupkg')) : undefined;
    if (!f) return null;
    const repository = repositoryOfContent(f.contentUrl);
    const is = nugetSymbols(this.metadata());
    const served = is.state === 'served' && (is.hidden === 0 || is.hidden < is.files);
    return { ...is, file: this.fileName(f.path), server: repository && served ? `${this.pageOrigin}/api/nuget/${repository}/v3/symbols/` : null };
  });
  private readonly pageOrigin = inject(DOCUMENT).location.origin;
  /** The release notes of a NuGet version (R-NUGET-038): a section of their own, their line breaks kept, as text. */
  protected readonly releaseNotes = computed(() => (this.format() === 'nuget' ? releaseNotes(this.metadata()) : ''));
  /** What the version runs where it is installed or built, said under the links where a person decides to install it (R-UI-221). */
  protected readonly runs = computed(() => runNotes(this.detail()?.runs, this.detail()?.name ?? this.name()));
  /**
   * The word of the date the version arrived, by how it came to the repository that holds it longest (Q-UI-1314, Q-UI-2140): an image's
   * Pushed, Copied or Fetched; every other format's Published.
   */
  protected readonly arrived = computed(() => arrivalWord(this.format(), this.detail()?.arrivedBy ?? 'upload'));
  /** The column of the dates of the table Repositories: one word for all, or each row's own where they came differently (Q-UI-2140). */
  protected readonly repositoryDates = computed(() => arrivalColumn(this.format(), (this.detail()?.repositories ?? []).map((r) => r.arrivedBy)));
  protected readonly arrivalWord = arrivalWord;
  /** The description of the tab Details: a Debian package's extended one (R-DEB-038), a gem's where it says more than its summary (R-GEMS-024). */
  protected readonly longDescription = computed(() =>
    this.format() === 'rubygems'
      ? rubygemsDescription(this.metadata())
      : this.format() === 'cran'
        ? cranDescription(this.metadata())
        : debLongDescription(this.metadata()),
  );
  /** An RPM version's newest changelog entries (formats/rpm.md R-RPM-026); its files stand in the tab Files by their paths. */
  protected readonly rpmChangelog = computed(() =>
    this.format() === 'rpm' ? rpmChangelog(this.metadata()) : [],
  );
  protected readonly rpmChangelogMasked = computed(() => this.rpmChangelog().reduce((n, c) => n + c.masked, 0));
  /** A Debian package's source package; another format's member `source` (a conda package's source repository URL) is none. */
  protected readonly debSource = computed(() =>
    this.format() === 'deb' ? debSource(this.metadata()) : null,
  );
  /** The package list filtered by the source package: the binaries of one source (R-DEB-038, Q-DEB-142). */
  protected readonly sourceLink = computed(() => ['/projects', this.project(), 'packages']);
  protected readonly copyrightHeading = $localize`:@@pkg.meta.deb-copyright-file:Copyright file`;
  /** A Helm chart's facts, the same blocks whichever format stores it (R-OCI-042, formats/helm.md R-HELM-021); null for anything else. */
  protected readonly chart = computed(() => (CHART_FORMATS.has(this.format()) ? chartOf(this.metadata()) : null));
  /**
   * A Go module version's block **Module** (formats/go.md R-GO-019): its path and version, the go and toolchain lines, the version that
   * retracts it, its state against the checksum database and the two `go.sum` lines, a detail with its copy action (R-UI-283).
   */
  protected readonly goModule = computed(() => (this.format() === 'go' ? goModule(this.metadata()) : null));
  protected readonly goStateText = checksumStateText;
  protected readonly goStateHint = checksumStateHint;
  protected readonly copyGoSum = $localize`:@@pkg.go.copy-sum:Copy the go.sum lines`;
  /**
   * A crate version's block **Crate** and its features (formats/cargo.md R-CARGO-023): its name as published, the Rust it needs, the
   * library it links, its authors and categories, and the `.crate`'s SHA-256, a detail with its copy action (R-UI-283); its dependencies
   * are the block of dependencies.
   */
  protected readonly crate = computed(() => (this.format() === 'cargo' ? cargoCrate(this.metadata(), this.detail()?.runs) : null));
  protected readonly crateFeatures = computed(() => (this.format() === 'cargo' ? cargoFeatures(this.metadata()) : []));
  protected readonly copyCrateChecksum = $localize`:@@pkg.cargo.copy-checksum:Copy the checksum`;
  /**
   * A Composer version's block **Package**, what it provides, replaces and conflicts with, and what it suggests (formats/composer.md
   * R-COMPOSER-025): its type, the PHP it needs, a dev version's branch, its authors, and the dist's reference and SHA-1, details with
   * their copy actions (R-UI-283); its dependencies are the block of dependencies.
   */
  protected readonly composer = computed(() => (this.format() === 'composer' ? composerPackage(this.metadata()) : null));
  protected readonly composerProvides = computed(() => (this.format() === 'composer' ? composerLinks(this.metadata(), 'provides') : []));
  protected readonly composerReplaces = computed(() => (this.format() === 'composer' ? composerLinks(this.metadata(), 'replaces') : []));
  protected readonly composerConflicts = computed(() => (this.format() === 'composer' ? composerLinks(this.metadata(), 'conflicts') : []));
  protected readonly composerSuggests = computed(() => (this.format() === 'composer' ? composerSuggests(this.metadata()) : []));
  protected readonly copyReference = $localize`:@@pkg.composer.copy-reference:Copy the reference`;
  protected readonly copyShasum = $localize`:@@pkg.composer.copy-shasum:Copy the SHA-1`;
  /**
   * A pub version (formats/pub.md R-PUB-026): the SDKs it needs, and its CHANGELOG and license file as kept of the archive, which are the
   * publisher's documentation and stand where the application shows documentation (`documentation`).
   */
  /** A VS Code extension's block (formats/vsx.md R-VSX-025); null for another format. */
  protected readonly vsx = computed(() => vsxExtension(this.metadata()));
  /**
   * The decisions of the remote that holds the version on the extensions its pack and dependencies name (R-VSX-021, Q-VSX-77): asked of
   * its delivery rules, which a reader of it may ask; none while they read, and none for a name the check refused.
   */
  private readonly vsxDecisionsRead = resource({
    params: () => {
      const d = this.detail();
      const holder = d?.format === 'vsx' ? d.repositories.find((r) => r.class === 'remote')?.key : undefined;
      const names = d ? vsxNamed(d.metadata) : [];
      return holder && names.length > 0 ? { holder, names } : undefined;
    },
    loader: async ({ params }): Promise<ReadonlyMap<string, PackageDeliveryDecision>> => {
      const answers = await Promise.all(
        params.names.map(async (n) => {
          try {
            const d = await this.api.deliveryDecision(params.holder, n);
            return d ? ([n, d] as const) : null;
          } catch {
            return null;
          }
        }),
      );
      return new Map(answers.filter((a) => a !== null));
    },
  });
  protected readonly vsxDecisions = computed<ReadonlyMap<string, PackageDeliveryDecision>>(() => valueOf(this.vsxDecisionsRead) ?? new Map());
  protected readonly pub = computed(() => this.format() === 'pub');
  protected readonly pubRequires = computed(() => (this.pub() ? pubRequires(this.metadata()) : []));
  /** **Requires** of a Hex release (formats/hex.md R-HEX-023): the Elixir requirement it declares. */
  protected readonly hexRequires = computed(() => (this.format() === 'hex' ? hexRequires(this.metadata()) : []));
  /**
   * A Hex release's documentation (formats/hex.md R-HEX-013, R-HEX-023): the stored tarball `mix hex.publish` sent beside the release,
   * the download where the page offers one; null for a release without documentation or another format.
   */
  protected readonly hexDocs = computed(() => {
    const d = this.detail();
    const path = d && this.format() === 'hex' ? hexDocsPath(d.metadata) : null;
    if (!d || path === null) return null;
    const file = d.files.find((f) => f.path === path) ?? null;
    return { path, file: file && this.offersDownload(file) ? file : null };
  });
  protected readonly pubChangelog = computed<KeptText | null>(() => (this.pub() && this.documentation() ? pubText(this.metadata(), 'changelog') : null));
  protected readonly pubLicense = computed<KeptText | null>(() => (this.pub() && this.documentation() ? pubText(this.metadata(), 'license') : null));
  /** The README as it is shown; one the format kept only the start of (`readmeCut`, Q-PUB-34) says that it is shortened. */
  protected readonly shownReadme = computed(() => {
    const r = this.readme.hasValue() ? (this.readme.value() ?? null) : null;
    return r && this.metadata()['readmeCut'] === true ? { ...r, truncated: true } : r;
  });
  /** A WebAssembly component's or module's facts from its config (formats/oci.md R-OCI-054); null for anything else. */
  protected readonly wasm = computed(() => (this.format() === 'oci' ? wasmOf(this.metadata()) : null));
  /** The images an OCI tag named before a push moved it, below the image's content (R-OCI-058); null for a tag never moved. */
  protected readonly earlier = computed(() => (this.format() === 'oci' ? earlierImagesOf(this.metadata()) : null));
  /** The repository the version's commands pull through, which the pull of an earlier image names too. */
  protected readonly commandRepository = computed(() => {
    const c = this.command();
    return c?.kind === 'menu' ? c.repository : null;
  });
  /** Why a WebAssembly version's facts are held (R-OCI-040): a download of its config would not be served to this reader now. */
  protected readonly wasmHeld = computed(() =>
    this.format() === 'oci' && this.metadata()['kind'] === 'wasm' && !this.wasm() ? heldReason(this.metadata()) : null,
  );
  /** Why a chart's facts and values are held (R-OCI-040): a download of its files would not be served to this reader now. */
  protected readonly chartHeld = computed(() =>
    CHART_FORMATS.has(this.format()) && this.metadata()['kind'] === 'helm-chart' && !this.chart() ? heldReason(this.metadata()) : null,
  );
  /** A Helm chart's values.yaml (R-OCI-042). */
  protected readonly chartValues = computed(() => (CHART_FORMATS.has(this.format()) ? chartValues(this.metadata()) : null));
  /** The images a chart names, whichever format stores it (formats/helm.md R-HELM-022, formats/oci.md R-OCI-060). */
  protected readonly chartImages = computed(() => (CHART_FORMATS.has(this.format()) ? chartImages(this.metadata()) : null));
  /** Where the page says who uses a version, it says what is held of a chart's images and lists a layer's files: the main installation's, not a Bastion's. */
  protected readonly imagesResolved = computed(() => this.dependents() && this.role() === null);
  /**
   * A chart version's provenance (formats/helm.md R-HELM-023, formats/oci.md R-OCI-060): whether a Helm repository's `.prov` or an OCI
   * chart's provenance layer is stored, and the signature's state where the installation checks it. Null for anything that is no chart.
   */
  protected readonly provenance = computed(() => {
    const d = this.detail();
    const stored = d ? chartProvenanceStored(d.format, this.metadata(), d.files) : null;
    return stored === null ? null : { stored, state: this.signatureBadged() };
  });
  protected readonly copyValues = $localize`:@@pkg.chart.copy-values:Copy values.yaml`;
  /** The version's deprecation, its own or its package's (R-API-085): the banner says it, with NuGet's reasons and alternate package. */
  protected readonly deprecated = computed<PackageDeprecation | null>(() => this.detail()?.deprecation ?? null);
  protected readonly reasonsText = computed(() => (this.deprecated()?.reasons ?? []).map(deprecationReasonText).join('; '));
  /** The alternate package's page where the reader may read it (R-API-085), else none and its name stays text. */
  protected readonly alternateLink = computed(() => {
    const a = this.deprecated()?.alternatePackage;
    return a?.packageId ? packageCommands(this.project(), this.format(), a.name) : null;
  });
  /** The version's yank (R-API-085, Q-UI-2016): the banner says it, with the publisher's reason. */
  protected readonly yanked = computed<PackageYank | null>(() => this.detail()?.yanked ?? null);
  /**
   * The yank is the upstream's (Q-UI-2148): the details read it of the repository that holds the version longest, whose arrival they
   * name, and a remote's yank is always its upstream's (formats/pypi.md Q-PYPI-63). A Go retraction keeps its own sentence.
   */
  protected readonly yankedUpstream = computed(() => this.detail()?.arrivedBy === 'fetch' && !this.goModule()?.retractedBy);
  protected readonly alternateRange = computed(() => {
    const r = this.deprecated()?.alternatePackage?.range;
    return r && r !== '*' ? r : null;
  });

  /**
   * After an act of the page changed the version (a deprecation, a yank): the view, its switch and the package's row show the new state at
   * once, without a reload (R-UI-213).
   */
  changed(): void {
    this.details.reload();
    this.switchVersions.reload();
    this.summary.reload();
  }
  /** After Keep of the version's scheduled deletion (storage.md R-STOR-041): the version is read again, so the badge goes. */
  protected readonly kept = (): void => {
    this.details.reload();
  };
  /**
   * Several repositories hold rows of the version (a virtual repository holds none): Details › Repositories shows each one's cleanup mark
   * beside it, since the head's is the described row's alone (storage.md Q-STOR-798, Q-UI-2143).
   */
  protected readonly marksPerRepository = computed(() => (this.detail()?.repositories ?? []).filter((r) => r.class !== 'virtual').length > 1);
  protected readonly links = computed(() => {
    const d = this.detail();
    if (!d) return [];
    if (d.format === 'oci') return imageLinks(d.metadata);
    if (d.format === 'pypi') return pypiLinks(d.metadata);
    if (d.format === 'maven') return mavenLinks(d.metadata);
    if (d.format === 'cargo') return cargoLinks(d.metadata);
    if (d.format === 'composer') return composerMetadataLinks(d.metadata);
    if (d.format === 'conda') return condaLinks(d.metadata);
    if (d.format === 'rubygems') return rubygemsLinks(d.metadata);
    if (d.format === 'pub') return pubLinks(d.metadata);
    if (d.format === 'conan') return conanLinks(d.metadata);
    if (d.format === 'cran') return cranLinks(d.metadata);
    if (d.format === 'hex') return hexLinks(d.metadata);
    if (d.format === 'vsx') return vsxLinks(d.metadata);
    // NuGet's repository branch and commit after its source (R-NUGET-038, Q-UI-1362): links where the page knows the host's addresses;
    // a Chocolatey package's five addresses after them (R-NUGET-049).
    return d.format === 'nuget'
      ? [...metadataLinks(d), ...revisionLinks(nugetRepository(d.metadata)), ...chocolateyLinks(d.metadata)]
      : metadataLinks(d);
  });
  /** The digest, media type, artifact type and size of an OCI tag, and the platforms of an index (R-OCI-031). */
  protected readonly image = computed(() => imageFacts(this.metadata()));

  // ---- The clients' commands and the switch between the versions in the head (Q-UI-1241, Q-UI-1243) ----

  /** The format's client verb, the button's word (Q-UI-1066). */
  protected readonly verb = computed(() => contentShapeOf(this.format()).commandVerb);
  /**
   * What the head offers a client (`versionCommandFacts`, the rule a list's row resolves with too, R-UI-269): the verb's button with the
   * name the clients install by, the version's kind and an image's digest, ClamAV's Set up client, or the note why no client can install it.
   */
  protected readonly commandFacts = computed(() => {
    const d = this.detail();
    if (!d) return null;
    // A command the vulnerability gate would refuse is not offered either (Q-UI-1882): the report's "Blocked in" decides.
    const facts = versionCommandFacts(d, this.clamavClosed());
    return { ...facts, command: withoutBlocked(facts.command, d, this.blockedIn()) };
  });
  protected readonly command = computed(() => this.commandFacts()?.command ?? null);
  /** The repositories of the head's commands with the answer's mark of each whose status badges answer a state (R-API-087). */
  protected readonly badgeHolders = computed<readonly BadgeHolder[]>(() => {
    const c = this.command();
    const held = this.detail()?.repositories ?? [];
    return c?.kind === 'menu' ? c.repositories.map((key) => ({ key, badge: held.find((r) => r.key === key)?.badge ?? false })) : [];
  });
  protected readonly clamavNote = clamavInstallNote();
  /**
   * The newest versions the switch offers (Q-UI-1243): one page of ten by the format's order, read with the page and again while it is
   * seen (R-UI-213), only where the format leads with its documentation.
   */
  protected readonly switchVersions = resource({
    params: () => (this.leads() ? this.pkg()?.id : undefined),
    loader: async ({ params }) => (await this.api.versions(params, { sort: '-version' })(null, SWITCH_VERSIONS)).items,
  });
  /** The tab the switch keeps for the version it switches to: the one in the address (the same tab of the other version). */
  protected readonly switchTab = computed(() => this.tab() ?? null);

  // ---- An image's facts (formats/oci.md R-OCI-039 to R-OCI-041) ----

  /**
   * The description under the name: an image's own, from its annotations or else its labels (R-OCI-039), the package's for every
   * other format and for an image that has none.
   */
  protected readonly description = computed(() => {
    const own = this.format() === 'oci' ? imageFact(this.metadata(), 'description') : '';
    return own !== '' ? own : this.pkg()?.description;
  });
  /** The licence of the facts line: the version's, or an image's from its labels. */
  protected readonly licenses = computed<readonly string[]>(() => {
    const d = this.detail();
    if (!d) return [];
    if (d.licenses.length > 0 || d.format !== 'oci') return d.licenses;
    const labeled = imageFact(d.metadata, 'licenses');
    return labeled !== '' ? [labeled] : [];
  });
  /**
   * A model's base models and task, a dataset's tasks and rows, from its card's front matter: facts of the facts line beside the licence
   * (formats/huggingface.md R-HF-019, R-HF-047, R-HF-049); null for another format and a commit whose card names none.
   */
  protected readonly modelFacts = computed(() => {
    const d = this.detail();
    if (d?.format !== MODEL_FORMAT) return null;
    const baseModels = strings(d.metadata['baseModels']);
    const task = typeof d.metadata['task'] === 'string' ? d.metadata['task'] : '';
    const tasks = strings(d.metadata['tasks']);
    const rows = rowsText(d.metadata['sizeCategory']) ?? '';
    return baseModels.length > 0 || task !== '' || tasks.length > 0 || rows !== '' ? { baseModels, task, tasks, rows } : null;
  });
  /**
   * The other tags of the image's digest that are names (R-OCI-041), each a link to its page; a tag that is a hash names nothing
   * (Q-OCI-356) and stands in commitTagFacts.
   */
  protected readonly otherTags = computed(() => splitCommitTags(this.detail()?.aliases ?? []).named);
  /**
   * The image's tags that are a hash, the page's own first where it is one, each whole with its copy action behind the button after
   * the other tags (R-UI-283, Q-OCI-356); none for another format.
   */
  protected readonly commitTagFacts = computed(() => {
    const shown = this.shown();
    if (this.format() !== 'oci' || !shown) return [];
    return splitCommitTags([shown, ...(this.detail()?.aliases ?? [])]).commits.map(commitTagFact);
  });
  protected readonly commitTagsLabel = computed(() => commitTagsOf(this.pkg()?.name ?? this.name()));
  protected readonly otherTagsMore = computed(() => this.detail()?.aliasesMore === true);
  protected tagLink(tag: string): string[] {
    return versionCommands(this.project(), this.format(), this.name(), tag);
  }
  protected readonly otherTagsLabel = $localize`:@@pkg.image.other-tags:Other tags of this image`;
  /** The authors of an image, from its annotations or else its labels; every other format's list. */
  protected readonly authorList = computed(() => {
    if (this.format() !== 'oci') return this.authors();
    const a = imageFact(this.metadata(), 'authors');
    return a !== '' ? [a] : [];
  });
  /** The tag holds a model (formats/oci.md R-OCI-047): its page shows its facts and names its files (R-UI-287). */
  protected readonly isModel = computed(() => this.format() === 'oci' && this.metadata()['kind'] === 'model');
  /**
   * A model's facts (R-UI-287, Q-UI-2001): the plain path's four in the facts line, the rest in Details; null for no model and for a
   * reader who may not read its config (R-OCI-048).
   */
  protected readonly modelFactList = computed(() => (this.isModel() || this.ollama() !== null ? modelFactsOf(this.metadata()) : null));
  /** A tag of an Ollama repository: its model or its list, read from its manifest, config and text layers (formats/ollama.md R-OLL-018). */
  protected readonly ollama = computed(() => (this.format() === 'ollama' ? ollamaModelOf(this.metadata()) : null));
  /** A cloud model of Ollama (Q-UI-2388): the sentence of where it runs; null for every other version. */
  protected readonly cloudNote = computed(() => {
    const c = this.ollama()?.cloud;
    return c ? cloudText(c) : null;
  });
  /** The tag holds a model whose files the Files tab names, an OCI model's or an Ollama model's. */
  protected readonly modelFilesNamed = computed(() => this.isModel() || this.ollama()?.kind === 'model');
  /** The version's file is a manifest document, named as what it is rather than by its tag item's path: an image's, an Ollama tag's. */
  protected readonly manifestFile = computed(() => this.image() !== null || this.ollama() !== null);
  /** Why a model's facts are not shown: held by a refused download, or for whoever may pull it; null where they are or it is no model. */
  protected readonly modelFactsWithheld = computed((): { held: string | null } | null => {
    if (!this.isModel() || this.metadata()['configs'] !== undefined) return null;
    return { held: heldReason(this.metadata()) };
  });
  /** The word for what the tag holds, with its media type as the title (R-OCI-041). */
  /** The word of the kind; a WebAssembly version's says component or module where its config may be read (R-OCI-054). */
  protected readonly kind = computed(() => {
    const w = this.wasm();
    return w ? wasmWord(w.component) : kindWord(typeof this.metadata()['kind'] === 'string' ? (this.metadata()['kind'] as string) : '');
  });
  /** The images of the version: the tag's own, or each platform of an index the repository holds, with its configuration and layers. */
  protected readonly parts = computed<readonly ImagePart[]>(() => {
    const img = this.image();
    if (img) return imageParts(this.metadata(), img.platforms);
    const ollama = ollamaPart(this.ollama());
    return ollama ? [ollama] : [];
  });
  /** The image of a platform's row, when the repository holds it. */
  protected partOf(digest: string): ImagePart | null {
    return this.parts().find((p) => p.digest === digest) ?? null;
  }
  /** The platforms whose row is opened. */
  protected readonly openPlatforms = signal<ReadonlySet<string>>(new Set());
  protected togglePlatform(digest: string): void {
    const next = new Set(this.openPlatforms());
    if (next.has(digest)) next.delete(digest);
    else next.add(digest);
    this.openPlatforms.set(next);
  }
  /** A platform's digest in its card, copied with the label that tells two children of one platform apart. */
  protected platformDigest(p: ImagePlatform): HashFact {
    return { ...digestFact(p.digest), copyLabel: p.copyLabel };
  }
  /** A platform as its buttons name it: with its place among the children of the same platform where it repeats ("windows/amd64 (2 of 2)"). */
  protected platformName(p: ImagePlatform): string {
    return p.hint === '' ? p.platform : `${p.platform} (${p.hint})`;
  }
  protected platformOpenLabel(platform: string): string {
    return $localize`:@@pkg.image.open-platform:Configuration and layers of ${platform}:platform:`;
  }
  /** An image opens its configuration, layers and history; another artifact (a Helm chart) its layers alone. */
  protected readonly imageDetailsHeading = computed(() =>
    this.metadata()['kind'] === 'image' ? $localize`:@@pkg.image.details:Configuration, layers and history` : $localize`:@@pkg.layers.heading:Layers`,
  );
  /** The heading of the manifest's facts: an image's, a model's, or another artifact's (a Helm chart, a signature). */
  protected readonly imageHeading = computed(() =>
    this.metadata()['kind'] === 'image' || this.metadata()['kind'] === undefined
      ? $localize`:@@pkg.image.heading:Image`
      : this.isModel()
        ? $localize`:@@pkg.model.heading:Model`
        : $localize`:@@pkg.image.artifact-heading:Artifact`,
  );
  /**
   * The label of the artifact's size: a Helm repository's version holds its archive and, when signed, its `.prov` beside it, which the
   * facts line counts; the block names the archive alone (R-HELM-021). An image's, a model's and an OCI chart's size is the whole
   * artifact's, as the facts line's.
   */
  protected readonly imageSizeLabel = computed(() =>
    this.format() === 'helm' ? $localize`:@@pkg.image.archive-size:Archive size` : $localize`:@@pkg.image.total-size:Size`,
  );
  // A hash is a detail (R-UI-283): a file's and an image part's hashes open from the checksums button at the end of its row.
  protected readonly checksumsOf = checksumsOf;
  /**
   * A stored file's checksums: its SHA-256 and its SHA-1 (R-STOR-002; Maven Central publishes the SHA-1), each whole
   * with its copy action; before them the real name of a file a label stands for. An image's manifest is known by its SHA-256 digest alone.
   */
  protected fileHashes(f: { readonly path: string; readonly label?: string; readonly sha256: string; readonly sha1: string }, manifest = false): HashFact[] {
    if (manifest) return [sha256Fact(f.sha256)];
    // An apk file's identity and datahash beside them, the checksums its index and its client check (R-APK-022).
    // A conda file's MD5 beside them, the checksum its index names (R-CONDA-022), and an R package file's (R-CRAN-024); a Hex tarball's
    // inner checksum, its SHA-256 being the outer one (R-HEX-023).
    const own =
      this.format() === 'apk'
        ? apkFileHashes(this.metadata(), f.path)
        : this.format() === 'conda'
          ? condaFileHashes(this.metadata(), f.path)
          : this.format() === 'cran'
            ? cranFileHashes(this.metadata(), f.path)
            : this.format() === 'hex'
              ? hexFileHashes(this.metadata(), f.path)
              : [];
    const name = f.label ? [fileNameFact(f.path)] : [];
    return [...name, sha256Fact(f.sha256), sha1Fact(f.sha1), ...own];
  }
  /**
   * The rows of the tab Files: a file its upstream names by a content address, which carries a `label`, after the files with a name of
   * their own, by its label, since an order by the address is none to a person (Q-UI-2625).
   */
  protected readonly filesShown = computed(() => {
    const files = this.detail()?.files ?? [];
    const labelled = files.filter((f) => f.label);
    if (labelled.length === 0) return files;
    const order = new Intl.Collator('en', { numeric: true });
    return [...files.filter((f) => !f.label), ...labelled.sort((a, b) => order.compare(a.label ?? '', b.label ?? ''))];
  });
  /** The checksums button of a file's row, which holds the real name too where a label stands for it. */
  protected detailsOf(f: { readonly path: string; readonly label?: string }): string {
    return f.label ? realNameOf(f.label) : checksumsOf(f.path);
  }
  protected readonly digest = digestFact;
  protected readonly manifestWord = $localize`:@@pkg.file.manifest-name:Manifest`;
  protected readonly configWord = $localize`:@@pkg.file.config-name:Config`;
  protected layerWord(n: number): string {
    return $localize`:@@pkg.file.layer-name:Layer ${n}:number:`;
  }
  /** A layer's name: its path or its role where it has one (a model's file, R-OCI-049), else "Layer n". */
  protected layerLabel(part: ImagePart, i: number): string {
    return part.layerNames[i]?.text ?? this.layerWord(i + 1);
  }
  /** A part's name for its checksums button: "Layer 2", or "Layer 2 of linux/arm64" where the image has more than one platform. */
  protected partName(platform: string | null, part: string): string {
    return platform === null ? part : $localize`:@@pkg.file.part-of:${part}:part: of ${platform}:platform:`;
  }
  /** The files of a layer that is an uncompressed tar are listed on request (R-OCI-041): whether the version has one to offer them for. */
  protected readonly listsFiles = listsFiles;
  protected readonly layersListed = computed(
    () => this.format() === 'oci' && this.imagesResolved() && this.parts().some((p) => p.layers.some((l) => listsFiles(l.mediaType))),
  );
  /** The layer the person opened, by its image and its place; another version's images have other digests, so it ends with the version. */
  private readonly openLayer = signal<{ readonly image: string; readonly index: number } | null>(null);
  protected showLayer(part: ImagePart, index: number): void {
    this.openLayer.set({ image: part.digest, index });
  }
  protected layerShown(part: ImagePart): { readonly index: number; readonly digest: string; readonly name: string } | null {
    const open = this.openLayer();
    const layer = open?.image === part.digest && this.layersListed() ? part.layers[open.index] : undefined;
    return open && layer ? { index: open.index, digest: layer.digest, name: this.partName(part.platform, this.layerLabel(part, open.index)) } : null;
  }

  // ---- The ClamAV definitions (R-UI-194, R-CLAMAV-003) ----

  /** Every piece of a definition container's metadata: the header, the verification, the signature file, the members. */
  protected readonly clamav = computed(() => (this.format() === 'clamav' ? clamavFacts(this.metadata()) : null));
  /** `upstream/clamav` answers no client now: its files offer no download (R-UI-193 while closed, Q-UI-908). */
  private readonly clamavClosed = systemClosed(() => (this.format() === 'clamav' ? upstreamName(CLAMAV_KEY) : null));
  protected readonly clamavAge = computed(() => {
    const days = ageDays(this.clamav()?.builtAt ?? null, Date.now());
    return days === null ? null : ageOldText(days);
  });
  /** Only `daily` is outdated by its age (Q-UI-912). */
  protected readonly clamavOutdated = computed(() => {
    const c = this.clamav();
    return c ? isOutdated(c.database, c.builtAt, Date.now()) : false;
  });
  protected readonly outdatedWord = outdatedBadge();
  protected readonly outdatedText = outdatedNote();
  protected readonly stateText = stateText;
  protected readonly verification = computed(() => {
    const c = this.clamav();
    return c ? verificationText(c) : null;
  });
  protected readonly membersColumns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@clamav.member.name:Name` },
    { id: 'size', label: $localize`:@@pkg.file.size:Size`, numeric: true },
    {
      id: 'lines',
      label: $localize`:@@clamav.member.lines:Lines`,
      numeric: true,
      help: $localize`:@@clamav.member.lines-help:The member's lines that are neither empty nor a comment.`,
    },
  ];
  protected readonly membersCaption = $localize`:@@clamav.members:Members`;
  protected readonly checksumsHeading = $localize`:@@clamav.checksums:Checksums of the archive`;
  protected readonly memberDigestsHeading = $localize`:@@clamav.member.digests:SHA-256 of each member`;
  /** The badge class of a version's state: the one in use is the positive one (R-UI-194). */
  protected stateClass(state: ClamavState): string {
    return state === 'in_use' ? 'ok' : 'badge';
  }

  /**
   * The packages a version depends on that a repository holding the version holds (Q-UI-245, R-UI-221, Q-UI-1270): each of them is a
   * link to its page, the others stay text, in every format whose dependencies name its own packages (a Helm chart's name a chart
   * repository's). A client resolves a dependency through the repository it installs from, so a package of the same name in another
   * repository is no answer (formats/debian.md R-DEB-038): the read asks for the names in the repositories that hold the version, a virtual
   * one standing for its members, a remote one for what it has cached. One read for every name of the version, bounded; a name past the
   * bound stays text.
   */
  private readonly dependencyNames = computed(
    () => {
      const d = this.detail();
      if (!d || !perFormat(LINKED_DEPENDENCIES, d.format, false)) return undefined;
      const names = dependencyNames(this.dependencies()).slice(0, MAX_DEPENDENCY_LOOKUPS);
      const repositories = d.repositories.map((r) => r.key);
      return names.length > 0 && repositories.length > 0 ? { format: d.format, names, repositories } : undefined;
    },
    {
      equal: (a, b) =>
        a?.format === b?.format &&
        (a?.names ?? []).join('\n') === (b?.names ?? []).join('\n') &&
        (a?.repositories ?? []).join('\n') === (b?.repositories ?? []).join('\n'),
    },
  );
  protected readonly heldDependencies = resource({
    params: () => this.dependencyNames(),
    loader: async ({ params }): Promise<ReadonlySet<string>> => {
      try {
        const page = await this.api.list({ format: [params.format], repository: params.repositories, name: params.names })(
          null,
          params.names.length,
        );
        return heldNames(params.format, params.names, page.items);
      } catch (e) {
        // A refusal leaves every name text. A failure that may pass is no such answer: the read is made again with the page (R-UI-216).
        if (failureMayPass(e)) throw e;
        return new Set();
      }
    },
  });
  /**
   * The failure of the version's read, kept while its notice reads it again (R-UI-216); the reads beside it are read again with it
   * when they failed too, so the page that comes back is the page of a fresh load: the scanning's report (its tab, its grade, its
   * banner), the README, the tree of the documentation, the dependencies this installation holds.
   */
  protected readonly loadFailure = failureOf([this.summary, this.details], {
    also: [this.vulnerabilities, this.readme, this.docs, this.heldDependencies, this.debContents],
  });
  protected readonly readmeFailure = failureOf(this.readme);
  /** The scanning report's failure that may pass: without it, the tab Vulnerabilities, the grade and "Blocked in" were gone. */
  protected readonly vulnerabilitiesFailure = failureOf(this.vulnerabilities);
  /** The names of the dependencies this installation holds: the block links them to their pages. */
  protected readonly held = computed<ReadonlySet<string>>(() => valueOf(this.heldDependencies) ?? new Set());

  protected readonly externalRel = EXTERNAL_REL;
  protected readonly size = formatSize;

  /**
   * A Hugging Face commit's files from its listing, stored or not (formats/huggingface.md R-HF-014): a file the remote holds links to
   * its download, one it does not is listed, not linked. Null for every other version, and for a commit whose listing is not stored.
   */
  protected readonly modelFiles = computed(() => {
    const d = this.detail();
    return d && this.format() === MODEL_FORMAT ? modelFiles(d.metadata, d.files) : null;
  });
  /**
   * A PyPI version's files (formats/pypi.md R-PYPI-021, Q-UI-2017): each wheel by the Python and the platform its tags name, an sdist as
   * Source, with its size and upload time, and its attestation's badge (R-PYPI-030); its tags and SHA-256 in the row's details. Null for
   * every other format.
   */
  protected readonly pypiFiles = computed(() => {
    const d = this.detail();
    return d && this.format() === 'pypi' ? pypiFiles(d.files) : null;
  });
  protected readonly pypiFileColumns = computed<readonly TableColumn[]>(() => [
    { id: 'path', label: $localize`:@@pkg.file.path:File`, width: '14rem', help: fileSizeHelp() },
    // 7 rem holds "CPython 3.12" on one line; "CPython 3.9 or later" breaks between its words where the room is short.
    { id: 'python', label: $localize`:@@pypi.file.python:Python`, width: '7rem' },
    { id: 'platform', label: $localize`:@@pypi.file.platform:Platform`, width: '11rem' },
    { id: 'uploaded', label: $localize`:@@pypi.file.uploaded:Uploaded`, width: '7rem' },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    // No least width of its own: its badge, which does not break, is. With the Python column's 7 rem the six columns stand as a table
    // at 1,440 px as the five did.
    ...(this.signatureShown() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature` }] : []),
  ]);
  /** The words of a PyPI file's kind, under its name. */
  protected pypiKind(kind: PypiFileKind): string {
    return kind === 'wheel' ? $localize`:@@pypi.file.wheel:Wheel` : kind === 'source' ? $localize`:@@pypi.file.source:Source` : '';
  }
  /** The details of a PyPI file's row: its tags as its name writes them, its SHA-256 and its SHA-1 (R-UI-283). */
  protected pypiHashes(r: PypiFileRow): HashFact[] {
    const tags: HashFact[] =
      r.tags === null ? [] : [{ label: $localize`:@@pypi.file.tags:Tags`, value: r.tags, copyLabel: $localize`:@@pypi.file.tags-copy:Copy the tags` }];
    return [...tags, ...this.fileHashes(r.file)];
  }
  protected readonly pypiSourceWords = $localize`:@@pypi.file.source-built:Built when installed`;
  /**
   * A conda version's files (formats/conda.md R-CONDA-022): one row per file by its name, the download, with its kind and size under it
   * and its MD5, SHA-256 and SHA-1 behind the checksums button (R-UI-283); its subdir, its build and when it was stored; a remote's file
   * that no upstream record named carries the mark of R-CONDA-014. Null for every other format.
   */
  protected readonly condaFiles = computed(() => {
    const d = this.detail();
    return d && this.format() === 'conda' ? condaFileRows(d.metadata, d.files) : null;
  });
  /**
   * An R package version's files (formats/cran.md R-CRAN-024): its source package and each binary, one row named by its platform and the
   * R version of its tree, the name the download, the file's name and size under it and its MD5, SHA-256 and SHA-1 behind the checksums
   * button (R-UI-283); when it was stored. Null for every other format.
   */
  protected readonly cranFiles = computed(() => {
    const d = this.detail();
    return d && this.format() === 'cran' ? cranFileRows(d.metadata, d.files) : null;
  });
  protected readonly cranPlatform = cranPlatformName;
  protected readonly cranFileColumns = computed<readonly TableColumn[]>(() => [
    { id: 'platform', label: $localize`:@@pkg.cran.platform:Platform`, width: '14rem', help: $localize`:@@pkg.cran.platform.help:Under each platform stand the name and the size of its file.` },
    { id: 'r', label: 'R', width: '4rem' },
    { id: 'published', label: $localize`:@@pkg.conda.published:Published`, width: '7rem' },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    ...(this.signatureShown() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature` }] : []),
  ]);
  /** **Requires** of an R package (R-CRAN-024): the R version, the system's requirements, whether it compiles. */
  protected readonly cranRequires = computed(() => (this.format() === 'cran' ? cranRequires(this.metadata()) : []));
  /** The server listed the first 500 files of the version and cut the rest (view.go's maxViewFiles). */
  protected readonly condaFilesCut = computed(() => condaFilesCut(this.metadata()));
  protected readonly condaFileColumns = computed<readonly TableColumn[]>(() => [
    { id: 'path', label: $localize`:@@pkg.file.path:File`, width: '14rem', help: fileSizeHelp() },
    // 8 rem holds linux-aarch64 and emscripten-wasm32 breaks at its hyphen; a build string such as py311h1234567_0 needs 9 rem.
    { id: 'subdir', label: $localize`:@@pkg.conda.subdir:Subdir`, width: '8rem' },
    { id: 'build', label: $localize`:@@pkg.conda.build:Build`, width: '9rem' },
    { id: 'published', label: $localize`:@@pkg.conda.published:Published`, width: '7rem' },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    ...(this.signatureShown() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature` }] : []),
  ]);
  /**
   * A Maven version's files (formats/maven.md R-MVN-021, Q-MVN-46): per classifier and extension the newest build's file, the POM first,
   * named by the name Maven resolves it by and by what it is, with its size, when it was stored and its signature; the stamped name a
   * snapshot build stores it under and its SHA-256 are the row's details (R-UI-283). Null for every other format.
   */
  protected readonly mavenFiles = computed(() => {
    const d = this.detail();
    if (!d || this.format() !== 'maven') return null;
    return mavenFiles(d.metadata, d.name.slice(d.name.indexOf(':') + 1), d.version, d.files);
  });
  protected readonly mavenFileColumns = computed<readonly TableColumn[]>(() => [
    { id: 'path', label: $localize`:@@pkg.file.path:File`, width: '16rem', help: fileSizeHelp() },
    { id: 'uploaded', label: $localize`:@@pkg.maven.file.stored:Deployed`, width: '7rem' },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    ...(this.signatureShown() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature`, width: '9rem' }] : []),
  ]);
  /** The details of a Maven file's row: the name it is stored under where it differs, its build's stamp, its SHA-256 and its SHA-1 (R-UI-283). */
  protected mavenHashes(r: MavenFileRow): HashFact[] {
    const out: HashFact[] = [];
    if (r.storedName !== r.name) {
      out.push({ label: $localize`:@@pkg.maven.file.stored-as:Stored as`, value: r.storedName, copyLabel: $localize`:@@pkg.maven.file.copy-name:Copy the file name` });
    }
    if (r.build !== '') {
      out.push({ label: $localize`:@@pkg.maven.builds.stamp:Build stamp`, value: r.build, copyLabel: $localize`:@@pkg.maven.builds.copy-stamp:Copy the build stamp` });
    }
    return r.file ? [...out, ...this.fileHashes(r.file)] : out;
  }
  protected readonly mavenSigned = $localize`:@@pkg.maven.file.signed:signed`;
  /** A snapshot version's earlier builds (formats/maven.md R-MVN-009, R-MVN-021); null for a release and a snapshot of one build. */
  protected readonly mavenEarlier = computed(() => (this.format() === 'maven' ? mavenEarlierBuilds(this.metadata()) : null));
  protected readonly modelFileColumns = computed<readonly TableColumn[]>(() => [
    { id: 'path', label: $localize`:@@pkg.file.path:File`, width: '12rem', help: fileSizeHelp() },
    { id: 'stored', label: $localize`:@@pkg.file.held:In Quader`, width: '8rem' },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
  ]);
  protected readonly tableCaptionModelFiles = $localize`:@@pkg.file.model-caption:Files of this commit`;
  /** A model file's digest: a large file's SHA-256, a small file's git blob ID, as the Hub names them. */
  protected modelDigest(f: ModelFileRow): HashFact {
    return f.digestKind === 'sha256' ? sha256Fact(f.digest) : gitBlobFact(f.digest);
  }
  /** The main installation's read of a model's background downloads; null where the application has none (the Bastion's). */
  private readonly modelDownloading = inject(MODEL_DOWNLOADING, { optional: true });
  /** A background download of the model waits or runs (formats/huggingface.md R-HF-014): the commit's files are read every few seconds. */
  protected readonly downloading = signal(false);
  /** A repository's page, inside its own project. */
  protected repositoryLink(qualified: string): string[] {
    const i = qualified.indexOf('/');
    return ['/projects', qualified.slice(0, i), 'repositories', qualified.slice(i + 1)];
  }

  /**
   * The malware scan's fact per file (R-MAL-024, Q-UI-872): a column while the answer carries the member, which it does whenever the
   * scanning is on; a generated file has none.
   */
  protected readonly malwareShown = computed(() => (this.detail()?.files ?? []).some((f) => f.malware !== undefined));
  /** The version's member `malware`, its worst stored part's (R-MAL-039): the mark beside its grade (R-UI-255). */
  protected readonly versionMalware = computed<MalwareSummary | null>(() => (this.malwareMarks.available ? (this.detail()?.malware ?? null) : null));
  /** Today's signatures for the marks, the main installation's or at a Bastion its catalogue's (R-UI-258). */
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /**
   * An image index's platforms, stored of named (Q-MAL-134): the details say "3 of 10 platforms stored", counted from the index's
   * platforms and not from `partsNotStored`, which cannot count the configs and layers of a platform never fetched. Null for an image
   * of one platform and every other format.
   */
  protected readonly storedPlatforms = computed(() => {
    const platforms = this.image()?.platforms ?? [];
    if (platforms.length === 0) return null;
    return { stored: platforms.filter((p) => p.stored).length, total: platforms.length };
  });
  /**
   * The verdict of each of an image's parts by its digest (R-MAL-039): its files' (the tag's manifest document) and the parts its files
   * do not list (`malwareParts`: each platform's manifest, each config and each layer). A part not stored reads unchecked (Q-MAL-134).
   */
  private readonly partVerdicts = computed(() => {
    const d = this.detail();
    const out = new Map<string, MalwareStatus>();
    for (const f of d?.files ?? []) if (f.malware) out.set(f.sha256, f.malware);
    for (const p of d?.malwareParts ?? []) out.set(p.sha256, p.malware);
    return out;
  });
  /** A part's verdict by its digest, `sha256:<hex>` or the bare hex; null where the answer has none. */
  protected partMalware(digest: string): MalwareStatus | null {
    const hex = digest.slice(digest.indexOf(':') + 1);
    return this.partVerdicts().get(hex) ?? null;
  }
  /** The image's parts have a column of marks while the answer carries their verdicts. */
  protected readonly partsMalwareShown = computed(
    () => this.malwareMarks.available && this.partVerdicts().size > 0 && this.detail()?.malwareParts !== undefined,
  );
  /** The files the gate refuses now, each with a banner above the tabs (R-MAL-024). */
  protected readonly refusedFiles = computed(() => (this.detail()?.files ?? []).filter((f) => f.malware?.refused === true));
  /**
   * Why a refused file could not be checked, the words after "could not be checked for malware:" (R-MAL-024, Q-UI-1204): the limit
   * it passed in plain words with its configured value, or the reason; empty when the verdict names none.
   */
  protected notCheckedWhy(m: MalwareStatus | undefined): string {
    return m ? malwareReasonText(m.state, m.reason, m.limit, m.limitValue) : '';
  }
  protected readonly fileTitle = fileTitle;
  /** The file name of a path. */
  protected fileName(path: string): string {
    return path.split('/').filter((p) => p !== '').pop() ?? path;
  }

  /**
   * The badge per file (R-SIG-035): a column while some file carries one of the four states with a badge or a repository's gate refuses
   * it (R-SIG-074); a file without either shows no value, and the tab Signatures says why.
   */
  protected readonly signatureShown = computed(() =>
    (this.detail()?.files ?? []).some((f) => f.signatures?.refused === true || hasSignatureBadge(f.signatures)),
  );

  // ---- The signature gate of the repositories that hold the version (R-SIG-074) ----

  /** The gate's release the page provides (R-SIG-070, views/acts.ts); none in an application without the main installation's acts. */
  protected readonly gateAct = inject(GATE_ACT, { optional: true });
  /** Add signature the page provides (Q-ANS-145, views/acts.ts): the act decides the format and the reader's right to deploy. */
  protected readonly signAct = inject(SIGNATURE_ADD_ACT, { optional: true });
  private readonly reloadDetails = (): void => {
    this.details.reload();
  };
  protected reasonWord(reason: SignatureGateRefusedReason | null | undefined): string {
    return gateReasonWord(reason ?? 'missing');
  }
  /**
   * The artifacts a repository's gate refuses now, one banner each: the repository that holds the file (its content route names it),
   * the artifact as a reader names it (the version where it has one file there, else the file) and the reason. While a Bastion hides
   * its repositories the banner names none (R-UI-274), so an artifact refused for one reason in two of them is one banner. One refused
   * for want of its publisher's signature in a local repository offers the page's Add signature there (Q-ANS-145).
   */
  protected readonly signatureRefusals = computed(() => {
    const files = this.detail()?.files ?? [];
    const perRepository = new Map<string, number>();
    for (const f of files) {
      const r = repositoryOfContent(f.contentUrl) ?? '';
      perRepository.set(r, (perRepository.get(r) ?? 0) + 1);
    }
    const unnamed = new Set<string>();
    return files
      .filter((f) => f.signatures?.refused === true)
      .filter((f) => {
        if (this.repositoriesShown()) return true;
        const once = `${f.sha256} ${f.signatures?.refusedReason ?? 'missing'}`;
        if (unnamed.has(once)) return false;
        unnamed.add(once);
        return true;
      })
      .map((f) => {
        const repository = repositoryOfContent(f.contentUrl) ?? '';
        return {
          repository,
          sha256: f.sha256,
          name: perRepository.get(repository) === 1 ? this.heading() : this.fileTitle(f.path, f.label),
          reason: (f.signatures?.refusedReason ?? 'missing') as SignatureGateReason,
        };
      })
      .map((f) => {
        const act: GateActInputs = {
          act: 'release',
          place: 'banner',
          repository: f.repository,
          artifact: { name: f.name, sha256: f.sha256, reason: f.reason },
          state: null,
          changed: this.reloadDetails,
        };
        return { ...f, act, sign: this.signInputs(f.repository, f.reason) };
      });
  });
  /** The inputs of Add signature for an artifact refused in `repository`, null where the place is not offered or nothing can be signed. */
  private signInputs(repository: string, reason: SignatureGateReason): SignatureAddActInputs | null {
    const d = this.detail();
    if (!d || !this.signAct?.offered() || reason !== 'missing' || !this.localHolders().has(repository)) return null;
    return { repository, place: 'banner', format: this.format(), package: this.pkg()?.name ?? this.name(), version: d.version, changed: this.reloadDetails };
  }
  /** The platforms of an image index, which pass through the index's own signature (R-SIG-063). */
  protected readonly imagePlatforms = computed(() => (this.image()?.platforms ?? []).map((p) => p.platform));
  /** The version's member `signatures` while it carries a badge (R-SIG-035). */
  protected readonly signatureBadged = computed(() => this.badged(this.detail()?.signatures));
  protected badged(s: SignatureStatus | undefined): SignatureStatus | null {
    return hasSignatureBadge(s) ? s : null;
  }

  protected readonly fileColumns = computed<readonly TableColumn[]>(() => [
    // One form at 1,440 and 1,024 px whatever the files hold (Q-UI-1002, the rule of Q-UI-969): a file's size and its SHA-256 stand under
    // its path, the hash as its first twelve characters with the whole as its title and its copy button; the malware scan and the
    // signature keep their columns. Blocks only at 390 px.
    { id: 'path', label: $localize`:@@pkg.file.path:File`, width: '12rem', help: fileSizeHelp() },
    ...(this.malwareShown() ? [malwareColumn('file')] : []),
    ...(this.signatureShown() ? [{ id: 'signature', label: $localize`:@@pkg.file.signature:Signature`, width: '9rem' }] : []),
  ]);
  /**
   * Whether a file is held by a system repository of the project `upstream` (R-UI-193): its `contentUrl` is the content route of
   * one, which answers every download 404 like its address for downloads by path (R-REPO-070, R-REPO-075), so it offers no download
   * (Q-UI-898). The API names the holding repository in that route only.
   */
  protected inSystemRepository(f: { readonly contentUrl: string }): boolean {
    if (f.contentUrl.startsWith(CLAMAV_CONTENT)) return this.clamavClosed();
    return SYSTEM_CONTENT.some((prefix) => f.contentUrl.startsWith(prefix));
  }
  /** The block Properties of the version's lead file in its tab Details, where the page provides it (Q-UI-1840): a Bastion's none. */
  protected readonly propertiesAct = inject(VERSION_PROPERTIES, { optional: true });
  /**
   * The inputs of the block: the lead file (a remote image tag's is its manifest, storage.md Q-STOR-799) and its repository, the virtual
   * repositories that hold the version; null for a version without a lead file and one of a system repository, whose files Quader writes,
   * whether or not it serves clients (R-REPO-070, R-REPO-075): the same rule as a file's and a folder's Details.
   */
  protected readonly propertiesInputs = computed<VersionPropertiesInputs | null>(() => {
    const d = this.detail();
    const lead = d?.files.find((f) => f.lead === true);
    const repository = lead ? repositoryOfContent(lead.contentUrl) : null;
    if (!d || !lead || repository === null || isSystemRepositoryName(repository)) return null;
    const through = d.repositories.filter((r) => r.class === 'virtual' && r.available).map((r) => r.key);
    return { repository, path: lead.path, through, shown: this.activeTab() === 'details' };
  });
  /** Share by link of a version's file, where the page provides it (R-UI-278): the Bastion's page provides none. */
  protected readonly linkAct = inject(FILE_LINK_ACT, { optional: true });
  /** The local repositories that hold the version: a link opens a stored file of one (storage.md R-STOR-112, Q-STOR-538). */
  private readonly localHolders = computed(
    () => new Set((this.detail()?.repositories ?? []).filter((r) => r.available && r.class === 'local').map((r) => r.key)),
  );
  /** The inputs of Share by link for a file a local repository holds, null where the place is not offered or a link cannot exist. */
  protected linkInputs(f: PackageVersion['files'][number]): FileLinkActInputs | null {
    const repository = repositoryOfContent(f.contentUrl);
    if (!this.linkAct?.offered() || repository === null || !this.localHolders().has(repository) || this.inSystemRepository(f)) return null;
    return { repository, path: f.path, label: f.label };
  }
  /** The repositories that hold the version and are disabled: they answer every download 404 (R-REPO-005, Q-UI-965). */
  private readonly disabledHolders = computed(
    () => new Set((this.detail()?.repositories ?? []).filter((r) => !r.available && r.class !== 'virtual').map((r) => r.key)),
  );
  /**
   * Whether a file is held by a disabled repository: its `contentUrl` is that repository's content route, which answers 404, so it
   * offers no download, as the file of a disabled repository does not (Q-UI-965); the install panel says why.
   */
  protected inDisabledRepository(f: { readonly contentUrl: string }): boolean {
    const repo = repositoryOfContent(f.contentUrl);
    return repo !== null && this.disabledHolders().has(repo);
  }
  /**
   * Whether a file's path is its download (Q-UI-1051): not where the malware scan's gate or a repository's signature gate refuses it
   * (Q-UI-882, R-SIG-074), and not in a system repository or a disabled one, which answer every download 404 (Q-UI-898, Q-UI-965).
   */
  protected offersDownload(f: PackageVersion['files'][number]): boolean {
    return !(f.malware?.refused === true || f.signatures?.refused === true || this.inSystemRepository(f) || this.inDisabledRepository(f));
  }
  protected readonly downloadTitle = $localize`:@@pkg.file.download-link:Download`;
  protected readonly repositoryColumns = computed<readonly TableColumn[]>(() => [
    { id: 'repository', label: $localize`:@@pkg.repo.repository:Repository` },
    { id: 'class', label: $localize`:@@pkg.repo.class:Class` },
    { id: 'published', label: this.repositoryDates().label },
  ]);
  protected readonly platformColumns: readonly TableColumn[] = [
    { id: 'platform', label: $localize`:@@pkg.image.platform:Platform` },
    { id: 'mediaType', label: $localize`:@@pkg.image.media-type:Media type` },
    { id: 'size', label: $localize`:@@pkg.image.size:Size`, numeric: true },
  ];
  protected readonly tableCaptionPlatforms = $localize`:@@pkg.image.platforms-caption:Platforms of this image index`;
  protected readonly imageFileColumns = computed<readonly TableColumn[]>(() => [
    // A model's files are named by their paths, which take the room a part's short name does not (R-OCI-049).
    this.modelFilesNamed()
      ? { id: 'part', label: $localize`:@@pkg.file.model-file:File`, width: '12rem', prefer: true }
      : { id: 'part', label: $localize`:@@pkg.file.part:Part`, width: '6rem' },
    { id: 'size', label: $localize`:@@pkg.image.size:Size`, numeric: true, width: '6rem' },
    ...(this.partsMalwareShown() ? [malwareColumn('file')] : []),
    ...(this.layersListed() ? [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true, width: '7rem' }] : []),
  ]);
  protected imageFilesCaption(platform: string | null): string {
    if (platform === null && this.modelFilesNamed()) return $localize`:@@pkg.file.oci-model-caption:Manifest, config and files of the model`;
    return platform === null
      ? $localize`:@@pkg.file.image-caption:Manifest, config and layers of the image`
      : $localize`:@@pkg.file.platform-caption:Manifest, config and layers of ${platform}:platform:`;
  }
  protected readonly notFetchedTitle = $localize`:@@pkg.image.not-fetched-title:No client has fetched this platform through Quader yet, so its manifest and its size are not held.`;
  protected readonly neverTitle = $localize`:@@pkg.ver.never-title:No client has downloaded this version through Quader yet.`;
  protected readonly copyImageDigest = $localize`:@@pkg.image.copy-digest:Copy digest`;
  protected readonly ollamaModelHeading = $localize`:@@pkg.model.heading:Model`;
  protected readonly ollamaListHeading = $localize`:@@pkg.ollama.list-heading:Model list`;
  protected readonly ollamaLayersCaption = $localize`:@@pkg.ollama.layers-caption:Layers of this model with their media types and sizes`;
  protected readonly ollamaLayerColumns: readonly TableColumn[] = [
    { id: 'layer', label: $localize`:@@pkg.ollama.col.layer:Layer`, width: '12rem' },
    { id: 'mediaType', label: $localize`:@@pkg.image.media-type:Media type`, prefer: true },
    { id: 'size', label: $localize`:@@pkg.image.size:Size`, numeric: true, width: '6rem' },
  ];
  protected readonly tableCaptionFiles = $localize`:@@pkg.file.caption:Files of this version`;
  /** Whether the page may name the repositories (a Bastion that hides them does not, Q-UI-1632): the table of Details and the docs' line. */
  protected readonly repositoriesShown = inject(REPOSITORIES_SHOWN);
  protected readonly tableCaptionRepositories = $localize`:@@pkg.repo.caption:Repositories that hold this version`;
  private readonly formatCatalog = inject(FormatCatalog);
  private readonly catalog = resource({ loader: () => this.formatCatalog.formats() });
  /** The class of a repository that holds the version: System where the format is system only (Q-UI-1203), else its class. */
  protected classText(cls: string): string {
    return classLabel(isSystemOnly(this.format(), valueOf(this.catalog)) ? 'system' : cls);
  }

  /**
   * Something of the version has not answered yet (R-UI-213): a file's malware scan, a signature check that waits (a failed one,
   * `check_failed`, runs again after a day: every minute is enough), an image's vulnerability
   * scan, the read of an image's stored configuration (R-OCI-040), or the index of a NuGet symbol package (R-NUGET-038). The page reads the version again every few seconds until it has,
   * slower the longer it waits (slowingWhile), and every minute after. A scan waits only while its state passes on its own (R-VULN-039, Q-UI-1122): a file queued for its malware
   * scan, an image queued or being scanned; one that waits for what the installation lacks (no scanner, no database) reads every minute,
   * as a page with nothing in flight, and so does a configuration the repository does not hold. A remote that renews the upstream's page
   * of the version (`refreshing`, Q-REPO-625) is in flight too, and the read after it ended: a yank, a deprecation or the mark of a
   * version the upstream no longer offers shows in place once it has landed (Q-UI-2206).
   */
  protected readonly inFlight = computed(() => {
    const d = this.detail();
    if (!d) return false;
    if (this.renewal()) return true;
    const signaturePending = (s: SignatureStatus | undefined): boolean => s?.state === 'not_checked' || s?.refusedReason === 'pending';
    if (signaturePending(d.signatures)) return true;
    if (this.debReading()) return true;
    // The job that reads a cached RPM package's header has not run yet: it writes the version's facts and its scripts at once (R-RPM-8530).
    if (d.format === 'rpm' && this.scriptNames() === null && !d.metadata['describedArch']) return true;
    if (d.files.some((f) => f.malware?.waiting === 'queued' || signaturePending(f.signatures))) return true;
    if (this.parts().some((p) => p.configuration?.state === 'not-read')) return true;
    if (this.downloading()) return true;
    if (this.symbols()?.state === 'waiting') return true;
    return (this.vulnerabilityReport()?.repositories ?? []).some((r) => checkWaits(r.grade.state));
  });

  constructor() {
    effect(() => {
      const key = this.shownVersion();
      // The README is read before the landing is fixed: one the server answers none for is no tab to open on (Q-UI-2156).
      const settled = this.details.hasValue() && !this.vulnerabilities.isLoading() && !this.summary.isLoading() && !this.readme.isLoading();
      const first = this.firstTab();
      untracked(() => {
        if (settled && first && this.landingTab()?.key !== key) this.landingTab.set({ key, id: first });
      });
    });
    live({
      reload: async () => {
        const id = valueOf(this.summary)?.id;
        const version = this.shown();
        if (!id || !version) return;
        const contents = this.debContentsValue();
        const shown = this.shownVersion();
        await Promise.all([
          refreshResource(this.details, () => this.api.version(id, version)),
          this.switchVersions.hasValue()
            ? refreshResource(this.switchVersions, async () => (await this.api.versions(id, { sort: '-version' })(null, SWITCH_VERSIONS)).items)
            : Promise.resolve(),
          this.vulnerabilities.hasValue()
            ? refreshResource(this.vulnerabilities, () => noneOnRefusal(this.vulnerabilityApi.versionReport(id, version)))
            : Promise.resolve(),
          // The reader of a Debian package file runs after the upload (R-DEB-039): its contents are read again until it ran.
          this.debReading()
            ? refreshResource(this.debContents, () => this.api.contents(id, version, { limit: 100 }))
            : Promise.resolve(),
        ]);
        if (contents && contents.state !== 'pending') this.debRead.set(shown);
      },
      // Fast while something has just started, slower while it waits long (a scan in a long queue), the idle cadence after ten
      // minutes (R-UI-213).
      every: slowingWhile(() => this.inFlight()),
    });
    // Whether a background download of a model runs (formats/huggingface.md R-HF-014): at once when the model's page opens, then every
    // minute, and as often as the commit is read while one runs; the commit's read above follows it through inFlight.
    const modelWatch = live({
      reload: async () => {
        const p = this.pkg();
        if (p && this.modelDownloading) this.downloading.set(await this.modelDownloading(p.repositories, p.name));
      },
      every: slowingWhile(() => this.downloading()),
      when: () => this.format() === MODEL_FORMAT && this.modelDownloading !== null,
    });
    const packageId = computed(() => this.pkg()?.id);
    effect(() => {
      if (packageId() !== undefined && this.format() === MODEL_FORMAT) untracked(() => void modelWatch.now());
    });
    // The page records the package it opened in "recently opened" (R-UI-007) and names it in the trail.
    effect(() => {
      const s = valueOf(this.summary);
      if (s) untracked(() => this.packageOpened.emit(s));
    });
    // The page's acts are about the version shown.
    effect(() => {
      const d = this.detail() ?? null;
      untracked(() => this.versionShown.emit(d));
    });
    // The tree is asked for when a tab that shows it is open, and then once for the version (R-UI-060).
    effect(() => {
      if (!this.wantsDocs()) return;
      const key = this.docsKey();
      untracked(() => this.docsAsked.set(key));
    });
  }

  protected selectTab(index: number): void {
    const id = this.tabs()[index]?.id;
    if (id && id !== this.tabs()[this.activeIndex()]?.id) void this.router.navigate([], { queryParams: { tab: id }, queryParamsHandling: 'merge' });
  }
}
