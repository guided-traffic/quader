import { HttpClient } from '@angular/common/http';
import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { ConnectionTestResult, ConnectionTestRun, runConnectionTest } from './connection-test';
import { ApiError } from './problem';
import { PageFetcher } from './pagination';
import { cleanQuery, seg } from './query';
import { Versioned } from './repositories-api';
import { Schema } from './types';

/*
 * CI identity (R-UI-035, R-UI-036, R-API-035; docs/developer/ci-federation.md). The system routes
 * belong to the administrators, the project routes (`/projects/{key}/ci/…`, Q-CI-26) to the
 * administrators of a project. Every method takes the project key of the scope or null for the
 * system tier, so one screen serves both. An issuer, a mapping and a replace carry an `ETag`; the
 * evaluate request carries claims and never a token (R-CI-019).
 */

export type CiIssuer = Schema<'CiIssuer'>;
export type CiIssuerInput = Schema<'CiIssuerInput'>;
export type CiIssuerCreate = Schema<'CiIssuerCreate'>;
export type CiIssuerChoice = Schema<'CiIssuerChoice'>;
export type CiKeyStatus = Schema<'CiKeyStatus'>;
export type CiKeySummary = Schema<'CiKeySummary'>;
export type CiMapping = Schema<'CiMapping'>;
export type CiMappingInput = Schema<'CiMappingInput'>;
export type CiCondition = Schema<'CiCondition'>;
export type CiGrants = Schema<'CiGrants'>;
export type CiInlineGrant = Schema<'CiInlineGrant'>;
/** The grants that follow the job's subject (R-CI-024): the groups a claim names and the bound by the person who started the job. */
export type CiGroupsFromClaim = Schema<'CiGroupsFromClaim'>;
export type CiTriggeringUser = Schema<'CiTriggeringUser'>;
/** One name a dry run's `groupsFromClaim` rendered, with its group or the reason it is ignored (Q-CI-108). */
export type CiClaimGroupOutcome = Schema<'CiClaimGroupOutcome'>;
export type CiIgnoredClaimGroupReason = Schema<'CiIgnoredClaimGroupReason'>;
/** What an issuance's contributions derived from the job's subject (Q-CI-107); a project's view holds only `triggeringUserBound`. */
export type CiIssuanceDerived = Schema<'CiIssuanceDerived'>;
export type CiWarning = Schema<'CiWarning'>;
export type CiEvaluateRequest = Schema<'CiEvaluateRequest'>;
export type CiEvaluateResult = Schema<'CiEvaluateResult'>;
export type CiTraceEntry = Schema<'CiTraceEntry'>;
export type CiLeafResult = Schema<'CiLeafResult'>;
export type CiIssuance = Schema<'CiIssuance'>;
export type CiIssuanceDetail = Schema<'CiIssuanceDetail'>;
export type CiRevokeRequest = Schema<'CiRevokeRequest'>;
export type CiProfile = Schema<'CiProfile'>;
/** What the pipeline picker picked at the provider, and the condition the server makes of it (R-CI-038). */
export type CiPick = Schema<'CiPick'>;
export type CiPickCondition = Schema<'CiPickCondition'>;
export type CiIssuerKind = CiIssuer['kind'];
export type CiViewPipeline = Schema<'CiViewPipeline'>;
export type CiViewMapping = Schema<'CiViewMapping'>;
export type CiViewGrant = Schema<'CiViewGrant'>;
export type CiViewPin = Schema<'CiViewPin'>;
export type CiViewRepository = Schema<'CiViewRepository'>;
export type CiViewPipelineReach = Schema<'CiViewPipelineReach'>;
export type CiViewRepositoryFact = Schema<'CiViewRepositoryFact'>;
/** A delegation of an issuer's mappings to a user or a group (R-CI-023), with what its delegate sees of the issuer. */
export type CiDelegation = Schema<'CiDelegation'>;
export type CiDelegationInput = Schema<'CiDelegationInput'>;
/** The actions a delegation may allow: every inline action but `manage` (R-CI-023). */
export type CiDelegationAction = CiDelegation['allowedActions'][number];

