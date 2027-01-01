import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { ClientSetupReads, PackageReads } from './package-reads';
import { PageFetcher } from './pagination';
import { ApiError } from './problem';
import { repositoryUrl } from './repositories-api';
import { cleanQuery, seg } from './query';
import { Schema, SortOf } from './types';

/* Packages, versions, README and client setup: R-API-029, R-API-030. */

export type PackageSummary = Schema<'PackageSummary'>;
export type PackageVersionSummary = Schema<'PackageVersionSummary'>;
/** A branch, tag or other revision of a Hugging Face model that resolves to the version's commit now (formats/huggingface.md R-HF-014). */
export type PackageVersionRef = Schema<'PackageVersionRef'>;
export type PackageVersion = Schema<'PackageVersion'>;
export type PackageFile = Schema<'PackageFile'>;
export type PackageReadme = Schema<'PackageReadme'>;
export type PackageDocTree = Schema<'PackageDocTree'>;
export type PackageDocGroup = Schema<'PackageDocGroup'>;
export type PackageDocType = Schema<'PackageDocType'>;
export type PackageDocEntryHead = Schema<'PackageDocEntryHead'>;
export type PackageDocEntry = Schema<'PackageDocEntry'>;
export type PackageDocEntryPoint = Schema<'PackageDocEntryPoint'>;
export type PackageDocAttribute = Schema<'PackageDocAttribute'>;
export type PackageDocSeeAlso = Schema<'PackageDocSeeAlso'>;
export type PackageDocOption = Schema<'PackageDocOption'>;
export type PackageDocOptionConfiguration = Schema<'PackageDocOptionConfiguration'>;
export type PackageDocReturnValue = Schema<'PackageDocReturnValue'>;
export type PackageDocFile = Schema<'PackageDocFile'>;
export type PackageVersionDocs = Schema<'PackageVersionDocs'>;
export type TerraformProviderDocHead = Schema<'TerraformProviderDocHead'>;
export type TerraformProviderDocIndex = Schema<'TerraformProviderDocIndex'>;
export type TerraformProviderDocGroup = Schema<'TerraformProviderDocGroup'>;
export type TerraformProviderDocEntry = Schema<'TerraformProviderDocEntry'>;
export type TerraformProviderDocKind = Schema<'TerraformProviderDocKind'>;
export type TerraformProviderDocPage = Schema<'TerraformProviderDocPage'>;
export type TerraformModuleDoc = Schema<'TerraformModuleDoc'>;
export type TerraformModuleViewHead = Schema<'TerraformModuleViewHead'>;
export type TerraformModuleViewKind = Schema<'TerraformModuleViewKind'>;
export type TerraformModuleView = Schema<'TerraformModuleView'>;
export type TerraformModuleInterface = Schema<'TerraformModuleInterface'>;
export type PackageDeprecation = Schema<'PackageDeprecation'>;
export type PackageDeprecationInput = Schema<'PackageDeprecationInput'>;
export type PackageYank = Schema<'PackageYank'>;
export type PackageYankInput = Schema<'PackageYankInput'>;
export type PackageVersionContents = Schema<'PackageVersionContents'>;
export type PackageVersionScripts = Schema<'PackageVersionScripts'>;
export type PackageScript = Schema<'PackageScript'>;
export type PackageFileEntry = Schema<'PackageFileEntry'>;
export type ClientSetup = Schema<'ClientSetup'>;
export type ClientSnippet = Schema<'ClientSnippet'>;
export type PackageNamespace = Schema<'PackageNamespace'>;
export type NamespaceRepository = Schema<'NamespaceRepository'>;
export type NamespaceClaim = Schema<'NamespaceClaim'>;
export type PackageDependents = Schema<'PackageDependents'>;
export type PackageVersionImages = Schema<'PackageVersionImages'>;
export type PackageVersionImage = Schema<'PackageVersionImage'>;
export type PackageVersionLayerFiles = Schema<'PackageVersionLayerFiles'>;
/** The decision of a remote's delivery rules on a package and what made it (remote-curation.md R-CUR-001). */
export type PackageDeliveryDecision = Schema<'DeliveryDecision'>;
export type PackageDependent = Schema<'PackageDependent'>;

/**
 * The sort fields `GET /api/v1/packages` offers (R-API-029); a leading `-` sorts descending. `grade` is the stored grade of each
 * package's newest version, the best first, over the whole list; a package without one comes last either way (Q-UI-373).
 */
export type PackageSort = SortOf<'/api/v1/packages'>;

