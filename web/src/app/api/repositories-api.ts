import { HttpClient } from '@angular/common/http';
import { Injectable, forwardRef, inject } from '@angular/core';
import { repositoryUrl } from './refs';
import { ApiClient, QueryParams } from './client';
import { ConnectionTestResult, ConnectionTestRun, runConnectionTest } from './connection-test';
import { PageFetcher, collectAll } from './pagination';
import { Schema } from './types';
import { withFormatWords } from '../core/format-names';
import { JsonObject } from '../shared/merge-patch';
import { confirmations, seg } from './query';

export type Repository = Schema<'Repository'>;
/** The answering replica's state of a remote's credential read from a file (R-REPO-033, Q-REPO-497). */
export type RepositoryCredentialCheck = Schema<'RepositoryCredentialCheck'>;
export type RepositoryConsumerView = Schema<'RepositoryConsumerView'>;
export type RepositorySummary = Schema<'RepositorySummary'>;
export type RepositoryVisibility = Schema<'RepositoryVisibility'>;
export type FormatDescriptor = Schema<'FormatDescriptor'>;
export type JobReference = Schema<'JobReference'>;
export type RepositoryClass = Repository['class'];
export type MirrorStatus = Schema<'MirrorStatus'>;
/** What a remote stored of its upstream's signatures that no key checks (api-and-ui.md Q-UI-2379). */
export type UpstreamSignatures = Schema<'UpstreamSignatures'>;
export type MirrorState = MirrorStatus['state'];
/** A package of a mirror's pass that keeps a failure, with its attempts and whether the pass retries it (R-REPO-086). */
export type MirrorFailure = Schema<'MirrorFailure'>;
/** One page of a mirror's failed packages, the latest first. */
export type MirrorFailurePage = Schema<'MirrorFailurePage'>;
/** A version a mirror's passes left out, with the reason (R-REPO-056, Q-REPO-69110). */
export type MirrorSkippedVersion = Schema<'MirrorSkippedVersion'>;
export type MirrorSkippedPage = Schema<'MirrorSkippedPage'>;
export type RepositoryResolution = Schema<'RepositoryResolution'>;
/** The body of a cache invalidation: an absent path is the whole repository, an absent scope `metadata` (R-API-024). */
export type CacheInvalidation = Partial<Schema<'CacheInvalidateRequest'>>;
export type CacheScope = Schema<'CacheInvalidateRequest'>['scope'];
/** A finding of a write that did not block it (`Repository.warnings`); the screen says it by its code (R-UI-214). */
export type RepositoryWarning = Schema<'RepositoryWarning'>;
/** A well-known public registry of a format, one of its `upstreamPresets` (R-REPO-062). */
export type UpstreamPreset = Schema<'UpstreamPreset'>;
/** The body of a quick setup (R-REPO-015): the format and, per part, the body of a create without its class and format. */
export type RepositoryQuickSetup = Schema<'RepositoryQuickSetup'>;
/** The repositories a quick setup created (R-REPO-015). */
export type RepositorySet = Schema<'RepositorySet'>;

/**
 * The answer of `GET /api/v1/projects/{project}/repository-defaults` (R-REPO-063): a key that is free in the project, or null
 * when the ten suggestions are taken, and the document a create of only key, class and format would store, without the key.
 */
export interface RepositoryDefaults {
  readonly suggestedKey: string | null;
  readonly repository: Omit<Repository, 'key'>;
  /** For the class remote, the installation's registry presets of the format in the administrator's order (R-REPO-076). */
  readonly registryPresets?: readonly RegistryPresetChoice[];
}

/** One of the installation's registries as the form of a new remote repository offers it (R-REPO-076, R-UI-082). */
export type RegistryPresetChoice = Schema<'RegistryPresetChoice'>;

/**
 * The body of `POST /api/v1/projects/{projectKey}/upstream-tests`: the format and an unsaved `remote` section. Secret values in
 * it are used once and stored nowhere (R-REPO-024, R-REPO-033). The section is typed loosely because the
 * form writes only the members that differ from their defaults.
 */
