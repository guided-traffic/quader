import { Injectable, Provider } from '@angular/core';
import { applyMergePatch, JsonObject } from '../../shared/merge-patch';
import { AuditApi, AuditEvent, AuditFilters, AuditGroup, AuditRow, AuditTimeline, ExportFormat } from '../audit-api';
import { inNetwork } from '../../features/audit/audit-address';
import {
  Endpoint,
  EndpointsApi,
  ExposureCheck,
  ExposureCheckRequest,
  ExposureRule,
  RuleFilters,
  ruleEtag,
} from '../endpoints-api';
import { Child, FilesApi, Item, ItemStats, UploadRequest } from '../files-api';
import { Job, JobFilters, JobReference, JobsApi, Task } from '../jobs-api';
import { Page, PageFetcher } from '../pagination';
import { ApiError } from '../problem';
import { ConnectionTestResult, ConnectionTestRun } from '../connection-test';
import { streamed, upstreamTestPassed } from './fakes-upstream-test';
import {
  CacheInvalidation,
  DeleteOutcome,
  FormatDescriptor,
  MirrorFailure,
  MirrorFailurePage,
  MirrorSkippedPage,
  MirrorSkippedVersion,
  MirrorStatus,
  UpstreamSignatures,
  Repository,
  RepositoriesApi,
  RepositoryClass,
  RepositoryConsumerView,
  RepositoryDefaults,
  RepositoryFilters,
  RepositoryQuickSetup,
  RepositoryResolution,
  RepositorySet,
  RepositorySummary,
  UpstreamPreset,
  UpstreamTestBody,
  Versioned,
  refOf,
  repoRef,
  repositoryUrl,
} from '../repositories-api';

/*
 * In-memory fakes of the catalog services (repositories, files, endpoints, audit, jobs) for the
 * component tier (R-UI-047). They keep the behaviour the screens depend on: cursor paging, ETag
 * checks that answer 412, and the field errors of the real validation.
 */

/** A document as a read shows it: a password given as a value is sealed and reads as `{"set": true}` (R-REPO-033). */
function sealed(doc: JsonObject): JsonObject {
  const remote = doc['remote'] as JsonObject | undefined;
  const password = remote?.['password'] as JsonObject | undefined;
  if (password && typeof password['value'] === 'string') remote!['password'] = { set: true };
  return doc;
}

function paged<T>(all: readonly T[]): PageFetcher<T> {
  return async (cursor, limit): Promise<Page<T>> => {
    const start = cursor === null ? 0 : Number(cursor);
    const end = start + limit;
    return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
  };
}

function notFound(): ApiError {
  return new ApiError(
    404,
    { code: 'not_found', detail: 'not found', requestId: 'rid-404' },
    'rid-404',
  );
}

/*
 * The upstream presets of each format as the catalog serves them (R-REPO-062; internal/formats/<format>/format.go). A fake format
 * of the component tier names the presets of its real format, so a screen meets the buttons, the default URL and the hosts it
 * meets on a real installation.
 */
export const NPM_PRESETS: readonly UpstreamPreset[] = [
  { id: 'npmjs', displayName: 'npm public registry', url: 'https://registry.npmjs.org/', extraHosts: [], default: true },
];
export const GENERIC_PRESETS: readonly UpstreamPreset[] = [
  { id: 'github', displayName: 'GitHub releases', url: 'https://github.com/', extraHosts: [], default: true },
  {
    id: 'flutter-sdk',
    displayName: 'Flutter SDK',
    url: 'https://storage.googleapis.com/',
    extraHosts: [],
    default: false,
    deliverOnly: ['flutter_infra_release/**', 'download.flutter.io/**'],
  },
];
export const NUGET_PRESETS: readonly UpstreamPreset[] = [
  {
    id: 'nuget-org',
    displayName: 'nuget.org',
    url: 'https://api.nuget.org/v3/index.json',
    extraHosts: [{ pattern: '*.nuget.org', sendCredentials: false }, { pattern: '*.blob.core.windows.net', sendCredentials: false }],
    default: true,
  },
  {
    id: 'powershell-gallery',
    displayName: 'PowerShell Gallery',
    url: 'https://www.powershellgallery.com/api/v2/',
    extraHosts: [{ pattern: 'cdn.powershellgallery.com', sendCredentials: false }],
    default: false,
  },
  {
    id: 'chocolatey',
    displayName: 'Chocolatey community',
    url: 'https://community.chocolatey.org/api/v2/',
    extraHosts: [{ pattern: 'packages.chocolatey.org', sendCredentials: false }],
    default: false,
    terms: { url: 'https://chocolatey.org/terms', note: 'chocolatey', version: '2026-06-03' },
    maxUpstreamRequestsPerMinute: 15,
  },
];
export const OCI_PRESETS: readonly UpstreamPreset[] = [
  {
    id: 'docker-hub',
    displayName: 'Docker Hub',
    url: 'https://registry-1.docker.io/',
    extraHosts: [{ pattern: 'auth.docker.io', sendCredentials: true }],
    default: true,
  },
  { id: 'quay', displayName: 'Quay', url: 'https://quay.io/', extraHosts: [], default: false },
  { id: 'ghcr', displayName: 'GitHub (ghcr.io)', url: 'https://ghcr.io/', extraHosts: [], default: false },
  {
    id: 'gitlab',
    displayName: 'GitLab',
    url: 'https://registry.gitlab.com/',
    extraHosts: [{ pattern: 'gitlab.com', sendCredentials: true }],
    default: false,
  },
];
export const DEB_PRESETS: readonly UpstreamPreset[] = [
  { id: 'debian', displayName: 'Debian', url: 'https://deb.debian.org/debian/', extraHosts: [], default: true },
  {
    id: 'debian-security',
    displayName: 'Debian security updates',
    url: 'https://deb.debian.org/debian-security/',
    extraHosts: [],
    default: false,
  },
  { id: 'ubuntu', displayName: 'Ubuntu', url: 'https://archive.ubuntu.com/ubuntu/', extraHosts: [], default: false },
  {
    id: 'ubuntu-security',
    displayName: 'Ubuntu security updates',
    url: 'https://security.ubuntu.com/ubuntu/',
    extraHosts: [],
    default: false,
  },
  { id: 'ubuntu-ports', displayName: 'Ubuntu ports', url: 'https://ports.ubuntu.com/ubuntu-ports/', extraHosts: [], default: false },
  {
    id: 'debian-archive',
    displayName: 'Debian archive (old releases)',
    url: 'https://archive.debian.org/debian/',
    extraHosts: [],
    default: false,
    settingNames: ['acceptExpiredKeys', 'acceptExpiredReleases'],
    oldReleases: true,
  },
  { id: 'ubuntu-old-releases', displayName: 'Ubuntu old releases', url: 'https://old-releases.ubuntu.com/ubuntu/', extraHosts: [], default: false, oldReleases: true },
];
export const ANSIBLE_PRESETS: readonly UpstreamPreset[] = [
  {
    id: 'galaxy',
    displayName: 'Ansible Galaxy',
    url: 'https://galaxy.ansible.com/api/',
    extraHosts: [
      { pattern: 'github.com', sendCredentials: false },
      { pattern: 'codeload.github.com', sendCredentials: false },
    ],
    default: true,
  },
];

/** The Terraform format's well-known registries (internal/formats/terraform/format.go, R-TF-018): neither receives the credential. */
export const TERRAFORM_PRESETS: readonly UpstreamPreset[] = [
  {
    id: 'terraform-registry',
    displayName: 'Terraform Registry',
    url: 'https://registry.terraform.io/',
    extraHosts: [
      { pattern: 'releases.hashicorp.com', sendCredentials: false },
      { pattern: 'github.com', sendCredentials: false },
      { pattern: 'codeload.github.com', sendCredentials: false },
    ],
    default: true,
  },
  {
    id: 'opentofu-registry',
    displayName: 'OpenTofu Registry',
    url: 'https://registry.opentofu.org/',
    extraHosts: [
      { pattern: 'api.opentofu.org', sendCredentials: false },
      { pattern: 'github.com', sendCredentials: false },
      { pattern: 'codeload.github.com', sendCredentials: false },
    ],
    default: false,
  },
];

export const GENERIC_FORMAT: FormatDescriptor = {
  name: 'generic',
  displayName: 'Generic',
  classes: ['local', 'remote', 'virtual'],
  // The server's clients (internal/formats/generic/generic.go), in its order.
  clients: [
    { id: 'curl', displayName: 'curl' },
    { id: 'wget', displayName: 'wget' },
    { id: 'powershell', displayName: 'PowerShell (Invoke-WebRequest)' },
  ],
  layout: 'generic',
  protocolBasePath: '/files/{project}/{key}/',
  upstreamPresets: [...GENERIC_PRESETS],
  defaultMetadataTtlSeconds: 3600,
  defaultNotFoundTtlSeconds: 1800,
  defaultMaxArtifactBytes: null,
  patternSubject: 'path',
  packageNames: false,
  sourceAccess: false,
  pathPatterns: true,
  priorityMembers: false,
  pinsAndClaims: false,
  checksumSidecars: true,
  vulnerabilityScanning: false,
  yanks: false,
  copies: false,
  renames: false,
  mirror: false,
  mirrorReach: null,
  passThrough: true,
  folderProbe: null,
  settingsSchema: null,
  wiki: false,
  unlistable: true,
  systemOnly: false,
  namespaces: null,
  signatureKinds: [{ name: 'signature file', role: 'publisher' }],
  signingKeys: null,
  indexState: false,
  reindex: false,
  upstreamSignatures: false,
  screenUpload: null,
  clientsBaseUrl: 'https://quader.example.net',
  refusedKeys: [],
  refusedKeysReason: null,
};

/**
 * ClamAV's definitions as the catalog lists them (internal/formats/clamav/format.go, R-CLAMAV-001): the class local only, and system
 * only, so no creation offers it. The fake's catalog holds it by default, so that every screen's test meets a system-only format.
 */
export const CLAMAV_DEFINITIONS_FORMAT: FormatDescriptor = {
  name: 'clamav',
  displayName: 'ClamAV definitions',
  classes: ['local'],
  clients: [{ id: 'freshclam', displayName: 'freshclam' }],
  layout: 'clamav',
  protocolBasePath: '/api/clamav/{project}/{key}/',
  upstreamPresets: [],
  defaultMetadataTtlSeconds: null,
  defaultNotFoundTtlSeconds: null,
  defaultMaxArtifactBytes: null,
  patternSubject: 'path',
  packageNames: true,
  sourceAccess: false,
  pathPatterns: false,
  priorityMembers: false,
  pinsAndClaims: false,
  checksumSidecars: false,
  vulnerabilityScanning: false,
  yanks: false,
  copies: false,
  renames: false,
  mirror: false,
  mirrorReach: null,
  passThrough: false,
  folderProbe: null,
  settingsSchema: null,
  wiki: false,
  unlistable: false,
  systemOnly: true,
  namespaces: null,
  signatureKinds: [],
  signingKeys: null,
  indexState: false,
  reindex: false,
  upstreamSignatures: false,
  screenUpload: null,
  clientsBaseUrl: 'https://quader.example.net',
  refusedKeys: [],
  refusedKeysReason: null,
};

