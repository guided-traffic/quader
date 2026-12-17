import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CiApi, CiDelegation, CiProfile } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { formatDuration } from '../../shared/access/duration';
import { Needs } from '../../shared/access/needs';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Help } from '../../shared/ui/help';
import { IdList } from '../../shared/ui/id-list';
import { PrincipalLine } from '../../shared/ui/principal-line';
import { PrincipalChoice } from '../../shared/ui/principal-field';
import { IssuerProfileInput, profileOf } from './ci-profiles';
import { DelegationPin, delegateParts, displayPins } from './delegation-words';

/**
 * The **Delegations** tab of an issuer (R-UI-035, R-CI-023): one row per delegation of the issuer's mappings to a user or a group, with
 * its delegate, the IDs its mappings may pin, the repositories they may grant on, the actions, the lifetime bound and how many mappings it
 * holds. **New delegation** and each row's **Edit** lead to the form; **Delete** asks first and names the mappings it takes with it,
 * whose tokens are revoked.
 */
@Component({
  selector: 'quader-ci-delegation-list',
  imports: [Busy, CdkMenu, CdkMenuItem, CdkMenuTrigger, DataTable, ErrorNotice, Help, IdList, Needs, PrincipalLine, RouterLink],
  template: `
    <div class="toolbar">
      @if (writable()) {
        <a class="btn btn-confirm" [routerLink]="['/admin/ci', issuer(), 'delegations', 'new']" i18n="@@ci.delegations.add">New delegation</a>
      } @else {
        <button class="btn btn-confirm" type="button" disabled aria-describedby="needs-ci-delegations" i18n="@@ci.delegations.add-disabled">New delegation</button>
      }
    </div>
    <quader-needs id="needs-ci-delegations" capability="ci:write" />
    <p class="muted" i18n="@@ci.delegations.hint">
      A delegation lets a user or a group write the mappings of some CI repositories of this issuer, within the repositories, actions and lifetime it names.
    </p>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="loaded()"
      [loading]="loading() && !error()"
      loadingText="Loading the delegations."
      i18n-loadingText="@@ci.delegations.loading"
      [empty]="delegations().length === 0"
      i18n-emptyText="@@ci.delegations.empty"
      emptyText="No delegation. Only the administrators write the mappings of this issuer."
    >
      @for (d of delegations(); track d.id) {
        <tr>
          <th scope="row">
            @if (delegateOf(d); as who) {
              <quader-principal-line [choice]="who" />
            } @else {
              <span class="muted"
                ><span class="help-anchor" i18n="@@ci.delegations.no-delegate">No delegate</span
                ><quader-help [text]="noDelegateHelp" [about]="noDelegateName"
              /></span>
            }
            @if (d.description) {
              <div class="muted description" translate="no">{{ d.description }}</div>
            }
          </th>
          <td class="wrap" translate="no">
            @for (pin of pinsOf(d); track pin.kind) {
              <div>{{ pin.claim }}&ngsp;<quader-id-list [ids]="pin.ids" /></div>
            }
          </td>
          <td class="wrap" translate="no">
            @for (r of d.allowedRepositories; track r) {
              <div>{{ r }}</div>
            }
          </td>
          <td translate="no">
            @if (d.allowedActions.length > 0) {
              <quader-id-list [ids]="d.allowedActions" />
            }
          </td>
          <td class="num">{{ lifetime(d) }}</td>
          <td class="num">{{ d.mappingCount }}</td>
          <td class="actions">
            @if (writable()) {
              <button quaderBusy class="btn btn-tertiary btn-icon" type="button" [attr.aria-label]="actionsLabel(d)" [cdkMenuTriggerFor]="rowMenu">
                <span class="material-icons" aria-hidden="true">more_vert</span>
              </button>
              <ng-template #rowMenu>
                <div class="menu" cdkMenu>
                  <a class="menu-item" cdkMenuItem [routerLink]="['/admin/ci', issuer(), 'delegations', d.id]" i18n="@@ci.delegations.edit">Edit</a>
                  <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="remove(d)" i18n="@@ci.delegations.delete">Delete</button>
                </div>
              </ng-template>
            } @else {
              <a class="btn btn-tertiary" [routerLink]="['/admin/ci', issuer(), 'delegations', d.id]"
                ><ng-container i18n="@@ci.delegations.open">Open</ng-container><span class="visually-hidden">&ngsp;{{ nameOf(d) }}</span></a
              >
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    td.wrap {
      overflow-wrap: anywhere;
      min-inline-size: 10rem;
      max-inline-size: 22rem;
    }
    .description {
      margin-block-start: var(--quader-space-1);
      font: var(--quader-type-body-small);
      font-weight: normal;
    }
  `,
})
export class DelegationList {
  readonly issuer = input.required<string>();
  /** What the screens know of the issuer's CI system: the claims of its IDs (R-CI-031). */
  readonly issuerFacts = input<IssuerProfileInput | null>(null);

