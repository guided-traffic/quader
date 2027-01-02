import { RepositoryCleanup } from '../../cleanup/repository-cleanup';
import { cleanupMarkActs } from '../../packages/package-acts';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { VisibilityIcon, levelName } from '../../../shared/ui/visibility-level';
import { DistributionMark } from '../../../shared/ui/distribution-mark';
import { Component, DestroyRef, LOCALE_ID, WritableSignal, computed, effect, inject, linkedSignal, input, resource, signal, untracked } from '@angular/core';
import { AgentForms } from '../../../shared/agent-fill';
import { Router, RouterLink } from '@angular/router';
import { ClientCommand } from '../../../views/packages/client-command';
import { newIdempotencyKey } from '../../../api/client';
import { FilesApi, Item, isFilesAddress, isFilesUrl } from '../../../api/files-api';
import { ApiError } from '../../../api/problem';
import { knownSort } from '../../../api/query';
import {
  FormatDescriptor,
  JobReference,
  RepositoriesApi,
  Repository,
  RepositoryConsumerView,
  isConsumerView,
  isMirror,
  repoRef,
} from '../../../api/repositories-api';
import { Notifier } from '../../../core/notifier';
import { filesCommands, setupCommands } from '../../../core/project-links';
import { SessionStore } from '../../../core/session-store';
import { isSystemRepository, isUpstreamProject, repositoryDescription, wordedByProduct } from '../../../core/upstream-project';
import { systemClosed } from '../../../core/system-clients';
import { UpstreamApi } from '../../../api/upstream-api';
import { retiredSentence, stateBadge } from '../../upstream/upstream-words';
import { CLAMAV_FORMAT } from '../../../views/packages/clamav-definitions';
import { ClamavDatabases } from '../../../views/repositories/clamav-databases';
import { Confirm } from '../../../shared/confirm-dialog';
import { ErrorNotice } from '../../../shared/error-notice';
import { NoAccess, isNoAccess } from '../../../shared/no-access';
import { ownExplainLink } from '../../permissions/explain-entry';
import { JobProgress } from '../../../shared/job-progress';
import { asApiError, failureOf, valueOf } from '../../../shared/paged-resource';
import { PageHeader } from '../../../shared/ui/page-header';
import { AddressField } from '../../../shared/address-field';
import { FrequentPlaces } from '../../../core/frequent-places';
import { classIcon, classLabel, classHelp, classTip, shownClass } from '../repository-class';
import { FORMAT_FRAGMENT, RemoteScope, scopeEmptyText, scopeNames, scopeSettingOf, scopeWayText } from '../remote-scope';
import { Tooltip } from '../../../shared/ui/tooltip';
import { contentShapeOf } from '../../../views/repositories/content-shape';
import { FilePermissions, NO_FILE_PERMISSIONS, nameOf, parentOf } from './file-paths';
import { RepositoryFile } from './repository-file';
import { RepositoryFiles } from './repository-files';
import { FilesHead } from '../../../views/files/files-head';
import { FILE_LINK_ACT } from '../../../views/acts';
import { FileLinkAct } from '../../file-links/file-link-act';
import { ITEM_SORTS, ItemSort, RepositoryItems } from '../../../views/repositories/repository-items';
import { FormatIconView } from '../../../shared/format-icon';
import { RemoteDownloadCounts, RemoteDownloadsApi } from '../../../api/remote-downloads-api';
import { RemoteDownloads } from '../downloads/remote-downloads';
import { RepositoryTab, RepositoryTabs } from './repository-tabs';
import { RepositoryQuotaNotice } from './repository-quota-notice';
// >>> T-24 upstream
import { UpstreamCatalogue } from '../../../api/upstream-catalogue-api';
import { RemoteUpstream } from '../upstream/remote-upstream';
import { Loading } from '../../../shared/ui/loading';
import { Busy } from '../../../shared/ui/busy';
// <<< T-24 upstream
import { QuaderDialog } from '../../../shared/ui/dialog';
import { firstValueFrom } from 'rxjs';
import { AnsibleUploadData, AnsibleUploadDialog } from './ansible-upload-dialog';
import { NpmUploadData, NpmUploadDialog } from './npm-upload-dialog';
import { NuGetUploadData, NuGetUploadDialog } from './nuget-upload-dialog';
import { DebUploadData, DebUploadDialog } from './deb-upload-dialog';
import { HelmUploadData, HelmUploadDialog } from './helm-upload-dialog';
import { GoUploadData, GoUploadDialog } from './go-upload-dialog';
import { ComposerUploadData, ComposerUploadDialog } from './composer-upload-dialog';
import { HuggingFaceUploadData, HuggingFaceUploadDialog } from './huggingface-upload-dialog';
import { PypiUploadData, PypiUploadDialog } from './pypi-upload-dialog';
import { MavenUploadData, MavenUploadDialog } from './maven-upload-dialog';
import { RpmUploadData, RpmUploadDialog } from './rpm-upload-dialog';
import { PubUploadData, PubUploadDialog } from './pub-upload-dialog';
import { RubygemsUploadData, RubygemsUploadDialog } from './rubygems-upload-dialog';
import { HexUploadData, HexUploadDialog } from './hex-upload-dialog';
import { ApkUploadData, ApkUploadDialog } from './apk-upload-dialog';
import { CondaUploadData, CondaUploadDialog } from './conda-upload-dialog';
import { CranUploadData, CranUploadDialog } from './cran-upload-dialog';
import { VsxUploadData, VsxUploadDialog } from './vsx-upload-dialog';
import { CopyDialog, CopyDialogData, CopyDialogResult } from './copy-dialog';
import { OwnPicture } from '../../../shared/ui/own-picture';
import { TrashApi, TrashSettings } from '../../../api/trash-api';
import { conanAlsoDeleted, deleteFate, trashApplies } from '../trash/trash-model';
import { OllamaRemoteKeyBlock } from '../ollama-remote-key';
import { TerraformSigningKeys } from '../terraform-signing-keys';
import { withoutPackageNames } from '../upstream-model';
import { uploadElsewhere } from './upload-elsewhere';
import { PathName, itemTitle, packageOf } from '../../../shared/folder-names';
import { Sentence } from '../../../shared/sentence';

/**
 * The formats whose page has the screen's upload of a package (R-ANS-061, R-NUGET-006, R-NPM-036, R-DEB-006, R-GO-006, R-MVN-006, R-RPM-026,
 * formats/composer.md R-COMPOSER-025, formats/rubygems.md R-GEMS-011, formats/pub.md R-PUB-025, formats/alpine.md R-APK-022,
 * formats/conda.md R-CONDA-022, formats/cran.md R-CRAN-013, formats/vsx.md R-VSX-029, formats/hex.md R-HEX-011). The formats here are those that declare `formats.ScreenPublisher`, which issues the upload's token (a refdocs test holds it); refdocs reads this
 * set for the generated pages (format-capabilities.md, the manual's formats.md).
 */
