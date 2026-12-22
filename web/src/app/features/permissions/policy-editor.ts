import { DestroyRef, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Disclosure } from '../../shared/ui/disclosure';
import { Checkbox } from '../../shared/ui/checkbox';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { newIdempotencyKey } from '../../api/client';
import { LoadedPolicy, PermissionPolicyInput, PolicyApi, PolicyProblem, PolicyValidation } from '../../api/authz-api';
import { ApiError } from '../../api/problem';
import { ExplainDraft, Explanation, PolicyExplainer } from '../../api/policy-explainer';
import { RepositoriesApi } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ManagedByNote } from '../../shared/ui/managed-by-note';
import { withManagedLine } from '../../shared/managed-by';
import { DraftStore } from '../../shared/drafts';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { Needs } from '../../shared/access/needs';
import { asApiError } from '../../shared/paged-resource';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { fieldMessage } from '../../shared/field-errors';
import { ProjectNeeds, createState } from '../projects/project-access';
import { PrincipalField } from '../../shared/ui/principal-field';
import { SetVerdict, verdict } from './glob';
import { PolicyDiffDialog } from './policy-diff-dialog';
import {
  EMPTY_FORM,
  EntryRow,
  POLICY_ACTIONS,
  PRESETS,
  PolicyForm,
  actionHelp,
  diffPolicy,
  expandActions,
  formFromPolicy,
  inputFromForm,
  lines,
  newRow,
  policyConflictFields,
  warningText,
} from './policy-model';
import { PageHeader } from '../../shared/ui/page-header';
import { StickyWhenFits } from '../../shared/ui/sticky-when-fits';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { ValueText, ValueTextView, valueText } from '../../shared/value-list';
import { Help } from '../../shared/ui/help';
import { Unavailable } from '../../shared/ui/unavailable';
import { AgentForms, AgentMark, openWhen } from '../../shared/agent-fill';
import { agentFill, text, unless } from '../../shared/agent-fill-map';

/** Debounce of the live validation (R-UI-027). */
export const PREVIEW_DEBOUNCE_MS = 500;

/**
 * Create and edit a permission policy on one page (R-UI-027, Q-UI-4): general, principals,
 * resources with patterns and a tester, actions. The preview fed by `POST /authz/validate-policy`
 * (debounced 500 ms) shows the covered repositories, errors next to the fields and warnings
 * before anything is saved; "Try it" asks why a principal may or may not do an action on a
 * repository through `PolicyExplainer`, which reads the draft today and the explain operation
 * once it exists. Saving an existing policy shows the diff against the loaded revision, then
 * sends `PUT` with `If-Match`. The `Quader-Authz-Epoch` of the write is kept by the HTTP layer and
 * sent as `Quader-Authz-Min-Epoch` on the reads that follow (R-AUTHZ-032, R-UI-042).
 */

@Component({
  selector: 'quader-policy-editor',
  imports: [AgentMark, Busy, Loading, Help,
    PageHeader,
    Checkbox,
    Disclosure,
    ErrorNotice,
    Needs,
    PrincipalField,
    ProjectNeeds,
    RouterLink,
    SelectField,
    StickyWhenFits,
    TextField,
    Unavailable,
    ValueTextView,
    ManagedByNote,
  ],
  templateUrl: './policy-editor.html',
  styleUrls: ['../../shared/access/access.scss', './policy-editor.scss'],
})
export class PolicyEditor {
  /** Route parameter `:name`; absent on `/new`. Within the project for a project policy. */
  readonly name = input<string | undefined>();
  /**
   * Route parameter `:project` below `/projects/:project/policies`: the key of the
   * project the policy belongs to (R-AUTHZ-026).
   */
  readonly project = input<string | undefined>();

  private readonly api = inject(PolicyApi);
  private readonly repositoriesApi = inject(RepositoriesApi);
  private readonly explainer = inject(PolicyExplainer);
  private readonly dialog = inject(QuaderDialog);
  private readonly confirmer = inject(Confirm);
  private readonly conflicts = inject(ConflictResolver);
  private readonly notifier = inject(Notifier);
  private readonly drafts = inject(DraftStore);
  private readonly router = inject(Router);
  protected readonly session = inject(SessionStore);

  private idempotencyKey = newIdempotencyKey();
  protected readonly actions = POLICY_ACTIONS;
  protected readonly actionHelp = actionHelp;
  /** The rule of path patterns (R-AUTHZ-005, Q-AUTHZ-255), the help of the Paths heading. */
  protected readonly pathsHelp = $localize`:@@policy.paths-help:A path pattern names a package or a folder, never a version or a file of one. A pattern the format places inside a package is refused, and so is a pattern that narrows a repository whose packages have no path of their own, such as a Debian one.`;
  protected readonly pathsName = $localize`:@@policy.paths:Paths`;

