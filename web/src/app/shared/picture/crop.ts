/** The section of a picture as it is stored: the zoom, and the point of the picture under the centre of the square as fractions. */
export interface Cut {
  readonly zoom: number;
  readonly x: number;
  readonly y: number;
}

export interface Size {
  readonly width: number;
  readonly height: number;
}

/** The square of the picture an icon shows, in the picture's pixels. */
export interface Square {
  readonly left: number;
  readonly top: number;
  readonly side: number;
}

/** A point of the editor: its distance from the centre, in sides of the frame. */
export interface Point {
  readonly x: number;
  readonly y: number;
}

/** The smallest side of a picture, and of the square cut from it. */
export const MIN_SIDE = 32;
const LARGEST_ZOOM = 8;

/** The cut of a picture nobody has cut yet: the largest square, in the middle. */
export const FIT: Cut = { zoom: 1, x: 0.5, y: 0.5 };

const CENTRE: Point = { x: 0, y: 0 };
const clamp = (v: number, low: number, high: number): number => Math.min(Math.max(v, low), high);
/** The server's rounding, written as it is written there. */
const round = (v: number): number => Math.floor(v + 0.5);

/** The largest zoom of a picture: 8, or less where the square would cover fewer than 32 pixels. */
export function maxZoom(size: Size): number {
  return Math.min(LARGEST_ZOOM, Math.min(size.width, size.height) / MIN_SIDE);
}

/**
 * The square a cut takes from a picture, and the cut as the server answers it (R-API-055): the formula of internal/avatar/cut.go,
 * held to it by the cases of internal/avatar/testdata/cut-cases.json.
 */
export function place(size: Size, cut: Cut): { readonly square: Square; readonly cut: Cut } {
  const { width, height } = size;
  const shorter = Math.min(width, height);
  const zoom = Math.min(Math.max(cut.zoom, 1), maxZoom(size));
  const side = clamp(round(shorter / zoom), MIN_SIDE, shorter);
  const left = clamp(round(cut.x * width - side / 2), 0, width - side);
  const top = clamp(round(cut.y * height - side / 2), 0, height - side);
  return { square: { left, top, side }, cut: { zoom, x: (left + side / 2) / width, y: (top + side / 2) / height } };
}

/** The cut within the picture's edges, not rounded to its pixels: slow gestures add up although each is less than one pixel. */
function within(size: Size, cut: Cut): Cut {
  const zoom = clamp(cut.zoom, 1, maxZoom(size));
  const half = Math.min(size.width, size.height) / zoom / 2;
  return {
    zoom,
    x: clamp(cut.x, half / size.width, 1 - half / size.width),
    y: clamp(cut.y, half / size.height, 1 - half / size.height),
  };
}

/** What a drag, the wheel, two fingers and a key all do: the picture's point under `from` comes to stand under `to`, `scale` times as large. */
export function move(size: Size, cut: Cut, from: Point, to: Point, scale = 1): Cut {
  const shorter = Math.min(size.width, size.height);
  const zoom = clamp(cut.zoom * scale, 1, maxZoom(size));
  const before = shorter / cut.zoom;
  const after = shorter / zoom;
  return within(size, {
    zoom,
    x: cut.x + (from.x * before - to.x * after) / size.width,
    y: cut.y + (from.y * before - to.y * after) / size.height,
  });
}

/** The cut at another zoom, the middle of the frame staying where it is. */
export function zoomTo(size: Size, cut: Cut, zoom: number): Cut {
  return move(size, cut, CENTRE, CENTRE, zoom / cut.zoom);
}

/** Two fingers from one pair of points to another: they move by their middle and zoom by their distance. */
export function pinch(size: Size, cut: Cut, from: readonly [Point, Point], to: readonly [Point, Point]): Cut {
  const middle = ([a, b]: readonly [Point, Point]): Point => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
  const apart = ([a, b]: readonly [Point, Point]): number => Math.hypot(a.x - b.x, a.y - b.y);
  const start = apart(from);
  return move(size, cut, middle(from), middle(to), start > 0 ? apart(to) / start : 1);
}

/** The scale of one turn of the wheel; a trackpad's pinch comes as a turn with `ctrlKey` and much smaller steps. */
export function wheelScale(deltaY: number, ctrlKey: boolean): number {
  return Math.exp(-deltaY * (ctrlKey ? 0.01 : 0.0015));
}

const KEY_SCALE = 1.1;

/** The cut after a key of the editor, or null for a key it does not take. */
export function keyed(size: Size, cut: Cut, key: string, shift: boolean): Cut | null {
  const step = shift ? 0.1 : 0.02;
  switch (key) {
    case 'ArrowLeft':
      return move(size, cut, CENTRE, { x: -step, y: 0 });
    case 'ArrowRight':
      return move(size, cut, CENTRE, { x: step, y: 0 });
    case 'ArrowUp':
      return move(size, cut, CENTRE, { x: 0, y: -step });
    case 'ArrowDown':
      return move(size, cut, CENTRE, { x: 0, y: step });
    case '+':
      return zoomTo(size, cut, cut.zoom * KEY_SCALE);
    case '-':
      return zoomTo(size, cut, cut.zoom / KEY_SCALE);
    case '0':
      return FIT;
    default:
      return null;
  }
}

/** The slider's end; its steps are even steps of the ratio, so each looks as large as the one before. */
export const SLIDER_MAX = 100;

export function sliderOf(size: Size, zoom: number): number {
  const most = maxZoom(size);
  return most > 1 ? (SLIDER_MAX * Math.log(zoom)) / Math.log(most) : 0;
}

export function zoomOfSlider(size: Size, value: number): number {
  return maxZoom(size) ** (value / SLIDER_MAX);
}