/** The settings schema npm registers (internal/formats/npm/settings.schema.json), as the catalog serves it. */
export const NPM_SETTINGS_SCHEMA = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  additionalProperties: false,
  properties: {
    latestGuard: {
      title: 'Guard the latest tag',
      description:
        'A publish of a version below latest, or of a pre-release while latest is a release, is stored without moving latest. Turn it off if every publish under latest should move it.',
      type: 'boolean',
      default: true,
      'x-quader-classes': ['local'],
    },
    serveRemovedVersions: {
      title: 'Serve removed versions',
      description:
        'Keep serving and listing the cached versions and packages that the upstream has removed, so that builds that pinned them keep working. Turn it off to stop serving what the upstream took down; the malware scan and the vulnerability block apply either way.',
      type: 'boolean',
      default: true,
      'x-quader-classes': ['remote'],
    },
    latestStrategy: {
      title: 'Latest tag strategy',
      description: 'Which latest tag this virtual repository offers when the latest tags of its members differ.',
      type: 'string',
      enum: ['highest-member-latest', 'newest-published'],
      'x-quader-enum-titles': { 'highest-member-latest': 'Highest version', 'newest-published': 'Most recently published' },
      default: 'highest-member-latest',
      'x-quader-classes': ['virtual'],
    },
    distTagStrategy: {
      title: 'Dist-tag strategy',
      description: 'Which value the other dist-tags, such as next or beta, take when the values of the members differ.',
      type: 'string',
      enum: ['member-order', 'highest-semver', 'newest-published'],
      'x-quader-enum-titles': {
        'member-order': 'First member in order',
        'highest-semver': 'Highest version',
        'newest-published': 'Most recently published',
      },
      default: 'member-order',
      'x-quader-classes': ['virtual'],
    },
  },
};

/**
 * npm's members plus the constructs a format may add (a nested object of one class, an enum, a
 * nullable URI, durations and sizes as strings, an integer, an array the form does not edit).
 */
export const RICH_SETTINGS_SCHEMA = {
  type: 'object',
  additionalProperties: false,
  properties: {
    latestGuard: { type: 'boolean', default: true, 'x-quader-classes': ['local'] },
    serveRemovedVersions: { type: 'boolean', default: false, 'x-quader-classes': ['remote'] },
    audit: {
      type: 'object',
      description: 'The security audit.',
      additionalProperties: false,
      'x-quader-classes': ['remote'],
      properties: {
        // One value with a label and one without, which the select shows as it is written.
        mode: { type: 'string', enum: ['forward', 'disabled'], 'x-quader-enum-titles': { forward: 'Forward to an advisory service' }, default: 'forward' },
        providerURL: { type: ['string', 'null'], format: 'uri', default: null },
        timeout: { type: 'string', default: '30s', description: 'A duration such as 30s.' },
        maxBodySize: { type: 'string', default: '10MiB' },
        retries: { title: 'Retries', type: 'integer', default: 2 },
        hosts: { type: 'array', items: { type: 'object' } },
      },
    },
    latestStrategy: {
      type: 'string',
      enum: ['highest-member-latest', 'newest-published'],
      default: 'highest-member-latest',
      'x-quader-classes': ['virtual'],
    },
  },
};

/** A package format as the catalog could list it: name patterns, versions, tags and settings. */
export const PACKAGE_FORMAT: FormatDescriptor = {
  ...GENERIC_FORMAT,
  screenUpload: { served: true, hosts: [] },
  clientsBaseUrl: 'https://quader.example.net',
  unlistable: false,
  name: 'npm',
  reindex: true,
  displayName: 'npm',
  // npm's copier takes a version into another npm repository (R-STOR-119, formats/npm.md R-NPM-008).
  copies: true,
  namespaces: { kind: 'scope', separator: '/', marker: '@', nested: false },
  classes: ['local', 'remote', 'virtual'],
  clients: [
    { id: 'npm', displayName: 'npm' },
    { id: 'pnpm', displayName: 'pnpm' },
    { id: 'yarn', displayName: 'Yarn Berry (2 and later)' },
    { id: 'yarn-classic', displayName: 'Yarn Classic (1.x)' },
  ],
  protocolBasePath: '/api/npm/{project}/{key}/',
  upstreamPresets: [...NPM_PRESETS],
  // The period the form's tests set themselves: none in the field until a test's defaults bring one.
  defaultMetadataTtlSeconds: null,
  patternSubject: 'name',
  packageNames: true,
  sourceAccess: false,
  pathPatterns: true,
  vulnerabilityScanning: true,
  yanks: false,
  mirror: true,
  mirrorReach: 'upstream',
  settingsSchema: NPM_SETTINGS_SCHEMA,
  wiki: true,
  systemOnly: false,
  signatureKinds: [
    { name: 'registry signature', role: 'registry' },
    { name: 'provenance attestation', role: 'provenance' },
    { name: 'publish attestation', role: 'registry' },
  ],
};

/** The settings schema NuGet registers (internal/formats/nuget/settings.schema.json), as the catalog serves it. */
export const NUGET_SETTINGS_SCHEMA = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  additionalProperties: false,
  properties: {
    deleteMode: {
      title: 'Delete mode',
      description:
        "What dotnet nuget delete and nuget delete do in this repository: Unlist hides the version from search and keeps it downloadable, Delete for good removes it. A delete in Quader's own pages or API always removes the version.",
      type: 'string',
      enum: ['unlist', 'delete'],
      'x-quader-enum-titles': { unlist: 'Unlist', delete: 'Delete for good' },
      default: 'unlist',
      'x-quader-classes': ['local'],
    },
    forwardSearch: {
      title: 'Forward search',
      description:
        'Pass searches on to the upstream, so that clients also find packages nobody has fetched through Quader yet. Turn it off to search only what this repository has cached and to keep search terms inside your network.',
      type: 'boolean',
      default: true,
      'x-quader-classes': ['remote'],
    },
  },
};

/** NuGet as the catalog lists it: the .NET CLI, nuget.exe, Visual Studio, PowerShell and Chocolatey, and its settings. */
export const NUGET_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'nuget',
  displayName: 'NuGet',
  clients: [
    { id: 'dotnet', displayName: '.NET CLI (dotnet)' },
    { id: 'nuget', displayName: 'NuGet CLI (nuget.exe)' },
    { id: 'visual-studio', displayName: 'Visual Studio' },
    { id: 'powershell', displayName: 'PowerShell (PSResourceGet)' },
    { id: 'chocolatey', displayName: 'Chocolatey CLI (choco)' },
  ],
  protocolBasePath: '/api/nuget/{project}/{key}/v3/',
  upstreamPresets: [...NUGET_PRESETS],
  settingsSchema: NUGET_SETTINGS_SCHEMA,
  wiki: true,
  systemOnly: false,
  signatureKinds: [
    { name: 'author signature', role: 'publisher' },
    { name: 'repository signature', role: 'registry' },
  ],
};

/**
 * OCI as the catalog lists it (internal/formats/oci/format.go): the three classes, the four registries of its presets, the
 * periods of 300 s, the server's eight clients, the registry root as base path. Its settings schema is not copied.
 */
export const OCI_FORMAT: FormatDescriptor = {
  ...GENERIC_FORMAT,
  unlistable: false,
  // A Helm chart's README is wiki content (R-OCI-042, R-AUTHZ-034).
  wiki: true,
  name: 'oci',
  namespaces: { kind: 'path', separator: '/', marker: '', nested: true },
  signatureKinds: [
    { name: 'Notation', role: 'publisher' },
    { name: 'Sigstore bundle', role: 'publisher' },
    { name: 'cosign signature', role: 'publisher' },
    { name: 'provenance attestation', role: 'provenance' },
    { name: 'attestation or SBOM', role: 'attestation' },
  ],
  vulnerabilityScanning: true,
  yanks: false,
  displayName: 'OCI (Docker)',
  classes: ['local', 'remote', 'virtual'],
  // The server's clients (internal/formats/oci/setup.go), in its order.
  clients: [
    { id: 'docker', displayName: 'Docker CLI (with Buildx)' },
    { id: 'podman', displayName: 'Podman' },
    { id: 'helm', displayName: 'Helm' },
    { id: 'docker-model', displayName: 'Docker Model Runner (docker model)' },
    { id: 'modctl', displayName: 'modctl' },
    { id: 'kit', displayName: 'KitOps (kit)' },
    { id: 'wkg', displayName: 'wkg' },
    { id: 'oras', displayName: 'ORAS' },
  ],
  protocolBasePath: '/v2/{project}/{key}/',
  upstreamPresets: [...OCI_PRESETS],
  defaultMetadataTtlSeconds: 300,
  defaultNotFoundTtlSeconds: 300,
  patternSubject: 'name',
  packageNames: true,
  sourceAccess: false,
  pathPatterns: true,
  mirror: true,
  mirrorReach: 'upstream',
};

/**
 * The settings schema Debian registers (internal/formats/deb/settings.schema.json) with the constructs the form meets in it: arrays of
 * strings, an array whose items are an enum, a long nullable string and a nested object of the remote class. The read-only
 * `upstreamKeyList` is not part of the registered schema.
 */
export const DEB_SETTINGS_SCHEMA = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  additionalProperties: false,
  properties: {
    architectures: {
      description: 'The architectures apt clients can install from, such as amd64 and arm64; in a local repository an upload of another architecture adds it.',
      type: 'array',
      minItems: 1,
      uniqueItems: true,
      default: ['amd64', 'arm64'],
      'x-quader-classes': ['local', 'virtual'],
      items: { type: 'string' },
    },
    compression: {
      description: 'Package indexes are always offered gzip-compressed; choose xz to offer smaller xz-compressed ones as well.',
      type: 'array',
      maxItems: 1,
      uniqueItems: true,
      default: [],
      'x-quader-classes': ['local', 'virtual'],
      items: { type: 'string', enum: ['xz'] },
    },
    origin: { description: 'The origin apt reports for this repository, which pinning rules can match.', type: 'string', default: 'quader', 'x-quader-classes': ['local', 'virtual'] },
    label: { description: "The label apt reports for this repository, which pinning rules can match. Left empty, it is the repository's key.", type: 'string', 'x-quader-classes': ['local', 'virtual'] },
    suites: { description: 'The suites to serve from the remote members, such as bookworm-backports.', type: 'array', default: [], 'x-quader-classes': ['virtual'], items: { type: 'string' } },
    components: { description: 'The components to serve, such as main and contrib, merged from all members.', type: 'array', default: ['main'], 'x-quader-classes': ['virtual'], items: { type: 'string' } },
    upstreamKeys: {
      description: "The upstream's public signing keys, pasted as one armored OpenPGP block of up to 32 keys.",
      type: ['string', 'null'],
      default: null,
      'x-quader-classes': ['remote'],
      maxLength: 262144,
    },
    acceptExpiredKeys: { title: 'Accept signatures of expired keys', description: 'For an archive that no longer changes.', type: 'boolean', default: false, 'x-quader-classes': ['remote'] },
    acceptExpiredReleases: { title: 'Accept releases past their Valid-Until', description: 'For an archive that no longer changes.', type: 'boolean', default: false, 'x-quader-classes': ['remote'] },
    mirror: {
      description: 'What a mirror of the APT archive keeps.',
      type: 'object',
      additionalProperties: false,
      'x-quader-classes': ['remote'],
      properties: {
        suites: { description: 'The suites to mirror, such as bookworm and bookworm-updates. A mirror needs at least one.', type: 'array', default: [], items: { type: 'string' } },
        components: { description: 'The components to keep, such as main, contrib or non-free-firmware.', type: 'array', default: ['main'], items: { type: 'string' } },
        architectures: { description: 'The architectures whose packages are kept, such as amd64.', type: 'array', default: ['amd64'], items: { type: 'string' } },
        translations: { description: 'The languages of the package descriptions to keep, such as en or de.', type: 'array', default: ['en'], items: { type: 'string' } },
        sources: { description: 'Also keep the source packages.', type: 'boolean', default: false },
      },
    },
  },
};

