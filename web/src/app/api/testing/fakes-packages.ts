import { Injectable, Provider } from '@angular/core';
import {
  ContentsQuery,
  ScriptsQuery,
  LayerFilesQuery,
  DocsQuery,
  PackageDocEntry,
  PackageDocFile,
  PackageDocTree,
  ClientSetup,
  ClientSetupQuery,
  ClientSnippet,
  PackageDeliveryDecision,
  PackageDependents,
  PackageVersionImages,
  PackageVersionLayerFiles,
  PackageDeprecation,
  PackageDeprecationInput,
  PackageFilters,
  PackageNamespace,
  PackageReadme,
  PackageSummary,
  PackageVersion,
  PackageVersionContents,
  PackageVersionScripts,
  PackageVersionSummary,
  PackageYank,
  PackageYankInput,
  PackagesApi,
  TerraformModuleView,
  TerraformModuleViewKind,
  TerraformProviderDocIndex,
  TerraformProviderDocPage,
  VersionFilters,
  packageIconUrl,
  packageLicenseUrl,
} from '../packages-api';
import { ClientSetupReads } from '../package-reads';
import { DocsFixture, commonFixture, docFile, docTree } from './fakes-ansible-docs';
import { Page, PageFetcher } from '../pagination';
import { ApiError } from '../problem';
import { Repository, refOf } from '../repositories-api';
import { isCommitTag } from '../../shared/commit-tag';
import { gradeRank } from '../../shared/vulnerability/grade-words';

/*
 * In-memory fakes of the packages and client setup services (R-UI-047 component tier). The setup
 * fake builds the npm snippets the way R-API-030 and R-UI-017 describe them, and the curl snippets
 * of the generic repository the way R-GENERIC-016 does, so a screen is tested against realistic
 * text: placeholders, the environment reference, quoting and the scheme-less key.
 */

const BASE = 'https://quader.example.net';

function notFound(): ApiError {
  return new ApiError(404, { code: 'not_found', detail: 'not found' }, 'rid-404');
}

function pages<T>(all: readonly T[]): PageFetcher<T> {
  return async (cursor, limit): Promise<Page<T>> => {
    const start = cursor === null ? 0 : Number(cursor);
    const end = start + limit;
    return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
  };
}

/** The generic repository of the fakes, the first repository of the catalog fake. */
export const GENERIC_REPOSITORY: Repository = {
  key: 'generic-local',
  project: 'web',
  class: 'local',
  format: 'generic',
  description: 'Installers and build outputs',
};

/** The npm repositories of the fakes: a local, a remote, a virtual with and one without a target. */
export const NPM_REPOSITORIES: readonly Repository[] = [
  { key: 'npm-local', project: 'web', class: 'local', format: 'npm', description: 'Internal packages' },
  { key: 'npm-remote', project: 'web', class: 'remote', format: 'npm', description: 'Public registry cache' },
  { key: 'npm-all', project: 'web', class: 'virtual', format: 'npm', description: 'Everything for npm clients' },
  { key: 'npm-readonly', project: 'web', class: 'virtual', format: 'npm', description: 'Read-only view' },
];

/** The OCI repositories of the fakes: the format registers the class local only (R-OCI-001). */
export const OCI_REPOSITORIES: readonly Repository[] = [
  { key: 'oci-local', project: 'web', class: 'local', format: 'oci', description: 'Internal images' },
];

/** The NuGet repositories of the fakes: a local, a remote and a virtual one that deploys to the local one. */
export const NUGET_REPOSITORIES: readonly Repository[] = [
  { key: 'nuget-local', project: 'web', class: 'local', format: 'nuget', description: 'Internal packages' },
  { key: 'nuget-remote', project: 'web', class: 'remote', format: 'nuget', description: 'nuget.org cache' },
  { key: 'nuget-all', project: 'web', class: 'virtual', format: 'nuget', description: 'Everything for NuGet clients' },
];

/** The Ansible repositories of the fakes: the one the package of {@link ansibleFixture} is in, and the remote of {@link roleFixture}. */
export const ANSIBLE_REPOSITORIES: readonly Repository[] = [
  { key: 'ansible-local', project: 'web', class: 'local', format: 'ansible', description: 'Internal collections' },
  { key: 'galaxy', project: 'web', class: 'remote', format: 'ansible', description: 'Ansible Galaxy cache' },
];

interface FakeVersion extends PackageVersion {
  readme: PackageReadme | null;
  /** The malware state the list of versions answers for it (R-MAL-039); none by default. */
  listMalware?: PackageVersionSummary['malware'];
}

function sha(n: number): string {
  return n.toString(16).padStart(64, '0');
}

/** A file's SHA-1 in the fakes (R-STOR-002): 40 hexadecimal digits of its SHA-256, reversed, so two files differ in both. */
function sha1Of(sha256: string): string {
  return [...sha256.slice(-40)].reverse().join('');
}

/** The Ollama model `team/llama3.2` of a local repository (formats/ollama.md R-OLL-018): the tag `3b` a model, `multi` a list. */
export const OLLAMA_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQAOLLAMA',
  format: 'ollama',
  name: 'team/llama3.2',
  description: null,
  latestVersion: '3b',
  keywords: [],
  repositories: ['web/ollama-local'],
  createdAt: '2026-12-01T00:00:00.000Z',
  updatedAt: '2026-12-05T00:00:00.000Z',
  versionCount: 2,
  downloadCount: 0,
};

const OLLAMA_LAYER = 'application/vnd.ollama.image.';
const ollamaDigest = (n: number): string => 'sha256:' + n.toString(16).padEnd(64, 'e');

/**
 * A tag of `team/llama3.2` as the view adapter describes it (internal/formats/ollama/view_model.go): the manifest, the config's facts,
 * the layers by role, the template, the parameters and the licence as text. Its one file is the tag item.
 */
function ollamaVersion(tag: string, metadata: Record<string, unknown>, manifestSize: number, sizeBytes: number | null = 2_019_393_798): FakeVersion {
  const path = `team/llama3.2/_tags/${tag}`;
  const manifest = metadata['manifest'] as { digest: string };
  return {
    packageId: OLLAMA_PACKAGE.id,
    format: 'ollama',
    name: OLLAMA_PACKAGE.name,
    version: tag,
    prerelease: false,
    publishedAt: '2026-12-05T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: [],
    keywords: [],
    sizeBytes,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata,
    repositories: [{ key: 'web/ollama-local', class: 'local', publishedAt: '2026-12-05T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: [
      {
        path,
        sizeBytes: manifestSize,
        storedAt: '2026-10-20T09:12:44.512Z',
        sha256: manifest.digest.replace('sha256:', ''),
        sha1: sha1Of(manifest.digest.replace('sha256:', '')),
        downloadUrl: `${BASE}/api/v1/projects/web/repositories/ollama-local/content/${path}`,
        contentUrl: `/api/v1/projects/web/repositories/ollama-local/content/${path}`,
      },
    ],
    readme: null,
  };
}

// A fixture adds a copy of its package: the unit tests' files share a worker's modules (`isolate: false`), so a test that changes the
// package it was given (as Composer's tests rename the Ansible collection) would otherwise change it for the next file of its worker.
export function ollamaFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(OLLAMA_PACKAGE));
  const blobPath = (d: string) => `team/llama3.2/_blobs/${d}`;
  const template = ollamaDigest(0x7e3);
  const license = ollamaDigest(0x11c);
  fake.versionList.push(
    ollamaVersion(
      '3b',
      {
        kind: 'model',
        manifest: { digest: ollamaDigest(0x3b), mediaType: 'application/vnd.docker.distribution.manifest.v2+json', size: 1_024 },
        config: { digest: ollamaDigest(0xc0f), size: 561 },
        layers: [
          { role: 'model', mediaType: `${OLLAMA_LAYER}model`, digest: ollamaDigest(0x90f), size: 2_019_377_376 },
          { role: 'template', mediaType: `${OLLAMA_LAYER}template`, digest: template, size: 1_429 },
          { role: 'license', mediaType: `${OLLAMA_LAYER}license`, digest: license, size: 7_712 },
          { role: 'params', mediaType: `${OLLAMA_LAYER}params`, digest: ollamaDigest(0x9a2), size: 96 },
        ],
        modelFacts: [
          { key: 'parameters', value: '3.2B', plain: true },
          { key: 'quantization', value: 'Q4_K_M', plain: true },
          { key: 'format', value: 'gguf', plain: true },
          { key: 'architecture', value: 'llama', plain: true },
          { key: 'capabilities', value: 'completion, tools' },
          { key: 'contextSize', value: '131072' },
          { key: 'families', value: 'llama' },
          { key: 'requires', value: '0.6.2' },
        ],
        texts: [
          { role: 'template', text: '<|start_header_id|>user<|end_header_id|>\n\n{{ .Prompt }}<|eot_id|>', size: 1_429, truncated: false, path: blobPath(template) },
          { role: 'license', text: 'LLAMA 3.2 COMMUNITY LICENSE AGREEMENT', size: 7_712, truncated: true, path: blobPath(license) },
        ],
        params: [
          { key: 'stop', values: ['<|start_header_id|>', '<|eot_id|>'] },
          { key: 'temperature', values: ['0.6'] },
        ],
      },
      1_024,
    ),
    ollamaVersion(
      'multi',
      {
        kind: 'list',
        manifest: { digest: ollamaDigest(0x1157), mediaType: 'application/vnd.ollama.manifest.list.v2+json', size: 512 },
        children: [
          { digest: ollamaDigest(0xc1), mediaType: 'application/vnd.docker.distribution.manifest.v2+json', runner: 'llamacpp', format: 'gguf' },
          { digest: ollamaDigest(0xc2), mediaType: 'application/vnd.docker.distribution.manifest.v2+json', runner: 'mlx', format: 'safetensors' },
        ],
      },
      512,
    ),
    // A cloud model (formats/ollama.md Q-OLL-66): glm-5.4:cloud's config of 302 bytes and no layer; nothing to download, so no size.
    ollamaVersion(
      'cloud',
      {
        kind: 'model',
        cloud: { host: 'ollama.com', model: 'glm-5.4' },
        manifest: { digest: ollamaDigest(0xc10d), mediaType: 'application/vnd.docker.distribution.manifest.v2+json', size: 264 },
        config: { digest: ollamaDigest(0xc928), size: 302 },
        layers: [],
        modelFacts: [
          { key: 'parameters', value: '744B', plain: true },
          { key: 'quantization', value: 'FP8', plain: true },
          { key: 'capabilities', value: 'completion, thinking, tools, vision' },
          { key: 'contextSize', value: '1048576' },
        ],
      },
      264,
      null,
    ),
  );
}

function version(
  id: string,
  name: string,
  v: string,
  over: Partial<FakeVersion> = {},
): FakeVersion {
  const file = `${name}/-/${name.split('/').pop()}-${v}.tgz`;
  return {
    packageId: id,
    format: 'npm',
    name,
    version: v,
    prerelease: v.includes('-'),
    publishedAt: '2026-10-20T09:12:44.512Z',
    arrivedBy: 'upload',
    licenses: ['MIT'],
    keywords: name === '@team-a/ui' ? ['ui', 'web-components'] : [],
    sizeBytes: 48213,
    sizePartial: false,
    downloadCount: 410,
    lastDownloadedAt: '2026-11-17T16:40:02.118Z',
    hasReadme: true,
    metadata: {
      // The tags are the package's: every version's metadata carries all of them (internal/formats/npm/view.go).
      distTags: name === '@team-a/ui' ? { latest: '1.4.0', next: '1.5.0-beta.1' } : { latest: v },
      dependencies: { lit: '^3.1.0' },
      devDependencies: { vitest: '^3.0.0' },
      authors: ['Team A <team-a@example.com>'],
      homepage: 'https://example.com/team-a/ui',
      repositoryUrl: 'git+https://example.com/team-a/ui.git',
      bugsUrl: 'https://example.com/team-a/ui/issues',
      engines: { node: '>=22' },
      peerDependencies: { react: '>=18' },
      optionalPeers: ['react'],
      hasInstallScript: true,
      unpackedSize: 204800,
      fileCount: 12,
      publisher: 'ada',
    },
    runs: [{ kind: 'install-script', names: [] }],
    repositories: [
      { key: 'web/npm-local', class: 'local', publishedAt: '2026-10-20T09:12:44.512Z', arrivedBy: 'upload', available: true, badge: false },
      { key: 'web/npm-all', class: 'virtual', publishedAt: '2026-10-20T09:12:44.512Z', arrivedBy: 'upload', available: true, badge: false },
    ],
    files: [
      {
        path: file,
        sizeBytes: 48213,
        storedAt: '2026-10-20T09:12:44.512Z',
        sha256: sha(0x5be0c1d2),
        sha1: sha1Of(sha(0x5be0c1d2)),
        downloadUrl: `${BASE}/api/npm/web/npm-local/${file}`,
        contentUrl: `/api/v1/projects/web/repositories/npm-local/content/${file}`,
      },
    ],
    readme: {
      contentType: 'text/markdown',
      html: `<h1>${name}</h1>\n<p>Shared UI components.</p>`,
      truncated: false,
      externalImagesBlocked: 0,
    },
    ...over,
  };
}

/**
 * A NuGet version as the server's view adapter describes it (formats/nuget.md R-NUGET-007): the ID
 * keeps its original casing, `listed` is explicit, `dependencyGroups` carry the target framework
 * verbatim, `authors` is the list the server splits at commas and `homepage` is the project URL
 * (Q-NUGET-48, internal/formats/nuget/view.go).
 */
function nugetVersion(v: string, over: Partial<FakeVersion> = {}): FakeVersion {
  const file = `contoso.logging/${v}/contoso.logging.${v}.nupkg`;
  return {
    packageId: 'pkg_01JBQ7ZZZZZZ',
    format: 'nuget',
    name: 'Contoso.Logging',
    version: v,
    prerelease: v.includes('-'),
    publishedAt: '2026-10-25T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: ['MIT'],
    keywords: ['logging', 'diagnostics'],
    sizeBytes: 20480,
    sizePartial: false,
    downloadCount: 12,
    lastDownloadedAt: null,
    hasReadme: true,
    metadata: {
      id: 'Contoso.Logging',
      listed: true,
      title: 'Contoso Logging',
      authors: ['Contoso Team', 'Ada Lovelace'],
      homepage: 'https://example.com/contoso/logging',
      minClientVersion: '4.3.0',
      packageTypes: ['Dependency'],
      licenseUrl: 'https://licenses.nuget.org/MIT',
      repositoryUrl: 'https://example.com/contoso/logging.git',
      tags: ['logging', 'diagnostics'],
      dependencyGroups: [
        {
          targetFramework: 'net8.0',
          dependencies: [
            { id: 'Microsoft.Extensions.Logging.Abstractions', range: '[8.0.0, )' },
            { id: 'System.Text.Json', range: '[8.0.4, )' },
          ],
        },
        { targetFramework: '.NETStandard2.0', dependencies: [{ id: 'System.Text.Json', range: '[6.0.0, )' }] },
        { targetFramework: 'net462', dependencies: [] },
      ],
    },
    repositories: [{ key: 'web/nuget-local', class: 'local', publishedAt: '2026-10-25T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: [
      {
        path: file,
        sizeBytes: 20480,
        storedAt: '2026-10-20T09:12:44.512Z',
        sha256: sha(0x7ac3),
        sha1: sha1Of(sha(0x7ac3)),
        downloadUrl: `${BASE}/api/nuget/web/nuget-local/v3/flatcontainer/${file}`,
        contentUrl: `/api/v1/projects/web/repositories/nuget-local/content/${file}`,
      },
    ],
    readme: {
      contentType: 'text/markdown',
      html: '<h1>Contoso.Logging</h1>\n<p>Structured logging for Contoso services.</p>',
      truncated: false,
      externalImagesBlocked: 0,
    },
    ...over,
  };
}

const digestOf = (n: number): string => 'sha256:' + n.toString(16).padEnd(64, 'f');
const OCI_SINGLE_DIGEST = digestOf(0xa4d64);
const OCI_INDEX_DIGEST = digestOf(0x1d3a);

/** The package of the OCI fakes. It is not in the default list of {@link FakePackagesApi}; a test adds it with {@link ociFixture}. */
export const OCI_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQ8OCIOCI',
  format: 'oci',
  name: 'team/app',
  description: null,
  latestVersion: '1.2.0',
  keywords: [],
  repositories: ['web/oci-local'],
  createdAt: '2026-11-01T00:00:00.000Z',
  updatedAt: '2026-11-05T00:00:00.000Z',
  versionCount: 2,
  downloadCount: 0,
};

