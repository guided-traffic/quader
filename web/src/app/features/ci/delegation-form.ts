import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { CiApi, CiDelegation, CiDelegationAction, CiDelegationInput, CiIssuer, CiPickCondition, CiProfile } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import { BrowserNavigation } from '../../core/browser-navigation';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { formatDuration } from '../../shared/access/duration';
import { TextField } from '../../shared/access/fields';
import { Needs } from '../../shared/access/needs';
import { providerName } from '../../shared/ci-account-words';
import { ConflictFields, ConflictResolver } from '../../shared/conflict-dialog';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { PrincipalField, PrincipalKind } from '../../shared/ui/principal-field';
import { AgentForms, AgentMark, AgentMarks } from '../../shared/agent-fill';
import { fillFields, guarded, lineList } from '../../shared/agent-fill-fields';
import { FillField } from '../../shared/agent-fill-map';
import { ConnectTokenDialog } from '../profile/connected-accounts-dialogs';
import { changedMembers, overwriteBody } from './ci-common';
import { profileOf } from './ci-profiles';
import { delegateParts, mappingNameOf } from './delegation-words';
import { PickerData, PipelinePicker } from './pipeline-picker';

/** The actions a delegation offers, in the order of an inline grant's; `manage` never (R-CI-023). */
export const DELEGATION_ACTIONS: readonly CiDelegationAction[] = ['read', 'annotate', 'deploy', 'overwrite', 'delete'];

/** The lifetime a new delegation starts with: `ci.token.default_ttl`'s default, 15 minutes. */
export const DELEGATION_DEFAULT_TTL = 900;

/** The form of a delegation: its lists one entry per line, the lifetime as typed. */
export interface DelegationFormValue {
  readonly delegate: string;
  readonly description: string;
  readonly repositoryIds: string;
  readonly tenantIds: string;
  readonly repositories: string;
  readonly actions: readonly CiDelegationAction[];
  readonly maxTtlSeconds: string;
}

const lines = (text: string): string[] =>
  text
    .split(/[\n,]/)
    .map((l) => l.trim())
    .filter((l) => l !== '');

/**
 * The form of a new delegation: a delegation exists so that a team publishes its own packages from its pipelines, so it starts with
 * read and deploy; overwrite, delete and annotate are chosen on purpose. The lifetime is the installation's default (Q-UI-1861).
 */
export function emptyDelegationForm(): DelegationFormValue {
  return {
    delegate: '',
    description: '',
    repositoryIds: '',
    tenantIds: '',
    repositories: '',
    actions: ['read', 'deploy'],
    maxTtlSeconds: String(DELEGATION_DEFAULT_TTL),
  };
}

export function delegationForm(d: CiDelegationInput | CiDelegation): DelegationFormValue {
  return {
    delegate: d.delegate ?? '',
    description: d.description ?? '',
    repositoryIds: (d.allowedRepositoryIds ?? []).join('\n'),
    tenantIds: (d.allowedTenantIds ?? []).join('\n'),
    repositories: d.allowedRepositories.join('\n'),
    actions: [...d.allowedActions],
    maxTtlSeconds: d.maxTtlSeconds == null ? '' : String(d.maxTtlSeconds),
  };
}

export function delegationInput(f: DelegationFormValue): CiDelegationInput {
  const ttl = Number.parseInt(f.maxTtlSeconds, 10);
  return {
    delegate: f.delegate,
    description: f.description.trim(),
    allowedRepositoryIds: lines(f.repositoryIds),
    allowedTenantIds: lines(f.tenantIds),
    allowedRepositories: lines(f.repositories),
    allowedActions: DELEGATION_ACTIONS.filter((a) => f.actions.includes(a)),
    maxTtlSeconds: Number.isFinite(ttl) && ttl > 0 ? ttl : null,
  };
}