/** The filters of the CI view's two lists (R-CI-036): every member is optional. */
export interface CiViewFilters {
  readonly issuer?: string;
  readonly project?: string;
  /** `<project>/<key>`. */
  readonly repository?: string;
  /** A pipeline's `key`. */
  readonly pipeline?: string;
  readonly writes?: boolean;
  readonly q?: string;
}

/** The issuer name pattern (R-CI-002), checked live in the form; the server decides. */
export const CI_NAME_PATTERN = /^[a-z0-9][a-z0-9._-]{1,63}$/;

export type SnippetFormat = 'npm' | 'nuget' | 'terraform';

/** The filters of the issuance list; a project's list understands `issuer`, `jobId` and `active` only. */
export interface IssuanceFilters {
  readonly issuer?: string;
  readonly repositoryId?: string;
  readonly repositoryPath?: string;
  readonly runId?: string;
  readonly jobId?: string;
  readonly mapping?: string;
  readonly active?: boolean;
  readonly from?: string;
  readonly to?: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCiApi) })
export abstract class CiApi {
  abstract listIssuers(): Promise<readonly CiIssuer[]>;
  abstract getIssuer(name: string): Promise<Versioned<CiIssuer>>;
  /** `validate` fetches the discovery document and the key set before the issuer is stored. */
  abstract createIssuer(input: CiIssuerCreate): Promise<Versioned<CiIssuer>>;
  abstract replaceIssuer(name: string, input: CiIssuerInput, etag: string): Promise<Versioned<CiIssuer>>;
  abstract deleteIssuer(name: string, cascade: boolean): Promise<void>;
  abstract keys(name: string): Promise<CiKeyStatus>;
  abstract refreshKeys(name: string): Promise<CiKeyStatus>;
  /**
   * The connection test of an issuer that is not saved, in stages (R-CI-002, R-UI-288): each stage handed to `progress` as it is
   * decided, the result when it ends; a rule of a create the input breaks fails its stage Address, and a body that cannot be read
   * rejects before the first stage.
   */
  abstract testIssuer(input: CiIssuerInput, progress: (run: ConnectionTestRun) => void, signal: AbortSignal): Promise<ConnectionTestResult>;
  /** The profiles of the CI systems (R-CI-031): the named kinds and the recipes, read once per page load. */
  abstract profiles(): Promise<readonly CiProfile[]>;
  /** What a project Owner sees of the issuers (Q-CI-26). */
  abstract projectIssuers(project: string): Promise<readonly CiIssuerChoice[]>;

