import { Component, DestroyRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Checkbox } from '../../shared/ui/checkbox';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { BrowserNavigation } from '../../core/browser-navigation';
import { providerName } from '../../shared/ci-account-words';
import { QuaderDialog } from '../../shared/ui/dialog';
import { ConnectTokenDialog } from '../profile/connected-accounts-dialogs';
import { PickerData, PipelinePicker } from './pipeline-picker';
import { CiApi, CiCondition, CiGrants, CiMapping, CiMappingInput, CiPickCondition, CiProfile, CiWarning, SnippetFormat } from '../../api/ci-api';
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
import { ErrorSummary, SummaryItem, fieldErrorAt, fieldMessage, problemsAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { ProjectNeeds, createState } from '../projects/project-access';
import { Needs } from '../../shared/access/needs';
import { CiWarnings, UnconfirmedNote, changedMembers, ciRoutes, overwriteBody } from './ci-common';
import {
  INLINE_ACTIONS,
  InlineRow,
  MappingForm,
  conditionFromNode,
  depthOf,
  emptyMappingForm,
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
  withProtectedRef,
  writes,
} from './ci-model';
import { ConditionBuilder } from './condition-builder';
import { IssuerProfileInput, factsOf, pathLabel } from './ci-profiles';
import { NamePicker } from './name-picker';
import { PageHeader } from '../../shared/ui/page-header';
import { PrincipalField, choiceFromRef, refOf } from '../../shared/ui/principal-field';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';

/**
 * The mapping editor (R-UI-035, R-CI-009 to R-CI-014): a mapping of the system tier of an issuer, or, with
 * a project key, of that project's tier, bounded as the server bounds it (Q-CI-26): the project's repositories
 * and policies are offered, there are no groups, and the name is bare within the project. The
 * condition is built as a tree (all, any, not and conditions on claims) or edited as JSON; the grants
 * are policies, groups (system tier only) and inline grants; the options carry the visible warning
 * for unprotected refs. The checks here only mirror what the server refuses so that the hint comes
 * before the save; the server decides. A save shows the warnings it returns, and a refusal shows its
 * reason next to the member it names.
 */
@Component({
  selector: 'quader-ci-mapping-editor',
  imports: [Loading, Busy, 
    PageHeader,
    Checkbox,
    RouterLink,
    CiWarnings,
    ConditionBuilder,
    UnconfirmedNote,
    CopyButton,
    ErrorNotice,
    ErrorSummary,
    NamePicker,
    Needs,
    PrincipalField,
    ProjectNeeds,
    SelectField,
    TextField,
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
  private readonly dialog = inject(QuaderDialog);
  private readonly navigation = inject(BrowserNavigation);
  protected readonly session = inject(SessionStore);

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
  protected readonly repositoriesHint = computed(() =>
    this.project()
      ? $localize`:@@ci.editor.repositories-hint-project:One key or pattern per line. A template needs literal text next to the claim.`
      : $localize`:@@ci.editor.repositories-hint:One project/key or pattern per line, or a class such as @any-local. A template needs literal text next to the claim.`,
  );
  /** The issuer's profile facts (R-CI-031): its claims, its pin claims and the write rule its CI system takes (R-CI-011, R-CI-032). */
  private readonly issuerFacts = signal<IssuerProfileInput | null>(null);
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly facts = computed(() => factsOf(this.profiles(), this.issuerFacts()));
  protected readonly publicIssuer = computed(() => this.issuerFacts()?.publicIssuer ?? false);

  protected readonly view = signal<'builder' | 'json'>('builder');
  protected readonly jsonText = signal('');
  protected readonly jsonError = signal<string | null>(null);

  protected readonly snippetFormat = signal<SnippetFormat>('npm');
  protected readonly snippet = signal<string | null>(null);
  protected readonly snippetError = signal<ApiError | null>(null);
  protected readonly snippetOpen = signal(false);

  protected readonly actions = INLINE_ACTIONS;
  protected readonly kindOptions: readonly SelectOption[] = [
    { value: 'packages', label: $localize`:@@ci.editor.kind.packages:Package names` },
    { value: 'paths', label: $localize`:@@ci.editor.kind.paths:Paths` },
  ];
  protected readonly ownershipOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@ci.editor.ownership.default:Default (bind the project when the actions write)` },
    { value: 'bind_project', label: $localize`:@@ci.editor.ownership.bind:Bind the package name to the project` },
    { value: 'none', label: $localize`:@@ci.editor.ownership.none:None (the mapping owns the names)` },
  ];
  protected readonly crossOptions: readonly SelectOption[] = [
    { value: 'deny', label: $localize`:@@ci.editor.cross.deny:Deny (a fork or merge request from another project gets nothing)` },
    { value: 'read_only', label: $localize`:@@ci.editor.cross.read-only:Read only (such a pipeline can read, never write)` },
  ];

  /** The mapping's fields by the editor's labels, a condition as it reads and the grants as their lines (R-UI-042, Q-UI-1210). */
  private conflictFields(): ConflictFields {
    const cross = this.crossOptions;
    return {
      '/name': $localize`:@@ci.editor.name:Name`,
      '/description': $localize`:@@ci.editor.description:Description`,
      '/priority': $localize`:@@ci.editor.priority:Priority`,
      '/enabled': $localize`:@@ci.editor.enabled:Enabled`,
      '/match': { label: $localize`:@@ci.editor.condition:Condition`, show: (v) => summarizeCondition(v as CiCondition) },
      '/grants': { label: $localize`:@@ci.editor.grants:Grants`, show: (v) => summarizeGrants(v as CiGrants) },
      '/maxTtlSeconds': $localize`:@@ci.editor.max-ttl:Maximum token lifetime (seconds)`,
      '/options/crossProjectSource': {
        label: $localize`:@@ci.editor.cross:Pipelines from other projects`,
        show: (v) => cross.find((o) => o.value === v)?.label ?? String(v),
      },
      '/options/allowUnprotectedRefs': $localize`:@@ci.editor.allow-unprotected: Allow unprotected refs to use write grants `.trim(),
    };
  }

  /** The bounds of the screen: the system administrators', or the Owners' of the project. */
  protected readonly state = computed(() => createState(this.session, this.project() ?? '', 'ci:write'));
  protected readonly writable = computed(() => (this.project() ? this.state() === 'enabled' : this.session.has('ci:write')));
  /** The snippet is read by ci:read or, in a project, by its Owner (`getProjectCiSnippet`). */
  protected readonly canSnippet = computed(
    () =>
      !this.isNew() && !!this.facts().profile?.snippet && (this.session.has('ci:read') || (this.project() !== null && this.state() === 'enabled')),
  );

  protected readonly dirty = computed(() => this.writable() && JSON.stringify(inputFromForm(this.form(), this.project())) !== this.baseline);
  protected readonly unprotected = computed(() => unprotectedWrite(this.form(), this.facts()));
  protected readonly unpinned = computed(() => this.publicIssuer() && !pinsProject(this.form().match, this.facts().pinClaims));
  /** The note of R-CI-032 a writing mapping carries on an issuer whose CI system confirms no protection, and the pins it still lacks. */
  protected readonly unconfirmed = computed(() => (writes(this.form()) ? this.facts().unconfirmed : null));
  protected readonly missingPins = computed(() => missingWritePins(this.form(), this.facts()).map(pathLabel).join(', '));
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
      untracked(() => void this.load());
    });
  }

  /** The templates of R-CI-014 that a pattern may hold, as the example of the include field. */
  protected readonly includeHint = $localize`:@@ci.editor.include-hint:One pattern per line, for example ${'@{{ namespace_path | slug }}/*'}:example:`;

  protected back(): string[] {
    return ciRoutes.overview(this.project(), this.issuerName() || null);
  }
  protected testLink(): string[] {
    return ciRoutes.test(this.project(), this.issuerName());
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
    return [...e.fieldErrors].map(([pointer, problem]) => ({ label: this.fieldName(pointer), message: fieldMessage(problem), targetId: section(pointer) }));
  });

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
    if (pointer.startsWith('/grants')) return $localize`:@@ci.editor.grants:Grants`;
    if (pointer.startsWith('/options')) return $localize`:@@ci.editor.options:Options and lifetime`;
    return $localize`:@@ci.editor.general:General`;
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.saveError(), pointer);
  }
  /** The first problem at a pointer or below it: `/grants/policies` also reports `/grants/policies/0`. */
  protected underError(pointer: string): string | null {
    const e = this.saveError();
    const first = e ? problemsAt(e.fieldErrors, pointer)[0] : undefined;
    return first ? fieldMessage(first) : null;
  }
  protected readonly errorAt = (pointer: string): string | null => this.fieldError(pointer);

  protected nameError(): string | null {
    const e = this.saveError();
    return this.fieldError('/name') ?? (e?.status === 409 && e.code === 'already_exists' ? this.alreadyExists : null);
  }
  protected priorityError(): string | null {
    const e = this.saveError();
    return this.fieldError('/priority') ?? (e?.code === 'priority_taken' ? fieldMessage({ pointer: '/priority', code: 'priority_taken' }) : null);
  }
  /** The row's problems that belong to none of its pattern fields, which show theirs at the field (R-UI-044). */
  protected rowProblems(i: number): readonly string[] {
    const e = this.saveError();
    if (!e) return [];
    const row = `/grants/inline/${i}`;
    return [...e.fieldErrors]
      .filter(([p]) => (p === row || p.startsWith(`${row}/`)) && !/\/(paths|packages)\/(include|exclude)(\/|$)/.test(p.slice(row.length)))
      .map(([, problem]) => fieldMessage(problem));
  }
  /** The first problem of an inline grant's include or exclude list, at its field: a refused pattern says why there (Q-AUTHZ-343). */
  protected listError(i: number, list: 'include' | 'exclude'): string | null {
    return this.underError(`/grants/inline/${i}/paths/${list}`) ?? this.underError(`/grants/inline/${i}/packages/${list}`);
  }
  private readonly alreadyExists = $localize`:@@ci.editor.name-taken:A mapping of this issuer has this name.`;

  protected patch(change: Partial<MappingForm>): void {
    this.form.update((f) => ({ ...f, ...change }));
  }
  protected setMatch(match: MappingForm['match']): void {
    this.patch({ match });
    if (this.view() === 'json') this.jsonText.set(JSON.stringify(conditionFromNode(match), null, 2));
  }

  /* ---- loading ---- */

  protected async load(): Promise<void> {
    this.saveError.set(null);
    const project = this.project();
    try {
      const context = this.loadContext();
      const issuer = this.issuer() ?? '';
      if (this.mapping() !== undefined) {
        const m = await this.api.getMapping(issuer, this.mapping()!, project);
        this.loaded.set(m);
        this.form.set(formFromMapping(m.value));
      } else {
        this.loaded.set(null);
        const existing = issuer || project ? await this.api.listMappings(issuer, project).catch(() => []) : [];
        // The first condition is on the issuer's first pin claim (a default is a value in the field), once the issuer is read.
        await context;
        this.form.set(emptyMappingForm(nextPriority(existing), this.facts().pinClaims[0] ?? ''));
      }
      this.baseline = JSON.stringify(inputFromForm(this.form(), project));
      this.jsonText.set(JSON.stringify(conditionFromNode(this.form().match), null, 2));
      this.jsonError.set(null);
      // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
      this.loadError.set(null);
      this.restoreDraft();
      this.returnFromConnect();
    } catch (e) {
      this.loaded.set(null);
      this.loadError.set(asApiError(e));
    }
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
        this.projectRepositories.set((await this.repositoriesApi.list({ project: project! })(null, 500)).items.map((r) => r.key));
      } catch (e) {
        this.projectRepositories.set([]);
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
    await Promise.all(project ? [policies(), repositories(), issuers(), profiles()] : [policies(), audience(), profiles()]);
    try {
      await this.loadBrowse();
    } catch (e) {
      fail(e);
    }
    this.contextError.set(failed);
  }

  /** The picker's connection of the issuer and the user's accounts there; none where the issuer names no connection (R-CI-038). */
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
      only: this.workspaceOf(this.issuerFacts()?.issuer),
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
      this.navigation.assign(`${provider.startUrl}?return_to=${encodeURIComponent(here.pathname + here.search)}`);
      return null;
    }
    const ref = this.dialog.open<ConnectTokenDialog, CiProviderChoice, ConnectedAccount>(ConnectTokenDialog, { data: provider, maxWidth: '36rem' });
    const connected = await firstValueFrom(ref.closed);
    if (connected) this.browse.update((b) => (b ? { ...b, accounts: [...b.accounts, connected] } : b));
    return connected ?? null;
  }

  /** Bitbucket's issuer is one workspace's: the picker lists that workspace alone (R-UI-281). */
  private workspaceOf(issuer: string | undefined): string | null {
    const m = /^https:\/\/api\.bitbucket\.org\/2\.0\/workspaces\/([^/]+)\/pipelines-config\/identity\/oidc$/.exec(issuer ?? '');
    return m ? decodeURIComponent(m[1]!) : null;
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
    const first = this.project() ? this.projectRepositories()[0] : undefined;
    this.patch({ inline: [...this.form().inline, newInlineRow(first ? { repositories: first } : {})] });
  }
  protected setRow(id: number, change: Partial<InlineRow>): void {
    this.patch({ inline: this.form().inline.map((r) => (r.id === id ? { ...r, ...change } : r)) });
  }
  protected removeRow(id: number): void {
    this.patch({ inline: this.form().inline.filter((r) => r.id !== id) });
  }
  protected toggleAction(row: InlineRow, action: string, on: boolean): void {
    this.setRow(row.id, { actions: on ? [...row.actions, action] : row.actions.filter((a) => a !== action) });
  }
  protected addRepository(row: InlineRow, key: string): void {
    const have = row.repositories.split('\n').map((l) => l.trim());
    if (!have.includes(key)) this.setRow(row.id, { repositories: [row.repositories.trim(), key].filter((s) => s !== '').join('\n') });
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

  private async loadSnippet(): Promise<void> {
    this.snippetError.set(null);
    try {
      this.snippet.set(
        await this.api.snippet(this.issuerName(), this.mapping() ?? '', this.snippetFormat(), this.project(), this.facts().profile?.snippet),
      );
    } catch (e) {
      this.snippet.set(null);
      this.snippetError.set(asApiError(e));
    }
  }

  protected readonly formatOptions: readonly SelectOption[] = [
    { value: 'npm', label: 'npm' },
    { value: 'nuget', label: 'NuGet' },
  ];

  /* ---- saving ---- */

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.writable() || this.jsonError()) return;
    const project = this.project();
    const issuer = this.issuerName();
    if (!issuer) {
      this.saveError.set(new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/issuer', code: 'invalid_request', detail: 'Choose an issuer.' }] }, null));
      return;
    }
    const body = inputFromForm(this.form(), project);
    this.busy.set(true);
    this.saveError.set(null);
    this.warnings.set([]);
    try {
      const stored = this.loaded();
      if (stored === null) {
        const created = await this.api.createMapping(issuer, body, project);
        this.baseline = JSON.stringify(body);
        this.notifier.status($localize`:@@ci.editor.created:Mapping created.`);
        await this.router.navigate(ciRoutes.mapping(project, issuer, created.value.name), {
          replaceUrl: true,
          queryParams: ciRoutes.mappingQuery(project, issuer),
          state: { warnings: created.value.warnings ?? [] },
        });
        return;
      }
      const patch = changedMembers(body, stored.value);
      if (Object.keys(patch).length === 0) return;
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
          ),
        reload: () => this.api.getMapping(issuer, stored.value.name, project),
      });
      if (result.outcome === 'dismissed') return;
      this.loaded.set(result.current);
      this.form.set(formFromMapping(result.current.value));
      this.baseline = JSON.stringify(inputFromForm(this.form(), project));
      this.jsonText.set(JSON.stringify(conditionFromNode(this.form().match), null, 2));
      if (result.outcome === 'saved') {
        this.warnings.set(result.current.value.warnings ?? []);
        this.notifier.status($localize`:@@ci.editor.saved:Mapping saved.`);
        this.saved.emit();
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
