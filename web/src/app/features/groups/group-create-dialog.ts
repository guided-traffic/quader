import { Component, inject, signal } from '@angular/core';
import { Checkbox } from '../../shared/ui/checkbox';
import { DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { newIdempotencyKey } from '../../api/client';
import { Group, IdentityApi } from '../../api/identity-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { TextField } from '../../shared/access/fields';
import { fieldErrorAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { ErrorNotice } from '../../shared/error-notice';
import { Busy } from '../../shared/ui/busy';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';

/** "New group" (R-UI-025). The idempotency key lives as long as the dialog (R-UI-042). */
@Component({
  selector: 'quader-group-create-dialog',
  imports: [AgentMark, Busy, Checkbox, DialogTitle, DialogClose, ErrorNotice, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="createGroup" i18n="@@group-create.title">New group</h2>
    <form data-agent-form="createGroup" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-text-field
          width="name"
          i18n-label="@@group-create.name"
          label="Name"
          name="name"
          [(value)]="name"
          [required]="true"
          [error]="fieldError('/name')"
          i18n-hint="@@group-create.name-hint"
          hint="Lower-case letters, digits and . _ -"
        />
        <quader-agent-mark [on]="marks.has('name')" />
        <quader-text-field width="name" i18n-label="@@group-create.description" label="Description" name="description" [(value)]="description" [error]="fieldError('/description')" />
        <quader-agent-mark [on]="marks.has('description')" />
        <quader-checkbox [checked]="autoJoin()" (checkedChange)="autoJoin.set($event)">
          <ng-container i18n="@@group-create.auto-join">Every user joins this group automatically</ng-container>
        </quader-checkbox>
        <quader-agent-mark [on]="marks.has('autoJoin')" />
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@group-create.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@group-create.submit">Create group</button>
      </div>
    </form>
  `,
  styleUrl: '../../shared/access/access.scss',
})
export class GroupCreateDialog {
  private readonly api = inject(IdentityApi);
  private readonly ref = inject<DialogRef<Group, GroupCreateDialog>>(DialogRef);
  private readonly notifier = inject(Notifier);
  private readonly key = newIdempotencyKey();

  protected readonly name = signal('');
  protected readonly description = signal('');
  protected readonly autoJoin = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The assistant's fill (R-AGENT-011) and the fields it set (R-AGENT-014); nothing is submitted. */
  protected readonly marks = agentFill(
    'createGroup',
    { name: this.name, description: this.description, autoJoin: this.autoJoin },
    {
      values: () => this.body(),
      missing: (m) => (m === 'members' ? "The members are added on the group's page once it is created." : `The dialog has no field for ${m}.`),
    },
  );

  private body(): { name: string; description: string; autoJoin: boolean } {
    return { name: this.name().trim(), description: this.description().trim(), autoJoin: this.autoJoin() };
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    this.busy.set(true);
    this.error.set(null);
    try {
      const created = await this.api.createGroup(this.body(), this.key);
      this.notifier.status($localize`:@@group-create.created:Group created.`);
      this.ref.close(created);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
