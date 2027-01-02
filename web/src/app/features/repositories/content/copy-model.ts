import { CopyCode, CopyFetchFailure, CopyMessage, CopyNoteCode, CopyResult, CopyVersionNote, CopyVersionResult } from '../../../api/copy-api';
import { isFilesAddress } from '../../../api/refs';
import { FormatDescriptor, RepositorySummary, refOf } from '../../../api/repositories-api';
import { isSystemRepositoryName } from '../../../core/upstream-project';
import { storedPathWords } from '../../../shared/folder-names';
import { commitTagFact, commitTagName, isCommitTag } from '../../../shared/commit-tag';
import { inFrontText } from '../../../shared/in-front';
import { HashFact } from '../../../shared/ui/hash-details';
import { fetchFailureText } from './copy-fetch-words';

/*
 * The pure part of the copy and move dialog (R-UI-013, Q-UI-515, Q-UI-2077): which repositories it offers as the target, and what its
 * report says. copy-dialog.ts draws them.
 */

/** What a copy takes: a file or a folder of a repository's files, or a version of a package (R-STOR-119). */
export type CopySource =
  | { readonly kind: 'path'; readonly repository: string; readonly format: string; readonly path: string; /** What names a file its upstream names by a content address (Q-UI-2625). */ readonly label?: string; /** What the title names a path by that holds a hash (Q-UI-143390). */ readonly title?: string }
  | {
      readonly kind: 'version';
      readonly repositories: readonly string[];
      readonly format: string;
      readonly name: string;
      readonly version: string;
      /** The version as its page's heading names it (R-UI-283): an image's commit tag "Commit tag from 19.12.2026 10:00", never its hash. */
      readonly versionName: string;
    };

/**
 * A repository the dialog offers as the target: `files` where its format is served at the files address (generic), which takes any format's
 * files at the folder the dialog chooses; otherwise one of the source's format, which takes whole versions at their own paths.
 */
export interface CopyTarget {
  readonly ref: string;
  readonly project: string;
  readonly key: string;
  readonly files: boolean;
  /** A local repository; a virtual one writes into its deployment target. */
  readonly local: boolean;
  /**
   * The repository the copy writes into: the target itself, or a virtual one's deployment target, which the list names to whoever may
   * deploy through it (`deployTarget`, Q-API-550).
   */
  readonly writesTo: string;
}

/** The repositories a copy may go to, and those of its format that write into a repository the copy reads from: they hold it already. */
export interface TargetCandidates {
  readonly targets: readonly CopyTarget[];
  readonly held: readonly CopyTarget[];
}

/** A group of the target select: the source's own repository first, then one group per project (Q-UI-515). */
export interface TargetGroup {
  readonly project: string;
  readonly targets: readonly CopyTarget[];
}

/**
 * The repositories a copy may go to, before the permission check (R-STOR-019): a local or virtual repository (a virtual one takes it
 * through its deployment target, which the server's `deploy` decision requires), enabled, not being deleted, not a system repository;
 * of a format served at the files address for a path, or of the source's format where that format has a copier. `sources` are the
 * repositories the copy reads from: a target of whole versions that writes into one of them is left out, the virtual one whose
 * deployment target is the source included (Q-API-550: the list names it), since the server refuses a version copied onto itself; a
 * target of files that writes into the source stays, for a copy to another folder. Those left out are `held`: where none else is left, the
 * dialog says that they hold the version already.
 */
export function targetCandidates(
  all: readonly RepositorySummary[],
  formats: readonly FormatDescriptor[],
  source: CopySource,
): TargetCandidates {
  const byName = new Map(formats.map((f) => [f.name, f]));
  const own = byName.get(source.format);
  const sources = source.kind === 'path' ? [source.repository] : source.repositories;
  const targets: CopyTarget[] = [];
  const held: CopyTarget[] = [];
  for (const r of all) {
    if (r.class === 'remote' || r.disabled || r.lifecycle === 'deleting') continue;
    const ref = refOf(r);
    if (isSystemRepositoryName(ref)) continue;
    const files = source.kind === 'path' && isFilesAddress(byName.get(r.format)?.protocolBasePath ?? '');
    const writesTo = r.class === 'virtual' ? (r.deployTarget ?? ref) : ref;
    const versions = r.format === source.format && !!own?.copies;
    if (!files && !versions) continue;
    (files || !sources.includes(writesTo) ? targets : held).push({ ref, project: r.project, key: r.key, files, local: r.class === 'local', writesTo });
  }
  return { targets, held };
}