/**
 * An OCI tag as the view adapter describes it (formats/oci.md R-OCI-031, internal/formats/oci/view.go). A tag has no README and no
 * license. Its one file is the lead item `<name>/_tags/<tag>`, the bytes of the manifest the tag points at, so its SHA-256 is the
 * manifest's digest; the manifest item is not linked to the version (InsertVersion links the lead item only, OCI never calls LinkItem).
 * The version's `sizeBytes` is the sum of its linked items, the manifest document's bytes, not the content size of the metadata.
 */
function ociVersion(tag: string, metadata: Record<string, unknown>, manifestSize: number, over: Partial<FakeVersion> = {}): FakeVersion {
  const hex = String(metadata['digest']).replace('sha256:', '');
  const file = (path: string): PackageVersion['files'][number] => ({
    path,
    sizeBytes: manifestSize,
    storedAt: '2026-10-20T09:12:44.512Z',
    sha256: hex,
    sha1: sha1Of(hex),
    downloadUrl: `${BASE}/api/v1/projects/web/repositories/oci-local/content/${path}`,
    contentUrl: `/api/v1/projects/web/repositories/oci-local/content/${path}`,
  });
  return {
    packageId: OCI_PACKAGE.id,
    format: 'oci',
    name: OCI_PACKAGE.name,
    version: tag,
    prerelease: false,
    publishedAt: '2026-11-05T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: [],
    keywords: [],
    sizeBytes: manifestSize,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata,
    repositories: [{ key: 'web/oci-local', class: 'local', publishedAt: '2026-11-05T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: [file(`team/app/_tags/${tag}`)],
    readme: null,
    ...over,
  };
}

const MANIFEST = 'application/vnd.oci.image.manifest.v1+json';

/**
 * The OCI package with a single-platform tag (`1.1.0`, which has an artifact type: the media type of its config) and a multi-platform
 * index (`1.2.0`, which has none): two images, two provenance attestations that are both `unknown/unknown`, and a child the index
 * names without a platform (`""` on the wire, the COALESCE of the rows).
 */
export function ociFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(OCI_PACKAGE));
  const children = [
    { platform: 'linux/amd64', digest: digestOf(0xa4d64), mediaType: MANIFEST, size: 31_457_280 },
    { platform: 'linux/arm64', digest: digestOf(0xa4c64), mediaType: MANIFEST, size: 31_457_000 },
    { platform: 'unknown/unknown', digest: digestOf(0xa77e1), mediaType: MANIFEST, size: 280 },
    { platform: 'unknown/unknown', digest: digestOf(0xa77e2), mediaType: MANIFEST, size: 281 },
    { platform: '', digest: digestOf(0xb1a4c), mediaType: MANIFEST, size: 99 },
  ];
  fake.versionList.push(
    ociVersion(
      '1.1.0',
      { digest: OCI_SINGLE_DIGEST, mediaType: MANIFEST, size: 31_457_280, artifactType: 'application/vnd.oci.image.config.v1+json' },
      482,
      { publishedAt: '2026-11-01T00:00:00.000Z' },
    ),
    ociVersion(
      '1.2.0',
      {
        digest: OCI_INDEX_DIGEST,
        mediaType: 'application/vnd.oci.image.index.v1+json',
        size: children.reduce((n, c) => n + c.size, 0),
        platforms: children,
      },
      1024,
    ),
  );
}

/**
 * The OCI package `team/app` as a pipeline pushes it (the owner's image of 2026-11-25, Q-UI-1130): each image a manifest of its own,
 * named by its tags (a version, its commit tag `sha-…`, `latest` on the newest). The first image is the newest push; `versionCount`
 * counts the tags, as the list's row does. `signed` gives the image of that index a verified signature.
 */
export function ociImagesFixture(fake: FakePackagesApi, images: readonly (readonly string[])[], signed: readonly number[] = []): void {
  const tags = images.reduce((n, i) => n + i.length, 0);
  fake.packages.push({ ...OCI_PACKAGE, latestVersion: images[0]?.[0] ?? '', versionCount: tags });
  images.forEach((image, i) => {
    const pushed = new Date(Date.UTC(2026, 10, 20, 12) - i * 3_600_000).toISOString();
    for (const tag of image) {
      fake.versionList.push(
        ociVersion(tag, { digest: digestOf(0x1000 + i), mediaType: MANIFEST, size: 1024 }, 512, {
          publishedAt: pushed,
          prerelease: /^\d.*-/.test(tag),
          ...(signed.includes(i) ? { signatures: { state: 'verified_internal', stale: false } } : {}),
        }),
      );
    }
  });
}

/** The Debian repositories of the fakes: a local, a remote and a virtual one. */
export const DEB_REPOSITORIES: readonly Repository[] = [
  { key: 'deb-local', project: 'web', class: 'local', format: 'deb', description: 'Internal packages' },
  { key: 'deb-remote', project: 'web', class: 'remote', format: 'deb', description: 'Debian archive cache' },
  { key: 'deb-all', project: 'web', class: 'virtual', format: 'deb', description: 'Everything for APT clients' },
];

/** The package of the Debian fakes. It is not in the default list of {@link FakePackagesApi}; a test adds it with {@link debFixture}. */
export const DEB_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQ9DEBDEB',
  format: 'deb',
  name: 'hello',
  description: 'example package based on GNU hello',
  latestVersion: '2.10-3',
  keywords: [],
  repositories: ['web/deb-local'],
  createdAt: '2026-11-01T00:00:00.000Z',
  updatedAt: '2026-11-08T00:00:00.000Z',
  versionCount: 2,
  downloadCount: 0,
};

/**
 * A Debian version as the view adapter describes it (formats/debian.md R-DEB-030, internal/formats/deb/view.go): the architectures of the
 * files, the coordinates as `suite/component` and the control fields it sends, those the version has. There is no README.
 */
function debVersion(v: string, metadata: Record<string, unknown>, over: Partial<FakeVersion> = {}): FakeVersion {
  const file = (arch: string): PackageVersion['files'][number] => {
    const path = `pool/main/h/hello/hello_${v}_${arch}.deb`;
    return {
      path,
      sizeBytes: 56_132,
      storedAt: '2026-10-20T09:12:44.512Z',
      sha256: sha(arch === 'amd64' ? 0x3d1 : 0x3d2),
      sha1: sha1Of(sha(arch === 'amd64' ? 0x3d1 : 0x3d2)),
      downloadUrl: `${BASE}/api/deb/web/deb-local/${path}`,
      contentUrl: `/api/v1/projects/web/repositories/deb-local/content/${path}`,
    };
  };
  return {
    packageId: DEB_PACKAGE.id,
    format: 'deb',
    name: 'hello',
    version: v,
    prerelease: false,
    publishedAt: '2026-11-08T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: [],
    keywords: [],
    sizeBytes: 112_264,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata,
    repositories: [{ key: 'web/deb-local', class: 'local', publishedAt: '2026-11-08T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: [file('amd64'), file('arm64')],
    readme: null,
    ...over,
  };
}

/** The Hugging Face model `acme/tiny-llm` (formats/huggingface.md R-HF-014): a remote's commits. */
export const MODEL_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQ9MODELHF',
  format: 'huggingface',
  name: 'acme/tiny-llm',
  description: '',
  latestVersion: 'a'.repeat(40),
  latestRefs: [
    { name: 'main', kind: 'branch' },
    { name: 'v1.0', kind: 'tag' },
  ],
  latestCommittedAt: '2026-11-07T09:30:00.000Z',
  keywords: [],
  repositories: ['web/hf-remote'],
  createdAt: '2026-11-01T00:00:00.000Z',
  updatedAt: '2026-11-09T00:00:00.000Z',
  versionCount: 3,
  downloadCount: 0,
};

/**
 * A commit of `acme/tiny-llm` as the view adapter describes it (internal/formats/huggingface/screens.go): its refs, the size its listing
 * declares and every file of the listing; the remote holds the files `stored` names.
 */
function modelVersion(
  commit: string,
  refs: readonly { name: string; kind: string }[],
  stored: readonly string[],
  publishedAt: string,
  committedAt: string,
): FakeVersion {
  const listing = [
    { path: '.gitattributes', sizeBytes: 1_519, digest: 'a6344aac8c09253b3b630fb776ae94478aa0275b', digestKind: 'git-sha1' },
    { path: 'config.json', sizeBytes: 684, digest: '3f1e5b2c9d0a7e8f6b4c2a1d0e9f8a7b6c5d4e3f', digestKind: 'git-sha1' },
    { path: 'model-q4.gguf', sizeBytes: 2_019_376_128, digest: sha(0x9a4), digestKind: 'sha256' },
    { path: 'model-q8.gguf', sizeBytes: 3_785_248_768, digest: sha(0x9a8), digestKind: 'sha256' },
  ];
  const prefix = `models/acme/tiny-llm/${commit}/`;
  const files = listing
    .filter((f) => stored.includes(f.path))
    .map((f) => ({
      path: prefix + f.path,
      sizeBytes: f.sizeBytes,
      storedAt: '2026-10-20T09:12:44.512Z',
      sha256: sha(f.sizeBytes),
      sha1: sha1Of(sha(f.sizeBytes)),
      downloadUrl: `${BASE}/api/huggingface/web/hf-remote/acme/tiny-llm/resolve/${commit}/${f.path}`,
      contentUrl: `/api/v1/projects/web/repositories/hf-remote/content/${prefix}${f.path}`,
    }));
  return {
    packageId: MODEL_PACKAGE.id,
    format: 'huggingface',
    name: 'acme/tiny-llm',
    version: commit,
    prerelease: false,
    publishedAt,
    arrivedBy: 'fetch',
    licenses: [],
    keywords: [],
    sizeBytes: files.reduce((n, f) => n + f.sizeBytes, 0),
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata: {
      refs,
      committedAt,
      declaredSizeBytes: listing.reduce((n, f) => n + f.sizeBytes, 0),
      filePrefix: prefix,
      files: listing,
      fileCount: listing.length,
    },
    repositories: [{ key: 'web/hf-remote', class: 'remote', publishedAt, arrivedBy: 'fetch', available: true, badge: false }],
    files,
    readme: null,
  };
}

/**
 * Adds the model `acme/tiny-llm` with three commits, newest first by the upstream's date and last by their hashes (formats/huggingface.md
 * Q-HF-55): `aaaa…`, which `main` and the tag `v1.0` resolve to and of which the remote holds the small files and one quantisation, and
 * its model card with the licence, the base model and the task of its front matter (R-HF-018, R-HF-019); `bbbb…`, the branch `gguf`,
 * every file held, without a card; and `cccc…`, stored through the branch `preview`, which names another commit now, the oldest commit and
 * the one stored last.
 */
export function modelFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(MODEL_PACKAGE));
  const main = modelVersion(
    'a'.repeat(40),
    [
      { name: 'main', kind: 'branch' },
      { name: 'v1.0', kind: 'tag' },
    ],
    ['.gitattributes', 'config.json', 'model-q4.gguf'],
    '2026-11-08T00:00:00.000Z',
    '2026-11-07T09:30:00.000Z',
  );
  fake.versionList.push(
    {
      ...main,
      metadata: { ...main.metadata, baseModels: ['acme/tiny-base'], task: 'text-generation' },
      licenses: ['apache-2.0'],
      hasReadme: true,
      readme: {
        contentType: 'text/markdown',
        html: '<h1>tiny-llm</h1>\n<p>A tiny model for tests.</p>',
        truncated: false,
        externalImagesBlocked: 0,
      },
    },
    modelVersion(
      'b'.repeat(40),
      [{ name: 'gguf', kind: 'branch' }],
      ['.gitattributes', 'config.json', 'model-q4.gguf', 'model-q8.gguf'],
      '2026-11-02T00:00:00.000Z',
      '2026-11-01T16:00:00.000Z',
    ),
    modelVersion('c'.repeat(40), [{ name: 'preview', kind: 'former' }], ['config.json'], '2026-11-09T00:00:00.000Z', '2026-10-20T12:00:00.000Z'),
  );
}

/** The Hugging Face dataset `acme/tickets`, the package `datasets/acme/tickets` (formats/huggingface.md R-HF-049): a remote's commits. */
export const DATASET_PACKAGE: PackageSummary = {
  ...MODEL_PACKAGE,
  id: 'pkg_01JBQ9DATASETHF',
  name: 'datasets/acme/tickets',
  latestVersion: 'd'.repeat(40),
  latestRefs: [{ name: 'main', kind: 'branch' }],
  latestCommittedAt: '2026-11-07T09:30:00.000Z',
};

/** A commit of `datasets/acme/tickets` as the view adapter describes it: its refs and its listing, every file held. */
function datasetVersion(commit: string, refs: readonly { name: string; kind: string }[], listing: readonly string[], publishedAt: string, committedAt: string): FakeVersion {
  const prefix = `datasets/acme/tickets/${commit}/`;
  const entries = listing.map((path, i) => ({ path, sizeBytes: 800 + i, digest: sha(0xd00 + i), digestKind: 'sha256' }));
  const files = entries.map((f) => ({
    path: prefix + f.path,
    sizeBytes: f.sizeBytes,
    storedAt: '2026-10-20T09:12:44.512Z',
    sha256: f.digest,
    sha1: sha1Of(f.digest),
    downloadUrl: `${BASE}/api/huggingface/web/hf-remote/datasets/acme/tickets/resolve/${commit}/${f.path}`,
    contentUrl: `/api/v1/projects/web/repositories/hf-remote/content/${prefix}${f.path}`,
  }));
  return {
    ...modelVersion(commit, refs, [], publishedAt, committedAt),
    packageId: DATASET_PACKAGE.id,
    name: DATASET_PACKAGE.name,
    sizeBytes: files.reduce((n, f) => n + f.sizeBytes, 0),
    metadata: { refs, committedAt, declaredSizeBytes: files.reduce((n, f) => n + f.sizeBytes, 0), filePrefix: prefix, files: entries, fileCount: entries.length },
    files,
  };
}

/**
 * Adds the dataset `datasets/acme/tickets` with three commits (formats/huggingface.md R-HF-047, R-HF-049): `dddd…`, which `main` resolves
 * to, with its dataset card, whose front matter names the licence, two tasks and the size category `10K<n<100K`; `eeee…`, the Hub's
 * Parquet conversion `refs/convert/parquet`; and `ffff…`, stored through `main` before `main` moved on.
 */
export function datasetFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(DATASET_PACKAGE));
  const main = datasetVersion('d'.repeat(40), [{ name: 'main', kind: 'branch' }], ['README.md', 'data/train.csv', 'data/test.csv'], '2026-11-08T00:00:00.000Z', '2026-11-07T09:30:00.000Z');
  fake.versionList.push(
    {
      ...main,
      metadata: { ...main.metadata, tasks: ['text-classification', 'question-answering'], sizeCategory: '10K<n<100K' },
      licenses: ['cc-by-4.0'],
      hasReadme: true,
      readme: { contentType: 'text/markdown', html: '<h1>tickets</h1>\n<p>Support tickets for tests.</p>', truncated: false, externalImagesBlocked: 0 },
    },
    datasetVersion(
      'e'.repeat(40),
      [{ name: 'refs/convert/parquet', kind: 'branch' }],
      ['default/train/0000.parquet', 'default/test/0000.parquet'],
      '2026-11-08T00:00:00.000Z',
      '2026-11-07T10:00:00.000Z',
    ),
    datasetVersion('f'.repeat(40), [{ name: 'main', kind: 'former' }], ['README.md', 'data/train.csv'], '2026-11-02T00:00:00.000Z', '2026-11-01T16:00:00.000Z'),
  );
}