/** Debian (APT) as the catalog lists it (internal/formats/deb/format.go): the three classes, one client for apt and apt-get. */
export const DEB_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'deb',
  displayName: 'Debian (APT)',
  clients: [{ id: 'apt', displayName: 'APT (apt, apt-get)' }],
  // The connection test asks the release of a suite a person names (Q-DEB-76160).
  folderProbe: 'dists/<suite>/Release',
  protocolBasePath: '/api/deb/{project}/{key}/',
  upstreamPresets: [...DEB_PRESETS],
  settingsSchema: DEB_SETTINGS_SCHEMA,
  wiki: false,
  systemOnly: false,
  signatureKinds: [{ name: 'release signature', role: 'registry' }],
  signingKeys: { kind: 'openpgp', rotation: 'co-sign', remotes: false },
  indexState: true,
  pathPatterns: false,
  // Debian's advisories are not matched yet (internal/api/v1/registry_format_test.go).
  vulnerabilityScanning: false,
  yanks: false,
};

/** The directories in effect for an Alpine remote that names none: the schema's default, and those of the preset OpenWrt (Q-APK-108070). */
export const ALPINE_DIRECTORIES = ['latest-stable/main/x86_64', 'latest-stable/community/x86_64'] as const;
export const OPENWRT_DIRECTORIES = [
  ...['base', 'luci', 'packages', 'routing', 'telephony', 'video'].map((feed) => `releases/25.12.6/packages/x86_64/${feed}`),
  'releases/25.12.6/targets/x86/64/packages',
];

/** Alpine (apk) as the catalog lists it (internal/formats/apk/presets.go, settings.schema.json), as far as a remote's forms read it. */
export const APK_FORMAT: FormatDescriptor = {
  ...DEB_FORMAT,
  name: 'apk',
  displayName: 'Alpine (apk)',
  clients: [{ id: 'apk', displayName: 'apk' }],
  folderProbe: null,
  protocolBasePath: '/api/apk/{project}/{key}/',
  signingKeys: { kind: 'rsa', rotation: 'announce', remotes: false },
  upstreamPresets: [
    { id: 'alpine', displayName: 'Alpine Linux', url: 'https://cdn.alpinelinux.org/', extraHosts: [], default: true },
    {
      id: 'openwrt',
      displayName: 'OpenWrt',
      url: 'https://downloads.openwrt.org/',
      extraHosts: [],
      default: false,
      settingDefaults: { directories: OPENWRT_DIRECTORIES },
    },
  ],
  settingsSchema: {
    $schema: 'https://json-schema.org/draft/2020-12/schema',
    type: 'object',
    additionalProperties: false,
    properties: {
      upstreamKeys: { title: 'Upstream keys', type: 'string', maxLength: 262144, 'x-quader-classes': ['remote'] },
      directories: {
        title: 'Directories',
        type: 'array',
        uniqueItems: true,
        maxItems: 64,
        default: [...ALPINE_DIRECTORIES],
        items: { type: 'string', maxLength: 455 },
        'x-quader-classes': ['remote'],
      },
      mirror: {
        title: 'Mirror',
        type: 'object',
        additionalProperties: false,
        'x-quader-classes': ['remote'],
        properties: {
          directories: { title: 'Directories', type: 'array', uniqueItems: true, maxItems: 64, default: [], items: { type: 'string', maxLength: 455 } },
        },
      },
    },
  },
};

/** RPM as the catalog lists it (internal/formats/rpm/format.go, settings.schema.json): the three classes, dnf and zypper, the presets. */
export const RPM_FORMAT: FormatDescriptor = {
  ...DEB_FORMAT,
  name: 'rpm',
  displayName: 'RPM',
  // The settings page asks what an RPM remote stored of its upstream's signatures (Q-UI-2379).
  upstreamSignatures: true,
  // The connection test of a tree's top asks repomd.xml in a folder of the tree (Q-RPM-27630).
  folderProbe: '<folder>/repodata/repomd.xml',
  clients: [
    { id: 'dnf', displayName: 'DNF (dnf, yum)' },
    { id: 'zypper', displayName: 'zypper' },
  ],
  protocolBasePath: '/api/rpm/{project}/{key}/',
  upstreamPresets: [
    {
      id: 'rocky',
      displayName: 'Rocky Linux',
      url: 'https://dl.rockylinux.org/pub/rocky/',
      extraHosts: [],
      default: true,
    },
    {
      id: 'almalinux',
      displayName: 'AlmaLinux',
      url: 'https://repo.almalinux.org/almalinux/',
      extraHosts: [],
      default: false,
    },
  ],
  settingsSchema: {
    $schema: 'https://json-schema.org/draft/2020-12/schema',
    type: 'object',
    additionalProperties: false,
    properties: {
      depth: {
        title: 'Folder depth',
        type: 'integer',
        minimum: 0,
        maximum: 8,
        default: 0,
        'x-quader-classes': ['local'],
      },
      distribution: {
        title: 'Distribution',
        type: ['string', 'null'],
        enum: ['rocky', 'alma', 'opensuse', null],
        default: null,
        'x-quader-classes': ['local', 'remote'],
        'x-quader-enum-titles': { rocky: 'Rocky Linux', alma: 'AlmaLinux', opensuse: 'openSUSE', null: 'None' },
        'x-quader-host-defaults': { 'dl.rockylinux.org': 'rocky', 'repo.almalinux.org': 'alma' },
      },
      upstreamKeys: {
        title: 'Upstream keys',
        type: ['string', 'null'],
        default: null,
        maxLength: 65536,
        'x-quader-classes': ['remote'],
      },
      acceptExpiredKeys: { title: 'Accept signatures of expired keys', type: 'boolean', default: false, 'x-quader-classes': ['remote'] },
      paths: {
        title: 'Paths of remote members',
        type: 'array',
        maxItems: 256,
        uniqueItems: true,
        default: [],
        'x-quader-classes': ['virtual'],
        items: { type: 'string', minLength: 1, maxLength: 1024 },
      },
    },
  },
  signatureKinds: [],
  signingKeys: { kind: 'openpgp', rotation: 'announce', remotes: false },
};

/** The settings of the Ansible Galaxy format (internal/formats/ansible/settings.schema.json): two members, both for remote repositories. */
export const ANSIBLE_SETTINGS_SCHEMA = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  additionalProperties: false,
  properties: {
    authUrl: {
      description: 'For a hub behind single sign-on: where Quader exchanges the stored offline token for a short-lived access token.',
      type: 'string',
      pattern: '^https://',
      maxLength: 2048,
      'x-quader-classes': ['remote'],
    },
    clientId: {
      description: 'The client ID Quader presents when it exchanges the token.',
      type: 'string',
      default: 'cloud-services',
      pattern: '^[A-Za-z0-9._-]{1,128}$',
      'x-quader-classes': ['remote'],
    },
  },
};

/** Ansible Galaxy as the catalog lists it (internal/formats/ansible/format.go): the three classes, one client. */
export const ANSIBLE_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'ansible',
  namespaces: { kind: 'namespace', separator: '.', marker: '', nested: false },
  displayName: 'Ansible Galaxy',
  clients: [{ id: 'ansible-galaxy', displayName: 'Ansible Galaxy (ansible-galaxy)' }],
  // No public advisory source (Q-UI-1244).
  vulnerabilityScanning: false,
  yanks: false,
  protocolBasePath: '/api/ansible/{project}/{key}/',
  upstreamPresets: [...ANSIBLE_PRESETS],
  settingsSchema: ANSIBLE_SETTINGS_SCHEMA,
  wiki: true,
  systemOnly: false,
  signatureKinds: [
    { name: 'signing service signature', role: 'registry' },
    { name: 'uploaded signature', role: 'publisher' },
  ],
};

/** Terraform as the catalog lists it: local, remote and virtual, Terraform and OpenTofu, and its two well-known registries (R-TF-001, R-TF-018, R-TF-020). */
export const TERRAFORM_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  screenUpload: null,
  clientsBaseUrl: 'https://quader.example.net',
  name: 'terraform',
  displayName: 'Terraform',
  classes: ['local', 'remote', 'virtual'],
  priorityMembers: true,
  pinsAndClaims: true,
  sourceAccess: true,
  namespaces: { kind: 'namespace', separator: '/', marker: '', nested: false },
  clients: [
    { id: 'terraform', displayName: 'Terraform' },
    { id: 'tofu', displayName: 'OpenTofu' },
  ],
  protocolBasePath: '/api/terraform/{project}/{key}/',
  upstreamPresets: [...TERRAFORM_PRESETS],
  defaultMetadataTtlSeconds: 600,
  defaultNotFoundTtlSeconds: 300,
  vulnerabilityScanning: false,
  yanks: false,
  mirror: false,
  mirrorReach: null,
  settingsSchema: null,
  wiki: false,
  signatureKinds: [],
};

/** The Hugging Face format's one well-known upstream (internal/formats/huggingface/format.go, R-HF-001): no extra host. */
export const HUGGINGFACE_PRESETS: readonly UpstreamPreset[] = [
  { id: 'huggingface', displayName: 'Hugging Face', url: 'https://huggingface.co/', extraHosts: [], default: true },
];

/**
 * Hugging Face as the catalog lists it: local, remote and virtual, with pins and claims, hf and llama.cpp, the Hub, a 150 GiB artifact
 * limit, and the model card as wiki content (R-HF-001, R-HF-011, R-HF-020, R-HF-022, Q-HF-68, Q-HF-122).
 */
export const HUGGINGFACE_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'huggingface',
  reindex: false,
  displayName: 'Hugging Face',
  classes: ['local', 'remote', 'virtual'],
  priorityMembers: false,
  pinsAndClaims: true,
  namespaces: null,
  clients: [
    { id: 'hf', displayName: 'hf and huggingface_hub' },
    { id: 'datasets', displayName: 'datasets' },
    { id: 'llama.cpp', displayName: 'llama.cpp' },
  ],
  protocolBasePath: '/api/huggingface/{project}/{key}/',
  upstreamPresets: [...HUGGINGFACE_PRESETS],
  defaultMetadataTtlSeconds: 600,
  defaultNotFoundTtlSeconds: 300,
  defaultMaxArtifactBytes: 161_061_273_600,
  vulnerabilityScanning: false,
  yanks: false,
  mirror: false,
  mirrorReach: null,
  settingsSchema: null,
  wiki: true,
  signatureKinds: [],
};

/** PyPI's one well-known upstream (formats/pypi.md R-PYPI-021): the Simple API of pypi.org, its files on files.pythonhosted.org. */
export const PYPI_PRESETS: readonly UpstreamPreset[] = [
  { id: 'pypi', displayName: 'PyPI', url: 'https://pypi.org/simple/', extraHosts: [{ pattern: 'files.pythonhosted.org', sendCredentials: false }], default: true },
];

/** PyPI as the catalog lists it: the three classes, pip with Twine, uv and Poetry, the yank (R-PYPI-001, R-PYPI-012, R-PYPI-020). */
export const PYPI_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'pypi',
  reindex: false,
  displayName: 'PyPI',
  namespaces: null,
  clients: [
    { id: 'pip', displayName: 'pip and Twine' },
    { id: 'uv', displayName: 'uv' },
    { id: 'poetry', displayName: 'Poetry' },
  ],
  protocolBasePath: '/api/pypi/{project}/{key}/',
  upstreamPresets: [...PYPI_PRESETS],
  yanks: true,
  mirror: false,
  mirrorReach: null,
  settingsSchema: null,
  wiki: true,
  signatureKinds: [],
};

