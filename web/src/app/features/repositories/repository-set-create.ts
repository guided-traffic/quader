import { Component, computed, effect, inject, input, resource, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { ApiError, FieldProblem } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import {
  FormatDescriptor,
  RepositoriesApi,
  RepositoryDefaults,
  RepositoryQuickSetup,
} from '../../api/repositories-api';
import { VisibilityApi, VisibilityChoices } from '../../api/visibility-api';
import { Notifier } from '../../core/notifier';
import { ServerAddress } from '../../core/server-address';
import { AgentMark } from '../../shared/agent-fill';
import { FillField, agentFill } from '../../shared/agent-fill-map';
import { DocumentBlock } from '../../shared/document-block';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { JsonObject } from '../../shared/merge-patch';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import {
  VisibilityLevel,
  VISIBILITY_LEVELS,
  VisibilityLevelControl,
  aboveProjectReasons,
  firstReasons,
  installationReasons,
  restrictedNotes,
} from '../../shared/ui/visibility-level';
import { FormatSettings } from './format-settings';
import { MemberScopeOffer } from './member-scope';
import { scopeNames, scopeSettingOf } from './remote-scope';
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
  refusedKeyText,
} from './repository-model';
import { SET_PARTS, SetPart, errorsOfPart, formsSet, keyFieldId, keyLabel, newSetHeading, partOf } from './repository-set-model';
import { SettingSchema, errorTarget, settingLabel, settingNodes, withPresetDefaults } from './settings-schema';
import { effectiveUrl, initialUpstream, presetDefaultsOf, upstreamDefaultsOf } from './upstream-model';
import { UPSTREAM_SECTION_ID, UpstreamSettings, upstreamPointerLabel, upstreamTarget } from './upstream-settings';

type Keys = Readonly<Record<SetPart, string>>;

/**
 * The form of a repository set (R-UI-023, R-REPO-015, Q-UI-2095): one page titled after the format, "New npm repository set". The
 * plain path is the upstream of the remote repository (the format's well-known registries as one click, the default one chosen, and
 * **Test connection** where it is entered, the remote form's own section), for Debian and RPM what the virtual repository serves of it
 * (Q-UI-128540), and the visibility; the three keys stand in the closed
 * **Advanced settings**, each with the key a create of its class is offered as its value (R-REPO-063). **Create repository set**
 * sends one quick setup with the `Idempotency-Key` generated when the form opened (R-UI-042) and opens the virtual repository's
 * client setup, the address the clients use (Q-UI-2096). A refused part is shown at its field; nothing was created.
 */
@Component({
  selector: 'quader-repository-set-create',
  imports: [
    AgentMark,
    Busy,
    Disclosure,
    DocumentBlock,
    ErrorNotice,
    ErrorSummary,
    FormatSettings,
    Loading,
    MemberScopeOffer,
    PageHeader,
    RepositoryFormatChooser,
    RouterLink,
    UpstreamSettings,
    VisibilityLevelControl,
  ],
  templateUrl: './repository-set-create.html',
  styleUrl: './repository-set-create.scss',
})
export class RepositorySetCreate implements HasUnsavedChanges {
  private readonly api = inject(RepositoriesApi);
  private readonly projectsApi = inject(ProjectsApi);
  private readonly visibilityApi = inject(VisibilityApi);
  private readonly router = inject(Router);
  private readonly notifier = inject(Notifier);
  private readonly serverAddress = inject(ServerAddress);

  /** Route parameter `:project`: the project the set is created in (Q-UI-1040). */
  readonly project = input<string | undefined>();
  /** Route parameter `:format`. */
  readonly format = input<string | undefined>();

  private readonly summaryView = viewChild(ErrorSummary);
  /** Generated when the form opens and kept until it closes (R-UI-042). */
  private readonly idempotencyKey = newIdempotencyKey();

