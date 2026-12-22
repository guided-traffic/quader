import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Page, PageFetcher } from './pagination';
import { cleanQuery, seg } from './query';
import { Versioned } from './repositories-api';
import { VulnerabilityReads } from './vulnerability-reads';
import { Schema, SortOf } from './types';

/*
 * Vulnerability findings, advisories, the summary, the trend, the advisory sources and the vulnerabilities
 * of a package version (R-VULN-020, R-VULN-021, R-VULN-022, R-VULN-023; docs/developer/vulnerabilities.md).
 * The shapes are the generated ones; the screens read nothing the API does not carry (INV-17).
 */

export type VulnerabilitySeverity = Schema<'VulnerabilitySeverity'>;
export type VulnerabilityKind = Schema<'VulnerabilityKind'>;
export type VulnerabilityStatus = Schema<'VulnerabilityStatus'>;
export type VulnerabilityBlockReason = Schema<'VulnerabilityBlockReason'>;
export type VulnerabilityVersionBlockReason = Schema<'VulnerabilityVersionBlockReason'>;
export type VulnerabilityMissingData = Schema<'VulnerabilityMissingData'>;
export type VulnerabilityDismissalReason = Schema<'VulnerabilityDismissalReason'>;
export type VulnerabilityResolvedReason = Schema<'VulnerabilityResolvedReason'>;
export type VulnerabilityEvaluation = Schema<'VulnerabilityEvaluation'>;
export type VulnerabilityFinding = Schema<'VulnerabilityFinding'>;
export type VulnerabilityFindingDetail = Schema<'VulnerabilityFindingDetail'>;
export type VulnerabilityEpssSource = Schema<'VulnerabilityEpssSource'>;
export type VulnerabilityFindingEvent = Schema<'VulnerabilityFindingEvent'>;
export type VulnerabilityFindingPatch = Schema<'VulnerabilityFindingPatch'>;
export type VulnerabilityAdvisory = Schema<'VulnerabilityAdvisory'>;
export type VulnerabilityAdvisoryDetail = Schema<'VulnerabilityAdvisoryDetail'>;
export type VulnerabilitySummary = Schema<'VulnerabilitySummary'>;
export type VulnerabilitySeverityCounts = Schema<'VulnerabilitySeverityCounts'>;
export type VulnerabilityTrend = Schema<'VulnerabilityTrend'>;
export type VulnerabilitySourceState = Schema<'VulnerabilitySourceState'>;
export type VulnerabilitySetStatusRequest = Schema<'VulnerabilitySetStatusRequest'>;
export type VulnerabilitySetStatusResult = Schema<'VulnerabilitySetStatusResult'>;
export type VulnerabilityVersionReport = Schema<'VulnerabilityVersionReport'>;
export type VulnerabilityPackageReport = Schema<'VulnerabilityPackageReport'>;
export type VulnerabilityGrade = Schema<'VulnerabilityGrade'>;
export type VulnerabilityCheckState = Schema<'VulnerabilityCheckState'>;
export type VulnerabilityDatabase = Schema<'VulnerabilityDatabase'>;
export type VulnerabilityDatabaseRef = Schema<'VulnerabilityDatabaseRef'>;
export type VulnerabilityImageScans = Schema<'VulnerabilityImageScans'>;
export type VulnerabilityImageScanFailure = Schema<'VulnerabilityImageScanFailure'>;

export const SEVERITIES: readonly VulnerabilitySeverity[] = ['critical', 'high', 'medium', 'low', 'none', 'unknown'];
export const STATUSES: readonly VulnerabilityStatus[] = ['needs_triage', 'confirmed', 'blocked', 'dismissed', 'resolved'];
/** The statuses of an open finding (R-VULN-012): what the counts of the report count. */
export { OPEN_STATUSES } from './vulnerability-reads';
export const KINDS: readonly VulnerabilityKind[] = ['vulnerability', 'malicious'];
export const BLOCK_REASONS: readonly VulnerabilityBlockReason[] = ['malicious', 'triage'];
export const DISMISSAL_REASONS: readonly VulnerabilityDismissalReason[] = [
  'not_exploitable',
  'false_positive',
  'risk_accepted',
  'mitigated',
  'test_only',
];

