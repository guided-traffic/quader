import { Component, inject, signal } from '@angular/core';
import { CiAccountsApi, CiProvider } from '../../api/ci-accounts-api';
import { ApiError } from '../../api/problem';
import { providerName } from '../../shared/ci-account-words';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';

/**
 * The provider connections (R-CI-037, Q-CI-80), the tab Provider connections of the CI view (R-UI-279): the apps registered at CI providers so users can connect their accounts and pick
 * pipelines there (R-UI-280). Declared in the Helm configuration (`ci.providers`) and read-only here; each with the callback URL the
 * administrator registers at the provider and how many accounts users connected. The client secret is never shown.
 */
@Component({
  selector: 'quader-ci-provider-list',
  imports: [CopyButton, DataTable, ErrorNotice],
  template: `
    <!-- The tab Provider connections of the CI view (R-UI-279): the page's heading is the view's. -->
    <p class="source">
      <span class="badge"><span class="material-icons" aria-hidden="true">lock</span><ng-container i18n="@@ci.source.configuration">Helm configuration</ng-container></span>
    </p>
    <p class="hint" i18n="@@ci.providers.hint">
      Apps registered at CI providers, so users can connect their accounts there and pick pipelines in the mapping editor. They are declared
      in the Helm configuration; register each app's callback URL at its provider.
    </p>
    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="loaded()"
      [loading]="!loaded() && !error()"
      loadingText="Loading the provider connections."
      i18n-loadingText="@@ci.providers.loading"
      [empty]="providers().length === 0"
      emptyText="No provider connection is declared in the Helm configuration."
      i18n-emptyText="@@ci.providers.empty"
    >
      @for (p of providers(); track p.name) {
        <tr>
          <th scope="row">
            <span class="block" translate="no">{{ p.name }}</span>
            <span class="secondary">{{ kind(p.kind) }}</span>
          </th>
          <td translate="no" class="wrap">{{ p.webUrl }}</td>
          <td>
            @if (p.connect === 'app') {
              <ng-container i18n="@@ci.providers.app">App</ng-container>
              <code class="secondary client" translate="no" data-not-hash>{{ p.clientId }}</code>
            } @else {
              <ng-container i18n="@@ci.providers.token">Pasted token</ng-container>
            }
          </td>
          <td class="wrap">
            @if (p.connect === 'app') {
              <!-- The button beside the address's first line: a long address wraps under itself, never under the button. -->
              <span class="callback">
                <code translate="no">{{ p.callbackUrl }}</code>
                <quader-copy-button class="on-line" [value]="p.callbackUrl" [quiet]="true" label="Copy the callback URL" i18n-label="@@ci.providers.copy" />
              </span>
            } @else {
              <span class="muted">–</span>
            }
          </td>
          <td class="num">{{ p.accounts }}</td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .wrap,
    code {
      overflow-wrap: anywhere;
    }
    .block {
      display: block;
    }
    /* A cell's second line as Upstream registries set it (upstream.scss): muted, a space below the first. */
    :is(th, td) > .secondary {
      margin-block-start: var(--quader-space-2);
    }
    .callback {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .callback code {
      min-inline-size: 0;
    }
  `,
})
export class ProviderList {
  private readonly api = inject(CiAccountsApi);
  protected readonly providers = signal<readonly CiProvider[]>([]);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly kind = providerName;
  protected readonly caption = $localize`:@@ci.providers.caption:Provider connections`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@ci.providers.col.name:Name`, width: '8rem' },
    { id: 'address', label: $localize`:@@ci.providers.col.address:Address`, width: '11rem' },
    { id: 'connect', label: $localize`:@@ci.providers.col.connect:Users connect with`, width: '9rem' },
    { id: 'callback', label: $localize`:@@ci.providers.col.callback:Callback URL`, width: '16rem' },
    { id: 'accounts', label: $localize`:@@ci.providers.col.accounts:Accounts`, numeric: true, width: '5rem' },
  ];

  constructor() {
    void this.load();
  }

  protected async load(): Promise<void> {
    try {
      this.providers.set(await this.api.providers());
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }
}