const UPLOAD_FORMATS: ReadonlySet<string> = new Set([
  'ansible',
  'nuget',
  'npm',
  'deb',
  'pypi',
  'helm',
  'go',
  'maven',
  'huggingface',
  'rpm',
  'composer',
  'rubygems',
  'pub',
  'apk',
  'conda',
  'cran',
  'vsx',
  'hex',
]);

/** A delete of a folder with more items than this asks for the folder name (R-UI-011). */
export const TYPE_TO_CONFIRM_ABOVE = 100;

/**
 * The page of a repository, `/projects/<project>/repositories/<key>` (R-UI-052, Q-UI-216), and its folders and files,
 * `…/<key>/files/<path…>` (R-UI-010, ADR-203): what the repository holds, in one shell for every format. A package format lists its
 * images or packages and opens their versions in the row, and shows its raw files on demand (**Files** in the header's menu); a
 * generic repository's content is its files. A folder lists its entries, a file shows its facts and its download; upload, new
 * folder and delete are offered where the caller holds the permission (R-UI-011, R-UI-012). The header (Q-UI-307, Q-UI-313,
 * Q-UI-664) leads to **Set up client**, where the client address stands (R-UI-169); the settings are a separate route
 * (`…/settings`).
 */
@Component({
  selector: 'quader-repository-content',
  imports: [Busy, Loading, RepositoryCleanup, Sentence,
    FormatIconView,
    DistributionMark, VisibilityIcon,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    RouterLink,
    ErrorNotice,
    NoAccess,
    AddressField,
    JobProgress,
    OwnPicture,
    PageHeader,
    RepositoryFile,
    RepositoryFiles,
    RepositoryItems,
    ClamavDatabases,
    FilesHead,
    RepositoryTabs,
    RepositoryQuotaNotice,
    RemoteDownloads,
    RemoteUpstream,
    Tooltip,
    FileLinkAct,
    OllamaRemoteKeyBlock,
    TerraformSigningKeys,
    ClientCommand,
  ],
  // Share by link at the end of a file's row of the folder view (R-UI-278, views/acts.ts): offered where a link can exist and the reader
  // may create one, which the constructor keeps in step with the page.
  providers: [RemoteScope, { provide: FILE_LINK_ACT, useFactory: () => ({ component: FileLinkAct, offered: signal(false) }) }, cleanupMarkActs()],
  templateUrl: './repository-content.html',
  styleUrl: './repository-content.scss',
})
export class RepositoryContent {
  private readonly api = inject(RepositoriesApi);
  private readonly files = inject(FilesApi);
  private readonly trash = inject(TrashApi);
  private readonly router = inject(Router);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly frequent = inject(FrequentPlaces);
  private readonly dialog = inject(QuaderDialog);
  private readonly locale = inject(LOCALE_ID);

  /** Route parameters, bound by the router's component input binding. */
  readonly project = input.required<string>();
  readonly key = input.required<string>();
  /** The path after `files` (the matcher of Q-UI-510); undefined on the repository's own address. */
  readonly filePath = input<string | undefined>();
  /** Query parameters (R-UI-003): the filter and the sort of a package format's list. */
  readonly q = input<string | undefined>();
  readonly sort = input<string | undefined>();
  /**
   * The tab of the page, from the route's data: its content, `upstream` or `downloads` of a remote repository (R-CUR-018), or
   * `details` (Q-UI-1067).
   */
  readonly tab = input<RepositoryTab>('content');