/** Adds the Debian package `hello` with `2.10-3` (full control data, two architectures, one coordinate) and `2.9-1` (a bare version). */
export function debFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(DEB_PACKAGE));
  fake.versionList.push(
    debVersion('2.9-1', { architectures: ['amd64'], coordinates: ['stable/main'] }, { publishedAt: '2026-10-01T00:00:00.000Z', files: [] }),
    debVersion('2.10-3', {
      architectures: ['amd64', 'arm64'],
      coordinates: ['stable/main'],
      maintainer: 'Jane Maintainer <jane@example.com>',
      section: 'devel',
      priority: 'optional',
      installedSize: '280',
      homepage: 'https://www.gnu.org/software/hello/',
      source: 'hello (2.10-3)',
      multiArch: 'foreign',
      maintainerScripts: ['postinst'],
      relations: {
        depends: [[{ name: 'libc6', op: '>=', version: '2.34' }], [{ name: 'python3', arch: 'any' }, { name: 'python3-minimal' }]],
        recommends: [[{ name: 'hello-doc' }]],
        provides: [[{ name: 'greeter', op: '=', version: '2.10' }]],
      },
      relationsText: { breaks: 'hello-old [amd64' },
      longDescription: [
        { text: 'The GNU hello program produces a familiar, friendly greeting.' },
        { text: 'It also lists:' },
        { text: ' * a greeting\n * a farewell', verbatim: true },
      ],
    }, { runs: [{ kind: 'maintainer-scripts', names: ['postinst'] }] }),
  );
  fake.contentsFixtures.set(`${DEB_PACKAGE.id}@2.10-3`, {
    state: 'available',
    repository: 'web/deb-local',
    architecture: 'amd64',
    architectures: ['amd64', 'arm64'],
    readAt: '2026-11-25T21:14:02.118Z',
    changelog: {
      file: 'changelog.Debian.gz',
      text: 'hello (2.10-3) unstable; urgency=medium\n\n  * Rebuild.\n\n -- Jane Maintainer <jane@example.com>  Mon, 03 Mar 2025 10:00:00 +0000\n',
      truncated: true,
      bidi: 0,
    },
    copyright: { text: 'Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\n', truncated: false, bidi: 0, licenses: ['GPL-3+'] },
    files: {
      total: 3,
      kept: 3,
      matched: 3,
      offset: 0,
      items: [
        { path: '/usr/bin/hello', size: 26936, kind: 'file' },
        { path: '/usr/bin/hi', kind: 'link', target: 'hello' },
        { path: '/usr/share/doc/hello/changelog.Debian.gz', size: 512, kind: 'file' },
      ],
    },
  });
  const files = ['amd64', 'arm64'].map((label) => ({ path: `pool/main/h/hello/hello_2.10-3_${label}.deb`, label }));
  fake.scriptFixtures.set(`${DEB_PACKAGE.id}@2.10-3`, {
    repository: 'web/deb-local',
    file: files[0]!.path,
    files,
    state: 'read',
    items: [
      { name: 'postinst', interpreter: '', kind: 'text', size: 43, lines: 3, bidi: 0, controls: 0, text: '#!/bin/sh\nset -e\nupdate-greeting --install\n' },
    ],
  });
}

/** The package of the Ansible fakes. It is not in the default list of {@link FakePackagesApi}; a test adds it with {@link ansibleFixture}. */
export const ANSIBLE_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQ9ANSANS',
  format: 'ansible',
  name: 'acme.tools',
  description: 'Tools of the Acme playbooks',
  latestVersion: '1.2.0',
  keywords: ['tools', 'linux'],
  repositories: ['web/ansible-local'],
  createdAt: '2026-11-01T00:00:00.000Z',
  updatedAt: '2026-11-08T00:00:00.000Z',
  versionCount: 2,
  downloadCount: 0,
};

/**
 * An Ansible collection version as the view adapter describes it (formats/ansible.md R-ANS-026): `requiresAnsible`, the
 * dependencies on other collections, the authors and the links; the licences and the tags are the generic fields.
 */
function ansibleVersion(v: string, metadata: Record<string, unknown>, over: Partial<FakeVersion> = {}): FakeVersion {
  const path = `collections/acme/tools/acme-tools-${v}.tar.gz`;
  return {
    packageId: ANSIBLE_PACKAGE.id,
    format: 'ansible',
    name: 'acme.tools',
    version: v,
    prerelease: false,
    publishedAt: '2026-11-08T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: [],
    keywords: ['tools', 'linux'],
    sizeBytes: 20_480,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata,
    repositories: [{ key: 'web/ansible-local', class: 'local', publishedAt: '2026-11-08T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: [
      {
        path,
        sizeBytes: 20_480,
        storedAt: '2026-10-20T09:12:44.512Z',
        sha256: sha(0x4a1),
        sha1: sha1Of(sha(0x4a1)),
        downloadUrl: `${BASE}/api/ansible/web/ansible-local/v3/artifacts/collections/acme-tools-${v}.tar.gz`,
        contentUrl: `/api/v1/projects/web/repositories/ansible-local/content/${path}`,
      },
    ],
    readme: null,
    ...over,
  };
}

/** Adds the collection `acme.tools` with `1.2.0` (full manifest data) and `1.0.0` (a bare version). */
export function ansibleFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(ANSIBLE_PACKAGE));
  fake.versionList.push(
    ansibleVersion('1.0.0', {}, { publishedAt: '2026-10-01T00:00:00.000Z' }),
    ansibleVersion('1.2.0', {
      requiresAnsible: '>=2.15.0',
      dependencies: { 'community.general': '>=8.0.0' },
      authors: ['Jane Maintainer'],
      documentationUrl: 'https://example.com/acme/tools/docs',
      homepage: 'https://example.com/acme/tools',
      repositoryUrl: 'https://example.com/acme/tools',
      bugsUrl: 'https://example.com/acme/tools/issues',
    }, { licenses: ['Apache-2.0', 'MIT'] }),
  );
}

/** The Terraform provider `acme/inventory` of a local Terraform repository (formats/terraform.md R-TF-013). */
export const TERRAFORM_PROVIDER: PackageSummary = {
  id: 'pkg_01JBQ9TFPROV',
  format: 'terraform',
  name: 'acme/inventory',
  description: '',
  latestVersion: '0.3.0',
  keywords: [],
  repositories: ['infra/terraform'],
  createdAt: '2026-12-01T00:00:00.000Z',
  updatedAt: '2026-12-01T00:00:00.000Z',
  versionCount: 1,
  downloadCount: 0,
};

/**
 * Adds {@link TERRAFORM_PROVIDER} with `0.3.0` as the view adapter describes a provider version (internal/formats/terraform/view.go): its
 * plugin protocols, the key ID of the repository's signature and two platforms, each with its zip and the hashes a lock file records.
 */
export function terraformProviderFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(TERRAFORM_PROVIDER));
  const platform = (os: string, arch: string, n: number) => ({
    os,
    arch,
    file: `terraform-provider-inventory_0.3.0_${os}_${arch}.zip`,
    zh: 'zh:' + sha(n),
    h1: `h1:${String.fromCharCode(64 + n)}fBk3vNcW9tq0mUe7Y2xRZpLsJ4hKdGa8oQiTnE1yH5s=`,
  });
  const files = [platform('linux', 'amd64', 1), platform('darwin', 'arm64', 2)];
  fake.versionList.push({
    packageId: TERRAFORM_PROVIDER.id,
    format: 'terraform',
    name: 'acme/inventory',
    version: '0.3.0',
    prerelease: false,
    publishedAt: '2026-12-01T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: [],
    keywords: [],
    sizeBytes: 2048,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata: { kind: 'provider', protocols: ['6.0'], keyId: '13A145FFB4E19BB6', platforms: files },
    repositories: [{ key: 'infra/terraform', class: 'local', publishedAt: '2026-12-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: files.map((f) => ({
      path: `providers/acme/inventory/0.3.0/${f.file}`,
      sizeBytes: 1024,
      storedAt: '2026-10-20T09:12:44.512Z',
      sha256: f.zh.slice(3),
      sha1: sha1Of(f.zh.slice(3)),
      downloadUrl: `${BASE}/api/terraform/infra/terraform/providers/acme/inventory/0.3.0/${f.file}`,
      contentUrl: `/api/v1/projects/infra/repositories/terraform/content/providers/acme/inventory/0.3.0/${f.file}`,
    })),
    readme: null,
  });
}

/** The Terraform module `acme/network/aws` of a local Terraform repository (formats/terraform.md R-TF-013). */
export const TERRAFORM_MODULE: PackageSummary = {
  id: 'pkg_01JBQ9TFMOD1',
  format: 'terraform',
  name: 'acme/network/aws',
  description: '',
  latestVersion: '1.2.0',
  keywords: [],
  repositories: ['infra/terraform'],
  createdAt: '2026-12-01T00:00:00.000Z',
  updatedAt: '2026-12-01T00:00:00.000Z',
  versionCount: 1,
  downloadCount: 0,
};

/**
 * Adds {@link TERRAFORM_MODULE} with `1.2.0` as the view adapter describes a module version (internal/formats/terraform/view.go): its
 * README, and in `metadata.moduleDocs` the views of its submodules and examples (R-TF-022), `extra` more submodules after the two, each view
 * with its README.
 */
export function terraformModuleFixture(fake: FakePackagesApi, extra = 0): void {
  fake.packages.push(structuredClone(TERRAFORM_MODULE));
  const names = ['subnets', 'vpc', ...Array.from({ length: extra }, (_, i) => `zone-${String(i).padStart(2, '0')}`)];
  const views = [
    { path: 'examples/basic', kind: 'example' as const, name: 'basic', readme: true },
    ...names.map((name) => ({ path: `modules/${name}`, kind: 'module' as const, name, readme: true })),
  ];
  fake.versionList.push({
    packageId: TERRAFORM_MODULE.id,
    format: 'terraform',
    name: 'acme/network/aws',
    version: '1.2.0',
    prerelease: false,
    publishedAt: '2026-12-01T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: [],
    keywords: [],
    sizeBytes: 2048,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: true,
    metadata: {
      kind: 'module',
      moduleDocs: {
        views,
        // What the root's .tf files declare (Q-TF-90): a required input, one with a default, a sensitive output, a skipped file.
        interface: {
          inputs: [
            { name: 'azs', type: 'list(string)', default: '["eu-central-1a", "eu-central-1b"]', description: 'The availability zones.', nullable: true },
            { name: 'cidr', type: 'string', description: "The VPC's address range.", nullable: true },
          ],
          outputs: [{ name: 'token', sensitive: true }, { name: 'vpc_id', description: "The VPC's ID." }],
          requiredVersions: ['>= 1.6'],
          skipped: [{ file: 'generated.tf', reason: 'not valid HCL: Argument or block definition required (line 3)' }],
        },
      },
    },
    repositories: [{ key: 'infra/terraform', class: 'local', publishedAt: '2026-12-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: [
      {
        path: 'modules/acme/network/aws/1.2.0.tar.gz',
        sizeBytes: 2048,
        storedAt: '2026-12-01T00:00:00.000Z',
        sha256: sha(0x7f01),
        sha1: sha1Of(sha(0x7f01)),
        downloadUrl: `${BASE}/api/terraform/infra/terraform/modules/acme/network/aws/1.2.0.tar.gz`,
        contentUrl: '/api/v1/projects/infra/repositories/terraform/content/modules/acme/network/aws/1.2.0.tar.gz',
      },
    ],
    readme: { contentType: 'text/markdown', html: '<h1>network</h1><p>The network of an AWS account.</p>', truncated: false, externalImagesBlocked: 0 },
  });
  for (const v of views) {
    const kind = v.kind === 'module' ? 'modules' : 'examples';
    fake.moduleViewFixtures.set(`${TERRAFORM_MODULE.id}@1.2.0/${kind}/${v.name}`, {
      repository: 'infra/terraform',
      path: v.path,
      kind,
      name: v.name,
      readmeFile: 'README.md',
      // A submodule's README opens with its name, as a module's does; the example's starts with its text.
      html: `${v.kind === 'module' ? `<h1>${v.name}</h1>` : ''}<p>The ${v.kind} ${v.name} of the network.</p>`,
      truncated: false,
      externalImagesBlocked: 0,
      ...(v.name === 'vpc' ? { interface: { inputs: [{ name: 'cidr', type: 'string', nullable: true }], outputs: [{ name: 'id' }] } } : {}),
    });
  }
}

/** The PyPI project `acme-client` of a local PyPI repository (formats/pypi.md R-PYPI-021). */
export const PYPI_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQ9PYPI01',
  format: 'pypi',
  name: 'acme-client',
  description: 'A client of the Acme API.',
  latestVersion: '2.1.0',
  keywords: [],
  repositories: ['web/pypi-local'],
  createdAt: '2026-12-01T00:00:00.000Z',
  updatedAt: '2026-12-01T00:00:00.000Z',
  versionCount: 1,
  downloadCount: 0,
};

/**
 * Adds {@link PYPI_PACKAGE} with `2.1.0` as the view adapter describes it (internal/formats/pypi/view.go): its Requires-Python, author,
 * Requires-Dist and project links, and three wheels and an sdist.
 */