/** Conda's well-known channels (formats/conda.md R-CONDA-001, internal/formats/conda/presets.go): conda-forge, bioconda, Anaconda's with terms. */
const ANACONDA_TERMS = { url: 'https://www.anaconda.com/legal/terms/terms-of-service', note: 'anaconda', version: '2025-07-15' } as const;
export const CONDA_PRESETS: readonly UpstreamPreset[] = [
  { id: 'conda-forge', displayName: 'conda-forge', url: 'https://conda.anaconda.org/conda-forge/', extraHosts: [], default: true },
  { id: 'bioconda', displayName: 'bioconda', url: 'https://conda.anaconda.org/bioconda/', extraHosts: [], default: false },
  { id: 'anaconda-main', displayName: 'Anaconda main', url: 'https://repo.anaconda.com/pkgs/main/', extraHosts: [], default: false, terms: ANACONDA_TERMS },
];

/** Conda as the catalog lists it: the three classes, conda, mamba and pixi, and the subdirs a key cannot be (R-CONDA-001, Q-CONDA-18). */
export const CONDA_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'conda',
  displayName: 'Conda',
  namespaces: null,
  clients: [
    { id: 'conda', displayName: 'conda' },
    { id: 'mamba', displayName: 'mamba and micromamba' },
    { id: 'pixi', displayName: 'pixi' },
  ],
  protocolBasePath: '/api/conda/{project}/{key}/',
  upstreamPresets: [...CONDA_PRESETS],
  pathPatterns: false,
  mirror: false,
  mirrorReach: null,
  settingsSchema: null,
  signatureKinds: [],
  refusedKeys: ['linux-64', 'noarch', 'osx-arm64', 'win-64'],
  refusedKeysReason: "conda reads a channel URL that ends in one of its subdirs as that subdir of the channel before it: a Conda repository's key is none of noarch, linux-64 and conda's other subdirs.",
};

/** Helm's one well-known chart repository (formats/helm.md R-HELM-014, Q-HELM-17), Prometheus Community, the default. */
export const HELM_PRESETS: readonly UpstreamPreset[] = [
  {
    id: 'prometheus-community',
    displayName: 'Prometheus Community',
    url: 'https://prometheus-community.github.io/helm-charts/',
    extraHosts: [{ pattern: 'github.com', sendCredentials: false }],
    default: true,
  },
];

/** Go's module mirror with its checksum database as a second host (formats/go.md R-GO-013). */
export const GO_PRESETS: readonly UpstreamPreset[] = [
  {
    id: 'golang',
    displayName: 'Go module mirror',
    url: 'https://proxy.golang.org/',
    extraHosts: [{ pattern: 'sum.golang.org', sendCredentials: false }],
    default: true,
    settingNames: ['checksumDatabase'],
  },
];

/** Maven's three upstreams, each with the hosts it redirects to (formats/maven.md R-MVN-015). */
export const MAVEN_PRESETS: readonly UpstreamPreset[] = [
  { id: 'maven-central', displayName: 'Maven Central', url: 'https://repo.maven.apache.org/maven2/', extraHosts: [], default: true },
  {
    id: 'google',
    displayName: 'Google Maven',
    url: 'https://maven.google.com/',
    extraHosts: [{ pattern: 'dl.google.com', sendCredentials: false }],
    default: false,
  },
  {
    id: 'gradle-plugins',
    displayName: 'Gradle Plugin Portal',
    url: 'https://plugins.gradle.org/m2/',
    extraHosts: [
      { pattern: 'plugins-artifacts.gradle.org', sendCredentials: false },
      { pattern: 'repo.maven.apache.org', sendCredentials: false },
    ],
    default: false,
  },
];

/** Go's settings member as internal/formats/go/settings.schema.json writes it (R-GO-012, R-GO-014): both settings of a remote. */
export const GO_SETTINGS_SCHEMA = {
  $schema: 'https://json-schema.org/draft/2020-12/schema',
  type: 'object',
  additionalProperties: false,
  properties: {
    checksumDatabase: { title: 'Checksum database', type: 'string', maxLength: 2600, default: '', 'x-quader-classes': ['remote'] },
    privatePaths: { title: 'Private module paths', type: 'string', maxLength: 4096, default: '', 'x-quader-classes': ['remote'] },
  },
};

/** Go as the catalog lists it: the three classes, the go command, the module mirror and its checksum database (R-GO-001, R-GO-018). */
export const GO_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'go',
  reindex: false,
  displayName: 'Go',
  namespaces: null,
  classes: ['local', 'remote', 'virtual'],
  clients: [{ id: 'go', displayName: 'Go (go command)' }],
  protocolBasePath: '/api/go/{project}/{key}/',
  upstreamPresets: [...GO_PRESETS],
  yanks: true,
  mirror: false,
  mirrorReach: null,
  settingsSchema: GO_SETTINGS_SCHEMA,
  wiki: true,
  signatureKinds: [],
};

/** Helm as the catalog lists it: the three classes, Helm and its push plugin, the mirror and the provenance file (R-HELM-001, R-HELM-020). */
export const HELM_FORMAT: FormatDescriptor = {
  ...PACKAGE_FORMAT,
  name: 'helm',
  reindex: false,
  displayName: 'Helm',
  namespaces: null,
  clients: [
    { id: 'helm', displayName: 'Helm' },
    { id: 'helm-push', displayName: 'Helm push plugin (helm cm-push)' },
  ],
  protocolBasePath: '/api/helm/{project}/{key}/',
  upstreamPresets: [...HELM_PRESETS],
  yanks: false,
  mirror: true,
  mirrorReach: 'list',
  settingsSchema: null,
  wiki: true,
  signatureKinds: [{ name: 'provenance file', role: 'publisher' }],
};

/** A repository of the fake: the project is writable so that a test can move one. */
export type FakeRepository = { -readonly [K in keyof Repository]: Repository[K] };

const FILES_TEMPLATE = '/files/{project}/{key}/';

@Injectable()
export class FakeRepositoriesApi extends RepositoriesApi {
  /** What each preset carries, by its format and its id, as the presets' `settingNames` name it; a preset not named carries nothing. */
  presetSettingsResult: Record<string, JsonObject> = {
    'deb/debian-archive': { acceptExpiredKeys: true, acceptExpiredReleases: true },
    'go/golang': { checksumDatabase: 'sum.golang.org' },
  };
  presetSettingsError: ApiError | null = null;
  /** Each preset whose settings were asked, in order. */
  readonly presetSettingsAsked: string[] = [];
  formatsResult: readonly FormatDescriptor[] = [GENERIC_FORMAT, CLAMAV_DEFINITIONS_FORMAT];
  formatsError: ApiError | null = null;
  /** The `baseUrl` of the formats answer. */
  baseUrlResult: string | null = 'https://quader.example.net';
  baseUrlCalls = 0;
  /** The host the formats' clients use, `clientsBaseUrl` of every format and the host of the repositories' `addresses`; null: none is named. */
  clientsUrlResult: string | null = 'https://quader.example.net';
  repositories: FakeRepository[] = [
    {
      key: 'generic-local',
      project: 'web',
      class: 'local',
      format: 'generic',
      description: 'Installers and build outputs',
      includePatterns: [],
      excludePatterns: [],
      disabled: false,
      visibility: { artifacts: 'private', wiki: 'private' },
      hideExistence: 'inherit',
      createdAt: '2026-10-01T10:00:00Z',
      updatedAt: '2026-10-01T10:00:00Z',
      lastActivityAt: null,
    },
    {
      key: 'releases',
      project: 'web',
      class: 'local',
      format: 'generic',
      description: 'Customer releases',
      disabled: true,
    },
  ];
  /** The gross size of each repository by qualified name (`logicalBytes` of the list); 0 for one not named. */
  sizes = new Map<string, number>([['web/generic-local', 734_003_200]]);
  /** The storage quota of a repository by qualified name (`quotaBytes` of the list); absent for one not named. */
  quotas = new Map<string, number>();
  /** The version of each repository by qualified name; the ETag is `"<n>"`. */
  versions = new Map<string, number>();
  createKeys: string[] = [];
  /** The project of each create, in order. */
  createProjects: string[] = [];
  moves: { ref: string; project: string }[] = [];
  patches: { key: string; patch: Readonly<Record<string, unknown>>; etag: string }[] = [];
  deleteResult: DeleteOutcome = { done: true };
  /** Set to make the next `get` answer the consumer view. */
  consumerOnly = false;
  listFilters: RepositoryFilters[] = [];
  /** Called before a patch is applied, to simulate a concurrent change. */
  beforePatch: (() => void) | null = null;

  private version(key: string): number {
    return this.versions.get(key) ?? 1;
  }

  override async formats(): Promise<readonly FormatDescriptor[]> {
    if (this.formatsError) throw this.formatsError;
    return this.formatsResult.map((f) => ({ ...f, clientsBaseUrl: this.clientsUrlResult }));
  }

  override async presetSettings(format: string, preset: string): Promise<JsonObject> {
    this.presetSettingsAsked.push(`${format}/${preset}`);
    if (this.presetSettingsError) throw this.presetSettingsError;
    return this.presetSettingsResult[`${format}/${preset}`] ?? {};
  }

  /** The client addresses of a repository, as the server names them: the format's protocol first, then the raw files. */
  private addressesOf(r: Pick<Repository, 'key' | 'format'> & { readonly project?: string }): string[] {
    const template = this.formatsResult.find((f) => f.name === r.format)?.protocolBasePath ?? FILES_TEMPLATE;
    return this.clientsUrlResult === null
      ? []
      : [...new Set([template, FILES_TEMPLATE])].map((t) => this.clientsUrlResult + t.replace('{project}/{key}', refOf(r)));
  }

  override async baseUrl(): Promise<string | null> {
    this.baseUrlCalls++;
    if (this.formatsError) throw this.formatsError;
    return this.baseUrlResult;
  }

  private summaries(filters: RepositoryFilters): RepositorySummary[] {
    return this.repositories
      .filter((r) => !filters.class || r.class === filters.class)
      .filter((r) => !filters.format || filters.format.split(',').includes(r.format))
      .filter((r) => filters.state !== 'inactive' || r.disabled === true)
      // A registry of the project upstream that is off is in no list of the main area, for any caller (R-UI-190, Q-UI-2396).
      .filter((r) => r.project !== 'upstream' || r.disabled !== true)
      .filter((r) => !filters.project || r.project === filters.project)
      .filter((r) => !filters.name?.length || filters.name.includes(refOf(r)))
      .filter(
        (r) =>
          !filters.q ||
          refOf(r).includes(filters.q.toLowerCase()) ||
          (r.description ?? '').toLowerCase().includes(filters.q.toLowerCase()),
      )
      .sort((a, b) => refOf(a).localeCompare(refOf(b)))
      .map((r) => ({
        key: r.key,
        class: r.class,
        format: r.format,
        description: r.description ?? '',
        avatarUrl: r.avatarUrl ?? null,
        visibility: r.visibility ?? { artifacts: 'private', wiki: 'private' },
        bastions: r.bastions ?? [],
        addresses: this.addressesOf(r),
        disabled: r.disabled ?? false,
        lifecycle: (r.lifecycle ?? 'active') as 'active' | 'deleting',
        lastActivityAt: r.lastActivityAt ?? null,
        project: r.project ?? '',
        logicalBytes: this.sizes.get(refOf(r)) ?? 0,
        ...(this.quotas.has(refOf(r)) ? { quotaBytes: this.quotas.get(refOf(r)) } : {}),
        // The server names a virtual repository's deployment target to whoever may deploy through it (Q-API-550); the fake to everyone.
        ...(r.class === 'virtual' && r.virtual?.deployTarget ? { deployTarget: `${r.project}/${r.virtual.deployTarget}` } : {}),
      }));
  }

