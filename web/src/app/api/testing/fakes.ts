import { provideCleanupFakes } from './fakes-cleanup';
import { provideClaimsFakes } from './fakes-claims';
import { provideOwnershipFakes } from './fakes-ownership';
import { provideCliLoginFakes } from './fakes-cli-login';
import { provideExplainFakes } from './fakes-explain';
import { providePropertiesFakes } from './fakes-properties';
import { provideOutboundProxiesFakes } from './fakes-outbound-proxies';
import { provideAgentSettingsFakes } from './fakes-agent-settings';
import { provideAgentFakes } from './fakes-agent';
import { provideClientCertificatesFakes } from './fakes-client-certificates';
import { provideCopyFakes } from './fakes-copy';
import { provideTrashFakes } from './fakes-trash';
import { Injectable, Provider } from '@angular/core';
import { provideViewReads } from '../providers';
import { LegalApi, LegalPages } from '../legal-api';
import { LocalChallenge, LoginApi, LoginOptions, SecurityKeyAssertion } from '../login-api';
import { ApiError } from '../problem';
import { LoadedPreferences, PreferencesApi, Preferences, PreferencesPatch } from '../preferences-api';
import {
  AuthzMe,
  LogoutAnswer,
  PermissionCheck,
  PermissionCheckAnswer,
  SessionApi,
  Whoami,
} from '../session-api';
import {
  Banner,
  BannerInput,
  DeletionPause,
  DeletionsApi,
  DeletionsResumed,
  EncryptionApi,
  EncryptionStatus,
  MaintenanceInput,
  MaintenanceMode,
  Replica,
  ReplicaRuntime,
  ScannerList,
  ScannerReplica,
  TimeFormatSetting,
  ThemeSetting,
  ThemeSettingInput,
  ReleaseCheck,
  ReleaseCheckInput,
  SystemApi,
  SystemInfo,
  SystemOverview,
  UpstreamContact,
  UpstreamContactInput,
  WorkerLoad,
  WorkerQueue,
  WorkerSlots,
} from '../system-api';
// >>> M1 ui-b
import { provideAccessFakes } from './access-fakes';
// <<< M1 ui-b
// >>> M1 ui-a
import { provideCatalogFakes } from './fakes-catalog';
// <<< M1 ui-a
// >>> M2 ui-packages
import { providePackageFakes } from './fakes-packages';
import { provideGuideFakes } from './fakes-guides';
// <<< M2 ui-packages
import { providePictureFakes } from './fakes-pictures';
import { provideProjectFakes } from './fakes-projects';
// >>> M4 ci
import { provideCiFakes } from './fakes-ci';
// >>> M5b bastion
import { provideBastionFakes } from './fakes-bastions';
// <<< M5b bastion
// <<< M4 ci
// >>> M4b vulnerabilities
import { provideVulnerabilityFakes } from './fakes-vulnerabilities';
// <<< M4b vulnerabilities
// >>> G2 backups
import { provideBackupFakes } from './fakes-backups';
// <<< G2 backups
// >>> F0 ansible
import { provideAnsibleFakes } from './fakes-ansible';
import { provideComposerFakes } from './fakes-composer';
import { provideGoFakes } from './fakes-go';
import { providePubFakes } from './fakes-pub';
import { provideVsxFakes } from './fakes-vsx';
import { provideRubygemsFakes } from './fakes-rubygems';
import { provideHexFakes } from './fakes-hex';
import { provideHuggingFaceFakes } from './fakes-huggingface';
import { provideHelmFakes } from './fakes-helm';
import { provideNpmFakes } from './fakes-npm';
import { providePypiFakes } from './fakes-pypi';
import { provideMavenFakes } from './fakes-maven';
import { provideNuGetFakes } from './fakes-nuget';
// <<< F0 ansible
// >>> T17 deb
import { provideDebFakes } from './fakes-deb';
import { provideRpmFakes } from './fakes-rpm';
import { provideApkFakes } from './fakes-apk';
import { provideCondaFakes } from './fakes-conda';
import { provideCranFakes } from './fakes-cran';
import { provideIndexStateFakes } from './fakes-index-state';
import { provideSigningKeysFakes } from './fakes-signing-keys';
// <<< T17 deb
// >>> TF-5 terraform
import { provideTerraformFakes } from './fakes-terraform';
import { provideOllamaFakes } from './fakes-ollama';
// <<< TF-5 terraform
// >>> T-22 search
import { provideSearchFakes } from './fakes-search';
// <<< T-22 search
// >>> upstream
import { provideUpstreamFakes } from './fakes-upstream';
import { provideMalwareFakes } from './fakes-malware';
import { provideDownloadLinksFakes } from './fakes-download-links';
import { provideFileLinksFakes } from './fakes-file-links';
import { provideSignatureFakes } from './fakes-signatures';
import { provideSigningFakes } from './fakes-signing';
// <<< upstream
// >>> storage connections
import { provideStorageFakes } from './fakes-storage';
import { provideStorageQuotaFakes } from './fakes-storage-quota';
// <<< storage connections
// >>> T-24 downloads
import { provideRemoteDownloadsFakes } from './fakes-remote-downloads';
import { provideUpstreamCatalogueFakes } from './fakes-upstream-catalogue';
import { provideUpstreamDownloadsFakes } from './fakes-upstream-downloads';
// <<< T-24 downloads
// >>> W-26 limits
import { provideLimitsFakes } from './fakes-limits';
// <<< W-26 limits

