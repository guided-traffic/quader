import { NgTemplateOutlet, formatNumber } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import { failureMayPass } from '../../shared/none-on-refusal';
import { Tooltip } from '../../shared/ui/tooltip';
import { Unavailable } from '../../shared/ui/unavailable';
import { classHelp, isSystemOnly } from '../repositories/repository-class';
import { Component, DestroyRef, ElementRef, LOCALE_ID, WritableSignal, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { newIdempotencyKey } from '../../api/client';
import { ApiError } from '../../api/problem';
import { describeProblem } from '../../core/http/problem-messages';
import { RepositoriesApi, Repository, isConsumerView, repoRef } from '../../api/repositories-api';
import { ConnectionTestRun, NO_RUN, finishedRun } from '../../api/connection-test';
import {
  LoadedUpstreamRepository,
  UpstreamApi,
  UpstreamRepository,
  UpstreamRepositoryAccount,
  UpstreamRepositoryAddress,
  UpstreamVisibilityLevel,
} from '../../api/upstream-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { UPSTREAM_PROJECT, systemWork } from '../../core/upstream-project';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress } from '../../shared/job-progress';
import { FormatIconView } from '../../shared/format-icon';
import { asApiError, failureOf, valueOf, readAgainWhileFailed } from '../../shared/paged-resource';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Disclosure } from '../../shared/ui/disclosure';
import { PageHeader } from '../../shared/ui/page-header';
import { Switch } from '../../shared/ui/switch';
import { VisibilityIcon, VisibilityLevel, VisibilityLevelControl, installationReasons, levelName } from '../../shared/ui/visibility-level';
import { DistributionMark } from '../../shared/ui/distribution-mark';
import { servesNoPackages } from '../../views/setup/clients-elsewhere';
import { ClientCommand, WrittenCommand } from '../../views/packages/client-command';
import { DOWNLOAD_SCRIPT, FRESHCLAM_CONF, FRESHCLAM_DROP_IN, freshclamCertificate, freshclamLines, plainDownload } from './clamav-setup';
import { MalwareApi } from '../../api/malware-api';
import { ScannerList, SystemApi } from '../../api/system-api';
import { ScannerReplicas } from '../../shared/scanner/scanner-replicas';
import { scannerGroup } from '../../shared/scanner/scanner-model';
import { ArchiveKeys } from '../../shared/archive-keys';
import { ConnectionTest } from '../../shared/ui/connection-test';
import { AccountAgainAnswer, AccountAgainData, AccountAgainDialog } from './account-again-dialog';
import { ValueList, ValueText, ValueTextView, aroundValue, valueText } from '../../shared/value-list';
import { AuthMode, HostRow, authOptions, credentialHostsOf, hostOf, sameHosts } from './upstream-account';
import { UpstreamActions } from './upstream-actions';
import { ProviderTermsNote } from '../repositories/upstream/provider-terms';
import { ShadowingConfirm } from '../repositories/shadowing-dialog';
import { TermsConfirm } from '../repositories/terms-dialog';
import { UpstreamStatus } from './upstream-status';
import { formatSize } from '../packages/format-size';
import {
  accountFilesText,
  accountFilesWarning,
  accountRaisesText,
  cacheDeleteSentence,
  cacheHeldSentence,
  clientsLevelNotes,
  clientsLoweredWarning,
  clientsSentence,
  clientsSwitchLabel,
  clientsWord,
  levelOptions,
  onOffWord,
  privateRowNote,
  levelSetText as levelSetTextOf,
  retiredSentence,
  switchLabel,
  systemUseSentence,
} from './upstream-words';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { docHref } from '../../core/help-topics';
import { AgentForms, AgentMark, lacks, openWhen } from '../../shared/agent-fill';
import { FillField, agentFill, guarded, oneOf, text, whole } from '../../shared/agent-fill-map';

/** A line of `freshclam.conf` as a client's command (R-CLAMAV-006). */
function conf(text: string): WrittenCommand {
  return { text, language: 'ini', fileName: FRESHCLAM_CONF };
}

/** The plain download's script as a client's command (Q-CLAMAV-14). */
function script(text: string): WrittenCommand {
  return { text, language: 'shell', fileName: DOWNLOAD_SCRIPT };
}

/** The answer carries the problem of a stored account whose hosts the write would move (R-REPO-069). */
function needsAccount(e: ApiError): boolean {
  return e.code === 'secret_value_required' || [...e.refusedFields.values()].some((f) => f.reason === 'value_needed');
}

/** The pace of a stored address as the field shows it; empty for none (R-REPO-3270). */
function paceText(r: UpstreamRepository): string {
  return String(r.address.maxUpstreamRequestsPerMinute ?? '');
}

/** The pace as the request names it: null for an emptied field, a text that is no number as typed. */
function paceOf(typed: string): number | string | null {
  const t = typed.trim();
  return t === '' ? null : /^\d+$/.test(t) ? Number(t) : t;
}

/** The assistant's fill of the pace: a number, or null for none. */
function paceField(pace: WritableSignal<string>): FillField {
  const number = whole(pace, 1, 60_000, { read: () => paceOf(pace()) });
  return {
    read: number.read,
    write: (v) => {
      if (v !== null) return number.write(v);
      pace.set('');
      return null;
    },
  };
}

/**
 * The page of one well-known repository in the admin area (R-UI-188, Q-UI-831): its header with **Open repository**, then one
 * column of sections, the style guide's settings page. **State and visibility**, **Address** and **Account** are open; **Details**
 * is closed. The address and the account are written with the loaded `ETag` (R-REPO-073) and each has its own save; the state
 * and the level are saved at once, with the questions of the list (`UpstreamActions`). A retired repository shows only who still
 * lists it; a system repository (`scanner-trivy`) shows its use and its fixed level as text. A caller without
 * `repositories:write-config` reads every value and changes none.
 */
