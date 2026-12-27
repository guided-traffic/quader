import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { PageVisibility } from './page-visibility';
import { PersonActivity } from './person-activity';
import { SessionStore } from './session-store';

/** How long before its end the session's warning stands (R-UI-002, Q-UI-2104): time to save, well over WCAG 2.2.1's 20 seconds. */
export const EXPIRY_WARNING_MS = 5 * 60_000;

/** The least time between two reads of `whoami`, so a browser clock ahead of the server's never makes the reads a loop. */
export const EXPIRY_RECHECK_MS = 30_000;

/**
 * When the session of this tab ends and whether its warning stands (R-UI-002, WCAG 2.2.1, Q-UI-2104). `whoami` states the session's end
 * without another request (`credential.expiresAt`, Q-AUTH-686), which every request of a person moves while the idle deadline comes first. So the
 * warning is never shown from an old answer: when it is due, `whoami` is read again, and only an end within `EXPIRY_WARNING_MS` shows it;
 * a later end plans the next read. At the end it is read once more, so a session renewed in another tab takes the warning away, and an
 * ended one opens the dialog "Your session has ended" (R-UI-004).
 *
 * The read itself keeps no session alive: nobody acted in the tab for a minute, so it is a background request (`PersonActivity`,
 * R-AUTH-010). It is made only while the tab is seen, where the warning can be read; one that came due while hidden goes out when the
 * tab is seen again. A person who comes back while the warning stands goes on by acting anywhere: their first act reads `whoami` as
 * theirs, which moves the idle deadline and takes the warning away; the absolute deadline does not move, and the warning stays.
 */
@Injectable({ providedIn: 'root' })
export class SessionExpiry {
  private readonly session = inject(SessionStore);
  private readonly visibility = inject(PageVisibility);
  private readonly person = inject(PersonActivity);

  /** The end the warning names; null while none is due. */
  private readonly endsAt = signal<number | null>(null);
  /** The end whose warning the person put away with **Not now**. */
  private readonly dismissed = signal<number | null>(null);
  /** A read of `whoami` is due and waits for the tab to be seen. */
  private readonly due = signal(false);
  private timer: ReturnType<typeof setTimeout> | undefined;

  /** The session's end while its warning stands, else null. */
  readonly warning = computed(() => {
    const at = this.endsAt();
    return at !== null && at !== this.dismissed() ? new Date(at) : null;
  });

  constructor() {
    effect(() => {
      const w = this.session.whoami();
      const at = this.session.authenticated() && w?.credential.type === 'session' ? w.credential.expiresAt : null;
      untracked(() => this.plan(at ? Date.parse(at) : null));
    });
    effect(() => {
      if (this.due() && this.visibility.visible()) untracked(() => void this.check());
    });
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  /** **Not now**: the warning of this end goes; the read at the end still comes. */
  dismiss(): void {
    this.dismissed.set(this.endsAt());
  }

  /** Shows the warning when `end` is within `EXPIRY_WARNING_MS` and plans the next read: at the warning's time, or at the end. */
  private plan(end: number | null): void {
    clearTimeout(this.timer);
    this.timer = undefined;
    if (end === null || Number.isNaN(end)) {
      this.endsAt.set(null);
      return;
    }
    const left = end - Date.now();
    this.endsAt.set(left <= EXPIRY_WARNING_MS ? end : null);
    if (left <= EXPIRY_WARNING_MS && !this.person.recent()) void this.goOn(end);
    const wait = left <= EXPIRY_WARNING_MS ? left : left - EXPIRY_WARNING_MS;
    this.timer = setTimeout(() => this.due.set(true), Math.max(wait, EXPIRY_RECHECK_MS));
  }

  /** Reads the session again at the person's next act, unless the warning of `end` has gone by then. */
  private async goOn(end: number): Promise<void> {
    await this.person.next();
    if (this.endsAt() === end) await this.check();
  }

  private async check(): Promise<void> {
    this.due.set(false);
    try {
      // A new answer plans again through the effect on `whoami`.
      await this.session.refreshWhoami();
    } catch {
      // A failed read says nothing of the session: plan from the answer the tab has until its end; after it the warning stays and the
      // page's next request decides.
      const at = this.session.whoami()?.credential.expiresAt;
      const end = at ? Date.parse(at) : NaN;
      if (end > Date.now()) this.plan(end);
    }
  }
}