export interface UpstreamTestBody {
  readonly format: string;
  readonly remote: Readonly<Record<string, unknown>>;
  /** A file below the URL that the probe asks in place of the URL; only a format without package names takes it (Q-REPO-546). */
  readonly path?: string;
  /** The format's member of the form, apk's upstream keys, which a stage of the format's own reads (Q-API-601). */
  readonly settings?: Readonly<Record<string, unknown>>;
}

/** A resource together with the `ETag` it was read with (R-API-012). */
export interface Versioned<T> {
  readonly value: T;
  readonly etag: string;
}

/** A delete answers 204 (done) or 202 with a job to poll (R-API-015). */
export type DeleteOutcome =
  | { readonly done: true }
  | { readonly done: false; readonly job: JobReference };

/** The filters of `GET /api/v1/repositories` (R-REPO-012); all optional. */
export interface RepositoryFilters {
  readonly q?: string;
  readonly class?: string;
  readonly format?: string;
  /** `inactive` keeps the disabled repositories. */
  readonly state?: string;
  /** A project key: the repositories assigned to that project (R-AUTHZ-026). */
  readonly project?: string;
  /**
   * Qualified names `<project>/<key>`, at most 50: the named repositories the caller may see, in the list's order; a name that
   * does not exist and one the caller may not see are both absent (R-API-063).
   */
  readonly name?: readonly string[];
}

/** True when the answer is the narrower consumer view (the caller cannot read the configuration). */
export function isConsumerView(
  value: Repository | RepositoryConsumerView,
): value is RepositoryConsumerView {
  return 'signatureGate' in value; // the full document has the whole member signatures in its place
}

/**
 * A remote in mode mirror, as a reader of its settings sees it (repositories-and-proxy.md R-REPO-050): its passes fetch again what a
 * delete or a cleanup rule removed while the mirror covers it. The reduced view of a consumer carries no mode.
 */
export function isMirror(value: Repository | RepositoryConsumerView | null | undefined): boolean {
  return !!value && !isConsumerView(value) && value.class === 'remote' && value.remote?.mode === 'mirror';
}

/**
 * A repository is named `<project>/<key>` outside its project (R-REPO-002, Q-REPO-212); every API client of the UI takes
 * that qualified name as the identity of a repository. A project key and a repository key hold no slash.
 */
export function repoRef(project: string, key: string): string {
  return `${project}/${key}`;
}

/** The qualified name of a repository or summary as the API returns it. */
export function refOf(repository: { readonly project?: string; readonly key: string }): string {
  return repoRef(repository.project ?? '', repository.key);
}

export { repositoryUrl, splitRef } from './refs';

