import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CiApi, CiMapping } from '../../api/ci-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { formatDuration } from '../../shared/access/duration';
import { Needs } from '../../shared/access/needs';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { Confirm } from '../../shared/confirm-dialog';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { ProjectNeeds, ciWriteState } from '../projects/project-access';
import { DelegationScope, ciExternalNote, ciRoutes, UnconfirmedNote } from './ci-common';
import { summarizeCondition, summarizeGrants, tierLabel } from './ci-model';
import { ErrorNotice } from '../../shared/error-notice';
import { Busy } from '../../shared/ui/busy';
import { Help } from '../../shared/ui/help';
import { ProjectMember, ProjectsApi } from '../../api/projects-api';
import { PrincipalLine } from '../../shared/ui/principal-line';
import { PrincipalChoice } from '../../shared/ui/principal-field';
import { localAdministratorName } from '../../shared/access/local-administrator';
import { ManagedBy, withManagedLine } from '../../shared/managed-by';

/**
 * The mappings of an issuer in evaluation order (R-UI-035, R-CI-009, R-CI-019): tier, then priority,
 * each with the summary of its condition and its grants and its maximum token lifetime. Within a tier
 * the first matching mapping wins; the tiers' matches combine. With `project` the list is the project's
 * mappings (Q-CI-26) of one issuer or of all. A row of a project's tier opens, tests and deletes through that project's
 * routes, also in an issuer's list: the issuer's routes address the system tier only (R-CI-019). A project's mapping on an
 * issuer not available to projects is marked suspended (R-CI-035). With `delegation` the list is that delegation's tier alone
 * (R-CI-023): its delegate's under `/ci`, whose rows open its own routes; in an issuer's list a row of a delegation's tier opens the
 * administrator's editor with the delegation in the query, since the issuer's routes address the system tier without it.
 */
