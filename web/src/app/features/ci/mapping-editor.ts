import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Checkbox } from '../../shared/ui/checkbox';
import { formatDuration } from '../../shared/access/duration';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { BrowserNavigation } from '../../core/browser-navigation';
import { providerName } from '../../shared/ci-account-words';
import { CiConnect } from '../../shared/ci-connect';
import { QuaderDialog } from '../../shared/ui/dialog';
import { ConnectTokenDialog } from '../profile/connected-accounts-dialogs';
import { PickerData, PipelinePicker, bitbucketWorkspace } from './pipeline-picker';
import { CiApi, CiCondition, CiDelegation, CiGrants, CiMapping, CiMappingInput, CiPickCondition, CiProfile, CiWarning, SnippetFormat } from '../../api/ci-api';
import { FieldProblem } from '../../api/problem';
import { PolicyApi } from '../../api/authz-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { RepositoriesApi, Versioned } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { ConflictFields, ConflictResolver } from '../../shared/conflict-dialog';
import { DraftStore } from '../../shared/drafts';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { SettlesOnEdit } from '../../shared/field-edit';
import { ErrorSummary, ProblemWords, SummaryItem, fieldMessage, problemsAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { ProjectNeeds, ciWriteState } from '../projects/project-access';
import { Needs } from '../../shared/access/needs';
import { CiWarnings, DelegationScope, UnconfirmedNote, changedMembers, ciExternalNote, ciRoutes, overwriteBody } from './ci-common';
import { DelegationPin, delegationPins, outsideDelegationText } from './delegation-words';
import { OwnRights, heldActions, heldRepositories, holdsEverywhere, outsideOwnRightsText } from './own-rights-words';
import { SessionApi } from '../../api/session-api';
import { LoginApi } from '../../api/login-api';
import { Disclosure } from '../../shared/ui/disclosure';
import { ManagedByNote } from '../../shared/ui/managed-by-note';
import { managedConfirmLine, mappingRestricted } from '../../shared/managed-by';
import { Confirm } from '../../shared/confirm-dialog';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, unless } from '../../shared/agent-fill-map';
import {
  ClaimGroupsForm,
  INLINE_ACTIONS,
  TriggeringUserForm,
  claimGroupsDefaults,
  followsSubject,
  InlineRow,
  MappingForm,
  conditionFromNode,
  depthOf,
  emptyMappingForm,
  foldedPins,
  formFromMapping,
  inputFromForm,
  leafCount,
  missingWritePins,
  newInlineRow,
  nextPriority,
  nodeFromCondition,
  pinsProject,
  summarizeCondition,
  summarizeGrants,
  unprotectedWrite,
  withPin,
  withProtectedRef,
  writes,
} from './ci-model';
import { ConditionBuilder } from './condition-builder';
import { IssuerProfileInput, factsOf, pathLabel } from './ci-profiles';
import { NamePicker } from './name-picker';
import { NoSnippet } from './no-snippet';
import { PageHeader } from '../../shared/ui/page-header';
import { PrincipalField, choiceFromRef, refOf } from '../../shared/ui/principal-field';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';

/** The members of the grants that follow the job's subject (R-CI-024): a refusal at one of them opens their disclosure. */
const DERIVED_POINTERS = ['/grants/serviceAccounts', '/grants/groupsFromClaim', '/grants/triggeringUser'];

/**
 * The mapping editor (R-UI-035, R-CI-009 to R-CI-014): a mapping of the system tier of an issuer, or, with
 * a project key, of that project's tier, bounded as the server bounds it (Q-CI-26): the project's repositories
 * and policies are offered, there are no groups, and the name is bare within the project. The
 * condition is built as a tree (all, any, not and conditions on claims) or edited as JSON; the grants
 * are policies, groups (system tier only) and inline grants; the options carry the visible warning
 * for unprotected refs. The checks here only mirror what the server refuses so that the hint comes
 * before the save; the server decides. A save shows the warnings it returns, and a refusal shows its
 * reason next to the member it names.
 *
 * With a delegation (R-CI-023) the editor writes that delegation's tier: the pin offers only the delegation's IDs, the inline grants
 * its repositories and its actions, there are no policies and no groups, a new mapping starts with the delegation's lifetime, and a
 * `403 outside_delegation` says at each member it names what the delegation allows there. Its delegate reads no issuer: what a
 * mapping of the issuer needs comes with the delegation (`issuerProfile`).
 *
 * A Maintainer of a project that is not its Owner writes the project's mappings within its own rights (R-CI-019, Q-CI-97, Q-CI-98): the
 * editor asks its own check (R-AUTHZ-023) what it holds on each repository of the project and offers only those repositories and actions,
 * `@any` only where it holds the actions on every one; a `403 outside_own_rights` says at each member it names why.
 *
 * The grants that follow the job's subject (R-CI-024) are a closed disclosure of the grants, open when one of them is set (Q-UI-1862):
 * the bound by the person who started the job in every tier, the service accounts and the groups a claim names in the system tier only,
 * the groups of a claim not on a public issuer. The login provider of the bound is chosen from the providers of the sign-in screen; one
 * of another issuer is said at its select by the save's refusal (Q-UI-1863).
 */
@Component({
  selector: 'quader-ci-mapping-editor',
  imports: [Loading, Busy, 
    AgentMark,
    PageHeader,
    Checkbox,
    Disclosure,
    RouterLink,
    CiWarnings,
    ConditionBuilder,
    UnconfirmedNote,
    CopyButton,
    ErrorNotice,
    NoSnippet,
    ErrorSummary,
    NamePicker,
    Needs,
    PrincipalField,
    ProjectNeeds,
    SelectField,
    SettlesOnEdit,
    TextField,
    ManagedByNote,
  ],
  templateUrl: './mapping-editor.html',
  styleUrls: ['../../shared/access/access.scss', './mapping-editor.scss'],
})
export class MappingEditor implements HasUnsavedChanges {
  /** Route parameter `:issuer`, or the query parameter of a new project mapping. */
  readonly issuer = input<string | undefined>();
  /** Route parameter `:mapping`; absent when a new mapping is made. */
  readonly mapping = input<string | undefined>();
  /** Route parameter `:project`: the project of a project's mapping. */
  readonly project = input<string | null>(null);
  /** The editor stands in the CI view's dialog (R-UI-279): the dialog names the mapping, so the page's heading is left out. */
  readonly embedded = input(false);
  /** Query parameter `delegation`: the ID of the delegation whose tier the mapping is of (R-CI-023). */
  readonly delegation = input<string | null>(null);
  /** Route data `delegate`: the editor is the delegate's own, under `/ci` (Q-UI-1860). */
  readonly delegate = input(false);
  /** A save of a stored mapping went through: the CI view's dialog closes and the view reads again. */
  readonly saved = output<void>();

