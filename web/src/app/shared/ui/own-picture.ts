import { Component, Signal, computed, input, signal } from '@angular/core';

/** The picture of a mark: the address to load, null while the mark shows what stands there without one. */
export interface ShownPicture {
  readonly src: Signal<string | null>;
  /** The picture at `src` could not be loaded: it gives way, until another address comes. */
  failed(): void;
}

/** What a mark shows of the picture at `url` (R-UI-051): nothing without one and while it cannot be loaded; a new address is tried again. */
export function shownPicture(url: Signal<string | null | undefined>): ShownPicture {
  const broken = signal<string | null>(null);
  const src = computed(() => {
    const address = url() || null;
    return address === broken() ? null : address;
  });
  return { src, failed: () => broken.set(src()) };
}

/**
 * `<quader-own-picture [url] size>`: a repository's own picture (R-UI-051) on its white ground, and what is projected where there is none
 * or it cannot be loaded; with nothing projected it takes no room then. `size`: `head`, 40 px, before the heading of its pages; `card`,
 * 64 px, on the card that sets it. The corners are a mark's of 32 px in proportion. Decorative: the name stands beside it.
 */
@Component({
  selector: 'quader-own-picture',
  template: `@if (picture.src(); as src) {<img loading="lazy" decoding="async" alt="" width="64" height="64" draggable="false" [src]="src" (error)="picture.failed()" />} @else {<ng-content />}`,
  host: { '[class.quader-picture]': 'picture.src() !== null', '[class.on-card]': "size() === 'card'", 'aria-hidden': 'true' },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      inline-size: 2.5rem;
      block-size: 2.5rem;
    }
    /* Its middle on the middle of the heading's first line, whose size follows the window (page-header.ts). */
    :host(:not(.on-card)) {
      margin-block-start: calc((var(--quader-heading-1) * 1.25 - 2.5rem) / 2);
    }
    :host(.on-card) {
      inline-size: 4rem;
      block-size: 4rem;
      font-size: 4rem;
      color: var(--quader-text-muted);
    }
    :host(.quader-picture) {
      border-radius: 18.75%;
    }
    :host(:empty) {
      display: none;
    }
  `,
})
export class OwnPicture {
  readonly url = input.required<string | null | undefined>();
  readonly size = input.required<'head' | 'card'>();

  protected readonly picture = shownPicture(this.url);
}