/** The words of a CI system's repository and tenant IDs (R-CI-031): what its people call them. */
function idWords(kind: string): { readonly repository: string; readonly tenant: string } {
  switch (kind) {
    case 'gitlab':
      return { repository: $localize`:@@ci.delegation.ids.gitlab-repo:Project IDs`, tenant: $localize`:@@ci.delegation.ids.gitlab-tenant:Group IDs` };
    case 'github':
      return { repository: $localize`:@@ci.delegation.ids.github-repo:Repository IDs`, tenant: $localize`:@@ci.delegation.ids.github-tenant:Owner IDs` };
    case 'bitbucket':
      return {
        repository: $localize`:@@ci.delegation.ids.bitbucket-repo:Repository UUIDs`,
        tenant: $localize`:@@ci.delegation.ids.bitbucket-tenant:Workspace UUIDs`,
      };
    default:
      return { repository: $localize`:@@ci.delegation.ids.repo:Repository IDs`, tenant: $localize`:@@ci.delegation.ids.tenant:Group IDs` };
  }
}

/**
 * A delegation of an issuer's mappings (R-UI-035, R-CI-023): its delegate (a user or a group from the person search), the IDs at the CI
 * system its mappings may pin (one per line, or picked at the provider where the issuer has a picker, R-CI-038), the repositories of
 * Quader they may grant on (selectors, one per line), the actions without `manage` and the lifetime bound, a value in the field. A
 * narrowing the server refuses (`409 mappings_outside_delegation`) names the mappings that would fall outside, each a link to it.
 */