  protected readonly ref = computed(() => repoRef(this.project(), this.key()));
  /**
   * Set up client of this repository (R-UI-126); none for a system repository of `upstream` while it answers no client (Q-UI-896),
   * and for `upstream/clamav` while ClamAV definition updates is on (Q-UI-908).
   */
  protected readonly setupLink = computed(() => setupCommands(this.ref(), !this.system()));
  /**
   * A system repository of the project `upstream` (R-REPO-070, R-REPO-075): Quader's own work fills it, no client deploys into it, and
   * no upload, new folder or sentence about what clients fetch or publish is offered (Q-UI-896). A local one (`clamav`) refuses every
   * hand delete (Q-REPO-416).
   */
  protected readonly systemRepo = computed(() => isSystemRepository(this.project(), this.key()));
  /**
   * A system repository that answers no client now (R-UI-193, Q-UI-908): every client's request answers 404, so the page offers no
   * **Set up client**, no download of a file, no address for downloads by path, no address of a file to copy and no install command
   * (Q-UI-898). `upstream/clamav` while ClamAV definition updates is on is none: it answers its clients.
   */
  protected readonly system = systemClosed(() => this.ref());
  /** The ClamAV definitions show their databases with the version in use (R-UI-194). */
  protected readonly clamav = computed(() => this.repository()?.format === CLAMAV_FORMAT);
  protected readonly loaded = resource({
    params: () => this.ref(),
    loader: ({ params }) => this.api.get(params),
  });
  protected readonly formats = resource({ loader: () => this.api.formats() });
  protected readonly repository = computed<Repository | RepositoryConsumerView | undefined>(() => valueOf(this.loaded)?.value);
  /**
   * The failure of the repository's read, kept while its notice reads it again, and the notice's Retry (R-UI-216, Q-UI-1196): the
   * repository, and the page's other reads that failed with it. The formats and the address fail without a notice of their own while
   * the repository's stands; read once and never again, a page that came back after its backend restarted said "not scanned for
   * vulnerabilities" of an npm repository (the reproduction of 2026-11-25).
   */
  protected readonly failure = failureOf(this.loaded, { also: [this.formats] });
  /**
   * The formats' failure where the page states whether its format is scanned (R-UI-216, Q-UI-1196): while the catalog cannot be read,
   * the page cannot know, and says why instead of "not scanned"; it stays until the formats answer, which they do by themselves.
   */
  protected readonly formatsFailure = failureOf(this.formats);
  protected readonly descriptor = computed<FormatDescriptor | undefined>(() =>
    (valueOf(this.formats) ?? []).find((f) => f.name === this.repository()?.format),
  );
  protected readonly levelText = levelName;
  protected readonly classIcon = classIcon;
  protected readonly formatName = computed(() => this.descriptor()?.displayName ?? this.repository()?.format ?? '');
  protected readonly isGeneric = computed(() => this.repository()?.format === 'generic');
  /** A remote of a format without package names: its tab Upstream holds the mode and the path rules alone (Q-UI-2012), its tab Downloads the queue alone (Q-UI-2021). */
  protected readonly byPath = computed(() => withoutPackageNames(this.descriptor()));
  protected readonly scanned = computed(() => this.descriptor()?.vulnerabilityScanning ?? false);
  protected readonly shape = computed(() => contentShapeOf(this.repository()?.format ?? '', this.repository()?.class ?? ''));
  /** The class the header shows: System for a repository of a system-only format (Q-UI-1203), else its class. */
  protected readonly kind = computed(() => {
    const r = this.repository();
    return r ? shownClass(r, valueOf(this.formats)) : 'local';
  });
  protected readonly classText = computed(() => classLabel(this.kind()));
  protected readonly classTip = computed(() => classTip(this.kind()));
  /**
   * The header's sentence is the repository's description as its author wrote it; a system repository's says what it is, and a
   * repository the product declares has the UI's words for it (R-UI-272).
   */
  protected readonly sentenceAsWritten = computed(
    () => !!this.repository()?.description && this.kind() !== 'system' && !wordedByProduct(this.project(), this.key()),
  );
  /** The settings exist for whoever can read the configuration: the capability, or an Owner of the project. */
  protected readonly canConfigure = computed(
    () => this.session.has('repositories:read-config') || this.session.canWriteRepositories(this.project()),
  );
  protected readonly canReadFindings = computed(() => this.session.state() !== 'anonymous');
  /** What the header says about the repository: its description, or what it is. */
  protected readonly sentence = computed(() => {
    const r = this.repository();
    if (!r) return '';
    // A repository of a system-only format says that the installation fills it (Q-UI-1203): its description is the product's, the
    // format's name, which the badge beside it shows.
    if (this.kind() === 'system') return classHelp('system');
    const description = repositoryDescription(this.project(), this.key(), r.description);
    if (description) return description;
    switch (r.class) {
      case 'remote':
        return $localize`:@@repo.content.sentence.remote:A cache of another registry. It lists what clients have fetched through it.`;
      case 'virtual':
        return $localize`:@@repo.content.sentence.virtual:Combines other repositories behind one address. It lists what they resolve to.`;
      default:
        return $localize`:@@repo.content.sentence.local2:Holds what is published to it.`;
    }
  });
  /** The members a virtual repository resolves from, in order; only the full document has them. */
  protected readonly members = computed<readonly string[]>(() => {
    const r = this.repository();
    return r && !isConsumerView(r) && r.class === 'virtual' ? (r.virtual?.members ?? []) : [];
  });
  private readonly remoteScope = inject(RemoteScope);
  protected readonly formatFragment = FORMAT_FRAGMENT;
  /** The virtual repository whose setting names nothing of its remote members, if it has any (Q-UI-128540); only the full document tells. */
  private readonly scopeRead = resource({
    params: () => {
      const r = this.repository();
      if (!r || isConsumerView(r) || r.class !== 'virtual' || scopeSettingOf(r.format) === null) return undefined;
      return scopeNames(r.format, (r as Readonly<Record<string, unknown>>)[r.format]).length === 0 ? r : undefined;
    },
    // Who may not list the project's repositories is not told; the page's own reads show their failure.
    loader: ({ params }) => this.remoteScope.hasRemote(params).catch(() => false),
  });
  protected readonly scopeEmpty = computed(() => {
    const r = this.repository();
    return r && valueOf(this.scopeRead) === true ? { text: scopeEmptyText(r.format), way: scopeWayText(r.format) } : null;
  });
  /** The address of a remote's upstream; only the full document has it. */
  protected readonly upstream = computed<string | null>(() => {
    const r = this.repository();
    return r && !isConsumerView(r) && r.class === 'remote' ? (r.remote?.url ?? null) : null;
  });
  /**
   * The name of the format's upstream preset whose address the remote has ("Docker Hub"), for the tab Downloads' failure of a bulk in
   * words (Q-CUR-168); null for an upstream that is no preset's, and for a reader without the full document.
   */
  protected readonly upstreamName = computed<string | null>(() => {
    const url = this.upstream();
    if (!url) return null;
    const same = (a: string): boolean => a.replace(/(?<!\/)\/+$/, '').toLowerCase() === url.replace(/(?<!\/)\/+$/, '').toLowerCase();
    return this.descriptor()?.upstreamPresets.find((p) => same(p.url))?.displayName ?? null;
  });
  /** The repository is disabled: the full document and the reader's view say so alike (R-REPO-010), so every reader's page knows it. */
  protected readonly disabled = computed(() => this.repository()?.disabled ?? false);
  private readonly upstreamApi = inject(UpstreamApi);
  private readonly remoteDownloads = inject(RemoteDownloadsApi);
  /**
   * Whether a disabled repository of the project `upstream` is retired (R-UI-190, Q-REPO-376), read for who reads every repository's
   * configuration as its settings page reads it (R-REPO-073); its badge says **No longer offered** in place of **Disabled**, with the
   * sentence under the header. Any other caller learns only that it is off (Q-UI-840); a failed read leaves the badge **Disabled**.
   */
  private readonly retiredRead = resource({
    params: () =>
      this.disabled() && isUpstreamProject(this.project()) && this.session.has('repositories:read-config') ? this.key() : undefined,
    loader: async ({ params }): Promise<boolean> => {
      try {
        return (await this.upstreamApi.get(params)).value.state === 'retired';
      } catch {
        return false;
      }
    },
  });
  protected readonly retired = computed(() => this.disabled() && valueOf(this.retiredRead) === true);
  protected readonly retiredBadge = stateBadge('retired');
  protected readonly retiredText = retiredSentence();

  // ---- The tabs (R-UI-052; remote-curation.md R-CUR-018, Q-CUR-1, Q-CUR-150; Q-UI-1067) ----

