import { Component, ElementRef, inject, viewChild } from '@angular/core';
import { Router } from '@angular/router';

/**
 * What a screen shows in place of its content once the session has ended during use (R-UI-004): one calm line after the dialog
 * "Your session has ended" was closed with "Not now" (behind the dialog the page is empty, since the line would repeat it), never
 * the screen's data or the technical failure of its reads. **Sign in again**
 * does what the dialog's does: the sign-in screen, then back to this address, where the screen loads again. After "Not now" the focus
 * is on it, since what had the focus went with the screen.
 */
@Component({
  selector: 'quader-signed-out',
  template: `
    <p class="signed-out-text" role="status" i18n="@@session.signed-out">You are signed out.</p>
    <button #signInButton class="btn btn-confirm" type="button" (click)="signIn()" i18n="@@session.sign-in-again">
      Sign in again
    </button>
  `,
  styles: `
    :host {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3) var(--quader-space-4);
      padding-block: var(--quader-space-4);
    }
    .signed-out-text {
      margin: 0;
    }
  `,
})
export class SignedOut {
  private readonly router = inject(Router);
  private readonly button = viewChild.required<ElementRef<HTMLButtonElement>>('signInButton');

  /** Moves the focus to **Sign in again**. */
  focus(): void {
    this.button().nativeElement.focus();
  }

  protected signIn(): void {
    void this.router.navigate(['/login'], { queryParams: { returnTo: this.router.url } });
  }
}
