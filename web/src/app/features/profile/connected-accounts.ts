import { Component, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { ApiError } from '../../api/problem';
import { CiAccountsOffer } from '../../core/ci-accounts-offer';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { howConnected, providerHost, providerMay, providerName } from '../../shared/ci-account-words';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { QuaderDialog } from '../../shared/ui/dialog';
import { PageHeader } from '../../shared/ui/page-header';
import { firstValueFrom } from 'rxjs';
import { ConnectTokenDialog, DisconnectAccountDialog, DisconnectData } from './connected-accounts-dialogs';

/** Where a connect returns: this page. */
const RETURN_TO = '/ui/user-settings/connected-accounts';

/**
 * **Connected accounts** of the user settings (R-UI-280, identity-and-authentication.md R-AUTH-047): the accounts at CI providers the
 * user connected to pick pipelines, each with what Quader may do there and whether this sign-in holds its access, and **Disconnect**.
 * Below, the providers the administrator registered, each with **Connect**: an app goes through the provider's page and returns here
 * with `connect=<outcome>`, a provider without an app takes a pasted token. Another session's connect or an administrator's
 * disconnect shows without a reload (R-UI-213).
 */
@Component({
  selector: 'quader-connected-accounts',
  imports: [DataTable, ErrorNotice, PageHeader, TimePipe],
  template: `
    <quader-page-header [heading]="heading" />
    <p class="intro" i18n="@@ci-accounts.intro">
      An account at a CI provider lets you pick a pipeline in the mapping editor instead of typing its IDs. Quader holds your access there
      only while you are signed in.
    </p>

    @if (outcome(); as o) {
      <p role="status" class="notice" [class.ok]="o.ok" [class.warn]="!o.ok" data-testid="connect-outcome">
        <span class="material-icons" aria-hidden="true">{{ o.ok ? 'check_circle' : 'warning' }}</span>
        <span>{{ o.text }}</span>
      </p>
    }
    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }

    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="loaded()"
      [loading]="!loaded() && !error()"
      loadingText="Loading your connected accounts."
      i18n-loadingText="@@ci-accounts.loading"
      [empty]="accounts().length === 0"
      emptyText="No connected accounts."
      i18n-emptyText="@@ci-accounts.empty"
    >
      @for (a of accounts(); track a.id) {
        <tr>
          <th scope="row">
            <span class="provider">{{ name(a.kind) || a.provider }} <span class="muted" translate="no">· {{ host(a.webUrl) }}</span></span>
            <span class="login" translate="no">{{ a.login }}</span>
          </th>
          <td>
            {{ how(a.how) }}
            <span class="muted may">{{ may(a.kind) }}</span>
          </td>
          <td>
            @if (a.activeUntil) {
              <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span><ng-container i18n="@@ci-accounts.active">Active for this sign-in until</ng-container></span>
              <time class="when" [attr.datetime]="a.activeUntil">{{ a.activeUntil | time }}</time>
            } @else {
              <span class="muted" i18n="@@ci-accounts.idle">Connects when you browse</span>
            }
          </td>
          <td>
            <time class="when" [attr.datetime]="a.connectedAt">{{ a.connectedAt | time }}</time>
            @if (a.lastUsedAt) {
              <span class="muted used"><ng-container i18n="@@ci-accounts.used">Last used</ng-container>&ngsp;<time [attr.datetime]="a.lastUsedAt">{{ a.lastUsedAt | time }}</time></span>
            } @else {
              <span class="muted used" i18n="@@ci-accounts.never">Never used</span>
            }
          </td>
          <td class="actions">
            <button class="btn btn-tertiary" type="button" (click)="disconnect(a)">
              <ng-container i18n="@@ci-accounts.disconnect">Disconnect</ng-container>
              <span class="visually-hidden" translate="no"> {{ a.login }}</span>
            </button>
          </td>
        </tr>
      }
    </quader-data-table>

    <section class="connect" aria-labelledby="connect-heading">
      <h2 id="connect-heading" i18n="@@ci-accounts.connect-heading">Connect an account</h2>
      @if (offer.providers().length === 0) {
        <p class="muted" i18n="@@ci-accounts.no-providers">No CI provider is registered. An administrator registers them in the Helm configuration.</p>
      } @else {
        <ul class="providers">
          @for (p of offer.providers(); track p.name) {
            <li>
              @if (p.startUrl) {
                <a class="btn btn-default" [href]="startHref(p)" data-testid="connect-app">
                  <ng-container i18n="@@ci-accounts.connect">Connect {{ name(p.kind) }}</ng-container>
                </a>
              } @else {
                <button class="btn btn-default" type="button" (click)="paste(p)" data-testid="connect-token">
                  <ng-container i18n="@@ci-accounts.connect">Connect {{ name(p.kind) }}</ng-container>
                </button>
              }
              <span class="muted" translate="no">{{ host(p.webUrl) }}</span>
            </li>
          }
        </ul>
      }
    </section>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .intro {
      max-inline-size: var(--quader-settings-measure);
    }
    .notice {
      display: flex;
      gap: var(--quader-space-2);
      align-items: flex-start;
    }
    .provider,
    .login,
    .may {
      display: block;
      overflow-wrap: anywhere;
    }
    .used {
      display: block;
    }
    time.when {
      display: block;
      white-space: nowrap;
    }
    .connect {
      margin-block-start: var(--quader-space-6);
    }
    .connect h2 {
      font-size: var(--quader-text-heading-3, 1rem);
      margin-block: 0 var(--quader-space-3);
    }
    .providers {
      list-style: none;
      margin: 0;
      padding: 0;
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
    }
    .providers li {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3);
    }
  `,
})
export class ConnectedAccounts {
  protected readonly heading = $localize`:@@ci-accounts.heading:Connected accounts`;
  protected readonly caption = $localize`:@@ci-accounts.caption:Your accounts at CI providers`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'account', label: $localize`:@@ci-accounts.col.account:Account`, width: '12rem' },
    { id: 'how', label: $localize`:@@ci-accounts.col.how:Connected through`, width: '13rem' },
    { id: 'state', label: $localize`:@@ci-accounts.col.state:Access`, width: '11rem' },
    { id: 'connected', label: $localize`:@@ci-accounts.col.connected:Connected`, width: '12rem' },
    { id: 'actions', label: $localize`:@@ci-accounts.col.actions:Actions`, hideLabel: true, width: '7rem' },
  ];

  private readonly api = inject(CiAccountsApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly query = inject(ActivatedRoute).snapshot.queryParamMap;
  protected readonly offer = inject(CiAccountsOffer);

  protected readonly accounts = signal<readonly ConnectedAccount[]>([]);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  protected readonly name = providerName;
  protected readonly host = providerHost;
  protected readonly may = providerMay;
  protected readonly how = howConnected;

  /** What the connect that returned here ended with (`?connect=<outcome>&provider=<name>`). */
  protected readonly outcome = computed(() => {
    const result = this.query.get('connect');
    const provider = this.query.get('provider') ?? '';
    switch (result) {
      case 'connected':
        return { ok: true, text: $localize`:@@ci-accounts.outcome.connected:Your account at ${provider}:provider: is connected for this sign-in.` };
      case 'denied':
        return { ok: false, text: $localize`:@@ci-accounts.outcome.denied:The provider ${provider}:provider: did not grant the access. Nothing was connected.` };
      case 'expired':
        return {
          ok: false,
          text: $localize`:@@ci-accounts.outcome.expired:The connection to ${provider}:provider: took longer than ten minutes or ran in another sign-in. Connect again.`,
        };
      case 'failed':
        return {
          ok: false,
          text: $localize`:@@ci-accounts.outcome.failed:The connection to ${provider}:provider: failed. Try again; if it fails again, ask an administrator to check the provider connection.`,
        };
    }
    return null;
  });

  constructor() {
    // The outcome is shown once: a reload of the page does not repeat it.
    if (this.query.has('connect')) void inject(Router).navigate([], { queryParams: {}, replaceUrl: true });
    void this.offer.load();
    live({ reload: () => this.load(true), every: () => LIVE_SLOW_MS });
    void this.load();
  }

  protected startHref(p: CiProviderChoice): string {
    return `${p.startUrl}?return_to=${encodeURIComponent(RETURN_TO)}`;
  }

  protected async load(refresh = false): Promise<void> {
    try {
      this.accounts.set(await this.api.own());
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      if (refresh) throw e;
      this.error.set(asApiError(e));
    }
  }

  protected async paste(p: CiProviderChoice): Promise<void> {
    const ref = this.dialog.open<ConnectTokenDialog, CiProviderChoice, ConnectedAccount>(ConnectTokenDialog, { data: p, maxWidth: '36rem' });
    const connected = await firstValueFrom(ref.closed);
    if (!connected) return;
    this.notifier.status($localize`:@@ci-accounts.pasted:Your account ${connected.login}:login: is connected for this sign-in.`);
    await this.load();
    void this.offer.reload();
  }

  protected async disconnect(a: ConnectedAccount): Promise<void> {
    const ref = this.dialog.open<DisconnectAccountDialog, DisconnectData, boolean>(DisconnectAccountDialog, {
      data: { account: a, admin: false, run: () => this.api.disconnectOwn(a.id) },
      maxWidth: '36rem',
    });
    if (!(await firstValueFrom(ref.closed))) return;
    this.notifier.status($localize`:@@ci-accounts.disconnected:${a.login}:login: is disconnected.`);
    await this.load();
    void this.offer.reload();
  }
}
