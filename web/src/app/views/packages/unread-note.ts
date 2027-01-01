import { Component, input } from '@angular/core';
import { TechnicalDetails } from '../../shared/technical-details';

/** What Quader could not read: the file's name, none where the page names it, and the code why. */
export interface Unread {
  readonly file?: string;
  readonly code: string;
}

/**
 * A package's file, or a part of one, that Quader stored and could not read (R-UI-221, R-ANS-052): the sentence of the page that shows the
 * note says what is missing there because of it, and the files with their codes stand under Technical details. It is information: what
 * is there is served as it is.
 */
@Component({
  selector: 'quader-unread-note',
  imports: [TechnicalDetails],
  template: `
    <div class="note" role="note" data-testid="unread-note">
      <span class="material-icons icon" aria-hidden="true">info</span>
      <div class="body">
        <p><ng-content /></p>
        <quader-technical-details>
          <ul class="files" data-testid="unread-files">
            @for (u of unread(); track $index) {
              <li translate="no">@if (u.file) {{{ u.file }}&ngsp;}<code>{{ u.code }}</code></li>
            }
          </ul>
        </quader-technical-details>
      </div>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    .note {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block: var(--quader-space-3);
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
      background: var(--quader-surface-raised);
    }
    .icon {
      flex: none;
      font-size: 1.125rem;
      margin-block: calc((var(--quader-line) - 1em) / 2);
      color: var(--quader-text-muted);
    }
    .body {
      min-inline-size: 0;
    }
    p {
      margin: 0;
    }
    .files {
      margin: 0;
      padding: 0;
      list-style: none;
      color: var(--quader-text-muted);
      /* Names and codes: broken anywhere rather than pushing the note sideways. */
      overflow-wrap: anywhere;
    }
  `,
})
export class UnreadNote {
  readonly unread = input.required<readonly Unread[]>();
}