  /**
   * A remote repository's page has the tabs **Upstream** and **Downloads** beside its content. The catalogue and the queue answer a
   * signed-in reader only, so a visitor without a session has neither; a local or virtual repository has neither. An unlisted remote
   * has them for a reader whom its lists answer (formats/generic.md R-GENERIC-018), once the queue has answered.
   */
  protected readonly remoteTabs = computed(() => this.signedInAtRemote() && (!this.repository()?.unlisted || valueOf(this.unlistedQueue)?.shown === true));
  private readonly signedInAtRemote = computed(() => this.repository()?.class === 'remote' && this.session.state() === 'authenticated');
  /**
   * One row of an unlisted remote's queue: `404` says that this reader reads the repository by its level alone, whom neither the queue
   * nor the catalogue lists anything (remote-curation.md R-CUR-005). Any other failure is none about the reader, and the tabs stand.
   */
  protected readonly unlistedQueue = resource({
    params: () => (this.signedInAtRemote() && this.repository()?.unlisted ? this.ref() : undefined),
    loader: async ({ params }): Promise<{ shown: boolean; counts: RemoteDownloadCounts | null }> => {
      try {
        return { shown: true, counts: (await this.remoteDownloads.list(params, {}, null, 1)).counts };
      } catch (e) {
        return { shown: asApiError(e).status !== 404, counts: null };
      }
    },
  });
  /**
   * The tab **Details**, the last (Q-UI-1067): where the repository has a further address, an upstream or members for this reader.
   * Without them there is no tab, and the content alone has no strip, for one tab is no strip (Q-UI-652).
   */
  protected readonly hasDetails = computed(
    () => !!this.upstream() || this.members().length > 0 || this.otherAddresses().length > 0 || this.terraformKeys(),
  );
  /**
   * The signing keys of a local Terraform repository (formats/terraform.md R-TF-008, R-TF-013), on the tab **Details** for every reader:
   * the API answers them to `read`.
   */
  protected readonly terraformKeys = computed(() => {
    const r = this.repository();
    return r?.format === 'terraform' && r.class === 'local';
  });
  /**
   * The upstream of an Ollama remote, whose own key stands on the tab **Details** with where it is added there (formats/ollama.md
   * R-OLL-011), for a reader who sees the upstream: the one who adds the key there. Null for every other repository and reader.
   */
  protected readonly ollamaRemote = computed(() => (this.repository()?.format === 'ollama' ? this.upstream() : null));
  /**
   * The host the endpoint of the page binds to the repository, where clients read it at the root (R-EP-006): the repository's read
   * names it (formats/terraform.md R-TF-013, Q-REPO-533). A Terraform repository without one says so, for its modules and providers are
   * installed only through a bound host (R-TF-002).
   */
  protected readonly boundHost = computed(() => this.repository()?.boundHost ?? null);
  protected readonly boundHostTip = $localize`:@@repo.badge.bound-host.tip:Bound host: clients read this repository at the root of this host, without its project and key in the address.`;
  protected readonly noHostTip = $localize`:@@repo.badge.no-host.tip:Terraform and OpenTofu read a registry only at the root of a host. An operator binds a host to this repository in the installation's endpoints; publishing works without one.`;
  /**
   * The tab **Cleanup** (storage.md R-STOR-037, the owner's #82): a local or remote repository that is no system repository of
   * `upstream` (the product cleans those, `cleanup.Eligible`), for a holder of `manage`, who reads its rules.
   */
  private readonly manages = resource({
    params: () => (this.session.state() === 'authenticated' ? this.ref() : null),
    loader: async ({ params }) => {
      if (!params) return false;
      try {
        const [manage] = await this.session.check([{ repository: params, action: 'manage' }]);
        return !!manage;
      } catch {
        return false;
      }
    },
  });
  /**
   * **Trash can** in the header's menu (R-UI-014, Q-UI-516): a local repository that is no system repository, for whoever sees deletions
   * there, a holder of `deploy` or `manage` (the visibility rule of R-STOR-022). A plain reader never sees it.
   */
  private readonly seesTrash = resource({
    params: () => {
      const r = this.repository();
      return this.session.state() === 'authenticated' && r?.class === 'local' && !this.systemRepo() ? this.ref() : null;
    },
    loader: async ({ params }) => {
      if (!params) return false;
      try {
        const [deploy, manage] = await this.session.check([
          { repository: params, action: 'deploy' },
          { repository: params, action: 'manage' },
        ]);
        return !!deploy || !!manage;
      } catch {
        return false;
      }
    },
  });
  protected readonly trashOffered = computed(() => valueOf(this.seesTrash) ?? false);
  /** Whether the panel of the Terraform signing keys offers their rotation (formats/terraform.md R-TF-021): the holder of `manage`. */
  protected readonly managesKeys = computed(() => valueOf(this.manages) ?? false);
  protected readonly cleanupTab = computed(() => {
    const r = this.repository();
    return !!r && (r.class === 'local' || r.class === 'remote') && !this.systemRepo() && (valueOf(this.manages) ?? false);
  });
  /** The strip: two tabs or more. */
  protected readonly tabStrip = computed(() => this.remoteTabs() || this.hasDetails() || this.cleanupTab());
  /**
   * Whether the page knows that it has no Details: which of the repository's addresses stands there follows from the catalog, which may
   * answer after the repository.
   */
  private readonly detailsKnown = computed(() => !!this.repository() && !this.formats.isLoading());
  /** The action a client's fill needs here: the full document has it, a reader's view does not (then `read`, the default). */
  protected readonly fillAction = computed<'read' | 'deploy'>(() => {
    const r = this.repository();
    return r && !isConsumerView(r) && r.class === 'remote' ? (r.remote?.cacheFillAction ?? 'read') : 'read';
  });
  /** The queue's counts as the tab Downloads read them last, for the strip's label. */
  protected readonly queueCounts = signal<RemoteDownloadCounts | null>(null);
  /** The counts the strip is given: the open tab's; on another tab of an unlisted remote those the page asked for, until a tab read newer. */
  protected readonly stripCounts = computed(() => {
    const asked = this.queueCounts() === null ? (valueOf(this.unlistedQueue)?.counts ?? null) : null;
    const tab = this.currentTab();
    return tab === 'downloads' || tab === 'upstream' ? (this.queueCounts() ?? asked) : asked;
  });
  /** The open requests as the tab Upstream read them last (null for a caller who may not answer them), for the strip's label. */
  protected readonly requestCount = signal<number | null | undefined>(undefined);

  /** The tab the strip marks: the content's for a folder or a file too. */
  protected readonly currentTab = computed<RepositoryTab>(() => {
    const v = this.view();
    return v === 'downloads' || v === 'upstream' || v === 'details' || v === 'cleanup' ? v : 'content';
  });

  protected upstreamRead(caps: UpstreamCatalogue): void {
    this.requestCount.set(caps.openRequests);
    this.queueCounts.set({ ...caps.queue });
  }

  /**
   * The address for downloads by path (R-REPO-002, R-API-025), the one of the raw files in the server's `addresses`, on the host that
   * serves files (endpoints.md Q-EP-65420); empty where the server names none.
   */
  protected readonly filesAddress = computed(() => this.repository()?.addresses?.find(isFilesUrl) ?? '');
  /**
   * The address of the format's protocol is Set up client's (R-UI-169), which does not show the one for downloads by path where the two
   * differ; it stands here with that label, so that no field stands without a name (Q-UI-320).
   */
  protected readonly otherAddresses = computed(() => {
    const value = this.filesAddress();
    const template = this.descriptor()?.protocolBasePath;
    // A system repository and a disabled one answer every download by path 404: no address of it is offered (Q-UI-898, Q-UI-965).
    if (!value || !template || isFilesAddress(template) || this.system() || this.disabled()) return [];
    const label = $localize`:@@repo.content.files-address:Address for downloads by path (curl, wget)`;
    return [{ value, label, copyLabel: $localize`:@@repo.content.copy-files-address:Copy address for downloads by path` }];
  });
  protected readonly actionsLabel = $localize`:@@repo.content.more:More actions`;

