import { DocumentBlock } from '../../shared/document-block';
import { Component, DestroyRef, computed, effect, inject, input, linkedSignal, resource, signal, untracked, viewChild } from '@angular/core';
import { ActivatedRouteSnapshot, ResolveFn, Router, RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { collectAll } from '../../api/pagination';
import { ApiError, FieldProblem } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import {
  FormatDescriptor,
  RepositoriesApi,
  Repository,
  RepositoryClass,
  RepositoryDefaults,
  RepositorySummary,
  repoRef,
} from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { ServerAddress } from '../../core/server-address';
import { SessionStore } from '../../core/session-store';
import { UPSTREAM_PROJECT, upstreamKeyOf } from '../../core/upstream-project';
import { WellKnownMembers } from './well-known-members';
import { isFilesAddress } from '../../api/refs';
import { SelectOption } from '../../shared/access/fields';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem, fieldMessage, problemsAt } from '../../shared/field-errors';
import { asApiError, failureOf, readAgainWhileFailed, valueOf } from '../../shared/paged-resource';
import { heldWhileFocused } from '../../shared/held-while-focused';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { GrowArea } from '../../shared/ui/grow-area';
import { Disclosure } from '../../shared/ui/disclosure';
import { PageHeader } from '../../shared/ui/page-header';
import {
  VISIBILITY_LEVELS,
  VisibilityLevel,
  VisibilityLevelControl,
  aboveProjectReasons,
  firstReasons,
  installationReasons,
  restrictedNotes,
} from '../../shared/ui/visibility-level';
import { VisibilityApi, VisibilityChoices } from '../../api/visibility-api';
import { CreateDeliverySettings, deliveryPointerLabel, deliveryTarget } from './create-delivery';
import { FormatSettings, formatPartNodes } from './format-settings';
import { MemberPicker, memberCandidates } from './member-picker';
import { MemberScopeOffer } from './member-scope';
import { MemberScope, RemoteScope, scopeNames, scopeSettingOf } from './remote-scope';
import { ShadowingConfirm } from './shadowing-dialog';
import { TermsConfirm } from './terms-dialog';
import { MirrorSettings, mirrorPointerLabel, mirrorTarget } from './mirror-settings';
import { CLASSES, classHelp, classLabel, classTrustHint } from './repository-class';
import { RepositoryFields } from './repository-fields';
import { RepositoryFormatChooser } from './repository-format-chooser';
import {
  EMPTY_FORM,
  FormatMemberOf,
  RepositoryForm,
  apiAddress,
  createBodyOf,
  curlOf,
  keyRefused,
  keyShapeText,
  keyShapeValid,
  maskSecrets,
  mirrorDefaultsOf,
  refusedKeyText,
} from './repository-model';
import { SettingSchema, errorTarget, lockedSettings, settingLabel, settingNodes, withHostDefaults, withPresetDefaults } from './settings-schema';
import { UpstreamDefaults, effectiveUrl, initialUpstream, presetDefaultsOf, presetWithSettings, upstreamDefaultsOf, withoutPackageNames } from './upstream-model';
import { UpstreamSettings, upstreamPointerLabel, upstreamTarget } from './upstream-settings';
import { Loading } from '../../shared/ui/loading';
import { Tooltip } from '../../shared/ui/tooltip';
import { Busy } from '../../shared/ui/busy';
import { AgentForms, AgentMark, AgentMarks, FillOutcome } from '../../shared/agent-fill';
import { formatSettingsHeading, newRepositoryHeading } from '../../core/format-names';

type KeyCheck = 'idle' | 'checking' | 'free' | 'taken' | 'unknown';

/** The pointers whose fields are in **Advanced settings**: an error there opens it (R-UI-083). */
const ADVANCED_POINTERS = ['/adminNotes', '/includePatterns', '/excludePatterns', '/hideExistence', '/remote/mode', '/remote/mirror', '/remote/delivery'];

/** The title of the form's route: "New OCI (Docker) repository" (R-UI-080, Q-UI-353); the chooser's title for an unknown format. */
export const newRepositoryTitle: ResolveFn<string> = async (route: ActivatedRouteSnapshot) => {
  const name = route.paramMap.get('format') ?? '';
  let format: FormatDescriptor | undefined;
  try {
    format = (await inject(RepositoriesApi).formats()).find((f) => f.name === name);
  } catch {
    format = undefined;
  }
  // A system-only format has no form: its address shows the chooser, under the chooser's title (Q-UI-1201).
  return format && !format.systemOnly ? createHeading(format) : $localize`:@@route.repositories.new.title:New repository`;
};

/** "New <display name> repository" (newRepositoryHeading). */
export function createHeading(format: FormatDescriptor): string {
  return newRepositoryHeading(format.name, format.displayName ?? format.name);
}

/** The class a new repository of the format starts with: local where the format has it (Q-UI-341). */
function presetClass(format: FormatDescriptor | null): RepositoryClass {
  return CLASSES.find((c) => format?.classes.includes(c)) ?? 'local';
}

/** What a form that asks for a recent sign-in keeps across the redirect; never a password (R-UI-043). */
interface CreateDraft {
  readonly format: string;
  readonly cls: RepositoryClass;
  readonly form: RepositoryForm;
  readonly keyEdited: boolean;
  readonly artifacts: VisibilityLevel | null;
  readonly members: readonly string[];
  readonly deployTarget: string | null;
  readonly targetChosen: boolean;
  readonly scopeEdited: boolean;
}

/**
 * The form of a new repository of one format (R-UI-080 to R-UI-088, Q-UI-340 to Q-UI-353): one page titled after the format, with
 * the class, the key (the server's free suggestion, R-REPO-063), the description, the visibility (preset from the same answer; left
 * out when it is not known, so the server applies its default), the class's own group (the upstream of a remote, the members and the
 * deployment target of a virtual repository), and every other setting in one closed **Advanced settings** section. Nothing is red
 * before it was touched or the form was sent (Q-UI-350). The create writes only what differs from a default (Q-UI-80), with the
 * `Idempotency-Key` generated when the form opened (R-UI-042), and opens the new repository's content page.
 */
