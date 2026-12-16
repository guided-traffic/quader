import { FlexibleConnectedPositionStrategy } from '@angular/cdk/overlay';

/** The room an overlay hung from a control keeps from each edge of the window: 16 px, the page's gutter at a phone's width. */
export const OVERLAY_GUTTER = 16;

interface Point {
  x: number;
  y: number;
}
interface Size {
  width: number;
  height: number;
}
interface Viewport {
  left: number;
  top: number;
  width: number;
  height: number;
}

/**
 * The private part of `FlexibleConnectedPositionStrategy` that `keepInsideGutters` corrects, as @angular/cdk 22.2.5 and 22.3.4 have it.
 * A unit test holds it (overlay-gutters.spec.ts): a version that renames it fails there, not on a phone.
 */
interface StrategyInternals {
  _getOverlayFit(point: Point, rawOverlayRect: Size, viewport: Viewport, position: unknown): unknown;
  _pushOverlayOnScreen(start: Point, rawOverlayRect: Size, scrollPosition: { top: number; left: number }): Point;
  _getViewportMarginStart(): number;
  _getViewportMarginTop(): number;
  _viewportRect: Viewport;
  _positionLocked: boolean;
  _previousPushAmount: Point | null;
}

/**
 * Keeps an overlay that the strategy places inside the window less its margin on every side (`withViewportMargin`), which the CDK means
 * and does not do. In @angular/cdk 22.2.5 and 22.3.4, `_getOverlayFit` counts the room from 0 px at the start and up to the width of the
 * narrowed window (the window less both margins) at the end, and `_pushOverlayOnScreen` pushes an overlay that overflows at the end back
 * to that width: the room the CDK measures is the narrowed window moved to 0 px. A card as wide as the window less its two gutters stood
 * at 0 px at 390 px (an earlier build's details), and any other kept 32 px from the end. Here both measure against the narrowed window
 * where it stands: the fit sees a point moved by the start's and the top's margins, and the push compares the overlay's end with the
 * narrowed window's end. Nothing else of the strategy changes (Q-UI-2192). Returns the strategy.
 */
export function keepInsideGutters<T extends FlexibleConnectedPositionStrategy>(strategy: T): T {
  const s = strategy as unknown as StrategyInternals;
  const fit = s._getOverlayFit.bind(s);
  s._getOverlayFit = (point, rect, viewport, position) =>
    fit({ x: point.x - s._getViewportMarginStart(), y: point.y - s._getViewportMarginTop() }, rect, viewport, position);
  s._pushOverlayOnScreen = (start, rect, scroll) => {
    if (s._previousPushAmount && s._positionLocked) {
      return { x: start.x + s._previousPushAmount.x, y: start.y + s._previousPushAmount.y };
    }
    const width = Math.round(rect.width);
    const height = Math.round(rect.height);
    const viewport = s._viewportRect;
    // The narrowed window in the overlay's coordinates (the client's, as `start`).
    const left = viewport.left - scroll.left;
    const top = viewport.top - scroll.top;
    const right = left + viewport.width;
    const bottom = top + viewport.height;
    const x = width <= viewport.width ? Math.max(left - start.x, 0) || -Math.max(start.x + width - right, 0) : start.x < left ? left - start.x : 0;
    const y = height <= viewport.height ? Math.max(top - start.y, 0) || -Math.max(start.y + height - bottom, 0) : start.y < top ? top - start.y : 0;
    s._previousPushAmount = { x, y };
    return { x: start.x + x, y: start.y + y };
  };
  return strategy;
}