export function pypiFixture(fake: FakePackagesApi): void {
  fake.packages.push(structuredClone(PYPI_PACKAGE));
  const names = [
    'acme_client-2.1.0-cp312-cp312-manylinux_2_17_x86_64.manylinux2014_x86_64.whl',
    'acme_client-2.1.0-cp312-cp312-macosx_11_0_arm64.whl',
    'acme_client-2.1.0-cp312-cp312-win_amd64.whl',
    'acme_client-2.1.0.tar.gz',
  ];
  fake.versionList.push({
    packageId: PYPI_PACKAGE.id,
    format: 'pypi',
    name: 'acme-client',
    version: '2.1.0',
    prerelease: false,
    publishedAt: '2026-12-01T00:00:00.000Z',
    arrivedBy: 'upload',
    licenses: ['MIT'],
    keywords: [],
    sizeBytes: 4 * 6_144,
    sizePartial: false,
    downloadCount: 0,
    lastDownloadedAt: null,
    hasReadme: false,
    metadata: {
      requiresPython: '>=3.9',
      author: 'Acme Developers',
      dependencies: ['requests>=2.31', 'PyYAML>=6.0; extra == "yaml"'],
      extras: ['yaml'],
      projectUrls: [{ label: 'Source', url: 'https://git.example.com/acme/client' }],
    },
    repositories: [{ key: 'web/pypi-local', class: 'local', publishedAt: '2026-12-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false }],
    files: names.map((n, i) => ({
      path: `packages/acme-client/${n}`,
      sizeBytes: 6_144,
      storedAt: '2026-12-01T00:00:00.000Z',
      sha256: sha(0x9900 + i),
      sha1: sha1Of(sha(0x9900 + i)),
      downloadUrl: `${BASE}/api/pypi/web/pypi-local/packages/acme-client/${n}`,
      contentUrl: `/api/v1/projects/web/repositories/pypi-local/content/packages/acme-client/${n}`,
    })),
    readme: null,
  });
}

/**
 * Adds {@link TERRAFORM_PROVIDER} 0.3.0 with its documentation (R-TF-023): the overview, a guide, resources in two subcategories and one
 * without, and a data source; `resources` more resources make the index long enough for its filter. `fetched` makes it a set a remote
 * fetched from its registry (R-TF-024) under the MPL-2.0, `listed` pages listed by the registry, more than it holds for a set fetched in
 * part, and `stopped` a set in part whose fetch stopped (Q-TF-118).
 */
export function terraformProviderDocsFixture(fake: FakePackagesApi, resources = 0, fetched?: { listed: number; stopped?: boolean }): void {
  terraformProviderFixture(fake);
  const page = (kind: TerraformProviderDocPage['kind'], slug: string, name: string, title: string, subcategory = '', description = '') => ({
    repository: 'infra/terraform', kind, slug, name, title, subcategory, description, truncated: false, externalImagesBlocked: 0,
    // Every page opens with its heading as tfplugindocs writes it, but the guide, which starts with its text.
    html: `${kind === 'guides' ? '' : `<h1 id="user-content-${slug}">${name || title}</h1>\n`}<p>The page ${slug}.</p>\n`,
  });
  const pages = [
    page('overview', 'index', '', 'Provider: Inventory', '', 'The inventory provider.'),
    page('guides', 'getting-started', '', 'Getting started'),
    page('resources', 'item', 'inventory_item', 'inventory_item Resource', 'Items', 'Manages one item of the inventory.'),
    page('resources', 'shelf', 'inventory_shelf', 'inventory_shelf Resource', 'Storage'),
    page('resources', 'tag', 'inventory_tag', 'inventory_tag Resource'),
    ...Array.from({ length: resources }, (_, i) => page('resources', `bin_${i}`, `inventory_bin_${i}`, `inventory_bin_${i} Resource`, 'Storage')),
    page('data-sources', 'item', 'inventory_item', 'inventory_item Data Source', 'Items'),
  ];
  const groups: TerraformProviderDocIndex['groups'] = [];
  for (const p of pages) {
    let g = groups.find((x) => x.kind === p.kind);
    if (!g) groups.push((g = { kind: p.kind, count: 0, subcategories: [] }));
    let sub = g.subcategories.find((x) => x.name === p.subcategory);
    if (!sub) g.subcategories.push((sub = { name: p.subcategory, entries: [] }));
    sub.entries.push({ slug: p.slug, title: p.title, name: p.name });
    g.count++;
  }
  for (const g of groups) g.subcategories.sort((a, b) => (a.name === '' ? -1 : b.name === '' ? 1 : a.name.localeCompare(b.name)));
  const v = fake.versionList.find((x) => x.packageId === TERRAFORM_PROVIDER.id && x.version === '0.3.0')!;
  const source = fetched ? 'registry' : 'publish';
  const listed = fetched?.listed ?? pages.length;
  const license = fetched ? { license: 'MPL-2.0', licenseUrl: 'https://github.com/acme/terraform-provider-inventory/blob/v0.3.0/LICENSE' } : {};
  v.metadata = { ...v.metadata, providerDocs: { source, pages: pages.length, listed } };
  fake.providerDocFixtures.set(`${TERRAFORM_PROVIDER.id}@0.3.0`, {
    index: {
      repository: 'infra/terraform', source, pages: pages.length, listed, fetchStopped: fetched?.stopped ?? false, ...license, ignored: 0,
      builtAt: '2026-12-01T00:00:00.000Z', groups,
    },
    pages: new Map(pages.map((p) => [`${p.kind}/${p.slug}`, p])),
  });
}

/** The role `geerlingguy.pip`a remote of a Galaxy read (formats/ansible.md R-ANS-056): the package `role/16`, shown by its owner and name. */
export const ROLE_PACKAGE: PackageSummary = {
  id: 'pkg_01JBQ9ROLE16',
  format: 'ansible',
  name: 'geerlingguy.pip',
  key: 'role/16',
  description: 'Pip (Python package manager) for Linux.',
  latestVersion: '2.0.0',
  keywords: ['python', 'pip', 'development'],
  repositories: ['web/galaxy'],
  createdAt: '2026-11-20T00:00:00.000Z',
  updatedAt: '2026-11-24T00:00:00.000Z',
  versionCount: 1,
  downloadCount: 2,
};

/**
 * Adds the role {@link ROLE_PACKAGE} with `2.0.0`: the role's facts in `metadata.role` and the GitHub repository as its link, its README
 * the upstream's HTML (`readme` the state of the server's README; `available` gives it one). `over` changes the version.
 */
export function roleFixture(fake: FakePackagesApi, readme: 'available' | 'queued' | 'absent' | 'unavailable' | 'none' = 'available', over: Partial<FakeVersion> = {}): void {
  fake.packages.push(structuredClone(ROLE_PACKAGE));
  const path = 'roles/16/2.0.0.tar.gz';
  fake.versionList.push({
    packageId: ROLE_PACKAGE.id,
    format: 'ansible',
    name: 'geerlingguy.pip',
    version: '2.0.0',
    prerelease: false,
    publishedAt: '2026-11-24T00:00:00.000Z',
    arrivedBy: 'fetch',
    licenses: [],
    keywords: [],
    sizeBytes: 6_144,
    sizePartial: false,
    downloadCount: 2,
    lastDownloadedAt: '2026-11-24T10:00:00.000Z',
    hasReadme: readme === 'available',
    metadata: {
      role: {
        id: '16', owner: 'geerlingguy', name: 'pip', packageName: 'role/16', readme, upstreamDownloads: 30_832_123, branch: 'master',
        dependencies: ['geerlingguy.repo-epel'], ...(readme === 'unavailable' ? { readmeReason: 'too_large' } : {}),
      },
      repositoryUrl: 'https://github.com/geerlingguy/ansible-role-pip',
    },
    repositories: [{ key: 'web/galaxy', class: 'remote', publishedAt: '2026-11-24T00:00:00.000Z', arrivedBy: 'fetch', available: true, badge: false }],
    files: [
      {
        path,
        sizeBytes: 6_144,
        storedAt: '2026-10-20T09:12:44.512Z',
        sha256: sha(0x16),
        sha1: sha1Of(sha(0x16)),
        downloadUrl: `${BASE}/api/ansible/web/galaxy/v1/roles/archives/16/2.0.0.tar.gz`,
        contentUrl: `/api/v1/projects/web/repositories/galaxy/content/${path}`,
      },
    ],
    readme:
      readme === 'available'
        ? { contentType: 'text/html', html: '<h1>Ansible Role: Pip</h1><p>An Ansible Role that installs Pip on Linux.</p>', truncated: false, externalImagesBlocked: 0 }
        : null,
    ...over,
  });
}

/** What the archive of the role of {@link roleFixture} names (R-ANS-056): give its members to `over`; {@link roleDocs} serves its entry points. */
export const ROLE_ARCHIVE = {
  licenses: ['MIT'],
  metadata: {
    minAnsibleVersion: '2.14',
    platforms: [{ name: 'Debian', versions: ['bookworm', 'trixie'] }, { name: 'EL', versions: ['all'] }, { name: 'Fedora' }],
    docs: { state: 'available', source: 'generated', entries: 1, changelog: false },
  },
} as const;

/** The documentation of the role of {@link roleFixture}: its one entry, with one entry point. */
export function roleDocs(fake: FakePackagesApi): void {
  fake.docFixtures.set(`${ROLE_PACKAGE.id}@2.0.0`, {
    state: 'available',
    source: 'generated',
    repository: 'web/galaxy',
    builtAt: '2026-11-24T00:00:00.000Z',
    files: [],
    entries: [
      {
        type: 'role', name: 'pip', fullName: 'geerlingguy.pip', shortDescription: 'Install Pip', hasDocs: true, source: 'generated',
        entryPoints: [{ name: 'main', shortDescription: 'Install Pip', options: [{ name: 'pip_package', type: 'str', default: 'python3-pip' }] }],
      },
    ],
  });
}

/**
 * Gives `acme.tools@1.2.0` the documentation of {@link commonFixture} (or `fx`): the version announces it in `metadata.docs` and has a
 * README, as a version that the generator has read does (R-ANS-036). Call it after {@link ansibleFixture}.
 */
export function ansibleDocsFixture(fake: FakePackagesApi, fx: DocsFixture = commonFixture(), version = '1.2.0'): DocsFixture {
  const v = fake.versionList.find((x) => x.packageId === ANSIBLE_PACKAGE.id && x.version === version);
  if (!v) throw new Error(`no version ${version}`);
  fake.docFixtures.set(`${ANSIBLE_PACKAGE.id}@${version}`, fx);
  // The version's README, which the README operation serves whatever the state of the documentation is.
  const readme = fx.files.find((f) => f.name === 'README.md');
  v.hasReadme = readme !== undefined;
  v.readme = readme ? { contentType: 'text/markdown', html: readme.html, truncated: false, externalImagesBlocked: 0 } : null;
  v.metadata = {
    ...v.metadata,
    docs: {
      state: fx.state,
      ...(fx.state === 'available' ? { source: fx.source, entries: fx.entries.length } : {}),
      changelog: fx.changelog !== undefined,
    },
  };
  return fx;
}

@Injectable()
export class FakePackagesApi extends PackagesApi {
  packages: PackageSummary[] = [
    {
      id: 'pkg_01JBQ6V7S3K9',
      format: 'npm',
      name: '@team-a/ui',
      description: 'Shared UI components',
      latestVersion: '1.4.0',
      keywords: ['ui', 'components'],
      repositories: ['web/npm-local', 'web/npm-all'],
      createdAt: '2026-09-02T08:00:12.201Z',
      updatedAt: '2026-10-20T09:12:44.512Z',
      versionCount: 3,
      downloadCount: 1832,
    },
    {
      id: 'pkg_01JBQ7A1B2C3',
      format: 'npm',
      name: 'left-pad',
      description: 'Pads a string on the left',
      latestVersion: '1.3.0',
      keywords: ['string'],
      repositories: ['web/npm-remote', 'web/npm-all'],
      createdAt: '2026-08-11T12:00:00.000Z',
      updatedAt: '2026-08-11T12:00:00.000Z',
      versionCount: 1,
      downloadCount: 77,
    },
    {
      id: 'pkg_01JBQ7ZZZZZZ',
      format: 'nuget',
      name: 'Contoso.Logging',
      description: null,
      latestVersion: '2.3.1',
      keywords: [],
      repositories: ['web/nuget-local'],
      createdAt: '2026-10-01T00:00:00.000Z',
      updatedAt: '2026-10-25T00:00:00.000Z',
      versionCount: 2,
      downloadCount: 0,
    },
  ];
  versionList: FakeVersion[] = [
    version('pkg_01JBQ6V7S3K9', '@team-a/ui', '1.3.0', { publishedAt: '2026-09-02T08:00:12.201Z', downloadCount: 900, lastDownloadedAt: null }),
    version('pkg_01JBQ6V7S3K9', '@team-a/ui', '1.4.0'),
    version('pkg_01JBQ6V7S3K9', '@team-a/ui', '1.5.0-beta.1', {
      publishedAt: '2026-10-24T10:00:00.000Z',
      downloadCount: 3,
      lastDownloadedAt: '2026-11-02T07:30:00.000Z',
      hasReadme: false,
      readme: null,
    }),
    version('pkg_01JBQ7A1B2C3', 'left-pad', '1.3.0', { hasReadme: false, readme: null }),
    nugetVersion('2.3.1'),
    nugetVersion('2.2.0', {
      publishedAt: '2026-10-01T00:00:00.000Z',
      hasReadme: false,
      readme: null,
      metadata: { listed: false, authors: 'Contoso Team', dependencyGroups: [] },
      unlisted: true,
    }),
  ];
  /** Every deprecation the screen set or cleared, as `set <repository> <name>@<version>` or `clear …` (R-API-085). */
  deprecationCalls: string[] = [];
  /** The refusal the next deprecation write throws once. */
  deprecationFailure: ApiError | null = null;
  /** Every yank the screen set or undid, as `set <repository> <name>@<version> <reason>` or `clear …` (R-API-085). */
  yankCalls: string[] = [];
  /** The refusal the next yank write throws once. */
  yankFailure: ApiError | null = null;
  listFilters: PackageFilters[] = [];
  /** Rejects the next `list` page once. */
  listError: ApiError | null = null;
  readmeCalls: string[] = [];
  /** The documentation by `<packageId>@<version>`; a version without an entry answers 404 (R-ANS-036). */
  docFixtures = new Map<string, DocsFixture>();
  /** The documentation of Terraform provider versions by `<packageId>@<version>` (R-TF-023): the index and its pages by `<kind>/<slug>`. */
  providerDocFixtures = new Map<string, { index: TerraformProviderDocIndex; pages: Map<string, TerraformProviderDocPage> }>();
  /** The calls of the provider documentation's operations, `index` or `<kind>/<slug>`. */
  providerDocCalls: string[] = [];
  /** The views of Terraform module versions by `<packageId>@<version>/<kind>/<name>` (R-TF-022). */
  moduleViewFixtures = new Map<string, TerraformModuleView>();
  /** The calls of `moduleView`, `<kind>/<name>`. */
  moduleViewCalls: string[] = [];
  /** What the reader of a Debian data archive kept, by `<packageId>@<version>`; a version without one is `pending` (R-DEB-039). */
  contentsFixtures = new Map<string, PackageVersionContents>();
  contentsCalls: string[] = [];
  /** The scripts of a version's first package file by `<packageId>@<version>`; a version without an entry is `pending` (R-UI-221). */
  scriptFixtures = new Map<string, PackageVersionScripts>();
  /** Each call of `scripts`: `<packageId>@<version>`, with the file asked for. */
  scriptCalls: string[] = [];
  /** Each call of the three documentation operations: `tree`, `tree?q=…`, `entry:<type>/<name>`, `file:<name>`. */
  docCalls: string[] = [];
  /** The refusal the next call of a documentation operation throws once. */
  docFailure: ApiError | null = null;
  /** The repository each documentation call asked for, in call order (`''`: none). */
  docRepositories: string[] = [];

  override list(filters: PackageFilters): PageFetcher<PackageSummary> {
    this.listFilters.push(filters);
    const q = filters.q?.toLowerCase();
    // Each page reads the packages as they are then, as the server does: a list read again in place (R-UI-213) sees a push.
    const read = (): PackageSummary[] => {
      const items = this.packages
        .filter((p) => !filters.format?.length || filters.format.includes(p.format))
        .filter((p) => !filters.repository?.length || p.repositories.some((r) => filters.repository?.includes(r)))
        // The server reads each name by the format's rule (NuGet's ID without case) and compares it with the key.
        .filter((p) => !filters.name || filters.name.some((n) => n === p.name || n === p.key || n.toLowerCase() === p.key))
        .filter((p) => !q || p.similar === true || p.name.toLowerCase().includes(q) || (p.description ?? '').toLowerCase().includes(q))
        .filter((p) => !filters.namePrefix || p.name.startsWith(filters.namePrefix))
        .filter((p) => !filters.namespace || namespaceHolds(p.format, p.name, filters.namespace))
        .filter((p) => !filters.signed || !!p.signature)
        .filter((p) => !filters.keyword || p.keywords.includes(filters.keyword))
        .filter((p) => !filters.createdFrom || p.createdAt >= filters.createdFrom)
        .filter((p) => !filters.createdTo || p.createdAt < filters.createdTo)
        .filter((p) => !filters.deprecated || !!p.deprecation);
      const sort = filters.sort ?? 'name';
      const desc = sort.startsWith('-');
      if (sort.replace('-', '') === 'grade') {
        // The server's grade sort (Q-UI-373): by the grade's rank, a package without a grade last either way, then by the name.
        const key = (p: PackageSummary): number => (p.vulnerabilityGrade ? gradeRank(p.vulnerabilityGrade) : desc ? -1 : Infinity);
        return [...items].sort((a, b) => (desc ? -1 : 1) * (key(a) - key(b) || a.name.localeCompare(b.name)));
      }
      const field = (sort === 'relevance' || sort === '-relevance' ? 'name' : sort.replace('-', '')) as 'name' | 'createdAt' | 'updatedAt';
      return [...items].sort((a, b) => (desc ? -1 : 1) * a[field].localeCompare(b[field]));
    };
    return async (cursor, limit) => {
      if (this.listError) {
        const e = this.listError;
        this.listError = null;
        throw e;
      }
      return pages(read())(cursor, limit);
    };
  }

  /** The answer of `namespace` by `<format>:<name>`; a namespace without one answers no publishing facts. */
  namespaceFixtures = new Map<string, PackageNamespace>();
  /** Each call of `namespace`: `<format>:<name>@<project>`. */
  namespaceCalls: string[] = [];

  override async namespace(format: string, name: string, project?: string): Promise<PackageNamespace> {
    this.namespaceCalls.push(`${format}:${name}@${project ?? ''}`);
    const kind = format === 'npm' ? 'scope' : format === 'oci' ? 'path' : format === 'ansible' ? 'namespace' : null;
    if (!kind) throw notFound();
    return this.namespaceFixtures.get(`${format}:${name}`) ?? { format, name, kind, publishing: null };
  }

  override iconUrl(packageId: string, version: string): string {
    return packageIconUrl(packageId, version);
  }

  override licenseUrl(packageId: string, version: string): string {
    return packageLicenseUrl(packageId, version);
  }

  override async lookup(format: string, name: string): Promise<PackageSummary> {
    // The address names a package by its key where it has one (an Ansible role's role/<id>, R-ANS-056).
    const found = this.packages.find((p) => p.format === format && (p.key ?? p.name) === name) ?? this.packages.find((p) => p.format === format && p.name === name);
    if (!found) throw notFound();
    return found;
  }

  /** The filters of every read of a version list, in order. */
  readonly versionFilters: VersionFilters[] = [];
  /** Every page asked of a version list, in order: its cursor and its limit. */
  readonly versionPages: { readonly cursor: string | null; readonly limit: number }[] = [];
  /**
   * How many entries each next page of a version list answers, in order, as a server whose read budget ended (R-API-010, Q-API-432):
   * a page may be short or empty while its cursor is set. Once they are used up, a page is whole again.
   */
  versionPageSizes: number[] = [];

  override versions(packageId: string, filters: VersionFilters = {}): PageFetcher<PackageVersionSummary> {
    this.versionFilters.push(filters);
    // The server's order (Q-API-431): the versions the format ranks, highest first, then the strings it does not rank (an image's
    // `latest`, `main`, `sha-…`) newest first by their time. A version here is what the fixtures use: digits and dots, a suffix; a
    // Hugging Face commit, which the format ranks by its text (internal/formats/huggingface/view.go SortKey).
    const commit = (v: string): boolean => /^[0-9a-f]{40}$/.test(v);
    const ranked = (v: string): boolean => /^v?\d+(\.\d+)*([-+].*)?$/.test(v) || commit(v);
    const byVersion = (a: PackageVersionSummary, b: PackageVersionSummary): number => {
      if (ranked(a.version) !== ranked(b.version)) return ranked(a.version) ? -1 : 1;
      if (!ranked(a.version)) return b.publishedAt.localeCompare(a.publishedAt) || a.version.localeCompare(b.version);
      if (commit(a.version) && commit(b.version)) return b.version < a.version ? -1 : b.version > a.version ? 1 : 0;
      return b.version.localeCompare(a.version, undefined, { numeric: true });
    };
    const order = (a: PackageVersionSummary, b: PackageVersionSummary): number => {
      switch (filters.sort ?? '-version') {
        case 'publishedAt':
          return a.publishedAt.localeCompare(b.publishedAt);
        case '-publishedAt':
          return b.publishedAt.localeCompare(a.publishedAt);
        case 'version':
          return -byVersion(a, b);
        default:
          return byVersion(a, b);
      }
    };
    const digestOf = (v: FakeVersion): string | undefined => (typeof v.metadata['digest'] === 'string' ? v.metadata['digest'] : undefined);
    const withDigest = filters.include?.includes('digest') || filters.group === 'content';
    // Each page reads the versions as they are then, as the server does: a list read again in place (R-UI-213) sees a push.
    const read = (): PackageVersionSummary[] => {
      const rows = this.versionList
        .filter((v) => v.packageId === packageId)
        .filter((v) => filters.prerelease === undefined || v.prerelease === filters.prerelease)
        .map((v) => {
          const digest = digestOf(v);
          const summary: PackageVersionSummary = {
            version: v.version,
            prerelease: v.prerelease,
            publishedAt: v.publishedAt,
            // The row of the one repository a list is narrowed to, else the version's oldest (Q-STOR-797).
            arrivedBy:
              filters.repository?.length === 1
                ? (v.repositories.find((r) => r.key === filters.repository?.[0])?.arrivedBy ?? v.arrivedBy)
                : v.arrivedBy,
            sizeBytes: v.sizeBytes,
            sizePartial: v.sizePartial,
            repositories: v.repositories.map((r) => r.key),
            downloadCount: v.downloadCount,
            lastDownloadedAt: v.lastDownloadedAt,
            ...(v.signatures ? { signatures: v.signatures } : {}),
            ...(withDigest && digest ? { digest } : {}),
            ...(filters.include?.includes('state') && typeof v.metadata['state'] === 'string' ? { state: v.metadata['state'] } : {}),
            ...(filters.include?.includes('kind') && typeof v.metadata['kind'] === 'string' ? { kind: v.metadata['kind'] } : {}),
            // A Hugging Face commit's refs, date and declared size, from the members of its metadata (formats/huggingface.md R-HF-014).
            ...(filters.include?.includes('refs') && Array.isArray(v.metadata['refs'])
              ? { refs: v.metadata['refs'] as PackageVersionSummary['refs'] }
              : {}),
            ...(filters.include?.includes('refs') && typeof v.metadata['committedAt'] === 'string'
              ? { committedAt: v.metadata['committedAt'] }
              : {}),
            ...(filters.include?.includes('declaredSize') && typeof v.metadata['declaredSizeBytes'] === 'number'
              ? { declaredSizeBytes: v.metadata['declaredSizeBytes'] }
              : {}),
            // A gem's platforms, the member platform of each entry of its metadata's platforms (formats/rubygems.md R-GEMS-024).
            ...(filters.include?.includes('platforms') && Array.isArray(v.metadata['platforms'])
              ? { platforms: (v.metadata['platforms'] as { platform?: unknown }[]).map((p) => String(p.platform ?? '')).filter((p) => p !== '') }
              : {}),
            ...(v.deprecation ? { deprecation: v.deprecation } : {}),
            ...(v.unlisted ? { unlisted: true } : {}),
            ...(v.listMalware ? { malware: v.listMalware } : {}),
          };
          return { digest, summary };
        })
        .sort((a, b) => order(a.summary, b.summary));
      if (filters.group !== 'content') return rows.map((r) => r.summary);
      // The list by content (Q-API-432): an entry per digest at its first version in the order, the others its aliases (at most 100);
      // a version that names no content is an entry of its own.
      const groups = new Map<string, string[]>();
      const entries: { lead: PackageVersionSummary; digest: string | undefined }[] = [];
      for (const { digest, summary } of rows) {
        const group = digest === undefined ? undefined : groups.get(digest);
        if (group) {
          group.push(summary.version);
          continue;
        }
        if (digest !== undefined) groups.set(digest, []);
        entries.push({ lead: summary, digest });
      }
      const q = (filters.q ?? '').trim().toLowerCase();
      return entries.flatMap(({ lead, digest }) => {
        const others = digest === undefined ? [] : groups.get(digest)!;
        // The images one of whose tags holds the text, those tags first (Q-API-51940).
        const holding = others.filter((t) => t.toLowerCase().includes(q));
        if (holding.length === 0 && !lead.version.toLowerCase().includes(q)) return [];
        // One part of the list (Q-UI-115200): the images a name names, or those only commit tags name.
        if (filters.tags !== undefined && [lead.version, ...others].every(isCommitTag) !== (filters.tags === 'commit')) return [];
        const named = q === '' ? others : [...holding, ...others.filter((t) => !holding.includes(t))];
        return [{ ...lead, aliases: named.slice(0, 100), aliasesMore: named.length > 100 }];
      });
    };
    return async (cursor, limit) => {
      this.versionPages.push({ cursor, limit });
      const all = read();
      const start = cursor === null ? 0 : Number.parseInt(cursor, 10);
      const size = this.versionPageSizes.shift();
      const end = start + (size === undefined ? limit : Math.min(size, limit));
      // A short page of a budget that ended keeps a cursor while the list goes on, an empty one too; the server's cursor is the walk's
      // position, which moved by what it read, so even an empty page's cursor is a new one (here: the position and the request).
      return { items: all.slice(start, end), nextCursor: end < all.length ? `${end}.${this.versionPages.length}` : null };
    };
  }

  override async version(packageId: string, v: string): Promise<PackageVersion> {
    const found = this.versionList.find((x) => x.packageId === packageId && x.version === v);
    if (!found) throw notFound();
    const { readme: _readme, ...rest } = found;
    void _readme;
    return rest;
  }

  override async readme(packageId: string, v: string): Promise<PackageReadme | null> {
    this.readmeCalls.push(`${packageId}@${v}`);
    return this.versionList.find((x) => x.packageId === packageId && x.version === v)?.readme ?? null;
  }

  private doc(call: string, packageId: string, v: string, repository: string | undefined): DocsFixture | null {
    this.docCalls.push(call);
    this.docRepositories.push(repository ?? '');
    if (this.docFailure) {
      const e = this.docFailure;
      this.docFailure = null;
      throw e;
    }
    return this.docFixtures.get(`${packageId}@${v}`) ?? null;
  }

  override async providerDocs(packageId: string, v: string): Promise<TerraformProviderDocIndex | null> {
    this.providerDocCalls.push('index');
    return this.providerDocFixtures.get(`${packageId}@${v}`)?.index ?? null;
  }

  override async moduleView(packageId: string, v: string, kind: TerraformModuleViewKind, name: string): Promise<TerraformModuleView> {
    this.moduleViewCalls.push(`${kind}/${name}`);
    const view = this.moduleViewFixtures.get(`${packageId}@${v}/${kind}/${name}`);
    if (!view) throw notFound();
    return view;
  }

  override async providerDocPage(packageId: string, v: string, kind: string, slug: string): Promise<TerraformProviderDocPage> {
    this.providerDocCalls.push(`${kind}/${slug}`);
    const page = this.providerDocFixtures.get(`${packageId}@${v}`)?.pages.get(`${kind}/${slug}`);
    if (!page) throw notFound();
    return page;
  }

  override async docs(packageId: string, v: string, query: DocsQuery = {}): Promise<PackageDocTree | null> {
    const fx = this.doc(query.q ? `tree?q=${query.q}` : 'tree', packageId, v, query.repository);
    return fx ? docTree(fx, query.q) : null;
  }

  override async contents(packageId: string, v: string, query: ContentsQuery = {}): Promise<PackageVersionContents> {
    const asked = [query.q ? `q=${query.q}` : '', query.texts === false ? 'texts=false' : ''].filter((p) => p !== '');
    this.contentsCalls.push(`${packageId}@${v}${asked.length > 0 ? `?${asked.join('&')}` : ''}`);
    const held = this.contentsFixtures.get(`${packageId}@${v}`);
    const fx = held && query.texts === false ? { ...held, changelog: undefined, copyright: undefined } : held;
    if (!fx) return { state: 'pending', repository: 'web/deb-local', architecture: 'amd64', architectures: ['amd64'] };
    if (!fx.files) return fx;
    const q = (query.q ?? '').toLowerCase();
    const matching = fx.files.items.filter((f) => q === '' || f.path.toLowerCase().includes(q));
    const offset = query.offset ?? 0;
    const items = matching.slice(offset, offset + (query.limit ?? 200));
    return { ...fx, files: { ...fx.files, matched: q === '' ? fx.files.kept : matching.length, offset, items } };
  }

  override async scripts(packageId: string, v: string, query: ScriptsQuery = {}): Promise<PackageVersionScripts> {
    this.scriptCalls.push(`${packageId}@${v}${query.file ? ` ${query.file}` : ''}`);
    const file = { path: 'pool/main/h/hello/hello.deb', label: 'amd64' };
    return this.scriptFixtures.get(`${packageId}@${v}`) ?? { repository: 'web/deb-local', file: file.path, files: [file], state: 'pending', items: [] };
  }

  override async setDeprecation(repository: string, name: string, input: PackageDeprecationInput): Promise<PackageDeprecation> {
    this.deprecationCalls.push(`set ${repository} ${name}@${input.version ?? ''}`);
    this.throwDeprecationFailure();
    const pkg = this.packages.find((p) => p.name === name);
    const scope = pkg?.format === 'ansible' ? 'package' : 'version';
    const held: PackageDeprecation = {
      scope,
      ...(input.message ? { message: input.message } : {}),
      ...(input.reasons?.length ? { reasons: [...input.reasons] } : {}),
      ...(input.alternatePackage ? { alternatePackage: { name: input.alternatePackage.name, range: input.alternatePackage.range ?? '*' } } : {}),
    };
    this.markDeprecation(name, scope === 'package' ? undefined : input.version, held);
    return held;
  }

  override async clearDeprecation(repository: string, name: string, v?: string): Promise<void> {
    this.deprecationCalls.push(`clear ${repository} ${name}@${v ?? ''}`);
    this.throwDeprecationFailure();
    this.markDeprecation(name, v, undefined);
  }

  /** The packages that depend on a package, by its id (R-API-086); a package without an entry has none, for a reader of everything. */
  dependentsFixtures = new Map<string, PackageDependents>();
  /** Each call of `dependents`: `<packageId>@<version>@<project>`. */
  dependentsCalls: string[] = [];
  /** The refusal the next call of `dependents` throws once. */
  dependentsFailure: ApiError | null = null;

  /** The images a chart names with those held here, by its package's id (R-HELM-022); a package without an entry names none. */
  imagesFixtures = new Map<string, PackageVersionImages>();
  /** Each call of `images`: `<packageId>@<version>`. */
  imagesCalls: string[] = [];
  /** The refusal the next call of `images` throws once. */
  imagesFailure: ApiError | null = null;
  override async images(packageId: string, version: string): Promise<PackageVersionImages> {
    this.imagesCalls.push(`${packageId}@${version}`);
    if (this.imagesFailure) {
      const e = this.imagesFailure;
      this.imagesFailure = null;
      throw e;
    }
    return this.imagesFixtures.get(packageId) ?? { items: [] };
  }

  /** The files of a layer by its digest, whole: the fake cuts the pages (R-OCI-041); a layer without an entry is not stored (404). */
  layerFilesFixtures = new Map<string, PackageVersionLayerFiles>();
  /** Each call of `layerFiles`: `<packageId>@<version> <digest> <limit> <cursor>`. */
  layerFilesCalls: string[] = [];
  /** The refusal the next call of `layerFiles` throws once. */
  layerFilesFailure: ApiError | null = null;
  override async layerFiles(packageId: string, version: string, layer: string, query: LayerFilesQuery = {}): Promise<PackageVersionLayerFiles> {
    this.layerFilesCalls.push(`${packageId}@${version} ${layer} ${query.limit ?? ''} ${query.cursor ?? ''}`.trim());
    if (this.layerFilesFailure) {
      const e = this.layerFilesFailure;
      this.layerFilesFailure = null;
      throw e;
    }
    const fx = this.layerFilesFixtures.get(layer);
    if (!fx) throw new ApiError(404, null, null);
    const from = Number(query.cursor ?? 0);
    const to = from + (query.limit ?? 50);
    return { ...fx, items: fx.items.slice(from, to), nextCursor: to < fx.items.length ? String(to) : null };
  }

  /** The decisions of `deliveryDecision`, by `<repository> <name>`; none answers null. */
  readonly deliveryDecisions = new Map<string, PackageDeliveryDecision>();
  override async deliveryDecision(repository: string, name: string): Promise<PackageDeliveryDecision | null> {
    return this.deliveryDecisions.get(`${repository} ${name}`) ?? null;
  }

  override async dependents(packageId: string, version: string, project?: string): Promise<PackageDependents> {
    this.dependentsCalls.push(`${packageId}@${version}@${project ?? ''}`);
    if (this.dependentsFailure) {
      const e = this.dependentsFailure;
      this.dependentsFailure = null;
      throw e;
    }
    return this.dependentsFixtures.get(packageId) ?? { items: [], total: 0, whole: true };
  }

  override async setYank(repository: string, name: string, input: PackageYankInput): Promise<PackageYank> {
    this.yankCalls.push(`set ${repository} ${name}@${input.version} ${input.reason ?? ''}`.trimEnd());
    this.throwYankFailure();
    const held: PackageYank = { reason: input.reason ?? '' };
    this.versionList = this.versionList.map((x) => (x.name === name && x.version === input.version ? { ...x, yanked: held } : x));
    return held;
  }

  override async clearYank(repository: string, name: string, v: string): Promise<void> {
    this.yankCalls.push(`clear ${repository} ${name}@${v}`);
    this.throwYankFailure();
    this.versionList = this.versionList.map((x) => (x.name === name && x.version === v ? { ...x, yanked: undefined } : x));
  }

  private throwYankFailure(): void {
    if (this.yankFailure) {
      const e = this.yankFailure;
      this.yankFailure = null;
      throw e;
    }
  }

  private throwDeprecationFailure(): void {
    if (this.deprecationFailure) {
      const e = this.deprecationFailure;
      this.deprecationFailure = null;
      throw e;
    }
  }

  /** Sets the deprecation of a version, or of every version of the package, and the package row's mark of its latest version. */
  private markDeprecation(name: string, v: string | undefined, d: PackageDeprecation | undefined): void {
    this.versionList = this.versionList.map((x) => (x.name === name && (v === undefined || x.version === v) ? { ...x, deprecation: d } : x));
    this.packages = this.packages.map((p) => {
      if (p.name !== name) return p;
      const latest = this.versionList.find((x) => x.name === name && x.version === p.latestVersion);
      return { ...p, deprecation: latest?.deprecation };
    });
  }

  override async docEntry(packageId: string, v: string, type: string, name: string, repository?: string): Promise<PackageDocEntry> {
    const fx = this.doc(`entry:${type}/${name}`, packageId, v, repository);
    const found = fx?.entries.find((e) => e.type === type && e.name === name);
    if (!found) throw notFound();
    return found;
  }

  override async docFile(packageId: string, v: string, file: string, repository?: string): Promise<PackageDocFile> {
    const fx = this.doc(`file:${file}`, packageId, v, repository);
    const found = fx ? docFile(fx, file) : null;
    if (!found) throw notFound();
    return found;
  }
}

/** The examples each template declares (`Examples`, `PackageExample` of the Go templates, ADR-208), by snippet id. */
const SNIPPET_EXAMPLES: Readonly<Record<string, readonly string[]>> = {
  'docker.install': ['myapp:1.0'],
  'podman.install': ['myapp:1.0'],
  'docker.publish': ['myapp:1.0'],
  'docker.publish.buildx': ['myapp:1.0'],
  'podman.publish': ['myapp:1.0'],
  'dotnet.publish.shell': ['bin/Release/Acme.Widgets.1.2.3.nupkg'],
  'dotnet.publish.powershell': ['bin/Release/Acme.Widgets.1.2.3.nupkg'],
  'nuget.publish.cmd': ['Acme.Widgets.1.2.3.nupkg'],
  'nuget.publish.powershell': ['Acme.Widgets.1.2.3.nupkg'],
  'ansible-galaxy.publish.collection': ['./acme-tools-1.0.0.tar.gz'],
  ...Object.fromEntries(
    ['curl', 'wget', 'powershell'].flatMap((c) => [
      [`${c}.install`, ['<name>', '<path>']],
      [`${c}.install.checksum`, ['<sha256>', '<name>']],
      [`${c}.publish`, ['<file>', '<path>']],
    ]),
  ),
};

/** The languages of the templates that are no POSIX shell (Q-UI-801), by snippet id. */
const SNIPPET_LANGUAGES: Readonly<Record<string, ClientSnippet['language']>> = {
  'dotnet.configure.powershell': 'powershell',
  'dotnet.publish.powershell': 'powershell',
  'powershell.configure.headers': 'powershell',
  'powershell.install': 'powershell',
  'powershell.install.checksum': 'powershell',
  'powershell.publish': 'powershell',
  'nuget.configure.cmd': 'cmd',
  'nuget.configure.powershell': 'powershell',
  'nuget.install': 'cmd',
  'nuget.publish.cmd': 'cmd',
  'nuget.publish.powershell': 'powershell',
  'ansible-galaxy.configure.token-env-powershell': 'powershell',
  'ansible-galaxy.configure.token-env-cmd': 'cmd',
};

/**
 * The marks of a snippet as `snippetMarks` of internal/api/v1/setup_snippets.go names them (R-API-030): the token reference the
 * credential mode wrote, the placeholders of the core, the template's examples; each once, in the order it first stands.
 */
export function marksOf(id: string, content: string): ClientSnippet['marks'] {
  const candidates: ClientSnippet['marks'] = [
    ...['${QUADER_TOKEN}', '%QUADER_TOKEN%', '$env:QUADER_TOKEN', '{{token}}'].map((text) => ({ text, kind: 'token' as const })),
    ...['<package>', '<version>', '<project>', '<repository>', ...(SNIPPET_EXAMPLES[id] ?? [])].map((text) => ({ text, kind: 'value' as const })),
  ];
  return candidates
    .filter((m, i) => content.includes(m.text) && candidates.findIndex((o) => o.text === m.text) === i)
    .sort((a, b) => content.indexOf(a.text) - content.indexOf(b.text));
}

/** The snippets of the fakes that are a part of the file they name (`FileIs` of the server's templates); every other file is whole. */
const PARTS_OF_A_FILE: readonly string[] = [
  'yarn.publish',
  'dart.publish.pubspec',
  'dotnet.configure.paket',
  'visual-studio.install.cpm',
  'ovsx.publish.github-actions',
  'ovsx.publish.gitlab-ci',
];

/** Every snippet of a fake answer gets the language, the marks and the word on its file the server sends, and the answer its caller's name. */
export function finishSetup(answer: RawSetup, visitor = false): ClientSetup {
  return {
    ...answer,
    username: visitor ? null : 'alice',
    host: null,
    snippets: answer.snippets.map((sn) => ({ ...sn, language: SNIPPET_LANGUAGES[sn.id] ?? sn.language, partOfFile: PARTS_OF_A_FILE.includes(sn.id), marks: marksOf(sn.id, sn.content) })),
  };
}

/** A snippet and an answer as the builders below write them; `finishSetup` adds what the server derives. */
type RawSnippet = Omit<ClientSnippet, 'marks' | 'partOfFile'>;
type RawSetup = Omit<ClientSetup, 'snippets' | 'host' | 'username'> & { snippets: RawSnippet[] };

/**
 * A setup or a guide as a page's endpoint without the clients' surface answers it (R-EP-005): the addresses on the host named, or no
 * address, no target and no snippet where none is; without the publish snippets where no host takes a publish.
 */
export function onHost<T extends Pick<ClientSetup, 'host' | 'registryUrl' | 'publishTarget' | 'snippets'>>(answer: T, host: ClientSetup['host']): T {
  if (host === null) return answer;
  const name = host.name;
  if (name === null) return { ...answer, host, registryUrl: '', publishTarget: null, snippets: [] };
  const there = (text: string): string => text.replaceAll(new URL(BASE).host, name);
  return {
    ...answer,
    host,
    registryUrl: there(answer.registryUrl),
    snippets: answer.snippets.filter((s) => !host.publishLeftOut || s.tab !== 'publish').map((s) => ({ ...s, content: there(s.content) })),
  };
}

/** Single-quotes a value for a shell unless it is plain (R-API-030). */
export function shellQuote(value: string): string {
  return /^[A-Za-z0-9@/._+:=-]+$/.test(value) ? value : `'${value.replace(/'/g, `'\\''`)}'`;
}

@Injectable()
export class FakeClientSetupReads extends ClientSetupReads {
  calls: { repository: string; query: ClientSetupQuery }[] = [];
  failure: ApiError | null = null;
  /** The virtual repository without a deployment target has no publish snippets. */
  noTarget = new Set<string>(['web/npm-readonly']);
  /** Repositories the caller may read but not publish to. */
  readOnly = new Set<string>(['web/npm-remote']);
  ttl = 2_592_000;
  /**
   * The base URL each Bastion registration reported and the installation lists (R-BAS-007); `null` is a
   * registration whose address is not listed (409), a name that is not here is no registration (404).
   */
  bastionBases: Record<string, string | null> = { partners: 'https://packages.example.com', unlisted: null };
  /**
   * The URI of the installation's current signing identity; set, every answer but a Bastion's carries the tab verify with the cosign
   * command of signatures.md R-SIG-052 (R-SIG-055, Q-SIG-71). `null`: no identity is current, and the tab is not answered.
   */
  signingIdentity: string | null = null;
  /** The host the answers name in place of the page's own, but a Bastion's (R-EP-005). */
  host: ClientSetup['host'] = null;
  /** The caller is not signed in, whatever credentials the snippets hold. */
  visitor = false;

  override async get(repository: string, query: ClientSetupQuery): Promise<ClientSetup> {
    this.calls.push({ repository, query });
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
    const raw = this.answer(repository, query);
    if (this.signingIdentity !== null && !query.bastion) {
      // npm's client checks the registry signatures with its own command first (Q-SIG-163).
      if (query.client === 'npm') raw.snippets.push({ id: 'npm.verify.signatures', tab: 'verify', fileName: null, language: 'shell', content: 'npm audit signatures\n' });
      raw.snippets.push(verifySnippet(repository, query, this.signingIdentity));
    }
    return onHost(finishSetup(raw, this.visitor), query.bastion ? null : this.host);
  }

  /**
   * The base URL the snippets are rendered on: this installation's, or the Bastion's (R-BAS-007) at the deployment `address` names
   * (R-BAS-135), which the fake takes as given.
   */
  private baseOf(query: ClientSetupQuery): string {
    if (!query.bastion) return BASE;
    const reported = this.bastionBases[query.bastion];
    if (reported === undefined) throw notFound();
    if (reported === null) throw new ApiError(409, { code: 'bastion_base_url_unknown' }, null);
    return (query.address ?? reported).replace(/(?<!\/)\/+$/, '');
  }

  private answer(repository: string, query: ClientSetupQuery): RawSetup {
    if (repository === refOf(GENERIC_REPOSITORY)) {
      return curlSetup(repository, query, !this.readOnly.has(repository), this.ttl);
    }
    const nuget = NUGET_REPOSITORIES.find((r) => refOf(r) === repository);
    if (nuget) {
      const mayPublish = !this.readOnly.has(repository) && nuget.class !== 'remote' && !this.noTarget.has(repository);
      return nugetSetup(nuget, query, mayPublish, this.ttl);
    }
    const oci = OCI_REPOSITORIES.find((r) => refOf(r) === repository);
    if (oci) {
      const mayPublish = !query.bastion && !this.readOnly.has(repository) && !this.noTarget.has(repository);
      return ociSetup(oci, query, mayPublish, this.ttl, this.baseOf(query));
    }
    const ansible = ANSIBLE_REPOSITORIES.find((r) => refOf(r) === repository);
    if (ansible) {
      const mayPublish = !this.readOnly.has(repository) && !this.noTarget.has(repository);
      return ansibleSetup(ansible, query, mayPublish, this.ttl);
    }
    if (query.client === 'cargo') return cargoSetup(repository, query, this.ttl, this.baseOf(query));
    if (query.client === 'dart') return dartSetup(repository, query, this.ttl, this.baseOf(query));
    if (query.client === 'gem') return gemSetup(repository, query, this.ttl, this.baseOf(query));
    if (query.client === 'mix') return mixSetup(repository, query, this.ttl, this.baseOf(query));
    if (query.client === 'vscodium' || query.client === 'ovsx') return vsxSetup(repository, query, this.ttl, this.baseOf(query), this.noTarget.has(repository));
    const repo = NPM_REPOSITORIES.find((r) => refOf(r) === repository);
    if (!repo) throw notFound();
    const credentials = query.credentials ?? 'placeholder';
    const base = this.baseOf(query);
    const registryUrl = `${base}/api/npm/${repository}/`;
    const endpointPath = registryUrl.replace(/^https?:/, '');
    const target =
      query.bastion || this.readOnly.has(repository) || this.noTarget.has(repository)
        ? null
        : repo.class === 'virtual'
          ? 'web/npm-local'
          : repository;
    const token = credentials === 'placeholder' ? '{{token}}' : credentials === 'env' ? '${QUADER_TOKEN}' : null;
    const auth = (line: string): string => (token === null ? '' : line.replace('TOKEN', token));
    const snippets: RawSnippet[] = [];
    const yarnBerry = query.client === 'yarn';
    const client = query.client;
    if (!['npm', 'pnpm', 'yarn', 'yarn-classic'].includes(client)) {
      throw new ApiError(400, { code: 'malformed_request', detail: 'unknown client' }, null);
    }
    if (yarnBerry) {
      snippets.push({
        id: 'yarn.configure.yarnrc',
        tab: 'configure',
        fileName: '.yarnrc.yml',
        language: 'yaml',
        content:
          `npmRegistryServer: "${registryUrl}"\n` +
          (token === null ? '' : `npmAlwaysAuth: true\nnpmAuthToken: "${token}"\n`),
      });
    } else {
      snippets.push({
        id: `${client}.configure.npmrc`,
        tab: 'configure',
        fileName: '.npmrc',
        language: 'ini',
        content:
          `registry=${registryUrl}\n` +
          auth(`${endpointPath}:_authToken=TOKEN\n`) +
          (query.bastion && client === 'npm' ? 'replace-registry-host=always\n' : ''),
      });
      if (query.scope) {
        snippets.push({
          id: `${client}.configure.npmrc-scoped`,
          tab: 'configure',
          fileName: '.npmrc',
          language: 'ini',
          content: `${query.scope}:registry=${registryUrl}\n` + auth(`${endpointPath}:_authToken=TOKEN\n`),
        });
      }
    }
    if (client === 'npm') {
      snippets.push({
        id: 'npm.configure.cli',
        tab: 'configure',
        fileName: null,
        language: 'shell',
        content: `npm config set registry=${registryUrl}\n` + auth(`npm config set "${endpointPath}:_authToken=TOKEN"\n`),
      });
    }
    const verb = client === 'npm' ? 'npm install' : client === 'pnpm' ? 'pnpm add' : 'yarn add';
    const spec = query.package
      ? shellQuote(query.version ? `${query.package}@${query.version}` : query.package)
      : '<package>';
    snippets.push({ id: `${client}.install`, tab: 'install', fileName: null, language: 'shell', content: `${verb} ${spec}` });
    if (target !== null) {
      // As the server renders them (npm format templates, R-API-030, Q-API-180): the registry of the
      // repository the caller chose, a virtual one forwards the publish to its deployment target.
      const publish: Record<string, [string, ClientSnippet['language'], string | null]> = {
        npm: [`npm publish --registry ${registryUrl}\n`, 'shell', null],
        pnpm: [`pnpm publish --registry ${registryUrl}\n`, 'shell', null],
        'yarn-classic': [`yarn publish --registry ${registryUrl}\n`, 'shell', null],
        yarn: [`npmPublishRegistry: "${registryUrl}"\n`, 'yaml', '.yarnrc.yml'],
      };
      const [content, language, fileName] = publish[client] ?? ['', 'text', null];
      snippets.push({ id: `${client}.publish`, tab: 'publish', fileName, language, content });
    }
    return {
      repository,
      format: 'npm',
      client,
      credentials,
      registryUrl,
      endpointPath,
      publishTarget: target,
      tokenTtlSeconds: this.ttl,
      snippets,
    };
  }
}

/**
 * Cargo's publish line as the server renders it (internal/formats/cargo/setup.go, formats/cargo.md R-CARGO-022): the registry named by the
 * repository key, each character but a letter, a digit, `-` and `_` written `-`; the rest of Cargo's snippets no test of the web reads.
 */
function cargoSetup(repository: string, query: ClientSetupQuery, ttl: number, base: string): RawSetup {
  const registryUrl = `${base}/api/cargo/${repository}/`;
  const name = (repository.split('/')[1] ?? '').replace(/[^A-Za-z0-9_-]/g, '-');
  return {
    repository,
    format: 'cargo',
    client: 'cargo',
    credentials: query.credentials ?? 'placeholder',
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: repository,
    tokenTtlSeconds: ttl,
    snippets: [{ id: 'cargo.publish', tab: 'publish', fileName: null, language: 'shell', content: `cargo publish --registry ${name}\n` }],
  };
}

/**
 * dart pub's publish as the server renders it (internal/formats/pub/setup.go, formats/pub.md R-PUB-025): the pubspec's line and the
 * command; the rest of dart's snippets no test of the web reads.
 */
function dartSetup(repository: string, query: ClientSetupQuery, ttl: number, base: string): RawSetup {
  const registryUrl = `${base}/api/pub/${repository}`;
  return {
    repository,
    format: 'pub',
    client: 'dart',
    credentials: query.credentials ?? 'placeholder',
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: repository,
    tokenTtlSeconds: ttl,
    snippets: [
      { id: 'dart.publish.pubspec', tab: 'publish', fileName: 'pubspec.yaml', language: 'yaml', content: `publish_to: ${registryUrl}\n` },
      { id: 'dart.publish', tab: 'publish', fileName: null, language: 'shell', content: 'dart pub publish\n' },
    ],
  };
}

/**
 * gem's push as the server renders it (internal/formats/rubygems/setup.go, formats/rubygems.md R-GEMS-023): the key on a line of its own,
 * which the page's mode without a credential drops, and the push to the repository's address; the rest of gem's snippets no test of the
 * web reads.
 */
function gemSetup(repository: string, query: ClientSetupQuery, ttl: number, base: string): RawSetup {
  const registryUrl = `${base}/api/rubygems/${repository}/`;
  const credentials = query.credentials ?? 'placeholder';
  const key = credentials === 'none' ? '' : `export GEM_HOST_API_KEY="${credentials === 'env' ? '${QUADER_TOKEN}' : '{{token}}'}"\n`;
  return {
    repository,
    format: 'rubygems',
    client: 'gem',
    credentials,
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: repository,
    tokenTtlSeconds: ttl,
    snippets: [
      { id: 'gem.publish', tab: 'publish', fileName: null, language: 'shell', content: `${key}gem push acme-billing-2.4.0.gem --host ${registryUrl.replace(/\/$/, '')}\n` },
    ],
  };
}

/**
 * Mix's publish as the server renders it (internal/formats/hex/setup.go, formats/hex.md R-HEX-022): the key exported on a line of its own,
 * which the page's mode without a credential drops, and `mix hex.publish` with the repository's API; the rest of Mix's snippets no test of
 * the web reads.
 */
function mixSetup(repository: string, query: ClientSetupQuery, ttl: number, base: string): RawSetup {
  const registryUrl = `${base}/api/hex/${repository}/`;
  const credentials = query.credentials ?? 'placeholder';
  const key = credentials === 'none' ? '' : `export HEX_API_KEY="${credentials === 'env' ? '${QUADER_TOKEN}' : '{{token}}'}"\n`;
  return {
    repository,
    format: 'hex',
    client: 'mix',
    credentials,
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: repository,
    tokenTtlSeconds: ttl,
    snippets: [{ id: 'mix.publish', tab: 'publish', fileName: null, language: 'shell', content: `${key}HEX_API_URL=${registryUrl}api mix hex.publish\n` }],
  };
}

/**
 * VSCodium's and ovsx's setup as the server renders it (internal/formats/vsx/setup.go, formats/vsx.md R-VSX-034), cut to one line of each
 * step: ovsx's publish with the token in `OVSX_PAT`, for the repository or for the local one a virtual repository stores in.
 */
function vsxSetup(repository: string, query: ClientSetupQuery, ttl: number, base: string, noTarget: boolean): RawSetup {
  const registryUrl = `${base}/api/vsx/${repository}/`;
  const url = registryUrl.replace(/\/$/, '');
  const credentials = query.credentials ?? 'placeholder';
  const pat = credentials === 'none' ? '' : `export OVSX_PAT="${credentials === 'env' ? '${QUADER_TOKEN}' : '{{token}}'}"\n`;
  const shell = (id: string, tab: ClientSnippet['tab'], content: string) => ({ id, tab, fileName: null, language: 'shell' as const, content });
  return {
    repository,
    format: 'vsx',
    client: query.client ?? 'vscodium',
    credentials,
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: noTarget ? null : repository.replace(/-all$/, '-own'),
    tokenTtlSeconds: ttl,
    snippets:
      query.client === 'ovsx'
        ? [
            shell('ovsx.configure.env', 'configure', `export OVSX_REGISTRY_URL=${url}\n`),
            shell('ovsx.install', 'install', `ovsx get acme.hello --registryUrl ${url}\n`),
            ...(noTarget
              ? []
              : [
                  shell('ovsx.publish', 'publish', `${pat}npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl ${url}\n`),
                  // The publish of a pipeline by trusted publishing (internal/formats/vsx/setup.go, formats/vsx.md Q-VSX-108).
                  {
                    id: 'ovsx.publish.github-actions',
                    tab: 'publish' as const,
                    fileName: '.github/workflows/publish.yml',
                    language: 'yaml' as const,
                    content:
                      'jobs:\n  publish:\n    runs-on: ubuntu-latest\n    permissions:\n      contents: read\n      id-token: write\n    steps:\n' +
                      `      - uses: actions/checkout@v7\n      - run: npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl ${url} --trusted-publishing\n` +
                      '        env:\n          OVSX_OIDC_AUDIENCE: https://quader.example.net\n',
                  },
                  {
                    id: 'ovsx.publish.gitlab-ci',
                    tab: 'publish' as const,
                    fileName: '.gitlab-ci.yml',
                    language: 'yaml' as const,
                    content:
                      'publish-extension:\n  image: node:24-bookworm\n  id_tokens:\n    OVSX_ID_TOKEN:\n      aud: https://quader.example.net\n  script:\n' +
                      `    - npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl ${url} --trusted-publishing\n` +
                      '  rules:\n    - if: $CI_COMMIT_TAG && $CI_COMMIT_REF_PROTECTED == "true"\n',
                  },
                ]),
          ]
        : [
            shell('vscodium.configure.env', 'configure', `export VSCODE_GALLERY_SERVICE_URL=${url}/vscode/gallery\n`),
            shell('vscodium.install', 'install', 'codium --install-extension acme.hello\n'),
          ],
  };
}

/**
 * The snippets of PowerShell and Chocolatey as the server renders them (internal/formats/nuget/setup.go, formats/nuget.md R-NUGET-048):
 * both read the v2 feed `<registry>v2`, and the version follows the package. The fakes' NuGet repositories ask for a credential, so
 * PSResourceGet's reads name the `$cred` of its configure snippet in every credential mode and PowerShellGet has no form (Q-NUGET-250);
 * an install form follows the kind the page asks for.
 */
function v2Setup(
  query: ClientSetupQuery,
  add: (id: string, tab: ClientSnippet['tab'], language: ClientSnippet['language'], content: string) => void,
  o: { registryUrl: string; target: string | null; ps: string | null; pkg: string; withVersion: string | null },
): void {
  const feed = `${o.registryUrl}v2`;
  const opt = (flag: string): string => (o.withVersion ? ` ${flag} ${o.withVersion}` : '');
  const kind = query.kind ?? '';
  if (query.client === 'chocolatey') {
    add('chocolatey.configure', 'configure', 'powershell', `choco source add --name quader --source ${feed}` + (o.ps ? ` \`\n  --user quader --password "${o.ps}"` : '') + '\n');
    add(kind === 'chocolatey' ? 'chocolatey.install.package' : 'chocolatey.install', 'install', 'powershell', `choco install ${o.pkg}${opt('--version')} --source quader -y\n`);
    if (o.target !== null && o.ps) add('chocolatey.publish', 'publish', 'powershell', `choco push acme-tool.1.2.3.nupkg --source ${feed} --api-key "${o.ps}"\n`);
    return;
  }
  add(
    'powershell.configure.psresource',
    'configure',
    'powershell',
    `Register-PSResourceRepository -Name quader -Uri ${feed} -Trusted\n` +
      (o.ps ? `$cred = [pscredential]::new('quader', (ConvertTo-SecureString "${o.ps}" -AsPlainText -Force))\n` : ''),
  );
  const prefix = kind === 'powershell-module' ? 'module-' : kind === 'powershell-script' ? 'script-' : '';
  add(`powershell.install.${prefix}psresource`, 'install', 'powershell', `Install-PSResource -Name ${o.pkg}${opt('-Version')} -Repository quader -Credential $cred\n`);
  if (o.target !== null && o.ps) {
    add('powershell.publish.psresource', 'publish', 'powershell', `Publish-PSResource -Path ./Acme.Tools -Repository quader -ApiKey "${o.ps}"\n`);
  }
}

