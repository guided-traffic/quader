import { Component, computed, inject, signal } from '@angular/core';
import { EXPLAIN_ACTIONS, ExplainAction, ExplainApi, PermissionExplanation } from '../../api/explain-api';
import { ApiError } from '../../api/problem';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogTitle } from '../../shared/ui/dialog';
import { Explanation } from '../permissions/explanation';

export interface TokenCheckData {
  /** The token's ID, never its value. */
  readonly id: string;
  /** The token as its list names it. */
  readonly name: string;
}

/**
 * **Check access** of a personal token (R-UI-028, Q-AUTHZ-401): may this token take an action on a repository, and why. Its owner
 * names the repository, the action and a package; the answer is the explanation of the token, its scope's step among the checks. A
 * refused publish from a tool is most often the token's scope (R-AUTHZ-015, row 7 of the worked trace).
 */
@Component({
  selector: 'quader-token-check-dialog',
  imports: [Busy, DialogClose, DialogTitle, ErrorNotice, Explanation, SelectField, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="explainPermissions" i18n="@@token-check.title">Check the token's access</h2>
    <form data-agent-form="explainPermissions" (submit)="ask($event)" novalidate>
      <div class="dialog-body">
        <p class="subject" translate="no">{{ data.name }}</p>
        <div class="row">
          <quader-text-field
            width="name"
            i18n-label="@@token-check.repository"
            label="Repository"
            name="repository"
            i18n-hint="@@token-check.repository-hint"
            hint="Its project and key, such as web/npm-internal."
            [(value)]="repository"
            [error]="missing() ? repositoryMissing : null"
          />
          <quader-select-field i18n-label="@@token-check.action" label="Action" name="action" [options]="actionOptions" [(value)]="action" />
        </div>
        <quader-text-field width="name" i18n-label="@@token-check.package" label="Package (optional)" name="package" [(value)]="packageName" />
        @if (failure(); as e) {
          <quader-error-notice [error]="e" />
        }
        @if (answer(); as a) {
          <quader-explanation [answer]="a" [compact]="true" [self]="true" />
        }
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@token-check.close">Close</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@token-check.ask">Check</button>
      </div>
    </form>
  `,
  styles: `
    .row {
      display: flex;
      flex-wrap: wrap;
      gap: 0 var(--quader-space-4);
    }
    .row > * {
      min-inline-size: 0;
      max-inline-size: 100%;
    }
  `,
  styleUrl: '../../shared/access/access.scss',
})
export class TokenCheckDialog {
  protected readonly data = inject<TokenCheckData>(DIALOG_DATA);
  private readonly api = inject(ExplainApi);

  protected readonly repositoryMissing = $localize`:@@token-check.repository-missing:Name the repository as project/key.`;
  protected readonly actionOptions: readonly SelectOption[] = EXPLAIN_ACTIONS.map((a) => ({ value: a, label: a }));
  protected readonly repository = signal('');
  protected readonly action = signal<string>('read');
  protected readonly packageName = signal('');
  /** A check was asked: from then on the field says, as it changes, that it names no repository as project/key. */
  private readonly asked = signal(false);
  protected readonly missing = computed(() => this.asked() && !this.repository().trim().includes('/'));
  protected readonly busy = signal(false);
  protected readonly answer = signal<PermissionExplanation | null>(null);
  protected readonly failure = signal<ApiError | null>(null);

  protected async ask(event: Event): Promise<void> {
    event.preventDefault();
    this.asked.set(true);
    if (this.missing()) return;
    const repository = this.repository().trim();
    this.busy.set(true);
    try {
      const pkg = this.packageName().trim();
      this.answer.set(
        await this.api.explain({ token: this.data.id, repository, actions: [this.action() as ExplainAction], ...(pkg ? { package: pkg } : {}) }),
      );
      this.failure.set(null);
    } catch (e) {
      this.answer.set(null);
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