  private readonly api = inject(CiApi);
  private readonly policiesApi = inject(PolicyApi);
  private readonly repositoriesApi = inject(RepositoriesApi);
  private readonly conflicts = inject(ConflictResolver);
  private readonly drafts = inject(DraftStore);
  private readonly notifier = inject(Notifier);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly accountsApi = inject(CiAccountsApi);
  private readonly sessionApi = inject(SessionApi);
  private readonly loginApi = inject(LoginApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly confirmer = inject(Confirm);
  private readonly navigation = inject(BrowserNavigation);
  private readonly connecting = inject(CiConnect);
  protected readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  /**
   * The picker of R-UI-281: the provider connection the issuer's CI system is browsed with and the user's accounts there, null where
   * the issuer has none (a CI system without a picker, Q-CI-81) or the editor is read-only.
   */
  protected readonly browse = signal<{ readonly provider: CiProviderChoice; readonly accounts: readonly ConnectedAccount[] } | null>(null);
  protected readonly pickLabel = computed(() => {
    const b = this.browse();
    return b ? $localize`:@@ci.editor.pick:Pick from ${providerName(b.provider.kind)}:provider:…` : '';
  });
  /** What a connect that came back without an account says, once (R-UI-281). */
  protected readonly connectOutcome = signal<string | null>(null);
  /** The editor came back from a connect to pick (`?pick=1`): the picker opens once the issuer's picker is known. */
  private pickAfterLoad = false;

  /** The delegation's tier the editor writes, and whether it is the delegate's screen; null for the system and a project's tier. */
  protected readonly scope = computed<DelegationScope | null>(() => {
    const id = this.delegation();
    return id ? { id, delegate: this.delegate() } : null;
  });
  /** The delegation of the tier: its IDs, repositories, actions, lifetime and what its delegate sees of the issuer. */
  protected readonly bounds = signal<CiDelegation | null>(null);
  /** The claims the delegation's IDs are pinned on, each with its IDs (R-CI-023): the profile's repository and tenant ID claims. */
  protected readonly pins = computed<readonly DelegationPin[]>(() => {
    const b = this.bounds();
    return b ? delegationPins(b, this.facts().profile, this.issuerFacts()) : [];
  });
  /** The editor writes a project's mapping within the caller's own rights: a Maintainer that is not the Owner (R-CI-019, Q-CI-97). */
  protected readonly ownBound = computed(() => !!this.project() && !this.scope() && this.session.writesCiWithinOwnRights(this.project()));
  /** What the Maintainer holds on each repository of the project, from its own check; null where the editor is not bounded by it. */
  protected readonly ownRights = signal<OwnRights | null>(null);
  /**
   * The actions an inline grant offers: the delegation's, the Maintainer's own, or every inline action. A Maintainer's choices keep every
   * action the form already holds (a mapping an Owner wrote may hold one it does not), so none is dropped unseen; the server refuses it.
   */
  protected readonly actionChoices = computed<readonly string[]>(() => {
    const own = this.ownRights();
    const delegated = this.bounds()?.allowedActions;
    if (delegated) return delegated;
    if (!own) return INLINE_ACTIONS;
    const held = heldActions(own, INLINE_ACTIONS);
    const present = this.form().inline.flatMap((r) => r.actions);
    return INLINE_ACTIONS.filter((a) => held.includes(a) || present.includes(a));
  });
  /** The project's repositories the quick choices offer: those the Maintainer holds an action on, or every one. */
  protected readonly offeredRepositories = computed<readonly string[]>(() => {
    const own = this.ownRights();
    return own ? heldRepositories(own, this.projectRepositories()) : this.projectRepositories();
  });
  /** `@any` is offered where it stays within the caller's rights: always but to a Maintainer who does not hold read everywhere. */
  protected readonly offersAny = computed(() => {
    const own = this.ownRights();
    return !own || holdsEverywhere(own, ['read']);
  });

  protected readonly issuerChoice = signal('');
  protected readonly issuerName = computed(() => this.issuer() || this.issuerChoice());
  protected readonly isNew = computed(() => this.mapping() === undefined);
  protected readonly issuerNames = signal<readonly SelectOption[]>([]);
  protected readonly issuersLoading = signal(true);

  protected readonly form = signal<MappingForm>(emptyMappingForm(10));
  protected readonly loaded = signal<Versioned<CiMapping> | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly saveError = signal<ApiError | null>(null);
  protected readonly warnings = signal<readonly CiWarning[]>([]);
  protected readonly busy = signal(false);
  private baseline = '';

  protected readonly policyOptions = signal<readonly string[] | null>(null);
  /** The pickers are the same control while their lists load, held and saying so (Q-UI-334). */
  protected readonly policiesLoading = signal(true);
  /** The first failure of the editor's other reads (policies, repositories, issuers, the issuer's audience), kept until they answer. */
  protected readonly contextError = signal<ApiError | null>(null);
  protected readonly loadingPolicies = $localize`:@@ci.editor.policies-loading:Loading policies…`;
  /** The groups of a system mapping are chosen from the shared field (R-UI-150); the mapping keeps their names. */
  protected readonly groupKinds = ['group'] as const;
  protected readonly groupRefs = computed(() => this.form().groups.map((g) => refOf('group', g)));
  protected groupNames(refs: readonly string[]): string[] {
    return refs.map((r) => choiceFromRef(r).name);
  }
  protected readonly loadingIssuers = $localize`:@@ci.editor.issuers-loading:Loading issuers…`;
  protected readonly projectRepositories = signal<readonly string[]>([]);
  /** A project's mapping names bare keys, a system mapping `<project>/<key>` (R-AUTHZ-004). */
  /** The lifetime's hint: the bound of the delegation in its tier (R-CI-023), else the issuer's and the installation's. */
  protected readonly ttlHint = computed(() => {
    const ttl = this.bounds()?.maxTtlSeconds;
    return ttl
      ? $localize`:@@ci.editor.max-ttl-hint-delegation:At most the delegation's ${formatDuration(ttl, this.locale)}:lifetime:; empty takes it.`
      : $localize`:@@ci.editor.max-ttl-hint:Empty: the limit of the issuer and of the installation.`;
  });
  protected readonly repositoriesHint = computed(() =>
    this.delegation()
      ? $localize`:@@ci.editor.repositories-hint-delegation:One of the delegation's repositories, or a repository one of them covers, per line. No template.`
      : this.ownBound()
      ? $localize`:@@ci.editor.repositories-hint-own:One key per line of a repository you hold the actions on. A pattern, @any or a template only with actions you hold on every repository of the project.`
      : this.project()
      ? $localize`:@@ci.editor.repositories-hint-project:One key or pattern per line. A template needs fixed text beside the claim.`
      : $localize`:@@ci.editor.repositories-hint:One project/key or pattern per line, or a class such as @any-local. A template needs fixed text beside the claim, in the same part of project/key.`,
  );
  /** The issuer's profile facts (R-CI-031): its claims, its pin claims and the write rule its CI system takes (R-CI-011, R-CI-032). */
  private readonly issuerFacts = signal<IssuerProfileInput | null>(null);
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly facts = computed(() => factsOf(this.profiles(), this.issuerFacts()));
  protected readonly publicIssuer = computed(() => this.issuerFacts()?.publicIssuer ?? false);

  /* ---- the grants that follow the job's subject (R-CI-024, Q-UI-1862) ---- */

  /** The disclosure of the grants that follow the job's subject: closed, open when the mapping holds one or a refusal points into it. */
  protected readonly derivedOpen = signal(false);
  /** Service accounts and the groups of a claim belong to the system tier (Q-CI-99); the person's bound to every tier the editor writes. */
  protected readonly systemTier = computed(() => !this.project() && !this.delegation());
  /** On a public issuer a claim proves no membership: the groups of a claim are not offered (`claim_groups_on_public_issuer`). */
  protected readonly claimGroupsOffered = computed(() => this.systemTier() && !this.publicIssuer());
  /** The login providers of the sign-in screen (`GET /auth/login-options`, Q-UI-1863), held while they load. */
  protected readonly loginProviders = signal<readonly SelectOption[]>([]);
  protected readonly providersLoading = signal(true);
  protected readonly loadingProviders = $localize`:@@ci.editor.providers-loading:Loading login providers…`;
  /** The providers offered, with a stored one the list no longer names kept as it is, so the select never shows another. */
  protected readonly providerOptions = computed<readonly SelectOption[]>(() => {
    const list = this.loginProviders();
    const stored = this.form().triggeringUser.loginProvider;
    return stored === '' || list.some((o) => o.value === stored) ? list : [...list, { value: stored, label: stored }];
  });
  protected readonly ifUnknownOptions: readonly SelectOption[] = [
    { value: 'deny', label: $localize`:@@ci.editor.if-unknown.deny:Refuse the token` },
    { value: 'mapping_only', label: $localize`:@@ci.editor.if-unknown.mapping-only:Use the mapping's grants` },
  ];
  protected readonly subjectSet = computed(() => followsSubject(this.form()));
  protected readonly derivedHint = $localize`:@@ci.editor.derived-hint:Limit the job to what the person who started it may do, or add what service accounts and the groups a claim names may do.`;
  protected readonly derivedHintBound = $localize`:@@ci.editor.derived-hint-bound:Limit the job to what the person who started it may do.`;
  protected readonly claimTemplateHint = $localize`:@@ci.editor.claim-groups-template-hint:Made of each name of the claim: ${'{{ value }}'}:value: is the name, ${'{{ value | slug }}'}:slug: its letters and digits in lower case, joined by -.`;
  protected readonly accountKinds = ['service_account'] as const;
  protected readonly accountRefs = computed(() => this.form().serviceAccounts.map((n) => refOf('service_account', n)));
  protected accountNames(refs: readonly string[]): string[] {
    return refs.map((r) => choiceFromRef(r).name);
  }

  protected setClaimGroups(change: Partial<ClaimGroupsForm>): void {
    this.patch({ claimGroups: { ...this.form().claimGroups, ...change } });
  }
  /** A first tick fills the fields with their defaults, each a value in the field; a tick back keeps what they held. */
  protected tickClaimGroups(on: boolean): void {
    const cg = this.form().claimGroups;
    const empty = cg.claim === '' && cg.template === '' && cg.allowed === '';
    this.patch({ claimGroups: on && empty ? claimGroupsDefaults(this.issuerName(), this.issuerFacts()?.kind) : { ...cg, on } });
  }
  protected setTriggeringUser(change: Partial<TriggeringUserForm>): void {
    this.patch({ triggeringUser: { ...this.form().triggeringUser, ...change } });
  }
  /** A first tick takes the first login provider of the list, a value in the field; the save says whether its issuer fits. */
  protected tickTriggeringUser(on: boolean): void {
    const tu = this.form().triggeringUser;
    const first = this.loginProviders()[0]?.value ?? '';
    this.setTriggeringUser({ on, loginProvider: on && tu.loginProvider === '' ? first : tu.loginProvider });
  }

  protected readonly view = signal<'builder' | 'json'>('builder');
  protected readonly jsonText = signal('');
  protected readonly jsonError = signal<string | null>(null);

  protected readonly snippetFormat = signal<SnippetFormat>('npm');
  protected readonly snippet = signal<string | null>(null);
  protected readonly snippetError = signal<ApiError | null>(null);
  protected readonly snippetOpen = signal(false);

  protected readonly kindOptions: readonly SelectOption[] = [
    { value: 'packages', label: $localize`:@@ci.editor.kind.packages:Package names` },
    { value: 'paths', label: $localize`:@@ci.editor.kind.paths:Paths` },
  ];
  protected readonly ownershipOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@ci.editor.ownership.default:Default (bind the project when the actions write)` },
    { value: 'bind_project', label: $localize`:@@ci.editor.ownership.bind:Bind the package name to the project` },
    { value: 'none', label: $localize`:@@ci.editor.ownership.none:None (the mapping owns the names)` },
  ];

  /** The mapping's fields by the editor's labels, a condition as it reads and the grants as their lines (R-UI-042, Q-UI-1210). */
  private conflictFields(): ConflictFields {
    return {
      '/name': $localize`:@@ci.editor.name:Name`,
      '/description': $localize`:@@ci.editor.description:Description`,
      '/priority': $localize`:@@ci.editor.priority:Priority`,
      '/enabled': $localize`:@@ci.editor.enabled:Enabled`,
      '/match': { label: $localize`:@@ci.editor.condition:Condition`, show: (v) => summarizeCondition(v as CiCondition) },
      '/grants': { label: $localize`:@@ci.editor.grants:Grants`, show: (v) => summarizeGrants(v as CiGrants) },
      '/maxTtlSeconds': $localize`:@@ci.editor.max-ttl:Maximum token lifetime (seconds)`,
      '/options/allowUnprotectedRefs': $localize`:@@ci.editor.allow-unprotected: Allow unprotected refs to use write grants `.trim(),
    };
  }

  /** The bounds of the screen: the system administrators', or the Owners' of the project. */
  protected readonly state = computed(() => ciWriteState(this.session, this.project() ?? ''));
  /** The delegate writes its delegation's tier; the server bounds every save (R-CI-023). */
  protected readonly mayWrite = computed(() =>
    this.scope()?.delegate ? true : this.project() ? this.state() === 'enabled' : this.session.has('ci:write'),
  );
  /** An external user writes no mapping, whatever its role (Q-AUTHZ-428): the editor reads only. */
  protected readonly writable = computed(() => this.mayWrite() && !this.session.isExternal());
  protected readonly externalNote = ciExternalNote();
  /**
   * The snippet is read by ci:read, in a project by its Owner (`getProjectCiSnippet`), and in a delegation's tier by its delegate
   * (`?tier=delegation:<id>`, R-CI-027).
   */
  protected readonly canSnippet = computed(() => {
    if (this.isNew() || !this.facts().profile?.snippet) return false;
    const scope = this.scope();
    if (scope) return scope.delegate || this.session.has('ci:read');
    return this.session.has('ci:read') || (this.project() !== null && this.state() === 'enabled');
  });

  protected readonly dirty = computed(() => this.writable() && JSON.stringify(inputFromForm(this.form(), this.project())) !== this.baseline);
  protected readonly unprotected = computed(() => unprotectedWrite(this.form(), this.facts()));
  protected readonly unpinned = computed(() => this.publicIssuer() && !pinsProject(this.form().match, this.facts().pinClaims));
  /** The note of R-CI-032 a writing mapping carries on an issuer whose CI system confirms no protection, and the pins it still lacks. */
  protected readonly unconfirmed = computed(() => (writes(this.form()) ? this.facts().unconfirmed : null));
  protected readonly missingPins = computed(() => missingWritePins(this.form(), this.facts()).map(pathLabel).join(', '));
  /** The claims a rule pins that the condition reads with "Ignore case" on, named as a sentence lists them; empty when there is none. */
  protected readonly inexactPins = computed(() => {
    const f = this.facts();
    const pins = [...f.pinClaims.map((c) => [c]), ...f.writePins, ...this.pins().map((p) => [p.claim])];
    return [...new Set(foldedPins(this.form().match, pins).map(pathLabel))].join(', ');
  });
  protected readonly pinList = computed(() => this.facts().pinClaims.join(', '));
  protected readonly protectionName = computed(() => pathLabel(this.facts().protection ?? []));
  protected readonly sharedOwnership = computed(() => this.form().inline.some((r) => r.ownership === 'none' && r.actions.some((a) => a !== 'read' && a !== 'annotate')));
  protected readonly tooDeep = computed(() => depthOf(this.form().match) > 4);
  protected readonly tooMany = computed(() => leafCount(this.form().match) > 64);
  protected readonly summary = computed(() => summarizeCondition(conditionFromNode(this.form().match), true, this.form().labels));
  protected readonly writesGrants = computed(() => writes(this.form()));
  protected readonly testQuery = computed(() => ({
    mapping: this.form().name,
    ...(this.project() ? { issuer: this.issuerName() } : {}),
    ...(ciRoutes.mappingQuery(null, this.issuerName(), this.scope()) ?? {}),
  }));

  constructor() {
    // The write body of an open, changed editor: kept across a re-authentication and offered as "Copy draft as JSON" (R-UI-042).
    this.drafts.track(() => (this.dirty() ? inputFromForm(this.form(), this.project()) : null), inject(DestroyRef));
    // A create answers with the warnings of the save and opens the stored mapping; they travel with the navigation.
    const state = this.router.getCurrentNavigation()?.extras.state as { warnings?: CiWarning[] } | undefined;
    if (Array.isArray(state?.warnings)) this.warnings.set(state.warnings);

    effect(() => {
      this.issuer();
      this.mapping();
      this.project();
      this.delegation();
      untracked(() => void this.load());
    });
  }

  /** Whether the first load told a new mapping from a stored one and the instance's tier from a project's. */
  private readonly formKnown = signal(false);
  /** The mapping as the API's input names it, from the editor's form. */
  private readonly mappingInput = (): CiMappingInput => inputFromForm(this.form(), this.project());
  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014), registered once the first load tells a new mapping from a stored one and the
   * instance's tier from a project's: the members of the API's mapping, each set where the editor holds it (the condition in the
   * builder, the grants in their rows). A member the editor does not hold, and every member while the mapping is read-only, is refused.
   */
  protected readonly marks = agentFill(
    () => {
      if (!this.formKnown()) return null;
      if (this.project()) return this.isNew() ? 'createProjectCiMapping' : 'replaceProjectCiMapping';
      return this.isNew() ? 'createCiMapping' : 'replaceCiMapping';
    },
    {
      issuer: unless(
        () => (this.project() && this.isNew() && !this.issuer() ? null : 'The issuer is the page\'s: open the editor from the issuer the mapping belongs to.'),
        {
          read: () => this.issuerName(),
          write: (v: unknown) => {
            const names = this.issuerNames().map((o) => o.value).filter((n) => n !== '');
            if (typeof v !== 'string' || !names.includes(v)) return names.length > 0 ? `one of the issuers ${names.join(', ')}` : 'no value: no CI issuer is available to this project';
            this.chooseIssuer(v);
            return null;
          },
        },
      ),
      name: unless(() => (this.isNew() ? null : 'The name of a stored mapping is fixed.'), {
        read: () => this.form().name,
        write: (v: unknown) => (typeof v === 'string' ? (this.patch({ name: v }), null) : 'a text'),
      }),
      description: { read: () => this.mappingInput().description, write: (v) => (typeof v === 'string' ? (this.patch({ description: v }), null) : 'a text') },
      priority: {
        read: () => this.mappingInput().priority,
        write: (v) => (typeof v === 'number' && Number.isInteger(v) && v >= 0 ? (this.patch({ priority: String(v) }), null) : 'a whole number from 0'),
      },
      enabled: { read: () => this.form().enabled, write: (v) => (typeof v === 'boolean' ? (this.patch({ enabled: v }), null) : 'true or false') },
      match: {
        read: () => this.mappingInput().match,
        write: (v) => {
          if (!isCondition(v)) return 'a condition: all, any or not of conditions, or a claim (or path) with equals, in, glob, regex or present';
          this.setMatch(nodeFromCondition(v));
          return null;
        },
      },
      grants: { read: () => this.mappingInput().grants, write: (v) => this.fillGrants(v) },
      maxTtlSeconds: {
        read: () => this.mappingInput().maxTtlSeconds,
        write: (v) => {
          if (v !== null && (typeof v !== 'number' || !Number.isInteger(v) || v < 1)) return 'a whole number of seconds from 1, or null for the limits of the issuer and of the installation';
          this.patch({ maxTtlSeconds: v === null ? '' : String(v) });
          return null;
        },
      },
      options: {
        read: () => this.mappingInput().options,
        write: (v) => {
          const o = v as { allowUnprotectedRefs?: unknown } | null;
          if (typeof o !== 'object' || o === null || Object.keys(o).some((k) => k !== 'allowUnprotectedRefs') || (o.allowUnprotectedRefs !== undefined && typeof o.allowUnprotectedRefs !== 'boolean')) {
            return 'an object of allowUnprotectedRefs (true or false)';
          }
          this.patch({ allowUnprotectedRefs: o.allowUnprotectedRefs === true });
          return null;
        },
      },
    },
    {
      values: () => ({ ...(this.project() && this.issuerName() ? { issuer: this.issuerName() } : {}), ...this.mappingInput() }),
      closed: () => (this.writable() ? null : 'The mapping is read-only for this user: it needs ci:write, or the project role Owner for a project mapping.'),
      missing: (m) =>
        m === 'labels'
          ? 'The labels are the display texts the pipeline picker sets for what it pinned: tell the user to pick the pipeline.'
          : `The editor has no field for ${m}.`,
    },
  );

  /** The grants a fill sets: they replace the editor's whole grants, as the save replaces the stored ones. */
  private fillGrants(v: unknown): string | null {
    const shape = 'an object of policies, groups and serviceAccounts (lists of names), inline (grants of repositories, actions and packages or paths), groupsFromClaim and triggeringUser';
    const g = v as CiGrants | null;
    if (typeof g !== 'object' || g === null || Array.isArray(g)) return shape;
    const known = ['policies', 'groups', 'inline', 'serviceAccounts', 'groupsFromClaim', 'triggeringUser'];
    if (Object.keys(g).some((k) => !known.includes(k))) return shape;
    const project = this.project();
    if (project && (g.groups?.length || g.serviceAccounts?.length || g.groupsFromClaim)) return 'no groups, service accounts or groups from a claim in a project\'s mapping';
    if (this.delegation() && (g.policies?.length || g.groups?.length || g.serviceAccounts?.length || g.groupsFromClaim || g.triggeringUser)) return 'inline grants only in a mapping of a delegation';
    for (const list of [g.policies, g.groups, g.serviceAccounts]) if (list !== undefined && !isTexts(list)) return shape;
    if (g.inline !== undefined && (!Array.isArray(g.inline) || !g.inline.every((r) => isTexts((r as { repositories?: unknown })?.repositories) && isTexts((r as { actions?: unknown }).actions)))) return shape;
    let f: MappingForm;
    try {
      f = formFromMapping({ ...inputFromForm(this.form(), project), grants: g } as unknown as CiMapping);
    } catch {
      return shape;
    }
    this.patch({
      policies: f.policies,
      groups: f.groups,
      inline: f.inline,
      serviceAccounts: f.serviceAccounts,
      claimGroups: f.claimGroups,
      triggeringUser: f.triggeringUser,
    });
    if (followsSubject(this.form())) this.derivedOpen.set(true);
    return null;
  }

  /** The templates of R-CI-014 that a pattern may hold, as the example of the include field. */
  protected readonly includeHint = $localize`:@@ci.editor.include-hint:One pattern per line, for example ${'@{{ namespace_path | slug }}/*'}:example:`;

  protected back(): string[] {
    return ciRoutes.overview(this.project(), this.issuerName() || null, this.scope());
  }
  protected testLink(): string[] {
    return ciRoutes.test(this.project(), this.issuerName(), this.scope());
  }
  protected rowLabel(i: number): string {
    return $localize`:@@ci.editor.grant-label:Inline grant ${i + 1}:number:`;
  }
  protected nameHint(): string {
    const key = this.project();
    return key
      ? $localize`:@@ci.editor.name-hint-project:Unique within the project ${key}:project: and cannot be changed later. Lower-case letters, digits, dot, underscore and hyphen.`
      : $localize`:@@ci.editor.name-hint:It cannot be changed later. Lower-case letters, digits, dot, underscore and hyphen.`;
  }
  protected readonly isWrite = (a: string): boolean => a === 'deploy' || a === 'overwrite' || a === 'delete';

  hasUnsavedChanges(): boolean {
    return this.dirty() && !this.busy();
  }

  /** Every problem the server pointed at, with the section it lives in (R-UI-044: an error summary at the top of a form). */
  protected readonly summaryItems = computed<readonly SummaryItem[]>(() => {
    const e = this.saveError();
    if (!e) return [];
    const section = (pointer: string): string =>
      pointer.startsWith('/match')
        ? 'ci-m-condition'
        : pointer.startsWith('/grants')
          ? 'ci-m-grants'
          : pointer.startsWith('/options') || pointer === '/maxTtlSeconds'
            ? 'ci-m-options'
            : 'ci-m-general';
    return [...e.fieldErrors].map(([pointer, problem]) => ({ label: this.fieldName(pointer), message: this.problemText(problem), targetId: section(pointer), pointer }));
  });

  /**
   * The sentence of a problem at a member: a refusal of the delegation's bounds says what the delegation allows there (R-CI-023), any
   * other the sentence of its code.
   */
  private problemText(problem: FieldProblem): string {
    const b = this.bounds();
    if (problem.problem === 'outside_own_rights') return outsideOwnRightsText(problem);
    return problem.problem === 'outside_delegation' && b ? outsideDelegationText(problem.pointer, b, this.pins(), this.locale) : fieldMessage(problem);
  }

  /**
   * The name a person reads for the field or the section of a problem: its label, or for a condition, a grant or an option its section's
   * heading. The summary named them by their JSON pointer ("/match/all/1"), which no person reads (2026-11-25).
   */
  private fieldName(pointer: string): string {
    if (pointer === '/name') return $localize`:@@ci.editor.name:Name`;
    if (pointer === '/description') return $localize`:@@ci.editor.description:Description`;
    if (pointer === '/priority') return $localize`:@@ci.editor.priority:Priority`;
    if (pointer === '/maxTtlSeconds') return $localize`:@@ci.editor.max-ttl:Maximum token lifetime (seconds)`;
    if (pointer.startsWith('/match')) return $localize`:@@ci.editor.condition:Condition`;
    if (DERIVED_POINTERS.some((d) => pointer.startsWith(d))) return $localize`:@@ci.editor.derived:Grants that follow the job's subject`;
    if (pointer.startsWith('/grants')) return $localize`:@@ci.editor.grants:Grants`;
    if (pointer.startsWith('/options')) return $localize`:@@ci.editor.options:Options and lifetime`;
    return $localize`:@@ci.editor.general:General`;
  }