  override list(filters: RepositoryFilters): PageFetcher<RepositorySummary> {
    this.listFilters.push(filters);
    return paged(this.summaries(filters));
  }

  override async listAll(): Promise<readonly RepositorySummary[]> {
    return this.summaries({});
  }

  override async virtualDocuments(project: string, format: string): Promise<readonly Repository[]> {
    return this.repositories
      .filter((r) => r.project === project && r.format === format && r.class === 'virtual' && r.virtual !== undefined)
      .map((r) => structuredClone(r));
  }

  override async get(ref: string): Promise<Versioned<Repository | RepositoryConsumerView>> {
    const key = ref;
    const repo = this.repositories.find((r) => refOf(r) === ref);
    if (!repo) throw notFound();
    if (this.consumerOnly) {
      return {
        value: {
          key: repo.key,
          class: repo.class,
          format: repo.format,
          description: repo.description ?? '',
          layout: 'generic',
          visibility: repo.visibility ?? { artifacts: 'private', wiki: 'private' },
          bastions: repo.bastions ?? [],
          addresses: this.addressesOf(repo),
          disabled: repo.disabled ?? false,
          signatureGate: repo.signatures?.onlyVerified === true,
          // As the server: a local repository's package ownership, absent for every other (Q-API-572).
          ...(repo.local?.packageOwnership ? { packageOwnership: repo.local.packageOwnership } : {}),
        },
        etag: `"${this.version(key)}-consumer"`,
      };
    }
    return { value: { ...structuredClone(repo), addresses: this.addressesOf(repo) }, etag: `"${this.version(key)}"` };
  }

  override async create(project: string, doc: Repository, idempotencyKey: string): Promise<Versioned<Repository>> {
    this.createKeys.push(idempotencyKey);
    this.createProjects.push(project);
    if (!/^[a-z0-9][a-z0-9._-]{1,63}$/.test(doc.key)) {
      throw new ApiError(
        422,
        {
          code: 'validation_failed',
          detail: 'invalid key',
          errors: [{ pointer: '/key', code: 'invalid_value', reason: 'key', detail: 'must match the key pattern' }],
        },
        null,
      );
    }
    if (this.repositories.some((r) => r.project === project && r.key === doc.key)) {
      throw new ApiError(409, { code: 'already_exists', detail: 'exists' }, null);
    }
    const stored = sealed({ ...(structuredClone(doc) as unknown as JsonObject), project }) as unknown as Repository;
    this.repositories.push(stored);
    this.versions.set(repoRef(project, doc.key), 1);
    return { value: { ...structuredClone(stored), addresses: this.addressesOf(stored) }, etag: '"1"' };
  }

  override async patch(
    key: string,
    patch: Readonly<Record<string, unknown>>,
    etag: string,
  ): Promise<Versioned<Repository>> {
    this.beforePatch?.();
    this.patches.push({ key, patch, etag });
    const index = this.repositories.findIndex((r) => refOf(r) === key);
    const current = this.repositories[index];
    if (!current) throw notFound();
    if (etag !== `"${this.version(key)}"`) {
      throw new ApiError(
        412,
        { code: 'precondition_failed', currentEtag: `"${this.version(key)}"` },
        null,
      );
    }
    const next = sealed(
      applyMergePatch(current as unknown as JsonObject, patch as JsonObject),
    ) as unknown as Repository;
    this.repositories[index] = next;
    this.versions.set(key, this.version(key) + 1);
    const warned =
      next.class === 'remote' && next.visibility?.artifacts === 'public'
        ? [
            {
              code: 'public_populates_remote' as const,
              detail: 'Anyone can fill the cache of this remote repository from its upstream.',
            },
          ]
        : [];
    return { value: { ...structuredClone(next), addresses: this.addressesOf(next), warnings: warned }, etag: `"${this.version(key)}"` };
  }

  deleteCalls: { key: string; idempotencyKey: string; detach: boolean; confirmShadowing: string | null }[] = [];
  /** The refusals the next deletes answer, one each, in order. */
  deleteErrors: ApiError[] = [];

  override async delete(
    key: string,
    idempotencyKey: string,
    detach = false,
    confirmShadowing: string | null = null,
  ): Promise<DeleteOutcome> {
    this.deleteCalls.push({ key, idempotencyKey, detach, confirmShadowing });
    const refusal = this.deleteErrors.shift();
    if (refusal) throw refusal;
    if (this.deleteResult.done) this.repositories = this.repositories.filter((r) => refOf(r) !== key);
    return this.deleteResult;
  }

  override async move(ref: string, targetProject: string): Promise<Versioned<Repository>> {
    this.moves.push({ ref, project: targetProject });
    const index = this.repositories.findIndex((r) => refOf(r) === ref);
    const current = this.repositories[index];
    if (!current) throw notFound();
    const moved = { ...current, project: targetProject } as Repository;
    this.repositories[index] = moved;
    return { value: { ...structuredClone(moved), addresses: this.addressesOf(moved) }, etag: '"1"' };
  }

  /** The answers of `GET …/mirror`: the next ones are taken in order, the last one stays. */
  mirrorStatuses: MirrorStatus[] = [sampleMirrorStatus()];
  mirrorStatusError: ApiError | null = null;
  mirrorStatusCalls = 0;
  /** Set to make the next `runMirror` fail (a 409 with its code, for example). */
  runMirrorError: ApiError | null = null;
  runMirrorResult: JobReference = {
    id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10',
    kind: 'mirror-pass',
    state: 'queued',
    href: '/api/v1/system/jobs/0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10',
  };
  mirrorRuns: { key: string; full: boolean; idempotencyKey: string }[] = [];
  upstreamTests: UpstreamTestBody[] = [];
  upstreamTestProjects: string[] = [];
  upstreamTestResult: ConnectionTestResult = upstreamTestPassed('https://registry.npmjs.org/-/ping');
  upstreamTestError: ApiError | null = null;

  /** The answer of upstreamSignatures by repository key; a key without one answers no unchecked root. */
  upstreamSignatureAnswers: Record<string, UpstreamSignatures> = {};
  upstreamSignatureCalls: string[] = [];

  override async upstreamSignatures(key: string): Promise<UpstreamSignatures> {
    this.upstreamSignatureCalls.push(key);
    return structuredClone(this.upstreamSignatureAnswers[key] ?? { setting: '/rpm/upstreamKeys', uncheckedRoots: [] });
  }

  override async mirrorStatus(key: string): Promise<MirrorStatus> {
    this.mirrorStatusCalls++;
    if (this.mirrorStatusError) throw this.mirrorStatusError;
    if (!this.repositories.some((r) => refOf(r) === key)) throw notFound();
    const index = Math.min(this.mirrorStatusCalls - 1, this.mirrorStatuses.length - 1);
    return structuredClone(this.mirrorStatuses[index]!);
  }

  /** The failed packages `GET …/mirror/failures` pages through, the latest first; `mirrorFailuresError` fails the next read. */
  mirrorFailureItems: MirrorFailure[] = [];
  mirrorFailuresError: ApiError | null = null;
  mirrorFailureCalls: { key: string; cursor: string | null; limit: number }[] = [];

  override async mirrorFailures(key: string, cursor: string | null, limit: number): Promise<MirrorFailurePage> {
    this.mirrorFailureCalls.push({ key, cursor, limit });
    if (this.mirrorFailuresError) throw this.mirrorFailuresError;
    const from = cursor === null ? 0 : Number(cursor);
    const items = this.mirrorFailureItems.slice(from, from + limit);
    const next = from + limit < this.mirrorFailureItems.length ? String(from + limit) : null;
    return structuredClone({ items, nextCursor: next });
  }

  /** The versions `GET …/mirror/skipped` pages through; `mirrorSkippedError` fails the next read. */
  mirrorSkippedItems: MirrorSkippedVersion[] = [];
  mirrorSkippedError: ApiError | null = null;
  mirrorSkippedCalls: { key: string; cursor: string | null; limit: number }[] = [];

  override async mirrorSkipped(key: string, cursor: string | null, limit: number): Promise<MirrorSkippedPage> {
    this.mirrorSkippedCalls.push({ key, cursor, limit });
    if (this.mirrorSkippedError) throw this.mirrorSkippedError;
    const from = cursor === null ? 0 : Number(cursor);
    const items = this.mirrorSkippedItems.slice(from, from + limit);
    const next = from + limit < this.mirrorSkippedItems.length ? String(from + limit) : null;
    return structuredClone({ items, nextCursor: next });
  }

  override async runMirror(key: string, full: boolean, idempotencyKey: string): Promise<JobReference> {
    this.mirrorRuns.push({ key, full, idempotencyKey });
    if (this.runMirrorError) throw this.runMirrorError;
    return this.runMirrorResult;
  }

  /** The repositories whose cache a test asked to delete; set `deleteCacheError` to make the next one fail. */
  cacheDeletes: string[] = [];
  deleteCacheError: ApiError | null = null;
  deleteCacheResult: JobReference = {
    id: '0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a20',
    kind: 'remote-cache-delete',
    state: 'queued',
    href: '/api/v1/system/jobs/0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a20',
  };

  override async deleteCache(key: string): Promise<JobReference> {
    this.cacheDeletes.push(key);
    if (this.deleteCacheError) throw this.deleteCacheError;
    return this.deleteCacheResult;
  }

  /** The invalidations a test asked for; set `invalidateCacheError` to make the next one fail, `invalidated` for the count it answers. */
  cacheInvalidations: { ref: string; body: CacheInvalidation }[] = [];
  invalidateCacheError: ApiError | null = null;
  invalidated = 0;

  override async invalidateCache(ref: string, body: CacheInvalidation): Promise<number> {
    this.cacheInvalidations.push({ ref, body });
    if (this.invalidateCacheError) throw this.invalidateCacheError;
    return this.invalidated;
  }

  /** The answers of `GET …/resolution`; `resolutionFor` decides per repository and path, the default lists every member as a hit. */
  resolutionCalls: { ref: string; path: string }[] = [];
  resolutionError: ApiError | null = null;
  resolutionFor: ((ref: string, path: string, members: readonly string[]) => RepositoryResolution) | null = null;

  override async resolution(ref: string, path: string): Promise<RepositoryResolution> {
    this.resolutionCalls.push({ ref, path });
    if (this.resolutionError) throw this.resolutionError;
    const repo = this.repositories.find((r) => refOf(r) === ref);
    if (!repo) throw notFound();
    const members = (repo.virtual?.members ?? []) as readonly string[];
    if (this.resolutionFor) return this.resolutionFor(ref, path, members);
    return {
      repository: ref,
      descriptor: { path, kind: 'artifact' },
      members: members.map((key) => ({
        key,
        class: this.repositories.find((r) => r.project === repo.project && r.key === key)?.class === 'remote' ? 'remote' : 'local',
        decision: 'hit' as const,
      })),
      unreadableMembers: 0,
    };
  }

  /** Hands `upstreamTestResult`'s stages to `progress` one by one, as the stream does, then answers it. */
  override async testUpstream(
    project: string,
    body: UpstreamTestBody,
    progress: (run: ConnectionTestRun) => void,
  ): Promise<ConnectionTestResult> {
    this.upstreamTests.push(body);
    this.upstreamTestProjects.push(project);
    if (this.upstreamTestError) throw this.upstreamTestError;
    return streamed(this.upstreamTestResult, progress);
  }

  /** The calls of `defaults` and what they answer: `defaultsFor` decides when set, else `sampleRepositoryDefaults` over the fake. */
  defaultsCalls: { project: string; format: string; cls: RepositoryClass }[] = [];
  defaultsError: ApiError | null = null;
  defaultsFor: ((project: string, format: string, cls: RepositoryClass) => RepositoryDefaults) | null = null;
  /** While set, an answer of `defaults` waits for it: a late answer, as it reaches a form the person is already filling. */
  defaultsHold: Promise<void> | null = null;

