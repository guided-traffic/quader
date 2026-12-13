import { DestroyRef, Directive, ElementRef, afterEveryRender, booleanAttribute, inject, input } from '@angular/core';

/**
 * A textarea as tall as its text (R-UI-215: no scroll region of its own): its height follows its lines as they wrap in the width it is
 * given, and its `rows` stay its least. It carries `area-grow`, which the render check `inner-scroll` reads: a growing textarea that
 * scrolls is a finding. The one helper of every textarea that grows: a list of one entry per line, a block of keys, a reason.
 *
 * The height is set when the text changes (typed, or bound from outside), when the rows change and when a new width wraps the lines
 * anew; a textarea that is not laid out yet (inside a closed section that renders nothing) keeps its rows until it is.
 * `[quaderGrow]="false"` leaves the textarea as it is.
 */
@Directive({
  selector: 'textarea[quaderGrow]',
  host: { '[class.area-grow]': 'quaderGrow()', '(input)': 'fit()' },
})
export class GrowArea {
  readonly quaderGrow = input(true, { transform: booleanAttribute });

  private readonly el = inject<ElementRef<HTMLTextAreaElement>>(ElementRef).nativeElement;
  /** What the last fit measured: the text, the rows and the width; null before the first. */
  private fitted: { readonly text: string; readonly rows: number; readonly width: number } | null = null;

  constructor() {
    // A test without layout has no ResizeObserver, and no wrapping to follow. The new height is set in the next frame, not in the
    // observer's callback: a size changed inside it is a notification the browser cannot deliver, and reports as an error.
    let frame = 0;
    const resize =
      typeof ResizeObserver === 'undefined'
        ? null
        : new ResizeObserver(() => {
            if (this.el.clientWidth === this.fitted?.width || frame) return;
            frame = requestAnimationFrame(() => {
              frame = 0;
              if (this.el.clientWidth !== this.fitted?.width) this.fit();
            });
          });
    resize?.observe(this.el);
    inject(DestroyRef).onDestroy(() => {
      resize?.disconnect();
      if (frame) cancelAnimationFrame(frame);
    });
    // A value bound from outside changes without an input event: after a render the text is compared, and measured only when it changed.
    afterEveryRender(() => {
      const f = this.fitted;
      if (!f || f.text !== this.el.value || f.rows !== this.el.rows) this.fit();
    });
  }

  protected fit(): void {
    if (!this.quaderGrow()) {
      if (this.fitted) this.el.style.blockSize = '';
      this.fitted = null;
      return;
    }
    if (!fitToText(this.el)) return;
    this.fitted = { text: this.el.value, rows: this.el.rows, width: this.el.clientWidth };
  }
}

/**
 * Sets a textarea's height to its text's: its content's height and its borders, at least its rows. False where it is not laid out (no
 * width), which leaves it as it is.
 */
export function fitToText(el: HTMLTextAreaElement): boolean {
  if (el.clientWidth === 0) return false;
  el.style.blockSize = 'auto';
  const s = getComputedStyle(el);
  // scrollHeight holds the padding, not the borders; a content box holds neither.
  const extra =
    s.boxSizing === 'border-box'
      ? (parseFloat(s.borderTopWidth) || 0) + (parseFloat(s.borderBottomWidth) || 0)
      : -((parseFloat(s.paddingTop) || 0) + (parseFloat(s.paddingBottom) || 0));
  el.style.blockSize = `${el.scrollHeight + extra}px`;
  return true;
}
