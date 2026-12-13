import { Component, computed, input } from '@angular/core';
import { CopyButton } from '../copy-button';
import { ManagedBy, provisioningChoiceName } from '../managed-by';
import { DetailPopover } from './detail-popover';
import { TimeAgo } from './time-ago';

/**
 * The notice of an object a provisioning pipeline wrote (terraform-provider.md R-TFP-013, Q-UI-1915): one calm line on its detail and
 * edit view, "Managed by `platform` · its next run undoes a change made here · last written 3 hours ago". It names the provisioning
 * choice by its name; the whole principal `ci:gitlab-com/provisioning:platform` is its detail, in the card the name opens, with its copy
 * button (Q-UI-2063): whole in the line it broke inside a word at 390 px. It locks nothing; nothing shows for an unmarked object. `row` is the form of a list's row (a project's member): the smaller text of a
 * row's second line, without the icon and without the sentence of the next run, which the confirmation of a restricting act says.
 */
@Component({
  selector: 'quader-managed-by-note',
  imports: [CopyButton, DetailPopover, TimeAgo],
  host: { '[class.row]': 'row()' },
  template: `
    @if (by(); as m) {
      <p class="note" role="note" data-testid="managed-by-note">
        @if (!row()) {
          <span class="material-icons inline" aria-hidden="true">autorenew</span>
        }
        <span class="dot-separated">
          <span
            ><ng-container i18n="@@managed.note.by">Managed by</ng-container>&ngsp;<button
              class="choice"
              translate="no"
              [quaderDetailPopover]="principal"
              [attr.aria-label]="choiceLabel()"
            >{{ name() }}</button></span
          >
          @if (!row()) {
            <span i18n="@@managed.note.undo">its next run undoes a change made here</span>
          }
          <span><ng-container i18n="@@managed.note.last-write">last written</ng-container>&ngsp;<quader-time-ago [at]="m.lastWrite" absolute="title" /></span>
        </span>
      </p>
      <ng-template #principal>
        <p class="principal">
          <span i18n="@@managed.note.principal">Provisioning pipeline</span>
          <span class="principal-line"
            ><code translate="no">{{ m.principal }}</code
            ><quader-copy-button class="on-line" [value]="m.principal" [label]="copyLabel" [quiet]="true"
          /></span>
        </p>
      </ng-template>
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
    /* The choice's name opens its details: a quiet button in the note's text, dotted as a term with more behind it. */
    .choice {
      padding: 0;
      border: 0;
      background: none;
      color: inherit;
      font: inherit;
      font-family: var(--quader-font-mono);
      text-align: start;
      text-decoration: underline dotted;
      text-underline-offset: 3px;
      overflow-wrap: anywhere;
      cursor: pointer;
    }
    .choice:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 2px;
    }
    .principal {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin: 0;
    }
    .principal code {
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

  /** The provisioning choice's name, the last part of its principal (`ci:<issuer>/provisioning:<name>`). */
  protected readonly name = computed(() => provisioningChoiceName(this.by()?.principal ?? ''));
  protected readonly choiceLabel = computed(() => {
    const name = this.name();
    return $localize`:@@managed.note.choice:Provisioning pipeline ${name}:name:, details`;
  });
  protected readonly copyLabel = $localize`:@@managed.note.copy:Copy the principal`;
}