/*
 * In-memory fakes of the typed service interfaces (R-UI-047 component tier). Screens of the later
 * work packages are written against the interfaces and tested with these until the endpoints
 * exist; they hold no behaviour beyond what the spec fixes.
 */

export const ADMIN_CAPABILITIES: readonly string[] = [
  'content:bypass',
  'identities:read',
  'identities:write',
  'policies:read',
  'policies:write',
  'projects:read',
  'projects:write',
  'roles:read',
  'roles:write',
  'tokens:read',
  'tokens:revoke',
  'repositories:read-config',
  'repositories:write-config',
  'settings:read',
  'settings:write',
  'security-settings:write',
  'audit:read',
  'endpoints:read',
  'endpoints:write',
  'ci:read',
  'ci:write',
];

@Injectable()
export class FakeSessionApi extends SessionApi {
  whoamiResult: Whoami | ApiError = {
    principal: { kind: 'user', name: 'alice', id: '00000000-0000-0000-0000-000000000001' },
    credential: { type: 'session', tokenId: null, scope: null, expiresAt: null },
  };
  /** `capabilities` is what specs set; the other members default to an administrator's. */
  meResult: (Pick<AuthzMe, 'capabilities'> & Partial<AuthzMe>) | ApiError = {
    roles: ['admin'],
    capabilities: [...ADMIN_CAPABILITIES],
    principals: ['user:alice'],
    scope: null,
    epoch: 1,
  };
  logoutResult: LogoutAnswer = {};
  checkCalls: (readonly PermissionCheck[])[] = [];
  allow: (check: PermissionCheck) => boolean = () => true;
  loggedOut = false;
  /** The `forgetEnded` of every `whoami`, in order (Q-AUTH-410). */
  whoamiForgets: boolean[] = [];

  override async whoami(forgetEnded = false): Promise<Whoami> {
    this.whoamiForgets.push(forgetEnded);
    if (this.whoamiResult instanceof ApiError) throw this.whoamiResult;
    return this.whoamiResult;
  }

  override async authzMe(): Promise<AuthzMe> {
    if (this.meResult instanceof ApiError) throw this.meResult;
    return { roles: [], internal: true, principals: [], projects: [], delegatedPolicies: [], ciDelegations: [], scope: null, epoch: 1, ...this.meResult };
  }

  override async check(checks: readonly PermissionCheck[]): Promise<PermissionCheckAnswer> {
    this.checkCalls.push(checks);
    return { results: checks.map((c) => ({ allowed: this.allow(c) })), epoch: 1 };
  }

  override async logout(): Promise<LogoutAnswer> {
    this.loggedOut = true;
    return this.logoutResult;
  }
}

@Injectable()
export class FakeLoginApi extends LoginApi {
  optionsResult: LoginOptions = {
    providers: [
      { id: 'corp', displayName: 'Corporate SSO', startUrl: '/auth/oidc/corp/start', available: true },
    ],
    localLogin: false,
    localLoginSecurityKey: false,
    publicContent: false,
    autoRedirect: null,
  };
  localLogins: { username: string; password: string; securityKey?: SecurityKeyAssertion }[] = [];
  /** The answer of `POST /auth/local/challenge`; an `ApiError` is thrown. */
  challengeResult: LocalChallenge | ApiError = {
    challenge: 'Y2hhbGxlbmdlLW9mLTMyLWJ5dGVzLWZvci10aGUta2V5',
    rpId: 'quader.example.com',
    timeoutMs: 120_000,
    keys: ['Xk3vQ2bN8sWm1pLr7tYc0A'],
  };
  challenges = 0;