  protected readonly formats = resource({ loader: () => this.api.formats() });
  private readonly baseUrl = resource({ loader: () => this.serverAddress.baseUrl() });
  protected readonly descriptor = computed<FormatDescriptor | null>(
    () => (valueOf(this.formats) ?? []).find((f) => f.name === this.format()) ?? null,
  );
  /** The format of the address when the installation does not have it: the chooser is shown with its notice. */
  protected readonly unknownFormat = computed(() =>
    valueOf(this.formats) !== undefined && this.descriptor() === null ? (this.format() ?? '') : null,
  );
  /** A format of the installation that forms no set: one sentence and the way to one repository of it. */
  protected readonly noSet = computed(() => {
    const f = this.descriptor();
    return f && !formsSet(f) ? f : null;
  });
  protected readonly setFormat = computed(() => {
    const f = this.descriptor();
    return f && formsSet(f) ? f : null;
  });
  protected readonly formatLabel = computed(() => this.descriptor()?.displayName ?? this.format() ?? '');
  protected readonly heading = computed(() => {
    const f = this.setFormat();
    return f ? newSetHeading(f) : '';
  });
  protected readonly chosenProject = computed(() => this.project() ?? '');
  protected readonly projectLine = computed(() =>
    this.chosenProject() ? $localize`:@@repo.create.in-project:In the project ${this.chosenProject()}:project:.` : '',
  );
  protected readonly chooserLink = computed(() => ['/projects', this.chosenProject(), 'repositories', 'new']);
  protected readonly singleLink = computed(() => ['/projects', this.chosenProject(), 'repositories', 'new', this.format() ?? '']);
  protected readonly cancelLink = computed(() => ['/projects', this.chosenProject(), 'repositories']);

  // ---- The defaults of each part (R-REPO-063) ----

  private readonly defaultsOf = (cls: SetPart) =>
    resource({
      params: () => {
        const format = this.setFormat()?.name;
        const project = this.chosenProject();
        return format && project ? { project, format } : undefined;
      },
      // A caller the server refuses gets the form without the values: an empty key is the server's suggestion.
      loader: async ({ params }): Promise<RepositoryDefaults | null> => {
        try {
          return await this.api.defaults(params.project, params.format, cls);
        } catch {
          return null;
        }
      },
    });
  private readonly defaults = { local: this.defaultsOf('local'), remote: this.defaultsOf('remote'), virtual: this.defaultsOf('virtual') };
  /** The suggested keys, empty while not known. */
  private readonly suggested = computed<Keys>(() => ({
    local: valueOf(this.defaults.local)?.suggestedKey ?? '',
    remote: valueOf(this.defaults.remote)?.suggestedKey ?? '',
    virtual: valueOf(this.defaults.virtual)?.suggestedKey ?? '',
  }));
  /** The document of the remote's defaults, for the upstream section's periods. */
  protected readonly remoteDefaults = computed<Readonly<Record<string, unknown>> | null>(
    () => (valueOf(this.defaults.remote)?.repository as Readonly<Record<string, unknown>> | undefined) ?? null,
  );
  protected readonly ownPresets = computed(() => valueOf(this.defaults.remote)?.registryPresets ?? []);
  protected readonly defaultLevel = computed<VisibilityLevel | null>(
    () => valueOf(this.defaults.local)?.repository.visibility?.artifacts ?? null,
  );

  // ---- The form ----

  /** The remote repository's form: its upstream (the section of the remote form, R-UI-082). */
  protected readonly form = signal<RepositoryForm>(EMPTY_FORM);
  private readonly pristine = signal<RepositoryForm>(EMPTY_FORM);
  /** The keys as typed; a part not typed into follows its suggestion. */
  private readonly typedKeys = signal<Partial<Record<SetPart, string>>>({});
  protected readonly keys = computed<Keys>(() => ({ ...this.suggested(), ...this.typedKeys() }));
  protected readonly artifactsChoice = signal<VisibilityLevel | null>(null);
  protected readonly artifacts = computed(() => this.artifactsChoice() ?? this.defaultLevel());
  protected readonly advancedOpen = signal(false);
  protected readonly submitted = signal(false);
  protected readonly creating = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  private created = false;

  private readonly projectLevel = resource({
    params: () => this.chosenProject() || undefined,
    loader: async ({ params }): Promise<VisibilityLevel | null> => (await this.projectsApi.get(params)).value.visibility,
  });
  private readonly choices = resource({ loader: (): Promise<VisibilityChoices | null> => this.visibilityApi.choices() });
  protected readonly levelReasons = computed(() =>
    firstReasons(aboveProjectReasons(valueOf(this.projectLevel) ?? null), installationReasons(valueOf(this.choices) ?? null)),
  );
  protected readonly levelNotes = computed(() => restrictedNotes(valueOf(this.choices) ?? null));
  /** The formats' failure and its Retry, which reads the address and the levels again with them (R-UI-216). */
  protected readonly loadFailure = failureOf(this.formats, { also: [this.baseUrl, this.projectLevel, this.choices] });

