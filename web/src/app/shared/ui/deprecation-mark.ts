import { Component, computed, input } from '@angular/core';
import { formatTime } from '../time-format';

/** What a mark needs of a deprecation (R-API-085): its scope and its message; `true` where a list knows only that there is one. */
export interface DeprecationLike {
  readonly scope?: 'version' | 'package';
  readonly message?: string;
}

/** What a mark needs of a yank (R-API-085): its reason; `true` where a list knows only that there is one. */
export interface YankLike {
  readonly reason?: string;
}

/** What a mark needs of the fact that the upstream no longer offers a version (R-REPO-079): when Quader learned it. */
export interface UpstreamGoneLike {
  readonly at: string;
}

/**
 * The one look of a deprecated, a yanked or an unlisted version or package (R-API-085, Q-UI-1300, Q-UI-2016), wherever one is listed or
 * named: the table of a package's versions, the switch in a version's head, a repository's and the product's package lists, the search's
 * hits and suggestions, and the tab Upstream of a remote. **Deprecated** is a warning badge; its title is the publisher's message, plain
 * text; its word is the format's version page's (`deprecatedWord`), so that a list and a page never disagree. **Yanked** (PEP 592: found
 * and served, installed only when pinned exactly; pub's and Go's word is **Retracted**, Hex's **Retired**, `yankedWord`) is a warning badge of its own word, the reason as
 * its title. **Unlisted** (NuGet:
 * hidden from search, still restored by its number) is a plain badge of its own word and never a deprecation.
 * **No longer upstream** (R-REPO-079, Q-UI-2196) is a plain badge: a remote learned that its upstream no longer offers the version, or
 * one of its revisions (`upstreamGoneOf`, Q-UI-2577); its title says when, and that the stored copy stays served. Nothing renders for a
 * version that is none of them.
 */