/**
 * The NuGet snippets as the server renders them (internal/formats/nuget/setup.go, Q-NUGET-49): the
 * registry URL ends in a slash and the source is its `v3/index.json`; the ids are
 * `<client>.<section>[.<name>]`; the token is one spelling per shell (`${QUADER_TOKEN}`,
 * `%QUADER_TOKEN%`, `$env:QUADER_TOKEN`), replaced by the placeholder or by the variable of the
 * credential mode; with `none` the lines that hold a token go. The user name is the fixed `quader`.
 * A virtual repository publishes through itself, so the push names the repository the caller chose.
 */
function nugetSetup(repo: Repository, query: ClientSetupQuery, mayPublish: boolean, ttl: number): RawSetup {
  const clients = ['dotnet', 'nuget', 'visual-studio', 'powershell', 'chocolatey'];
  if (!clients.includes(query.client)) {
    throw new ApiError(400, { code: 'malformed_request', detail: 'unknown client' }, null);
  }
  const credentials = query.credentials ?? 'placeholder';
  const registryUrl = `${BASE}/api/nuget/${refOf(repo)}/`;
  const source = `${registryUrl}v3/index.json`;
  const target = mayPublish ? (repo.class === 'virtual' ? 'web/nuget-local' : refOf(repo)) : null;
  const refs = {
    sh: credentials === 'placeholder' ? '{{token}}' : credentials === 'env' ? '${QUADER_TOKEN}' : null,
    cmd: credentials === 'placeholder' ? '{{token}}' : credentials === 'env' ? '%QUADER_TOKEN%' : null,
    ps: credentials === 'placeholder' ? '{{token}}' : credentials === 'env' ? '$env:QUADER_TOKEN' : null,
  };
  const auth = credentials !== 'none';
  const pkg = query.package ?? '<package>';
  const withVersion = query.package && query.version ? query.version : null;
  const snippets: RawSnippet[] = [];
  const add = (id: string, tab: ClientSnippet['tab'], language: ClientSnippet['language'], content: string, fileName: string | null = null): void => {
    snippets.push({ id, tab, fileName, language, content });
  };
  if (query.client === 'powershell' || query.client === 'chocolatey') {
    v2Setup(query, add, { registryUrl, target, ps: refs.ps, pkg, withVersion });
    return {
      repository: refOf(repo),
      format: 'nuget',
      client: query.client,
      credentials,
      registryUrl,
      endpointPath: `${registryUrl}v2`.replace(/^https?:/, ''),
      publishTarget: target,
      tokenTtlSeconds: ttl,
      snippets,
    };
  }

  const config =
    '<?xml version="1.0" encoding="utf-8"?>\n<configuration>\n  <packageSources>\n    <clear />\n' +
    `    <add key="quader" value="${source}" protocolVersion="3" />\n  </packageSources>\n` +
    (auth
      ? '  <packageSourceCredentials>\n    <quader>\n      <add key="Username" value="quader" />\n' +
        `      <add key="ClearTextPassword" value="${refs.cmd}" />\n    </quader>\n  </packageSourceCredentials>\n`
      : '') +
    '</configuration>\n';

  if (query.client === 'dotnet') {
    add(
      'dotnet.configure.shell',
      'configure',
      'shell',
      `dotnet nuget add source ${source} --name quader` + (auth ? ` \\\n  --username quader --password "${refs.sh}" --store-password-in-clear-text` : '') + '\n',
    );
    add(
      'dotnet.configure.powershell',
      'configure',
      'shell',
      `dotnet nuget add source ${source} --name quader` + (auth ? ` \`\n  --username quader --password "${refs.ps}" --store-password-in-clear-text` : '') + '\n',
    );
  }
  if (query.client === 'nuget') {
    add('nuget.configure.cmd', 'configure', 'shell', `nuget sources add -Name quader -Source ${source}` + (auth ? ` ^\n  -Username quader -Password ${refs.cmd}` : '') + '\n');
    add(
      'nuget.configure.powershell',
      'configure',
      'shell',
      `nuget sources add -Name quader -Source ${source}` + (auth ? ` \`\n  -Username quader -Password "${refs.ps}"` : '') + '\n',
    );
  }
  add(`${query.client}.configure.nugetconfig`, 'configure', 'xml', config, 'nuget.config');
  if (query.client === 'dotnet') {
    add('dotnet.configure.paket', 'configure', 'text', `source ${source}` + (auth ? ` username: "quader" password: "${refs.cmd}"` : '') + '\n', 'paket.dependencies');
  }

  // The install forms by the kind of the package, as the server answers them (formats/nuget.md R-NUGET-037).
  const v = withVersion || '<version>';
  const opt = (flag: string): string => (withVersion ? ` ${flag} ${withVersion}` : '');
  const kind = query.kind ?? '';
  if (query.client === 'dotnet') {
    if (kind === 'dotnet-tool') {
      add('dotnet.install.tool-global', 'install', 'shell', `dotnet tool install --global ${pkg}${opt('--version')}\n`);
      add('dotnet.install.tool-local', 'install', 'shell', `dotnet tool install --local ${pkg}${opt('--version')}\n`);
      add('dotnet.install.cake-dotnet-tool', 'install', 'text', `#tool dotnet:?package=${pkg}&version=${v}\n`);
      add('dotnet.install.nuke', 'install', 'shell', `nuke :add-package ${pkg}${opt('--version')}\n`);
    } else if (kind === 'template') {
      add('dotnet.install.template', 'install', 'shell', `dotnet new install ${pkg}${withVersion ? `@${withVersion}` : ''}\n`);
    } else if (kind === 'msbuild-sdk') {
      add('dotnet.install.sdk-file-based-app', 'install', 'text', `#:sdk ${pkg}@${v}\n`);
    } else {
      add('dotnet.install', 'install', 'shell', `dotnet add package ${pkg}${opt('--version')}\n`);
      add('dotnet.install.paket', 'install', 'shell', `paket add ${pkg}${opt('--version')}\n`);
      add('dotnet.install.script', 'install', 'text', `#r "nuget: ${pkg}, ${v}"\n`);
      add('dotnet.install.file-based-app', 'install', 'text', `#:package ${pkg}@${v}\n`);
      add('dotnet.install.cake-addin', 'install', 'text', `#addin nuget:?package=${pkg}&version=${v}\n`);
      add('dotnet.install.cake-tool', 'install', 'text', `#tool nuget:?package=${pkg}&version=${v}\n`);
    }
  } else if (query.client === 'nuget') {
    if (kind === '') {
      add('nuget.install', 'install', 'shell', `nuget install ${pkg} -Source quader -OutputDirectory packages${opt('-Version')}\n`);
    }
  } else if (kind === 'msbuild-sdk') {
    add('visual-studio.install.sdk', 'install', 'xml', `<Sdk Name="${pkg}" Version="${v}" />\n`);
  } else if (kind === '') {
    add('visual-studio.install.packagereference', 'install', 'xml', `<PackageReference Include="${pkg}"${withVersion ? ` Version="${withVersion}"` : ''} />\n`);
    add('visual-studio.install.pmc', 'install', 'powershell', `NuGet\\Install-Package ${pkg}${opt('-Version')}\n`);
    add(
      'visual-studio.install.cpm',
      'install',
      'xml',
      `<PackageVersion Include="${pkg}" Version="${v}" />\n<!-- In the project file: <PackageReference Include="${pkg}" /> -->\n`,
      'Directory.Packages.props',
    );
  }

  if (target !== null && query.client !== 'visual-studio') {
    const feed = source;
    const key = (r: string | null, quote: boolean): string => (r === null ? '' : quote ? ` --api-key "${r}"` : '');
    if (query.client === 'dotnet') {
      const push = `dotnet nuget push bin/Release/Acme.Widgets.1.2.3.nupkg --source ${feed}`;
      add('dotnet.publish.shell', 'publish', 'shell', push + key(refs.sh, true) + '\n');
      add('dotnet.publish.powershell', 'publish', 'shell', push + key(refs.ps, true) + '\n');
    } else {
      const push = `nuget push Acme.Widgets.1.2.3.nupkg -Source ${feed}`;
      add('nuget.publish.cmd', 'publish', 'shell', push + (refs.cmd === null ? '' : ` -ApiKey ${refs.cmd}`) + '\n');
      add('nuget.publish.powershell', 'publish', 'shell', push + (refs.ps === null ? '' : ` -ApiKey "${refs.ps}"`) + '\n');
    }
  }
  return {
    repository: refOf(repo),
    format: 'nuget',
    client: query.client,
    credentials,
    registryUrl,
    endpointPath: source.replace(/^https?:/, ''),
    publishTarget: target,
    tokenTtlSeconds: ttl,
    snippets,
  };
}

