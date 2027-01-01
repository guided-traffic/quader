import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import type { Moved } from './package-moved';
import { formatSize } from '../../features/packages/format-size';
import { VersionSize } from './version-size';
import { SortableColumn } from '../../shared/ui/data-table';

/*
 * A Hugging Face model's or dataset's commit in the rows of its page (formats/huggingface.md R-HF-014, R-HF-049): named by commit-name.ts,
 * never by its hash (R-UI-283), with the size the remote holds of the size its listing declares; a dataset told from a model by its name.
 */

/** The format whose versions are commits with refs and a declared size. */
export const MODEL_FORMAT = 'huggingface';

/**
 * The kind of a Hugging Face dataset (formats/huggingface.md R-HF-049, Q-HF-145, Q-HF-152): read from its package name, which begins with
 * `datasets/` as no model's does; a version's commands name it with this kind and its Hub ID.
 */
export const DATASET_KIND = 'dataset';
/** What the package name of a dataset begins with. */
export const DATASET_PREFIX = 'datasets/';

/** Whether a package is a Hugging Face dataset: a package of the format whose name begins with `datasets/` (Q-HF-145). */
export function isDataset(format: string | null | undefined, name: string | null | undefined): boolean {
  return format === MODEL_FORMAT && (name ?? '').startsWith(DATASET_PREFIX);
}

/** The ID a client names a Hugging Face package by: a dataset's without `datasets/` (`acme/tickets`), a model's as it is. */
export function hubId(format: string, name: string): string {
  return isDataset(format, name) ? name.slice(DATASET_PREFIX.length) : name;
}

/** The kind of a Hugging Face package a version's commands ask for (Q-HF-152): `dataset` for a dataset, null for a model or another format. */
export function hubKind(format: string, name: string): string | null {
  return isDataset(format, name) ? DATASET_KIND : null;
}

/**
 * Where a package its upstream renamed went (`metadata.movedTo`, formats/huggingface.md R-HF-014): the current Hub ID, and the name of its
 * package, which for a dataset begins with `datasets/`; null for a package that has its name.
 */
export function modelMove(metadata: Readonly<Record<string, unknown>> | null | undefined, format: string, name: string): Moved | null {
  const id = metadata?.['movedTo'];
  if (format !== MODEL_FORMAT || typeof id !== 'string' || id === '') return null;
  return { name: isDataset(format, name) ? DATASET_PREFIX + id : id, coordinates: id, message: '' };
}

/** The size category of a dataset's card (`metadata.sizeCategory`, the Hub's `10K<n<100K`), as its bounds of rows. */
interface RowBounds {
  readonly from: number | null;
  readonly to: number | null;
}

/** The Hub's abbreviations of a size category's bounds. */
const SCALE: Readonly<Record<string, number>> = { K: 1e3, M: 1e6, B: 1e9, T: 1e12 };

/** The bounds of the Hub's size category (formats/huggingface.md R-HF-047): `n<1K`, `1K<n<10K`, …, `n>1T`; null for another value. */
function rowBounds(category: string): RowBounds | null {
  const bound = (v: string): number | null => {
    const m = /^(\d+)([KMBT])$/.exec(v);
    return m ? Number(m[1]) * SCALE[m[2]!]! : null;
  };
  let m = /^n<(\w+)$/.exec(category);
  if (m) return bound(m[1]!) === null ? null : { from: null, to: bound(m[1]!) };
  m = /^n>(\w+)$/.exec(category);
  if (m) return bound(m[1]!) === null ? null : { from: bound(m[1]!), to: null };
  m = /^(\w+)<n<(\w+)$/.exec(category);
  if (!m) return null;
  const [from, to] = [bound(m[1]!), bound(m[2]!)];
  return from !== null && to !== null && from < to ? { from, to } : null;
}

/**
 * The words of a dataset's rows (formats/huggingface.md R-HF-047, R-HF-049), from the Hub's size category: "fewer than 1K", "10K–100K",
 * "more than 1T", each number in the reader's short form (German writes "10.000–100.000" and "1 Mrd."); null for a value outside the
 * Hub's set.
 */
export function rowsText(category: unknown): string | null {
  if (typeof category !== 'string') return null;
  const b = rowBounds(category);
  if (!b) return null;
  const short = new Intl.NumberFormat((typeof $localize !== 'undefined' && $localize.locale) || 'en-US', { notation: 'compact' });
  if (b.from === null) return $localize`:@@pkg.rows.fewer:fewer than ${short.format(b.to!)}:count:`;
  if (b.to === null) return $localize`:@@pkg.rows.more:more than ${short.format(b.from)}:count:`;
  return `${short.format(b.from)}\u2013${short.format(b.to)}`;
}

/**
 * The column of a commit's date in a list of a model's commits (formats/huggingface.md Q-HF-55): the upstream's date of the commit, which
 * orders the list, newest first; `sortable` where the list sorts.
 */
export function committedColumn(sortable = true): SortableColumn<'committed'> {
  return {
    id: 'committed',
    label: $localize`:@@pkg.commit.committed:Committed`,
    help: $localize`:@@pkg.help.committed:When the commit was made, as Hugging Face dates it. None for a commit whose date the repository did not record.`,
    sortable,
  };
}

/** What the size line says of a commit: the size held alone, or the size held of the declared size while some of it is not stored. */
export function heldText(held: number | null, declared: number | null): string | null {
  if (held === null || declared === null || held >= declared) return null;
  return $localize`:@@pkg.size.held-of:${formatSize(held)}:held: of ${formatSize(declared)}:declared:`;
}

/**
 * The size a remote holds of a commit (formats/huggingface.md R-HF-014): "1.2 GiB of 4.5 GiB" while files of its listing are not
 * stored, with a title in bytes that says so; the size alone once every file is, or while the listing is not stored.
 */
@Component({
  selector: 'quader-held-size',
  imports: [VersionSize],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (text(); as t) {
      <span class="nowrap" [attr.title]="title()">{{ t }}</span>
    } @else {
      <quader-version-size [bytes]="held()" />
    }
  `,
  styles: `
    .nowrap {
      white-space: nowrap;
    }
  `,
})
export class HeldSize {
  /** The size of the files stored; null when not known. */
  readonly held = input.required<number | null>();
  /** The size the commit's listing declares; null when the listing is not stored. */
  readonly declared = input.required<number | null>();
  protected readonly text = computed(() => heldText(this.held(), this.declared()));
  protected readonly title = computed(
    () =>
      $localize`:@@pkg.size.held-title:${this.held() ?? 0}:held:\u00a0B of ${this.declared() ?? 0}:declared:\u00a0B are stored: a file is stored once a client or a background download fetched it.`,
  );
}