  protected readonly loaded = signal<LoadedPolicy | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly saveError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly attempted = signal(false);
  /** Explain was pressed without a principal or a repository: the line under the button says what is missing. */
  protected readonly askMissing = signal(false);
  /** The disclosure of package names and paths: open when one of them holds a value or has a problem. */
  protected readonly limitsOpen = signal(false);

  protected readonly policyName = signal('');
  protected readonly description = signal('');
  protected readonly repositories = signal('');
  protected readonly packagesInclude = signal('');
  protected readonly packagesExclude = signal('');
  protected readonly pathsInclude = signal('');
  protected readonly pathsExclude = signal('');
  protected readonly entries = signal<readonly EntryRow[]>([]);

  protected readonly isNew = computed(() => this.name() === undefined);
  /** The project of the policy: the stored one, or the one a new policy is created in; null for a global policy. */
  protected readonly policyProject = computed<string | null>(
    () => this.loaded()?.policy.project ?? (this.isNew() ? (this.project() ?? null) : null),
  );
  protected readonly canWrite = computed(() => this.session.canWritePolicies(this.policyProject()));
  /**
   * The caller manages this project policy's entries as a delegated manager (R-AUTHZ-025): it is no full writer, and an entry of its
   * user or of one of its groups lists `manage`. It changes who is in the policy, nothing else of it.
   */
  protected readonly delegate = computed(
    () => !this.isNew() && !this.canWrite() && this.session.managesPolicy(this.policyProject(), this.name()),
  );
  /** Whether the entries can be changed at all: a full writer, or a delegated manager within its rule. */
  protected readonly canEditEntries = computed(() => this.canWrite() || this.delegate());
  protected readonly canValidate = computed(
    () => this.session.has('policies:read') || this.session.isOwnerOf(this.policyProject()) || this.delegate(),
  );
  /** The stored entries by principal: what a delegate's change is measured against, as the server measures it. */
  private readonly storedEntries = computed(
    () => new Map((this.loaded()?.policy.entries ?? []).map((e) => [e.principal, e.actions] as const)),
  );
  /** The actions the caller's own entries (its user and its groups) hold in the stored policy. */
  private readonly held = computed(() => {
    const own = new Set(this.session.principals());
    const out = new Set<string>();
    for (const [principal, actions] of this.storedEntries()) if (own.has(principal)) actions.forEach((a) => out.add(a));
    return out;
  });
  /**
   * The presets an entry offers: none to a delegate, which ticks the actions it holds (a preset of one or two of its actions stood as a
   * bare word beside Remove entry, which read as no control at all).
   */
  protected readonly entryPresets = computed(() => (this.delegate() ? [] : this.presetNames));
  /** Why a project policy is read-only: the missing capability or Owner role (R-UI-041). */
  protected readonly projectState = computed(() => {
    const key = this.policyProject();
    return key ? createState(this.session, key, 'policies:write') : 'enabled';
  });
  /** Where "back" leads: the project's policies for a project policy, the policy list otherwise. */
  protected readonly backLink = computed(() => {
    const key = this.policyProject();
    return key ? ['/projects', key, 'policies'] : ['/admin/permissions'];
  });
  /** The repositories of the project, offered as selectors (Q-AUTHZ-179: a project policy covers nothing else). */
  protected readonly projectRepositories = signal<readonly string[]>([]);
  /**
   * An entry names a user, a group or a service account from the shared field (R-UI-150): in a project policy through the
   * project's lookup, which offers the project's own accounts; in a global policy through the admin area's search, which offers
   * the instance-wide ones (Q-AUTHZ-175).
   */
  protected readonly principalKinds = ['user', 'group', 'service_account'] as const;
  protected readonly form = computed<PolicyForm>(() => ({
    name: this.policyName(),
    description: this.description(),
    repositories: this.repositories(),
    packagesInclude: this.packagesInclude(),
    packagesExclude: this.packagesExclude(),
    pathsInclude: this.pathsInclude(),
    pathsExclude: this.pathsExclude(),
    entries: this.entries(),
  }));
  /**
   * The policy as the preview validates it, a new one is created and **Try it** evaluates it: with its name, the stored one's too. The
   * server validates the name of every body (R-AUTHZ-021); without it a stored policy's preview said its name was invalid, and **Review
   * and save** refused every change of it (2026-11-25). A replace sends the form without the name, which the route carries.
   */
  protected readonly body = computed(() => this.inputOf(this.form(), true));
  /** The stored policy as an input, to tell whether anything changed. */
  private readonly baseline = computed(() => {
    const l = this.loaded();
    return l ? this.inputOf(formFromPolicy(l.policy), false) : this.inputOf(EMPTY_FORM, false);
  });
  protected readonly dirty = computed(
    () => JSON.stringify(this.inputOf(this.form(), false)) !== JSON.stringify(this.baseline()),
  );