/**
 * The Ansible snippets as the server renders them (internal/formats/ansible/setup.go, R-ANS-025; the ids are
 * `<client>.<section>[.<name>]` and `snippet-ids.fixture.ts` pins them against the Go side). The server is named `quader` in an
 * `ansible.cfg` that holds no token, the token is the environment variable `ANSIBLE_GALAXY_SERVER_QUADER_TOKEN` in the spelling of each
 * shell, and a `~/.netrc` line is a command that names the host alone. The credential reference is rewritten by the mode of the request
 * the way the API does (`applyCredentials` of internal/api/v1/setup_snippets.go): the placeholder, the variable, or the line dropped.
 * `PowerShell` and `cmd` are reported as `shell`, the one language the document knows for them (Q-API-191).
 */
function ansibleSetup(repo: Repository, query: ClientSetupQuery, mayPublish: boolean, ttl: number): RawSetup {
  if (query.client !== 'ansible-galaxy') {
    throw new ApiError(400, { code: 'malformed_request', detail: 'unknown client' }, null);
  }
  const credentials = query.credentials ?? 'placeholder';
  const registryUrl = `${BASE}/api/ansible/${refOf(repo)}/`;
  const host = new URL(BASE).hostname;
  const target = mayPublish ? refOf(repo) : null;
  const auth = credentials !== 'none';
  const sh = '${QUADER_TOKEN}';
  const cmd = '%QUADER_TOKEN%';
  const ps = '$env:QUADER_TOKEN';
  const variable = 'ANSIBLE_GALAXY_SERVER_QUADER_TOKEN';
  const anonymous = 'This repository is open to anonymous readers: no credential is needed to install from it.';
  const credential = (content: string): string => {
    if (credentials === 'env') return content;
    if (credentials === 'none') {
      return content
        .split(/(?<=\n)/)
        .filter((line) => ![sh, cmd, ps].some((ref) => line.includes(ref)))
        .join('');
    }
    return content.split(sh).join('{{token}}').split(cmd).join('{{token}}').split(ps).join('{{token}}');
  };
  const pkg = query.package ? shellQuote(query.package) : null;
  const snippets: RawSnippet[] = [];
  const add = (id: string, tab: ClientSnippet['tab'], language: ClientSnippet['language'], content: string, fileName: string | null = null): void => {
    snippets.push({ id, tab, fileName, language, content: credential(content) });
  };
  add('ansible-galaxy.configure.ansible-cfg', 'configure', 'ini', `[galaxy]\nserver_list = quader\n\n[galaxy_server.quader]\nurl=${registryUrl}\n`, 'ansible.cfg');
  add(
    'ansible-galaxy.configure.token-env',
    'configure',
    'shell',
    auth ? `export ${variable}="${sh}"\n` : `# ${anonymous}\n`,
  );
  add(
    'ansible-galaxy.configure.token-env-powershell',
    'configure',
    'shell',
    auth ? `$env:${variable} = "${ps}"\n` : `# ${anonymous}\n`,
  );
  add('ansible-galaxy.configure.token-env-cmd', 'configure', 'shell', auth ? `set ${variable}=${cmd}\n` : `REM ${anonymous}\n`);
  add(
    'ansible-galaxy.configure.netrc',
    'configure',
    'shell',
    auth
      ? `touch ~/.netrc && chmod 600 ~/.netrc\nprintf 'machine %s login quader password %s\\n' ${host} "${sh}" >>~/.netrc\n`
      : '# This repository is open to anonymous readers: no ~/.netrc entry is needed.\n',
  );
  const version = query.package && query.version ? query.version : null;
  // The server writes a role's own install snippets with its display name (R-ANS-056, Q-ANS-114); the fake knows the one role it serves.
  if (query.package === 'role/16') {
    add('ansible-galaxy.install.role', 'install', 'shell', `ansible-galaxy role install geerlingguy.pip${version ? `,${shellQuote(version)}` : ''}\n`);
  }
  add('ansible-galaxy.install.collection', 'install', 'shell', `ansible-galaxy collection install ${pkg === null ? '<package>' : version ? `${pkg}:${shellQuote(version)}` : pkg}\n`);
  add(
    'ansible-galaxy.install.requirements',
    'install',
    'yaml',
    '---\ncollections:\n' +
      `  - name: ${query.package ?? '<package>'}${version ? `\n    version: "${version}"` : ''}\n` +
      '    source: quader\n' +
      '# Roles are served by remote and virtual repositories of a Galaxy only. Install them with\n' +
      '#   ansible-galaxy role install -r requirements.yml\n' +
      '# roles:\n' +
      '#   - name: <owner>.<role>\n',
    'requirements.yml',
  );
  if (target !== null) {
    add('ansible-galaxy.publish.collection', 'publish', 'shell', `ANSIBLE_GALAXY_SERVER_QUADER_TOKEN="${sh}" \\\n  ansible-galaxy collection publish ./acme-tools-1.0.0.tar.gz --server quader\n`);
  }
  return {
    repository: refOf(repo),
    format: 'ansible',
    client: query.client,
    credentials,
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: target,
    tokenTtlSeconds: ttl,
    snippets,
  };
}