/**
 * A version of the dialog as a reader names it (R-UI-283): the version the dialog copies by its page's name, another image's tag that is a
 * hash "Commit tag" (formats/oci.md Q-OCI-356), every other version as it is written.
 */
export function versionNameOf(source: CopySource, version: string): string {
  if (source.kind === 'version' && version === source.version) return source.versionName;
  return source.format === 'oci' && isCommitTag(version) ? commitTagName() : version;
}

/** A version's line of the report: its name, the name it takes in the target where that differs, and the hashes of its button. */
export interface VersionLine {
  readonly result: CopyVersionResult;
  readonly name: string;
  /** "<package> <version>" in the target, where the copy renames it; null where it keeps its name. */
  readonly target: string | null;
  /** The line's commit tags (the source's and the target's), each whole with its copy action: a detail behind the line's button. */
  readonly hashes: readonly HashFact[];
}

/** The line of a version of the report, named by versionNameOf; a hash stands only behind the line's checksums button (Q-UI-2395). */
export function versionLine(source: CopySource, v: CopyVersionResult): VersionLine {
  const renamed = v.targetPackage !== v.package || v.targetVersion !== v.version;
  const tags = source.format === 'oci' ? [...new Set([v.version, v.targetVersion])].filter(isCommitTag) : [];
  return {
    result: v,
    name: `${v.package} ${versionNameOf(source, v.version)}`,
    target: renamed ? `${v.targetPackage} ${versionNameOf(source, v.targetVersion)}` : null,
    hashes: tags.map(commitTagFact),
  };
}

/** The targets in the select's order: the source's own repository first, then its project's, then the other projects by key. */
export function groupTargets(targets: readonly CopyTarget[], sourceRef: string): TargetGroup[] {
  const sourceProject = sourceRef.slice(0, sourceRef.indexOf('/'));
  const projects = new Map<string, CopyTarget[]>();
  for (const t of targets) {
    const list = projects.get(t.project) ?? [];
    list.push(t);
    projects.set(t.project, list);
  }
  const order = [...projects.keys()].sort((a, b) => (a === sourceProject ? -1 : b === sourceProject ? 1 : a.localeCompare(b)));
  return order.map((project) => ({
    project,
    targets: [...(projects.get(project) ?? [])].sort((a, b) =>
      a.ref === sourceRef ? -1 : b.ref === sourceRef ? 1 : a.key.localeCompare(b.key),
    ),
  }));
}

/** The path below a folder: the folder joined with the name, the name alone at the root. */
export function joinPath(folder: string, name: string): string {
  const f = folder.replace(/^\/+|(?<!\/)\/+$/g, '');
  return f === '' ? name : `${f}/${name}`;
}

/** A typed folder as the API takes it: no slash at either end, no empty segment. */
export function cleanFolder(text: string): string {
  return text
    .split('/')
    .filter((s) => s !== '')
    .join('/');
}

/** What the report shows of a result: the counts, the versions, the refused items and the items left out. */
export interface CopyReport {
  readonly files: number;
  readonly folders: number;
  readonly unchanged: number;
  readonly bytes: number;
  readonly versions: readonly CopyVersionResult[];
  readonly refused: readonly CopyMessage[];
  /** The items no unit took (`not_in_a_version`, `generated_item`): left out by design, not refused. */
  readonly leftOut: number;
  /** The source's files and folders the reader may not read: counted, never named (R-STOR-019). */
  readonly unreadable: number;
}

/** The report of a copy's result. */
export function reportOf(result: CopyResult): CopyReport {
  return {
    files: result.files,
    folders: result.folders,
    unchanged: result.unchanged,
    bytes: result.bytes,
    versions: result.versions,
    refused: result.messages.filter((m) => m.level === 'error'),
    leftOut: result.messages.filter((m) => m.level === 'info').length,
    unreadable: result.unreadable,
  };
}

/**
 * The refusals the same request passes in a moment (Q-UI-2414): the server has queued what the copy waits for, a remote's description of
 * the version (`not_described_yet`, formats/npm.md Q-NPM-133) or the source's check of a file, for which a download waits and a copy does
 * not (storage.md Q-STOR-865). The status of the first is 409, which `refusedAsAsked` of error-notice.ts does not count
 * as a refusal as asked (Q-UI-2409), so the dialog offers the copy again as the notice offers Retry. A refusal over a request to the
 * upstream that failed (`pypi_page_stale`), or one that waits for a person (`go_not_cached`), is not one: the copy may only refuse again.
 */
