import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import {
  CiAccountsApi,
  CiBrowseBranch,
  CiBrowseEnvironment,
  CiBrowseRepository,
  CiBrowseTenant,
  CiProviderChoice,
  ConnectedAccount,
} from '../../api/ci-accounts-api';
import { CiApi, CiPick, CiPickCondition } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { providerHost, providerName } from '../../shared/ci-account-words';
import { AgentMark } from '../../shared/agent-fill';
import { FillField, agentFill } from '../../shared/agent-fill-map';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { UnconfirmedNote } from './ci-common';
import { PickField, PickLoader, PickOption } from './pick-field';

/** What the picker needs: the issuer and the scope of the mapping, the account it browses with and what the pick must give. */
export interface PickerData {
  readonly issuer: string;
  readonly project: string | null;
  readonly account: ConnectedAccount;
  readonly provider: CiProviderChoice;
  /** The one tenant a per-tenant issuer allows (Bitbucket's workspace of the issuer URL), null for any. */
  readonly only: string | null;
  /** The issuer's CI system carries an environment claim, so an environment can be picked. */
  readonly environments: boolean;
  /** The mapping's grants write: the condition requires the protection the CI system confirms (R-CI-011). */
  readonly write: boolean;
  /** The note of R-CI-032 a writing pick gets on an issuer whose CI system confirms no protection (`branch`), null otherwise. */
  readonly unconfirmed: string | null;
  /** Goes through the connect flow and comes back to the editor with its draft (connect_required). */
  readonly reconnect: () => void;
}

/** Bitbucket's issuer is one workspace's: the picker lists that workspace alone (R-UI-281); null for every other issuer. */
export function bitbucketWorkspace(issuer: string | undefined): string | null {
  const m = /^https:\/\/api\.bitbucket\.org\/2\.0\/workspaces\/([^/]+)\/pipelines-config\/identity\/oidc$/.exec(issuer ?? '');
  return m ? decodeURIComponent(m[1]!) : null;
}

const icons: Record<string, string> = { organization: 'corporate_fare', group: 'groups', user: 'person', workspace: 'workspaces' };

/**
 * **Pick from GitHub…** (R-UI-281, R-CI-038): the tenant, the repository, the branch and the environment, each a search field that
 * lists the provider's matches with the user's connected account. A step opens once the one before is chosen; a later step may
 * stay empty (every repository of the tenant, every branch, every environment), except a writing pick on a CI system that does
 * not confirm protection, which names its branch (D3). The pick becomes the condition on the server (`conditions:from-pick`), with
 * its labels; a refusal of the provider is said in full, an access the provider no longer takes offers **Connect again**.
 */