  override async options(): Promise<LoginOptions> {
    return this.optionsResult;
  }

  override async localChallenge(): Promise<LocalChallenge> {
    this.challenges++;
    if (this.challengeResult instanceof ApiError) throw this.challengeResult;
    return this.challengeResult;
  }

  override async localLogin(username: string, password: string, securityKey?: SecurityKeyAssertion): Promise<void> {
    this.localLogins.push(securityKey ? { username, password, securityKey } : { username, password });
  }
}

/** The imprint and the privacy notice (R-UI-225): none by default, as an installation whose chart sets no text. */
@Injectable()
export class FakeLegalApi extends LegalApi {
  /** What every locale reads; `byLocale` overrides it per locale. */
  pagesResult: LegalPages | ApiError = { imprint: null, privacy: null };
  byLocale: Partial<Record<'en' | 'de', LegalPages>> = {};
  reads: ('en' | 'de')[] = [];

  override async pages(locale: 'en' | 'de'): Promise<LegalPages> {
    this.reads.push(locale);
    if (this.pagesResult instanceof ApiError) throw this.pagesResult;
    return structuredClone(this.byLocale[locale] ?? this.pagesResult);
  }
}

@Injectable()
export class FakePreferencesApi extends PreferencesApi {
  stored: Preferences = {
    locale: null,
    scheme: null,
    theme: null,
    timeFormat: null,
    keyboardShortcuts: true,
    revision: 1,
  };

  override async load(): Promise<LoadedPreferences> {
    return { preferences: this.stored, etag: `"${this.stored.revision}"` };
  }

  override async patch(
    patch: PreferencesPatch,
    etag: string,
  ): Promise<LoadedPreferences> {
    if (etag !== `"${this.stored.revision}"`) {
      throw new ApiError(412, { code: 'precondition_failed', currentEtag: `"${this.stored.revision}"` }, null);
    }
    this.stored = {
      ...this.stored,
      ...(patch as Partial<Preferences>),
      revision: this.stored.revision + 1,
    };
    return this.load();
  }
}

@Injectable()
export class FakeEncryptionApi extends EncryptionApi {
  statusResult: EncryptionStatus | ApiError = {
    answeredBy: 'quader-api-0',
    activeKeyId: '2026-10',
    keys: [
      { id: '2026-10', active: true, sealedValues: 14, canary: 'ok', activatedAt: '2026-10-02T08:14:00Z' },
      { id: '2026-04', active: false, sealedValues: 3, canary: 'ok' },
    ],
    replicas: [
      {
        name: 'quader-api-0',
        role: 'api',
        activeKeyId: '2026-10',
        keyIds: ['2026-04', '2026-10'],
      },
    ],
    ringsCompatible: true,
    lastReencryption: null,
  };
  reencryptKeys: string[] = [];

  override async status(): Promise<EncryptionStatus> {
    if (this.statusResult instanceof ApiError) throw this.statusResult;
    return this.statusResult;
  }

  override async reencrypt(idempotencyKey: string): Promise<string> {
    this.reencryptKeys.push(idempotencyKey);
    return 'job-1';
  }
}

/** A deletion pause a restore onto existing blob stores left (Q-BAK-130, Q-BAK-131), for the tests that show one. */
export function samplePause(over: Partial<DeletionPause> = {}): DeletionPause {
  return {
    paused: true,
    since: '2026-12-07T09:12:40Z',
    reason: 'restore of backup 20261206T020000Z-4f1c onto existing blob stores (R-BAK-025)',
    restore: { backupId: '20261206T020000Z-4f1c', orphans: 1284, orphanBytes: 7_340_032_000 },
    ...over,
  };
}

/** The deletion pause in memory: not paused by default; a resume ends it and is counted, or fails with `resumeFailure`. */
@Injectable()
export class FakeDeletionsApi extends DeletionsApi {
  current: DeletionPause | ApiError = { paused: false };
  resumeFailure: ApiError | null = null;
  resumes = 0;

