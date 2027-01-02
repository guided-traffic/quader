import { ConnectedPosition, Overlay, OverlayRef } from '@angular/cdk/overlay';
import { ComponentPortal } from '@angular/cdk/portal';
import { NgTemplateOutlet } from '@angular/common';
import { Component, Directive, ElementRef, OnDestroy, TemplateRef, inject, input, signal } from '@angular/core';
import { OVERLAY_GUTTER, keepInsideGutters } from './overlay-gutters';

/** How long the pointer rests on the button before the details open (R-UI-256): a pointer that passes over a list opens nothing. */
export const DETAIL_POPOVER_DELAY_MS = 300;

let nextId = 0;

/** The room between the button and its card, px. */
const GAP = 4;

/**
 * The places of a card, the best first: under the button, above it, then beside it with the tops or the bottoms level. A side is offered
 * only where the card fits it in width inside the window's gutter: the push that keeps a card inside the window would move one that does
 * not over the button. A phone's window has no such side, and a card too tall for under and above may cover its button there.
 */
export function detailPlaces(button: { left: number; right: number }, cardWidth: number, windowWidth: number): ConnectedPosition[] {
  const places: ConnectedPosition[] = [
    { originX: 'start', originY: 'bottom', overlayX: 'start', overlayY: 'top', offsetY: GAP },
    { originX: 'start', originY: 'top', overlayX: 'start', overlayY: 'bottom', offsetY: -GAP },
    { originX: 'end', originY: 'bottom', overlayX: 'end', overlayY: 'top', offsetY: GAP },
    { originX: 'end', originY: 'top', overlayX: 'end', overlayY: 'bottom', offsetY: -GAP },
  ];
  const needs = cardWidth + GAP + OVERLAY_GUTTER;
  if (windowWidth - button.right >= needs) {
    places.push(
      { originX: 'end', originY: 'top', overlayX: 'start', overlayY: 'top', offsetX: GAP },
      { originX: 'end', originY: 'bottom', overlayX: 'start', overlayY: 'bottom', offsetX: GAP },
    );
  }
  if (button.left >= needs) {
    places.push(
      { originX: 'start', originY: 'top', overlayX: 'end', overlayY: 'top', offsetX: -GAP },
      { originX: 'start', originY: 'bottom', overlayX: 'end', overlayY: 'bottom', offsetX: -GAP },
    );
  }
  return places;
}

/**
 * The card of a popover's details (R-UI-256): the menu's surface, its border and its shadow, a width that holds a line of facts, never
 * wider than the window less its gutters. Its content is the template of the button that opened it.
 */
@Component({
  selector: 'quader-detail-popover-panel',
  imports: [NgTemplateOutlet],
  host: { '[id]': 'id()', class: 'detail-popover' },
  template: `<ng-container *ngTemplateOutlet="content()" />`,
  styles: `
    :host {
      display: block;
      box-sizing: border-box;
      inline-size: max-content;
      max-inline-size: min(28rem, calc(100vw - 2 * var(--quader-space-4)));
      /* Never taller than the window less its gutters: a card that would be (its Technical details opened on a short phone) scrolls
         in itself rather than stand past the window's edge, where nothing could reach its end. */
      max-block-size: calc(100dvh - 2 * var(--quader-space-4));
      overflow-y: auto;
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 1px solid var(--quader-menu-border);
      border-radius: var(--quader-radius-m);
      background: var(--quader-menu-bg);
      color: var(--quader-on-surface);
      box-shadow: var(--quader-elevation-2);
      font-size: var(--quader-text-size);
      line-height: 1.5;
      text-align: start;
      white-space: normal;
      overflow-wrap: anywhere;
    }
  `,
})
export class DetailPopoverPanel {
  readonly id = signal('');
  readonly content = signal<TemplateRef<unknown> | null>(null);
}

/**
 * Details on demand (R-UI-256, Q-UI-1512): a button whose details open in a card beside it, on hover after
 * `DETAIL_POPOVER_DELAY_MS`, on keyboard focus and on a tap or a click, the same for the pointer, the keyboard and the touch screen.
 * It stays open while the pointer is on the button or the card (WCAG 1.4.13: hoverable, persistent); a click or a tap, on the button or
 * inside the card, keeps it open until the next one on the button; Escape closes it and gives the focus back, and so do a tap outside it
 * and the focus leaving both. The button says whether it is open (`aria-expanded`) and which card it opens (`aria-controls`). Its
 * content is a template of the host's, so every fact of it comes with the host's data and the card needs no request of its own
 * (R-UI-217 does not apply).
 *
 * `quaderTooltip` stays for a sentence of plain text; this is for facts in lines, links and a disclosure, and a target a keyboard
 * reaches because it is a button.
 */
@Directive({
  selector: 'button[quaderDetailPopover]',
  host: {
    type: 'button',
    '[attr.aria-expanded]': 'open()',
    '[attr.aria-controls]': "open() ? panelId : null",
    '(mouseenter)': 'hoverIn()',
    '(mouseleave)': 'hoverOut()',
    '(pointerdown)': 'pointerDown()',
    '(focus)': 'focused()',
    '(blur)': 'blurred($event)',
    '(click)': 'clicked()',
    '(keydown.escape)': 'escape($event)',
  },
})
export class DetailPopover implements OnDestroy {
  /** What the card shows. */
  readonly quaderDetailPopover = input.required<TemplateRef<unknown>>();