@Component({
  selector: 'quader-ci-pipeline-picker',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, DialogClose, DialogTitle, ErrorNotice, PickField, UnconfirmedNote],
  template: `
    <h2 quaderDialogTitle data-agent-form="ciConditionFromPick projectCiConditionFromPick" i18n="@@ci.picker.title">Pick from {{ name }}</h2>
    <form data-agent-form="ciConditionFromPick projectCiConditionFromPick" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        <p class="lead">
          <ng-container i18n="@@ci.picker.as">Search as</ng-container>&ngsp;<strong translate="no">{{ data.account.login }}</strong>
          @if (host) {
            &ngsp;<span class="muted" translate="no">· {{ host }}</span>
          }
        </p>
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
          @if (e.code === 'connect_required') {
            <p><button class="btn btn-default" type="button" data-testid="picker-reconnect" (click)="data.reconnect()" i18n="@@ci.picker.reconnect">Connect again</button></p>
          }
          @if (authorizeUrl(); as url) {
            <p>
              <a [href]="url" target="_blank" rel="noopener noreferrer" i18n="@@ci.picker.authorize">Authorize the app for the organization at GitHub</a>
              <span class="material-icons inline" aria-hidden="true">open_in_new</span>
            </p>
          }
        }
        <quader-ci-pick-field
          [label]="tenantLabel"
          [hint]="tenantHint"
          [loadingText]="loadingTenants"
          [noneText]="noTenants"
          [load]="loadTenants"
          [value]="tenant()"
          (valueChange)="setTenant($event)"
          (failed)="error.set($event)"
        />
        @if (tenant()) {
          <quader-ci-pick-field
            [label]="repositoryLabel"
            [hint]="repositoryHint()"
            [loadingText]="loadingRepositories"
            [noneText]="noRepositories"
            [load]="loadRepositories"
            [value]="repository()"
            (valueChange)="setRepository($event)"
            (failed)="error.set($event)"
          />
        }
        @if (repository()) {
          <quader-ci-pick-field
            [label]="branchLabel"
            [hint]="branchHint"
            [loadingText]="loadingBranches"
            [noneText]="noBranches"
            [load]="loadBranches"
            [(value)]="branch"
            (failed)="error.set($event)"
          />
          <quader-agent-mark [on]="marks.has('branch')" />
          @if (data.environments) {
            <quader-ci-pick-field
              [label]="environmentLabel"
              [hint]="environmentHint"
              [loadingText]="loadingEnvironments"
              [noneText]="noEnvironments"
              [load]="loadEnvironments"
              [(value)]="environment"
              (failed)="error.set($event)"
            />
            <quader-agent-mark [on]="marks.has('environment')" />
          }
        }
        @if (data.unconfirmed) {
          <quader-ci-unconfirmed-note [note]="data.unconfirmed" />
        }
        @if (summary(); as s) {
          <p class="summary" data-testid="picker-summary">{{ s }}</p>
        }
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@ci.picker.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="!ready() || busy()" [quaderBusy]="busy()" i18n="@@ci.picker.use">Use this pick</button>
      </div>
    </form>
  `,
  styles: `
    .lead {
      margin-block-start: 0;
    }
    .muted {
      color: var(--quader-text-muted);
    }
    .summary {
      margin-block: var(--quader-space-2) 0;
      color: var(--quader-text-muted);
    }
    a {
      overflow-wrap: anywhere;
    }
  `,
})
export class PipelinePicker {
  protected readonly data = inject<PickerData>(DIALOG_DATA);
  private readonly accounts = inject(CiAccountsApi);
  private readonly ci = inject(CiApi);
  private readonly ref = inject<DialogRef<CiPickCondition, PipelinePicker>>(DialogRef);

  protected readonly name = providerName(this.data.provider.kind);
  /** The address only where it says what the name does not: a self-hosted instance (the owner on CI P4's preview, 2026-12-04). */
  protected readonly host = ['github.com', 'gitlab.com', 'bitbucket.org'].includes(providerHost(this.data.provider.webUrl))
    ? ''
    : providerHost(this.data.provider.webUrl);
  private readonly kind = this.data.provider.kind;