  override async pause(): Promise<DeletionPause> {
    if (this.current instanceof ApiError) throw this.current;
    return this.current;
  }

  override async resume(): Promise<DeletionsResumed> {
    if (this.resumeFailure) throw this.resumeFailure;
    this.resumes++;
    const was = this.current instanceof ApiError ? { paused: false } : this.current;
    this.current = { paused: false };
    return was.paused ? { resumed: true, since: was.since, reason: was.reason } : { resumed: false };
  }
}

export function sampleReplica(over: Partial<Replica> = {}): Replica {
  return {
    name: 'quader-api-0',
    instanceUid: 'uid-0',
    version: '0.1.1',
    revision: 'abc',
    roles: ['api'],
    pool: null,
    state: 'ready',
    lost: false,
    startedAt: '2026-10-29T10:00:00Z',
    heartbeatAt: '2026-10-29T10:05:00Z',
    leases: [],
    node: 'node-a',
    checks: { database: { status: 'pass' } },
    degraded: [],
    valkey: {
      state: 'available',
      reasonCode: null,
      reason: null,
      circuit: 'closed',
      primary: 'valkey-0:6379',
      sentinelsReachable: 3,
      sentinelsConfigured: 3,
      serverVersion: '9.0.0',
      lastPrimaryChangeAt: null,
    },
    ...over,
  };
}

/** A scanner replica as `GET /api/v1/system/scanners` lists it (R-OPS-048): a ready image scanner unless changed. */
export function sampleScannerReplica(over: Partial<ScannerReplica> = {}): ScannerReplica {
  return {
    kind: 'trivy',
    instanceUid: 'scanner-uid-0',
    name: 'quader-vuln-scanner-trivy-7d9f6c5b8-abcde',
    node: 'node-a',
    version: '0.1.1',
    revision: 'abc',
    state: 'ready',
    reason: null,
    stateSince: '2026-11-21T08:00:00Z',
    lost: false,
    startedAt: '2026-11-21T08:00:00Z',
    heartbeatAt: '2026-11-21T09:00:00Z',
    toolVersion: '0.67.2',
    slots: { inUse: 0, total: 1 },
    database: null,
    calls: null,
    ...over,
  };
}

/**
 * The updater of the malware scanning (R-MAL-032, Q-OPS-224) as `GET /api/v1/system/scanners` lists it: its kind, and one ready replica
 * with freshclam's version, the set its directory holds and the build time of its newest daily, and no slots.
 */
export function withUpdater(list: ScannerList, over: Partial<ScannerReplica> = {}): ScannerList {
  return {
    kinds: [...list.kinds, { kind: 'freshclam', deployment: 'malware-updater-freshclam', purpose: 'malware', tool: 'freshclam', replicas: 'reporting' }],
    items: [
      ...list.items,
      sampleScannerReplica({
        kind: 'freshclam',
        instanceUid: 'updater-uid-1',
        name: 'quader-malware-updater-freshclam-7c9f5d6b8-m4k2t',
        toolVersion: '1.5.5',
        slots: { inUse: 0, total: 0 },
        database: { version: 'main-63.daily-28190.bytecode-339', builtAt: '2026-11-21T07:00:00Z' },
        ...over,
      }),
    ],
  };
}

/**
 * The scanners of an installation whose image scanning runs Grype, the default tool (R-VULN-057): the kind grype of the unit
 * vuln-scanner-grype with one ready replica that holds the given database, and ClamAV's as {@link sampleScanners} has it.
 */
export function sampleGrypeScanners(database: ScannerReplica['database'] = null): ScannerList {
  const list = sampleScanners();
  return {
    kinds: [{ kind: 'grype', deployment: 'vuln-scanner-grype', purpose: 'vuln', tool: 'Grype', replicas: 'reporting' }, ...list.kinds.filter((k) => k.kind !== 'trivy')],
    items: [
      sampleScannerReplica({ kind: 'grype', name: 'quader-vuln-scanner-grype-6f8d7c9b5-qwert', toolVersion: '0.122.1+syft.1.57.2.stereoscope.0.4.2.rpmdb.0.2.2.readers.1a2b3c4d.settings.1', database }),
      ...list.items.filter((r) => r.kind !== 'trivy'),
    ],
  };
}