  // Preview.
  protected readonly validation = signal<PolicyValidation | null>(null);
  protected readonly validating = signal(false);
  protected readonly previewOpen = signal(false);
  private validationGeneration = 0;
  protected readonly serverProblems = computed<readonly PolicyProblem[]>(() => {
    const live = this.validation()?.errors ?? [];
    const fromSave = [...(this.saveError()?.fieldErrors.values() ?? [])].map((f) => ({
      pointer: f.pointer,
      code: f.code,
      detail: f.detail ?? '',
      ...(f.repository ? { repository: f.repository } : {}),
    }));
    const seen = new Set(live.map((p) => `${p.pointer}|${p.code}`));
    return [...live, ...fromSave.filter((p) => !seen.has(`${p.pointer}|${p.code}`))];
  });

  /**
   * Whether the form offers package and path patterns (Q-AUTHZ-452): not while the selectors name only virtual repositories, whose
   * content is decided on their members, so a pattern would narrow nothing and the server refuses it. A pattern already in the form
   * stays offered, with its refusal at the field, so that it can be removed.
   */
  protected readonly offersPatterns = computed(
    () =>
      this.validation()?.virtualOnly !== true ||
      [this.packagesInclude(), this.packagesExclude(), this.pathsInclude(), this.pathsExclude()].some((v) => v.trim() !== ''),
  );

  // Pattern tester.
  protected readonly testDimension = signal('packages');
  protected readonly testValue = signal('');
  protected readonly dimensionOptions: readonly SelectOption[] = [
    { value: 'packages', label: $localize`:@@policy.test.packages:Package name` },
    { value: 'paths', label: $localize`:@@policy.test.paths:Path` },
  ];
  protected readonly testVerdict = computed<SetVerdict | null>(() => {
    const value = this.testValue().trim();
    if (!value) return null;
    const dimension = this.testDimension() === 'paths' ? 'paths' : 'packages';
    const [inc, exc] =
      dimension === 'paths'
        ? [lines(this.pathsInclude()), lines(this.pathsExclude())]
        : [lines(this.packagesInclude()), lines(this.packagesExclude())];
    return verdict(dimension, inc, exc, value);
  });

  // "Try it".
  /** The principal of "Try it", one choice of the shared field. */
  protected readonly askPrincipal = signal<readonly string[]>([]);
  protected readonly askRepository = signal('');
  protected readonly askAction = signal('read');
  protected readonly explanation = signal<Explanation | null>(null);
  protected readonly explainError = signal<ApiError | null>(null);
  protected readonly mine = signal<boolean | null>(null);
  protected readonly actionOptions: readonly SelectOption[] = POLICY_ACTIONS.map((a) => ({ value: a, label: a }));
  protected readonly presetNames = Object.keys(PRESETS);
  protected readonly presetGroupLabel = $localize`:@@policy.preset:Preset`;