@Component({
  selector: 'quader-ci-delegation-form',
  imports: [AgentMark, Busy, Checkbox, ErrorNotice, ErrorSummary, Help, Loading, Needs, PageHeader, PrincipalField, RouterLink, TextField],
  template: `
    <quader-page-header [heading]="heading()" />
    <p class="subject" translate="no">{{ issuer() }}</p>
    <quader-needs capability="ci:write" />

    @if (loadError(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    @if (saveError(); as e) {
      @if (summaryItems().length > 0) {
        <quader-error-summary [items]="summaryItems()" [error]="e" />
      } @else {
        <quader-error-notice [error]="e" />
      }
      @if (outside().length > 0) {
        <section class="outside" role="alert" aria-labelledby="ci-d-outside" data-testid="ci-delegation-outside">
          <h2 id="ci-d-outside" i18n="@@ci.delegation.outside-title">Mappings outside the change</h2>
          <p i18n="@@ci.delegation.outside-text">These mappings of the delegation would fall outside it. Change or delete them first, then save the delegation again.</p>
          <ul>
            @for (name of outside(); track name) {
              <li>
                <a [routerLink]="['/admin/ci', issuer(), 'mappings', name]" [queryParams]="{ delegation: delegation() }" translate="no">{{ name }}</a>
              </li>
            }
          </ul>
        </section>
      }
    }

    @if (!loadError() && (isNew() || loaded())) {
      <form data-agent-form="createCiDelegation replaceCiDelegation" (submit)="save($event)" novalidate>
        <fieldset class="plain" [disabled]="!writable()">
          <legend class="visually-hidden" i18n="@@ci.delegation.legend">Delegation</legend>

          <section class="card" aria-labelledby="ci-d-general">
            <h2 id="ci-d-general" tabindex="-1" i18n="@@ci.delegation.general">Delegate</h2>
            <div class="form-grid wide">
              <quader-principal-field
                i18n-label="@@ci.delegation.delegate"
                label="User or group"
                name="delegate"
                [kinds]="delegateKinds"
                [value]="delegateRefs()"
                (valueChange)="patch({ delegate: $event[0] ?? '' })"
                [readonly]="!writable()"
                [error]="fieldError('/delegate')"
                i18n-help="@@ci.delegation.delegate-help"
                help="It writes the mappings of the delegation, from the main area's CI mappings. A group's members do so each."
              />
              <quader-agent-mark [on]="marks.has('delegate')" />
              <quader-text-field
                width="name"
                i18n-label="@@ci.delegation.description"
                label="Description"
                name="description"
                [value]="form().description"
                (valueChange)="patch({ description: $event })"
                [error]="fieldError('/description')"
              />
              <quader-agent-mark [on]="marks.has('description')" />
            </div>
          </section>

          <section class="card" aria-labelledby="ci-d-ids">
            <h2 id="ci-d-ids" tabindex="-1" i18n="@@ci.delegation.ids">CI repositories</h2>
            <p class="muted" i18n="@@ci.delegation.ids-hint">A mapping of the delegation pins one of these IDs, which a rename at the CI system does not change.</p>
            @if (browse() && writable()) {
              <div class="pick-row">
                <button type="button" class="btn btn-default" data-testid="ci-delegation-pick" (click)="openPicker()">
                  <span class="material-icons" aria-hidden="true">travel_explore</span>
                  {{ pickLabel() }}
                </button>
              </div>
            }
            <div class="form-grid wide">
              <quader-text-field
                width="name"
                [label]="words().repository"
                name="repositoryIds"
                type="textarea"
                [value]="form().repositoryIds"
                (valueChange)="patch({ repositoryIds: $event })"
                [hint]="idHint(repositoryClaim())"
                [error]="underError('/allowedRepositoryIds')"
              />
              <quader-agent-mark [on]="marks.has('allowedRepositoryIds')" />
              <quader-text-field
                width="name"
                [label]="words().tenant"
                name="tenantIds"
                type="textarea"
                [value]="form().tenantIds"
                (valueChange)="patch({ tenantIds: $event })"
                [hint]="tenantHint()"
                [error]="underError('/allowedTenantIds')"
              />
              <quader-agent-mark [on]="marks.has('allowedTenantIds')" />
            </div>
            @if (pickedLabels().length > 0) {
              <ul class="picked muted" data-testid="ci-delegation-picked">
                @for (l of pickedLabels(); track l.id) {
                  <li><span translate="no">{{ l.id }}</span>&ngsp;<span translate="no">{{ l.label }}</span></li>
                }
              </ul>
            }
          </section>

          <section class="card" aria-labelledby="ci-d-grants">
            <h2 id="ci-d-grants" tabindex="-1" i18n="@@ci.delegation.grants">What its mappings may grant</h2>
            <div class="form-grid wide">
              <quader-text-field
                width="full"
                i18n-label="@@ci.delegation.repositories"
                label="Repositories"
                name="repositories"
                type="textarea"
                [value]="form().repositories"
                (valueChange)="patch({ repositories: $event })"
                [required]="true"
                i18n-hint="@@ci.delegation.repositories-hint"
                hint="One project/key or pattern per line, such as web/npm-team-*. No template."
                [error]="underError('/allowedRepositories')"
              />
              <quader-agent-mark [on]="marks.has('allowedRepositories')" />
              <fieldset class="actions-set">
                <legend class="field-label">
                  <span class="help-anchor" i18n="@@ci.delegation.actions">Actions</span><quader-help [text]="actionsHelp" [about]="actionsName" />
                </legend>
                @for (a of actions; track a) {
                  <quader-checkbox [checked]="form().actions.includes(a)" (checkedChange)="toggleAction(a, $event)">{{ a }}</quader-checkbox>
                }
                @if (underError('/allowedActions'); as text) {
                  <p class="field-error">{{ text }}</p>
                }
                <quader-agent-mark [on]="marks.has('allowedActions')" />
              </fieldset>
              <quader-text-field
                width="duration"
                i18n-label="@@ci.delegation.max-ttl"
                label="Maximum token lifetime (seconds)"
                name="maxTtlSeconds"
                type="number"
                [value]="form().maxTtlSeconds"
                (valueChange)="patch({ maxTtlSeconds: $event })"
                [hint]="ttlHint()"
                [error]="fieldError('/maxTtlSeconds')"
              />
              <quader-agent-mark [on]="marks.has('maxTtlSeconds')" />
            </div>
          </section>
        </fieldset>

        <div class="row-actions">
          @if (writable()) {
            <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()">
              @if (isNew()) {
                <ng-container i18n="@@ci.delegation.create">Create delegation</ng-container>
              } @else {
                <ng-container i18n="@@ci.delegation.save">Save delegation</ng-container>
              }
            </button>
          }
          <a class="btn btn-default" [routerLink]="['/admin/ci', issuer()]" [queryParams]="{ tab: 'delegations' }" i18n="@@ci.delegation.cancel">Cancel</a>
        </div>
      </form>
    } @else if (!loadError()) {
      <quader-loading size="page" i18n="@@ci.delegation.loading">Loading the delegation.</quader-loading>
    }
  `,
  styleUrls: ['../../shared/access/access.scss', './mapping-editor.scss'],
  styles: `
    .outside {
      margin-block: var(--quader-space-3);
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 2px solid var(--quader-status-bad);
      border-radius: var(--quader-radius-m);
    }
    .outside h2 {
      margin: 0 0 var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .outside ul {
      margin: 0;
      padding-inline-start: var(--quader-space-4);
    }
    .picked {
      margin: 0;
      padding-inline-start: var(--quader-space-4);
      overflow-wrap: anywhere;
    }
  `,
})
export class DelegationForm implements HasUnsavedChanges {
  /** Route parameter `:issuer`. */
  readonly issuer = input.required<string>();
  /** Route parameter `:delegation`: absent for a new delegation. */
  readonly delegation = input<string | undefined>();

