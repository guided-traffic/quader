import { Page } from '@playwright/test';
import { LayoutFinding } from './layout';
import { Watched } from './requests';

/**
 * The check `press-moved` of the renders (Q-UI-2519, Q-UI-2584): a walk's click whose target moves between its press and its release.
 * Playwright presses and releases a click as two messages; on a loaded runner the release came up to 150 ms late, and where a fold or a
 * load moved the target in between, the release landed beside it, the click was lost and the walk failed now and then
 * (`trash-deletion`, `admin-audit-rows`, `mirror-failures`). On an idle machine the two come within a millisecond, so the check does not
 * wait for a late release to show it: at the press it takes the animations that run, and once they have ended it asks whether the point
 * pressed still lies on the pressed control, where a late release would come. A release that left the control is a finding too.
 *
 * It asks the same of every call the app has no answer of at the press (`watchCalls` of requests.ts, Q-UI-2612): a load's rows move what
 * stands below them without an animation. The click has an effect of its own, which may move its control too (**Load more** goes down
 * with the rows it asked for), so the answer of such a call is given to the app only once the click's effect stands, and the control is
 * looked at right before and after it: a move between the two is the answer's, on an idle machine and on a loaded one. What the click
 * itself took from the page is not judged. The renders ask this only with UI_RENDERS_PRESS_CALLS=1 (`calls`): its passes named 21
 * screens, whose walks wait since; H-4701 says what turns it on.
 *
 * In the page (an init script) on every document of the screen; each finding reaches the test through a binding, so a walk's later load
 * keeps the findings of the document before. `watchPresses` answers a function that waits for the checks still open and hands over the
 * findings of the screen, each with the width it was pressed at.
 */
export async function watchPresses(page: Page, width: () => number, calls = true): Promise<() => Promise<PressFinding[]>> {
  const found = new Map<string, PressFinding>();
  await page.exposeBinding('__quaderPressMoved', (_source, f: LayoutFinding) => {
    const at = width();
    const key = `${at} ${f.what}`;
    const known = found.get(key);
    if (known) known.count++;
    else found.set(key, { ...f, width: at, count: 1 });
  });
  await page.addInitScript(pressWatch, { bound: PRESS_ANIMATION_BOUND, judged: calls });
  return async () => {
    // The checks of the presses whose animations still run: at most PRESS_ANIMATION_BOUND, and none on a page that left the document.
    await page.evaluate(() => (window as unknown as { __quaderPresses?: { open(): Promise<unknown> } }).__quaderPresses?.open()).catch(() => undefined);
    return [...found.values()];
  };
}

/** A finding of `press-moved`, with the width of the window it was pressed in. */
export interface PressFinding extends LayoutFinding {
  readonly width: number;
  count: number;
}

/** How long a press's check waits for animations, or for the press's release, at most. */
export const PRESS_ANIMATION_BOUND = 2_000;

/**
 * The watch in the page: it holds what it needs, since the page runs it alone. A press's control is the nearest element a person presses
 * (a link, a button, a summary, a label, a field, an element with a role of one or with a tab stop), else the element pressed.
 */
