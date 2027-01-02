import { Injectable, Provider } from '@angular/core';
import { JobReference } from '../jobs-api';
import { Page, PageFetcher } from '../pagination';
import { ApiError } from '../problem';
import {
  TrashApi,
  TrashEntry,
  TrashFilter,
  TrashOperation,
  TrashRestoreOutcome,
  TrashRestoreResult,
  TrashSettings,
} from '../trash-api';

/** A deletion of one file of a generic repository, by anna, two days ago, kept 14 days. */
export function trashOperation(over: Partial<TrashOperation> = {}): TrashOperation {
  return {
    id: '3f6c2a1e-6c1d-4b7e-9a51-0e4f2d7c9b10',
    repository: 'web/generic-local',
    format: 'generic',
    path: 'installers/1.4/QuaderSetup.msi',
    cause: 'delete',
    package: null,
    version: null,
    items: 1,
    bytes: 48211,
    trashedAt: '2026-12-12T09:12:44Z',
    trashedBy: 'user:anna',
    expiresAt: '2026-12-26T09:12:44Z',
    ...over,
  };
}

/** A trashed file of the deletion `trashOperation()`. */
export function trashEntry(over: Partial<TrashEntry> = {}): TrashEntry {
  return {
    id: 81233,
    repository: 'web/generic-local',
    path: 'installers/1.4/QuaderSetup.msi',
    kind: 'file',
    size: 48211,
    sha256: '9f2c1d0b6a1e7b6f0c4e2a9d8b7f6e5d4c3b2a1908f7e6d5c4b3a2918f7e6d5c',
    trashedAt: '2026-12-12T09:12:44Z',
    trashedBy: 'user:anna',
    operationId: '3f6c2a1e-6c1d-4b7e-9a51-0e4f2d7c9b10',
    expiresAt: '2026-12-26T09:12:44Z',
    ...over,
  };
}

/** A restore that brought `n` files back and skipped none. */
export function restoreResult(over: Partial<TrashRestoreResult> = {}): TrashRestoreResult {
  return { restored: 1, skipped: 0, messages: [], ...over };
}

/** One call of the fake that changes something: the operation and its arguments. */
export interface TrashCall {
  readonly op: 'restore' | 'remove' | 'purge';
  readonly operationId?: string;
  readonly overwrite?: boolean;
}

/**
 * The trash can in memory: `deletions` are listed (filtered by repository, path prefix and a failed purge), `entries` by their deletion; a restore is
 * answered by `restoreAnswer`, and a restore or a removal that answers takes its deletion off the list. `failure` makes the next call
 * that changes something fail as a refusal of the whole request does.
 */
@Injectable()
export class FakeTrashApi extends TrashApi {
  deletions: TrashOperation[] = [];
  entries: TrashEntry[] = [];
  settingsValue: TrashSettings = { enabled: true, retentionDays: 14 };
  calls: TrashCall[] = [];
  /** The filters the lists were read with, in order. */
  reads: TrashFilter[] = [];
  restoreAnswer: (operationId: string, overwrite: boolean) => TrashRestoreOutcome = () => ({
    done: true,
    result: restoreResult(),
  });
  purgeJob: JobReference = {
    id: '01933b2a-7c41-7d1e-9a52-3f0e4b8c2d99',
    kind: 'trash-purge',
    state: 'queued',
    href: '/api/v1/system/jobs/01933b2a-7c41-7d1e-9a52-3f0e4b8c2d99',
  };
  failure: ApiError | null = null;

  override operations(filter: TrashFilter): PageFetcher<TrashOperation> {
    return async (): Promise<Page<TrashOperation>> => {
      this.reads.push(filter);
      const items = this.deletions.filter(
        (d) =>
          (!filter.repository || d.repository === filter.repository) &&
          (!filter.purgeFailed || !!d.purgeFailure) &&
          (!filter.path || d.path === filter.path || d.path.startsWith(`${filter.path}/`)),
      );
      return { items, nextCursor: null };
    };
  }

  override async deletion(repository: string, operationId: string): Promise<TrashOperation | null> {
    return this.deletions.find((d) => d.repository === repository && d.id === operationId) ?? null;
  }

  /** Pages of `limit` entries; the cursor is the index of the next one. */
  override files(operationId: string): PageFetcher<TrashEntry> {
    return async (cursor, limit = 50): Promise<Page<TrashEntry>> => {
      const all = this.entries.filter((e) => e.operationId === operationId);
      const from = cursor ? Number(cursor) : 0;
      const next = from + limit;
      return { items: all.slice(from, next), nextCursor: next < all.length ? String(next) : null };
    };
  }

  override async items(operationId: string, limit: number): Promise<Page<TrashEntry>> {
    const all = this.entries.filter((e) => e.operationId === operationId);
    return { items: all.slice(0, limit), nextCursor: all.length > limit ? 'more' : null };
  }

  override async restore(operationId: string, overwrite: boolean): Promise<TrashRestoreOutcome> {
    this.change({ op: 'restore', operationId, overwrite });
    const outcome = this.restoreAnswer(operationId, overwrite);
    if (outcome.done && outcome.result.skipped === 0)
      this.deletions = this.deletions.filter((d) => d.id !== operationId);
    return outcome;
  }

  override async remove(operationId: string): Promise<void> {
    this.change({ op: 'remove', operationId });
    this.deletions = this.deletions.filter((d) => d.id !== operationId);
  }

  override async purge(): Promise<JobReference> {
    this.change({ op: 'purge' });
    return this.purgeJob;
  }

  override async settings(): Promise<TrashSettings> {
    return this.settingsValue;
  }

  private change(c: TrashCall): void {
    this.calls.push(c);
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }
}

export function provideTrashFakes(): Provider[] {
  return [{ provide: TrashApi, useClass: FakeTrashApi }];
}