  private readonly api = inject(CiApi);
  private readonly accountsApi = inject(CiAccountsApi);
  private readonly conflicts = inject(ConflictResolver);
  private readonly drafts = inject(DraftStore);
  private readonly notifier = inject(Notifier);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly dialog = inject(QuaderDialog);
  private readonly navigation = inject(BrowserNavigation);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly delegateKinds: readonly PrincipalKind[] = ['user', 'group'];
  protected readonly actions = DELEGATION_ACTIONS;
  protected readonly actionsName = $localize`:@@ci.delegation.actions:Actions`;
  protected readonly actionsHelp = $localize`:@@ci.delegation.actions-help:The most a mapping of the delegation may grant. Manage is never delegated.`;

  protected readonly isNew = computed(() => this.delegation() === undefined);
  protected readonly form = signal<DelegationFormValue>(emptyDelegationForm());
  protected readonly loaded = signal<Versioned<CiDelegation> | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly saveError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  private baseline = JSON.stringify(delegationInput(emptyDelegationForm()));

  private readonly issuerFacts = signal<CiIssuer | null>(null);
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly writable = computed(() => this.session.has('ci:write'));
  protected readonly dirty = computed(() => this.writable() && JSON.stringify(delegationInput(this.form())) !== this.baseline);

  private readonly profile = computed(() => {
    const i = this.issuerFacts();
    return i ? profileOf(this.profiles(), i.kind, i.recipe) : null;
  });
  protected readonly words = computed(() => idWords(this.issuerFacts()?.kind ?? ''));
  protected readonly repositoryClaim = computed(() => {
    const i = this.issuerFacts();
    const p = i?.kind === 'generic' && i.repositoryClaim ? i.repositoryClaim : this.profile()?.roles.repositoryId;
    return p?.join(' › ') ?? '';
  });
  private readonly tenantClaim = computed(() => this.profile()?.roles.tenantId?.join(' › ') ?? '');

