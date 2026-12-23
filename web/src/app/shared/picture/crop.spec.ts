import cutCases from '../../../../../internal/avatar/testdata/cut-cases.json';
import { Cut, FIT, SLIDER_MAX, keyed, maxZoom, move, pinch, place, sliderOf, wheelScale, zoomOfSlider, zoomTo } from './crop';

const PHOTO = { width: 1182, height: 886 };

/** The picture's pixel under a point of the editor. */
function pixelUnder(cut: Cut, x: number, y: number): readonly [number, number] {
  const side = PHOTO.height / cut.zoom;
  return [cut.x * PHOTO.width + x * side, cut.y * PHOTO.height + y * side];
}

describe('The cut of a picture', () => {
  // The same file the server's test reads (internal/avatar/cut_test.go): the two formulas cannot drift.
  it.each(cutCases.cases)('R-UI-301 cuts as the server does: $name', ({ width, height, zoom, x, y, square, cut }) => {
    const made = place({ width, height }, { zoom, x, y });
    expect(made.square).toEqual(square);
    expect(made.cut.zoom).toBeCloseTo(cut.zoom, 9);
    expect(made.cut.x).toBeCloseTo(cut.x, 9);
    expect(made.cut.y).toBeCloseTo(cut.y, 9);
    expect(place({ width, height }, made.cut)).toEqual(made);
  });

  it('R-UI-301 a drag moves the picture with the pointer and stops at its edges', () => {
    const start = zoomTo(PHOTO, FIT, 2);
    const moved = move(PHOTO, start, { x: 0.1, y: 0.2 }, { x: -0.1, y: 0.1 });
    const [x, y] = pixelUnder(start, 0.1, 0.2);
    expect(pixelUnder(moved, -0.1, 0.1)[0]).toBeCloseTo(x, 6);
    expect(pixelUnder(moved, -0.1, 0.1)[1]).toBeCloseTo(y, 6);
    const far = place(PHOTO, move(PHOTO, start, { x: 0, y: 0 }, { x: 50, y: -50 })).square;
    expect(far).toEqual({ left: 0, top: 443, side: 443 });
  });

  it('R-UI-301 drags of less than a pixel add up', () => {
    let cut = FIT;
    for (let i = 0; i < 100; i++) cut = move(PHOTO, cut, { x: 0, y: 0 }, { x: -0.0002, y: 0 });
    expect(place(PHOTO, cut).square.left).toBe(148 + 18);
  });

  it('R-UI-301 the wheel zooms at the pointer: what is under it stays under it', () => {
    const start = zoomTo(PHOTO, FIT, 2);
    const zoomed = move(PHOTO, start, { x: 0.2, y: -0.1 }, { x: 0.2, y: -0.1 }, wheelScale(-100, false));
    expect(zoomed.zoom).toBeGreaterThan(start.zoom);
    expect(pixelUnder(zoomed, 0.2, -0.1)[0]).toBeCloseTo(pixelUnder(start, 0.2, -0.1)[0], 6);
    expect(pixelUnder(zoomed, 0.2, -0.1)[1]).toBeCloseTo(pixelUnder(start, 0.2, -0.1)[1], 6);
    expect(wheelScale(100, false)).toBeLessThan(1);
    expect(wheelScale(-5, true)).toBeGreaterThan(wheelScale(-5, false));
  });

  it('R-UI-301 two fingers zoom by their distance and move by their middle', () => {
    const start = zoomTo(PHOTO, FIT, 2);
    const to = [{ x: -0.1, y: 0 }, { x: 0.3, y: 0 }] as const;
    const cut = pinch(PHOTO, start, [{ x: -0.1, y: 0 }, { x: 0.1, y: 0 }], to);
    expect(cut.zoom).toBeCloseTo(4, 9);
    expect(pixelUnder(cut, 0.1, 0)[0]).toBeCloseTo(pixelUnder(start, 0, 0)[0], 6);
    // Two fingers on one spot have no distance to grow from.
    expect(pinch(PHOTO, start, [{ x: 0, y: 0 }, { x: 0, y: 0 }], to).zoom).toBe(2);
  });

  it('R-UI-301 the arrows move the picture by 2 % of the frame, with Shift by 10 %, + and - zoom, 0 fits', () => {
    const start = zoomTo(PHOTO, FIT, 2);
    const side = PHOTO.height / 2;
    const shift = (key: string, withShift = false) => {
      const cut = keyed(PHOTO, start, key, withShift) as Cut;
      return [(cut.x - start.x) * PHOTO.width, (cut.y - start.y) * PHOTO.height].map((v) => Math.round((v / side) * 100) + 0);
    };
    expect(shift('ArrowRight')).toEqual([-2, 0]);
    expect(shift('ArrowLeft')).toEqual([2, 0]);
    expect(shift('ArrowDown')).toEqual([0, -2]);
    expect(shift('ArrowUp', true)).toEqual([0, 10]);
    expect(keyed(PHOTO, start, '+', false)?.zoom).toBeCloseTo(2.2, 9);
    expect(keyed(PHOTO, start, '-', false)?.zoom).toBeCloseTo(2 / 1.1, 9);
    expect(keyed(PHOTO, start, '0', false)).toEqual(FIT);
    expect(keyed(PHOTO, start, 'Tab', false)).toBeNull();
  });

  it('R-UI-301 the slider runs from 1 to the largest zoom in even steps of the ratio', () => {
    expect(zoomOfSlider(PHOTO, 0)).toBe(1);
    expect(zoomOfSlider(PHOTO, SLIDER_MAX)).toBe(8);
    expect(zoomOfSlider(PHOTO, 50) ** 2).toBeCloseTo(8, 9);
    expect(sliderOf(PHOTO, zoomOfSlider(PHOTO, 37))).toBeCloseTo(37, 9);
    expect(maxZoom({ width: 64, height: 400 })).toBe(2);
    expect(sliderOf({ width: 32, height: 400 }, 1)).toBe(0);
  });
});