  protected readonly parts = SET_PARTS;
  protected readonly keyId = keyFieldId;
  protected readonly keyText = keyLabel;
  protected readonly sectionId = UPSTREAM_SECTION_ID;

  /**
   * The remote's format member, as the remote form writes it. This form shows none of the format's settings: those a well-known upstream
   * carries are left to the server, which stores them with its URL (R-REPO-062).
   */
  private readonly remoteMember = computed<FormatMemberOf | null>(() => {
    const f = this.setFormat();
    if (!f) return null;
    const upstream = upstreamDefaultsOf(f, this.remoteDefaults(), this.ownPresets());
    const url = effectiveUrl(this.form().upstream, upstream);
    return { name: f.name, schema: withPresetDefaults(f.settingsSchema as never, presetDefaultsOf(upstream, url)), remote: 'sparse', mirror: false, upstream };
  });

  // ---- What the virtual repository serves of the remote one (Q-UI-128540) ----

  /** The virtual repository's format member as the form holds it: Debian's suites, RPM's paths; empty for any other format. */
  protected readonly virtualMember = signal<JsonObject>({});
  protected readonly scopeSettings = computed<readonly string[]>(() => {
    const setting = scopeSettingOf(this.setFormat()?.name);
    return setting === null ? [] : [setting];
  });
  protected readonly virtualNodes = computed(() => {
    const f = this.setFormat();
    return f && this.scopeSettings().length > 0
      ? settingNodes(f.settingsSchema as SettingSchema | null | undefined, 'virtual', f.name).filter((n) => this.scopeSettings().includes(n.path[0] ?? ''))
      : [];
  });
  protected readonly virtualPointer = computed(() => `/${this.setFormat()?.name ?? ''}`);
  protected readonly virtualErrors = computed(() => errorsOfPart(this.fieldErrors(), 'virtual'));
  protected readonly scopeValue = computed(() => scopeNames(this.setFormat()?.name, this.virtualMember()));

  // ---- Errors (R-UI-086) ----

  protected readonly fieldErrors = computed<ReadonlyMap<string, FieldProblem>>(() => this.failure()?.fieldErrors ?? new Map());
  /** The remote part's errors with their pointers inside the part (`/remote/url`), as the upstream section reads them. */
  protected readonly remoteErrors = computed(() => errorsOfPart(this.fieldErrors(), 'remote'));
  protected readonly visibilityError = computed(() => {
    for (const part of SET_PARTS) {
      const problem = errorsOfPart(this.fieldErrors(), part).get('/visibility/artifacts');
      if (problem) return fieldMessage(problem);
    }
    return null;
  });

  protected keyError(part: SetPart): string | null {
    const server = errorsOfPart(this.fieldErrors(), part).get('/key');
    if (server) return fieldMessage(server);
    const key = this.keys()[part];
    const f = this.setFormat();
    // A key the format refuses is shown as it is typed, with the format's reason (R-REPO-002, Q-API-612).
    if (f && keyRefused(f, key)) return refusedKeyText(f);
    return this.submitted() && key !== '' && !keyShapeValid(key) ? keyShapeText() : null;
  }

