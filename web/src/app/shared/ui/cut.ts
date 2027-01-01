import { DestroyRef, ElementRef, Signal, afterRenderEffect, inject, signal, untracked } from '@angular/core';

/** The class that cuts a text to its lines (`-webkit-line-clamp`) or to its line (an ellipsis); its look is the place's. */
export const CLAMPED = 'clamped';

export interface CutOptions {
  /** The element that holds the text and, cut, carries {@link CLAMPED}; undefined where the place shows none, which is not cut. */
  readonly element: () => ElementRef<HTMLElement> | undefined;
  /** What the element shows: it is measured again when this changes. */
  readonly text: () => unknown;
  /** The box whose width decides where the lines break; the element itself where it is a block. */
  readonly box?: (el: HTMLElement) => HTMLElement;
}

/**
 * Whether a text holds more than its place shows, measured and never guessed by its length (R-UI-275, Q-UI-142340): the text is laid out
 * clamped and compared with its whole size, again when its width or its text changes. Called in an injection context.
 */
export function cutText(options: CutOptions): Signal<boolean> {
  const cut = signal(false);
  // Clamped for the measurement only where it is not (opened, or a text that fits), in the same task, so nothing is painted between.
  const measure = (): void => {
    const el = options.element()?.nativeElement;
    if (!el) return cut.set(false);
    const whole = !el.classList.contains(CLAMPED);
    if (whole) el.classList.add(CLAMPED);
    cut.set(el.scrollHeight > el.clientHeight + 1 || el.scrollWidth > el.clientWidth + 1);
    if (whole) el.classList.remove(CLAMPED);
  };
  let resized: ResizeObserver | undefined;
  let observed: HTMLElement | undefined;
  let frame = 0;
  let lastWidth = -1;
  afterRenderEffect(() => {
    options.text();
    const el = options.element()?.nativeElement;
    untracked(measure);
    const box = el && (options.box?.(el) ?? el);
    if (box === observed || typeof ResizeObserver === 'undefined') return;
    observed = box;
    if (!resized) {
      // Only a change of the width can cut the text or leave it whole; the height changes with opening, which measures nothing new.
      // The measurement waits for the next frame, so the toggle it adds starts no second round of the page's observers.
      resized = new ResizeObserver((entries) => {
        const width = entries[entries.length - 1]?.contentRect.width ?? -1;
        if (width === lastWidth) return;
        lastWidth = width;
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(measure);
      });
    }
    resized.disconnect();
    if (box) resized.observe(box);
  });
  // A web font that arrives late changes where the lines break, and where the text's width is its column's, not its own, it does so
  // without a change of the width the observer would see: every font that finishes loading measures again, also one whose load starts
  // after this text was drawn (the `ready` of that moment had resolved already, and the cut stayed the fallback font's).
  const fonts = typeof document !== 'undefined' ? document.fonts : undefined;
  void fonts?.ready.then(measure);
  fonts?.addEventListener?.('loadingdone', measure);
  inject(DestroyRef).onDestroy(() => {
    resized?.disconnect();
    fonts?.removeEventListener?.('loadingdone', measure);
    if (frame) cancelAnimationFrame(frame);
  });
  return cut.asReadonly();
}
