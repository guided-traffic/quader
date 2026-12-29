import { PageFetcher } from './pagination';
import type { SortKey } from './types';
import {
  ClientSetup,
  ClientSetupQuery,
  ContentsQuery,
  ScriptsQuery,
  DocsQuery,
  LayerFilesQuery,
  PackageDeliveryDecision,
  PackageDependents,
  PackageVersionImages,
  PackageVersionLayerFiles,
  PackageDocEntry,
  PackageDocFile,
  PackageDocTree,
  PackageFilters,
  PackageNamespace,
  PackageReadme,
  PackageSort,
  PackageSummary,
  PackageVersion,
  PackageVersionContents,
  PackageVersionScripts,
  PackageVersionSummary,
  TerraformProviderDocIndex,
  TerraformModuleView,
  TerraformModuleViewKind,
  TerraformProviderDocPage,
  VersionFilters,
} from './packages-api';

/** The sorts a list of packages takes from its address; the best match is the search's own, not a column's. */
export const PACKAGE_SORTS = ['name', '-name', 'createdAt', '-createdAt', 'updatedAt', '-updatedAt', 'grade', '-grade'] as const satisfies readonly PackageSort[];
/** What the columns of such a list sort by. */
export type PackageSortKey = SortKey<(typeof PACKAGE_SORTS)[number]>;

/**
 * What the views of a package read (R-UI-223): the packages, a package and its versions, a version with its README, documentation and
 * contents, the packages that depend on it, a namespace, and the addresses of what a version's package embeds. The main installation's
 * `PackagesApi` extends it with its writes; an application without the management API (the Bastion's web interface) provides its own,
 * and the same views read from wherever that application reads.
 */
export abstract class PackageReads {
  /** One page fetcher; a new filter or sort is a new fetcher (cursor binding, R-API-010). */
  abstract list(filters: PackageFilters): PageFetcher<PackageSummary>;
  /** Resolves a format and a name; rejects with 404 when no visible version exists. */
  abstract lookup(format: string, name: string): Promise<PackageSummary>;
  abstract versions(packageId: string, filters?: VersionFilters): PageFetcher<PackageVersionSummary>;
  /**
   * Whether `versions` takes a text (`q`) for the tags of an image an answer does not name (Q-API-51940). False where the reads come
   * from documents that name at most 100 of them (a Bastion's catalogue, Q-UI-51470).
   */
  abstract readonly searchesTags: boolean;
  abstract version(packageId: string, version: string): Promise<PackageVersion>;
  /** The sanitized README, or `null` when the version has none (404). */
  abstract readme(packageId: string, version: string): Promise<PackageReadme | null>;
  /**
   * The documentation tree of a version (R-ANS-036), or `null` for a 404 or a refusal: the documentation is wiki content and a
   * caller who may not read it is told what it is told for a version that does not exist, so the tab goes without a message (Q-UI-244).
   */
  abstract docs(packageId: string, version: string, query?: DocsQuery): Promise<PackageDocTree | null>;
  /** One page of the documentation: a module, a plugin or a role. */
  abstract docEntry(
    packageId: string,
    version: string,
    type: string,
    name: string,
    repository?: string,
  ): Promise<PackageDocEntry>;
  /**
   * The index of a Terraform provider version's documentation (R-TF-023), or `null` for a 404 or a refusal: the documentation is wiki
   * content, and a caller who may not read it is told what a version without documentation is told.
   */
  abstract providerDocs(packageId: string, version: string): Promise<TerraformProviderDocIndex | null>;
  /** One page of a Terraform provider version's documentation as sanitized HTML (R-TF-023). */
  abstract providerDocPage(packageId: string, version: string, kind: string, slug: string): Promise<TerraformProviderDocPage>;
  /**
   * A submodule's or an example's view of a Terraform module version (R-TF-022): its README as sanitized HTML. The views a version has are
   * named by `metadata.moduleDocs`.
   */
  abstract moduleView(packageId: string, version: string, kind: TerraformModuleViewKind, name: string): Promise<TerraformModuleView>;
  /** The README or a Markdown file of the documentation as sanitized HTML. */
  abstract docFile(packageId: string, version: string, file: string, repository?: string): Promise<PackageDocFile>;
  /**
   * What decides a publish into a namespace (R-UI-220): `publishing` only for a reader of a repository's configuration; rejects with
   * 404 for a text that is no namespace of the format.
   */
  abstract namespace(format: string, name: string, project?: string): Promise<PackageNamespace>;
  /**
   * What Quader read from a Debian package file of the version (R-DEB-039): its changelog, its copyright and a page of its files, or
   * that it reads them still or could not read them.
   */
  abstract contents(packageId: string, version: string, query?: ContentsQuery): Promise<PackageVersionContents>;
  /** The scripts a package file of the version carries (R-UI-221), or that they are not read yet or could not be read. */
  abstract scripts(packageId: string, version: string, query?: ScriptsQuery): Promise<PackageVersionScripts>;
  /**
   * The packages that depend on a package, in the repositories the caller may read (R-API-086), each by its newest version whose range
   * holds `version`, every relation marked whether it does (Q-API-490): at most 50, with how many there are; in `project` only that
   * project's, as its package list.
   */
  abstract dependents(packageId: string, version: string, project?: string): Promise<PackageDependents>;
  /**
   * The images a Helm chart's version names, each with the version held here that the reader may open, its grade and its malware scan
   * (formats/helm.md R-HELM-022); none for a version of any other kind.
   */
  abstract images(packageId: string, version: string): Promise<PackageVersionImages>;
  /**
   * A page of the files in an uncompressed tar layer of an image or a model (formats/oci.md R-OCI-041), or why there is none; rejects with
   * 404 for a layer that is not stored where the caller may read it.
   */
  abstract layerFiles(packageId: string, version: string, layer: string, query?: LayerFilesQuery): Promise<PackageVersionLayerFiles>;
  /**
   * The decision of a remote repository's delivery rules on a package by its name (remote-curation.md R-CUR-001), which a reader of the
   * repository may ask: a VS Code extension's pack and dependencies show each one's (formats/vsx.md R-VSX-025). Null where the application
   * keeps no rules.
   */
  abstract deliveryDecision(repository: string, name: string): Promise<PackageDeliveryDecision | null>;
  /**
   * The address of the picture a version's package embeds (formats/nuget.md R-NUGET-038), which the reader's browser loads: an address of
   * the application that serves the version, never one the package names.
   */
  abstract iconUrl(packageId: string, version: string): string;
  /** The address of the licence file a version's package embeds, served as text (formats/nuget.md R-NUGET-038). */
  abstract licenseUrl(packageId: string, version: string): string;
}

/**
 * The client setup snippets of a repository (R-API-030): what the clients' commands of a version and the page Set up client read, the
 * same read for the main installation and for an application without its management API (R-UI-223).
 */
export abstract class ClientSetupReads {
  abstract get(repository: string, query: ClientSetupQuery): Promise<ClientSetup>;
}