  /** The form's own errors, once **Create repository set** was pressed. */
  private readonly ownProblems = computed<readonly SummaryItem[]>(() => {
    const items: SummaryItem[] = [];
    const format = this.setFormat();
    for (const part of SET_PARTS) {
      const key = this.keys()[part];
      if (format && keyRefused(format, key)) items.push({ label: keyLabel(part), message: refusedKeyText(format), targetId: keyFieldId(part) });
      else if (key !== '' && !keyShapeValid(key)) items.push({ label: keyLabel(part), message: keyShapeText(), targetId: keyFieldId(part) });
    }
    const f = this.setFormat();
    if (f && f.upstreamPresets.length === 0 && this.form().upstream.url.trim() === '') {
      items.push({
        label: $localize`:@@upstream.url:Upstream URL`,
        message: $localize`:@@upstream.url.required:Enter the address of the registry, such as https://registry.example.com/.`,
        targetId: 'f-remote-url',
      });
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

  protected readonly body = computed<RepositoryQuickSetup | null>(() => {
    const f = this.setFormat();
    const m = this.remoteMember();
    if (!f || !m) return null;
    const level = this.artifactsChoice();
    const visibility = level !== null && level !== this.defaultLevel() ? { visibility: { artifacts: level, wiki: level } } : {};
    const keys = this.keys();
    const key = (part: SetPart) => (keys[part] !== '' ? { key: keys[part] } : {});
    // The remote part is the remote form's create without what the set decides: its class and format.
    const remote: Record<string, unknown> = { ...createBodyOf('remote', m, this.form(), visibility) };
    for (const decided of ['key', 'class', 'format']) delete remote[decided];
    return {
      format: f.name,
      local: { ...key('local'), ...visibility },
      remote: { ...key('remote'), ...remote },
      virtual: { ...key('virtual'), ...visibility, ...(this.scopeValue().length > 0 ? { [f.name]: this.virtualMember() } : {}) },
    };
  });
  protected readonly requestBody = computed(() => maskSecrets(this.body()));

  /**
   * The assistant's fill (R-AGENT-011): each part's key, which opens Advanced settings, the visibility of the three, and the remote's
   * upstream URL and username. A part is set whole or not at all; nothing is submitted.
   */
  protected readonly marks = agentFill(
    'quickSetupRepositories',
    {
      format: {
        read: () => this.setFormat()?.name ?? null,
        write: (v) => (v === this.setFormat()?.name ? null : `This is the set form of ${this.formatLabel()}: open the form of ${String(v)} instead.`),
      },
      local: this.partField('local'),
      remote: this.partField('remote'),
      virtual: this.partField('virtual'),
    },
    {
      values: () => this.body() ?? {},
      closed: () => (this.creating() ? 'The set is being created: wait for the answer.' : null),
    },
  );
  protected readonly curl = computed(() => {
    const project = this.chosenProject();
    const path = `/api/v1/projects/${project ? encodeURIComponent(project) : '<project>'}/repositories/quick-setup`;
    const url = apiAddress(valueOf(this.baseUrl), path);
    return (body: unknown) => (body ? curlOf('POST', url, body, ['Idempotency-Key: <a fresh UUID>']) : '');
  });
  protected readonly copyBody = $localize`:@@repo.review.api.copy-body:Copy the request body`;
  protected readonly copyRequest = $localize`:@@repo.detail.api.copy-request:Copy the request`;

  constructor() {
    // The upstream starts at the format's default well-known registry (R-UI-082).
    effect(() => {
      const f = this.setFormat();
      if (!f) return;
      untracked(() => {
        if (this.form().upstream.url !== '') return;
        const upstream = initialUpstream(f);
        this.form.update((current) => ({ ...current, upstream }));
        this.pristine.update((current) => ({ ...current, upstream }));
      });
    });
  }

  /** A part of the set as a fill names it: `key`, `visibility.artifacts`, and for the remote `url` and `username`. */
  private partField(part: SetPart): FillField {
    return {
      read: () => this.body()?.[part] ?? null,
      write: (v) => {
        if (typeof v !== 'object' || v === null || Array.isArray(v)) return 'an object';
        const given = v as Record<string, unknown>;
        const scope = part === 'virtual' && this.scopeSettings().length > 0 ? (this.setFormat()?.name ?? '') : null;
        const takes = part === 'remote' ? ['key', 'visibility', 'url', 'username'] : scope !== null ? ['key', 'visibility', scope] : ['key', 'visibility'];
        const other = Object.keys(given).filter((m) => !takes.includes(m));
        if (other.length > 0) {
          return `Of the ${part} repository the set form takes ${takes.join(', ')}; the user sets ${other.join(', ')} on the repository once it exists.`;
        }
        const key = given['key'];
        if (key !== undefined && typeof key !== 'string') return `The key of the ${part} repository is a text.`;
        const level = (given['visibility'] as { artifacts?: unknown } | undefined)?.artifacts;
        if (given['visibility'] !== undefined && !VISIBILITY_LEVELS.includes(level as VisibilityLevel)) {
          return 'visibility.artifacts is private, internal or public: the three repositories start at the one level.';
        }
        for (const m of ['url', 'username']) {
          if (given[m] !== undefined && typeof given[m] !== 'string') return `The upstream's ${m} is a text.`;
        }
        const member = scope === null ? undefined : given[scope];
        const names = scopeNames(scope, member);
        if (scope !== null && member !== undefined && (names.length === 0 || Object.keys(member as object).some((m) => !this.scopeSettings().includes(m)))) {
          return `Of ${scope} the set form takes ${this.scopeSettings().join(', ')}, a list of texts.`;
        }
        // Each field the part sets is marked where it stands, beside the part's own mark (R-AGENT-014).
        if (typeof key === 'string') {
          this.setKey(part, key);
          this.advancedOpen.set(true);
          this.marks.mark(`${part}.key`, () => this.keys()[part]);
        }
        if (level !== undefined) {
          this.setArtifacts(level as VisibilityLevel);
          this.marks.mark('visibility', () => this.artifacts());
        }
        if (scope !== null && names.length > 0) {
          this.virtualMember.set({ [this.scopeSettings()[0] ?? '']: [...names] });
          this.marks.mark('virtual.scope', () => this.scopeValue());
        }
        const url = given['url'];
        const username = given['username'];
        if (typeof url === 'string') {
          this.form.update((f) => ({ ...f, upstream: { ...f.upstream, url } }));
          this.marks.mark('remote.url', () => this.form().upstream.url);
        }
        if (typeof username === 'string') {
          this.form.update((f) => ({ ...f, upstream: { ...f.upstream, username, authMode: f.upstream.authMode === 'none' ? 'basic' : f.upstream.authMode } }));
          this.marks.mark('remote.username', () => this.form().upstream.username);
        }
        return null;
      },
    };
  }

  hasUnsavedChanges(): boolean {
    if (this.created) return false;
    return (
      Object.keys(this.typedKeys()).length > 0 ||
      this.artifactsChoice() !== null ||
      this.scopeValue().length > 0 ||
      JSON.stringify(this.form()) !== JSON.stringify(this.pristine())
    );
  }

  protected setKey(part: SetPart, key: string): void {
    this.typedKeys.update((k) => ({ ...k, [part]: key }));
  }

  protected setArtifacts(level: VisibilityLevel): void {
    this.artifactsChoice.set(level);
  }

  /** A link of the summary names a key field: Advanced settings opens first (R-UI-083). */
  protected reveal(targetId: string): void {
    if (SET_PARTS.some((p) => keyFieldId(p) === targetId)) this.advancedOpen.set(true);
  }

  protected async create(event: Event): Promise<void> {
    event.preventDefault();
    if (this.creating()) return;
    this.submitted.set(true);
    this.failure.set(null);
    if (this.ownProblems().length > 0) {
      if (this.ownProblems().some((p) => this.reveals(p.targetId))) this.advancedOpen.set(true);
      this.summaryView()?.focusSummary();
      return;
    }
    const body = this.body();
    if (!body) return;
    this.creating.set(true);
    try {
      const set = await this.api.quickSetup(this.chosenProject(), body, this.idempotencyKey);
      this.created = true;
      this.notifier.status(
        $localize`:@@repo.set.created:Repositories ${set.local.key}:local:, ${set.remote.key}:remote: and ${set.virtual.key}:virtual: created.`,
      );
      await this.router.navigate(['/projects', this.chosenProject(), 'repositories', set.virtual.key, 'setup']);
    } catch (e) {
      const error = asApiError(e);
      this.failure.set(error);
      if ([...error.fieldErrors.keys()].some((p) => this.reveals(this.pointerTarget(p)))) this.advancedOpen.set(true);
    } finally {
      this.creating.set(false);
    }
  }

  private reveals(targetId: string): boolean {
    return SET_PARTS.some((p) => keyFieldId(p) === targetId);
  }

  protected pointerLabel(pointer: string): string {
    const at = partOf(pointer);
    if (!at) return pointer === '/format' ? $localize`:@@repo.set.format:Format` : pointer;
    if (at.inner === '/key' || at.inner === '') return keyLabel(at.part);
    if (at.inner.startsWith('/visibility')) return $localize`:@@repo.create.visibility:Visibility`;
    if (at.part === 'virtual') return settingLabel(this.virtualNodes(), at.inner) ?? pointer;
    return (at.part === 'remote' ? upstreamPointerLabel(at.inner) : null) ?? pointer;
  }

  protected pointerTarget(pointer: string): string {
    const at = partOf(pointer);
    if (!at || at.inner === '/key' || at.inner === '') return at ? keyFieldId(at.part) : UPSTREAM_SECTION_ID;
    if (at.inner.startsWith('/visibility')) return 'f-set-visibility';
    if (at.part === 'virtual' && this.virtualNodes().length > 0) return errorTarget(at.inner, this.virtualNodes(), this.virtualPointer());
    return (at.part === 'remote' ? upstreamTarget(at.inner) : null) ?? UPSTREAM_SECTION_ID;
  }
}