/**
 * The OCI snippets as the server renders them (internal/formats/oci/setup.go, R-OCI-030; the ids are `<client>.<section>[.<name>]`,
 * Q-API-160, and `snippet-ids.fixture.ts` pins them against the Go side): the image prefix is `<host>/<project>/<repository>`, not
 * the registry URL. With a credential the login reads the token from standard input; without one it is the interactive login and the
 * pull secret is a comment that asks for the snippet with a credential (the API drops the lines that hold the token reference).
 */
function ociSetup(repo: Repository, query: ClientSetupQuery, mayPublish: boolean, ttl: number, base = BASE): RawSetup {
  if (!['docker', 'podman'].includes(query.client)) {
    throw new ApiError(400, { code: 'malformed_request', detail: 'unknown client' }, null);
  }
  const credentials = query.credentials ?? 'placeholder';
  const registryUrl = `${base}/v2/${refOf(repo)}/`;
  const prefix = `${base.replace(/^https?:\/\//, '')}/${refOf(repo)}`;
  const token = credentials === 'placeholder' ? '{{token}}' : credentials === 'env' ? '${QUADER_TOKEN}' : null;
  const target = mayPublish ? refOf(repo) : null;
  const tool = query.client;
  // Without a package asked for, the pull names the image the push names (PackageExample, Q-UI-802).
  const pkg = query.package ? shellQuote(query.package) : 'myapp:1.0';
  const spec = query.package && query.version ? `${pkg}:${shellQuote(query.version)}` : pkg;
  const snippets: RawSnippet[] = [];
  const add = (id: string, tab: ClientSnippet['tab'], content: string): void => {
    snippets.push({ id, tab, fileName: null, language: 'shell', content });
  };
  add(
    `${tool}.configure.shell`,
    'configure',
    token === null
      ? `${tool} login ${prefix} --username quader\n`
      : `printf '%s' "${token}" | ${tool} login ${prefix} --username quader --password-stdin\n`,
  );
  if (tool === 'docker') {
    add(
      'docker.configure.kubernetes',
      'configure',
      token === null
        ? '# An image pull secret holds a credential: ask for the snippet with one.\n'
        : `printf '{"auths":{"%s":{"username":"quader","password":"%s"}}}' ${prefix} "${token}" | \\\n` +
            '  kubectl create secret generic quader-registry --type=kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=/dev/stdin\n',
    );
  }
  add(`${tool}.install`, 'install', `${tool} pull ${prefix}/${spec}\n`);
  if (target !== null) {
    add(`${tool}.publish`, 'publish', `${tool} tag myapp:1.0 ${prefix}/myapp:1.0\n${tool} push ${prefix}/myapp:1.0\n`);
    if (tool === 'docker') {
      add('docker.publish.buildx', 'publish', `docker buildx build --platform linux/amd64,linux/arm64 --tag ${prefix}/myapp:1.0 --push .\n`);
    }
  }
  return {
    repository: refOf(repo),
    format: 'oci',
    client: tool,
    credentials,
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: target,
    tokenTtlSeconds: ttl,
    snippets,
  };
}