@Component({
  selector: 'quader-repository-create',
  imports: [AgentMark, Busy, Loading, 
    GrowArea,
    RouterLink,
    Tooltip,
    CreateDeliverySettings,
    DocumentBlock,
    Disclosure,
    ErrorNotice,
    ErrorSummary,
    FormatSettings,
    MemberPicker,
    MemberScopeOffer,
    MirrorSettings,
    PageHeader,
    RepositoryFields,
    RepositoryFormatChooser,
    UpstreamSettings,
    VisibilityLevelControl,
  ],
  providers: [RemoteScope],
  templateUrl: './repository-create.html',
  styleUrl: './repository-create.scss',
})
export class RepositoryCreate implements HasUnsavedChanges {
  private readonly api = inject(RepositoriesApi);
  private readonly shadowing = inject(ShadowingConfirm);
  private readonly terms = inject(TermsConfirm);
  private readonly projectsApi = inject(ProjectsApi);
  private readonly router = inject(Router);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly drafts = inject(DraftStore);
  private readonly serverAddress = inject(ServerAddress);
  private readonly destroyed = inject(DestroyRef);
  /** The fields the assistant set (R-AGENT-014). */
  protected readonly marks = new AgentMarks();

  /** Route parameter `:project`: the project the repository is created in, given by the address and not chosen (Q-UI-1040). */
  readonly project = input<string | undefined>();
  /** Route parameter `:format`: the format the form is for. */
  readonly format = input<string | undefined>();
  /**
   * The query parameter `class`: the class the form starts with where it is one of the format's. The line under the presets of a
   * new remote leads to a new virtual repository of the same format with it (R-UI-191).
   */
  readonly class = input<string | undefined>();

  private readonly summaryView = viewChild(ErrorSummary);

  /** Generated when the form opens and kept until it closes (R-UI-042). */
  private readonly idempotencyKey = newIdempotencyKey();

  protected readonly formats = resource({ loader: () => this.api.formats() });
  private readonly baseUrl = resource({ loader: () => this.serverAddress.baseUrl() });
  protected readonly descriptor = computed<FormatDescriptor | null>(
    () => (valueOf(this.formats) ?? []).find((f) => f.name === this.format()) ?? null,
  );
  /**
   * The format of the address when it is system only: the chooser is shown with the sentence that the installation creates its
   * repository, and no form (Q-UI-1201). The defaults are not asked for it.
   */
  protected readonly systemOnlyFormat = computed(() => (this.descriptor()?.systemOnly ? this.descriptor() : null));
  /** The format of the address when the installation does not have it: the chooser is shown with a notice (R-UI-080). */
  protected readonly unknownFormat = computed(() =>
    valueOf(this.formats) !== undefined && this.descriptor() === null ? (this.format() ?? '') : null,
  );
  protected readonly formatLabel = computed(() => this.descriptor()?.displayName ?? this.format() ?? '');
  /** The heading of the format's own settings, "VS Code extension settings" (formatSettingsHeading). */
  protected readonly formatSettingsHeading = computed(() => formatSettingsHeading(this.format() ?? '', this.formatLabel()));
  protected readonly heading = computed(() => {
    const f = this.descriptor();
    return f ? createHeading(f) : '';
  });
  protected readonly projectLine = computed(() =>
    this.chosenProject() ? $localize`:@@repo.create.in-project:In the project ${this.chosenProject()}:project:.` : '',
  );
  /** The format chooser of the project. */
  protected readonly chooserLink = computed(() => ['/projects', this.chosenProject(), 'repositories', 'new']);
  protected readonly oneRepository: Readonly<Record<string, string>> = { kind: 'one' };
  protected readonly cancelLink = computed(() => ['/projects', this.chosenProject(), 'repositories']);
  /** New OCI repository in the same project, where Helm's charts at an oci:// address belong (Q-UI-2031). */
  protected readonly ociLink = computed(() => ['/projects', this.chosenProject(), 'repositories', 'new', 'oci']);
  /** The project the repository is created in: the address's (Q-UI-129, Q-UI-1040). */
  protected readonly chosenProject = computed(() => this.project() ?? '');

  // ---- Class and the defaults of the class (R-REPO-063) ----

  protected readonly classes = CLASSES;
  /** The class of a draft kept across a sign-in; it wins over the preset once the format is known. */
  private restoredClass: RepositoryClass | null = null;
  protected readonly cls = linkedSignal<RepositoryClass>(() => {
    const f = this.descriptor();
    if (this.restoredClass !== null && f?.classes.includes(this.restoredClass)) return this.restoredClass;
    const start = this.class() as RepositoryClass | undefined;
    return start && f?.classes.includes(start) ? start : presetClass(f);
  });
  protected readonly defaults = resource({
    params: () => {
      const format = this.systemOnlyFormat() ? undefined : this.descriptor()?.name;
      const project = this.chosenProject();
      return format && project ? { project, format, cls: this.cls() } : undefined;
    },
    // A caller the server refuses, or a server without the operation, gets the form without the values it would have given:
    // the key is typed, and the visibility is left to the server.
    loader: async ({ params }): Promise<RepositoryDefaults | null> => {
      try {
        return await this.api.defaults(params.project, params.format, params.cls);
      } catch {
        return null;
      }
    },
  });
  /** The artifacts level a create without `visibility` stores; null when not known, and then the field is left out. */
  protected readonly defaultLevel = computed<VisibilityLevel | null>(
    () => valueOf(this.defaults)?.repository.visibility?.artifacts ?? null,
  );
  /** The document of the defaults, for the upstream section's periods; null while not known. */
  protected readonly defaultDocument = computed<Readonly<Record<string, unknown>> | null>(
    () => (valueOf(this.defaults)?.repository as Readonly<Record<string, unknown>> | undefined) ?? null,
  );
  /** The installation's registry presets of the format (R-REPO-076): the buttons of **Registries of this installation** (R-UI-082). */
  protected readonly ownPresets = computed(() => valueOf(this.defaults)?.registryPresets ?? []);
  /** The server's defaults of `remote.mirror` (R-REPO-063): the values of the Mirror group's fields. */
  protected readonly mirrorDefaults = computed(() => mirrorDefaultsOf(this.defaultDocument()));
  private readonly remoteDefaults = computed(() => {
    const r = this.defaultDocument()?.['remote'];
    return typeof r === 'object' && r !== null ? (r as Readonly<Record<string, unknown>>) : null;
  });

