import { DecimalPipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, signal } from '@angular/core';
import { CopyButton } from '../../shared/copy-button';
import { formatTime } from '../../shared/time-format';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { DetailPopover } from '../../shared/ui/detail-popover';
import { NoValue } from '../../shared/ui/no-value';
import { TimeAgo } from '../../shared/ui/time-ago';
import { ClientCommand } from './client-command';
import { VersionSize } from './version-size';

/** A manifest the tag named before (formats/oci.md R-OCI-058), as `metadata.earlier` of the version names it. */
export interface EarlierImage {
  /** When the tag stopped naming it, RFC 3339. */
  readonly replacedAt: string;
  /** Who moved or removed the tag; '' for nobody (a job). */
  readonly replacedBy: string;
  readonly digest: string;
  /** The image's size in bytes; null when it is not known. */
  readonly size: number | null;
  readonly platforms: readonly string[];
  /** The platforms the server left out of the list (Q-OCI-86080). */
  readonly morePlatforms: number;
  /** When the untagged retention removes it at the earliest; null while a tag names it. */
  readonly keptUntil: string | null;
}

/** A tag's earlier images: at most the newest hundred, and how many there are. */
export interface EarlierImages {
  readonly images: readonly EarlierImage[];
  readonly count: number;
}

/** The rows the block shows before **Show all** (R-UI-215). */
export const EARLIER_SHOWN = 10;

const text = (v: unknown): string => (typeof v === 'string' ? v : '');

/** The earlier images of an OCI tag's metadata; null for a tag never moved (no block). */
export function earlierImagesOf(m: Readonly<Record<string, unknown>>): EarlierImages | null {
  const list = Array.isArray(m['earlier']) ? m['earlier'] : [];
  const images: EarlierImage[] = [];
  for (const raw of list) {
    if (typeof raw !== 'object' || raw === null) continue;
    const r = raw as Record<string, unknown>;
    const digest = text(r['digest']);
    const replacedAt = text(r['replacedAt']);
    if (digest === '' || replacedAt === '') continue;
    images.push({
      replacedAt,
      replacedBy: text(r['replacedBy']),
      digest,
      size: typeof r['size'] === 'number' ? r['size'] : null,
      platforms: Array.isArray(r['platforms']) ? r['platforms'].filter((p): p is string => typeof p === 'string' && p !== '') : [],
      morePlatforms: typeof r['platformsMore'] === 'number' ? r['platformsMore'] : 0,
      keptUntil: text(r['keptUntil']) || null,
    });
  }
  if (images.length === 0) return null;
  const count = typeof m['earlierCount'] === 'number' ? Math.max(m['earlierCount'], images.length) : images.length;
  return { images, count };
}

/**
 * **Earlier images of this tag** (formats/oci.md R-OCI-058, Q-OCI-318): the images a tag of a local repository named before a push moved
 * it, newest first, while the untagged retention keeps them. A row is named by when the tag moved and by whom (R-UI-283: never by its
 * digest), with the image's size, its platforms and how long it is kept; its digest, with a copy action, and Docker's pull by the digest
 * open from the row's details button (R-UI-256), whose command is read when the card opens. Ten rows, then **Show all** grows the page
 * (R-UI-215). The data come with the version's page, which reads them again while it is seen (R-UI-213) and shows the spinner while it
 * loads (R-UI-217).
 */
