import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

export type SystemInfo = Schema<'SystemInfo'>;
export type Replica = Schema<'Replica'>;
export type ValkeyView = Schema<'ValkeyView'>;
export type RoleSummary = Schema<'RoleSummary'>;
export type ReplicaRuntime = Schema<'ReplicaRuntime'>;
export type SystemOverview = Schema<'SystemOverview'>;
export type Banner = Schema<'Banner'>;
export type BannerInput = Schema<'BannerInput'>;
export type MaintenanceMode = Schema<'MaintenanceMode'>;
export type MaintenanceInput = Schema<'MaintenanceInput'>;
/** The installation's default form of a time (R-UI-251). */
export type TimeFormatSetting = Schema<'TimeFormatSetting'>;
/** The running and the newest released version of Quader and the daily check (R-OPS-1080). */
export type ReleaseCheck = Schema<'ReleaseCheck'>;
export type ReleaseCheckInput = Schema<'ReleaseCheckInput'>;
export type UpstreamContact = Schema<'UpstreamContact'>;
export type UpstreamContactInput = Schema<'UpstreamContactInput'>;
/** The installation's theme (R-UI-294) and whether the configuration declares it. */
export type ThemeSetting = Schema<'ThemeSetting'>;
export type ThemeSettingInput = Schema<'ThemeSettingInput'>;
/** The kinds of scanner and the scanner replicas (R-OPS-048). */
export type ScannerList = Schema<'ScannerList'>;
export type ScannerKind = Schema<'ScannerKind'>;
export type ScannerReplica = Schema<'ScannerReplica'>;
/** What the workers run now and how much of it at once (R-OPS-003). */
export type WorkerLoad = Schema<'WorkerLoad'>;
export type WorkerQueue = Schema<'WorkerQueue'>;
export type WorkerSlots = Schema<'WorkerSlots'>;

/**
 * Replica registry and installation facts: `GET /api/v1/system/info` and `/system/replicas`; the counts and the stored
 * content of the admin dashboard: `/system/overview` (Q-OPS-175).
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpSystemApi) })
export abstract class SystemApi {
  abstract info(): Promise<SystemInfo>;
  abstract replicas(): Promise<readonly Replica[]>;
  /** `GET /api/v1/system/scanners` (R-OPS-048, Q-OPS-223): the kinds of scanner and every scanner replica that reported itself. */
  abstract scanners(): Promise<ScannerList>;
  /** `GET /api/v1/system/workers` (R-OPS-003): the live workers, their speed and their busy slots, and what waits. */
  abstract workers(): Promise<WorkerLoad>;
  /** `PUT /api/v1/system/workers/slots` (R-ARCH-016): the whole choice; the answer leaves out a queue that runs its maximum. */
  abstract setWorkerSlots(input: WorkerSlots): Promise<WorkerSlots>;
  abstract overview(): Promise<SystemOverview>;
  /** `GET /api/v1/system/banner` (R-OPS-025): public, because the sign-in page shows it. */
  abstract banner(): Promise<Banner>;
  /** `PUT /api/v1/system/banner`; the answer is the banner after the change. */
  abstract setBanner(input: BannerInput): Promise<Banner>;
  /** `GET /api/v1/system/maintenance` (R-OPS-024): any authenticated caller. */
  abstract maintenance(): Promise<MaintenanceMode>;
  /** `PUT /api/v1/system/maintenance`; the answer is the mode after the change. */
  abstract setMaintenance(input: MaintenanceInput): Promise<MaintenanceMode>;
  /** `GET /api/v1/system/time-format` (R-UI-251): public, because the sign-in page writes times in it. */
  abstract timeFormat(): Promise<TimeFormatSetting>;
  /** `PUT /api/v1/system/time-format`; the answer is the default after the change. */
  abstract setTimeFormat(input: TimeFormatSetting): Promise<TimeFormatSetting>;
  /** `GET /api/v1/system/theme` (R-UI-294): public, because the sign-in page shows it. */
  abstract theme(): Promise<ThemeSetting>;
  /** `PUT /api/v1/system/theme`; the answer is the theme after the change, 409 `managed_by_config` while the configuration declares it. */
  abstract setTheme(input: ThemeSettingInput): Promise<ThemeSetting>;
  /** `GET /api/v1/system/release-check` (R-OPS-1080): what the last daily check stored; the read asks nobody outside. */
  abstract releaseCheck(): Promise<ReleaseCheck>;
  /** `PUT /api/v1/system/release-check`: the daily check on or off, 409 `managed_by_config` while the configuration declares it. */
  abstract setReleaseCheck(input: ReleaseCheckInput): Promise<ReleaseCheck>;
  /** `GET /api/v1/system/upstream-contact` (R-REPO-11280): the contact address, empty for none, and the registries that receive it. */
  abstract upstreamContact(): Promise<UpstreamContact>;
  /** `PUT /api/v1/system/upstream-contact`; an empty address clears it, 422 at `/address` for what is no plain e-mail address. */
  abstract setUpstreamContact(input: UpstreamContactInput): Promise<UpstreamContact>;
}

