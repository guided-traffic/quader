import { LiveAnnouncer } from '@angular/cdk/a11y';
import { Component, DestroyRef, Directive, ElementRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { textFold } from '../text-fold';

/** The most characters a search text of a list holds, `q` and `keyword` (R-API-011, `SearchTextMax` of the server's edge/list.go). */
export const SEARCH_TEXT_MAX = 256;
/** The most characters the suggestions, the file search by name, the search of the documentation and the picker of CI take. */
export const SHORT_SEARCH_MAX = 100;
/** The most characters the search in a version's documentation takes (R-ANS-036, `rows.MaxDocQueryLength` of the server). */
export const DOC_SEARCH_MAX = 512;

/** The characters of a text as the server counts them, by code point: an emoji is one, where `maxlength` and `length` count two. */
export function characters(text: string): number {
  return [...text].length;
}

/** The text as far as a search takes it: its first `max` characters, never half of one, without a NUL, which no filter may hold. */
export function searchable(text: string, max: number): string {
  const plain = text.replaceAll('\0', '');
  return plain.length <= max ? plain : [...plain].slice(0, max).join('');
}

/**
 * Every word of the text is part of one of the names, as the suggestions compare them (R-API-062). A match for which it is false is only
 * like the text (Q-API-7500), and no field takes it by itself.
 */
export function holdsText(text: string, ...names: readonly (string | null | undefined)[]): boolean {
  const held = names.map((n) => textFold(n ?? ''));
  return textFold(text.trim())
    .split(/\s+/)
    .every((word) => held.some((name) => name.includes(word)));
}

let nextId = 1;

/**
 * A search field that holds no more than the server's search takes (Q-UI-2626). A longer text, typed or pasted, is cut at the bound before
 * the field's own `(input)` hears it, so a search the server refuses for its length is never sent; `<quader-search-text-hint>` says that it
 * was cut. A text being composed (an input method) is cut when the composition ends, and heard then.
 *
 * `quaderSearchText` is the text the screen keeps for the field, by which the hint goes with the text it speaks of.
 */
@Directive({
  selector: 'input[quaderSearchText]',
  exportAs: 'quaderSearchText',
  host: { '[attr.aria-describedby]': 'hintId()' },
})
export class SearchText {
  readonly quaderSearchText = input.required<string>();
  /** The bound in characters; null for a field whose text is no search text (a path). */
  readonly searchTextMax = input<number | null>(SEARCH_TEXT_MAX);

  private readonly cutTo = signal<string | null>(null);
  /** The field shows what was left of a longer text. A screen trims its text and brings it back from the address, so the ends do not count. */
  readonly cut = computed(() => {
    const left = this.cutTo();
    return left !== null && this.quaderSearchText().trim() === left.trim();
  });

  readonly id = `quader-search-text-${nextId++}`;
  /** A hint stands on the screen for this field; one in a list under the field stands only while the list is open. */
  readonly hinted = signal(false);
  /** The id of the hint while it is shown: the field's description. */
  readonly hintId = computed(() => (this.cut() && this.hinted() ? this.id : null));

  constructor() {
    const field = inject<ElementRef<HTMLInputElement>>(ElementRef).nativeElement;
    // In the capture phase, before the listeners of the field's template.
    const hear = (event: Event): void => {
      if ((event as InputEvent).isComposing) {
        if (this.over(field.value)) event.stopImmediatePropagation();
      } else this.bound(field);
    };
    const composed = (): void => {
      if (this.bound(field)) field.dispatchEvent(new Event('input', { bubbles: true }));
    };
    field.addEventListener('input', hear, { capture: true });
    field.addEventListener('compositionend', composed);
    inject(DestroyRef).onDestroy(() => {
      field.removeEventListener('input', hear, { capture: true });
      field.removeEventListener('compositionend', composed);
    });
  }

  private over(text: string): boolean {
    const max = this.searchTextMax();
    return max !== null && searchable(text, max) !== text;
  }

  /** Cuts the field's text at the bound, the caret where it stood; whether it had to. */
  private bound(field: HTMLInputElement): boolean {
    const max = this.searchTextMax();
    if (max === null || !this.over(field.value)) return false;
    const caret = field.selectionStart ?? field.value.length;
    const long = characters(field.value.replaceAll('\0', '')) > max;
    const text = searchable(field.value, max);
    field.value = text;
    field.setSelectionRange(Math.min(caret, text.length), Math.min(caret, text.length));
    if (long) this.cutTo.set(text);
    return true;
  }
}

/**
 * The muted line of a search field whose text was cut (Q-UI-2626): under the field, or first in the list that is open under it. It is
 * nothing to a screen reader until there is something to say, which it then hears once, politely, and as the field's description.
 */
@Component({
  selector: 'quader-search-text-hint',
  template: `@if (of().cut()) {<p class="hint" [id]="of().id">{{ sentence() }}</p>}`,
  host: { '[attr.role]': "of().cut() ? 'note' : null", '[attr.aria-label]': 'of().cut() ? label : null' },
  styles: `
    /* In a row that wraps, a line of its own: below the row, and right under the field where that has a line of its own already. */
    :host {
      display: block;
      flex: 1 0 100%;
      order: 1;
    }
    :host:empty {
      display: none;
    }
    .hint {
      margin: 0;
    }
    @container content (max-width: 36rem) {
      :host {
        order: 0;
      }
    }
  `,
})
export class SearchTextHint {
  /** The field the hint speaks of: `#text="quaderSearchText"` on its input. */
  readonly of = input.required<SearchText>();

  protected readonly label = $localize`:@@search-text.label:Note on the search text`;
  protected readonly sentence = computed(
    () => $localize`:@@search-text.cut:The text was cut to ${this.of().searchTextMax() ?? 0}:count:\u00a0characters, the most this search takes.`,
  );

  constructor() {
    const announcer = inject(LiveAnnouncer); // shown-text: a sentence of its own with a number
    effect(() => {
      if (this.of().cut()) void announcer.announce(untracked(this.sentence), 'polite');
    });
    // A hint in a list that opens and closes tells the field whether it is there to describe it.
    effect((onCleanup) => {
      const field = this.of();
      untracked(() => field.hinted.set(true));
      onCleanup(() => field.hinted.set(false));
    });
  }
}
