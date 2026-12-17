import { Component, DestroyRef, ElementRef, afterRenderEffect, computed, inject, input, signal, untracked, viewChild } from '@angular/core';

let nextDescriptionId = 1;

/**
 * The description of a list's row (R-UI-275): at most two lines of at most 64 characters' width, cut with an ellipsis, its whole text
 * the title where it is cut, and where it is
 * cut a small **Show more** under it that opens the whole text downward, in the same cell (Q-UI-1658, Q-UI-1659). Opened it grows the row's
 * height and never its width: the measure is the same open and closed, so the column's widths do not follow it (Q-UI-1658).
 *
 * Whether it is cut is measured, never guessed by the text's length: the text is laid out clamped and compared with its whole height,
 * again when its width or its text changes. A description that fits shows no toggle. The toggle is a button of its own: it does not
 * open the row's other expander (a package's versions) and is not opened by it, and its accessible name says whose description it
 * opens.
 *
 * The look of the text is the place's (a list's `.secondary` under a name, a column's text): the caller puts its class on the element.
 * A list may make it one line without **Show more** (`--quader-description-lines: 1`, `--quader-description-more: none`: the repositories'
 * table, R-UI-292).
 */
@Component({
  selector: 'quader-row-description',
  host: { '[class.open]': 'open()' },
  template: `
    <span #body class="text" [class.clamped]="!open()" [id]="textId" [attr.translate]="asWritten() ? 'no' : null" [attr.title]="cut() && !open() ? text() : null">{{ text() }}</span>
    @if (cut() || open()) {
      <button
        type="button"
        class="toggle"
        [attr.aria-expanded]="open()"
        [attr.aria-controls]="textId"
        [attr.aria-label]="toggleName()"
        (click)="flip($event)"
      >
        {{ open() ? lessWord : moreWord }}
      </button>
    }
  `,
  styles: `
    :host {
      display: block;
      white-space: normal;
      font-weight: 400;
    }
    /* The measure: two lines of at most 64 characters, the same open and closed. A long word (an address) breaks inside itself, so
       it never widens its column's least width. */
    .text {
      display: block;
      max-inline-size: 64ch;
      overflow-wrap: anywhere;
    }
    /* Two lines, or the lines a list asks for with --quader-description-lines (the repositories' table: one, R-UI-292). */
    .clamped {
      display: -webkit-box;
      overflow: hidden;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: var(--quader-description-lines, 2);
      line-clamp: var(--quader-description-lines, 2);
    }
    /* A word, not a control: the text's size, the link's colour, its own line under the text, as tall as that line. A list whose
       description is one line leaves it out (--quader-description-more: none), the whole text the title. */
    .toggle {
      display: var(--quader-description-more, block);
      margin: 0;
      padding: 0;
      border: 0;
      background: none;
      color: var(--quader-link);
      font: inherit;
      line-height: inherit;
      cursor: pointer;
      text-align: start;
    }
    .toggle:hover {
      text-decoration: underline;
    }
    .toggle:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 1px;
      border-radius: var(--quader-radius-s);
    }
  `,
})
export class RowDescription {
  /** The description. */
  readonly text = input.required<string>();
  /** Whose description it is (the row's name): the toggle's accessible name says it. */
  readonly of = input.required<string>();
  /** The text is as someone wrote it and is not translated by the browser; false for a description the product words. */
  readonly asWritten = input(true);

  protected readonly textId = `quader-row-description-${nextDescriptionId++}`;
  /** The whole text is shown. */
  protected readonly open = signal(false);
  /** The clamped text holds less than the whole: measured. */
  protected readonly cut = signal(false);

  protected readonly moreWord = $localize`:@@row-description.more:Show more`;
  protected readonly lessWord = $localize`:@@row-description.less:Show less`;
  protected readonly toggleName = computed(() =>
    this.open()
      ? $localize`:@@row-description.less-name:Show less of the description of ${this.of()}:name:`
      : $localize`:@@row-description.more-name:Show more of the description of ${this.of()}:name:`,
  );

  private readonly textRef = viewChild.required<ElementRef<HTMLElement>>('body');

  constructor() {
    let resized: ResizeObserver | undefined;
    let frame = 0;
    let lastWidth = -1;
    afterRenderEffect(() => {
      this.text();
      const el = this.textRef().nativeElement;
      untracked(() => this.measure(el));
      if (!resized && typeof ResizeObserver !== 'undefined') {
        // Only a change of the width can cut the text or leave it whole; the height changes with opening, which measures nothing new.
        // The measurement waits for the next frame, so the toggle it adds starts no second round of the page's observers.
        resized = new ResizeObserver((entries) => {
          const width = entries[entries.length - 1]?.contentRect.width ?? -1;
          if (width === lastWidth) return;
          lastWidth = width;
          cancelAnimationFrame(frame);
          frame = requestAnimationFrame(() => this.measure(el));
        });
        resized.observe(el);
      }
    });
    // A web font that arrives late changes where the lines break, and where the text's width is its column's, not its 64 characters', it
    // does so without a change of the width the observer would see: every font that finishes loading measures again, also one whose load
    // starts after this description was drawn (the `ready` of that moment had resolved already, and the cut stayed the fallback font's).
    const fonts = typeof document !== 'undefined' ? document.fonts : undefined;
    const fontsLoaded = () => this.measure(this.textRef().nativeElement);
    void fonts?.ready.then(fontsLoaded);
    fonts?.addEventListener?.('loadingdone', fontsLoaded);
    inject(DestroyRef).onDestroy(() => {
      resized?.disconnect();
      fonts?.removeEventListener?.('loadingdone', fontsLoaded);
      if (frame) cancelAnimationFrame(frame);
    });
  }

  /**
   * Whether the text is cut at two lines: laid out clamped (an opened one for this measurement only, in the same task, so nothing is
   * painted between) and its whole height compared with the clamped one's.
   */
  private measure(el: HTMLElement): void {
    const opened = !el.classList.contains('clamped');
    if (opened) el.classList.add('clamped');
    const cut = el.scrollHeight > el.clientHeight + 1;
    if (opened) el.classList.remove('clamped');
    if (cut !== this.cut()) this.cut.set(cut);
  }

  protected flip(event: Event): void {
    // The toggle is the description's alone: a row that opens on a click (a package's versions) is not opened by it.
    event.stopPropagation();
    this.open.update((o) => !o);
  }
}
