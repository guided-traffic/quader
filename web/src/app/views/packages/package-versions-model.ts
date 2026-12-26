import type { ScheduledDeletion } from '../../api/cleanup-api';
import { MalwareSummary } from '../../api/malware-api';
import { PackageDeprecation, PackageVersionRef, PackageVersionSummary, PackageYank } from '../../api/packages-api';
import { SignatureStatus } from '../../api/signatures-api';
import { VulnerabilityGrade } from '../../api/vulnerabilities-api';
import { SortDirection, TableSort, sortValue } from '../../shared/ui/data-table';
import { gradeRank } from '../../shared/vulnerability/grade-words';
import type { Arrival } from '../repositories/content-shape';
import { splitCommitTags } from '../../shared/commit-tag';
import { commitKeys } from './commit-name';

/*
 * The versions table of a package page (R-UI-110): one row per version (for an image one row per image, its tags as the leading
 * version and its aliases, Q-UI-1130), searched, sorted and paged in the browser over the complete list the page reads once (Q-UI-452).
 * Pure functions, so the rules are tested without a screen.
 */

/** One row of the table: the version, the facts the owner named and what the row's badges need. */
export interface VersionRow {
  readonly version: string;
  readonly prerelease: boolean;
  readonly publishedAt: string;
  /** How it came to the repository whose date `publishedAt` is (storage.md Q-STOR-797): the word of that date (Q-UI-2140). */
  readonly arrivedBy: Arrival;
  /** Its size; null when it is not known (R-API-080). */
  readonly sizeBytes: number | null;
  /** The size counts only the parts the repositories hold: the platforms of an image index fetched so far (Q-OCI-221). */
  readonly sizePartial: boolean;
  /** When a client last fetched it (R-API-065, R-API-079); null when none did. */
  readonly lastDownloadedAt: string | null;
  /** How often clients fetched it through the repositories the reader may read (R-API-079): under its last download (R-UI-222). */
  readonly downloadCount: number;
  /** The content's digest of a row of a list by content (an image's manifest, Q-API-432): under its tags (R-UI-222); null else. */
  readonly digest: string | null;
  /** The qualified names of the repositories that hold it and that the reader may read. */
  readonly repositories: readonly string[];
  /** The distribution tags that point at it (npm `latest`, `next`), in the order of the package's tags (Q-UI-453). */
  readonly tags: readonly string[];
  /** Its grade, the worst of its repositories (R-VULN-038); null when the reader gets no grades (Q-VULN-158). */
  readonly grade: VulnerabilityGrade | null;
  /** Its place in the format's version order, 0 the highest: the sort by version without the format's rules in the browser. */
  readonly order: number;
  /** Its state from the format's metadata (`include=state`: the ClamAV definitions, R-UI-194); null for a format without one. */
  readonly state: string | null;
  /** The repositories in which it is current (`state` `current`, formats/cran.md H-4660); empty for any other state. */
  readonly currentIn: readonly string[];
  /** The badge of its signatures (R-SIG-035), the member of the row; null while the signatures are off. */
  readonly signatures: SignatureStatus | null;
  /**
   * For a row of a list by content (an image, Q-API-432): the other versions that name its content (the image's other tags), in the
   * list's order; null for a list of versions.
   */
  readonly aliases: readonly string[] | null;
  /** The answer names 100 aliases and the content has more. */
  readonly aliasesMore: boolean;
  /** Its deprecation, its own or its package's (R-API-085); null for none. */
  readonly deprecation: PackageDeprecation | null;
  /** Its yank (PEP 592, R-API-085); null for none. */
  readonly yanked: PackageYank | null;
  /** The format hides it from its search and serves it by its number (NuGet, R-NUGET-006). */
  readonly unlisted: boolean;
  /** When a remote learned that its upstream no longer offers it, every remote that holds it (R-REPO-079); null while one offers it. */
  readonly upstreamGone: { readonly at: string } | null;
  /** Its malware state, its worst stored part's (R-MAL-039); null while the scanning is off. */
  readonly malware: MalwareSummary | null;
  /** The mark of a cleanup rule that scheduled it for deletion (storage.md R-STOR-041); null for none. */
  readonly cleanup: ScheduledDeletion | null;
  /**
   * The branches, tags and other revisions that resolve to it now (a Hugging Face commit, `include=refs`, formats/huggingface.md
   * R-HF-014), branches first; empty for a format without them.
   */
  readonly refs: readonly PackageVersionRef[];
  /** When the upstream says it was committed (a Hugging Face commit, `include=refs`); null when not known. */
  readonly committedAt: string | null;
  /** The summary of a local commit (a Hugging Face commit, `include=refs`, R-HF-037): its name where no branch or tag names it. */
  readonly commitSummary: string | null;
  /** The size its listing declares, of which `sizeBytes` is held (a Hugging Face commit, `include=declaredSize`); null when not known. */
  readonly declaredSizeBytes: number | null;
  /** The platforms of its files, `ruby` for a pure gem (a gem, `include=platforms`, formats/rubygems.md R-GEMS-024); empty for none. */
  readonly platforms: readonly string[];
}

