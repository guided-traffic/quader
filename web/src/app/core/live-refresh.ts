import { DestroyRef, ResourceRef, Signal, effect, inject, linkedSignal, signal, untracked } from '@angular/core';
import { PageVisibility } from './page-visibility';
import { SessionEnd } from './session-end';

/**
 * How often a live view reads again (api-and-ui.md R-UI-213, Q-UI-1075): fast while something on it runs (a scan that has not
 * answered, a download that waits or runs, a job), slow while nothing does. An idle view costs one request per `LIVE_SLOW_MS` or
 * `LIVE_IDLE_MS`; a view whose state changes only by the person's own act is not live.
 */
export const LIVE_FAST_MS = 3_000;
/** A list that a client's push or pull, a scan or another replica's work changes: the packages, the versions, the files. */
export const LIVE_SLOW_MS = 30_000;
/** A summary or a report that changes in minutes, not seconds: the dashboards of the scanning, the ClamAV databases. */
export const LIVE_IDLE_MS = 60_000;
/** The longest wait after failed reads: a read that fails doubles the wait up to this (or the view's own interval, if longer). */
export const LIVE_MAX_BACKOFF_MS = 300_000;
/** How long a run is read at `LIVE_FAST_MS` before `slowingWhile` steps down to `LIVE_STEP_MS`. */
export const LIVE_FAST_FOR_MS = 120_000;
/** The second step of a run that lasts: a scan in a long queue. */
export const LIVE_STEP_MS = 15_000;
/** How long a run is read at `LIVE_STEP_MS` before `slowingWhile` reads it at the idle cadence. */
export const LIVE_STEP_FOR_MS = 600_000;

/**
 * A cadence for `every` that slows the longer something runs (R-UI-213): `LIVE_FAST_MS` for the first two minutes, `LIVE_STEP_MS` up
 * to ten, then `idle`, and `idle` while nothing runs. A run that ends and starts again begins fast again. A scan that waits in a long
 * queue, or a check that never answers, so costs fast reads for minutes, not for as long as the page is seen.
 */
export function slowingWhile(running: () => boolean, idle: number = LIVE_IDLE_MS, now: () => number = Date.now): () => number {
  let since: number | null = null;
  return () => {
    if (!running()) {
      since = null;
      return idle;
    }
    since ??= now();
    const held = now() - since;
    if (held < LIVE_FAST_FOR_MS) return LIVE_FAST_MS;
    return held < LIVE_STEP_FOR_MS ? LIVE_STEP_MS : idle;
  };
}

export interface LiveOptions {
  /**
   * Reads the view's state again, in place: what is shown stays until the answer replaces it, and a failure is thrown, so that the
   * next read waits longer. It never clears a list, closes a row or resets a field (see `refreshResource` and `PagedResource.refresh`).
   */
  readonly reload: () => Promise<unknown> | unknown;
  /**
   * The wait between two reads in milliseconds, read as a signal and again before every wait: `LIVE_FAST_MS` while something runs
   * (`slowingWhile` for a run that may last), `LIVE_SLOW_MS` or `LIVE_IDLE_MS` while nothing does, or null while the view needs no
   * read (nothing on it can change).
   */
  readonly every: () => number | null;
  /** Whether the view is shown and wants its reads (a paused refresh, a tab that is not open); true when left out. */
  readonly when?: () => boolean;
}

/** The handle of a live view. */
export interface Live {
  /** Reads at once and starts the wait anew: after the person's own act (a download started, an allow, a rescan). */
  now(): Promise<void>;
  /** The reads that failed in a row; zero after a read that answered. */
  readonly failures: Signal<number>;
}

/**
 * Makes a view live (R-UI-213): it is read again every `every()` milliseconds while the window is seen and `when()` holds, at once
 * when the window is seen again after it was hidden (or the view shown again), and a failed read waits twice as long as the one
 * before, up to `LIVE_MAX_BACKOFF_MS`. It pauses while the session has ended (R-UI-004): every read could only answer 401, and it
 * reads at once when the session is there again. The first read is the view's own: the helper only reads again. Reads never
 * overlap: a tick that comes while one runs is skipped. Call it in an injection context (a constructor); it ends with the view.
 */