/** The kinds of an installation of the chart and one ready replica of each (R-OPS-048). */
export function sampleScanners(over: Partial<ScannerList> = {}): ScannerList {
  return {
    kinds: [
      { kind: 'trivy', deployment: 'vuln-scanner-trivy', purpose: 'vuln', tool: 'Trivy', replicas: 'reporting' },
      { kind: 'clamav', deployment: 'malware-scanner-clamav', purpose: 'malware', tool: 'ClamAV', replicas: 'reporting' },
    ],
    items: [
      sampleScannerReplica(),
      sampleScannerReplica({
        kind: 'clamav',
        instanceUid: 'scanner-uid-1',
        name: 'quader-malware-scanner-clamav-6d9c7b5f4-x2v4q',
        toolVersion: '1.5.5',
        slots: { inUse: 1, total: 2 },
        database: { version: 'main-62.daily-27841.bytecode-339', builtAt: '2026-11-21T04:00:00Z' },
        // The call its slot in use holds, by its own report (R-MAL-041, Q-OPS-460).
        calls: [{ sha256: '9e11'.padEnd(64, '0'), since: '2026-11-21T08:59:40Z' }],
      }),
    ],
    ...over,
  };
}

/** The check of the release sampleInfo runs: the newest one. */
export function sampleReleaseCheck(over: Partial<ReleaseCheck> = {}): ReleaseCheck {
  return {
    enabled: true,
    declared: false,
    state: 'newest',
    running: { version: 'v0.1.1', builtAt: '2026-10-20T09:12:00Z', revision: 'abc' },
    newest: { version: 'v0.1.1', releasedAt: '2026-10-20T09:41:00Z', notesUrl: 'https://github.com/guided-traffic/quader/releases/tag/v0.1.1' },
    checkedAt: '2026-11-02T04:38:04Z',
    reason: null,
    httpStatus: null,
    ...over,
  };
}

export function sampleInfo(over: Partial<SystemInfo> = {}): SystemInfo {
  return {
    installationId: null,
    incarnation: null,
    answeredBy: { replica: 'quader-api-0', role: 'api' },
    version: { version: '0.1.1', revision: 'abc', buildTime: '2026-10-20T09:12:00Z', goVersion: 'go1.27.5' },
    baseUrl: 'https://quader.example.net',
    baseUrlSource: 'config',
    maintenanceMode: 'normal',
    replicas: {
      live: 2,
      ready: 2,
      versions: { '0.1.1': 2 },
      roles: {
        api: { live: 2, ready: 2, degraded: 0, nodes: 2 },
        packages: { live: 0, ready: 0, degraded: 0, nodes: 0 },
        worker: { live: 0, ready: 0, degraded: 0, nodes: 0 },
      },
    },
    database: {
      serverVersion: '17.2',
      schemaVersion: 12,
      supportedSchemaVersions: [12],
      poolerMode: 'none',
      pools: {},
    },
    valkey: {
      mode: 'sentinel',
      primaryName: 'quader',
      sentinels: 3,
      tls: 'verify',
      keyPrefix: 'quader:',
      keyspace: null,
      degradedReplicas: 0,
    },
    objectStore: {
      connections: [{ id: 'default', endpoint: 'https://s3.example.net', bucket: 'quader', prefix: '', credentialSource: 'static', encrypted: false, drain: false }],
    },
    backup: null,
    features: { tracing: false, webhooks: false, configAsCode: false },
    formats: [],
    runtime: { goos: 'linux', goarch: 'amd64', gomaxprocs: 2, memoryLimitBytes: 0 },
    ...over,
  };
}

/** Two workers, the first with three downloads and a mirror pass, the second at rest; twelve downloads wait. */
export function sampleWorkerLoad(): WorkerLoad {
  const slots = (downloads: number, mirror: number): WorkerLoad['workers'][number]['queues'] => [
    { queue: 'downloads', maximum: 4, slots: 3, busy: downloads },
    { queue: 'mirror', maximum: 2, slots: 2, busy: mirror },
    { queue: 'index', maximum: 2, slots: 2, busy: 0 },
    { queue: 'contents', maximum: 4, slots: 4, busy: 0 },
  ];
  return {
    queues: [
      { queue: 'downloads', maximum: 4, slots: 3, busy: 3, waiting: 12 },
      { queue: 'mirror', maximum: 2, slots: 2, busy: 1, waiting: 0 },
      { queue: 'index', maximum: 2, slots: 2, busy: 0, waiting: 0 },
      { queue: 'contents', maximum: 4, slots: 4, busy: 0, waiting: 0 },
    ],
    workers: [
      { name: 'quader-worker-0', node: 'node-a', pool: null, state: 'ready', bytesPerSecond: 48_234_496, downloads: 4, queues: slots(3, 1) },
      { name: 'quader-worker-1', node: 'node-b', pool: null, state: 'ready', bytesPerSecond: 0, downloads: 0, queues: slots(0, 0) },
    ],
  };
}