  protected fieldError(pointer: string): string | null {
    const problem = this.saveError()?.fieldErrors.get(pointer);
    return problem ? this.problemText(problem) : null;
  }
  /** The first problem at a pointer or below it: `/grants/policies` also reports `/grants/policies/0`. */
  protected underError(pointer: string): string | null {
    const e = this.saveError();
    const first = e ? problemsAt(e.fieldErrors, pointer)[0] : undefined;
    return first ? this.problemText(first) : null;
  }
  protected readonly errorAt = (pointer: string): string | null => this.fieldError(pointer);
  /** The JSON view's sentences its field is read with (R-UI-044): the whole condition's refusal above it and its own parse error below. */
  protected jsonDescribedBy(): string | null {
    const ids = [this.fieldError('/match') ? 'ci-m-match-error' : null, this.jsonError() ? 'ci-m-json-error' : null].filter((id) => id !== null);
    return ids.length > 0 ? ids.join(' ') : null;
  }
  /** The form's words of a refused problem, which its shared fields say it in (Q-UI-2563). */
  protected readonly problemWords: ProblemWords = (problem) => this.problemText(problem);

  /** The name another mapping holds (a 409 that names no field): it stands at the field until the name changes (the field settles `/name`). */
  protected nameTaken(): string | null {
    const e = this.saveError();
    return e?.status === 409 && e.code === 'already_exists' && !e.settled('/name') ? this.alreadyExists : null;
  }
  /** The priority another mapping holds: as the name's, at its field until the priority changes. */
  protected priorityTaken(): string | null {
    const e = this.saveError();
    return e?.code === 'priority_taken' && !e.settled('/priority')
      ? fieldMessage({ pointer: '/priority', code: 'invalid_value', reason: 'refused', problem: 'priority_taken' })
      : null;
  }
  /** The row's problems that belong to none of its fields, which show theirs at the field (R-UI-044). */
  protected rowProblems(i: number): readonly string[] {
    const e = this.saveError();
    if (!e) return [];
    const row = `/grants/inline/${i}`;
    return [...e.fieldErrors]
      .filter(
        ([p]) =>
          (p === row || p.startsWith(`${row}/`)) && !/^\/((paths|packages)\/(include|exclude)|repositories|actions)(\/|$)/.test(p.slice(row.length)),
      )
      .map(([, problem]) => this.problemText(problem));
  }
  private readonly alreadyExists = $localize`:@@ci.editor.name-taken:A mapping of this issuer has this name.`;