@Injectable()
export class HttpSystemApi extends SystemApi {
  private readonly client = inject(ApiClient);

  async info(): Promise<SystemInfo> {
    return (await this.client.get('/api/v1/system/info')).body;
  }

  async replicas(): Promise<readonly Replica[]> {
    return (await this.client.get('/api/v1/system/replicas')).body.items;
  }

  async scanners(): Promise<ScannerList> {
    return (await this.client.get('/api/v1/system/scanners')).body;
  }

  async workers(): Promise<WorkerLoad> {
    return (await this.client.get('/api/v1/system/workers')).body;
  }

  async setWorkerSlots(input: WorkerSlots): Promise<WorkerSlots> {
    return (await this.client.putJson<WorkerSlots>('/api/v1/system/workers/slots', input)).body;
  }

  async overview(): Promise<SystemOverview> {
    return (await this.client.get('/api/v1/system/overview')).body;
  }

  async banner(): Promise<Banner> {
    return (await this.client.get('/api/v1/system/banner')).body;
  }

  async setBanner(input: BannerInput): Promise<Banner> {
    return (await this.client.putJson<Banner>('/api/v1/system/banner', input)).body;
  }

  async maintenance(): Promise<MaintenanceMode> {
    return (await this.client.get('/api/v1/system/maintenance')).body;
  }

  async setMaintenance(input: MaintenanceInput): Promise<MaintenanceMode> {
    return (await this.client.putJson<MaintenanceMode>('/api/v1/system/maintenance', input)).body;
  }

  async timeFormat(): Promise<TimeFormatSetting> {
    return (await this.client.get('/api/v1/system/time-format')).body;
  }

  async setTimeFormat(input: TimeFormatSetting): Promise<TimeFormatSetting> {
    return (await this.client.putJson<TimeFormatSetting>('/api/v1/system/time-format', input)).body;
  }

  async theme(): Promise<ThemeSetting> {
    return (await this.client.get('/api/v1/system/theme')).body;
  }

  async setTheme(input: ThemeSettingInput): Promise<ThemeSetting> {
    return (await this.client.putJson<ThemeSetting>('/api/v1/system/theme', input)).body;
  }

  async releaseCheck(): Promise<ReleaseCheck> {
    return (await this.client.get('/api/v1/system/release-check')).body;
  }

  async setReleaseCheck(input: ReleaseCheckInput): Promise<ReleaseCheck> {
    return (await this.client.putJson<ReleaseCheck>('/api/v1/system/release-check', input)).body;
  }

  async upstreamContact(): Promise<UpstreamContact> {
    return (await this.client.get('/api/v1/system/upstream-contact')).body;
  }

  async setUpstreamContact(input: UpstreamContactInput): Promise<UpstreamContact> {
    return (await this.client.putJson<UpstreamContact>('/api/v1/system/upstream-contact', input)).body;
  }
}

/** The deletion pause (ha-and-helm.md R-HA-025) and what a resume ended (backup-and-restore.md Q-BAK-130). */
export type DeletionPause = Schema<'DeletionPause'>;
export type DeletionsResumed = Schema<'DeletionsResumed'>;

/**
 * The deletion pause on Settings › Storage (Q-BAK-130): `GET /api/v1/system/maintenance/deletions` for every reader of the page and
 * `POST …/resume` for an instance administrator.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpDeletionsApi) })
export abstract class DeletionsApi {
  abstract pause(): Promise<DeletionPause>;
  /** Ends the pause as the caller; `resumed: false` when none was set. */
  abstract resume(): Promise<DeletionsResumed>;
}

@Injectable()
export class HttpDeletionsApi extends DeletionsApi {
  private readonly client = inject(ApiClient);

  async pause(): Promise<DeletionPause> {
    return (await this.client.get('/api/v1/system/maintenance/deletions')).body;
  }

  async resume(): Promise<DeletionsResumed> {
    return (await this.client.post<DeletionsResumed>('/api/v1/system/maintenance/deletions/resume')).body;
  }
}

// >>> M1 ui-a
/** `GET /api/v1/system/encryption` (R-API-049), from the generated document (Q-UI-12). */
export type EncryptionStatus = Schema<'EncryptionStatus'>;
// <<< M1 ui-a

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpEncryptionApi) })
export abstract class EncryptionApi {
  abstract status(): Promise<EncryptionStatus>;
  /** `POST /api/v1/system/tasks/secrets-reencrypt/run`; resolves with the job id. */
  abstract reencrypt(idempotencyKey: string): Promise<string>;
}

@Injectable()
export class HttpEncryptionApi extends EncryptionApi {
  private readonly client = inject(ApiClient);

  async status(): Promise<EncryptionStatus> {
    return (await this.client.get('/api/v1/system/encryption')).body;
  }

  async reencrypt(idempotencyKey: string): Promise<string> {
    // >>> M1 ui-a
    const r = await this.client.post<{ job: { id: string } }>(
      '/api/v1/system/tasks/secrets-reencrypt/run',
      undefined,
      { idempotencyKey },
    );
    return r.body.job.id;
    // <<< M1 ui-a
  }
}
