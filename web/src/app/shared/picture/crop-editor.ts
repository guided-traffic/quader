import { Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, input, model, signal, viewChild } from '@angular/core';
import { formatNumber } from '@angular/common';
import { buildLocale } from '../format-count';
import { Cut, FIT, Point, SLIDER_MAX, keyed, maxZoom, move, pinch, sliderOf, wheelScale, zoomOfSlider, zoomTo } from './crop';

/** The frame's side as a share of the editor's height. */
const FRAME = 0.8;
/** How long the zoom rests before it is said. */
const SAY_AFTER_MS = 600;

/** The event Safari has for a trackpad's pinch, which every other browser sends as a turn of the wheel with `ctrlKey`. */
interface GestureEvent extends UIEvent {
  readonly scale: number;
  readonly clientX: number;
  readonly clientY: number;
}

/**
 * The editor of the crop dialog (R-UI-301): the picture under a frame that stands still, moved and zoomed by the pointer, the wheel, two
 * fingers and the keyboard, with the slider and **Fit** below. The picture's own canvas stands in the page and only its box changes, so
 * nothing is drawn while it moves. `cut` is not rounded to the picture's pixels: `place` does that where the cut is shown small or sent.
 */
@Component({
  selector: 'quader-crop-editor',
  template: `
    <div
      #stage
      class="stage"
      role="application"
      i18n-aria-label="@@picture.section"
      aria-label="Picture section"
      aria-describedby="crop-hint crop-keys"
      [attr.tabindex]="picture() ? 0 : null"
      [attr.aria-disabled]="held() ? 'true' : null"
      [class.held]="held()"
      (pointerdown)="down($event)"
      (pointermove)="moved($event)"
      (pointerup)="up($event)"
      (pointercancel)="up($event)"
      (keydown)="key($event)"
    >
      <div #ground class="ground"></div>
      @if (picture()) {
        <div class="frame" [class.round]="round()"></div>
      } @else {
        <div class="waiting"><ng-content /></div>
      }
    </div>
    <p id="crop-hint" class="hint" i18n="@@picture.hint">Drag the image to move it; the mouse wheel or the slider zooms.</p>
    <p id="crop-keys" class="visually-hidden" i18n="@@picture.keys">The arrow keys move it, plus and minus zoom, and 0&nbsp;fits it.</p>
    <div class="zoom">
      <label class="field-label" for="crop-zoom" i18n="@@picture.zoom">Zoom</label>
      <input
        id="crop-zoom"
        type="range"
        class="slider"
        min="0"
        [attr.max]="sliderMax"
        [value]="slider()"
        [style.--share]="slider() + '%'"
        [disabled]="held() || !zoomable()"
        [attr.aria-valuetext]="zoomText()"
        (input)="slid($any($event.target).value)"
      />
      <button class="btn btn-default" type="button" [disabled]="held()" (click)="fit()" i18n="@@picture.fit">Fit</button>
    </div>
    <p class="visually-hidden" role="status">{{ said() }}</p>
  `,
  styles: `
    :host {
      display: block;
    }
    .stage {
      position: relative;
      /* The dialog gives the height: the dialog alone knows the room its other parts take. */
      block-size: var(--crop-height);
      max-inline-size: 100%;
      aspect-ratio: 6 / 5;
      margin-inline: auto;
      container-type: size;
      overflow: hidden;
      border-radius: var(--quader-radius-l);
      background: var(--quader-surface-variant);
      touch-action: none;
      user-select: none;
      cursor: grab;
      &:active {
        cursor: grabbing;
      }
      &.held {
        cursor: default;
      }
      &:focus-visible {
        outline: var(--quader-focus-ring);
        outline-offset: 2px;
      }
    }
    .frame {
      position: absolute;
      inset: 10cqh auto auto calc(50% - 40cqh);
      inline-size: 80cqh;
      block-size: 80cqh;
      border-radius: 18.75%;
      box-shadow:
        0 0 0 2px var(--quader-crop-frame),
        0 0 0 100cqw var(--quader-crop-dim);
      pointer-events: none;
      &.round {
        border-radius: 50%;
      }
    }
    .waiting {
      display: grid;
      place-items: center;
      block-size: 100%;
      padding: var(--quader-space-3);
    }
    .hint {
      margin-block-start: var(--quader-space-2);
      text-wrap: pretty;
    }
    .zoom {
      display: flex;
      align-items: center;
      gap: var(--quader-space-3);
      margin-block-start: var(--quader-space-3);
      .slider {
        flex: 1 1 auto;
        min-inline-size: 0;
      }
    }
  `,
})
export class CropEditor {
  /** The picture; null while it loads, when the projected content stands in its place. */
  readonly picture = input.required<HTMLCanvasElement | null>();
  readonly cut = model.required<Cut>();
  /** The frame is a circle, a user's; otherwise a square with rounded corners. */
  readonly round = input(false);
  /** Nothing moves while the picture is sent. */
  readonly locked = input(false);