  protected readonly filter = computed(() => this.q() ?? '');
  protected readonly order = computed<ItemSort>(() => knownSort(this.sort(), ITEM_SORTS) ?? 'name');

  // ---- The files (R-UI-010, Q-UI-510, Q-UI-511) ----

  /** The page shows files: a generic repository always, a package format below `files` (Q-UI-511). */
  protected readonly showsFiles = computed(() => this.filePath() !== undefined || this.isGeneric());
  /** The folder or file of the page; '' is the root of the repository. */
  protected readonly path = computed(() => (this.filePath() ?? '').split('/').filter((s) => s !== '').join('/'));
  /** **Files** in the header's menu: every package format; a generic repository's page is its files (Q-UI-511). */
  protected readonly offersFiles = computed(() => {
    const r = this.repository();
    return !!r && r.format !== 'generic';
  });
  /** The item at the path, once: it says whether the page is a folder or a file. */
  protected readonly itemRead = resource<Item | undefined, { repo: string; path: string } | null>({
    params: () => (this.showsFiles() && this.path() !== '' ? { repo: this.ref(), path: this.path() } : null),
    loader: async ({ params }) => (params ? this.files.item(params.repo, params.path) : undefined),
  });
  protected readonly item = computed(() => valueOf(this.itemRead) ?? null);
  protected readonly itemFailure = failureOf(this.itemRead);
  /**
   * What the folders on the path whose names are hashes are known by (R-UI-283, Q-UI-143390), as the last item read says it: a step into
   * a folder below keeps the names of those above while it loads.
   */
  protected readonly pathNames = linkedSignal<Item | null, readonly PathName[]>({
    source: () => this.item(),
    computation: (item, previous) => (item ? (item.pathNames ?? []) : (previous?.value ?? [])),
  });
  /** The title of the page's folder or file in a question, where its path holds a hash; undefined where its own name does. */
  protected readonly title = computed(() => {
    const item = this.item();
    const format = this.repository()?.format ?? 'generic';
    return item && packageOf(item.path, format, item.pathNames) !== null ? itemTitle(item, format) : undefined;
  });
  /**
   * The sentence of a path in the page's address that no repository can hold (`400 invalid_path`, R-STOR-016) in place of the code's,
   * which speaks of a path being typed: the path came with the address. The notice offers no Retry for it (Q-UI-2409, Q-UI-2410).
   */
  protected itemRefusal(e: ApiError): string | null {
    return e.code === 'invalid_path'
      ? $localize`:@@repo.item.invalid-path:The address of this page names no file or folder: its path is not one a repository can hold. Open the repository's files and choose one.`
      : null;
  }
  /** A refused read of the repository or of its path shows the no-access state, not a failure (R-UI-003, Q-UI-1812). */
  protected readonly noAccess = isNoAccess;
  /**
   * The no-access state's entry into **Explain access** for a reader who may explain (Q-UI-1813): the reader's own account asked to read
   * the repository, or the path the page names.
   */
  protected readonly explainOwn = computed(() =>
    ownExplainLink(this.session, { repository: this.ref(), action: 'read', ...(this.path() ? { path: this.path() } : {}) }),
  );
  /** What the page shows below the header: the packages, a folder, a file, or nothing yet. */
  protected readonly view = computed<'items' | 'folder' | 'file' | 'loading' | 'downloads' | 'upstream' | 'details' | 'cleanup'>(() => {
    if (this.tab() === 'cleanup') return 'cleanup';
    if (this.tab() === 'downloads') return 'downloads';
    if (this.tab() === 'upstream') return 'upstream';
    if (this.tab() === 'details') return 'details';
    if (!this.showsFiles()) return 'items';
    if (this.path() === '') return 'folder';
    const item = this.item();
    if (!item || item.path !== this.path()) return 'loading';
    return item.kind === 'file' ? 'file' : 'folder';
  });
  /** The root of the files: the repository's own address for a generic repository, `files` for a package format. */
  protected readonly filesRoot = computed(() =>
    this.isGeneric() ? ['/projects', this.project(), 'repositories', this.key()] : filesCommands(this.ref()),
  );

  /**
   * What the caller may do at the path (R-UI-005): one batched check, cached by the session for 60 seconds. The list of a package
   * format asks it at the repository's root, for the words of its empty state (`fill`).
   */
  protected readonly allowed = resource({
    params: () => (this.repository() ? { repo: this.ref(), path: this.showsFiles() ? this.path() : '' } : null),
    loader: async ({ params }): Promise<FilePermissions> => {
      if (!params || this.session.state() !== 'authenticated') return NO_FILE_PERMISSIONS;
      const at = { repository: params.repo, ...(params.path ? { path: params.path } : {}) };
      const [deploy, overwrite, del] = await this.session.check([
        { ...at, action: 'deploy' },
        { ...at, action: 'overwrite' },
        { ...at, action: 'delete' },
      ]);
      return { deploy: !!deploy, overwrite: !!overwrite, delete: !!del };
    },
  });
  /**
   * The operations offered (R-UI-011, Q-UI-512): uploads and new folders in a local repository of a format served below the
   * files path (R-API-025) for a holder of `deploy`; deletes for a holder of `delete`, never in a virtual repository (it holds no
   * items) and never of the root. A disabled repository offers none of them; a system repository no upload, which the server
   * refuses there (R-REPO-075), and the deletes the management API admits.
   */
  protected readonly permissions = computed<FilePermissions>(() => {
    const r = this.repository();
    const can = valueOf(this.allowed) ?? NO_FILE_PERMISSIONS;
    if (!r || this.disabled()) return NO_FILE_PERMISSIONS;
    const uploads = r.class === 'local' && isFilesAddress(this.descriptor()?.protocolBasePath ?? '') && !this.systemRepo();
    return {
      deploy: can.deploy && uploads,
      overwrite: can.overwrite && uploads,
      delete: can.delete && r.class !== 'virtual' && this.path() !== '' && !(this.systemRepo() && r.class === 'local'),
    };
  });

  /**
   * What the empty state says fills the repository (R-UI-144, Q-UI-555): **Set up client** stands once, in the header, and the
   * empty state says in a sentence what to do and who does it. A caller who may deploy here is told to publish; anyone else who
   * does; a remote repository fills by every client's fetches; a disabled one says only that it is empty.
   */
  protected readonly fill = computed<'publisher' | 'other' | 'none'>(() => {
    // A system repository is filled by Quader's own work, not by a client the header could set up (Q-UI-896).
    if (this.disabled() || this.systemRepo()) return 'none';
    return valueOf(this.allowed)?.deploy ? 'publisher' : 'other';
  });