  protected readonly heading = computed(() => {
    if (this.isNew()) return $localize`:@@ci.delegation.heading-new:New delegation`;
    const name = delegateParts(this.loaded()?.value.delegate ?? null)?.name;
    return name ? $localize`:@@ci.delegation.heading:Delegation to ${name}:name:` : $localize`:@@ci.delegation.heading-none:Delegation without a delegate`;
  });
  protected readonly delegateRefs = computed(() => (this.form().delegate ? [this.form().delegate] : []));
  protected readonly ttlHint = computed(() => {
    const ttl = Number.parseInt(this.form().maxTtlSeconds, 10);
    return Number.isFinite(ttl) && ttl > 0
      ? $localize`:@@ci.delegation.max-ttl-hint:${formatDuration(ttl, this.locale)}:lifetime:. A mapping of the delegation that names no lifetime takes this one.`
      : $localize`:@@ci.delegation.max-ttl-empty:Empty: the limit of the issuer and of the installation.`;
  });

  /** The names of the mappings a `409 mappings_outside_delegation` listed (Q-CI-96). */
  protected readonly outside = computed<readonly string[]>(() => {
    const e = this.saveError();
    const listed = e?.code === 'mappings_outside_delegation' ? e.problem?.['mappings'] : null;
    return Array.isArray(listed) ? listed.filter((m): m is string => typeof m === 'string').map(mappingNameOf) : [];
  });

  /** The picker's connection of the issuer and the user's accounts there (R-CI-038); null where the issuer has none. */
  protected readonly browse = signal<{ readonly provider: CiProviderChoice; readonly accounts: readonly ConnectedAccount[] } | null>(null);
  protected readonly pickLabel = computed(() => {
    const b = this.browse();
    return b ? $localize`:@@ci.editor.pick:Pick from ${providerName(b.provider.kind)}:provider:…` : '';
  });
  /** What the picks showed of their IDs (R-CI-038): the delegation keeps the IDs, the form shows their paths while it is open. */
  protected readonly picked = signal<Readonly<Record<string, string>>>({});
  protected readonly pickedLabels = computed(() => {
    const ids = new Set([...lines(this.form().repositoryIds), ...lines(this.form().tenantIds)]);
    return Object.entries(this.picked())
      .filter(([id]) => ids.has(id))
      .map(([id, label]) => ({ id, label }));
  });
  private pickAfterLoad = false;
  /** The fields the assistant set (R-AGENT-014). */
  protected readonly marks = new AgentMarks();
  private readonly forms = inject(AgentForms);
  private readonly destroyed = inject(DestroyRef);
  private hooked = false;

