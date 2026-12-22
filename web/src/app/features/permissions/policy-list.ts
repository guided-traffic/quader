import { NoValue } from '../../shared/ui/no-value';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { PermissionPolicy, PolicyApi, PolicyFilters, PolicySort } from '../../api/authz-api';
import type { SortKey } from '../../api/types';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { Needs } from '../../shared/access/needs';
import { PagedResource } from '../../shared/paged-resource';
import { DataTable, SortableColumn, TableSort, sortValue } from '../../shared/ui/data-table';
import { IdList } from '../../shared/ui/id-list';
import { aroundValue } from '../../shared/value-list';
import { RowDescription } from '../../shared/ui/row-description';
import { FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { ProjectLink } from '../../shared/ui/project-link';
import { InertPolicyMark } from './inert-policy-mark';
import { expandActions } from './policy-model';
import { PrincipalField, choiceFromRef } from '../../shared/ui/principal-field';
import { PageHeader } from '../../shared/ui/page-header';

/** A policy's name is its own within its project only, so the list of every project's policies tells two apart by both (R-AUTHZ-026). */
const policyKey = (p: PermissionPolicy): string => `${p.project ?? ''}/${p.name}`;

/** "Users: 2, groups: 3": the entries of a policy by kind of principal (R-UI-027). */
export function principalSummary(policy: Pick<PermissionPolicy, 'entries'>): string {
  const count = { user: 0, group: 0, sa: 0 };
  for (const e of policy.entries) {
    if (e.principal.startsWith('user:')) count.user++;
    else if (e.principal.startsWith('group:')) count.group++;
    else if (e.principal.startsWith('sa:')) count.sa++;
  }
  const parts: string[] = [];
  if (count.user) parts.push($localize`:@@policies.sum.users:Users:\u00a0${count.user}:count:`);
  if (count.group) parts.push($localize`:@@policies.sum.groups:Groups:\u00a0${count.group}:count:`);
  if (count.sa) parts.push($localize`:@@policies.sum.sas:Service accounts:\u00a0${count.sa}:count:`);
  return parts.join(', ');
}

/** The union of the actions of all entries, in canonical order: a list of identifiers (`<quader-id-list>`, Q-UI-2348). */
export function policyActions(policy: Pick<PermissionPolicy, 'entries'>): string[] {
  return expandActions(policy.entries.flatMap((e) => e.actions));
}

/**
 * Permission policies (R-UI-027): name, project (mark and name), description, principal summary, resources summary and actions;
 * filters by principal, repository and project in the drawer, the ones that are set as chips beside **Filters** (Q-UI-420); the name column sorts
 * through the API's `sort` parameter; cursor paging. The `principal` query parameter
 * opens the list filtered.
 */
@Component({
  selector: 'quader-policy-list',
  imports: [PageHeader, RouterLink, DataTable, IdList, FilterPanel, InertPolicyMark, ListHead, Needs, NoValue, PrincipalField, ProjectLink, RowDescription, TextField],
  templateUrl: './policy-list.html',
  styleUrl: '../../shared/access/access.scss',
})
export class PolicyList {
  /** Query parameters, bound by the router's component input binding. */
  readonly principal = input<string | undefined>();
  readonly repository = input<string | undefined>();
  /** A project key: only the policies of that project (R-UI-041); the list is instance-wide without it (Q-UI-129). */
  readonly project = input<string | undefined>();

  private readonly api = inject(PolicyApi);
  private readonly route = inject(ActivatedRoute);
  protected readonly session = inject(SessionStore);

  protected readonly list = new PagedResource<PermissionPolicy>(policyKey);
  protected readonly principalFilter = signal('');
  protected readonly repositoryFilter = signal('');
  protected readonly projectFilter = signal('');
  protected readonly panelOpen = signal(false);
  /** The list is a project's (`/projects/<key>/policies`): the project is the route's and no filter. */
  protected readonly inProject = (): boolean => this.route.snapshot.paramMap.has('project');
  /** The project of a project's list: the filter by principal searches through its lookup (Q-AUTHZ-182). */
  protected readonly routeProject = (): string | null => this.route.snapshot.paramMap.get('project');
  /** The filter by principal is the shared field (R-UI-150): a user, a group or a service account. */
  protected readonly principalKinds = ['user', 'group', 'service_account'] as const;
  /** The filters the list shows now; the drawer's fields stage the next ones. */
  /** An empty list says there is no policy yet; a filter that finds none says so (Q-UI-565). */
  protected readonly noPolicy = $localize`:@@policies.empty-none:There is no policy yet.`;
  protected readonly noMatch = $localize`:@@policies.empty:No policy matches.`;
  protected readonly applied = signal<PolicyFilters>({});
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const f = this.applied();
    const out: ListChip[] = [];
    if (f.principal) out.push({ key: 'principal', label: $localize`:@@policies.principal:Principal`, value: choiceFromRef(f.principal).name });
    if (f.repository) out.push({ key: 'repository', label: $localize`:@@policies.repository:Repository`, value: f.repository });
    if (f.project && !this.inProject()) out.push({ key: 'project', label: $localize`:@@policies.project:Project`, value: f.project });
    return out;
  });
  protected readonly sort = signal<TableSort<SortKey<PolicySort>>>({ column: 'name', direction: 'asc' });
  protected readonly caption = $localize`:@@policies.caption:Permission policies`;
  protected readonly columns: readonly SortableColumn<SortKey<PolicySort>>[] = [
    { id: 'name', label: $localize`:@@policies.col.name:Name`, sortable: true },
    // A project's name keeps its words (R-UI-171): the cell's mark and name give the table no least width of their own, so the column
    // declares one, as every list with a column of projects does.
    {
      id: 'project',
      label: $localize`:@@policies.col.project:Project`,
      width: '10rem',
      help: $localize`:@@policies.help.project:The project a policy belongs to; a dash is a global policy. A project's policy grants on that project's repositories only.`,
    },
    { id: 'description', label: $localize`:@@policies.col.description:Description` },
    {
      id: 'principals',
      label: $localize`:@@policies.col.principals:Principals`,
      help: $localize`:@@policies.help.principals:Who the policy grants to, counted by kind: users, groups and service accounts.`,
    },
    {
      id: 'resources',
      label: $localize`:@@policies.col.resources:Repositories`,
      help: $localize`:@@policies.help.resources:The repository keys or patterns the policy covers. Open the policy to see which repositories they match now.`,
    },
    { id: 'actions', label: $localize`:@@policies.col.actions:Actions` },
  ];
  protected readonly principalSummary = principalSummary;
  protected readonly policyActions = policyActions;
  protected readonly policyKey = policyKey;

  constructor() {
    effect(() => {
      this.principalFilter.set(this.principal() ?? '');
      this.repositoryFilter.set(this.repository() ?? '');
      this.projectFilter.set(this.project() ?? '');
      untracked(() => void this.apply());
    });
  }

  protected async apply(): Promise<void> {
    const filters: PolicyFilters = {
      principal: this.principalFilter().trim() || undefined,
      repository: this.repositoryFilter().trim() || undefined,
      project: this.projectFilter().trim() || undefined,
      // Groups are expanded by the API unless told otherwise; the list shows policies that name
      // the principal or one of its groups, as the filter says.
    };
    this.applied.set(filters);
    await this.list.start(this.api.list({ ...filters, sort: sortValue(this.sort()) }));
  }

  protected sortBy(sort: TableSort<SortKey<PolicySort>>): void {
    this.sort.set(sort);
    void this.apply();
  }

  /** The drawer's fields back to the filters the list shows: it closed without **Apply**. */
  protected restage(): void {
    const f = this.applied();
    this.principalFilter.set(f.principal ?? '');
    this.repositoryFilter.set(f.repository ?? '');
    this.projectFilter.set(f.project ?? '');
  }

  protected removeChip(chip: ListChip): void {
    this.restage();
    if (chip.key === 'principal') this.principalFilter.set('');
    if (chip.key === 'repository') this.repositoryFilter.set('');
    if (chip.key === 'project') this.projectFilter.set('');
    void this.apply();
  }

  protected clear(): void {
    this.principalFilter.set('');
    this.repositoryFilter.set('');
    if (!this.inProject()) this.projectFilter.set('');
    void this.apply();
  }

  /** `/projects/<project>/policies/<name>` for a project's policy, `/admin/permissions/<name>` otherwise. */
  protected policyLink(p: PermissionPolicy): string[] {
    return p.project ? ['/projects', p.project, 'policies', p.name] : ['/admin/permissions', p.name];
  }

  /** The first three repositories as a list of identifiers (Q-UI-2348), and the words around it for the rest ("and 2 more"). */
  protected repositoryList(p: PermissionPolicy): { readonly ids: readonly string[]; readonly before: string; readonly after: string } {
    const repos = p.resources.repositories ?? [];
    if (repos.length <= 3) return { ids: repos, before: '', after: '' };
    const rest = repos.length - 3;
    const around = aroundValue((list) => $localize`:@@policies.sum.more:${list}:list: and ${rest}:count:\u00a0more`);
    return { ids: repos.slice(0, 3), before: around.before, after: around.stop + around.after };
  }
}
