import {
  Component,
  DestroyRef,
  ElementRef,
  afterRenderEffect,
  computed,
  effect,
  inject,
  input,
  model,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { FilterToggle } from './filter-panel';
import { SEARCH_TEXT_MAX, SearchText, SearchTextHint } from './search-text';
import { Tooltip } from './tooltip';

/** One filter that is set, as the list's head shows it: a chip with the filter's name, its value and a way to remove it. */
export interface ListChip {
  /** Unique within the list; the list knows by it which filter to remove. */
  readonly key: string;
  /** The filter's name: **Format**, **Severity**. */
  readonly label: string;
  /** The value as the reader knows it: **OCI (Docker)**, **High**, a key. */
  readonly value: string;
}

/** How long the search field waits after the last key before it filters: the repository page's field waits as long. */
export const SEARCH_DEBOUNCE_MS = 250;

/**
 * The head of every list (Q-UI-420 to Q-UI-422): one row of the search by name, the **Filters** button that opens the list's
 * drawer, and the filters that are set as chips, each with its value and a button that removes it. Chips that do not fit beside
 * the button fold into one **+N more** button that opens the drawer, where every filter stands open; the first chip always stands whole:
 * the button and its chips take a line of their own where the row has no room for them, the chips the line below the button where
 * that line has none either (Q-UI-2412), and only where not even a line of the chips' own holds it is it squeezed to the room left, its
 * value ending in an ellipsis and its filter's name whole. A list's own controls (a selection's action, an export) are projected with
 * `headEnd` and stand at the row's end; a search of its own (the audit log's) is projected with `headSearch` and stands where the search
 * by name would.
 *
 * The search field filters as the list's name filter did: 250 ms after the last key, or at once on Enter, through
 * `searchChange`, with the text trimmed. The list keeps the applied text and passes it back as `search`; a text the list applies
 * from elsewhere (a link, a cleared filter) replaces what the field shows. A list without a search by name leaves `searchLabel`
 * empty, and a list without a drawer sets `filters` to false.
 */
@Component({
  selector: 'quader-list-head',
  imports: [FilterToggle, SearchText, SearchTextHint, Tooltip],
  template: `
    <div class="list-head">
      @if (searchLabel(); as label) {
        <div class="list-search" role="search" [attr.aria-label]="label">
          <input
            #bound="quaderSearchText"
            class="text-input"
            type="search"
            [quaderSearchText]="draft()"
            [searchTextMax]="searchMax()"
            autocomplete="off"
            spellcheck="false"
            [attr.aria-label]="label"
            [attr.placeholder]="label"
            [value]="draft()"
            (input)="typed($any($event.target).value)"
            (keydown.enter)="$event.preventDefault(); now($any($event.target).value)"
          />
          <span class="material-icons" aria-hidden="true">search</span>
        </div>
        <quader-search-text-hint [of]="bound" />
      }
      <!-- A list whose search is more than a name (the audit log's people, tokens and addresses, R-UI-037) projects its own field. -->
      <ng-content select="[headSearch]" />
      @if (filters()) {
        <!-- As wide at least as the button and its first chip whole (beside **+N more** where more are set): where the row has no
             room for that beside the search and the list's controls, the row wraps, and where a line of their own has none, the chips
             take the line below the button; the chip keeps its name (Q-UI-2412). -->
        <div class="list-filters" [style.--list-filters-least]="least() + 'px'" [style.--list-chips-least]="chipsLeast() + 'px'">
          <quader-filter-toggle [(open)]="filtersOpen" [activeCount]="chips().length" [controls]="controls()" />
          @if (chips().length > 0) {
            <ul #chipBox class="chip-row" [attr.aria-label]="chipsLabel">
              @for (c of chips(); track c.key; let i = $index) {
                <li
                  class="chip-item"
                  [class.chip-hidden]="i >= shown()"
                  [class.chip-squeezed]="i === 0 && squeezed()"
                  [attr.aria-hidden]="i >= shown() ? 'true' : null"
                >
                  <span class="chip">
                    <!-- A squeezed chip ends its value in an ellipsis, its filter's name whole; its whole text is the tooltip. -->
                    <span class="chip-text" [quaderTooltip]="i === 0 && squeezed() ? c.label + ': ' + c.value : ''"
                      ><span class="chip-label">{{ c.label }}:&ngsp;</span><span class="chip-value">{{ c.value }}</span></span
                    >
                    <button
                      type="button"
                      [attr.aria-label]="removeLabel(c)"
                      [attr.tabindex]="i >= shown() ? -1 : null"
                      (click)="removeChip.emit(c)"
                    >
                      <span class="material-icons" aria-hidden="true">close</span>
                    </button>
                  </span>
                </li>
              }
              <li class="chip-item chip-more-item" [class.chip-hidden]="hidden() === 0" [attr.aria-hidden]="hidden() === 0 ? 'true' : null">
                <!-- Named by its words ("+2 more"; WCAG 2.5.3, the visible label is the name), what it does its tooltip and description:
                     named "Show all 3 filters" beside the words "+2 more", axe found the button in the audit log with an event open. -->
                <button
                  type="button"
                  class="btn btn-tertiary chip-more"
                  aria-haspopup="dialog"
                  [quaderTooltip]="moreLabel()"
                  [attr.tabindex]="hidden() === 0 ? -1 : null"
                  (click)="filtersOpen.set(true)"
                >
                  {{ moreText() }}
                </button>
              </li>
            </ul>
          }
        </div>
      }
      <div class="list-head-end"><ng-content select="[headEnd]" /></div>
    </div>
  `,
  host: { class: 'quader-list-head' },
})
export class ListHead {
  /** The accessible name and the placeholder of the search field (**Filter repositories**); no field without one. */
  readonly searchLabel = input<string | null>(null);
  /** The search text the list applies now. */
  readonly search = input('');
  /** The most characters the search takes (Q-UI-2626): a longer text is cut and the head says so. Null where the text is a path. */
  readonly searchMax = input<number | null>(SEARCH_TEXT_MAX);
  /** A new search text, trimmed: 250 ms after the last key, or at once on Enter. */
  readonly searchChange = output<string>();
  /** The list has a filter drawer: the **Filters** button and the chips. */
  readonly filters = input(true);
  /** The filters that are set, without the search text, which the field shows. */
  readonly chips = input<readonly ListChip[]>([]);
  readonly removeChip = output<ListChip>();
  /** The list's drawer is open; bound to the `<quader-filter-panel>`'s `open`. */
  readonly filtersOpen = model(false);
  /** The id of the drawer (`FilterPanel.panelId`). */
  readonly controls = input<string | null>(null);

  protected readonly draft = signal('');
  /** How many chips stand in the row; the rest fold into **+N more**. */
  protected readonly shown = signal(Number.POSITIVE_INFINITY);
  protected readonly hidden = computed(() => Math.max(0, this.chips().length - this.shown()));
  /** The first chip does not fit whole beside **+N more** (or alone in the row) and is squeezed to the room left. */
  protected readonly squeezed = signal(false);
  /** The least width of the button and its chips in px: the button with its first chip whole, and **+N more** where more are set. */
  protected readonly least = signal(0);
  /** The least width of the chips in px: the first chip whole, and **+N more** where more are set. */
  protected readonly chipsLeast = signal(0);
  protected readonly chipsLabel = $localize`:@@list-head.chips:Filters that are set`;

  private readonly chipBox = viewChild<ElementRef<HTMLElement>>('chipBox');
  private debounce: ReturnType<typeof setTimeout> | undefined;
  /** The last text this field sent: an answer that brings it back does not overwrite what was typed since. */
  private sent: string | null = null;

  constructor() {
    effect(() => {
      const applied = this.search();
      untracked(() => {
        if (applied !== this.sent) this.draft.set(applied);
        this.sent = null;
      });
    });
    // The row is measured after every change of the chips and of its width.
    let observer: ResizeObserver | undefined;
    let observed: HTMLElement | undefined;
    afterRenderEffect({
      read: () => {
        this.chips();
        // The row of chips goes with the last chip and comes again with a new one: the new element is observed.
        const box = this.chipBox()?.nativeElement;
        if (box !== observed && typeof ResizeObserver !== 'undefined') {
          observer ??= new ResizeObserver(() => this.fit());
          if (observed) observer.unobserve(observed);
          if (box) observer.observe(box);
          observed = box;
        }
        untracked(() => this.fit());
      },
    });
    inject(DestroyRef).onDestroy(() => {
      observer?.disconnect();
      clearTimeout(this.debounce);
    });
  }

  protected typed(value: string): void {
    this.draft.set(value);
    clearTimeout(this.debounce);
    this.debounce = setTimeout(() => this.send(value), SEARCH_DEBOUNCE_MS);
  }

  protected now(value: string): void {
    clearTimeout(this.debounce);
    this.send(value);
  }

  private send(value: string): void {
    const text = value.trim();
    if (text === this.search()) return;
    this.sent = text;
    this.searchChange.emit(text);
  }

  protected removeLabel(c: ListChip): string {
    return $localize`:@@list-head.remove:Remove the filter ${c.label}:filter:: ${c.value}:value:`;
  }

  protected moreText(): string {
    return $localize`:@@list-head.more:+${this.hidden()}:count:\u00a0more`;
  }

  protected moreLabel(): string {
    return $localize`:@@list-head.more-label:Show all ${this.chips().length}:count:\u00a0filters`;
  }

  /**
   * As many chips as fit beside the button stand in the row, in their order; when not all fit, the last place is the **+N more**
   * button. A hidden chip keeps its box out of the flow, so it can be measured when the row grows again. The first chip always
   * stands: where not even it fits, it is squeezed to the room left (Q-UI-2134), so the row never shows **+N more** alone. A squeezed
   * chip is measured at its whole width: its box plus the text its ellipsis cuts. The button and the chips ask the head's row for the
   * room of the first chip whole (`least`, Q-UI-2412): the audit log's search, which grows into the row, squeezed its one chip to
   * "Outco…" at 1,440 px. The chips ask the same of their line (`chipsLeast`): at 390 px beside the button the package list's chip
   * stood as "Package t…".
   */
  private fit(): void {
    const box = this.chipBox()?.nativeElement;
    if (!box) {
      if (this.least() !== 0) this.least.set(0);
      if (this.chipsLeast() !== 0) this.chipsLeast.set(0);
      return;
    }
    const items = Array.from(box.querySelectorAll<HTMLElement>(':scope > li.chip-item:not(.chip-more-item)'));
    const more = box.querySelector<HTMLElement>(':scope > li.chip-more-item');
    const room = box.clientWidth;
    const gap = Number.parseFloat(getComputedStyle(box).columnGap) || 0;
    // A squeezed chip cuts its value, and its name only where the value has no room left: the cut of each is added back. The parts of
    // a chip that is not squeezed are inline and cut nothing (Firefox gives an inline box a scroll width).
    const widths = items.map((i) =>
      Array.from(i.querySelectorAll<HTMLElement>('.chip-label, .chip-value')).reduce(
        (w, part) => (getComputedStyle(part).display === 'inline' ? w : w + Math.max(0, part.scrollWidth - part.clientWidth)),
        i.getBoundingClientRect().width,
      ),
    );
    const all = widths.reduce((a, w) => a + w, 0) + gap * Math.max(0, widths.length - 1);
    const moreWidth = more?.getBoundingClientRect().width ?? 0;
    // The button and the gap after it, whether the chips stand beside it or on the line below.
    const filters = box.parentElement;
    const before =
      (box.previousElementSibling?.getBoundingClientRect().width ?? 0) +
      (filters ? Number.parseFloat(getComputedStyle(filters).columnGap) || 0 : 0);
    const first = widths.length > 1 ? Math.min(all, (widths[0] ?? 0) + gap + moreWidth) : (widths[0] ?? 0);
    const chipsLeast = Math.ceil(first);
    if (chipsLeast !== this.chipsLeast()) this.chipsLeast.set(chipsLeast);
    const least = Math.ceil(before + first);
    if (least !== this.least()) this.least.set(least);
    let count = widths.length;
    if (all > room + 0.5) {
      let used = 0;
      count = 0;
      for (const w of widths) {
        const next = used + (count > 0 ? gap : 0) + w;
        if (next + gap + moreWidth > room + 0.5) break;
        used = next;
        count++;
      }
    }
    const squeezed = count === 0 && widths.length > 0;
    if (squeezed) count = 1;
    if (count !== this.shown()) this.shown.set(count);
    if (squeezed !== this.squeezed()) this.squeezed.set(squeezed);
  }
}
