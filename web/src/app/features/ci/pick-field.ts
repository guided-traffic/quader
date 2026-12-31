import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  afterRenderEffect,
  computed,
  inject,
  input,
  model,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { ApiError } from '../../api/problem';
import { asApiError } from '../../shared/paged-resource';
import { ActiveOption, heldEnter, optionDomId } from '../../shared/ui/active-option';
import { Loading } from '../../shared/ui/loading';
import { SHORT_SEARCH_MAX, SearchText, SearchTextHint } from '../../shared/ui/search-text';

/** One entry the field offers: its identity, what its row shows and a mark such as "Protected". */
export interface PickOption {
  readonly key: string;
  readonly primary: string;
  readonly secondary?: string;
  readonly icon: string;
  readonly mark?: string;
}

/** One page of entries and the cursor of the next, null on the last. */
export interface PickPage {
  readonly items: readonly PickOption[];
  readonly next: string | null;
}

/** Reads one page for the typed text; the signal cancels it when a newer text replaces it. */
export type PickLoader = (text: string, cursor: string | null, signal: AbortSignal) => Promise<PickPage>;

/** The pause after the last key before the field asks the provider (R-UI-281): every key would be a request at the provider. */
export const PICK_DEBOUNCE_MS = 300;

let nextId = 1;

/** Places the open list (fixed, in the top layer) under its field, as the principal field does (Q-UI-1146). */
function placeList(popup: HTMLElement, anchor: HTMLElement): void {
  const field = anchor.getBoundingClientRect();
  const cap = Math.min(window.innerHeight / 2, 384);
  const below = window.innerHeight - field.bottom - 12;
  const above = field.top - 12;
  const need = Math.min(popup.scrollHeight, cap);
  popup.style.insetInlineStart = `${field.left}px`;
  popup.style.inlineSize = `${field.width}px`;
  if (need > below && above > below) {
    const room = Math.min(cap, above);
    popup.style.maxBlockSize = `${room}px`;
    popup.style.insetBlockStart = `${field.top - 4 - Math.min(need, room)}px`;
  } else {
    popup.style.maxBlockSize = `${Math.max(0, Math.min(cap, below))}px`;
    popup.style.insetBlockStart = `${field.bottom + 4}px`;
  }
}

/**
 * A step of the pipeline picker (R-UI-281): a search field that lists the provider's matches as it is typed, as the person search
 * does (R-UI-150). The field asks the provider after a pause and keeps one request in flight: a newer text cancels the one before.
 * The list shows a page; **More** reads the next page of the same text. A refused read is handed to the dialog (`failed`), which
 * says it in full; the list says only that nothing was read.
 */