export type FindingSort = SortOf<'/api/v1/vulnerabilities/findings'>;
/** The sort values of `GET /api/v1/vulnerabilities/findings`; a leading `-` sorts descending. */
export const FINDING_SORTS: readonly FindingSort[] = [
  '-severity',
  'severity',
  '-detectedAt',
  'detectedAt',
  'package',
  '-package',
  'advisory',
  '-advisory',
  'status',
  '-status',
  '-epss',
  'epss',
];

/** The filters of the findings list and of its export (R-VULN-020); all optional. */
export interface FindingFilters {
  readonly project?: readonly string[];
  readonly repository?: readonly string[];
  readonly format?: readonly string[];
  readonly package?: readonly string[];
  readonly packagePrefix?: string;
  readonly version?: readonly string[];
  readonly advisory?: string;
  readonly severity?: readonly VulnerabilitySeverity[];
  readonly status?: readonly VulnerabilityStatus[];
  readonly kind?: VulnerabilityKind;
  readonly knownExploited?: boolean;
  /** The least EPSS score, a probability from 0 to 1 (R-VULN-030); the API refuses it while the source is off. */
  readonly epssFrom?: number;
  readonly fixAvailable?: boolean;
  readonly blocked?: boolean;
  readonly blockReason?: VulnerabilityBlockReason;
  readonly detectedFrom?: string;
  readonly detectedTo?: string;
  readonly q?: string;
  readonly sort?: FindingSort;
}

/**
 * The source of the EPSS scores a page of the findings names while the source is on (R-VULN-030, Q-VULN-373): the member beside the
 * page's items, which the shared page type does not declare. Null when the source is off.
 */
export function epssSourceOf(page: Page<VulnerabilityFinding>): VulnerabilityEpssSource | null {
  return (page as Partial<Schema<'VulnerabilityFindingList'>>).epssSource ?? null;
}

/** What the summary and the trend can be narrowed by (R-VULN-021). */
export interface ScopeFilters {
  /** Project keys: only the findings of those projects' repositories (Q-UI-129). */
  readonly project?: readonly string[];
  readonly repository?: readonly string[];
  readonly format?: readonly string[];
}

export interface TrendQuery extends ScopeFilters {
  readonly from?: string;
  readonly to?: string;
  readonly kind?: VulnerabilityKind;
}

/**
 * The vulnerabilities (R-VULN-013 and the dashboard's reads): the reads of the views (`VulnerabilityReads`, R-UI-223) and what only the
 * main installation's screens ask, a finding with its triage, the summary, the trend, the sources and the export.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpVulnerabilitiesApi) })
export abstract class VulnerabilitiesApi extends VulnerabilityReads {
  /** The finding with the `ETag` a triage needs. */
  abstract finding(id: string): Promise<Versioned<VulnerabilityFindingDetail>>;
  /** A merge patch of one finding (R-VULN-013). */
  abstract triage(id: string, patch: VulnerabilityFindingPatch, etag: string): Promise<Versioned<VulnerabilityFindingDetail>>;
  abstract setStatus(body: VulnerabilitySetStatusRequest, idempotencyKey: string): Promise<VulnerabilitySetStatusResult>;
  abstract summary(scope: ScopeFilters): Promise<VulnerabilitySummary>;
  abstract trend(query: TrendQuery): Promise<VulnerabilityTrend>;
  /** Needs `settings:read`. */
  abstract sources(): Promise<readonly VulnerabilitySourceState[]>;
  /** The CSV document of a filter; `422 export_too_large` rejects before anything is streamed. */
  abstract exportCsv(filters: FindingFilters): Promise<string>;
  /** `GET /api/v1/vulnerabilities/database`: public, every grade of a screen shares one read (R-VULN-052, R-UI-091). */
  abstract database(): Promise<VulnerabilityDatabase>;
  /** `GET /api/v1/vulnerabilities/image-scans`: what the image scanning does now, for its page of the admin area (R-VULN-053); needs `settings:read`. */
  abstract imageScans(): Promise<VulnerabilityImageScans>;
}