  /** Whether this reader may upload into the repository from the screen, whichever host takes it. */
  private readonly mayUpload = computed(() => {
    const r = this.repository();
    return (
      !!r && UPLOAD_FORMATS.has(r.format) && r.class !== 'remote' && !this.disabled() && !this.systemRepo() && valueOf(this.allowed)?.deploy === true
    );
  });

  /**
   * The sentence in the upload's place on a host that does not take it (Q-EP-25990), for the readers the upload has; else null, and
   * undefined until the formats are read.
   */
  protected readonly uploadElsewhere = computed(() =>
    this.mayUpload() ? uploadElsewhere(this.formats, this.repository()?.format, this.locale) : null,
  );

  /**
   * **Upload collection** in the toolbar of the collections (R-ANS-061, Q-UI-1320), **Upload package** in a NuGet, npm, Debian, PyPI or Maven
   * repository's (R-NUGET-006, Q-UI-1364; R-NPM-036, Q-UI-1879; R-DEB-006, Q-DEB-152; R-PYPI-011; R-MVN-006), **Upload chart** in a Helm
   * repository's (formats/helm.md R-HELM-011), **Upload module** in a Go repository's (formats/go.md R-GO-006), **Upload files** in a Hugging
   * Face repository's (formats/huggingface.md R-HF-037) and **Upload package** in a Composer repository's (formats/composer.md R-COMPOSER-025) and
   * a Dart and Flutter repository's (formats/pub.md R-PUB-025), an Alpine (apk) one's (formats/alpine.md R-APK-022), a Conda one's
   * (formats/conda.md R-CONDA-022) and a CRAN one's (formats/cran.md R-CRAN-013), and **Upload extension** in a VS Code extension repository's
   * (formats/vsx.md R-VSX-029), where a generic repository's folder has **Upload files**: a repository of these formats that takes a publish, local or virtual (the decision point refuses the deploy of a virtual one without
   * a deployment target), for a caller who may deploy there; none in a disabled repository or a system one, none on a host that
   * does not take the format's publish, where `uploadElsewhere` stands in its place, and none until the page has read whether it does
   * (R-EP-005, Q-EP-25990).
   */
  protected readonly collectionUpload = computed(() => {
    const r = this.repository();
    if (!r || !this.mayUpload() || this.uploadElsewhere() !== null) return null;
    return r.format === 'ansible'
      ? { label: $localize`:@@repo.content.upload-collection:Upload collection`, icon: 'upload' }
      : r.format === 'helm'
        ? { label: $localize`:@@repo.content.upload-chart:Upload chart`, icon: 'upload' }
        : r.format === 'go'
          ? { label: $localize`:@@repo.content.upload-module:Upload module`, icon: 'upload' }
          : r.format === 'huggingface'
            ? { label: $localize`:@@repo.content.upload-model-files:Upload files`, icon: 'upload' }
            : r.format === 'rubygems'
              ? { label: $localize`:@@repo.content.upload-gem:Upload gem`, icon: 'upload' }
              : r.format === 'vsx'
                ? { label: $localize`:@@repo.content.upload-extension:Upload extension`, icon: 'upload' }
                : { label: $localize`:@@repo.content.upload-package:Upload package`, icon: 'upload' };
  });

  /**
   * A Cargo repository's `cargo publish` line where another format offers its upload (formats/cargo.md R-CARGO-010, R-CARGO-023,
   * Q-UI-2351): only Cargo's publish writes a crate's index line, so the screen uploads nothing and shows the command, the server's publish
   * snippet without a credential, for the same readers an upload would have: a caller who may deploy to a local or a virtual repository
   * that is neither disabled nor a system one. The repository's qualified name; null where no line stands.
   */
  protected readonly cargoPublish = computed(() => {
    const r = this.repository();
    if (!r || r.format !== 'cargo' || r.class === 'remote' || this.disabled() || this.systemRepo() || !valueOf(this.allowed)?.deploy) return null;
    return this.ref();
  });
  /**
   * A RubyGems repository's `gem push` line beside its **Upload gem** (formats/rubygems.md R-GEMS-024): the server's publish snippet without
   * a credential, for the readers the upload has. The repository's qualified name; null where no line stands.
   */
  protected readonly gemPush = computed(() => (this.repository()?.format === 'rubygems' && this.collectionUpload() ? this.ref() : null));
  protected readonly gemPushLabel = $localize`:@@repo.content.gem-push:Push command`;
  protected readonly gemPushCopy = $localize`:@@repo.content.gem-push-copy:Copy the push command`;
  /**
   * A VS Code extension repository's `ovsx publish` lines beside its **Upload extension** (formats/vsx.md R-VSX-034): the server's publish
   * snippet, which reads the token from the environment, for the readers the upload has.
   */
  protected readonly vsxPublish = computed(() => (this.repository()?.format === 'vsx' && this.collectionUpload() ? this.ref() : null));
  /**
   * A Dart and Flutter repository's publish beside its **Upload package** (formats/pub.md R-PUB-025): the pubspec's `publish_to` line and
   * `dart pub publish`, the server's snippets without a credential, for the readers the upload has.
   */
  protected readonly pubPublish = computed(() => (this.repository()?.format === 'pub' && this.collectionUpload() ? this.ref() : null));
  /**
   * A Hex repository's `mix hex.publish` beside its **Upload package** (formats/hex.md R-HEX-023): the server's publish snippet, whose
   * token line a page without a credential does not get, for the readers the upload has.
   */
  protected readonly hexPublish = computed(() => (this.repository()?.format === 'hex' && this.collectionUpload() ? this.ref() : null));
  protected readonly pubPublishToLabel = $localize`:@@repo.content.pub-publish-to:Line for pubspec.yaml`;
  protected readonly pubPublishToCopy = $localize`:@@repo.content.pub-publish-to-copy:Copy the line for pubspec.yaml`;
  protected readonly cargoPublishLabel = $localize`:@@repo.content.cargo-publish:Publish command`;
  protected readonly cargoPublishCopy = $localize`:@@repo.content.cargo-publish-copy:Copy the publish command`;