const PASSES_IN_A_MOMENT: ReadonlySet<string> = new Set<CopyCode>([
  'not_described_yet',
  'malware_check_pending',
  'signature_check_pending',
  'unavailable',
]);

/** A refusal of this code passes in a moment (`PASSES_IN_A_MOMENT`). */
export function waitsAMoment(code: string | undefined): boolean {
  return PASSES_IN_A_MOMENT.has(code ?? '');
}

/** The report refused something that the same run passes in a moment (`PASSES_IN_A_MOMENT`). */
export function passesInAMoment(r: CopyReport): boolean {
  return r.refused.some((m) => waitsAMoment(m.code)) || r.versions.some((v) => v.outcome === 'refused' && waitsAMoment(v.code));
}

/**
 * What became of a version in the report's line (Q-UI-2415): a refusal that passes in a moment is `not-yet`, said in the text's colour,
 * since nothing is wrong and the same copy passes; any other refusal is `refused`, in the error's colour.
 */
export type VersionOutcome = 'done' | 'unchanged' | 'refused' | 'not-yet';

export function outcomeOf(v: CopyVersionResult): VersionOutcome {
  return v.outcome === 'refused' && waitsAMoment(v.code) ? 'not-yet' : v.outcome;
}

/** The word of a version's line: what the dry run would do (`dry`) or what the run did, of a copy or a move. */
export function outcomeText(v: CopyVersionResult, dry: boolean, move: boolean): string {
  switch (outcomeOf(v)) {
    case 'refused':
      return $localize`:@@copy.outcome.refused:refused`;
    case 'not-yet':
      return $localize`:@@copy.outcome.not-yet:not yet`;
    case 'unchanged':
      return dry ? $localize`:@@copy.outcome.unchanged-dry:is there already` : $localize`:@@copy.outcome.unchanged:was there already`;
    default:
      if (move) return dry ? $localize`:@@copy.outcome.move-dry:will be moved` : $localize`:@@copy.outcome.moved:moved`;
      return dry ? $localize`:@@copy.outcome.copy-dry:will be copied` : $localize`:@@copy.outcome.copied:copied`;
  }
}

/**
 * The report takes nothing and refused something: no file, folder or version would be copied, and at least one was refused (what the
 * target holds already besides is no copy either), none for a reason that passes in a moment. After a dry run that found this the copy
 * itself would only refuse again, so the dialog does not offer it. A move takes what the target holds already as well, since it removes
 * the source, as the run counts it.
 */
export function refusedAll(r: CopyReport, move: boolean): boolean {
  const takes = r.files + r.folders + (move ? r.unchanged : 0) > 0 || r.versions.some((v) => v.outcome === 'done');
  return !takes && !passesInAMoment(r) && (r.refused.length + r.unreadable > 0 || r.versions.some((v) => v.outcome === 'refused'));
}

/** The report shows at most this many versions, groups of refusals or paths of one group; the rest is a count (R-UI-215: nothing scrolls in the dialog). */
export const REPORT_LINES = 5;

/**
 * The versions the report shows, in their order; of more than it has lines for, those it says more of than their outcome (a refusal, a
 * note) first, so that none of them is only counted.
 */
export function shownResults(versions: readonly CopyVersionResult[]): readonly CopyVersionResult[] {
  if (versions.length <= REPORT_LINES) return versions;
  const says = (v: CopyVersionResult) => v.outcome === 'refused' || !!v.notes?.length;
  return [...versions.filter(says), ...versions.filter((v) => !says(v))].slice(0, REPORT_LINES);
}

/** Refused files of one reason: the server's text, the paths shown (relative to the source) and how many more there are. */
export interface RefusedGroup {
  /** The code the files were refused with, which the report says in the reader's language (refusalText). */
  readonly code: string;
  /** The server's text of the first of them, for **Technical details** (R-UI-214). */
  readonly text: string;
  /** The failed fetch they were refused for, if any. */
  readonly fetch?: CopyFetchFailure;
  readonly paths: readonly string[];
  readonly more: number;
}

/**
 * The refused files by reason, in the order of their first message: a copy of a folder refuses many files for one reason, which is said
 * once. Two failed fetches are one reason where their sentence is the same. A path stands relative to the source folder, a copied file by its name.
 */
