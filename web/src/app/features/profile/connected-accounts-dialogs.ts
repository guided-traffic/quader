import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { AgentForms, confirmationFill, noteFill } from '../../shared/agent-fill';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { ApiError } from '../../api/problem';
import { TextField } from '../../shared/access/fields';
import { providerLabel, tokenPage } from '../../shared/ci-account-words';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';

/**
 * Connect with a pasted token (R-UI-280, R-AUTH-047): for a provider connection without an app (Forgejo, or a provider whose
 * administrator registered none). The token is checked once at the provider and kept only for this sign-in; the field is a password
 * field and is gone with the dialog (H-297).
 */
@Component({
  selector: 'quader-connect-token-dialog',
  imports: [Busy, DialogClose, DialogTitle, ErrorNotice, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="connectOwnCiAccount" i18n="@@ci-accounts.paste.title">Connect {{ label }}</h2>
    <form data-agent-form="connectOwnCiAccount" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
        }
        <p i18n="@@ci-accounts.paste.text">
          Create a token with read access at the provider and paste it here. Quader checks it once and keeps it only while you are signed in.
        </p>
        <p>
          <a [href]="page" target="_blank" rel="noopener noreferrer">
            <ng-container i18n="@@ci-accounts.paste.create">Create a token at {{ name }}</ng-container>
            <span class="material-icons inline" aria-hidden="true">open_in_new</span>
          </a>
        </p>
        <quader-text-field
          width="full"
          type="password"
          i18n-label="@@ci-accounts.paste.token"
          label="Token"
          name="token"
          [secret]="true"
          [(value)]="token"
          [error]="tokenError()"
          [refusal]="error()"
          pointer="/token"
        />
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@ci-accounts.paste.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy() || token().trim() === ''" [quaderBusy]="busy()" i18n="@@ci-accounts.paste.submit">Connect</button>
      </div>
    </form>
  `,
})
export class ConnectTokenDialog {
  private readonly provider = inject<CiProviderChoice>(DIALOG_DATA);
  private readonly api = inject(CiAccountsApi);
  private readonly ref = inject<DialogRef<ConnectedAccount, ConnectTokenDialog>>(DialogRef);

  protected readonly name = providerLabel(this.provider.kind, this.provider.webUrl).name;
  /** The provider's name, with its address where the name does not say it. */
  protected readonly label = labelText(this.provider.kind, this.provider.webUrl);
  protected readonly page = tokenPage(this.provider.kind, this.provider.webUrl);
  protected readonly token = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  constructor() {
    // The token is a secret the person pastes, and the provider is the one the dialog opened for (R-AGENT-005, R-AGENT-011).
    inject(AgentForms).register(
      {
        form: 'connectOwnCiAccount',
        values: () => ({ provider: this.provider.name }),
        fill: noteFill(
          `The dialog connects ${this.name}; its token is a secret: the user creates it at the provider and pastes it here.`,
          'The dialog connects the provider it opened for, and the assistant never sets its token.',
        ),
      },
      inject(DestroyRef),
    );
  }
  /**
   * A token the provider refused is the field's error until the token changes (the field settles `/token`, a name the answer does not
   * give); any other failure stands above the form with all it carried (R-UI-216).
   */
  protected readonly tokenError = computed(() =>
    this.error()?.code === 'ci_provider_token_rejected' && !this.error()?.settled('/token')
      ? $localize`:@@ci-accounts.paste.rejected:The provider did not accept this token. Check that it is valid and may read your account.`
      : null,
  );

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy() || this.token().trim() === '') return;
    this.busy.set(true);
    this.error.set(null);
    try {
      this.ref.close(await this.api.paste(this.provider.name, this.token().trim()));
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/** A connection's label in one line: "GitHub", "GitLab · gitlab.example.com". */
function labelText(kind: string | null | undefined, webUrl: string | null | undefined): string {
  const l = providerLabel(kind, webUrl);
  return l.host ? `${l.name} · ${l.host}` : l.name;
}

/** What the disconnect dialog needs: the account, whose view it is, and the call that disconnects. */
export interface DisconnectData {
  readonly account: ConnectedAccount;
  /** An administrator's view: no session of the user's, so nothing is revoked at the provider. */
  readonly admin: boolean;
  readonly run: () => Promise<void>;
}

/**
 * **Disconnect** (R-UI-280): says what happens before it happens. Quader forgets the account and ends its access in every sign-in; at a
 * provider with a revocation call the access of this sign-in is revoked there as well, and where the provider has none, or the account
 * was connected with a pasted token, the provider's own page is linked. An administrator's disconnect revokes nothing at the provider.
 */
@Component({
  selector: 'quader-disconnect-account-dialog',
  imports: [Busy, DialogClose, DialogTitle, ErrorNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="disconnectOwnCiAccount" i18n="@@ci-accounts.disconnect.title">Disconnect {{ account.login }} at {{ name }}?</h2>
    <div class="dialog-body">
      @if (error(); as e) {
        <quader-error-notice [error]="e" />
      }
      @if (data.admin) {
        <p i18n="@@ci-accounts.disconnect.admin">
          Quader forgets the account and ends its access in every sign-in of the user. Nothing is revoked at the provider: you hold no sign-in
          of the user, and the provider ends the access within hours.
        </p>
      } @else {
        <p i18n="@@ci-accounts.disconnect.forget">Quader forgets the account and ends its access in every sign-in.</p>
        @if (revokesNow()) {
          <p i18n="@@ci-accounts.disconnect.revoke">The access of this sign-in is also revoked at {{ name }} now.</p>
        }
        @if (account.how === 'token') {
          <p>
            <ng-container i18n="@@ci-accounts.disconnect.token">The token stays valid at the provider. Delete it there if you no longer need it:</ng-container>&ngsp;
            <a [href]="account.revokePage" target="_blank" rel="noopener noreferrer" translate="no">{{ account.revokePage }}</a>
          </p>
        } @else if (!account.revocable) {
          <p>
            <ng-container i18n="@@ci-accounts.disconnect.page">{{ name }} has no call that ends the authorization. End it on its own page:</ng-container>&ngsp;
            <a [href]="account.revokePage" target="_blank" rel="noopener noreferrer" translate="no">{{ account.revokePage }}</a>
          </p>
        }
      }
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@ci-accounts.disconnect.cancel">Cancel</button>
      <button class="btn btn-danger" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="confirm()" i18n="@@ci-accounts.disconnect.confirm">Disconnect</button>
    </div>
  `,
  styles: `
    a {
      overflow-wrap: anywhere;
    }
  `,
})
export class DisconnectAccountDialog {
  protected readonly data = inject<DisconnectData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, DisconnectAccountDialog>>(DialogRef);
  protected readonly account = this.data.account;
  protected readonly name = labelText(this.account.kind, this.account.webUrl) || this.account.provider;
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  constructor() {
    inject(AgentForms).register({ form: 'disconnectOwnCiAccount', values: () => ({}), fill: confirmationFill }, inject(DestroyRef));
  }

  protected revokesNow(): boolean {
    return this.account.how === 'app' && this.account.revocable && this.account.activeUntil !== null;
  }

  protected async confirm(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.data.run();
      this.ref.close(true);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