@Component({
  selector: 'quader-ci-pick-field',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Loading, SearchText, SearchTextHint],
  template: `
    <div class="field">
      <label class="field-label" [for]="inputId">{{ label() }}</label>
      <div #anchor class="anchor">
        <div class="box text-input" [class.readonly]="disabled()">
          @if (value(); as v) {
            <span class="material-icons mark" aria-hidden="true">{{ v.icon }}</span>
            <span class="chosen" translate="no" data-testid="pick-chosen">{{ v.primary }}</span>
            @if (v.mark) {
              <span class="badge">{{ v.mark }}</span>
            }
            @if (!disabled()) {
              <button type="button" class="clear" [attr.aria-label]="clearLabel()" (click)="clear()">
                <span class="material-icons" aria-hidden="true">close</span>
              </button>
            }
          } @else {
            <input
              class="bare"
              type="text"
              role="combobox"
              autocomplete="off"
              spellcheck="false"
              aria-autocomplete="list"
              [id]="inputId"
              [disabled]="disabled()"
              [attr.aria-expanded]="open()"
              [attr.aria-controls]="listId"
              [attr.aria-activedescendant]="activeId()"
              [attr.aria-describedby]="describedBy()"
              [attr.placeholder]="placeholder()"
              [quaderSearchText]="text()"
              [searchTextMax]="searchMax"
              [value]="text()"
              (input)="type($any($event.target).value)"
              (focus)="openList()"
              (blur)="close()"
              (keydown)="keydown($event)"
            />
          }
        </div>
        @if (open()) {
          <div #popup class="popup" popover="manual" (mousedown)="$event.preventDefault()">
            @if (bound(); as b) {
              <quader-search-text-hint [of]="b" />
            }
            <div role="listbox" class="list" [id]="listId" [attr.aria-label]="label()" [attr.aria-busy]="loading() ? 'true' : null">
              @for (o of items(); track o.key; let i = $index) {
                <div
                  role="option"
                  class="option"
                  tabindex="-1"
                  [id]="optionId(o)"
                  [class.active]="active.index() === i"
                  [attr.aria-selected]="active.index() === i"
                  (click)="choose(o)"
                  (keydown.enter)="choose(o)"
                  (mousemove)="active.pointer(i, $event)"
                >
                  <span class="material-icons mark" aria-hidden="true">{{ o.icon }}</span>
                  <span class="who">
                    <span class="primary" translate="no" [attr.title]="o.primary">{{ o.primary }}</span>
                    @if (o.secondary) {
                      <span class="secondary" [attr.title]="o.secondary">{{ o.secondary }}</span>
                    }
                  </span>
                  @if (o.mark) {
                    <span class="badge">{{ o.mark }}</span>
                  }
                </div>
              }
            </div>
            @if (loading()) {
              <quader-loading class="state" [status]="false">{{ loadingText() }}</quader-loading>
            } @else if (failedRead()) {
              <p class="state failed">{{ failedText }}</p>
            } @else if (items().length === 0) {
              <p class="state">{{ noneText() }}</p>
            } @else if (next()) {
              <button type="button" class="more btn btn-tertiary" (click)="more()">{{ moreText }}</button>
            }
          </div>
        }
      </div>
      @if (hint()) {
        <p class="hint" [id]="inputId + '-hint'">{{ hint() }}</p>
      }
      <p class="visually-hidden" role="status" aria-live="polite">{{ announcement() }}</p>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .hint {
      margin: 0;
    }
    .anchor {
      position: relative;
    }
    .box {
      display: flex;
      align-items: center;
      gap: var(--quader-space-2);
      inline-size: 100%;
      box-sizing: border-box;
    }
    .box:focus-within {
      outline: var(--quader-focus-ring);
      outline-offset: 1px;
    }
    .box.readonly {
      border-color: transparent;
      background: var(--quader-control-disabled-bg);
    }
    .bare {
      flex: 1 1 6rem;
      min-inline-size: 0;
      padding: 0;
      border: 0;
      background: transparent;
      color: inherit;
      font: inherit;
      outline: none;
    }
    .chosen {
      flex: 1 1 auto;
      min-inline-size: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .mark {
      flex: none;
      color: var(--quader-text-muted);
      font-size: 1.25rem;
    }
    .badge {
      flex: none;
      padding-inline: var(--quader-space-2);
      border-radius: var(--quader-pill-radius);
      background: var(--quader-badge-neutral-bg);
      box-shadow: inset 0 0 0 var(--quader-pill-outline) var(--quader-pill-border);
      color: var(--quader-badge-neutral-fg);
      font: var(--quader-type-body-small);
      white-space: nowrap;
    }
    .clear {
      flex: none;
      display: inline-flex;
      padding: 0;
      border: 0;
      border-radius: 50%;
      background: transparent;
      color: inherit;
      cursor: pointer;
    }
    .clear:focus-visible {
      outline: var(--quader-focus-ring);
    }
    .clear .material-icons {
      font-size: 1.125rem;
    }
    .popup {
      position: absolute;
      inset-block-start: calc(100% + var(--quader-space-1));
      inset-inline-start: 0;
      z-index: 900;
      box-sizing: border-box;
      inline-size: 100%;
      max-block-size: min(50vh, 24rem);
      margin: 0;
      overflow-y: auto;
      padding: var(--quader-space-1);
      border: 1px solid var(--quader-menu-border);
      border-radius: var(--quader-radius-m);
      background: var(--quader-menu-bg);
      color: var(--quader-control-fg);
      box-shadow: var(--quader-elevation-2);
      font-size: 0.875rem;
    }
    .popup:popover-open {
      position: fixed;
      inset-block-end: auto;
      inset-inline-end: auto;
    }
    /* The icon and the mark stand on the middle of the row's first line (R-UI-175); a second line (the default branch) hangs under it. */
    .option {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-3);
      padding: var(--quader-space-1) var(--quader-space-2);
      border-radius: var(--quader-radius-s);
      cursor: pointer;
    }
    /* On the hover fill the second line takes the colour of the row: the muted grey is 4.41:1 there in the dark scheme of Warm. */
    .option:hover,
    .option.active {
      --quader-text-muted: var(--quader-control-fg);
      background: var(--quader-menu-hover);
    }
    .option.active {
      outline: var(--quader-focus-ring);
      outline-offset: -2px;
    }
    .who {
      display: flex;
      flex: 1 1 auto;
      flex-direction: column;
      min-inline-size: 0;
      line-height: 1.25rem;
    }
    .option .mark,
    .option .badge {
      line-height: 1.25rem;
    }
    .primary,
    .secondary {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .secondary {
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
    }
    quader-search-text-hint:not(:empty) {
      padding: var(--quader-space-2);
    }
    .state {
      margin: 0;
      padding: var(--quader-space-2);
      color: var(--quader-text-muted);
    }
    .state.failed {
      color: var(--quader-status-bad);
    }
    .more {
      inline-size: 100%;
    }
  `,
})
export class PickField {
  readonly label = input.required<string>();
  readonly hint = input<string | null>(null);
  readonly placeholder = input<string | null>(null);
  readonly disabled = input(false);
  /** What the list says while it reads, such as "Searching the repositories…". */
  readonly loadingText = input.required<string>();
  /** What an empty answer says. */
  readonly noneText = input.required<string>();
  readonly load = input.required<PickLoader>();
  readonly value = model<PickOption | null>(null);
  /** A refused read, for the dialog to say in full (R-UI-216); null once a read answers. */
  readonly failed = output<ApiError | null>();