  /**
   * Opens the format's upload for this repository: Upload collection (R-ANS-061), NuGet's Upload package (R-NUGET-006, Q-UI-1364) or
   * npm's (R-NPM-036, Q-UI-1879), Debian's (R-DEB-006, Q-DEB-152), PyPI's (R-PYPI-011) or Maven's (R-MVN-006), Upload chart (R-HELM-011)
   * Upload module (R-GO-006), a Hugging Face repository's Upload files (R-HF-037), a Composer repository's Upload package (R-COMPOSER-025)
   * a Dart and Flutter repository's (formats/pub.md R-PUB-025), an apk one's (R-APK-022), a Conda one's (R-CONDA-022) or a CRAN one's
   * (R-CRAN-013), Upload gem (formats/rubygems.md R-GEMS-011), Upload extension (formats/vsx.md R-VSX-029) or a Hex repository's Upload package (formats/hex.md R-HEX-011); a package published there reads the list again (R-UI-213).
   */
  protected async uploadCollection(): Promise<void> {
    const size = { width: '40rem', maxWidth: '95vw' };
    const format = this.repository()?.format;
    const closed =
      format === 'nuget'
        ? this.dialog.open<NuGetUploadDialog, NuGetUploadData, boolean>(NuGetUploadDialog, { data: { repository: this.ref() }, ...size }).closed
        : format === 'npm'
          ? this.dialog.open<NpmUploadDialog, NpmUploadData, boolean>(NpmUploadDialog, { data: { repository: this.ref() }, ...size }).closed
          : format === 'deb'
            ? this.dialog.open<DebUploadDialog, DebUploadData, boolean>(DebUploadDialog, { data: { repository: this.ref() }, ...size }).closed
            : format === 'rpm'
              ? this.dialog.open<RpmUploadDialog, RpmUploadData, boolean>(RpmUploadDialog, { data: { repository: this.ref() }, ...size }).closed
              : format === 'pypi'
                ? this.dialog.open<PypiUploadDialog, PypiUploadData, boolean>(PypiUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                : format === 'helm'
                  ? this.dialog.open<HelmUploadDialog, HelmUploadData, boolean>(HelmUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                  : format === 'go'
                    ? this.dialog.open<GoUploadDialog, GoUploadData, boolean>(GoUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                    : format === 'composer'
                      ? this.dialog.open<ComposerUploadDialog, ComposerUploadData, boolean>(ComposerUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                    : format === 'maven'
                      ? this.dialog.open<MavenUploadDialog, MavenUploadData, boolean>(MavenUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                      : format === 'huggingface'
                        ? this.dialog.open<HuggingFaceUploadDialog, HuggingFaceUploadData, boolean>(HuggingFaceUploadDialog, { data: { repository: this.ref() }, ...size })
                            .closed
                        : format === 'pub'
                          ? this.dialog.open<PubUploadDialog, PubUploadData, boolean>(PubUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                        : format === 'apk'
                          ? this.dialog.open<ApkUploadDialog, ApkUploadData, boolean>(ApkUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                        : format === 'conda'
                          ? this.dialog.open<CondaUploadDialog, CondaUploadData, boolean>(CondaUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                        : format === 'cran'
                          ? this.dialog.open<CranUploadDialog, CranUploadData, boolean>(CranUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                        : format === 'vsx'
                          ? this.dialog.open<VsxUploadDialog, VsxUploadData, boolean>(VsxUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                        : format === 'rubygems'
                          ? this.dialog.open<RubygemsUploadDialog, RubygemsUploadData, boolean>(RubygemsUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                        : format === 'hex'
                          ? this.dialog.open<HexUploadDialog, HexUploadData, boolean>(HexUploadDialog, { data: { repository: this.ref() }, ...size }).closed
                          : this.dialog.open<AnsibleUploadDialog, AnsibleUploadData, boolean>(AnsibleUploadDialog, { data: { repositories: [this.ref()] }, ...size }).closed;
    if (await firstValueFrom(closed)) this.revision.update((n) => n + 1);
  }

  /**
   * **Copy to…** of a file or a folder below the root (R-UI-011, R-UI-013): for a signed-in reader of a local repository or a remote's
   * cache that is neither disabled nor a system repository, and not for a file a claim keeps, which no copy reads (Q-REPO-739); whether a
   * target exists the dialog finds out, by the caller's `deploy`.
   * **Move to…** where the caller may also delete here, in a local repository only (R-STOR-019).
   */
  protected readonly copyable = computed(() => {
    const r = this.repository();
    return (
      !!r &&
      this.session.state() === 'authenticated' &&
      r.class !== 'virtual' &&
      !this.disabled() &&
      !this.systemRepo() &&
      this.path() !== '' &&
      !this.item()?.notServed
    );
  });
  protected readonly movable = computed(() => this.copyable() && this.repository()?.class === 'local' && this.permissions().delete);
  protected readonly fileActionsLabel = $localize`:@@files.file-actions:More actions for this file`;

  /**
   * Opens the copy and move dialog for the page's file or folder (R-UI-013). A copy that ran says where it went, a move leads to the
   * folder above as a delete does; a run whose refusals the dialog showed says no more; the list reloads in every case.
   */
  protected async copy(move: boolean): Promise<void> {
    const r = this.repository();
    const path = this.path();
    if (!r || path === '') return;
    const data: CopyDialogData = { source: { kind: 'path', repository: this.ref(), format: r.format, path, label: this.item()?.label, title: this.title() }, move };
    const ref = this.dialog.open<CopyDialog, CopyDialogData, CopyDialogResult>(CopyDialog, { data, width: '40rem' });
    const done = await firstValueFrom(ref.closed);
    if (!done?.changed) return;
    const to = `${done.target}/${done.targetPath}`;
    if (done.pending) {
      this.notifier.status($localize`:@@files.copy.pending:The operation goes on in the background.`);
    } else if (!done.reported && move) {
      this.notifier.status($localize`:@@files.moved:${path}:path: moved to ${to}:target:.`);
      await this.router.navigate(this.folderCommands(parentOf(path)));
    } else if (!done.reported) {
      this.notifier.status($localize`:@@files.copied:${path}:path: copied to ${to}:target:.`);
    }
    this.revision.update((n) => n + 1);
  }

  /** A delete that runs as a job (R-UI-042), and the folder whose list reloads when it has ended. */
  protected readonly deletion = signal<{ readonly job: JobReference; readonly path: string } | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);
  /** Counts the changes the folder list did not make itself (a delete job that ended): the list reloads on each. */
  protected readonly revision = signal(0);
  protected readonly deleteProgress = $localize`:@@files.delete.progress:Deleting items`;

  /**
   * Whether the reader may share a stored file of this repository by link (R-UI-278, storage.md R-STOR-112): a local repository's file
   * that is no image's (Q-STOR-538), not of a system repository or a disabled one, for a holder of `deploy` here.
   */
  protected readonly linkable = computed(() => {
    const r = this.repository();
    return (
      !!r && r.class === 'local' && r.format !== 'oci' && !this.systemRepo() && !this.disabled() && (valueOf(this.allowed)?.deploy ?? false)
    );
  });
  private readonly linkSlot = inject(FILE_LINK_ACT);

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // The delete of the page's file or folder, opened for the assistant as by its button (R-AGENT-011).
    forms.registerOpener(
      'deleteItem',
      () =>
        this.permissions().delete && this.path() !== '' && this.item()
          ? void this.remove()
          : 'The delete opens on the page of a file or a folder the caller may delete: open that page first.',
      destroyed,
    );
    effect(() => (this.linkSlot.offered as WritableSignal<boolean>).set(this.linkable()));
    // The visit counts once the server answered with the repository; one in deletion, and one this page does not find, is no
    // place to go back to (R-UI-096, R-UI-167).
    effect(() => {
      const project = this.project();
      const key = this.key();
      const found = this.repository();
      const missing = this.failure()?.status === 404;
      untracked(() => {
        if (missing) this.frequent.forgetRepository(project, key);
        else if (found && (isConsumerView(found) || found.lifecycle !== 'deleting')) this.frequent.visitRepository(project, key);
      });
    });
    effect(() => {
      this.path();
      untracked(() => this.actionFailure.set(null));
    });
    // The address of the tab Downloads or Upstream of a repository that has none (a local or virtual one, or a visitor without a
    // session, or an unlisted remote whose queue does not answer this reader) leads to its content.
    effect(() => {
      const known = this.session.state() === 'authenticated' || this.session.state() === 'anonymous';
      // A route without the data `tab` (a folder, a file) binds no tab: only the two tabs of a remote lead away.
      const tab = this.tab();
      if ((tab !== 'downloads' && tab !== 'upstream') || !this.repository() || !known || this.unlistedQueue.isLoading() || this.remoteTabs()) return;
      untracked(() => void this.router.navigate(['/projects', this.project(), 'repositories', this.key()], { replaceUrl: true }));
    });
    // The address of the tab Cleanup of a repository without it for this reader (a virtual or system repository, no manage) leads to
    // its content, once the check answered.
    effect(() => {
      if (this.tab() !== 'cleanup' || !this.repository() || this.manages.isLoading() || this.cleanupTab()) return;
      untracked(() => void this.router.navigate(['/projects', this.project(), 'repositories', this.key()], { replaceUrl: true }));
    });
    // The address of the tab Details of a repository that has none for this reader leads to its content (Q-UI-1067).
    effect(() => {
      if (this.tab() !== 'details' || !this.detailsKnown() || this.hasDetails()) return;
      untracked(() => void this.router.navigate(['/projects', this.project(), 'repositories', this.key()], { replaceUrl: true }));
    });
  }

  /** A remote in mode mirror, as a reader of its settings sees it; the reduced view of a consumer carries no mode. */
  protected mirrored(): boolean {
    return isMirror(this.repository());
  }

  protected settingsLink(): string[] {
    return ['/projects', this.project(), 'repositories', this.key(), 'settings'];
  }

  protected setFilter(q: string): void {
    this.navigate({ q: q || null });
  }

  protected setSort(sort: ItemSort): void {
    this.navigate({ sort: sort === 'name' ? null : sort });
  }

  private navigate(change: Readonly<Record<string, string | null>>): void {
    void this.router.navigate([], { queryParams: change, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /**
   * Deletes the folder or the file of the page after a confirmation that names it (R-UI-011): a folder says how many items it
   * holds, and above 100 the folder's name is typed. The page then shows the folder above; a delete that runs as a job shows its
   * progress there, and the list reloads when it has ended.
   */
  protected async remove(): Promise<void> {
    const repo = this.ref();
    const path = this.path();
    const item = this.item();
    if (!item || path === '') return;
    // Never by a hash: what a file is built for (Q-UI-2625), what a folder holds (Q-UI-143390).
    const format = this.repository()?.format ?? 'generic';
    const shown = itemTitle(item, format);
    this.actionFailure.set(null);
    const lines: string[] = [];
    let typeToConfirm: string | undefined;
    let trash: TrashSettings | null;
    try {
      // Where the deletion goes (R-UI-014, Q-UI-2076): a local repository's trash can while it is on, else away for good.
      trash = this.repository()?.class === 'local' ? await this.trash.settings() : null;
      if (!trashApplies(trash, this.repository()?.class)) trash = null;
    } catch (e) {
      this.actionFailure.set(asApiError(e));
      return;
    }
    if (item.kind === 'folder') {
      try {
        const { count, capped } = await this.files.countBelow(repo, path, TYPE_TO_CONFIRM_ABOVE);
        lines.push(
          capped
            ? $localize`:@@files.delete.folder-many-count:The folder holds more than ${TYPE_TO_CONFIRM_ABOVE}:limit:\u00a0items.`
            : count === 1
              ? $localize`:@@files.delete.folder-one-count:The folder holds 1\u00a0item.`
              : $localize`:@@files.delete.folder-count:The folder holds ${count}:count:\u00a0items.`,
        );
        lines.push(deleteFate(count === 1 && !capped ? 'item' : 'items', trash));
        if (capped) typeToConfirm = packageOf(path, format, item.pathNames) ?? nameOf(path);
      } catch (e) {
        this.actionFailure.set(asApiError(e));
        return;
      }
    } else {
      lines.push(deleteFate('file', trash));
    }
    const also = this.repository()?.format === 'conan' && this.repository()?.class === 'local' ? conanAlsoDeleted(path) : null;
    if (also) lines.push(also);
    // A mirror's next pass fetches again what its settings cover (R-REPO-050): the question says so, and where to keep it out.
    const mirrored = this.mirrored();
    if (mirrored) {
      lines.push(
        $localize`:@@files.delete.mirror:This repository mirrors its upstream: the mirror's next pass fetches again what it covers. To keep it out, narrow what the mirror covers.`,
      );
    }
    const answer = await this.confirm.ask({
      agentForm: 'deleteItem',
      title: $localize`:@@files.delete.title:Delete ${shown}:path:?`,
      lines,
      confirmLabel: $localize`:@@files.delete.confirm:Delete`,
      typeToConfirm,
      ...(mirrored && {
        link: { text: $localize`:@@files.delete.mirror-settings:Change what the mirror covers`, commands: this.settingsLink(), fragment: 'mirror' },
      }),
    });
    if (answer === null) return;
    try {
      const outcome = await this.files.deleteItem(repo, path, newIdempotencyKey());
      const parent = parentOf(path);
      if (!outcome.done) this.deletion.set({ job: outcome.job, path: shown });
      else this.notifier.status($localize`:@@files.deleted:${shown}:path: deleted.`);
      await this.router.navigate(this.folderCommands(parent));
    } catch (e) {
      this.actionFailure.set(asApiError(e));
    }
  }

  protected jobEnded(state: string): void {
    const d = this.deletion();
    if (!d) return;
    if (state === 'succeeded') this.notifier.status($localize`:@@files.deleted:${d.path}:path: deleted.`);
    else this.notifier.alert($localize`:@@files.delete.failed:The deletion failed. Some items may be gone.`);
    this.deletion.set(null);
    this.revision.update((n) => n + 1);
  }

  /** The address of a folder of this repository: the root of the files, or the folder below `files`. */
  private folderCommands(path: string): string[] {
    return path === '' ? this.filesRoot() : filesCommands(this.ref(), path.split('/'));
  }
}