/** Repositories and the format catalog: R-UI-020, R-UI-021, R-UI-010. */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpRepositoriesApi) })
export abstract class RepositoriesApi {
  /** `GET /api/v1/formats`; the only source of the classes a format offers (R-UI-021). */
  abstract formats(): Promise<readonly FormatDescriptor[]>;
  /**
   * `GET /api/v1/formats/{format}/upstream-presets/{preset}/settings`: the values of the settings a preset names (`settingNames`,
   * R-REPO-062). Read once per page load: they are the binary's, and a distribution's keyring is tens of kilobytes.
   */
  abstract presetSettings(format: string, preset: string): Promise<JsonObject>;
  /**
   * The `baseUrl` member of the same answer: the configured base URL of the endpoint the page was
   * served from, or `null` when none is configured (Q-UI-75). Every caller that may list the formats
   * may read it.
   */
  abstract baseUrl(): Promise<string | null>;
  /** One page fetcher over the summary view; a new filter set is a new fetcher (cursor binding). */
  abstract list(filters: RepositoryFilters): PageFetcher<RepositorySummary>;
  /** Every readable repository, for pickers and the tree root. */
  abstract listAll(): Promise<readonly RepositorySummary[]>;
  /**
   * The documents of a project's virtual repositories of one format (`view=full`), for the member lists that tell which of them
   * contain a repository (R-REPO-018); one the caller may not read the configuration of comes as a summary and is left out.
   */
  abstract virtualDocuments(project: string, format: string): Promise<readonly Repository[]>;
  /** `ref` is the qualified name `<project>/<key>`; so it is in every method below. */
  abstract get(ref: string): Promise<Versioned<Repository | RepositoryConsumerView>>;
  /**
   * `POST /api/v1/projects/{project}/repositories`: the repository is created in the project (R-REPO-001). `confirmShadowing`
   * is the `confirmation` of a refusal `shadowing_unconfirmed`: it covers the names that refusal listed (R-REPO-048,
   * Q-REPO-502). `termsAccepted` is the `version` of the terms of a refusal `upstream_terms_required`: a remote that uses an upstream
   * whose provider attaches terms asks first (R-REPO-062, Q-REPO-652).
   */
  abstract create(
    project: string,
    doc: Repository,
    idempotencyKey: string,
    confirmShadowing?: string | null,
    termsAccepted?: string | null,
  ): Promise<Versioned<Repository>>;
  /** JSON merge patch with the loaded ETag; `confirmShadowing` and `termsAccepted` as for `create`. */
  abstract patch(
    ref: string,
    patch: Readonly<Record<string, unknown>>,
    etag: string,
    confirmShadowing?: string | null,
    termsAccepted?: string | null,
  ): Promise<Versioned<Repository>>;
  /**
   * `detach` also removes the repository from the virtual repositories that include it; `confirmShadowing` confirms the names a
   * refusal `shadowing_unconfirmed` listed (Q-REPO-530). A refusal is stored under the Idempotency-Key, so a request after one takes
   * a new key.
   */
  abstract delete(ref: string, idempotencyKey: string, detach?: boolean, confirmShadowing?: string | null): Promise<DeleteOutcome>;
  /**
   * `POST /api/v1/projects/{project}/repositories/{key}/move`: the repository in the target project (R-REPO-060); it
   * keeps its key, so the answer has the new qualified name.
   */
  abstract move(ref: string, targetProject: string, idempotencyKey: string): Promise<Versioned<Repository>>;
  /** `GET …/repositories/{key}/mirror`: the status of a remote repository's mirror (R-REPO-056). */
  abstract mirrorStatus(ref: string): Promise<MirrorStatus>;
  /** `GET …/repositories/{key}/mirror/failures`: the mirror's failed packages, the latest first, one page (R-REPO-086). */
  abstract mirrorFailures(ref: string, cursor: string | null, limit: number): Promise<MirrorFailurePage>;
  /** `GET …/repositories/{key}/mirror/skipped`: the versions the passes left out, by package and version, one page (R-REPO-056). */
  abstract mirrorSkipped(ref: string, cursor: string | null, limit: number): Promise<MirrorSkippedPage>;
  /**
   * `GET …/repositories/{key}/upstream-signatures`: the roots of a remote whose stored upstream signature a key could check while it holds
   * none, and the keys' setting (Q-UI-2379); only for a format whose descriptor says `upstreamSignatures`.
   */
  abstract upstreamSignatures(ref: string): Promise<UpstreamSignatures>;
  /** `POST …/repositories/{key}/mirror/run`: requests a pass now; the job that was queued (R-REPO-056). */
  abstract runMirror(ref: string, full: boolean, idempotencyKey: string): Promise<JobReference>;
  /** `DELETE …/repositories/{key}/cache`: deletes the cache of a disabled remote repository; the job that was queued (Q-REPO-505). */
  abstract deleteCache(ref: string, idempotencyKey: string): Promise<JobReference>;
  /**
   * `POST …/repositories/{key}/cache/invalidate`: makes a remote's cached metadata, misses or both under a path prefix, or a virtual's
   * merged metadata, count as expired (R-OPS-021, R-UI-011); the number of cached metadata entries it covers.
   */
  abstract invalidateCache(ref: string, body: CacheInvalidation): Promise<number>;
  /** `GET …/repositories/{key}/resolution?path=`: how a virtual repository resolves a client path, member by member (R-REPO-019). */
  abstract resolution(ref: string, path: string): Promise<RepositoryResolution>;
  /**
   * `POST /api/v1/projects/{project}/upstream-tests`: tests an unsaved `remote` section in stages (R-REPO-024, R-REPO-064, R-UI-288),
   * each stage handed to `progress` as it is decided; resolves with the result.
   */
  abstract testUpstream(
    project: string,
    body: UpstreamTestBody,
    progress: (run: ConnectionTestRun) => void,
    signal: AbortSignal,
  ): Promise<ConnectionTestResult>;
  /**
   * `GET /api/v1/projects/{project}/repository-defaults?format=&class=`: the values a creation form shows in its fields and a
   * free key (R-REPO-063).
   */
  abstract defaults(project: string, format: string, cls: RepositoryClass): Promise<RepositoryDefaults>;
  /**
   * `POST /api/v1/projects/{project}/repositories/quick-setup`: a local, a remote and a virtual repository over both in one
   * transaction (R-REPO-015); a refusal points into its part (`/remote/remote/url`, Q-API-552).
   */
  abstract quickSetup(project: string, body: RepositoryQuickSetup, idempotencyKey: string): Promise<RepositorySet>;
}