@Component({
  selector: 'quader-upstream-registry',
  imports: [AgentMark, Busy, Loading, 
    ArchiveKeys,
    ClientCommand,
    ConnectionTest,
    DistributionMark,
    TimePipe,
    Disclosure,
    ErrorNotice,
    FormatIconView,
    JobProgress,
    NgTemplateOutlet,
    PageHeader,
    ProviderTermsNote,
    RouterLink,
    ScannerReplicas,
    SelectField,
    Switch,
    TextField,
    Tooltip,
    Unavailable,
    UpstreamStatus,
    ValueList,
    ValueTextView,
    VisibilityIcon,
    VisibilityLevelControl,
  ],
  templateUrl: './upstream-registry.html',
  styleUrls: ['./upstream.scss', './upstream-registry.scss'],
})
export class UpstreamRegistry {
  /** The documentation's address of a page and a heading, typed (R-UI-050); a link opens it in a tab of its own. */
  protected readonly docHref = docHref;
  private readonly api = inject(UpstreamApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly actions = inject(UpstreamActions);
  private readonly terms = inject(TermsConfirm);
  private readonly shadowing = inject(ShadowingConfirm);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly dialog = inject(QuaderDialog);
  private readonly locale = inject(LOCALE_ID);
  private readonly systemApi = inject(SystemApi);
  private readonly malwareApi = inject(MalwareApi);

  /** The route parameter `:key`, the repository's key in the project `upstream`. */
  readonly key = input.required<string>();

  protected readonly item = signal<UpstreamRepository | null>(null);
  private etag = '';
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly stateError = signal<ApiError | null>(null);
  protected readonly addressError = signal<ApiError | null>(null);
  protected readonly accountError = signal<ApiError | null>(null);
  protected readonly busy = signal<'state' | 'level' | 'address' | 'reset' | 'account' | 'remove' | 'clients' | 'cache' | null>(null);
  /** A refusal of the level the answer names no field for: it stands at the level until the level changes or is set again. */
  protected readonly levelError = signal<string | null>(null);

  protected readonly canWrite = computed(() => this.session.has('repositories:write-config'));
  /** General settings, where the contact address is set, opens for a reader of the settings alone (R-REPO-11280). */
  protected readonly readsSettings = computed(() => this.session.has('settings:read'));
  protected readonly system = computed(() => this.item()?.kind === 'system');
  /** scanner-trivy, whose registry must serve the image scanning's database image (R-UI-188). */
  protected readonly imageScanning = computed(() => this.system() && systemWork(this.item()?.key) === 'image-scanning');
  /** A repository with no address and no account an administrator sets: clamav, a local repository (R-REPO-075, Q-REPO-412). */
  protected readonly noAddress = computed(() => this.item()?.fixed.includes('address') ?? false);
  protected readonly systemUse = systemUseSentence;
  protected readonly retired = computed(() => this.item()?.state === 'retired');
  protected readonly retiredText = retiredSentence();
  protected readonly projectLink = computed(() => ['/projects', UPSTREAM_PROJECT, 'repositories', this.key()]);
  protected readonly settingsLink = computed(() => [...this.projectLink(), 'settings']);
  protected readonly levelText = levelName;
  protected readonly levels = levelOptions();
  protected readonly word = onOffWord;
  protected readonly switchName = switchLabel;
  protected readonly privateNote = privateRowNote();
  protected readonly authModes: readonly SelectOption[] = authOptions();
  private readonly choices = resource({ loader: () => this.actions.choices() });
  protected readonly reasons = computed(() => installationReasons(valueOf(this.choices) ?? null));
  private readonly formats = resource({ loader: () => this.repositories.formats() });
  /** A repository of a system-only format is a system repository, not a local one, by the catalog's fact (Q-UI-1203). */
  protected readonly systemOnly = computed(() => isSystemOnly(this.item()?.format, valueOf(this.formats)));
  protected readonly systemTip = classHelp('system');
  protected readonly formatLabel = computed(() => {
    const f = this.item()?.format ?? '';
    return (valueOf(this.formats) ?? []).find((x) => x.name === f)?.displayName ?? f;
  });

  // ---- ClamAV definition updates (R-UI-188 for clamav, Q-UI-903) ----

  /** `clamav`, the one repository with the switch **ClamAV definition updates** (R-REPO-075): its first section is the switch's. */
  protected readonly clamav = computed(() => this.item()?.clients != null);
  protected readonly clientsOn = computed(() => this.item()?.clients?.enabled === true);
  protected readonly clientsLabel = clientsSwitchLabel();
  protected readonly clientsText = clientsSentence();
  protected readonly clientsWord = clientsWord;
  /**
   * The addresses of `upstream/clamav` on the endpoints that admit client certificates (`clients.certificateAddresses`, R-CLAMAV-010):
   * read-only lines of the fold **Visibility** and the certificate's variant of the setup (Q-UI-905); empty while none does.
   */
  protected readonly certificateAddresses = computed(() => this.item()?.clients?.certificateAddresses ?? []);
  protected readonly clientsNotes = computed(() => clientsLevelNotes(this.certificateAddresses().length > 0));
  protected readonly loweredText = clientsLoweredWarning();
  /** The installation allows the level Public (R-API-076); unknown counts as allowed, the server decides. */
  protected readonly publicAllowed = computed(() => valueOf(this.choices)?.publicAvailable !== false);
  /** On below Public where Public cannot be chosen: the switch lowered it (`public_not_allowed_lowered`, R-REPO-075). */
  protected readonly lowered = computed(() => this.clientsOn() && this.item()?.visibility !== 'public' && !this.publicAllowed());
  /** The level chosen in the fold **Visibility**, saved by its button. */
  protected readonly clientsLevel = signal<VisibilityLevel>('public');
  protected readonly levelFoldOpen = signal(false);
  /** The address the item names; null where no host that serves packages can be named (endpoints.md Q-EP-65420). */
  protected readonly clientsAddress = computed(() => this.item()?.clients?.address ?? null);
  protected readonly nowhereText = servesNoPackages();
  /** The one line of freshclam.conf, without and with a token (R-CLAMAV-006), from that address. */
  protected readonly freshclam = computed(() => freshclamLines(this.clientsAddress() ?? ''));
  /** The section's line: the plain one at Public, the token's below it. */
  protected readonly line = computed(() => conf(this.item()?.visibility === 'public' ? this.freshclam().plain : this.freshclam().token));
  /** The token's line behind **Authenticate** at Public. */
  protected readonly tokenLine = computed(() => conf(this.freshclam().token));
  /** The way with a client certificate, on the first endpoint that admits one (R-CLAMAV-006); empty while none does. */
  protected readonly freshclamCert = computed(() => {
    const first = this.certificateAddresses()[0];
    if (!first) return null;
    const c = freshclamCertificate(first);
    return { conf: conf(c.conf), dropIn: { text: c.dropIn, language: 'ini', fileName: FRESHCLAM_DROP_IN } satisfies WrittenCommand };
  });
  /** The endpoints after the first that admit client certificates, named under the certificate's line; null while there are none. */
  protected readonly furtherCertificates = computed(() => {
    const further = this.certificateAddresses().slice(1);
    return further.length > 0
      ? $localize`:@@clamav.setup.certificate-further:Further endpoints that admit client certificates: ${further.join(', ')}:addresses:.`
      : null;
  });
  /** The plain download for an installation without freshclam (Q-CLAMAV-14): without a credential at Public, with a token below it. */
  protected readonly download = computed(() =>
    script(plainDownload(this.clientsAddress() ?? '', this.item()?.visibility === 'public' ? 'public' : 'token')),
  );
  /** The plain download with a client certificate, on the first endpoint that admits one; null while none does. */
  protected readonly downloadCert = computed(() => {
    const first = this.certificateAddresses()[0];
    return first ? script(plainDownload(first, 'certificate')) : null;
  });
  protected readonly withoutHeading = $localize`:@@clamav.setup.without:Without freshclam`;
  protected readonly copyScriptLabel = $localize`:@@clamav.setup.copy-script:Copy the script`;
  protected readonly copySetupLabel = $localize`:@@clamav.setup.copy-certificate:Copy the setup`;
  protected readonly copyLineLabel = $localize`:@@clamav.setup.copy:Copy the line`;
  protected readonly lineLabel = $localize`:@@clamav.setup.line-label:Line of freshclam.conf`;
  protected readonly authHeading = $localize`:@@clamav.setup.authenticate:Authenticate`;
  protected readonly levelHeading = $localize`:@@repo.visibility.heading:Visibility`;
  // ---- Updater (R-UI-188 section 2 for clamav, Q-UI-913) ----

  /**
   * The scanner replicas, read for the updater's rows on the page of `clamav` only; a refusal leaves the sentence why there are none.
   * A failure that may pass is shown in the section and read again (R-UI-216): swallowed, the page said "No updater reports".
   */
  private readonly scanners = resource({
    params: () => (this.clamav() ? true : undefined),
    loader: async (): Promise<ScannerList | null> => {
      try {
        return await this.systemApi.scanners();
      } catch (e) {
        if (failureMayPass(e)) throw e;
        return null;
      }
    },
  });
  /** The malware scanning's switch and source, for the sentence of a page without an updater's row. */
  private readonly malware = resource({
    params: () => (this.clamav() ? true : undefined),
    loader: async () => {
      try {
        return (await this.malwareApi.settings()).settings;
      } catch (e) {
        if (failureMayPass(e)) throw e;
        return null;
      }
    },
  });
  /** The failure of the updater's reads that may pass, kept while its notice reads them again (R-UI-216). */
  protected readonly updaterFailure = failureOf([this.scanners, this.malware]);
  /** The list, where the updater has rows: the section shows them in the shared table of the scanners. */
  protected readonly updaterRows = computed(() => {
    const list = valueOf(this.scanners);
    return list && (scannerGroup(list, 'freshclam')?.rows.length ?? 0) > 0 ? list : null;
  });
  /** Why no updater's row stands (R-UI-188): the definitions come from a repository, the scanning is off, or no updater reports. */
  protected readonly updaterNote = computed((): ValueText | null => {
    if (!this.scanners.hasValue() || !this.malware.hasValue()) return null;
    const m = valueOf(this.malware);
    if (m && m.database.source === 'repository') {
      return valueText(
        (repo) => $localize`:@@clamav.updater.repository:No updater runs: this installation takes its definitions from ${repo}:repository:.`,
        m.database.sourceRepository ?? '',
      );
    }
    if (m && !m.enabled) return valueText(() => $localize`:@@clamav.updater.off:The malware scan is off, so the definitions are not updated.`);
    return valueText(() => $localize`:@@clamav.updater.none:No updater reports: the definitions are not updated.`);
  });

  /** The repository's page, which lists its databases and their versions (R-UI-194). */
  protected readonly versionsLink = computed(() => this.projectLink());
  protected readonly setupLink = computed(() => [...this.projectLink(), 'setup']);

  // ---- Address (R-UI-188 section 2) ----

  protected readonly url = signal('');
  protected readonly hosts = signal<readonly HostRow[]>([]);
  /** An armored block that replaces the archive keys of an APT archive; empty keeps them. */
  protected readonly keys = signal('');
  protected readonly keysOpen = signal(false);
  /** The most requests a minute to the upstream (R-REPO-3270) as typed; empty is no limit. */
  protected readonly pace = signal('');
  /** The address a connection test would use differs from the stored one. */
  private readonly connectionDirty = computed(() => {
    const r = this.item();
    if (!r) return false;
    return (
      this.url().trim() !== r.address.url ||
      JSON.stringify(this.hosts()) !== JSON.stringify(r.address.extraHosts.map(row)) ||
      this.keys().trim() !== ''
    );
  });
  protected readonly addressDirty = computed(() => {
    const r = this.item();
    return r !== null && (this.connectionDirty() || this.pace().trim() !== paceText(r));
  });
  protected readonly productUrl = computed(() => this.item()?.address.product.url ?? '');
  protected readonly archiveKeys = computed(() => this.item()?.address.upstreamKeys ?? null);

  // ---- Account (R-UI-188 section 3) ----

  protected readonly authMode = signal<AuthMode>('none');
  protected readonly username = signal('');
  protected readonly password = signal('');
  protected readonly accountStored = computed(() => this.item()?.account.source !== 'configuration' && (this.item()?.account.authMode ?? 'none') !== 'none');
  /**
   * The account comes from the Helm configuration (R-REPO-077, Q-UI-1161): read-only, no fields, no Save, **Remove account**
   * unavailable with where it is changed (R-UI-270); the declaration's Secret, the state of its files on the server that answered, and
   * Test connection.
   */
  protected readonly configured = computed(() => this.item()?.account.source === 'configuration');
  /** Why **Remove account** cannot act on a declared account, its tooltip (R-UI-270). */
  protected readonly declaredReason = $localize`:@@wellknown.account.remove.helm:Set in secrets.upstreamAccounts of the Helm configuration: change or remove it there.`;
  /** The Secret of the Helm values the declared account's files come from; empty for a configuration written without the chart. */
  protected readonly secretName = computed(() => this.item()?.account.configuration?.secretName ?? '');
  protected readonly filesText = computed(() => accountFilesText(this.item()?.account.configuration?.files ?? 'readable'));
  protected readonly filesWarning = computed(() => {
    const r = this.item();
    const c = r?.account.configuration;
    return r && c ? accountFilesWarning(c.files, r.displayName, c.secretName !== '') : null;
  });
  /** The mode of a declared account in the words of the form's choices. */
  protected readonly modeLabel = computed(() => this.authModes.find((o) => o.value === this.item()?.account.authMode)?.label ?? '');
  /** "Docker Hub allows more requests with an account." while the registry has none (Q-UI-1160). */
  protected readonly raisesText = computed(() => {
    const r = this.item();
    return r?.accountRaisesLimit ? accountRaisesText(r.displayName) : null;
  });
  /** The refusal of an address that would send a declared account to other hosts, said before anything is sent (Q-REPO-486). */
  protected readonly addressHeld = signal<string | null>(null);
  protected readonly passwordStored = computed(() => this.item()?.account.password != null);
  protected readonly accountDirty = computed(() => {
    const a = this.item()?.account;
    if (!a) return false;
    return this.authMode() !== a.authMode || (this.authMode() === 'basic' && this.username() !== (a.username ?? '')) || this.password() !== '';
  });
  /**
   * "The credential is sent to registry-1.docker.io and auth.docker.io." (R-UI-082): the sentence around its hosts, which stand as
   * values of running text (Q-UI-1213).
   */
  protected readonly credentialLine = computed(() => {
    if (this.authMode() === 'none') return null;
    const hosts = credentialHostsOf(this.url(), this.hosts());
    return { hosts, ...aroundValue((list) => $localize`:@@upstream.credential-hosts:The credential is sent to ${list}:hosts:.`) };
  });
  protected readonly testing = signal(false);
  /** The test as it runs (R-UI-288): its stages arrive one by one; the last test's whole result once it ended. */
  protected readonly testRun = signal<ConnectionTestRun>(NO_RUN);
  protected readonly testedAt = signal(new Date());
  private testAbort: AbortController | null = null;
  protected readonly testError = signal<ApiError | null>(null);
  // ---- Details (R-UI-188 section 4) ----

  protected readonly detailsOpen = signal(false);
  /** The repository's document, for its dates: read when Details is first opened. */
  protected readonly document = resource({
    params: () => (this.detailsOpen() ? this.key() : undefined),
    loader: async ({ params }): Promise<Repository | null> => {
      const read = await this.repositories.get(repoRef(UPSTREAM_PROJECT, params));
      return isConsumerView(read.value) ? null : read.value;
    },
  });
  /** Why the address takes no fill now; null where it does. */
  private readonly addressClosed = (): string | null => {
    if (!this.canWrite()) return lacks('repositories:write-config');
    if (!this.item()) return 'The page has not read the registry yet.';
    return this.noAddress() ? 'This registry has no address to set.' : null;
  };
  /** Why the account takes no fill now; null where it does. */
  private readonly accountClosed = (): string | null =>
    this.addressClosed() ?? (this.configured() ? 'The Helm configuration declares the account (secrets.upstreamAccounts), so the page does not offer it.' : null);
  /** The address and the account take the assistant's fill (R-AGENT-011); each saves with its own button, the password is the user's. */
  protected readonly addressMarks = agentFill(
    'setUpstreamRepositoryAddress',
    {
      url: text(this.url),
      extraHosts: this.hostsField(),
      maxUpstreamRequestsPerMinute: paceField(this.pace),
      upstreamKeys: guarded(text(this.keys, { open: () => this.keysOpen.set(true) }), () =>
        this.archiveKeys() ? null : 'This registry has no archive keys to replace.',
      ),
    },
    {
      closed: this.addressClosed,
      values: () => ({
        url: this.url().trim(),
        extraHosts: this.hosts().filter((h) => h.pattern.trim() !== ''),
        maxUpstreamRequestsPerMinute: paceOf(this.pace()),
        ...(this.keys().trim() !== '' ? { upstreamKeys: this.keys() } : {}),
      }),
      missing: (member) =>
        member === 'account'
          ? 'The account goes with the address only where the new address moves its hosts: the save asks the user for it in a dialog of its own.'
          : `The form has no field for ${member}.`,
    },
  );
  protected readonly accountMarks = agentFill(
    'setUpstreamRepositoryAccount',
    {
      authMode: oneOf(this.authMode, ['none', 'basic', 'bearer'] as const),
      username: guarded(text(this.username), () => (this.authMode() === 'basic' ? null : 'no value while authMode is not basic: set authMode to basic with it')),
    },
    { closed: this.accountClosed },
  );

  /** The document's dates where the read answered; a refused read leaves them out and nothing else. */
  protected readonly documentValue = computed(() => valueOf(this.document) ?? null);

  constructor() {
    // A read beside the page's own that failed reads again by itself (R-UI-216).
    readAgainWhileFailed(this.choices, this.formats, this.scanners, this.malware, this.document);
    // The key is the route's parameter, bound after the page is made: the page reads it whenever it is set.
    effect(() => {
      const key = this.key();
      untracked(() => void this.load(key));
    });
    // The acts of the page's buttons that ask before they change anything open for the assistant; the others act at once, so the
    // model reads which button the user presses (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // A test still running when the page is left is cancelled: its stream ends with the request.
    destroyed.onDestroy(() => this.testAbort?.abort());
    const atOnce = (button: string) => (): string =>
      this.canWrite() ? `${button} acts at once, without a question: tell the user to press it.` : lacks('repositories:write-config');
    forms.registerOpener('resetUpstreamRepositoryAddress', atOnce("Reset to Quader's address"), destroyed);
    forms.registerOpener('removeUpstreamRepositoryAccount', atOnce('Remove account'), destroyed);
    forms.registerOpener('setUpstreamRepositoryState', atOnce("The registry's switch (switching off asks first while virtual repositories list it)"), destroyed);
    forms.registerOpener('setUpstreamRepositoryVisibility', atOnce("The registry's visibility (Public asks first)"), destroyed);
    forms.registerOpener(
      'setUpstreamRepositoryClients',
      openWhen(
        () => this.toggleClients(!this.clientsOn()),
        () => (!this.canWrite() ? lacks('repositories:write-config') : this.clamav() ? null : 'Only the registry clamav serves definitions to ClamAV installations.'),
      ),
      destroyed,
    );
    // The list's symbol of a cache that is off leads here with #cache: the line comes into view once the registry is read.
    effect(() => {
      if (this.fragment() !== 'cache' || !this.cacheShown()) return;
      untracked(() => queueMicrotask(() => (this.host.nativeElement as HTMLElement).querySelector('#cache')?.scrollIntoView?.({ block: 'center' })));
    });
  }

  /**
   * Reads the registry; the notice's Retry (R-UI-216). The failure stays until the answer, so the notice stays in place while it reads
   * again; the page's other reads that failed are read with it (the level choices, the formats' names, the updater's reads, the
   * dates of Details), so the page that comes back is the page of a fresh load.
   */
  protected async load(key = this.key()): Promise<void> {
    for (const r of [this.choices, this.formats, this.scanners, this.malware, this.document]) if (r.error()) r.reload();
    try {
      this.take(await this.api.get(key));
      this.loadError.set(null);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
  }

  /**
   * A stored answer is the page's new baseline: the address and the account show what is stored, but for what is typed and not saved in
   * the sections `keep` names, which stands (R-UI-188). A typed password stays in the page's memory alone.
   */
  private take(loaded: { readonly value: UpstreamRepository; readonly etag: string }, keep: readonly ('address' | 'account')[] = []): void {
    const r = loaded.value;
    const address = keep.includes('address') && this.addressDirty() ? { url: this.url(), hosts: this.hosts(), pace: this.pace(), keys: this.keys() } : null;
    const account = keep.includes('account') && this.accountDirty() ? { mode: this.authMode(), username: this.username(), password: this.password() } : null;
    this.etag = loaded.etag;
    this.item.set(r);
    this.clientsLevel.set(r.clients?.enabled ? r.visibility : 'public');
    this.url.set(address?.url ?? r.address.url);
    this.hosts.set(address?.hosts ?? r.address.extraHosts.map(row));
    this.pace.set(address?.pace ?? paceText(r));
    this.keys.set(address?.keys ?? '');
    this.authMode.set(account?.mode ?? r.account.authMode);
    this.username.set(account?.username ?? r.account.username ?? '');
    this.password.set(account?.password ?? '');
    this.testAbort?.abort();
    this.testRun.set(NO_RUN);
  }

  /** The state, the level or the cache changed: the item is the answer, the ETag of the address and the account moved with it. */
  private async refreshAfter(saved: UpstreamRepository | null): Promise<void> {
    if (!saved) return;
    this.take(await this.api.get(this.key()), ['address', 'account']);
  }

  // ---- The cache of a registry that is off (Q-REPO-505, R-UI-188) ----

  /** The job that deletes the cache, while it runs. */
  protected readonly cacheJob = signal<string | null>(null);
  protected readonly cacheError = signal<ApiError | null>(null);
  protected readonly cacheProgress = $localize`:@@wellknown.cache.progress:Deleting the cache`;
  protected readonly cacheHeld = cacheHeldSentence;
  /**
   * The cache's line for a writer: while the registry is off and its cache holds files, or while its deletion runs. A system
   * repository's cache is the product's; a retired one's the purge removes (R-REPO-067).
   */
  protected readonly cacheShown = computed(() => {
    const r = this.item();
    if (!r || this.system() || !this.canWrite()) return false;
    return this.cacheJob() !== null || ((r.state === 'switched-off' || r.state === 'not-switched-on') && r.storedFiles > 0);
  });
  private readonly route = inject(ActivatedRoute);
  private readonly host = inject(ElementRef<HTMLElement>);
  private readonly fragment = toSignal(this.route.fragment, { initialValue: null });

  /**
   * **Delete cache**: asks first, naming what goes and that it does not come back while the registry is off; then queues the job and
   * follows it. A deletion that already runs is followed as well (`cache_delete_running` names its job).
   */
  protected async deleteCache(): Promise<void> {
    const r = this.item();
    if (!r || this.busy() || this.cacheJob()) return;
    const answer = await this.confirm.ask({
      agentForm: 'deleteRepositoryCache',
      title: $localize`:@@wellknown.cache.title:Delete the cache of ${r.displayName}:name:?`,
      lines: [cacheDeleteSentence(r, this.locale)],
      confirmLabel: $localize`:@@wellknown.cache.confirm:Delete cache`,
    });
    if (!answer) return;
    this.cacheError.set(null);
    this.busy.set('cache');
    try {
      const job = await this.repositories.deleteCache(`${UPSTREAM_PROJECT}/${r.key}`, newIdempotencyKey());
      this.cacheJob.set(job.id);
    } catch (e) {
      const error = asApiError(e);
      const running = error.code === 'cache_delete_running' ? (error.problem?.['job'] as { id?: string } | undefined)?.id : undefined;
      if (running) this.cacheJob.set(running);
      else this.cacheError.set(error);
    } finally {
      this.busy.set(null);
    }
  }

  /** The job ended: the registry is read again, so its size and the symbol say what is left. */
  protected async cacheEnded(): Promise<void> {
    this.cacheJob.set(null);
    try {
      await this.refreshAfter(this.item());
      this.notifier.status($localize`:@@wellknown.cache.done:The cache is deleted.`);
    } catch (e) {
      this.cacheError.set(asApiError(e));
    }
  }

  // ---- State and level ----

  protected async toggle(on: boolean): Promise<void> {
    const r = this.item();
    if (!r || this.busy()) return;
    this.busy.set('state');
    this.stateError.set(null);
    try {
      await this.refreshAfter(await this.actions.toggle(r, on));
    } catch (e) {
      this.stateError.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }

  protected async setLevel(select: HTMLSelectElement): Promise<void> {
    const r = this.item();
    if (!r || this.busy()) return;
    const level = select.value as UpstreamVisibilityLevel;
    this.busy.set('level');
    this.stateError.set(null);
    this.levelError.set(null);
    try {
      const saved = await this.actions.setLevel(r, level);
      if (!saved) select.value = r.visibility;
      await this.refreshAfter(saved);
    } catch (e) {
      select.value = r.visibility;
      const error = asApiError(e);
      if (error.code === 'public_not_allowed' || error.code === 'visibility_level_restricted') {
        this.levelError.set(describeProblem(error).text);
      } else {
        this.stateError.set(error);
      }
    } finally {
      this.busy.set(null);
    }
  }

  /** **ClamAV definition updates**: on or off after the question of `UpstreamActions`; the answer is the page's new baseline. */
  protected async toggleClients(on: boolean): Promise<void> {
    const r = this.item();
    if (!r || this.busy()) return;
    this.busy.set('clients');
    this.stateError.set(null);
    try {
      await this.refreshAfter(await this.actions.toggleClients(r, on, this.publicAllowed()));
    } catch (e) {
      this.stateError.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }

  /**
   * **Set visibility** of the fold **Visibility** (Q-REPO-415): the level the definitions are served at while on. No question before
   * Public: the switch's own question named it, and the definitions are ClamAV's public databases.
   */
  protected async saveClientsLevel(): Promise<void> {
    const r = this.item();
    const level = this.clientsLevel();
    if (!r || this.busy() || level === r.visibility) return;
    this.busy.set('level');
    this.stateError.set(null);
    this.levelError.set(null);
    try {
      const saved = (await this.api.setVisibility(r.key, level)).value;
      this.notifier.status(levelSetTextOf(saved));
      await this.refreshAfter(saved);
    } catch (e) {
      const error = asApiError(e);
      if (error.code === 'public_not_allowed' || error.code === 'visibility_level_restricted') {
        this.levelError.set(describeProblem(error).text);
      } else {
        this.stateError.set(error);
      }
    } finally {
      this.busy.set(null);
    }
  }

  // ---- Address ----

  /** The further hosts as the request names them; the rows follow. */
  private hostsField(): FillField {
    return {
      read: () => this.hosts().filter((h) => h.pattern.trim() !== ''),
      write: (v) => {
        const fits = (h: unknown): h is { pattern: string; sendCredentials?: boolean } =>
          typeof h === 'object' && h !== null && typeof (h as { pattern?: unknown }).pattern === 'string' &&
          ['boolean', 'undefined'].includes(typeof (h as { sendCredentials?: unknown }).sendCredentials);
        if (!Array.isArray(v) || !v.every(fits)) return 'a list of {pattern, sendCredentials}';
        this.hosts.set(v.map(row));
        return null;
      },
    };
  }

  protected setHost(i: number, change: Partial<HostRow>): void {
    this.hosts.update((list) => list.map((h, j) => (j === i ? { ...h, ...change } : h)));
  }

  protected addHost(): void {
    this.hosts.update((list) => [...list, { pattern: '', sendCredentials: false }]);
  }

  protected removeHost(i: number): void {
    this.hosts.update((list) => list.filter((_, j) => j !== i));
  }

  protected discardAddress(): void {
    const r = this.item();
    if (!r) return;
    this.url.set(r.address.url);
    this.hosts.set(r.address.extraHosts.map(row));
    this.pace.set(paceText(r));
    this.keys.set('');
    this.addressError.set(null);
    this.addressHeld.set(null);
  }

  /**
   * **Save address** (R-UI-188): `setUpstreamRepositoryAddress` with the loaded `ETag`. Where the new address moves the hosts that
   * receive a stored account, the account is asked for again or removed, and sent with the address in the one request.
   */
  protected async saveAddress(event: Event): Promise<void> {
    event.preventDefault();
    const r = this.item();
    if (!r || !this.canWrite() || !this.addressDirty() || this.busy()) return;
    const body: { -readonly [K in keyof UpstreamRepositoryAddress]: UpstreamRepositoryAddress[K] } = {
      url: this.url().trim(),
      extraHosts: this.hosts()
        .filter((h) => h.pattern.trim() !== '')
        .map((h) => ({ pattern: h.pattern.trim(), sendCredentials: h.sendCredentials })),
      // A text that is no number goes as it is: the server names the problem at the field.
      maxUpstreamRequestsPerMinute: paceOf(this.pace()) as number | null,
    };
    if (this.keys().trim() !== '') body.upstreamKeys = this.keys();
    const before = credentialHostsOf(r.address.url, r.address.extraHosts.map(row));
    const after = credentialHostsOf(body.url ?? '', body.extraHosts ?? []);
    this.addressHeld.set(null);
    if (this.configured() && !sameHosts(before, after)) {
      this.addressHeld.set(
        $localize`:@@wellknown.address.held:The account of this registry comes from the Helm configuration, so an address that sends it to other hosts is changed there too.`,
      );
      return;
    }
    if (this.accountStored() && !sameHosts(before, after)) {
      const answer = await this.askAccount(before);
      if (!answer) return;
      body.account = answer.account;
    }
    this.busy.set('address');
    this.addressError.set(null);
    try {
      // An address on the host of a provider whose terms the registry did not use asks for them (R-REPO-062);
      // another address of a registry virtual repositories list beside local packages asks for their names (R-REPO-048).
      const saved = await this.asked(r, (confirm, accepted) => this.api.setAddress(r.key, body, this.etag, confirm, accepted));
      if (!saved) return;
      // The account that went with the address is the one of the answer.
      this.take(saved, body.account === undefined ? ['account'] : []);
      this.addressMarks.clear();
      this.notifier.status($localize`:@@wellknown.address.saved:Address saved.`);
    } catch (e) {
      this.addressError.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }

  /** **Reset to Quader's address**: the product's address again; a stored account whose hosts it moves goes, after a question. */
  protected async resetAddress(): Promise<void> {
    const r = this.item();
    if (!r || !this.canWrite() || this.busy()) return;
    this.busy.set('reset');
    this.addressError.set(null);
    try {
      const saved = await this.asked(r, (confirm, accepted) => this.api.resetAddress(r.key, this.etag, false, confirm, accepted));
      if (!saved) return;
      this.take(saved, ['account']);
      this.notifier.status($localize`:@@wellknown.address.reset-done:The address is Quader's again.`);
    } catch (e) {
      const error = asApiError(e);
      if (!needsAccount(error)) {
        this.addressError.set(error);
        return;
      }
      const hosts = new Intl.ListFormat(this.locale, { type: 'conjunction' }).format(
        credentialHostsOf(r.address.url, r.address.extraHosts.map(row)),
      );
      const answer = await this.confirm.ask({
        agentForm: ['resetUpstreamRepositoryAddress', 'removeUpstreamRepositoryAccount'],
        title: $localize`:@@wellknown.reset.title:Reset the address and remove the account?`,
        lines: [$localize`:@@wellknown.reset.text:The account goes to ${hosts}:hosts: only, and Quader's address uses other hosts. The reset removes it; enter it again afterwards if Quader's address needs one.`],
        confirmLabel: $localize`:@@wellknown.reset.confirm:Reset and remove the account`,
      });
      if (!answer) return;
      try {
        const saved = await this.asked(r, (confirm, accepted) => this.api.resetAddress(r.key, this.etag, true, confirm, accepted));
        if (!saved) return;
        this.take(saved);
        this.notifier.status($localize`:@@wellknown.address.reset-done:The address is Quader's again.`);
      } catch (again) {
        this.addressError.set(asApiError(again));
      }
    } finally {
      this.busy.set(null);
    }
  }

  /** A write of the registry's address, through the questions of its provider's terms and of the names behind local packages. */
  private asked(
    r: UpstreamRepository,
    write: (confirmShadowing: string | null, termsAccepted: string | null) => Promise<LoadedUpstreamRepository>,
  ): Promise<LoadedUpstreamRepository | null> {
    return this.terms.run((accepted) => this.shadowing.run((confirm) => write(confirm, accepted), 'save', { registry: r.displayName }));
  }

  private async askAccount(hosts: readonly string[]): Promise<AccountAgainAnswer | undefined> {
    const a = this.item()?.account;
    const ref = this.dialog.open<AccountAgainDialog, AccountAgainData, AccountAgainAnswer>(AccountAgainDialog, {
      data: {
        hosts,
        authMode: a?.authMode ?? 'basic',
        username: a?.username ?? '',
      },
      maxWidth: '40rem',
    });
    return firstValueFrom(ref.closed);
  }

  // ---- Account ----

  protected discardAccount(): void {
    const a = this.item()?.account;
    if (!a) return;
    this.authMode.set(a.authMode);
    this.username.set(a.username ?? '');
    this.password.set('');
    this.accountError.set(null);
  }

  /** **Save account** with the loaded `ETag`: a stored secret that was not typed again stays (`{"set": true}`). */
  protected async saveAccount(event: Event): Promise<void> {
    event.preventDefault();
    const r = this.item();
    if (!r || !this.canWrite() || !this.accountDirty() || this.busy()) return;
    const mode = this.authMode();
    const account: UpstreamRepositoryAccount =
      mode === 'none'
        ? { authMode: 'none' }
        : {
            authMode: mode,
            ...(mode === 'basic' ? { username: this.username() } : {}),
            ...(this.password() !== '' ? { password: { value: this.password() } } : this.passwordStored() ? { password: { set: true } } : {}),
          };
    this.busy.set('account');
    this.accountError.set(null);
    try {
      this.take(await this.api.setAccount(r.key, account, this.etag), ['address']);
      this.accountMarks.clear();
      this.notifier.status($localize`:@@wellknown.account.saved:Account saved.`);
    } catch (e) {
      this.accountError.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }

  protected async removeAccount(): Promise<void> {
    const r = this.item();
    if (!r || !this.canWrite() || this.busy()) return;
    this.busy.set('remove');
    this.accountError.set(null);
    try {
      this.take(await this.api.removeAccount(r.key, this.etag), ['address']);
      this.notifier.status($localize`:@@wellknown.account.removed:Account removed.`);
    } catch (e) {
      this.accountError.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }

  /**
   * **Test connection**: the saved repository while the address and the account are as stored (the stored secret takes part), the
   * address and the account as typed before they are saved (R-REPO-024; a typed secret is used once and stored nowhere).
   */
  protected async test(): Promise<void> {
    const r = this.item();
    if (!r || this.testing()) return;
    this.testing.set(true);
    this.testError.set(null);
    this.testRun.set(NO_RUN);
    const abort = new AbortController();
    this.testAbort = abort;
    const progress = (run: ConnectionTestRun): void => this.testRun.set(run);
    try {
      // A declared account is the saved repository's: its files take part on the server only (R-REPO-077).
      let result;
      if (this.configured() || (!this.connectionDirty() && !this.accountDirty())) {
        result = await this.api.testSaved(r.key, progress, abort.signal);
      } else {
        const mode = this.authMode();
        const remote: Record<string, unknown> = {
          url: this.url().trim(),
          extraHosts: this.hosts().filter((h) => h.pattern.trim() !== ''),
          authMode: mode,
          ...(mode === 'basic' ? { username: this.username() } : {}),
          ...(mode !== 'none' && this.password() !== '' ? { password: { value: this.password() } } : {}),
        };
        result = await this.api.testUnsaved(r.format, remote, progress, abort.signal);
      }
      this.testRun.set(finishedRun(result));
      this.testedAt.set(new Date());
    } catch (e) {
      if (!abort.signal.aborted) {
        this.testRun.set(NO_RUN);
        this.testError.set(asApiError(e));
      }
    } finally {
      this.testing.set(false);
      this.testAbort = null;
    }
  }

  protected hostOf = hostOf;

  protected readonly storedHint = $localize`:@@upstream.password.stored:A password is stored and is not shown. Leave the field empty to keep it; type one to replace it.`;

  protected readonly size = formatSize;
  /** The exact bytes of a size, the title of its fact: "734,003,200 B". */
  protected exactBytes(bytes: number): string {
    return `${formatNumber(bytes, this.locale, '1.0-0')}\u00a0B`;
  }

  /** "3 virtual repositories in 2 projects list it." (R-UI-188 Details: `listedBy` and `listedByProjects`, Q-API-363). */
  protected listedText(n: number, projects: number): string {
    if (n === 0) return $localize`:@@wellknown.listed.none:No virtual repository lists it.`;
    if (n === 1) return $localize`:@@wellknown.listed.one:1\u00a0virtual repository lists it.`;
    return projects === 1
      ? $localize`:@@wellknown.listed.many-one-project:${n}:count:\u00a0virtual repositories in 1\u00a0project list it.`
      : $localize`:@@wellknown.listed.many:${n}:count:\u00a0virtual repositories in ${projects}:projects:\u00a0projects list it.`;
  }

  /** The virtual repositories the answer counts and does not name (at most 100 are named). */
  protected othersText(n: number): string {
    return n === 1
      ? $localize`:@@wellknown.listed.other:And 1\u00a0more virtual repository.`
      : $localize`:@@wellknown.listed.others:And ${n}:count:\u00a0more virtual repositories.`;
  }

  /** A listing virtual repository's settings, where its members are: `<project>/<key>`. */
  protected listingLink(name: string): readonly string[] {
    const at = name.indexOf('/');
    return ['/projects', name.slice(0, at), 'repositories', name.slice(at + 1), 'settings'];
  }
}

function row(h: { readonly pattern: string; readonly sendCredentials?: boolean }): HostRow {
  return { pattern: h.pattern, sendCredentials: h.sendCredentials ?? false };
}