  override async defaults(project: string, format: string, cls: RepositoryClass): Promise<RepositoryDefaults> {
    this.defaultsCalls.push({ project, format, cls });
    if (this.defaultsHold) await this.defaultsHold;
    if (this.defaultsError) throw this.defaultsError;
    if (this.defaultsFor) return structuredClone(this.defaultsFor(project, format, cls));
    const descriptor = this.formatsResult.find((f) => f.name === format);
    if (!descriptor || !descriptor.classes.includes(cls)) {
      throw new ApiError(
        422,
        { code: 'validation_failed', detail: `${format} has no class ${cls}`, requestId: 'rid-422' },
        'rid-422',
      );
    }
    const taken = this.repositories.filter((r) => r.project === project).map((r) => r.key);
    return sampleRepositoryDefaults(descriptor, cls, taken);
  }

  /** The bodies of each quick setup, in order. */
  quickSetups: { project: string; body: RepositoryQuickSetup; idempotencyKey: string }[] = [];
  /** Set to make the next quick setup fail with it. */
  quickSetupError: ApiError | null = null;

  /**
   * A quick setup as the server answers it (R-REPO-015): the three creates of `create`, the keys of the parts or the suggestions,
   * the virtual repository over the local and the remote one; nothing is kept when a part is refused.
   */
  override async quickSetup(project: string, body: RepositoryQuickSetup, idempotencyKey: string): Promise<RepositorySet> {
    this.quickSetups.push({ project, body: structuredClone(body), idempotencyKey });
    if (this.quickSetupError) throw this.quickSetupError;
    const before = [...this.repositories];
    const keyOf = (part: Readonly<Record<string, unknown>> | undefined, cls: string): string =>
      typeof part?.['key'] === 'string' ? part['key'] : `${body.format}-${cls}`;
    const local = keyOf(body.local, 'local');
    const remote = keyOf(body.remote, 'remote');
    const doc = (part: Readonly<Record<string, unknown>> | undefined, cls: RepositoryClass, extra: object = {}): Repository =>
      ({ ...(part ?? {}), key: keyOf(part, cls), class: cls, format: body.format, ...extra }) as unknown as Repository;
    try {
      const out: RepositorySet = {
        local: (await this.create(project, doc(body.local, 'local'), idempotencyKey)).value,
        remote: (await this.create(project, doc(body.remote, 'remote'), idempotencyKey)).value,
        virtual: (await this.create(project, doc(body.virtual, 'virtual', { virtual: { members: [local, remote], deployTarget: local } }), idempotencyKey)).value,
      };
      return out;
    } catch (e) {
      this.repositories = before;
      throw e;
    }
  }
}

/**
 * What `getRepositoryDefaults` answers for a format of the fake (R-REPO-063), from the server's rules: the first free key of
 * `<format>-<class>` and `-2` to `-9`, the common members at their defaults, the visibility `private`, and the class's section
 * as a bare create stores it (a remote's default preset with its hosts and the format's periods; a virtual without members).
 */
export function sampleRepositoryDefaults(
  format: FormatDescriptor,
  cls: RepositoryClass,
  takenKeys: readonly string[] = [],
): RepositoryDefaults {
  const base = `${format.name}-${cls}`;
  const candidates = [base, ...[2, 3, 4, 5, 6, 7, 8, 9].map((n) => `${base}-${n}`)];
  const suggestedKey = candidates.find((k) => !takenKeys.includes(k)) ?? null;
  const repository: RepositoryDefaults['repository'] = {
    class: cls,
    format: format.name,
    description: '',
    adminNotes: '',
    includePatterns: [],
    excludePatterns: [],
    disabled: false,
    hideExistence: 'inherit',
    visibility: { artifacts: 'private', wiki: 'private' },
  };
  if (cls === 'remote') {
    const preset = format.upstreamPresets.find((p) => p.default);
    (repository as Record<string, unknown>)['remote'] = {
      url: preset?.url ?? '',
      extraHosts: (preset?.extraHosts ?? []).map((h) => ({ ...h })),
      authMode: 'none',
      username: '',
      password: null,
      cache: {
        metadataTtlSeconds: format.defaultMetadataTtlSeconds ?? 0,
        notFoundTtlSeconds: format.defaultNotFoundTtlSeconds ?? 0,
      },
      availability: { mode: 'online' },
      mode: 'pullThrough',
      mirror: {
        include: [],
        paused: false,
        intervalSeconds: 3600,
        fullPassIntervalSeconds: 604800,
        discovery: 'auto',
        concurrency: 4,
        maxVersionsPerPackage: 0,
        includePrereleases: true,
        maxBytes: null,
      },
    };
  }
  if (cls === 'virtual') {
    (repository as Record<string, unknown>)['virtual'] = { members: [], deployTarget: null };
  }
  return { suggestedKey, repository };
}

/** A mirror status of the API's example: a scheduled mirror after a complete pass. */
export function sampleMirrorStatus(over: Partial<MirrorStatus> = {}): MirrorStatus {
  return {
    mode: 'mirror',
    state: 'scheduled',
    pass: null,
    lastCompletePass: {
      kind: 'full',
      method: 'feed',
      startedAt: '2026-11-03T10:00:00Z',
      finishedAt: '2026-11-03T13:12:09Z',
      outcome: 'complete',
      packages: 1200,
      packagesFailed: 0,
      itemsStored: 5021,
      bytesStored: 9126805504,
      discoveryComplete: true,
      discoveryNote: null,
    },
    nextPassAt: '2026-11-04T11:00:00Z',
    lastFullPassAt: '2026-11-03T13:12:09Z',
    errors: { consecutiveFailures: 0, lastAt: null, lastCode: null, lastMessage: null },
    rateLimit: { waits: 0, waitSeconds: 0, lastAt: null, lastStatus: null, until: null },
    bound: { reached: null, at: null, maxBytes: null, usedBytes: 9200000000 },
    versionsSkipped: 0,
    ...over,
  };
}

export interface FakeNode {
  readonly path: string;
  readonly kind: 'file' | 'folder';
  readonly size?: number;
  /** The malware scan's member of a file (R-MAL-024); absent as for a file the scanning has no member for. */
  readonly malware?: Item['malware'];
  /** The media type of a file; absent is `application/octet-stream`. */
  readonly mediaType?: string;
  /** In a generic virtual repository's merged folder, the member the entry comes from (R-STOR-017, Q-STOR-719). */
  readonly resolvedFrom?: string;
  /** What names a file its upstream names by a content address (Q-UI-2625); absent is a file with a name of its own. */
  readonly label?: string;
  /** The time of the revision a folder holds whose name is a hash (R-UI-283); absent is a folder with a name of its own. */
  readonly revisedAt?: string;
  /** The branches and tags on the commit a folder is named by, and its time (R-UI-283); absent is a folder that is no commit's. */
  readonly refs?: Child['refs'];
  readonly committedAt?: string;
  /** The package and version the file belongs to, as the description names it (R-STOR-016, Q-API-573); absent is none. */
  readonly package?: Item['package'];
  /** A cleanup rule's mark of a generic file, in its read and its folder's row (storage.md Q-STOR-798); absent is none. */
  readonly cleanup?: Item['cleanup'];
  /** Why no client gets the file, as the read of who manages the remote says it (Q-REPO-739); absent is a file that is served. */
  readonly notServed?: Item['notServed'];
}

@Injectable()
export class FakeFilesApi extends FilesApi {
  /** Items by repository; folders are listed explicitly. */
  tree = new Map<string, FakeNode[]>([
    [
      'web/generic-local',
      [
        { path: 'releases', kind: 'folder' },
        { path: 'releases/1.0', kind: 'folder' },
        { path: 'releases/1.0/app.zip', kind: 'file', size: 2048, mediaType: 'application/zip' },
        { path: 'releases/1.0/app.zip.sha256', kind: 'file', size: 64 },
        { path: 'readme.txt', kind: 'file', size: 120, mediaType: 'text/plain' },
      ],
    ],
  ]);
  uploads: UploadRequest[] = [];
  /** Every file's download statistics, as who manages the file reads them; another reader's `lastDownloader` is null (R-STOR-015). */
  itemStats: ItemStats = { downloads: 7, lastDownloadAt: '2026-10-27T22:01:55Z', lastDownloader: 'ci:acme/web' };
  folders: string[] = [];
  deleted: string[] = [];
  deleteResult: DeleteOutcome = { done: true };
  uploadError: ApiError | null = null;
  countResult: { count: number; capped: boolean } | null = null;
  childCalls: { path: string; cursor: string | null; limit: number }[] = [];
  /** While set, every children read waits for it: a load that stays in flight. */
  childGate: Promise<void> | null = null;
  /** The calls of childFolders(), the copy dialog's browse (`files=false`). */
  folderCalls: { repository: string; path: string; limit: number }[] = [];
  /** The repositories whose listings answer 404, as an unlisted repository does to a reader by its level (R-GENERIC-018). */
  childrenRefused = new Set<string>();

  private nodes(repository: string): FakeNode[] {
    const nodes = this.tree.get(repository);
    if (!nodes) throw notFound();
    return nodes;
  }

  private toItem(repository: string, node: FakeNode): Item {
    const stamp = { at: '2026-10-28T09:14:03Z', by: 'user:alice' };
    const pathNames = (this.tree.get(repository) ?? [])
      .filter((n) => n.kind === 'folder' && (n.label || n.revisedAt || n.refs || n.committedAt) && `${node.path}/`.startsWith(`${n.path}/`))
      .map(({ path, label, revisedAt, refs, committedAt }) => ({ path, label, revisedAt, refs, committedAt }));
    return {
      repository,
      path: node.path,
      kind: node.kind,
      ...(pathNames.length > 0 ? { pathNames } : {}),
      ...(node.kind === 'file'
        ? {
            size: node.size,
            mediaType: node.mediaType ?? 'application/octet-stream',
            digests: { sha256: 'a'.repeat(64), sha1: 'b'.repeat(40) },
            contentStatus: 'ok' as const,
            downloadUrl: `https://quader.example.net/files/${repository}/${node.path}`,
            contentUrl: `${repositoryUrl(repository)}/content/${node.path}`,
            ...(node.malware ? { malware: node.malware } : {}),
            ...(node.cleanup ? { cleanup: node.cleanup } : {}),
            ...(node.notServed ? { notServed: node.notServed } : {}),
          }
        : {
            explicit: true,
            listingUrl: `https://quader.example.net/files/${repository}/${node.path}/`,
          }),
      created: stamp,
      modified: stamp,
      updatedAt: stamp.at,
      package: node.package ?? null,
      upstreamUrl: null,
      itemUrl: `https://quader.example.net${repositoryUrl(repository)}/items?path=${node.path}`,
    };
  }

  override async item(repository: string, path: string): Promise<Item> {
    const nodes = this.nodes(repository);
    if (path === '') return this.toItem(repository, { path: '', kind: 'folder' });
    const node = nodes.find((n) => n.path === path);
    if (!node) throw notFound();
    return this.toItem(repository, node);
  }