/** The filters of `GET /api/v1/packages`; all optional. */
export interface PackageFilters {
  /** A project key: only the packages in that project's repositories (Q-UI-129). */
  readonly project?: string;
  readonly format?: readonly string[];
  readonly repository?: readonly string[];
  readonly q?: string;
  readonly namePrefix?: string;
  /** A namespace of the one `format` asked (R-UI-220): `acme`, `@acme`, `team/app`. */
  readonly namespace?: string;
  /** Only the packages whose latest version carries a verified signature (R-ANS-057). */
  readonly signed?: boolean;
  readonly keyword?: string;
  readonly createdFrom?: string;
  readonly createdTo?: string;
  readonly sort?: PackageSort;
  /** `vulnerabilities` adds the counts of open findings per entry (R-UI-052). */
  readonly include?: readonly string[];
  /** Only the packages whose latest version is deprecated (R-API-085). */
  readonly deprecated?: boolean;
  /** Only the packages with a version that depends on this package name of the one `format` (R-API-086). */
  readonly dependsOn?: string;
  /** Only the packages of these names of the one `format`, at most 100 (R-API-029): which of a version's dependencies are held. */
  readonly name?: readonly string[];
}

export interface VersionFilters {
  readonly prerelease?: boolean;
  readonly repository?: readonly string[];
  readonly sort?: SortOf<'/api/v1/packages/{packageId}/versions'>;
  /**
   * `digest` adds each version's content digest from the format (R-UI-052), `state` its state, `kind` its kind (R-OCI-041), `refs` and
   * `declaredSize` a Hugging Face commit's refs and the size its listing declares (formats/huggingface.md R-HF-014).
   */
  readonly include?: readonly string[];
  /**
   * `content`: one entry per content, led by its highest version, with the other versions that name it as `aliases` (an image and
   * its tags, Q-API-432). Only with `sort=-version` and without `prerelease`; a page may be short or empty while its cursor is set.
   */
  readonly group?: 'content';
  /** With `group` only: keeps the contents one of whose versions holds the text (an image by any of its tags, Q-API-51940). */
  readonly q?: string;
  /**
   * With `group` only: `named` keeps the contents a name names, `commit` those only commit tags name (Q-API-432); together they are the
   * whole list. `PackageReads.namedImagesFirst` reads the two as one.
   */
  readonly tags?: ImagesPart;
}

/** A part of an image's list by content (Q-UI-115200). */
export type ImagesPart = 'named' | 'commit';

/** The query of `GET …/docs` (R-ANS-036): the repository to read from (`<projectKey>/<repoKey>`) and the search text. */
export interface DocsQuery {
  readonly repository?: string;
  readonly q?: string;
}

/** The query of `GET …/contents` (formats/debian.md R-DEB-039): the package file by its architecture, and a page of its files. */
export interface ContentsQuery {
  readonly architecture?: string;
  readonly q?: string;
  readonly offset?: number;
  readonly limit?: number;
  /** False leaves the changelog and the copyright file out of the answer: what a reader of the file list alone asks for. */
  readonly texts?: boolean;
}

/** The query of `GET …/scripts` (R-UI-221): a package file of the version in a repository; without one the first. */
export interface ScriptsQuery {
  readonly file?: string;
  readonly repository?: string;
}

/** The query of `GET …/layers/{digest}/files` (formats/oci.md R-OCI-041): a page of a layer's files. */
export interface LayerFilesQuery {
  readonly limit?: number;
  readonly cursor?: string;
}

/** The query of `GET …/client-setup` (R-API-030). */
export interface ClientSetupQuery {
  readonly client: string;
  readonly credentials?: 'placeholder' | 'env' | 'none';
  readonly package?: string;
  readonly version?: string;
  /** The kind of package the install snippets are for, as a version's metadata names it (NuGet's `dotnet-tool`, R-NUGET-037). */
  readonly kind?: string;
  readonly scope?: string;
  /** The name of a Bastion registration: the snippets are for that Bastion (R-BAS-007). */
  readonly bastion?: string;
  /** With `bastion`: the base URL of the Bastion's deployment the snippets are for, one of its listed addresses (R-BAS-135). */
  readonly address?: string;
  /**
   * A file's path, or a folder's with a trailing slash, of a generic repository (R-GENERIC-017): the install snippets download and
   * check the file, the publish snippets upload into the folder or replace the file.
   */
  readonly path?: string;
  /** The file's SHA-256, which the check of a download names. */
  readonly sha256?: string;
  /** The folder below the repository a client reads, for a format whose clients read one (formats/rpm.md R-RPM-025). */
  readonly root?: string;
}

export function packageUrl(id: string): string {
  return `/api/v1/packages/${seg(id)}`;
}

