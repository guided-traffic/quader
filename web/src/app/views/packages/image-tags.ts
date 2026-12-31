import { ChangeDetectionStrategy, Component, computed, input, linkedSignal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { SignatureStatus } from '../../api/signatures-api';
import { commitTagName, splitCommitTags } from '../../shared/commit-tag';
import { SignatureBadge } from '../signatures/signature-badge';
import { Tooltip } from '../../shared/ui/tooltip';

/**
 * Whether a format's lists of versions are lists by content (`group=content`, Q-API-432): one row per content its versions name, led
 * by the highest, with the others as its aliases. OCI is the one format whose versions name content (an image's tags and its manifest),
 * and its lists show one row per image (the owner's word of 2026-11-25, Q-UI-1130); every other format lists its versions.
 */
export function listsByContent(format: string): boolean {
  return format === 'oci';
}

/** The longest leading tag that never breaks, in characters: a version with its pre-release, a branch of a few words. */
const LEAD_ON_ONE_LINE = 24;

/** What a row shows of an image's other tags: the tags, how many it leaves out, and whether the answer named all of them. */
export interface ShownTags {
  readonly shown: readonly string[];
  /** The tags of the answer the row leaves out (past `limit`). */
  readonly hidden: number;
  /** The answer names 100 tags and the image has more (`aliasesMore`): how many is not known. */
  readonly more: boolean;
}

/** The other tags a row shows (Q-UI-1130): every one, or the first `limit` of them. */
export function shownTags(aliases: readonly string[], more: boolean, limit: number | null): ShownTags {
  const shown = limit === null ? aliases : aliases.slice(0, limit);
  return { shown, hidden: aliases.length - shown.length, more };
}

/**
 * The cell of an image's row in a list by content (R-UI-052, R-UI-110, Q-UI-1130, Q-UI-1150): the leading tag as the link to its page
 * (R-UI-111) with **Pre-release** where it is one, the image's other tags muted after it, dot-separated (the style guide's separator,
 * so no line starts with a dot), at most `limit` of them and then "+N more", and the badge of the image's signatures (R-SIG-035), whose
 * signatures are the manifest's whichever tag leads. Tags wrap between tags; a tag breaks inside itself only when it alone is wider than
 * the cell (a tag is up to 128 characters). Where the list stands as blocks (R-UI-174) the leading tag, the other tags and the badge
 * each start a line of their own. Tags are data: never translated.
 *
 * A tag that is a hash (a git commit, formats/oci.md Q-OCI-356) names nothing (R-UI-283): the first tag that is a name leads, the commit
 * tags stand with the digest in the card of the row's checksums button (`imageHashes`), and an image tagged only by hashes leads with
 * "Commit tag", its time in the row.
 *
 * With the text a list is filtered by (`match`, Q-UI-115200) the row names the leading tag and the other tags that hold the text; the rest
 * stand behind "+N more", a button that shows them.
 */
@Component({
  selector: 'quader-image-tags',
  imports: [RouterLink, SignatureBadge, Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="tags dot-separated">
      <span class="lead" [class.long-tag]="longLead()"
        >@if (lead().named) {<a [routerLink]="linkOf()(lead().tag)" translate="no">{{ lead().tag }}</a>} @else {<a [routerLink]="linkOf()(lead().tag)">{{ commitTag }}</a>}@if (
          prerelease() && lead().tag === tag()
        ) {&ngsp;<span class="badge" i18n="@@pkg.badge.prerelease">Pre-release</span>}</span
      >
      @for (t of view().shown; track t; let first = $first) {
        <span class="other"
          >@if (first) {<span class="visually-hidden">{{ othersLabel() }}: </span>}<span translate="no">{{ t }}</span></span
        >
      }
      @if (moreText(); as m) {
        <span class="other more" [attr.tabindex]="moreTip() ? 0 : null" [quaderTooltip]="moreTip()">{{ m }}</span>
      }
      @if (rest() > 0) {
        <!-- One button closed and open, so the focus stays on it. -->
        <span class="other"
          ><button type="button" class="toggle" [attr.aria-expanded]="open()" (click)="open.set(!open())"
            >{{ open() ? lessWord : hiddenText(rest()) }}<span class="visually-hidden">: {{ othersLabel() }}</span></button
          ></span
        >
      }
    </span>
    <quader-signature-badge [state]="signatures()?.state" [reason]="signatures()?.untrustedReason" [stale]="signatures()?.stale ?? false" />
  `,
  styles: `
    /* The tags and the badge after them, wrapping as a whole; "signer not trusted" after an untrusted signer's Signed is the cell's
       next line (Q-UI-1076), as in the version's cell of a package's list. */
    :host {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
    }
    quader-signature-badge {
      display: contents;
    }
    .other {
      min-inline-size: 0;
      color: var(--quader-text-muted);
      font-weight: 400;
      /* A tag is the flex line's item at its whole width, so it wraps to the next line as a whole; only one wider than the cell alone is
         shrunk to it, and breaks inside itself (R-UI-171). */
      overflow-wrap: anywhere;
    }
    .more,
    .toggle {
      white-space: nowrap;
    }
    /* A word, not a control: the tags' size, the link's colour (as the toggle of a row's description). */
    .toggle {
      margin: 0;
      padding: 0;
      border: 0;
      background: none;
      color: var(--quader-link);
      font: inherit;
      cursor: pointer;
    }
    .toggle:hover {
      text-decoration: underline;
    }
    .toggle:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 1px;
      border-radius: var(--quader-radius-s);
    }
    /* In a block (a stacked list, R-UI-174): the leading tag on its line, the other tags under it, the badge under them. */
    :host-context(.quader-data-table.stacked) .tags {
      flex-basis: 100%;
    }
    :host-context(.quader-data-table.stacked) .lead {
      flex-basis: 100%;
    }
  `,
})
export class ImageTags {
  /** The leading tag. */
  readonly tag = input.required<string>();
  /** The address of a tag's page (R-UI-111): the leading tag's, which is another than `tag` where `tag` is a hash. */
  readonly linkOf = input.required<(tag: string) => readonly string[]>();
  readonly prerelease = input(false);
  /** The image's name, for the words assistive technology reads before its other tags. */
  readonly name = input.required<string>();
  /** The image's other tags, in the list's order (`aliases`). */
  readonly aliases = input<readonly string[]>([]);
  /** The answer names 100 other tags and the image has more (`aliasesMore`). */
  readonly more = input(false);
  /** What "+ more" says on hover, on focus and by a tap: how the tags the row does not name are found. Empty for none. */
  readonly moreTip = input('');
  /** How many other tags the row shows; null for every one. */
  readonly limit = input<number | null>(null);
  /** The text the list is filtered by: only the other tags that hold it are named at first. Empty for every one, as `limit` says. */
  readonly match = input('');
  readonly signatures = input<SignatureStatus | null>(null);

  /** The image's tags split into the names and the commit tags (Q-OCI-356), the order kept. */
  private readonly split = computed(() => splitCommitTags([this.tag(), ...this.aliases()]));
  /** The tag that leads: the first name, else the first commit tag, which reads "Commit tag". */
  protected readonly lead = computed(() => {
    const { named, commits } = this.split();
    return named.length > 0 ? { tag: named[0]!, named: true } : { tag: commits[0] ?? this.tag(), named: false };
  });
  /** The leading tag is a long name (a branch's): it wraps where the cell is narrower than it, as the other tags do (Q-UI-1150). */
  protected readonly longLead = computed(() => this.lead().named && this.lead().tag.length > LEAD_ON_ONE_LINE);
  protected readonly commitTag = commitTagName();
  /** With a text, the image's other names by whether they hold it; null without one. */
  private readonly matched = computed(() => {
    const text = this.match().trim().toLowerCase();
    if (text === '') return null;
    const others = this.split().named.slice(1);
    const holds = (t: string): boolean => t.toLowerCase().includes(text);
    return { holding: others.filter(holds), rest: others.filter((t) => !holds(t)) };
  });
  /** The names that do not hold the text are shown too; closed again by the next text. */
  protected readonly open = linkedSignal({ source: () => this.match().trim(), computation: () => false });
  /** How many names the button shows or hides. */
  protected readonly rest = computed(() => this.matched()?.rest.length ?? 0);
  protected readonly view = computed<ShownTags>(() => {
    const m = this.matched();
    if (m === null) return shownTags(this.split().named.slice(1), this.more(), this.limit());
    const whole = this.open() || m.rest.length === 0;
    return { shown: whole ? [...m.holding, ...m.rest] : m.holding, hidden: 0, more: whole && this.more() };
  });
  /** The leading tag as the row writes it. */
  protected readonly leadName = computed(() => (this.lead().named ? this.lead().tag : this.commitTag));
  protected readonly othersLabel = computed(() => $localize`:@@repo.content.other-tags:Other tags of ${this.name()}:name: ${this.leadName()}:tag:`);
  /** "+3 more" for the tags the row leaves out; "+ more" where the answer did not name them all. */
  protected readonly moreText = computed(() => {
    const v = this.view();
    if (v.more) return $localize`:@@pkg.ver.more-tags-unnamed:+ more`;
    return v.hidden > 0 ? this.hiddenText(v.hidden) : null;
  });
  protected readonly lessWord = $localize`:@@row-description.less:Show less`;
  protected hiddenText(count: number): string {
    return $localize`:@@repo.content.more-tags:+${count}:count:\u00a0more`;
  }
}