/** The sortable columns, by the name the address carries (`?sort=-published`). */
export const VERSION_SORT_COLUMNS = ['version', 'vulnerabilities', 'published', 'fetched'] as const;
/**
 * The sortable columns of a model's commits (formats/huggingface.md Q-HF-55): no sort by the commit, whose order is its hash's (R-UI-283);
 * `committed`, the upstream's date of the commit, in its place.
 */
export const COMMIT_SORT_COLUMNS = ['committed', 'vulnerabilities', 'published', 'fetched'] as const;
export type VersionSortColumn = (typeof VERSION_SORT_COLUMNS)[number] | (typeof COMMIT_SORT_COLUMNS)[number];

/** The table opens on the highest version first (Q-UI-452). */
export const DEFAULT_VERSION_SORT: TableSort<VersionSortColumn> = { column: 'version', direction: 'desc' };
/** A model's commits open on the newest commit first, by the upstream's date (formats/huggingface.md Q-HF-55). */
export const DEFAULT_COMMIT_SORT: TableSort<VersionSortColumn> = { column: 'committed', direction: 'desc' };

/** How many rows the table shows at first and adds with each **Show more** (Q-UI-452). */
export const VERSION_PAGE = 50;

/**
 * The rows of the versions in the server's version order (`sort=-version`, newest first), with the grades of the package report and
 * the distribution tags of the package. A version without a grade in the report has none.
 */
export function versionRows(
  versions: readonly PackageVersionSummary[],
  grades: ReadonlyMap<string, VulnerabilityGrade>,
  distTags: readonly (readonly [string, string])[],
): VersionRow[] {
  return versions.map((v, order) => ({
    version: v.version,
    prerelease: v.prerelease,
    publishedAt: v.publishedAt,
    arrivedBy: v.arrivedBy,
    sizeBytes: v.sizeBytes ?? null,
    sizePartial: v.sizePartial ?? false,
    lastDownloadedAt: v.lastDownloadedAt ?? null,
    downloadCount: v.downloadCount ?? 0,
    digest: v.digest ?? null,
    repositories: v.repositories,
    tags: distTags.filter(([, target]) => target === v.version).map(([tag]) => tag),
    grade: grades.get(v.version) ?? null,
    order,
    state: v.state ?? null,
    currentIn: v.currentIn ?? [],
    signatures: v.signatures ?? null,
    aliases: v.aliases ?? null,
    aliasesMore: v.aliasesMore ?? false,
    deprecation: v.deprecation ?? null,
    yanked: v.yanked ?? null,
    unlisted: v.unlisted ?? false,
    upstreamGone: v.upstreamGone ?? null,
    malware: v.malware ?? null,
    cleanup: v.cleanup ?? null,
    refs: v.refs ?? [],
    committedAt: v.committedAt ?? null,
    commitSummary: v.commitSummary ?? null,
    declaredSizeBytes: v.declaredSizeBytes ?? null,
    platforms: v.platforms ?? [],
  }));
}

/**
 * The sort of the address: `version`, `-published`, …, of a model's commits (`commits`) `committed`, …; anything else is the default,
 * the highest version first or a model's newest commit first.
 */
export function parseVersionSort(raw: string | null | undefined, commits = false): TableSort<VersionSortColumn> {
  const desc = raw?.startsWith('-') ?? false;
  const column = desc ? raw!.slice(1) : (raw ?? '');
  const known = (commits ? COMMIT_SORT_COLUMNS : VERSION_SORT_COLUMNS).find((c) => c === column);
  if (!known) return commits ? DEFAULT_COMMIT_SORT : DEFAULT_VERSION_SORT;
  return { column: known, direction: desc ? 'desc' : 'asc' };
}