  protected readonly tenant = signal<PickOption | null>(null);
  protected readonly repository = signal<PickOption | null>(null);
  protected readonly branch = signal<PickOption | null>(null);
  protected readonly environment = signal<PickOption | null>(null);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly busy = signal(false);

  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014): the branch and the environment by name, once a repository is picked. The tenant
   * and the repository are the provider's own IDs, which only its search gives: the user picks them.
   */
  protected readonly marks = agentFill(
    this.data.project ? 'projectCiConditionFromPick' : 'ciConditionFromPick',
    {
      branch: this.named(this.branch, 'account_tree', () => null),
      environment: this.named(this.environment, 'cloud', () => (this.data.environments ? null : 'no value: this CI system names no environment')),
    },
    {
      values: () => ({
        write: this.data.write,
        ...(this.branch() ? { branch: this.branch()!.key } : {}),
        ...(this.environment() ? { environment: this.environment()!.key } : {}),
      }),
      missing: (member) =>
        member === 'write'
          ? 'Whether the pick writes follows the mapping\'s grants, not a field.'
          : `The ${member} is picked at the provider by its search, never typed: tell the user to type a part of its name and choose it.`,
    },
  );

  private readonly tenants = new Map<string, CiBrowseTenant>();
  private readonly repositories = new Map<string, CiBrowseRepository>();

  /** A writing pick on a CI system that confirms no protection names its branch (R-CI-032). */
  protected readonly ready = computed(() => !!this.tenant() && (!this.data.unconfirmed || !!this.branch()));

  protected readonly authorizeUrl = computed(() => {
    const e = this.error();
    const url = e?.code === 'ci_provider_sso_required' ? (e.problem as Record<string, unknown> | null)?.['authorizeUrl'] : null;
    return typeof url === 'string' && url.startsWith('https://') ? url : null;
  });

  protected readonly tenantLabel =
    this.kind === 'bitbucket'
      ? $localize`:@@ci.picker.workspace:Workspace`
      : this.kind === 'gitlab'
        ? $localize`:@@ci.picker.group:Group or user`
        : $localize`:@@ci.picker.organization:Organization or user`;
  protected readonly tenantHint = this.data.only
    ? $localize`:@@ci.picker.only-hint:This issuer serves the workspace ${this.data.only}:workspace: only.`
    : $localize`:@@ci.picker.tenant-hint:Type a part of its name.`;
  protected readonly repositoryLabel = this.kind === 'gitlab' ? $localize`:@@ci.picker.project:Project` : $localize`:@@ci.picker.repository:Repository`;
  protected readonly repositoryHint = computed(() => {
    const t = this.tenant()?.primary ?? '';
    return $localize`:@@ci.picker.repository-hint:Leave it empty for every job of ${t}:tenant:.`;
  });
  protected readonly branchLabel = $localize`:@@ci.picker.branch:Branch`;
  protected readonly branchHint = this.data.unconfirmed
    ? $localize`:@@ci.picker.branch-required:A mapping that publishes names its branch here: this CI system does not confirm protection.`
    : $localize`:@@ci.picker.branch-hint:Leave it empty for every branch.`;
  protected readonly environmentLabel = $localize`:@@ci.picker.environment:Environment`;
  protected readonly environmentHint = $localize`:@@ci.picker.environment-hint:Leave it empty for every environment.`;
  protected readonly loadingTenants = $localize`:@@ci.picker.loading-tenants:Searching at the provider…`;
  protected readonly loadingRepositories = $localize`:@@ci.picker.loading-repositories:Searching the repositories…`;
  protected readonly loadingBranches = $localize`:@@ci.picker.loading-branches:Searching the branches…`;
  protected readonly loadingEnvironments = $localize`:@@ci.picker.loading-environments:Searching the environments…`;
  protected readonly noTenants = $localize`:@@ci.picker.no-tenants:Nothing of that name that your account can see.`;
  protected readonly noRepositories = $localize`:@@ci.picker.no-repositories:No repository of that name that your account can see.`;
  protected readonly noBranches = $localize`:@@ci.picker.no-branches:No branch of that name.`;
  protected readonly noEnvironments = $localize`:@@ci.picker.no-environments:No environment of that name.`;
  private readonly protectedMark = $localize`:@@ci.picker.protected:Protected`;
  private readonly privateText = $localize`:@@ci.picker.private:Private`;
  private readonly publicText = $localize`:@@ci.picker.public:Public`;

  /** What the condition will pin, in words. */
  protected readonly summary = computed(() => {
    const t = this.tenant();
    if (!t) return null;
    const r = this.repository();
    if (!r) return $localize`:@@ci.picker.summary-tenant:This mapping is for every job of ${t.primary}:tenant:.`;
    const b = this.branch()?.primary;
    const e = this.environment()?.primary;
    if (b && e) return $localize`:@@ci.picker.summary-branch-env:Jobs of ${r.primary}:repository: on ${b}:branch: in ${e}:environment: get this mapping.`;
    if (b) return $localize`:@@ci.picker.summary-branch:Jobs of ${r.primary}:repository: on ${b}:branch: get this mapping.`;
    if (e) return $localize`:@@ci.picker.summary-env:Jobs of ${r.primary}:repository: in ${e}:environment: get this mapping.`;
    return $localize`:@@ci.picker.summary-repository:This mapping is for every job of ${r.primary}:repository:.`;
  });

  /** A branch or an environment by its name, which the provider's search would list as it is. */
  private named(target: typeof this.branch, icon: string, closed: () => string | null): FillField {
    return {
      read: () => target()?.key ?? null,
      write: (v) => {
        const reason = closed() ?? (this.repository() ? null : 'no value before the user has picked a repository');
        if (reason) return reason;
        if (typeof v !== 'string' || v.trim() === '') return 'a name as the CI system shows it';
        target.set({ key: v.trim(), primary: v.trim(), icon });
        return null;
      },
    };
  }

  /** A later step belongs to the one before: a new choice empties the steps after it. */
  protected setTenant(t: PickOption | null): void {
    this.tenant.set(t);
    this.setRepository(null);
  }

  protected setRepository(r: PickOption | null): void {
    this.repository.set(r);
    this.branch.set(null);
    this.environment.set(null);
  }

  protected readonly loadTenants: PickLoader = async (text, cursor, signal) => {
    const page = await this.accounts.tenants(this.data.account.id, { q: text, cursor, signal, ...(this.data.only ? { only: this.data.only } : {}) });
    for (const t of page.items) this.tenants.set(t.key, t);
    return { items: page.items.map((t) => this.tenantOption(t)), next: page.next };
  };

  protected readonly loadRepositories: PickLoader = async (text, cursor, signal) => {
    const page = await this.accounts.repositories(this.data.account.id, this.tenant()!.key, { q: text, cursor, signal });
    for (const r of page.items) this.repositories.set(r.key, r);
    return {
      items: page.items.map((r) => ({ key: r.key, primary: r.path, secondary: r.private ? this.privateText : this.publicText, icon: 'book' })),
      next: page.next,
    };
  };

  protected readonly loadBranches: PickLoader = async (text, cursor, signal) => {
    const page = await this.accounts.branches(this.data.account.id, this.repository()!.key, { q: text, cursor, signal });
    return { items: page.items.map((b) => this.branchOption(b)), next: page.next };
  };

  protected readonly loadEnvironments: PickLoader = async (text, cursor, signal) => {
    const page = await this.accounts.environments(this.data.account.id, this.repository()!.key, { q: text, cursor, signal });
    return { items: page.items.map((e: CiBrowseEnvironment) => ({ key: e.name, primary: e.name, icon: 'cloud' })), next: page.next };
  };

  private tenantOption(t: CiBrowseTenant): PickOption {
    return { key: t.key, primary: t.name, icon: icons[t.kind] ?? 'corporate_fare' };
  }

  private branchOption(b: CiBrowseBranch): PickOption {
    const def = this.repositories.get(this.repository()?.key ?? '')?.defaultBranch;
    return {
      key: b.name,
      primary: b.name,
      ...(b.name === def ? { secondary: $localize`:@@ci.picker.default-branch:Default branch` } : {}),
      icon: 'account_tree',
      ...(b.protected ? { mark: this.protectedMark } : {}),
    };
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.ready() || this.busy()) return;
    const t = this.tenants.get(this.tenant()!.key);
    const r = this.repository() ? this.repositories.get(this.repository()!.key) : undefined;
    const pick: CiPick = {
      write: this.data.write,
      ...(r ? { repository: { id: r.id, path: r.path } } : t ? { tenant: { id: t.id, name: t.name } } : {}),
      ...(r && this.branch() ? { branch: this.branch()!.key } : {}),
      ...(r && this.environment() ? { environment: this.environment()!.key } : {}),
    };
    this.busy.set(true);
    this.error.set(null);
    try {
      this.ref.close(await this.ci.fromPick(this.data.issuer, pick, this.data.project));
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