  protected patch(change: Partial<MappingForm>): void {
    this.form.update((f) => ({ ...f, ...change }));
  }
  /**
   * An edit of the grants, typed or by a click (R-UI-044, Q-UI-2588): grants refused as a whole (`empty_grant`) leave on any of them, and
   * `list`, a list a button added to, where the list itself was refused. A shared field settles its own member besides.
   */
  protected grantsEdited(list = '/grants'): void {
    const e = this.saveError();
    for (const at of new Set(['/grants', list])) if (e?.fieldErrors.has(at)) e.settle(at);
  }
  protected setMatch(match: MappingForm['match']): void {
    // A condition added or removed by its button moves its neighbours' places, so no refusal of the condition stands; one refused as a
    // whole (`unprotected_write`) leaves on any edit.
    const e = this.saveError();
    if (e && (e.fieldErrors.has('/match') || leafCount(match) !== leafCount(this.form().match))) e.settle('/match');
    this.patch({ match });
    if (this.view() === 'json') this.jsonText.set(JSON.stringify(conditionFromNode(match), null, 2));
  }

  /* ---- loading ---- */

  protected async load(): Promise<void> {
    this.formKnown.set(false);
    this.saveError.set(null);
    const project = this.project();
    try {
      const context = this.loadContext();
      const issuer = this.issuer() ?? '';
      const delegation = this.delegation();
      if (this.mapping() !== undefined) {
        const m = await this.api.getMapping(issuer, this.mapping()!, project, delegation);
        this.loaded.set(m);
        this.form.set(formFromMapping(m.value));
        this.derivedOpen.set(followsSubject(this.form()));
      } else {
        this.loaded.set(null);
        const existing = issuer || project ? await this.api.listMappings(issuer, project, delegation).catch(() => []) : [];
        // The first condition is on the issuer's first pin claim (a default is a value in the field), once the issuer is read.
        await context;
        this.form.set(this.newForm(nextPriority(existing)));
      }
      this.baseline = JSON.stringify(inputFromForm(this.form(), project));
      this.jsonText.set(JSON.stringify(conditionFromNode(this.form().match), null, 2));
      this.jsonError.set(null);
      // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
      this.loadError.set(null);
      this.restoreDraft();
      this.returnFromConnect();
      this.formKnown.set(true);
    } catch (e) {
      this.loaded.set(null);
      this.loadError.set(asApiError(e));
    }
  }

