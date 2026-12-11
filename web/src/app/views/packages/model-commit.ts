import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { formatSize } from '../../features/packages/format-size';
import { VersionSize } from './version-size';
import { TableColumn } from '../../shared/ui/data-table';

/*
 * A Hugging Face model's commit in the rows of its page (formats/huggingface.md R-HF-014): named by commit-name.ts, never by its hash
 * (R-UI-283), with the size the remote holds of the size its listing declares.
 */

/** The format whose versions are commits with refs and a declared size. */
export const MODEL_FORMAT = 'huggingface';

/**
 * The column of a commit's date in a list of a model's commits (formats/huggingface.md Q-HF-55): the upstream's date of the commit, which
 * orders the list, newest first; `sortable` where the list sorts.
 */
export function committedColumn(sortable = true): TableColumn {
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
