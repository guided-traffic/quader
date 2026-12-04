import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient, QueryParams } from './client';
import { PageFetcher } from './pagination';
import { Schema } from './types';
import { seg } from './query';

export type AuditEvent = Schema<'AuditEvent'>;
/** A row of the audit log (R-OPS-055, R-OPS-056): an event, and where it begins a group of one act, the group. */
export type AuditRow = Schema<'AuditRow'>;
export type AuditGroup = Schema<'AuditGroup'>;
export type AuditGroupItem = Schema<'AuditGroupItem'>;
export type AuditAct = AuditGroup['act'];
/** The strip of a range (`GET /api/v1/audit/timeline`, R-UI-037): the events of the filters per cell, oldest first. */
export type AuditTimeline = Schema<'AuditTimeline'>;

/** The filters of `GET /api/v1/audit/events` that the screen offers (R-UI-037). */
export interface AuditFilters {
  /** RFC 3339, inclusive; the server defaults to the last 24 hours. */
  readonly from?: string;
  /** RFC 3339, exclusive. */
  readonly to?: string;
  /** A principal's name or ID: the person, the service account or the CI identity that acted. */
  readonly actor?: string;
  /** The ID of the token the actor presented. */
  readonly token?: string;
  /** An address or a network in CIDR notation, IPv4 or IPv6, that holds the client's address. */
  readonly address?: string;
  readonly action?: string;
  readonly category?: string;
  readonly repository?: string;
  /** The kind of the resource an event is about (`bastion`, `repository`), and its identifier (Q-UI-998). */
  readonly resourceType?: string;
  readonly resourceId?: string;
  readonly outcome?: string;
}

export type ExportFormat = 'jsonl' | 'csv';

/** Categories of R-OPS-016, the values of the `category` filter. */
export const AUDIT_CATEGORIES: readonly string[] = [
  'auth',
  'token',
  'identity',
  'authz',
  'repository',
  'content',
  'system',
  'config',
  'webhook',
];

function filterParams(filters: AuditFilters): Record<string, string | undefined> {
  const out: Record<string, string | undefined> = {};
  for (const [name, value] of Object.entries(filters)) out[name] = value || undefined;
  return out;
}

/** The audit trail: R-UI-037, R-OPS-017. */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAuditApi) })
export abstract class AuditApi {
  abstract events(filters: AuditFilters): PageFetcher<AuditEvent>;
  /**
   * The rows of the screen (`GET /api/v1/audit/rows`, R-OPS-055, R-OPS-056): the events of the filter, a download, a push or a
   * delete of several items as one row.
   */
  abstract rows(filters: AuditFilters): PageFetcher<AuditRow>;
  /** The events of the row whose first event is `id`, oldest first (`GET /api/v1/audit/rows/{id}/events`). */
  abstract rowEvents(id: string): PageFetcher<AuditEvent>;
  abstract event(id: string): Promise<AuditEvent>;
  /** The events of the filters per cell of their range (`GET /api/v1/audit/timeline`): the strip above the list (R-UI-037). */
  abstract timeline(filters: AuditFilters): Promise<AuditTimeline>;
  /** The URL of the export of the filter; `from` and `to` are required there (at most 400 days). */
  abstract exportUrl(
    filters: AuditFilters & { readonly from: string; readonly to: string },
    format: ExportFormat,
  ): string;
  /** The URL of the export of the events of the row whose first event is `id`, without a range (R-OPS-055). */
  abstract rowExportUrl(id: string, format: ExportFormat): string;
}

@Injectable()
export class HttpAuditApi extends AuditApi {
  private readonly client = inject(ApiClient);

  events(filters: AuditFilters): PageFetcher<AuditEvent> {
    return this.client.page<AuditEvent>(
      '/api/v1/audit/events',
      filterParams(filters) as QueryParams,
    );
  }

  rows(filters: AuditFilters): PageFetcher<AuditRow> {
    return this.client.page<AuditRow>('/api/v1/audit/rows', filterParams(filters) as QueryParams);
  }

  rowEvents(id: string): PageFetcher<AuditEvent> {
    return this.client.page<AuditEvent>(`/api/v1/audit/rows/${seg(id)}/events`);
  }

  async timeline(filters: AuditFilters): Promise<AuditTimeline> {
    return (await this.client.getJson<AuditTimeline>('/api/v1/audit/timeline', { params: filterParams(filters) as QueryParams })).body;
  }

  async event(id: string): Promise<AuditEvent> {
    return (await this.client.getJson<AuditEvent>(`/api/v1/audit/events/${seg(id)}`))
      .body;
  }

  exportUrl(
    filters: AuditFilters & { readonly from: string; readonly to: string },
    format: ExportFormat,
  ): string {
    const query = new URLSearchParams();
    for (const [name, value] of Object.entries({ ...filterParams(filters), format })) {
      if (value) query.set(name, value);
    }
    return `/api/v1/audit/events/export?${query.toString()}`;
  }

  rowExportUrl(id: string, format: ExportFormat): string {
    return `/api/v1/audit/events/export?${new URLSearchParams({ row: id, format }).toString()}`;
  }
}