/**
 * The picture a version's package embeds (formats/nuget.md R-NUGET-038): an image's address of this installation, which serves only a
 * PNG or a JPEG by its bytes and checks the reader each time; never an address the package names.
 */
export function packageIconUrl(id: string, version: string): string {
  return `${packageUrl(id)}/versions/${seg(version)}/icon`;
}

/** The licence file a version's package embeds, served as text (formats/nuget.md R-NUGET-038). */
export function packageLicenseUrl(id: string, version: string): string {
  return `${packageUrl(id)}/versions/${seg(version)}/license`;
}

/** The deprecation of a package of a repository (`<projectKey>/<repoKey>`, R-API-085); the name is one path segment. */
function deprecationUrl(repository: string, name: string): string {
  const [project, key] = repository.split('/');
  return `/api/v1/projects/${seg(project ?? '')}/repositories/${seg(key ?? '')}/packages/${seg(name)}/deprecation`;
}

/** The yank of a version of a package of a repository (`<projectKey>/<repoKey>`, R-API-085); the name is one path segment. */
function yankUrl(repository: string, name: string): string {
  const [project, key] = repository.split('/');
  return `/api/v1/projects/${seg(project ?? '')}/repositories/${seg(key ?? '')}/packages/${seg(name)}/yank`;
}

/**
 * Packages across repositories (R-API-029): the reads of the views (`PackageReads`, R-UI-223) and the main installation's writes of a
 * package, the deprecation and the yank (R-API-085).
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpPackagesApi) })
export abstract class PackagesApi extends PackageReads {
  override readonly searchesTags: boolean = true;
  override readonly filesOfEveryArchitecture: boolean = true;
  /**
   * Deprecates a version, or a whole package where the format deprecates packages, of a local repository (`<projectKey>/<repoKey>`),
   * or changes the message (R-API-085); answers the deprecation it holds now. The format refuses what its protocol cannot carry (422).
   */
  abstract setDeprecation(repository: string, name: string, input: PackageDeprecationInput): Promise<PackageDeprecation>;
  /** Clears the deprecation of a version (`version`) or of a whole package (no version). */
  abstract clearDeprecation(repository: string, name: string, version?: string): Promise<void>;
  /**
   * Yanks a version of a local repository (`<projectKey>/<repoKey>`) with a reason, or changes the reason (R-API-085, Q-UI-2016); answers
   * the yank it holds now. A format whose versions are never yanked answers 422 `not_applicable`.
   */
  abstract setYank(repository: string, name: string, input: PackageYankInput): Promise<PackageYank>;
  /** Undoes the yank of a version. */
  abstract clearYank(repository: string, name: string, version: string): Promise<void>;
}

@Injectable()
export class HttpPackagesApi extends PackagesApi {
  private readonly client = inject(ApiClient);

  override iconUrl(packageId: string, version: string): string {
    return packageIconUrl(packageId, version);
  }

  override licenseUrl(packageId: string, version: string): string {
    return packageLicenseUrl(packageId, version);
  }

  override list(filters: PackageFilters): PageFetcher<PackageSummary> {
    return this.client.page<PackageSummary>('/api/v1/packages', cleanQuery(filters));
  }

  override async lookup(format: string, name: string): Promise<PackageSummary> {
    return (await this.client.get('/api/v1/packages/lookup', { params: { format, name } })).body;
  }

  override versions(packageId: string, filters: VersionFilters = {}): PageFetcher<PackageVersionSummary> {
    return this.client.page<PackageVersionSummary>(`${packageUrl(packageId)}/versions`, cleanQuery(filters));
  }

  override async version(packageId: string, version: string): Promise<PackageVersion> {
    return (await this.client.getJson<PackageVersion>(`${packageUrl(packageId)}/versions/${seg(version)}`)).body;
  }

