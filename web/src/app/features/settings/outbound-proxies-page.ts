import { ChangeDetectionStrategy, Component, computed, inject, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { OutboundProxiesApi, OutboundProxyScope } from '../../api/outbound-proxies-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { EmptyState } from '../../shared/ui/empty-state';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';

/** The words of a scope a proxy is the default for, in the list and in the editor. */
export function scopeWord(s: OutboundProxyScope): string {
  return s === 'repositories'
    ? $localize`:@@proxies.scope.repositories:Remote repositories`
    : $localize`:@@proxies.scope.system:Everything else`;
}

/**
 * **Settings › Outbound proxies** of the admin area (repositories-and-proxy.md R-REPO-037, Q-UI-2080): every named proxy with its
 * address, the scopes it is the default for and how many remote repositories name it; **New outbound proxy** for a holder of
 * `settings:write`. A proxy's name opens its editor. Live (R-UI-213): another administrator may change one meanwhile.
 */
@Component({
  selector: 'quader-outbound-proxies-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, EmptyState, ErrorNotice, Loading, PageHeader, RouterLink],
  template: `
    <quader-page-header i18n-heading="@@proxies.heading" heading="Outbound proxies" [description]="description">
      @if (canWrite()) {
        <ng-container actions>
          <a class="btn btn-confirm" routerLink="/admin/settings/outbound-proxies/new" i18n="@@proxies.new">New outbound proxy</a>
        </ng-container>
      }
    </quader-page-header>
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (proxies(); as list) {
      @if (list.length === 0) {
        <quader-empty-state [text]="emptyText" />
      } @else {
        <quader-data-table class="outbound-proxies" [caption]="caption" [columns]="columns" [empty]="false">
          @for (p of list; track p.name) {
            <tr>
              <th scope="row" class="wrap-name">
                <a [routerLink]="['/admin/settings/outbound-proxies', p.name]" translate="no">{{ p.name }}</a>
              </th>
              <td class="wrap-name"><code translate="no">{{ p.proxyUrl }}</code></td>
              <td>
                @for (s of p.defaultScopes; track s; let last = $last) {
                  {{ scope(s) }}@if (!last) {
                    <br />
                  }
                } @empty {
                  <span class="muted" i18n="@@proxies.default-none">None</span>
                }
              </td>
              <td class="num">{{ p.repositories.length }}</td>
            </tr>
          }
        </quader-data-table>
      }
    } @else {
      <quader-loading size="page" i18n="@@proxies.loading">Loading the outbound proxies.</quader-loading>
    }
  `,
})
export class OutboundProxiesPage {
  private readonly api = inject(OutboundProxiesApi);
  private readonly session = inject(SessionStore);

  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly read = resource({ loader: () => this.api.list() });
  protected readonly proxies = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);

  protected readonly description = $localize`:@@proxies.description:The HTTP proxies Quader reaches the internet through. Without one, Quader connects directly.`;
  protected readonly caption = $localize`:@@proxies.caption:Outbound proxies`;
  protected readonly emptyText = $localize`:@@proxies.empty:No outbound proxy yet: Quader connects directly.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@proxies.col.name:Name` },
    // The address is the longest value and takes what the others leave (Q-UI-330); the name keeps its natural width.
    { id: 'address', label: $localize`:@@proxies.col.address:Address`, prefer: true },
    {
      id: 'defaults',
      label: $localize`:@@proxies.col.defaults:Default for`,
      help: $localize`:@@proxies.col.defaults-help:What uses the proxy without naming it: remote repositories that keep the installation default, or everything else Quader fetches, such as vulnerability data and sign-in keys.`,
    },
    {
      id: 'repositories',
      label: $localize`:@@proxies.col.repositories:Repositories`,
      numeric: true,
      help: $localize`:@@proxies.col.repositories-help:How many remote repositories name this proxy in their upstream details.`,
    },
  ];

  protected scope(s: OutboundProxyScope): string {
    return scopeWord(s);
  }

  constructor() {
    live({ reload: () => refreshResource(this.read, () => this.api.list()), every: () => LIVE_SLOW_MS });
  }
}
