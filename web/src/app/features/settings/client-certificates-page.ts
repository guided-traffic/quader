import { ChangeDetectionStrategy, Component, computed, inject, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ClientCertificate, ClientCertificatesApi } from '../../api/client-certificates-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { signingDaysLeft, signingValidity } from '../../shared/signatures/signing-words';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { EmptyState } from '../../shared/ui/empty-state';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';

/** Whether a certificate has ended, ends within 14 days, or is valid beyond: the list's and the certificate page's mark. */
export function certificateValidity(c: Pick<ClientCertificate, 'notAfter'>, now: number): 'expired' | 'soon' | 'ok' {
  return signingValidity(c, now);
}

/** Whole days until the certificate's end, rounded up. */
export function certificateDaysLeft(c: Pick<ClientCertificate, 'notAfter'>, now: number): number {
  return signingDaysLeft(c, now);
}

/**
 * **Settings › Client certificates** of the admin area (repositories-and-proxy.md R-REPO-034, Q-UI-2102): every client certificate a
 * remote repository can present to its upstream, by name, with the end of its validity, marked when it has ended or ends within 14 days,
 * and how many remote repositories name it; **New client certificate** for a holder of `settings:write`. A certificate's name opens its
 * page. Live (R-UI-213): another administrator may store or delete one meanwhile.
 */
@Component({
  selector: 'quader-client-certificates-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, EmptyState, ErrorNotice, Loading, PageHeader, RouterLink, TimePipe],
  template: `
    <quader-page-header i18n-heading="@@clientcerts.heading" heading="Client certificates" [description]="description">
      @if (canWrite()) {
        <ng-container actions>
          <a class="btn btn-confirm" routerLink="/admin/settings/client-certificates/new" i18n="@@clientcerts.new">New client certificate</a>
        </ng-container>
      }
    </quader-page-header>
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (certificates(); as list) {
      @if (list.length === 0) {
        <quader-empty-state [text]="emptyText" />
      } @else {
        <quader-data-table class="client-certificates" [caption]="caption" [columns]="columns" [empty]="false">
          @for (c of list; track c.name) {
            <tr>
              <th scope="row" class="wrap-name">
                <a [routerLink]="['/admin/settings/client-certificates', c.name]" translate="no">{{ c.name }}</a>
              </th>
              <td>
                <time [attr.datetime]="c.notAfter">{{ c.notAfter | time: 'date' }}</time>
                @switch (validity(c)) {
                  @case ('expired') {
                    &ngsp;<span class="badge bad"
                      ><span class="material-icons" aria-hidden="true">error</span><ng-container i18n="@@clientcerts.expired">expired</ng-container></span
                    >
                  }
                  @case ('soon') {
                    &ngsp;<span class="badge warn"
                      ><span class="material-icons" aria-hidden="true">schedule</span
                      ><ng-container i18n="@@clientcerts.expires-in">{daysLeft(c), plural, =1 {expires in 1&nbsp;day} other {expires in {{ daysLeft(c) }}&nbsp;days}}</ng-container></span
                    >
                  }
                }
              </td>
              <td class="num">{{ c.repositories.length }}</td>
            </tr>
          }
        </quader-data-table>
      }
    } @else {
      <quader-loading size="page" i18n="@@clientcerts.loading">Loading the client certificates.</quader-loading>
    }
  `,
})
export class ClientCertificatesPage {
  private readonly api = inject(ClientCertificatesApi);
  private readonly session = inject(SessionStore);
  private readonly now = signal(Date.now());

  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly read = resource({ loader: () => this.api.list() });
  protected readonly certificates = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);

  protected readonly description = $localize`:@@clientcerts.description:The certificates a remote repository can present to an upstream that asks who connects. Each remote names its own in its upstream details.`;
  protected readonly caption = $localize`:@@clientcerts.caption:Client certificates`;
  protected readonly emptyText = $localize`:@@clientcerts.empty:No client certificate yet.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@clientcerts.col.name:Name`, prefer: true },
    { id: 'until', label: $localize`:@@clientcerts.col.until:Valid until` },
    {
      id: 'repositories',
      label: $localize`:@@clientcerts.col.repositories:Repositories`,
      numeric: true,
      help: $localize`:@@clientcerts.col.repositories-help:How many remote repositories name this certificate in their upstream details.`,
    },
  ];

  protected validity(c: ClientCertificate): 'expired' | 'soon' | 'ok' {
    return certificateValidity(c, this.now());
  }

  protected daysLeft(c: ClientCertificate): number {
    return certificateDaysLeft(c, this.now());
  }

  constructor() {
    live({
      reload: () => {
        this.now.set(Date.now());
        return refreshResource(this.read, () => this.api.list());
      },
      every: () => LIVE_SLOW_MS,
    });
  }
}
