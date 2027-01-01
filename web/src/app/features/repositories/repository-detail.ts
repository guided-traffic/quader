import { NgTemplateOutlet } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import { TechnicalDetails } from '../../shared/technical-details';
import { LIVE_IDLE_MS, LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { DocumentBlock } from '../../shared/document-block';
import { Component, DestroyRef, Injector, afterNextRender, computed, effect, inject, input, resource, signal, untracked, viewChild } from '@angular/core';
import { AgentForms, AgentMark, AgentMarks, FillOutcome } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { toSignal } from '@angular/core/rxjs-interop';
import { newIdempotencyKey } from '../../api/client';
import { collectAll } from '../../api/pagination';
import { isFilesUrl } from '../../api/refs';
import { ApiError, FieldProblem } from '../../api/problem';
import { ProjectsApi } from '../../api/projects-api';
import {
  JobReference,
  RepositoriesApi,
  Repository,
  RepositoryConsumerView,
  RepositoryCredentialCheck,
  RepositorySummary,
  RepositoryVisibility,
  Versioned,
  isConsumerView,
  refOf,
  repoRef,
  repositoryUrl,
} from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { ServerAddress } from '../../core/server-address';
import { SessionStore } from '../../core/session-store';
import { isSystemRepository, isUpstreamProject, mayServeClients, repositoryDescription, wordedByProduct } from '../../core/upstream-project';
import { SelectField, SelectOption } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { PicturesApi } from '../../api/pictures-api';
import { FormatIconView } from '../../shared/format-icon';
import { PictureCard } from '../../shared/picture/picture-card';
import { PictureSubject } from '../../shared/picture/picture-subject';
import { OwnPicture } from '../../shared/ui/own-picture';
import { ManagedByNote } from '../../shared/ui/managed-by-note';
import { managedConfirmLine, visibilityLowered } from '../../shared/managed-by';
import { repositoryConflictFields } from './conflict-fields';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { NoAccess, isNoAccess } from '../../shared/no-access';
import { ownExplainLink } from '../permissions/explain-entry';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { JobProgress } from '../../shared/job-progress';
import { JsonObject } from '../../shared/merge-patch';
import { asApiError, failureOf, readAgainWhileFailed, valueOf } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { GrowArea } from '../../shared/ui/grow-area';
import { Disclosure } from '../../shared/ui/disclosure';
import { PageHeader } from '../../shared/ui/page-header';
import { VisibilityIcon, VisibilityLevel } from '../../shared/ui/visibility-level';
import { AnsibleImportTasks } from './ansible-import-tasks';
import { AnsibleTombstones } from './ansible-tombstones';
import { RepositoryIndexState } from './repository-index-state';
import { RepositoryUpstreamIndex, upstreamWords } from './repository-upstream-index';
import { RepositoryIndexRebuild } from './repository-index-rebuild';
import { IndexStateApi } from '../../api/index-state-api';
import { PackageReindexPanel, ReindexFormat } from './package-reindex';
import { reindexRead } from './reindex-read';
import { RemoteCacheInvalidation, RemoteCacheSection } from './remote-cache';
import { NEXT_KEY_DRAFT } from './public-keys';
import { RepositorySigningKeys } from './repository-signing-keys';
import { UpstreamKeys } from './upstream-keys';
import { FormatSettings, formatPartNodes } from './format-settings';
import { MirrorSettings, mirrorPointerLabel, mirrorTarget } from './mirror-settings';
import { MirrorStatusPanel } from './mirror-status';
import { FrequentPlaces } from '../../core/frequent-places';
import { classLabel, shownClass } from './repository-class';
import { RepositoryFields } from './repository-fields';
import {
  FormatMemberOf,
  RepositoryForm,
  apiAddress,
  curlOf,
  formOf,
  maskSecrets,
  mirrorDefaultsOf,
} from './repository-model';
import { RepositoryVisibilityBlock, VisibilityChange } from './repository-visibility';
import { DistributionMark, distributingBastions } from '../../shared/ui/distribution-mark';
import { SETTINGS_SECTIONS, SettingsSection, rebaseForm, sectionMembers, sectionPatch, withSection } from './settings-sections';
import { SettingSchema, controlIdOf, errorTarget, lockedSettings, settingLabel, settingNodes, withHostDefaults, withPresetDefaults } from './settings-schema';

/** The member of a remote Debian or RPM repository's settings that holds its upstream keys as one armored block. */
const UPSTREAM_KEYS = 'upstreamKeys';
/** The read-only list the server derives from them (Q-UI-2064). */
const UPSTREAM_KEY_LIST = 'upstreamKeyList';
/** The settings beside the keys that need them. */
const NEED_KEYS = ['acceptExpiredKeys', 'acceptExpiredReleases'] as const;
import { presetDefaultsOf, upstreamDefaultsOf, withoutPackageNames } from './upstream-model';
import { RemovedRow, UpstreamSettings, upstreamPointerLabel, upstreamTarget } from './upstream-settings';
import { MemberChange, VirtualMembers } from './virtual-members';
import { MemberScopeOffer } from './member-scope';
import { FORMAT_FRAGMENT, RemoteScope, scopeEmptyText, scopeNames, scopeSettingOf, scopeWayText } from './remote-scope';
import { ShadowingConfirm } from './shadowing-dialog';
import { TermsConfirm } from './terms-dialog';
import { FileLinkReach } from '../file-links/file-link-reach';
import { RepositoryLinks } from '../file-links/repository-links';
import { RepositoryServiceAccounts } from '../service-accounts/repository-service-accounts';
import { RepositoryLimitsSection } from '../limits/repository-limits-section';
import { UpstreamApi, UpstreamRepository } from '../../api/upstream-api';
import { MemberState, stateBadge, systemLevelSentence } from '../upstream/upstream-words';
import { repositoryWarningText, standingWarnings, writeWarnings } from './repository-warnings';
import { MalwareSwitchStore } from '../../core/malware-switch';
import { RepositoryMalwareSection } from './repository-malware';
import { RepositoryVulnerabilitiesSection, VulnerabilitySettings, vulnerabilitySettingsOf } from './repository-vulnerabilities';
import { RepositorySignaturesSection, SignatureSettingsChange } from './repository-signatures';
import { RepositoryNamesSection } from './repository-names';
// >>> download-links
import { RepositoryDownloadLinksSection } from './repository-download-links';
// <<< download-links
import { RepositoryStorageQuotaSection } from './repository-storage-quota';
// >>> T-24 delivery
import { DeliverySave, RepositoryDeliverySection } from './repository-delivery';
import { RepositorySyncsSection, SyncSettings } from './repository-syncs';
import { DeliveryRulesApi } from '../../api/delivery-rules-api';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { RepositoryPropertySets } from '../property-sets/repository-property-sets';
import { formatSettingsHeading } from '../../core/format-names';
// <<< T-24 delivery

/** The closed sections whose content loads when it is first opened (a list read from the server). */
type LazySection = 'signing-keys' | 'index-state' | 'ansible-imports' | 'ansible-tombstones' | 'service-accounts';

/**
 * The members of a format's settings that act only on what a remote downloads ahead (Q-REPO-596): Hugging Face's files of a commit and
 * the platforms of an OCI image, which a mirror's passes also read and which a remote that keeps no copy cannot run.
 */
const AHEAD_ONLY: ReadonlySet<string> = new Set(['/huggingface/downloadFiles', '/oci/platforms']);

/**
 * The settings page of a repository (R-UI-087, Q-UI-351, Q-UI-352): one column of sections, as the style guide's settings pages.
 * The key and the description at the top, the visibility, the upstream of a remote and the members of a virtual repository open
 * below, and every detail a closed section: the mirror, the format's settings, the access details, the administrator notes, the
 * format's operations, the facts and the API. Each section that edits the document saves only its members, a merge
 * patch with the loaded `ETag` (`sectionPatch`); a 412 opens the conflict dialog for that section, and every other section keeps its
 * unsaved edits (`rebaseForm`). **Advanced** disables or enables, moves and deletes. A caller without `repositories:read-config`
 * sees the reduced consumer view.
 */
/** The section of the page's draft that saves a member of the operation (R-AGENT-011); the format's member is the section of its settings. */
const SECTION_OF: Readonly<Record<string, SettingsSection>> = {
  description: 'general',
  adminNotes: 'notes',
  includePatterns: 'access',
  excludePatterns: 'access',
  hideExistence: 'access',
};

/** The members another section of the page sets, by its name: the person sets them there. */
const OTHER_SECTION: Readonly<Record<string, string>> = {
  visibility: 'The section Visibility of the page sets the level; the user sets it there.',
  malware: 'The section Malware scan of the page sets it; the user sets it there.',
  vulnerabilities: 'The section Vulnerabilities of the page sets it; the user sets it there.',
  virtual: 'The members of a virtual repository are chosen in its section Members; the user changes them there.',
  disabled: 'Disabling a repository is an act of the section Advanced; the user does it there.',
  key: 'The key of a repository is fixed.',
  format: 'The format of a repository is fixed.',
  class: 'The class of a repository is fixed.',
};

@Component({
  selector: 'quader-repository-detail',
  imports: [AgentMark, Busy, Loading, RepositoryLinks,
    GrowArea,
    AnsibleImportTasks,
    ManagedByNote,
    DocumentBlock,
    AnsibleTombstones,
    TimePipe,
    TechnicalDetails,
    RepositoryIndexState,
    RepositoryUpstreamIndex,
    RepositoryIndexRebuild,
    PackageReindexPanel,
    RepositorySigningKeys,
    UpstreamKeys,
    Disclosure,
    ErrorNotice,
    NoAccess,
    ErrorSummary,
    FormatSettings,
    JobProgress,
    MemberScopeOffer,
    MirrorSettings,
    MirrorStatusPanel,
    NgTemplateOutlet,
    FormatIconView,
    OwnPicture,
    PageHeader,
    PictureCard,
    RepositoryFields,
    RepositoryServiceAccounts,
    RepositoryDownloadLinksSection,
    RepositoryStorageQuotaSection,
    RepositoryDeliverySection,
    RepositorySyncsSection,
    RepositoryLimitsSection,
    RepositoryPropertySets,
    RepositoryMalwareSection,
    RepositoryVulnerabilitiesSection,
    RepositoryNamesSection,
    RemoteCacheSection,
    RemoteCacheInvalidation,
    RepositorySignaturesSection,
    RepositoryVisibilityBlock,
    DistributionMark,
    RouterLink,
    SelectField,
    UpstreamSettings,
    VirtualMembers,
    VisibilityIcon,
  ],
  providers: [RemoteScope],
  templateUrl: './repository-detail.html',
  styleUrl: './repository-detail.scss',
})
export class RepositoryDetail implements HasUnsavedChanges {
  private readonly api = inject(RepositoriesApi);
  private readonly indexApi = inject(IndexStateApi);
  private readonly deliveryRules = inject(DeliveryRulesApi);
  private readonly projectsApi = inject(ProjectsApi);
  private readonly router = inject(Router);
  private readonly fragment = toSignal(inject(ActivatedRoute).fragment, { initialValue: null });
  private readonly injector = inject(Injector);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly conflicts = inject(ConflictResolver);
  private readonly drafts = inject(DraftStore);
  private readonly frequent = inject(FrequentPlaces);
  private readonly serverAddress = inject(ServerAddress);

  /** The route parameters `:project` and `:key`, bound by the router: a repository is addressed inside its project. */
  readonly project = input.required<string>();
  readonly key = input.required<string>();
  /** The qualified name `<project>/<key>` every API call of the screen uses. */
  protected readonly ref = computed(() => repoRef(this.project(), this.key()));
  /** A refused read of the repository shows the no-access state (R-UI-003, Q-UI-1812), with the entry into the explainer (Q-UI-1813). */
  protected readonly noAccess = isNoAccess;
  protected readonly explainOwn = computed(() => ownExplainLink(this.session, { repository: this.ref(), action: 'read' }));

  protected readonly formats = resource({ loader: () => this.api.formats() });
  /** The formats once they are read, none before and after a failed read. */
  protected readonly formatList = computed(() => valueOf(this.formats) ?? []);
  private readonly baseUrl = resource({ loader: () => this.serverAddress.baseUrl() });
  protected readonly loaded = resource({
    params: () => this.ref(),
    loader: ({ params }) => this.api.get(params),
  });

  /** The settings as stored, in form shape; the baseline of the dirty checks and of every section's patch. */
  protected readonly baseline = signal<RepositoryForm | null>(null);
  protected readonly form = signal<RepositoryForm | null>(null);
  private etag = '';
  protected readonly stored = signal<Repository | null>(null);
  protected readonly consumer = signal<RepositoryConsumerView | null>(null);
  /** The artifacts level, shown as an icon before the key (Q-UI-230). */
  protected readonly artifactsLevel = computed<VisibilityLevel | null>(
    () => (this.stored() ?? this.consumer())?.visibility?.artifacts ?? null,
  );
  protected readonly deletion = signal<JobReference | null>(null);

  /** The capability, or the Owner role in the repository's project (R-AUTHZ-026). */
  protected readonly canWrite = computed(() => this.session.canWriteRepositories(this.stored()?.project));
  /** The caller may change it and it is not being deleted: the sections save, else they are read-only (R-UI-087). */
  protected readonly canChange = computed(() => this.canWrite() && this.stored()?.lifecycle !== 'deleting');
  private readonly pictures = inject(PicturesApi);
  protected readonly iconSubject = computed<PictureSubject>(() => ({ kind: 'repository', name: this.ref(), format: this.stored()?.format ?? '' }));
  protected readonly iconAccess = computed(() => this.pictures.repository(this.ref()));
  /** The new icon on the page; the loaded `ETag` stays good, because a picture is no new version of the document (Q-API-623). */
  protected iconChanged(avatarUrl: string | null): void {
    this.stored.update((r) => (r ? { ...r, avatarUrl } : r));
  }
  /** The section **Download limits** after Access details: for an Owner and the holders of `limits:read` (R-UI-180). */
  protected readonly limitsShown = computed(() => this.session.has('limits:read') || this.session.isOwnerOf(this.project()));
  protected readonly format = computed(
    () => this.formatList().find((f) => f.name === this.stored()?.format) ?? null,
  );
  /** The address the repository's clients use, on the host that serves them (Q-EP-65420); null where the server names none. */
  protected readonly clientsAddress = computed(() => (this.stored() ?? this.consumer())?.addresses?.find((a) => !isFilesUrl(a)) ?? null);
  protected readonly formatLabel = computed(() => this.format()?.displayName ?? this.stored()?.format ?? '');
  /**
   * The description as the screen shows it: a repository the product declares in the project upstream has the UI's words for it
   * (R-UI-272); its field is read-only there (R-REPO-069), so the words are never sent back.
   */
  protected readonly worded = computed(() => wordedByProduct(this.project(), this.key()));
  protected descriptionOf(stored: string | null | undefined): string {
    return repositoryDescription(this.project(), this.key(), stored);
  }
  /** The format of the reader's view by its name, as every other place shows a format (R-UI-006). */
  protected readonly consumerFormat = computed(() => {
    const key = this.consumer()?.format ?? '';
    return this.formatList().find((f) => f.name === key)?.displayName ?? key;
  });
  /** The repository's view of the vulnerability report (R-VULN-022): a scanned format, not a virtual repository. */
  protected readonly vulnerabilitiesShown = computed(() => {
    const repo = this.stored();
    return !!repo && repo.format !== 'generic' && repo.class !== 'virtual';
  });
  /** A repository's class as a fact: System for one of a system-only format (Q-UI-1203), else its class. */
  protected classText(r: { readonly class: string; readonly format: string }): string {
    return classLabel(shownClass(r, valueOf(this.formats)));
  }

  // ---- A repository of the built-in project `upstream` (R-UI-190, R-REPO-069) ----

  private readonly upstreamApi = inject(UpstreamApi);
  /**
   * A well-known repository: the product holds its identity, address and protocol members, an administrator its state, level,
   * address and account on its page in the admin area; this page edits only what narrows what it serves (Q-UI-835).
   */
  protected readonly managed = computed(() => isUpstreamProject(this.project()));
  /** The admin area's item of the repository, for its state and its kind; read by a caller who may read it (R-REPO-073). */
  private readonly wellKnownRead = resource({
    params: () => (this.managed() && this.session.has('repositories:read-config') ? this.key() : undefined),
    // A failure leaves the state unknown (null below) and is read again with the page's Retry (Q-UI-1196).
    loader: async ({ params }): Promise<UpstreamRepository | null> => (await this.upstreamApi.get(params)).value,
  });
  protected readonly wellKnown = computed(() => valueOf(this.wellKnownRead) ?? null);
  /** `scanner-trivy`, a system repository: everything is the product's (R-REPO-070). Known by its key, for every caller. */
  protected readonly systemRepository = computed(() => isSystemRepository(this.project(), this.key()));
  /**
   * The level of a system repository: Private, but for `clamav` the repository's own while ClamAV definition updates is on
   * (R-REPO-075, R-UI-190).
   */
  protected readonly systemLevelValue = computed<VisibilityLevel>(() => {
    const v = valueOf(this.loaded)?.value;
    const level = v && 'visibility' in v ? v.visibility?.artifacts : undefined;
    return this.clientsCapable() && level ? level : 'private';
  });
  /** `clamav`, whose level follows its switch, set on its page in the admin area (R-UI-188). */
  protected readonly clientsCapable = computed(() => this.systemRepository() && mayServeClients(this.key()));
  /** The statement of a system repository's level, naming the work that reads it (R-UI-190). */
  protected readonly systemLevel = computed(() => systemLevelSentence(this.key(), this.systemLevelValue()));
  /**
   * What an administrator narrows on a well-known repository: offline and the notes (R-REPO-069); nothing on a system one. A remote has no
   * patterns: its delivery rules narrow it (R-CUR-002).
   */
  protected readonly canNarrow = computed(() => this.canChange() && !this.systemRepository());
  /** The page of the repository in the admin area, where its state, level, address and account are set (R-UI-188). */
  protected readonly adminLink = computed(() => ['/admin/upstream', this.key()]);
  protected readonly adminLinked = computed(() => this.session.has('repositories:read-config'));
  /** The state's badge of a well-known repository that is not active: **Not switched on**, **Switched off**, **No longer offered**. */
  protected readonly wellKnownBadge = computed(() => {
    if (!this.managed()) return null;
    const state = this.wellKnown()?.state;
    if (state && state !== 'active') return stateBadge(state as MemberState);
    return this.stored()?.disabled ? stateBadge('off') : null;
  });
  /**
   * The state of a well-known repository that is off, for the words of **Delete cache** (Q-REPO-505): its state as the admin read says
   * it, `off` for a reader without that read; null outside the project `upstream`.
   */
  protected readonly registryState = computed<MemberState | null>(() => {
    if (!this.managed()) return null;
    const state = this.wellKnown()?.state;
    return state && state !== 'active' ? (state as MemberState) : 'off';
  });
  /** The account of a well-known repository in words, read-only here. */
  protected readonly accountText = computed(() => {
    const remote = this.stored()?.remote;
    switch (remote?.authMode) {
      case 'basic':
        return remote.username
          ? $localize`:@@wellknown.account.basic-of:Username and password of ${remote.username}:user:`
          : $localize`:@@upstream.auth.basic:Username and password`;
      case 'bearer':
        return $localize`:@@upstream.auth.bearer:Bearer token`;
      default:
        return $localize`:@@wellknown.account.none:No account`;
    }
  });
  protected readonly extraHostsText = computed(() =>
    (this.stored()?.remote?.extraHosts ?? []).map((h) => h.pattern).join(', '),
  );

  /**
   * A section saves for whom may change the repository; of a well-known repository only the sections that narrow it (offline in the
   * upstream's section, the notes), and nothing of a system repository (R-UI-190).
   */
  protected canSave(section: SettingsSection): boolean {
    if (!this.canChange()) return false;
    if (!this.managed()) return true;
    return this.canNarrow() && (section === 'upstream' || section === 'access' || section === 'notes');
  }

  protected setOffline(offline: boolean): void {
    this.form.update((f) => (f ? { ...f, upstream: { ...f.upstream, offline } } : f));
  }

  /** The upstream settings: a remote repository (R-UI-082). */
  protected readonly upstreamSection = computed(() => this.stored()?.class === 'remote');
  /** The hint of Access details: a remote repository has no patterns (R-CUR-002), only the hiding of existence. */
  protected readonly accessHint = computed(() =>
    this.upstreamSection()
      ? $localize`:@@repo.settings.access-hint-remote:What callers without access learn about the repository.`
      : $localize`:@@repo.settings.access-hint:Which paths the repository admits, and what callers without access learn about it.`,
  );
  /** The section Mirror: a remote repository of a format that can mirror (R-UI-021, Q-UI-104). */
  protected readonly mirrorSection = computed(
    () => this.stored()?.class === 'remote' && this.format()?.mirror === true && !isUpstreamProject(this.project()),
  );
  /** The status panel: a remote repository stored in mode `mirror` (Q-UI-119), while the section is open. */
  protected readonly mirrorStatusShown = computed(() => this.mirrorSection() && this.stored()?.remote?.mode === 'mirror');
  protected readonly mirrorRefresh = signal(0);
  protected readonly pausing = signal(false);
  /** An Owner without the capability keeps what is stored, pauses and turns the mirror off (Q-REPO-142). */
  protected readonly mirrorRestricted = computed(() => !this.session.has('repositories:write-config'));
  protected readonly lockedSettings = computed(() => lockedSettings(this.stored()?.format, this.mirrorRestricted()));
  /**
   * The server's defaults of `remote.mirror` (R-REPO-063), read for a remote with a mirror: the values of the fields that are not set
   * and what a save leaves unwritten. A caller the server refuses them to changes nothing and gets none.
   */
  private readonly mirrorDefaultsResource = resource({
    params: () => {
      const repo = this.stored();
      return this.mirrorSection() && repo ? { project: this.project(), format: repo.format } : undefined;
    },
    loader: async ({ params }) => {
      try {
        return mirrorDefaultsOf((await this.api.defaults(params.project, params.format, 'remote')).repository as Record<string, unknown>);
      } catch {
        return null;
      }
    },
  });
  protected readonly mirrorDefaults = computed(() => valueOf(this.mirrorDefaultsResource) ?? null);
  /** The catalog's entry of the repository's format; null until both are read. */
  private readonly formatEntry = computed(() => {
    const repo = this.stored() ?? this.consumer();
    return (valueOf(this.formats) ?? []).find((f) => f.name === repo?.format) ?? null;
  });
  /** The repository's class, in either view. */
  protected readonly repositoryClass = computed(() => (this.stored() ?? this.consumer())?.class ?? 'local');
  /**
   * A repository whose index state the page asks for: a local or virtual one of a format with `indexState` in the catalog (R-API-090), in
   * the settings or, for a holder of `manage`, the consumer view, and a remote one of a format whose remotes name what they hold of their
   * upstream (`upstreamWords`, Q-DEB-30090, Q-RPM-27610). Whether it has one is the read's answer (`indexRead`).
   */
  private readonly indexCandidate = computed(() => {
    const format = this.formatEntry();
    return format?.indexState && (this.repositoryClass() !== 'remote' || upstreamWords(format.name) !== null) ? format : null;
  });
  /**
   * Whether `GET …/index` answers (Q-REPO-682): a repository that keeps no index of its own, a virtual apk repository, answers
   * `422 not_applicable` and shows no index state. Any other failure shows the panel, whose notice says it and reads again.
   */
  private readonly indexRead = resource({
    params: () => (this.indexCandidate() !== null && (this.stored() !== null || this.manages()) ? this.ref() : undefined),
    loader: async ({ params }) => {
      try {
        await this.indexApi.state(params);
        return true;
      } catch (e) {
        return asApiError(e).code !== 'not_applicable';
      }
    },
  });
  /** The index state is shown: its read answered. */
  protected readonly indexShown = computed(() => this.indexCandidate() !== null && valueOf(this.indexRead) === true);
  /**
   * The repository's newest reindex, read once for the page and shared by the rebuild of **Indexes** and npm's and NuGet's **Package
   * metadata** (Q-UI-2408): its answer says that the server rebuilds this repository's index, by its one rule (`reindexerOf`), so the page
   * offers the rebuild (Q-UI-2405, Q-UI-2407). Asked for whoever the page offers the acts of `manage`, only for a format with a reindex
   * (`reindex` in the catalog), and again after each save, which can change the answer (a RubyGems remote's delivery rules, R-GEMS-020). A
   * refusal (`422 not_applicable`, `403`) offers nothing. When a build it saw running ends, the index state is read again.
   */
  protected readonly reindex = reindexRead({
    ref: () => (this.formatEntry()?.reindex === true && this.canManage() ? this.ref() : undefined),
    open: () => (this.reindexFormat() !== null ? this.reindexOpen() : this.indexesOpen()),
    ended: () => this.indexTable()?.reload(),
  });
  protected readonly rebuildOffered = computed(() => this.reindex.offered());
  /** Whether the section **Indexes** is open. */
  protected readonly indexesOpen = signal(false);
  /** The section's hint says what it shows: the state, the rebuild, or both. */
  protected readonly indexHint = computed(() => {
    const upstream = this.repositoryClass() === 'remote' ? upstreamWords(this.formatEntry()?.name) : null;
    if (upstream && !this.rebuildOffered()) return upstream.hint;
    if (!this.rebuildOffered()) return $localize`:@@repo.settings.index-hint-state:The state of the repository's indexes.`;
    return this.indexShown()
      ? $localize`:@@repo.settings.index-hint-both:The state of the repository's indexes, and a rebuild.`
      : $localize`:@@repo.settings.index-hint-rebuild:A rebuild of the repository's indexes.`;
  });
  /**
   * The section **Indexes** (R-UI-291, Q-UI-2407): the format's index state where its read answers, and the rebuild where the server
   * accepts it, for every format but npm and NuGet, whose reindex is **Package metadata**; the format, whose words name the units, or
   * `null` for a repository with neither.
   */
  protected readonly indexFormat = computed(() => {
    const format = this.formatEntry();
    if (format === null || this.reindexFormat() !== null) return null;
    return this.indexShown() || this.rebuildOffered() ? format : null;
  });
  /** The table of the index state, read again when a build the page saw running ended. */
  private readonly indexTable = viewChild(RepositoryIndexState);
  /**
   * The signing keys: a local or virtual repository of a format that declares keys, and a remote one of a format that declares them for
   * its remotes too (R-UI-290, R-REPO-080, Q-HEX-4), in the settings or, for a holder of `manage`, the consumer view; the format, whose
   * protocol path names the key file, or `null` for a repository without keys.
   */
  protected readonly keysFormat = computed(() => {
    const repo = this.stored() ?? this.consumer();
    const format = (valueOf(this.formats) ?? []).find((f) => f.name === repo?.format);
    return format?.signingKeys && (repo?.class !== 'remote' || format.signingKeys.remotes) ? format : null;
  });
  /**
   * The import tasks: a local or virtual Ansible Galaxy repository (R-ANS-009, R-ANS-026), in the settings and, since the API lets every
   * reader list them, in the consumer view.
   */
  protected readonly ansibleImportsSection = computed(() => {
    const repo = this.stored() ?? this.consumer();
    return repo?.format === 'ansible' && repo.class !== 'remote';
  });
  /**
   * The package metadata and its reindex: the format of an npm or NuGet repository whose reindex `GET …/reindex` answered, a local one
   * (R-NPM-035, R-NUGET-025, Q-NUGET-182), in the settings for whoever may manage it or, for a holder of `manage`, the consumer view; null
   * for every other repository. The panel has these two formats' words of what their readers keep.
   */
  protected readonly reindexFormat = computed<ReindexFormat | null>(() => {
    const format = this.formatEntry()?.name;
    return (format === 'npm' || format === 'nuget') && this.rebuildOffered() ? format : null;
  });
  /** Whether the section **Package metadata** is open. */
  protected readonly reindexOpen = signal(false);
  /** The closed section's heading says that a reindex waits or runs (Q-NUGET-184); the open one shows it with its progress. */
  protected readonly reindexNote = computed(() =>
    this.reindex.running() && !this.reindexOpen() ? $localize`:@@repo.settings.reindex-running:Reading the packages again` : '',
  );
  /** The section's hint names what the format's reader reads. */
  protected readonly reindexHint = computed(() =>
    this.reindexFormat() === 'npm'
      ? $localize`:@@repo.settings.npm-reindex-hint:Read the stored tarballs again after a fix of the tarball reader.`
      : $localize`:@@repo.settings.nuget-reindex-hint:Read the stored packages again after a fix of the package reader.`,
  );
  /**
   * **Invalidate cache** of a remote or virtual repository while it serves (R-UI-011, Q-UI-2098), in the settings for whoever may manage
   * it or, for a holder of `manage`, the consumer view: a disabled repository offers no operation.
   */
  protected readonly cacheInvalidationSection = computed(() => {
    const repo = this.stored() ?? this.consumer();
    return (repo?.class === 'remote' || repo?.class === 'virtual') && !repo.disabled;
  });
  /** The tombstones: a local Ansible Galaxy repository (R-ANS-012, R-ANS-026), in the settings or the consumer view as the keys. */
  protected readonly ansibleTombstonesSection = computed(() => {
    const repo = this.stored() ?? this.consumer();
    return repo?.format === 'ansible' && repo.class === 'local';
  });
  /** A remote repository of a format that can mirror, outside the project `upstream`, in either view: its passes can be requested. */
  private readonly mirrorCapable = computed(() => {
    const repo = this.stored() ?? this.consumer();
    const format = (valueOf(this.formats) ?? []).find((f) => f.name === repo?.format);
    return repo?.class === 'remote' && format?.mirror === true && !isUpstreamProject(this.project());
  });
  /**
   * Whether the caller holds `manage` on the repository, which the server asks of a key change, an index rebuild (R-DEB-018,
   * deb-signing.md), a NuGet or npm reindex (R-NUGET-025, R-NPM-035), a tombstone's list and clearing (R-ANS-012) and a mirror pass on request
   * (R-REPO-056): a permission policy can grant it to someone who may not edit the repository's settings, or not even read them. Asked
   * only for a repository with such a panel.
   */
  private readonly manageRight = resource({
    params: () =>
      this.keysFormat() !== null ||
      this.indexCandidate() !== null ||
      this.formatEntry()?.reindex === true ||
      this.cacheInvalidationSection() ||
      this.ansibleTombstonesSection() ||
      this.mirrorCapable() ||
      this.namesSection()
        ? this.ref()
        : undefined,
    loader: async ({ params }) => (await this.session.check([{ repository: params, action: 'manage' }]))[0] || this.session.hasRole('admin'),
  });
  /**
   * The acts that need `manage` (the keys, a rebuild, a tombstone's clearing, a mirror pass) are offered to whoever may save the settings
   * or holds `manage`, while the repository is not being deleted. The server decides every call.
   */
  protected readonly canManage = computed(
    () => (this.canWrite() || valueOf(this.manageRight) === true) && this.stored()?.lifecycle !== 'deleting',
  );
  /** The permission check answered `manage` on the repository (or the caller is an administrator). */
  protected readonly manages = computed(() => valueOf(this.manageRight) === true);
  /**
   * The mirror's status as the consumer view's holder of `manage` reads it (`GET …/mirror`, which the API answers to `manage`): its
   * `mode` says whether the remote mirrors, which the reduced view of R-REPO-010 does not carry. Nothing the caller could not read before.
   */
  private readonly consumerMirror = resource({
    params: () => (this.consumer() !== null && this.mirrorCapable() && this.manages() ? this.ref() : undefined),
    loader: ({ params }) => this.api.mirrorStatus(params),
  });
  /**
   * What the remote stored of its upstream's signatures that no key checks (api-and-ui.md Q-UI-2379), for the notice under Upstream:
   * asked of a remote of a format that stores them, again after each save (the stored repository is the parameter); a failure shows no
   * notice. A fill stores a signature without the viewer's act, so the page reads it again while it is seen (R-UI-213).
   */
  private readonly upstreamSignatures = resource({
    params: () => {
      const repo = this.stored();
      return repo?.class === 'remote' && this.format()?.upstreamSignatures === true ? { ref: this.ref(), repo } : undefined;
    },
    loader: ({ params }) => this.api.upstreamSignatures(params.ref),
  });
  protected readonly uncheckedSignature = computed(() => valueOf(this.upstreamSignatures) ?? null);
  /** The consumer view shows the mirror's status while the remote mirrors, and while that read failed, so its notice can say why. */
  protected readonly consumerMirrorShown = computed(
    () => valueOf(this.consumerMirror)?.mode === 'mirror' || (this.consumerMirror.error() != null && this.consumer() !== null),
  );
  private readonly linkReach = inject(FileLinkReach);
  /**
   * Whether the closed section **Shared links** stands on the page (R-UI-278, Q-UI-104530): a local repository whose files can be shared
   * by link (no image's, not a system repository's or a disabled one's), a caller who may `deploy` there, and at least one link.
   */
  private readonly anyLink = resource({
    params: () => {
      const repo = this.stored() ?? this.consumer();
      const shares = repo?.class === 'local' && repo.format !== 'oci' && !repo.disabled && !this.systemRepository();
      return shares && this.stored()?.lifecycle !== 'deleting' ? this.ref() : undefined;
    },
    loader: ({ params }) => this.linkReach.anyLink(params),
  });
  protected readonly sharedLinksShown = computed(() => valueOf(this.anyLink) === true);
  /**
   * What the API lets a person do, the screen offers (R-UI-087): under the facts of the consumer view a holder of `manage` finds the
   * panels of its acts, by the same permission check, every reader the import tasks, and a disabled remote the place of Delete cache,
   * which shows itself to a holder of `delete`, and who may deploy the repository's links; a reader finds no panel of `manage`.
   */
  protected readonly consumerPanels = computed(
    () =>
      this.consumer() !== null &&
      (this.ansibleImportsSection() ||
        this.sharedLinksShown() ||
        (this.manages() &&
          (this.keysFormat() !== null ||
            this.indexFormat() !== null ||
            this.reindexFormat() !== null ||
            this.cacheInvalidationSection() ||
            this.ansibleTombstonesSection() ||
            this.consumerMirrorShown() ||
            this.namesSection())) ||
        this.consumerCache()),
  );
  /**
   * A disabled remote in the consumer view, a well-known registry that is off included: its **Delete cache** shows itself to a holder
   * of `delete` (Q-REPO-505), whom a policy can make of someone who may not read the settings. A system repository's cache is the
   * product's.
   */
  protected readonly consumerCache = computed(() => {
    const c = this.consumer();
    return c !== null && c.disabled && c.class === 'remote' && !this.systemRepository();
  });
  /**
   * **Delete cache** alone under **Advanced** in the settings: a disabled remote whose page has no **Advanced** of its own for the
   * caller, a reader of the configuration who may not change it or any reader of a well-known registry that is off (Q-REPO-505).
   */
  protected cacheAlone(repo: Repository): boolean {
    return repo.disabled === true && repo.class === 'remote' && repo.lifecycle !== 'deleting' && !this.systemRepository();
  }
  /**
   * The section **Names** (R-UI-087, Q-UI-1730): a local repository of a format with claims (`pinsAndClaims`, R-REPO-023), outside the
   * project `upstream`; in the settings for every reader of the configuration, in the reduced view for a holder of `manage`.
   */
  protected readonly namesSection = computed(() => {
    const repo = this.stored() ?? this.consumer();
    if (repo?.class !== 'local' || isUpstreamProject(this.project())) return false;
    return (valueOf(this.formats) ?? []).find((f) => f.name === repo.format)?.pinsAndClaims === true;
  });
  /** The claims are written by a holder of `manage` (R-REPO-023), while the repository is not being deleted. */
  protected readonly namesEditable = computed(() => this.manages() && this.stored()?.lifecycle !== 'deleting');
  /**
   * `local.packageOwnership`, which decides whether a reservation applies (R-AUTHZ-018): of the stored document, or of the reduced view
   * a Maintainer reads, which carries it for the section **Names** (Q-API-572).
   */
  protected readonly packageOwnership = computed<'enforce' | 'off' | null>(() => {
    return this.stored()?.local?.packageOwnership ?? this.consumer()?.packageOwnership ?? null;
  });
  private readonly names = viewChild(RepositoryNamesSection);
  /**
   * The repository's service accounts (R-UI-181, R-AUTH-046): for a holder of `identities:read` and an Owner of the project, on an
   * active repository.
   */
  protected readonly serviceAccountsSection = computed(() => {
    const repo = this.stored();
    return (
      repo !== null &&
      repo.lifecycle !== 'deleting' &&
      !isUpstreamProject(repo.project) &&
      (this.session.has('identities:read') || this.session.isOwnerOf(repo.project))
    );
  });
  /**
   * The setting `upstreamKeys` of a remote Debian or RPM repository, which its own block shows as its keys with **Replace the keys**
   * instead of the armored text (R-DEB-020, R-RPM-017, Q-UI-2064); null for any other repository.
   */
  protected readonly upstreamKeysNode = computed(() => {
    const repo = this.stored();
    if ((repo?.format !== 'deb' && repo?.format !== 'rpm') || repo.class !== 'remote') return null;
    return this.settingNodes().find((n) => n.path.length === 1 && n.path[0] === UPSTREAM_KEYS) ?? null;
  });
  /** The stored settings of the format that has the keys. */
  private readonly keysMember = computed(() => (this.stored()?.format === 'rpm' ? this.stored()?.rpm : this.stored()?.deb));
  /** The keys of the stored block, read back beside it (`upstreamKeyList`). */
  protected readonly upstreamKeys = computed(() => (this.upstreamKeysNode() ? (this.keysMember()?.upstreamKeyList ?? []) : []));
  /** The nodes of the format's form: every setting but the upstream keys, which their own block shows. */
  protected readonly formatFormNodes = computed(() => {
    const keys = this.upstreamKeysNode();
    const nodes = keys ? this.settingNodes().filter((n) => n !== keys) : this.settingNodes();
    if (this.storeArtifacts() !== false) return nodes;
    // A remote that keeps no copy downloads nothing ahead (Q-REPO-596): a member that only says what is downloaded ahead says that
    // instead, one true sentence for the state (Q-UI-2114).
    const ahead = $localize`:@@repo.no-copy.ahead:While this repository keeps no copy of downloaded artifacts, nothing is downloaded ahead.`;
    return nodes.map((n) => (AHEAD_ONLY.has(n.pointer) ? { ...n, description: ahead } : n));
  });
  /** The form has a field of the format's settings beside the upstream keys. */
  protected readonly formatFormFields = computed(() => formatPartNodes(this.formatFormNodes(), 'settings').length > 0);
  /** The block that replaces the upstream keys at the next save: what the form holds where it differs from the stored block, else empty. */
  protected readonly upstreamKeysReplacement = computed(() => {
    const now = this.form()?.formatMember[UPSTREAM_KEYS];
    return now !== this.baseline()?.formatMember[UPSTREAM_KEYS] && typeof now === 'string' ? now : '';
  });
  /** The server's refusal of the block, under its field. */
  protected readonly upstreamKeysError = computed(() => {
    const p = this.errorsOf('format').get(`${this.memberPointer()}/${UPSTREAM_KEYS}`);
    return p ? fieldMessage(p) : null;
  });
  /** The refusals the format's form shows: all but the upstream keys', which stands under their own field. */
  protected readonly formatFormErrors = computed<ReadonlyMap<string, FieldProblem>>(() => {
    const errors = this.errorsOf('format');
    return this.upstreamKeysNode() ? new Map([...errors].filter(([p]) => p !== `${this.memberPointer()}/${UPSTREAM_KEYS}`)) : errors;
  });
  /** A typed block replaces the stored one at the save; an emptied field keeps the stored block. */
  protected replaceUpstreamKeys(text: string): void {
    const stored = this.baseline()?.formatMember[UPSTREAM_KEYS];
    this.form.update((f) => {
      if (!f) return f;
      const formatMember = { ...f.formatMember };
      const value = text.trim() !== '' ? text : stored;
      if (value === undefined) delete formatMember[UPSTREAM_KEYS];
      else formatMember[UPSTREAM_KEYS] = value;
      return { ...f, formatMember };
    });
  }

  /** Remove the keys runs (Q-UI-2097). */
  protected readonly upstreamKeysRemoving = signal(false);
  /**
   * **Remove the keys** asks first, naming the keys and what the remote does without them, then patches `upstreamKeys: null` with the
   * loaded `ETag` at once (R-DEB-020, Q-UI-2097). The patch carries that member alone: the other unsaved edits stay, a typed replacement
   * goes. A refusal (a mirror or a virtual's member needs keys) stands in the section's summary; a 412 asks again with the stored state.
   */
  protected async removeUpstreamKeys(): Promise<void> {
    const keys = this.upstreamKeys();
    if (!this.stored() || this.upstreamKeysRemoving() || keys.length === 0) return;
    const unnamed = $localize`:@@archive-keys.no-user-id:Key without a user ID`;
    const answer = await this.confirm.ask({
      agentForm: 'updateRepository',
      title: $localize`:@@deb.upstream-keys.remove-title:Remove the upstream keys of ${this.ref()}:key:?`,
      lines: [
        this.stored()?.format === 'rpm'
          ? $localize`:@@rpm.upstream-keys.remove-text:The remote then stores what its upstream sends without checking its signature.`
          : $localize`:@@deb.upstream-keys.remove-text:The remote then stores what its upstream sends without checking its signature, and apt verifies it with the keys of each machine. A remote without keys cannot be a mirror or a member of a virtual repository.`,
      ],
      items: keys.map((k) => (k.userId.trim() === '' ? unnamed : k.userId)),
      confirmLabel: $localize`:@@deb.upstream-keys.remove-confirm:Remove the keys`,
    });
    if (answer === null) return;
    this.upstreamKeysRemoving.set(true);
    this.failure.set(null);
    try {
      await this.sendKeysRemoval(this.etag);
    } catch (e) {
      const error = asApiError(e);
      try {
        if (error.status !== 412) throw error;
        // The stored document changed meanwhile: the confirmed removal is written over it, or kept when the keys are gone already.
        const theirs = await this.api.get(this.ref());
        if (isConsumerView(theirs.value)) throw error;
        if (formOf(theirs.value).formatMember[UPSTREAM_KEYS] == null) this.takeStoredKeys(theirs.value, theirs.etag);
        else await this.sendKeysRemoval(theirs.etag);
      } catch (again) {
        this.failure.set({ section: 'format', error: asApiError(again) });
      }
    } finally {
      this.upstreamKeysRemoving.set(false);
    }
  }

  private async sendKeysRemoval(etag: string): Promise<void> {
    // Accepting expired keys or releases needs keys: the settings go with them.
    const stored = (this.keysMember() ?? {}) as Readonly<Record<string, unknown>>;
    const member = { [UPSTREAM_KEYS]: null, ...Object.fromEntries(NEED_KEYS.filter((k) => stored[k] === true).map((k) => [k, null])) };
    const saved = await this.api.patch(this.ref(), { [this.member().name]: member }, etag);
    this.takeStoredKeys(saved.value, saved.etag);
    this.warnings.set(writeWarnings(saved.value.warnings));
    this.notifier.status($localize`:@@deb.upstream-keys.removed:Upstream keys removed.`);
  }

  /**
   * After the removal the keys and their list follow the store: a replacement typed before it goes first, so a section without another
   * edit takes the stored one whole; every other unsaved edit stays, and the list is never written back.
   */
  private takeStoredKeys(value: Repository, etag: string): void {
    this.replaceUpstreamKeys('');
    this.takeStored(value, etag);
    const stored = formOf(value).formatMember;
    this.form.update((f) => {
      if (!f) return f;
      const formatMember = { ...f.formatMember };
      for (const k of [UPSTREAM_KEYS, UPSTREAM_KEY_LIST, ...NEED_KEYS]) {
        if (stored[k] === undefined) delete formatMember[k];
        else formatMember[k] = stored[k];
      }
      return { ...f, formatMember };
    });
  }

  /** The format's settings schema, with what the address in the field decides as the default of its settings (rpm.distribution, apk.directories). */
  private readonly settingsSchema = computed(() => {
    const schema = this.format()?.settingsSchema as SettingSchema | null | undefined;
    if (this.stored()?.class !== 'remote') return schema;
    const url = this.form()?.upstream.url ?? null;
    return withHostDefaults(withPresetDefaults(schema, presetDefaultsOf(upstreamDefaultsOf(this.format()), url)), url);
  });

  // ---- What a virtual repository serves of its remote members (Q-UI-128540) ----

  private readonly remoteScope = inject(RemoteScope);
  /** The setting that names it (Debian's suites, RPM's paths), first among the format's settings; empty for any other repository. */
  protected readonly scopeSettings = computed<readonly string[]>(() => {
    const repo = this.stored();
    const setting = repo?.class === 'virtual' ? scopeSettingOf(repo.format) : null;
    return setting === null ? [] : [setting];
  });
  /** What the stored members have, for the values offered under the field; read again after the members are saved. */
  private readonly scopeRead = resource({
    params: () => {
      const repo = this.stored();
      const members = repo?.virtual?.members ?? [];
      return repo && this.scopeSettings().length > 0 && members.length > 0
        ? { project: this.project(), format: repo.format, members, schema: this.format()?.settingsSchema as SettingSchema | null | undefined }
        : undefined;
    },
    loader: ({ params: p }) => this.remoteScope.of(p.project, p.format, p.members, p.schema),
  });
  protected readonly scopeLoading = computed(() => this.scopeRead.isLoading());
  protected readonly scope = computed(() => valueOf(this.scopeRead) ?? null);
  /** The names the form holds. */
  protected readonly scopeValue = computed(() => scopeNames(this.stored()?.format, this.form()?.formatMember));
  /** The stored repository has a remote member and serves nothing of it: the sentence under Members, null otherwise. */
  protected readonly scopeEmpty = computed(() => {
    const repo = this.stored();
    if (!repo || this.scope()?.remote !== true || scopeNames(repo.format, (repo as JsonObject)[repo.format]).length > 0) return null;
    return { text: scopeEmptyText(repo.format), way: scopeWayText(repo.format) };
  });

  protected addScope(names: readonly string[]): void {
    const setting = this.scopeSettings()[0];
    if (setting === undefined) return;
    this.form.update((f) => (f ? { ...f, formatMember: { ...f.formatMember, [setting]: [...names] } } : f));
  }

  /** Opens the format's settings at the field that names what is served of the remote members. */
  protected openScope(): void {
    this.formatFold()?.movedByViewer();
    this.formatOpen.set(true);
    const field = controlIdOf(`${this.memberPointer()}/${this.scopeSettings()[0] ?? ''}`);
    afterNextRender(() => document.getElementById(field)?.focus(), { injector: this.injector });
  }

  protected readonly settingNodes = computed(() => {
    const repo = this.stored();
    return repo ? settingNodes(this.settingsSchema(), repo.class, repo.format) : [];
  });
  protected readonly formatNodes = computed(() => formatPartNodes(this.settingNodes(), 'settings'));
  protected readonly formatMirrorNodes = computed(() => formatPartNodes(this.settingNodes(), 'mirror'));
  /** The format member of the document and what of `remote` the page edits (R-UI-084: written as the merge patch's structure). */
  private readonly member = computed<FormatMemberOf>(() => ({
    name: this.stored()?.format ?? '',
    schema: this.settingsSchema(),
    formatMirror: this.formatMirrorNodes().length > 0,
    mirrorDefaults: this.mirrorDefaults(),
    ...(this.upstreamSection()
      ? { remote: 'structural' as const, mirror: this.mirrorSection(), upstream: upstreamDefaultsOf(this.format()) }
      : {}),
  }));
  protected readonly memberPointer = computed(() => `/${this.member().name}`);

  /** The patch of each section; empty where nothing changed. */
  protected readonly patches = computed<ReadonlyMap<SettingsSection, JsonObject>>(() => {
    const base = this.baseline();
    const now = this.form();
    const m = this.member();
    const out = new Map<SettingsSection, JsonObject>();
    if (!base || !now) return out;
    for (const s of SETTINGS_SECTIONS) {
      const patch = sectionPatch(s, base, now, m);
      if (Object.keys(patch).length > 0) out.set(s, patch);
    }
    return out;
  });
  protected dirty(section: SettingsSection): boolean {
    return this.patches().has(section);
  }
  /** "Unsaved changes" after the title of a section that holds one (R-UI-087). */
  protected unsaved(section: SettingsSection): string {
    return this.dirty(section) ? $localize`:@@repo.settings.unsaved:Unsaved changes` : '';
  }

  protected readonly saving = signal<SettingsSection | null>(null);
  protected readonly failure = signal<{ readonly section: SettingsSection; readonly error: ApiError } | null>(null);
  protected readonly warnings = signal<readonly string[]>([]);
  /** The banners of the page: what the stored settings warn of as long as they stand, then what the last write answered. */
  protected readonly banners = computed(() => [...standingWarnings(this.stored()), ...this.warnings()]);
  /**
   * What the background check of the replica that answered found for a remote's credential read from a file (R-REPO-033, Q-REPO-497):
   * a file that cannot be used is a banner above the settings, and it is read again while the page is seen (R-UI-213), so the banner
   * comes and goes with the file.
   */
  protected readonly credentialCheck = signal<RepositoryCredentialCheck | null>(null);
  /** The credential is read from a file: a reference, or a well-known repository whose account the configuration may declare. */
  private readonly fileCredential = computed(() => {
    const remote = this.stored()?.remote;
    if (!remote) return false;
    const password = remote.password as { secretRef?: unknown } | null | undefined;
    return this.managed() || password?.secretRef != null;
  });
  /** The field errors of the section whose save the server refused; the other sections show none. */
  protected errorsOf(section: SettingsSection): ReadonlyMap<string, FieldProblem> {
    const f = this.failure();
    return f && f.section === section ? f.error.fieldErrors : new Map();
  }
  /** A row of the upstream's lists was removed: a refusal of the section follows (Q-UI-142890). */
  protected upstreamRowRemoved(row: RemovedRow): void {
    const f = this.failure();
    if (f?.section === 'upstream') f.error.removeRow(row.list, row.index);
  }
  /** The words of a field's refusal in a section, for a control the page draws itself (R-UI-044). */
  protected errorTextOf(section: SettingsSection, pointer: string): string | null {
    const problem = this.errorsOf(section).get(pointer);
    return problem ? fieldMessage(problem) : null;
  }
  protected noticeOf(section: SettingsSection): ApiError | null {
    const f = this.failure();
    return f && f.section === section && f.error.refusedFields.size === 0 ? f.error : null;
  }
  protected summaryOf(section: SettingsSection): readonly SummaryItem[] {
    return [...this.errorsOf(section)].map(([pointer, problem]) => ({
      label: this.pointerLabel(pointer),
      message: fieldMessage(problem),
      targetId: this.pointerTarget(pointer),
      pointer,
    }));
  }

  /** The closed sections a fill opens, so that the person sees every value the assistant set (R-AGENT-014). */
  protected readonly formatOpen = signal(false);
  protected readonly formatFold = viewChild<Disclosure>('formatFold');
  protected readonly accessOpen = signal(false);
  protected readonly notesOpen = signal(false);
  /** The fields the assistant set in the settings (R-AGENT-014); a section's save clears its own. */
  protected readonly marks = new AgentMarks();

  /** The labels of the marked members among `members`, for the line under a group of fields (R-AGENT-014). */
  protected markedLabels(...members: string[]): string {
    return members.filter((m) => this.marks.has(m)).map((m) => this.pointerLabel(`/${m.replace(/\./g, '/')}`)).join(', ');
  }

  /**
   * The assistant's fill of the settings (R-AGENT-011): the members of the page's own draft, each in the section that saves it, which
   * opens; a section the caller may not save refuses its members. A member of another section of the page (the level, the scans, the
   * members of a virtual repository, the delivery) is refused with its section's name: the person sets it there. Nothing is saved.
   */
  private agentFill(values: Readonly<Record<string, unknown>>): FillOutcome {
    const set: string[] = [];
    const refused: { member: string; reason: string }[] = [];
    const form = this.form();
    const repo = this.stored();
    if (!form || !repo) return { set, refused: [{ member: '', reason: 'The settings have not loaded yet.' }] };
    const format = repo.format;
    const done = (member: string, read: () => unknown): void => {
      this.marks.mark(member, read);
      set.push(member);
    };
    for (const [member, value] of Object.entries(values)) {
      const section = SECTION_OF[member] ?? (member === format ? 'format' : member === 'remote' ? 'upstream' : null);
      if (section === null) {
        refused.push({ member, reason: OTHER_SECTION[member] ?? 'The settings page has no field for this member.' });
        continue;
      }
      if (!this.canSave(section)) {
        refused.push({ member, reason: `The caller may not change the section ${this.sectionLabel(section)} of this repository.` });
        continue;
      }
      const problem = this.fillSetting(member, value, format, done);
      if (problem) refused.push({ member, reason: problem });
    }
    return { set, refused };
  }

  /** The members a section's save takes the marks of. */
  private markedOf(section: SettingsSection): string[] {
    return [...this.marks.marked()].filter(
      (m) => (SECTION_OF[m] ?? (m.startsWith('remote.') ? 'upstream' : m === this.stored()?.format ? 'format' : null)) === section,
    );
  }

  /** The settings as the page's draft holds them, by the operation's members; the upstream's password is never among them. */
  private agentValues(): Readonly<Record<string, unknown>> {
    const f = this.form();
    if (!f) return {};
    const lines = (t: string): string[] => t.split('\n').map((l) => l.trim()).filter((l) => l !== '');
    return {
      description: f.description,
      adminNotes: f.adminNotes,
      ...(this.upstreamSection()
        ? { remote: { url: f.upstream.url, username: f.upstream.username } }
        : { includePatterns: lines(f.includePatterns), excludePatterns: lines(f.excludePatterns) }),
      hideExistence: f.hideExistence,
      ...(this.formatNodes().length > 0 ? { [this.stored()?.format ?? 'settings']: f.formatMember } : {}),
    };
  }

  /** Sets one member of the settings' draft; the reason it was not set, or null. */
  private fillSetting(member: string, value: unknown, format: string, done: (member: string, read: () => unknown) => void): string | null {
    const text = typeof value === 'string' ? value : null;
    const lines = Array.isArray(value) && value.every((v) => typeof v === 'string') ? (value as string[]) : null;
    const update = (change: Partial<RepositoryForm>): void => this.form.update((f) => (f ? { ...f, ...change } : f));
    switch (member) {
      case 'description':
        if (text === null) return 'The description is a text.';
        if (this.worded()) return 'The description of this repository is the product\'s.';
        this.setDescription(text);
        done('description', () => this.form()?.description);
        return null;
      case 'adminNotes':
        if (text === null) return 'The notes are a text.';
        update({ adminNotes: text });
        this.notesOpen.set(true);
        done('adminNotes', () => this.form()?.adminNotes);
        return null;
      case 'includePatterns':
      case 'excludePatterns':
        if (this.upstreamSection()) return 'A remote repository has no include and exclude patterns: its delivery rules decide what it delivers.';
        if (lines === null) return 'The patterns are a list of texts.';
        update({ [member]: lines.join('\n') });
        this.accessOpen.set(true);
        done(member, () => this.form()?.[member]);
        return null;
      case 'hideExistence': {
        const v = typeof value === 'boolean' ? String(value) : text;
        if (v !== 'true' && v !== 'false' && v !== 'inherit') return 'hideExistence is true, false or inherit.';
        if (this.managed()) return 'Hiding the existence of a well-known repository is the product\'s.';
        update({ hideExistence: v });
        this.accessOpen.set(true);
        done('hideExistence', () => this.form()?.hideExistence);
        return null;
      }
      case 'remote':
        return this.fillUpstream(value, done);
      default:
        if (this.formatNodes().length === 0) return `This repository has no settings of ${format}.`;
        if (typeof value !== 'object' || value === null || Array.isArray(value)) return `The settings of ${format} are an object.`;
        this.setFormatMember({ ...(this.form()?.formatMember ?? {}), ...(value as JsonObject) });
        this.formatOpen.set(true);
        done(format, () => this.form()?.formatMember);
        return null;
    }
  }

  private fillUpstream(value: unknown, done: (member: string, read: () => unknown) => void): string | null {
    if (!this.upstreamSection() || this.managed()) return 'Only the page of a remote repository of a project sets its upstream here.';
    if (typeof value !== 'object' || value === null) return 'remote is an object.';
    const other: string[] = [];
    for (const [name, v] of Object.entries(value)) {
      if (name === 'url' && typeof v === 'string') {
        this.form.update((f) => (f ? { ...f, upstream: { ...f.upstream, url: v } } : f));
        done('remote.url', () => this.form()?.upstream.url);
      } else if (name === 'username' && typeof v === 'string') {
        this.form.update((f) => (f ? { ...f, upstream: { ...f.upstream, username: v, authMode: f.upstream.authMode === 'none' ? 'basic' : f.upstream.authMode } } : f));
        done('remote.username', () => this.form()?.upstream.username);
      } else other.push(name);
    }
    return other.length > 0 ? `Of the upstream, the assistant fills the URL and the username; the user sets ${other.join(', ')}.` : null;
  }

  /** The sections that open their content once (`LazySection`), and the open state of the section Mirror. */
  protected readonly opened = signal<ReadonlySet<LazySection>>(new Set());
  /** Creating a signing key asked for a recent sign-in: the keys' section is open again when the page comes back (R-UI-042). */
  protected readonly keysAwaited = this.drafts.has(NEXT_KEY_DRAFT);
  protected readonly mirrorOpen = signal(false);
  protected open(section: LazySection, expanded: boolean): void {
    if (expanded && !this.opened().has(section)) this.opened.update((s) => new Set([...s, section]));
  }
  protected isOpened(section: LazySection): boolean {
    return this.opened().has(section);
  }

  /**
   * Each section's unsaved change as the request that saves it (R-UI-087): the masked patch and how it is written as a request with
   * curl, so that the shown request shortens a long value (a keyring) and the copied one carries it whole (Q-UI-995).
   */
  protected readonly copyDocument = $localize`:@@repo.detail.api.copy-document:Copy the stored document`;
  protected readonly copyRequest = $localize`:@@repo.detail.api.copy-request:Copy the request`;
  protected readonly requests = computed(() => {
    const url = apiAddress(valueOf(this.baseUrl), repositoryUrl(this.ref()));
    const headers = [`If-Match: ${this.etag}`];
    return [...this.patches()].map(([section, patch]) => ({
      section,
      label: this.sectionLabel(section),
      patch: maskSecrets(patch),
      curl: (body: unknown) => curlOf('PATCH', url, body, headers),
    }));
  });

  constructor() {
    readAgainWhileFailed(this.anyLink);
    // The settings take the assistant's fill; a move's target and the delete's confirmation open as by their controls (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.register({ form: 'updateRepository', values: () => this.agentValues(), fill: (v) => this.agentFill(v) }, destroyed);
    forms.registerOpener(
      'deleteRepository',
      () => (this.canChange() && !this.managed() ? void this.remove() : 'Only a manager of the repository deletes it; a well-known repository is never deleted here.'),
      destroyed,
    );
    // Whether the section Malware scan is shown: an Owner holds no settings:read, so the side bar has not asked (Q-UI-874).
    void this.malwareSwitch.load();
    // A fill of the remote stores its upstream's signature without the viewer's act (Q-UI-2379): read again while the page is seen.
    live({
      reload: () => refreshResource(this.upstreamSignatures, () => this.api.upstreamSignatures(this.ref())),
      every: () => (this.upstreamSignatures.hasValue() ? LIVE_IDLE_MS : null),
    });
    // The credential check is the replica's, and changes without the viewer's act: read again while the page is seen (R-UI-213).
    live({
      reload: async () => {
        const read = await this.api.get(this.ref());
        if (!isConsumerView(read.value)) this.credentialCheck.set(read.value.credentialCheck ?? null);
      },
      every: () => (this.fileCredential() ? LIVE_SLOW_MS : null),
    });
    effect(() => {
      const value = valueOf(this.loaded);
      if (value) untracked(() => this.adopt(value));
    });
    if (this.keysAwaited) this.open('signing-keys', true);
    // `#mirror` (a deletion's question in a mirror, R-REPO-050) opens the section Mirror and brings it into view once it is shown.
    effect(() => {
      if (this.fragment() !== 'mirror' || !this.mirrorSection()) return;
      untracked(() => {
        this.mirrorOpen.set(true);
        afterNextRender(() => document.getElementById('mirror')?.scrollIntoView?.({ block: 'start' }), { injector: this.injector });
      });
    });
    // `#format` (the sentence of the repository's page, Q-UI-128540) opens the format's settings at that field, once it is shown.
    effect(() => {
      if (this.fragment() !== FORMAT_FRAGMENT || this.scopeSettings().length === 0 || this.formatNodes().length === 0) return;
      untracked(() => this.openScope());
    });
    // A repository its own page does not find is no place to go back to (R-UI-167).
    effect(() => {
      if (this.loadFailure()?.status !== 404) return;
      const project = this.project();
      const key = this.key();
      untracked(() => this.frequent.forgetRepository(project, key));
    });
    // A form that asks for a recent sign-in keeps its non-secret draft across the redirect.
    effect(() => {
      if (!this.session.reauthRequired()) return;
      const form = untracked(() => this.form());
      // The password is a secret: it never goes to storage (R-UI-043).
      if (form) this.drafts.keep({ ...form, upstream: { ...form.upstream, password: '' } });
    });
  }

  hasUnsavedChanges(): boolean {
    return this.patches().size > 0 || (this.names()?.dirty() ?? false);
  }

  protected setForm(form: RepositoryForm): void {
    this.form.set(form);
  }

  protected setFormatMember(formatMember: JsonObject): void {
    this.form.update((f) => (f ? { ...f, formatMember } : f));
  }

  protected setDescription(description: string): void {
    this.form.update((f) => (f ? { ...f, description } : f));
  }

  protected sectionLabel(section: SettingsSection): string {
    switch (section) {
      case 'general':
        return $localize`:@@repo.field.description-optional:Description (optional)`;
      case 'upstream':
        return $localize`:@@upstream.heading:Upstream`;
      case 'mirror':
        return $localize`:@@mirror.heading:Mirror`;
      case 'format':
        return this.formatHeading();
      case 'access':
        return $localize`:@@repo.group.access:Access details`;
      case 'notes':
        return $localize`:@@repo.field.notes:Administrator notes`;
    }
  }

  protected readonly formatHeading = computed(
    () => formatSettingsHeading(this.format()?.name ?? this.stored()?.format ?? '', this.formatLabel()),
  );

  /** How the conflict dialog names and shows the page's fields (R-UI-042, Q-UI-1210). */
  private conflictFields(): ReturnType<typeof repositoryConflictFields> {
    return repositoryConflictFields(this.settingNodes());
  }

  private pointerLabel(pointer: string): string {
    const upstream = this.upstreamSection() ? upstreamPointerLabel(pointer) : null;
    if (upstream) return upstream;
    const mirror = mirrorPointerLabel(pointer);
    if (mirror) return mirror;
    switch (pointer.split('/')[1] ?? pointer) {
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
      default:
        return settingLabel(this.settingNodes(), pointer) ?? pointer;
    }
  }

  private pointerTarget(pointer: string): string {
    if (this.upstreamSection()) {
      const target = upstreamTarget(pointer);
      if (target) return target;
    }
    if (this.mirrorSection()) {
      const target = mirrorTarget(pointer);
      if (target) return target;
    }
    return errorTarget(pointer, this.settingNodes(), this.memberPointer());
  }

  /** Takes a freshly read representation as the new baseline; a saved draft is restored once. */
  private adopt(value: Versioned<Repository | RepositoryConsumerView>): void {
    // A repository in deletion is no place to go back to: its visit is not recorded (R-UI-167).
    if (isConsumerView(value.value) || value.value.lifecycle !== 'deleting') {
      this.frequent.visitRepository(this.project(), this.key());
    }
    this.etag = value.etag;
    if (isConsumerView(value.value)) {
      this.consumer.set(value.value);
      this.stored.set(null);
      this.form.set(null);
      this.baseline.set(null);
      return;
    }
    this.consumer.set(null);
    this.stored.set(value.value);
    this.credentialCheck.set(value.value.credentialCheck ?? null);
    const stored = formOf(value.value);
    this.baseline.set(stored);
    this.form.set(this.drafts.take<RepositoryForm>() ?? stored);
    this.warnings.set([]);
    this.enableWarnings.set([]);
  }

  /**
   * The stored document after a write is the new baseline: the section that was saved shows what is stored, and every other
   * section keeps its unsaved edits (R-UI-087).
   */
  private takeStored(value: Repository, etag: string, saved: SettingsSection | null = null): void {
    const before = this.baseline();
    const current = this.form();
    const next = formOf(value);
    this.etag = etag;
    this.stored.set(value);
    this.baseline.set(next);
    this.form.set(before && current ? rebaseForm(before, current, next, this.member(), saved) : next);
    this.mirrorRefresh.update((n) => n + 1);
    // A save can change whether the server rebuilds the repository's index (a RubyGems remote's delivery rules): asked again, in place.
    if (this.reindex.answered() !== undefined || this.reindex.failure() !== null) void this.reindex.load();
  }

  /** Saves one section: its members only, as a merge patch with the loaded `ETag` (R-UI-087). */
  protected async saveSection(section: SettingsSection, event?: Event): Promise<void> {
    event?.preventDefault();
    const patch = this.patches().get(section);
    const mine = this.form();
    if (!patch || !mine || this.saving() !== null || !this.canChange()) return;
    this.saving.set(section);
    this.failure.set(null);
    try {
      await this.send(section, patch, this.etag);
    } catch (e) {
      await this.handleSaveError(section, asApiError(e), mine);
    } finally {
      this.saving.set(null);
    }
  }

  private async send(section: SettingsSection, patch: JsonObject, etag: string): Promise<void> {
    // An upstream whose provider attaches terms asks for them first (R-REPO-062); a change that lets local packages answer
    // first in a virtual repository asks for the names (R-REPO-048, Q-REPO-502).
    const saved = await this.terms.run((accepted) =>
      this.shadowing.run((confirm) => this.api.patch(this.ref(), patch, etag, confirm, accepted)),
    );
    if (!saved) return;
    this.takeStored(saved.value, saved.etag, section);
    this.marks.clear(...this.markedOf(section));
    this.warnings.set(writeWarnings(saved.value.warnings));
    this.notifier.status($localize`:@@repo.edit.saved:Repository saved.`);
  }

  /** A 412 is settled for the section alone: a retried write that did commit is a success, anything else the conflict dialog (R-UI-042). */
  private async handleSaveError(section: SettingsSection, error: ApiError, mine: RepositoryForm): Promise<void> {
    if (error.status !== 412) {
      this.failure.set({ section, error });
      return;
    }
    let theirs: Versioned<Repository | RepositoryConsumerView>;
    try {
      theirs = await this.api.get(this.ref());
    } catch (e) {
      this.failure.set({ section, error: asApiError(e) });
      return;
    }
    if (isConsumerView(theirs.value)) {
      this.failure.set({ section, error });
      return;
    }
    const m = this.member();
    const theirForm = formOf(theirs.value);
    const theirPart = sectionMembers(section, theirForm, m);
    const myPart = sectionMembers(section, mine, m);
    if (error.afterRetry && JSON.stringify(theirPart) === JSON.stringify(myPart)) {
      this.takeStored(theirs.value, theirs.etag, section);
      this.notifier.status($localize`:@@repo.edit.saved:Repository saved.`);
      return;
    }
    const decision = await this.conflicts.resolve({ mine: myPart, theirs: theirPart, fields: this.conflictFields() });
    if (decision === 'reload') {
      this.takeStored(theirs.value, theirs.etag, section);
    } else if (decision === 'overwrite') {
      const patch = sectionPatch(section, theirForm, withSection(section, mine, theirForm), m);
      try {
        this.etag = theirs.etag;
        await this.send(section, patch, theirs.etag);
      } catch (e) {
        this.failure.set({ section, error: asApiError(e) });
      }
    }
  }

  protected discard(section: SettingsSection): void {
    const base = this.baseline();
    const now = this.form();
    if (base && now) this.form.set(withSection(section, base, now));
    if (this.failure()?.section === section) this.failure.set(null);
  }

  /** The project's level bounds the repository's (R-UI-055); unknown when the caller cannot read the project, then the server decides. */
  protected readonly projectLevel = resource({
    params: () => this.project(),
    // A failure leaves the level unknown (null) and is read again with the page's Retry (Q-UI-1196).
    loader: async ({ params }): Promise<VisibilityLevel | null> => (await this.projectsApi.get(params)).value.visibility,
  });
  /** The project's level, or null while it is not known. */
  protected readonly projectLevelValue = computed(() => valueOf(this.projectLevel) ?? null);
  protected readonly visibilitySaving = signal(false);
  protected readonly visibilityFailure = signal<ApiError | null>(null);
  protected readonly visibilityWarnings = signal<readonly string[]>([]);

  // ---- The Bastions that distribute the repository (R-UI-271, bastion.md R-BAS-134) ----

  /** The member `bastions` of the read, of the full document and of the reader's view alike: the head's mark and the group. */
  protected readonly bastions = computed(() => (this.stored() ?? this.consumer())?.bastions ?? []);
  protected readonly storedBastions = computed(() => distributingBastions(this.bastions()));
  /**
   * The Bastions that allow the project, read once per project for a caller who may change the repository: what the group Bastions
   * offers. A reader who may not read them (a 403) and a failed read leave them unknown, and the group says the stored names instead.
   */
  private readonly bastionOffers = resource({
    params: () => (this.canChange() ? this.project() : undefined),
    loader: async ({ params }) => {
      try {
        return await this.projectsApi.bastions(params);
      } catch {
        return null;
      }
    },
  });
  protected readonly offeredBastions = computed(() => valueOf(this.bastionOffers) ?? null);
  /**
   * The member repositories of a virtual repository, as the list reads them (each with its member `bastions`): read while a Bastion is
   * offered, in pages of the list's 50 names (R-API-063).
   */
  private readonly memberRows = resource({
    params: () => {
      const repo = this.stored();
      if (repo?.class !== 'virtual' || (this.offeredBastions()?.length ?? 0) === 0) return undefined;
      return (repo.virtual?.members ?? []).map((m) => (m.includes('/') ? m : `${this.project()}/${m}`));
    },
    loader: async ({ params }) => {
      const rows: RepositorySummary[] = [];
      for (let i = 0; i < params.length; i += 50) {
        rows.push(...(await collectAll(this.api.list({ name: params.slice(i, i + 50) }))));
      }
      return rows;
    },
  });
  /**
   * The members each offered Bastion does not distribute, by the Bastion's name: a member a Bastion does not distribute takes no part
   * in the virtual's resolution through it (bastion.md R-BAS-134). A member the caller cannot read is left out.
   */
  protected readonly missingMembers = computed(() => {
    const out = new Map<string, readonly string[]>();
    const rows = valueOf(this.memberRows) ?? [];
    for (const b of this.offeredBastions() ?? []) {
      const missing = rows
        .filter((r) => !distributingBastions(r.bastions).some((d) => d.name === b.name))
        .map((r) => (r.project === this.project() ? r.key : refOf(r)));
      if (missing.length > 0) out.set(b.name, missing);
    }
    return out;
  });

  /**
   * Stores the levels of the Visibility block (R-UI-055) with the loaded `ETag`. The patch names the changed parts only and the
   * levels are not part of the form, so other unsaved edits stay; a 412 is settled like a save (R-UI-042).
   */
  protected async saveVisibility(change: VisibilityChange): Promise<void> {
    const stored = this.stored();
    if (this.visibilitySaving() || !stored) return;
    if (!(await this.confirmManagedLowering(stored, change))) return;
    this.visibilitySaving.set(true);
    this.visibilityFailure.set(null);
    try {
      await this.sendVisibility(change, this.etag);
    } catch (e) {
      await this.handleVisibilityError(asApiError(e), change);
    } finally {
      this.visibilitySaving.set(false);
    }
  }

  /**
   * Lowering a level of a repository a pipeline manages asks first (Q-TFP-12): its next run gives the level back unless its code changes
   * too. Raising a level, or a repository no pipeline manages, asks nothing.
   */
  private async confirmManagedLowering(stored: Repository, change: VisibilityChange): Promise<boolean> {
    const by = stored.managedBy;
    const next = change.visibility;
    const now = stored.visibility;
    if (!by || !next || !now) return true;
    const lowered =
      (next.artifacts !== undefined && visibilityLowered(now.artifacts, next.artifacts)) ||
      (next.wiki !== undefined && visibilityLowered(now.wiki, next.wiki));
    if (!lowered) return true;
    const answer = await this.confirm.ask({
      agentForm: 'updateRepository',
      title: $localize`:@@repo.visibility.lower-managed-title:Lower the visibility of ${stored.key}:repository:?`,
      lines: [managedConfirmLine(by)],
      confirmLabel: $localize`:@@repo.visibility.lower-managed-confirm:Lower the visibility`,
    });
    return answer !== null;
  }

  private async sendVisibility(change: VisibilityChange, etag: string): Promise<void> {
    const saved = await this.api.patch(this.ref(), visibilityPatch(change), etag);
    this.takeStored(saved.value, saved.etag);
    this.visibilityWarnings.set(
      (saved.value.warnings ?? []).filter((w) => w.code === 'public_populates_remote').map((w) => repositoryWarningText(w)),
    );
    this.notifier.status($localize`:@@repo.visibility.saved:Visibility saved.`);
  }

  private async handleVisibilityError(error: ApiError, change: VisibilityChange): Promise<void> {
    if (error.status !== 412) {
      this.visibilityFailure.set(error);
      return;
    }
    let theirs: Versioned<Repository | RepositoryConsumerView>;
    try {
      theirs = await this.api.get(this.ref());
    } catch (e) {
      this.visibilityFailure.set(asApiError(e));
      return;
    }
    if (isConsumerView(theirs.value)) {
      this.visibilityFailure.set(error);
      return;
    }
    const current = visibilityPart(theirs.value.visibility, theirs.value.bastions, theirs.value.unlisted);
    const wanted = {
      ...current,
      ...change.visibility,
      ...(change.bastions ? { bastions: [...change.bastions] } : {}),
      ...(change.unlisted !== undefined ? { unlisted: change.unlisted } : {}),
    };
    if (JSON.stringify(current) === JSON.stringify(wanted)) {
      this.takeStored(theirs.value, theirs.etag);
      return;
    }
    const decision = await this.conflicts.resolve({ mine: { ...wanted }, theirs: { ...current }, fields: this.conflictFields() });
    if (decision === 'reload') {
      this.takeStored(theirs.value, theirs.etag);
    } else if (decision === 'overwrite') {
      try {
        await this.sendVisibility(change, theirs.etag);
      } catch (e) {
        this.visibilityFailure.set(asApiError(e));
      }
    }
  }

  // ---- The malware scan's setting (R-MAL-020) ----

  private readonly malwareSwitch = inject(MalwareSwitchStore);
  /** The section while the scanning is on; a system repository's member is the product's (R-MAL-011). */
  protected readonly malwareShown = computed(() => this.malwareSwitch.enabled() && !this.systemRepository());
  /** Switching it off is a weakening (Q-MAL-31): the capabilities that may, which a project Owner does not hold. */
  protected readonly canWeakenMalware = computed(
    () => this.session.has('repositories:write-config') || this.session.has('vulnerabilities:triage'),
  );
  protected readonly malwareSaving = signal(false);
  protected readonly malwareFailure = signal<ApiError | null>(null);

  /**
   * Stores `malware.onlyChecked` with the loaded `ETag`. The patch carries that member only, so other unsaved edits stay; a refusal
   * (a 412, `403 malware_weakening_refused`) stands in the section.
   */
  protected async saveMalware(onlyChecked: boolean): Promise<void> {
    if (this.malwareSaving() || !this.stored()) return;
    this.malwareSaving.set(true);
    this.malwareFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { malware: { onlyChecked } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        onlyChecked
          ? $localize`:@@repo.malware.saved-on:Only checked artifacts can be downloaded from this repository now.`
          : $localize`:@@repo.malware.saved-off:This repository follows the installation's malware setting again.`,
      );
    } catch (e) {
      this.malwareFailure.set(asApiError(e));
    } finally {
      this.malwareSaving.set(false);
    }
  }

  // ---- Whether a remote keeps a copy of what it fetches (R-REPO-044, Q-UI-2114) ----

  /** `remote.cache.storeArtifacts` of a remote whose format can pass artifacts through; null for every other repository. */
  protected readonly storeArtifacts = computed(() => {
    const repo = this.stored();
    if (repo?.class !== 'remote' || this.format()?.passThrough !== true) return null;
    return repo.remote?.cache?.storeArtifacts ?? true;
  });
  /**
   * What needs the stored copy, so that the box cannot be cleared (Q-REPO-595): the mirror mode, a malware gate, a signature gate; the
   * installation's switch while the scanning is on, which the save refuses pass-through under too (Q-REPO-598); the image gate of an OCI
   * remote, whose scan reads the stored layers (Q-REPO-617; OCI is the one format of images, as in the search's grades).
   */
  protected readonly storeArtifactsFixedBy = computed(() => {
    const repo = this.stored();
    if (repo?.remote?.mode === 'mirror') return $localize`:@@repo.cache.store.fixed-mirror:A mirror keeps every artifact it discovers.`;
    if (this.malwareSwitch.enabled() && this.malwareSwitch.onlyChecked()) {
      return $localize`:@@repo.cache.store.fixed-installation:The installation lets only checked artifacts be downloaded, and only a kept copy is checked.`;
    }
    if (repo?.malware?.onlyChecked) {
      return $localize`:@@repo.cache.store.fixed-malware:Only checked artifacts can be downloaded from this repository, and only a kept copy is checked.`;
    }
    if (repo?.signatures?.onlyVerified) {
      return $localize`:@@repo.cache.store.fixed-signatures:Only artifacts with a verified signature can be downloaded from this repository, and only a kept copy is verified.`;
    }
    const vulnerabilities = vulnerabilitySettingsOf(repo?.vulnerabilities);
    if (repo?.format === 'oci' && vulnerabilities.enabled && vulnerabilities.onMissingData === 'block') {
      return $localize`:@@repo.cache.store.fixed-images:Only images scanned for vulnerabilities can be downloaded from this repository, and only a kept copy is scanned.`;
    }
    return '';
  });
  protected readonly storageSaving = signal(false);
  protected readonly storageFailure = signal<ApiError | null>(null);

  /** Stores `remote.cache.storeArtifacts` with the loaded `ETag`; the patch carries that member only, so other unsaved edits stay. */
  protected async saveStorage(storeArtifacts: boolean): Promise<void> {
    if (this.storageSaving() || !this.stored()) return;
    this.storageSaving.set(true);
    this.storageFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { remote: { cache: { storeArtifacts } } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        storeArtifacts
          ? $localize`:@@repo.cache.store.saved-on:This repository keeps a copy of every downloaded artifact again.`
          : $localize`:@@repo.cache.store.saved-off:This repository keeps no copy now: every download is fetched from the upstream.`,
      );
    } catch (e) {
      this.storageFailure.set(asApiError(e));
    } finally {
      this.storageSaving.set(false);
    }
  }

  // ---- The vulnerability scanning's settings (R-VULN-002, Q-UI-1880) ----

  /**
   * The section on a local or remote repository of a format with the vulnerability adapter (the server answers `not_applicable` for a
   * virtual one and for another format); a system repository's member is the product's.
   */
  protected readonly vulnSettingsShown = computed(() => {
    const repo = this.stored();
    return !!repo && repo.class !== 'virtual' && this.format()?.vulnerabilityScanning === true && !this.systemRepository();
  });
  /** Loosening it is a weakening (R-VULN-002, Q-VULN-69): the capabilities that may, which a project Owner does not hold. */
  protected readonly canWeakenVulnerabilities = computed(
    () => this.session.has('repositories:write-config') || this.session.has('vulnerabilities:triage'),
  );
  protected readonly vulnSaving = signal(false);
  protected readonly vulnFailure = signal<ApiError | null>(null);

  /**
   * Stores the member `vulnerabilities` whole with the loaded `ETag`; the patch carries that member only, so other unsaved edits stay.
   * A refusal (`403 vulnerability_weakening_refused`, a field's `422`, a 412) stands in the section.
   */
  protected async saveVulnerabilities(member: Required<VulnerabilitySettings>): Promise<void> {
    if (this.vulnSaving() || !this.stored()) return;
    this.vulnSaving.set(true);
    this.vulnFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { vulnerabilities: { ...member } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        member.enabled
          ? $localize`:@@repo.vuln.saved-on:The vulnerability scanning of this repository is saved.`
          : $localize`:@@repo.vuln.saved-off:This repository's versions are no longer checked for vulnerabilities.`,
      );
    } catch (e) {
      this.vulnFailure.set(asApiError(e));
    } finally {
      this.vulnSaving.set(false);
    }
  }

  // ---- The signature gate and the fetch of the upstream's signatures (R-SIG-074, R-SIG-061, R-SIG-026, R-SIG-040) ----

  /** The section on every repository; a system repository's members are the product's. */
  protected readonly signaturesShown = computed(() => this.stored() !== null && !this.systemRepository());
  /** Loosening the gate is a weakening (R-SIG-061): the capabilities that may, which a project Owner does not hold. */
  protected readonly canWeakenSignatures = computed(
    () => this.session.has('repositories:write-config') || this.session.has('vulnerabilities:triage'),
  );
  protected readonly signaturesSaving = signal(false);
  protected readonly signaturesFailure = signal<ApiError | null>(null);

  /**
   * Stores the members of `signatures` the section changed with the loaded `ETag`; the patch carries them only, so other unsaved
   * edits stay. A refusal (`403 signature_weakening_refused`, `422` of an anchor, a 412) stands in the section.
   */
  protected async saveSignatures(change: SignatureSettingsChange): Promise<void> {
    if (this.signaturesSaving() || !this.stored()) return;
    this.signaturesSaving.set(true);
    this.signaturesFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { signatures: { ...change } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(signaturesSavedText(change));
    } catch (e) {
      this.signaturesFailure.set(asApiError(e));
    } finally {
      this.signaturesSaving.set(false);
    }
  }

  // >>> download-links
  // ---- The repository's opt-out of the signed links (R-UI-201, R-STOR-014) ----

  /** The section on every repository but a system repository, whose members are the product's and whose routes declare none. */
  protected readonly downloadLinksShown = computed(() => this.stored() !== null && !this.systemRepository());
  /** `storage.downloadLinks` as stored: an absent member is the default, true. */
  protected readonly downloadLinksStored = computed(() => this.stored()?.storage?.downloadLinks !== false);
  protected readonly downloadLinksSaving = signal(false);
  protected readonly downloadLinksFailure = signal<ApiError | null>(null);

  /**
   * Stores `storage.downloadLinks` with the loaded `ETag`. The merge patch carries that member only, so `storage.maxUploadSize` and
   * other unsaved edits stay; a refusal (a 412, `422 not_applicable`) stands in the section.
   */
  protected async saveDownloadLinks(allowed: boolean): Promise<void> {
    if (this.downloadLinksSaving() || !this.stored()) return;
    this.downloadLinksSaving.set(true);
    this.downloadLinksFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { storage: { downloadLinks: allowed } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        allowed
          ? $localize`:@@repo.links.saved-on:Large downloads of this repository may go by signed links again.`
          : $localize`:@@repo.links.saved-off:Quader delivers every download of this repository itself now.`,
      );
    } catch (e) {
      this.downloadLinksFailure.set(asApiError(e));
    } finally {
      this.downloadLinksSaving.set(false);
    }
  }
  // <<< download-links

  // ---- A local repository's storage quota (storage.md R-STOR-029) ----

  /** The section on a local repository that is no system repository: the member is taken on a local repository only. */
  protected readonly storageQuotaShown = computed(() => this.stored()?.class === 'local' && !this.systemRepository());

  /**
   * The property sets of a local or a remote repository (storage.md R-STOR-021, Q-UI-1842): a virtual repository takes none (`422`), and a
   * system repository's files are Quader's.
   */
  protected readonly propertySetsShown = computed(() => {
    const c = this.stored()?.class;
    return (c === 'local' || c === 'remote') && !this.systemRepository();
  });
  protected readonly storageQuotaSaving = signal(false);
  protected readonly storageQuotaFailure = signal<ApiError | null>(null);

  /**
   * Stores `storage.quota` with the loaded `ETag`; null removes it. The merge patch carries that member only, so the other members of
   * `storage` and other unsaved edits stay; a refusal (a 412, a 422 of the value) stands in the section.
   */
  protected async saveStorageQuota(quota: number | null): Promise<void> {
    if (this.storageQuotaSaving() || !this.stored()) return;
    this.storageQuotaSaving.set(true);
    this.storageQuotaFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { storage: { quota } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        quota === null
          ? $localize`:@@repo.quota.removed:Storage quota of this repository removed.`
          : $localize`:@@repo.quota.saved:Storage quota of this repository saved.`,
      );
    } catch (e) {
      this.storageQuotaFailure.set(asApiError(e));
    } finally {
      this.storageQuotaSaving.set(false);
    }
  }

  // >>> T-24 delivery
  // ---- The delivery mode and the curation's switches of a remote (remote-curation.md R-CUR-018, R-CUR-020) ----

  /** The section on a remote repository but a system repository, whose rules are the product's (R-REPO-070). */
  protected readonly deliveryShown = computed(() => this.upstreamSection() && !this.systemRepository());
  /** A remote of a format without package names: its delivery is decided on paths and keeps no sync (Q-REPO-545). */
  protected readonly byPath = computed(() => withoutPackageNames(this.format()));
  protected readonly deliverySaving = signal(false);
  protected readonly deliveryFailure = signal<ApiError | null>(null);

  /** Stores `remote.delivery` with the loaded `ETag`; the merge patch carries that member only, so other unsaved edits stay. */
  /**
   * Saves `remote.delivery` (R-CUR-020). A change to `onlyAllowed` whose dialog kept the offer allows the stored packages the mode
   * decides first, then saves the mode, so no client is refused between the two writes (R-CUR-025, Q-CUR-204); a refused allow saves
   * nothing and is said with every fact it carried.
   */
  protected async saveDelivery(change: DeliverySave): Promise<void> {
    if (this.deliverySaving() || !this.stored()) return;
    const delivery = change.settings;
    this.deliverySaving.set(true);
    this.deliveryFailure.set(null);
    try {
      let allowed: number | null = null;
      if (change.allowStored) {
        allowed = (await this.deliveryRules.allowStored(`${this.project()}/${this.key()}`, newIdempotencyKey())).created;
      }
      const saved = await this.api.patch(this.ref(), { remote: { delivery } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        allowed === 1
          ? $localize`:@@delivery.saved-only-allowed-one:Saved. 1\u00a0stored package is allowed, and the repository delivers only what is allowed.`
          : allowed !== null
            ? $localize`:@@delivery.saved-only-allowed:Saved. ${allowed}:count:\u00a0stored packages are allowed, and the repository delivers only what is allowed.`
            : delivery.mode === 'onlyAllowed'
            ? $localize`:@@delivery.saved-only:Saved. The repository delivers only what is allowed.`
            : $localize`:@@delivery.saved-all:Saved. The repository delivers everything except what is blocked.`,
      );
    } catch (e) {
      this.deliveryFailure.set(asApiError(e));
    } finally {
      this.deliverySaving.set(false);
    }
  }

  protected readonly syncsSaving = signal(false);
  protected readonly syncsFailure = signal<ApiError | null>(null);

  /** Stores `remote.syncs` with the loaded `ETag` (R-CUR-027); the merge patch carries that member only. */
  protected async saveSyncs(syncs: SyncSettings): Promise<void> {
    if (this.syncsSaving() || !this.stored()) return;
    this.syncsSaving.set(true);
    this.syncsFailure.set(null);
    try {
      const saved = await this.api.patch(this.ref(), { remote: { syncs } }, this.etag);
      this.takeStored(saved.value, saved.etag);
      this.notifier.status(
        syncs.paused
          ? $localize`:@@syncs.settings.saved-paused:Saved. No sync of this repository starts a run until they are resumed.`
          : $localize`:@@syncs.settings.saved:Saved. The syncs of this repository run at the new interval from their next run.`,
      );
    } catch (e) {
      this.syncsFailure.set(asApiError(e));
    } finally {
      this.syncsSaving.set(false);
    }
  }
  // <<< T-24 delivery

  private readonly shadowing = inject(ShadowingConfirm);
  private readonly terms = inject(TermsConfirm);
  protected readonly membersSaving = signal(false);
  protected readonly membersFailure = signal<ApiError | null>(null);

  /**
   * Stores the members and the deployment target of a virtual repository (R-UI-022) with the loaded `ETag`. The patch carries
   * these two members only, so other unsaved edits of the form stay; a 412 or a refusal is shown by the member editor.
   */
  protected async saveMembers(change: MemberChange): Promise<void> {
    if (this.membersSaving() || !this.stored()) return;
    this.membersSaving.set(true);
    this.membersFailure.set(null);
    try {
      // Members that let a local package answer before a remote member or a claim ask first (R-REPO-048, Q-REPO-502).
      const saved = await this.shadowing.run((confirm) =>
        this.api.patch(this.ref(), { virtual: { members: [...change.members], deployTarget: change.deployTarget } }, this.etag, confirm),
      );
      if (!saved) return;
      this.takeStored(saved.value, saved.etag);
      // A member that is not switched on is accepted with the warning `member_inactive` (R-REPO-071), said in words (R-UI-189).
      this.warnings.set(
        writeWarnings(saved.value.warnings, change.members),
      );
      this.notifier.status($localize`:@@repo.members.saved:Members saved.`);
    } catch (e) {
      this.membersFailure.set(asApiError(e));
    } finally {
      this.membersSaving.set(false);
    }
  }

  /**
   * Pause and resume are the member `remote.mirror.paused`, patched with the loaded `ETag` (R-REPO-056, Q-UI-105). The patch
   * carries that member only: other unsaved edits stay. A 412 is settled like a save (R-UI-042).
   */
  protected async setMirrorPaused(paused: boolean): Promise<void> {
    if (this.pausing() || !this.stored()) return;
    this.pausing.set(true);
    this.failure.set(null);
    try {
      await this.sendPause(paused, this.etag);
    } catch (e) {
      await this.handlePauseError(asApiError(e), paused);
    } finally {
      this.pausing.set(false);
    }
  }

  private async sendPause(paused: boolean, etag: string): Promise<void> {
    const saved = await this.api.patch(this.ref(), { remote: { mirror: { paused } } }, etag);
    this.takeStoredPaused(saved.value, saved.etag);
    // A mirror that runs again fills as its settings let it: what they warn of is said now too (Q-UI-142900).
    this.warnings.set(paused ? [] : writeWarnings(saved.value.warnings));
    this.notifier.status(
      paused ? $localize`:@@mirror.paused-notice:Mirror paused.` : $localize`:@@mirror.resumed-notice:Mirror resumed.`,
    );
  }

  /** After a pause or a resume the paused member follows the store, and every unsaved edit stays. */
  private takeStoredPaused(value: Repository, etag: string): void {
    this.takeStored(value, etag);
    const paused = formOf(value).mirror['paused'];
    this.form.update((f) => {
      if (!f) return f;
      const mirror: JsonObject = { ...f.mirror };
      if (paused === undefined) delete mirror['paused'];
      else mirror['paused'] = paused;
      return { ...f, mirror };
    });
  }

  private async handlePauseError(error: ApiError, paused: boolean): Promise<void> {
    if (error.status !== 412) {
      this.failure.set({ section: 'mirror', error });
      return;
    }
    let theirs: Versioned<Repository | RepositoryConsumerView>;
    try {
      theirs = await this.api.get(this.ref());
    } catch (e) {
      this.failure.set({ section: 'mirror', error: asApiError(e) });
      return;
    }
    if (isConsumerView(theirs.value)) {
      this.failure.set({ section: 'mirror', error });
      return;
    }
    const m = this.member();
    const theirForm = formOf(theirs.value);
    const wanted = sectionMembers('mirror', { ...theirForm, mirror: { ...theirForm.mirror, paused } }, m);
    const stored = sectionMembers('mirror', theirForm, m);
    if (JSON.stringify(stored) === JSON.stringify(wanted)) {
      // The stored document says so already (another administrator, or a retried write that did commit).
      this.takeStoredPaused(theirs.value, theirs.etag);
      return;
    }
    const decision = await this.conflicts.resolve({ mine: wanted, theirs: stored, fields: this.conflictFields() });
    if (decision === 'reload') {
      this.adopt(theirs);
    } else if (decision === 'overwrite') {
      try {
        await this.sendPause(paused, theirs.etag);
      } catch (e) {
        this.failure.set({ section: 'mirror', error: asApiError(e) });
      }
    }
  }

  // ---- Advanced (Q-UI-352) ----

  protected readonly advancedBusy = signal(false);
  protected readonly advancedFailure = signal<ApiError | null>(null);

  /** What the answer that enabled the repository warns of, shown at the act (Q-UI-142900): the page's banners stand far above it. */
  protected readonly enableWarnings = signal<readonly string[]>([]);

  /** Disables or enables the repository after a confirmation that says what stops or starts again (Q-UI-352). */
  protected async toggleDisabled(): Promise<void> {
    const repo = this.stored();
    if (!repo || this.advancedBusy()) return;
    const disable = !(repo.disabled ?? false);
    const answer = await this.confirm.ask(
      disable
        ? {
            agentForm: 'updateRepository',
            title: $localize`:@@repo.disable.title:Disable repository ${this.ref()}:key:?`,
            lines: [
              $localize`:@@repo.disable.text:Clients can no longer download from it or publish to it, and virtual repositories skip it, until it is enabled again. Its content stays.`,
            ],
            confirmLabel: $localize`:@@repo.disable.confirm:Disable repository`,
          }
        : {
            agentForm: 'updateRepository',
            title: $localize`:@@repo.enable.title:Enable repository ${this.ref()}:key:?`,
            lines: [$localize`:@@repo.enable.text:Clients can download from it and publish to it again.`],
            confirmLabel: $localize`:@@repo.enable.confirm:Enable repository`,
          },
    );
    if (answer === null) return;
    this.advancedBusy.set(true);
    this.advancedFailure.set(null);
    this.enableWarnings.set([]);
    try {
      await this.sendDisabled(disable, this.etag);
    } catch (e) {
      const error = asApiError(e);
      if (error.status !== 412) {
        this.advancedFailure.set(error);
      } else {
        // The stored document changed meanwhile: the confirmed state is written over it, or kept when it is there already.
        try {
          const theirs = await this.api.get(this.ref());
          if (isConsumerView(theirs.value)) throw error;
          if ((theirs.value.disabled ?? false) === disable) this.takeStored(theirs.value, theirs.etag);
          else await this.sendDisabled(disable, theirs.etag);
        } catch (again) {
          this.advancedFailure.set(asApiError(again));
        }
      }
    } finally {
      this.advancedBusy.set(false);
    }
  }

  private async sendDisabled(disabled: boolean, etag: string): Promise<void> {
    // Switching a remote on asks for its provider's terms (R-REPO-062); switching a member on again can let local packages
    // answer first in a virtual repository (R-REPO-048, Q-REPO-502).
    const saved = await this.terms.run((accepted) =>
      this.shadowing.run((confirm) => this.api.patch(this.ref(), { disabled }, etag, confirm, accepted)),
    );
    if (!saved) return;
    this.takeStored(saved.value, saved.etag);
    if (!disabled) this.enableWarnings.set(writeWarnings(saved.value.warnings));
    this.notifier.status(
      disabled
        ? $localize`:@@repo.disable.done:Repository ${this.ref()}:key: disabled.`
        : $localize`:@@repo.enable.done:Repository ${this.ref()}:key: enabled.`,
    );
  }

  protected async remove(): Promise<void> {
    const answer = await this.confirm.ask({
      agentForm: 'deleteRepository',
      title: $localize`:@@repo.delete.title:Delete repository ${this.ref()}:key:?`,
      lines: [
        $localize`:@@repo.delete.text:The repository and everything in it are deleted for good. Deletion runs as a background job; the key stays taken until it has finished.`,
      ],
      confirmLabel: $localize`:@@repo.delete.confirm:Delete repository`,
      typeToConfirm: this.key(),
    });
    if (answer === null) return;
    try {
      // A delete that leaves names the repository's claims kept to other members asks to confirm them (Q-REPO-530); each request
      // takes a key of its own, as the server stores a refusal under its key.
      const outcome = await this.shadowing.run(
        (confirm) => this.api.delete(this.ref(), newIdempotencyKey(), false, confirm),
        'delete',
        { virtual: this.stored()?.class === 'virtual' },
      );
      if (outcome === null) return;
      // The deletion is accepted: the repository leaves the remembered places at once, also while its job runs (R-UI-167).
      this.frequent.forgetRepository(this.project(), this.key());
      if (outcome.done) await this.deleted();
      else this.deletion.set(outcome.job);
    } catch (e) {
      this.advancedFailure.set(asApiError(e));
    }
  }

  /** The target projects of a move: where the caller is an Owner, every project for an administrator (R-REPO-060). */
  protected readonly moveTargets = resource({
    loader: async () => {
      const own = this.session.projects().filter((p) => p.role === 'owner').map((p) => p.key);
      if (this.session.has('projects:read')) {
        return (await collectAll(this.projectsApi.list({}))).map((p) => p.key);
      }
      return own;
    },
  });
  /**
   * The repository's failure, kept while it reads again (R-UI-216), and its Retry: the page's reads that run beside it and failed with
   * it are read again with it (Q-UI-1196), so the page that comes back shows the format's name, the address, the well-known state,
   * the project's level and the move's targets as a fresh load does.
   */
  protected readonly loadFailure = failureOf(this.loaded, {
    also: [this.formats, this.baseUrl, this.wellKnownRead, this.projectLevel, this.moveTargets],
  });
  protected readonly moveOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: $localize`:@@repo.move.choose:Choose a project` },
    // Nothing moves into the built-in project `upstream` (R-REPO-069).
    ...(valueOf(this.moveTargets) ?? [])
      .filter((k) => k !== this.project() && !isUpstreamProject(k))
      .map((k) => ({ value: k, label: k })),
  ]);
  /** Moving takes `repositories:write-config`, or the Owner role in both projects (R-REPO-060). */
  protected readonly canMove = computed(
    () => this.session.has('repositories:write-config') || this.session.isOwnerOf(this.project()),
  );
  protected readonly moveTarget = signal('');
  protected readonly moving = signal(false);
  /** The assistant's fill of the move's target (R-AGENT-011); the person moves, and confirms. */
  protected readonly moveMarks = agentFill(
    'moveRepository',
    {
      project: {
        read: () => this.moveTarget() || null,
        write: (v) => {
          const targets = this.moveOptions().map((o) => o.value).filter((o) => o !== '');
          if (typeof v !== 'string' || !targets.includes(v)) return `one of the projects the repository can move to: ${targets.join(', ')}`;
          this.moveTarget.set(v);
          return null;
        },
      },
    },
    {
      closed: () =>
        this.canChange() && !this.managed() && this.canMove() && this.moveOptions().length > 1
          ? null
          : 'The caller may not move this repository, or no other project takes it.',
    },
  );

  /** Moves the repository to another project: its address changes, its key stays (R-REPO-060). */
  protected async move(): Promise<void> {
    const target = this.moveTarget();
    if (!target) return;
    const answer = await this.confirm.ask({
      agentForm: 'moveRepository',
      title: $localize`:@@repo.move.title:Move repository ${this.ref()}:key: to project ${target}:project:?`,
      lines: [
        $localize`:@@repo.move.text:The repository gets a new address; clients must switch to it. Policies, pins, virtual memberships and CI mappings that name it in this project stop applying, and the move is refused while any of them exists.`,
      ],
      confirmLabel: $localize`:@@repo.move.confirm:Move repository`,
    });
    if (answer === null) return;
    this.moving.set(true);
    this.advancedFailure.set(null);
    try {
      const moved = await this.api.move(this.ref(), target, newIdempotencyKey());
      // The name it had is gone; the page it moves to records the new one (R-UI-167).
      this.frequent.forgetRepository(this.project(), this.key());
      this.notifier.status($localize`:@@repo.move.done:Repository moved to project ${target}:project:.`);
      this.baseline.set(this.form());
      await this.router.navigate(['/projects', target, 'repositories', moved.value.key, 'settings']);
    } catch (e) {
      this.advancedFailure.set(asApiError(e));
    } finally {
      this.moving.set(false);
    }
  }

  protected async jobEnded(state: string): Promise<void> {
    if (state === 'succeeded') await this.deleted();
    else
      this.notifier.alert(
        $localize`:@@repo.delete.failed:Deleting repository ${this.ref()}:key: failed. Its row is kept; try again.`,
      );
  }

  private async deleted(): Promise<void> {
    this.notifier.status($localize`:@@repo.delete.done:Repository ${this.ref()}:key: deleted.`);
    this.baseline.set(this.form());
    await this.router.navigate(['/projects', this.project(), 'repositories']);
  }

  protected readonly deleteLabel = $localize`:@@repo.delete.progress:Repository deletion`;
}

