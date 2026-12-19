import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Job, JobReference } from './jobs-api';
import { repositoryUrl } from './repositories-api';
import { Schema } from './types';

/*
 * The index of a repository whose format builds one (R-API-090, R-REPO-081), one set of operations for every such format: the state of
 * each unit (a Debian suite, an RPM root) with the format's own facts of the unit, and the full rebuild of `POST …/reindex` (R-REPO-016).
 */

export type IndexState = Schema<'IndexState'>;
export type IndexUnit = Schema<'IndexUnit'>;
export type IndexUnitState = IndexUnit['state'];
/** What a Debian suite adds to its unit: the components, the release its codename names, a virtual repository's members' releases. */
export type DebIndexUnit = Schema<'DebIndexUnit'>;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpIndexStateApi) })
export abstract class IndexStateApi {
  /** `GET …/index`: each unit's state. */
  abstract state(ref: string): Promise<IndexState>;
  /** `POST …/reindex`: a full build of every unit; the job that was queued. */
  abstract reindex(ref: string, idempotencyKey: string): Promise<JobReference>;
  /**
   * `GET …/reindex` (R-REPO-016): the newest job of the format's index builds, or null. It answers `400` or `405 not_applicable` where
   * the repository has no index of its own to rebuild, which is how the panel learns whether to offer the rebuild (Q-UI-2405).
   */
  abstract latestReindex(ref: string): Promise<Job | null>;
}

@Injectable()
export class HttpIndexStateApi extends IndexStateApi {
  private readonly client = inject(ApiClient);

  override async state(ref: string): Promise<IndexState> {
    return (await this.client.getJson<IndexState>(`${repositoryUrl(ref)}/index`)).body;
  }

  override async reindex(ref: string, idempotencyKey: string): Promise<JobReference> {
    const r = await this.client.post<{ job: JobReference }>(`${repositoryUrl(ref)}/reindex`, undefined, { idempotencyKey });
    return r.body.job;
  }

  override async latestReindex(ref: string): Promise<Job | null> {
    return (await this.client.getJson<Schema<'RepositoryReindex'>>(`${repositoryUrl(ref)}/reindex`)).body.job;
  }
}
