import { vi } from 'vitest';

const frame = (): Promise<'frame'> => new Promise((resolve) => requestAnimationFrame(() => resolve('frame')));

/** Whether `frame` came within `ms` of the host's clock: a frame that never comes fails the look, not the run's time limit. */
const within = (drawn: Promise<'frame'>, ms: number): Promise<'frame' | 'none'> =>
  Promise.race([drawn, new Promise<'none'>((resolve) => setTimeout(() => resolve('none'), ms))]);

// Q-ARCH-1115: the spec files of a worker share one window, and test-setup.ts draws its frames on the host's clock.
describe("The window's animation frames in the unit tests (R-UI-047)", () => {
  it("R-UI-047 a frame asked for while a spec fakes the timers comes on the host's clock, and so do the frames after the fake", async () => {
    // The frames asked for before have been drawn, so the next one asked for starts the window's frame timer anew.
    await frame();
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let asked: Promise<'frame'>;
    try {
      asked = frame();
    } finally {
      // The test's clock ends before that frame came, as the screen helpers' clock did on 2026-12-10.
      vi.useRealTimers();
    }
    expect(await within(asked, 1_000)).toBe('frame');
    expect(await within(frame(), 1_000)).toBe('frame');
  });

  it("R-UI-047 a frame runs its callbacks as jsdom's does: in order, without one a callback cancelled, an exception as the window's error", async () => {
    const ran: string[] = [];
    const errors: unknown[] = [];
    const failure = new Error('a callback of the frame failed');
    const onError = (event: ErrorEvent): void => {
      errors.push(event.error);
      event.preventDefault();
    };
    window.addEventListener('error', onError);
    try {
      let cancelled = 0;
      requestAnimationFrame(() => {
        ran.push('first');
        cancelAnimationFrame(cancelled);
      });
      requestAnimationFrame(() => {
        ran.push('second');
        throw failure;
      });
      cancelled = requestAnimationFrame(() => ran.push('cancelled'));
      requestAnimationFrame(() => ran.push('last'));
      expect(await within(frame(), 1_000)).toBe('frame');
    } finally {
      window.removeEventListener('error', onError);
    }
    expect(ran).toEqual(['first', 'second', 'last']);
    expect(errors).toEqual([failure]);
  });
});