  protected readonly inputId = `ci-pick-${nextId++}`;
  protected readonly listId = `${this.inputId}-list`;
  protected readonly text = signal('');
  /** The most characters every search of the picker takes (R-CI-038). */
  protected readonly searchMax = SHORT_SEARCH_MAX;
  /** The bound of the field's text; null while a chosen entry stands in its place. */
  protected readonly bound = viewChild(SearchText);
  protected readonly describedBy = computed(() => {
    const ids = [this.hint() ? `${this.inputId}-hint` : '', this.bound()?.hintId() ?? ''].filter(Boolean);
    return ids.length ? ids.join(' ') : null;
  });
  protected readonly open = signal(false);
  protected readonly items = signal<readonly PickOption[]>([]);
  protected readonly next = signal<string | null>(null);
  protected readonly loading = signal(false);
  protected readonly failedRead = signal(false);
  protected readonly active = new ActiveOption(() => this.items().map((o) => o.key));
  protected readonly activeId = computed(() => {
    const i = this.active.index();
    const o = this.items()[i];
    return o ? this.optionId(o) : null;
  });
  protected readonly moreText = $localize`:@@ci.pick.more:Show more`;
  protected readonly failedText = $localize`:@@ci.pick.failed:Nothing could be read. The notice above says why.`;
  protected readonly clearLabel = computed(() => $localize`:@@ci.pick.clear:Clear ${this.label()}:field:`);
  protected readonly announcement = computed(() => {
    if (!this.open() || this.loading()) return '';
    const n = this.items().length;
    return n === 1 ? $localize`:@@ci.pick.one-match:1\u00a0match.` : $localize`:@@ci.pick.matches:${n}:count:\u00a0matches.`;
  });

