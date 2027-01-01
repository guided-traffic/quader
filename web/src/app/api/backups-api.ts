import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { PageFetcher } from './pagination';
import { cleanQuery, seg } from './query';
import { Schema } from './types';

/*
 * The backup job as the management API shows it (R-API-050): its runs, its summary, the stored backups the newest listing run
 * found and the verifications of the target (R-BAK-019). Read-only by design: no operation starts, deletes, verifies or restores a backup (Q-API-10), so this service has no
 * method that is not a GET.
 */

export type BackupRun = Schema<'BackupRun'>;
export type BackupSummary = Schema<'BackupSummary'>;
export type StoredBackup = Schema<'StoredBackup'>;
export type RefusedBackup = Schema<'RefusedBackup'>;
export type StoredBackups = Schema<'StoredBackups'>;
export type BackupProgress = Schema<'BackupProgress'>;
export type BackupVerification = Schema<'BackupVerification'>;
export type BackupVerificationStatus = Schema<'BackupVerificationStatus'>;
export type BackupVerificationLast = Schema<'BackupVerificationLast'>;

/** The operations of a run (`backup_run.operation`, R-BAK-009); a verification is no run, it has a list of its own (Q-BAK-85). */
export const BACKUP_OPERATIONS = ['create', 'delete'] as const;

/** The states of a run (R-BAK-009), in the order of its life. */
export const BACKUP_STATES = [
  'starting',
  'snapshot',
  'copying',
  'finalizing',
  'pruning',
  'completed',
  'completed_with_warnings',
  'failed',
  'interrupted',
  'abandoned',
] as const;

/** The states in which a run has not ended (R-BAK-010). */
export const BACKUP_ACTIVE_STATES: readonly string[] = [
  'starting',
  'snapshot',
  'copying',
  'finalizing',
  'pruning',
];

export interface BackupRunFilters {
  readonly operation?: string;
  readonly state?: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpBackupsApi) })
export abstract class BackupsApi {
  abstract runs(filters: BackupRunFilters): PageFetcher<BackupRun>;
  abstract run(id: string): Promise<BackupRun>;
  abstract summary(): Promise<BackupSummary>;
  /** The verifications of the target, newest first (R-BAK-019, `GET /api/v1/system/backups/verifications`). */
  abstract verifications(): PageFetcher<BackupVerification>;
}

@Injectable()
export class HttpBackupsApi extends BackupsApi {
  private readonly client = inject(ApiClient);

  runs(filters: BackupRunFilters): PageFetcher<BackupRun> {
    return this.client.page<BackupRun>('/api/v1/system/backups', cleanQuery(filters));
  }

  async run(id: string): Promise<BackupRun> {
    return (await this.client.getJson<BackupRun>(`/api/v1/system/backups/${seg(id)}`)).body;
  }

  async summary(): Promise<BackupSummary> {
    return (await this.client.get('/api/v1/system/backups/summary')).body;
  }

  verifications(): PageFetcher<BackupVerification> {
    return this.client.page<BackupVerification>('/api/v1/system/backups/verifications', {});
  }
}