@Component({
  selector: 'quader-deprecation-mark',
  template: `
    @if (deprecated()) {
      <span class="badge warn" data-testid="deprecated-mark" [attr.title]="title()">
        <span class="material-icons" aria-hidden="true">warning</span>
        {{ deprecatedText() }}
      </span>
    }
    @if (isYanked()) {
      <span class="badge warn" data-testid="yanked-mark" [attr.title]="yankTitle()" [attr.role]="yankedFile() ? 'img' : null" [attr.aria-label]="yankedFile()">
        <span class="material-icons" aria-hidden="true">remove_circle_outline</span>
        {{ yankedText() }}
      </span>
    }
    @if (unlisted()) {
      <span class="badge" data-testid="unlisted-mark" [attr.title]="unlistedTitle">
        <span class="material-icons" aria-hidden="true">visibility_off</span>
        <ng-container i18n="@@mark.unlisted">Unlisted</ng-container>
      </span>
    }
    @if (goneTitle(); as t) {
      <span class="badge" data-testid="upstream-gone-mark" [attr.title]="t">
        <span class="material-icons" aria-hidden="true">cloud_off</span>
        <ng-container i18n="@@mark.upstream-gone">No longer upstream</ng-container>
      </span>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class DeprecationMark {
  /** The format of the version or package, which decides the deprecation's word (`deprecatedWord`); every place states it. */
  readonly format = input.required<string | null | undefined>();
  /** The deprecation, `true` when only its existence is known, nothing for none. */
  readonly deprecation = input<DeprecationLike | boolean | null | undefined>(null);
  /** The yank, `true` when only its existence is known, nothing for none. */
  readonly yanked = input<YankLike | boolean | null | undefined>(null);
  /**
   * What is yanked: the version, or one of its files (RubyGems' platform yanked alone, formats/rubygems.md Q-GEMS-38900), whose title, which
   * is the mark's accessible name too, says what the yank does to a file.
   */
  readonly yankedOf = input<'version' | 'file'>('version');
  /** The version is unlisted (NuGet, R-NUGET-006). */
  readonly unlisted = input<boolean | null | undefined>(false);
  /** The upstream of a remote that holds the version no longer offers it (R-REPO-079), nothing while it does. */
  readonly upstreamGone = input<UpstreamGoneLike | null | undefined>(null);
  /** What the upstream no longer offers, which the title names: the version, or one of its revisions (Conan's, formats/conan.md Q-CONAN-79). */
  readonly upstreamGoneOf = input<'version' | 'revision'>('version');

  protected readonly deprecated = computed(() => !!this.deprecation());
  protected readonly deprecatedText = computed(() => deprecatedWord(this.format()));
  /** The message as the badge's title, plain text; none when the publisher gave none. */
  protected readonly title = computed(() => {
    const d = this.deprecation();
    return typeof d === 'object' && d?.message ? d.message : null;
  });
  protected readonly isYanked = computed(() => !!this.yanked());
  protected readonly yankedText = computed(() => yankedWord(this.format()));
  protected readonly yankedFile = computed(() =>
    this.yankedOf() === 'file' ? $localize`:@@mark.yanked-file-title:Yanked: new installations do not pick this file; it can still be downloaded.` : null,
  );
  /** The reason as the badge's title, plain text; what a yank does where the publisher gave none, and for a file. */
  protected readonly yankTitle = computed(() => {
    const file = this.yankedFile();
    if (file !== null) return file;
    const y = this.yanked();
    if (typeof y === 'object' && y?.reason) return y.reason;
    switch (this.format()) {
      case 'pub':
        return $localize`:@@mark.retracted-title:Kept where a lock file names it; a new resolution avoids it.`;
      case 'hex':
        return $localize`:@@mark.retired-title:Still installed; Mix warns of it.`;
      default:
        return $localize`:@@mark.yanked-title:Installed only when a project asks for exactly this version.`;
    }
  });
  protected readonly unlistedTitle = $localize`:@@mark.unlisted-title:Hidden from search; still downloaded when a project asks for exactly this version.`;
  /** When Quader learned it, in the reader's form of a date (R-UI-250), and that the stored copy stays served (Q-REPO-494). */
  protected readonly goneTitle = computed(() => {
    const g = this.upstreamGone();
    return g ? upstreamGoneTitle(g.at, this.upstreamGoneOf()) : null;
  });
}

/**
 * The word of a deprecation in a list, the one the format's version page says in its banner (R-API-085, Q-UI-2424): the word of the
 * format's own client and registry where it has one, Composer's **Abandoned** (formats/composer.md R-COMPOSER-012) and pub's
 * **Discontinued** (formats/pub.md R-PUB-012), every other format's **Deprecated**.
 */
export function deprecatedWord(format: string | null | undefined): string {
  switch (format) {
    case 'composer':
      return $localize`:@@mark.abandoned:Abandoned`;
    case 'pub':
      return $localize`:@@mark.discontinued:Discontinued`;
    default:
      return $localize`:@@mark.deprecated:Deprecated`;
  }
}

/** The word of a yank, on the page as in a list (Q-UI-2424, Q-UI-2455): pub's and Go's, whose clients retract, is **Retracted**, Hex's **Retired**, every other's **Yanked**. */
export function yankedWord(format: string | null | undefined): string {
  switch (format) {
    case 'pub':
    case 'go':
      return $localize`:@@mark.retracted:Retracted`;
    case 'hex':
      return $localize`:@@mark.retired:Retired`;
    default:
      return $localize`:@@mark.yanked:Yanked`;
  }
}

/**
 * The sentence of a version its upstream no longer offers (R-REPO-079): when Quader learned it, and that the stored copy stays served; of
 * a revision the upstream no longer lists, the same of the revision (Conan's, formats/conan.md Q-CONAN-79).
 */
export function upstreamGoneTitle(at: string, of: 'version' | 'revision' = 'version'): string {
  const date = formatTime(at, { part: 'date' });
  return of === 'revision'
    ? $localize`:@@mark.upstream-gone-revision-title:Quader noticed on ${date}:date: that the upstream no longer offers this revision; it keeps serving its stored copy.`
    : $localize`:@@mark.upstream-gone-title:Quader noticed on ${date}:date: that the upstream no longer offers this version; it keeps serving its stored copy.`;
}