  override async readme(packageId: string, version: string): Promise<PackageReadme | null> {
    try {
      return (
        await this.client.getJson<PackageReadme>(`${packageUrl(packageId)}/versions/${seg(version)}/readme`)
      ).body;
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  }

  override async docs(packageId: string, version: string, query: DocsQuery = {}): Promise<PackageDocTree | null> {
    try {
      return (
        await this.client.getJson<PackageDocTree>(`${packageUrl(packageId)}/versions/${seg(version)}/docs`, {
          params: cleanQuery(query),
        })
      ).body;
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.status === 403)) return null;
      throw e;
    }
  }

  override async providerDocs(packageId: string, version: string): Promise<TerraformProviderDocIndex | null> {
    try {
      return (await this.client.getJson<TerraformProviderDocIndex>(`${packageUrl(packageId)}/versions/${seg(version)}/provider-docs`)).body;
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.status === 403)) return null;
      throw e;
    }
  }

  override async providerDocPage(packageId: string, version: string, kind: string, slug: string): Promise<TerraformProviderDocPage> {
    return (
      await this.client.getJson<TerraformProviderDocPage>(
        `${packageUrl(packageId)}/versions/${seg(version)}/provider-docs/${seg(kind)}/${seg(slug)}`,
      )
    ).body;
  }

  override async moduleView(packageId: string, version: string, kind: TerraformModuleViewKind, name: string): Promise<TerraformModuleView> {
    return (
      await this.client.getJson<TerraformModuleView>(`${packageUrl(packageId)}/versions/${seg(version)}/module-views/${seg(kind)}/${seg(name)}`)
    ).body;
  }

  override async namespace(format: string, name: string, project?: string): Promise<PackageNamespace> {
    return (await this.client.getJson<PackageNamespace>('/api/v1/packages/namespace', { params: cleanQuery({ format, name, project }) })).body;
  }

  override async contents(packageId: string, version: string, query: ContentsQuery = {}): Promise<PackageVersionContents> {
    return (
      await this.client.getJson<PackageVersionContents>(`${packageUrl(packageId)}/versions/${seg(version)}/contents`, {
        params: cleanQuery(query),
      })
    ).body;
  }

  override async scripts(packageId: string, version: string, query: ScriptsQuery = {}): Promise<PackageVersionScripts> {
    return (
      await this.client.getJson<PackageVersionScripts>(`${packageUrl(packageId)}/versions/${seg(version)}/scripts`, {
        params: cleanQuery(query),
      })
    ).body;
  }

  override async setDeprecation(repository: string, name: string, input: PackageDeprecationInput): Promise<PackageDeprecation> {
    return (await this.client.putJson<PackageDeprecation>(deprecationUrl(repository, name), input)).body;
  }

  override async clearDeprecation(repository: string, name: string, version?: string): Promise<void> {
    await this.client.delete(deprecationUrl(repository, name), { params: cleanQuery({ version }) });
  }

  override async setYank(repository: string, name: string, input: PackageYankInput): Promise<PackageYank> {
    return (await this.client.putJson<PackageYank>(yankUrl(repository, name), input)).body;
  }

  override async clearYank(repository: string, name: string, version: string): Promise<void> {
    await this.client.delete(yankUrl(repository, name), { params: { version } });
  }

  override async deliveryDecision(repository: string, name: string): Promise<PackageDeliveryDecision | null> {
    return (await this.client.post<PackageDeliveryDecision>(`${repositoryUrl(repository)}/delivery-rules/check`, { name })).body;
  }

  override async dependents(packageId: string, version: string, project?: string): Promise<PackageDependents> {
    return (
      await this.client.getJson<PackageDependents>(`${packageUrl(packageId)}/versions/${seg(version)}/dependents`, {
        params: cleanQuery({ project }),
      })
    ).body;
  }

  override async images(packageId: string, version: string): Promise<PackageVersionImages> {
    return (await this.client.getJson<PackageVersionImages>(`${packageUrl(packageId)}/versions/${seg(version)}/images`)).body;
  }

  override async layerFiles(packageId: string, version: string, layer: string, query: LayerFilesQuery = {}): Promise<PackageVersionLayerFiles> {
    return (
      await this.client.getJson<PackageVersionLayerFiles>(`${packageUrl(packageId)}/versions/${seg(version)}/layers/${seg(layer)}/files`, {
        params: cleanQuery(query),
      })
    ).body;
  }

  override async docEntry(
    packageId: string,
    version: string,
    type: string,
    name: string,
    repository?: string,
  ): Promise<PackageDocEntry> {
    return (
      await this.client.getJson<PackageDocEntry>(
        `${packageUrl(packageId)}/versions/${seg(version)}/docs/entries/${seg(type)}/${seg(name)}`,
        { params: cleanQuery({ repository }) },
      )
    ).body;
  }

  override async docFile(
    packageId: string,
    version: string,
    file: string,
    repository?: string,
  ): Promise<PackageDocFile> {
    return (
      await this.client.getJson<PackageDocFile>(
        `${packageUrl(packageId)}/versions/${seg(version)}/docs/files/${seg(file)}`,
        { params: cleanQuery({ repository }) },
      )
    ).body;
  }
}

@Injectable()
export class HttpClientSetupReads extends ClientSetupReads {
  private readonly client = inject(ApiClient);

  override async get(repository: string, query: ClientSetupQuery): Promise<ClientSetup> {
    return (
      await this.client.getJson<ClientSetup>(`${repositoryUrl(repository)}/client-setup`, {
        params: cleanQuery(query),
      })
    ).body;
  }
}
