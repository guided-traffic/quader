import { ChangeDetectionStrategy, Component, computed, input, model } from '@angular/core';
import { formatCount } from '../../shared/format-count';
import { Disclosure } from '../../shared/ui/disclosure';
import { Count } from '../../shared/ui/figure';

/**
 * The section **Commit tags** under a list of an image's versions (R-UI-283, Q-UI-2395): what only the hash of a commit names is a detail
 * of the list, so it stands behind one row with its count, closed at first, below what a name names. The list itself, a table of the
 * columns of the one above, is the content. The tab Upstream lists tags (`tags`), a package's page images (`images`).
 */
@Component({
  selector: 'quader-commit-tags-section',
  imports: [Disclosure],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<quader-disclosure [heading]="heading" [hint]="hint()" [count]="shownCount()" [(expanded)]="expanded"><ng-content /></quader-disclosure>`,
  styles: `
    /* Its rule is the last row's of the table above it, one line and not two. */
    :host {
      display: block;
      margin-block-start: -1px;
    }
  `,
})
export class CommitTagsSection {
  /** How many entries the whole list has, not only those shown. */
  readonly count = input.required<number>();
  /** What an entry is: a tag, or an image, which several commit tags may name. */
  readonly entries = input.required<'tags' | 'images'>();
  readonly expanded = model(false);

  protected readonly heading = commitTagsHeading();
  protected readonly hint = computed(() =>
    this.entries() === 'tags'
      ? $localize`:@@upstream.versions.commit-tags-hint:Tags named by the hash of a commit. Each hash opens from the button at the end of its line.`
      : $localize`:@@pkg.ver.commit-tags-hint:Images that only the hash of a commit names. Each hash opens from the button beside the size.`,
  );
  /** The number beside the heading with what it counts (R-UI-300). */
  protected readonly shownCount = computed<Count>(() => {
    const n = this.count();
    return { value: n, tip: this.entries() === 'tags' ? tagsText(n) : imagesText(n) };
  });
}

/** The section's heading, which names its table too. */
export function commitTagsHeading(): string {
  return $localize`:@@upstream.versions.commit-tags:Commit tags`;
}

function tagsText(n: number): string {
  return n === 1
    ? $localize`:@@upstream.versions.commit-tags-count-one:1\u00a0tag named by the hash of a commit`
    : $localize`:@@upstream.versions.commit-tags-count:${formatCount(n)}:count:\u00a0tags named by the hash of a commit`;
}

function imagesText(n: number): string {
  return n === 1
    ? $localize`:@@pkg.ver.commit-tags-count-one:1\u00a0image named only by the hash of a commit`
    : $localize`:@@pkg.ver.commit-tags-count:${formatCount(n)}:count:\u00a0images named only by the hash of a commit`;
}