@Component({
  selector: 'quader-ci-mapping-list',
  imports: [Busy, CdkMenu, CdkMenuItem, CdkMenuTrigger, RouterLink, ErrorNotice, DataTable, Help, Needs, PrincipalLine, ProjectNeeds, UnconfirmedNote],
  template: `
    <div class="toolbar">
      @if (writable() && !why()) {
        <a class="btn btn-confirm" [routerLink]="newLink()" [queryParams]="newQuery()" i18n="@@ci.mappings.add">New mapping</a>
      } @else {
        <button class="btn btn-confirm" type="button" disabled aria-describedby="needs-ci-mappings" i18n="@@ci.mappings.add-disabled">New mapping</button>
      }
      @if (testable()) {
        <a class="btn btn-default" [routerLink]="testLink()" [queryParams]="testQuery()" i18n="@@ci.mappings.test-all">Test with claims</a>
      }
    </div>
    @if (writable() && why(); as reason) {
      <p id="needs-ci-mappings" class="muted">{{ reason }}</p>
    } @else if (delegate()) {
      <!-- The delegate writes the mappings of its delegation; the server bounds each save (R-CI-023). -->
    } @else if (project(); as key) {
      <quader-project-needs id="needs-ci-mappings" [state]="state()" capability="ci:write" />
    } @else {
      <quader-needs id="needs-ci-mappings" capability="ci:write" />
    }
    <p class="muted" i18n="@@ci.mappings.order">
      Evaluated in this order. In a tier the first mapping that matches wins and later ones are not looked at; the matches of the tiers are combined.
    </p>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    @if (error()?.status !== 501) {
      <quader-data-table
        [caption]="caption"
        [columns]="columns()"
        [loaded]="loaded()"
        [loading]="loading() && !error()"
        loadingText="Loading the mappings."
        i18n-loadingText="@@ci.mappings.loading"
        [empty]="mappings().length === 0"
        [emptyText]="emptyText()"
      >
        @for (m of mappings(); track m.tier + ' ' + m.issuer + '/' + m.name; let n = $index) {
          <tr>
            <td class="num">{{ n + 1 }}</td>
            <th scope="row">
              <span class="name-line">
                <a [routerLink]="mappingLink(m)" [queryParams]="linkQuery(m)" translate="no">{{ m.name }}</a>
                @if (!m.enabled) {
                  <span class="badge"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.mappings.disabled">Disabled</ng-container></span>
                }
                @if (m.suspended) {
                  <span class="badge"
                    ><span class="material-icons" aria-hidden="true">pause_circle</span><span class="help-anchor" i18n="@@ci.mappings.suspended">Suspended</span
                    ><quader-help [text]="suspendedHelp" [about]="suspendedName"
                  /></span>
                }
              </span>
              <!-- Who wrote a project's mapping: its Owners and its Maintainers write them (R-CI-019, Q-CI-97), and an Owner sees whose it
                   is, under the name: a stacked row shows it with the name, and a table gains no column. -->
              @if (project()) {
                <div class="creator">
                  <span class="muted" i18n="@@ci.mappings.created-by">Created by</span>
                  @if (creator(m); as c) {
                    @if (c.person) {
                      <quader-principal-line [choice]="c.person" />
                    } @else {
                      <span>{{ c.words }}</span>
                    }
                  }
                </div>
              }
            </th>
            @if (project()) {
              <td translate="no">{{ m.issuer }}</td>
            } @else if (!delegation()) {
              <td>{{ tier(m.tier) }}</td>
            }
            <td class="num">{{ m.priority }}</td>
            <td translate="no" class="wrap">{{ condition(m) }}</td>
            <td translate="no" class="wrap">
              @for (g of grants(m); track $index) {
                <div>{{ g }}</div>
              }
              @if (m.unconfirmedProtection; as note) {
                <quader-ci-unconfirmed-note [note]="note" translate="yes" />
              }
            </td>
            <td class="num">{{ lifetime(m) }}</td>
            <!-- The name opens the mapping; a writer's actions are the row's menu, a reader's one action is its word (R-UI-163,
                 Q-UI-643). -->
            <td class="actions">
              @if (writable()) {
                <button quaderBusy class="btn btn-tertiary btn-icon" type="button" [attr.aria-label]="actionsLabel(m)" [cdkMenuTriggerFor]="rowMenu">
                  <span class="material-icons" aria-hidden="true">more_vert</span>
                </button>
                <ng-template #rowMenu>
                  <div class="menu" cdkMenu>
                    @if (!session.isExternal()) {
                      <a class="menu-item" cdkMenuItem [routerLink]="mappingLink(m)" [queryParams]="linkQuery(m)" i18n="@@ci.mappings.edit">Edit</a>
                    }
                    @if (testable()) {
                      <a class="menu-item" cdkMenuItem [routerLink]="testLink(m)" [queryParams]="testQuery(m)" i18n="@@ci.mappings.test">Test</a>
                    }
                    <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="remove(m)" i18n="@@ci.mappings.delete">Delete</button>
                  </div>
                </ng-template>
              } @else if (testable()) {
                <a class="btn btn-tertiary" [routerLink]="testLink(m)" [queryParams]="testQuery(m)"
                  ><ng-container i18n="@@ci.mappings.test">Test</ng-container
                  ><span class="visually-hidden" translate="no">&ngsp;{{ m.name }}</span></a
                >
              }
            </td>
          </tr>
        }
      </quader-data-table>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .creator {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
      margin-block-start: var(--quader-space-1);
      font-weight: normal;
    }
    td.wrap {
      overflow-wrap: anywhere;
      min-inline-size: 14rem;
      max-inline-size: 28rem;
    }
  `,
})
export class MappingList {
  /** The issuer; empty with a project lists the project's mappings of every issuer. */
  readonly issuer = input('');
  /** The project key of a project's screen; null for the system tier. */
  readonly project = input<string | null>(null);
  /** Why no mapping can be created here although the caller may write, e.g. no issuer is available to the project; empty when one can. */
  readonly blocked = input('');
  /** The ID of the delegation whose tier the list holds (R-CI-023); null for an issuer's or a project's list. */
  readonly delegation = input<string | null>(null);
  /** The list is the delegate's own (under `/ci`): its rows open the delegate's routes, and the delegate may write them. */
  readonly delegate = input(false);

