import { Component, computed, effect, inject, input, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PermissionPolicy, PolicyApi } from '../../api/authz-api';
import { SessionStore } from '../../core/session-store';
import { PagedResource } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { IdList } from '../../shared/ui/id-list';
import { NoValue } from '../../shared/ui/no-value';
import { RowDescription } from '../../shared/ui/row-description';
import { InertPolicyMark } from '../permissions/inert-policy-mark';
import { policyActions, principalSummary } from '../permissions/policy-list';
import { ProjectNeeds, createState } from './project-access';

/**
 * The permission policies of a project (R-UI-041, R-AUTHZ-026): the policies that carry the project's
 * key, with the editor of the permissions area opened in the project's context. Creating one needs
 * `policies:write` or the role Owner in the project. A delegated manager (R-AUTHZ-025) is listed the policies it manages.
 */
@Component({
  selector: 'quader-project-policies',
  imports: [RouterLink, DataTable, IdList, InertPolicyMark, NoValue, ProjectNeeds, RowDescription],
  template: `
    <!-- A delegated manager changes the entries of its policies: "read only" would be wrong for it (R-AUTHZ-025). -->
    @if (!delegate()) {
      <quader-project-needs id="needs-project-policies" [state]="state()" capability="policies:write" />
    }

    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="list.loaded()"
      [loading]="list.loading()"
      loadingText="Loading the policies."
      i18n-loadingText="@@policies.list.loading"
      [error]="list.error()"
      [empty]="list.items().length === 0"
      i18n-emptyText="@@project-policies.empty"
      emptyText="The project has no permission policy yet."
      [hasMore]="list.hasMore()"
      (more)="list.more()"
      (retry)="list.reload()"
    >
      @if (state() === 'enabled') {
        <a emptyAction class="btn btn-default" [routerLink]="['/projects', project(), 'policies', 'new']" i18n="@@project-policies.create"
          >Create policy</a
        >
      }
      @for (p of list.items(); track p.name) {
        <tr>
          <th scope="row">
            <span class="name-line">
              <a [routerLink]="['/projects', project(), 'policies', p.name]" translate="no">{{ p.name }}</a>
              @if (p.inert) {
                <quader-inert-policy-mark />
              }
            </span>
            @if (delegate()) {
              <div class="managed" i18n="@@project-policies.you-manage">You manage the entries</div>
            }
          </th>
          <td><quader-row-description [text]="p.description" [of]="p.name" /></td>
          <td>{{ principalSummary(p) }}</td>
          <td translate="no">
            @let actions = policyActions(p);
            @if (actions.length > 0) {
              <quader-id-list [ids]="actions" />
            } @else {
              <quader-no-value />
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .managed {
      font-weight: 400;
      color: var(--quader-text-muted);
    }
  `,
})
export class ProjectPolicies {
  readonly project = input.required<string>();

  private readonly api = inject(PolicyApi);
  private readonly session = inject(SessionStore);

  protected readonly list = new PagedResource<PermissionPolicy>((p) => p.name);
  /** Whether the caller may create a policy here; the page's header offers it (Q-UI-307). */
  readonly state = computed(() => createState(this.session, this.project(), 'policies:write'));
  /**
   * The caller reads the list as a delegated manager (R-AUTHZ-025): no full writer or reader, and the API answers it the policies it
   * manages, each of which says so under its name.
   */
  protected readonly delegate = computed(
    () =>
      !this.session.has('policies:read') && !this.session.isOwnerOf(this.project()) && this.session.managesPolicy(this.project()),
  );
  protected readonly principalSummary = principalSummary;
  protected readonly policyActions = policyActions;
  protected readonly caption = $localize`:@@project-policies.caption:Permission policies of the project`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@project-policies.col.name:Name` },
    { id: 'description', label: $localize`:@@project-policies.col.description:Description` },
    { id: 'principals', label: $localize`:@@project-policies.col.principals:Principals` },
    { id: 'actions', label: $localize`:@@project-policies.col.actions:Actions` },
  ];

  constructor() {
    effect(() => {
      const project = this.project();
      untracked(() => void this.list.start(this.api.list({ project, sort: 'name' })));
    });
  }
}