  // ---- The form ----

  protected readonly form = signal<RepositoryForm>(EMPTY_FORM);
  /** The form as the screen last set it; a difference is the user's (the unsaved guard). */
  private readonly pristine = signal<RepositoryForm>(EMPTY_FORM);
  private readonly keyEdited = signal(false);
  protected readonly keyTouched = signal(false);
  /** The key field has the focus. */
  protected readonly keyFocused = signal(false);
  /**
   * The class's defaults as the key takes them: an answer that arrives while the key has the focus waits until it is left
   * (Q-UI-702), so the suggestion never lands in a key the person has begun.
   */
  private readonly keyDefaults = heldWhileFocused(() => valueOf(this.defaults), this.keyFocused);
  protected readonly keyCheck = signal<KeyCheck>('idle');
  private keyTimer: ReturnType<typeof setTimeout> | undefined;
  /** **Create repository** was pressed: every field shows its error (R-UI-086). */
  protected readonly submitted = signal(false);
  protected readonly creating = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly advancedOpen = signal(false);
  private created = false;

  /** What the creator chose; null while the preset of R-REPO-063 stands. */
  protected readonly artifactsChoice = signal<VisibilityLevel | null>(null);
  protected readonly artifacts = computed(() => this.artifactsChoice() ?? this.defaultLevel());
  private readonly projectLevel = resource({
    params: () => this.chosenProject() || undefined,
    // A failure leaves the level unknown (null below) and is read again with the formats' Retry.
    loader: async ({ params }): Promise<VisibilityLevel | null> => (await this.projectsApi.get(params)).value.visibility,
  });
  /** The caller's choices (R-API-076): a restricted level is off for whom may not choose it, and marked for an administrator. */
  private readonly visibilityApi = inject(VisibilityApi);
  private readonly choices = resource({
    loader: (): Promise<VisibilityChoices | null> => this.visibilityApi.choices(),
  });
  protected readonly levelReasons = computed(() =>
    firstReasons(aboveProjectReasons(valueOf(this.projectLevel) ?? null), installationReasons(valueOf(this.choices) ?? null)),
  );
  protected readonly levelNotes = computed(() => restrictedNotes(valueOf(this.choices) ?? null));
  /**
   * The formats' failure, kept while they read again (R-UI-216), and its Retry: the server's address and the levels' reads, which
   * run beside the formats, are read again with them when they failed too (Q-UI-1196).
   */
  protected readonly loadFailure = failureOf(this.formats, { also: [this.baseUrl, this.projectLevel, this.choices] });

  // ---- Members of a virtual repository (R-UI-081, Q-UI-347) ----

  protected readonly members = signal<readonly string[]>([]);
  /**
   * The virtual repository takes members of every format: its format's protocol is the files path (the generic format, Q-REPO-543), so the
   * picker offers every format's repositories, each marked by its format (Q-UI-2010).
   */
  protected readonly everyFormat = computed(() => isFilesAddress(this.descriptor()?.protocolBasePath ?? ''));
  /** The catalog for the picker's marks where the virtual repository takes every format; null for one of a single format. */
  protected readonly pickerFormats = computed(() => (this.everyFormat() ? (valueOf(this.formats) ?? null) : null));
  protected readonly deployTarget = signal<string | null>(null);
  private readonly targetChosen = signal(false);
  private readonly candidates = resource({
    params: () => (this.cls() === 'virtual' ? this.chosenProject() || undefined : undefined),
    loader: () => this.api.listAll(),
  });
  /** The repositories the new virtual repository may list (R-REPO-018): nothing contains a repository that does not exist yet. */
  protected readonly pool = computed<readonly RepositorySummary[]>(() =>
    memberCandidates(
      valueOf(this.candidates) ?? [],
      { project: this.chosenProject(), key: null, format: this.descriptor()?.name ?? '', everyFormat: this.everyFormat() },
      new Set(),
    ),
  );
  private readonly poolClasses = computed(() => new Map(this.pool().map((s) => [s.key, s.class] as const)));
  private readonly wellKnownMembers = inject(WellKnownMembers);
  /** The format's well-known repositories of the project `upstream`, the group of the picker (R-UI-189); null while they load. */
  private readonly wellKnownRead = resource({
    params: () => {
      const readable = valueOf(this.candidates);
      return readable && this.cls() === 'virtual'
        ? { format: this.descriptor(), every: this.pickerFormats(), readable }
        : undefined;
    },
    // Whoever creates a virtual repository writes its member list.
    loader: ({ params }) =>
      params.every
        ? this.wellKnownMembers.ofEvery(params.every, params.readable, true)
        : this.wellKnownMembers.of(params.format, params.readable, true),
  });
  protected readonly wellKnown = computed(() => valueOf(this.wellKnownRead) ?? null);

  // ---- The central repository of a preset (R-UI-191, Q-UI-836) ----

