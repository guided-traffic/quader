import { FlexibleConnectedPositionStrategy, Overlay } from '@angular/cdk/overlay';
import { TestBed } from '@angular/core/testing';
import { OVERLAY_GUTTER, keepInsideGutters } from './overlay-gutters';

/** What the test reads and sets of the strategy: the private members `keepInsideGutters` corrects (overlay-gutters.ts). */
interface Internals {
  _getOverlayFit(point: { x: number; y: number }, rect: { width: number; height: number }, viewport: unknown, position: object): { isCompletelyWithinViewport: boolean };
  _pushOverlayOnScreen(start: { x: number; y: number }, rect: { width: number; height: number }, scroll: { top: number; left: number }): { x: number; y: number };
  _viewportRect: unknown;
  _previousPushAmount: unknown;
}

/** A window of 390 x 844 px narrowed by the gutter on every side, as `_getNarrowedViewportRect` gives it unscrolled. */
const narrowed = { top: 16, left: 16, right: 374, bottom: 828, width: 358, height: 812 };
const unscrolled = { top: 0, left: 0 };

function strategy(): FlexibleConnectedPositionStrategy {
  return TestBed.inject(Overlay).position().flexibleConnectedTo(document.body).withViewportMargin(OVERLAY_GUTTER).withPush(true);
}

/** The strategy's private members, the window narrowed as `apply()` narrows it. */
function inside(s: FlexibleConnectedPositionStrategy): Internals {
  const internals = s as unknown as Internals;
  internals._viewportRect = narrowed;
  return internals;
}

describe('An overlay inside the window less its gutters (R-UI-173)', () => {
  it("R-UI-173 a card as wide as the window less its gutters keeps 16 px on both sides, where the CDK's own push put it at 0 px", () => {
    const cdk = inside(strategy());
    // The CDK's push as it is (22.2.5): the card hung from a button 16 px in stands at 0 px. When this fails the CDK has been
    // corrected, and keepInsideGutters goes.
    expect(cdk._pushOverlayOnScreen({ x: 16, y: 100 }, { width: 358, height: 200 }, unscrolled).x).toBe(0);
    const kept = inside(keepInsideGutters(strategy()));
    expect(kept._pushOverlayOnScreen({ x: 16, y: 100 }, { width: 358, height: 200 }, unscrolled)).toEqual({ x: 16, y: 100 });
  });

  it('R-UI-173 a card that overflows at the end is pushed to 16 px from the end, and one that overflows at the start to 16 px from the start', () => {
    const kept = inside(keepInsideGutters(strategy()));
    expect(kept._pushOverlayOnScreen({ x: 200, y: 100 }, { width: 180, height: 200 }, unscrolled).x).toBe(374 - 180);
    kept._previousPushAmount = null;
    expect(kept._pushOverlayOnScreen({ x: -40, y: 100 }, { width: 180, height: 200 }, unscrolled).x).toBe(16);
    kept._previousPushAmount = null;
    expect(kept._pushOverlayOnScreen({ x: 100, y: 700 }, { width: 180, height: 200 }, unscrolled).y).toBe(828 - 200);
  });

  it('R-UI-173 a place counts as inside the window only between the gutters', () => {
    const kept = inside(keepInsideGutters(strategy()));
    const fits = (x: number, width: number): boolean =>
      kept._getOverlayFit({ x, y: 100 }, { width, height: 200 }, narrowed, {}).isCompletelyWithinViewport;
    expect(fits(16, 358)).toBe(true);
    expect(fits(2, 200)).toBe(false);
    expect(fits(180, 200)).toBe(false);
    expect(fits(174, 200)).toBe(true);
  });
});