/** The notice after a save of the section Signatures: what the gate does now, else what the fetch does. */
function signaturesSavedText(change: SignatureSettingsChange): string {
  if (change.onlyVerified === true) {
    return $localize`:@@repo.gate.saved-on:Only artifacts with a verified signature can be downloaded from this repository now.`;
  }
  if (change.onlyVerified === false) {
    return $localize`:@@repo.gate.saved-off:This repository serves artifacts whatever their signatures say again.`;
  }
  return change.fetch === false
    ? $localize`:@@repo.signatures.saved-off:Quader no longer fetches the upstream's signatures for this repository.`
    : $localize`:@@repo.signatures.saved-on:Quader fetches the upstream's signatures for this repository again.`;
}

/** The patch of the section Visibility's Save changes: the levels that changed, and the member `bastions` by name (R-UI-271). */
function visibilityPatch(change: VisibilityChange): Record<string, unknown> {
  return {
    ...(change.visibility ? { visibility: change.visibility } : {}),
    ...(change.bastions ? { bastions: [...change.bastions] } : {}),
    ...(change.unlisted !== undefined ? { unlisted: change.unlisted } : {}),
  };
}

/**
 * What the section shows of a stored repository, in the shape the conflict dialog compares: its levels, the names of its Bastions and
 * whether it is unlisted.
 */
function visibilityPart(
  levels: RepositoryVisibility | undefined,
  bastions: Repository['bastions'],
  unlisted: boolean | undefined,
): Record<string, unknown> {
  return { ...levels, bastions: distributingBastions(bastions).map((b) => b.name).sort(), unlisted: unlisted ?? false };
}
