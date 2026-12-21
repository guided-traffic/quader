import { Component, ViewEncapsulation, computed, input } from '@angular/core';
import { AddressField } from '../address-field';
import { NAME_MARKS, VersionText, breakParts } from '../break-parts';
import { formatCount } from '../format-count';
import { Count, CountPill, NamedCount } from './figure';

/**
 * The header of a page (Q-UI-307, the style guide's anatomy of a page): the object's name as the `<h1>`, one muted sentence,
 * the facts that name it (projected with `meta`, the format and class badges for example), the client address field on the page
 * Set up client (`addresses`, R-UI-169), and the page's own actions as buttons at the right end (projected with `actions`: at
 * most one `btn btn-confirm`, `btn btn-default` beside it), which go under the rest where the page is narrow. Views of the same
 * object are the page's tabs, under the header; a way up to a list is the breadcrumb. A list's page may show its number of
 * entries after the heading (`count`, with the sentence that says what it counts, R-UI-300); a page with more than one count shows each
 * with its word beside the heading (`counts`: "22 formats", "50 central registries", Q-UI-2551). A picture of the page (projected with `art`, the flow on Set up client, Q-UI-800) stands at the
 * row's end and decides itself where it shows. The object's own picture (projected with `picture`, a package's icon, R-NUGET-038) stands
 * before the heading. A name breaks after its marks (`/`, `:`, `.`, `-`, `_`) before it breaks inside a word, and a version after it
 * (`version`) stays whole while it fits (Q-UI-2456).
 */
