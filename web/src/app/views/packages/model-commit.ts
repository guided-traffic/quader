import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { PackageVersionRef } from '../../api/packages-api';
import { formatSize } from '../../features/packages/format-size';
import { Tooltip } from '../../shared/ui/tooltip';
import { VersionSize } from './version-size';

/*
 * A Hugging Face model's commit in the rows of its page (formats/huggingface.md R-HF-014): the commit by its first twelve hex digits,
 * the branches and tags that resolve to it now, and the size the remote holds of the size its listing declares.
 */

/** The format whose versions are commits with refs and a declared size. */
export const MODEL_FORMAT = 'huggingface';

/** A commit's first twelve hex digits, the form a list shows a hash in (the style guide); anything shorter stands whole. */
export function shortCommit(commit: string): string {
  return /^[0-9a-f]{40}$/.test(commit) ? commit.slice(0, 12) : commit;
}

/** A ref's badge: its class (a branch stands out, a revision that is neither recedes) and the sentence of its tooltip. */
export function refBadge(ref: PackageVersionRef): { readonly cls: string; readonly title: string } {
  switch (ref.kind) {
    case 'branch':
      return {
        cls: 'badge info',
        title: $localize`:@@pkg.ref.branch:Branch “${ref.name}:name:” resolves to this commit now.`,
      };
    case 'tag':
      return {
        cls: 'badge',
        title: $localize`:@@pkg.ref.tag:Tag “${ref.name}:name:” resolves to this commit now.`,
      };
    default:
      return {
        cls: 'badge muted',
        title: $localize`:@@pkg.ref.revision:The revision “${ref.name}:name:” resolved to this commit when a client last asked.`,
      };
  }
}

/**
 * The refs of a commit as badges, in the order the server names them (branches, tags, other revisions, each by name). A name is the
 * upstream's: never translated, cut with an ellipsis where the cell is narrower, the whole in its tooltip. The host is no box of its
 * own: the badges are items of the cell's line beside the commit, as an npm version's tags are.
 */
@Component({
  selector: 'quader-commit-refs',
  imports: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'quader-commit-refs' },
  template: `
    @for (r of badges(); track r.name) {
      <span [class]="r.cls + ' ref'" tabindex="0" [quaderTooltip]="r.title"
        ><span class="name" translate="no">{{ r.name }}</span></span
      >
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .ref {
      display: inline-grid;
      grid-template-columns: minmax(0, max-content);
      max-inline-size: 100%;
      min-inline-size: 0;
    }
    .name {
      overflow: hidden;
      text-overflow: ellipsis;
    }
  `,
})
export class CommitRefs {
  readonly refs = input.required<readonly PackageVersionRef[]>();
  protected readonly badges = computed(() =>
    this.refs().map((r) => ({ name: r.name, ...refBadge(r) })),
  );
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