  private readonly stage = viewChild.required<ElementRef<HTMLElement>>('stage');
  private readonly ground = viewChild.required<ElementRef<HTMLElement>>('ground');
  protected readonly held = computed(() => this.locked() || this.picture() === null);
  protected readonly zoomable = computed(() => maxZoom(this.size()) > 1);
  protected readonly slider = computed(() => Math.round(sliderOf(this.size(), this.cut().zoom)));
  protected readonly sliderMax = SLIDER_MAX;
  protected readonly zoomText = computed(() => formatNumber(this.cut().zoom, buildLocale(), '1.0-1'));
  protected readonly said = signal('');

  private readonly size = computed(() => {
    const canvas = this.picture();
    return canvas ? { width: canvas.width, height: canvas.height } : { width: 1, height: 1 };
  });

  /** The pointers on the editor, where each is; a gesture runs from `start`, taken anew when one comes or goes. */
  private readonly pointers = new Map<number, Point>();
  private start: { readonly cut: Cut; readonly at: readonly Point[] } | null = null;
  private sayTimer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    effect(() => {
      const canvas = this.picture();
      this.ground().nativeElement.replaceChildren(...(canvas ? [canvas] : []));
    });
    effect(() => {
      const canvas = this.picture();
      if (!canvas) return;
      const { zoom, x, y } = this.cut();
      const { width, height } = this.size();
      // The picture's size in sides of the frame, which is 80 % of the editor's height.
      const unit = (zoom * FRAME * 100) / Math.min(width, height);
      Object.assign(canvas.style, {
        position: 'absolute',
        background: 'var(--quader-avatar-ground)',
        width: `${width * unit}cqh`,
        height: `${height * unit}cqh`,
        left: `calc(50% - ${x * width * unit}cqh)`,
        top: `calc(50% - ${y * height * unit}cqh)`,
      });
    });
    // Not from the template, whose listeners a browser may take as passive: the page would scroll and the browser would zoom it.
    afterNextRender(() => {
      const stage = this.stage().nativeElement;
      stage.addEventListener('wheel', (e) => this.wheel(e), { passive: false });
      let from = this.cut();
      const pinching = (type: string, act: (e: GestureEvent) => void): void =>
        stage.addEventListener(type, (e) => {
          e.preventDefault();
          // Two fingers on the screen are the pointers' business.
          if (this.pointers.size === 0 && !this.held()) act(e as GestureEvent);
        });
      pinching('gesturestart', () => (from = this.cut()));
      pinching('gesturechange', (e) => {
        const at = this.pointOf(e);
        this.zoomed(move(this.size(), from, at, at, e.scale));
      });
    });
    inject(DestroyRef).onDestroy(() => clearTimeout(this.sayTimer));
  }

  protected down(e: PointerEvent): void {
    if (this.held() || e.button !== 0 || this.pointers.size === 2) return;
    this.stage().nativeElement.setPointerCapture(e.pointerId);
    this.pointers.set(e.pointerId, this.pointOf(e));
    this.restart();
  }

  protected moved(e: PointerEvent): void {
    if (!this.pointers.has(e.pointerId) || !this.start || this.held()) return;
    this.pointers.set(e.pointerId, this.pointOf(e));
    const [a, b] = this.pointers.values();
    const [fromA, fromB] = this.start.at;
    if (!a || !fromA) return;
    if (b && fromB) this.zoomed(pinch(this.size(), this.start.cut, [fromA, fromB], [a, b]));
    else this.cut.set(move(this.size(), this.start.cut, fromA, a));
  }

  protected up(e: PointerEvent): void {
    if (this.pointers.delete(e.pointerId)) this.restart();
  }

  protected key(e: KeyboardEvent): void {
    if (this.held() || e.ctrlKey || e.metaKey || e.altKey) return;
    const cut = keyed(this.size(), this.cut(), e.key, e.shiftKey);
    if (!cut) return;
    e.preventDefault();
    if (cut.zoom === this.cut().zoom) this.cut.set(cut);
    else this.zoomed(cut);
  }

  protected slid(value: string): void {
    this.cut.set(zoomTo(this.size(), this.cut(), zoomOfSlider(this.size(), Number(value))));
  }

  protected fit(): void {
    this.zoomed(FIT);
  }

  private wheel(e: WheelEvent): void {
    e.preventDefault();
    if (this.held()) return;
    const at = this.pointOf(e);
    this.zoomed(move(this.size(), this.cut(), at, at, wheelScale(e.deltaY, e.ctrlKey)));
  }

  private restart(): void {
    this.start = this.pointers.size > 0 ? { cut: this.cut(), at: [...this.pointers.values()] } : null;
  }

  /** Where on the editor an event is, from the frame's centre in sides of the frame. */
  private pointOf(e: { readonly clientX: number; readonly clientY: number }): Point {
    const box = this.stage().nativeElement.getBoundingClientRect();
    const side = box.height * FRAME || 1;
    return { x: (e.clientX - box.left - box.width / 2) / side, y: (e.clientY - box.top - box.height / 2) / side };
  }

  /** A new zoom that no control says by itself: once it rests, the live text says it. */
  private zoomed(cut: Cut): void {
    this.cut.set(cut);
    clearTimeout(this.sayTimer);
    this.sayTimer = setTimeout(
      () => this.said.set($localize`:@@picture.zoom-said:Zoom ${this.zoomText()}:zoom:`),
      SAY_AFTER_MS,
    );
  }
}