@Injectable()
export class FakeSystemApi extends SystemApi {
  infoResult: SystemInfo = sampleInfo();
  replicasResult: readonly Replica[] = [
    sampleReplica(),
    sampleReplica({ name: 'quader-api-1', instanceUid: 'uid-1', node: 'node-b' }),
  ];

  override async info(): Promise<SystemInfo> {
    return this.infoResult;
  }

  scannersResult: ScannerList | ApiError = sampleScanners();
  scannersReads = 0;

  override async scanners(): Promise<ScannerList> {
    this.scannersReads++;
    if (this.scannersResult instanceof ApiError) throw this.scannersResult;
    return structuredClone(this.scannersResult);
  }

  /** The load of the workers (R-OPS-003); a chosen number is put in force as the API does, the maximum as no choice. */
  workersResult: WorkerLoad | ApiError = sampleWorkerLoad();
  workersReads = 0;
  slotWrites: WorkerSlots[] = [];

  override async workers(): Promise<WorkerLoad> {
    this.workersReads++;
    if (this.workersResult instanceof ApiError) throw this.workersResult;
    return structuredClone(this.workersResult);
  }

  override async setWorkerSlots(input: WorkerSlots): Promise<WorkerSlots> {
    this.slotWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    if (this.workersResult instanceof ApiError) throw this.workersResult;
    const chosen = (q: WorkerQueue['queue'], maximum: number): number => Math.min(input.slots[q] ?? maximum, maximum);
    this.workersResult = {
      queues: this.workersResult.queues.map((q) => ({ ...q, slots: chosen(q.queue, q.maximum) })),
      workers: this.workersResult.workers.map((w) => ({ ...w, queues: w.queues.map((q) => ({ ...q, slots: chosen(q.queue, q.maximum) })) })),
    };
    return structuredClone(input);
  }

  overviewResult: SystemOverview | ApiError = sampleOverview();

  override async replicas(): Promise<readonly Replica[]> {
    return this.replicasResult;
  }

  override async overview(): Promise<SystemOverview> {
    if (this.overviewResult instanceof ApiError) throw this.overviewResult;
    return this.overviewResult;
  }

  /** The stored banner and mode, which the setters replace the way the API does (R-OPS-024, R-OPS-025). */
  bannerResult: Banner | ApiError = { enabled: false };
  maintenanceResult: MaintenanceMode | ApiError = { mode: 'normal', cacheFill: true };
  bannerWrites: BannerInput[] = [];
  maintenanceWrites: MaintenanceInput[] = [];
  bannerReads = 0;
  maintenanceReads = 0;
  /** Set to make the next write answer this problem. */
  writeError: ApiError | null = null;

  override async banner(): Promise<Banner> {
    this.bannerReads++;
    if (this.bannerResult instanceof ApiError) throw this.bannerResult;
    return structuredClone(this.bannerResult);
  }

  override async setBanner(input: BannerInput): Promise<Banner> {
    this.bannerWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    this.bannerResult = {
      enabled: input.enabled,
      severity: input.severity ?? 'info',
      ...(input.title ? { title: input.title } : {}),
      ...(input.message ? { message: input.message } : {}),
    };
    return structuredClone(this.bannerResult);
  }

  /** The stored default form of a time (R-UI-251), which the setter replaces as the API does. */
  timeFormatResult: TimeFormatSetting | ApiError = { timeFormat: 'dmy-weekday' };
  timeFormatWrites: TimeFormatSetting[] = [];

  override async timeFormat(): Promise<TimeFormatSetting> {
    if (this.timeFormatResult instanceof ApiError) throw this.timeFormatResult;
    return structuredClone(this.timeFormatResult);
  }

  override async setTimeFormat(input: TimeFormatSetting): Promise<TimeFormatSetting> {
    this.timeFormatWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    this.timeFormatResult = { timeFormat: input.timeFormat };
    return structuredClone(this.timeFormatResult);
  }