export function refusedGroups(refused: readonly CopyMessage[], sourcePath: string): RefusedGroup[] {
  const groups = new Map<string, { code: string; text: string; fetch?: CopyFetchFailure; paths: string[] }>();
  for (const m of refused) {
    const key = m.fetch ? `${m.code} ${fetchFailureText(m.fetch)}` : m.code;
    const g = groups.get(key) ?? { code: m.code, text: m.text, fetch: m.fetch, paths: [] };
    const words = storedPathWords(m.path);
    g.paths.push(words !== m.path ? words : m.path.startsWith(`${sourcePath}/`) ? m.path.slice(sourcePath.length + 1) : m.path.slice(m.path.lastIndexOf('/') + 1));
    groups.set(key, g);
  }
  return [...groups.values()].map((g) => ({
    code: g.code,
    text: g.text,
    fetch: g.fetch,
    paths: g.paths.slice(0, REPORT_LINES),
    more: Math.max(0, g.paths.length - REPORT_LINES),
  }));
}

/**
 * A copy's per-item code in the reader's language (storage.md R-STOR-019, Q-UI-2090; R-UI-214: the server's text stands only under
 * **Technical details**): one sentence for every entry of the API's list `CopyCode`. The record is typed over the generated list, so a
 * code the API adds fails the build until it has its sentence; `copy-model.spec.ts` holds that no two codes share one. Built per call,
 * so each sentence is read in the locale the application runs in.
 */
