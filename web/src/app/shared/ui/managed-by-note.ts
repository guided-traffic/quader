import { Component, input } from '@angular/core';
import { ManagedBy } from '../managed-by';
import { TimeAgo } from './time-ago';

/**
 * The notice of an object a provisioning pipeline wrote (terraform-provider.md R-TFP-013, Q-UI-1915): one calm line on its detail and
 * edit view, "Managed by `ci:gitlab-com/provisioning:platform` · its next run undoes a change made here · last written 3 hours ago". It
 * locks nothing; nothing shows for an unmarked object. `row` is the form of a list's row (a project's member): the smaller text of a
 * row's second line, without the icon and without the sentence of the next run, which the confirmation of a restricting act says.
 */
@Component({
  selector: 'quader-managed-by-note',
  imports: [TimeAgo],
  host: { '[class.row]': 'row()' },
  template: `
    @if (by(); as m) {
      <p class="note" role="note" data-testid="managed-by-note">
        @if (!row()) {
          <span class="material-icons inline" aria-hidden="true">autorenew</span>
        }
        <span class="dot-separated">
          <span
            ><ng-container i18n="@@managed.note.by">Managed by</ng-container>&ngsp;<code translate="no">{{ m.principal }}</code></span
          >
          @if (!row()) {
            <span i18n="@@managed.note.undo">its next run undoes a change made here</span>
          }
          <span><ng-container i18n="@@managed.note.last-write">last written</ng-container>&ngsp;<quader-time-ago [at]="m.lastWrite" absolute="title" /></span>
        </span>
      </p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    /* The icon stands on the middle of the note's first line (R-UI-175), the facts wrap beside it. */
    .note {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin-block: var(--quader-space-2);
      color: var(--quader-text-muted);
    }
    .material-icons {
      flex: none;
      color: var(--quader-status-info, var(--quader-text-muted));
    }
    code {
      overflow-wrap: anywhere;
    }
    :host(.row) .note {
      margin-block: 0;
      font-size: var(--quader-text-muted-size);
      font-weight: 400;
    }
  `,
})
export class ManagedByNote {
  /** The object's marker; nothing shows without one. */
  readonly by = input<ManagedBy | null | undefined>(null);
  /** The form of a list's row. */
  readonly row = input(false);
}