  override children(repository: string, path: string, limit: number): PageFetcher<Child> {
    if (this.childrenRefused.has(repository)) {
      return async (cursor) => {
        this.childCalls.push({ path, cursor, limit });
        throw notFound();
      };
    }
    const prefix = path === '' ? '' : `${path}/`;
    const all: Child[] = this.nodes(repository)
      .filter(
        (n) =>
          n.path.startsWith(prefix) &&
          !n.path.slice(prefix.length).includes('/') &&
          n.path !== path,
      )
      .map((n) => ({
        path: n.path.slice(prefix.length),
        kind: n.kind,
        size: n.size,
        modifiedAt: '2026-10-28T09:14:03Z',
        ...(n.kind === 'file' ? { sha256: 'a'.repeat(64) } : {}),
        ...(n.resolvedFrom ? { resolvedFrom: n.resolvedFrom } : {}),
        ...(n.label ? { label: n.label } : {}),
        ...(n.revisedAt ? { revisedAt: n.revisedAt } : {}),
        ...(n.refs ? { refs: n.refs } : {}),
        ...(n.committedAt ? { committedAt: n.committedAt } : {}),
        ...(n.cleanup ? { cleanup: n.cleanup } : {}),
      }));
    const inner = paged(all);
    return async (cursor) => {
      this.childCalls.push({ path, cursor, limit });
      await this.childGate;
      return inner(cursor, limit);
    };
  }

  override async childFolders(repository: string, path: string, limit: number): Promise<{ folders: string[]; more: boolean }> {
    this.folderCalls.push({ repository, path, limit });
    if (this.childrenRefused.has(repository)) throw notFound();
    const prefix = path === '' ? '' : `${path}/`;
    if (path !== '' && !this.nodes(repository).some((n) => n.path === path && n.kind === 'folder')) throw notFound();
    const all = this.nodes(repository)
      .filter((n) => n.kind === 'folder' && n.path.startsWith(prefix) && n.path !== path && !n.path.slice(prefix.length).includes('/'))
      .map((n) => n.path.slice(prefix.length))
      .sort();
    return { folders: all.slice(0, limit), more: all.length > limit };
  }

  override async stats(repository: string, path: string): Promise<ItemStats> {
    this.nodes(repository);
    if (!this.tree.get(repository)?.some((n) => n.path === path && n.kind === 'file'))
      throw notFound();
    return this.itemStats;
  }

  override async countBelow(
    repository: string,
    path: string,
    cap: number,
  ): Promise<{ count: number; capped: boolean }> {
    if (this.countResult) return this.countResult;
    const count = this.nodes(repository).filter((n) => n.path.startsWith(`${path}/`)).length;
    return { count: Math.min(count, cap + 1), capped: count > cap };
  }

  override async deleteItem(repository: string, path: string): Promise<DeleteOutcome> {
    this.deleted.push(`${repository}/${path}`);
    if (this.deleteResult.done) {
      this.tree.set(
        repository,
        this.nodes(repository).filter((n) => n.path !== path && !n.path.startsWith(`${path}/`)),
      );
    }
    return this.deleteResult;
  }

  override async upload(request: UploadRequest): Promise<Item> {
    this.uploads.push(request);
    if (this.uploadError) throw this.uploadError;
    request.onProgress?.(request.file.size / 2, request.file.size);
    request.onProgress?.(request.file.size, request.file.size);
    const node: FakeNode = { path: request.path, kind: 'file', size: request.file.size };
    this.nodes(request.repository).push(node);
    return this.toItem(request.repository, node);
  }

  override async createFolder(repository: string, path: string): Promise<Item> {
    this.folders.push(`${repository}/${path}`);
    const node: FakeNode = { path, kind: 'folder' };
    this.nodes(repository).push(node);
    return this.toItem(repository, node);
  }
}

export function sampleRule(over: Partial<ExposureRule> = {}): ExposureRule {
  return {
    name: 'releases',
    description: 'Release files',
    repository: 'web/generic-local',
    enabled: true,
    paths: { include: ['releases/**'], exclude: [] },
    prereleases: false,
    revision: 1,
    endpoint: 'customers',
    ...over,
  };
}

@Injectable()
export class FakeEndpointsApi extends EndpointsApi {
  endpoints: Endpoint[] = [
    {
      name: 'default',
      inert: false,
      ruleCount: 0,
      enabledRuleCount: 0,
      configuration: {
        default: true,
        port: 8080,
        baseUrl: 'https://quader.example.net',
        uiBaseUrl: 'https://quader.example.net',
        hosts: ['quader.example.net'],
        wildcardHost: null,
        hostRoots: {},
        pool: null,
        surface: ['ui', 'api', 'ci_exchange', 'scim', 'packages', 'files'],
        auth: { tokenTypes: ['pat', 'sat', 'cit'], boundTokensOnly: false, anonymous: false },
        exposure: 'all',
        cacheFill: true,
        rateLimit: null,
        replicaHeader: 'authenticated',
      },
    },
    {
      name: 'customers',
      inert: false,
      ruleCount: 1,
      enabledRuleCount: 1,
      configuration: {
        default: false,
        port: 8443,
        baseUrl: 'https://packages.example.net',
        uiBaseUrl: 'https://quader.example.net',
        hosts: ['packages.example.net'],
        wildcardHost: null,
        hostRoots: {},
        pool: 'ep-customers',
        surface: ['packages'],
        auth: { tokenTypes: ['sat'], boundTokensOnly: true, anonymous: false },
        exposure: 'rules',
        cacheFill: false,
        rateLimit: { class: 'external', requestsPerSecond: 50, burst: 200, key: 'principal' },
        replicaHeader: 'never',
      },
    },
  ];
  ruleStore: ExposureRule[] = [sampleRule()];
  created: { rule: ExposureRule; key: string }[] = [];
  replaced: { name: string; rule: ExposureRule; etag: string }[] = [];
  patched: { name: string; patch: Readonly<Record<string, unknown>>; etag: string }[] = [];
  deleted: string[] = [];
  checks: ExposureCheckRequest[] = [];
  checkResult: ExposureCheck | ApiError = {
    endpoint: 'customers',
    repository: 'web/generic-local',
    mode: 'rules',
    package: null,
    packageExposed: true,
    rule: 'releases',
    reason: 'exposed',
    versions: [],
    paths: [],
    distTags: [],
    exposureFingerprint: 'sha256:00',
    warnings: [],
  };
  beforeReplace: (() => void) | null = null;

  override async list(): Promise<readonly Endpoint[]> {
    return this.endpoints;
  }

  override async get(name: string): Promise<Endpoint> {
    const e = this.endpoints.find((x) => x.name === name);
    if (!e) throw notFound();
    return e;
  }

  override async rules(
    endpoint: string,
    filters: RuleFilters = {},
  ): Promise<readonly ExposureRule[]> {
    await this.get(endpoint);
    return this.ruleStore
      .filter((r) => !filters.repository || r.repository === filters.repository)
      .filter((r) => filters.enabled === undefined || r.enabled === filters.enabled);
  }

  override async rule(endpoint: string, name: string): Promise<Versioned<ExposureRule>> {
    await this.get(endpoint);
    const r = this.ruleStore.find((x) => x.name === name);
    if (!r) throw notFound();
    return { value: structuredClone(r), etag: ruleEtag(r) };
  }

  override async createRule(
    _endpoint: string,
    rule: ExposureRule,
    idempotencyKey: string,
  ): Promise<Versioned<ExposureRule>> {
    this.created.push({ rule, key: idempotencyKey });
    if (this.ruleStore.some((r) => r.name === rule.name)) {
      throw new ApiError(409, { code: 'already_exists', detail: 'exists' }, null);
    }
    const stored = { ...rule, revision: 1 };
    this.ruleStore.push(stored);
    return { value: stored, etag: ruleEtag(stored) };
  }

  override async replaceRule(
    _endpoint: string,
    name: string,
    rule: ExposureRule,
    etag: string,
  ): Promise<Versioned<ExposureRule>> {
    this.beforeReplace?.();
    this.replaced.push({ name, rule, etag });
    const index = this.ruleStore.findIndex((r) => r.name === name);
    const current = this.ruleStore[index];
    if (!current) throw notFound();
    if (etag !== ruleEtag(current)) {
      throw new ApiError(
        412,
        { code: 'precondition_failed', currentEtag: ruleEtag(current) },
        null,
      );
    }
    const stored = { ...rule, revision: (current.revision ?? 0) + 1 };
    this.ruleStore[index] = stored;
    return { value: stored, etag: ruleEtag(stored) };
  }

  override async patchRule(
    _endpoint: string,
    name: string,
    patch: Readonly<Record<string, unknown>>,
    etag: string,
  ): Promise<Versioned<ExposureRule>> {
    this.patched.push({ name, patch, etag });
    const index = this.ruleStore.findIndex((r) => r.name === name);
    const current = this.ruleStore[index];
    if (!current) throw notFound();
    if (etag !== ruleEtag(current)) {
      throw new ApiError(
        412,
        { code: 'precondition_failed', currentEtag: ruleEtag(current) },
        null,
      );
    }
    const stored = {
      ...(applyMergePatch(
        current as unknown as JsonObject,
        patch as JsonObject,
      ) as unknown as ExposureRule),
      revision: (current.revision ?? 0) + 1,
    };
    this.ruleStore[index] = stored;
    return { value: stored, etag: ruleEtag(stored) };
  }

  override async deleteRule(_endpoint: string, name: string): Promise<void> {
    this.deleted.push(name);
    this.ruleStore = this.ruleStore.filter((r) => r.name !== name);
  }

  override async check(endpoint: string, request: ExposureCheckRequest): Promise<ExposureCheck> {
    this.checks.push(request);
    if (this.checkResult instanceof ApiError) throw this.checkResult;
    return { ...this.checkResult, endpoint, repository: request.repository };
  }
}

export function sampleEvent(over: Partial<AuditEvent> = {}): AuditEvent {
  return {
    id: '01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b11',
    occurredAt: '2026-10-28T11:58:02.417Z',
    action: 'authz.policy.updated',
    category: 'authz',
    outcome: 'success',
    actor: { type: 'user', id: 'u-1', name: 'alice', tokenId: null, authMethod: 'session' },
    source: { ip: '10.12.4.7', userAgent: 'Mozilla/5.0' },
    traceId: '4bf92f3577b34da6a3ce929d0e0e4736',
    replica: 'quader-web-0',
    endpoint: 'default',
    resource: { type: 'permission_policy', id: 'p-1', name: 'release-readers' },
    repository: null,
    path: null,
    reason: null,
    details: { before: { grants: 1 }, after: { grants: 2 } },
    ...over,
  };
}

/** The longest pause between two items of one row (R-OPS-055, `audit.DownloadGap`). */
const DOWNLOAD_GAP_MS = 60_000;

/** The act of each action a row joins (R-OPS-056, `audit.ActOf`): the actions of a push and of a delete are one act each. */
const ACTS: Readonly<Record<string, AuditGroup['act']>> = {
  'artifact.downloaded': 'download',
  'bastion.data_key.handed': 'datakeys',
  'artifact.deployed': 'upload',
  'package.published': 'upload',
  'npm.publish': 'upload',
  'artifact.deleted': 'delete',
  'oci.manifest.deleted': 'delete',
  'ollama.manifest.deleted': 'delete',
  'deb.package.deleted': 'delete',
  'npm.unpublish': 'delete',
  'package.deleted': 'delete',
  'ansible.version.deleted': 'delete',
  'authz.write.allowed': 'writes',
  'authz.read.allowed': 'reads',
};
const FILE_ACTIONS = ['artifact.downloaded', 'bastion.data_key.handed', 'artifact.deployed', 'artifact.deleted'];

function details(e: AuditEvent): Record<string, unknown> {
  return e.details as Record<string, unknown>;
}

/** The unit an event names (`details.unit`), or null for an event that begins no row of several events. */
function unitOf(e: AuditEvent): string | null {
  const unit = details(e)['unit'];
  return ACTS[e.action] && typeof unit === 'string' && unit !== '' ? unit : null;
}