  private readonly anchor = viewChild<ElementRef<HTMLElement>>('anchor');
  private readonly popup = viewChild<ElementRef<HTMLElement>>('popup');
  private abort: AbortController | null = null;
  private timer: ReturnType<typeof setTimeout> | null = null;
  /** The text the list holds the matches of; a read for another text replaces it. */
  private listed: string | null = null;

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.abort?.abort();
      if (this.timer) clearTimeout(this.timer);
    });
    afterRenderEffect((onCleanup) => {
      const popup = this.popup()?.nativeElement;
      const anchor = this.anchor()?.nativeElement;
      this.items();
      this.loading();
      if (!popup || !anchor || typeof popup.showPopover !== 'function') return;
      if (!popup.matches(':popover-open')) popup.showPopover();
      const place = (): void => placeList(popup, anchor);
      place();
      window.addEventListener('scroll', place, true);
      window.addEventListener('resize', place);
      onCleanup(() => {
        window.removeEventListener('scroll', place, true);
        window.removeEventListener('resize', place);
      });
    });
  }

  protected optionId(o: PickOption): string {
    return optionDomId(`${this.inputId}-option`, o.key);
  }

  /** Opens the list; the first page of the empty text when nothing was listed yet. */
  protected openList(): void {
    if (this.disabled()) return;
    this.open.set(true);
    if (this.listed !== this.text().trim() && !this.loading()) this.schedule(0);
  }

  protected close(): void {
    this.open.set(false);
    this.active.clear();
  }

  protected type(text: string): void {
    this.text.set(text);
    this.open.set(true);
    this.active.clear();
    this.schedule(PICK_DEBOUNCE_MS);
  }

  /** Asks again after the pause: the read before is cancelled now, so one request is in flight at most (R-UI-281). */
  private schedule(wait: number): void {
    if (this.timer) clearTimeout(this.timer);
    this.abort?.abort();
    this.loading.set(true);
    this.timer = setTimeout(() => void this.read(null), wait);
  }

  protected more(): void {
    if (this.next() && !this.loading()) void this.read(this.next());
  }

  private async read(cursor: string | null): Promise<void> {
    this.timer = null;
    this.abort?.abort();
    const abort = new AbortController();
    this.abort = abort;
    const text = this.text().trim();
    this.loading.set(true);
    try {
      const page = await this.load()(text, cursor, abort.signal);
      if (abort.signal.aborted) return;
      this.items.set(cursor ? [...this.items(), ...page.items] : page.items);
      this.next.set(page.next);
      this.listed = text;
      this.failedRead.set(false);
      this.failed.emit(null);
    } catch (e) {
      if (abort.signal.aborted) return;
      if (!cursor) this.items.set([]);
      this.next.set(null);
      this.failedRead.set(true);
      // The dialog says the refusal in full above the steps; the list closes rather than repeat it.
      this.close();
      this.failed.emit(asApiError(e));
    } finally {
      if (this.abort === abort) {
        this.loading.set(false);
        this.abort = null;
      }
    }
  }

  protected keydown(event: KeyboardEvent): void {
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        this.open.set(true);
        this.active.next();
        return;
      case 'ArrowUp':
        event.preventDefault();
        this.active.previous();
        return;
      case 'Escape':
        if (this.open()) {
          event.preventDefault();
          event.stopPropagation();
          this.close();
        }
        return;
      case 'Enter': {
        if (heldEnter(event)) return;
        const o = this.items()[this.active.index()];
        if (o) {
          event.preventDefault();
          this.choose(o);
        }
      }
    }
  }

  protected choose(o: PickOption): void {
    this.value.set(o);
    this.close();
  }

  protected clear(): void {
    this.value.set(null);
    this.text.set('');
    this.listed = null;
    this.items.set([]);
  }
}
