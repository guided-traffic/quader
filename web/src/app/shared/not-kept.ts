import { Component, input } from '@angular/core';

/**
 * The sentence under a field that came back empty after a recent sign-in because its text is never stored in the browser (R-UI-042,
 * R-UI-043): by default for a private key pasted into a field of public material, else what the form says of its own secret.
 */
@Component({
  selector: 'quader-not-kept',
  host: { class: 'hint' },
  template: `
    <span class="material-icons inline warn" aria-hidden="true">warning</span>
    <span>{{ text() }}</span>
  `,
  styles: `
    :host {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin: 0 0 var(--quader-space-2);
    }
  `,
})
export class NotKept {
  readonly text = input(
    $localize`:@@not-kept.private-key:This field held a private key, which was not kept while you signed in again: fill it in again without it.`,
  );
}