/** The address's form of a sort; null for the default, which the address leaves out. */
export function versionSortParam(sort: TableSort<VersionSortColumn>, commits = false): string | null {
  const fallback = commits ? DEFAULT_COMMIT_SORT : DEFAULT_VERSION_SORT;
  if (sort.column === fallback.column && sort.direction === fallback.direction) return null;
  return sortValue(sort);
}

/**
 * The rows whose version, one of whose distribution tags, one of whose aliases or one of whose refs holds the text, case-insensitive:
 * `4.0` finds every 4.0.x, `rc` the release candidates, `latest` the version the tag points at, an image by any of its tags
 * (`sha-5ccf`, Q-UI-1130) and a model's commit by its branch (`main`, formats/huggingface.md R-HF-014).
 */
export function filterVersions(rows: readonly VersionRow[], text: string): readonly VersionRow[] {
  const needle = text.trim().toLowerCase();
  if (needle === '') return rows;
  const holds = (t: string): boolean => t.toLowerCase().includes(needle);
  return rows.filter((r) => holds(r.version) || r.tags.some(holds) || (r.aliases ?? []).some(holds) || r.refs.some((ref) => holds(ref.name)));
}

/** A row's keys of a column, the first deciding. */
function keys(r: VersionRow, column: VersionSortColumn): readonly number[] {
  switch (column) {
    case 'vulnerabilities':
      return [gradeRank(r.grade)];
    case 'published':
      return [Date.parse(r.publishedAt)];
    case 'fetched':
      // Never downloaded sorts as the oldest time: last when the newest come first.
      return [r.lastDownloadedAt === null ? Number.NEGATIVE_INFINITY : Date.parse(r.lastDownloadedAt)];
    case 'committed':
      return commitKeys(r);
    default:
      // The version order: a lower place is a higher version.
      return [-r.order];
  }
}

/**
 * The rows in the order of the sort. Equal keys keep the version order, the highest version first, whatever the direction:
 * a sort by grade lists the versions of one grade newest first.
 */
export function sortVersions(rows: readonly VersionRow[], sort: TableSort<VersionSortColumn>): VersionRow[] {
  const sign = (d: SortDirection): number => (d === 'desc' ? -1 : 1);
  return [...rows].sort((a, b) => {
    const ka = keys(a, sort.column);
    const kb = keys(b, sort.column);
    for (let i = 0; i < ka.length; i++) {
      if (ka[i] !== kb[i]) return ka[i]! < kb[i]! ? -sign(sort.direction) : sign(sort.direction);
    }
    return a.order - b.order;
  });
}

/**
 * The rows of an image's list apart by what names them, each part in the order given (Q-UI-2395, the owner's word of 2026-12-26): the
 * images a name names, and those only commit tags name (formats/oci.md Q-OCI-356). A list of versions (`aliases` null) names every row.
 */
export function splitCommitBuilds(rows: readonly VersionRow[]): { readonly named: readonly VersionRow[]; readonly commits: readonly VersionRow[] } {
  const named: VersionRow[] = [];
  const commits: VersionRow[] = [];
  for (const r of rows) {
    const byName = r.aliases === null || splitCommitTags([r.version, ...r.aliases]).named.length > 0;
    (byName ? named : commits).push(r);
  }
  return { named, commits };
}

/**
 * Whether the rows differ in the repositories that hold them: the column **Repositories** appears only then, since a column with the
 * same value in every row tells no row from another (Q-UI-457).
 */
export function repositoriesDiffer(rows: readonly VersionRow[]): boolean {
  const first = rows[0]?.repositories.join('\n');
  return rows.some((r) => r.repositories.join('\n') !== first);
}

/** The key of a repository in the reader's project, else its qualified name: the cell of the column **Repositories**. */
export function repositoryLabel(qualified: string, project: string): string {
  return qualified.startsWith(`${project}/`) ? qualified.slice(project.length + 1) : qualified;
}

/** The distribution tags of a version's metadata (npm `distTags`, tag to version), in their order; empty for other formats. */
export function distTagsOf(metadata: Record<string, unknown> | undefined): (readonly [string, string])[] {
  const raw = metadata?.['distTags'];
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) return [];
  return Object.entries(raw).flatMap(([tag, v]): (readonly [string, string])[] => (typeof v === 'string' ? [[tag, v]] : []));
}