  constructor() {
    this.drafts.track(() => (this.dirty() ? this.form() : null), inject(DestroyRef));
    effect(() => {
      const name = this.name();
      this.project();
      untracked(() => void this.init(name));
    });
    // The repositories of the policy's project, for the selector buttons.
    effect(() => {
      const key = this.policyProject();
      untracked(() => void this.loadProjectRepositories(key));
    });
    // Live validation, debounced.
    effect((onCleanup) => {
      const body = this.body();
      if (!this.canValidate()) return;
      const timer = setTimeout(() => void this.validate(body), PREVIEW_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }

  private async init(name: string | undefined): Promise<void> {
    this.formKnown.set(false);
    this.loaded.set(null);
    this.idempotencyKey = newIdempotencyKey();
    if (name === undefined) {
      this.setForm(EMPTY_FORM);
    } else {
      try {
        const l = await this.api.load(name, this.project() ?? null);
        this.loaded.set(l);
        this.setForm(formFromPolicy(l.policy));
      } catch (e) {
        this.loadError.set(asApiError(e));
        return;
      }
    }
    // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
    this.loadError.set(null);
    this.formKnown.set(true);
    this.hook();
    // A draft kept across re-authentication (R-UI-042).
    const draft = this.drafts.take<PolicyForm>();
    if (draft) {
      this.setForm({ ...draft, entries: draft.entries.map((e) => newRow(e.principal, e.actions)) });
      this.notifier.status($localize`:@@policy.draft-restored:Your entries were restored. Save the policy again.`);
    }
  }

  /** Whether the page knows whether it creates and whose policy it is: the policy is read, or the form is new. */
  private readonly formKnown = signal(false);
  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014), once the page knows whether it creates and whose policy it is: the policy as the
   * API's input names it (a full writer's; a delegated manager changes entries one by one, within what it holds). Nothing is saved:
   * the person reviews and saves.
   */
  protected readonly marks = agentFill(
    () => {
      if (!this.formKnown()) return null;
      const project = this.policyProject() !== null;
      if (this.isNew()) return project ? 'createProjectPermissionPolicy' : 'createPermissionPolicy';
      return project ? 'replaceProjectPermissionPolicy' : 'replacePermissionPolicy';
    },
    {
      name: unless(() => (this.isNew() ? null : 'The name of a stored policy is fixed.'), text(this.policyName)),
      description: text(this.description, { max: 1024 }),
      resources: { read: () => this.body().resources, write: (v) => this.fillResources(v) },
      entries: { read: () => this.body().entries, write: (v) => this.fillEntries(v) },
    },
    {
      values: () => this.inputOf(this.form(), this.isNew()),
      closed: () =>
        this.canWrite()
          ? null
          : 'The user may not change this policy as a whole: that needs policies:write or the Owner role of its project; the assistant fills none of it.',
      missing: (member) => {
        if (member === 'project') return 'The policy belongs to the project of its page.';
        if (member === 'resourceType') return 'A policy is on repositories; there is no other resource type.';
        return `The policy has no field for ${member}: the server sets it.`;
      },
    },
  );
  private readonly forms = inject(AgentForms);
  private readonly destroyed = inject(DestroyRef);
  private hooked = false;

  /** The opener of the delete's confirmation (R-AGENT-011), once the page knows whose stored policy it shows. */
  private hook(): void {
    if (this.hooked || this.isNew()) return;
    this.hooked = true;
    this.forms.registerOpener(
      this.policyProject() ? 'deleteProjectPermissionPolicy' : 'deletePermissionPolicy',
      openWhen(
        () => this.remove(),
        () => (this.canWrite() ? null : 'Deleting the policy needs policies:write or the Owner role of its project.'),
      ),
      this.destroyed,
    );
  }

  /** The resources of a fill: repository selectors, and package and path patterns, each a list; a pattern opens the limits. */
  private fillResources(v: unknown): string | null {
    const r = (typeof v === 'object' && v !== null && !Array.isArray(v) ? v : null) as Record<string, unknown> | null;
    const pair = (x: unknown): x is { include?: unknown; exclude?: unknown } =>
      x === undefined ||
      (typeof x === 'object' && x !== null && Object.entries(x).every(([k, list]) => (k === 'include' || k === 'exclude') && isTexts(list)));
    if (!r || !Object.keys(r).every((k) => ['repositories', 'packages', 'paths'].includes(k)) || (r['repositories'] !== undefined && !isTexts(r['repositories'])) || !pair(r['packages']) || !pair(r['paths'])) {
      return 'an object of repositories (a list of selectors), packages and paths (each an object of include and exclude, lists of patterns)';
    }
    const join = (list: unknown): string => (list as string[]).join('\n');
    if (r['repositories'] !== undefined) this.repositories.set(join(r['repositories']));
    const packages = r['packages'] as { include?: unknown; exclude?: unknown } | undefined;
    const paths = r['paths'] as { include?: unknown; exclude?: unknown } | undefined;
    if (packages?.include !== undefined) this.packagesInclude.set(join(packages.include));
    if (packages?.exclude !== undefined) this.packagesExclude.set(join(packages.exclude));
    if (paths?.include !== undefined) this.pathsInclude.set(join(paths.include));
    if (paths?.exclude !== undefined) this.pathsExclude.set(join(paths.exclude));
    this.resourcesOpen.set(true);
    if (packages || paths) this.limitsOpen.set(true);
    return null;
  }

  /** The entries of a fill: each a principal by its reference and its actions; they replace the form's entries. */
  private fillEntries(v: unknown): string | null {
    const fits =
      Array.isArray(v) &&
      v.every(
        (e) =>
          typeof e === 'object' &&
          e !== null &&
          typeof (e as { principal?: unknown }).principal === 'string' &&
          /^(user|group|sa):\S/.test((e as { principal: string }).principal) &&
          isTexts((e as { actions?: unknown }).actions) &&
          ((e as { actions: string[] }).actions).every((a) => (POLICY_ACTIONS as readonly string[]).includes(a)),
      );
    if (!fits) return `a list of entries, each a principal by its reference (user:<name>, group:<name>, sa:<name>) and its actions of ${POLICY_ACTIONS.join(', ')}`;
    this.entries.set((v as { principal: string; actions: string[] }[]).map((e) => newRow(e.principal, POLICY_ACTIONS.filter((a) => e.actions.includes(a)))));
    this.principalsOpen.set(true);
    return null;
  }

  private async loadProjectRepositories(key: string | null): Promise<void> {
    if (!key) {
      this.projectRepositories.set([]);
      return;
    }
    try {
      this.projectRepositories.set((await this.repositoriesApi.list({ project: key })(null, 500)).items.map((r) => r.key));
    } catch {
      // The buttons are a convenience; the selectors can be typed.
      this.projectRepositories.set([]);
    }
  }

  /** The request body: the form, with the project of the policy where it has one. */
  private inputOf(f: PolicyForm, withName: boolean): PermissionPolicyInput {
    return inputFromForm(f, withName, this.policyProject());
  }

  protected readonly nameHint = computed(() => {
    const key = this.policyProject();
    return key
      ? $localize`:@@policy.name-hint-project:Unique within the project ${key}:project: and cannot be changed later.`
      : $localize`:@@policy.name-hint:Cannot be changed later.`;
  });
  /** A project policy names the repositories of its project by bare key; a global one names `<project>/<key>` patterns (R-AUTHZ-004). */
  protected readonly selectorHint = computed(() =>
    this.policyProject()
      ? $localize`:@@policy.repositories-hint-project:One per line: a key (npm-internal), a pattern (npm-team-*) or a class (@any-local, @any-remote, @any-virtual, @any), optionally with a format (@any-local:npm).`
      : $localize`:@@policy.repositories-hint:One per line: project/key (web/npm-internal), a pattern (web/npm-team-*, */npm-remote) or a class of every project (@any-local, @any), optionally with a format (@any-local:npm, */*:npm).`,
  );
  protected readonly projectReposLabel = $localize`:@@policy.project-repos-label:Repositories of the project`;

  protected addSelector(key: string): void {
    if (!lines(this.repositories()).includes(key)) {
      this.repositories.update((text) => (text.trim() === '' ? key : `${text.replace(/(?<!\s)\s+$/, '')}\n${key}`));
    }
  }

  protected entryPrincipals(): readonly string[] {
    return this.entries().map((e) => e.principal);
  }

  /** What the principal field does not offer: the principals the policy names already, and a delegate's own user and groups. */
  protected entryExclude(): readonly string[] {
    return this.delegate() ? [...this.entryPrincipals(), ...this.session.principals()] : this.entryPrincipals();
  }

  private setForm(f: PolicyForm): void {
    this.policyName.set(f.name);
    this.description.set(f.description);
    this.repositories.set(f.repositories);
    this.packagesInclude.set(f.packagesInclude);
    this.packagesExclude.set(f.packagesExclude);
    this.pathsInclude.set(f.pathsInclude);
    this.pathsExclude.set(f.pathsExclude);
    this.entries.set(f.entries);
    if ([f.packagesInclude, f.packagesExclude, f.pathsInclude, f.pathsExclude].some((v) => v.trim() !== '')) {
      this.limitsOpen.set(true);
    }
  }

  // Entries.

  /** An entry of the caller's own principal set, which a delegate never changes. */
  protected ownEntry(e: EntryRow): boolean {
    return this.delegate() && this.session.principals().includes(e.principal);
  }

  /** A delegate keeps the principal of a stored entry: changing it removes one entry and adds another. */
  protected principalLocked(e: EntryRow): boolean {
    return !this.canEditEntries() || (this.delegate() && this.storedEntries().has(e.principal));
  }

  /** Why a delegate cannot change the action of the entry; '' where it can, or where nobody here may (no box to explain). */
  protected actionReason(e: EntryRow, action: string): string {
    if (!this.delegate()) return '';
    if (this.ownEntry(e)) return this.ownEntryReason;
    if (action === 'manage') return this.manageReason;
    if (!this.held().has(action)) {
      return $localize`:@@policy.delegate.not-held:You do not hold ${action}:action: in this policy, so you cannot grant it or take it away.`;
    }
    return '';
  }

  /** Why a delegate cannot remove the entry: its own, or one whose stored actions it may not take away. */
  protected removeReason(e: EntryRow): string {
    if (!this.delegate()) return '';
    if (this.ownEntry(e)) return this.ownEntryReason;
    const stored = this.storedEntries().get(e.principal) ?? [];
    if (stored.includes('manage')) return this.manageReason;
    const missing = stored.filter((a) => !this.held().has(a));
    if (missing.length > 0) {
      const actions = missing.join(', ');
      return $localize`:@@policy.delegate.remove-not-held:This entry holds ${actions}:actions:, which you do not hold in this policy, so you cannot remove it.`;
    }
    return '';
  }

  protected readonly ownEntryReason = $localize`:@@policy.delegate.own:Your own entry: a manager does not change its own rights.`;
  protected readonly manageReason = $localize`:@@policy.delegate.manage:Only the project's Owners give and take manage.`;

  protected addEntry(): void {
    this.entries.update((list) => [...list, newRow()]);
  }

  protected removeEntry(id: number): void {
    const row = this.entries().find((e) => e.id === id);
    if (row && this.removeReason(row) !== '') return;
    this.entries.update((list) => list.filter((e) => e.id !== id));
  }

  protected setPrincipal(id: number, principal: string): void {
    this.entries.update((list) => list.map((e) => (e.id === id ? { ...e, principal } : e)));
  }

  protected toggleAction(id: number, action: string, on: boolean): void {
    const row = this.entries().find((e) => e.id === id);
    if (row && this.actionReason(row, action) !== '') return;
    this.entries.update((list) =>
      list.map((e) => {
        if (e.id !== id) return e;
        const set = new Set(e.actions);
        if (on) set.add(action);
        else set.delete(action);
        return { ...e, actions: POLICY_ACTIONS.filter((a) => set.has(a)) };
      }),
    );
  }

  protected presetTitle(preset: string): string {
    return (PRESETS[preset] ?? []).join(', ');
  }

  protected reload(): void {
    void this.init(this.name());
  }

  protected applyPreset(id: number, preset: string): void {
    const actions = PRESETS[preset];
    if (!actions || !this.entryPresets().includes(preset)) return;
    this.entries.update((list) => list.map((e) => (e.id === id ? { ...e, actions } : e)));
  }

  // Validation and its problems.

  protected async validate(body: PermissionPolicyInput = this.body()): Promise<void> {
    const generation = ++this.validationGeneration;
    this.validating.set(true);
    try {
      const result = await this.api.validate(body);
      if (generation === this.validationGeneration) this.validation.set(result);
    } catch {
      if (generation === this.validationGeneration) this.validation.set(null);
    } finally {
      if (generation === this.validationGeneration) this.validating.set(false);
    }
  }

  /** Problems whose JSON pointer starts with `prefix`, as sentences (R-UI-044: text next to the field). */
  protected problems(prefix: string): readonly string[] {
    return this.serverProblems()
      .filter((p) => p.pointer === prefix || p.pointer.startsWith(prefix + '/'))
      .map((p) => this.problemText(p));
  }

  /**
   * A problem in words: never the server's pattern (UI-A-42). The name's rule is said in plain words; another problem is the
   * shared sentence of its code, else the server's detail.
   */
  /**
   * The preview's problems by the fields' rule (UI-A-42): a problem of a field shows once the field holds a value or a save was
   * tried; a problem of an entry shows at once, because an entry exists only after the user added it.
   */
  protected readonly previewProblems = computed<readonly PolicyProblem[]>(() => {
    const errors = this.validation()?.errors ?? [];
    if (this.attempted()) return errors;
    return errors.filter((p) => this.pointerFilled(p.pointer));
  });

  private pointerFilled(pointer: string): boolean {
    const filled = (...values: string[]): boolean => values.some((v) => v.trim() !== '');
    if (pointer.startsWith('/name')) return filled(this.policyName());
    if (pointer.startsWith('/description')) return filled(this.description());
    if (pointer.startsWith('/resources/repositories')) return filled(this.repositories());
    if (pointer.startsWith('/resources/packages')) return filled(this.packagesInclude(), this.packagesExclude());
    if (pointer.startsWith('/resources/paths')) return filled(this.pathsInclude(), this.pathsExclude());
    return true;
  }

  /** The field a problem's JSON pointer names, by the label the user sees, never the pointer. */
  protected pointerLabel(pointer: string): string {
    const entry = /^\/entries\/(\d+)/.exec(pointer);
    if (entry) {
      const n = Number(entry[1]) + 1;
      return $localize`:@@policy.pointer-entry:Entry ${n}:n:`;
    }
    if (pointer.startsWith('/name')) return $localize`:@@policy.name:Name`;
    if (pointer.startsWith('/description')) return $localize`:@@policy.description:Description`;
    if (pointer.startsWith('/resources/repositories')) return $localize`:@@policy.repositories:Repository selectors`;
    if (pointer.startsWith('/resources/packages')) return $localize`:@@policy.packages:Package names`;
    if (pointer.startsWith('/resources/paths')) return $localize`:@@policy.paths:Paths`;
    if (pointer.startsWith('/resources')) return $localize`:@@policy.resources:Repositories and patterns`;
    return $localize`:@@policy.general:General`;
  }

  protected problemText(p: PolicyProblem): string {
    if (p.pointer === '/name' && p.code === 'invalid_value' && p.reason === 'name') {
      return $localize`:@@policy.name-invalid:Use lower-case letters, digits, dots, hyphens and underscores, starting with a letter or digit, at most 128\u00a0characters.`;
    }
    if (p.reason === 'not_for_kind' && /^\/resources\/(packages|paths)\//.test(p.pointer)) {
      return $localize`:@@problem.virtual_patterns_not_applicable:A virtual repository's content is decided on its members, so these patterns narrow nothing. Put them on a policy of the members.`;
    }
    return fieldMessage(p);
  }

  protected warningText = warningText;

  protected readonly covers = computed(() => this.validation()?.covers ?? []);
  /**
   * **Test this policy** (R-UI-027, R-UI-028): the explainer in a new tab, asked about the stored policy's first principal, its first
   * action and the first repository it covers, so the draft here stays untouched. For a saved policy and a reader who may explain
   * another principal (Q-AUTHZ-401); null otherwise.
   */
  protected readonly testQuery = computed(() => {
    const policy = this.loaded()?.policy;
    if (!policy || !(this.session.has('policies:read') && this.session.has('identities:read'))) return null;
    const entry = policy.entries[0];
    if (!entry) return null;
    const repository = this.covers()[0];
    // The entry's first action, `write` (R-AUTHZ-006's set of read, annotate and deploy) asked as its widest, `deploy`.
    const first = entry.actions[0] === 'write' ? 'deploy' : (entry.actions[0] ?? 'read');
    return { principal: entry.principal, action: first, ...(repository ? { repository } : {}) };
  });

  // Pattern tester text.

  protected verdictText(v: SetVerdict): string {
    switch (v.kind) {
      case 'unrestricted':
        return $localize`:@@policy.test.unrestricted:Matches: this list has no include pattern, so it is not restricted.`;
      case 'included':
        return $localize`:@@policy.test.included:Matches: included by ${v.pattern}:pattern:.`;
      case 'excluded':
        return $localize`:@@policy.test.excluded:Does not match: excluded by ${v.pattern}:pattern:.`;
      case 'not-included':
        return $localize`:@@policy.test.not-included:Does not match: no include pattern matches.`;
      default:
        return $localize`:@@policy.test.invalid:The pattern ${v.pattern}:pattern: is not valid.`;
    }
  }

  protected verdictOk(v: SetVerdict): boolean {
    return v.kind === 'unrestricted' || v.kind === 'included';
  }

  // Try it.

  /** An explanation step's sentence with its marked values. */
  protected stepText(text: string | ValueText): ValueText {
    return typeof text === 'string' ? valueText(() => text) : text;
  }

  protected async explain(event: Event): Promise<void> {
    event.preventDefault();
    this.askMissing.set(this.askPrincipal().length === 0 || this.askRepository().trim() === '');
    if (this.askMissing()) return;
    const v = this.validation();
    const draft: ExplainDraft = {
      input: this.body(),
      covers: v?.covers ?? [],
      invalid: v === null || !v.valid,
    };
    const question = {
      principal: this.askPrincipal()[0] ?? '',
      repository: this.askRepository().trim(),
      action: this.askAction(),
    };
    this.explainError.set(null);
    this.mine.set(null);
    try {
      this.explanation.set(await this.explainer.explain(question, draft));
      const [allowed] = await this.session.check([
        { repository: question.repository, action: question.action },
      ]);
      this.mine.set(allowed ?? false);
    } catch (e) {
      this.explanation.set(null);
      this.explainError.set(asApiError(e));
    }
  }

  // Saving.

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.attempted.set(true);
    this.saveError.set(null);
    this.busy.set(true);
    try {
      await this.validate();
      if ((this.validation()?.errors.length ?? 0) > 0) {
        this.previewOpen.set(true);
        return;
      }
      const l = this.loaded();
      if (l === null) {
        await this.create();
      } else {
        const diff = diffPolicy(this.baseline(), this.inputOf(this.form(), false));
        const ref = this.dialog.open(PolicyDiffDialog, {
          data: { name: l.policy.name, lines: diff, managedBy: l.policy.managedBy ?? null },
          maxWidth: '40rem',
        });
        if ((await firstValueFrom(ref.closed)) === true) await this.replace(l);
      }
    } catch (e) {
      await this.failed(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  private async create(): Promise<void> {
    const project = this.policyProject();
    const saved = await this.api.create(project, this.body(), this.idempotencyKey);
    this.afterWrite(saved, $localize`:@@policy.created:Policy created.`);
    await this.router.navigate(project ? ['/projects', project, 'policies', saved.policy.name] : ['/admin/permissions', saved.policy.name]);
  }

  private async replace(l: LoadedPolicy): Promise<void> {
    const saved = await this.api.replace(l.policy.name, l.policy.project, this.inputOf(this.form(), false), l.etag);
    this.afterWrite(saved, $localize`:@@policy.saved:Policy saved.`);
  }

  private afterWrite(saved: LoadedPolicy, done: string): void {
    this.marks.clear();
    this.loaded.set(saved);
    this.setForm(formFromPolicy(saved.policy));
    this.notifier.status(done);
    // The grants changed; the decisions the tab cached and its own capabilities may differ.
    void this.session.refreshCapabilities().catch(() => undefined);
  }

  private async failed(error: ApiError): Promise<void> {
    if (error.code === 'reauthentication_required') {
      this.drafts.keep(this.form());
      this.saveError.set(error);
    } else if (error.status === 412 && error.code === 'authz_epoch_unknown') {
      await this.reconcile();
    } else if (error.status === 412) {
      await this.conflict();
    } else {
      this.saveError.set(error);
    }
  }

  /**
   * 412 `authz_epoch_unknown` (R-UI-042): the epoch the tab holds is not known to the replica, so
   * the HTTP layer dropped it. Read the policy again and say whether the change is stored.
   */
  private async reconcile(): Promise<void> {
    const name = this.loaded()?.policy.name ?? this.policyName().trim();
    if (!name) return;
    try {
      const current = await this.api.load(name, this.policyProject());
      const mineBody = JSON.stringify(this.inputOf(this.form(), false));
      const stored = JSON.stringify(this.inputOf(formFromPolicy(current.policy), false));
      this.loaded.set(current);
      if (mineBody === stored) {
        this.notifier.status($localize`:@@policy.epoch-stored:The change is stored.`);
      } else {
        this.setForm(formFromPolicy(current.policy));
        this.notifier.alert(
          $localize`:@@policy.epoch-maybe:Your change may not have been saved. The policy is shown as it is stored now.`,
        );
      }
    } catch (e) {
      this.saveError.set(asApiError(e));
    }
  }

  /** 412 `precondition_failed`: their version against mine; "Overwrite" sends mine with the new ETag. */
  private async conflict(): Promise<void> {
    const l = this.loaded();
    if (!l) return;
    const current = await this.api.load(l.policy.name, l.policy.project);
    const mine = this.inputOf(this.form(), false);
    const theirs = this.inputOf(formFromPolicy(current.policy), false);
    if (JSON.stringify(mine) === JSON.stringify(theirs)) {
      // A retried write that did commit: report success instead of a conflict.
      this.afterWrite(current, $localize`:@@policy.saved:Policy saved.`);
      return;
    }
    const decision = await this.conflicts.resolve({ mine: { ...mine }, theirs: { ...theirs }, fields: policyConflictFields() });
    if (decision === 'overwrite') {
      this.afterWrite(await this.api.replace(l.policy.name, l.policy.project, mine, current.etag), $localize`:@@policy.saved:Policy saved.`);
    } else {
      this.loaded.set(current);
      this.setForm(formFromPolicy(current.policy));
    }
  }

  protected async remove(): Promise<void> {
    const l = this.loaded();
    if (!l) return;
    const answer = await this.confirmer.ask({
      agentForm: ['deletePermissionPolicy', 'deleteProjectPermissionPolicy'],
      title: $localize`:@@policy.delete-title:Delete this policy?`,
      lines: withManagedLine([$localize`:@@policy.delete-text:${l.policy.name}:policy: stops granting access at once on every replica.`], l.policy.managedBy),
      confirmLabel: $localize`:@@policy.delete-confirm:Delete`,
    });
    if (answer === null) return;
    try {
      await this.api.delete(l.policy.name, l.policy.project, l.etag);
      this.notifier.status($localize`:@@policy.deleted:Policy deleted.`);
      void this.session.refreshCapabilities().catch(() => undefined);
      await this.router.navigate(this.backLink());
    } catch (e) {
      this.saveError.set(asApiError(e));
    }
  }

  /** The two groups fold like every settings section; they are open at first (Q-UI-224). */
  protected readonly principalsOpen = signal(true);
  protected readonly resourcesOpen = signal(true);

  protected jump(id: string): void {
    if (id === 'sec-principals') this.principalsOpen.set(true);
    if (id === 'sec-resources') this.resourcesOpen.set(true);
    const el = document.getElementById(id);
    el?.scrollIntoView?.({ block: 'start' });
    el?.focus();
  }

  protected expand = expandActions;
}

function isTexts(v: unknown): v is string[] {
  return Array.isArray(v) && v.every((x) => typeof x === 'string');
}