  /** The installation's theme (R-UI-294), which the setter replaces as the API does; a declared one refuses the write with 409. */
  themeResult: ThemeSetting | ApiError = { theme: 'warm', declared: false };
  themeWrites: ThemeSettingInput[] = [];

  override async theme(): Promise<ThemeSetting> {
    if (this.themeResult instanceof ApiError) throw this.themeResult;
    return structuredClone(this.themeResult);
  }

  override async setTheme(input: ThemeSettingInput): Promise<ThemeSetting> {
    this.themeWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    if (!(this.themeResult instanceof ApiError) && this.themeResult.declared) {
      throw new ApiError(409, { code: 'managed_by_config', title: 'Conflict', status: 409 }, null);
    }
    this.themeResult = { theme: input.theme, declared: false };
    return structuredClone(this.themeResult);
  }

  /** The stored check for newer versions (R-OPS-1080), whose switch the setter turns as the API does. */
  releaseResult: ReleaseCheck | ApiError = sampleReleaseCheck();
  releaseWrites: ReleaseCheckInput[] = [];

  override async releaseCheck(): Promise<ReleaseCheck> {
    if (this.releaseResult instanceof ApiError) throw this.releaseResult;
    return structuredClone(this.releaseResult);
  }

  override async setReleaseCheck(input: ReleaseCheckInput): Promise<ReleaseCheck> {
    this.releaseWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    this.releaseResult = sampleReleaseCheck(input.enabled ? {} : { enabled: false, state: 'off', newest: null, checkedAt: null });
    return structuredClone(this.releaseResult);
  }

  /** The contact address for the registries that ask for one (R-REPO-11280), none as a fresh installation has it. */
  contactResult: UpstreamContact = { address: '', registries: [{ id: 'packagist', displayName: 'Packagist' }] };
  contactWrites: UpstreamContactInput[] = [];

  override async upstreamContact(): Promise<UpstreamContact> {
    return structuredClone(this.contactResult);
  }

  override async setUpstreamContact(input: UpstreamContactInput): Promise<UpstreamContact> {
    this.contactWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    this.contactResult = { ...this.contactResult, address: input.address };
    return structuredClone(this.contactResult);
  }

  override async maintenance(): Promise<MaintenanceMode> {
    this.maintenanceReads++;
    if (this.maintenanceResult instanceof ApiError) throw this.maintenanceResult;
    return structuredClone(this.maintenanceResult);
  }

  override async setMaintenance(input: MaintenanceInput): Promise<MaintenanceMode> {
    this.maintenanceWrites.push(structuredClone(input));
    if (this.writeError) throw this.writeError;
    this.maintenanceResult =
      input.mode === 'normal'
        ? { mode: 'normal', cacheFill: true }
        : {
            mode: 'read_only',
            cacheFill: input.cacheFill ?? true,
            ...(input.message ? { message: input.message } : {}),
            retryAfterSeconds: input.retryAfterSeconds ?? 300,
            since: '2026-11-09T12:00:00Z',
            by: 'alice',
          };
    return structuredClone(this.maintenanceResult);
  }
}

/** A replica's heartbeat measurements (Q-OPS-175). */
export function sampleRuntime(over: Partial<ReplicaRuntime> = {}): ReplicaRuntime {
  return {
    sampledAt: '2026-11-06T10:00:00Z',
    windowSeconds: 5,
    requests: 120,
    errors: 0,
    inFlight: 3,
    latencyMs: { p50: 4, p95: 18, p99: 40 },
    cpuCores: 0.25,
    cpuLimitCores: 2,
    memoryBytes: 180 * 1024 * 1024,
    memoryLimitBytes: 1024 * 1024 * 1024,
    goroutines: 140,
    ...over,
  };
}

/** The counts and the stored content of the admin dashboard (Q-OPS-175). */
export function sampleOverview(over: Partial<SystemOverview> = {}): SystemOverview {
  return {
    computedAt: '2026-11-06T10:00:00Z',
    cacheSeconds: 30,
    counts: {
      repositories: { total: 8, byClass: { local: 3, remote: 3, virtual: 1, system: 1 } },
      packages: 412,
      packageVersions: 1870,
      users: 24,
      groups: 5,
      serviceAccounts: 3,
      activeTokens: 11,
      projects: 2,
      endpoints: 2,
      bastions: 1,
    },
    artifacts: { count: 1926, bytes: 14_602_888_806 },
    storage: { blobs: 5120, bytes: 9_126_805_504, pendingDeletion: 12 },
    jobs: { queued: 1, running: 2, failedLast24h: 0 },
    ...over,
  };
}

