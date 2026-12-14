import { PackageSummary, PackageVersionRef, PackageVersionSummary } from '../../api/packages-api';
import { PageFetcher, collectAll } from '../../api/pagination';
import { formatTime } from '../../shared/time-format';

/*
 * How a person names a Hugging Face commit (R-UI-283, formats/huggingface.md R-HF-014): never by its hash, which is a fact of the
 * version's Details. Pure functions, so the rule is tested without a screen.
 */

/**
 * A commit's name: the branches and tags that resolve to it now ("main, v1.0"); else the ref it was stored through, which names another
 * commit now ("formerly main"); else its summary and its date ("Upload files, 03.12.2026 10:00", a local commit, R-HF-037); else the
 * upstream's date of the commit ("Commit of 03.12.2026 10:00"); else when the remote stored it. A date is written in the reader's form of
 * a time, to the minute.
 */
export function commitName(
  refs: readonly PackageVersionRef[] | null | undefined,
  committedAt: string | null | undefined,
  storedAt: string | null | undefined,
  summary?: string | null,
): string {
  const current = (refs ?? []).filter((r) => r.kind !== 'former').map((r) => r.name);
  if (current.length > 0) return current.join(', ');
  const former = (refs ?? []).find((r) => r.kind === 'former');
  if (former) return $localize`:@@pkg.commit.formerly:formerly ${former.name}:ref:`;
  const dated = formatTime(committedAt, { part: 'stamp' });
  const said = summary?.trim() ?? '';
  if (said !== '') return dated !== '' ? $localize`:@@pkg.commit.summary:${said}:summary:, ${dated}:date:` : said;
  if (dated !== '') return $localize`:@@pkg.commit.of:Commit of ${dated}:date:`;
  const stored = formatTime(storedAt, { part: 'stamp' });
  return stored !== '' ? $localize`:@@pkg.commit.stored:Commit stored ${stored}:date:` : $localize`:@@pkg.commit.plain:Commit`;
}

/**
 * A commit's keys of its order (formats/huggingface.md Q-HF-55), the first deciding: the upstream's date of the commit, where the remote
 * recorded none the oldest time; then when the remote stored it. A commit's hash orders nothing (R-UI-283).
 */
export function commitKeys(c: { readonly committedAt?: string | null; readonly publishedAt: string }): readonly [number, number] {
  return [c.committedAt ? Date.parse(c.committedAt) : Number.NEGATIVE_INFINITY, Date.parse(c.publishedAt)];
}

/** The newer of two commits first by their keys (commitKeys); two of the same keys keep their order. */
function newerCommitFirst(a: PackageVersionSummary, b: PackageVersionSummary): number {
  const [ka, kb] = [commitKeys(a), commitKeys(b)];
  const i = ka[0] !== kb[0] ? 0 : 1;
  return ka[i] === kb[i] ? 0 : ka[i] > kb[i] ? -1 : 1;
}

/**
 * A model's commits newest first (formats/huggingface.md Q-HF-55), a page at a time, for a list that shows the newest few: every page of
 * the server's list (the format's order, which is the hashes') is read and sorted in the browser, as the package's page does
 * (Q-UI-452); the cursor is the place in that order. The list must ask for `include=refs`, which carries the dates.
 */
export function newestCommitsFirst(fetch: PageFetcher<PackageVersionSummary>): PageFetcher<PackageVersionSummary> {
  return async (cursor, limit) => {
    const all = (await collectAll(fetch)).sort(newerCommitFirst);
    const from = cursor === null ? 0 : Number(cursor);
    const to = from + limit;
    return { items: all.slice(from, to), nextCursor: to < all.length ? String(to) : null };
  };
}

/** The refs of a commit from a version's metadata (`refs`, R-API-029); members of another shape are skipped. */
export function refsOf(metadata: Readonly<Record<string, unknown>> | null | undefined): PackageVersionRef[] {
  const raw = metadata?.['refs'];
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((r: unknown): PackageVersionRef[] => {
    if (typeof r !== 'object' || r === null) return [];
    const { name, kind } = r as Record<string, unknown>;
    if (typeof name !== 'string' || !['branch', 'tag', 'revision', 'former'].includes(kind as string)) return [];
    return [{ name, kind: kind as PackageVersionRef['kind'] }];
  });
}

/**
 * A package's latest version as the lists name it (the cell Latest, the model's page): a model's commit by commitName from the package's
 * `latestRefs` and `latestCommittedAt`, its stored date the row's `updatedAt`; every other format's version as it is written.
 */
export function latestName(p: Pick<PackageSummary, 'latestVersion' | 'latestRefs' | 'latestCommittedAt' | 'updatedAt'>): string {
  return p.latestRefs === undefined ? p.latestVersion : commitName(p.latestRefs, p.latestCommittedAt, p.updatedAt);
}

/** The summary of a local commit from a version's metadata (`summary`, R-HF-037); null where there is none. */
export function summaryOf(metadata: Readonly<Record<string, unknown>> | null | undefined): string | null {
  const s = metadata?.['summary'];
  return typeof s === 'string' && s !== '' ? s : null;
}