  private readonly overlay = inject(Overlay);
  private readonly host = inject<ElementRef<HTMLButtonElement>>(ElementRef);
  private ref: OverlayRef | null = null;
  private resized: ResizeObserver | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** A click or a tap opened it, or a press on the button or inside the card kept it open: leaving with the pointer does not close it. */
  private pinned = false;
  /** The focus that comes is a pointer's, not the keyboard's: a click decides, not the focus. */
  private byPointer = false;
  private readonly outside = (e: Event): void => {
    const t = e.target as Node | null;
    if (t && (this.host.nativeElement.contains(t) || this.ref?.overlayElement.contains(t))) return;
    this.close();
  };

  readonly panelId = `quader-detail-popover-${nextId++}`;
  /** The card is open. */
  readonly open = signal(false);

  protected hoverIn(): void {
    clearTimeout(this.timer);
    if (this.ref) return;
    this.timer = setTimeout(() => this.show(), DETAIL_POPOVER_DELAY_MS);
  }

  protected hoverOut(): void {
    clearTimeout(this.timer);
    if (!this.pinned) this.closeSoon();
  }

  protected pointerDown(): void {
    this.byPointer = true;
  }

  protected focused(): void {
    // A pointer's focus comes before its click, which decides; the keyboard's opens the card at once.
    if (this.byPointer) return;
    this.show();
  }

  protected blurred(e: FocusEvent): void {
    this.byPointer = false;
    const to = e.relatedTarget as Node | null;
    if (to && this.ref?.overlayElement.contains(to)) return;
    if (to === null && this.pinned) return; // a click on nothing focusable: the tap outside decides
    this.close();
  }

  protected clicked(): void {
    this.byPointer = false;
    clearTimeout(this.timer);
    if (this.ref && this.pinned) {
      this.close();
      return;
    }
    this.pinned = true;
    this.show();
  }

  protected escape(e: Event): void {
    if (!this.ref) return;
    e.stopPropagation();
    this.close();
    this.host.nativeElement.focus();
  }

  /** Opens the card under the button, above it or beside it where the window has no room (`detailPlaces`), inside the window's gutters. */
  show(): void {
    clearTimeout(this.timer);
    if (this.ref) return;
    // No side is offered before the card is there to be measured (Infinity).
    const places = (card?: HTMLElement): ConnectedPosition[] =>
      detailPlaces(this.host.nativeElement.getBoundingClientRect(), card?.getBoundingClientRect().width ?? Infinity, document.documentElement.clientWidth);
    // The CDK's push keeps a card off the window's start only by the margin and off its end by twice it, and a card as wide as the
    // window less its gutters stood at 0 px (keepInsideGutters).
    const position = keepInsideGutters(this.overlay.position().flexibleConnectedTo(this.host))
      .withPositions(places())
      .withViewportMargin(OVERLAY_GUTTER)
      .withPush(true);
    const ref = this.overlay.create({ positionStrategy: position, scrollStrategy: this.overlay.scrollStrategies.reposition() });
    this.ref = ref;
    const attached = ref.attach(new ComponentPortal(DetailPopoverPanel));
    const panel = attached.instance;
    panel.id.set(this.panelId);
    panel.content.set(this.quaderDetailPopover());
    // The sides are asked again at each placing: the card grows, and the window changes its size.
    const place = position.apply.bind(position);
    position.apply = () => {
      position.withPositions(places(attached.location.nativeElement as HTMLElement));
      place();
    };
    ref.overlayElement.addEventListener('pointerdown', () => {
      clearTimeout(this.timer);
      this.pinned = true;
    });
    ref.overlayElement.addEventListener('mouseenter', () => clearTimeout(this.timer));
    ref.overlayElement.addEventListener('mouseleave', () => {
      if (!this.pinned) this.closeSoon();
    });
    ref.overlayElement.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') this.escape(e);
    });
    ref.overlayElement.addEventListener('focusout', (e) => {
      const to = e.relatedTarget as Node | null;
      if (to && (ref.overlayElement.contains(to) || this.host.nativeElement.contains(to))) return;
      if (to !== null) this.close();
    });
    document.addEventListener('pointerdown', this.outside, true);
    // A card that grows (its Technical details opened) is placed again, so that it stays inside the window: one that opened above its
    // button grew past the window's top edge at 390 px.
    if (typeof ResizeObserver !== 'undefined') {
      // Placed again in the next frame: placing it in the observer's own turn changes the size it observes (a loop the browser reports).
      this.resized = new ResizeObserver(() => requestAnimationFrame(() => this.ref === ref && ref.updatePosition()));
      this.resized.observe(ref.overlayElement);
    }
    this.open.set(true);
  }

  private closeSoon(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.close(), 100);
  }

  /** Closes the card. */
  close(): void {
    clearTimeout(this.timer);
    this.pinned = false;
    document.removeEventListener('pointerdown', this.outside, true);
    this.resized?.disconnect();
    this.resized = null;
    this.ref?.dispose();
    this.ref = null;
    this.open.set(false);
  }

  ngOnDestroy(): void {
    this.close();
  }
}
