import { DOCUMENT } from '@angular/common';
import { DestroyRef, Injectable, inject } from '@angular/core';

/** How long after a person's last act the tab's reads still count as theirs: longer than the slowest poll every screen runs. */
export const PERSON_ACT_MS = 60_000;

/** What a person does to a page. Not the pointer's movement: it moves when the desk is bumped. */
const ACTS = ['pointerdown', 'keydown', 'input', 'wheel', 'touchstart'] as const;

/**
 * Whether a person acted in this tab a moment ago (R-AUTH-010, Q-AUTH-20121). The views read again by themselves (R-UI-213), and such a
 * read must not keep the session of somebody who has left alive: `conventionsInterceptor` marks every read of a tab nobody acts in with
 * `Quader-Background`. It asks the tab and not the poll, so no poll has to remember the mark, and somebody who types in a long form
 * stays signed in. Opening the page and coming back to its tab are acts.
 */
@Injectable({ providedIn: 'root' })
export class PersonActivity {
  private readonly document = inject(DOCUMENT);
  private last = Date.now();
  private waiting: (() => void)[] = [];

  constructor() {
    const acted = (): void => {
      this.last = Date.now();
      for (const go of this.waiting.splice(0)) go();
    };
    const seen = (): void => {
      if (this.document.visibilityState !== 'hidden') acted();
    };
    // In the capture phase, so that a handler that stops the event does not hide the act.
    const options = { capture: true, passive: true };
    for (const act of ACTS) this.document.addEventListener(act, acted, options);
    this.document.addEventListener('visibilitychange', seen);
    inject(DestroyRef).onDestroy(() => {
      for (const act of ACTS) this.document.removeEventListener(act, acted, options);
      this.document.removeEventListener('visibilitychange', seen);
    });
  }

  /** Whether a person acted within `PERSON_ACT_MS`. */
  recent(): boolean {
    return Date.now() - this.last < PERSON_ACT_MS;
  }

  /** Resolves at the person's next act. */
  next(): Promise<void> {
    return new Promise((resolve) => this.waiting.push(resolve));
  }
}