export function copyRefusals(): Record<CopyCode, string> {
  return {
    exists: $localize`:@@copy.refusal.exists:The target holds other content here.`,
    type_conflict: $localize`:@@copy.refusal.type-conflict:The target has a file where a folder would go, or a folder where a file would go.`,
    not_admitted: $localize`:@@copy.refusal.not-admitted:The target's include and exclude patterns do not admit this path.`,
    forbidden: $localize`:@@copy.refusal.forbidden:You do not have the permission this needs.`,
    payload_too_large: $localize`:@@copy.refusal.too-large:It is larger than the files the target takes.`,
    quota_exceeded: $localize`:@@copy.refusal.quota:The target's storage quota would be exceeded.`,
    source_gone: $localize`:@@copy.refusal.source-gone:The source changed while the copy ran.`,
    malware_found: $localize`:@@copy.refusal.malware-found:Malware was found in it, so the source does not hand it out.`,
    malware_not_checked: $localize`:@@copy.refusal.malware-not-checked:It could not be checked for malware; an instance auditor can release it.`,
    malware_check_pending: $localize`:@@copy.refusal.malware-pending:The source is still checking it for malware; try again shortly.`,
    vulnerability_blocked: $localize`:@@copy.refusal.vulnerability-blocked:The source blocks it for a finding; the finding has to be dismissed there first.`,
    vulnerability_data_missing: $localize`:@@copy.refusal.vulnerability-data:The source blocks it until the advisories for its format are imported.`,
    not_allowed_in_repository: $localize`:@@copy.refusal.not-allowed:The source's rules do not deliver it.`,
    signature_not_verified: $localize`:@@copy.refusal.signature:The source hands out only what has a verified signature, and it has none.`,
    signature_check_pending: $localize`:@@copy.refusal.signature-pending:The source is still checking its signature; try again shortly.`,
    unavailable: $localize`:@@copy.refusal.unavailable:The source holds it back for a moment; try again shortly.`,
    content_unavailable: $localize`:@@copy.refusal.content-unavailable:No stored copy of it can be read now. Out of a remote repository, download it once and copy again; otherwise an administrator finds the reason on the storage page.`,
    blob_unreadable: $localize`:@@copy.refusal.blob-unreadable:Every stored copy of it is damaged. A remote repository fetches it again when it is downloaded; otherwise an administrator has to restore it.`,
    shadows_remote_package: $localize`:@@copy.refusal.shadows:A remote repository beside the target serves this package name.`,
    shadow_check_unavailable: $localize`:@@copy.refusal.shadow-check:Whether a remote repository serves this package name could not be checked. Try again later. If it stays so, someone who may manage the target copies it or claims the name.`,
    generated_item: $localize`:@@copy.refusal.generated:The target builds this file itself; a copy never replaces it.`,
    not_in_a_version: $localize`:@@copy.refusal.not-in-a-version:It belongs to no version, so a repository of this format does not take it.`,
    kept_in_source: $localize`:@@copy.refusal.kept-in-source:Another version in the source still uses it, so the move copied it and left it there too.`,
    package_owned_by_other_owner: $localize`:@@copy.refusal.package-owned:The target's package of this name has other owners; one of them or a holder of manage adds you first.`,
    name_reserved: $localize`:@@copy.refusal.name-reserved:The name lies under a reservation of the target; an owner of the reservation or a holder of manage takes it there.`,
    conflict: $localize`:@@copy.refusal.conflict:It conflicts with what the source or the target holds.`,
    not_found: $localize`:@@copy.refusal.not-found:A file it needs is missing in the source.`,
    rename_not_supported: $localize`:@@copy.refusal.rename:This format cannot take it under another name or version.`,
    copy_not_supported: $localize`:@@copy.refusal.copy-not-supported:Its format does not copy it between these two repositories.`,
    invalid_name: $localize`:@@copy.refusal.invalid-name:The name is not one the target's format takes.`,
    invalid_version: $localize`:@@copy.refusal.invalid-version:The version is not one the target's format takes.`,
    not_described_yet: $localize`:@@copy.refusal.not-described-yet:Quader is still reading this version in the source; try again in a moment.`,
    upload_would_be_refused: $localize`:@@copy.refusal.upload-would-be-refused:An upload of one of its files would be refused there too; the technical details say which file and why.`,
    ansible_invalid_version: $localize`:@@copy.refusal.ansible-invalid-version:A collection's version must be a semantic version.`,
    ansible_version_exists: $localize`:@@copy.refusal.ansible-version-exists:The target holds this version of the collection with other content.`,
    ansible_version_tombstoned: $localize`:@@copy.refusal.ansible-version-tombstoned:This version was deleted in the target; its number is not taken again until an administrator allows it.`,
    cargo_name_taken: $localize`:@@copy.refusal.cargo-name-taken:The target holds this crate, or held it, under another spelling of its name.`,
    cargo_version_exists: $localize`:@@copy.refusal.cargo-version-exists:The target holds this crate version with another file, or held it.`,
    composer_invalid_archive: $localize`:@@copy.refusal.composer-invalid-archive:The version's entry would be too large for the package's metadata in the target. The limit is Quader's own; no setting raises it. The technical details name it.`,
    composer_too_many_versions: $localize`:@@copy.refusal.composer-too-many-versions:The target's package holds the most versions its metadata can list.`,
    composer_version_exists: $localize`:@@copy.refusal.composer-version-exists:The target holds this package version with another archive, or held it.`,
    conan_not_cached: $localize`:@@copy.refusal.conan-not-cached:The remote lacks a file of a revision and could not fetch it; copy the folder of a revision it holds whole.`,
    conan_recipe_missing: $localize`:@@copy.refusal.conan-recipe-missing:The target does not hold this binary's recipe revision; copy the folder of the recipe revision with its binaries.`,
    conda_file_exists: $localize`:@@copy.refusal.conda-file-exists:The target holds a file of this name with other content, or in its trash.`,
    conda_name_full: $localize`:@@copy.refusal.conda-name-full:In the target, the package's list in one subdir is full: it holds at most 64\u00a0MiB or 2,000,000\u00a0values. The limit is Quader's own; no setting raises it. Remove builds of the package from the target, or copy into another repository. The technical details name the subdir.`,
    cran_name_taken: $localize`:@@copy.refusal.cran-name-taken:The target holds this R package under another spelling of its name.`,
    cran_version_exists: $localize`:@@copy.refusal.cran-version-exists:The target holds this package version, or one R holds equal, with other content, or in its trash.`,
    deb_distribution_required: $localize`:@@copy.refusal.deb-distribution:The target needs a distribution to put the package in.`,
    deb_filename_conflict: $localize`:@@copy.refusal.deb-filename:The target holds another version of the package under the same file name.`,
    deb_index_full: $localize`:@@copy.refusal.deb-index-full:In the target, the index of the package's suite, component and architecture is full: it holds at most 500,000\u00a0packages or 1\u00a0GiB of package data. The limit is Quader's own; no setting raises it. Remove packages from the target for good (a file in the trash still counts), or copy into another repository. The technical details name the index.`,
    deb_version_exists: $localize`:@@copy.refusal.deb-version-exists:The target holds this package version with other content.`,
    go_not_cached: $localize`:@@copy.refusal.go-not-cached:The source's cache holds only part of this module version; download it through the remote first.`,
    go_not_verified: $localize`:@@copy.refusal.go-not-verified:The source hands out only what the checksum database has verified, and this module version is not. Download it through the remote first. If the remote names no checksum database, set one in its settings before that.`,
    go_path_confused: $localize`:@@copy.refusal.go-path-confused:The target holds a module whose path differs from this one only by case.`,
    go_version_exists: $localize`:@@copy.refusal.go-version-exists:The target holds this module version with other files, or held it.`,
    helm_name_confused: $localize`:@@copy.refusal.helm-name-confused:The target holds a chart whose name differs from this one only by case.`,
    helm_provenance_exists: $localize`:@@copy.refusal.helm-provenance:The target holds a provenance file for this chart version already.`,
    helm_provenance_unavailable: $localize`:@@copy.refusal.helm-provenance-unavailable:Whether this chart is signed is not known: the source could not fetch its provenance file.`,
    helm_version_exists: $localize`:@@copy.refusal.helm-version-exists:The target holds this chart version, or held it with other content.`,
    hex_version_exists: $localize`:@@copy.refusal.hex-version-exists:The target holds this release with another tarball, or in its trash.`,
    maven_file_exists: $localize`:@@copy.refusal.maven-file-exists:The target holds this file with other content, or held it.`,
    version_policy: $localize`:@@copy.refusal.version-policy:The target takes only releases or only snapshots, and this version is of the other kind.`,
    npm_invalid_name: $localize`:@@copy.refusal.npm-invalid-name:The target takes no new package of this name.`,
    npm_version_exists: $localize`:@@copy.refusal.npm-version-exists:The target holds this version with another tarball.`,
    npm_version_unpublished: $localize`:@@copy.refusal.npm-version-unpublished:This version was unpublished in the target; its number is never taken again.`,
    nuget_invalid_id: $localize`:@@copy.refusal.nuget-invalid-id:The target does not take the ID of this package, or of a package it depends on.`,
    nuget_invalid_package: $localize`:@@copy.refusal.nuget-invalid-package:The package breaks a rule that applies to every package in the target.`,
    nuget_invalid_version_range: $localize`:@@copy.refusal.nuget-invalid-version-range:The package names a version range for a dependency that NuGet cannot read.`,
    nuget_symbol_package_exists: $localize`:@@copy.refusal.nuget-symbols:The target holds other symbols for this version.`,
    nuget_version_deleted: $localize`:@@copy.refusal.nuget-version-deleted:This version was deleted in the target; its number is never taken again.`,
    nuget_version_exists: $localize`:@@copy.refusal.nuget-version-exists:The target holds this version already.`,
    nuget_version_reserved: $localize`:@@copy.refusal.nuget-version-reserved:The target keeps this version's number for the package a backup restored.`,
    oci_manifest_unknown: $localize`:@@copy.refusal.oci-manifest-unknown:A manifest the image needs is missing in the source.`,
    oci_name_invalid: $localize`:@@copy.refusal.oci-name-invalid:The image name is not valid in the target.`,
    oci_not_cached: $localize`:@@copy.refusal.not-cached:The source's cache does not hold every part of the image.`,
    oci_referenced: $localize`:@@copy.refusal.oci-referenced:Another image in the source still uses it, so the move cannot take it out of the source.`,
    oci_tag_invalid: $localize`:@@copy.refusal.oci-tag-invalid:The tag is not valid in the target.`,
    oci_unsupported: $localize`:@@copy.refusal.oci-unsupported:The target does not take this kind of image content.`,
    ollama_manifest_invalid: $localize`:@@copy.refusal.ollama-manifest-invalid:The models this list names have more files together than Quader takes in one list, so nothing was copied.`,
    ollama_manifest_unknown: $localize`:@@copy.refusal.ollama-manifest-unknown:A manifest the model needs is missing in the source.`,
    ollama_not_cached: $localize`:@@copy.refusal.ollama-not-cached:The source's cache does not hold every part of the model; pull it through the remote first.`,
    ollama_referenced: $localize`:@@copy.refusal.ollama-referenced:Another model in the source still uses it, so the move cannot take it out of the source.`,
    pub_name_taken: $localize`:@@copy.refusal.pub-name-taken:The target holds this package, or held it, under another spelling of its name.`,
    pub_version_exists: $localize`:@@copy.refusal.pub-version-exists:The target holds this package version with other content, or held it.`,
    pypi_file_exists: $localize`:@@copy.refusal.pypi-file-exists:The target holds a file of this name with other content, or held it.`,
    pypi_page_stale: $localize`:@@copy.refusal.pypi-page-stale:The source's page of this project is out of date and could not be renewed, so whether this release was yanked since is not known.`,
    rubygems_name_taken: $localize`:@@copy.refusal.rubygems-name-taken:The target holds this gem, or held it, under another spelling of its name.`,
    rubygems_version_exists: $localize`:@@copy.refusal.rubygems-version-exists:The target holds this gem version's file with other content, or held it.`,
    terraform_version_deleted: $localize`:@@copy.refusal.terraform-version-deleted:This module or provider version was deleted in the target; its number is never taken again.`,
    terraform_version_exists: $localize`:@@copy.refusal.terraform-version-exists:The target holds this version with other files.`,
    vsx_version_exists: $localize`:@@copy.refusal.vsx-version-exists:The target holds this version of the extension with another file, or held it.`,
  };
}

