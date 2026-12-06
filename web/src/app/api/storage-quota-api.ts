import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { seg } from './query';
import { Schema } from './types';

/** A project's storage quota and its gross size (storage.md R-STOR-029, R-STOR-049): `quotaBytes` null while it has none. */
export type ProjectStorageQuota = Schema<'ProjectStorageQuota'>;
/** A repository's own quota, its gross size, the bytes its scheduled deletions would free and, for a member, the project's. */
export type RepositoryStorageQuota = Schema<'RepositoryStorageQuota'>;

/** The project's quota with the `ETag` a replace takes; `etag` null while the project has none (the first set takes no `If-Match`). */
export interface LoadedProjectStorageQuota {
  readonly value: ProjectStorageQuota;
  readonly etag: string | null;
}

/**
 * The storage quotas of a project and a repository (R-STOR-029): the project's read for its members and `projects:read`, its set and
 * removal for `limits:write`; the repository's read for every reader of the repository. A repository's own quota is the member
 * `storage.quota` of its document and is written with the document.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpStorageQuotaApi) })
export abstract class StorageQuotaApi {
  /** `GET /api/v1/projects/{key}/storage-quota`. */
  abstract project(key: string): Promise<LoadedProjectStorageQuota>;
  /** `PUT /api/v1/projects/{key}/storage-quota`: `etag` null sets a first quota without `If-Match` (201). */
  abstract setProject(key: string, quotaBytes: number, etag: string | null): Promise<LoadedProjectStorageQuota>;
  /** `DELETE /api/v1/projects/{key}/storage-quota` with the loaded `ETag`. */
  abstract removeProject(key: string, etag: string | null): Promise<void>;
  /** `GET /api/v1/projects/{project}/repositories/{key}/storage-quota`. */
  abstract repository(project: string, key: string): Promise<RepositoryStorageQuota>;
}

@Injectable()
export class HttpStorageQuotaApi extends StorageQuotaApi {
  private readonly client = inject(ApiClient);

  private url(key: string): string {
    return `/api/v1/projects/${seg(key)}/storage-quota`;
  }

  override async project(key: string): Promise<LoadedProjectStorageQuota> {
    const r = await this.client.getJson<ProjectStorageQuota>(this.url(key));
    return { value: r.body, etag: r.body.quotaBytes === null ? null : (r.etag ?? `"${r.body.version}"`) };
  }

  override async setProject(key: string, quotaBytes: number, etag: string | null): Promise<LoadedProjectStorageQuota> {
    const body = { quotaBytes };
    const r = etag
      ? await this.client.put<ProjectStorageQuota>(this.url(key), body, etag)
      : await this.client.putJson<ProjectStorageQuota>(this.url(key), body);
    return { value: r.body, etag: r.etag ?? `"${r.body.version}"` };
  }

  override async removeProject(key: string, etag: string | null): Promise<void> {
    await this.client.delete(this.url(key), etag ? { etag } : {});
  }

  override async repository(project: string, key: string): Promise<RepositoryStorageQuota> {
    return (await this.client.getJson<RepositoryStorageQuota>(`/api/v1/projects/${seg(project)}/repositories/${seg(key)}/storage-quota`)).body;
  }
}
