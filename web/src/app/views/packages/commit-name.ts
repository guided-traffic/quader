import { PackageSummary, PackageVersionRef, PackageVersionSummary } from '../../api/packages-api';
import { PageFetcher, collectList } from '../../api/pagination';
import { commitTagName, imageTitle, isCommitTag } from '../../shared/commit-tag';
import { withoutDirectionMarks } from '../../shared/direction-marks';
import { formatTime, isToday, stampParts } from '../../shared/time-format';
import { MODEL_FORMAT } from './model-commit';

/*
 * How a person names a Hugging Face commit (R-UI-283, formats/huggingface.md R-HF-014): never by its hash, which is a fact of the
 * version's Details. Pure functions, so the rule is tested without a screen.
 */

/**
 * A commit's name in its parts (R-UI-283, formats/huggingface.md R-HF-014): the words before its time, the time ("03.12.2026 10:00", ''
 * where the name holds none) with the moment it writes (`at`), and the words after it. A list writes the time as one `<time>`, which no
 * line breaks inside, so a long summary wraps before it and never pushes it out or splits it.
 */
export interface CommitName {
  readonly before: string;
  readonly time: string;
  readonly at: string;
  readonly after: string;
}

/** A name whose time stands where `sentence` puts it, as stampParts splits it; `at` is the moment the time writes. */
function timed(at: string, sentence: (time: string) => string, now: number): CommitName {
  const p = stampParts(at, sentence, { now });
  return { before: p.before, time: p.stamp, at, after: p.after };
}

/** Whether a value is a time the formatter can write: a name holds its time only then. */
const hasTime = (at: string | null | undefined): at is string => formatTime(at, { part: 'date' }) !== '';

const plain = (name: string): CommitName => ({ before: name, time: '', at: '', after: '' });

/** The branch of the Hub's converter of a dataset (formats/huggingface.md Q-HF-142): `refs/convert/parquet`. */
const CONVERT = 'refs/convert/';

/**
 * A ref as a person names it (formats/huggingface.md R-HF-049): a convert ref by its convert, "parquet conversion" for
 * `refs/convert/parquet`; every other ref by its name. The name is the upstream's or a client's, so it is shown in the order of its
 * characters, without the invisible ones that change it, as a file's path is (R-HF-014); a client's command names the commit.
 */
export function refName(written: string): string {
  const name = withoutDirectionMarks(written);
  return name.startsWith(CONVERT) && name.length > CONVERT.length
    ? $localize`:@@pkg.commit.convert:${name.slice(CONVERT.length)}:convert: conversion`
    : name;
}

/**
 * A commit's name: the branches and tags that resolve to it now ("main, v1.0"; a dataset's convert ref by its convert, "parquet
 * conversion"); else the ref it was stored through, which names another commit now ("formerly main"); else its summary and its date
 * ("Upload files, 03.12.2026 10:00", a local commit, R-HF-037); else the upstream's date of the commit ("Commit from 03.12.2026 10:00",
 * German "Commit vom …" and on the reader's today "Commit von heute 10:00 Uhr", formats/huggingface.md Q-HF-183); else when the remote
 * stored it. A date is written in the reader's form of a time, to the minute, today's word in lower case after the sentence's words
 * (Q-UI-2419). `now` is the time it is, the clock's by default, read once so the words and the time agree at midnight.
 */
export function commitParts(
  refs: readonly PackageVersionRef[] | null | undefined,
  committedAt: string | null | undefined,
  storedAt: string | null | undefined,
  summary?: string | null,
  now: number = Date.now(),
): CommitName {
  const current = (refs ?? []).filter((r) => r.kind !== 'former').map((r) => refName(r.name));
  if (current.length > 0) return plain(current.join(', '));
  const former = (refs ?? []).find((r) => r.kind === 'former');
  if (former) return plain($localize`:@@pkg.commit.formerly:formerly ${refName(former.name)}:ref:`);
  const said = summary?.trim() ?? '';
  // `dated` and `stored` are the names a translation shows for the time.
  if (hasTime(committedAt)) {
    const today = isToday(committedAt, { now });
    const sentence = (dated: string): string => {
      if (said !== '') return $localize`:@@pkg.commit.summary:${said}:summary:, ${dated}:date:`;
      return today ? $localize`:@@pkg.commit.today:Commit from ${dated}:today:` : commitFrom(dated);
    };
    return timed(committedAt, sentence, now);
  }
  if (said !== '') return plain(said);
  if (!hasTime(storedAt)) return plain(plainCommit());
  return timed(storedAt, (stored) => $localize`:@@pkg.commit.stored:Commit stored ${stored}:date:`, now);
}

const commitFrom = (dated: string): string => $localize`:@@pkg.commit.of:Commit from ${dated}:date:`;
const plainCommit = (): string => $localize`:@@pkg.commit.plain:Commit`;

/**
 * A deleted commit's name in the trash can (R-UI-283): by its time in full, "Commit from 02.01.2027 04:25:33 (Sat.)", also on the
 * reader's today, since its branches may name another commit now and two commits of one minute stand there beside each other; "Commit"
 * without a time.
 */
export function deletedCommitName(committedAt: string | null | undefined): string {
  return hasTime(committedAt) ? commitFrom(formatTime(committedAt)) : plainCommit();
}

/** A commit's name as one text (commitParts): a title, a cell of another list, a report. */
export function commitName(
  refs: readonly PackageVersionRef[] | null | undefined,
  committedAt: string | null | undefined,
  storedAt: string | null | undefined,
  summary?: string | null,
): string {
  const n = commitParts(refs, committedAt, storedAt, summary);
  return n.before + n.time + n.after;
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
    const { items, leftOut } = await collectList(fetch);
    const all = items.sort(newerCommitFirst);
    const from = cursor === null ? 0 : Number(cursor);
    const to = from + limit;
    return { items: all.slice(from, to), nextCursor: to < all.length ? String(to) : null, leftOut };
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
 * `latestRefs` and `latestCommittedAt`, its stored date the row's `updatedAt`; an image's tag that is a hash as "Commit tag", whose time
 * stands under it (formats/oci.md Q-OCI-356); every other version as it is written.
 */
export function latestName(p: Pick<PackageSummary, 'format' | 'latestVersion' | 'latestRefs' | 'latestCommittedAt' | 'updatedAt'>): string {
  if (p.latestRefs !== undefined) return commitName(p.latestRefs, p.latestCommittedAt, p.updatedAt);
  return p.format === 'oci' && isCommitTag(p.latestVersion) ? commitTagName() : p.latestVersion;
}

/**
 * A version of a list's row as a reader names it (R-UI-283), for the name of a control of the row that the row's cell shows in its parts
 * (the button of the version's commands, "main: Download"): a model's commit by commitName, an OCI artifact by its first tag that is a
 * name, else "Commit tag" (imageTitle), every other version as it is written.
 */
export function rowVersionName(
  format: string,
  v: {
    readonly version: string;
    readonly aliases?: readonly string[] | null;
    readonly refs?: readonly PackageVersionRef[] | null;
    readonly committedAt?: string | null;
    readonly publishedAt?: string | null;
    readonly commitSummary?: string | null;
  },
): string {
  if (format === MODEL_FORMAT) return commitName(v.refs, v.committedAt, v.publishedAt, v.commitSummary);
  return format === 'oci' ? imageTitle(v) : v.version;
}

/** The summary of a local commit from a version's metadata (`summary`, R-HF-037); null where there is none. */
export function summaryOf(metadata: Readonly<Record<string, unknown>> | null | undefined): string | null {
  const s = metadata?.['summary'];
  return typeof s === 'string' && s !== '' ? s : null;
}