  private readonly api = inject(CiApi);
  private readonly projects = inject(ProjectsApi);
  /** The project's members, whose display names and avatars name a mapping's creator as a person (R-UI-150); empty where unread. */
  private readonly members = signal<readonly ProjectMember[]>([]);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  protected readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly mappings = signal<readonly CiMapping[]>([]);
  /** An issuer's list stands under its every-job section (R-CI-039), which can give a job a token without any mapping. */
  protected readonly emptyText = computed(() =>
    this.delegation()
      ? $localize`:@@ci.mappings.empty-delegation:No mapping yet. Without one, no job of these CI repositories receives a token through this delegation.`
      : this.project()
      ? $localize`:@@ci.mappings.empty:No mapping yet. Without a mapping no job receives a token.`
      : $localize`:@@ci.mappings.empty-issuer:No mapping yet. Without one, a job receives a token only where every job of this issuer reads (above).`,
  );
  protected readonly loaded = signal(false);
  protected readonly loading = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  protected readonly state = computed(() => ciWriteState(this.session, this.project() ?? ''));
  /**
   * Why a writer creates no mapping here: first that an external user writes none (Q-AUTHZ-428), which also leaves the rows' Edit out
   * while reading, testing and deleting stay; else the input's reason.
   */
  protected readonly why = computed(() => (this.session.isExternal() ? ciExternalNote() : this.blocked()));
  protected readonly writable = computed(() =>
    this.delegate() ? true : this.project() ? this.state() === 'enabled' : this.session.has('ci:write'),
  );
  /** The dry run is the `ci:read` operation or the project's; the project Owner holds the latter. */
  protected readonly testable = computed(() => this.issuer() !== '' || this.project() !== null);

