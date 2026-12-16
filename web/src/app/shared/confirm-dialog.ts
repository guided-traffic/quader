import { Component, DestroyRef, Injectable, inject, signal } from '@angular/core';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle, QuaderDialog } from './ui/dialog';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { ValueText, ValueTextView, valueText } from './value-list';
import { AgentFormId, AgentFormMarker, OperationId } from '../core/agent-registry';
import { AgentForms, confirmationFill } from './agent-fill';

export interface ConfirmData {
  readonly title: string;
  /**
   * The operation the confirmation leads to (one of several where the place decides, a project's or the instance's), or `none` for a
   * question that submits nothing: the id of its form in the assistant's registry (R-AGENT-010), read by internal/agent/tools/uigen
   * from the literal and set on the dialog's title as `data-agent-form`.
   */
  readonly agentForm: AgentFormMarker | readonly OperationId[];
  /** Paragraphs of explanation; a ValueText holds marked values (Q-UI-1213). */
  readonly lines: readonly (string | ValueText)[];
  /** A list under the paragraphs, for what the action affects. */
  readonly items?: readonly string[];
  /** A link under the paragraphs to the place that changes what they warn of; following it leaves the question unanswered. */
  readonly link?: ConfirmLink;
  readonly confirmLabel: string;
  /** The user must type this exactly before the action is enabled (R-UI-011, R-UI-020). */
  readonly typeToConfirm?: string;
  /** The label above the field of `typeToConfirm`, where what is typed is no name (the word `empty`); "Type the name to confirm" by default. */
  readonly typeLabel?: string;
  /** An optional choice, e.g. "detach"; its answer comes back as `checked`. */
  readonly choice?: string;
  /** Whether the choice starts ticked; default false. */
  readonly choiceChecked?: boolean;
}

/** A link of a confirmation: its words and the router's address, with the fragment that opens a section there. */
export interface ConfirmLink {
  readonly text: string;
  readonly commands: readonly string[];
  readonly fragment?: string;
}

export interface ConfirmResult {
  readonly checked: boolean;
}

/**
 * A confirmation that names what is affected and, for large deletes, asks for the name (R-UI-011). It opens on its first control after
 * the text (`cdkFocusInitial`): the field of the name, the choice, or Cancel, never a value of the text that opens a card (Q-UI-2063).
 */
@Component({
  selector: 'quader-confirm-dialog',
  imports: [DialogTitle, DialogClose, RouterLink, ValueTextView],
  template: `
    <h2 quaderDialogTitle [attr.data-agent-form]="marker">{{ data.title }}</h2>
    <div class="dialog-body">
      @for (line of data.lines; track $index) {
        <p><quader-value-text [text]="asText(line)" /></p>
      }
      @if (data.link; as link) {
        <p><a [routerLink]="link.commands" [fragment]="link.fragment" quaderDialogClose>{{ link.text }}</a></p>
      }
      @if (data.items; as items) {
        <ul class="items">
          @for (item of items; track item) {
            <li translate="no">{{ item }}</li>
          }
        </ul>
      }
      @if (data.typeToConfirm; as expected) {
        <div class="field">
          <label class="field-label" for="confirm-name">
            @if (data.typeLabel; as label) {
              {{ label }}
            } @else {
              <ng-container i18n="@@confirm.type-name">
                Type the name to confirm
              </ng-container>
            }
          </label>
          <code translate="no">{{ expected }}</code>
          <input
            id="confirm-name"
            cdkFocusInitial
            class="text-input field-w-name"
            autocomplete="off"
            spellcheck="false"
            [value]="typed()"
            (input)="typed.set($any($event.target).value)"
          />
        </div>
      }
      @if (data.choice; as choice) {
        <label class="check-row">
          <input
            type="checkbox"
            [attr.cdkFocusInitial]="data.typeToConfirm === undefined ? '' : null"
            [checked]="checked()"
            (change)="checked.set($any($event.target).checked)"
          />
          <span>{{ choice }}</span>
        </label>
      }
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose [attr.cdkFocusInitial]="data.typeToConfirm === undefined && !data.choice ? '' : null" i18n="@@confirm.cancel">Cancel</button>
      <button class="btn btn-confirm" type="button" [disabled]="!ready()" (click)="confirm()">
        {{ data.confirmLabel }}
      </button>
    </div>
  `,
  styles: `
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block: var(--quader-space-3);
    }
    .check-row {
      display: flex;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class ConfirmDialog {
  protected asText(line: string | ValueText): ValueText {
    return typeof line === 'string' ? valueText(() => line) : line;
  }

  protected readonly data = inject<ConfirmData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<ConfirmResult, ConfirmDialog>>(DialogRef);

  /** The value of the title's `data-agent-form`: the operations, separated by spaces, as a form's marker names them. */
  protected readonly marker = typeof this.data.agentForm === 'string' ? this.data.agentForm : this.data.agentForm.join(' ');

  protected readonly typed = signal('');
  protected readonly checked = signal(this.data.choiceChecked ?? false);

  constructor() {
    // The assistant's fill of a confirmation sets nothing (R-AGENT-011): the person confirms; a view's opener opened it for its object.
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    const ids = typeof this.data.agentForm === 'string' ? [this.data.agentForm] : this.data.agentForm;
    for (const form of ids) {
      // uigen reads every agentForm literal into the registry: each id here is a form of it.
      if (form !== 'none') forms.register({ form: form as AgentFormId, values: () => ({}), fill: confirmationFill }, destroyed);
    }
  }

  protected ready(): boolean {
    return this.data.typeToConfirm === undefined || this.typed() === this.data.typeToConfirm;
  }

  protected confirm(): void {
    if (this.ready()) this.ref.close({ checked: this.checked() });
  }
}

@Injectable({ providedIn: 'root' })
export class Confirm {
  private readonly dialog = inject(QuaderDialog);

  /** Resolves with the answer when confirmed, null when cancelled. */
  async ask(data: ConfirmData): Promise<ConfirmResult | null> {
    const ref = this.dialog.open<ConfirmDialog, ConfirmData, ConfirmResult>(ConfirmDialog, {
      data,
      maxWidth: '40rem',
    });
    return (await firstValueFrom(ref.closed)) ?? null;
  }
}