@Component({
  selector: 'quader-earlier-images',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ClientCommand, CopyButton, DataTable, DecimalPipe, DetailPopover, NoValue, TimeAgo, TimePipe, VersionSize],
  template: `
    <h2 class="earlier-heading" i18n="@@pkg.earlier.heading">Earlier images of this tag</h2>
    <p class="hint" i18n="@@pkg.earlier.hint">Each stays pullable by its digest while it is kept. A push of the tag sets it back.</p>
    <quader-data-table class="earlier-images" [caption]="caption" [columns]="columns" [empty]="false" data-testid="earlier-images">
      @for (e of shown(); track e.digest) {
        <tr>
          <th scope="row"
            ><span class="replaced-line"
            ><span class="replaced"
              >@if (e.replacedBy) {<ng-container i18n="@@pkg.earlier.replaced-by"
                  >Replaced <quader-time-ago [at]="e.replacedAt" absolute="title" /> by <span class="who" translate="no">{{ e.replacedBy }}</span></ng-container
                >} @else {<ng-container i18n="@@pkg.earlier.replaced">Replaced <quader-time-ago [at]="e.replacedAt" absolute="title" /></ng-container>}</span
            ><span class="details"
              ><button
                class="btn btn-icon btn-tertiary details-button"
                [quaderDetailPopover]="card"
                [attr.aria-label]="detailsLabel(e)"
                [attr.title]="detailsLabel(e)"
              >
                <span class="material-icons" aria-hidden="true">fingerprint</span>
              </button></span
            ></span>
            <ng-template #card>
              <dl class="earlier-facts">
                <dt i18n="@@pkg.earlier.digest">Digest</dt>
                <dd><code translate="no">{{ e.digest }}</code><quader-copy-button class="on-line" [value]="e.digest" [label]="copyDigest" [quiet]="true" /></dd>
                @if (repository(); as repo) {
                  <dt class="on-control" i18n="@@pkg.earlier.pull">Pull</dt>
                  <dd>
                    <quader-client-command
                      class="in-menu"
                      format="oci"
                      [name]="name()"
                      [digest]="e.digest"
                      [repository]="repo"
                      client="docker"
                      [commandLabel]="pullLabel"
                      [copyLabel]="copyPull"
                    />
                  </dd>
                }
              </dl>
            </ng-template>
          </th>
          <td class="num"><quader-version-size [bytes]="e.size" /></td>
          <td>
            @if (e.platforms.length > 0) {
              <span class="platforms" translate="no">{{ e.platforms.join(', ') }}</span>
              @if (e.morePlatforms > 0) {
                &ngsp;<span i18n="@@pkg.earlier.platforms-more">and {{ e.morePlatforms | number }}&nbsp;more</span>
              }
            } @else {
              <quader-no-value />
            }
          </td>
          <td>
            @if (e.keptUntil; as until) {
              <ng-container i18n="@@pkg.earlier.kept-until">until <time [attr.datetime]="until" [attr.title]="until | time">{{ until | time: 'date' }}</time></ng-container>
            } @else {
              <span i18n="@@pkg.earlier.kept-tagged">while another tag names it</span>
            }
          </td>
        </tr>
      }
    </quader-data-table>
    @if (images().length > shown().length) {
      <p class="more">
        <button class="btn btn-default btn-sm" type="button" (click)="all.set(true)" data-testid="earlier-all">{{ showAllText() }}</button>
      </p>
    } @else if (count() > images().length) {
      <p class="hint" i18n="@@pkg.earlier.newest">The {{ images().length }}&nbsp;newest of {{ count() }} are listed.</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .earlier-heading {
      margin-block: var(--quader-space-6) 0;
    }
    .hint {
      margin: var(--quader-space-1) 0 var(--quader-space-2);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .more {
      margin: var(--quader-space-3) 0 0;
    }
    .replaced {
      font-weight: normal;
    }
    .who {
      font-weight: 600;
    }
    /* The row's text and its details button are one flex row: the text wraps in its own box and the button stays beside it, never on a
       line of its own (in a full line an inline button was the first thing to break onto the next one; a word joiner before it does
       not hold an inline-flex box in Chromium). Not .name-line: that global class of a list's package name wraps its items. */
    .replaced-line {
      display: flex;
      align-items: flex-start;
    }
    .replaced {
      min-inline-size: 0;
    }
    /* The details button stands on the middle of the row's first line, in the box of the checksums button of a file's row
       (quader-hash-details; R-UI-283, R-UI-175). */
    .details {
      display: inline-flex;
      flex: none;
      margin-block: calc((var(--quader-line) - 24px) / 2);
      margin-inline-start: var(--quader-space-1);
      vertical-align: top;
    }
    .details-button {
      inline-size: 24px;
      block-size: 24px;
      min-block-size: 24px;
      padding: 0;
    }
    .details-button .material-icons {
      font-size: 1rem;
    }
    .earlier-facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-2) var(--quader-space-3);
      margin: 0;
      /* At most the card's content box (detail-popover.ts): the window less its gutters, the card's padding and its border of 1 px a
         side; without the border the facts were 2 px wider than the card at 390 px and the card scrolled sideways by them. */
      min-inline-size: min(24rem, calc(100vw - 4 * var(--quader-space-4) - 2px));
    }
    .earlier-facts dt {
      color: var(--quader-text-muted);
    }
    /* The word of the pull stands on the middle of its field, as the field's copy button does (R-UI-175). */
    .earlier-facts dt.on-control {
      display: flex;
      align-items: center;
      min-block-size: var(--quader-control-height);
    }
    .earlier-facts dd {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin: 0;
      min-inline-size: 0;
    }
    .earlier-facts code {
      overflow-wrap: anywhere;
    }
    .earlier-facts quader-client-command {
      flex: 1;
      min-inline-size: 0;
    }
  `,
})
export class EarlierImagesBlock {
  /** The tag's earlier images, newest first, as the version's metadata gives them. */
  readonly images = input.required<readonly EarlierImage[]>();
  /** How many there are; more than `images` when the page carries only the newest hundred. */
  readonly count = input.required<number>();
  /** The image name the pull names. */
  readonly name = input.required<string>();
  /** The repository the version's commands pull through; null: the card names the digest alone. */
  readonly repository = input<string | null>(null);

  /** Ten rows, or every row the page carries once **Show all** was chosen. */
  protected readonly all = signal(false);
  protected readonly shown = computed(() => (this.all() ? this.images() : this.images().slice(0, EARLIER_SHOWN)));
  protected readonly showAllText = computed(() =>
    this.count() > this.images().length
      ? $localize`:@@pkg.earlier.all-newest:Show the ${this.images().length}:shown:\u00a0newest of ${this.count()}:count:`
      : $localize`:@@pkg.earlier.all:Show all ${this.count()}:count:`,
  );

  protected readonly caption = $localize`:@@pkg.earlier.caption:Earlier images of this tag`;
  protected readonly copyDigest = $localize`:@@pkg.earlier.copy-digest:Copy the digest`;
  protected readonly pullLabel = $localize`:@@pkg.earlier.pull-label:Command for Docker: pull by digest`;
  protected readonly copyPull = $localize`:@@pkg.earlier.copy-pull:Copy the command for Docker: pull by digest`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'replaced', label: $localize`:@@pkg.earlier.col.replaced:Replaced`, prefer: true, width: '12rem' },
    { id: 'size', label: $localize`:@@pkg.earlier.col.size:Size`, numeric: true },
    { id: 'platforms', label: $localize`:@@pkg.earlier.col.platforms:Platforms` },
    {
      id: 'kept',
      label: $localize`:@@pkg.earlier.col.kept:Kept`,
      help: $localize`:@@pkg.earlier.col.kept-help:An image no tag names is removed once the repository's retention of untagged images has passed since it was replaced and since its last pull by digest.`,
    },
  ];

  protected detailsLabel(e: EarlierImage): string {
    return $localize`:@@pkg.earlier.details:Digest of the image replaced ${formatTime(e.replacedAt)}:time:`;
  }
}
