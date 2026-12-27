import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, WritableSignal, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { DIALOG_DATA, DialogClose, DialogTitle, QuaderDialog } from '../../shared/ui/dialog';
import { AgentForms, openWhen } from '../../shared/agent-fill';
import { CiApi, CiIgnoredClaimGroupReason, CiIssuance, CiIssuanceDetail, IssuanceFilters, CiRevokeRequest } from '../../api/ci-api';
import { claimGroupReasonText } from './ci-common';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { NoValue } from '../../shared/ui/no-value';
import { FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { ErrorNotice } from '../../shared/error-notice';
import { Busy } from '../../shared/ui/busy';

const pretty = (v: unknown): string => JSON.stringify(v, null, 2);

/**
 * The bundle as the detail shows it (R-CI-020): each group ID a contribution lists replaced by the group's name as `groups` of the record
 * names it, and a group deleted since by the words "deleted group". The bundle keeps IDs (R-AUTHZ-002); a reader names a group by its name.
 */
export function namedGrants(issuance: Pick<CiIssuance, 'grants' | 'groups'>): unknown {
  const names = new Map(issuance.groups.map((g) => [g.id, g.name ?? $localize`:@@ci.issuance.group-deleted:deleted group`]));
  const contributions: unknown = issuance.grants['contributions'];
  if (!Array.isArray(contributions)) return issuance.grants;
  return {
    ...issuance.grants,
    contributions: contributions.map((c: unknown) => {
      const groups: unknown = c && typeof c === 'object' ? (c as Record<string, unknown>)['groups'] : undefined;
      if (!Array.isArray(groups)) return c;
      return { ...(c as Record<string, unknown>), groups: groups.map((id: unknown) => (typeof id === 'string' ? (names.get(id) ?? id) : id)) };
    }),
  };
}

/** What the detail of one issued token opens with: the record from the list, and whether the usage can be read (R-CI-020). */
export interface IssuanceDetailData {
  readonly issuance: CiIssuance;
  /** The usage summary is an operation of the token administrators; a project's screen shows the record only. */
  readonly withUsage: boolean;
}

/**
 * One issued CI token (R-UI-035, R-CI-020): the verified job identity, the claims snapshot, the frozen
 * grants, the requested and granted scope and, for the token administrators, the usage summary from the
 * audit store. It holds no token and no hash: a token value is never shown again. What followed the job's subject (R-CI-024,
 * Q-UI-1864) shows as the record has it: an administrator reads the bound's person, the service accounts, the groups of the claim and
 * the names it ignored with their reason; a project's record holds only whether the token is bound, and so shows only that.
 */
@Component({
  selector: 'quader-ci-issuance-detail',
  imports: [TimePipe, DialogTitle, DialogClose, ErrorNotice, NoValue],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@ci.issuance.title">Issued token</h2>
    <div class="dialog-body" tabindex="0">
      @if (error(); as e) {
        <quader-error-notice [error]="e" (retry)="readUsage()" />
      }
      <dl class="facts">
        <dt i18n="@@ci.issuance.state">State</dt>
        <dd>
          @if (data.issuance.revokedAt) {
            <span class="bad"><span class="material-icons" aria-hidden="true">block</span> <ng-container i18n="@@ci.issuance.revoked">Revoked</ng-container> {{ data.issuance.revokedAt | time }}</span>
          } @else if (data.issuance.active) {
            <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span> <ng-container i18n="@@ci.issuance.active">Active</ng-container></span>
          } @else if (data.issuance.state === 'removed') {
            <span class="bad"><span class="material-icons" aria-hidden="true">block</span> <ng-container i18n="@@ci.issuance.removed">Removed with its mapping</ng-container></span>
          } @else {
            <span class="muted"><span class="material-icons inline" aria-hidden="true">schedule</span><ng-container i18n="@@ci.issuance.expired">Expired</ng-container></span>
          }
        </dd>
        <dt i18n="@@ci.issuance.token-id">Token ID</dt>
        <dd><code translate="no">{{ data.issuance.tokenId }}</code></dd>
        <dt i18n="@@ci.issuance.issuer">Issuer</dt>
        <dd translate="no">{{ data.issuance.issuer }}</dd>
        <dt i18n="@@ci.issuance.mappings">Mappings</dt>
        <dd translate="no">
          @if (data.issuance.mappingNames.length > 0) {
            {{ data.issuance.mappingNames.join(', ') }}
          } @else {
            <quader-no-value />
          }
        </dd>
        <dt i18n="@@ci.issuance.repository">Repository</dt>
        <dd translate="no">{{ data.issuance.repositoryPath ?? '–' }} ({{ data.issuance.repositoryId ?? '–' }})</dd>
        <dt i18n="@@ci.issuance.run-job">Run and job</dt>
        <dd translate="no">{{ data.issuance.runId ?? '–' }} / {{ data.issuance.jobId ?? '–' }}</dd>
        <dt i18n="@@ci.issuance.ref">Ref</dt>
        <dd translate="no">{{ data.issuance.ref ?? '–' }} ({{ data.issuance.refType ?? '–' }}{{ data.issuance.refProtected ? ', protected' : '' }})</dd>
        <dt i18n="@@ci.issuance.user">Started by</dt>
        <dd translate="no">{{ data.issuance.actorLogin ?? '–' }}</dd>
        <!-- What followed the job's subject (R-CI-024, Q-UI-1864): a project's view says only that the token is bound (Q-CI-107). -->
        @if (data.issuance.derived.triggeringUserBound) {
          <dt i18n="@@ci.issuance.bound">Bound to</dt>
          <dd data-testid="ci-issuance-bound">
            <ng-container i18n="@@ci.issuance.bound-text">What the person who started the job may do</ng-container>
            @if (data.issuance.derived.triggeringUser; as u) {
              @if (u.name) {
                &ngsp;(<span translate="no">{{ u.name }}</span>)
              } @else {
                &ngsp;({{ deletedUser }})
              }
            }
          </dd>
        }
        @if (data.issuance.derived.serviceAccounts.length > 0) {
          <dt i18n="@@ci.issuance.service-accounts">Service accounts</dt>
          <dd data-testid="ci-issuance-accounts">{{ accounts }}</dd>
        }
        @if (claimGroups.length > 0) {
          <dt i18n="@@ci.issuance.claim-groups">Groups from the claim</dt>
          <dd data-testid="ci-issuance-claim-groups">{{ claimGroups.join(', ') }}</dd>
        }
        @if (data.issuance.derived.claimGroupsIgnored; as ignored) {
          <dt i18n="@@ci.issuance.claim-groups-ignored">Names of the claim it ignored</dt>
          <dd data-testid="ci-issuance-ignored">
            <ul class="ignored">
              @for (n of ignored.names; track $index) {
                <li><span translate="no">{{ n.name }}</span>: {{ reasonText(n.reason) }}</li>
              }
              @if (ignored.count > ignored.names.length) {
                <li i18n="@@ci.issuance.ignored-more">and {{ ignored.count - ignored.names.length }}&nbsp;more</li>
              }
            </ul>
          </dd>
        }
        <dt i18n="@@ci.issuance.issued">Issued</dt>
        <dd>{{ data.issuance.issuedAt | time }}</dd>
        <dt i18n="@@ci.issuance.expires">Expires</dt>
        <dd>{{ data.issuance.expiresAt | time }}</dd>
        <dt i18n="@@ci.issuance.requested-scope">Requested scope</dt>
        <dd translate="no">{{ data.issuance.requestedScope ?? '–' }}</dd>
        <dt i18n="@@ci.issuance.granted-scope">Granted scope</dt>
        <dd translate="no">{{ data.issuance.grantedScope || '–' }}</dd>
        <dt i18n="@@ci.issuance.client">Client</dt>
        <dd translate="no">{{ data.issuance.clientIp ?? '–' }} {{ data.issuance.userAgent ?? '' }}</dd>
        @if (usage(); as u) {
          <dt i18n="@@ci.issuance.usage">Usage</dt>
          <dd>
            <ng-container i18n="@@ci.issuance.audited-requests">{u.auditedRequests, plural, =0 {No audited request} =1 {1&nbsp;audited request} other {{{ u.auditedRequests }}&nbsp;audited requests}}</ng-container>@if (u.lastAuditedAt; as last) {<ng-container i18n="@@ci.issuance.last-audited">, the last {{ last | time }}</ng-container>}
            <div class="muted" i18n="@@ci.issuance.audited-note">Allowed reads are counted only while <span translate="no">authz.audit.reads</span> is <span translate="no">all</span>.</div>
            @if (u.packagesDeployed.length > 0) {
              <div translate="no">{{ u.packagesDeployed.join(', ') }}</div>
            }
          </dd>
        }
      </dl>
      <h3 i18n="@@ci.issuance.grants">Grants of the token</h3>
      <!-- A block as tall as its lines: the dialog's body is the one thing that scrolls up and down (R-UI-215). A long line (a mapping's
           reference of a long issuer and mapping name) wraps inside the block: scrolled sideways it was a second scroll in the dialog. -->
      <pre translate="no" i18n-aria-label="@@ci.issuance.grants" aria-label="Grants of the token">{{ grants }}</pre>
      <h3 i18n="@@ci.issuance.claims">Claims at the time of the exchange</h3>
      <pre translate="no" i18n-aria-label="@@ci.issuance.claims" aria-label="Claims at the time of the exchange">{{ claims }}</pre>
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@ci.close">Close</button>
    </div>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    pre {
      margin: 0 0 var(--quader-space-3);
      padding: var(--quader-space-2) var(--quader-space-3);
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-s);
      font-size: 0.8125rem;
    }
    h3 {
      margin: var(--quader-space-3) 0 var(--quader-space-1);
      font: var(--quader-type-title-small);
    }
    .ignored {
      margin: 0;
      padding-inline-start: var(--quader-space-4);
      overflow-wrap: anywhere;
    }
  `,
})
export class IssuanceDetailDialog {
  protected readonly data = inject<IssuanceDetailData>(DIALOG_DATA);
  private readonly api = inject(CiApi);

  protected readonly usage = signal<CiIssuanceDetail['usage'] | null>(null);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly grants = pretty(namedGrants(this.data.issuance));
  /** The service accounts by the names they have now; one deleted since grants nothing and is named so. */
  protected readonly accounts = this.data.issuance.derived.serviceAccounts
    .map((a) => a.name ?? $localize`:@@ci.issuance.account-deleted:deleted service account`)
    .join(', ');
  /** The groups only a claim named (`fromClaim`), by the names they have now. */
  protected readonly claimGroups = this.data.issuance.groups
    .filter((g) => g.fromClaim)
    .map((g) => g.name ?? $localize`:@@ci.issuance.group-deleted:deleted group`);
  protected readonly deletedUser = $localize`:@@ci.issuance.user-deleted:a deleted user`;
  protected readonly reasonText = (r: CiIgnoredClaimGroupReason): string => claimGroupReasonText(r);
  protected readonly claims = pretty(this.data.issuance.claims);

  constructor() {
    if (this.data.withUsage) this.readUsage();
  }

  /** Reads the token's use; the notice's Retry reads it again (R-UI-216). */
  protected readUsage(): void {
    // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
    this.api.getIssuance(this.data.issuance.tokenId).then(
      (d) => {
        this.error.set(null);
        this.usage.set(d.usage);
      },
      (e: unknown) => this.error.set(asApiError(e)),
    );
  }
}

/**
 * The start of the local day of a `yyyy-mm-dd` date input as an instant, `plusDays` later: the table shows
 * local times, so the day filters are the bounds of the local day (the API's `to` is exclusive).
 */
function dayStart(value: string, plusDays = 0): string | undefined {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!m) return undefined;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]) + plusDays).toISOString();
}

/**
 * The issued CI tokens (R-UI-035, R-CI-020), of one issuer, of all, or of a project's mappings (Q-CI-26),
 * with the filters of the API in the filter panel, the detail of one record and, for the holder of
 * `tokens:revoke`, the bulk revoke of the tokens that match the applied filters: the confirmation counts
 * the active tokens it will revoke before anything happens. A project's list understands the issuer,
 * the job and the state only, and has no bulk revoke.
 */
@Component({
  selector: 'quader-ci-issuance-list',
  imports: [Busy, TimePipe, ErrorNotice, DataTable, FilterPanel, ListHead, NoValue, SelectField, TextField],
  template: `
    <!-- The issued tokens have no search by name; the head is Filters, the filters that are set and the bulk revoke (Q-UI-420). -->
    <quader-list-head [chips]="chips()" (removeChip)="removeChip($event)" [(filtersOpen)]="panelOpen" [controls]="panel.panelId">
      @if (canRevoke()) {
        <button headEnd class="btn btn-default" type="button" [disabled]="!revocable() || busy()" [quaderBusy]="busy()" aria-describedby="ci-revoke-note" (click)="revokeMatching()" i18n="@@ci.issuances.revoke-matching">
          Revoke matching tokens
        </button>
      }
    </quader-list-head>
    <quader-filter-panel #panel [(open)]="panelOpen" [activeCount]="chips().length" (apply)="apply()" (clearAll)="clear()" (dismissed)="restage()">
      @if (!fixedIssuer()) {
        <quader-text-field width="name" i18n-label="@@ci.issuances.f.issuer" label="Issuer" name="issuer" [(value)]="issuerFilter" />
      }
      @if (!project()) {
        <quader-text-field width="bytes" i18n-label="@@ci.issuances.f.repository-id" label="Repository ID" name="repositoryId" [(value)]="repositoryId" />
        <quader-text-field width="name" i18n-label="@@ci.issuances.f.repository-path" label="Repository path" name="repositoryPath" [(value)]="repositoryPath" />
        <quader-text-field width="bytes" i18n-label="@@ci.issuances.f.run" label="Run ID" name="runId" [(value)]="runId" />
      }
      <quader-text-field width="bytes" i18n-label="@@ci.issuances.f.job" label="Job ID" name="jobId" [(value)]="jobId" />
      @if (!project()) {
        <quader-text-field width="name" i18n-label="@@ci.issuances.f.mapping" label="Mapping" name="mapping" [(value)]="mapping" />
      }
      <quader-select-field i18n-label="@@ci.issuances.f.state" label="State" name="state" [options]="stateOptions" [(value)]="state" />
      @if (!project()) {
        <quader-text-field width="bytes" i18n-label="@@ci.issuances.f.from" label="Issued from" name="from" type="date" [(value)]="from" />
        <quader-text-field width="bytes" i18n-label="@@ci.issuances.f.to" label="Issued until" name="to" type="date" [(value)]="to" />
      }
    </quader-filter-panel>

    @if (canRevoke() && !revocable()) {
      @if (unsupported().length > 0) {
        <p id="ci-revoke-note" class="muted" role="note">
          <ng-container i18n="@@ci.issuances.revoke-unsupported">The bulk revoke acts on the issuer, project ID, pipeline ID, job ID and mapping only. It would revoke more than the list shows while these filters are applied:</ng-container>
          {{ ' ' + unsupported().join(', ') }}.
        </p>
      } @else {
        <p id="ci-revoke-note" class="muted" role="note" i18n="@@ci.issuances.revoke-note">
          To revoke in bulk, filter by one issuer and by a project ID, a pipeline ID, a job ID or a mapping, then apply the filters.
        </p>
      }
    }
    @if (actionError(); as e) {
      <quader-error-notice [error]="e" />
    }
    @if (list.error(); as e) {
      <quader-error-notice [error]="e" (retry)="list.reload()" />
    }
    @if (list.error()?.status !== 501) {
      <quader-data-table
        [caption]="caption"
        [columns]="columns()"
        [loaded]="list.loaded()"
        [loading]="list.loading() && !list.error()"
        loadingText="Loading the issued tokens."
        i18n-loadingText="@@ci.issuances.loading"
        [empty]="list.items().length === 0"
        [emptyText]="chips().length > 0 ? noMatch : noToken"
        [hasMore]="list.hasMore()"
        (more)="list.more()"
      >
        @for (i of list.items(); track i.tokenId) {
          <tr>
            <!-- A log's time is the moment itself: its date and time, one format for every log (Q-UI-431). -->
            <th scope="row"><time [attr.datetime]="i.issuedAt">{{ i.issuedAt | time }}</time></th>
            @if (!project()) {
              <td translate="no">{{ i.issuer }}</td>
            }
            <!-- A token whose list of mappings is empty shows the dash (R-UI-146). -->
            <td>
              @if (i.mappingNames.length > 0) {
                <span translate="no">{{ i.mappingNames.join(', ') }}</span>
              } @else {
                <quader-no-value />
              }
              <!-- A token bounded by the person who started the job (R-CI-024, Q-UI-1864). -->
              @if (i.derived.triggeringUserBound) {
                &ngsp;<span class="badge" data-testid="ci-issuance-bound-mark"
                  ><span class="material-icons" aria-hidden="true">person</span><ng-container i18n="@@ci.issuances.bound">Bound to the person</ng-container></span
                >
              }
            </td>
            <td translate="no" class="wrap">{{ i.repositoryPath ?? i.repositoryId ?? '–' }}</td>
            <td translate="no">{{ i.runId ?? '–' }} / {{ i.jobId ?? '–' }}</td>
            <td translate="no">
              @if (i.ref; as ref) {
                {{ ref }}
              } @else {
                <quader-no-value />
              }
            </td>
            <td>
              @if (i.revokedAt) {
                <span class="bad"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.issuance.revoked-short">Revoked</ng-container></span>
              } @else if (i.active) {
                <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span><ng-container i18n="@@ci.issuance.active">Active</ng-container></span>
              } @else if (i.state === 'removed') {
                <span class="bad"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.issuance.removed-short">Removed</ng-container></span>
              } @else {
                <span class="badge"><span class="material-icons" aria-hidden="true">schedule</span><ng-container i18n="@@ci.issuance.expired">Expired</ng-container></span>
              }
            </td>
            <td class="actions">
              <button class="btn btn-tertiary" type="button" (click)="open(i)" i18n="@@ci.issuances.details">Details</button>
            </td>
          </tr>
        }
      </quader-data-table>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    td.wrap {
      overflow-wrap: anywhere;
    }
    /* A date and a time are one value (Q-UI-428): "Nov 23, 2026, 10:58:22 AM" broke after its year at 1,280 px. */
    th time {
      white-space: nowrap;
    }
  `,
})
export class IssuanceList {
  /** The issuer the list is fixed to; empty shows all (the filter names one). */
  readonly issuer = input('');
  /** The project key of a project's screen; null for the administrators' list. */
  readonly project = input<string | null>(null);

  private readonly api = inject(CiApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);

  protected readonly list = new PagedResource<CiIssuance>((i) => i.tokenId);
  protected readonly panelOpen = signal(false);
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);

  protected readonly issuerFilter = signal('');
  protected readonly repositoryId = signal('');
  protected readonly repositoryPath = signal('');
  protected readonly runId = signal('');
  protected readonly jobId = signal('');
  protected readonly mapping = signal('');
  protected readonly state = signal('');
  protected readonly from = signal('');
  protected readonly to = signal('');
  /** The filters the list currently shows; the bulk revoke acts on exactly these. */
  private applied: IssuanceFilters = {};
  /** The drawer's values the list shows now, as they stood when they were applied. */
  private readonly staged = signal<Readonly<Record<string, string>>>({});
  /** The filters that are set, as the head's chips (Q-UI-422); a fixed issuer is the screen's, no filter. */
  /** An empty list says there is no CI token yet; a filter that finds none says so (Q-UI-565). */
  protected readonly noToken = $localize`:@@ci.issuances.empty-none:There is no CI token yet.`;
  protected readonly noMatch = $localize`:@@ci.issuances.empty:No CI token matches.`;
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const v = this.staged();
    const named: readonly [string, string][] = [
      ['issuerFilter', $localize`:@@ci.issuances.f.issuer:Issuer`],
      ['repositoryId', $localize`:@@ci.issuances.f.repository-id:Repository ID`],
      ['repositoryPath', $localize`:@@ci.issuances.f.repository-path:Repository path`],
      ['runId', $localize`:@@ci.issuances.f.run:Run ID`],
      ['jobId', $localize`:@@ci.issuances.f.job:Job ID`],
      ['mapping', $localize`:@@ci.issuances.f.mapping:Mapping`],
      ['state', $localize`:@@ci.issuances.f.state:State`],
      ['from', $localize`:@@ci.issuances.f.from:Issued from`],
      ['to', $localize`:@@ci.issuances.f.to:Issued until`],
    ];
    return named.flatMap(([key, label]) => {
      const value = (v[key] ?? '').trim();
      if (!value) return [];
      const shown = key === 'state' ? (this.stateOptions.find((o) => o.value === value)?.label ?? value) : value;
      return [{ key, label, value: shown }];
    });
  });

  protected readonly fixedIssuer = computed(() => this.issuer() !== '');
  protected readonly canRevoke = computed(() => !this.project() && this.session.has('tokens:revoke'));
  protected readonly stateOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@ci.issuances.state.any:Any` },
    { value: 'active', label: $localize`:@@ci.issuances.state.active:Active` },
    { value: 'inactive', label: $localize`:@@ci.issuances.state.inactive:Expired or revoked` },
  ];
  protected readonly caption = $localize`:@@ci.issuances.caption:Issued CI tokens`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'issued', label: $localize`:@@ci.issuances.col.issued:Issued` },
    ...(this.project() ? [] : [{ id: 'issuer', label: $localize`:@@ci.issuances.col.issuer:Issuer` }]),
    { id: 'mappings', label: $localize`:@@ci.issuances.col.mappings:Mappings` },
    { id: 'repository', label: $localize`:@@ci.issuances.col.repository:Repository` },
    { id: 'job', label: $localize`:@@ci.issuances.col.run-job:Run / job` },
    { id: 'ref', label: $localize`:@@ci.issuances.col.ref:Ref` },
    { id: 'state', label: $localize`:@@ci.issuances.col.state:State` },
    { id: 'actions', label: $localize`:@@ci.issuances.col.actions:Actions`, hideLabel: true },
  ]);

  /** The bulk revoke needs an issuer and one narrowing filter, as the API does, and no filter it cannot send (R-CI-020). */
  protected readonly revocable = signal(false);
  /** The applied filters the bulk revoke does not understand: it would revoke more than the list shows. */
  protected readonly unsupported = signal<readonly string[]>([]);

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener(
      'revokeCiIssuances',
      openWhen(
        () => this.revokeMatching(),
        () =>
          this.revocable()
            ? null
            : 'The revoke acts on the applied filters: apply the issuer and one of project ID, pipeline ID, job ID or mapping first, and no other filter.',
      ),
      destroyed,
    );
    effect(() => {
      this.issuer();
      this.project();
      untracked(() => void this.apply());
    });
    // Pipelines exchange tokens all the time: the issuances shown are read again every minute in place (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_IDLE_MS });
  }

  private filters(): IssuanceFilters {
    const t = (s: string): string | undefined => s.trim() || undefined;
    const active = this.state() === 'active' ? true : this.state() === 'inactive' ? false : undefined;
    const issuer = this.fixedIssuer() ? this.issuer() : t(this.issuerFilter());
    if (this.project()) return { issuer, jobId: t(this.jobId()), active };
    return {
      issuer,
      repositoryId: t(this.repositoryId()),
      repositoryPath: t(this.repositoryPath()),
      runId: t(this.runId()),
      jobId: t(this.jobId()),
      mapping: t(this.mapping()),
      active,
      from: dayStart(this.from()),
      to: dayStart(this.to(), 1),
    };
  }

  /** The drawer's fields, by name. */
  private fields(): Readonly<Record<string, WritableSignal<string>>> {
    return {
      issuerFilter: this.issuerFilter,
      repositoryId: this.repositoryId,
      repositoryPath: this.repositoryPath,
      runId: this.runId,
      jobId: this.jobId,
      mapping: this.mapping,
      state: this.state,
      from: this.from,
      to: this.to,
    };
  }

  protected async apply(): Promise<void> {
    const f = this.filters();
    this.applied = f;
    const values: Record<string, string> = {};
    for (const [key, field] of Object.entries(this.fields())) values[key] = field();
    if (this.fixedIssuer()) values['issuerFilter'] = '';
    this.staged.set(values);
    const blocked = [
      ...(f.repositoryPath ? [$localize`:@@ci.issuances.f.repository-path:Repository path`] : []),
      ...(f.active === false ? [$localize`:@@ci.issuances.f.state:State`] : []),
      ...(f.from ? [$localize`:@@ci.issuances.f.from:Issued from`] : []),
      ...(f.to ? [$localize`:@@ci.issuances.f.to:Issued until`] : []),
    ];
    this.unsupported.set(blocked);
    this.revocable.set(blocked.length === 0 && !!f.issuer && !!(f.repositoryId || f.runId || f.jobId || f.mapping));
    await this.list.start(this.api.listIssuances(f, this.project()));
  }

  /** The drawer's fields back to the filters the list shows: it closed without **Apply**. */
  protected restage(): void {
    const values = this.staged();
    for (const [key, field] of Object.entries(this.fields())) field.set(values[key] ?? '');
  }

  protected removeChip(chip: ListChip): void {
    this.restage();
    this.fields()[chip.key]?.set('');
    void this.apply();
  }

  protected clear(): void {
    for (const s of Object.values(this.fields())) s.set('');
    void this.apply();
  }

  protected open(issuance: CiIssuance): void {
    this.dialog.open<IssuanceDetailDialog, IssuanceDetailData>(IssuanceDetailDialog, {
      data: { issuance, withUsage: !this.project() && this.session.has('tokens:read') },
      maxWidth: '44rem',
      width: '44rem',
    });
  }

  /**
   * Revokes the active tokens that match the applied filters. The confirmation names how many that is:
   * the active ones are counted first with the same filters, so the number is what the request revokes.
   */
  protected async revokeMatching(): Promise<void> {
    const f = this.applied;
    if (!f.issuer || !this.revocable()) return;
    // Exactly what the API understands: the count above and the request below carry the same members.
    const request: CiRevokeRequest = {
      issuer: f.issuer,
      ...(f.repositoryId ? { repositoryId: f.repositoryId } : {}),
      ...(f.runId ? { runId: f.runId } : {}),
      ...(f.jobId ? { jobId: f.jobId } : {}),
      ...(f.mapping ? { mapping: f.mapping } : {}),
    };
    this.busy.set(true);
    this.actionError.set(null);
    try {
      const count = (await collectAll(this.api.listIssuances({ ...request, active: true }, null))).length;
      if (count === 0) {
        this.notifier.status($localize`:@@ci.issuances.none-to-revoke:No active token matches the filters.`);
        return;
      }
      // While the question stands nothing runs: the button waits for the reader, not for the server (R-UI-217), and its spinner, which
      // never ends, kept the renders' walk waiting for the page's animations to end.
      this.busy.set(false);
      // One token is a sentence of its own in both languages ("Revoke 1 tokens?" was the plural's).
      const answer = await this.confirmer.ask(
        count === 1
          ? {
              agentForm: 'revokeCiIssuances',
              title: $localize`:@@ci.issuances.revoke-title-one:Revoke 1\u00a0token?`,
              lines: [
                $localize`:@@ci.issuances.revoke-text-one:The active token that matches the applied filters stops working at once on every replica. A running job that uses it fails. This cannot be undone.`,
              ],
              confirmLabel: $localize`:@@ci.issuances.revoke-confirm-one:Revoke 1\u00a0token`,
            }
          : {
              agentForm: 'revokeCiIssuances',
              title: $localize`:@@ci.issuances.revoke-title:Revoke ${count}:count:\u00a0tokens?`,
              lines: [
                $localize`:@@ci.issuances.revoke-text:The ${count}:count:\u00a0active tokens that match the applied filters stop working at once on every replica. Running jobs that use them fail. This cannot be undone.`,
              ],
              confirmLabel: $localize`:@@ci.issuances.revoke-confirm:Revoke ${count}:count:\u00a0tokens`,
            },
      );
      if (answer === null) return;
      this.busy.set(true);
      const revoked = await this.api.revokeIssuances(request);
      this.notifier.status(
        revoked === 1 ? $localize`:@@ci.issuances.revoked-one:1\u00a0token revoked.` : $localize`:@@ci.issuances.revoked:${revoked}:count:\u00a0tokens revoked.`,
      );
      await this.apply();
    } catch (e) {
      this.actionError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