  /**
   * In evaluation order. With a project: the project's mappings of every issuer; without: every tier of `issuer`, or with a
   * delegation's ID that delegation's tier alone (`?tier=delegation:<id>`, R-CI-023), which is all its delegate may read.
   */
  abstract listMappings(issuer: string, project: string | null, delegation?: string | null): Promise<readonly CiMapping[]>;
  abstract getMapping(issuer: string, name: string, project: string | null, delegation?: string | null): Promise<Versioned<CiMapping>>;
  /** The project route takes the issuer from the body. */
  abstract createMapping(issuer: string, input: CiMappingInput, project: string | null, delegation?: string | null): Promise<Versioned<CiMapping>>;
  abstract replaceMapping(
    issuer: string,
    name: string,
    input: CiMappingInput,
    etag: string,
    project: string | null,
    delegation?: string | null,
  ): Promise<Versioned<CiMapping>>;
  abstract deleteMapping(issuer: string, name: string, project: string | null, delegation?: string | null): Promise<void>;
  /** The issuer's every-job mapping (R-CI-039): what every job of the issuer reads; null when it has none. */
  abstract getEveryJob(issuer: string): Promise<Versioned<CiMapping> | null>;
  /** Creates it without an `ETag` (none exists) and replaces it with the loaded one (Q-API-354). */
  abstract putEveryJob(issuer: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>>;
  abstract deleteEveryJob(issuer: string, etag: string): Promise<void>;
  /** The pipelines that provision the installation (R-CI-040): every choice of every issuer, each with `lastExchangeAt`. */
  abstract listProvisioning(): Promise<readonly CiMapping[]>;
  /** Creates the choice without an `ETag` (none exists) and replaces it with the loaded one, as `putEveryJob` (Q-CI-89). */
  abstract putProvisioning(issuer: string, name: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>>;
  /** Deletes the choice, which ends its tokens (Q-CI-128); the `ETag` is optional. */
  abstract deleteProvisioning(issuer: string, name: string, etag: string | null): Promise<void>;
  /**
   * The pipelines that administer a project (R-CI-041): its choices of every issuer, each with `lastExchangeAt` and `chosenBy`, the
   * Owner whose role it acts with and whether that user is an Owner now.
   */
  abstract listProjectProvisioning(project: string): Promise<readonly CiMapping[]>;
  /** As `putProvisioning`, in the project's tier: only an Owner of the project chooses (Q-CI-141). */
  abstract putProjectProvisioning(project: string, issuer: string, name: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>>;
  abstract deleteProjectProvisioning(project: string, issuer: string, name: string, etag: string | null): Promise<void>;
  abstract evaluate(issuer: string, request: CiEvaluateRequest, project: string | null, delegation?: string | null): Promise<CiEvaluateResult>;
  /** The condition of a pick at the provider and its labels (R-CI-038); stores nothing. */
  abstract fromPick(issuer: string, pick: CiPick, project: string | null): Promise<CiPickCondition>;
  /**
   * The text of the snippet of `mapping` (R-UI-035): the system route for the system tier, the project's
   * route (`getProjectCiSnippet`, readable by the project's administrators) with a project key.
   */
  abstract snippet(issuer: string, mapping: string, format: SnippetFormat, project: string | null, kind?: string, delegation?: string | null): Promise<string>;
  /**
   * The job of a provisioning choice (R-TFP-012, Q-CI-140): Terraform's init, plan and apply with the choice's exchange; with a
   * project key the job of the project's choice (R-CI-041).
   */
  abstract provisioningSnippet(issuer: string, choice: string, kind: string, project?: string | null): Promise<string>;

  /** The delegations of an issuer, oldest first, each with its number of mappings (R-CI-023). */
  abstract listDelegations(issuer: string): Promise<readonly CiDelegation[]>;
  /** One delegation; its delegate reads its own too, so its screens know what a mapping may pin and grant. */
  abstract getDelegation(issuer: string, id: string): Promise<Versioned<CiDelegation>>;
  abstract createDelegation(issuer: string, input: CiDelegationInput): Promise<Versioned<CiDelegation>>;
  /** Replaces it under `If-Match`; a narrowing that would leave a mapping outside answers `409 mappings_outside_delegation`. */
  abstract replaceDelegation(issuer: string, id: string, input: CiDelegationInput, etag: string): Promise<Versioned<CiDelegation>>;
  /** Deletes its mappings, which revokes their tokens, and the delegation. */
  abstract deleteDelegation(issuer: string, id: string): Promise<void>;

  abstract listIssuances(filters: IssuanceFilters, project: string | null): PageFetcher<CiIssuance>;
  /** The CI view by pipeline (R-CI-036): each pipeline with its mappings, their routes and ETags, and the grants they give. */
  abstract viewPipelines(filters: CiViewFilters): PageFetcher<CiViewPipeline>;
  /** The CI view by repository (R-CI-036): each repository with the pipelines that reach it. */
  abstract viewRepositories(filters: CiViewFilters): PageFetcher<CiViewRepository>;
  abstract getIssuance(tokenId: string): Promise<CiIssuanceDetail>;
  /** The number of tokens revoked. */
  abstract revokeIssuances(request: CiRevokeRequest): Promise<number>;
}

function versioned<T extends { readonly version: number }>(r: {
  readonly body: T;
  readonly etag: string | null;
}): Versioned<T> {
  return { value: r.body, etag: r.etag ?? `"${r.body.version}"` };
}

@Injectable()
export class HttpCiApi extends CiApi {
  private readonly client = inject(ApiClient);
  private readonly http = inject(HttpClient);

  override async listIssuers(): Promise<readonly CiIssuer[]> {
    return (await this.client.getJson<{ items: CiIssuer[] }>('/api/v1/ci/issuers')).body.items;
  }

  override async getIssuer(name: string): Promise<Versioned<CiIssuer>> {
    return versioned(await this.client.getJson<CiIssuer>(`/api/v1/ci/issuers/${seg(name)}`));
  }

  override async createIssuer(input: CiIssuerCreate): Promise<Versioned<CiIssuer>> {
    return versioned(await this.client.post<CiIssuer>('/api/v1/ci/issuers', input));
  }

  override async replaceIssuer(name: string, input: CiIssuerInput, etag: string): Promise<Versioned<CiIssuer>> {
    return versioned(await this.client.put<CiIssuer>(`/api/v1/ci/issuers/${seg(name)}`, input, etag));
  }

  override async deleteIssuer(name: string, cascade: boolean): Promise<void> {
    await this.client.delete(`/api/v1/ci/issuers/${seg(name)}`, { params: cascade ? { cascade: true } : {} });
  }

  override async keys(name: string): Promise<CiKeyStatus> {
    return (await this.client.getJson<CiKeyStatus>(`/api/v1/ci/issuers/${seg(name)}/keys`)).body;
  }

  override async refreshKeys(name: string): Promise<CiKeyStatus> {
    return (await this.client.post<CiKeyStatus>(`/api/v1/ci/issuers/${seg(name)}/keys/refresh`)).body;
  }

  override testIssuer(input: CiIssuerInput, progress: (run: ConnectionTestRun) => void, signal: AbortSignal): Promise<ConnectionTestResult> {
    return runConnectionTest(this.http, '/api/v1/ci/issuers:test', input, progress, signal);
  }

  private profileList: Promise<readonly CiProfile[]> | null = null;

  override profiles(): Promise<readonly CiProfile[]> {
    this.profileList ??= this.client.getJson<{ items: CiProfile[] }>('/api/v1/ci/profiles').then(
      (r) => r.body.items,
      (e: unknown) => {
        this.profileList = null;
        throw e;
      },
    );
    return this.profileList;
  }

  override async projectIssuers(project: string): Promise<readonly CiIssuerChoice[]> {
    return (await this.client.getJson<{ items: CiIssuerChoice[] }>(`/api/v1/projects/${seg(project)}/ci/issuers`)).body
      .items;
  }

  override async listMappings(issuer: string, project: string | null, delegation: string | null = null): Promise<readonly CiMapping[]> {
    const url = project
      ? `/api/v1/projects/${seg(project)}/ci/mappings`
      : `/api/v1/ci/issuers/${seg(issuer)}/mappings`;
    const items = (await this.client.getJson<{ items: CiMapping[] }>(url, { params: tierParams(delegation) })).body.items;
    return project && issuer ? items.filter((m) => m.issuer === issuer) : items;
  }

  override async getMapping(issuer: string, name: string, project: string | null, delegation: string | null = null): Promise<Versioned<CiMapping>> {
    return versioned(await this.client.getJson<CiMapping>(mappingUrl(issuer, name, project), { params: tierParams(delegation) }));
  }

  override async createMapping(issuer: string, input: CiMappingInput, project: string | null, delegation: string | null = null): Promise<Versioned<CiMapping>> {
    const url = project
      ? `/api/v1/projects/${seg(project)}/ci/mappings`
      : `/api/v1/ci/issuers/${seg(issuer)}/mappings`;
    return versioned(await this.client.post<CiMapping>(url, project ? { ...input, issuer } : input, { params: tierParams(delegation) }));
  }

  override async replaceMapping(
    issuer: string,
    name: string,
    input: CiMappingInput,
    etag: string,
    project: string | null,
    delegation: string | null = null,
  ): Promise<Versioned<CiMapping>> {
    return versioned(await this.client.put<CiMapping>(mappingUrl(issuer, name, project), input, etag, tierParams(delegation)));
  }

  override async deleteMapping(issuer: string, name: string, project: string | null, delegation: string | null = null): Promise<void> {
    await this.client.delete(mappingUrl(issuer, name, project), { params: tierParams(delegation) });
  }

  override async getEveryJob(issuer: string): Promise<Versioned<CiMapping> | null> {
    try {
      return versioned(await this.client.getJson<CiMapping>(everyJobUrl(issuer)));
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) return null;
      throw e;
    }
  }

  override async putEveryJob(issuer: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>> {
    const url = everyJobUrl(issuer);
    return versioned(etag ? await this.client.put<CiMapping>(url, input, etag) : await this.client.putJson<CiMapping>(url, input));
  }

  override async deleteEveryJob(issuer: string, etag: string): Promise<void> {
    await this.client.delete(everyJobUrl(issuer), { etag });
  }

  override async listProvisioning(): Promise<readonly CiMapping[]> {
    return (await this.client.getJson<{ items: CiMapping[] }>('/api/v1/ci/provisioning')).body.items;
  }

  override async putProvisioning(issuer: string, name: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>> {
    const url = provisioningUrl(issuer, name);
    return versioned(etag ? await this.client.put<CiMapping>(url, input, etag) : await this.client.putJson<CiMapping>(url, input));
  }

  override async deleteProvisioning(issuer: string, name: string, etag: string | null): Promise<void> {
    await this.client.delete(provisioningUrl(issuer, name), etag ? { etag } : {});
  }

  override async listProjectProvisioning(project: string): Promise<readonly CiMapping[]> {
    return (await this.client.getJson<{ items: CiMapping[] }>(`/api/v1/projects/${seg(project)}/ci/provisioning`)).body.items;
  }

  override async putProjectProvisioning(project: string, issuer: string, name: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>> {
    const url = projectProvisioningUrl(project, issuer, name);
    return versioned(etag ? await this.client.put<CiMapping>(url, input, etag) : await this.client.putJson<CiMapping>(url, input));
  }

  override async deleteProjectProvisioning(project: string, issuer: string, name: string, etag: string | null): Promise<void> {
    await this.client.delete(projectProvisioningUrl(project, issuer, name), etag ? { etag } : {});
  }

  override async evaluate(issuer: string, request: CiEvaluateRequest, project: string | null, delegation: string | null = null): Promise<CiEvaluateResult> {
    const url = project
      ? `/api/v1/projects/${seg(project)}/ci/issuers/${seg(issuer)}/evaluate`
      : `/api/v1/ci/issuers/${seg(issuer)}/evaluate`;
    return (await this.client.post<CiEvaluateResult>(url, request, { params: tierParams(delegation) })).body;
  }

  override async fromPick(issuer: string, pick: CiPick, project: string | null): Promise<CiPickCondition> {
    const url = project
      ? `/api/v1/projects/${seg(project)}/ci/issuers/${seg(issuer)}/conditions:from-pick`
      : `/api/v1/ci/issuers/${seg(issuer)}/conditions:from-pick`;
    return (await this.client.post<CiPickCondition>(url, pick)).body;
  }

  override async snippet(
    issuer: string,
    mapping: string,
    format: SnippetFormat,
    project: string | null,
    kind = 'gitlab-ci',
    delegation: string | null = null,
  ): Promise<string> {
    const base = project ? `/api/v1/projects/${seg(project)}/ci/issuers` : '/api/v1/ci/issuers';
    return (
      await this.client.getText(`${base}/${seg(issuer)}/snippets/${seg(kind)}`, {
        params: { mapping, format, ...tierParams(delegation) },
      })
    ).body;
  }

  override async provisioningSnippet(issuer: string, choice: string, kind: string, project: string | null = null): Promise<string> {
    const base = project ? `/api/v1/projects/${seg(project)}/ci/issuers` : '/api/v1/ci/issuers';
    return (
      await this.client.getText(`${base}/${seg(issuer)}/snippets/${seg(kind)}`, {
        params: { tier: 'provisioning', mapping: choice, format: 'terraform' },
      })
    ).body;
  }

  override async listDelegations(issuer: string): Promise<readonly CiDelegation[]> {
    return (await this.client.getJson<{ items: CiDelegation[] }>(delegationsUrl(issuer))).body.items;
  }

  override async getDelegation(issuer: string, id: string): Promise<Versioned<CiDelegation>> {
    return versioned(await this.client.getJson<CiDelegation>(`${delegationsUrl(issuer)}/${seg(id)}`));
  }

  override async createDelegation(issuer: string, input: CiDelegationInput): Promise<Versioned<CiDelegation>> {
    return versioned(await this.client.post<CiDelegation>(delegationsUrl(issuer), input));
  }

  override async replaceDelegation(issuer: string, id: string, input: CiDelegationInput, etag: string): Promise<Versioned<CiDelegation>> {
    return versioned(await this.client.put<CiDelegation>(`${delegationsUrl(issuer)}/${seg(id)}`, input, etag));
  }

  override async deleteDelegation(issuer: string, id: string): Promise<void> {
    await this.client.delete(`${delegationsUrl(issuer)}/${seg(id)}`);
  }

  override listIssuances(filters: IssuanceFilters, project: string | null): PageFetcher<CiIssuance> {
    const url = project ? `/api/v1/projects/${seg(project)}/ci/issuances` : '/api/v1/ci/issuances';
    return this.client.page<CiIssuance>(url, cleanQuery(filters));
  }

  override viewPipelines(filters: CiViewFilters): PageFetcher<CiViewPipeline> {
    return this.client.page<CiViewPipeline>('/api/v1/ci/view/pipelines', cleanQuery({ ...filters, writes: filters.writes || undefined }));
  }

  override viewRepositories(filters: CiViewFilters): PageFetcher<CiViewRepository> {
    return this.client.page<CiViewRepository>('/api/v1/ci/view/repositories', cleanQuery({ ...filters, writes: filters.writes || undefined }));
  }

  override async getIssuance(tokenId: string): Promise<CiIssuanceDetail> {
    return (await this.client.getJson<CiIssuanceDetail>(`/api/v1/ci/issuances/${seg(tokenId)}`)).body;
  }

  override async revokeIssuances(request: CiRevokeRequest): Promise<number> {
    return (await this.client.post<{ revoked: number }>('/api/v1/ci/issuances/revoke', request)).body.revoked;
  }
}

function delegationsUrl(issuer: string): string {
  return `/api/v1/ci/issuers/${seg(issuer)}/delegations`;
}

/** The tier of the issuer's mapping routes (R-CI-023): a delegation's, or none for the system tier. */
function tierParams(delegation: string | null): Record<string, string> {
  return delegation ? { tier: `delegation:${delegation}` } : {};
}

function everyJobUrl(issuer: string): string {
  return `/api/v1/ci/issuers/${seg(issuer)}/every-job`;
}

function provisioningUrl(issuer: string, name: string): string {
  return `/api/v1/ci/issuers/${seg(issuer)}/provisioning/${seg(name)}`;
}

function projectProvisioningUrl(project: string, issuer: string, name: string): string {
  return `/api/v1/projects/${seg(project)}/ci/provisioning/${seg(issuer)}/${seg(name)}`;
}

function mappingUrl(issuer: string, name: string, project: string | null): string {
  return project
    ? `/api/v1/projects/${seg(project)}/ci/mappings/${seg(issuer)}/${seg(name)}`
    : `/api/v1/ci/issuers/${seg(issuer)}/mappings/${seg(name)}`;
}