function pressWatch({ bound, judged }: { bound: number; judged: boolean }): void {
  const CONTROL =
    'a[href], button, summary, label, input, select, textarea, [role="button"], [role="link"], [role="tab"], [role="menuitem"], ' +
    '[role="menuitemradio"], [role="menuitemcheckbox"], [role="option"], [role="checkbox"], [role="radio"], [role="switch"], ' +
    '[role="treeitem"], [role="row"], [tabindex]';
  /** Properties whose change paints and moves nothing: an animation of these alone is not waited for. */
  const PAINT =
    /^(opacity|color|background(-color|-image|-position)?|border(-(top|right|bottom|left|block|inline)(-start|-end)?)?-color|outline(-color|-offset|-width|-style)?|box-shadow|fill|stroke|filter|backdrop-filter|text-decoration-color|caret-color|accent-color|visibility|clip-path)$/;
  type Report = (f: { check: string; what: string; text: string; detail: string; count: number }) => void;
  const report = (control: Element, detail: string): void => {
    const send = (window as unknown as { __quaderPressMoved?: Report }).__quaderPressMoved;
    if (!send) return;
    const text = (control.textContent ?? control.getAttribute('aria-label') ?? '').replace(/\s+/g, ' ').trim().slice(0, 80);
    void Promise.resolve(send({ check: 'press-moved', what: pathOf(control), text, detail, count: 1 })).catch(() => undefined);
  };
  function pathOf(el: Element): string {
    const parts: string[] = [];
    for (let e: Element | null = el; e && e !== document.body && parts.length < 4; e = e.parentElement) {
      parts.unshift(
        e.tagName.toLowerCase() +
          Array.from(e.classList)
            .filter((c) => !c.startsWith('ng-'))
            .slice(0, 2)
            .map((c) => '.' + c)
            .join(''),
      );
    }
    return parts.join(' > ');
  }
  /** The properties an animation changes. */
  function properties(a: Animation): string[] {
    const t = a as Animation & { transitionProperty?: string };
    if (typeof t.transitionProperty === 'string') return [t.transitionProperty];
    const effect = a.effect as KeyframeEffect | null;
    const keys = new Set<string>();
    for (const k of effect?.getKeyframes?.() ?? []) {
      for (const p of Object.keys(k)) if (!['offset', 'computedOffset', 'easing', 'composite'].includes(p)) keys.add(p.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`));
    }
    return [...keys];
  }
  /** How far a point lies outside a box, 0 inside it (half a pixel spared). */
  const outside = (r: DOMRect, x: number, y: number): number =>
    Math.hypot(Math.max(r.left - 0.5 - x, 0, x - r.right - 0.5), Math.max(r.top - 0.5 - y, 0, y - r.bottom - 0.5));
  const open = new Set<Promise<void>>();
  let pressed: { control: Element; x: number; y: number; at: number } | null = null;
  const atMost = (wait: Promise<unknown>): Promise<unknown> => Promise.race([wait, new Promise((done) => setTimeout(done, bound))]);
  const frames = (): Promise<unknown> => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  /** The animations that run and change more than the paint. */
  const movers = (): { a: Animation; props: string[] }[] =>
    document
      .getAnimations()
      .filter((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity)
      .map((a) => ({ a, props: properties(a).filter((p) => !PAINT.test(p)) }))
      .filter((m) => m.props.length > 0);
  const ended = (moving: { a: Animation }[]): Promise<unknown> => atMost(Promise.all(moving.map((m) => m.a.finished.catch(() => undefined))));
  const stands = async (): Promise<void> => {
    await frames();
    await ended(movers());
    await frames();
  };
  const keep = (check: Promise<void>): void => {
    open.add(check);
    void check.finally(() => open.delete(check));
  };
  /** The calls the app has no answer of at a press: whether the answer of one moves the control away from the point pressed. */
  const judgeCalls = (control: Element, x: number, y: number): void => {
    const calls = [...((window as unknown as { __renders?: Watched }).__renders?.unanswered ?? [])];
    if (calls.length === 0) return;
    const released = new Promise((done) => addEventListener('pointerup', done, { capture: true, once: true }));
    const clicked = atMost(released).then(stands);
    const on = (): boolean => control.isConnected && outside(control.getBoundingClientRect(), x, y) <= 0;
    let told = false;
    for (const call of calls) {
      const earlier = call.hold;
      call.hold = async () => {
        await earlier?.();
        await clicked;
        if (!on()) return;
        keep(
          call.ended.then(stands).then(() => {
            if (told || !control.isConnected || on()) return;
            told = true;
            const off = Math.round(outside(control.getBoundingClientRect(), x, y));
            report(control, `pressed while ${call.path} was not answered: its answer moved it, and the point pressed lay ${off} px outside it, where a late release lands`);
          }),
        );
      };
    }
  };
  addEventListener(
    'pointerdown',
    (e) => {
      if (!e.isTrusted || !(e.target instanceof Element)) return;
      const control = e.target.closest(CONTROL) ?? e.target;
      const x = e.clientX;
      const y = e.clientY;
      pressed = { control, x, y, at: performance.now() };
      if (judged) judgeCalls(control, x, y);
      const moving = movers();
      if (moving.length === 0) return;
      const named = moving
        .slice(0, 2)
        .map((m) => {
          const target = (m.a.effect as KeyframeEffect | null)?.target;
          return `${target ? pathOf(target) : 'an animation'} (${m.props.join(', ')})`;
        })
        .join(', ');
      const check = ended(moving)
        .then(frames)
        .then(() => {
          if (!control.isConnected) return;
          const off = outside(control.getBoundingClientRect(), x, y);
          if (off <= 0) return;
          report(
            control,
            `pressed while ${named}${moving.length > 2 ? ` and ${moving.length - 2} more` : ''} moved: once it ended, the point pressed lay ${Math.round(off)} px outside it, where a late release lands`,
          );
        });
      keep(check);
    },
    { capture: true },
  );
  addEventListener(
    'pointerup',
    (e) => {
      const p = pressed;
      pressed = null;
      if (!e.isTrusted || !p) return;
      if (e.target instanceof Node && p.control.contains(e.target)) return;
      const ms = Math.round(performance.now() - p.at);
      if (!p.control.isConnected) {
        report(p.control, `released ${ms} ms after its press, when it had left the page`);
        return;
      }
      const off = Math.round(outside(p.control.getBoundingClientRect(), e.clientX, e.clientY));
      report(p.control, `released ${ms} ms after its press ${off} px outside it${e.target instanceof Element ? `, on ${pathOf(e.target)}` : ''}`);
    },
    { capture: true },
  );
  (window as unknown as { __quaderPresses: { open(): Promise<unknown> } }).__quaderPresses = {
    open: () => Promise.all([...open]),
  };
}
