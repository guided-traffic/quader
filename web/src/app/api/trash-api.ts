import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { JobReference } from './jobs-api';
import { Page, PageFetcher } from './pagination';
import { Schema } from './types';

/* The trash can (tag `trash-can`, storage.md R-STOR-022, R-STOR-023): its deletions, their files, the restore and the removal for good. */

/** One deletion: what one delete call, overwrite or cleanup rule's removal trashed (Q-STOR-748). */
export type TrashOperation = Schema<'TrashOperation'>;
/** Why the purge could not remove a deletion for good (Q-STOR-859); an administrator's. */
export type TrashPurgeFailure = Schema<'TrashPurgeFailure'>;
/** One trashed file of a deletion. */
export type TrashEntry = Schema<'TrashEntry'>;
export type TrashRestoreResult = Schema<'TrashRestoreResult'>;
/** Whether a deletion in a local repository goes to the trash can, and the days it stays (Q-STOR-749). */
export type TrashSettings = Schema<'StorageTrashSettings'>;

/** A restore answers what it did (200), or the job that runs it (202, R-API-015): above the synchronous bound, or where an upstream has to
 *  be asked first. The job's result is a `TrashRestoreResult`. */
export type TrashRestoreOutcome =
  | { readonly done: true; readonly result: TrashRestoreResult }
  | { readonly done: false; readonly job: JobReference };

/** The deletions a list asks for: one repository's, at a path and below it; none for every repository the caller sees. */
export interface TrashFilter {
  readonly repository?: string;
  readonly path?: string;
  /** Only the deletions the purge could not remove for good (Q-STOR-859). */
  readonly purgeFailed?: boolean;
}

/**
 * The trash can's API. The server decides each deletion on its path: it lists one where the caller holds `deploy` or `manage`, restores
 * one for `deploy` and `delete` and removes one for good for `delete` or `manage`; a refusal of the whole request is an `ApiError`.
 * Emptying every repository's trash can is a system administrator's.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpTrashApi) })
export abstract class TrashApi {
  /** `GET /api/v1/trash-can/operations`: the deletions, newest first. */
  abstract operations(filter: TrashFilter): PageFetcher<TrashOperation>;
  /** `GET /api/v1/trash-can/operations?repository=…&operationId=…`: one deletion of a repository, null where it is gone or not seen. */
  abstract deletion(repository: string, operationId: string): Promise<TrashOperation | null>;
  /** `GET /api/v1/trash-can/items?operationId=…`: one page of a deletion's files. */
  abstract items(operationId: string, limit: number): Promise<Page<TrashEntry>>;
  /** `GET /api/v1/trash-can/items?operationId=…`: every page of a deletion's files, for the page that lists them all (Q-UI-2091). */
  abstract files(operationId: string): PageFetcher<TrashEntry>;
  /** `POST /api/v1/trash-can/restorations`: a deletion back where it was; with `overwrite` a live file at its path goes to the trash. */
  abstract restore(operationId: string, overwrite: boolean): Promise<TrashRestoreOutcome>;
  /** `DELETE /api/v1/trash-can/items?operationId=…`: a deletion removed for good. */
  abstract remove(operationId: string): Promise<void>;
  /** `POST /api/v1/trash-can/purge`: the job that empties every repository's trash can. */
  abstract purge(): Promise<JobReference>;
  /** `GET /api/v1/trash-can/settings`: what a delete dialog says (Q-API-539). */
  abstract settings(): Promise<TrashSettings>;
}

@Injectable()
export class HttpTrashApi extends TrashApi {
  private readonly client = inject(ApiClient);

  operations(filter: TrashFilter): PageFetcher<TrashOperation> {
    return this.client.page<TrashOperation>('/api/v1/trash-can/operations', {
      repository: filter.repository,
      path: filter.path || undefined,
      purgeFailed: filter.purgeFailed || undefined,
    });
  }

  async deletion(repository: string, operationId: string): Promise<TrashOperation | null> {
    const page = await this.client.page<TrashOperation>('/api/v1/trash-can/operations', {
      repository,
      operationId,
    })(null, 1);
    return page.items[0] ?? null;
  }

  files(operationId: string): PageFetcher<TrashEntry> {
    return this.client.page<TrashEntry>('/api/v1/trash-can/items', { operationId });
  }

  async items(operationId: string, limit: number): Promise<Page<TrashEntry>> {
    return (
      await this.client.getJson<Page<TrashEntry>>('/api/v1/trash-can/items', {
        params: { operationId, limit },
      })
    ).body;
  }

  async restore(operationId: string, overwrite: boolean): Promise<TrashRestoreOutcome> {
    const r = await this.client.post<TrashRestoreResult | { job: JobReference }>(
      '/api/v1/trash-can/restorations',
      { operationId, overwrite },
    );
    return r.status === 202 && 'job' in r.body
      ? { done: false, job: r.body.job }
      : { done: true, result: r.body as TrashRestoreResult };
  }

  async remove(operationId: string): Promise<void> {
    await this.client.delete('/api/v1/trash-can/items', { params: { operationId } });
  }

  async purge(): Promise<JobReference> {
    return (await this.client.post<{ job: JobReference }>('/api/v1/trash-can/purge')).body.job;
  }

  async settings(): Promise<TrashSettings> {
    return (await this.client.getJson<TrashSettings>('/api/v1/trash-can/settings')).body;
  }
}