@Injectable()
export class HttpRepositoriesApi extends RepositoriesApi {
  private readonly client = inject(ApiClient);
  private readonly http = inject(HttpClient);

  /** The formats with the names the UI shows (R-UI-272): `generic` and `clamav` in the reader's language. */
  async formats(): Promise<readonly FormatDescriptor[]> {
    return withFormatWords((await this.client.get('/api/v1/formats')).body.formats);
  }

  private readonly presetsRead = new Map<string, Promise<JsonObject>>();

  presetSettings(format: string, preset: string): Promise<JsonObject> {
    const key = `${format}/${preset}`;
    let read = this.presetsRead.get(key);
    if (!read) {
      read = this.client
        .getJson<Schema<'UpstreamPresetSettings'>>(`/api/v1/formats/${seg(format)}/upstream-presets/${seg(preset)}/settings`)
        .then((answer) => answer.body);
      this.presetsRead.set(key, read);
      // A failure is not kept: the next question asks again.
      read.catch(() => this.presetsRead.delete(key));
    }
    return read;
  }

  async baseUrl(): Promise<string | null> {
    return (await this.client.get('/api/v1/formats')).body.baseUrl;
  }

  list(filters: RepositoryFilters): PageFetcher<RepositorySummary> {
    const params: QueryParams = {
      q: filters.q || undefined,
      class: filters.class || undefined,
      format: filters.format || undefined,
      state: filters.state || undefined,
      project: filters.project || undefined,
      name: filters.name?.length ? filters.name.join(',') : undefined,
    };
    return this.client.page<RepositorySummary>('/api/v1/repositories', params);
  }

  listAll(): Promise<readonly RepositorySummary[]> {
    return collectAll(this.list({}));
  }

  async virtualDocuments(project: string, format: string): Promise<readonly Repository[]> {
    const all = await collectAll(
      this.client.page<Repository | RepositorySummary>('/api/v1/repositories', { project, format, class: 'virtual', view: 'full' }),
    );
    return all.filter((r): r is Repository => 'virtual' in r && r.virtual !== undefined);
  }

  async get(ref: string): Promise<Versioned<Repository | RepositoryConsumerView>> {
    const r = await this.client.getJson<Repository | RepositoryConsumerView>(repositoryUrl(ref));
    return { value: r.body, etag: r.etag ?? '' };
  }

  async create(
    project: string,
    doc: Repository,
    idempotencyKey: string,
    confirmShadowing: string | null = null,
    termsAccepted: string | null = null,
  ): Promise<Versioned<Repository>> {
    const r = await this.client.post<Repository>(
      `/api/v1/projects/${seg(project)}/repositories`,
      doc,
      { idempotencyKey, params: confirmations(confirmShadowing, termsAccepted) },
    );
    return { value: r.body, etag: r.etag ?? '' };
  }

  async move(ref: string, targetProject: string, idempotencyKey: string): Promise<Versioned<Repository>> {
    const r = await this.client.post<Repository>(
      `${repositoryUrl(ref)}/move`,
      { project: targetProject },
      { idempotencyKey },
    );
    return { value: r.body, etag: r.etag ?? '' };
  }