/** The read of today's vulnerability database the grades share (`VULNERABILITY_DATABASE_READ`), bound to the application's API. */
export function vulnerabilityDatabaseRead(): () => Promise<VulnerabilityDatabase> {
  const api = inject(VulnerabilitiesApi);
  return () => api.database();
}

@Injectable()
export class HttpVulnerabilitiesApi extends VulnerabilitiesApi {
  private readonly client = inject(ApiClient);

  override findings(filters: FindingFilters): PageFetcher<VulnerabilityFinding> {
    return this.client.page<VulnerabilityFinding>('/api/v1/vulnerabilities/findings', cleanQuery(filters));
  }

  override async finding(id: string): Promise<Versioned<VulnerabilityFindingDetail>> {
    const r = await this.client.getJson<VulnerabilityFindingDetail>(`/api/v1/vulnerabilities/findings/${seg(id)}`);
    return { value: r.body, etag: r.etag ?? '' };
  }

  override async triage(
    id: string,
    patch: VulnerabilityFindingPatch,
    etag: string,
  ): Promise<Versioned<VulnerabilityFindingDetail>> {
    const r = await this.client.patch<VulnerabilityFindingDetail>(`/api/v1/vulnerabilities/findings/${seg(id)}`, patch, etag);
    return { value: r.body, etag: r.etag ?? '' };
  }

  override async setStatus(body: VulnerabilitySetStatusRequest, idempotencyKey: string): Promise<VulnerabilitySetStatusResult> {
    return (await this.client.post<VulnerabilitySetStatusResult>('/api/v1/vulnerabilities/findings/set-status', body, { idempotencyKey }))
      .body;
  }

  override async advisory(ecosystem: string, id: string): Promise<VulnerabilityAdvisoryDetail> {
    return (
      await this.client.getJson<VulnerabilityAdvisoryDetail>(
        `/api/v1/vulnerabilities/advisories/${seg(ecosystem)}/${seg(id)}`,
      )
    ).body;
  }

  override async summary(scope: ScopeFilters): Promise<VulnerabilitySummary> {
    return (await this.client.getJson<VulnerabilitySummary>('/api/v1/vulnerabilities/summary', { params: cleanQuery(scope) })).body;
  }

  override async trend(query: TrendQuery): Promise<VulnerabilityTrend> {
    return (await this.client.getJson<VulnerabilityTrend>('/api/v1/vulnerabilities/trend', { params: cleanQuery(query) })).body;
  }

  override async sources(): Promise<readonly VulnerabilitySourceState[]> {
    return (await this.client.getJson<{ items: VulnerabilitySourceState[] }>('/api/v1/vulnerabilities/sources')).body.items;
  }

  override async exportCsv(filters: FindingFilters): Promise<string> {
    return (await this.client.getText('/api/v1/vulnerabilities/findings/export', { params: cleanQuery(filters), accept: 'text/csv' })).body;
  }

  override async database(): Promise<VulnerabilityDatabase> {
    return (await this.client.getJson<VulnerabilityDatabase>('/api/v1/vulnerabilities/database')).body;
  }

  override async imageScans(): Promise<VulnerabilityImageScans> {
    return (await this.client.getJson<VulnerabilityImageScans>('/api/v1/vulnerabilities/image-scans')).body;
  }

  override async versionReport(packageId: string, version: string): Promise<VulnerabilityVersionReport> {
    return (
      await this.client.getJson<VulnerabilityVersionReport>(
        `/api/v1/packages/${seg(packageId)}/versions/${seg(version)}/vulnerabilities`,
      )
    ).body;
  }

  override async packageReport(packageId: string, repository?: readonly string[]): Promise<VulnerabilityPackageReport> {
    return (
      await this.client.getJson<VulnerabilityPackageReport>(`/api/v1/packages/${seg(packageId)}/vulnerabilities`, {
        params: cleanQuery({ repository }),
      })
    ).body;
  }
}