  constructor() {
    this.drafts.track(() => (this.dirty() ? delegationInput(this.form()) : null), this.destroyed);
    effect(() => {
      this.issuer();
      const id = this.delegation();
      untracked(() => {
        this.hook(id === undefined);
        void this.load();
      });
    });
  }

  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014), registered once the route tells a new delegation from a stored one: each member of
   * the API sets the field that holds it, the lists one entry per line. Without ci:write the form takes none; the person saves.
   */
  private hook(isNew: boolean): void {
    if (this.hooked) return;
    this.hooked = true;
    const open = (): string | null => (this.writable() ? null : 'no value: changing a delegation needs ci:write');
    const list = (key: 'repositoryIds' | 'tenantIds' | 'repositories'): FillField =>
      guarded(
        lineList(
          () => this.form()[key],
          (text) => this.patch({ [key]: text }),
          (text) => delegationInput({ ...emptyDelegationForm(), [key]: text })[key === 'repositoryIds' ? 'allowedRepositoryIds' : key === 'tenantIds' ? 'allowedTenantIds' : 'allowedRepositories'] ?? [],
        ),
        open,
      );
    const fields: Record<string, FillField> = {
      delegate: guarded(
        {
          read: () => this.form().delegate,
          write: (v) => {
            if (typeof v !== 'string' || !delegateParts(v) || v.length > 256) return 'user:<name> or group:<name>';
            this.patch({ delegate: v });
            return null;
          },
        },
        open,
      ),
      description: guarded(
        {
          read: () => this.form().description,
          write: (v) => {
            if (typeof v !== 'string') return 'a text';
            this.patch({ description: v });
            return null;
          },
        },
        open,
      ),
      allowedRepositoryIds: list('repositoryIds'),
      allowedTenantIds: list('tenantIds'),
      allowedRepositories: list('repositories'),
      allowedActions: guarded(
        {
          read: () => delegationInput(this.form()).allowedActions,
          write: (v) => {
            if (!Array.isArray(v) || !v.every((a) => (DELEGATION_ACTIONS as readonly unknown[]).includes(a))) return `a list of ${DELEGATION_ACTIONS.join(', ')}`;
            this.patch({ actions: DELEGATION_ACTIONS.filter((a) => (v as unknown[]).includes(a)) });
            return null;
          },
        },
        open,
      ),
      maxTtlSeconds: guarded(
        {
          read: () => delegationInput(this.form()).maxTtlSeconds,
          write: (v) => {
            if (v !== null && (typeof v !== 'number' || !Number.isInteger(v) || v < 1)) return 'a whole number of seconds from 1, or null for the issuer\'s bound alone';
            this.patch({ maxTtlSeconds: v === null ? '' : String(v) });
            return null;
          },
        },
        open,
      ),
    };
    this.forms.register(
      {
        form: isNew ? 'createCiDelegation' : 'replaceCiDelegation',
        values: () => delegationInput(this.form()),
        fill: (given) => fillFields(given, { fields, marks: this.marks }),
      },
      this.destroyed,
    );
  }

  hasUnsavedChanges(): boolean {
    return this.dirty() && !this.busy();
  }

  protected patch(change: Partial<DelegationFormValue>): void {
    this.form.update((f) => ({ ...f, ...change }));
  }
  protected toggleAction(a: CiDelegationAction, on: boolean): void {
    this.patch({ actions: on ? [...this.form().actions, a] : this.form().actions.filter((x) => x !== a) });
  }
  protected idHint(claim: string): string {
    return claim
      ? $localize`:@@ci.delegation.ids-claim:One ${claim}:claim: per line.`
      : $localize`:@@ci.delegation.ids-line:One per line.`;
  }
  protected tenantHint(): string {
    const claim = this.tenantClaim();
    return claim
      ? $localize`:@@ci.delegation.tenant-claim:One ${claim}:claim: per line: every repository below it.`
      : $localize`:@@ci.delegation.tenant-line:One per line: every repository below it.`;
  }

  protected readonly summaryItems = computed<readonly SummaryItem[]>(() => {
    const e = this.saveError();
    if (!e) return [];
    const section = (p: string): string =>
      p === '/delegate' || p === '/description' ? 'ci-d-general' : p.startsWith('/allowedRepositoryIds') || p.startsWith('/allowedTenantIds') ? 'ci-d-ids' : 'ci-d-grants';
    return [...e.fieldErrors].map(([pointer, problem]) => ({ label: this.fieldName(pointer), message: fieldMessage(problem), targetId: section(pointer) }));
  });

  private fieldName(pointer: string): string {
    if (pointer === '/delegate') return $localize`:@@ci.delegation.delegate:User or group`;
    if (pointer === '/description') return $localize`:@@ci.delegation.description:Description`;
    if (pointer.startsWith('/allowedRepositoryIds')) return this.words().repository;
    if (pointer.startsWith('/allowedTenantIds')) return this.words().tenant;
    if (pointer.startsWith('/allowedRepositories')) return $localize`:@@ci.delegation.repositories:Repositories`;
    if (pointer.startsWith('/allowedActions')) return $localize`:@@ci.delegation.actions:Actions`;
    if (pointer === '/maxTtlSeconds') return $localize`:@@ci.delegation.max-ttl:Maximum token lifetime (seconds)`;
    return $localize`:@@ci.delegation.general:Delegate`;
  }
  protected fieldError(pointer: string): string | null {
    const p = this.saveError()?.fieldErrors.get(pointer);
    return p ? fieldMessage(p) : null;
  }
  protected underError(pointer: string): string | null {
    const e = this.saveError();
    const first = e ? [...e.fieldErrors].find(([p]) => p === pointer || p.startsWith(`${pointer}/`)) : undefined;
    return first ? fieldMessage(first[1]) : null;
  }

  /** The delegation's fields by the form's labels, for the conflict dialog (R-UI-042). */
  private conflictFields(): ConflictFields {
    const list = (v: unknown): string => (Array.isArray(v) ? v.join(', ') : String(v ?? ''));
    return {
      '/delegate': $localize`:@@ci.delegation.delegate:User or group`,
      '/description': $localize`:@@ci.delegation.description:Description`,
      '/allowedRepositoryIds': { label: this.words().repository, show: list },
      '/allowedTenantIds': { label: this.words().tenant, show: list },
      '/allowedRepositories': { label: $localize`:@@ci.delegation.repositories:Repositories`, show: list },
      '/allowedActions': { label: $localize`:@@ci.delegation.actions:Actions`, show: list },
      '/maxTtlSeconds': $localize`:@@ci.delegation.max-ttl:Maximum token lifetime (seconds)`,
    };
  }

  protected async load(): Promise<void> {
    this.saveError.set(null);
    try {
      const [issuer, profiles, stored] = await Promise.all([
        this.api.getIssuer(this.issuer()),
        this.api.profiles().catch(() => [] as readonly CiProfile[]),
        this.delegation() === undefined ? Promise.resolve(null) : this.api.getDelegation(this.issuer(), this.delegation()!),
      ]);
      this.issuerFacts.set(issuer.value);
      this.profiles.set(profiles);
      this.loaded.set(stored);
      this.form.set(stored ? delegationForm(stored.value) : emptyDelegationForm());
      this.baseline = JSON.stringify(delegationInput(this.form()));
      this.loadError.set(null);
      this.restoreDraft();
      this.returnFromConnect();
      await this.loadBrowse().catch(() => this.browse.set(null));
    } catch (e) {
      this.loaded.set(null);
      this.loadError.set(asApiError(e));
    }
  }

  /** The entries kept across a re-authentication or a connect at the provider (R-UI-042) fill the form again. */
  private restoreDraft(): void {
    if (!this.writable()) return;
    const draft = this.drafts.take<CiDelegationInput>();
    if (!draft || typeof draft !== 'object' || !Array.isArray(draft.allowedRepositories)) return;
    this.form.set(delegationForm(draft));
    this.notifier.status($localize`:@@ci.delegation.draft-restored:Your entries were restored. Save the delegation again.`);
  }

  private async loadBrowse(): Promise<void> {
    const name = this.issuerFacts()?.browseProvider;
    if (!name || !this.writable()) {
      this.browse.set(null);
      return;
    }
    const [offer, own] = await Promise.all([this.accountsApi.offer(), this.accountsApi.own()]);
    const provider = offer.items.find((p) => p.name === name);
    this.browse.set(provider ? { provider, accounts: own.filter((a) => a.provider === name) } : null);
    if (this.pickAfterLoad && provider) {
      this.pickAfterLoad = false;
      void this.openPicker();
    }
  }

  /** Back from the connect flow (R-UI-281): a connected account opens the picker; the query of the bounce is removed. */
  private returnFromConnect(): void {
    const q = this.route.snapshot.queryParamMap;
    if (q.get('pick') !== '1') return;
    if (q.get('connect') === 'connected') this.pickAfterLoad = true;
    void this.router.navigate([], { queryParams: { pick: null, connect: null, provider: null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /**
   * **Pick from GitHub…** (R-CI-038): the picker's condition gives the ID of the tenant or the repository picked, which joins its list;
   * its path is shown beside it while the form is open.
   */
  protected async openPicker(): Promise<void> {
    const b = this.browse();
    if (!b) return;
    let account = b.accounts.find((a) => a.activeUntil !== null) ?? null;
    if (!account) {
      account = await this.connect(b.provider);
      if (!account) return;
    }
    const data: PickerData = {
      issuer: this.issuer(),
      project: null,
      account,
      provider: b.provider,
      only: null,
      environments: false,
      write: false,
      unconfirmed: null,
      reconnect: () => {
        ref.close();
        void this.connect(b.provider).then((a) => (a ? this.openPicker() : undefined));
      },
    };
    const ref = this.dialog.open<PipelinePicker, PickerData, CiPickCondition>(PipelinePicker, { data, maxWidth: '40rem', width: '40rem' });
    const picked = await firstValueFrom(ref.closed);
    if (picked) this.applyPick(picked);
  }

  private async connect(provider: CiProviderChoice): Promise<ConnectedAccount | null> {
    if (provider.startUrl) {
      this.drafts.keep(delegationInput(this.form()));
      const here = new URL(this.navigation.current(), 'https://quader.invalid');
      here.searchParams.set('pick', '1');
      this.navigation.assign(`${provider.startUrl}?return_to=${encodeURIComponent(here.pathname + here.search)}`);
      return null;
    }
    const ref = this.dialog.open<ConnectTokenDialog, CiProviderChoice, ConnectedAccount>(ConnectTokenDialog, { data: provider, maxWidth: '36rem' });
    const connected = await firstValueFrom(ref.closed);
    if (connected) this.browse.update((b) => (b ? { ...b, accounts: [...b.accounts, connected] } : b));
    return connected ?? null;
  }

  /** The repository's or the tenant's ID of a pick joins its list; a branch or an environment of the pick is not a delegation's. */
  private applyPick(picked: CiPickCondition): void {
    const repo = this.repositoryClaim();
    const tenant = this.tenantClaim();
    const leaves = picked.match.all ?? [picked.match];
    const add = (text: string, id: string): string => (lines(text).includes(id) ? text : [text.trim(), id].filter((s) => s !== '').join('\n'));
    for (const leaf of leaves) {
      const claim = leaf.path ? leaf.path.join(' › ') : (leaf.claim ?? '');
      const id = leaf.equals === undefined ? null : String(leaf.equals);
      if (id === null) continue;
      if (claim === repo) this.patch({ repositoryIds: add(this.form().repositoryIds, id) });
      else if (claim === tenant) this.patch({ tenantIds: add(this.form().tenantIds, id) });
    }
    this.picked.update((p) => ({ ...p, ...picked.labels }));
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.writable()) return;
    const body = delegationInput(this.form());
    this.busy.set(true);
    this.saveError.set(null);
    try {
      const stored = this.loaded();
      if (stored === null) {
        await this.api.createDelegation(this.issuer(), body);
        this.baseline = JSON.stringify(body);
        this.marks.clear();
        this.notifier.status($localize`:@@ci.delegation.created:Delegation created.`);
        await this.router.navigate(['/admin/ci', this.issuer()], { queryParams: { tab: 'delegations' } });
        return;
      }
      const patch = changedMembers(body, stored.value);
      if (Object.keys(patch).length === 0) return;
      const result = await this.conflicts.save<CiDelegation>({
        etag: stored.etag,
        patch,
        fields: this.conflictFields(),
        send: (etag, current) =>
          this.api.replaceDelegation(
            this.issuer(),
            stored.value.id,
            current === null ? body : overwriteBody(body, patch, delegationInput(delegationForm(current)), stored.value),
            etag,
          ),
        reload: () => this.api.getDelegation(this.issuer(), stored.value.id),
      });
      if (result.outcome === 'dismissed') return;
      this.loaded.set(result.current);
      this.form.set(delegationForm(result.current.value));
      this.baseline = JSON.stringify(delegationInput(this.form()));
      if (result.outcome === 'saved') {
        this.marks.clear();
        this.notifier.status($localize`:@@ci.delegation.saved:Delegation saved.`);
      }
    } catch (e) {
      const error = asApiError(e);
      if (error.code === 'reauthentication_required') this.drafts.keep(body);
      this.saveError.set(error);
    } finally {
      this.busy.set(false);
    }
  }
}
