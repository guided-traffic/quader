import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { LoadedProjectStorageQuota, ProjectStorageQuota, RepositoryStorageQuota, StorageQuotaApi } from '../storage-quota-api';

/**
 * The storage quotas in memory (storage.md R-STOR-029): a project without a quota until set; a first set takes no `ETag`, a replace
 * and a removal the loaded one (`412` otherwise); `forbidden` answers the project's read with `403` as for a caller who is no member.
 * The figures are what a test puts in `used` and `repositories`. Every write is recorded; `failure` makes the next write fail.
 */
@Injectable()
export class FakeStorageQuotaApi extends StorageQuotaApi {
  readonly quotas = new Map<string, { bytes: number; version: number }>();
  /** The project's gross size by key. */
  readonly used = new Map<string, number>();
  /** The part of a project's gross size its remote repositories' caches hold, by key. */
  readonly cached = new Map<string, number>();
  /** A repository's figures by `<project>/<key>`; absent answers a repository without a quota that holds nothing. */
  readonly repositories = new Map<string, Omit<RepositoryStorageQuota, 'project' | 'repository'>>();
  /** Projects whose read answers 403. */
  readonly forbidden = new Set<string>();
  failure: ApiError | null = null;
  readonly calls: { op: string; project: string; bytes?: number; etag?: string | null }[] = [];

  private state(key: string): ProjectStorageQuota {
    const q = this.quotas.get(key);
    const usedBytes = this.used.get(key) ?? 0;
    const cachedBytes = this.cached.get(key) ?? 0;
    return q
      ? { project: key, quotaBytes: q.bytes, usedBytes, cachedBytes, reached: usedBytes >= q.bytes, version: q.version, updatedAt: '2026-12-06T09:00:00Z' }
      : { project: key, quotaBytes: null, usedBytes, cachedBytes, reached: false };
  }

  private loaded(key: string): LoadedProjectStorageQuota {
    const q = this.quotas.get(key);
    return { value: this.state(key), etag: q ? `"${q.version}"` : null };
  }

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  override async project(key: string): Promise<LoadedProjectStorageQuota> {
    if (this.forbidden.has(key)) throw new ApiError(403, { code: 'forbidden', requestId: 'rid-quota-403' }, 'rid-quota-403');
    return this.loaded(key);
  }

  override async setProject(key: string, quotaBytes: number, etag: string | null): Promise<LoadedProjectStorageQuota> {
    this.calls.push({ op: 'set', project: key, bytes: quotaBytes, etag });
    this.fail();
    const q = this.quotas.get(key);
    if ((q ? `"${q.version}"` : null) !== etag) throw new ApiError(412, { code: 'precondition_failed', requestId: 'rid-quota-412' }, 'rid-quota-412');
    this.quotas.set(key, { bytes: quotaBytes, version: (q?.version ?? 0) + 1 });
    return this.loaded(key);
  }

  override async removeProject(key: string, etag: string | null): Promise<void> {
    this.calls.push({ op: 'remove', project: key, etag });
    this.fail();
    const q = this.quotas.get(key);
    if (!q) throw new ApiError(404, { code: 'not_found', requestId: 'rid-quota-404' }, 'rid-quota-404');
    if (etag !== null && etag !== `"${q.version}"`) throw new ApiError(412, { code: 'precondition_failed', requestId: 'rid-quota-412' }, 'rid-quota-412');
    this.quotas.delete(key);
  }

  override async repository(project: string, key: string): Promise<RepositoryStorageQuota> {
    const own = this.repositories.get(`${project}/${key}`) ?? { quotaBytes: null, usedBytes: 0, scheduledBytes: 0, reached: false };
    return {
      repository: `${project}/${key}`,
      ...own,
      ...(this.forbidden.has(project) ? {} : { project: this.state(project) }),
    };
  }
}

export function provideStorageQuotaFakes(): Provider[] {
  return [{ provide: StorageQuotaApi, useClass: FakeStorageQuotaApi }];
}
