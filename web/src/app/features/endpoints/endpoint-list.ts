import { Component, computed, inject, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Endpoint, EndpointsApi } from '../../api/endpoints-api';
import { DataTable, SortableColumn, TableSort } from '../../shared/ui/data-table';
import { IdList } from '../../shared/ui/id-list';
import { NoValue } from '../../shared/ui/no-value';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { PageHeader } from '../../shared/ui/page-header';

/**
 * The endpoint list (R-EP-017): name, base URL, hosts, surface, exposure mode, rule count and pool.
 * An endpoint that is no longer configured but still has rules is flagged "inert": its rules have
 * no effect and can only be read and deleted. The API answers the whole list in one call, so the
 * sortable columns (name, rule count) sort in the browser, which is exact.
 */
@Component({
  selector: 'quader-endpoint-list',
  imports: [PageHeader, RouterLink, DataTable, IdList, NoValue],
  template: `
    <!-- The sentence under the title is the header's, as on every page (Q-UI-569). -->
    <quader-page-header heading="Endpoints" i18n-heading="@@ep.list.heading" [description]="hint" />

    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [sort]="sort()"
      (sortChange)="sort.set($event)"
      [loaded]="valueOf(endpoints) !== undefined"
      [loading]="endpoints.isLoading()"
      loadingText="Loading the endpoints."
      i18n-loadingText="@@ep.list.loading"
      [error]="failure()"
      [empty]="rows().length === 0"
      i18n-emptyText="@@ep.list.empty"
      emptyText="There is no endpoint yet."
      (retry)="failure.retry()"
    >
      @for (e of rows(); track e.name) {
        <tr>
          <th scope="row">
            <span class="name-line">
              <a [routerLink]="['/admin/endpoints', e.name]" translate="no">{{ e.name }}</a>
              @if (e.inert) {
                <span class="badge warn" i18n="@@ep.badge.inert">Not configured</span>
              }
            </span>
          </th>
          @if (e.configuration; as c) {
            <td translate="no"><span class="ellipsis" [attr.title]="c.baseUrl">{{ c.baseUrl }}</span></td>
            <td translate="no"><span class="ellipsis" [attr.title]="c.hosts.join(', ')">{{ c.hosts.join(', ') }}</span></td>
            <td translate="no"><quader-id-list [ids]="c.surface" /></td>
            <td>
              @if (c.exposure === 'all') {
                <span class="warn"
                  ><span class="material-icons" aria-hidden="true">warning</span
                  ><ng-container i18n="@@ep.mode.all">all (rules have no effect)</ng-container></span
                >
              } @else {
                <span i18n="@@ep.mode.rules">rules</span>
              }
            </td>
            <td class="num">{{ e.ruleCount }} ({{ e.enabledRuleCount }})</td>
            <td translate="no">
              @if (c.pool; as pool) {
                {{ pool }}
              } @else {
                <quader-no-value />
              }
            </td>
          } @else {
            <td colspan="4">
              <span i18n="@@ep.inert.text"
                >{e.ruleCount, plural, =1 {No longer configured:&nbsp;1&nbsp;rule without effect.} other {No longer configured:&nbsp;{{ e.ruleCount }}&nbsp;rules without effect.}}</span
              >
            </td>
            <td class="num">{{ e.ruleCount }} ({{ e.enabledRuleCount }})</td>
            <td><quader-no-value /></td>
          }
        </tr>
      }
    </quader-data-table>
  `,
})
export class EndpointList {
  protected readonly valueOf = valueOf;
  private readonly api = inject(EndpointsApi);

  protected readonly endpoints = resource({ loader: () => this.api.list() });
  /** The list's failure, kept while it reads again (R-UI-216). */
  protected readonly failure = failureOf(this.endpoints);

  protected readonly sort = signal<TableSort<'name' | 'rules'>>({ column: 'name', direction: 'asc' });
  protected readonly caption = $localize`:@@ep.list.caption:Endpoints`;
  protected readonly hint = $localize`:@@ep.list.hint:Endpoints come from the Helm configuration. Exposure rules decide what an endpoint in mode "rules" makes retrievable.`;
  protected readonly columns: readonly SortableColumn<'name' | 'rules'>[] = [
    { id: 'name', label: $localize`:@@ep.col.name:Name`, sortable: true },
    { id: 'baseUrl', label: $localize`:@@ep.col.base-url:Base URL` },
    { id: 'hosts', label: $localize`:@@ep.col.hosts:Hosts` },
    {
      id: 'surface',
      label: $localize`:@@ep.col.surface:Surface`,
      help: $localize`:@@ep.help.surface:Which parts of Quader this endpoint serves: the web interface, the management API, the CI token exchange, package clients and file downloads.`,
    },
    {
      id: 'mode',
      label: $localize`:@@ep.col.mode:Exposure`,
      help: $localize`:@@ep.help.mode:In mode "all" the endpoint serves every repository its surface allows; in mode "rules" only what its exposure rules select.`,
    },
    { id: 'rules', label: $localize`:@@ep.col.rules:Rules (enabled)`, sortable: true, numeric: true },
    { id: 'pool', label: $localize`:@@ep.col.pool:Pool` },
  ];

  /** The list in the chosen order; the whole list is loaded, so sorting here is exact. */
  protected readonly rows = computed<readonly Endpoint[]>(() => {
    const list = valueOf(this.endpoints) ?? [];
    const { column, direction } = this.sort();
    const factor = direction === 'asc' ? 1 : -1;
    return [...list].sort((a, b) =>
      column === 'rules' ? factor * (a.ruleCount - b.ruleCount) : factor * a.name.localeCompare(b.name),
    );
  });
}