/**
 * A refusal's sentence: its code's (refusalText), and for a version whose source remote could not fetch a file, what the copy lacks, why
 * the fetch failed and whether copying again can help (Q-STOR-21860). `conan_not_cached` says without a failed fetch what else helps, a
 * revision held whole; with one, the cause and what follows say it. The page `pypi_page_stale` speaks of is stored and out of date
 * (Q-PYPI-7170).
 */
export function refusalOf(code: string | undefined, fetch: CopyFetchFailure | undefined): string {
  if (!fetch) return refusalText(code);
  const lacks =
    code === 'conan_not_cached' ? $localize`:@@copy.fetch.conan:The source lacks a file of a revision and could not fetch it.` : refusalText(code);
  return `${lacks} ${fetchFailureText(fetch, code === 'pypi_page_stale')}`;
}

/** A copy's per-item code in the reader's language; a code outside the API's list (none the server sends) is said generally. */
export function refusalText(code: string | undefined): string {
  const said: Record<string, string> = copyRefusals();
  return code !== undefined && Object.hasOwn(said, code) ? said[code]! : $localize`:@@copy.refusal.other:The target refused it.`;
}

/**
 * What the target's format says of a version it took, or found there already, in the reader's language (formats/go.md Q-GO-16940): one
 * sentence for every entry of the API's list `CopyNoteCode`, held as `copyRefusals` is, but the shadowing check's, whose sentence names
 * repositories (`copyNoteText`). A note is no refusal and counts nowhere.
 */