/** Providers that replace every interface-backed service with its in-memory fake. */
export function provideFakeApis(): Provider[] {
  return [
    // The views' reads bound to the fakes below, as the application binds them to its services (R-UI-223).
    ...provideViewReads(),
    { provide: SessionApi, useClass: FakeSessionApi },
    { provide: LoginApi, useClass: FakeLoginApi },
    { provide: LegalApi, useClass: FakeLegalApi },
    { provide: PreferencesApi, useClass: FakePreferencesApi },
    { provide: EncryptionApi, useClass: FakeEncryptionApi },
    { provide: DeletionsApi, useClass: FakeDeletionsApi },
    { provide: SystemApi, useClass: FakeSystemApi },
    // >>> M1 ui-b
    ...provideAccessFakes(),
    // <<< M1 ui-b
    // >>> M1 ui-a
    ...provideCatalogFakes(),
    // <<< M1 ui-a
    // >>> M2 ui-packages
    ...providePackageFakes(),
    ...provideGuideFakes(),
    // <<< M2 ui-packages
    ...provideProjectFakes(),
    ...providePictureFakes(),
    // >>> M4 ci
    ...provideCiFakes(),
    // <<< M4 ci
    // >>> M5b bastion
    ...provideBastionFakes(),
    // <<< M5b bastion
    // >>> M4b vulnerabilities
    ...provideVulnerabilityFakes(),
    // <<< M4b vulnerabilities
    // >>> G2 backups
    ...provideBackupFakes(),
    // <<< G2 backups
    // >>> F0 ansible
    ...provideAnsibleFakes(),
    ...provideNuGetFakes(),
    ...provideNpmFakes(),
    ...provideHelmFakes(),
    ...provideGoFakes(),
    ...provideComposerFakes(),
    ...provideHuggingFaceFakes(),
    ...providePypiFakes(),
    ...provideMavenFakes(),
    ...providePubFakes(),
    ...provideVsxFakes(),
    ...provideRubygemsFakes(),
    ...provideHexFakes(),
    // <<< F0 ansible
    // >>> T17 deb
    ...provideDebFakes(),
    ...provideIndexStateFakes(),
    ...provideSigningKeysFakes(),
    // <<< T17 deb
    // >>> RPM-11 rpm
    ...provideRpmFakes(),
    // <<< RPM-11 rpm
    ...provideApkFakes(),
    ...provideCondaFakes(),
    ...provideCranFakes(),
    // >>> TF-5 terraform
    ...provideTerraformFakes(),
    ...provideOllamaFakes(),
    // <<< TF-5 terraform
    // >>> T-22 search
    ...provideSearchFakes(),
    // <<< T-22 search
    // >>> W-26 limits
    ...provideLimitsFakes(),
    // <<< W-26 limits
    // >>> upstream
    ...provideUpstreamFakes(),
    // <<< upstream
    // >>> malware
    ...provideMalwareFakes(),
    // <<< malware
    // >>> download-links
    ...provideDownloadLinksFakes(),
    // <<< download-links
    ...provideFileLinksFakes(),
    // >>> signatures
    ...provideSignatureFakes(),
    ...provideSigningFakes(),
    // <<< signatures
    // >>> storage connections
    ...provideStorageFakes(),
    ...provideStorageQuotaFakes(),
    // <<< storage connections
    // >>> T-24 downloads
    ...provideRemoteDownloadsFakes(),
    ...provideUpstreamCatalogueFakes(),
    // <<< T-24 downloads
    // >>> T-26 upstream downloads
    ...provideUpstreamDownloadsFakes(),
    // <<< T-26 upstream downloads
    ...provideCleanupFakes(),
    ...provideClaimsFakes(),
    ...provideOwnershipFakes(),
    ...provideCliLoginFakes(),
    ...provideExplainFakes(),
    ...providePropertiesFakes(),
    ...provideOutboundProxiesFakes(),
    ...provideAgentSettingsFakes(),
    ...provideAgentFakes(),
    ...provideClientCertificatesFakes(),
    ...provideCopyFakes(),
    ...provideTrashFakes(),
  ];
}