  /** The keys of the format's well-known repositories that are active and that the caller reads. */
  private readonly centralRead = resource({
    params: () => (this.cls() === 'remote' ? this.descriptor()?.name : undefined),
    loader: async ({ params }): Promise<ReadonlySet<string>> => {
      try {
        const rows = await collectAll(this.api.list({ project: UPSTREAM_PROJECT, format: params }));
        return new Set(rows.filter((r) => !r.disabled && r.lifecycle !== 'deleting').map((r) => r.key));
      } catch {
        return new Set();
      }
    },
  });
  protected readonly activeCentral = computed<ReadonlySet<string>>(() => valueOf(this.centralRead) ?? new Set());
  /** The form of a new virtual repository of the same format, where the line under the presets leads. */
  protected readonly newVirtualLink = computed(() => ['/projects', this.chosenProject(), 'repositories', 'new', this.format() ?? '']);
  protected readonly newVirtualQuery: Readonly<Record<string, string>> = { class: 'virtual' };
  protected readonly targetOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: $localize`:@@virtual.target.none:None: the repository is read-only` },
    ...this.members()
      .filter((k) => this.poolClasses().get(k) === 'local')
      .map((k) => ({ value: k, label: k })),
  ]);
  protected readonly membersEmpty = $localize`:@@repo.create.members-empty:No member yet. Add the repositories this one serves from.`;

  // ---- Format settings and mirror ----

  protected readonly mirrorGroup = computed(() => this.cls() === 'remote' && this.descriptor()?.mirror === true);
  /** The group Delivery: a remote of a format without package names (R-UI-021); the rules of a package are set on the tab Upstream. */
  protected readonly deliveryGroup = computed(() => this.cls() === 'remote' && withoutPackageNames(this.descriptor()));
  /** The hint of Advanced settings: a remote repository has no paths (R-CUR-002). */
  protected readonly advancedHint = computed(() =>
    this.deliveryGroup()
      ? $localize`:@@repo.create.advanced-hint-files:Notes, access details, what the repository delivers and the settings of the format. The defaults suit most repositories.`
      : this.cls() === 'remote'
      ? $localize`:@@repo.create.advanced-hint-remote:Notes, access details, the mirror and the settings of the format. The defaults suit most repositories.`
      : $localize`:@@repo.create.advanced-hint:Notes, paths and the settings of the format. The defaults suit most repositories.`,
  );
  /** What a create of a remote stores without being told: the values of the upstream's and the delivery's fields. */
  protected readonly upstreamDefaults = computed<UpstreamDefaults>(() =>
    upstreamDefaultsOf(this.descriptor(), this.remoteDefaults(), this.ownPresets()),
  );
  /** The address the remote would use, an emptied field the default preset's. */
  private readonly upstreamUrl = computed(() => effectiveUrl(this.form().upstream, this.upstreamDefaults()));
  /**
   * The settings the well-known upstream of the address carries (R-REPO-062), read while its address stands. The form works without them:
   * the server stores them with a create that omits them.
   */
  private readonly presetRead = resource({
    params: computed(
      () => {
        const format = this.cls() === 'remote' ? this.descriptor()?.name : undefined;
        const preset = format === undefined ? null : presetWithSettings(this.upstreamDefaults(), this.upstreamUrl());
        return format !== undefined && preset !== null ? { format, preset } : undefined;
      },
      { equal: (a, b) => a?.format === b?.format && a?.preset === b?.preset },
    ),
    loader: ({ params: p }) => this.api.presetSettings(p.format, p.preset),
  });
  protected readonly presetLoading = computed(() => this.presetRead.isLoading());
  protected readonly presetFailure = failureOf(this.presetRead);
  /** The focus is in one of the format's settings: what the preset carries waits until it is left (R-UI-084, Q-UI-702). */
  protected readonly settingsFocused = signal(false);
  private readonly presetSettings = heldWhileFocused(() => valueOf(this.presetRead), this.settingsFocused);
  private readonly member = computed<FormatMemberOf | null>(() => {
    const f = this.descriptor();
    if (!f) return null;
    const schema = f.settingsSchema as SettingSchema | null | undefined;
    if (this.cls() !== 'remote') return { name: f.name, schema };
    const upstream = this.upstreamDefaults();
    // A well-known upstream's settings are the values in their fields while its URL stands (R-UI-084, R-REPO-062): Go's checksum database.
    const url = this.upstreamUrl();
    return {
      name: f.name,
      schema: withHostDefaults(withPresetDefaults(schema, { ...presetDefaultsOf(upstream, url), ...this.presetSettings() }), url),
      remote: 'sparse' as const,
      mirror: this.mirrorGroup(),
      mirrorDefaults: this.mirrorDefaults(),
      upstream,
    };
  });
  protected readonly memberPointer = computed(() => `/${this.descriptor()?.name ?? ''}`);
  protected readonly nodes = computed(() => {
    const m = this.member();
    return m ? settingNodes(m.schema, this.cls(), m.name) : [];
  });
  /**
   * The setting that stands under Members of a virtual repository (Q-UI-2360, Q-UI-128540): what is served of the remote members,
   * Debian's suites (formats/debian.md R-DEB-025) and RPM's paths (formats/rpm.md R-RPM-019), shown once a remote member is chosen, since
   * a remote member contributes nothing without it. It is never in Advanced settings.
   */
  private readonly scopeSetting = computed(() => (this.cls() === 'virtual' ? scopeSettingOf(this.descriptor()?.name) : null));
  protected readonly memberSettings = computed<readonly string[]>(() => {
    const setting = this.scopeSetting();
    return setting === null ? [] : [setting];
  });
  private readonly remoteScope = inject(RemoteScope);
  /** What the chosen members have, for the field's value; read again when the members change. */
  private readonly scopeRead = resource({
    params: () => {
      const f = this.descriptor();
      const members = this.members();
      return f && this.scopeSetting() !== null && members.length > 0 ? { project: this.chosenProject(), format: f, members } : undefined;
    },
    loader: ({ params: p }) => this.remoteScope.of(p.project, p.format.name, p.members, p.format.settingsSchema as SettingSchema | null | undefined),
  });
  protected readonly scopeLoading = computed(() => this.scopeRead.isLoading());
  /** The last answer while members stand, so that the field keeps its place while a changed choice is read. */
  private readonly scopeKnown = linkedSignal<{ readonly read: MemberScope | undefined; readonly any: boolean }, MemberScope | null>({
    source: () => ({ read: valueOf(this.scopeRead), any: this.members().length > 0 }),
    computation: (now, before) => (now.any ? (now.read ?? before?.value ?? null) : null),
  });
  protected readonly scopeOffered = computed(() => this.scopeKnown()?.names ?? []);
  /** The names the form holds in the setting. */
  protected readonly scopeValue = computed(() => scopeNames(this.descriptor()?.name, this.form().formatMember));
  /** The person or the assistant set the field: it no longer follows the members. */
  private readonly scopeEdited = signal(false);
  /** A remote member is chosen: a remote repository, a well-known one, or a virtual one that has one. */
  protected readonly remoteMemberChosen = computed(
    () =>
      this.members().some((k) => upstreamKeyOf(k) !== null || this.poolClasses().get(k) === 'remote') ||
      this.scopeKnown()?.remote === true,
  );
  protected readonly formatNodes = computed(() =>
    formatPartNodes(this.nodes(), 'settings').filter(
      (n) => !this.memberSettings().includes(n.path[0] ?? ''),
    ),
  );
  protected readonly formatMirrorNodes = computed(() => formatPartNodes(this.nodes(), 'mirror'));
  /** Without `repositories:write-config` the mirror is read-only (Q-REPO-142). */
  protected readonly mirrorRestricted = computed(() => !this.session.has('repositories:write-config'));
  protected readonly lockedSettings = computed(() => lockedSettings(this.descriptor()?.name, this.mirrorRestricted()));

  // ---- Validation (R-UI-086) ----

  protected readonly keyValid = computed(() => keyShapeValid(this.form().key));
  /** The format's reason where it refuses the key, shown as it is typed (R-REPO-002, Q-API-612); null for a key it takes. */
  protected readonly keyRefusal = computed(() => {
    const f = this.descriptor();
    return f && keyRefused(f, this.form().key) ? refusedKeyText(f) : null;
  });
  protected readonly keyError = computed<string | null>(() => {
    const server = problemsAt(this.fieldErrors(), '/key')[0];
    if (server) return fieldMessage(server);
    const refusal = this.keyRefusal();
    if (refusal) return refusal;
    const key = this.form().key;
    const shapeShown = this.submitted() || (this.keyTouched() && key !== '');
    if (shapeShown && !this.keyValid()) return keyShapeText();
    if (this.keyCheck() === 'taken') return $localize`:@@repo.key.taken:A repository with this key already exists in the project.`;
    return null;
  });
  protected readonly fieldErrors = computed<ReadonlyMap<string, FieldProblem>>(() => this.failure()?.fieldErrors ?? new Map());
  protected readonly descriptionError = computed(() => {
    const problem = problemsAt(this.fieldErrors(), '/description')[0];
    return problem ? fieldMessage(problem) : null;
  });

  /** The form's own errors, as the summary lists them once **Create repository** was pressed. */
  private readonly ownProblems = computed<readonly SummaryItem[]>(() => {
    const items: SummaryItem[] = [];
    const f = this.descriptor();
    if (!this.keyValid() || this.keyCheck() === 'taken' || this.keyRefusal()) {
      items.push({ label: $localize`:@@repo.field.key:Key`, message: this.keyError() ?? keyShapeText(), targetId: 'f-key' });
    }
    if (f && this.cls() === 'remote' && f.upstreamPresets.length === 0 && this.form().upstream.url.trim() === '') {
      items.push({ label: $localize`:@@upstream.url:Upstream URL`, message: missingUrlText(), targetId: 'f-remote-url' });
    }
    return items;
  });
  protected readonly summary = computed<readonly SummaryItem[]>(() => {
    const server = [...this.fieldErrors()].map(([pointer, problem]) => ({
      label: this.pointerLabel(pointer),
      message: fieldMessage(problem),
      targetId: this.pointerTarget(pointer),
      pointer,
    }));
    if (server.length > 0) return server;
    return this.submitted() ? this.ownProblems() : [];
  });

  // ---- The request ----

  protected readonly body = computed<Repository | null>(() => {
    const m = this.member();
    if (!m) return null;
    const level = this.artifactsChoice();
    const visibility = level !== null && level !== this.defaultLevel() ? { artifacts: level, wiki: level } : undefined;
    return createBodyOf(this.cls(), m, this.form(), {
      ...(visibility ? { visibility } : {}),
      ...(this.cls() === 'virtual' ? { virtual: { members: this.members(), deployTarget: this.deployTarget() } } : {}),
    });
  });
  /** The request as shown: a typed password is never displayed (R-UI-043). */
  protected readonly requestBody = computed(() => maskSecrets(this.body()));
  /**
   * The request with curl around a body, so that the shown request shortens a long value (a preset's keyring) and the copied one
   * carries it whole (Q-UI-995).
   */
  protected readonly curl = computed(() => {
    const project = this.chosenProject();
    const path = `/api/v1/projects/${project ? encodeURIComponent(project) : '<project>'}/repositories`;
    const url = apiAddress(valueOf(this.baseUrl), path);
    return (body: unknown) => (body ? curlOf('POST', url, body, ['Idempotency-Key: <a fresh UUID>']) : '');
  });
  protected readonly copyBody = $localize`:@@repo.review.api.copy-body:Copy the request body`;
  protected readonly copyRequest = $localize`:@@repo.detail.api.copy-request:Copy the request`;

  constructor() {
    readAgainWhileFailed(this.presetRead);
    this.destroyed.onDestroy(() => clearTimeout(this.keyTimer));
    // The assistant fills this form through its model and never submits it (R-AGENT-011, R-AGENT-004).
    inject(AgentForms).register(
      { form: 'createProjectRepository', values: () => this.agentValues(), fill: (values) => this.agentFill(values) },
      this.destroyed,
    );
    const draft = this.drafts.take<CreateDraft>();
    if (draft) this.restore(draft);
    // A form that asks for a recent sign-in keeps its draft without secrets across the redirect.
    effect(() => {
      if (!this.session.reauthRequired()) return;
      untracked(() => this.keepDraft());
    });
    // The class's defaults arrive: the key follows the suggestion until it is edited (Q-UI-342), and not while it has the focus
    // (Q-UI-702).
    effect(() => {
      const d = this.keyDefaults();
      if (d === undefined) return;
      untracked(() => {
        if (this.keyEdited()) return;
        const key = d?.suggestedKey ?? '';
        this.form.update((f) => ({ ...f, key }));
        this.pristine.update((f) => ({ ...f, key }));
      });
    });
    // The upstream of a remote starts at the format's default preset (R-UI-082).
    effect(() => {
      const f = this.descriptor();
      if (!f) return;
      untracked(() => {
        if (this.form().upstream.url !== '' || draft) return;
        const upstream = initialUpstream(f);
        this.form.update((current) => ({ ...current, upstream }));
        this.pristine.update((current) => ({ ...current, upstream }));
      });
    });
    // The field of what is served of the remote members holds what the chosen members have until it is edited (Q-UI-128540).
    effect(() => {
      const read = valueOf(this.scopeRead);
      const chosen = this.remoteMemberChosen();
      const setting = this.scopeSetting();
      if (setting === null || this.scopeLoading() || (chosen && read === undefined)) return;
      untracked(() => {
        if (!this.scopeEdited()) this.writeScope(setting, chosen ? (read?.names ?? []) : []);
      });
    });
    // The key's availability, asked 400 ms after the last keystroke within the chosen project (R-UI-086). Only a key the person
    // typed is asked: an untouched key is the server's free suggestion. Compared with the suggestion, the previous class's key was
    // asked while the next class's suggestion loaded, and answered 404 in the browser (oci, Local to Virtual, 2026-11-19).
    effect(() => {
      const key = this.form().key;
      const project = this.chosenProject();
      const suggested = this.keyDefaults()?.suggestedKey ?? null;
      const check = this.keyValid() && !this.keyRefusal() && project !== '' && this.keyEdited() && key !== suggested;
      untracked(() => this.scheduleKeyCheck(key, project, check));
    });
  }

  hasUnsavedChanges(): boolean {
    if (this.created) return false;
    return (
      this.keyEdited() ||
      JSON.stringify(this.form()) !== JSON.stringify(this.pristine()) ||
      this.artifactsChoice() !== null ||
      this.members().length > 0
    );
  }

  protected classText = classLabel;
  protected classHelpText = classHelp;
  /** The warning at a class where the class decides whom the clients trust (Debian's remote and virtual, R-DEB-029); null elsewhere. */
  protected classHint(cls: string): string | null {
    return classTrustHint(this.format(), cls);
  }

  protected supports(cls: RepositoryClass): boolean {
    return this.descriptor()?.classes.includes(cls) ?? false;
  }

  /** The sentence at a class the format does not implement (Q-UI-113). */
  protected unsupportedReason(cls: RepositoryClass): string {
    return $localize`:@@repo.class.unsupported:The format ${this.formatLabel()}:format: does not implement the class ${classLabel(cls)}:class:.`;
  }

  /**
   * Another class keeps the project, an edited key, the description and the visibility, and starts its own group and the Advanced
   * settings from the defaults of that class (R-UI-080, Q-UI-341).
   */
  protected chooseClass(cls: RepositoryClass): void {
    if (this.cls() === cls || !this.supports(cls)) return;
    this.cls.set(cls);
    const f = this.form();
    const next: RepositoryForm = {
      ...EMPTY_FORM,
      key: f.key,
      description: f.description,
      upstream: cls === 'remote' ? initialUpstream(this.descriptor()) : EMPTY_FORM.upstream,
    };
    this.form.set(next);
    this.pristine.set({ ...next, description: '', key: this.keyEdited() ? '' : next.key });
    this.members.set([]);
    this.deployTarget.set(null);
    this.targetChosen.set(false);
    this.scopeEdited.set(false);
    this.failure.set(null);
  }

  protected setKey(key: string): void {
    this.keyEdited.set(true);
    this.form.update((f) => ({ ...f, key }));
  }

  protected setDescription(description: string): void {
    this.form.update((f) => ({ ...f, description }));
  }

  protected setFormatMember(formatMember: Record<string, unknown>): void {
    const before = this.scopeValue();
    this.form.update((f) => ({ ...f, formatMember }));
    if (JSON.stringify(this.scopeValue()) !== JSON.stringify(before)) this.scopeEdited.set(true);
  }

  /** The field takes the names the members have, by the button under it. */
  protected addScope(names: readonly string[]): void {
    const setting = this.scopeSetting();
    if (setting !== null) this.writeScope(setting, names);
  }

  private writeScope(setting: string, names: readonly string[]): void {
    this.form.update((f) => {
      const formatMember = { ...f.formatMember };
      if (names.length > 0) formatMember[setting] = [...names];
      else delete formatMember[setting];
      return { ...f, formatMember };
    });
  }

  protected setArtifacts(level: VisibilityLevel): void {
    this.artifactsChoice.set(level);
  }

  /**
   * The first local member becomes the deployment target until the user chooses one (Q-UI-347); a virtual repository of every format
   * starts read-only, since its first local member may be of a format that takes no file as such (R-GENERIC-031).
   */
  protected presetTarget(): void {
    if (this.targetChosen() || this.everyFormat()) return;
    this.deployTarget.set(this.members().find((k) => this.poolClasses().get(k) === 'local') ?? null);
  }

  protected setTarget(value: string): void {
    this.targetChosen.set(true);
    this.deployTarget.set(value === '' ? null : value);
  }

  protected onMemberRemoved(key: string): void {
    if (this.deployTarget() === key) {
      this.deployTarget.set(null);
      this.presetTarget();
    }
  }

  /** A link of the summary names a field inside Advanced settings: it opens first (R-UI-083). */
  protected reveal(targetId: string): void {
    if (this.inAdvanced(targetId)) this.advancedOpen.set(true);
  }

  protected async create(event: Event): Promise<void> {
    event.preventDefault();
    if (this.creating()) return;
    this.submitted.set(true);
    this.failure.set(null);
    if (this.ownProblems().length > 0) {
      this.summaryView()?.focusSummary();
      return;
    }
    const doc = this.body();
    if (!doc) return;
    this.creating.set(true);
    try {
      // A remote of an upstream whose provider attaches terms asks for them first (R-REPO-062), a virtual repository whose local
      // members answer before what its remote members serve asks for the names (R-REPO-048, Q-REPO-502); a confirmed create is a
      // request of its own, with a key of its own, since the refusal is stored under the first key.
      const created = await this.terms.run((accepted) =>
        this.shadowing.run((confirm) =>
          this.api.create(this.chosenProject(), doc, confirm || accepted ? newIdempotencyKey() : this.idempotencyKey, confirm, accepted),
        ),
      );
      if (!created) return;
      this.created = true;
      this.marks.clear();
      this.notifier.status($localize`:@@repo.wizard.created:Repository ${created.value.key}:key: created.`);
      await this.router.navigate(['/projects', this.chosenProject(), 'repositories', created.value.key]);
    } catch (e) {
      const error = asApiError(e);
      this.failure.set(error);
      if ([...error.fieldErrors.keys()].some((p) => this.pointerInAdvanced(p))) this.advancedOpen.set(true);
    } finally {
      this.creating.set(false);
    }
  }

  private pointerInAdvanced(pointer: string): boolean {
    if (this.memberSettings().some((m) => pointer.startsWith(`${this.memberPointer()}/${m}`))) return false;
    const own = [...ADVANCED_POINTERS, this.memberPointer()];
    return own.some((p) => pointer === p || pointer.startsWith(`${p}/`));
  }

  private inAdvanced(targetId: string): boolean {
    return !!document.getElementById(targetId)?.closest('.advanced-settings');
  }

  protected pointerLabel(pointer: string): string {
    const delivery = deliveryPointerLabel(pointer);
    if (delivery) return delivery;
    const upstream = this.cls() === 'remote' ? upstreamPointerLabel(pointer) : null;
    if (upstream) return upstream;
    const mirror = mirrorPointerLabel(pointer);
    if (mirror) return mirror;
    switch (pointer.split('/')[1] ?? pointer) {
      case 'key':
        return $localize`:@@repo.field.key:Key`;
      case 'description':
        return $localize`:@@repo.field.description-optional:Description (optional)`;
      case 'adminNotes':
        return $localize`:@@repo.field.notes:Administrator notes`;
      case 'includePatterns':
        return $localize`:@@repo.field.include:Include patterns`;
      case 'excludePatterns':
        return $localize`:@@repo.field.exclude:Exclude patterns`;
      case 'hideExistence':
        return $localize`:@@repo.field.hide:Hide existence from callers without access`;
      case 'virtual':
        return $localize`:@@repo.create.members:Members`;
      default:
        return settingLabel(this.nodes(), pointer) ?? pointer;
    }
  }

  protected pointerTarget(pointer: string): string {
    if (this.cls() === 'remote') {
      const target = (this.deliveryGroup() ? deliveryTarget(pointer) : null) ?? upstreamTarget(pointer) ?? (this.mirrorGroup() ? mirrorTarget(pointer) : null);
      if (target) return target;
    }
    if (pointer === '/description') return 'f-description';
    if (pointer.startsWith('/virtual')) return 'f-deployTarget';
    return errorTarget(pointer, this.nodes(), this.memberPointer());
  }

  private scheduleKeyCheck(key: string, project: string, check: boolean): void {
    clearTimeout(this.keyTimer);
    if (!check) {
      this.keyCheck.set('idle');
      return;
    }
    this.keyCheck.set('checking');
    this.keyTimer = setTimeout(() => void this.checkKey(key, project), 400);
  }

  /** A `GET` of the key within the project that answers 404 means the key is free. */
  private async checkKey(key: string, project: string): Promise<void> {
    try {
      await this.api.get(repoRef(project, key));
      if (this.form().key === key && this.chosenProject() === project) this.keyCheck.set('taken');
    } catch (e) {
      if (this.form().key !== key || this.chosenProject() !== project) return;
      this.keyCheck.set(e instanceof ApiError && e.status === 404 ? 'free' : 'unknown');
    }
  }

  /** The form's values as the create's input names them (R-AGENT-011); the viewer drops the password (R-AGENT-005). */
  private agentValues(): Readonly<Record<string, unknown>> {
    return (this.body() as Readonly<Record<string, unknown>> | null) ?? { class: this.cls(), format: this.format() ?? '' };
  }

  /** The labels of the marked members among `members`, for the line under a group (R-AGENT-014). */
  protected markedLabels(...members: string[]): string {
    return members.filter((m) => this.marks.has(m)).map((m) => this.pointerLabel(`/${m.replace(/\./g, '/')}`)).join(', ');
  }

  /**
   * The assistant's fill (R-AGENT-011): the class first, since another class starts its own fields; then each member the form has a
   * field for, each marked; a member of Advanced settings opens it, so the user sees every value the assistant set (R-AGENT-014).
   * Nothing is submitted, and the focus stays where it is.
   */
  private agentFill(values: Readonly<Record<string, unknown>>): FillOutcome {
    const set: string[] = [];
    const refused: { member: string; reason: string }[] = [];
    const refuse = (member: string, reason: string): void => void refused.push({ member, reason });
    const done = (member: string, read: () => unknown): void => {
      this.marks.mark(member, read);
      set.push(member);
    };
    const format = this.descriptor()?.name ?? '';
    if (!format) return { set, refused: [{ member: '', reason: 'The form has not loaded its format yet.' }] };
    const cls = values['class'];
    if (cls !== undefined) {
      if (typeof cls === 'string' && CLASSES.includes(cls as RepositoryClass) && this.supports(cls as RepositoryClass)) {
        this.chooseClass(cls as RepositoryClass);
        done('class', () => this.cls());
      } else refuse('class', `The format ${format} has no class ${String(cls)}.`);
    }
    for (const [member, value] of Object.entries(values)) {
      if (member === 'class') continue;
      const problem = this.fillMember(member, value, format, done);
      if (problem) refuse(member, problem);
    }
    if (set.some((m) => ['adminNotes', 'includePatterns', 'excludePatterns', 'hideExistence', format].includes(m))) {
      this.advancedOpen.set(true);
    }
    return { set, refused };
  }

  /** Sets one member of a fill; the reason it was not set, or null. */
  private fillMember(member: string, value: unknown, format: string, done: (member: string, read: () => unknown) => void): string | null {
    const text = typeof value === 'string' ? value : null;
    const lineList = Array.isArray(value) && value.every((v) => typeof v === 'string') ? (value as string[]) : null;
    switch (member) {
      case 'format':
        return value === format ? null : `This is the form of the format ${format}: open the form of ${String(value)} instead.`;
      case 'key':
        if (text === null) return 'The key is a text.';
        this.setKey(text);
        done('key', () => this.form().key);
        return null;
      case 'description':
        if (text === null) return 'The description is a text.';
        this.setDescription(text);
        done('description', () => this.form().description);
        return null;
      case 'adminNotes':
        if (text === null) return 'The notes are a text.';
        this.form.update((f) => ({ ...f, adminNotes: text }));
        done('adminNotes', () => this.form().adminNotes);
        return null;
      case 'includePatterns':
      case 'excludePatterns':
        if (this.cls() === 'remote') return 'A remote repository has no include and exclude patterns.';
        if (lineList === null) return 'The patterns are a list of texts.';
        this.form.update((f) => ({ ...f, [member]: lineList.join('\n') }));
        done(member, () => this.form()[member]);
        return null;
      case 'hideExistence':
        if (text !== 'true' && text !== 'false' && text !== 'inherit') return 'hideExistence is true, false or inherit.';
        this.form.update((f) => ({ ...f, hideExistence: text }));
        done('hideExistence', () => this.form().hideExistence);
        return null;
      case 'visibility':
        return this.fillVisibility(value, done);
      case 'remote':
        return this.fillRemote(value, done);
      case 'virtual':
        return this.fillVirtual(value, done);
      default:
        if (member !== format) return 'The form has no field for this member: the user sets it after the repository is created.';
        if (typeof value !== 'object' || value === null || Array.isArray(value)) return `The settings of ${format} are an object.`;
        this.setFormatMember({ ...this.form().formatMember, ...(value as Record<string, unknown>) });
        done(format, () => this.form().formatMember);
        return null;
    }
  }

  private fillVisibility(value: unknown, done: (member: string, read: () => unknown) => void): string | null {
    const level = (value as { artifacts?: unknown } | null)?.artifacts;
    if (!VISIBILITY_LEVELS.includes(level as VisibilityLevel)) return 'visibility.artifacts is private, internal or public.';
    this.setArtifacts(level as VisibilityLevel);
    done('visibility', () => this.artifacts());
    return null;
  }

  private fillRemote(value: unknown, done: (member: string, read: () => unknown) => void): string | null {
    if (this.cls() !== 'remote') return 'Only a remote repository has an upstream: fill the class remote first.';
    if (typeof value !== 'object' || value === null) return 'remote is an object.';
    const unknown: string[] = [];
    for (const [name, v] of Object.entries(value)) {
      if (name === 'url' && typeof v === 'string') {
        this.form.update((f) => ({ ...f, upstream: { ...f.upstream, url: v } }));
        done('remote.url', () => this.form().upstream.url);
      } else if (name === 'username' && typeof v === 'string') {
        this.form.update((f) => ({ ...f, upstream: { ...f.upstream, username: v, authMode: f.upstream.authMode === 'none' ? 'basic' : f.upstream.authMode } }));
        done('remote.username', () => this.form().upstream.username);
      } else unknown.push(name);
    }
    return unknown.length > 0 ? `Of the upstream, the assistant fills the URL and the username; the user sets ${unknown.join(', ')}.` : null;
  }

  private fillVirtual(value: unknown, done: (member: string, read: () => unknown) => void): string | null {
    if (this.cls() !== 'virtual') return 'Only a virtual repository has members: fill the class virtual first.';
    const v = (typeof value === 'object' && value !== null ? value : {}) as { members?: unknown; deployTarget?: unknown };
    if (v.members !== undefined) {
      if (!Array.isArray(v.members) || !v.members.every((m) => typeof m === 'string')) return 'virtual.members is a list of keys.';
      this.members.set([...(v.members as string[])]);
      this.presetTarget();
      done('virtual.members', () => this.members());
    }
    if (v.deployTarget !== undefined) {
      if (v.deployTarget !== null && typeof v.deployTarget !== 'string') return 'virtual.deployTarget is a key or null.';
      this.setTarget(v.deployTarget ?? '');
      done('virtual.deployTarget', () => this.deployTarget());
    }
    return null;
  }

  private keepDraft(): void {
    const draft: CreateDraft = {
      format: this.format() ?? '',
      cls: this.cls(),
      // The password is a secret: it never goes to storage (R-UI-043).
      form: { ...this.form(), upstream: { ...this.form().upstream, password: '' } },
      keyEdited: this.keyEdited(),
      artifacts: this.artifactsChoice(),
      members: this.members(),
      deployTarget: this.deployTarget(),
      targetChosen: this.targetChosen(),
      scopeEdited: this.scopeEdited(),
    };
    this.drafts.keep(draft);
  }

  private restore(draft: CreateDraft): void {
    this.restoredClass = draft.cls;
    this.form.set({ ...EMPTY_FORM, ...draft.form });
    this.keyEdited.set(draft.keyEdited);
    this.artifactsChoice.set(draft.artifacts);
    this.members.set(draft.members);
    this.deployTarget.set(draft.deployTarget);
    this.targetChosen.set(draft.targetChosen);
    this.scopeEdited.set(draft.scopeEdited);
  }
}

/** What a missing upstream URL asks for, the words of the upstream section's own error (R-UI-082, R-UI-086). */
function missingUrlText(): string {
  return $localize`:@@upstream.url.required:Enter the address of the registry, such as https://registry.example.com/.`;
}
