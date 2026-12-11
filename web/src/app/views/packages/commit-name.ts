import { PackageSummary, PackageVersionRef } from '../../api/packages-api';
import { formatTime } from '../../shared/time-format';

/*
 * How a person names a Hugging Face commit (R-UI-283, formats/huggingface.md R-HF-014): never by its hash, which is a fact of the
 * version's Details. Pure functions, so the rule is tested without a screen.
 */

/**
 * A commit's name: the branches and tags that resolve to it now ("main, v1.0"); else the ref it was stored through, which names another
 * commit now ("formerly main"); else the upstream's date of the commit ("Commit of 03.12.2026 10:00"); else when the remote stored it.
 * A date is written in the reader's form of a time, to the minute.
 */
export function commitName(
  refs: readonly PackageVersionRef[] | null | undefined,
  committedAt: string | null | undefined,
  storedAt: string | null | undefined,
): string {
  const current = (refs ?? []).filter((r) => r.kind !== 'former').map((r) => r.name);
  if (current.length > 0) return current.join(', ');
  const former = (refs ?? []).find((r) => r.kind === 'former');
  if (former) return $localize`:@@pkg.commit.formerly:formerly ${former.name}:ref:`;
  const dated = formatTime(committedAt, { part: 'stamp' });
  if (dated !== '') return $localize`:@@pkg.commit.of:Commit of ${dated}:date:`;
  const stored = formatTime(storedAt, { part: 'stamp' });
  return stored !== '' ? $localize`:@@pkg.commit.stored:Commit stored ${stored}:date:` : $localize`:@@pkg.commit.plain:Commit`;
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