/** The curl snippets of a generic repository: the function of the configure tab and its calls. */
/** The snippet of the tab verify as the server writes it (internal/api/v1/setup_verify.go): an image's or a file's cosign command. */
function verifySnippet(repository: string, query: ClientSetupQuery, identity: string): RawSnippet {
  const trust = [
    'curl -fsSo quader-trusted-root.json ' + BASE + '/api/v1/signing/trusted-root.json',
  ];
  const flags = [
    '  --trusted-root quader-trusted-root.json \\',
    `  --certificate-identity ${identity} \\`,
    "  --certificate-oidc-issuer-regexp '.*' \\",
    '  --insecure-ignore-tlog --insecure-ignore-sct \\',
    '  --type https://github.com/guided-traffic/quader/blob/main/docs/spec/signatures.md#receipt-attestation-v1 \\',
  ];
  const image = OCI_REPOSITORIES.some((r) => refOf(r) === repository);
  const lines = image
    ? [...trust, 'cosign verify-attestation \\', ...flags, `  ${BASE.replace(/^https?:\/\//, '')}/${repository}/${query.package ?? 'myapp'}@sha256:<digest>`]
    : [
        ...trust,
        `curl -fsS -o <file>.quader.sigstore.json '${BASE}/api/v1/projects/${repository.replace('/', '/repositories/')}/attestation?path=<path>'`,
        'cosign verify-blob-attestation \\',
        '  --bundle <file>.quader.sigstore.json \\',
        ...flags,
        '  <file>',
      ];
  return { id: `${query.client}.verify.attestation`, tab: 'verify', fileName: null, language: 'shell', content: lines.join('\n') + '\n' };
}

/** A path's segments percent-encoded with unreserved characters only, as the server writes them (R-GENERIC-017). */
function escapeFilePath(path: string): string {
  return path
    .split('/')
    .map((s) => [...new TextEncoder().encode(s)].map((b) => (/[A-Za-z0-9._~-]/.test(String.fromCharCode(b)) ? String.fromCharCode(b) : `%${b.toString(16).toUpperCase().padStart(2, '0')}`)).join(''))
    .join('/');
}

/** A PowerShell literal: single quotes, an embedded one doubled. */
function powershellLiteral(value: string): string {
  return `'${value.replace(/'/g, "''")}'`;
}

/**
 * The snippets of curl, wget and PowerShell of a generic repository (R-GENERIC-016, R-GENERIC-017): the configuration that keeps the
 * token off the command line, a file's download and its check, and the upload; with a `path` the address, the name and the SHA-256
 * filled in as the server does, a folder's (trailing slash) with its upload only.
 */
function curlSetup(repository: string, query: ClientSetupQuery, mayPublish: boolean, ttl: number): RawSetup {
  const client = query.client;
  if (client !== 'curl' && client !== 'wget' && client !== 'powershell') {
    throw new ApiError(400, { code: 'malformed_request', detail: 'unknown client' }, null);
  }
  const credentials = query.credentials ?? 'placeholder';
  const registryUrl = `${BASE}/files/${repository}/`;
  const token =
    credentials === 'placeholder' ? '{{token}}' : credentials === 'env' ? (client === 'powershell' ? '$env:QUADER_TOKEN' : '${QUADER_TOKEN}') : null;
  const folder = query.path !== undefined && query.path.endsWith('/');
  const clean = query.path?.replace(/^\/+|(?<!\/)\/+$/g, '') ?? '';
  const target =
    query.path === undefined ? '<path>' : folder ? `${clean === '' ? '' : `${escapeFilePath(clean)}/`}<file>` : escapeFilePath(clean);
  const rawName = clean.split('/').at(-1) ?? '';
  const saved = rawName.startsWith('-') ? `./${rawName}` : rawName;
  const name = query.path === undefined || folder ? '<name>' : client === 'powershell' ? powershellLiteral(saved) : shellQuote(saved);
  const sha = query.sha256 ?? '<sha256>';
  const address = `"${registryUrl}${target}"`;
  const shell = (id: string, tab: 'configure' | 'install' | 'publish', content: string): RawSnippet => ({
    id,
    tab,
    fileName: null,
    language: client === 'powershell' ? 'powershell' : 'shell',
    content,
  });
  const check = `printf '%s  %s\\n' ${sha} ${name} | sha256sum -c -\n`;
  const sets: Record<string, RawSnippet[]> = {
    curl: [
      shell('curl.configure.function', 'configure', `quader_curl() {\n  curl --silent --show-error --config - "$@" <<EOF\n${token === null ? '' : `header = "Authorization: Bearer ${token}"\n`}EOF\n}\n`),
      shell('curl.install', 'install', `quader_curl --fail --location --output ${name} ${address}\n`),
      shell('curl.install.checksum', 'install', check),
      shell('curl.publish', 'publish', `quader_curl --fail --upload-file <file> ${address}\n`),
    ],
    wget: [
      shell(
        'wget.configure.function',
        'configure',
        // Without a credential the function writes no configuration file (Q-GENERIC-14).
        token === null
          ? `quader_wget() {\n  wget --no-verbose --no-config "$@"\n}\n`
          : `quader_wget() (\n  config=$(mktemp) || exit\n  trap 'rm -f "$config"' EXIT\n  cat > "$config" <<EOF\nheader = Authorization: Bearer ${token}\nEOF\n  wget --no-verbose --config="$config" "$@"\n)\n`,
      ),
      shell('wget.install', 'install', `quader_wget --output-document ${name} ${address}\n`),
      shell('wget.install.checksum', 'install', check),
      shell('wget.publish', 'publish', `quader_wget --method PUT --body-file <file> --output-document - ${address}\n`),
    ],
    powershell: [
      shell('powershell.configure.headers', 'configure', `$QuaderHeaders = @{}\n${token === null ? '' : `$QuaderHeaders.Authorization = "Bearer ${token}"\n`}`),
      shell('powershell.install', 'install', `Invoke-WebRequest -Uri ${address} -OutFile ${name} -Headers $QuaderHeaders\n`),
      shell('powershell.install.checksum', 'install', `(Get-FileHash -Algorithm SHA256 -LiteralPath ${name}).Hash -eq '${sha}'\n`),
      shell('powershell.publish', 'publish', `Invoke-WebRequest -Method Put -InFile <file> -Uri ${address} -Headers $QuaderHeaders\n`),
    ],
  };
  const snippets = sets[client]!.filter((s) => (s.tab !== 'publish' || mayPublish) && !(folder && s.tab === 'install'));
  return {
    repository,
    format: 'generic',
    client,
    credentials,
    registryUrl,
    endpointPath: registryUrl.replace(/^https?:/, ''),
    publishTarget: mayPublish ? repository : null,
    tokenTtlSeconds: ttl,
    snippets,
  };
}

export function providePackageFakes(): Provider[] {
  return [
    { provide: PackagesApi, useClass: FakePackagesApi },
    { provide: ClientSetupReads, useClass: FakeClientSetupReads },
  ];
}

/** Whether a name lies in a namespace of the fixtures' formats (the rule `GET /api/v1/formats` serves, R-UI-220). */
function namespaceHolds(format: string, name: string, namespace: string): boolean {
  const separator = format === 'ansible' ? '.' : '/';
  return name.startsWith(namespace + separator);
}
