import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { ActivatedRoute, Router } from '@angular/router';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { ApiError } from '../../api/problem';
import { CiAccountsOffer } from '../../core/ci-accounts-offer';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { howConnected, providerLabel, providerMay } from '../../shared/ci-account-words';
import { CiConnect } from '../../shared/ci-connect';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { Busy } from '../../shared/ui/busy';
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
  imports: [Busy, DataTable, ErrorNotice, PageHeader, TimePipe],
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
            <span>{{ label(a).name }}</span>
            @if (label(a).host; as host) {
              <span class="secondary" translate="no">{{ host }}</span>
            }
            <span class="secondary" translate="no">{{ a.login }}</span>
          </th>
          <td>
            {{ how(a.how) }}
            <span class="secondary">{{ may(a.kind) }}</span>
          </td>
          <td>
            @if (a.activeUntil) {
              <span class="badge ok"><span class="material-icons" aria-hidden="true">check_circle</span><ng-container i18n="@@ci-accounts.active">Active</ng-container></span>
              <span class="secondary"><ng-container i18n="@@ci-accounts.until">until</ng-container>&ngsp;<time [attr.datetime]="a.activeUntil">{{ a.activeUntil | time }}</time></span>
            } @else {
              <span class="no-time muted" i18n="@@ci-accounts.idle">Connects when you browse</span>
            }
          </td>
          <td>
            <time [attr.datetime]="a.connectedAt">{{ a.connectedAt | time }}</time>
            @if (a.lastUsedAt) {
              <span class="secondary"><ng-container i18n="@@ci-accounts.used">Last used</ng-container>&ngsp;<time [attr.datetime]="a.lastUsedAt">{{ a.lastUsedAt | time }}</time></span>
            } @else {
              <span class="secondary" i18n="@@ci-accounts.never">Never used</span>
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

    <!-- The connections to connect at, a list like the one above: the provider, its address only where the name does not say it,
         how the account is connected, and Connect at the row's end as Disconnect above, both quiet buttons with their word as the
         token and session lists' Revoke and End. -->
    <section class="connect" aria-labelledby="connect-heading">
      <h2 id="connect-heading" i18n="@@ci-accounts.connect-heading">Connect an account</h2>
      <quader-data-table
        [caption]="connectCaption"
        [columns]="connectColumns"
        [empty]="offer.providers().length === 0"
        emptyText="No CI provider is registered. An administrator registers them in the Helm configuration."
        i18n-emptyText="@@ci-accounts.no-providers"
      >
        @for (p of offer.providers(); track p.name) {
          <tr>
            <th scope="row">
              <span>{{ label(p).name }}</span>
              @if (label(p).host; as host) {
                <span class="secondary" translate="no">{{ host }}</span>
              }
            </th>
            <td>
              {{ connectWith(p) }}
              <span class="secondary">{{ may(p.kind) }}</span>
            </td>
            <td class="actions">
              @if (p.startUrl) {
                <button class="btn btn-tertiary" type="button" quaderBusy (click)="connect(p)" data-testid="connect-app">
                  <ng-container i18n="@@ci-accounts.connect">Connect</ng-container>
                  <span class="visually-hidden"> {{ label(p).name }}</span>
                </button>
              } @else {
                <button class="btn btn-tertiary" type="button" (click)="paste(p)" data-testid="connect-token">
                  <ng-container i18n="@@ci-accounts.connect">Connect</ng-container>
                  <span class="visually-hidden"> {{ label(p).name }}</span>
                </button>
              }
            </td>
          </tr>
        }
      </quader-data-table>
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
    /* A cell's second line as Upstream registries set it (upstream.scss): muted, a space below the first. */
    :is(th, td) > .secondary {
      margin-block-start: var(--quader-space-2);
      overflow-wrap: anywhere;
      white-space: normal;
    }
    .connect {
      margin-block-start: var(--quader-space-8);
    }
    .connect h2 {
      font-size: 1rem;
      margin-block: 0 var(--quader-space-3);
    }
  `,
})
export class ConnectedAccounts {
  protected readonly heading = $localize`:@@ci-accounts.heading:Connected accounts`;
  protected readonly caption = $localize`:@@ci-accounts.caption:Your accounts at CI providers`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'account', label: $localize`:@@ci-accounts.col.account:Account`, width: '11rem' },
    { id: 'how', label: $localize`:@@ci-accounts.col.how:Connected through`, width: '13rem' },
    { id: 'state', label: $localize`:@@ci-accounts.col.state:Access`, width: '11rem' },
    { id: 'connected', label: $localize`:@@ci-accounts.col.connected:Connected`, width: '12rem' },
    { id: 'actions', label: $localize`:@@ci-accounts.col.actions:Actions`, hideLabel: true, width: '9rem' },
  ];
  protected readonly connectCaption = $localize`:@@ci-accounts.connect-caption:CI providers you can connect an account at`;
  protected readonly connectColumns: readonly TableColumn[] = [
    { id: 'provider', label: $localize`:@@ci-accounts.col.provider:Provider`, width: '11rem' },
    { id: 'with', label: $localize`:@@ci-accounts.col.with:Connects through`, width: '24rem' },
    { id: 'actions', label: $localize`:@@ci-accounts.col.connect-actions:Actions`, hideLabel: true, width: '9rem' },
  ];

  private readonly api = inject(CiAccountsApi);
  private readonly connecting = inject(CiConnect);
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly query = inject(ActivatedRoute).snapshot.queryParamMap;
  protected readonly offer = inject(CiAccountsOffer);

  protected readonly accounts = signal<readonly ConnectedAccount[]>([]);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  protected readonly may = providerMay;
  protected readonly label = (x: { kind?: string | null; webUrl?: string | null }): { name: string; host: string | null } =>
    providerLabel(x.kind, x.webUrl);
  protected readonly connectWith = (p: CiProviderChoice): string =>
    p.startUrl ? $localize`:@@ci-accounts.with-app:Its app` : $localize`:@@ci-accounts.with-token:A token you paste`;
  protected readonly how = howConnected;

  /** What the connect that returned here ended with (`?connect=<outcome>&provider=<name>`). */
  protected readonly outcome = computed(() => {
    const result = this.query.get('connect');
    const name = this.query.get('provider') ?? '';
    // The connection by its label (GitHub, GitLab · gitlab.example.com), its name of the values until the offer is read.
    const known = this.offer.providers().find((p) => p.name === name);
    const l = known ? providerLabel(known.kind, known.webUrl) : null;
    const provider = l ? (l.host ? `${l.name} · ${l.host}` : l.name) : name;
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
    // Connecting and disconnecting are asked from the provider's or the account's row (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('connectOwnCiAccount', () => rowConfirmation('provider'), destroyed);
    forms.registerOpener('disconnectOwnCiAccount', () => rowConfirmation('connected account'), destroyed);
    // The outcome is shown once: a reload of the page does not repeat it.
    if (this.query.has('connect')) void inject(Router).navigate([], { queryParams: {}, replaceUrl: true });
    void this.offer.load();
    live({ reload: () => this.load(true), every: () => LIVE_SLOW_MS });
    void this.load();
  }

  protected connect(p: CiProviderChoice): Promise<void> {
    return this.connecting.start(p, RETURN_TO);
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
    const ref = this.dialog.open<ConnectTokenDialog, CiProviderChoice, ConnectedAccount>(ConnectTokenDialog, { data: p });
    const connected = await firstValueFrom(ref.closed);
    if (!connected) return;
    this.notifier.status($localize`:@@ci-accounts.pasted:Your account ${connected.login}:login: is connected for this sign-in.`);
    await this.load();
    void this.offer.reload();
  }

  protected async disconnect(a: ConnectedAccount): Promise<void> {
    const ref = this.dialog.open<DisconnectAccountDialog, DisconnectData, boolean>(DisconnectAccountDialog, {
      data: { account: a, admin: false, run: () => this.api.disconnectOwn(a.id) },
    });
    if (!(await firstValueFrom(ref.closed))) return;
    this.notifier.status($localize`:@@ci-accounts.disconnected:${a.login}:login: is disconnected.`);
    await this.load();
    void this.offer.reload();
  }
}