  /**
   * A new mapping's form. In a delegation's tier it starts inside the delegation (R-CI-023): the condition pins its first ID, one inline
   * grant reads its first repositories, and the lifetime is the delegation's; each a value in the field.
   */
  private newForm(priority: number): MappingForm {
    const b = this.bounds();
    const pin = this.pins()[0];
    if (!b || !pin) return emptyMappingForm(priority, this.facts().pinClaims[0] ?? '');
    const empty = emptyMappingForm(priority, pin.claim);
    return {
      ...empty,
      match: withPin(empty.match, pin.claim, pin.ids[0] ?? ''),
      inline: b.allowedRepositories.length > 0 ? [newInlineRow({ repositories: b.allowedRepositories[0], include: '**', actions: ['read'] })] : [],
      maxTtlSeconds: b.maxTtlSeconds === null ? '' : String(b.maxTtlSeconds),
    };
  }

  /** The label of the one-click IDs of a claim: "The delegation's project_id:". */
  protected pinGroupLabel(claim: string): string {
    return $localize`:@@ci.editor.delegation-pins:The delegation's ${claim}:claim::`;
  }

  /** One of the delegation's IDs joins the condition's pin on its claim (R-CI-023). */
  protected addPin(claim: string, id: string): void {
    this.setMatch(withPin(this.form().match, claim, id));
  }