export function live(options: LiveOptions): Live {
  const visibility = inject(PageVisibility);
  const session = inject(SessionEnd);
  const failures = signal(0);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let running: Promise<void> | null = null;
  let destroyed = false;
  /** The view was not seen (a hidden window, a paused refresh) since its last read: reading again is due at once. */
  let away = false;
  /** The wait the effect last set, so that a read schedules the next with the current interval. */
  let interval: number | null = null;
  let active = false;

  const clear = (): void => {
    clearTimeout(timer);
    timer = undefined;
  };
  const delay = (): number | null => {
    if (interval === null) return null;
    const n = failures();
    if (n === 0) return interval;
    return Math.min(interval * 2 ** n, Math.max(LIVE_MAX_BACKOFF_MS, interval));
  };
  const schedule = (): void => {
    clear();
    // The cadence is read again for every wait: one that changes with time (slowingWhile) changes without a signal.
    if (interval !== null) interval = untracked(() => options.every());
    const wait = untracked(delay);
    if (!active || destroyed || wait === null) return;
    timer = setTimeout(() => void read(), wait);
  };
  const read = async (): Promise<void> => {
    if (running) return running;
    clear();
    running = (async () => {
      try {
        await untracked(() => options.reload());
        failures.set(0);
      } catch {
        failures.update((n) => n + 1);
      } finally {
        running = null;
      }
    })();
    await running;
    schedule();
  };

  effect((onCleanup) => {
    const seen = visibility.visible() && !session.ended() && (options.when?.() ?? true);
    const every = options.every();
    untracked(() => {
      interval = every;
      active = seen && every !== null;
      if (!seen) {
        away = true;
        clear();
        return;
      }
      if (away) {
        away = false;
        void read();
        return;
      }
      if (!running) schedule();
    });
    onCleanup(clear);
  });
  inject(DestroyRef).onDestroy(() => {
    destroyed = true;
    clear();
  });

  return {
    failures: failures.asReadonly(),
    // A read that already runs may have started before the act: the act's own read follows it.
    now: async () => {
      if (running) await running;
      await read();
    },
  };
}

/**
 * Reads a resource's value again without its loading state (R-UI-213): the shown value stays until `read` answers and is then
 * replaced with `set`, and a failure leaves it and is thrown (for the back-off of `live`). An answer is dropped when the resource
 * changed meanwhile (its parameters moved on, or another read set it), and no read starts while the resource loads for new
 * parameters.
 */
export async function refreshResource<T>(ref: ResourceRef<T>, read: () => Promise<T>): Promise<void> {
  if (untracked(() => ref.isLoading())) return;
  const before = untracked(() => (ref.hasValue() ? ref.value() : undefined));
  const value = await read();
  const now = untracked(() => (ref.hasValue() ? ref.value() : undefined));
  if (untracked(() => ref.isLoading()) || now !== before) return;
  ref.set(value);
}

/**
 * Whether the server renews something of a view in the background (R-UI-213, Q-UI-2206): true while the last answer says so, and for the
 * answer after the one that said so last, so that a view reads fast while a remote's upstream page is renewed (`refreshing` of a package
 * or a version, repositories-and-proxy.md Q-REPO-625) and once more after it ended: what the renewal started (a job it queued) may land
 * a moment after the page. Each new answer is a new value of `answer`; an answer read again unchanged is a new object too.
 */
export function renewing<T>(answer: () => T | undefined, says: (a: T) => boolean | undefined): Signal<boolean> {
  return linkedSignal<T | undefined, boolean>({
    source: answer,
    computation: (now, previous) => (now !== undefined && !!says(now)) || (previous?.source !== undefined && !!says(previous.source)),
  }).asReadonly();
}