  protected readonly caption = $localize`:@@ci.mappings.caption:Mappings in evaluation order`;
  protected readonly suspendedName = $localize`:@@ci.mappings.suspended:Suspended`;
  protected readonly suspendedHelp = $localize`:@@ci.mappings.suspended-help:The issuer is not available to projects. The mapping is kept but gives no job anything until an administrator makes the issuer available again.`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'order', label: $localize`:@@ci.mappings.col.order:Order`, numeric: true },
    { id: 'name', label: $localize`:@@ci.mappings.col.name:Name` },
    ...(this.project()
      ? [{ id: 'issuer', label: $localize`:@@ci.mappings.col.issuer:Issuer` }]
      : this.delegation()
        ? []
        : [
            {
              id: 'tier',
              label: $localize`:@@ci.mappings.col.tier:Tier`,
              help: $localize`:@@ci.mappings.col.tier-help-delegation:The system tier is the administrators'. A project's administrators manage the tier of their project, the delegate of a delegation the tier of the delegation. The tiers are evaluated separately and their matches combined.`,
            },
          ]),
    { id: 'priority', label: $localize`:@@ci.mappings.col.priority:Priority`, numeric: true },
    { id: 'condition', label: $localize`:@@ci.mappings.col.condition:Condition` },
    { id: 'grants', label: $localize`:@@ci.mappings.col.grants:Grants` },
    { id: 'ttl', label: $localize`:@@ci.mappings.col.ttl:Maximum lifetime`, numeric: true },
    { id: 'actions', label: $localize`:@@ci.mappings.col.actions:Actions`, hideLabel: true },
  ]);

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('deleteCiMapping', () => rowConfirmation('mapping'), destroyed);
    forms.registerOpener('deleteProjectCiMapping', () => rowConfirmation('mapping'), destroyed);
    effect(() => {
      this.issuer();
      this.project();
      this.delegation();
      untracked(() => void this.load());
    });
  }

  protected actionsLabel(m: CiMapping): string {
    return $localize`:@@ci.mappings.actions-of:Actions for ${m.name}:name:`;
  }

  protected tier = tierLabel;
  protected condition = (m: CiMapping): string => summarizeCondition(m.match, true, m.labels ?? {});
  protected grants = (m: CiMapping): string[] => summarizeGrants(m.grants);
  protected lifetime = (m: CiMapping): string => (m.maxTtlSeconds ? formatDuration(m.maxTtlSeconds, this.locale) : '–');
  /**
   * The creator of a project's mapping as the screens name a principal (R-UI-150): a person with its avatar, display name and username
   * (from the project's members, where it is one; else its username), a service account as one; the local administrator in words, as the
   * audit log names it; any other actor by what the server stored.
   */
  protected creator = (m: CiMapping): { readonly person?: PrincipalChoice; readonly words?: string } | null => {
    const by = m.createdBy;
    if (!by) return null;
    const colon = by.indexOf(':');
    const kind = colon > 0 ? by.slice(0, colon) : '';
    const name = colon > 0 ? by.slice(colon + 1) : by;
    if (kind === 'user') {
      const member = this.members().find((p) => p.kind === 'user' && p.name === name);
      return { person: { ref: by, kind: 'user', name, displayName: member?.displayName ?? null, id: member?.id ?? null, avatarUrl: member?.avatarUrl ?? null } };
    }
    if (kind === 'service_account') return { person: { ref: `sa:${name}`, kind: 'service_account', name } };
    if (kind === 'break_glass') return { words: localAdministratorName() };
    return { words: by };
  };

  /** The project whose routes address the row: the screen's, or the row's own tier in an issuer's list (gap of R-UI-035). */
  private projectOf(m?: CiMapping): string | null {
    return this.project() ?? m?.project ?? null;
  }

  /** The delegation whose tier addresses the row: the list's, or in an issuer's list the row's own (R-CI-023). */
  private scopeOf(m?: CiMapping): DelegationScope | null {
    const id = this.delegation() ?? m?.delegation ?? null;
    return id ? { id, delegate: this.delegate() } : null;
  }

  protected newLink(): string[] {
    return ciRoutes.mapping(this.project(), this.issuer(), null, this.scopeOf());
  }
  protected newQuery(): Record<string, string> | null {
    return ciRoutes.mappingQuery(this.project(), this.issuer(), this.scopeOf());
  }
  protected linkQuery(m: CiMapping): Record<string, string> | null {
    return ciRoutes.mappingQuery(this.projectOf(m), m.issuer, this.scopeOf(m));
  }
  protected mappingLink(m: CiMapping): string[] {
    return ciRoutes.mapping(this.projectOf(m), m.issuer, m.name, this.scopeOf(m));
  }
  protected testLink(m?: CiMapping): string[] {
    return ciRoutes.test(this.projectOf(m), m?.issuer ?? this.issuer(), this.scopeOf(m));
  }
  protected testQuery(m?: CiMapping): Record<string, string> | null {
    const issuer = m?.issuer ?? this.issuer();
    const scope = this.scopeOf(m);
    if (scope) return { ...ciRoutes.mappingQuery(null, issuer, scope), ...(m ? { mapping: m.name } : {}) };
    if (!this.projectOf(m)) return m ? { mapping: m.name } : null;
    return { ...(issuer ? { issuer } : {}), ...(m ? { mapping: m.name } : {}) };
  }

  protected async load(): Promise<void> {
    if (!this.project() && !this.issuer()) return;
    this.loading.set(true);
    try {
      // The every-job mapping has its own section above the list (R-CI-039); the list holds the mappings a condition selects.
      const project = this.project();
      // A project's members name the creators (any member reads them); a failure leaves the usernames.
      const [list, members] = await Promise.all([
        this.api.listMappings(this.issuer(), project, this.delegation()),
        project ? collectAll(this.projects.members(project)).catch(() => []) : Promise.resolve([]),
      ]);
      this.members.set(members);
      // The provisioning choices have their screen, Provisioning pipelines (R-CI-040, Q-UI-1914): the issuer's routes address no choice.
      this.mappings.set(list.filter((m) => m.tier !== 'every-job' && m.tier !== 'provisioning'));
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }

  /**
   * The marker of a mapping for its delete's confirmation (Q-TFP-12): a list carries none, so the one mapping is read; a read that
   * fails asks without the pipeline's sentence, and the delete says what it does as before.
   */
  private async markerOf(m: CiMapping): Promise<ManagedBy | null> {
    try {
      return (await this.api.getMapping(m.issuer, m.name, this.projectOf(m), this.scopeOf(m)?.id ?? null)).value.managedBy ?? null;
    } catch {
      return null;
    }
  }

  protected async remove(m: CiMapping): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: ['deleteCiMapping', 'deleteProjectCiMapping'],
      title: $localize`:@@ci.mappings.delete-title:Delete mapping ${m.name}:name:?`,
      lines: withManagedLine(
        [
          $localize`:@@ci.mappings.delete-text:The tokens issued through this mapping are revoked at once, and its principal is deleted with the grants that policies gave it. A mapping created later under the same name inherits nothing.`,
        ],
        await this.markerOf(m),
      ),
      confirmLabel: $localize`:@@ci.mappings.delete-confirm:Delete mapping`,
      typeToConfirm: m.name,
    });
    if (answer === null) return;
    try {
      await this.api.deleteMapping(m.issuer, m.name, this.projectOf(m), this.scopeOf(m)?.id ?? null);
      this.notifier.status($localize`:@@ci.mappings.deleted:Mapping deleted.`);
      await this.load();
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }
}