@Component({
  selector: 'quader-page-header',
  imports: [AddressField, CountPill, VersionText],
  encapsulation: ViewEncapsulation.None,
  template: `
    <header class="page-header-row">
      <div class="page-header-main">
        <div class="page-header-title" [class.with-counts]="counts().length > 0">
          <ng-content select="[picture]" />
          <h1 tabindex="-1" [attr.translate]="name() ? 'no' : null"
            >@if (name()) {@for (p of named().parts; track $index) {{{ p }}<wbr />}@if (named().version; as v) {&ngsp;<quader-version-text
                [value]="v"
              />}} @else {{{ heading() }}}@if (count(); as c) {&ngsp;<quader-count [count]="c" />}</h1
          >
          @if (counts().length > 0) {
            <p class="page-header-counts">
              @for (c of counts(); track $index) {
                <span class="badge">{{ number(c.value) }}&nbsp;{{ c.noun }}</span>&ngsp;
              }
            </p>
          }
        </div>
        @if (description()) {
          <p class="page-header-description" [attr.translate]="descriptionAsWritten() ? 'no' : null">{{ description() }}</p>
        }
        <ng-content select="[meta]" />
        @for (a of addresses(); track a) {
          <quader-address-field [value]="a" [label]="addressLabel()" [copyLabel]="copyLabel()" />
        }
      </div>
      <div class="page-header-actions">
        <ng-content select="[actions]" />
      </div>
      <ng-content select="[art]" />
    </header>
  `,
  styles: `
    quader-page-header {
      display: block;
      margin-block-end: var(--quader-space-4);
    }

    quader-page-header .page-header-row {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-start;
      gap: var(--quader-space-3) var(--quader-space-4);
    }

    quader-page-header .page-header-main {
      display: flex;
      flex: 1 1 24rem;
      flex-direction: column;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }

    quader-page-header h1 {
      margin: 0;
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }

    /* The heading, and before it the object's own picture where it has one (projected with \`picture\`: a package's icon, R-NUGET-038),
       centred on the heading's first line. */
    quader-page-header .page-header-title {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-3);
    }

    /* The number of the list's entries after its noun ("Members 2", Q-UI-550): the neutral badge of a count, as a tab carries it,
       a space and 4 px after the word. */
    quader-page-header h1 {
      --quader-figure-gap: var(--quader-space-1);
    }

    /* More than one count, each with its word (Q-UI-2551): badges beside the heading on the middle of its first line, under it where
       the row has no room for both. */
    quader-page-header .with-counts {
      flex-wrap: wrap;
      row-gap: 0;
    }

    quader-page-header .page-header-counts {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
      min-block-size: calc(var(--quader-heading-1) * 1.25);
      margin: 0;
    }

    quader-page-header .page-header-counts > .badge {
      margin-block: 0;
    }

    /* A description that quotes what was typed (a checksum of 64 digits in the search's, R-UI-015) breaks inside it rather than widen
       the page at 390 px. */
    quader-page-header .page-header-description {
      margin: 0;
      color: var(--quader-text-muted);
      overflow-wrap: anywhere;
    }

    /* A badge that names the kind of a detail page's object keeps its own width (Q-UI-307). */
    quader-page-header .page-header-main > .badge {
      align-self: flex-start;
    }

    /* The actions stand on the middle of the heading's first line (R-UI-175): a box as high as that line (main.scss: the heading's
       size at a line of 1.25) centres them on it; at the row's top they stood 2 px above it, a small button 6 px. Where a control is
       higher than the line (below about 880 px of window the heading's line is under 32 px, 30 px at 600 px), the box is as high as
       the control and starts half the difference above the line, so its middle stays the line's: a box that grew from the line's top
       put "New project" 1.5 px below it at 600 px. */
    quader-page-header .page-header-actions {
      --quader-heading-line: calc(var(--quader-heading-1) * 1.25);

      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2);
      min-block-size: max(var(--quader-heading-line), var(--quader-control-height));
      margin-block-start: min(0px, (var(--quader-heading-line) - var(--quader-control-height)) / 2);
    }

    quader-page-header .page-header-actions:empty {
      display: none;
    }
  `,
})
export class PageHeader {
  /** The `<h1>`: the object's name on the page of an object, the list's noun on a list. */
  readonly heading = input.required<string>();
  /** The heading is a name (a key, a package name): it is not translated. */
  readonly name = input(false);
  /** A list's number of entries with the sentence that names them, a neutral badge after the heading (Q-UI-550, R-UI-300); none when null. */
  readonly count = input<Count | null>(null);
  /** The page's counts, each with its word, where it has more than one (Q-UI-2551); none when empty. */
  readonly counts = input<readonly NamedCount[]>([]);
  /** One muted sentence under the heading; nothing when empty. */
  readonly description = input<string | null | undefined>('');
  /**
   * The description is what a publisher or an upstream wrote (a package's description, an advisory's summary): it is shown as it
   * came and not translated (R-UI-214).
   */
  readonly descriptionAsWritten = input(false);
  /** The object's client addresses, each one field (R-UI-065, Q-UI-301); none when empty. */
  readonly addresses = input<readonly string[]>([]);
  readonly addressLabel = input($localize`:@@address.label:Client address`);
  readonly copyLabel = input($localize`:@@address.copy:Copy client address`);
  /**
   * The version that ends a name's heading (a package's version page: "flutter_local_notifications 17.2.1"): it stays whole while it
   * fits, so the line breaks in the name or before the version, never after one of the version's dots (Q-UI-2456); empty for none.
   */
  readonly version = input<string | null | undefined>('');
  protected readonly number = (n: number): string => formatCount(n);
  /**
   * A name's heading in the pieces after which it breaks (`NAME_MARKS`): `@acme/` `payments-` `ledger`, each followed by a place to break,
   * as text, so the heading's accessible name stays the name; and the version that ends it, where the heading ends with `version`.
   */
  protected readonly named = computed(() => {
    const h = this.heading();
    const v = this.version() ?? '';
    const tail = v !== '' && h.endsWith(' ' + v);
    return { parts: breakParts(tail ? h.slice(0, -v.length - 1) : h, NAME_MARKS), version: tail ? v : '' };
  });
}
