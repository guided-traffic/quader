import { TimePipe } from '../../shared/time-pipe';
import { Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CiApi, CiIssuer } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { SessionStore } from '../../core/session-store';
import { Needs } from '../../shared/access/needs';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { ErrorNotice } from '../../shared/error-notice';
import { ciKeyErrorText } from './ci-common';

/**
 * The CI issuers (R-UI-035), the tab Issuers of the CI view (R-UI-279): name, kind, issuer URL, audiences, the number of mappings, the state of the
 * signing keys (the last fetch or the error) and the source. An issuer declared in the system
 * configuration says so (Q-CI-16) and cannot be edited here. The list is short and complete, so it
 * has no filter and no paging.
 */
@Component({
  selector: 'quader-ci-issuer-list',
  imports: [TimePipe, RouterLink, ErrorNotice, DataTable, Needs],
  template: `
    <!-- The tab Issuers of the CI view (R-UI-279): the page's heading is the view's. -->
    <div class="toolbar">
      @if (session.has('ci:write')) {
        <a class="btn btn-confirm" routerLink="/admin/ci/new" i18n="@@ci.issuers.add">New issuer</a>
      } @else {
        <button class="btn btn-confirm" type="button" disabled aria-describedby="needs-ci-issuers" i18n="@@ci.issuers.add">New issuer</button>
      }
    </div>
    <quader-needs id="needs-ci-issuers" capability="ci:write" />
    <p class="hint" i18n="@@ci.issuers.hint">
      A CI issuer is a CI system (GitLab, GitHub Actions, Bitbucket Pipelines or another) whose jobs may exchange their ID token for a short-lived Quader token. Mappings decide what a job receives.
    </p>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="loaded()"
      [loading]="loading() && !error()"
      loadingText="Loading the issuers."
      i18n-loadingText="@@ci.issuers.loading"
      [empty]="issuers().length === 0"
      i18n-emptyText="@@ci.issuers.empty"
      emptyText="There is no CI issuer yet."
    >
      @for (i of issuers(); track i.name) {
        <tr>
          <th scope="row">
            <span class="name-line">
              <a [routerLink]="['/admin/ci', i.name]" translate="no">{{ i.name }}</a>
              @if (!i.enabled) {
                <span class="badge"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.issuers.disabled">Disabled</ng-container></span>
              }
            </span>
          </th>
          <td translate="no">{{ i.kind }}</td>
          <td translate="no" class="wrap">{{ i.issuer }}</td>
          <!-- One audience to a line; the first on the cell's first line, so that a stacked row's "Audiences" stands beside it
               (Q-UI-762). -->
          <td translate="no" class="wrap">
            @for (a of i.allowedAudiences; track a; let last = $last) {
              <span>{{ a }}</span>
              @if (!last) {
                <br />
              }
            }
          </td>
          <td>
            @if (i.availableToProjects) {
              <ng-container i18n="@@ci.issuers.available">Available</ng-container>
            } @else {
              <span class="muted" i18n="@@ci.issuers.not-available">Not available</span>
            }
          </td>
          <td class="num">{{ i.mappingCount ?? 0 }}</td>
          <td>
            @if (i.keys?.lastError) {
              <span class="bad"><span class="material-icons" aria-hidden="true">error</span><ng-container i18n="@@ci.keys.failed">Fetch failed</ng-container></span>
              <div class="muted detail">{{ keyError(i.keys!.lastError) }}</div>
            } @else if (i.keys?.fetchedAt) {
              <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span><ng-container i18n="@@ci.keys.usable">{{ i.keys!.usable }} usable</ng-container></span>
              <div class="muted detail"><ng-container i18n="@@ci.keys.fetched">fetched</ng-container> {{ i.keys!.fetchedAt | time }}</div>
            } @else {
              <span class="badge"><span class="material-icons" aria-hidden="true">schedule</span><ng-container i18n="@@ci.keys.none">Not fetched yet</ng-container></span>
            }
          </td>
          <td>
            @if (i.source === 'configuration') {
              <span class="badge"><span class="material-icons" aria-hidden="true">lock</span><ng-container i18n="@@ci.source.configuration">Helm configuration</ng-container></span>
            } @else {
              <span class="badge"><ng-container i18n="@@ci.source.api">API</ng-container></span>
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    td.wrap {
      overflow-wrap: anywhere;
      max-inline-size: 18rem;
    }
    .detail {
      max-inline-size: 16rem;
      overflow-wrap: anywhere;
      font-size: var(--quader-text-muted-size);
    }
  `,
})
export class IssuerList {
  private readonly api = inject(CiApi);
  protected readonly keyError = ciKeyErrorText;
  protected readonly session = inject(SessionStore);

  protected readonly issuers = signal<readonly CiIssuer[]>([]);
  protected readonly loaded = signal(false);
  protected readonly loading = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  protected readonly caption = $localize`:@@ci.issuers.caption:CI issuers`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@ci.issuers.col.name:Name` },
    { id: 'kind', label: $localize`:@@ci.issuers.col.kind:Kind` },
    { id: 'issuer', label: $localize`:@@ci.issuers.col.issuer:Issuer URL` },
    { id: 'audiences', label: $localize`:@@ci.issuers.col.audiences:Audiences` },
    {
      id: 'projects',
      label: $localize`:@@ci.issuers.col.projects:Projects`,
      help: $localize`:@@ci.issuers.col.projects-help:Whether the Owners of projects may choose the issuer for the mappings of their project. Set it in the issuer's settings.`,
    },
    { id: 'mappings', label: $localize`:@@ci.issuers.col.mappings:Mappings`, numeric: true },
    { id: 'keys', label: $localize`:@@ci.issuers.col.keys:Signing keys` },
    { id: 'source', label: $localize`:@@ci.issuers.col.source:Source`, help: $localize`:@@ci.issuers.col.source-help:An issuer of the Helm configuration is changed there, not here.` },
  ];

  constructor() {
    void this.load();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      this.issuers.set(await this.api.listIssuers());
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }
}
