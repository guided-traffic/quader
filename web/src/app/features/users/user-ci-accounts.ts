import { Component, effect, inject, input, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { CiAccountsApi, ConnectedAccount } from '../../api/ci-accounts-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { howConnected, providerLabel } from '../../shared/ci-account-words';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Disclosure } from '../../shared/ui/disclosure';
import { DisconnectAccountDialog, DisconnectData } from '../profile/connected-accounts-dialogs';

/**
 * The accounts a user connected at CI providers, on the user's page of the admin area (R-UI-280, R-AUTH-047): metadata only (the
 * provider, the login there, how it was connected, connected and last used, how many sessions hold access now), never a token, and
 * **Disconnect** for an administrator with `identities:write` (offboarding). Opened while the user has an account connected.
 */
@Component({
  selector: 'quader-user-ci-accounts',
  imports: [DataTable, Disclosure, ErrorNotice, TimePipe],
  template: `
    <quader-disclosure
      i18n-heading="@@user.ci-accounts"
      heading="Connected accounts"
      i18n-hint="@@user.ci-accounts-hint"
      hint="Accounts this user connected at CI providers to pick pipelines."
      [expanded]="(accounts()?.length ?? 0) > 0"
    >
      @if (error(); as e) {
        <quader-error-notice [error]="e" (retry)="load()" />
      }
      @if (accounts(); as list) {
        @if (list.length === 0) {
          <p i18n="@@user.no-ci-accounts">No connected account.</p>
        } @else {
          <quader-data-table [caption]="caption" [columns]="columns" [empty]="false">
            @for (a of list; track a.id) {
              <tr>
                <th scope="row">
                  <span>{{ label(a).name }}</span>
                  @if (label(a).host; as host) {
                    <span class="secondary" translate="no">{{ host }}</span>
                  }
                  <span class="secondary" translate="no">{{ a.login }}</span>
                </th>
                <td>
                  {{ how(a.how) }}
                  <span class="secondary">{{ active(a.sessions) }}</span>
                </td>
                <td>
                  <time [attr.datetime]="a.connectedAt">{{ a.connectedAt | time }}</time>
                  @if (a.lastUsedAt) {
                    <span class="secondary"><ng-container i18n="@@user.ci-accounts.used">Last used</ng-container>&ngsp;<time [attr.datetime]="a.lastUsedAt">{{ a.lastUsedAt | time }}</time></span>
                  } @else {
                    <span class="secondary" i18n="@@user.ci-accounts.never">Never used</span>
                  }
                </td>
                <td class="actions">
                  @if (session.has('identities:write')) {
                    <button class="btn btn-tertiary" type="button" (click)="disconnect(a)">
                      <ng-container i18n="@@user.ci-accounts.disconnect">Disconnect</ng-container>
                      <span class="visually-hidden" translate="no"> {{ a.login }}</span>
                    </button>
                  }
                </td>
              </tr>
            }
          </quader-data-table>
        }
      }
    </quader-disclosure>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    /* A cell's second line as Upstream registries set it (upstream.scss): muted, a space below the first. */
    :is(th, td) > .secondary {
      margin-block-start: var(--quader-space-2);
      overflow-wrap: anywhere;
      white-space: normal;
    }
  `,
})
export class UserCiAccounts {
  readonly username = input.required<string>();

  private readonly api = inject(CiAccountsApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  protected readonly session = inject(SessionStore);

  protected readonly accounts = signal<readonly ConnectedAccount[] | null>(null);
  protected readonly error = signal<ApiError | null>(null);
  /** How many of the user's sign-ins hold the account's access now. */
  protected readonly active = (n: number): string =>
    n === 0
      ? $localize`:@@user.ci-accounts.active-none:No active sign-in`
      : n === 1
        ? $localize`:@@user.ci-accounts.active-one:Active in one sign-in`
        : $localize`:@@user.ci-accounts.active-many:Active in ${n}:count:\u00a0sign-ins`;
  protected readonly label = (a: ConnectedAccount): { name: string; host: string | null } => providerLabel(a.kind, a.webUrl);
  protected readonly how = (how: string): string => howConnected(how, false);
  protected readonly caption = $localize`:@@user.ci-accounts-caption:Accounts of this user at CI providers`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'account', label: $localize`:@@user.ci-accounts.col.account:Account`, width: '11rem' },
    { id: 'how', label: $localize`:@@user.ci-accounts.col.how:Connected through`, width: '10rem' },
    { id: 'connected', label: $localize`:@@user.ci-accounts.col.connected:Connected`, width: '12rem' },
    { id: 'actions', label: $localize`:@@user.ci-accounts.col.actions:Actions`, hideLabel: true, width: '7rem' },
  ];

  constructor() {
    effect(() => {
      this.username();
      untracked(() => void this.load());
    });
  }

  protected async load(): Promise<void> {
    try {
      this.accounts.set(await this.api.ofUser(this.username()));
      this.error.set(null);
    } catch (e) {
      this.accounts.set(null);
      this.error.set(asApiError(e));
    }
  }

  protected async disconnect(a: ConnectedAccount): Promise<void> {
    const ref = this.dialog.open<DisconnectAccountDialog, DisconnectData, boolean>(DisconnectAccountDialog, {
      data: { account: a, admin: true, run: () => this.api.disconnectOfUser(this.username(), a.id) },
      maxWidth: '36rem',
    });
    if (!(await firstValueFrom(ref.closed))) return;
    this.notifier.status($localize`:@@user.ci-accounts.disconnected:${a.login}:login: is disconnected.`);
    await this.load();
  }
}