  /** The entries kept across a re-authentication (R-UI-042) fill the form again; the baseline stays the stored mapping. */
  private restoreDraft(): void {
    if (!this.writable()) return;
    const draft = this.drafts.take<CiMappingInput>();
    if (!draft || typeof draft !== 'object') return;
    this.form.set(
      formFromMapping({
        ...draft,
        description: draft.description ?? '',
        maxTtlSeconds: draft.maxTtlSeconds ?? null,
        options: draft.options ?? {},
        labels: draft.labels ?? {},
      } as unknown as CiMapping),
    );
    this.jsonText.set(JSON.stringify(conditionFromNode(this.form().match), null, 2));
    if (followsSubject(this.form())) this.derivedOpen.set(true);
    this.notifier.status($localize`:@@ci.editor.draft-restored:Your entries were restored. Save the mapping again.`);
  }

  /**
   * The choices the editor offers: policies, the project's repositories and the issuer's kind of audience, read side by side. A
   * list's picker is held while it loads; a failure leaves typed names. The groups search as one types (the principal field).
   * A failure of these reads is shown by a notice of its own, whose Retry reads them again (R-UI-216): an empty list of issuers
   * or an issuer taken for not public would otherwise stand as a fact until the page was opened again.
   */
  protected async loadContext(): Promise<void> {
    const project = this.project();
    let failed: ApiError | null = null;
    const fail = (e: unknown): void => {
      failed ??= asApiError(e);
    };
    this.policiesLoading.set(true);
    this.issuersLoading.set(true);
    const policies = async (): Promise<void> => {
      try {
        const list = await collectAll(this.policiesApi.list({ project: project ?? undefined, sort: 'name' }));
        this.policyOptions.set(list.map((p) => p.name));
      } catch (e) {
        this.policyOptions.set(null);
        fail(e);
      }
      this.policiesLoading.set(false);
    };
    const repositories = async (): Promise<void> => {
      try {
        const keys = (await this.repositoriesApi.list({ project: project! })(null, 500)).items.map((r) => r.key);
        this.projectRepositories.set(keys);
        this.ownRights.set(this.ownBound() ? await this.loadOwnRights(project!, keys) : null);
      } catch (e) {
        this.projectRepositories.set([]);
        this.ownRights.set(null);
        fail(e);
      }
    };
    const issuers = async (): Promise<void> => {
      try {
        const list = await this.api.projectIssuers(project!);
        this.issuerNames.set([
          { value: '', label: $localize`:@@ci.editor.issuer-choose:Choose an issuer` },
          ...list.map((i) => ({ value: i.name, label: i.name })),
        ]);
        this.issuerFacts.set(list.find((i) => i.name === this.issuerName()) ?? null);
      } catch (e) {
        this.issuerNames.set([]);
        fail(e);
      }
      this.issuersLoading.set(false);
    };
    const audience = async (): Promise<void> => {
      try {
        this.issuerFacts.set((await this.api.getIssuer(this.issuer() ?? '')).value);
      } catch (e) {
        this.issuerFacts.set(null);
        fail(e);
      }
    };
    const profiles = async (): Promise<void> => {
      try {
        this.profiles.set(await this.api.profiles());
      } catch (e) {
        fail(e);
      }
    };
    // A delegation's tier reads the delegation, which says what its mappings may pin and grant and what the issuer is; no policy is
    // offered, since a delegated mapping grants inline only (R-CI-023).
    const delegated = async (id: string): Promise<void> => {
      try {
        const d = (await this.api.getDelegation(this.issuer() ?? '', id)).value;
        this.bounds.set(d);
        this.issuerFacts.set(d.issuerProfile);
      } catch (e) {
        this.bounds.set(null);
        this.issuerFacts.set(null);
        fail(e);
      }
      this.policiesLoading.set(false);
    };
    // The login providers the person's bound may name (Q-UI-1863): the sign-in screen's list, which every tier's editor reads.
    const providers = async (): Promise<void> => {
      try {
        this.loginProviders.set((await this.loginApi.options()).providers.map((p) => ({ value: p.id, label: p.displayName })));
      } catch (e) {
        this.loginProviders.set([]);
        fail(e);
      }
      this.providersLoading.set(false);
    };
    const delegation = this.delegation();
    await Promise.all([
      providers(),
      ...(delegation ? [delegated(delegation), profiles()] : project ? [policies(), repositories(), issuers(), profiles()] : [policies(), audience(), profiles()]),
    ]);
    try {
      await this.loadBrowse();
    } catch (e) {
      fail(e);
    }
    this.contextError.set(failed);
  }