export function copyNotes(): Record<Exclude<CopyNoteCode, 'shadows_remote'>, string> {
  return {
    go_copied_unverified: $localize`:@@copy.note.go-unverified:No checksum database has verified it, so virtual repositories with this target treat its module as private (GONOSUMDB). To change that, download the version with the go command through a remote whose checksum database holds it, then copy it from there.`,
    go_copied_unverified_not_owner: $localize`:@@copy.note.go-unverified-not-owner:No checksum database has verified it here, so virtual repositories with this target treat its module as private (GONOSUMDB). An owner of the module in the target, or someone who manages the target, can change that by copying the version again from this source.`,
    conan_metadata_missing: $localize`:@@copy.note.conan-metadata:The copy may lack files below metadata/ (build logs, software bills of materials): the source could not read them all from its upstream. The package itself is whole. Copy the version again later to add them.`,
    helm_provenance_unknown: $localize`:@@copy.note.helm-provenance-unknown:The source's upstream no longer lists this version, and its provenance file could not be had there. Whether the chart was signed is not known; the copy has none from the source. If you hold the provenance file, upload it to the target.`,
  };
}

/** The sentence of a note, in the reader's language. */
export function copyNoteText(note: CopyVersionNote, locale: string): string {
  if (note.code === 'shadows_remote') return note.inFront ? inFrontText(note.inFront, locale) : note.text;
  return copyNotes()[note.code];
}

/** A result that needs nothing more said than "done": nothing refused, nothing noted, and nothing left behind that the reader may not read. */
export function clean(result: CopyResult): boolean {
  return !(result.unreadable > 0) && result.messages.every((m) => m.level !== 'error') && result.versions.every((v) => !v.notes?.length);
}