  async patch(
    ref: string,
    patch: Readonly<Record<string, unknown>>,
    etag: string,
    confirmShadowing: string | null = null,
    termsAccepted: string | null = null,
  ): Promise<Versioned<Repository>> {
    const r = await this.client.patch<Repository>(repositoryUrl(ref), patch, etag, confirmations(confirmShadowing, termsAccepted));
    return { value: r.body, etag: r.etag ?? '' };
  }

  async delete(ref: string, idempotencyKey: string, detach = false, confirmShadowing: string | null = null): Promise<DeleteOutcome> {
    const r = await this.client.delete<{ job: JobReference } | null>(repositoryUrl(ref), {
      idempotencyKey,
      params: { detach: detach || undefined, confirmShadowing: confirmShadowing ?? undefined },
    });
    return r.status === 202 && r.body ? { done: false, job: r.body.job } : { done: true };
  }

  async mirrorStatus(ref: string): Promise<MirrorStatus> {
    return (await this.client.getJson<MirrorStatus>(`${repositoryUrl(ref)}/mirror`)).body;
  }

  async mirrorFailures(ref: string, cursor: string | null, limit: number): Promise<MirrorFailurePage> {
    const params: Record<string, string | number> = { limit };
    if (cursor) params['cursor'] = cursor;
    return (await this.client.getJson<MirrorFailurePage>(`${repositoryUrl(ref)}/mirror/failures`, { params })).body;
  }

  async mirrorSkipped(ref: string, cursor: string | null, limit: number): Promise<MirrorSkippedPage> {
    const params: Record<string, string | number> = { limit };
    if (cursor) params['cursor'] = cursor;
    return (await this.client.getJson<MirrorSkippedPage>(`${repositoryUrl(ref)}/mirror/skipped`, { params })).body;
  }

  async upstreamSignatures(ref: string): Promise<UpstreamSignatures> {
    return (await this.client.getJson<UpstreamSignatures>(`${repositoryUrl(ref)}/upstream-signatures`)).body;
  }

  async runMirror(ref: string, full: boolean, idempotencyKey: string): Promise<JobReference> {
    const r = await this.client.post<{ job: JobReference }>(
      `${repositoryUrl(ref)}/mirror/run`,
      { full },
      { idempotencyKey },
    );
    return r.body.job;
  }

  async deleteCache(ref: string, idempotencyKey: string): Promise<JobReference> {
    const r = await this.client.delete<{ job: JobReference }>(`${repositoryUrl(ref)}/cache`, { idempotencyKey });
    return r.body.job;
  }

  async invalidateCache(ref: string, body: CacheInvalidation): Promise<number> {
    return (await this.client.post<{ invalidated: number }>(`${repositoryUrl(ref)}/cache/invalidate`, body)).body.invalidated;
  }

  async resolution(ref: string, path: string): Promise<RepositoryResolution> {
    return (await this.client.getJson<RepositoryResolution>(`${repositoryUrl(ref)}/resolution`, { params: { path } })).body;
  }

  testUpstream(
    project: string,
    body: UpstreamTestBody,
    progress: (run: ConnectionTestRun) => void,
    signal: AbortSignal,
  ): Promise<ConnectionTestResult> {
    return runConnectionTest(this.http, `/api/v1/projects/${seg(project)}/upstream-tests`, body, progress, signal);
  }

  async defaults(project: string, format: string, cls: RepositoryClass): Promise<RepositoryDefaults> {
    return (
      await this.client.getJson<RepositoryDefaults>(
        `/api/v1/projects/${seg(project)}/repository-defaults`,
        { params: { format, class: cls } },
      )
    ).body;
  }

  async quickSetup(project: string, body: RepositoryQuickSetup, idempotencyKey: string): Promise<RepositorySet> {
    return (await this.client.post<RepositorySet>(`/api/v1/projects/${seg(project)}/repositories/quick-setup`, body, { idempotencyKey })).body;
  }
}