  /**
   * What a Maintainer holds on each repository of its project (R-CI-019, Q-CI-98): its own check (`POST /authz/check`, R-AUTHZ-023) of
   * every inline action on every repository, in calls of at most 100 checks. The server proves every save again.
   */
  private async loadOwnRights(project: string, keys: readonly string[]): Promise<OwnRights> {
    const checks = keys.flatMap((key) => INLINE_ACTIONS.map((action) => ({ key, repository: `${project}/${key}`, action })));
    const held = new Map<string, string[]>(keys.map((k) => [k, []]));
    for (let i = 0; i < checks.length; i += 100) {
      const part = checks.slice(i, i + 100);
      const answer = await this.sessionApi.check(part.map(({ repository, action }) => ({ repository, action })));
      answer.results.forEach((r, j) => {
        const c = part[j];
        if (r.allowed && c) held.get(c.key)?.push(c.action);
      });
    }
    return held;
  }

  /** The picker's connection of the issuer and the user's accounts there; none where the issuer names no connection (R-CI-038). */
  private async loadBrowse(): Promise<void> {
    const name = this.issuerFacts()?.browseProvider;
    // A pick names whatever the provider shows; a delegated mapping pins one of its delegation's IDs instead (R-CI-023).
    if (!name || !this.writable() || this.scope()) {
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

  /**
   * Back from the connect flow (R-UI-281): the draft is in the form again (restoreDraft); a connected account opens the picker, any
   * other outcome is said once. The query of the bounce is removed, so a reload repeats nothing.
   */
  private returnFromConnect(): void {
    const q = this.route.snapshot.queryParamMap;
    if (q.get('pick') !== '1') return;
    const outcome = q.get('connect');
    if (outcome === 'connected') {
      this.pickAfterLoad = true;
    } else if (outcome) {
      this.connectOutcome.set(
        outcome === 'denied'
          ? $localize`:@@ci.editor.connect-denied:The provider was not allowed to connect your account, so nothing can be picked. You can write the condition by hand.`
          : $localize`:@@ci.editor.connect-failed:Your account could not be connected, so nothing can be picked. Try again, or write the condition by hand.`,
      );
    }
    void this.router.navigate([], { queryParams: { pick: null, connect: null, provider: null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /**
   * **Pick from GitHub…** (R-UI-281): without access in this sign-in the account is connected first: through the app, the editor
   * leaves for the provider with its draft kept and comes back to pick; with a pasted token (Forgejo) the token dialog asks for it.
   */
  protected async openPicker(): Promise<void> {
    const b = this.browse();
    if (!b) return;
    let account = b.accounts.find((a) => a.activeUntil !== null) ?? null;
    if (!account) {
      account = await this.connect(b.provider);
      if (!account) return;
    }
    const facts = this.facts();
    const data: PickerData = {
      issuer: this.issuerName(),
      project: this.project(),
      account,
      provider: b.provider,
      only: bitbucketWorkspace(this.issuerFacts()?.issuer),
      environments: facts.environment !== null,
      write: writes(this.form()),
      unconfirmed: writes(this.form()) && facts.unconfirmed === 'branch' ? 'branch' : null,
      reconnect: () => {
        ref.close();
        void this.connect(b.provider).then((a) => (a ? this.openPicker() : undefined));
      },
    };
    const ref = this.dialog.open<PipelinePicker, PickerData, CiPickCondition>(PipelinePicker, { data, maxWidth: '40rem', width: '40rem' });
    const picked = await firstValueFrom(ref.closed);
    if (picked) this.applyPick(picked);
  }

  /** Connects an account at the provider: the app's flow leaves the page and returns null; a pasted token returns the account. */
  private async connect(provider: CiProviderChoice): Promise<ConnectedAccount | null> {
    if (provider.startUrl) {
      this.drafts.keep(inputFromForm(this.form(), this.project()));
      const here = new URL(this.navigation.current(), 'https://quader.invalid');
      here.searchParams.set('pick', '1');
      if (this.project() && this.isNew() && this.issuerName()) here.searchParams.set('issuer', this.issuerName());
      await this.connecting.start(provider, here.pathname + here.search);
      return null;
    }
    const ref = this.dialog.open<ConnectTokenDialog, CiProviderChoice, ConnectedAccount>(ConnectTokenDialog, { data: provider });
    const connected = await firstValueFrom(ref.closed);
    if (connected) this.browse.update((b) => (b ? { ...b, accounts: [...b.accounts, connected] } : b));
    return connected ?? null;
  }

  /** The pick fills the condition with its pins and keeps their labels (R-CI-038). */
  private applyPick(picked: CiPickCondition): void {
    this.patch({ labels: picked.labels });
    this.setMatch(nodeFromCondition(picked.match));
    this.notifier.status($localize`:@@ci.editor.picked:The condition now pins what you picked.`);
  }

  protected chooseIssuer(name: string): void {
    this.issuerChoice.set(name);
    void this.api.projectIssuers(this.project() ?? '').then(
      (all) => this.issuerFacts.set(all.find((i) => i.name === name) ?? null),
      // The audience of the chosen issuer is unknown: the notice says so, and its Retry reads the issuers again (R-UI-216).
      (e: unknown) => this.contextError.set(asApiError(e)),
    ).then(() => this.loadBrowse().catch((e: unknown) => this.contextError.set(asApiError(e))));
  }

  /* ---- the condition: builder and JSON ---- */

  protected showJson(): void {
    this.jsonText.set(JSON.stringify(conditionFromNode(this.form().match), null, 2));
    this.jsonError.set(null);
    this.view.set('json');
  }

  protected showBuilder(): void {
    if (this.jsonError()) return;
    this.view.set('builder');
  }

  protected editJson(text: string): void {
    this.jsonText.set(text);
    try {
      const parsed: unknown = JSON.parse(text);
      if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) throw new Error('not an object');
      this.patch({ match: nodeFromCondition(parsed as never) });
      this.jsonError.set(null);
    } catch {
      this.jsonError.set($localize`:@@ci.editor.json-invalid:This is not a JSON object. The condition keeps the last valid version until it is.`);
    }
  }

  protected addProtectedRef(): void {
    const claim = this.facts().protection;
    if (claim) this.setMatch(withProtectedRef(this.form().match, claim));
  }

  /* ---- the grants ---- */

  protected addInline(): void {
    const first = this.bounds()?.allowedRepositories[0] ?? (this.project() ? this.offeredRepositories()[0] : undefined);
    this.patch({ inline: [...this.form().inline, newInlineRow(first ? { repositories: first } : {})] });
    this.grantsEdited();
  }
  protected setRow(id: number, change: Partial<InlineRow>): void {
    this.patch({ inline: this.form().inline.map((r) => (r.id === id ? { ...r, ...change } : r)) });
  }
  protected removeRow(id: number): void {
    this.patch({ inline: this.form().inline.filter((r) => r.id !== id) });
    // The grants after it take its place, so a refusal that names a place names another grant now.
    this.saveError()?.settle('/grants/inline');
    this.grantsEdited();
  }
  protected toggleAction(row: InlineRow, action: string, on: boolean): void {
    this.setRow(row.id, { actions: on ? [...row.actions, action] : row.actions.filter((a) => a !== action) });
  }
  protected addRepository(row: InlineRow, key: string): void {
    const have = row.repositories.split('\n').map((l) => l.trim());
    if (have.includes(key)) return;
    this.setRow(row.id, { repositories: [row.repositories.trim(), key].filter((s) => s !== '').join('\n') });
    this.grantsEdited(`/grants/inline/${this.form().inline.findIndex((r) => r.id === row.id)}/repositories`);
  }

  /* ---- the snippet ---- */

  protected async toggleSnippet(): Promise<void> {
    if (this.snippetOpen()) {
      this.snippetOpen.set(false);
      return;
    }
    this.snippetOpen.set(true);
    await this.loadSnippet();
  }

  protected async setFormat(format: string): Promise<void> {
    this.snippetFormat.set(format as SnippetFormat);
    await this.loadSnippet();
  }

  /** The number of the last question for a snippet: only its answer counts, however late, and the load shows until then (R-UI-217). */
  private snippetAsked = 0;

  protected async loadSnippet(): Promise<void> {
    const asked = ++this.snippetAsked;
    this.snippet.set(null);
    this.snippetError.set(null);
    try {
      const text = await this.api.snippet(
        this.issuerName(),
        this.mapping() ?? '',
        this.snippetFormat(),
        this.project(),
        this.facts().profile?.snippet,
        this.delegation(),
      );
      if (asked === this.snippetAsked) this.snippet.set(text);
    } catch (e) {
      if (asked !== this.snippetAsked) return;
      this.snippetError.set(asApiError(e));
    }
  }

  protected readonly formatOptions: readonly SelectOption[] = [
    { value: 'npm', label: 'npm' },
    { value: 'nuget', label: 'NuGet' },
    { value: 'terraform', label: 'Terraform' },
  ];

  /* ---- saving ---- */

  /**
   * A save that may take access away from a mapping a pipeline manages asks first (Q-TFP-12, Q-UI-1915): the pipeline's next run writes
   * its code's mapping back. Any other save asks nothing.
   */
  private async confirmManaged(stored: CiMapping, patch: Readonly<Record<string, unknown>>): Promise<boolean> {
    if (!stored.managedBy || !mappingRestricted(stored, { ...stored, ...patch })) return true;
    const answer = await this.confirmer.ask({
      agentForm: ['replaceCiMapping', 'replaceProjectCiMapping'],
      title: $localize`:@@ci.editor.managed-title:Save the changes to ${stored.name}:name:?`,
      lines: [managedConfirmLine(stored.managedBy)],
      confirmLabel: $localize`:@@ci.editor.managed-confirm:Save mapping`,
    });
    return answer !== null;
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.writable() || this.jsonError()) return;
    const project = this.project();
    const delegation = this.delegation();
    const issuer = this.issuerName();
    if (!issuer) {
      this.saveError.set(new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/issuer', code: 'required', detail: 'Choose an issuer.' }] }, null));
      return;
    }
    const body = inputFromForm(this.form(), project);
    this.busy.set(true);
    this.saveError.set(null);
    this.warnings.set([]);
    try {
      const stored = this.loaded();
      if (stored === null) {
        const created = await this.api.createMapping(issuer, body, project, delegation);
        this.baseline = JSON.stringify(body);
        this.marks.clear();
        this.notifier.status($localize`:@@ci.editor.created:Mapping created.`);
        await this.router.navigate(ciRoutes.mapping(project, issuer, created.value.name, this.scope()), {
          replaceUrl: true,
          queryParams: ciRoutes.mappingQuery(project, issuer, this.scope()),
          state: { warnings: created.value.warnings ?? [] },
        });
        return;
      }
      const patch = changedMembers(body, stored.value);
      if (Object.keys(patch).length === 0) return;
      if (!(await this.confirmManaged(stored.value, patch))) return;
      const result = await this.conflicts.save<CiMapping>({
        etag: stored.etag,
        patch,
        fields: this.conflictFields(),
        send: (etag, current) =>
          this.api.replaceMapping(
            issuer,
            stored.value.name,
            current === null ? body : overwriteBody(body, patch, inputFromForm(formFromMapping(current), project), stored.value),
            etag,
            project,
            delegation,
          ),
        reload: () => this.api.getMapping(issuer, stored.value.name, project, delegation),
      });
      if (result.outcome === 'dismissed') return;
      this.loaded.set(result.current);
      this.form.set(formFromMapping(result.current.value));
      this.baseline = JSON.stringify(inputFromForm(this.form(), project));
      this.jsonText.set(JSON.stringify(conditionFromNode(this.form().match), null, 2));
      if (result.outcome === 'saved') {
        this.warnings.set(result.current.value.warnings ?? []);
        this.marks.clear();
        this.notifier.status($localize`:@@ci.editor.saved:Mapping saved.`);
        this.saved.emit();
      }
    } catch (e) {
      const error = asApiError(e);
      if (error.code === 'reauthentication_required') this.drafts.keep(body);
      this.saveError.set(error);
      // A refusal of a grant that follows the job's subject is said at its field, which the disclosure shows (Q-UI-1862).
      if ([...error.fieldErrors.keys()].some((p) => DERIVED_POINTERS.some((d) => p === d || p.startsWith(`${d}/`)))) this.derivedOpen.set(true);
    } finally {
      this.busy.set(false);
    }
  }
}

function isTexts(v: unknown): v is string[] {
  return Array.isArray(v) && v.every((x) => typeof x === 'string');
}

/** A condition of the API (R-CI-011): a group of conditions, or one claim (or path) with exactly one comparison. */
function isCondition(v: unknown): v is CiCondition {
  if (typeof v !== 'object' || v === null || Array.isArray(v)) return false;
  const c = v as Record<string, unknown>;
  if (c['all'] !== undefined || c['any'] !== undefined) {
    const list = c['all'] ?? c['any'];
    return Object.keys(c).length === 1 && Array.isArray(list) && list.every(isCondition);
  }
  if (c['not'] !== undefined) return Object.keys(c).length === 1 && isCondition(c['not']);
  const at = typeof c['claim'] === 'string' || isTexts(c['path']);
  const scalar = (x: unknown): boolean => typeof x === 'string' || typeof x === 'number' || typeof x === 'boolean';
  const compares = [
    c['equals'] !== undefined && scalar(c['equals']),
    Array.isArray(c['in']) && (c['in'] as unknown[]).every(scalar),
    typeof c['glob'] === 'string',
    typeof c['regex'] === 'string',
    typeof c['present'] === 'boolean',
  ].filter(Boolean).length;
  return at && compares === 1;
}
