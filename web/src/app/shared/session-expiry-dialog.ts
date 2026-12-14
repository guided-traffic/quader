import { Component, afterNextRender, inject, input, output, signal } from '@angular/core';
import { Router } from '@angular/router';
import { TimePipe } from './time-pipe';

/**
 * The warning before the session ends (R-UI-002, WCAG 2.2.1, Q-UI-2104): a non-modal dialog at the top end of the window, under the top
 * bar. It takes no focus and blocks nothing, so the person finishes what they type and saves; the sentence is announced by an alert
 * region that exists before its text. **Sign in again** opens the sign-in with the current screen as `returnTo`, which gives a new session
 * (R-AUTH-010); **Not now** and Escape put it away. The shell loads it when the warning is first due (`@defer`).
 */
@Component({
  selector: 'quader-session-expiry',
  imports: [TimePipe],
  host: { '(keydown.escape)': 'dismissed.emit()' },
  template: `
    <section class="panel" role="dialog" aria-modal="false" aria-labelledby="session-expiry-title" aria-describedby="session-expiry-text">
      <h2 class="dialog-title" id="session-expiry-title" i18n="@@session.expiry.title">Your session ends soon</h2>
      <p class="dialog-body" id="session-expiry-text" i18n="@@session.expiry.text">
        Your session ends at {{ endsAt() | time: 'minutes' }}. Save your changes, then sign in again to continue.
      </p>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" (click)="dismissed.emit()" i18n="@@session.later">Not now</button>
        <button class="btn btn-confirm" type="button" (click)="signIn()" i18n="@@session.sign-in-again">Sign in again</button>
      </div>
    </section>
    <!-- Empty at first and filled after the first render: a region that appears with its text is not announced reliably. -->
    <p class="visually-hidden" role="alert">{{ announced() }}</p>
  `,
  styles: `
    :host {
      position: fixed;
      inset-block-start: calc(var(--quader-topbar-height) + var(--quader-space-4));
      inset-inline-end: var(--quader-space-6);
      z-index: 900;
      inline-size: min(26rem, calc(100vw - 2 * var(--quader-space-4)));
    }
    @media (max-width: 35.999rem) {
      :host {
        inset-inline-end: var(--quader-space-4);
      }
    }
    .panel {
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-panel-radius);
      background: var(--quader-dialog-bg);
      box-shadow: var(--quader-elevation-2);
      color: var(--quader-on-surface);
      font-size: var(--quader-text-size);
      line-height: var(--quader-text-line);
    }
    .dialog-body {
      margin: 0;
    }
  `,
})
export class SessionExpiryDialog {
  private readonly router = inject(Router);
  /** The session's end, as `whoami` stated it. */
  readonly endsAt = input.required<Date>();
  /** **Not now** or Escape. */
  readonly dismissed = output<void>();
  protected readonly announced = signal('');

  constructor() {
    afterNextRender(() =>
      this.announced.set($localize`:@@session.expiry.announced:Your session ends soon. Sign in again to continue.`),
    );
  }

  protected signIn(): void {
    void this.router.navigate(['/login'], { queryParams: { returnTo: this.router.url } });
  }
}