/** The key of a row: the act, the repository, the job of a run or else the unit, and the caller (`audit_row_key`). */
function rowKey(e: AuditEvent): string {
  const job = details(e)['job'];
  const joined = typeof job === 'string' && job !== '' ? job : unitOf(e);
  return [ACTS[e.action], e.repository, joined, e.actor.type, e.actor.id, e.actor.name, e.actor.tokenId, e.source.ip].join('\u001f');
}

/** The events of the row that `head` begins: those of its key from it on, each within the pause of the one before. */
function auditRowMembers(events: readonly AuditEvent[], head: AuditEvent): AuditEvent[] {
  const key = rowKey(head);
  const same = events
    .filter((e) => unitOf(e) !== null && rowKey(e) === key && e.occurredAt >= head.occurredAt)
    .sort((a, b) => a.occurredAt.localeCompare(b.occurredAt) || a.id.localeCompare(b.id));
  const out: AuditEvent[] = [];
  for (const e of same) {
    const last = out.at(-1);
    if (last && Date.parse(e.occurredAt) - Date.parse(last.occurredAt) > DOWNLOAD_GAP_MS) break;
    out.push(e);
  }
  return out;
}

/** The group of a row's events as the server reads it (`audit.groupOf`). */
function groupOf(head: AuditEvent, members: readonly AuditEvent[]): AuditGroup {
  const str = (m: AuditEvent, k: string): string | null => (typeof details(m)[k] === 'string' && details(m)[k] !== '' ? (details(m)[k] as string) : null);
  const files = members.filter((m) => FILE_ACTIONS.includes(m.action));
  const sizes = files.map((m) => details(m)['size']);
  const versions = [...new Set(members.map((m) => str(m, 'version')).filter((v): v is string => v !== null))];
  const published = members.find((m) => m.action === 'package.published' || m.action === 'npm.publish');
  let act = ACTS[head.action]!;
  if (act === 'upload' && published) act = ['oci', 'nuget'].includes(str(published, 'format') ?? '') ? 'push' : 'publish';
  const sha = (m: AuditEvent): string => {
    const d = details(m);
    if (typeof d['sha256'] === 'string') return d['sha256'];
    if (typeof d['digest'] === 'string') return d['digest'].replace(/^sha256:/, '');
    const f = (d['files'] as { sha256?: string }[] | undefined)?.[0]?.sha256;
    return f ?? '';
  };
  return {
    act,
    unit: unitOf(head)!,
    package: str(head, 'package') ?? str(head, 'name'),
    version: versions[0] ?? null,
    versions: versions.length,
    units: new Set(members.map((m) => unitOf(m))).size,
    job: str(head, 'job'),
    items: members.length,
    more: false,
    size: files.length > 0 && sizes.every((s) => typeof s === 'number') ? (sizes as number[]).reduce((a, b) => a + b, 0) : null,
    lastAt: members.at(-1)!.occurredAt,
    first: members.slice(0, 10).map((m) => ({
      id: m.id,
      occurredAt: m.occurredAt,
      action: m.action,
      path: m.path ?? '',
      sha256: sha(m),
      version: str(m, 'version'),
      size: typeof details(m)['size'] === 'number' ? (details(m)['size'] as number) : null,
      replica: m.replica,
      delivery: str(m, 'delivery'),
    })),
  };
}

/** The rows of the events as the server forms them (R-OPS-055, R-OPS-056), newest first by each row's first event. */
export function auditRowsOf(events: readonly AuditEvent[]): AuditRow[] {
  const newest = [...events].sort((a, b) => b.occurredAt.localeCompare(a.occurredAt) || b.id.localeCompare(a.id));
  const rows: AuditRow[] = [];
  for (const e of newest) {
    if (unitOf(e) === null) {
      rows.push({ event: e, group: null });
      continue;
    }
    const key = rowKey(e);
    const before = events.find(
      (p) =>
        p !== e &&
        unitOf(p) !== null &&
        rowKey(p) === key &&
        p.occurredAt <= e.occurredAt &&
        Date.parse(e.occurredAt) - Date.parse(p.occurredAt) <= DOWNLOAD_GAP_MS &&
        (p.occurredAt < e.occurredAt || p.id < e.id),
    );
    if (before) continue;
    rows.push({ event: e, group: groupOf(e, auditRowMembers(events, e)) });
  }
  return rows;
}

@Injectable()
export class FakeAuditApi extends AuditApi {
  eventList: AuditEvent[] = [
    sampleEvent(),
    sampleEvent({
      id: '01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b10',
      action: 'artifact.downloaded',
      category: 'content',
      outcome: 'denied',
      repository: 'web/generic-local',
      path: 'releases/1.0/app.zip',
      resource: { type: 'item', id: null, name: null },
    }),
  ];
  filterCalls: AuditFilters[] = [];

  override events(filters: AuditFilters): PageFetcher<AuditEvent> {
    this.filterCalls.push(filters);
    return paged(this.chosen(filters));
  }

  /** The events of the filters as the server chooses them: each filter that is set, the address by its network (`<<=`); the range
   * is left to the caller, so a sample of a fixed day stays in every list. */
  chosen(filters: AuditFilters): AuditEvent[] {
    return this.eventList
      .filter((e) => !filters.category || e.category === filters.category)
      .filter((e) => !filters.outcome || e.outcome === filters.outcome)
      .filter((e) => !filters.action || e.action === filters.action)
      .filter((e) => !filters.actor || e.actor.name === filters.actor || e.actor.id === filters.actor)
      .filter((e) => !filters.token || e.actor.tokenId === filters.token)
      .filter((e) => !filters.address || (!!e.source.ip && inNetwork(e.source.ip, filters.address)))
      .filter((e) => !filters.repository || e.repository === filters.repository);
  }

  timelineCalls: AuditFilters[] = [];

  /** The strip as the server counts it: cells of the ladder's length counted back from `to` (R-UI-037). */
  override async timeline(filters: AuditFilters): Promise<AuditTimeline> {
    this.timelineCalls.push(filters);
    const to = Date.parse(filters.to ?? new Date().toISOString());
    const from = Date.parse(filters.from ?? new Date(to - 86_400_000).toISOString());
    const ladder = [60, 300, 900, 3_600, 21_600, 86_400, 259_200, 604_800, 2_592_000];
    const span = (to - from) / 1000;
    const cell = ladder.find((c) => Math.ceil(span / c) <= 52) ?? ladder.at(-1)!;
    const n = Math.max(1, Math.ceil(span / cell));
    const first = to - n * cell * 1000;
    const cells = Array.from({ length: n }, (_, i) => ({ start: new Date(first + i * cell * 1000).toISOString(), events: 0 }));
    for (const e of this.chosen(filters)) {
      const i = Math.floor((Date.parse(e.occurredAt) - first) / (cell * 1000));
      if (i >= 0 && i < n) cells[i]!.events++;
    }
    return { from: new Date(from).toISOString(), to: new Date(to).toISOString(), cellSeconds: cell, cells };
  }

  override rows(filters: AuditFilters): PageFetcher<AuditRow> {
    this.filterCalls.push(filters);
    return paged(auditRowsOf(this.chosen(filters)));
  }

  override rowEvents(id: string): PageFetcher<AuditEvent> {
    const row = auditRowsOf(this.eventList).find((r) => r.event.id === id && r.group);
    if (!row) {
      return async () => {
        throw notFound();
      };
    }
    return paged(auditRowMembers(this.eventList, row.event));
  }

  override async event(id: string): Promise<AuditEvent> {
    const e = this.eventList.find((x) => x.id === id);
    if (!e) throw notFound();
    return e;
  }

  override exportUrl(
    filters: AuditFilters & { from: string; to: string },
    format: ExportFormat,
  ): string {
    return `/api/v1/audit/events/export?from=${encodeURIComponent(filters.from)}&to=${encodeURIComponent(filters.to)}&format=${format}`;
  }

  override rowExportUrl(id: string, format: ExportFormat): string {
    return `/api/v1/audit/events/export?row=${encodeURIComponent(id)}&format=${format}`;
  }
}

export function sampleJob(over: Partial<Job> = {}): Job {
  return {
    id: '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d11',
    kind: 'gc',
    state: 'succeeded',
    replica: 'quader-worker-0',
    enqueuedAt: '2026-10-28T12:40:00Z',
    startedAt: '2026-10-28T12:40:01Z',
    finishedAt: '2026-10-28T12:40:02Z',
    attempt: 1,
    maxAttempts: 10,
    progress: null,
    result: { deleted: 2 },
    error: null,
    triggeredBy: null,
    target: null,
    href: '/api/v1/system/jobs/01933b2a-7c41-7d1e-9a52-3f0e4b8c2d11',
    ...over,
  };
}

@Injectable()
export class FakeJobsApi extends JobsApi {
  jobList: Job[] = [
    sampleJob(),
    sampleJob({
      id: '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d12',
      kind: 'gc-full',
      state: 'running',
      finishedAt: null,
      progress: { done: 3, total: 10, unit: 'items' },
      result: null,
    }),
  ];
  taskList: Task[] = [
    {
      name: 'gc',
      schedule: '0 3 * * *',
      enabled: true,
      nextRunAt: '2026-10-30T03:00:00Z',
      running: false,
      lastRun: {
        jobId: '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d11',
        startedAt: '2026-10-29T03:00:01Z',
        finishedAt: '2026-10-29T03:00:09Z',
        outcome: 'succeeded',
        replica: 'quader-worker-0',
      },
    },
    {
      name: 'secrets-reencrypt',
      schedule: null,
      enabled: true,
      nextRunAt: null,
      running: false,
      lastRun: null,
    },
  ];
  runs: { name: string; parameters: Readonly<Record<string, unknown>> | undefined; key: string }[] =
    [];
  cancelled: string[] = [];
  filterCalls: JobFilters[] = [];
  runError: ApiError | null = null;

  override jobs(filters: JobFilters): PageFetcher<Job> {
    this.filterCalls.push(filters);
    return paged(
      this.jobList
        .filter((j) => !filters.kind?.length || filters.kind.includes(j.kind))
        .filter((j) => !filters.state?.length || filters.state.includes(j.state)),
    );
  }

  override async job(id: string): Promise<Job> {
    const j = this.jobList.find((x) => x.id === id);
    if (!j) throw notFound();
    return j;
  }

  override async cancel(id: string): Promise<Job> {
    this.cancelled.push(id);
    const index = this.jobList.findIndex((j) => j.id === id);
    const current = this.jobList[index];
    if (!current) throw notFound();
    const next = { ...current, state: 'cancelling' as const };
    this.jobList[index] = next;
    return next;
  }

  override async tasks(): Promise<readonly Task[]> {
    return this.taskList;
  }

  override async runTask(
    name: string,
    parameters: Readonly<Record<string, unknown>> | undefined,
    idempotencyKey: string,
  ): Promise<JobReference> {
    this.runs.push({ name, parameters, key: idempotencyKey });
    if (this.runError) throw this.runError;
    return { id: 'job-run-1', kind: name, state: 'queued', href: '/api/v1/system/jobs/job-run-1' };
  }
}

/** The fakes of the catalog services; `provideFakeApis` spreads them. */
export function provideCatalogFakes(): Provider[] {
  return [
    { provide: RepositoriesApi, useClass: FakeRepositoriesApi },
    { provide: FilesApi, useClass: FakeFilesApi },
    { provide: EndpointsApi, useClass: FakeEndpointsApi },
    { provide: AuditApi, useClass: FakeAuditApi },
    { provide: JobsApi, useClass: FakeJobsApi },
  ];
}