  private readonly api = inject(CiApi);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly delegations = signal<readonly CiDelegation[]>([]);
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly loaded = signal(false);
  protected readonly loading = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly writable = computed(() => this.session.has('ci:write'));

  protected readonly caption = $localize`:@@ci.delegations.caption:Delegations of the issuer's mappings`;
  protected readonly noDelegateName = $localize`:@@ci.delegations.no-delegate:No delegate`;
  protected readonly noDelegateHelp = $localize`:@@ci.delegations.no-delegate-help:The user or the group was deleted. The delegation and its mappings stay, and nobody writes them until an administrator names a delegate again or deletes the delegation.`;
  protected readonly columns: readonly TableColumn[] = [
    {
      id: 'delegate',
      label: $localize`:@@ci.delegations.col.delegate:Delegate`,
      help: $localize`:@@ci.delegations.col.delegate-help:The user or the group that writes the mappings of the delegation, from the main area's CI mappings.`,
    },
    {
      id: 'ids',
      label: $localize`:@@ci.delegations.col.ids:CI repositories`,
      help: $localize`:@@ci.delegations.col.ids-help:The IDs at the CI system a mapping of the delegation may pin: a repository, or every repository of a group.`,
    },
    {
      id: 'repositories',
      label: $localize`:@@ci.delegations.col.repositories:Repositories`,
      help: $localize`:@@ci.delegations.col.repositories-help:The repositories of Quader a mapping of the delegation may grant on.`,
    },
    { id: 'actions', label: $localize`:@@ci.delegations.col.actions-allowed:Actions` },
    { id: 'ttl', label: $localize`:@@ci.delegations.col.ttl:Maximum lifetime`, numeric: true },
    { id: 'mappings', label: $localize`:@@ci.delegations.col.mappings:Mappings`, numeric: true },
    { id: 'menu', label: $localize`:@@ci.delegations.col.menu:Actions`, hideLabel: true },
  ];

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('deleteCiDelegation', () => rowConfirmation('delegation'), destroyed);
    effect(() => {
      this.issuer();
      untracked(() => void this.load());
    });
  }

  protected delegateOf(d: CiDelegation): PrincipalChoice | null {
    const parts = delegateParts(d.delegate);
    return parts && d.delegate ? { ref: d.delegate, kind: parts.kind, name: parts.name } : null;
  }
  protected nameOf(d: CiDelegation): string {
    return delegateParts(d.delegate)?.name ?? this.noDelegateName;
  }
  protected pinsOf(d: CiDelegation): readonly DelegationPin[] {
    const facts = this.issuerFacts() ?? d.issuerProfile;
    return displayPins(d, profileOf(this.profiles(), facts.kind, facts.recipe), facts);
  }
  protected lifetime(d: CiDelegation): string {
    return d.maxTtlSeconds ? formatDuration(d.maxTtlSeconds, this.locale) : '–';
  }
  protected actionsLabel(d: CiDelegation): string {
    return $localize`:@@ci.delegations.actions-of:Actions for the delegation to ${this.nameOf(d)}:name:`;
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      const [list, profiles] = await Promise.all([this.api.listDelegations(this.issuer()), this.api.profiles().catch(() => [])]);
      this.profiles.set(profiles);
      this.delegations.set(list);
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }

  /** Asks first, naming the mappings the delete takes with it; their tokens are revoked (R-CI-023). */
  protected async remove(d: CiDelegation): Promise<void> {
    let names: string[];
    try {
      names = (await this.api.listMappings(d.issuer, null, d.id)).map((m) => m.name);
    } catch (e) {
      this.error.set(asApiError(e));
      return;
    }
    const name = this.nameOf(d);
    const answer = await this.confirmer.ask({
      agentForm: 'deleteCiDelegation',
      title: $localize`:@@ci.delegations.delete-title:Delete the delegation to ${name}:name:?`,
      lines:
        names.length === 0
          ? [$localize`:@@ci.delegations.delete-none:The delegation has no mapping. Its delegate can no longer write mappings of this issuer.`]
          : names.length === 1
            ? [$localize`:@@ci.delegations.delete-one:Its mapping is deleted with it, and the tokens issued through it are revoked at once:`]
            : [$localize`:@@ci.delegations.delete-many:Its ${names.length}:count:\u00a0mappings are deleted with it, and the tokens issued through them are revoked at once:`],
      items: names,
      confirmLabel: $localize`:@@ci.delegations.delete-confirm:Delete delegation`,
    });
    if (answer === null) return;
    try {
      await this.api.deleteDelegation(d.issuer, d.id);
      this.notifier.status($localize`:@@ci.delegations.deleted:Delegation deleted.`);
      await this.load();
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }
}
